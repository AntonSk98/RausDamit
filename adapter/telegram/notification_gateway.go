package telegram

import (
	"context"
	"fmt"
	"raus-damit/config"
	"raus-damit/service"
)

type NotificationGateway struct {
	client   client
	userID   int64
	messages config.TelegramMessages
}

func NewNotificationGateway(bot *Bot) *NotificationGateway {
	return &NotificationGateway{client: bot.client, userID: bot.userID, messages: bot.messages}
}

func (gateway *NotificationGateway) Notify(notification service.RubbishCollectionNotification) error {
	var message string
	switch notification.TemplateType {
	case service.DAILY_RUBBISH_REMINDER:
		message = gateway.messages.DailyReminder
	case service.WEEKLY_RUBBISH_REMINDER:
		message = gateway.messages.WeeklyReminder
	default:
		return fmt.Errorf("unsupported notification type %q", notification.TemplateType)
	}
	if err := gateway.client.send(context.Background(), gateway.userID, resolveMessage(message, map[string]string{"events": notification.PrettyPrint()})); err != nil {
		return fmt.Errorf("send Telegram notification: %w", err)
	}
	return nil
}
