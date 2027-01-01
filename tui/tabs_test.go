package tui

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTabsRestoreFocus(t *testing.T) {
	outside, first, second := NewInput(), NewInput(), NewInput()
	tabs := NewTabs()
	tabs.AddTab("edit", "Edit", NewForm().Add("A", first).Add("B", second))
	tabs.AddTab("review", "Review", NewLabel("Preview", ""))
	var changes []string
	tabs.OnChange = func(name string) { changes = append(changes, name) }
	app := New(VBox(Fit(outside), Grow(NewPanel("Entry", tabs))))
	h := NewHeadless(app, 40, 10)
	h.Press("tab", "tab", "tab")
	h.Type("[draft]")
	h.Press("ctrl+left")
	if app.Focused() != second || second.Value() != "[draft]" {
		t.Fatal("tab shortcuts interfered with text editing")
	}
	h.Feed("\x1b[6;5~") // Ctrl-PageDown
	wantContains(t, h, "Preview")
	if app.Focused() != tabs || strings.Contains(h.Screen(), "[draft]") {
		t.Fatal(h.Screen())
	}
	h.Press("ctrl+pgup")
	if app.Focused() != second || !slices.Equal(changes, []string{"review", "edit"}) {
		t.Fatalf("focus %T, changes %v", app.Focused(), changes)
	}
	h.Press("alt+2")
	second.SetDisabled(true)
	h.Press("]")
	if app.Focused() != first {
		t.Fatal("restored a disabled field")
	}
	app.Focus(outside)
	tabs.Show("review")
	h.Draw()
	if app.Focused() != outside {
		t.Fatal("programmatic change took focus from outside")
	}
	h.Click(3, 2)
	if app.Focused() != first {
		t.Fatal("click did not activate the form")
	}
}

func TestTabsBarFocus(t *testing.T) {
	first, second, other := NewInput(), NewInput(), NewInput()
	tabs := NewTabs()
	tabs.AddTab("a", "One", NewForm().Add("A", first).Add("B", second))
	tabs.AddTab("b", "Two", other)
	app := New(tabs)
	h := NewHeadless(app, 40, 6)
	check := func(name string, focus Focusable) {
		t.Helper()
		if tabs.Current() != name || app.Focused() != focus {
			t.Fatalf("page %q, focus %p, want %q, %p", tabs.Current(), app.Focused(), name, focus)
		}
	}
	check("a", tabs)
	bar := h.ANSILines(true)[0]
	h.Press("tab")
	check("a", first)
	if h.ANSILines(true)[0] == bar {
		t.Fatal("focused bar has no visual distinction")
	}
	h.Press("shift+tab")
	check("a", tabs)
	h.Press("tab", "tab", "tab")
	check("a", tabs)
	h.Press("right")
	check("b", tabs)
	h.Press("left", "enter")
	check("a", second)
	h.Press("left")
	check("a", second)
	h.Feed("\x1b[9;5u")
	check("b", other)
	h.Feed("\x1b[27;6;9~")
	check("a", second)
}

func TestTabsMouseAndOverflow(t *testing.T) {
	tabs := NewTabs()
	tabs.AddTab("first", "日本", NewLabel("one", ""))
	tabs.AddTab("second", "Two", NewLabel("two", ""))
	tabs.AddTab("third", "A longer title", NewLabel("three", ""))
	h := NewHeadless(New(tabs, WithMouse()), 40, 4)
	h.Click(8, 0)
	wantContains(t, h, "two")
	h.Wheel(2, 1, 1)
	if tabs.Current() != "second" {
		t.Fatal("scrolling content changed the page")
	}
	h.Resize(12, 4)
	wantContains(t, h, "‹", "Two", "›")
	h.Click(11, 0)
	wantContains(t, h, "A longe…", "three")
	h.Click(0, 0)
	wantContains(t, h, "two")
	h.Wheel(1, 0, -1)
	wantContains(t, h, "日本", "one")
	h.Resize(40, 4)
	wantContains(t, h, "日本   Two   A longer title")
}

func TestTabsFitActivePage(t *testing.T) {
	tabs := NewTabs()
	tabs.AddTab("a", "One", NewLabel("first", ""))
	tabs.AddTab("b", "Two", NewLabel("second\nmore", ""))
	if w, h := tabs.Size(30, 8); w != 11 || h != 2 {
		t.Fatalf("size %d × %d", w, h)
	}
	h := NewHeadless(New(VBox(Fit(tabs), Fit(NewLabel("below", "")))), 30, 8)
	h.Press("alt+2")
	wantContains(t, h, "second\nmore\nbelow")
}

func TestTabsClickLockedField(t *testing.T) {
	field := NewDateTimeInput(TimeOnly, time.Time{}).SetReadOnly(true)
	tabs := NewTabs()
	tabs.AddTab("a", "One", field)
	tabs.AddTab("b", "Two", NewLabel("label", ""))
	app := New(tabs, WithMouse())
	h := NewHeadless(app, 40, 5)
	h.Click(3, 1)
	if app.Focused() != field {
		t.Fatalf("clicked field, focus %T", app.Focused())
	}
	h.Click(3, 3)
	if app.Focused() != field {
		t.Fatal("blank page click moved focus to title")
	}
	h.Click(7, 0)
	if tabs.Current() != "b" || app.Focused() != tabs {
		t.Fatal("title click did not activate tab")
	}
}

func TestTabsSwitchUnderPopup(t *testing.T) {
	for _, text := range []string{"09:15", "invalid"} {
		t.Run(text, func(t *testing.T) {
			original := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
			field := NewDateTimeInput(TimeOnly, original).SetReadOnly(true)
			other, popup := NewInput(), NewInput()
			tabs := NewTabs()
			tabs.AddTab("a", "One", field)
			tabs.AddTab("b", "Two", other)
			app := New(tabs)
			h := NewHeadless(app, 60, 10)
			h.Press("tab", "enter")
			h.Paste(text)
			app.Push(popup, LayerOptions{})
			tabs.Show("a")
			if field.ReadOnly() {
				t.Fatal("covering the same page ended the edit")
			}
			tabs.Show("b")
			if app.Focused() != popup || !field.ReadOnly() {
				t.Fatalf("popup focus %T, field locked %v", app.Focused(), field.ReadOnly())
			}
			h.Type("top")
			app.Pop()
			if popup.Value() != "top" || app.Focused() != other {
				t.Fatal("lost popup input or underlying focus")
			}
			tabs.Show("a")
			want := text
			if text == "invalid" {
				want = "08:00"
			}
			if app.Focused() != field || !field.ReadOnly() || field.Err() != nil || field.Value().Format("15:04") != want {
				t.Fatal(field.Value(), field.Err())
			}
		})
	}
}

func TestTabsRememberFocusWithoutDraw(t *testing.T) {
	first, second := NewInput(), NewInput()
	tabs := NewTabs()
	tabs.AddTab("a", "One", VBox(Fit(first), Fit(second)))
	app := New(tabs)
	h := NewHeadless(app, 40, 6)
	h.Feed("\t\t\t\r")
	if app.Focused() != second {
		t.Fatal("batched keys lost second field")
	}
	app.Focus(first)
	app.Focus(tabs)
	h.Press("enter")
	if app.Focused() != first {
		t.Fatal("programmatic focus lost first field")
	}
}

func TestTabsAttachBeforeNextKey(t *testing.T) {
	first := NewInput().SetReadOnly(true)
	second := NewInput().SetReadOnly(true).SetPresets("Atlas", "Orion")
	tabs := NewTabs()
	tabs.AddTab("a", "One", NewInput())
	tabs.AddTab("b", "Two", VBox(Fit(first), Fit(second)))
	app := New(tabs)
	h := NewHeadless(app, 40, 6)
	h.Feed("\x1b2\x1b[B\x1bOQ")
	if app.Layers() != 1 {
		t.Fatal("unseen fields ignored navigation or F2", h.Screen())
	}
	h.Press("down", "enter")
	if second.Value() != "Orion" || app.Focused() != second {
		t.Fatal(second.Value(), h.Screen())
	}
}

func TestTabsDetachedPreset(t *testing.T) {
	field := NewInput().SetReadOnly(true).SetPresets("Atlas", "Orion")
	field.SetValue("before")
	tabs := NewTabs()
	tabs.AddTab("a", "One", field)
	tabs.AddTab("b", "Two", NewInput())
	app := New(tabs)
	h := NewHeadless(app, 40, 8)
	h.Press("tab", "f2")
	if app.Layers() != 1 {
		t.Fatal("missing preset dropdown")
	}
	tabs.Show("b")
	h.Press("enter")
	tabs.Show("a")
	if app.Layers() != 0 || field.Value() != "before" || !field.ReadOnly() {
		t.Fatal(field.Value(), field.Editing(), h.Screen())
	}
}

func TestTabsDetachedCalendar(t *testing.T) {
	start := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	for _, mode := range []string{"single", "range", "single return", "range return"} {
		t.Run(mode, func(t *testing.T) {
			date := NewDateTimeInput(DateOnly, start).SetReadOnly(true)
			span := NewDateTimeRangeInput(DateOnly, start).SetReadOnly(true)
			span.SetValue(start, end)
			var field Widget = date
			if strings.HasPrefix(mode, "range") {
				field = span
			}
			other := NewInput()
			tabs := NewTabs()
			tabs.AddTab("a", "One", field)
			tabs.AddTab("b", "Two", other)
			app := New(tabs)
			h := NewHeadless(app, 80, 20)
			h.Press("tab", "f2")
			if app.Layers() != 1 {
				t.Fatal("missing calendar")
			}
			tabs.Show("b")
			var wantFocus Focusable = other
			if strings.HasSuffix(mode, "return") {
				tabs.Show("a")
				wantFocus = date
				if field == span {
					wantFocus = span.start
				}
			}
			if app.Layers() != 0 {
				h.Press("right", "space", "right", "enter")
			}
			a, b := span.Value()
			if app.Focused() != wantFocus || !date.ReadOnly() || !span.ReadOnly() || date.Value() != start || a != start || b != end {
				t.Fatal(date.Value(), a, b, h.Screen())
			}
		})
	}
}

func TestTabsObserverSeesRestoredFocus(t *testing.T) {
	outside, first, second, last := NewInput(), NewInput(), NewInput(), NewInput()
	tabs := NewTabs()
	tabs.AddTab("a", "One", first)
	tabs.AddTab("b", "Two", VBox(Fit(second), Fit(last)))
	app := New(VBox(Fit(outside), Grow(tabs)))
	h := NewHeadless(app, 40, 8)
	app.Focus(first)
	tabs.Show("b")
	app.Focus(last)
	tabs.Show("a")
	var observed []Focusable
	tabs.OnChange = func(name string) {
		observed = append(observed, app.Focused())
		if name == "a" {
			app.Focus(outside)
		}
	}
	h.Feed("\x1b2X")
	if last.Value() != "X" || outside.Value() != "" {
		t.Errorf("typed into wrong field: %s", h.Screen())
	}
	tabs.Show("a")
	if !slices.Equal(observed, []Focusable{last, first}) || app.Focused() != outside {
		t.Fatal("observer saw stale focus or its explicit choice was lost")
	}
}

func TestTabBlurCanReadAndRedirectFocus(t *testing.T) {
	outside, next := NewInput(), NewInput()
	var app *App
	var blurs int
	first := &popupFocusHook{NewInput(), func() {
		blurs++
		if blurs > 1 {
			return // Stop a regression from overflowing the stack.
		}
		if app.Focused() != next {
			t.Error("blur did not see the incoming field")
		}
		app.Focus(outside)
	}}
	tabs := NewTabs()
	tabs.AddTab("a", "One", first)
	tabs.AddTab("b", "Two", next)
	app = New(VBox(Fit(outside), Grow(tabs)))
	h := NewHeadless(app, 40, 8)
	app.Focus(first)
	h.Feed("\x1b2X")
	if blurs != 1 || app.Focused() != outside || outside.Value() != "X" {
		t.Fatal(blurs, h.Screen())
	}
}

type dateFocusHook struct {
	*DateTimeInput
	onGain func()
}

func (d *dateFocusHook) FocusChanged(on bool) {
	if on && d.onGain != nil {
		d.onGain()
	}
}

func TestCalendarOwnerChangesOnReturn(t *testing.T) {
	start := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	for _, mode := range []string{"single", "range"} {
		t.Run(mode, func(t *testing.T) {
			date := &dateFocusHook{DateTimeInput: NewDateTimeInput(DateOnly, start).SetReadOnly(true)}
			span := NewDateTimeRangeInput(DateOnly, start).SetReadOnly(true)
			span.SetValue(start, end)
			var page Widget = date
			if mode == "range" {
				date.DateTimeInput = span.start
				page = VBox(Fit(date), Fit(span.end))
			}
			other := NewInput()
			tabs := NewTabs()
			tabs.AddTab("a", "One", page)
			tabs.AddTab("b", "Two", other)
			app := New(tabs)
			h := NewHeadless(app, 80, 20)
			h.Press("tab", "f2", "right")
			if mode == "range" {
				h.Press("space", "right")
			}
			date.onGain = func() { tabs.Show("b") }
			h.Press("enter")
			a, b := span.Value()
			if app.Focused() != other || !date.ReadOnly() || date.Value() != start || a != start || b != end {
				t.Fatal(date.Value(), a, b, h.Screen())
			}
		})
	}
}
