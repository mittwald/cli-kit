package tui_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/tui"
)

func TestDateFormats(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	for _, tc := range []struct {
		format tui.DateFormat
		date   string
		next   string
	}{
		{tui.DateISO, "2026-12-31", "2027-01-01"},
		{tui.DateDMY, "31.12.2026", "01.01.2027"},
		{tui.DateMDY, "12/31/2026", "01/01/2027"},
	} {
		t.Run(string(tc.format), func(t *testing.T) {
			field := tui.NewDateTimeInput(tui.DateTime, ref).SetDateFormat(tc.format)
			h := tui.NewHeadless(tui.New(tui.VBox(tui.Fit(field))), 50, 12)
			want := func(s string) {
				t.Helper()
				if !strings.Contains(h.Screen(), s) {
					t.Fatalf("missing %q:\n%s", s, h.Screen())
				}
			}
			want(tc.date + "  09:15")
			h.Press("up")
			want(tc.next + "  09:15")
			h.Paste(tc.date + " 13:30:45")
			want("→ " + tc.date + "  13:30:45")
			h.Press("enter", "end", "up")
			want(tc.date + "  13:30:46")
			h.Click(1+strings.Index(tc.date, "2026"), 0)
			h.Press("up")
			if field.Value().Year() != 2027 {
				t.Fatal(h.Screen())
			}
			h.Click(1+strings.Index(tc.date, "12"), 0)
			h.Press("up", "up")
			if got := field.Value().Format(time.DateOnly); got != "2028-02-29" {
				t.Fatalf("month steps = %s", got)
			}
			h.Press("f2")
			if tc.format == tui.DateMDY {
				want("Tuesday, February 29, 2028")
			} else {
				want("Tuesday, 29 February 2028")
			}
			h.Press("right", "enter")
			if got := field.Value().Format(time.DateTime); got != "2028-03-01 13:30:46" {
				t.Fatal(h.Screen())
			}
			cal := tui.NewCalendar(tui.CalendarLine, ref).SetDateFormat(tc.format)
			if line := tui.NewHeadless(tui.New(cal), 14, 1).Screen(); !strings.Contains(line, tc.date) {
				t.Fatal(line)
			}
		})
	}
}

func TestDateFormatNavigation(t *testing.T) {
	ref := time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC)
	field := tui.NewDateTimeInput(tui.DateOnly, ref).SetDateFormat(tui.DateDMY)
	h := tui.NewHeadless(tui.New(field), 36, 1)
	h.Press("right", "up", "right", "up")
	if !strings.Contains(h.Screen(), "28.02.2025") {
		t.Fatal(h.Screen())
	}
	field.SetDateFormat(tui.DateMDY)
	h.Press("down", "left", "up")
	if !strings.Contains(h.Screen(), "03/01/2024") {
		t.Fatal(h.Screen())
	}
	h.Press("home", "up", "end", "up")
	if !strings.Contains(h.Screen(), "04/01/2025") {
		t.Fatal(h.Screen())
	}
	h.Paste("3/4/26")
	if field.Value().Month() != time.March {
		t.Fatal(h.Screen())
	}
	field.SetDateFormat(tui.DateDMY)
	h.Press("enter")
	if !strings.Contains(h.Screen(), "03.04.2026") {
		t.Fatal(h.Screen())
	}
}

func TestDateTimeParts(t *testing.T) {
	ref := time.Date(2024, 1, 31, 23, 59, 0, 0, time.UTC)
	field := tui.NewDateTimeInput(tui.DateTime, ref)
	app := tui.New(tui.NewForm().Add("When", field).Add("Name", tui.NewInput()))
	h := tui.NewHeadless(app, 50, 12)
	step := func(want string, keys ...string) {
		t.Helper()
		h.Press(keys...)
		if got := field.Value().Format(time.DateTime); got != want || app.Focused() != field {
			t.Errorf("%v = %s, want %s\n%s", keys, got, want, h.Screen())
		}
	}
	step("2024-02-29 23:59:00", "left", "up")
	step("2024-03-31 23:59:00", "up")
	step("2025-02-28 23:59:00", "down", "left", "up")
	step("2024-02-29 23:59:00", "down")
	step("2024-03-01 23:59:00", "right", "right", "up")
	step("2024-03-02 00:59:00", "right", "up")
	step("2024-03-02 01:00:00", "right", "up")
	step("2024-02-02 01:00:00", "pgup")
	step("2025-02-02 01:00:00", "shift+pgdown")
	h.Paste("9:05:10")
	step("2025-02-02 09:05:10", "enter")
	step("2025-02-02 09:05:09", "end", "down")
	h.Type("tomorrow")
	step("2024-02-01 09:05:09", "enter")
	h.Type("now")
	step("2024-01-31 23:59:00", "enter")
}

func TestDateTimeTabCompletion(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)
	field := tui.NewDateTimeInput(tui.DateTime, ref).SetDateFormat(tui.DateDMY)
	field.OnSubmit = func(time.Time) { t.Error("Tab submitted the field") }
	next := tui.NewInput()
	app := tui.New(tui.NewForm().Add("When", field).Add("Name", next))
	h := tui.NewHeadless(app, 60, 6)
	h.Type("tomor")
	h.Press("tab")
	if app.Focused() != field || !field.Editing() || !strings.Contains(h.Screen(), "tomor") {
		t.Fatalf("Tab lost incomplete text:\n%s", h.Screen())
	}
	h.Type("row 2pm")
	h.Press("tab")
	if app.Focused() != field || field.Editing() || !strings.Contains(h.Screen(), "01.01.2027  14:00") {
		t.Fatalf("first Tab did not complete in place:\n%s", h.Screen())
	}
	h.Press("up", "tab")
	if field.Value().Day() != 2 || app.Focused() != next {
		t.Fatalf("expected day adjustment and focus on Name:\n%s", h.Screen())
	}
	h.Press("shift+tab")
	h.Paste("3pm")
	h.Press("shift+tab")
	if app.Focused() != next || field.Editing() || field.Value().Hour() != 15 {
		t.Fatalf("Shift+Tab did not move backward:\n%s", h.Screen())
	}
}

func TestDateTimeEditing(t *testing.T) {
	ref := time.Date(2026, 1, 1, 23, 59, 0, 0, time.UTC)
	field := tui.NewDateTimeInput(tui.TimeOnly, ref)
	var changed, submitted time.Time
	field.OnChange = func(v time.Time) { changed = v }
	field.OnSubmit = func(v time.Time) { submitted = v }
	field.Validate = func(v time.Time) error {
		if v.Hour() == 8 {
			return errors.New("too early")
		}
		return nil
	}
	form := tui.NewForm().Add("At", field)
	saved := false
	form.OnSubmit = func() { saved = true }
	app := tui.New(form)
	h := tui.NewHeadless(app, 40, 5)
	h.Press("up", "f2")
	if got := field.Value().Format(time.TimeOnly); got != "00:00:00" || app.Layers() != 0 {
		t.Fatalf("time-only wrap = %s, layers = %d", got, app.Layers())
	}
	h.Type("8:15")
	h.Press("ctrl+s", "enter")
	if saved || !submitted.IsZero() || !strings.Contains(h.Screen(), "too early") {
		t.Fatal(h.Screen())
	}
	h.Press("ctrl+u")
	h.Paste("9:5")
	h.Press("ctrl+s")
	if field.Err() == nil || saved {
		t.Fatal("bad clock submitted")
	}
	h.Press("left", "0")
	if field.Err() != nil || !strings.Contains(h.Screen(), "→ 09:05") || changed.Hour() != 9 {
		t.Fatal(h.Screen())
	}
	h.Press("enter", "ctrl+s")
	if !saved || !submitted.Equal(changed) || submitted.Minute() != 5 {
		t.Fatal("valid edit not submitted")
	}
	h.Press("backspace", "esc")
	if !field.Value().Equal(submitted) {
		t.Error("Esc failed to restore clock")
	}
	field.SetValue(ref)
	if !submitted.Equal(changed) {
		t.Error("SetValue notified listener")
	}
	h.Resize(3, 1)
	h.Type("1:01 pm")
	h.Press("tab")
	if field.Value().Hour() != 13 {
		t.Fatal(h.Screen())
	}
}

func TestCalendarViewsAndMoves(t *testing.T) {
	ref := time.Date(2024, 1, 31, 12, 0, 0, 0, time.UTC)
	cal := tui.NewCalendar(tui.CalendarTwoMonths, ref)
	h := tui.NewHeadless(tui.New(cal), 72, 20)
	want := func(value string, parts ...string) {
		t.Helper()
		if got := cal.Value().Format(time.DateOnly); got != value {
			t.Fatalf("got %s, want %s", got, value)
		}
		for _, p := range parts {
			if !strings.Contains(h.Screen(), p) {
				t.Fatalf("missing %q:\n%s", p, h.Screen())
			}
		}
	}
	want("2024-01-31", "January 2024", "February 2024", "Wednesday, 31 January 2024")
	h.Press("right")
	want("2024-02-01", "January 2024", "February 2024", "Thursday, 1 February 2024")
	h.Press("left", "pgdown", "shift+pgdown")
	want("2025-02-28", "Friday, 28 February 2025")
	h.Press("shift+pgup", "pgdown")
	want("2024-03-31", "Sunday, 31 March 2024")
	h.Press("home", "up")
	want("2024-03-18", "Monday, 18 March 2024")
	h.Press("down", "end")
	want("2024-03-31", "Sunday, 31 March 2024")
	h.Press("t")
	h.Resize(34, 17)
	want("2024-01-31", "January 2024", "February 2024")
	if !strings.Contains(h.Lines()[8], "February") {
		t.Fatal("months did not stack")
	}
	h.Press("f3")
	if strings.Contains(h.Screen(), "February") {
		t.Fatal(h.Screen())
	}
	h.Press("f3")
	want("2024-01-31", "Wednesday, 31 January 2024", " 1", " 4")
	if strings.Count(h.Screen(), "\n") != 3 {
		t.Fatal(h.Screen())
	}
	h.Press("f3")
	h.Resize(70, 1)
	want("2024-01-31", "We 31", "Th  1")
	h.Resize(14, 1)
	want("2024-01-31", "2024-01-31")
	h.Resize(1, 1)
	h.Press("f3", "left")
	if cal.View() != tui.CalendarTwoMonths {
		t.Fatalf("cycle ended at %v", cal.View())
	}
}

func TestCalendarModifiedDown(t *testing.T) {
	for _, mode := range []tui.DateTimeMode{tui.DateOnly, tui.DateTime, tui.TimeOnly} {
		field := tui.NewDateTimeInput(mode, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC))
		app := tui.New(tui.VBox(tui.Fit(field)))
		h := tui.NewHeadless(app, 60, 12)
		for _, seq := range []string{"\x1b[1;3B", "\x1b[1;2B", "\x1b[1;5B"} { // Alt, Shift, Ctrl.
			h.Feed(seq)
			if opened := app.Layers() == 1; opened != (mode != tui.TimeOnly) {
				t.Fatalf("mode %d, %q: calendar open = %t", mode, seq, opened)
			}
			h.Press("esc")
		}
	}
}

func TestCalendarMidnightGap(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	ref := time.Date(2026, 9, 5, 12, 0, 0, 0, loc)
	want := ref.AddDate(0, 0, 1)
	field := tui.NewDateTimeInput(tui.DateTime, ref)
	app := tui.New(tui.VBox(tui.Fit(field)))
	h := tui.NewHeadless(app, 80, 14)
	h.Press("f2", "right")
	if got := app.Focused().(*tui.Calendar).Value(); got.Day() != 6 {
		t.Errorf("selected day = %v", got)
	}
	h.Press("enter")
	if got := field.Value(); !got.Equal(want) {
		t.Errorf("selected %v, want %v", got, want)
	}
	r := tui.NewDateTimeRangeInput(tui.DateTime, ref)
	h = tui.NewHeadless(tui.New(tui.VBox(tui.Fit(r))), 80, 14)
	h.Press("f2", "right", "space", "right", "enter")
	if a, b := r.Value(); !a.Equal(want) || !b.Equal(want.AddDate(0, 0, 1)) {
		t.Errorf("selected range = %v..%v", a, b)
	}
	date := tui.NewDateTimeInput(tui.DateOnly, ref)
	h = tui.NewHeadless(tui.New(date), 40, 12)
	h.Press("f2", "right", "enter")
	if date.Err() == nil || !strings.Contains(h.Screen(), "2026-09-06") {
		t.Fatalf("missing midnight should be editable: %s", h.Screen())
	}
	h.Press("esc")
	if date.Value().Day() != 5 {
		t.Fatal(date.Value())
	}
}

func TestCalendarFitsBesideField(t *testing.T) {
	root := tui.NewDateTimeInput(tui.DateOnly, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)).SetCalendar(tui.CalendarTwoMonths)
	screen := tui.NewHeadless(tui.New(root), 40, 20)
	screen.Press("f2")
	if !strings.Contains(screen.Lines()[1], "December 2026") || !strings.Contains(screen.Lines()[9], "January 2027") {
		t.Fatalf("root field lost its stacked calendar:\n%s", screen.Screen())
	}
	for _, row := range []int{9, 12} {
		field := tui.NewDateTimeInput(tui.DateOnly, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)).SetCalendar(tui.CalendarTwoMonths)
		app := tui.New(tui.VBox(tui.Fixed(row, tui.Spacer{}), tui.Fit(field)))
		h := tui.NewHeadless(app, 40, 20)
		h.Press("f2")
		header := row + 1
		if row == 12 {
			header = row - 9
		}
		if !strings.Contains(h.Lines()[row], "2026-12-14") || !strings.Contains(h.Lines()[header], "December 2026") {
			t.Errorf("field on row %d:\n%s", row, h.Screen())
		}
	}
}

func TestCalendarDropdown(t *testing.T) {
	ref := time.Date(2026, 12, 31, 11, 45, 0, 0, time.UTC)
	field := tui.NewDateTimeInput(tui.DateTime, ref).SetCalendar(tui.CalendarTwoMonths)
	app := tui.New(tui.VBox(tui.Grow(tui.Spacer{}), tui.Fit(field)))
	h := tui.NewHeadless(app, 80, 15)
	h.Type("tomorrow 5pm")
	h.Feed("\x1bOQ")
	if app.Layers() != 1 || !strings.Contains(h.Lines()[5], "January 2027") {
		t.Fatalf("popup above field:\n%s", h.Screen())
	}
	h.Press("pgdown", "esc")
	if !strings.Contains(h.Screen(), "tomorrow 5pm") || app.Focused() != field {
		t.Fatal(h.Screen())
	}
	h.Press("alt+down", "right", "enter")
	if got := field.Value().Format(time.DateTime); got != "2027-01-02 17:00:00" {
		t.Fatalf("selected %s", got)
	}
	h.Click(79, 14)
	h.Wheel(5, 8, 1)
	// February starts on Monday in the right grid. Click Wednesday.
	h.Click(strings.LastIndex(h.Lines()[7], "3"), 7)
	if app.Layers() != 0 || field.Value().Format(time.DateOnly) != "2027-02-03" {
		t.Fatal(h.Screen())
	}
	h.Press("space", "f3", "f3", "f3", "esc", "f2")
	if !strings.Contains(h.Lines()[13], "We  3") {
		t.Fatalf("did not remember line view:\n%s", h.Screen())
	}
	h.Press("esc")
	field.SetDisabled(true)
	h.Click(79, 14)
	if app.Layers() != 0 {
		t.Error("disabled field opened")
	}
}
