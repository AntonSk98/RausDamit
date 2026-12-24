package repository

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"raus-damit/config"
	"sync"
	"time"
)

type RubbishEventRepository struct {
	mu      sync.RWMutex
	events  []RubbishEvent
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

func (re *RubbishEventRepository) Find(from, to time.Time) []RubbishEvent {
	re.mu.RLock()
	defer re.mu.RUnlock()

	var inRange []RubbishEvent
	for _, event := range re.events {
		if event.isBetween(from, to) {
			inRange = append(inRange, event)
		}
	}
	if inRange == nil {
		return []RubbishEvent{}
	}
	return inRange
}

// ErrInvalidCalendar identifies CSV validation errors that can be shown to the uploader.
var ErrInvalidCalendar = errors.New("invalid calendar")

func (re *RubbishEventRepository) Replace(data []byte) error {
	events, err := parseCalendar(bytes.NewReader(data), re.columns)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidCalendar, err)
	}

	re.mu.Lock()
	defer re.mu.Unlock()

	if err := os.WriteFile(re.path, data, 0600); err != nil {
		return fmt.Errorf("write calendar file: %w", err)
	}
	re.events = events
	return nil
}
