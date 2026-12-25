package main

import (
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestReleasePicker(t *testing.T) {
	var result releaseChoice
	app := newPickApp(theme.SchemePastel, &result)
	h := tui.NewHeadless(app, 80, 20)
	h.Press("end", "enter")
	if app.Layers() != 0 || !strings.Contains(h.Screen(), "Withdrawn release") {
		t.Fatal(h.Screen())
	}
	h.Press("up", "f8")
	if strings.Contains(h.Screen(), "1.5.0-rc.1") || !strings.Contains(h.Screen(), "deploy api 1.3.9") {
		t.Fatal(h.Screen())
	}
	h.Press("enter", "esc", "f8", "enter")
	if app.Layers() != 1 || !strings.Contains(h.Screen(), "try api 1.5.0-rc.1") {
		t.Fatal(h.Screen())
	}
	h.Press("ctrl+u")
	h.Type("test note")
	h.Press("enter")
	h.Type("dummy-secret")
	h.Press("f4")
	if app.Theme() != tui.ThemeOf(theme.SchemeNexus) || strings.Contains(h.Screen(), "dummy-secret") {
		t.Fatal("theme toggle failed or token exposed")
	}
	h.Press("enter")
	if quit, err := h.Quit(); !quit || err != nil || result != (releaseChoice{"1.5.0-rc.1", "test note", 12}) {
		t.Fatalf("quit=%v err=%v result=%+v", quit, err, result)
	}
}

func TestReleasePickerFilter(t *testing.T) {
	var result releaseChoice
	app := newPickApp(theme.SchemeNexus, &result)
	h := tui.NewHeadless(app, 54, 15)
	h.Press("/")
	h.Type("rc.1")
	h.Press("enter", "f8", "enter")
	if !strings.Contains(h.Screen(), "Nothing to show") || app.Layers() != 0 {
		t.Fatal(h.Screen())
	}
	h.Press("f8", "enter", "ctrl+s")
	if result.version != "1.5.0-rc.1" {
		t.Fatal(h.Screen())
	}
}
