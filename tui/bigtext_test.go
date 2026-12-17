package tui

import (
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/theme"
)

func TestBigText(t *testing.T) {
	b := NewBigText("A").SetAlign(AlignCenter).SetStyle(theme.Fg256(208)).SetShadow(theme.Fg256(130))
	h := NewHeadless(New(b), 12, 6)
	if got := h.Lines()[0]; got != "   █████╗" {
		t.Fatalf("centered banner: %q", got)
	}
	for x, want := range map[int]uint8{3: 208, 8: 130} {
		fg, _, _ := colors(h.buf.at(x, 0).style)
		if !fg.known || fg.c != palette256(want) {
			t.Errorf("column %d: %v", x, fg)
		}
	}
	b.SetGradient(MittwaldGradient...).SetShadow("").SetAlign(AlignRight)
	h.Draw()
	if h.buf.at(5, 0).style == h.buf.at(6, 0).style || h.buf.at(5, 0).style != h.buf.at(5, 1).style {
		t.Errorf("gradient did not follow columns: %s", h.Screen())
	}
	b.SetText("Hi").SetFont(bigtext.Block).SetGradient()
	h.Resize(10, 4)
	if !strings.HasPrefix(h.Screen(), " █   █ ▀█▀") {
		t.Fatal(h.Screen())
	}
	h.Resize(4, 1)
	if h.Screen() != "  Hi" {
		t.Fatal(h.Screen())
	}
}

func TestBigTextNarrow(t *testing.T) {
	b := NewBigText("CLI-KIT")
	for w := 1; w < 90; w++ {
		for h := 1; h <= 8; h++ {
			sw, sh := b.Size(w, h)
			if sw > w || sh > h || sw == 0 || sh == 0 {
				t.Fatalf("size %d × %d for %d × %d", sw, sh, w, h)
			}
		}
	}
}
