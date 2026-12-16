package ics

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// ReadHolidays reads a bank holiday calendar and returns distinct dates in
// order at UTC midnight. Supply one all-day VEVENT per occurrence. DTEND is
// exclusive and defaults to the next day. Canceled events are skipped.
// Timed and recurring events return an error to avoid partial counts.
func ReadHolidays(r io.Reader) ([]time.Time, error) {
	scanner := bufio.NewScanner(r)
	scanner.Split(scanContentLine)
	unfold := strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "")
	var stack []string
	var event holidayEvent
	var days []time.Time
	seen := make(map[time.Time]bool)
	started := false
	for scanner.Scan() {
		line := unfold.Replace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			return nil, errors.New("ics: expected a content line")
		}
		name, _, _ := strings.Cut(key, ";")
		switch strings.ToUpper(name) {
		case "BEGIN":
			component := strings.ToUpper(value)
			if len(stack) == 0 {
				if started || component != "VCALENDAR" {
					return nil, errors.New("ics: expected one VCALENDAR")
				}
				started = true
			}
			stack = append(stack, component)
			if len(stack) == 2 && component == "VEVENT" {
				event = holidayEvent{}
			}
		case "END":
			if len(stack) == 0 || !strings.EqualFold(stack[len(stack)-1], value) {
				return nil, fmt.Errorf("ics: unexpected END:%s", value)
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 1 && strings.EqualFold(value, "VEVENT") && !event.canceled {
				start, end, err := event.bounds()
				if err != nil {
					return nil, err
				}
				for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
					if !seen[day] {
						seen[day] = true
						days = append(days, day)
					}
				}
			}
		default:
			if len(stack) == 2 && stack[1] == "VEVENT" {
				event.property(strings.ToUpper(name), value)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if !started || len(stack) != 0 {
		return nil, errors.New("ics: missing or incomplete VCALENDAR")
	}
	slices.SortFunc(days, time.Time.Compare)
	return days, nil
}

// Keep folded lines together so a continuation cannot become a property.
func scanContentLine(data []byte, atEOF bool) (int, []byte, error) {
	for offset := 0; offset < len(data); {
		i := bytes.IndexByte(data[offset:], '\n')
		if i < 0 {
			break
		}
		offset += i + 1
		if offset < len(data) && data[offset] != ' ' && data[offset] != '\t' {
			return offset, bytes.TrimSuffix(data[:offset-1], []byte{'\r'}), nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), bytes.TrimRight(data, "\r\n"), nil
	}
	return 0, nil, nil
}

type holidayEvent struct {
	start, end          string
	canceled, recurring bool
	duration            string
}

func (e *holidayEvent) property(name, value string) {
	switch name {
	case "DTSTART":
		e.start = value
	case "DTEND":
		e.end = value
	case "DURATION":
		e.duration = value
	case "STATUS":
		e.canceled = strings.EqualFold(value, "CANCELLED") //nolint:misspell // iCalendar STATUS value.
	case "RRULE", "RDATE", "EXDATE", "RECURRENCE-ID":
		e.recurring = true
	}
}

func (e holidayEvent) bounds() (time.Time, time.Time, error) {
	if e.recurring {
		return time.Time{}, time.Time{}, errors.New("ics: expand recurring holidays into individual events before importing")
	}
	start, err := time.Parse(dateFormat, e.start)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("ics: expected all-day holiday DTSTART: %w", err)
	}
	end := start.AddDate(0, 0, 1)
	if e.duration != "" && e.duration != "P1D" {
		return time.Time{}, time.Time{}, errors.New("ics: use DTEND for multi-day holidays")
	}
	if e.end != "" {
		end, err = time.Parse(dateFormat, e.end)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("ics: expected all-day holiday DTEND: %w", err)
		}
		if !end.After(start) {
			return time.Time{}, time.Time{}, ErrEndBeforeStart
		}
	}
	return start, end, nil
}
