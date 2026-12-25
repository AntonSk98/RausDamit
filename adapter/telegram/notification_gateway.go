package telegram

import (
	"context"
	"fmt"
	"raus-damit/service"
)

type NotificationGateway struct {
	client client
	userID int64
}

func NewNotificationGateway(bot *Bot) *NotificationGateway {
	return &NotificationGateway{client: bot.client, userID: bot.userID}
}

func (gateway *NotificationGateway) Notify(notification service.RubbishCollectionNotification) error {
	var heading string
	switch notification.TemplateType {
	case service.DAILY_RUBBISH_REMINDER:
		heading = "Tomorrow's rubbish collection:"
	case service.WEEKLY_RUBBISH_REMINDER:
		heading = "Rubbish collections in the next 7 days:"
	default:
		return fmt.Errorf("unsupported notification type %q", notification.TemplateType)
	}
	if err := gateway.client.send(context.Background(), gateway.userID, heading+"\n"+notification.PrettyPrint()); err != nil {
		return fmt.Errorf("send Telegram notification: %w", err)
	}
	return nil
}
