package pick

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestInlineTimeline(t *testing.T) {
	a := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	opts := TimelineOptions{Prompt: "Work", Punches: []time.Time{a, a.Add(time.Hour), a.Add(2 * time.Hour)}, Initial: 1}
	p, day, err := newTimelinePrompt(opts, false)
	if err != nil {
		t.Fatal(err)
	}
	driveWidget(t, p, "\x1bOR\x1b[B\r")
	if day.Selected() != 2 || !day.Horizontal() {
		t.Fatal(day.Selected(), day.Horizontal())
	}
	for _, save := range []string{"\x13", "\x1b[21~"} {
		p, day, err = newTimelinePrompt(opts, true)
		if err != nil {
			t.Fatal(err)
		}
		driveWidget(t, p, "\r\x1b[A\r"+save)
		if day.Value()[1].Minute() != 1 || opts.Punches[1].Minute() != 0 {
			t.Fatal(day.Value())
		}
	}
}

func TestInlineTimelineCancel(t *testing.T) {
	a := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	opts := TimelineOptions{Prompt: "Work", Punches: []time.Time{a, a.Add(time.Hour), a.Add(2 * time.Hour)}}
	p, day, err := newTimelinePrompt(opts, true)
	if err != nil {
		t.Fatal(err)
	}
	p.init(painter{theme: th})
	p.resize(80, 8)
	lines := p.render(80)
	if len(lines) > 8 || !strings.Contains(lines[len(lines)-1], "F10") {
		t.Fatal(lines)
	}
	p.screen.Press("enter")
	p.screen.Paste("9:30..11:00")
	p.screen.Press("ctrl+s")
	if day.Err() == nil || p.submitted {
		t.Fatal("accepted overlap")
	}
	if p.apply(key{kind: keyBack}) != actionNone || day.Editing() || !slices.Equal(day.Value(), opts.Punches) {
		t.Fatal(day.Value())
	}
	if p.apply(key{kind: keyBack}) != actionBack {
		t.Fatal("escape did not cancel")
	}
	if _, err := SelectPunch(nil, nil, TimelineOptions{}); !errors.Is(err, ErrNoItems) {
		t.Fatal(err)
	}
	opts.Punches[1] = a
	if _, err := Timeline(nil, nil, opts); err == nil {
		t.Fatal("accepted duplicate")
	}
}
