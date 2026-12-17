package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

func TestAgeUnitColors(t *testing.T) {
	const value = (365+30+1)*dayDuration + time.Hour + time.Minute + time.Second
	for name, schemes := range Schemes {
		for _, th := range []Theme{schemes.Dark, schemes.Light} {
			field := NewAgeInput(value).SetPresets(value, 5*time.Second)
			h := NewHeadless(New(VBox(Fit(field)), WithTheme(th)), 90, 6)
			check := func(row int, want string) {
				t.Helper()
				if !strings.HasPrefix(h.Lines()[row], " "+want) {
					t.Fatal(h.Screen())
				}
				for i, ch := range want {
					cell := h.buf.at(1+i, row)
					fg, _, _ := colors(cell.style)
					expected := th.Text
					if ch >= 'a' && ch <= 'z' {
						expected = th.Muted
					}
					wantFG, _, _ := colors(readable(theme.Join(background(cell.style), expected)))
					if fg != wantFG {
						t.Errorf("%s %q at %d: got %v, want %v", name, want, i, fg, wantFG)
					}
				}
			}
			check(0, "1y 1mo 1d 1h 1m 1s")
			h.Press("f2")
			check(1, "1y 1mo 1d 1h 1m 1s")
			check(2, "5s")
			h.Press("esc")
			field.SetFormat(AgeLong)
			h.Draw()
			check(0, "1 year, 1 month, 1 day, 1 hour, 1 minute, 1 second")
			h.Type("5h 5m 5s")
			check(0, "5h 5m 5s")
		}
	}
}

func TestAgeColorsPreserveText(t *testing.T) {
	th := Schemes[theme.SchemeNexus].Dark
	for _, s := range []string{"1d 2h 5m 5s", "1.5 hours, 30 min", "1h30m", "2D 3H", "0s", "5", ""} {
		if got := th.AgeLine(s).String(); got != s {
			t.Errorf("%q became %q", s, got)
		}
		for _, span := range PlainTheme.AgeLine(s) {
			if span.Style != "" {
				t.Errorf("plain theme added a color to %q", s)
			}
		}
	}
	field := NewAgeInput(5*time.Hour + 5*time.Minute + 5*time.Second)
	h := NewHeadless(New(field, WithTheme(th)), 6, 1)
	h.Press("left")
	if x, y := h.Cursor(); x != 5 || y != 0 || h.Screen() != " 5m 5s" {
		t.Errorf("scrolled text %q, cursor %d,%d", h.Screen(), x, y)
	}
}
