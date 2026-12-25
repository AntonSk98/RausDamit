package calendar

import (
	"errors"
	"raus-damit/service"
	"regexp"
	"time"
)

type NewRubbishEventCommand struct {
	City     string
	District string
	Location string
	Fraction string
	Date     string
}

func newRubbishEvent(command NewRubbishEventCommand) (*service.RubbishEvent, error) {
	re := regexp.MustCompile(`\d{2}\.\d{2}\.\d{4}`)
	dateStr := re.FindString(command.Date)

	if dateStr == "" {
		return nil, errors.New("date not found in input")
	}

	formattedDate, err := time.Parse("02.01.2006", dateStr)
	if err != nil {
		return nil, err
	}

	rubbishEvent := &service.RubbishEvent{
		City:     command.City,
		District: command.District,
		Location: command.Location,
		Fraction: command.Fraction,
		Date:     formattedDate,
	}

	return rubbishEvent, nil
}
