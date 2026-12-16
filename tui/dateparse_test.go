package tui_test

import (
	"fmt"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mittwald/cli-kit/tui"
)

func ExampleParseDateTime() {
	ref := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	for _, text := range []string{"morgen 9:05", "next Fri 3pm", "24.12.", "+2w 0830"} {
		t, err := tui.ParseDateTime(text, tui.DateTime, ref)
		if err == nil {
			fmt.Println(t.Format("Mon 2006-01-02 15:04"))
		}
	}
	// Output:
	// Fri 2027-01-01 09:05
	// Fri 2027-01-01 15:00
	// Fri 2027-12-24 09:00
	// Thu 2027-01-14 08:30
}

func TestParseDateTime(t *testing.T) {
	ref := time.Date(2026, 12, 31, 23, 45, 33, 999, time.FixedZone("local", 3600))
	tests := []struct {
		mode   tui.DateTimeMode
		want   string
		inputs []string
	}{
		{tui.DateOnly, "2026-12-31", []string{"today", "heute", ".", "Do.", "TH", "thursday", "31", "31.12", "31/12/26", "20261231", "31. Dezember 26", "Dec 31, 2026"}},
		{tui.DateOnly, "2027-01-01", []string{"1", "1.1.", "1/1", "fr", "Freitag", "Fri.", "tomorrow", "MORGEN", "+1", "+1d", "in 1 day", "in 1 Tag"}},
		{tui.DateOnly, "2026-12-30", []string{"yesterday", "Gestern", "last Wed", "-1d"}},
		{tui.DateOnly, "2027-01-07", []string{"next Thu", "+1w", "in 1 Woche"}},
		{tui.DateOnly, "2027-01-31", []string{"+1mo", "31 Jan"}},
		{tui.DateOnly, "2027-03-03", []string{"3.3.", "3. März", "Mär 3", "3 maerz", "2027-3-3"}},
		{tui.DateOnly, "2028-02-29", []string{"29.2.", "29/02", "29 feb", "29.02.28"}},
		{tui.TimeOnly, "09:05:00", []string{"905", "0905", "9:05", "09:05:00", "9h05", "09*05", "9:05 AM", "9:05 Uhr"}},
		{tui.TimeOnly, "00:00:00", []string{"0", "0000", "12 am", "midnight", "mitternacht"}},
		{tui.TimeOnly, "12:00:00", []string{"12", "12 pm", "noon", "mittag"}},
		{tui.TimeOnly, "01:15:33", []string{"+90m", "in 90 minutes", "in 90 Minuten"}},
		{tui.DateTime, "2026-12-31 23:45:33", []string{"now", "jetzt", "today"}},
		{tui.DateTime, "2027-01-01 00:45:33", []string{"+1h", "in 1 hour", "in 1 Stunde"}},
		{tui.DateTime, "2026-12-31 14:30:00", []string{"2:30pm", "1430", "heute 14:30", "THU 2:30 PM", "31.12.26 um 14:30 Uhr"}},
		{tui.DateTime, "2027-01-01 09:05:00", []string{"fr 905", "2027-01-01T09:05", "20270101 0905", " tomorrow  at   9:05 AM ", "+1d 9:05", "1 Jan 2027 9:05", "2027-01-01T08:05:00Z", "2027-01-01T10:05:00+02:00"}},
		{tui.DateTime, "2027-01-14 10:11:12", []string{"+2w 10:11:12", "in 2 weeks at 10:11:12", "14.1. 10:11:12"}},
	}
	for _, tc := range tests {
		for _, s := range tc.inputs {
			got, err := tui.ParseDateTime(s, tc.mode, ref)
			layout, loc := time.DateTime, ref.Location()
			switch tc.mode {
			case tui.TimeOnly:
				layout, loc = time.TimeOnly, time.UTC
			case tui.DateOnly:
				layout = time.DateOnly
			}
			want, parseErr := time.ParseInLocation(layout, tc.want, loc)
			if err != nil || parseErr != nil || !got.Equal(want) || got.Location() != loc {
				t.Errorf("%q = %v (%v), want %v (%v)", s, got, err, want, parseErr)
			}
		}
	}
}

func TestSlashDateOrder(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		format      tui.DateFormat
		input, want string
	}{
		{tui.DateISO, "3/4/26", "2026-04-03 09:00"},
		{tui.DateDMY, "3/4/26", "2026-04-03 09:00"},
		{tui.DateMDY, "3/4/26", "2026-03-04 09:00"},
		{tui.DateMDY, "3/4 2pm", "2027-03-04 14:00"},
		{tui.DateMDY, "3.4.26", "2026-04-03 09:00"},
		{tui.DateMDY, "2026-03-04", "2026-03-04 09:00"},
	} {
		got, err := tc.format.ParseDateTime(tc.input, tui.DateTime, ref)
		if err != nil || got.Format("2006-01-02 15:04") != tc.want {
			t.Errorf("%s %q = %v (%v), want %s", tc.format, tc.input, got, err, tc.want)
		}
	}
	for _, input := range []string{"2/29/2026", "13/2/26", "04/31", "12/31.26"} {
		if _, err := tui.DateMDY.ParseDateTime(input, tui.DateOnly, ref); err == nil {
			t.Errorf("accepted invalid month-first date %q", input)
		}
	}
}

func TestDateTimeInvalid(t *testing.T) {
	for mode, texts := range map[tui.DateTimeMode][]string{
		tui.DateOnly: {"", "0", "32", "29.2.23", "31/4", "30.2.", "30/12.26", "1.1.1", "1.1.-1", "0000-01-01", "25:30", "10pm", "now", "fr 14:30", "+3h"},
		tui.TimeOnly: {"", "24", "25:01", "23:60", "12:00:60", "12:1", "10:+5", "-1:00", "23pm", "0am", "12345", "111x", "20260101", "yesterday", "+1w", "in 1 Woche"},
		tui.DateTime: {"", "2026-02-29", "29 Feb 2023", "Thu 24:00", "next last Friday", "Feb 30 9am", "tomorrow 0060", "-999999y", "2026-01-15T12:15:90"},
	} {
		for _, s := range texts {
			if got, err := tui.ParseDateTime(s, mode, time.Now()); err == nil {
				t.Errorf("mode %d accepted %q as %v", mode, s, got)
			}
		}
	}
}

func TestDateTimeDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	ref := time.Date(2026, 3, 28, 12, 30, 0, 0, loc)
	if _, err := tui.ParseDateTime("tomorrow 02:30", tui.DateTime, ref); err == nil {
		t.Fatal("accepted nonexistent local time")
	}
	d := tui.NewDateTimeInput(tui.DateTime, ref)
	h := tui.NewHeadless(tui.New(d), 60, 10)
	h.Press("up")
	if got := d.Value(); got.Hour() != 12 || got.Sub(ref) != 23*time.Hour {
		t.Errorf("day step at DST = %v", got)
	}
	d.SetValue(ref.Add(-10 * time.Hour))
	h.Press("up")
	if d.Err() == nil {
		t.Error("adjustment silently changed a nonexistent time")
	}
	h.Press("esc", "right", "up")
	if got := d.Value(); got.Hour() != 3 || got.Day() != 28 {
		t.Errorf("revert, adjust = %v", got)
	}
}

func TestDateOnlyMidnightGap(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	ref := time.Date(2026, 9, 6, 12, 0, 0, 0, loc)
	got, err := tui.ParseDateTime("tomorrow", tui.DateOnly, ref)
	want := time.Date(2026, 9, 7, 0, 0, 0, 0, loc)
	if err != nil || !got.Equal(want) || got.Location() != loc {
		t.Errorf("tomorrow = %v (%v), want %v", got, err, want)
	}
	if got, err := tui.ParseDateTime("today", tui.DateOnly, ref); err == nil {
		t.Errorf("accepted missing midnight as %v", got)
	}
}

func FuzzParseDateTime(f *testing.F) {
	for _, s := range []string{"3.12.26", "9:00", "fr 1700", "29 feb 2100", "+1mo", "-30m", "7. März 2028 12:45 pm"} {
		f.Add(s)
	}
	ref := time.Date(2099, 12, 31, 23, 59, 0, 0, time.UTC)
	forMode := []string{time.DateTime, time.DateOnly, time.TimeOnly}
	f.Fuzz(func(t *testing.T, s string) {
		for i, layout := range forMode {
			mode := tui.DateTimeMode(i)
			if got, err := tui.ParseDateTime(s, mode, ref); err == nil {
				round, err := tui.ParseDateTime(got.Format(layout), mode, ref)
				if err != nil || !round.Equal(got) {
					t.Fatalf("%q = %v, round trip = %v (%v)", s, got, round, err)
				}
			}
		}
	})
}
