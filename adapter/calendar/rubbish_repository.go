package calendar

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"raus-damit/config"
	"raus-damit/service"
	"sync"
	"time"
)

type RubbishEventRepository struct {
	mu      sync.RWMutex
	events  []service.RubbishEvent
	path    string
	columns config.CalendarColumns
}

func NewRubbishEventRepository(cfg *config.Config) *RubbishEventRepository {
	repo := &RubbishEventRepository{path: cfg.Calendar, columns: cfg.CalendarColumns}

	file, err := os.Open(cfg.Calendar)
	if errors.Is(err, os.ErrNotExist) {
		log.Printf("Warning: calendar file %q not found; starting without a calendar", cfg.Calendar)
		return repo
	}
	if err != nil {
		log.Fatalf("open calendar %q: %v", cfg.Calendar, err)
	}
	defer file.Close()

	repo.events, err = parseCalendar(file, cfg.CalendarColumns)
	if err != nil {
		log.Printf("Warning: cannot read calendar %q; starting without a calendar: %v", cfg.Calendar, err)
		return repo
	}
	return repo
}

func (re *RubbishEventRepository) FindOnDate(date time.Time) []service.RubbishEvent {
	return re.FindBetween(date, date)
}

func (re *RubbishEventRepository) FindBetween(from, to time.Time) []service.RubbishEvent {
	re.mu.RLock()
	defer re.mu.RUnlock()

	var inRange []service.RubbishEvent
	for _, event := range re.events {
		if !event.Date.Before(from) && !event.Date.After(to) {
			inRange = append(inRange, event)
		}
	}
	if inRange == nil {
		return []service.RubbishEvent{}
	}
	return inRange
}

// FindNext returns all collections on the earliest date on or after from.
func (re *RubbishEventRepository) FindNext(from time.Time) []service.RubbishEvent {
	re.mu.RLock()
	defer re.mu.RUnlock()

	var next []service.RubbishEvent
	for _, event := range re.events {
		if event.Date.Before(from) {
			continue
		}
		if len(next) == 0 || event.Date.Before(next[0].Date) {
			next = []service.RubbishEvent{event}
		} else if event.Date.Equal(next[0].Date) {
			next = append(next, event)
		}
	}
	return next
}

func (re *RubbishEventRepository) Replace(data []byte) error {
	events, err := parseCalendar(bytes.NewReader(data), re.columns)
	if err != nil {
		return fmt.Errorf("%w: %v", service.ErrInvalidCalendar, err)
	}

	re.mu.Lock()
	defer re.mu.Unlock()

	if err := os.WriteFile(re.path, data, 0600); err != nil {
		return fmt.Errorf("write calendar file: %w", err)
	}
	re.events = events
	return nil
}
