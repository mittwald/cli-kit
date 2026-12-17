package spinner

import (
	"bytes"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mittwald/cli-kit/internal/motion"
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
		{Dots, 1, "⠋⠦⠸⠴⠇⠹"},
		{Orbit, 1, "◜◞◟◝◜◞"},
		{Bars, 2, "▁▃▅▇▅▃"},
		{Wave, 2, "⠁⠂⠄⡀⢀⠠"},
		{Bounce, 3, "●·····"},
		{Scan, 3, "█▓▒░░░"},
		{Squares, 3, "■■□□□□"},
		{Slants, 4, "▰▰▰▱▱▱"},
		{Arrows, 4, "▶▶▶▷▷▷"},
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
	t.Setenv("COLORFGBG", "15;0")
	dot, track := theme.RGB(255, 200, 100), theme.RGB(55, 100, 50)
	p := Palette{Accent: dot, Muted: track}
	a := Bounce.WithCount(5)
	var out bytes.Buffer
	s := start(&out, "", Options{Animation: a, Style: dot}, true)
	s.Stop()
	if !strings.Contains(term.StripANSI(out.String()), "●····") || strings.Contains(out.String(), track.Sequence()) {
		t.Fatalf("single color: %q", out.String())
	}
	for _, anim := range []Animation{Dots, Orbit, Bars, Wave, Bounce, Scan, Squares, Slants, Arrows} {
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
	if len(styles) != 5 || styles[0] != dot {
		t.Fatalf("wrong fade: %v", styles)
	}
	if r, g, b, ok := styles[2].ForegroundRGB(); !ok || r != 19 || g != 19 || b != 9 {
		t.Errorf("incorrect midpoint: %d %d %d", r, g, b)
	}
}

func TestFadeStrength(t *testing.T) {
	for _, bg := range []string{"15;0", "0;15"} {
		t.Setenv("COLORFGBG", bg)
		primary := theme.RGB(200, 200, 200)
		a := Bounce.WithColors(primary).WithFade(true)
		var tail theme.Style
		for part, style := range a.StyledFrame(0, Palette{}) {
			if part == "●" && style != primary {
				t.Fatal("fade obscured the marker")
			}
			tail = style
		}
		want := uint8(0)
		if bg == "0;15" {
			want = 255
		}
		if r, _, _, ok := tail.ForegroundRGB(); !ok || r != want {
			t.Errorf("%s: wrong fade endpoint %v", bg, tail)
		}
		for part, style := range a.WithFade(false).StyledFrame(0, Palette{}) {
			if part != a.Frame(0) || style != primary {
				t.Fatal("disabled fade changed the color")
			}
		}
	}
}

func TestStaggeredGlyphs(t *testing.T) {
	for _, a := range []Animation{Dots, Orbit} {
		if a.RefreshInterval() != a.Interval() || a.Frame(0) != a.WithCount(1).Frame(0) {
			t.Fatal("single glyph changed")
		}
		for _, count := range []int{2, 3, 12} {
			multi := a.WithCount(count)
			start := []rune(multi.Frame(0))
			first := []rune(multi.Frame(multi.RefreshInterval()))
			end := []rune(multi.Frame(a.Interval()))
			changed := 0
			for i, r := range start {
				if r != first[i] {
					changed++
				}
				if r == end[i] {
					t.Fatalf("glyph %d never moved: %q", i, string(start))
				}
			}
			if start[0] == start[1] || changed == 0 || changed == count {
				t.Fatalf("frames in lockstep: %q -> %q", string(start), string(first))
			}
		}
	}
}

func TestBarsMoveVertically(t *testing.T) {
	a := Bars.WithCount(16)
	previous := []rune(a.Frame(0))
	for i := 1; i <= 16; i++ {
		row := []rune(a.Frame(time.Duration(i) * a.Interval()))
		if string(previous[1:]) == string(row[:15]) || string(previous[:15]) == string(row[1:]) {
			t.Fatalf("sideways shift: %s -> %s", string(previous), string(row))
		}
		previous = row
	}
	t.Setenv("COLORFGBG", "15;0")
	for part, style := range a.WithColors(theme.RGB(200, 200, 200)).WithFade(true).StyledFrame(a.Interval(), Palette{}) {
		r, _, _, _ := style.ForegroundRGB()
		if strings.Contains(part, "█") && r != 200 || strings.Contains(part, "▁") && r != 0 {
			t.Errorf("brightness did not follow bar height: %q %d", part, r)
		}
	}
}

func TestMovingHighlight(t *testing.T) {
	for _, a := range []Animation{Scan, Bounce} {
		for _, width := range []int{5, 17, 80} {
			anim := a.WithCount(width).WithFade(true)
			stops := []theme.Style{theme.RGB(200, 200, 200)}
			head := width / 2
			at := time.Duration(head) * anim.Interval()
			if style, hidden := anim.tone(stops, at, head, motion.RGB{}); hidden || style != stops[0] {
				t.Error("highlight faded")
			}
			middle := head + min(head, 4)
			style, _ := anim.tone(stops, at, middle, motion.RGB{})
			if r, _, _, ok := style.ForegroundRGB(); !ok || r > 50 {
				t.Errorf("weak fade at width %d: %d", width, r)
			}
		}
	}
}

func TestFirePreset(t *testing.T) {
	f := Dots.WithPreset(Fire)
	var colors []theme.Style
	for i := range 24 {
		for _, ink := range f.StyledFrame(time.Duration(i)*f.Interval(), Palette{}) {
			if !slices.Contains(colors, ink) {
				colors = append(colors, ink)
			}
		}
	}
	if len(colors) < 3 {
		t.Errorf("fire colors: %v", colors)
	}
}

func TestScrollingWindows(t *testing.T) {
	on, off := theme.Fg256(208), theme.Fg256(244)
	for _, tc := range []struct {
		a                 Animation
		first, next, wrap string
	}{
		{Squares, "■■□□", "□■■□", "■□□■"},
		{Slants, "▰▰▰▱▱", "▱▰▰▰▱", "▰▰▱▱▰"},
		{Arrows, "▶▶▶▷▷▷", "▷▶▶▶▷▷", "▶▶▷▷▷▶"},
	} {
		a := tc.a.WithColors(on, off)
		end := a.Interval() * time.Duration(a.Width())
		if a.Frame(0) != tc.first || a.Frame(a.Interval()) != tc.next || a.Frame(end) != tc.first || a.Frame(end-a.Interval()) != tc.wrap {
			t.Errorf("scroll cycle: %s", tc.first)
		}
		for part, style := range a.StyledFrame(end-a.Interval(), Palette{}) {
			for _, ch := range part {
				if (strings.ContainsRune("■▰▶", ch) && style != on) || (strings.ContainsRune("□▱▷", ch) && style != off) {
					t.Errorf("wrong color on %c", ch)
				}
			}
		}
	}
}

func TestFadeSurface(t *testing.T) {
	t.Setenv("COLORFGBG", "15;default;24")
	a := Scan.WithFade(true).WithColors(theme.RGB(200, 200, 200))
	check := func(a Animation, red, green, blue uint8) {
		t.Helper()
		var tail theme.Style
		for _, style := range a.StyledFrame(0, Palette{}) {
			tail = style
		}
		if r, g, b, ok := tail.ForegroundRGB(); !ok || r != red || g != green || b != blue {
			t.Errorf("got %d %d %d, want %d %d %d", r, g, b, red, green, blue)
		}
	}
	check(a, 0, 95, 135)
	check(a.WithBackground(theme.BgRGB(20, 40, 60)), 20, 40, 60)
	check(a.WithColors(theme.Join(theme.BgRGB(20, 40, 60), theme.RGB(200, 200, 200))), 20, 40, 60)
}

func TestInvisibleFadeEnds(t *testing.T) {
	bg := theme.BgRGB(23, 45, 67)
	for _, tc := range []struct {
		a    Animation
		tick int
		want string
	}{
		{Scan, 0, "█▓▒░ "},
		{Bounce, 2, " ·●· "},
		{Squares, 3, "■  ■"},
		{Slants, 0, "▰▰▰  "},
		{Arrows, 0, "▶▶▶   "},
		{Dots, 5, " "},
		{Orbit, 5, " "},
		{Wave, 0, " ⠂⠄⡀"},
		{Bars, 0, " ▃▅"},
		{New(time.Second, "界x"), 5, "  x"},
	} {
		for _, a := range []Animation{tc.a.WithColors(theme.Style("31")), tc.a.WithPreset(Rainbow)} {
			a = a.WithFade(true).WithBackground(bg)
			var line strings.Builder
			for part, style := range a.DisplayFrame(time.Duration(tc.tick)*a.Interval(), Palette{}) {
				line.WriteString(part)
				if strings.TrimSpace(part) == "" {
					if r, g, b, ok := style.ForegroundRGB(); !ok || r != 23 || g != 45 || b != 67 {
						t.Errorf("%q: invisible cell has wrong color %q", tc.want, style)
					}
				}
			}
			if line.String() != tc.want || term.VisibleWidth(line.String()) != a.Width() {
				t.Errorf("got %q, want %q", line.String(), tc.want)
			}
		}
	}
}
