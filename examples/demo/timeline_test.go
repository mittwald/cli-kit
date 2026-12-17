package main

import (
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/tui"
)

func TestTimelineSketch(t *testing.T) {
	h := tui.NewHeadless(newTimelineApp(false, false), 80, 24)
	check := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if !strings.Contains(h.Screen(), label) {
				t.Fatalf("missing %q:\n%s", label, h.Screen())
			}
		}
	}
	check("Punches", "Vertical", "4h 00m", "2h 43m", "Running at 15:20", "08:37  ◆")
	h.Press("enter", "down", "v")
	check("Horizontal", "09:11  Out", "09:35  In", "Break   24m")
	h.Press("r", "enter", "up")
	check("Ranges", "09:12", "4h 01m", "2h 42m")
	h.Press("esc")
	check("09:11", "4h 00m", "2h 43m")
	h.Press("e", "up", "enter", "r", "v")
	check("09:12  ◆", "4h 01m")
	h.Press("m")
	check("Missing out punch", "--:--", "3h 10m")
	if strings.Contains(h.Screen(), "15:20") {
		t.Fatal("missing out punch was counted as running")
	}
}

func TestTimelineRangeValidation(t *testing.T) {
	h := tui.NewHeadless(newTimelineApp(true, true), 80, 24)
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
	h := tui.NewHeadless(newTimelineApp(true, false), 36, 12)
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
	if !strings.Contains(h.Screen(), "14:30  ◆") {
		t.Fatal(h.Screen())
	}
}
