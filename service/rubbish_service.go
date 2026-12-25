package service

import (
	"log"
	"time"
)

type RubbishEventRepository interface {
	FindOnDate(time.Time) []RubbishEvent
	FindBetween(time.Time, time.Time) []RubbishEvent
}

type RubbishEventService struct {
	rubbishEventRepository RubbishEventRepository
	timezone               string
	notificationService    *NotificationService
}

func NewRubbishEventService(notificationService *NotificationService,
	rubbishEventRepository RubbishEventRepository,
	timezone string) *RubbishEventService {

	return &RubbishEventService{rubbishEventRepository, timezone, notificationService}
}

func (service *RubbishEventService) NotifyDailyRubbishCollection() error {
	today := CalendarDate(DateNow(service.timezone))
	tomorrow := PlusDays(today, 1)
	events := service.rubbishEventRepository.FindOnDate(tomorrow)

	if len(events) == 0 {
		log.Println("📭 No rubbish collection scheduled for tomorrow.")
		return nil
	}

	notification := NewRubbishCollectionNotification(DAILY_RUBBISH_REMINDER, events)
	return service.notificationService.Notify(notification)
}

func (service *RubbishEventService) NotifyWeeklyRubbishCollection() error {
	today := CalendarDate(DateNow(service.timezone))
	nextWeek := PlusDays(today, 7)
	events := service.rubbishEventRepository.FindBetween(PlusDays(today, 1), nextWeek)

	if len(events) == 0 {
		log.Println("📭 No rubbish collection scheduled in the next 7 days.")
		return nil
	}

	notification := NewRubbishCollectionNotification(WEEKLY_RUBBISH_REMINDER, events)
	return service.notificationService.Notify(notification)
}
