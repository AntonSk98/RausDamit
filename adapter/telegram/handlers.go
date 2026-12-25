package telegram

import (
	"context"
	"errors"
	"log"
	"raus-damit/config"
	"raus-damit/service"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type calendarStore interface {
	Replace([]byte) error
	FindNext(time.Time) []service.RubbishEvent
}

type handler struct {
	userID   int64
	store    calendarStore
	client   client
	timezone string
	commands config.TelegramCommands
	messages config.TelegramMessages
}

func (h *handler) registerHandlers(b *bot.Bot) {
	b.RegisterHandler(bot.HandlerTypeMessageText, h.commands.Upload, bot.MatchTypeCommandStartOnly, h.handleUploadCommand)
	b.RegisterHandler(bot.HandlerTypeMessageText, h.commands.Next, bot.MatchTypeCommandStartOnly, h.handleNextCommand)
	b.RegisterHandlerMatchFunc(func(update *models.Update) bool {
		return update.Message != nil && update.Message.Document != nil
	}, h.handleDocument)
}

func (h *handler) authorize(next bot.HandlerFunc) bot.HandlerFunc {
	return func(ctx context.Context, b *bot.Bot, update *models.Update) {
		message := update.Message
		if message == nil || message.From == nil || message.From.ID != h.userID ||
			message.Chat.Type != models.ChatTypePrivate {
			return
		}
		next(ctx, b, update)
	}
}

func (h *handler) handleUploadCommand(ctx context.Context, _ *bot.Bot, update *models.Update) {
	h.send(ctx, update.Message.Chat.ID, h.messages.UploadInstructions)
}

func (h *handler) handleNextCommand(ctx context.Context, _ *bot.Bot, update *models.Update) {
	today := service.CalendarDate(service.DateNow(h.timezone))
	events := h.store.FindNext(today)
	if len(events) == 0 {
		h.send(ctx, update.Message.Chat.ID, h.messages.NoUpcoming)
		return
	}
	notification := service.NewRubbishCollectionNotification("", events)
	h.send(ctx, update.Message.Chat.ID, resolveMessage(h.messages.NextCollection, map[string]string{"events": notification.PrettyPrint()}))
}

func (h *handler) handleDocument(ctx context.Context, _ *bot.Bot, update *models.Update) {
	message := update.Message
	data, err := h.client.download(ctx, message.Document)
	if err != nil {
		log.Printf("Telegram calendar download failed: %v", err)
		h.send(ctx, message.Chat.ID, resolveMessage(h.messages.DownloadError, map[string]string{"maxCalendarSizeMB": strconv.Itoa(maxCalendarSizeMB)}))
		return
	}
	if err := h.store.Replace(data); err != nil {
		if errors.Is(err, service.ErrInvalidCalendar) {
			h.send(ctx, message.Chat.ID, resolveMessage(h.messages.InvalidCalendar, map[string]string{"error": strings.TrimPrefix(err.Error(), service.ErrInvalidCalendar.Error()+": ")}))
		} else {
			log.Printf("Calendar replacement failed: %v", err)
			h.send(ctx, message.Chat.ID, h.messages.SaveError)
		}
		return
	}
	h.send(ctx, message.Chat.ID, h.messages.UploadSuccess)
}

func resolveMessage(content string, variables map[string]string) string {
	template := config.Template{TemplateContent: content}
	return template.ResolveContent(variables)
}

func (h *handler) send(ctx context.Context, chatID int64, text string) {
	if err := h.client.send(ctx, chatID, text); err != nil {
		log.Printf("Telegram message failed: %v", err)
	}
}
