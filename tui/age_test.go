package tui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/tui"
)

func TestAgeParsing(t *testing.T) {
	for s, want := range map[string]time.Duration{
		"0": 0, "90": 90 * time.Second, "90m": 90 * time.Minute, "1h30m": 90 * time.Minute,
		"1,5 hours": 90 * time.Minute, ".25d": 6 * time.Hour, "2 days, 5 minutes": 48*time.Hour + 5*time.Minute,
		"1 week 2d 3h 4min 5secs": 219*time.Hour + 4*time.Minute + 5*time.Second,
		"1Y 1mo":                  395 * 24 * time.Hour,
		"9223372036s":             9223372036 * time.Second,
	} {
		got, err := tui.ParseAge(s)
		if got != want || err != nil {
			t.Errorf("%q = %s (%v), want %s", s, got, err, want)
		}
		for _, style := range []tui.AgeFormat{tui.AgeCompact, tui.AgeLong} {
			text := tui.FormatAge(want, style, 0)
			if v, err := tui.ParseAge(text); err != nil || v != want {
				t.Errorf("round trip %q = %v (%v)", text, v, err)
			}
		}
	}
	for _, s := range []string{"", "-2d", "2 days ago", "1h 2", "9999999999999999999d", "9223372036s 1s", "0.1s", "1x", "5ms", "1d,", "1h -2h"} {
		if got, err := tui.ParseAge(s); err == nil {
			t.Errorf("accepted %q as %v", s, got)
		}
	}
}

func TestAgeInput(t *testing.T) {
	value := 26*time.Hour + 32*time.Minute + 5*time.Second
	n := tui.NewAgeInput(value).SetStep(time.Minute).SetBounds(0, 48*time.Hour).SetMaxUnits(2)
	h := tui.NewHeadless(tui.New(n), 64, 10)
	if n.Text() != "1d 2h" {
		t.Fatal(h.Screen())
	}
	h.Press("up", "left")
	if n.Text() != "1d 2h 33m 5s" {
		t.Fatal(h.Screen())
	}
	h.Press("enter")
	if n.Value() != value+time.Minute || n.Text() != "1d 2h" {
		t.Fatal(h.Screen())
	}
	n.SetFormat(tui.AgeLong)
	if n.Text() != "1 day, 2 hours" {
		t.Fatal(h.Screen())
	}
	h.Press("right", "enter")
	if n.Value() != value+time.Minute {
		t.Fatal("lost hidden units")
	}
	h.Type("1h 5m")
	h.Press("enter", "pgdown")
	if n.Text() != "55 minutes" {
		t.Fatal(h.Screen())
	}
	h.Type("30")
	h.Press("enter")
	if n.Value() != 30*time.Minute {
		t.Fatal(h.Screen())
	}
	h.Press("end", "up")
	if n.Value() != 48*time.Hour {
		t.Fatal(h.Screen())
	}
	h.Type("3d")
	h.Press("enter")
	if n.Err() == nil {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	n.SetReadOnly(true).SetTypeToEdit(true).SetPresets(time.Hour, 12*time.Hour, 24*time.Hour)
	h.Press("ctrl+down", "down", "enter")
	if n.Value() != 12*time.Hour {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if n.Value() != 48*time.Hour || !n.ReadOnly() {
		t.Fatal(h.Screen())
	}
	h.Paste("25 hours")
	h.Press("enter")
	if !strings.HasPrefix(h.Screen(), " 1 day, 1 hour") || !n.ReadOnly() {
		t.Fatal(h.Screen())
	}
}

func TestAgeStepsAndOverflow(t *testing.T) {
	for _, step := range []time.Duration{time.Second, time.Minute, time.Hour, 24 * time.Hour, 9223372036 * time.Second} {
		n := tui.NewAgeInput(0).SetStep(step)
		h := tui.NewHeadless(tui.New(n), 50, 4)
		h.Press("up")
		if n.Value() != step {
			t.Fatal(h.Screen())
		}
		h.Press("pgdown")
		if n.Value() != 0 {
			t.Fatal(h.Screen())
		}
		h.Press("end", "pgup")
		if n.Value() != 9223372036*time.Second {
			t.Fatal(h.Screen())
		}
	}
}
