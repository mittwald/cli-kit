package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

func TestCalendarPulsesOnceAfterMove(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cal := NewCalendar(CalendarMonth, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
		th := Schemes[theme.SchemeNexus].Dark
		app := New(cal, WithTheme(th))
		h := NewHeadless(app, 32, 9)
		if app.moving() {
			t.Fatal("opening the calendar started a pulse")
		}
		h.Press("right")
		x := strings.Index(h.Lines()[4], "15")
		if x < 0 || !app.moving() {
			t.Fatalf("no pulse after moving to the 15th:\n%s", h.Screen())
		}
		base := background(th.Badge)
		time.Sleep(calendarPulse / 2)
		h.Draw()
		if background(h.buf.at(x, 4).style) == base {
			t.Fatal("selected background did not change")
		}
		time.Sleep(calendarPulse / 2)
		h.Draw()
		if app.moving() || background(h.buf.at(x, 4).style) != base {
			t.Fatal("selection did not settle to its theme color")
		}
		h.Press("f3")
		if app.moving() {
			t.Fatal("changing view restarted the pulse")
		}
	})
}

func TestCalendarHeaderPulses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		th := Schemes[theme.SchemeNexus].Dark
		cal := NewCalendar(CalendarTwoMonths, time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC))
		h := NewHeadless(New(cal, WithTheme(th)), 66, 9)
		normal, _, _ := colors(th.Title)
		accent, _, _ := colors(th.Accent)
		check := func(want ...color) {
			t.Helper()
			// The first and last letters of each heading are the month and year.
			line := h.Lines()[0]
			for i, x := range []int{1, len(strings.TrimRight(line[:32], " ")) - 1, 35, len(line) - 1} {
				fg, _, _ := colors(h.buf.at(x, 0).style)
				if fg != want[i] || background(h.buf.at(x, 0).style) != background(th.Bar) {
					t.Fatalf("unexpected heading style at %d in %q: %v", x, line, fg)
				}
			}
			if h.buf.at(1, 8).style != th.Bar {
				t.Fatal("footer changed color")
			}
		}
		// Moving into the already visible December leaves both titles alone.
		h.Press("right")
		time.Sleep(calendarPulse / 2)
		h.Draw()
		check(normal, normal, normal, normal)
		// November/December becomes December/January. Only the right year changes.
		h.Press("pgdown")
		time.Sleep(calendarPulse / 2)
		h.Draw()
		check(accent, normal, accent, accent)
		time.Sleep(calendarPulse / 2)
		h.Draw()
		check(normal, normal, normal, normal)
		h.Press("shift+pgdown")
		time.Sleep(calendarPulse / 2)
		h.Draw()
		check(normal, accent, normal, accent)
		time.Sleep(calendarPulse / 2)
		h.Draw()
		check(normal, normal, normal, normal)
		if cal.Animating() {
			t.Fatal("heading kept animating")
		}
	})
}

func TestDatePartHighlight(t *testing.T) {
	ref := time.Date(2026, 12, 14, 13, 30, 0, 0, time.UTC)
	for name, scheme := range Schemes {
		for _, th := range []Theme{scheme.Dark, scheme.Light} {
			h := NewHeadless(New(NewDateTimeInput(DateTime, ref), WithTheme(th)), 36, 1)
			_, field, _ := colors(th.FieldFocused)
			for _, x := range []int{9, 13} {
				style := h.buf.at(x, 0).style
				fg, selected, reverse := colors(style)
				if reverse || !selected.known || contrast(field.c, selected.c) < 1.2 || contrast(fg.c, selected.c) < minContrast {
					t.Errorf("%s: highlight at %d is hard to distinguish: %q on %q", name, x, style, th.FieldFocused)
				}
				if th == Schemes[theme.SchemeNexus].Dark && background(style) != background(th.Marked) {
					t.Errorf("expected marked row color, got %q", style)
				}
				h.Press("right")
				if background(h.buf.at(x, 0).style) != background(th.FieldFocused) {
					t.Errorf("%s: highlight stayed at %d", name, x)
				}
			}
		}
	}
	if _, _, reverse := colors(datePartStyle(PlainTheme)); !reverse {
		t.Error("plain terminals need a visible selection")
	}
}

func TestPastelDatePicker(t *testing.T) {
	scheme := Schemes[theme.SchemePastel]
	lavender, _, _ := colors(scheme.Dark.KeyHelp)
	for _, th := range []Theme{scheme.Dark, scheme.Light} {
		field := NewDateTimeInput(DateTime, time.Date(2026, 12, 14, 13, 30, 0, 0, time.UTC))
		h := NewHeadless(New(VBox(Fit(field)), WithTheme(th)), 36, 12)
		ink, active, _ := colors(h.buf.at(9, 0).style)
		badgeInk, sky, _ := colors(th.Badge)
		if ink != badgeInk || active != lavender {
			t.Errorf("unexpected active part colors: %v on %v", ink, active)
		}
		h.Press("f2")
		heading, bar, _ := colors(h.buf.at(1, 1).style)
		want, _, _ := colors(th.KeyHelp)
		if heading != want || contrast(heading.c, bar.c) < minContrast {
			t.Errorf("month heading = %v on %v, want %v", heading, bar, want)
		}
		if _, selected, _ := colors(h.buf.at(5, 5).style); selected != sky {
			t.Errorf("selected day = %v, want %v", selected, sky)
		}
	}
}

func TestDateTimeColors(t *testing.T) {
	th := Schemes[theme.SchemeNexus].Dark
	field := NewDateTimeInput(DateTime, time.Date(2026, 12, 14, 13, 30, 0, 0, time.UTC))
	h := NewHeadless(New(field, WithTheme(th)), 52, 1)
	muted, _, _ := colors(readable(theme.Join(th.FieldFocused, th.Muted)))
	check := func(h *Headless, count int) {
		t.Helper()
		want, _, _ := colors(readable(th.FieldFocused))
		for x := range h.buf.w {
			cell := h.buf.at(x, 0)
			switch {
			case cell.text == "→":
				want, _, _ = colors(readable(theme.Join(th.FieldFocused, th.Success)))
			case cell.text == "-" || cell.text == "." || cell.text == "/":
				if fg, _, _ := colors(cell.style); fg != muted {
					t.Errorf("date separator at %d has foreground %v, want %v", x, fg, muted)
				}
			case cell.text == ":" || cell.text >= "0" && cell.text <= "9":
				if fg, _, _ := colors(cell.style); fg != want {
					t.Errorf("date/time at %d has foreground %v, want %v", x, fg, want)
				}
				if cell.text == ":" {
					count--
				}
			}
		}
		if count != 0 {
			t.Fatal(h.Screen())
		}
	}
	check(h, 1)
	h.Press("right")
	check(h, 1)
	h.Paste("2027-01-16 13:15")
	check(h, 2)
	h.Press("esc")
	h.Type("Fr. 14:30")
	check(h, 2)
	only := NewDateTimeInput(TimeOnly, field.Value())
	check(NewHeadless(New(only, WithTheme(th)), 12, 1), 1)
}

func TestCalendarColorsAndBars(t *testing.T) {
	today := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	cal := NewCalendar(CalendarTwoMonths, today)
	th := Schemes[theme.SchemeNexus].Dark
	h := NewHeadless(New(cal, WithTheme(th)), 66, 9)
	h.Press("pgdown", "right", "right")
	lines := h.Lines()
	if !strings.HasPrefix(lines[0], " December 2026") || strings.Index(lines[0], "January 2027") != 35 ||
		strings.Contains(lines[1], "Wk") || !strings.HasPrefix(lines[2], " 49") ||
		strings.Index(lines[2], "53") != 35 || len(lines[1]) != 65 ||
		lines[8] != " Saturday, 16 January 2027" || strings.ContainsAny(h.Screen(), "[]>") {
		t.Fatal(h.Screen())
	}
	if got := attributes(h.buf.at(1, 8).style, false); got != "" {
		t.Fatalf("expected regular footer text, got attributes %q", got)
	}
	for _, y := range []int{0, 8} {
		for x := range 66 {
			if background(h.buf.at(x, y).style) != background(th.Bar) {
				t.Fatalf("gap in calendar bar at %d,%d", x, y)
			}
		}
	}
	// The third Monday of December and third Saturday of January.
	if x := strings.Index(h.Lines()[4], "14"); x < 0 || h.buf.at(x, 4).style != th.Success {
		t.Fatalf("today should only have the theme's success color:\n%s", h.Screen())
	}
	if x := strings.LastIndex(h.Lines()[4], "16"); x < 0 || background(h.buf.at(x, 4).style) != background(th.Badge) {
		t.Fatalf("selection lost its background:\n%s", h.Screen())
	}
	h.Press("t")
	if x := strings.Index(h.Lines()[4], "14"); x < 0 || background(h.buf.at(x, 4).style) != background(th.Badge) {
		t.Fatal("selection must take precedence over today")
	}
	for _, width := range []int{21, 32, 44, 55, 69, 70} {
		h.Resize(width, 18)
		if strings.ContainsAny(h.Screen(), "[]>") {
			t.Fatalf("text marker at width %d:\n%s", width, h.Screen())
		}
	}
}

func TestCalendarDropdownFieldColor(t *testing.T) {
	for _, scheme := range Schemes {
		for _, th := range []Theme{scheme.Dark, scheme.Light} {
			field := NewDateTimeInput(DateOnly, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
			h := NewHeadless(New(VBox(Fit(field)), WithTheme(th)), 40, 12)
			focused := background(h.buf.at(0, 0).style)
			h.Press("f2")
			input := background(h.buf.at(0, 0).style)
			header := background(h.buf.at(0, 1).style)
			_, active, _ := colors(th.FieldFocused)
			_, idle, _ := colors(th.Field)
			if input != paint(mix(active.c, idle.c, 0.30), true) || header != background(th.Bar) || input == header {
				t.Fatalf("dropdown backgrounds: field %q, header %q", input, header)
			}
			h.Press("esc")
			if background(h.buf.at(0, 0).style) != focused {
				t.Fatal("closing the calendar did not restore the focus color")
			}
		}
	}
}

func TestDateTimePadding(t *testing.T) {
	ref := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
	field := NewDateTimeInput(DateTime, ref)
	app := New(field)
	h := NewHeadless(app, 21, 1)
	if got := h.Screen(); got != " 2026-12-15  13:00 ▾" {
		t.Fatalf("padded field = %q", got)
	}
	h.Click(12, 0)
	h.Press("up")
	if field.Value().Day() != 16 {
		t.Fatal("gap click missed the preceding date part")
	}
	h.Click(13, 0)
	h.Press("up")
	if field.Value().Hour() != 14 {
		t.Fatal("hour click missed")
	}
	h.Type("915")
	h.Click(2, 0)
	if x, y := h.Cursor(); x != 2 || y != 0 {
		t.Fatalf("cursor at %d,%d", x, y)
	}
	h.Type(":")
	if field.Value().Hour() != 9 || field.Value().Minute() != 15 {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	h.Click(19, 0)
	if app.Layers() != 1 {
		t.Fatal("arrow click missed")
	}
}
