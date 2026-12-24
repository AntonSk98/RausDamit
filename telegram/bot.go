package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"raus-damit/config"
	"raus-damit/repository"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const (
	maxCalendarSizeMB = 10
	maxCalendarSize   = maxCalendarSizeMB * 1024 * 1024
)

type calendarStore interface {
	Replace([]byte) error
}

type client interface {
	send(context.Context, int64, string) error
	download(context.Context, *models.Document) ([]byte, error)
}

type handler struct {
	userID int64
	store  calendarStore
	client client
}

func New(cfg config.Telegram, store *repository.RubbishEventRepository) (*bot.Bot, error) {
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("TELEGRAM_BOT_TOKEN must be configured")
	}
	userID, err := strconv.ParseInt(strings.TrimSpace(cfg.UserID), 10, 64)
	if err != nil || userID <= 0 {
		return nil, errors.New("TELEGRAM_USER_ID must be a positive numeric user ID")
	}

	h := &handler{userID: userID, store: store}
	b, err := bot.New(cfg.Token,
		bot.WithWorkers(1),
		bot.WithNotAsyncHandlers(),
		bot.WithMiddlewares(h.authorize),
		bot.WithDefaultHandler(func(context.Context, *bot.Bot, *models.Update) {}),
		bot.WithErrorsHandler(func(err error) {
			log.Printf("Telegram error: %v", err)
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("initialize Telegram bot: %w", err)
	}
	h.client = &telegramClient{bot: b, http: &http.Client{Timeout: 30 * time.Second}}
	h.registerHandlers(b)
	return b, nil
}

func (h *handler) registerHandlers(b *bot.Bot) {
	b.RegisterHandler(bot.HandlerTypeMessageText, "upload", bot.MatchTypeCommandStartOnly, h.handleUploadCommand)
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

func (h *handler) handleDocument(ctx context.Context, _ *bot.Bot, update *models.Update) {
	message := update.Message
	data, err := h.client.download(ctx, message.Document)
	if err != nil {
		log.Printf("Telegram calendar download failed: %v", err)
		h.send(ctx, message.Chat.ID, fmt.Sprintf("Could not download the file. Ensure it is no larger than %d MB and try again.", maxCalendarSizeMB))
		return
	}
	if err := h.store.Replace(data); err != nil {
		if errors.Is(err, repository.ErrInvalidCalendar) {
			h.send(ctx, message.Chat.ID, "Invalid CSV: "+strings.TrimPrefix(err.Error(), repository.ErrInvalidCalendar.Error()+": "))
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

type telegramClient struct {
	bot  *bot.Bot
	http *http.Client
}

func (c *telegramClient) send(ctx context.Context, chatID int64, text string) error {
	_, err := c.bot.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: text})
	return err
}

func (c *telegramClient) download(ctx context.Context, document *models.Document) ([]byte, error) {
	file, err := c.bot.GetFile(ctx, &bot.GetFileParams{FileID: document.FileID})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.bot.FileDownloadLink(file), nil)
	if err != nil {
		return nil, err
	}
	response, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxCalendarSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxCalendarSize {
		return nil, fmt.Errorf("file exceeds the %d MB limit", maxCalendarSizeMB)
	}
	return data, nil
}
