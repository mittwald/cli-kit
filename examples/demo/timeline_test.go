package main

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestTimelineDemo(t *testing.T) {
	h := tui.NewHeadless(newTimelineApp(false, false, theme.SchemeNexus), 80, 24)
	check := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if !strings.Contains(h.Screen(), label) {
				t.Fatalf("missing %q:\n%s", label, h.Screen())
			}
		}
	}
	check("Punches", "Vertical", "4h 00m", "2h 43m", "Running at 15:20", "08:37  ●")
	h.Press("enter", "down", "v")
	check("Horizontal", "09:11  Out", "09:35  In", "Break   24m")
	h.Press("r", "enter", "up")
	check("Ranges", "09:12", "4h 01m", "2h 42m")
	h.Press("esc")
	check("09:11", "4h 00m", "2h 43m")
	h.Press("e", "up", "enter", "r", "v")
	check("09:12  ●", "4h 01m")
	h.Press("m", "down", "down", "down", "down", "down")
	check("Missing out punch", "--:--", "3h 10m")
	if strings.Contains(h.Screen(), "15:20") {
		t.Fatal("missing out punch was counted as running")
	}
}

func TestTimelineRangeValidation(t *testing.T) {
	h := tui.NewHeadless(newTimelineApp(true, true, theme.SchemeNexus), 80, 24)
	h.Press("enter")
	h.Paste("8:30..9:40")
	h.Press("enter")
	if !strings.Contains(h.Screen(), "end before 09:35") {
		t.Fatal(h.Screen())
	}
	h.Press("esc", "left", "enter")
	h.Paste("8:30..9:10")
	h.Press("enter")
	if !strings.Contains(h.Screen(), "4h 06m") || !strings.Contains(h.Screen(), "2h 44m") {
		t.Fatal(h.Screen())
	}
	h.Press("r", "v")
	if !strings.Contains(h.Screen(), "08:30") || !strings.Contains(h.Screen(), "09:10") {
		t.Fatal(h.Screen())
	}
}

func TestTimelineNarrow(t *testing.T) {
	h := tui.NewHeadless(newTimelineApp(true, false, theme.SchemeNexus), 36, 12)
	for range 6 {
		h.Press("right")
	}
	if !strings.Contains(h.Screen(), "14:29  In") {
		t.Fatal(h.Screen())
	}
	h.Press("r", "enter", "up", "enter")
	if !strings.Contains(h.Screen(), "14:30") {
		t.Fatal(h.Screen())
	}
	h.Press("v", "r")
	if !strings.Contains(h.Screen(), "14:30  ●") {
		t.Fatal(h.Screen())
	}
}

func TestTimelineVerticalSpacing(t *testing.T) {
	for _, ranges := range []bool{false, true} {
		h := tui.NewHeadless(newTimelineApp(false, ranges, theme.SchemeNexus), 80, 36)
		for _, width := range []int{80, 36} {
			h.Resize(width, 36)
			lines := h.Lines()
			connectors := []string{"┃", "│", "┃", "│", "┃", "│", "┊"}
			if ranges {
				connectors = []string{"│", "│", "│"}
			}
			row := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, "08:37") })
			if row < 0 || row+4*len(connectors) >= len(lines) {
				t.Fatal(h.Screen())
			}
			for _, bar := range connectors {
				for _, offset := range []int{1, 3} {
					if strings.TrimSpace(lines[row+offset]) != bar {
						t.Fatalf("expected only %s on row %d:\n%s", bar, row+offset, h.Screen())
					}
				}
				if !strings.HasPrefix(strings.TrimSpace(lines[row+2]), bar+" ") {
					t.Fatalf("missing connector beside duration:\n%s", h.Screen())
				}
				row += 4
			}
		}
		h.Resize(36, 12)
		for range 6 {
			h.Press("down")
		}
		if !strings.Contains(h.Screen(), "14:29") {
			t.Fatal(h.Screen())
		}
	}
}

func TestTimelineSelectionColor(t *testing.T) {
	for _, ranges := range []bool{false, true} {
		app := newTimelineApp(false, ranges, theme.SchemeNexus)
		th := app.Theme()
		th.Accent = theme.Fg256(208)
		tui.WithTheme(th)(app)
		h := tui.NewHeadless(app, 80, 36)
		for _, key := range []string{"down", "down", "v", "right"} {
			h.Press(key)
			want := 1
			if ranges && strings.Contains(h.Screen(), "Horizontal") {
				want = 2
			}
			if got := strings.Count(strings.Join(h.ANSILines(true), "\n"), th.Accent.Paint("●")); got != want {
				t.Fatalf("got %d accent dots, want %d:\n%s", got, want, h.Screen())
			}
		}
	}
}

func TestTimelineTimePadding(t *testing.T) {
	app := newTimelineApp(false, false, theme.SchemeNexus)
	th := app.Theme()
	th.FieldFocused = theme.Join(theme.Bg256(54), theme.Fg256(255))
	tui.WithTheme(th)(app)
	h := tui.NewHeadless(app, 36, 36)
	for _, horizontal := range []bool{false, true} {
		if horizontal {
			h.Press("v")
		}
		for i, stamp := range []string{"08:37", "09:11", "09:35", "09:47", "10:44", "13:07", "14:29"} {
			if i > 0 {
				h.Press("down")
			}
			if !strings.Contains(strings.Join(h.ANSILines(true), "\n"), th.FieldFocused.Paint(" "+stamp+" ")) {
				t.Fatalf("missing highlight padding at %s:\n%s", stamp, h.Screen())
			}
		}
		for range 6 {
			h.Press("up")
		}
	}
}

func TestTimelineEditPulse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		app := newTimelineApp(true, true, theme.SchemeNexus)
		th := tui.Schemes[theme.SchemeNexus].Dark
		th.Accent = theme.RGB(255, 215, 0)
		tui.WithTheme(th)(app)
		h := tui.NewHeadless(app, 80, 24)
		frame := func() string { return strings.Join(h.ANSILines(true), "\n") }
		// Format the reference through the same terminal color depth.
		paint := func(label string, style theme.Style) string {
			return tui.NewHeadless(tui.New(tui.NewLabel(label, style)), len(label), 1).ANSILines(true)[0]
		}

		h.Press("right", "enter", "up")
		initial := frame()
		time.Sleep(250 * time.Millisecond)
		h.Draw()
		peak := frame()
		for text, base := range map[string]theme.Style{
			" 09:12 ": th.FieldFocused,
			"35m":     th.Success,
			"23m":     th.Muted,
			"4h 01m":  th.Success,
			"2h 42m":  th.Text,
		} {
			if !strings.Contains(peak, paint(text, theme.Join(base, th.Accent))) {
				t.Fatalf("expected foreground pulse on %q:\n%s", text, peak)
			}
		}
		if !strings.Contains(peak, paint("12m", th.Success)) || !strings.Contains(peak, paint("09:35", th.Muted)) {
			t.Fatal("unchanged labels pulsed")
		}
		time.Sleep(250 * time.Millisecond)
		h.Draw()
		if frame() != initial {
			t.Fatal("pulse did not settle")
		}
		h.Press("enter", "v", "down")
		normal := frame()
		time.Sleep(250 * time.Millisecond)
		h.Draw()
		if frame() != normal {
			t.Fatal("navigation restarted the pulse")
		}
	})
}

func TestTimelineThemes(t *testing.T) {
	app := newTimelineApp(true, true, theme.SchemePastel)
	h := tui.NewHeadless(app, 80, 24)
	h.Press("right", "enter", "up")
	focus := app.Focused()
	for i := 0; i <= len(theme.Schemes); i++ {
		want := theme.Schemes[(slices.Index(theme.Schemes, theme.SchemePastel)+i)%len(theme.Schemes)]
		if app.Theme() != tui.ThemeOf(want) || !strings.Contains(h.Lines()[0], string(want)) {
			t.Fatalf("expected theme %s, got %s", want, h.Lines()[0])
		}
		if app.Focused() != focus || !strings.Contains(h.Screen(), "09:12") {
			t.Fatal("theme switch interrupted edit")
		}
		h.Press("f4")
	}
	h.Press("esc")
	if !strings.Contains(h.Screen(), "09:11") {
		t.Fatal("could not revert after theme change")
	}
}
