package calendar

import (
	"errors"
	"os"
	"path/filepath"
	"raus-damit/config"
	"raus-damit/service"
	"strings"
	"testing"
	"time"
)

var testColumns = config.CalendarColumns{
	City: "ORT", District: "ORTSTEIL", Location: "STANDORT", Fraction: "FRAKTION", Date: "TERMIN",
}

const (
	calendarHeader = "ORT,ORTSTEIL,STANDORT,FRAKTION,TERMIN\n"
	oldCalendar    = calendarHeader + "Munich,Central,Home,Paper,25.12.2026\n"
	newCalendar    = calendarHeader + "Munich,Central,Home,Glass,26.12.2026\n"
)

func calendarConfig(path string) *config.Config {
	return &config.Config{Calendar: path, CalendarColumns: testColumns}
}

func eventsOn(repo *RubbishEventRepository, day int) []service.RubbishEvent {
	date := time.Date(2026, time.December, day, 0, 0, 0, 0, time.UTC)
	return repo.FindOnDate(date)
}

func TestCalendarLoadsConfiguredColumnsInAnyOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.csv")
	csv := "TERMIN,FRAKTION,STANDORT,ORTSTEIL,ORT,extra\n25.12.2026,Paper,Home,Central,Munich,value\n"
	if err := os.WriteFile(path, []byte(csv), 0600); err != nil {
		t.Fatal(err)
	}

	events := eventsOn(NewRubbishEventRepository(calendarConfig(path)), 25)
	if len(events) != 1 || events[0].City != "Munich" || events[0].Fraction != "Paper" {
		t.Fatalf("unexpected collection events: %+v", events)
	}
}

func TestParseCalendarSupportsUTF8AndISO88591(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{
			name: "UTF-8",
			data: calendarHeader + "Munich,Central,Home,Restmüll,25.12.2026\n",
		},
		{
			name: "ISO-8859-1",
			data: calendarHeader + "Munich,Central,Home,Restm\xfc" + "ll,25.12.2026\n",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			events, err := parseCalendar(strings.NewReader(test.data), testColumns)
			if err != nil {
				t.Fatalf("parse calendar: %v", err)
			}
			if len(events) != 1 || events[0].Fraction != "Restmüll" {
				t.Fatalf("expected UTF-8 fraction Restmüll, got %+v", events)
			}
		})
	}
}

func TestMissingOrInvalidCalendarCanBeUploaded(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing string
	}{
		{name: "missing calendar"},
		{name: "invalid calendar", existing: calendarHeader + "\"unterminated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "calendar.csv")
			if tc.existing != "" {
				if err := os.WriteFile(path, []byte(tc.existing), 0600); err != nil {
					t.Fatal(err)
				}
			}
			repo := NewRubbishEventRepository(calendarConfig(path))
			if len(eventsOn(repo, 25)) != 0 {
				t.Fatal("expected no collection events")
			}
			if err := repo.Replace([]byte(oldCalendar)); err != nil {
				t.Fatalf("upload failed: %v", err)
			}
			if len(eventsOn(repo, 25)) != 1 {
				t.Fatal("uploaded calendar was not activated")
			}
		})
	}
}

func TestUploadedCalendarReplacesExistingCalendarAndSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.csv")
	if err := os.WriteFile(path, []byte(oldCalendar), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := calendarConfig(path)
	repo := NewRubbishEventRepository(cfg)
	if err := repo.Replace([]byte(newCalendar)); err != nil {
		t.Fatalf("upload failed: %v", err)
	}

	for _, current := range []*RubbishEventRepository{repo, NewRubbishEventRepository(cfg)} {
		events := eventsOn(current, 26)
		if len(eventsOn(current, 25)) != 0 || len(events) != 1 || events[0].Fraction != "Glass" {
			t.Fatalf("expected the new calendar, got %+v", events)
		}
	}
}

func TestInvalidUploadsKeepExistingCalendar(t *testing.T) {
	for _, tc := range []struct {
		name string
		csv  string
	}{
		{"missing required column", "ORT,ORTSTEIL,STANDORT,FRAKTION\nMunich,Central,Home,Paper\n"},
		{"different capitalization", "Ort,ORTSTEIL,STANDORT,FRAKTION,TERMIN\nMunich,Central,Home,Paper,25.12.2026\n"},
		{"invalid date", calendarHeader + "Munich,Central,Home,Paper,invalid\n"},
		{"malformed CSV", calendarHeader + "\"unterminated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "calendar.csv")
			if err := os.WriteFile(path, []byte(oldCalendar), 0600); err != nil {
				t.Fatal(err)
			}
			cfg := calendarConfig(path)
			repo := NewRubbishEventRepository(cfg)
			if err := repo.Replace([]byte(tc.csv)); !errors.Is(err, service.ErrInvalidCalendar) {
				t.Fatalf("expected invalid calendar error, got %v", err)
			}
			for _, current := range []*RubbishEventRepository{repo, NewRubbishEventRepository(cfg)} {
				events := eventsOn(current, 25)
				if len(events) != 1 || events[0].Fraction != "Paper" {
					t.Fatalf("existing calendar was not preserved: %+v", events)
				}
			}
		})
	}
}

func TestCalendarColumnNamesCanBeConfigured(t *testing.T) {
	columns := config.CalendarColumns{City: "city", District: "district", Location: "location", Fraction: "type", Date: "date"}
	csv := "city,district,location,type,date\nMunich,Central,Home,Paper,25.12.2026\n"
	path := filepath.Join(t.TempDir(), "calendar.csv")
	if err := os.WriteFile(path, []byte(csv), 0600); err != nil {
		t.Fatal(err)
	}
	repo := NewRubbishEventRepository(&config.Config{Calendar: path, CalendarColumns: columns})
	events := eventsOn(repo, 25)
	if len(events) != 1 || events[0].City != "Munich" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestFailedUploadKeepsCurrentReminders(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "data")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "calendar.csv")
	if err := os.WriteFile(path, []byte(oldCalendar), 0600); err != nil {
		t.Fatal(err)
	}
	repo := NewRubbishEventRepository(calendarConfig(path))
	if err := os.Rename(dir, filepath.Join(root, "unavailable")); err != nil {
		t.Fatal(err)
	}
	if err := repo.Replace([]byte(newCalendar)); err == nil {
		t.Fatal("expected the upload to report a storage error")
	}
	events := eventsOn(repo, 25)
	if len(events) != 1 || events[0].Fraction != "Paper" {
		t.Fatalf("expected current reminders to remain available, got %+v", events)
	}
}

func TestFindNextIncludesTodayAndAllFractionsOnEarliestDate(t *testing.T) {
	repo := &RubbishEventRepository{events: []service.RubbishEvent{
		{Date: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), Fraction: "Later"},
		{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Paper"},
		{Date: time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC), Fraction: "Past"},
		{Date: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), Fraction: "Glass"},
	}}
	events := repo.FindNext(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC))
	if len(events) != 2 || events[0].Fraction != "Paper" || events[1].Fraction != "Glass" {
		t.Fatalf("expected both collections today, got %+v", events)
	}
	events = repo.FindNext(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC))
	if len(events) != 1 || events[0].Fraction != "Later" {
		t.Fatalf("expected the next future collection, got %+v", events)
	}
	if events := repo.FindNext(time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)); len(events) != 0 {
		t.Fatalf("expected no future collections, got %+v", events)
	}
}
