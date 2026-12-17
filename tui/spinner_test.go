package tui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/spinner"
	"github.com/mittwald/cli-kit/theme"
)

func TestSpinner(t *testing.T) {
	s := NewSpinner("Load\nfiles").SetAnimation(spinner.New(time.Hour, "x", "界"))
	app := New(VBox(Fit(s)))
	h := NewHeadless(app, 20, 1)
	if app.pace() != time.Hour || h.Screen() != "x  Load files" || s.Line()[0].Style != app.Theme().Accent {
		t.Fatal(h.Screen(), app.pace())
	}
	if w, h := s.Size(30, 1); w != 13 || h != 1 {
		t.Fatalf("size %d × %d", w, h)
	}
	s.stamp = time.Now().Add(-time.Hour)
	h.Draw()
	if h.Screen() != "界 Load files" {
		t.Fatal(h.Screen())
	}
	s.SetActive(false)
	s.stamp = time.Now().Add(-time.Hour)
	h.Draw()
	if app.moving() || h.Screen() != "界 Load files" {
		t.Fatalf("paused: %q", h.Screen())
	}
	s.SetActive(true).SetInterval(time.Second).SetStyle(theme.Bold).SetText("ready")
	if app.pace() != time.Second || s.Line()[0].Style != theme.Bold {
		t.Error("spinner did not resume")
	}
	app.idlePause = time.Nanosecond
	app.lastInput = time.Now().Add(-time.Hour)
	if s.Animating() || app.moving() {
		t.Error("idle spinner is active")
	}
}

func TestBusySpinner(t *testing.T) {
	a := New(NewStatusBar(nil, nil), WithBusySpinner(spinner.New(time.Second, "[=]")))
	done := a.Busy("waiting")
	h := NewHeadless(a, 30, 1)
	if !strings.Contains(h.Screen(), "[=] waiting") || a.pace() != time.Second {
		t.Fatal(h.Screen(), a.pace())
	}
	done()
	h.Draw()
	if a.moving() || strings.Contains(h.Screen(), "waiting") {
		t.Fatal(h.Screen())
	}
}

func TestBounceStyles(t *testing.T) {
	s := NewSpinner("").SetAnimation(spinner.Bounce).SetActive(false)
	app := New(s, WithScheme(theme.SchemeNexus))
	for i := range 8 {
		s.elapsed = time.Duration(i) * s.Interval()
		line := s.Line()
		if line.Width() != 5 || line.String() != spinner.Bounce.Frame(s.elapsed) {
			t.Fatal(line)
		}
		for _, span := range line {
			want := app.Theme().Muted
			if span.Text == "●" {
				want = app.Theme().Accent
			}
			if span.Style != want {
				t.Errorf("frame %d: %q = %q, want %q", i, span.Text, span.Style, want)
			}
		}
	}
	dot, track := theme.Fg256(211), theme.Fg256(130)
	line := s.SetStyle(dot).SetTrackStyle(track).Line()
	if len(line) != 3 || line[0].Style != track || line[1].Style != dot || line[2].Style != track {
		t.Fatalf("custom styles: %#v", line)
	}
}

func TestStatusBounce(t *testing.T) {
	a := New(NewStatusBar(nil, nil), WithBusySpinner(spinner.Bounce.WithInterval(time.Hour)))
	defer a.Busy("waiting")()
	h := NewHeadless(a, 30, 1)
	_, plain := a.Status()
	if plain != "●···· waiting" || !strings.Contains(h.Screen(), plain) || h.buf.at(1, 0).style == h.buf.at(2, 0).style {
		t.Fatal(h.Screen())
	}
}

func TestSpinnerThemeDefaults(t *testing.T) {
	for _, a := range []spinner.Animation{spinner.Dots, spinner.Orbit, spinner.Bars, spinner.Wave, spinner.Bounce, spinner.Scan, spinner.Squares, spinner.Slants, spinner.Arrows} {
		s := NewSpinner("").SetAnimation(a).SetActive(false)
		app := New(s)
		for _, scheme := range theme.Schemes {
			WithScheme(scheme)(app)
			th := app.Theme()
			want := []theme.Style{th.Accent, th.Info, th.Success, th.Muted, th.Warning}
			for _, span := range s.Line() {
				if !slices.Contains(want, span.Style) {
					t.Errorf("%s: wrong theme style %q", scheme, span.Style)
				}
			}
		}
		s.SetColors(theme.Fg256(208))
		WithScheme(theme.SchemePastel)(app)
		if line := s.Line(); len(line) != 1 || line[0].Style != theme.Fg256(208) {
			t.Fatalf("single color: %#v", line)
		}
		s.SetPreset(spinner.Plain).SetFade(true)
		if line := s.Line(); len(line) != 1 || line[0].Style != "" {
			t.Fatalf("plain: %#v", line)
		}
	}
}
