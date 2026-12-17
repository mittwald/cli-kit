package bigtext_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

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
