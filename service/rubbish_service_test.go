package service_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"raus-damit/adapter/calendar"
	"raus-damit/adapter/email"
	"raus-damit/config"
	"raus-damit/service"
	"testing"
	"time"
)

type recordingGateway struct {
	notifications []service.RubbishCollectionNotification
	err           error
}

func (gateway *recordingGateway) Notify(notification service.RubbishCollectionNotification) error {
	gateway.notifications = append(gateway.notifications, notification)
	return gateway.err
}

func TestDailyAndWeeklyRemindersOnlyIncludeTheIntendedCollectionDates(t *testing.T) {
	cfg := &config.Config{
		Timezone: "Pacific/Auckland",
		Calendar: filepath.Join(t.TempDir(), "calendar.csv"),
		CalendarColumns: config.CalendarColumns{
			City: "city", District: "district", Location: "location", Fraction: "type", Date: "date",
		},
	}
	repo := calendar.NewRubbishEventRepository(cfg)
	today := service.CalendarDate(service.DateNow(cfg.Timezone))
	calendarData := "city,district,location,type,date\n"
	for _, day := range []int{0, 1, 7, 8} {
		calendarData += fmt.Sprintf("City,District,Home,Day%d,%s\n", day, service.PlusDays(today, day).Format("02.01.2006"))
	}
	if err := repo.Replace([]byte(calendarData)); err != nil {
		t.Fatal(err)
	}
	gateway := &recordingGateway{}
	rubbish := service.NewRubbishEventService(service.NewNotificationService(gateway), repo, cfg.Timezone)
	if err := rubbish.NotifyDailyRubbishCollection(); err != nil {
		t.Fatal(err)
	}
	if err := rubbish.NotifyWeeklyRubbishCollection(); err != nil {
		t.Fatal(err)
	}
	if len(gateway.notifications) != 2 {
		t.Fatalf("expected daily and weekly reminders, got %+v", gateway.notifications)
	}
	daily := gateway.notifications[0]
	if daily.TemplateType != service.DAILY_RUBBISH_REMINDER || len(daily.RubbishEvents) != 1 || daily.RubbishEvents[0].RubbishType != "Day1" {
		t.Fatalf("daily reminder should only include tomorrow, got %+v", daily)
	}
	weekly := gateway.notifications[1]
	if weekly.TemplateType != service.WEEKLY_RUBBISH_REMINDER || len(weekly.RubbishEvents) != 2 ||
		weekly.RubbishEvents[0].RubbishType != "Day1" || weekly.RubbishEvents[1].RubbishType != "Day7" {
		t.Fatalf("weekly reminder should include the next seven days, got %+v", weekly)
	}
}

func TestRemindersAreNotSentWhenThereAreNoCollections(t *testing.T) {
	cfg := &config.Config{Timezone: "Europe/Berlin", Calendar: filepath.Join(t.TempDir(), "missing.csv")}
	gateway := &recordingGateway{}
	rubbish := service.NewRubbishEventService(service.NewNotificationService(gateway), calendar.NewRubbishEventRepository(cfg), cfg.Timezone)
	if err := rubbish.NotifyDailyRubbishCollection(); err != nil {
		t.Fatal(err)
	}
	if err := rubbish.NotifyWeeklyRubbishCollection(); err != nil {
		t.Fatal(err)
	}
	if len(gateway.notifications) != 0 {
		t.Fatalf("expected no reminders, got %+v", gateway.notifications)
	}
}

func TestReminderReachesEveryGatewayEvenWhenOneFails(t *testing.T) {
	failure := errors.New("email unavailable")
	email := &recordingGateway{err: failure}
	telegram := &recordingGateway{}
	notifier := service.NewNotificationService(email, telegram)
	notification := service.RubbishCollectionNotification{RubbishEvents: []service.RubbishEventInfo{{RubbishType: "Paper"}}}
	err := notifier.Notify(notification)
	if !errors.Is(err, failure) || len(email.notifications) != 1 || len(telegram.notifications) != 1 {
		t.Fatalf("expected both deliveries and the email error, got %v, email %d, telegram %d", err, len(email.notifications), len(telegram.notifications))
	}
}

func TestMissingEmailTemplateDoesNotPreventTelegramDelivery(t *testing.T) {
	telegram := &recordingGateway{}
	notifier := service.NewNotificationService(email.NewEmailGateway(&config.Config{}), telegram)
	err := notifier.Notify(service.RubbishCollectionNotification{
		TemplateType:  service.DAILY_RUBBISH_REMINDER,
		RubbishEvents: []service.RubbishEventInfo{{RubbishType: "Paper"}},
	})
	if err == nil || len(telegram.notifications) != 1 {
		t.Fatalf("expected a configuration error and a Telegram reminder, got error %v and %d reminders", err, len(telegram.notifications))
	}
}

func TestCalendarDateUsesConfiguredLocalDate(t *testing.T) {
	location := service.Location("Pacific/Auckland")
	instant := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	date := service.CalendarDate(instant.In(location))
	expected := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	if !date.Equal(expected) {
		t.Fatalf("expected Auckland's calendar date %s, got %s", expected, date)
	}
}
