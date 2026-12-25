package main

import (
	"errors"
	"raus-damit/service"
	"testing"
	"time"

	"github.com/robfig/cron/v3"
)

type testGateway struct {
	attempts int
	failures int
}

func (gateway *testGateway) Notify(service.RubbishCollectionNotification) error {
	gateway.attempts++
	if gateway.attempts <= gateway.failures {
		return errors.New("temporary failure")
	}
	return nil
}

func TestDailyReminderRunsOnceAt18AndWeeklyReminderRemainsOnSunday(t *testing.T) {
	scheduler := cron.New(cron.WithSeconds(), cron.WithLocation(time.UTC))
	if err := scheduleNotifications(scheduler, func() error { return nil }, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	entries := scheduler.Entries()
	if len(entries) != 2 {
		t.Fatalf("expected only daily and weekly jobs, got %d", len(entries))
	}
	sunday := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	if next := entries[0].Schedule.Next(sunday); !next.Equal(time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected daily reminder at 18:00, got %s", next)
	}
	if next := entries[0].Schedule.Next(time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)); !next.Equal(time.Date(2026, 12, 28, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected the next daily reminder the following day at 18:00, got %s", next)
	}
	if next := entries[1].Schedule.Next(sunday); !next.Equal(time.Date(2027, 1, 3, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected next weekly reminder on Sunday at 08:00, got %s", next)
	}
}

func TestOnlyFailedNotificationGatewayIsRetried(t *testing.T) {
	email := &testGateway{failures: 1}
	telegram := &testGateway{}
	retry := func(_ string, task func() error) error {
		if err := task(); err != nil {
			return task()
		}
		return nil
	}
	notifier := service.NewNotificationService(
		retryingGateway{name: "email", gateway: email, retry: retry},
		retryingGateway{name: "Telegram", gateway: telegram, retry: retry},
	)
	err := notifier.Notify(service.RubbishCollectionNotification{RubbishEvents: []service.RubbishEventInfo{{RubbishType: "Paper"}}})
	if err != nil || email.attempts != 2 || telegram.attempts != 1 {
		t.Fatalf("expected only email to be retried, got error %v and attempts email=%d telegram=%d", err, email.attempts, telegram.attempts)
	}
}
