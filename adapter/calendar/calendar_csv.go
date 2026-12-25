package calendar

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"raus-damit/config"
	"raus-damit/service"
	"strings"
	"unicode/utf8"
)

func columnNames(columns config.CalendarColumns) []string {
	return []string{columns.City, columns.District, columns.Location, columns.Fraction, columns.Date}
}

// decodeCalendarCSV accepts UTF-8 and falls back to ISO-8859-1 for legacy exports.
func decodeCalendarCSV(data []byte) []byte {
	if utf8.Valid(data) {
		return data
	}

	var converted strings.Builder
	converted.Grow(len(data))
	for _, b := range data {
		converted.WriteRune(rune(b))
	}
	return []byte(converted.String())
}

func findColumnIndexes(header []string, columns config.CalendarColumns) (map[string]int, error) {
	indices := make(map[string]int, len(header))
	for i, name := range header {
		indices[name] = i
	}
	for _, name := range columnNames(columns) {
		if _, ok := indices[name]; !ok {
			return nil, fmt.Errorf("missing required CSV column %q", name)
		}
	}
	return indices, nil
}

func parseCalendarRow(record []string, indices map[string]int, columns config.CalendarColumns) (*service.RubbishEvent, error) {
	return newRubbishEvent(NewRubbishEventCommand{
		City:     record[indices[columns.City]],
		District: record[indices[columns.District]],
		Location: record[indices[columns.Location]],
		Fraction: record[indices[columns.Fraction]],
		Date:     record[indices[columns.Date]],
	})
}

func parseCalendar(input io.Reader, columns config.CalendarColumns) ([]service.RubbishEvent, error) {
	data, err := io.ReadAll(input)
	if err != nil {
		return nil, fmt.Errorf("read CSV: %w", err)
	}
	data = decodeCalendarCSV(data)

	reader := csv.NewReader(bytes.NewReader(data))
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read CSV header: %w", err)
	}
	indices, err := findColumnIndexes(header, columns)
	if err != nil {
		return nil, err
	}

	var events []service.RubbishEvent
	for row := 2; ; row++ {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read CSV row %d: %w", row, err)
		}
		event, err := parseCalendarRow(record, indices, columns)
		if err != nil {
			return nil, fmt.Errorf("invalid CSV row %d: %w", row, err)
		}
		events = append(events, *event)
	}
	return events, nil
}
