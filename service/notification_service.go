package service

import "errors"

type NotificationGateway interface {
	Notify(RubbishCollectionNotification) error
}

type NotificationService struct {
	gateways []NotificationGateway
}

func NewNotificationService(gateways ...NotificationGateway) *NotificationService {
	return &NotificationService{gateways: gateways}
}

func (service *NotificationService) Notify(notification RubbishCollectionNotification) error {
	if len(notification.RubbishEvents) == 0 {
		return nil
	}

	results := make(chan error, len(service.gateways))
	for _, gateway := range service.gateways {
		go func(gateway NotificationGateway) {
			results <- gateway.Notify(notification)
		}(gateway)
	}
	var result error
	for range service.gateways {
		result = errors.Join(result, <-results)
	}
	return result
}
