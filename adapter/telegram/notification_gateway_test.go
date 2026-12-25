package telegram

import (
	"errors"
	"raus-damit/service"
	"strings"
	"testing"
	"time"
)

func TestScheduledTelegramReminderIsSentToConfiguredUser(t *testing.T) {
	client := &fakeClient{}
	gateway := NewNotificationGateway(&Bot{client: client, userID: 42})
	notification := service.NewRubbishCollectionNotification(service.DAILY_RUBBISH_REMINDER, []service.RubbishEvent{
		{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Paper"},
	})
	if err := gateway.Notify(notification); err != nil {
		t.Fatal(err)
	}
	if len(client.messages) != 1 || client.chatIDs[0] != 42 ||
		!strings.Contains(client.messages[0], "2026-12-25") || !strings.Contains(client.messages[0], "Paper") {
		t.Fatalf("expected a reminder to the configured user, got %v for %v", client.messages, client.chatIDs)
	}
	client.sendErr = errors.New("unavailable")
	if err := gateway.Notify(notification); err == nil {
		t.Fatal("expected Telegram delivery failure to be returned")
	}
}
