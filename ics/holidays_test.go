package ics

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReadHolidays(t *testing.T) {
	day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	input := render(t, Calendar{Events: []Event{
		{UID: "later", AllDay: true, Start: day.AddDate(0, 0, 1)},
		{UID: "both", AllDay: true, Start: day, End: day.AddDate(0, 0, 2)},
	}})
	days, err := ReadHolidays(strings.NewReader(input))
	if err != nil || !slices.Equal(days, []time.Time{day, day.AddDate(0, 0, 1)}) {
		t.Fatalf("read %v, %v", days, err)
	}

	input = "\uFEFFBEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART;VALUE=DATE:2026\n 1224\nDURATION:P1D\nBEGIN:VALARM\nDURATION:PT5M\nEND:VALARM\nEND:VEVENT\n" +
		"BEGIN:VEVENT\nDTSTART:20261225\nSTATUS:CANCELLED\nEND:VEVENT\nEND:VCALENDAR" //nolint:misspell // iCalendar STATUS value.
	days, err = ReadHolidays(strings.NewReader(input))
	if err != nil || !slices.Equal(days, []time.Time{day}) {
		t.Fatalf("read %v, %v", days, err)
	}
}

func TestReadHolidaysRejectsIncompleteCounts(t *testing.T) {
	for _, event := range []string{
		"DTSTART:20261225T090000Z",
		"DTSTART:20261225\nRRULE:FREQ=YEARLY",
		"DTSTART:20261225\nDTEND:20261225",
		"DTSTART:20260230",
		"SUMMARY:missing date",
	} {
		input := "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20260101\nEND:VEVENT\nBEGIN:VEVENT\n" + event + "\nEND:VEVENT\nEND:VCALENDAR"
		if days, err := ReadHolidays(strings.NewReader(input)); err == nil || days != nil {
			t.Errorf("accepted %q: %v, %v", event, days, err)
		}
	}
}
