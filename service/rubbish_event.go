package service

import (
	"errors"
	"time"
)

type RubbishEvent struct {
	City     string
	District string
	Location string
	Fraction string
	Date     time.Time
}

// ErrInvalidCalendar identifies calendar validation errors that can be shown to the uploader.
var ErrInvalidCalendar = errors.New("invalid calendar")
