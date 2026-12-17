package spinner

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mittwald/cli-kit/live"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

func TestAnimation(t *testing.T) {
	frames := []string{"x", "界", "\x1b[31my\x1b[0m", "a\nb"}
	a := New(time.Second, frames...)
	frames[0] = "changed"
	for i, want := range []string{"x  ", "界 ", "y  ", "a b", "x  "} {
		if got := a.Frame(time.Duration(i) * time.Second); got != want || term.VisibleWidth(got) != a.Width() {
			t.Errorf("frame %d = %q, want %q", i, got, want)
		}
	}
	fast := a.WithInterval(time.Millisecond)
	if fast.Frame(time.Millisecond) == a.Frame(time.Millisecond) || fast.Frame(-1) != a.Frame(0) {
		t.Error("independent frame intervals")
	}
	var zero Animation
	if zero.Frame(0) != "⠋" || zero.Width() != 1 || zero.Interval() != Dots.Interval() {
		t.Fatal("zero animation should use dots")
	}
}

func TestPlainSpinner(t *testing.T) {
	var out bytes.Buffer
	s := Start(&out, "not shown", Options{})
	s.SetText("also hidden")
	s.Finish(" \x1b[31mdone\x1b[0m\nnow ")
	s.Finish("again")
	s.Stop()
	if out.String() != "done now\n" {
		t.Errorf("plain result %q", out.String())
	}
	out.Reset()
	Start(&out, "hidden", Options{}).Stop()
	if out.Len() != 0 {
		t.Errorf("unexpected output %q", out.String())
	}
}

func TestAnimatedSpinner(t *testing.T) {
	var out bytes.Buffer
	s := start(&out, "checking\nfiles", Options{Animation: Dots.WithInterval(time.Millisecond)}, true)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			s.SetText("updated")
			s.Finish("ready")
		})
	}
	wg.Wait()
	s.Stop()
	got := out.String()
	if !strings.HasPrefix(got, live.HideCursorSequence) || strings.Count(got, live.ShowCursorSequence) != 1 ||
		!strings.Contains(term.StripANSI(got), "⠋ checking files") || !strings.HasSuffix(got, live.ShowCursorSequence+"ready\n") {
		t.Fatalf("unexpected lifecycle %q", got)
	}
}

func TestWaveCount(t *testing.T) {
	long := Wave.WithCount(12)
	if Wave.Width() != 4 || long.Width() != 12 || long.Interval() != Wave.Interval() {
		t.Fatal("unexpected wave dimensions or speed")
	}
	for i := range 8 {
		at := time.Duration(i) * Wave.Interval()
		if !strings.HasPrefix(long.Frame(at), Wave.Frame(at)) {
			t.Errorf("waves out of sync at %s", at)
		}
	}
}

func TestBounceColors(t *testing.T) {
	var out bytes.Buffer
	dot, track := theme.Fg256(208), theme.Fg256(244)
	s := start(&out, "working", Options{Animation: Bounce, Style: dot, TrackStyle: track}, true)
	s.Stop()
	if !strings.Contains(out.String(), dot.Paint("●")+track.Paint("····")+" working") {
		t.Fatal(out.String())
	}
	for i := range 8 {
		at := time.Duration(i) * Bounce.Interval()
		left, primary, right := Bounce.Parts(at)
		if primary != "●" || left+primary+right != Bounce.Frame(at) || left+right != "····" {
			t.Errorf("incorrect marker in frame %d", i)
		}
	}
}

func TestCounts(t *testing.T) {
	for _, tc := range []struct {
		a       Animation
		minimum int
		first   string
	}{
		{Dots, 1, "⠋⠋⠋⠋⠋⠋"},
		{Orbit, 1, "◜◜◜◜◜◜"},
		{Bars, 2, "▁▃▅▇▅▃"},
		{Wave, 2, "⠁⠂⠄⡀⢀⠠"},
		{Bounce, 3, "●·····"},
		{Scan, 3, "█▓▒░░░"},
	} {
		a := tc.a.WithCount(6)
		if a.Frame(0) != tc.first || a.WithCount(1).Width() != tc.minimum || a.WithCount(0).Frame(0) != tc.a.Frame(0) {
			t.Errorf("count: %q", a.Frame(0))
		}
		for _, count := range []int{1, 2, 3, 7, 12} {
			anim := a.WithCount(count)
			for i := range 24 {
				at := time.Duration(i) * anim.Interval()
				if frame := anim.Frame(at); term.VisibleWidth(frame) != anim.Width() {
					t.Fatalf("width of %q at %s, expected %d", frame, at, anim.Width())
				}
			}
		}
	}
	for _, a := range []Animation{Bounce, Scan} {
		a = a.WithCount(12)
		head, _ := utf8.DecodeRuneInString(a.Frame(0))
		if !strings.HasSuffix(a.Frame(11*a.Interval()), string(head)) || a.Frame(22*a.Interval()) != a.Frame(0) {
			t.Errorf("wrong endpoint: %s", a.Frame(11*a.Interval()))
		}
	}
}

func TestOptionalColors(t *testing.T) {
	dot, track := theme.RGB(255, 200, 100), theme.RGB(55, 100, 50)
	p := Palette{Accent: dot, Muted: track}
	a := Bounce.WithCount(5)
	var out bytes.Buffer
	s := start(&out, "", Options{Animation: a, Style: dot}, true)
	s.Stop()
	if !strings.Contains(term.StripANSI(out.String()), "●····") || strings.Contains(out.String(), track.Sequence()) {
		t.Fatalf("single color: %q", out.String())
	}
	for _, anim := range []Animation{Dots, Orbit, Bars, Wave, Bounce, Scan} {
		for _, preset := range Presets {
			for _, fade := range []bool{false, true} {
				styled := anim.WithPreset(preset).WithFade(fade).WithCount(7)
				for i := range 12 {
					at := time.Duration(i) * styled.Interval()
					var text strings.Builder
					for part, style := range styled.StyledFrame(at, p) {
						text.WriteString(part)
						if preset == Plain && style != "" {
							t.Fatal("plain spinner received a style")
						}
					}
					if text.String() != styled.Frame(at) {
						t.Fatalf("color changed text: %q", text.String())
					}
				}
			}
		}
	}
	var styles []theme.Style
	for _, style := range a.WithColors(dot, track).WithFade(true).StyledFrame(0, p) {
		styles = append(styles, style)
	}
	if len(styles) != 5 || styles[0] != dot || styles[4] != track {
		t.Fatalf("wrong fade: %v", styles)
	}
	if r, g, b, ok := styles[2].ForegroundRGB(); !ok || r != 155 || g != 150 || b != 75 {
		t.Errorf("incorrect midpoint: %d %d %d", r, g, b)
	}
}
