package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

func TestDateExamples(t *testing.T) {
	ref := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	d := NewDateTimeInput(DateOnly, ref)
	th := Schemes[theme.SchemeNexus].Dark
	h := NewHeadless(New(VBox(Fit(d)), WithTheme(th)), 70, 14)
	if _, rows := d.Size(70, 14); rows != 1 || h.Lines()[1] != "" {
		t.Fatal("examples must be opt-in")
	}
	d.SetShowExamples(true)
	h.Draw()
	if !strings.HasPrefix(h.Lines()[1], "examples: 3.12. · 24.12.26") {
		t.Fatal(h.Screen())
	}
	label, _, _ := colors(h.buf.at(0, 1).style)
	dot, _, _ := colors(h.buf.at(16, 1).style)
	sep, _, _ := colors(th.KeySep)
	muted, _, _ := colors(th.Muted)
	if label != dot || label == sep || label == muted || h.buf.at(10, 1).style != th.Muted {
		t.Errorf("unexpected label, dot or sample color: %v %v", label, dot)
	}
	d.SetDateFormat(DateMDY)
	h.Draw()
	if !strings.HasPrefix(h.Lines()[1], "examples: 12/3 · 12/24/26") {
		t.Fatal(h.Screen())
	}
	d.SetHint("Try  週末\n100%\x1b[31m!")
	h.Draw()
	if !strings.HasPrefix(h.Lines()[1], "Try  週末 100%!   examples: 12/3") {
		t.Fatal(h.Screen())
	}
	d.SetShowExamples(false)
	h.Draw()
	if h.Lines()[1] != "Try  週末 100%!" {
		t.Fatal(h.Screen())
	}
	d.SetShowExamples(true)
	h.Draw()
	h.Press("f2")
	if !strings.Contains(h.Lines()[1], "December 2026") || strings.Contains(h.Screen(), "Try") {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if !strings.HasPrefix(h.Lines()[1], "Try  週末 100%!   examples: 12/3") {
		t.Fatal(h.Screen())
	}
	h.Resize(10, 2)
	if textWidth(h.Lines()[1]) > 10 || !strings.HasSuffix(h.Lines()[1], "…") {
		t.Fatal(h.Screen())
	}
	if _, rows := d.Size(10, 1); rows != 1 {
		t.Fatal("examples displaced the field")
	}
	d.SetHint("")
	h.Resize(70, 14)
	if !strings.HasPrefix(h.Lines()[1], "examples: 12/3") {
		t.Fatal(h.Screen())
	}
}

func TestRangeExamples(t *testing.T) {
	ref := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	r := NewDateTimeRangeInput(DateTime, ref)
	h := NewHeadless(New(VBox(Fit(r))), 90, 14)
	if _, rows := r.Size(80, 14); rows != 1 || strings.Contains(h.Screen(), "examples:") {
		t.Fatal(h.Screen())
	}
	r.SetShowExamples(true).SetShowDayCounts(true)
	h.Draw()
	if !strings.HasPrefix(h.Lines()[1], "1 day · 1 workday   examples: tomorrow 9am..11am") {
		t.Fatal(h.Screen())
	}
	r.SetHint("Start and end")
	h.Draw()
	if !strings.HasPrefix(h.Lines()[1], "1 day · 1 workday   Start and end   examples:") {
		t.Fatal(h.Screen())
	}
	h.Resize(32, 14)
	if !strings.Contains(h.Lines()[2], "1 day · 1 workday") || strings.TrimSpace(h.Lines()[3]) != "Start and end" || !strings.Contains(h.Lines()[4], "examples:") {
		t.Fatal(h.Screen())
	}
	r.SetShowExamples(false)
	h.Draw()
	if !strings.Contains(h.Lines()[2], "1 day · 1 workday") || !strings.Contains(h.Screen(), "Start and end") || strings.Contains(h.Screen(), "examples:") {
		t.Fatal(h.Screen())
	}
	r.SetShowExamples(true).SetShowDayCounts(false)
	h.Draw()
	if strings.TrimSpace(h.Lines()[2]) != "Start and end" {
		t.Fatal(h.Screen())
	}
}
