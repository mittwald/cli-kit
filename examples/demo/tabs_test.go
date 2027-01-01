package main

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestTabsDemo(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	app := newTabsApp(now, theme.SchemePastel)
	h := tui.NewHeadless(app, 80, 18)
	h.Type("Atlas")
	h.Press("tab")
	h.Type("Planning")
	task := app.Focused()
	h.Feed("\x1b[19~") // F8
	if !strings.Contains(h.Screen(), "Break") {
		t.Fatal(h.Screen())
	}
	h.Feed("\x1b[18~") // F7
	if app.Focused() != task {
		t.Fatal("F7 did not restore the task field")
	}
	h.Press("alt+2", "tab", "tab", "tab", "up", "alt+3")
	for _, text := range []string{"Atlas", "Planning", "17 December 2026", "35 min break", "7h 25m worked"} {
		if !strings.Contains(h.Screen(), text) {
			t.Fatalf("missing %q:\n%s", text, h.Screen())
		}
	}
	h.Press("f4", "alt+1")
	if app.Focused() != task || strings.Contains(h.Screen(), "pastel") {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if quit, err := h.Quit(); !quit || err != nil {
		t.Fatalf("quit=%v err=%v", quit, err)
	}
}
