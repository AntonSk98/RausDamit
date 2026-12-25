package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"raus-damit/service"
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
}

func (h *handler) registerHandlers(b *bot.Bot) {
	b.RegisterHandler(bot.HandlerTypeMessageText, "upload", bot.MatchTypeCommandStartOnly, h.handleUploadCommand)
	b.RegisterHandler(bot.HandlerTypeMessageText, "next", bot.MatchTypeCommandStartOnly, h.handleNextCommand)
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
	h.send(ctx, update.Message.Chat.ID, "You can update the rubbish collection schedule at any time by sending a CSV document.")
}

func (h *handler) handleNextCommand(ctx context.Context, _ *bot.Bot, update *models.Update) {
	today := service.CalendarDate(service.DateNow(h.timezone))
	events := h.store.FindNext(today)
	if len(events) == 0 {
		h.send(ctx, update.Message.Chat.ID, "No upcoming rubbish collection found in the calendar.")
		return
	}
	notification := service.NewRubbishCollectionNotification("", events)
	h.send(ctx, update.Message.Chat.ID, "Next rubbish collection:\n"+notification.PrettyPrint())
}

func (h *handler) handleDocument(ctx context.Context, _ *bot.Bot, update *models.Update) {
	message := update.Message
	data, err := h.client.download(ctx, message.Document)
	if err != nil {
		log.Printf("Telegram calendar download failed: %v", err)
		h.send(ctx, message.Chat.ID, fmt.Sprintf("Could not download the file. Ensure it is no larger than %d MB and try again.", maxCalendarSizeMB))
		return
	}
	if err := h.store.Replace(data); err != nil {
		if errors.Is(err, service.ErrInvalidCalendar) {
			h.send(ctx, message.Chat.ID, "Invalid CSV: "+strings.TrimPrefix(err.Error(), service.ErrInvalidCalendar.Error()+": "))
		} else {
			log.Printf("Calendar replacement failed: %v", err)
			h.send(ctx, message.Chat.ID, "Could not save the calendar. Please try again.")
		}
		return
	}
	h.send(ctx, message.Chat.ID, "Calendar uploaded and activated successfully.")
}

func (h *handler) send(ctx context.Context, chatID int64, text string) {
	if err := h.client.send(ctx, chatID, text); err != nil {
		log.Printf("Telegram message failed: %v", err)
	}
}
