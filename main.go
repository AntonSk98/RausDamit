package main

import (
	"context"
	"log"
	"os"
	"raus-damit/adapter/calendar"
	"raus-damit/adapter/email"
	"raus-damit/adapter/telegram"
	"raus-damit/config"
	"raus-damit/service"
	"time"

	"github.com/avast/retry-go"
	"github.com/robfig/cron/v3"
)

func main() {
	configuration := config.LoadConfig(os.Getenv("CONFIG_PATH"))
	rubbishEventRepository := calendar.NewRubbishEventRepository(configuration)
	telegramBot, err := telegram.New(configuration.Telegram, rubbishEventRepository, configuration.Timezone)
	if err != nil {
		log.Fatal(err)
	}
	notificationService := service.NewNotificationService(
		retryingGateway{name: "email", gateway: email.NewEmailGateway(configuration), retry: retriable},
		retryingGateway{name: "Telegram", gateway: telegram.NewNotificationGateway(telegramBot), retry: retriable},
	)
	rubbishEventService := service.NewRubbishEventService(notificationService, rubbishEventRepository, configuration.Timezone)

	cronScheduler := cron.New(
		cron.WithSeconds(),
		cron.WithLocation(service.Location(configuration.Timezone)),
	)

	if err := scheduleNotifications(cronScheduler, rubbishEventService.NotifyDailyRubbishCollection, rubbishEventService.NotifyWeeklyRubbishCollection); err != nil {
		log.Fatal(err)
	}

	cronScheduler.Start()

	telegramBot.Start(context.Background())
}

func scheduleNotifications(scheduler *cron.Cron, daily, weekly func() error) error {
	if _, err := scheduler.AddFunc("0 0 18 * * *", func() {
		if err := daily(); err != nil {
			log.Printf("Daily notification failed: %v", err)
		}
	}); err != nil {
		return err
	}
	_, err := scheduler.AddFunc("0 0 8 * * 0", func() {
		if err := weekly(); err != nil {
			log.Printf("Weekly notification failed: %v", err)
		}
	})
	return err
}

type retryingGateway struct {
	name    string
	gateway service.NotificationGateway
	retry   func(string, func() error) error
}

func (gateway retryingGateway) Notify(notification service.RubbishCollectionNotification) error {
	return gateway.retry(gateway.name, func() error { return gateway.gateway.Notify(notification) })
}

func retriable(taskID string, task func() error) error {
	return retry.Do(
		task,
		retry.Attempts(20),
		retry.Delay(5*time.Minute),
		retry.OnRetry(func(n uint, err error) {
			log.Printf("Retry #%d of '%s()' due to error: %v", n+1, taskID, err)
		}),
	)
}
