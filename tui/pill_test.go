package tui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

func TestKeyLabel(t *testing.T) {
	for name, want := range map[string]string{
		"enter": "⏎", "esc": "esc", "space": "space", "tab": "tab", "shift+tab": "⇧-tab",
		"ctrl+s": "ctrl-s", "alt+1": "alt-1", "ctrl+shift+z": "ctrl-⇧-z", "ctrl+left": "ctrl-←",
		"f1": "f1", "+": "+", "ctrl++": "ctrl-+", "q": "q", "pgdown": "pgdn", "pgup": "pgup",
		"home": "home", "end": "end", "delete": "del", "backspace": "⇦",
	} {
		if got := KeyLabel(name); got != want {
			t.Errorf("KeyLabel(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestHints(t *testing.T) {
	th := DefaultTheme()
	l := Hints(th, Hint("refresh", "r", "ctrl+r"), Hint("cancel", "esc"))
	if l.String() != "r|ctrl-r refresh · esc cancel" {
		t.Fatalf("hints = %q", l.String())
	}
	if l[0].Style != th.Key || l[1].Style != th.KeySep || l[3].Style != th.KeyHelp || l[4].Style != th.Separator {
		t.Errorf("hint styles = %#v", l)
	}
}

func TestFormAlignsSwitches(t *testing.T) {
	a, b := NewSwitch("short", false), NewSwitch("a longer one", true)
	f := NewForm().Add("A", a).Add("B", b)
	h := NewHeadless(New(f), 40, 3)
	lines := h.Lines()
	off, on := strings.Index(lines[0], " OFF"), strings.Index(lines[2], " ON")
	if off < 0 || off != on {
		t.Errorf("states do not line up:\n%s\n%s", lines[0], lines[2])
	}
}

func TestTags(t *testing.T) {
	color := func(s string) theme.Style { return theme.Hashed(s, PastelColors) }
	l := Tags([]string{"Backup", "SSL"}, color, "2")
	if l.String() != "Backup · SSL" || l[1].Style != "2" {
		t.Fatalf("Tags = %q", l.String())
	}
	if l[0].Style != color("Backup") || l[2].Style != color("SSL") {
		t.Errorf("Tags styles = %#v", l)
	}
}

func TestSwitchLabelIsABadge(t *testing.T) {
	sw := NewSwitch("internal", true)
	other := NewButton("x", nil)
	a := New(VBox(Fit(sw), Fit(other)))
	h := NewHeadless(a, 20, 2)
	th := a.theme
	if h.buf.at(1, 0).style != th.Badge {
		t.Errorf("focused label = %q", h.buf.at(1, 0).style)
	}
	h.Press("tab")
	if h.buf.at(1, 0).style != th.BadgeBlurred {
		t.Errorf("label = %q", h.buf.at(1, 0).style)
	}
	if !strings.Contains(h.Lines()[0], " internal  ON") {
		t.Errorf("switch = %q", h.Lines()[0])
	}
}

func TestThemesHaveNoUnderline(t *testing.T) {
	for name, s := range Schemes {
		for _, th := range []Theme{s.Dark, s.Light} {
			for _, st := range []theme.Style{th.CursorBlurred, th.Field, th.FieldFocused, th.Match} {
				for p := range strings.SplitSeq(string(st), ";") {
					if p == "4" {
						t.Errorf("%s: an underline in %q", name, st)
					}
				}
			}
		}
	}
}

func TestSetCellsRefilters(t *testing.T) {
	l := NewList(func(s string) []Span { return []Span{{Text: s}} })
	l.SetItems([]string{"old"})
	l.SetFilter("old")
	l.SetCells(func(string) []Line { return []Line{Text("new", "")} })
	if len(l.Shown()) != 0 {
		t.Errorf("a row the filter no longer matches stays: %v", l.Shown())
	}
}

func TestBadgeWidth(t *testing.T) {
	for _, s := range []string{"OPEN", "WAITING", "ANSWERED"} {
		if got := BadgeWidth(s, 8, "").Text; textWidth(got) != 10 {
			t.Errorf("BadgeWidth(%q) = %q, want 10 cells", s, got)
		}
	}
	if got := BadgeWidth("OPEN", 8, "").Text; got != " OPEN     " {
		t.Errorf("BadgeWidth(OPEN) = %q, want it left-aligned", got)
	}
	if got := BadgeWidth("TOOLONGLABEL", 4, "").Text; textWidth(got) != 6 {
		t.Errorf("BadgeWidth cut = %q, want 6 cells", got)
	}
}

func TestColumnStyle(t *testing.T) {
	l := NewList(func(s string) []Span { return []Span{{Text: s}, {Text: s, Style: "38;5;196"}} })
	l.SetColumns(Column{Title: "A", Style: "38;5;42"}, Column{Title: "B", Style: "38;5;42"})
	l.SetItems([]string{"x", "y"})
	h := NewHeadless(New(l), 10, 3)
	h.Press("down")
	// Row x, without the cursor: the column paints the plain cell, the
	// cell's own color wins over it.
	if got := h.buf.at(1, 1).style; !strings.HasSuffix(string(got), "38;5;42") {
		t.Errorf("plain cell = %q, want the column's color", got)
	}
	if got := h.buf.at(4, 1).style; !strings.HasSuffix(string(got), "38;5;196") {
		t.Errorf("colored cell = %q, want its own color", got)
	}
	if got := h.buf.at(1, 0).style; strings.Contains(string(got), "38;5;42") {
		t.Errorf("header = %q, want no column color", got)
	}
}

func TestSolidWithKeepsTheText(t *testing.T) {
	white := theme.RGB(255, 255, 255)
	for _, c := range []theme.Style{theme.RGB(240, 190, 100), theme.RGB(94, 204, 150), theme.RGB(240, 98, 118)} {
		s := SolidWith(c, white)
		fg, bg, _ := colors(s)
		if fg.c != (rgb{255, 255, 255}) {
			t.Errorf("SolidWith(%q) text = %v, want white", c, fg.c)
		}
		if contrast(fg.c, bg.c) < minContrast {
			t.Errorf("SolidWith(%q) = %q reads at %.2f", c, s, contrast(fg.c, bg.c))
		}
	}
}

func TestCursorRunsEdgeToEdge(t *testing.T) {
	l := NewList(func(s string) []Span { return []Span{{Text: s}} })
	l.SetItems([]string{"a", "b", "c", "d"})
	a := New(l)
	h := NewHeadless(a, 10, 2)
	bg := background(a.theme.Cursor)
	for _, x := range []int{0, 9} {
		if got := background(h.buf.at(x, 0).style); got != bg {
			t.Errorf("cell %d of the cursor row = %q, want the cursor's background %q", x, got, bg)
		}
	}
}

func TestHorizontalRadioClick(t *testing.T) {
	r := NewRadioGroup([]string{"a", "b", "c"}, 0).SetHorizontal(true)
	h := NewHeadless(New(r), 30, 1)
	line := h.Lines()[0]
	x := textWidth(line[:strings.Index(line, "c")])
	r.HandleMouse(Mouse{X: x, Button: MouseLeft, Action: MousePress})
	if r.Selected() != 2 {
		t.Errorf("click on c at %d selected %d in %q", x, r.Selected(), h.Lines()[0])
	}
}

func TestMarkSitsOnALeadingBadge(t *testing.T) {
	badge := theme.Join(theme.BgRGB(200, 0, 0), theme.RGB(255, 255, 255))
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{{Badge(s, badge)}} })
	l.SetColumns(Column{Title: "S"})
	l.SetItems([]string{"a", "b", "c"})
	a := New(l)
	h := NewHeadless(a, 10, 4)
	h.Press("space", "space") // marks a and b, moves to c
	for _, y := range []int{1, 2} {
		if got := h.buf.at(0, y); got.text != "▌" || background(got.style) != background(badge) {
			t.Errorf("mark of row %d = %q in %q, want ▌ on the badge", y, got.text, got.style)
		}
		if got := h.buf.at(1, y); background(got.style) != background(badge) {
			t.Errorf("cell after the mark of row %d = %q, want the badge", y, got.style)
		}
	}
}

func TestDialogFitsItsTitle(t *testing.T) {
	d := NewDialog("Labels (3 tickets)", NewLabel("x", ""), NewButton("Save", nil)).
		SetKeys(Hint("check", "space"), Hint("all", "a"), Hint("none", "n"), Hint("save", "ctrl+s"))
	a := New(VBox())
	a.Push(d, LayerOptions{})
	h := NewHeadless(a, 120, 20)
	if !strings.Contains(h.Screen(), "Labels (3 tickets)") {
		t.Errorf("title cut:\n%s", h.Screen())
	}
}

func TestFormArrowsMoveAndSwitch(t *testing.T) {
	in := NewInput()
	sw := NewSwitch("on", false)
	f := NewForm().Add("A", in).Add("B", sw)
	a := New(f)
	h := NewHeadless(a, 40, 5)
	h.Press("down")
	if a.Focused() != Focusable(sw) {
		t.Fatal("↓ did not move to the switch")
	}
	h.Press("right")
	if !sw.Value() {
		t.Error("→ did not turn the switch on")
	}
	h.Press("left")
	if sw.Value() {
		t.Error("← did not turn the switch off")
	}
	h.Press("up")
	if a.Focused() != Focusable(in) {
		t.Error("↑ did not move back to the input")
	}
}

func TestOverlayCoversARow(t *testing.T) {
	o := NewOverlay(NewLabel("a\nb\nc", ""), NewLabel("BAR", ""))
	h := NewHeadless(New(o), 10, 3)
	if strings.Contains(h.Screen(), "BAR") {
		t.Fatal("hidden bar drawn")
	}
	o.SetHidden(false)
	h.Draw()
	if got := h.Lines(); got[2] != "BAR" || got[0] != "a" {
		t.Errorf("bottom overlay = %q", got)
	}
	o.SetRow(1)
	h.Draw()
	if got := h.Lines(); got[1] != "BAR" || got[2] != "c" {
		t.Errorf("row 1 overlay = %q", got)
	}
	o2 := NewOverlay(NewLabel("underlying row", ""), NewLabel("BAR", "")).SetHidden(false)
	h2 := NewHeadless(New(o2), 20, 1)
	if got := h2.Lines()[0]; got != "BAR" {
		t.Errorf("covered row = %q, want only the bar", got)
	}
}

func TestColumnFillAndNoHeader(t *testing.T) {
	badge := theme.Join(theme.BgRGB(200, 0, 0), theme.RGB(255, 255, 255))
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, ""), {Badge("x", badge)}} }).
		SetColumns(Column{}, Column{Grow: 1, Fill: true}).SetGutter(1)
	l.SetItems([]string{"a", "b"})
	h := NewHeadless(New(l), 12, 2)
	if got := h.Lines(); got[0] != " a  x" {
		t.Errorf("rows = %q, want no header and a gutter of 1", got)
	}
	if background(h.buf.at(10, 1).style) != background(badge) {
		t.Errorf("end of the column = %q, want the badge's background", h.buf.at(10, 1).style)
	}
}

func TestOverlayHidesACoveredCursor(t *testing.T) {
	in := NewInput()
	o := NewOverlay(in, NewLabel("BAR", "")).SetHidden(false)
	h := NewHeadless(New(o), 20, 1)
	if x, y := h.Cursor(); x >= 0 || y >= 0 {
		t.Errorf("cursor at %d,%d under the bar", x, y)
	}
}

func TestButtonArrowsMove(t *testing.T) {
	a := New(NewLabel("", ""))
	h := NewHeadless(a, 60, 12)
	a.Confirm("Delete?", "Really?", func() {})
	h.Draw()
	first := a.Focused()
	for _, k := range []string{"right", "down"} {
		h.Press(k)
		if a.Focused() == first {
			t.Fatalf("%s did not move from the first button", k)
		}
		h.Press("left")
		if a.Focused() != first {
			t.Fatal("← did not move back to the first button")
		}
	}
	h.Press("down")
	h.Press("up")
	if a.Focused() != first {
		t.Error("↑ did not move back to the first button")
	}
}

func TestMarkedRowKeepsItsColors(t *testing.T) {
	badge := theme.Join(theme.BgRGB(200, 0, 0), theme.RGB(255, 255, 255))
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{{Badge(s, badge)}, Text("x", "")} })
	l.SetColumns(Column{Title: "S"}, Column{Title: "T", Style: theme.RGB(0, 200, 0)})
	l.SetItems([]string{"a", "b"})
	a := New(l)
	h := NewHeadless(a, 12, 3)
	th := a.Theme()
	h.Press("space") // marks a, moves to b
	if background(h.buf.at(2, 1).style) != background(badge) {
		t.Errorf("badge of a marked row = %q, want its own background", h.buf.at(2, 1).style)
	}
	line := h.Lines()[1]
	x := textWidth(line[:strings.Index(line, "x")])
	cell := h.buf.at(x, 1).style
	if background(cell) != background(th.Marked) {
		t.Errorf("cell of a marked row = %q, want the background of Marked", cell)
	}
	if fg, _, _ := colors(cell); fg.c != (rgb{0, 200, 0}) {
		t.Errorf("cell of a marked row = %q, want its column's color", cell)
	}
	if end := h.buf.at(10, 1).style; background(end) != background(th.Marked) {
		t.Errorf("end of a marked row = %q, want the background of Marked", end)
	}
	if fg, _, _ := colors(h.buf.at(0, 1).style); !fg.known || fg.c != func() rgb { c, _, _ := colors(th.Mark); return c.c }() {
		t.Errorf("mark = %q, want Mark", h.buf.at(0, 1).style)
	}
}

func TestViewportTrackAndRule(t *testing.T) {
	v := NewViewport().SetTrack(true)
	v.SetLines([]Line{Text("a", "")})
	h := NewHeadless(New(HBox(Grow(v), Fixed(1, VRule{}))), 6, 3)
	for y := range 3 {
		if got := h.buf.at(4, y).text; got != "│" {
			t.Errorf("track row %d = %q", y, got)
		}
		if got := h.buf.at(5, y).text; got != "│" {
			t.Errorf("rule row %d = %q", y, got)
		}
	}
}

func TestCursorAndMarkKeepColors(t *testing.T) {
	badge := SolidWith(theme.RGB(240, 98, 118), theme.RGB(255, 255, 255))
	muted := theme.RGB(150, 150, 160)
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s+" ", badge), Text("x", muted)} })
	l.SetColumns(Column{Title: "S"}, Column{Title: "T"})
	l.SetItems([]string{"a", "b", "c"})
	h := NewHeadless(New(l, WithTheme(Schemes[theme.SchemeDefault].Dark)), 20, 4)
	h.Press("space") // marks a; the cursor on b, c plain
	line := h.Lines()[3]
	x := textWidth(line[:strings.Index(line, "x")])
	for _, at := range [][2]int{{1, 0}, {x, 0}} {
		want, wantBg, _ := colors(h.buf.at(at[0], 3).style)
		for _, y := range []int{1, 2} {
			fg, bg, _ := colors(h.buf.at(at[0], y).style)
			if fg != want {
				t.Errorf("cell %d of row %d = %v, want %v as on a plain row", at[0], y, fg, want)
			}
			if wantBg.known && bg != wantBg {
				t.Errorf("cell %d of row %d on %v, want its own %v", at[0], y, bg, wantBg)
			}
		}
	}
}

func TestSelectionRescuesAVanishingColor(t *testing.T) {
	th := Schemes[theme.SchemeDefault].Dark
	_, marked, _ := colors(th.Marked)
	// A foreground in the color of the marked row's background.
	same := theme.RGB(marked.c.r, marked.c.g, marked.c.b)
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, ""), Text("x", same)} })
	l.SetColumns(Column{Title: "S"}, Column{Title: "T"})
	l.SetItems([]string{"a", "b"})
	h := NewHeadless(New(l, WithTheme(th)), 12, 3)
	h.Press("space") // marks a
	line := h.Lines()[1]
	x := textWidth(line[:strings.Index(line, "x")])
	fg, bg, _ := colors(h.buf.at(x, 1).style)
	if contrast(fg.c, bg.c) < underContrast {
		t.Errorf("cell on a marked row = %v on %v, want it shaded to show", fg, bg)
	}
}

func TestOverlayTakesClicksOnItsRow(t *testing.T) {
	pressed := false
	b := NewButton("go", func() { pressed = true })
	o := NewOverlay(b, NewLabel("BAR", "")).SetHidden(false).SetRow(0)
	h := NewHeadless(New(o), 10, 1)
	h.Click(1, 0)
	if pressed {
		t.Error("a click on the bar pressed the button under it")
	}
}

func TestTitlesAlignWithTheTitleBar(t *testing.T) {
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, ""), Text("x", "")} })
	l.SetColumns(Column{Title: "STATUS"}, Column{Title: "ID"})
	l.SetItems([]string{"waiting"})
	g := NewGuide()
	l.SetGuide(g)
	p := NewPanel("T", l).SetGuide(g)
	p.SetPadding(0)
	p.SetTitleLine(Line{{Text: "T"}, {Text: "rest"}})
	top := NewTitleBar(func() Line { return Line{{Text: "APP"}, {Text: Tab}, {Text: "page"}} }, nil).SetGuide(g)
	h := NewHeadless(New(VBox(Fit(top), Grow(p))), 40, 5)
	lines := h.Lines()
	// The badge is as wide as the name of the tool and a blank on either
	// side, the text after it starts where the page does.
	page := strings.Index(lines[0], "page")
	if page != 6 {
		t.Errorf("title bar text at %d, want 6:\n%s", page, h.Screen())
	}
	if got := strings.Index(lines[1], "rest"); got != page {
		t.Errorf("panel title text at %d, want %d:\n%s", got, page, h.Screen())
	}
	badge := background(h.buf.at(0, 1).style)
	if got := background(h.buf.at(4, 1).style); got != badge {
		t.Error("title badge narrower than the name of the tool and two blanks")
	}
	if got := background(h.buf.at(5, 1).style); got == badge {
		t.Error("title badge covers the gap before its text")
	}
}

func TestColumnFillCoversEverySpan(t *testing.T) {
	fill := theme.BgRGB(0, 0, 200)
	l := NewList[string](nil).SetCells(func(s string) []Line {
		return []Line{{{Text: "a", Style: fill}, {Text: "b", Style: theme.RGB(255, 255, 0)}}}
	})
	l.SetColumns(Column{Grow: 1, Fill: true})
	l.SetItems([]string{"x", "y"})
	h := NewHeadless(New(l), 10, 2)
	line := h.Lines()[1]
	x := textWidth(line[:strings.Index(line, "b")])
	if got := background(h.buf.at(x, 1).style); got != fill {
		t.Errorf("second span on %q, want %q", got, fill)
	}
}

func TestLeadingCellCoversEverySpan(t *testing.T) {
	fill := theme.BgRGB(0, 0, 200)
	l := NewList[string](nil).SetCells(func(s string) []Line {
		return []Line{{{Text: "a", Style: fill}, {Text: "b", Style: theme.RGB(255, 255, 0)}}, Text("z", "")}
	})
	l.SetColumns(Column{Title: "S"}, Column{Title: "T"})
	l.SetItems([]string{"x", "y"})
	h := NewHeadless(New(l), 10, 3)
	for _, y := range []int{1, 2} {
		line := h.Lines()[y]
		x := textWidth(line[:strings.Index(line, "b")])
		if got := background(h.buf.at(x, y).style); got != fill {
			t.Errorf("row %d: second span on %q, want %q", y, got, fill)
		}
	}
}

func TestCursorOnAMarkedRow(t *testing.T) {
	th := Schemes[theme.SchemeDefault].Dark
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, "")} })
	l.SetItems([]string{"a", "b"})
	h := NewHeadless(New(l, WithTheme(th)), 10, 2)
	h.Press("space", "up") // marks a, back on it
	for _, x := range []int{0, 5, 9} {
		if got := background(h.buf.at(x, 0).style); got != background(th.CursorMarked) {
			t.Errorf("cell %d of a marked row under the cursor on %q, want %q", x, got, background(th.CursorMarked))
		}
	}

	if got := h.buf.at(0, 0); got.text != "▌" {
		t.Errorf("mark = %q, want ▌", got.text)
	} else if fg, _, _ := colors(got.style); fg.c != (rgb{255, 255, 255}) {
		t.Errorf("mark = %q, want white", got.style)
	}
}

func TestLeadingCellCoversEverySpanWithoutColumns(t *testing.T) {
	fill := theme.BgRGB(0, 0, 200)
	l := NewList[string](nil).SetCells(func(s string) []Line {
		return []Line{{{Text: "a", Style: fill}, {Text: "b", Style: theme.RGB(255, 255, 0)}}}
	})
	l.SetItems([]string{"x", "y"})
	h := NewHeadless(New(l), 10, 2)
	for _, y := range []int{0, 1} {
		line := h.Lines()[y]
		x := textWidth(line[:strings.Index(line, "b")])
		if got := background(h.buf.at(x, y).style); got != fill {
			t.Errorf("row %d: second span on %q, want %q", y, got, fill)
		}
	}
}

func TestTitlesRealignAfterATable(t *testing.T) {
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, ""), Text("x", "")} })
	l.SetColumns(Column{Title: "A LONG FIRST COLUMN"}, Column{Title: "B"})
	l.SetItems([]string{"a"})
	g := NewGuide()
	l.SetGuide(g)
	table := NewPanel("T", l).SetGuide(g)
	plain := NewPanel("", NewLabel("x", "")).SetGuide(g)
	plain.SetTitleLine(Line{{Text: "T"}, {Text: "rest"}})
	pages := NewPages()
	pages.Add("table", table)
	pages.Add("plain", plain)
	h := NewHeadless(New(pages), 40, 4)
	pages.Show("plain")
	h.Draw()
	if got := strings.Index(h.Lines()[0], "rest"); got != 4 {
		t.Errorf("title text at %d after the table page, want 4:\n%s", got, h.Screen())
	}
}

func TestColumnFillTakesTheColumnBackground(t *testing.T) {
	fill := theme.BgRGB(0, 0, 200)
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, "")} })
	l.SetColumns(Column{Grow: 1, Fill: true, Style: fill})
	l.SetItems([]string{"x", "y"})
	h := NewHeadless(New(l), 10, 2)
	if got := background(h.buf.at(6, 1).style); got != fill {
		t.Errorf("column end on %q, want %q", got, fill)
	}
}

func TestHeaderFill(t *testing.T) {
	th := Schemes[theme.SchemeDefault].Dark
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, ""), Text(s, "")} })
	l.SetColumns(Column{Title: "A"}, Column{Title: "B"})
	l.SetItems([]string{"xxx"})
	h := NewHeadless(New(l, WithTheme(th)), 20, 2)
	for x := range 20 {
		if got := background(h.buf.at(x, 0).style); got != background(th.HeaderFill) {
			t.Errorf("header at %d on %q, want %q", x, got, background(th.HeaderFill))
		}
	}
}

func TestShimmerPacesAndPauses(t *testing.T) {
	s := NewShimmer("tool")
	bar := NewTitleBar(func() Line { return s.Line() }, nil)
	a := New(bar, WithIdlePause(time.Minute))
	a.Watch(s)
	h := NewHeadless(a, 20, 1)
	if got := a.pace(); got != 250*time.Millisecond {
		t.Errorf("pace = %v, want 250ms", got)
	}
	a.lastInput = time.Now().Add(-2 * time.Minute)
	if got := a.pace(); got != 0 {
		t.Errorf("pace after two idle minutes = %v, want none", got)
	}
	h.Press("x")
	if got := a.pace(); got != 250*time.Millisecond {
		t.Errorf("pace after a key = %v, want 250ms", got)
	}
}

func TestFramesReuseTheBuffer(t *testing.T) {
	h := NewHeadless(New(NewLabel("x", "")), 10, 2)
	first := h.buf
	h.Draw()
	h.Draw()
	if h.buf != first && h.app.spare != first {
		t.Error("frames allocate new buffers")
	}
	if got := testing.AllocsPerRun(20, h.Draw); got > 40 {
		t.Errorf("a frame of a label allocates %v times", got)
	}
}

func TestBubbleFillsItsRowsAndSitsRight(t *testing.T) {
	fill := theme.BgRGB(1, 2, 3)
	th := Theme{BubbleOut: fill}
	rows := th.Bubble(Bubble{Shape: BubbleFilled, Kind: MessageOut, Head: Text("Ann", theme.Bold), Body: []Line{Text("one two three", "")}, MaxWidth: 8}, 20)
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want 4: %q", len(rows), rows)
	}
	for _, r := range rows {
		if r.Width() != 20 {
			t.Errorf("row %q is %d wide, want 20", r.String(), r.Width())
		}
		for _, s := range r[1:] {
			if !strings.Contains(string(s.Style), string(fill)) {
				t.Errorf("span %q of %q lacks the fill", s.Text, r.String())
			}
		}
	}
	if rows[0][1].Style == rows[1][1].Style {
		t.Errorf("head row has the fill of the body: %q", rows[0][1].Style)
	}
	if got := rows[1].String(); got != "              one   " {
		t.Errorf("row = %q", got)
	}
}

func TestBubbleShapes(t *testing.T) {
	head := []Line{Text("Ann · 1m ago", "")}
	body := []Line{Text("hi there", "")}
	for _, c := range []struct {
		shape BubbleShape
		kind  MessageKind
		want  []string
	}{
		{BubbleRuled, MessageIn, []string{
			"╭──────────────╮",
			"│ Ann · 1m ago │",
			"├──────────────┤",
			"│ hi there     │",
			"╰──────────────╯",
		}},
		{BubbleAbove, MessageIn, []string{
			" Ann · 1m ago",
			"╭──────────╮",
			"│ hi there │",
			"╰──────────╯",
		}},
		{BubbleAbove, MessageOut, []string{
			"       Ann · 1m ago",
			"        ╭──────────╮",
			"        │ hi there │",
			"        ╰──────────╯",
		}},
	} {
		rows := Theme{}.Bubble(Bubble{Shape: c.shape, Kind: c.kind, Head: head[0], Body: body, MaxWidth: 20}, 20)
		var got []string
		for _, r := range rows {
			got = append(got, r.String())
		}
		if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s %d:\n%s\nwant\n%s", c.shape, c.kind, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

func TestFilledBubbleWithoutFillIsRuled(t *testing.T) {
	rows := PlainTheme.Bubble(Bubble{Kind: MessageIn, Head: Text("Ann", ""), Body: []Line{Text("hi", "")}}, 20)
	if got := rows[0].String(); !strings.HasPrefix(got, "╭") {
		t.Errorf("first row = %q, want a border", got)
	}
}

func TestNarrowAnswerStaysRight(t *testing.T) {
	rows := Theme{}.Bubble(Bubble{Shape: BubbleRuled, Kind: MessageOut, Head: Text("Ann", ""), Body: []Line{Text("hi", "")}, MaxWidth: 4}, 20)
	for _, r := range rows {
		if r.Width() != 20 {
			t.Errorf("row %q ends at %d, want at the right edge, 20", r.String(), r.Width())
		}
	}
}

func TestBubbleTooNarrowStaysInside(t *testing.T) {
	for shape := range 3 {
		th := Theme{BubbleIn: theme.BgRGB(1, 2, 3)}
		for _, w := range []int{4, 5} {
			for _, r := range th.Bubble(Bubble{Shape: BubbleShape(shape), Head: Text("Ann", ""), Body: []Line{Text("hi 界", "")}, MaxWidth: w}, w) {
				if r.Width() > w {
					t.Errorf("shape %d: row %q is %d wide, want at most %d", shape, r.String(), r.Width(), w)
				}
			}
		}
	}
}

func TestViewportLayoutFollowsTheWidth(t *testing.T) {
	v := NewViewport()
	var widths []int
	v.SetLayout(func(w int) []Line { widths = append(widths, w); return []Line{Text("x", "")} })
	h := NewHeadless(New(v), 10, 3)
	h.Resize(20, 3)
	h.Draw()
	if len(widths) != 2 || widths[0] != 9 || widths[1] != 19 {
		t.Errorf("widths = %v, want [9 19]", widths)
	}
}

func TestRelayoutKeepsThePosition(t *testing.T) {
	v := NewViewport()
	n := 0
	v.SetLayout(func(int) []Line {
		n++
		lines := make([]Line, 20)
		for i := range lines {
			lines[i] = Text(fmt.Sprintf("%d/%d", n, i), "")
		}
		return lines
	})
	h := NewHeadless(New(v), 10, 3)
	h.Draw()
	v.ScrollBy(5)
	h.Draw()
	v.Relayout()
	h.Draw()
	if got := strings.Fields(h.Screen())[0]; got != "2/5" {
		t.Errorf("top row = %q, want 2/5", got)
	}
}

func TestUrgencyGrowsWithAge(t *testing.T) {
	th := Theme{Urgency: [4]theme.Style{"a", "b", "c", "d"}}
	for _, c := range []struct {
		waited time.Duration
		want   theme.Style
	}{
		{0, "a"}, {59 * time.Minute, "a"}, {time.Hour, "b"}, {8 * time.Hour, "c"}, {30 * time.Hour, "d"},
	} {
		if got := th.UrgencyStyle(c.waited); got != c.want {
			t.Errorf("UrgencyStyle(%v) = %q, want %q", c.waited, got, c.want)
		}
	}
	if got := th.UrgencyStyle(10*time.Minute, 5*time.Minute); got != "b" {
		t.Errorf("with one step = %q, want b", got)
	}
}

func TestUrgencyFallsBack(t *testing.T) {
	th := Theme{Success: "s", Warning: "w", Error: "e"}
	if got := th.UrgencyStyle(48 * time.Hour); got != theme.Join(theme.Bold, "e") {
		t.Errorf("overdue without Urgency = %q", got)
	}
}

func TestNewThemeFillsEmptyColors(t *testing.T) {
	th := NewTheme(Palette{Badge: "#112233"})
	if th.Text != Schemes[theme.SchemeDefault].Dark.Text {
		t.Errorf("Text = %q, want the default's", th.Text)
	}
	if !strings.Contains(string(th.Badge), "48;2;17;34;51") {
		t.Errorf("Badge = %q, want its own color", th.Badge)
	}
	if got := th.Urgency[0]; got != Schemes[theme.SchemeDefault].Dark.Urgency[0] {
		t.Errorf("Urgency[0] = %q, want the default step", got)
	}
}

func TestBubbleShapeNames(t *testing.T) {
	for _, name := range BubbleShapeNames() {
		if s, ok := ParseBubbleShape(name); !ok || s.String() != name {
			t.Errorf("%q parses to %v, %v", name, s, ok)
		}
	}
	if _, ok := ParseBubbleShape("round"); ok {
		t.Error("round parsed")
	}
}

func TestWithKeySymbols(t *testing.T) {
	a := New(VBox(), WithKeySymbols(KeySymbols{"enter": "enter"}))
	if got := a.KeySymbols().Label("ctrl+enter"); got != "ctrl-enter" {
		t.Errorf("label = %q", got)
	}
	if got := a.KeySymbols().Label("up"); got != "↑" {
		t.Errorf("a symbol left as it was = %q", got)
	}
	if KeyLabel("enter") != "⏎" {
		t.Error("the defaults changed")
	}
}

func TestTitlesWithoutAGuideStayPut(t *testing.T) {
	l := NewList[string](nil).SetCells(func(s string) []Line { return []Line{Text(s, ""), Text("x", "")} })
	l.SetColumns(Column{Title: "A LONG FIRST COLUMN"}, Column{Title: "B"})
	l.SetItems([]string{"a"})
	p := NewPanel("", l)
	p.SetTitleLine(Line{{Text: "T"}, {Text: "rest"}})
	h := NewHeadless(New(p), 40, 4)
	if got := strings.Index(h.Lines()[0], "rest"); got != 4 {
		t.Errorf("title text at %d without a guide, want 4:\n%s", got, h.Screen())
	}
}

func TestWatchedShimmerRests(t *testing.T) {
	s := NewShimmer("tool")
	a := New(NewTitleBar(func() Line { return s.Line() }, nil), WithIdlePause(time.Minute))
	a.Watch(s)
	a.lastInput = time.Now().Add(-2 * time.Minute)
	if s.Animating() {
		t.Error("a watched shimmer flows while the application rests")
	}
}

func TestDialogSizesWithTheKeySymbols(t *testing.T) {
	d := NewDialog("T", NewLabel("x", ""), NewButton("ok", nil)).SetKeys(Hint("ok", "enter"))
	a := New(VBox(), WithKeySymbols(KeySymbols{"enter": "THE ENTER KEY"}))
	a.Push(d, LayerOptions{})
	if w, _ := d.Size(200, 50); w < textWidth("THE ENTER KEY ok")+4 {
		t.Errorf("dialog %d wide, too narrow for its keys", w)
	}
}

func TestKeySymbolsStayWithTheApplication(t *testing.T) {
	a := New(VBox())
	a.KeySymbols()["enter"] = "enter"
	if New(VBox()).KeySymbols().Label("enter") != "⏎" || KeyLabel("enter") != "⏎" {
		t.Error("a change to one application's symbols shows in another")
	}
}

func TestDialogOnAPageGetsTheApplication(t *testing.T) {
	d := NewDialog("T", NewLabel("x", ""), NewButton("ok", nil)).SetKeys(Hint("ok", "enter"))
	pages := NewPages()
	pages.Add("a", NewLabel("a", ""))
	pages.Add("b", d)
	a := New(pages, WithKeySymbols(KeySymbols{"enter": "THE ENTER KEY"}))
	h := NewHeadless(a, 80, 10)
	pages.Show("b")
	h.Draw()
	if !strings.Contains(h.Screen(), "THE ENTER KEY") {
		t.Errorf("the dialog on a page shown later lacks the symbols:\n%s", h.Screen())
	}
}

func TestWithSchemeKeepsThePlainFallback(t *testing.T) {
	a := New(NewLabel("x", ""), WithTheme(PlainTheme), WithScheme(theme.SchemeNexus))
	if a.themed {
		t.Error("a scheme after a theme kept the theme's place: NO_COLOR would not draw PlainTheme")
	}
}

func TestHandleKeyEndsTheRest(t *testing.T) {
	a := New(NewLabel("x", ""), WithIdlePause(time.Millisecond))
	a.lastInput = time.Now().Add(-time.Hour)
	if !a.Resting() {
		t.Fatal("not resting after an hour")
	}
	a.HandleKey(Key{Code: KeyRune, Rune: 'z'})
	if a.Resting() {
		t.Error("still resting after a key handed over with HandleKey")
	}
}

func TestBubbleShapeNamesIsACopy(t *testing.T) {
	names := BubbleShapeNames()
	names[0] = "x"
	if s, ok := ParseBubbleShape("filled"); !ok || s != BubbleFilled || BubbleFilled.String() != "filled" {
		t.Error("changing the names returned changed the parser")
	}
}

func TestMainScreenLeavesTheFrame(t *testing.T) {
	alt := (&terminal{}).leave()
	if !strings.Contains(alt, "\x1b[?1049l") {
		t.Errorf("leaving the alternate screen = %q, want it left", alt)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	tm := &terminal{out: w, main: true}
	h := tm.rows()
	bottom := fmt.Sprintf("\x1b[%d;1H", h)
	main := (&terminal{out: w, main: true, mouse: true}).leave()
	if strings.Contains(main, "1049") || !strings.HasSuffix(main, bottom+"\r\n") || !strings.HasPrefix(main, mouseOff) {
		t.Errorf("leaving the main screen = %q, want the mouse off and the cursor below the frame", main)
	}
	if err := tm.enter(); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	got, _ := io.ReadAll(r)
	if string(got) != bottom+strings.Repeat("\r\n", h)+enterMain {
		t.Errorf("entering the main screen = %q, want the screen scrolled away", got)
	}
}
