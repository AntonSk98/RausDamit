package telegram

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"raus-damit/config"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Bot struct {
	bot      *bot.Bot
	client   client
	userID   int64
	messages config.TelegramMessages
}

func New(cfg config.Telegram, store calendarStore, timezone string) (*Bot, error) {
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("TELEGRAM_BOT_TOKEN must be configured")
	}
	userID, err := strconv.ParseInt(strings.TrimSpace(cfg.UserID), 10, 64)
	if err != nil || userID <= 0 {
		return nil, errors.New("TELEGRAM_USER_ID must be a positive numeric user ID")
	}
	h := &handler{userID: userID, store: store, timezone: timezone, commands: cfg.Commands, messages: cfg.Messages}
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
	return &Bot{bot: b, client: h.client, userID: userID, messages: cfg.Messages}, nil
}

func (b *Bot) Start(ctx context.Context) {
	b.bot.Start(ctx)
}
