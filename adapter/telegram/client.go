package telegram

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

const (
	maxCalendarSizeMB = 10
	maxCalendarSize   = maxCalendarSizeMB * 1024 * 1024
)

type client interface {
	send(context.Context, int64, string) error
	download(context.Context, *models.Document) ([]byte, error)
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
