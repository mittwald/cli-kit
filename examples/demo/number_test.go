package main

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestNumberDemo(t *testing.T) {
	app := newNumberApp(theme.SchemeNexus, false, "")
	h := tui.NewHeadless(app, 80, 24)
	want := func(text string) {
		t.Helper()
		if !strings.Contains(h.Screen(), text) {
			t.Fatalf("missing %q:\n%s", text, h.Screen())
		}
	}
	want("1.25 vCPU")
	want("4.0 GiB")
	want("50 GiB")
	want("150 GiB storage")
	h.Press("up", "tab", "up")
	want("6.00 vCPU")
	h.Type("17")
	want("maximum is 16")
	h.Press("esc", "f4")
	want("6.00 vCPU")
	want("F4 theme default")
}

func TestAgeDemo(t *testing.T) {
	app := newNumberApp(theme.SchemeNexus, true, "")
	h := tui.NewHeadless(app, 80, 24)
	h.Press("up", "f5", "f6", "f7")
	field, ok := app.Focused().(*tui.AgeInput)
	if !ok || !field.ReadOnly() || !strings.Contains(h.Screen(), "2 days, 3 hours, 15 minutes") || !strings.Contains(h.Screen(), "step 1d") {
		t.Fatal(h.Screen())
	}
	h.Press("f2", "down", "enter", "esc", "f8")
	if field.ReadOnly() || field.Value() != 51*time.Hour+15*time.Minute {
		t.Fatal(h.Screen())
	}
	h.Press("up")
	if field.Value() != 75*time.Hour+15*time.Minute {
		t.Fatal(h.Screen())
	}
}

func TestPresetKeepsFormRows(t *testing.T) {
	h := tui.NewHeadless(newNumberApp(theme.SchemeNexus, true, ""), 80, 24)
	h.Press("down", "down", "enter")
	before := h.Lines()
	h.Press("f2")
	if !strings.Contains(h.Lines()[9], "1.0 GiB") {
		t.Fatalf("presets should begin just below Memory:\n%s", h.Screen())
	}
	for _, row := range []int{8, 11, 14} {
		if h.Lines()[row][:10] != before[row][:10] {
			t.Fatalf("label moved on row %d:\n%s", row, h.Screen())
		}
	}
}
