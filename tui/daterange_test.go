package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

func TestDateTimeRangeEntry(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	for _, tc := range []struct {
		mode             DateTimeMode
		format           DateFormat
		text, start, end string
	}{
		{DateOnly, DateDMY, "31.12.26..+2d", "2026-12-31 00:00", "2027-01-02 00:00"},
		{DateOnly, DateMDY, "12/31/26 to 1/2/27", "2026-12-31 00:00", "2027-01-02 00:00"},
		{DateOnly, DateISO, "Mon..Fri", "2027-01-04 00:00", "2027-01-08 00:00"},
		{DateOnly, DateISO, "Mon-Fri", "2027-01-04 00:00", "2027-01-08 00:00"},
		{DateOnly, DateISO, "2026-12-31-2027-01-03", "2026-12-31 00:00", "2027-01-03 00:00"},
		{DateOnly, DateDMY, "31.12.26-2.1.27", "2026-12-31 00:00", "2027-01-02 00:00"},
		{DateOnly, DateMDY, "12/31/26-1/2/27", "2026-12-31 00:00", "2027-01-02 00:00"},
		{DateOnly, DateISO, "-2d-today", "2026-12-29 00:00", "2026-12-31 00:00"},
		{TimeOnly, DateISO, "2:30 pm..+90m", "0000-01-01 14:30", "0000-01-01 16:00"},
		{TimeOnly, DateISO, "0900 - 1730", "0000-01-01 09:00", "0000-01-01 17:30"},
		{TimeOnly, DateISO, "0900-1730", "0000-01-01 09:00", "0000-01-01 17:30"},
		{TimeOnly, DateISO, "9am-5pm", "0000-01-01 09:00", "0000-01-01 17:00"},
		{TimeOnly, DateISO, "9-17", "0000-01-01 09:00", "0000-01-01 17:00"},
		{DateTime, DateISO, "tomorrow 9am-11am", "2027-01-01 09:00", "2027-01-01 11:00"},
		{DateTime, DateISO, "0900-1730", "2026-12-31 09:00", "2026-12-31 17:30"},
		{DateTime, DateISO, "2026-12-31 09:00-17:30", "2026-12-31 09:00", "2026-12-31 17:30"},
		{DateTime, DateISO, "2026-12-31T09:00:00-05:00-+2h", "2026-12-31 14:00", "2026-12-31 16:00"},
		{DateTime, DateISO, "tomorrow 9am..11am", "2027-01-01 09:00", "2027-01-01 11:00"},
		{DateTime, DateISO, "Fri 23:30..+2h", "2027-01-01 23:30", "2027-01-02 01:30"},
	} {
		t.Run(tc.text, func(t *testing.T) {
			for _, paste := range []bool{false, true} {
				r := NewDateTimeRangeInput(tc.mode, ref).SetDateFormat(tc.format)
				app := New(r)
				h := NewHeadless(app, 70, 12)
				if paste {
					h.Paste(tc.text)
				} else {
					h.Type(tc.text)
				}
				h.Press("tab")
				start, end := r.Value()
				if r.Err() != nil || r.Editing() || app.Focused() != r.end || start.Format("2006-01-02 15:04") != tc.start || end.Format("2006-01-02 15:04") != tc.end {
					t.Fatalf("paste %t got %v..%v (%v)\n%s", paste, start, end, r.Err(), h.Screen())
				}
			}
		})
	}
}

func TestCancelRangePair(t *testing.T) {
	start := time.Date(0, 1, 1, 9, 0, 0, 0, time.UTC)
	end := start.Add(8 * time.Hour)
	for _, text := range []string{"10am..invalid", "10am..+2h", "10am-"} {
		r := NewDateTimeRangeInput(TimeOnly, start)
		r.SetValue(start, end)
		h := NewHeadless(New(r), 70, 5)
		h.Paste(text)
		h.Press("esc")
		if a, b := r.Value(); !a.Equal(start) || !b.Equal(end) || r.Editing() || r.Err() != nil {
			t.Errorf("cancel %q restored %v..%v (%v)", text, a, b, r.Err())
		}
	}
}

func TestRangeClockOffsetDay(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	for _, text := range []string{"9am..+25h", "9am..-12h", "9am..in 24 hours", "11pm..+60m"} {
		r := NewDateTimeRangeInput(TimeOnly, ref)
		r.OnSubmit = func(time.Time, time.Time) { t.Errorf("submitted %q", text) }
		h := NewHeadless(New(r), 70, 5)
		h.Paste(text)
		h.Press("tab", "enter")
		if r.Err() == nil {
			t.Errorf("accepted %q", text)
		}
	}
	if got, err := ParseDateTime("+25h", TimeOnly, ref); err != nil || got.Hour() != 10 || got.Day() != 1 {
		t.Errorf("standalone clock = %v (%v)", got, err)
	}
}

func TestRangeRelativeEndFollowsStart(t *testing.T) {
	r := NewDateTimeRangeInput(TimeOnly, time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC))
	var submitted time.Time
	r.OnSubmit = func(_, end time.Time) { submitted = end }
	h := NewHeadless(New(r), 70, 5)
	h.Paste("9am..+3h")
	h.Click(1, 0)
	h.Press("up")
	if a, b := r.Value(); a.Hour() != 10 || b.Hour() != 13 || !strings.Contains(h.Screen(), "→ 13:00") {
		t.Fatalf("stale preview %v..%v\n%s", a, b, h.Screen())
	}
	h.Press("enter", "enter")
	if submitted.Hour() != 13 {
		t.Fatalf("submitted %v", submitted)
	}
	h.Click(1, 0)
	h.Paste("8pm..+3h")
	h.Click(1, 0)
	h.Wheel(1, 0, -1)
	if r.Err() == nil || !r.Editing() {
		t.Fatalf("missed midnight after moving start: %s", h.Screen())
	}
	h.Press("esc")
	if a, b := r.Value(); a.Hour() != 10 || b.Hour() != 13 {
		t.Fatalf("did not preserve accepted pair %v..%v", a, b)
	}
}

func TestRelativeEndWaitsForStart(t *testing.T) {
	for _, key := range []string{"enter", "tab"} {
		r := NewDateTimeRangeInput(TimeOnly, time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC))
		var submitted time.Time
		r.OnSubmit = func(_, end time.Time) { submitted = end }
		h := NewHeadless(New(r), 70, 5)
		h.Paste("9am..+3h")
		h.Click(1, 0)
		h.Press("ctrl+u")
		h.Click(40, 0)
		h.Press(key)
		if !submitted.IsZero() || !r.end.Editing() || strings.Contains(h.Screen(), "12:00") {
			t.Errorf("%s used a stale end while start was empty: %s", key, h.Screen())
		}
		h.Click(1, 0)
		h.Type("10am")
		h.Press("enter", "enter")
		if submitted.Hour() != 13 {
			t.Errorf("after %s and correcting start, submitted %v", key, submitted)
		}
	}
}

func TestRangeSubmitWithLiveStart(t *testing.T) {
	r := NewDateTimeRangeInput(TimeOnly, time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC))
	h := NewHeadless(New(r), 70, 5)
	h.Paste("9am..+3h")
	h.Click(1, 0)
	h.Type("10am")
	h.Click(40, 0)
	h.Press("enter")
	if a, b := r.Value(); r.Editing() || a.Hour() != 10 || b.Hour() != 13 {
		t.Fatalf("failed to commit both edits: %s", h.Screen())
	}
}

func TestRangeHyphenWithinStart(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	for _, text := range []string{"-2d", "-30m", "2026-12-31", "2027-1-2", "2026-12-31T09:00:00-05:00"} {
		r := NewDateTimeRangeInput(DateTime, ref)
		app := New(r)
		h := NewHeadless(app, 70, 12)
		h.Type(text)
		want, err := ParseDateTime(text, DateTime, ref)
		a, b := r.Value()
		if err != nil || app.Focused() != r.start || !a.Equal(want) || !b.Equal(ref) {
			t.Fatalf("unexpected split of %q: %v..%v, want %v..%v", text, a, b, want, ref)
		}
	}
}

func TestDateTimeRangeValidation(t *testing.T) {
	r := NewDateTimeRangeInput(TimeOnly, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC))
	submits := 0
	r.OnSubmit = func(time.Time, time.Time) { submits++ }
	r.Validate = func(start, end time.Time) error {
		if end.Sub(start) < time.Hour {
			return errors.New("too short")
		}
		return nil
	}
	form := NewForm().Add("Hours", r)
	h := NewHeadless(New(form), 60, 6)
	h.Type("10am..9am")
	h.Press("enter", "f2")
	if form.Err() == nil || submits != 0 || !strings.Contains(h.Screen(), "end must") || strings.Contains(h.Screen(), "▾") {
		t.Fatal(h.Screen())
	}
	h.Type("10:30")
	h.Press("enter")
	if submits != 0 || !strings.Contains(h.Screen(), "too short") {
		t.Fatal(h.Screen())
	}
	h.Type("11am")
	h.Press("enter")
	if form.Err() != nil || submits != 1 {
		t.Fatal(h.Screen())
	}
}

func TestRangeCalendarBrowseBeforeSpace(t *testing.T) {
	ref := time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC)
	end := ref.AddDate(0, 0, 4)
	for _, fromEnd := range []bool{false, true} {
		r := NewDateTimeRangeInput(DateTime, ref)
		r.SetValue(ref, end)
		changes := 0
		r.OnChange = func(time.Time, time.Time) { changes++ }
		app := New(VBox(Fit(r)), WithTheme(Schemes[theme.SchemeNexus].Dark))
		h := NewHeadless(app, 80, 14)
		cursor := civilDay(ref)
		if fromEnd {
			h.Press("tab")
			cursor = civilDay(end)
		}
		h.Press("f2", "down", "enter")
		cal := r.popup()
		cursor = cursor.AddDate(0, 0, 7)
		if cal == nil || cal.PickingRange() || !cal.Value().Equal(cursor) {
			t.Fatalf("expected to be browsing %v\n%s", cursor, h.Screen())
		}
		a, b := cal.Range()
		if !a.Equal(civilDay(ref)) || !b.Equal(civilDay(end)) || !strings.Contains(h.Screen(), "2026-12-30 → 2027-01-03") {
			t.Fatal(h.Screen())
		}
		for _, cell := range cal.cells {
			if cell.day.Equal(cursor) {
				continue
			}
			highlight := !cell.day.Before(a) && !cell.day.After(b)
			bg := background(h.buf.at(cell.x, cell.y+1).style)
			if (bg != background(app.Theme().Dialog)) != highlight {
				t.Errorf("unexpected highlight on %v", cell.day)
			}
		}
		h.Press("space")
		if a, b = cal.Range(); !cal.PickingRange() || !a.Equal(cursor) || !b.Equal(cursor) {
			t.Fatal(h.Screen())
		}
		h.Press("right")
		if a, b = cal.Range(); !a.Equal(cursor) || !b.Equal(cursor.AddDate(0, 0, 1)) {
			t.Fatal(h.Screen())
		}
		h.Press("esc")
		if a, b = r.Value(); changes != 0 || !a.Equal(ref) || !b.Equal(end) {
			t.Fatal("browsing or canceling changed the range")
		}
	}
}

func TestRangeSpaceCycle(t *testing.T) {
	ref := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	r := NewDateTimeRangeInput(DateOnly, ref)
	changes := 0
	r.OnChange = func(time.Time, time.Time) { changes++ }
	app := New(VBox(Fit(r)))
	h := NewHeadless(app, 80, 14)
	h.Press("f2", "space", "left", "space", "down")
	cal := r.popup()
	if cal == nil || !cal.RangeLocked() || cal.PickingRange() || changes != 0 ||
		!strings.Contains(h.Screen(), "2026-12-30 → 2026-12-31") || !strings.Contains(h.Screen(), "2 days · 2 workdays") {
		t.Fatal(h.Screen())
	}
	h.Press("space", "right")
	if !cal.PickingRange() || cal.RangeLocked() || !strings.Contains(h.Screen(), "2027-01-06 → 2027-01-07") {
		t.Fatal(h.Screen())
	}
	h.Press("space", "right", "esc")
	if a, b := r.Value(); changes != 0 || !a.Equal(ref) || !b.Equal(ref) {
		t.Fatal("canceled locked range changed the field")
	}
	h.Press("f2", "space", "left", "space", "down", "enter")
	if a, b := r.Value(); app.Layers() != 0 || changes != 1 || !a.Equal(ref.AddDate(0, 0, -1)) || !b.Equal(ref) {
		t.Fatalf("expected locked dates, got %v..%v", a, b)
	}
}

func TestSharedRangeCalendar(t *testing.T) {
	ref := time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC)
	r := NewDateTimeRangeInput(DateTime, ref)
	r.SetValue(ref, ref.Add(2*time.Hour))
	changes := 0
	r.OnChange = func(time.Time, time.Time) { changes++ }
	app := New(VBox(Fit(r)), WithTheme(Schemes[theme.SchemeNexus].Dark))
	h := NewHeadless(app, 80, 14)
	if strings.Count(h.Screen(), "▾") != 2 {
		t.Fatal(h.Screen())
	}
	h.Press("f2", "right", "space", "right", "right", "right")
	if app.Layers() != 1 || !strings.Contains(h.Screen(), "2026-12-31 → 2027-01-03") {
		t.Fatal(h.Screen())
	}
	cal := r.popup()
	for _, cell := range cal.cells {
		day := cell.day
		expected := day.After(civilDay(ref)) && !day.After(civilDay(ref).AddDate(0, 0, 4))
		for x := cell.x; x < cell.x+cell.width; x++ {
			bg := background(h.buf.at(x, cell.y+1).style)
			if (bg != background(app.Theme().Dialog)) != expected {
				t.Errorf("%v at %d: unexpected background %q", day, x, bg)
			}
		}
	}
	h.Press("esc")
	if a, b := r.Value(); changes != 0 || !a.Equal(ref) || !b.Equal(ref.Add(2*time.Hour)) {
		t.Fatal("cancel changed range")
	}
	h.Press("ctrl+down", "right", "space", "down", "enter")
	a, b := r.Value()
	if app.Layers() != 0 || app.Focused() != r.start || changes != 1 || !a.Equal(ref.AddDate(0, 0, 1)) || !b.Equal(ref.AddDate(0, 0, 8).Add(2*time.Hour)) {
		t.Fatalf("range %v..%v, changes %d", a, b, changes)
	}
	h.Press("tab", "f2", "space", "left", "left", "enter")
	if a, b = r.Value(); app.Focused() != r.end || changes != 2 || a.Day() != 5 || b.Day() != 7 || a.Hour() != 9 || b.Hour() != 11 {
		t.Fatalf("reversed selection %v..%v", a, b)
	}
}

func TestRangeCalendarClicksAndViews(t *testing.T) {
	ref := time.Date(2024, 2, 28, 0, 0, 0, 0, time.UTC)
	cal := NewCalendar(CalendarMonth, ref)
	cal.SetRange(ref, ref)
	selected := 0
	cal.OnSelect = func(time.Time) { selected++ }
	h := NewHeadless(New(cal), 32, 9)
	click := func(day int) {
		t.Helper()
		for _, cell := range cal.cells {
			if cell.day.Day() == day {
				h.Click(cell.x+1, cell.y)
				return
			}
		}
		t.Fatal(day)
	}
	click(27)
	if selected != 0 {
		t.Fatal("first click committed range")
	}
	click(29)
	if a, b := cal.Range(); a.Day() != 27 || b.Day() != 29 || selected != 1 {
		t.Fatal(h.Screen())
	}
	h.Press("right")
	for _, width := range []int{32, 59, 66, 23} {
		h.Press("f3")
		h.Resize(width, 12)
		if a, b := cal.Range(); a.Day() != 27 || b.Day() != 29 {
			t.Fatal(h.Screen())
		}
	}
	cal.SetValue(ref)
	h.Press("space")
	if selected != 2 || cal.RangeMode() {
		t.Fatal("single day selection changed")
	}
}

func TestRangeArrowsAndAlignment(t *testing.T) {
	ref := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	for _, width := range []int{66, 171} {
		for _, mode := range []DateTimeMode{DateOnly, DateTime, TimeOnly} {
			r := NewDateTimeRangeInput(mode, ref)
			end := ref.AddDate(0, 0, 4)
			r.SetValue(ref, end)
			app := New(VBox(Fit(r)))
			h := NewHeadless(app, width, 12)
			row := []rune(h.Lines()[0])
			left := (width - 3) / 2
			if row[left+1] != '→' || row[left+4] == ' ' {
				t.Fatalf("misaligned %d: %s", width, h.Screen())
			}
			if mode == TimeOnly {
				if strings.Contains(string(row), "▾") {
					t.Fatal(h.Screen())
				}
				continue
			}
			for x, want := range map[int]time.Time{left - 2: ref, width - 2: end} {
				if row[x] != '▾' {
					t.Fatal(h.Screen())
				}
				h.Click(x, 0)
				if cal := r.popup(); app.Layers() != 1 || cal == nil || !cal.Value().Equal(civilDay(want)) {
					t.Fatalf("arrow at %d: %s", x, h.Screen())
				}
				h.Press("esc")
			}
		}
	}
}

func TestRangeCountLine(t *testing.T) {
	start := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	r := NewDateTimeRangeInput(DateTime, start).SetHolidays(start.AddDate(0, 0, 1))
	r.SetValue(start, start.AddDate(0, 0, 4))
	h := NewHeadless(New(VBox(Fit(r))), 66, 14)
	if strings.Contains(h.Screen(), "workdays") {
		t.Fatal("counts must be opt-in")
	}
	r.SetShowDayCounts(true)
	h.Draw()
	if !strings.HasPrefix(h.Lines()[1], "5 days · 2 workdays") {
		t.Fatal(h.Screen())
	}
	h.Resize(32, 14)
	if !strings.HasPrefix(h.Lines()[2], "     5 days · 2 workdays") {
		t.Fatal(h.Screen())
	}
	h.Press("tab", "down")
	if !strings.Contains(h.Lines()[2], "4 days · 1 workday") {
		t.Fatal(h.Screen())
	}
	h.Type("invalid")
	if strings.Contains(h.Screen(), "workday") {
		t.Fatal("stale count during invalid edit")
	}
	h.Press("esc")
	h.Resize(32, 2)
	if !strings.Contains(h.Lines()[1], "2026-12-27") || strings.Contains(h.Screen(), "workday") {
		t.Fatal(h.Screen())
	}
	clock := NewDateTimeRangeInput(TimeOnly, start).SetShowDayCounts(true)
	if _, rows := clock.Size(66, 14); rows != 1 || clock.DayCountsText(0) != "" {
		t.Fatal("clock-only range should have no counts")
	}
}

func TestRangeWorkdays(t *testing.T) {
	fri := time.Date(2026, 12, 25, 0, 0, 0, 0, time.FixedZone("east", 9*3600))
	r := NewDateTimeRangeInput(DateOnly, fri).SetHolidays(fri, civilDay(fri), fri.AddDate(0, 0, 1))
	r.SetValue(fri.AddDate(0, 0, -1), fri.AddDate(0, 0, 3))
	app := New(VBox(Fit(r)), WithTheme(Schemes[theme.SchemeNexus].Dark))
	h := NewHeadless(app, 80, 14)
	check := func(label string, keys ...string) {
		t.Helper()
		h.Press(keys...)
		if !strings.Contains(h.Screen(), label) {
			t.Fatalf("missing %q:\n%s", label, h.Screen())
		}
	}
	check("5 days · 2 workdays", "f2", "right")
	check("1 day · 0 workdays", "space")
	check("2 days · 1 workday", "left")
	check("8 days · 5 workdays", "down", "right")
	check("5 days · 2 workdays", "esc", "tab", "f2")
	check("5d · 2wd", "f3")
	check("5d · 2wd", "f3")
	check("5 days · 2 workdays", "f3")
	r.SetHolidays()
	check("5 days · 3 workdays", "f3")
}

func TestCalendarDayCounts(t *testing.T) {
	// Cover every starting weekday, including partial weeks and leap day.
	first := time.Date(2024, 2, 26, 0, 0, 0, 0, time.UTC)
	cal := NewCalendar(CalendarMonth, first)
	for i := range 7 {
		start := first.AddDate(0, 0, i)
		want := 0
		for j := range 21 {
			last := start.AddDate(0, 0, j)
			if last.Weekday() != time.Saturday && last.Weekday() != time.Sunday {
				want++
			}
			cal.SetRange(last, start)
			if days, work := cal.DayCounts(); days != j+1 || work != want {
				t.Errorf("%s to %s: %d days, %d weekdays, want %d", start, last, days, work, want)
			}
		}
	}
}
