package telegram

import (
	"errors"
	"raus-damit/config"
	"raus-damit/service"
	"strings"
	"testing"
	"time"
)

func TestScheduledTelegramReminderIsSentToConfiguredUser(t *testing.T) {
	client := &fakeClient{}
	gateway := NewNotificationGateway(&Bot{client: client, userID: 42, messages: exampleTelegramConfig(t).Messages})
	notification := service.NewRubbishCollectionNotification(service.DAILY_RUBBISH_REMINDER, []service.RubbishEvent{
		{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Paper"},
		{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Glass"},
	})
	if err := gateway.Notify(notification); err != nil {
		t.Fatal(err)
	}
	if len(client.messages) != 1 || client.chatIDs[0] != 42 ||
		!strings.Contains(client.messages[0], "2026-12-25") ||
		!strings.Contains(client.messages[0], "Paper") || !strings.Contains(client.messages[0], "Glass") {
		t.Fatalf("expected a reminder to the configured user, got %v for %v", client.messages, client.chatIDs)
	}
	client.sendErr = errors.New("unavailable")
	if err := gateway.Notify(notification); err == nil {
		t.Fatal("expected Telegram delivery failure to be returned")
	}
}

func TestConfiguredReminderMessages(t *testing.T) {
	client := &fakeClient{}
	gateway := NewNotificationGateway(&Bot{client: client, userID: 42, messages: config.TelegramMessages{
		DailyReminder: "Daily: {events}", WeeklyReminder: "Weekly: {events}",
	}})
	for _, tc := range []struct {
		kind   service.TemplateType
		prefix string
	}{{service.DAILY_RUBBISH_REMINDER, "Daily: "}, {service.WEEKLY_RUBBISH_REMINDER, "Weekly: "}} {
		notification := service.NewRubbishCollectionNotification(tc.kind, []service.RubbishEvent{
			{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Paper"},
		})
		if err := gateway.Notify(notification); err != nil {
			t.Fatal(err)
		}
		message := client.messages[len(client.messages)-1]
		if !strings.HasPrefix(message, tc.prefix) || !strings.Contains(message, "Paper") {
			t.Fatalf("unexpected message %q", message)
		}
	}
}
