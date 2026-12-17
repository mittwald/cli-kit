package tui

import (
	"strings"
	"testing"
	"time"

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

func TestBigTextPlayback(t *testing.T) {
	b := NewBigText("Hi").SetHeight(3).SetAnimation(bigtext.Animation{Intro: bigtext.Wipe, IntroDuration: time.Second})
	app := New(b)
	h := NewHeadless(app, 40, 8)
	if !app.moving() || strings.TrimSpace(h.Screen()) != "" {
		t.Fatalf("expected start of reveal: %q", h.Screen())
	}
	w, rows := b.Size(40, 8)
	if rows != 3 {
		t.Fatalf("height %d", rows)
	}
	b.stamp = time.Now().Add(-2 * time.Second)
	h.Draw()
	if app.moving() || strings.TrimSpace(h.Screen()) == "" {
		t.Fatalf("reveal didn't finish: %q", h.Screen())
	}
	if fw, fh := b.Size(40, 8); fw != w || fh != rows {
		t.Fatal("layout shifted")
	}
	full := h.Screen()
	b.SetLoop(bigtext.Fire)
	h.Draw()
	if !app.moving() || h.Screen() != full {
		t.Fatal("loop restarted intro or changed lettering")
	}
	b.SetActive(false)
	at := b.elapsed
	h.Draw()
	if app.moving() || b.elapsed != at {
		t.Fatal("paused heading advanced")
	}
	b.SetActive(true).SetLoop(bigtext.None).Replay()
	h.Draw()
	if !app.moving() || strings.TrimSpace(h.Screen()) != "" {
		t.Fatal("intro didn't replay")
	}
	b.SetIntro(bigtext.None)
	h.Draw()
	if app.moving() || h.Screen() != full {
		t.Fatal("static heading did not return")
	}
	b.SetText("  ").SetLoop(bigtext.Fire)
	if app.moving() {
		t.Fatal("empty heading required a redraw")
	}
}

func TestBigTextSpeed(t *testing.T) {
	b := NewBigText("Hi").SetFont(bigtext.Solid).SetLoop(bigtext.Fire).SetActive(false)
	b.elapsed = 500 * time.Millisecond
	h := NewHeadless(New(b), 40, 8)
	before := h.buf.at(0, 0).style
	b.SetSpeed(2)
	h.Draw()
	if b.elapsed != 250*time.Millisecond || h.buf.at(0, 0).style != before {
		t.Fatal("speed change jumped to another frame")
	}
	b.SetColors(theme.RGB(0, 0, 240))
	h.Draw()
	if r, g, blue, ok := h.buf.at(0, 0).style.ForegroundRGB(); !ok || r != 0 || g != 0 || blue == 0 {
		t.Fatal("custom palette ignored")
	}
}
