package bigtext_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

func ExampleRender() {
	for _, row := range bigtext.Render("HI", bigtext.Options{Font: bigtext.Block}) {
		fmt.Println(row)
	}
	// Output:
	// █   █ ▀█▀
	// █▄▄▄█  █
	// █   █  █
	// ▀   ▀ ▀▀▀
}

func TestFit(t *testing.T) {
	for _, tc := range []struct {
		w, h int
		want bigtext.Font
	}{
		{18, 7, bigtext.Large},
		{17, 7, bigtext.Block},
		{9, 4, bigtext.Block},
		{8, 4, bigtext.Compact},
		{5, 2, bigtext.Dots},
	} {
		got := bigtext.Render("hi", bigtext.Options{Font: bigtext.Large, Width: tc.w, Height: tc.h})
		want := bigtext.Render("HI", bigtext.Options{Font: tc.want})
		if len(got) > tc.h || term.VisibleWidth(strings.Join(got, "\n")) > tc.w || !slices.Equal(got, want) {
			t.Errorf("%d×%d: %q, want %q", tc.w, tc.h, got, want)
		}
	}
}

func TestPlainFallback(t *testing.T) {
	for _, tc := range []struct {
		text string
		opts bigtext.Options
		want string
	}{
		{"\x1b[91m東京\x1b[0m\nnext", bigtext.Options{}, "東京 next"},
		{"Hi", bigtext.Options{Height: 1}, "Hi"},
		{"Hi", bigtext.Options{Width: 2}, "Hi"},
		{"Hello", bigtext.Options{Width: 3}, "He…"},
	} {
		rows := bigtext.Render(tc.text, tc.opts)
		if len(rows) != 1 || rows[0] != tc.want {
			t.Errorf("fallback %q = %q", tc.text, rows)
		}
	}
	if len(bigtext.Render("  ", bigtext.Options{})) != 0 {
		t.Error("empty heading took space")
	}
}

func TestGlyphs(t *testing.T) {
	for r := '!'; r <= '~'; r++ {
		rows := bigtext.Render(string(r), bigtext.Options{})
		if len(rows) != 6 || strings.Join(rows, "") == "" {
			t.Errorf("missing glyph for %q", r)
		}
	}
	if !slices.Equal(bigtext.Render("Grüße", bigtext.Options{}), bigtext.Render("GRÜSSE", bigtext.Options{})) {
		t.Error("German capitals")
	}
}

func TestBanner(t *testing.T) {
	const want = ` █████╗  ██████╗ █████╗ ██████╗ ███████╗███╗   ███╗██╗   ██╗
██╔══██╗██╔════╝██╔══██╗██╔══██╗██╔════╝████╗ ████║╚██╗ ██╔╝
███████║██║     ███████║██║  ██║█████╗  ██╔████╔██║ ╚████╔╝
██╔══██║██║     ██╔══██║██║  ██║██╔══╝  ██║╚██╔╝██║  ╚██╔╝
██║  ██║╚██████╗██║  ██║██████╔╝███████╗██║ ╚═╝ ██║   ██║
╚═╝  ╚═╝ ╚═════╝╚═╝  ╚═╝╚═════╝ ╚══════╝╚═╝     ╚═╝   ╚═╝
`
	var out bytes.Buffer
	width := term.VisibleWidth(want)
	if err := bigtext.Write(&out, "Academy", bigtext.Options{Width: width}, theme.Fg256(208), theme.Fg256(130)); err != nil || out.String() != want {
		t.Fatalf("plain banner (%v):\n%s", err, out.String())
	}
	if rows := bigtext.Render("Academy", bigtext.Options{Width: width - 1}); len(rows) != 4 {
		t.Fatalf("expected smaller heading: %v", rows)
	}
}

func TestFontHeights(t *testing.T) {
	for _, font := range bigtext.Fonts {
		rows := bigtext.Render("Grüße", bigtext.Options{Font: font})
		if len(rows) != font.Height() {
			t.Errorf("%s: got %d rows", font, len(rows))
		}
		for w := 1; w <= 75; w += 3 {
			for h := 1; h <= font.Height(); h++ {
				rows := bigtext.Render("CLI-KIT", bigtext.Options{Font: font, Width: w, Height: h})
				if len(rows) > h || term.VisibleWidth(strings.Join(rows, "\n")) > w {
					t.Fatalf("%s exceeds %d x %d: %v", font, w, h, rows)
				}
			}
		}
	}
	for height, font := range map[int]bigtext.Font{5: bigtext.Solid, 3: bigtext.Mini} {
		got := bigtext.Render("Hello", bigtext.Options{Height: height})
		if !slices.Equal(got, bigtext.Render("Hello", bigtext.Options{Font: font})) {
			t.Errorf("height %d: %v", height, got)
		}
	}
}

func TestIntros(t *testing.T) {
	ink := theme.RGB(181, 91, 72)
	for _, intro := range bigtext.Intros[1:] {
		a := bigtext.Animation{Intro: intro, IntroDuration: time.Second}
		if !a.Animating(0) || a.Animating(time.Second) {
			t.Errorf("wrong duration for %s", intro)
		}
		first := a.Frame(0, 20, 5)
		mid := a.Frame(time.Second/2, 20, 5)
		last := a.Frame(time.Second, 20, 5)
		visible := 0
		for x := range 20 {
			if _, ok := first.Cell(x, 0, ink, false); ok {
				t.Errorf("%s visible before reveal", intro)
			}
			if color, ok := mid.Cell(x, 0, ink, false); ok {
				visible++
				if intro == bigtext.Fade && color == ink {
					t.Error("expected fading color")
				}
			}
			if color, ok := last.Cell(x, 0, ink, false); !ok || color != ink {
				t.Errorf("%s didn't settle", intro)
			}
		}
		if visible == 0 || (intro != bigtext.Fade && visible == 20) {
			t.Errorf("%s midpoint: %d visible", intro, visible)
		}
	}
}

func TestLoops(t *testing.T) {
	ink := theme.RGB(141, 83, 56)
	for _, loop := range bigtext.Loops[1:] {
		a := bigtext.Animation{Intro: bigtext.Wipe, Loop: loop, IntroDuration: time.Second, Period: 2 * time.Second}
		if _, ok := a.Frame(time.Second/2, 20, 5).Cell(18, 0, ink, false); ok {
			t.Errorf("%s interrupted intro", loop)
		}
		first := a.Frame(time.Second, 20, 5)
		if !first.Active() || first != a.Frame(3*time.Second, 20, 5) {
			t.Errorf("bad period for %s", loop)
		}
		next := a.Frame(2*time.Second, 20, 5)
		changed := false
		for x := range 20 {
			left, ok := first.Cell(x, 2, ink, false)
			right, shown := next.Cell(x, 2, ink, false)
			if !ok || !shown {
				t.Errorf("%s hid letters", loop)
			}
			changed = changed || left != right
		}
		if !changed {
			t.Errorf("%s did not change color", loop)
		}
	}
}

func TestPlayPipe(t *testing.T) {
	var out bytes.Buffer
	a := bigtext.Animation{Intro: bigtext.Split, Loop: bigtext.Fire}
	if err := a.Play(t.Context(), &out, "Hi", bigtext.Options{Font: bigtext.Mini}, "", ""); err != nil {
		t.Fatal(err)
	}
	want := strings.Join(bigtext.Render("Hi", bigtext.Options{Font: bigtext.Mini}), "\n") + "\n"
	if out.String() != want {
		t.Fatalf("expected one static heading, got %q", out.String())
	}
}

func TestCustomPaletteAndSpeed(t *testing.T) {
	ink := theme.RGB(255, 255, 255)
	for _, loop := range bigtext.Loops {
		a := bigtext.Animation{Loop: loop, Period: time.Second, Intro: bigtext.Wipe, IntroDuration: time.Second, Speed: 2}
		custom := a.WithColors(theme.RGB(0, 0, 45), theme.RGB(0, 0, 250))
		if a.HasColors() || !custom.HasColors() || custom.WithColors().HasColors() {
			t.Error("unexpected palette mutation")
		}
		if _, ok := custom.Frame(250*time.Millisecond, 10, 5).Cell(9, 0, ink, false); ok {
			t.Errorf("%s: reveal finished early", loop)
		}
		first := custom.Frame(500*time.Millisecond, 10, 5)
		if _, ok := first.Cell(9, 0, ink, false); !ok {
			t.Errorf("%s: speed ignored", loop)
		}
		if first != custom.Frame(time.Second, 10, 5) {
			t.Errorf("%s: loop didn't repeat at double speed", loop)
		}
		for x := range 10 {
			color, ok := first.Cell(x, 2, ink, false)
			r, g, b, known := color.ForegroundRGB()
			if !ok || !known || r != 0 || g != 0 || b < 45 || b > 250 {
				t.Errorf("%s: expected blue, got %v", loop, color)
			}
		}
	}
	anim := bigtext.Animation{Loop: bigtext.Fire}.WithColors(theme.RGB(255, 0, 0))
	frame := anim.Frame(0, 1, 7)
	cold, _ := frame.Cell(0, 0, ink, false)
	hot, _ := frame.Cell(0, 6, ink, false)
	if cold == hot {
		t.Fatal("monochrome fire lost its intensity variation")
	}
}
