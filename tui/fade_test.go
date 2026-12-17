package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/spinner"
	"github.com/mittwald/cli-kit/theme"
)

type fadeDriver struct {
	driver
	out string
}

func (d *fadeDriver) size() (int, int)     { return 80, 20 }
func (d *fadeDriver) write(s string) error { d.out += s; return nil }
func (d *fadeDriver) colored() bool        { return true }

func TestFadeQuery(t *testing.T) {
	s := NewSpinner("").SetAnimation(spinner.Scan).SetActive(false).SetStyle(theme.RGB(200, 200, 200))
	a := New(s)
	d := new(fadeDriver)
	draw := func() {
		t.Helper()
		if err := a.draw(d); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	if strings.Contains(d.out, backgroundQuery) {
		t.Fatal("queried without fade")
	}
	s.SetFade(true)
	draw()
	draw()
	if strings.Count(d.out, backgroundQuery) != 1 {
		t.Fatal("expected one background query")
	}
	var keys string
	a.Keymap().Bind("before", func() { keys += "a" }, "a")
	a.Keymap().Bind("after", func() { keys += "b" }, "b")
	for _, part := range []string{"a\x1b]", "11;rgb:1414/2828/", "3c3c\x1b", "\\b"} {
		a.feed([]byte(part), true)
	}
	if keys != "ab" || len(a.input) != 0 || a.fade.color != theme.BgRGB(20, 40, 60) {
		t.Fatalf("after OSC: keys %q, pending %q, background %v", keys, a.input, a.fade.color)
	}
	draw()
	tail := a.prev.at(4, 0).style
	if r, g, b, ok := tail.ForegroundRGB(); !ok || r != 20 || g != 40 || b != 60 {
		t.Fatalf("wrong faded color: %v", tail)
	}
	s.SetBackground(theme.BgRGB(100, 100, 100))
	draw()
	if r, _, _, _ := a.prev.at(4, 0).style.ForegroundRGB(); r != 100 {
		t.Fatal("explicit background ignored")
	}
}

func TestFadeExplicitSurface(t *testing.T) {
	s := NewSpinner("").SetAnimation(spinner.Scan.WithFade(true)).SetActive(false).SetStyle(theme.RGB(200, 200, 200))
	a := New(s.SetBackground(theme.Bg256(234)))
	d := new(fadeDriver)
	if err := a.draw(d); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(d.out, backgroundQuery) {
		t.Fatal("unnecessary query")
	}
	b := NewBigText("Hi").SetFont(bigtext.Solid).SetIntro(bigtext.Fade).SetActive(false).SetStyle(theme.RGB(200, 200, 200))
	b.elapsed = 375 * time.Millisecond
	a = New(b)
	if err := a.draw(d); err != nil {
		t.Fatal(err)
	}
	a.feed([]byte("\x1b]11;rgb:14/28/3c\a"), true)
	if err := a.draw(d); err != nil {
		t.Fatal(err)
	}
	if r, g, b, ok := a.prev.at(0, 0).style.ForegroundRGB(); !ok || r != 110 || g != 120 || b != 130 {
		t.Fatalf("wrong fade: %d %d %d", r, g, b)
	}
}

func TestBackgroundReply(t *testing.T) {
	for _, s := range []string{"", "1/2/3", "rgb:1g/22/33", "rgb:/22/33", "rgb:ff/ee", "rgb:fff/00000/ccc"} {
		if _, ok := parseBackground(s); ok {
			t.Errorf("accepted %q", s)
		}
	}
	if bg, ok := parseBackground("rgb:f/0/8"); !ok || bg != theme.BgRGB(255, 0, 136) {
		t.Errorf("short color: %q", bg)
	}
}
