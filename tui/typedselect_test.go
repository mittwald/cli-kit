package tui

import (
	"slices"
	"strings"
	"testing"
)

func TestSelectOrType(t *testing.T) {
	s := NewSelectOrType([]string{"Atlas", "Orion"})
	h := NewHeadless(New(s), 32, 6)
	var chosen string
	s.OnSelect = func(_ []int, _ []string) { chosen = s.Value() }
	h.Type("Ori")
	h.Press("enter")
	if index, text := s.Selected(); index != 1 || text != "" || chosen != "Orion" {
		t.Fatal(h.Screen())
	}
	h.Press("down", "enter")
	if index, text := s.Selected(); index != -1 || text != "Ori" || chosen != "Ori" {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	h.Paste("Blue sky")
	h.Press("enter")
	if chosen != "Blue sky" {
		t.Fatal(h.Screen())
	}
	s.AllowTyped = func(value string) bool { return !strings.Contains(value, "?") }
	h.Type("?")
	h.Press("enter")
	if len(s.Values()) != 0 || chosen != "Blue sky" {
		t.Fatal("invalid choice accepted")
	}
	s.SetFilter("Atlas")
	h.Draw()
	if strings.Contains(h.Screen(), "+ Atlas") {
		t.Fatal("duplicate custom option")
	}
}

func TestSelectManyOrType(t *testing.T) {
	s := NewSelectManyOrType([]string{"Atlas", "Orion", "Luna"})
	h := NewHeadless(New(s, WithMouse()), 40, 8)
	h.Click(2, 1)
	h.Type("Moon")
	h.Press("space", "ctrl+u")
	h.Type("Atlas")
	h.Press("space", "ctrl+u")
	h.Paste("Blue sky")
	h.Press("space", "esc")
	if !slices.Equal(s.Values(), []string{"Atlas", "Orion", "Moon", "Blue sky"}) {
		t.Fatalf("%q\n%s", s.Values(), h.Screen())
	}
	h.Click(2, 3)
	indexes, typed := s.Chosen()
	if !slices.Equal(indexes, []int{0, 1}) || !slices.Equal(typed, []string{"Blue sky"}) {
		t.Fatal(indexes, typed)
	}
	h.Press("esc")
	if !slices.Equal(s.Values(), []string{"Moon"}) {
		t.Fatal("expected cursor fallback", s.Values())
	}
}

func TestListRange(t *testing.T) {
	l := NewList(func(row string) []Span { return []Span{{Text: row}} }).SetRangeMode(true)
	l.SetItems([]string{"blue A", "red", "blue B", "blue C", "blue D"})
	l.SetFilter("blue")
	h := NewHeadless(New(l), 40, 6)
	var start, end int
	l.OnRange = func(i, j int) { start, end = i, j }
	h.Press("down", "down", "enter", "up", "up")
	if !slices.Equal(l.Marked(), []string{"blue A", "blue B", "blue C"}) {
		t.Fatal("reverse range preview", l.Marked())
	}
	h.Press("enter", "end")
	if a, b := l.Range(); a != 0 || b != 3 || a != start || b != end {
		t.Fatal("range changed after confirmation", a, b, start, end)
	}
	h.Press("space", "up", "esc")
	if a, b := l.Range(); a != 3 || b != 3 || l.Filter() != "blue" {
		t.Fatal("Esc should only cancel range", a, b)
	}
	h.Press("space", "up")
	l.SetFilter("red")
	if a, b := l.Range(); a != 1 || b != 1 {
		t.Fatal("stale range after refilter", a, b)
	}
	l.SetMatch(nil)
	h.Press("end", "space")
	l.SetMatch(func(row string) string { return row })
	if a, b := l.Range(); a != 1 || b != 1 {
		t.Fatal("stale range after matching changed", a, b)
	}
	l.SetItems(nil)
	if a, b := l.Range(); a != -1 || b != -1 {
		t.Fatal("empty range", a, b)
	}
	l.SetRangeMode(false).SetItems([]string{"red", "red fox"})
	h.Press("space")
	if !slices.Equal(l.Marked(), []string{"red"}) {
		t.Fatal("ordinary marks", l.Marked())
	}
}

func TestTypedSelectClearWholeFilter(t *testing.T) {
	s := NewSelectManyOrType([]string{"Atlas", "Orion"})
	h := NewHeadless(New(s), 40, 8)
	h.Press("down", "space")
	h.Type("test")
	h.Press("space", "left", "ctrl+u")
	if s.Filter() != "" || !slices.Equal(s.Values(), []string{"Orion", "test"}) {
		t.Fatal(s.Filter(), s.Values())
	}
}

func TestListRangeRefilterCells(t *testing.T) {
	l := NewList(func(row string) []Span { return []Span{{Text: "blue " + row}} }).SetRangeMode(true)
	l.SetItems([]string{"A", "B"})
	l.SetFilter("blue")
	h := NewHeadless(New(l), 40, 6)
	h.Press("down", "space")
	l.SetCells(func(row string) []Line {
		if row == "A" {
			row = "blue A"
		}
		return []Line{Text(row, "")}
	})
	if a, b := l.Range(); a != 0 || b != 0 {
		t.Fatal(a, b)
	}
	confirmed := false
	l.OnRange = func(int, int) { confirmed = true }
	h.Press("space")
	if confirmed {
		t.Fatal("removing the anchored row left a range in progress")
	}
	// Removing A must move B's anchor to its new visible index.
	h.Press("esc")
	l.AppendItems("C")
	l.SetCells(func(row string) []Line { return []Line{Text("blue "+row, "")} })
	h.Press("down", "space")
	l.SetCells(func(row string) []Line {
		if row != "A" {
			row = "blue " + row
		}
		return []Line{Text(row, "")}
	})
	h.Press("down", "space")
	if !confirmed || !slices.Equal(l.Marked(), []string{"B", "C"}) {
		t.Fatal("lost the surviving anchor", l.Marked())
	}
}

func TestListConfirmedRangeRefilterCells(t *testing.T) {
	l := NewList(func(row string) []Span {
		if row != "B" {
			row = "blue " + row
		}
		return []Span{{Text: row}}
	}).SetRangeMode(true)
	l.SetItems([]string{"A", "B", "C"})
	l.SetFilter("blue")
	h := NewHeadless(New(l), 40, 6)
	h.Press("space", "down", "space")
	l.SetCells(func(row string) []Line { return []Line{Text("blue "+row, "")} })
	if a, b := l.Range(); a != 0 || b != 2 || !slices.Equal(l.Marked(), []string{"A", "B", "C"}) {
		t.Fatal(a, b, l.Marked())
	}
	l.SetCells(func(row string) []Line {
		if row != "A" {
			row = "blue " + row
		}
		return []Line{Text(row, "")}
	})
	if a, b := l.Range(); a != 2 || b != 2 || !slices.Equal(l.Marked(), []string{"C"}) {
		t.Fatal(a, b, l.Marked())
	}
}

func TestTypedSelectEnterBubbles(t *testing.T) {
	for _, s := range []*TypedSelect{NewSelectOrType([]string{"Atlas"}), NewSelectManyOrType([]string{"Atlas"})} {
		app := New(s)
		h := NewHeadless(app, 32, 6)
		var accepted []string
		app.Keymap().Bind("accept", func() { accepted = s.Values() }, "enter")
		if s.many {
			h.Press("space")
			s.AllowTyped = func(string) bool { return false }
			h.Type("missing")
		}
		h.Press("enter")
		if !slices.Equal(accepted, []string{"Atlas"}) {
			t.Fatal(accepted, h.Screen())
		}
		accepted = nil
		chosen := false
		s.OnSelect = func([]int, []string) { chosen = true }
		h.Press("enter")
		if !chosen || accepted != nil {
			t.Fatal("selection callback did not take precedence")
		}
	}
}

func TestSelectManyMarkBinding(t *testing.T) {
	s := NewSelectManyOrType([]string{"Atlas"})
	parent := NewKeyed(VBox(Grow(s), Fit(NewLegend())))
	parent.Keymap().Bind("parent action", func() {}, "space", "m")
	h := NewHeadless(New(parent), 90, 24)
	wantContains(t, h, "space mark")
	wantLacks(t, h, "parent action")
	h.Press("f1")
	wantContains(t, h, "Keys", "mark")
	wantLacks(t, h, "parent action")
}

func TestSelectManyShiftSpace(t *testing.T) {
	s := NewSelectManyOrType([]string{"Atlas", "Orion"})
	h := NewHeadless(New(s), 40, 6)
	h.Feed("\x1b[27;2;32~")
	h.Press("down")
	if s.Filter() != "" || !slices.Equal(s.Values(), []string{"Atlas"}) {
		t.Fatal(s.Filter(), s.Values(), h.Screen())
	}
}

func TestTypedSelectRevalidatesOffer(t *testing.T) {
	for _, key := range []string{"enter", "space"} {
		t.Run(key, func(t *testing.T) {
			s := NewSelectManyOrType([]string{"Atlas"})
			chosen := false
			s.OnSelect = func([]int, []string) { chosen = true }
			h := NewHeadless(New(s), 32, 6)
			s.SetFilter("blocked")
			allowed := false
			s.AllowTyped = func(string) bool { return allowed }
			h.Press(key)
			wantLacks(t, h, "+ blocked")
			if chosen || len(s.Values()) != 0 {
				t.Fatal("invalid choice accepted", s.Values())
			}
			allowed = true
			h.Draw()
			wantContains(t, h, "+ blocked")
			allowed = false
			h.Draw()
			wantLacks(t, h, "+ blocked")
			if s.Value() != "" {
				t.Fatal("stale value", s.Value())
			}
		})
	}
}

func TestTypedSelectRevalidationPreservesChoices(t *testing.T) {
	s := NewSelectManyOrType([]string{"Atlas", "Aries"})
	h := NewHeadless(New(s), 32, 8)
	h.Press("space")
	for _, v := range []string{"Blue", "Green"} {
		s.SetFilter(v)
		h.Press("space", "ctrl+u")
	}
	h.Press("down", "down", "down")
	if s.Value() != "Green" {
		t.Fatal(h.Screen())
	}
	s.AllowTyped = func(text string) bool { return text != "Blue" }
	h.Draw()
	if !slices.Equal(s.Values(), []string{"Atlas", "Green"}) || s.Value() != "Green" {
		t.Fatal(s.Values(), s.Value(), h.Screen())
	}
	s.SetFilter("A")
	h.Press("down")
	s.AllowTyped = func(string) bool { return false }
	h.Draw()
	if s.Value() != "Aries" {
		t.Fatal("offer reset cursor", s.Value())
	}
}

func TestTypedSelectLostMarksDoNotChooseCursor(t *testing.T) {
	for _, redraw := range []bool{false, true} {
		s := NewSelectManyOrType([]string{"Atlas"})
		var chosen []string
		s.OnSelect = func([]int, []string) { chosen = s.Values() }
		h := NewHeadless(New(s), 40, 8)
		h.Type("custom")
		h.Press("space", "ctrl+u")
		s.AllowTyped = func(string) bool { return false }
		if redraw {
			h.Draw()
			if len(s.Values()) != 0 {
				t.Fatal("redraw substituted cursor for marks")
			}
		}
		h.Press("enter")
		if chosen != nil || s.Value() != "Atlas" {
			t.Fatal("submitted an unmarked row", chosen)
		}
		h.Press("enter")
		if !slices.Equal(chosen, []string{"Atlas"}) {
			t.Fatal("explicit second Enter did not select the cursor", chosen)
		}
	}
}

func TestTypedSelectRevokedCursorSurvivesRedraw(t *testing.T) {
	s := NewSelectOrType([]string{"Atlas"})
	var chosen []string
	s.OnSelect = func([]int, []string) { chosen = s.Values() }
	h := NewHeadless(New(s), 40, 8)
	h.Type("Atl")
	h.Press("down")
	if s.Value() != "Atl" {
		t.Fatal(s.Value())
	}
	s.AllowTyped = func(string) bool { return false }
	s.Size(40, 8)
	h.Draw()
	h.Press("enter")
	if chosen != nil {
		t.Fatal("substituted another row", chosen)
	}
	h.Press("enter")
	if !slices.Equal(chosen, []string{"Atlas"}) {
		t.Fatal("could not confirm replacement", chosen)
	}
}

func TestTypedSelectRevokedCursorSpace(t *testing.T) {
	for _, redraw := range []bool{false, true} {
		for _, marked := range []bool{false, true} {
			s := NewSelectManyOrType([]string{"Atlas", "Orion"})
			h := NewHeadless(New(s), 40, 8)
			if marked {
				h.Press("down", "space")
			}
			h.Type("Atl")
			h.Press("down")
			if s.Value() != "Atl" {
				t.Fatal(s.Value())
			}
			s.AllowTyped = func(string) bool { return false }
			if redraw {
				s.Size(40, 8)
				h.Draw()
			}
			h.Press("space")
			if s.list.marks[0] || s.list.marks[1] != marked {
				t.Fatalf("redraw %v, prior mark %v: substituted a row %v", redraw, marked, s.list.marks)
			}
			h.Press("space")
			if !s.list.marks[0] || s.list.marks[1] != marked {
				t.Fatal("second Space failed", s.list.marks)
			}
		}
	}
}

func TestTypedSelectSearchOnlyRow(t *testing.T) {
	s := NewSelectManyOrType([]string{"Atlas", "Orion"})
	h := NewHeadless(New(s, WithMouse()), 32, 1)
	h.Click(2, 0)
	if len(s.list.marks) != 0 || strings.TrimSpace(h.Screen()) != "/" {
		t.Fatal("hidden row under search", s.list.marks, h.Screen())
	}
	h.Press("down")
	h.Resize(32, 2)
	h.Click(2, 1)
	if len(s.list.marks) != 0 || s.Value() != "Orion" {
		t.Fatal(s.list.marks, s.Value())
	}
	h.Click(2, 0)
	if !s.list.marks[1] {
		t.Fatal("visible row could not be marked", h.Screen())
	}
}
