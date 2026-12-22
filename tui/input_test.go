package tui

import (
	"errors"
	"strings"
	"testing"
)

func TestInputReadOnly(t *testing.T) {
	in := NewInput().SetReadOnly(true).SetHint("Project\nname")
	in.SetValue("Atlas")
	other := NewInput().SetReadOnly(true)
	app := New(NewForm().Add("A", in).Add("B", other))
	h := NewHeadless(app, 40, 6)
	wantContains(t, h, "Project name")
	if x, _ := h.Cursor(); x != -1 {
		t.Fatal("locked field showed a cursor")
	}
	h.Type("abc")
	h.Paste("paste")
	h.Press("delete", "ctrl+u", "down")
	if app.Focused() != other || in.Value() != "Atlas" {
		t.Fatal(h.Screen())
	}
	h.Press("left")
	for _, key := range []string{"e", "i", "enter", "f2"} {
		h.Press(key)
		h.Type(" A")
		if !in.Editing() || in.Value() != "Atlas A" {
			t.Fatal(key, h.Screen())
		}
		h.Press("esc")
		if !in.ReadOnly() || in.Value() != "Atlas" {
			t.Fatal(key, h.Screen())
		}
	}

	var submitted, changed string
	in.OnSubmit = func(v string) { submitted = v }
	in.OnChange = func(v string) { changed = v }
	in.SetTypeToEdit(true)
	h.Type("email input")
	h.Press("enter")
	if !in.ReadOnly() || submitted != "email input" || changed != submitted {
		t.Fatal(h.Screen())
	}
	h.Type("input")
	if in.Value() != "input" {
		t.Fatal(in.Value())
	}
	h.Press("esc")
	if changed != submitted {
		t.Fatal("cancel failed to notify original value")
	}
	h.Paste("界\nteam")
	h.Press("tab")
	if !in.ReadOnly() || in.Value() != "界 team" || app.Focused() != other {
		t.Fatal(h.Screen())
	}
	in.Validate = func(s string) error {
		if s == "x" {
			return errors.New("too short")
		}
		return nil
	}
	h.Press("shift+tab", "x", "enter")
	if in.ReadOnly() || !strings.Contains(h.Screen(), "too short") || strings.Contains(h.Screen(), "Project name") {
		t.Fatal(h.Screen())
	}
	h.Press("tab")
	if !in.ReadOnly() || in.Value() != "界 team" {
		t.Fatal("invalid edit survived blur")
	}
}

func TestInputPresets(t *testing.T) {
	in := NewInput().SetReadOnly(true).SetTypeToEdit(true).SetLimit(6).
		SetPresets("Atlas", "too long", "bad", "Orion").SetHint("Pick a name")
	in.SetValue("Atlas")
	in.Validate = func(s string) error {
		if s == "bad" {
			return errors.New("reserved")
		}
		return nil
	}
	app := New(VBox(Fit(in), Fit(NewLabel("below", ""))), WithMouse())
	h := NewHeadless(app, 32, 9)
	for _, key := range []string{"f2", "shift+down", "alt+down", "ctrl+down", "space"} {
		h.Press(key, "down")
		if in.ReadOnly() || app.Layers() != 1 || in.Value() != "Atlas" || !strings.Contains(h.Lines()[1], "Atlas") {
			t.Fatal(key, h.Screen())
		}
		h.Press("esc")
		if !in.ReadOnly() || app.Layers() != 0 || !strings.Contains(h.Lines()[2], "below") {
			t.Fatal(key, h.Screen())
		}
	}
	h.Click(30, 0)
	h.Press("down", "enter")
	if in.ReadOnly() || in.Value() != "Orion" {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if !in.ReadOnly() || in.Value() != "Atlas" {
		t.Fatal(h.Screen())
	}
	h.Type("a b")
	h.Press("f2", "esc")
	if in.ReadOnly() || in.Value() != "a b" {
		t.Fatal(h.Screen())
	}
	h.Press("f2")
	h.Click(2, 4)
	h.Press("enter")
	if !in.ReadOnly() || in.Value() != "Orion" {
		t.Fatal(h.Screen())
	}
	in.SetSecret(true)
	h.Press("f2")
	if app.Layers() != 0 || strings.Contains(h.Screen(), "Orion") || strings.Contains(h.Screen(), "▾") {
		t.Fatal(h.Screen())
	}
	in.SetSecret(false).SetReadOnly(false).SetPresets().SetHint("")
	h.Press("f2")
	if app.Layers() != 0 || strings.Contains(h.Screen(), "▾") || !strings.Contains(h.Lines()[1], "below") {
		t.Fatal(h.Screen())
	}
}

func TestLockedInputExactFit(t *testing.T) {
	for _, text := range []string{"界", "123456"} {
		field := NewInput().SetReadOnly(true)
		field.SetValue(text)
		h := NewHeadless(New(field), textWidth(text)+2, 1)
		wantContains(t, h, text)
		h.Press("enter", "esc")
		wantContains(t, h, text)
	}
}

func TestInputRecoversSuffixAfterResize(t *testing.T) {
	for _, tc := range []struct {
		text, suffix string
		width        int
	}{
		{"0123456789", "56789", 8},
		{"prefix界e\u0301", "界e\u0301", 6},
	} {
		field := NewInput()
		field.SetValue(tc.text)
		h := NewHeadless(New(field), 20, 1)
		h.Resize(1, 1)
		h.Resize(tc.width, 1)
		wantContains(t, h, tc.suffix)
		if x, y := h.Cursor(); x != tc.width-2 || y != 0 {
			t.Fatal(x, y, h.Screen())
		}
	}
}

func TestInputInvalidatesOpenPresets(t *testing.T) {
	for _, mode := range []string{"secret", "clear", "replace", "covered"} {
		t.Run(mode, func(t *testing.T) {
			in := NewInput().SetReadOnly(true).SetPresets("Atlas", "Orion")
			app := New(in)
			h := NewHeadless(app, 32, 8)
			h.Press("f2")
			wantContains(t, h, "Atlas")
			menu := app.top().w.(*presetMenu)
			switch mode {
			case "secret":
				in.SetSecret(true)
			case "clear":
				in.SetPresets()
			case "replace":
				in.SetPresets("Luna")
			case "covered":
				other := NewInput()
				app.Push(other, LayerOptions{})
				in.SetSecret(true)
				if app.Focused() != other {
					t.Fatal("closed unrelated popup")
				}
				app.Pop()
			}
			h.Draw()
			wantLacks(t, h, "Atlas", "Orion")
			if app.Layers() != 0 || !in.ReadOnly() {
				t.Fatal("stale menu", h.Screen())
			}
			menu.pick(0)
			if in.Value() != "" || !in.ReadOnly() {
				t.Fatal("stale selection applied", in.Value())
			}
			if mode == "replace" {
				h.Press("f2", "enter")
				if in.Value() != "Luna" {
					t.Fatal(in.Value())
				}
			}
		})
	}
}

type presetRedraw struct {
	*Box
	update func()
}

func (w *presetRedraw) Draw(c Canvas) {
	w.Box.Draw(c)
	if w.update != nil {
		w.update()
	}
}

func TestPresetInvalidationDuringDraw(t *testing.T) {
	for _, mode := range []string{"secret", "presets", "covered"} {
		t.Run(mode, func(t *testing.T) {
			in := NewInput().SetPresets("Atlas")
			in.SetValue("before")
			root := &presetRedraw{Box: VBox(Fit(in))}
			app := New(root)
			h := NewHeadless(app, 40, 10)
			h.Press("f2")
			wantContains(t, h, "Atlas")
			switch mode {
			case "secret":
				root.update = func() { in.SetSecret(true) }
			case "presets", "covered":
				root.update = func() { in.SetPresets("Orion") }
			}
			var focused Focusable = in
			if mode == "covered" {
				other := NewInput()
				other.SetValue("popup")
				app.Push(other, LayerOptions{})
				focused = other
			}
			h.Draw()
			wantLacks(t, h, "Atlas")
			if mode == "secret" {
				wantLacks(t, h, "before")
			}
			if mode == "covered" {
				wantContains(t, h, "popup")
			}
			if x, _ := h.Cursor(); x < 0 || app.Focused() != focused {
				t.Fatal("focus did not return in the same frame", h.Screen())
			}
		})
	}
}

func TestPresetConstraintsChange(t *testing.T) {
	for _, mode := range []string{"limit", "validation"} {
		t.Run(mode, func(t *testing.T) {
			in := NewInput().SetReadOnly(true).SetPresets("Atlas")
			in.SetValue("old")
			app := New(in)
			h := NewHeadless(app, 40, 8)
			h.Press("f2")
			if mode == "limit" {
				in.SetLimit(3)
				if app.Layers() != 0 {
					t.Error("menu still open after limit change")
				}
			} else {
				in.Validate = func(s string) error {
					if s == "Atlas" {
						return errors.New("unavailable")
					}
					return nil
				}
			}
			if app.Layers() != 0 {
				h.Press("enter")
			}
			if in.Value() != "old" || !in.ReadOnly() || app.Layers() != 0 {
				t.Fatal(in.Value(), in.ReadOnly(), h.Screen())
			}
		})
	}
}

func TestExtendedShiftBackspace(t *testing.T) {
	for _, sequence := range []string{"\x1b[27;2;127~", "\x1b[127;2u"} {
		in, area := NewInput(), NewTextArea()
		n := NewNumberInput(123)
		h := NewHeadless(New(VBox(Fit(in), Grow(area), Fit(n))), 20, 8)
		h.Feed("ABC" + sequence + "\tABC" + sequence + "\t" + sequence)
		if in.Value() != "AB" || area.Value() != "AB" || n.Text() != "12" {
			t.Errorf("%q left %q, %q, %q", sequence, in.Value(), area.Value(), n.Text())
		}
	}
}

func TestPresetFocusCallback(t *testing.T) {
	for _, mode := range []string{"secret", "cleared"} {
		t.Run(mode, func(t *testing.T) {
			target := NewInput().SetReadOnly(true).SetPresets("private label")
			first := &popupFocusHook{NewInput(), func() {
				if mode == "secret" {
					target.SetSecret(true)
				} else {
					target.SetPresets()
				}
			}}
			app := New(VBox(Fit(first), Fit(target)))
			h := NewHeadless(app, 40, 8)
			target.Open()
			h.Draw()
			wantLacks(t, h, "private label")
			if app.Layers() != 0 || !target.ReadOnly() || app.Focused() != target {
				t.Fatal("unexpected menu or edit after blur", h.Screen())
			}
		})
	}
}

func TestExtendedEditorShortcuts(t *testing.T) {
	for _, seq := range []string{"\x1b[13;2u", "\x1b[27;2;13~"} {
		area := NewTextArea()
		app := New(area)
		h := NewHeadless(app, 40, 6)
		h.Feed("one" + seq + "two")
		if area.Value() != "one\ntwo" {
			t.Errorf("%q left %q", seq, area.Value())
		}
		var bound bool
		app.Keymap().Bind("submit", func() { bound = true }, "shift+enter")
		h.Feed(seq)
		if !bound || area.Value() != "one\ntwo" {
			t.Error("explicit Shift+Enter lost", area.Value())
		}
	}
	for _, seq := range []string{"\x1b[127;5u", "\x1b[27;5;127~"} {
		in := NewInput()
		app := New(in)
		h := NewHeadless(app, 40, 6)
		h.Feed("abc" + seq)
		if in.Value() != "ab" {
			t.Errorf("%q left %q", seq, in.Value())
		}
		var bound bool
		app.Keymap().Bind("clear", func() { bound = true }, "ctrl+backspace")
		h.Feed(seq)
		if !bound || in.Value() != "ab" {
			t.Error("explicit Ctrl+Backspace lost", in.Value())
		}
	}
}
