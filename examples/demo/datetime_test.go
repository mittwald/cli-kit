package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestDateTimeDemoShortcuts(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)
	app := newDateTimeApp(now, dateDemoOptions{showExamples: true}, tui.DateISO, theme.SchemeNexus)
	h := tui.NewHeadless(app, 80, 24)
	h.Feed("\x1bOS\x1b[15~")
	if app.Theme() != tui.ThemeOf(theme.SchemeDefault) || !strings.Contains(h.Screen(), "31.12.2026  09:30") {
		t.Fatal(h.Screen())
	}
	h.Press("f2", "right", "f4", "f5")
	if app.Theme() != tui.ThemeOf(theme.SchemeMuted) || !strings.Contains(h.Screen(), "Friday, January 1, 2027") {
		t.Fatal(h.Screen())
	}
	h.Press("enter")
	for _, s := range []string{"F4 theme muted", "F5 format MM/DD/YYYY", "01/01/2027  09:30", "examples: 12/3 · 12/24/26"} {
		if !strings.Contains(h.Screen(), s) {
			t.Errorf("missing %q:\n%s", s, h.Screen())
		}
	}
	h.Press("tab", "f5", "f4", "f4", "f4")
	if app.Theme() != tui.ThemeOf(theme.SchemeNexus) || !strings.Contains(h.Screen(), "2027-01-01  09:30") {
		t.Fatal(h.Screen())
	}
}

func TestDateTimeDemoCalendarDropdown(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)
	app := newDateTimeApp(now, dateDemoOptions{showExamples: true}, tui.DateISO, theme.SchemeNexus)
	h := tui.NewHeadless(app, 120, 24)
	when := app.Focused()
	for range 9 {
		h.Press("tab")
		if _, ok := app.Focused().(*tui.DateTimeInput); !ok {
			t.Fatalf("unexpected focus outside fields:\n%s", h.Screen())
		}
	}
	if app.Focused() != when || strings.Contains(h.Screen(), "January 2027") {
		t.Fatalf("unexpected separate calendar:\n%s", h.Screen())
	}
	h.Press("f2")
	for _, width := range []int{120, 80} {
		h.Resize(width, 24)
		for _, heading := range []string{"December 2026", "December 2026", "December 2026", "Dec 2026"} {
			lines := h.Lines()
			x := strings.Index(lines[2], "2026-12-14")
			if x < 0 || strings.Index(lines[3], heading) != x {
				t.Fatalf("misaligned %q at width %d:\n%s", heading, width, h.Screen())
			}
			h.Press("f3")
		}
	}
	h.Resize(48, 24)
	if line := h.Lines()[3]; !strings.Contains(line, "December 2026") || !strings.Contains(line, "January 2027") {
		t.Fatalf("indent displaced second month on narrow terminal:\n%s", h.Screen())
	}
	h.Press("esc", "tab", "f2", "right", "enter")
	if app.Layers() != 0 || !strings.Contains(h.Screen(), "2026-12-15  09:30") {
		t.Fatalf("date dropdown did not update When:\n%s", h.Screen())
	}
}

func TestDateTimeDemo(t *testing.T) {
	now := time.Date(2026, time.December, 31, 9, 30, 0, 0, time.UTC)
	h := tui.NewHeadless(newDateTimeApp(now, dateDemoOptions{showExamples: true}, tui.DateISO, theme.SchemeNexus), 80, 24)
	want := func(parts ...string) {
		t.Helper()
		for _, p := range parts {
			if !strings.Contains(h.Screen(), p) {
				t.Fatalf("screen lacks %q:\n%s", p, h.Screen())
			}
		}
	}
	want("2026-12-31  09:30")
	want("examples: tomorrow 9am · Fr. 14:30", "examples: 3.12. · 24.12.26", "examples: 915 · 2:30 pm")
	h.Type("morg")
	want("use a valid date and time")
	h.Type("en 2pm")
	want("2027-01-01", "14:00")
	h.Press("enter", "f2")
	want("January 2027", "February 2027")
	h.Press("right", "enter", "tab", "up", "tab")
	h.Type("845")
	want("tab complete")
	h.Press("tab")
	want("2027-01-03  08:45", "tab focus")
	h.Press("shift+tab", "up")
	want("2027-01-04  08:45")
	h.Press("esc")
	if quit, _ := h.Quit(); !quit {
		t.Error("Esc did not quit")
	}
}

func TestDateTimeDemoFormat(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)
	h := tui.NewHeadless(newDateTimeApp(now, dateDemoOptions{showExamples: true}, tui.DateMDY, theme.SchemeNexus), 80, 24)
	if !strings.Contains(h.Screen(), "examples: 12/3 · 12/24/26") {
		t.Fatal(h.Screen())
	}
	h.Type("2/3/27 3pm")
	h.Press("enter")
	if strings.Count(h.Screen(), "02/03/2027") != 2 || !strings.Contains(h.Screen(), "February 3, 2027") {
		t.Fatal(h.Screen())
	}
	cmd := newDateTimeCommand()
	cmd.SetArgs([]string{"--date-format", "invalid"})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "MM/DD/YYYY") {
		t.Errorf("invalid --date-format = %v", err)
	}
}

func TestDateTimeDemoWithoutExamples(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)
	h := tui.NewHeadless(newDateTimeApp(now, dateDemoOptions{}, tui.DateISO, theme.SchemeNexus), 80, 24)
	for _, sample := range []string{"examples:", "tomorrow 9am", "3.12.", "915"} {
		if strings.Contains(h.Screen(), sample) {
			t.Fatalf("unexpected example %q:\n%s", sample, h.Screen())
		}
	}
	h.Type("invalid")
	if !strings.Contains(h.Lines()[3], "use a valid date and time") {
		t.Fatalf("missing validation error:\n%s", h.Screen())
	}
}

func TestDateTimeDemoToggles(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 30, 0, 0, time.UTC)
	app := newDateTimeApp(now, dateDemoOptions{hideCounts: true, hint: "Local time"}, tui.DateISO, theme.SchemeNexus)
	h := tui.NewHeadless(app, 80, 24)
	check := func(counts, examples bool) {
		t.Helper()
		if !strings.Contains(h.Lines()[0], "F6 counts · F7 examples") || !strings.Contains(h.Screen(), "Local time") ||
			strings.Contains(h.Screen(), "7 days · 5 workdays") != counts ||
			strings.Contains(h.Screen(), "examples:") != examples {
			t.Fatal(h.Screen())
		}
	}
	check(false, false)
	h.Feed("\x1b[17~")
	check(true, false)
	h.Feed("\x1b[18~")
	check(true, true)
	if !strings.Contains(h.Lines()[23], "tab focus") || !strings.Contains(h.Screen(), "Fri 18:00..+2d") {
		t.Fatal(h.Screen())
	}
	h.Press("tab", "tab", "tab", "f2", "space", "right", "f6", "f7")
	if !strings.Contains(h.Screen(), "2 days · 2 workdays") {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	check(false, false)
	h.Type("tomorrow")
	h.Press("f7")
	check(false, true)
	if !strings.Contains(h.Screen(), "tomorrow") || !app.Focused().(*tui.DateTimeInput).Editing() {
		t.Fatal(h.Screen())
	}
}

func TestDateTimeDemoReadOnly(t *testing.T) {
	now := time.Date(2026, 12, 31, 9, 30, 0, 0, time.UTC)
	app := newDateTimeApp(now, dateDemoOptions{readOnly: true}, tui.DateISO, theme.SchemeNexus)
	h := tui.NewHeadless(app, 80, 24)
	first := app.Focused()
	for range 9 {
		if !strings.Contains(h.Screen(), "enter/e/i edit") || !app.Focused().(*tui.DateTimeInput).ReadOnly() {
			t.Fatal(h.Screen())
		}
		h.Press("down")
	}
	if app.Focused() != first {
		t.Fatal("down should wrap to the first field")
	}
	h.Type("tomorrow")
	if !strings.Contains(h.Screen(), "2027-01-01  09:30") || !strings.Contains(h.Screen(), "esc undo") {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	h.Press("f2", "right", "enter")
	if !strings.Contains(h.Screen(), "2027-01-01  09:30") || !strings.Contains(h.Screen(), "esc undo") {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if !strings.Contains(h.Screen(), "2026-12-31  09:30") || !strings.Contains(h.Screen(), "F8 unlock") {
		t.Fatal(h.Screen())
	}
	h.Press("f8", "up")
	if !strings.Contains(h.Screen(), "2027-01-01  09:30") || !strings.Contains(h.Screen(), "F8 lock") {
		t.Fatal(h.Screen())
	}
	h.Press("f8", "i", "up", "enter", "up")
	if !strings.Contains(h.Screen(), "2027-01-02  09:30") || !strings.Contains(h.Screen(), "enter/e/i edit") {
		t.Fatal(h.Screen())
	}
}

func TestDemoRanges(t *testing.T) {
	now := time.Date(2026, 12, 30, 9, 30, 0, 0, time.UTC)
	app := newDateTimeApp(now, dateDemoOptions{showExamples: true}, tui.DateISO, theme.SchemeNexus, now.AddDate(0, 0, 2))
	h := tui.NewHeadless(app, 80, 24)
	if !strings.Contains(h.Screen(), "\n       7 days · 4 workdays   examples: today..+6d") ||
		!strings.HasPrefix(h.Lines()[3], "       examples:") {
		t.Fatal(h.Screen())
	}
	h.Press("tab", "tab", "tab", "f2", "right")
	if !strings.Contains(h.Screen(), "arrows browse") || !strings.Contains(h.Screen(), "2026-12-30 → 2027-01-05") || !strings.Contains(h.Screen(), "7 days · 4 workdays") {
		t.Fatal(h.Screen())
	}
	h.Press("space", "right", "right", "f5")
	if app.Layers() != 1 || !strings.Contains(h.Screen(), "31.12.2026 → 02.01.2027") || !strings.Contains(h.Screen(), "3 days · 1 workday") {
		t.Fatal(h.Screen())
	}
	h.Press("enter", "tab", "tab")
	h.Type("10am..1pm")
	h.Press("enter")
	h.Type("tomorrow 2pm..+90m")
	h.Press("tab")
	for _, part := range []string{"02.01.2027", "3 days · 1 workday", "10:00", "13:00", "31.12.2026  14:00", "31.12.2026  15:30"} {
		if !strings.Contains(h.Screen(), part) {
			t.Fatalf("missing %s:\n%s", part, h.Screen())
		}
	}
}

func TestDemoHolidayFiles(t *testing.T) {
	dir := t.TempDir()
	for name, input := range map[string]string{
		"dates.txt": "# closures\n\n2026-12-25 # Christmas\n",
		"dates.ics": "BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART;VALUE=DATE:20261225\nEND:VEVENT\nEND:VCALENDAR",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		days, err := readHolidays(path)
		if err != nil || len(days) != 1 || days[0].Format(time.DateOnly) != "2026-12-25" {
			t.Errorf("%s: %v, %v", name, days, err)
		}
	}
}
