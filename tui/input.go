package tui

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Input is a one-line text field. It edits by grapheme cluster, so an
// emoji or a letter with an accent is one character, and knows the keys of
// a shell's line editor:
//
//	←/→ ctrl+b/f          character left/right
//	alt+←/→ ctrl+←/→      word left/right (also alt+b/f)
//	home/end ctrl+a/e     start/end
//	backspace delete      delete a character (also ctrl+h/d)
//	ctrl+w alt+backspace  delete the word before the cursor
//	alt+d                 delete the word after the cursor
//	ctrl+u ctrl+k         delete to the start/end
//	ctrl+z ctrl+y         undo/redo
//	enter                 submit, where OnSubmit is set
//
// With suggestions set, the rest of the first suggestion that starts with
// what was typed shows after the cursor; → or End at the end of the text
// takes it, ctrl+n and ctrl+p go through the others.
type Input struct {
	ed                   *editor
	placeholder          string
	secret               bool
	disabled             bool
	first                int
	padding              int
	keymap               *Keymap
	suggest              func(text string) []string
	suggestions          []string
	pick                 int
	app                  *App
	hint                 string
	presets              []string
	width, arrow         int
	popup                *presetMenu
	readOnly, typeToEdit bool
	original             *editor

	// OnChange is called with the text after every change.
	OnChange func(text string)
	// OnSubmit is called with the text when Enter is pressed.
	OnSubmit func(text string)
	// Validate checks the text after every change; the error it returns is
	// what Err reports, and what a Form shows under the field.
	Validate func(text string) error
}

// NewInput returns an empty text field.
func NewInput() *Input {
	in := &Input{ed: newEditor(false), keymap: NewKeymap()}
	k := in.keymap
	k.Bind("presets", in.Open, "f2", "alt+down", "shift+down", "ctrl+down").When(in.hasPresets).InGroup("Input")
	k.Bind("presets", in.Open, "space").When(func() bool { return in.ReadOnly() && in.hasPresets() }).Hide()
	k.Bind("edit", in.unlock, "enter").When(in.ReadOnly).InGroup("Input")
	k.Bind("edit", in.unlock, "e", "i").When(func() bool { return in.ReadOnly() && !in.typeToEdit }).Hide()
	k.Bind("edit", in.unlock, "f2").When(func() bool { return in.ReadOnly() && !in.hasPresets() }).Hide()
	moves := func() bool { return in.ReadOnly() && in.app != nil }
	k.Bind("previous field", func() { in.app.FocusNext(-1) }, "left", "up").When(moves).Hide()
	k.Bind("next field", func() { in.app.FocusNext(1) }, "right", "down").When(moves).Hide()
	k.Bind("revert", in.revert, "esc").When(in.Editing).InGroup("Input")
	k.Bind("save", in.submit, "enter").When(in.Editing).InGroup("Input")
	k.Bind("submit", in.submit, "enter").When(func() bool { return !in.readOnly && in.OnSubmit != nil }).Hide()
	in.keymap.Bind("next suggestion", func() { in.cycle(1) }, "ctrl+n").
		When(in.canCycle).InGroup("Text")
	in.keymap.Bind("previous suggestion", func() { in.cycle(-1) }, "ctrl+p").
		When(in.canCycle).Hide().InGroup("Text")
	return in
}

// Keymap returns the keys of the field.
func (in *Input) Keymap() *Keymap { return in.keymap }

// Value returns the text.
func (in *Input) Value() string { return in.ed.String() }

// SetValue replaces the text and puts the cursor at its end. OnChange is
// not called.
func (in *Input) SetValue(s string) {
	in.original, in.first = nil, 0
	in.ed.set(oneLine(s))
	in.check()
}

// SetHint shows muted text under the field unless a validation error takes its place.
func (in *Input) SetHint(text string) *Input { in.hint = oneLine(text); return in }

// SetReadOnly locks the field until Enter, e, i or F2 starts editing.
// Enter saves and Esc restores the old value. Moving focus saves valid
// edits and discards invalid ones.
func (in *Input) SetReadOnly(on bool) *Input {
	if in.readOnly != on {
		in.readOnly, in.original = on, nil
	}
	return in
}

// SetTypeToEdit lets typing or pasting replace a locked value. With this
// enabled, e and i start text like any other letter. Enter keeps the value.
func (in *Input) SetTypeToEdit(on bool) *Input { in.typeToEdit = on; return in }

// ReadOnly reports whether the field is currently locked.
func (in *Input) ReadOnly() bool { return in.readOnly && in.original == nil }

// Editing reports whether a normally locked field has an edit in progress.
func (in *Input) Editing() bool { return in.original != nil }

func (in *Input) unlock() {
	if in.ReadOnly() {
		// Isolate undo and redo from previous and canceled sessions.
		in.original = in.ed
		in.ed = newEditor(false)
		in.ed.limit = in.original.limit
		in.ed.restore(in.original.snapshot())
	}
}

func (in *Input) revert() {
	changed := in.Value() != in.original.String()
	in.original.limit = in.ed.limit
	in.ed, in.original, in.first = in.original, nil, 0
	in.refresh()
	if changed && in.OnChange != nil {
		in.OnChange(in.Value())
	}
}

func (in *Input) submit() {
	if in.Editing() && in.Err() != nil {
		return
	}
	in.original = nil
	if in.OnSubmit != nil {
		in.OnSubmit(in.Value())
	}
}

func (in *Input) leaveFocus(Focusable) {
	if in.Editing() && in.Err() != nil {
		in.revert()
		return
	}
	in.original = nil
}

// SetPlaceholder sets the text shown, muted, while the field is empty.
func (in *Input) SetPlaceholder(s string) *Input { in.placeholder = term.PlainLine(s); return in }

// SetSecret shows every character as a bullet, for a password or a token.
func (in *Input) SetSecret(secret bool) *Input {
	in.secret = secret
	if secret {
		in.popup.invalidate()
	}
	return in
}

// SetLimit sets the most characters the field takes, 0 for no limit.
func (in *Input) SetLimit(n int) *Input {
	if limit := max(n, 0); limit != in.ed.limit {
		in.ed.limit = limit
		in.popup.invalidate()
	}
	return in
}

// SetDisabled keeps the field from taking the focus.
func (in *Input) SetDisabled(disabled bool) *Input { in.disabled = disabled; return in }

// SetSuggest sets where suggestions for the text come from; nil for none.
func (in *Input) SetSuggest(fn func(text string) []string) *Input {
	in.suggest = fn
	in.refresh()
	return in
}

// Err returns what Validate said about the text, nil when it is fine.
func (in *Input) Err() error {
	if in.Validate != nil {
		return in.Validate(in.Value())
	}
	return nil
}

// CanFocus reports whether the field is enabled.
func (in *Input) CanFocus() bool { return !in.disabled }

// TakesText reports whether typing edits the field.
func (in *Input) TakesText() bool { return !in.ReadOnly() || in.typeToEdit }

func (in *Input) check() {
	in.refresh()
}

func (in *Input) changed() {
	in.check()
	if in.OnChange != nil {
		in.OnChange(in.Value())
	}
}

// refresh takes the suggestions that complete the text.
func (in *Input) refresh() {
	in.suggestions, in.pick = nil, 0
	if in.suggest == nil || in.Value() == "" {
		return
	}
	v := in.Value()
	for _, s := range in.suggest(v) {
		if rest, ok := completes(term.PlainLine(s), v); ok {
			in.suggestions = append(in.suggestions, rest)
		}
	}
}

// completes returns the rest of s after the part that matches v, ignoring
// case, and whether s starts with v and goes on after it. Case folding can
// change the length of a character, so the end of the match is looked for
// in s itself.
func completes(s, v string) (string, bool) {
	for i := range s {
		if i > 0 && strings.EqualFold(s[:i], v) {
			return s[i:], true
		}
	}
	return "", false
}

func (in *Input) canCycle() bool { return !in.ReadOnly() && len(in.suggestions) > 1 }

func (in *Input) cycle(delta int) {
	n := len(in.suggestions)
	in.pick = ((in.pick+delta)%n + n) % n
}

// ghost is the rest of the suggestion shown after the text.
func (in *Input) ghost() string {
	if in.ReadOnly() || len(in.suggestions) == 0 || in.ed.col != len(in.ed.lines[0]) {
		return ""
	}
	return in.suggestions[in.pick]
}

// HandleKey edits the text.
func (in *Input) HandleKey(k Key) bool {
	if in.ReadOnly() {
		if !in.typeToEdit || !k.Printable() || k.Rune == ' ' && in.hasPresets() {
			return false
		}
		in.replace(string(k.Rune))
		return true
	}
	if g := in.ghost(); g != "" && (k.Code == KeyRight || k.Code == KeyEnd) && k.Mod == 0 {
		in.ed.remember("")
		in.ed.insertText(g)
		in.changed()
		return true
	}
	took, changed := in.ed.handle(k)
	if changed {
		in.changed()
	}
	return took
}

// HandlePaste inserts pasted text, its line breaks as spaces.
func (in *Input) HandlePaste(text string) bool {
	if in.ReadOnly() {
		if in.typeToEdit && text != "" {
			in.replace(text)
		}
		return true
	}
	in.ed.remember("")
	if in.ed.insertText(text) {
		in.changed()
	}
	return true
}

func (in *Input) replace(text string) {
	in.unlock()
	in.ed.remember("")
	in.ed.deleteRange(0, len(in.ed.lines[0]))
	in.ed.insertText(text)
	in.first = 0
	in.changed()
}

// HandleMouse puts the cursor where the field was clicked.
func (in *Input) HandleMouse(m Mouse) bool {
	if in.disabled || m.Button != MouseLeft || m.Action != MousePress || m.Y != 0 {
		return false
	}
	if in.arrow > 0 && m.X >= in.arrow {
		in.Open()
		return true
	}
	if in.ReadOnly() {
		return true
	}
	line := in.ed.lines[0]
	in.first = min(in.first, len(line))
	x := max(0, m.X-in.padding)
	// Typing after a click is an edit of its own for undo.
	in.ed.lastGroup = ""
	if in.secret {
		// Every character shows as one bullet.
		in.ed.col = in.first + min(x, len(line)-in.first)
		return true
	}
	in.ed.col = colAt(line[in.first:], x) + in.first
	return true
}

// Attach connects keyboard navigation and presets before the first draw.
func (in *Input) Attach(a *App) { in.app = a }

// Draw pads both ends of the field by one cell when space permits.
func (in *Input) Draw(c Canvas) {
	in.width, in.arrow = c.Width(), 0
	th := c.Theme()
	focused := c.Focused(in)
	style := th.Field
	if focused || in.popup != nil {
		style = th.FieldFocused
	}
	c.FillRow(0, 0, style)
	if in.popup == nil && in.hint != "" && c.Height() > 1 && in.Err() == nil {
		c.Line(0, 1, TruncateLine(Text(in.hint, th.Muted), c.Width()))
	}
	if in.hasPresets() && c.Width() >= 7 {
		in.arrow = c.Width() - 3
		c.Text(in.arrow, 0, " ▾ ", style)
		c = c.Sub(0, 0, in.arrow, 1)
	}
	focused = focused && !in.ReadOnly()
	in.padding = 0
	if c.Width() >= 4 { // Leave room for a character and the cursor.
		in.padding = 1
		c = c.Sub(1, 0, c.Width()-2, 1)
	}
	line := in.ed.lines[0]
	in.first = min(in.first, len(line))
	if len(line) == 0 && in.placeholder != "" {
		c.Text(0, 0, in.placeholder, theme.Join(style, th.Muted))
		if focused {
			c.ShowCursor(0, 0)
		}
		return
	}
	shown := line
	if in.secret {
		shown = make([]string, len(line))
		for i := range shown {
			shown[i] = "•"
		}
	}
	// Reserve the last cell only when drawing a caret.
	room := c.Width()
	if focused {
		room = max(room-1, 0)
	}
	col := in.ed.col
	in.first = min(in.first, col)
	// Keep the caret visible. When more space opens up, reclaim whole
	// clusters on the left without shifting text that still fills the row.
	dist := colWidth(shown[in.first:], col-in.first)
	for ; dist > room; in.first++ {
		dist -= clusterWidth(shown[in.first])
	}
	if in.first > 0 && dist < room {
		used := dist
		for _, cl := range shown[col:] {
			used += clusterWidth(cl)
			if used >= room {
				break
			}
		}
		for in.first > 0 && used < room {
			used += clusterWidth(shown[in.first-1])
			if used > room {
				break
			}
			in.first--
		}
	}
	x := 0
	for _, cl := range shown[in.first:] {
		if x+clusterWidth(cl) > c.Width() {
			break
		}
		x += c.Text(x, 0, cl, style)
	}
	if g := in.ghost(); g != "" && !in.secret {
		c.Text(x, 0, g, theme.Join(style, th.Muted))
	}
	if focused {
		c.ShowCursor(colWidth(shown[in.first:], col-in.first), 0)
	}
}

func (in *Input) inputRows(_, _ int) int { return 1 }

// PreferredWidth includes space for the text, padding, caret and preset arrow.
func (in *Input) PreferredWidth() int {
	width := textWidth(in.placeholder)
	if !in.secret {
		width = max(width, textWidth(in.Value())+1)
	}
	if in.hasPresets() {
		width += 3
	}
	return width + 2
}

// Size allows one extra row for a hint when there is no validation error.
func (in *Input) Size(width, height int) (int, int) {
	if height > 1 && in.hint != "" && in.Err() == nil {
		return width, 2
	}
	return width, 1
}

// SetPresets adds an optional dropdown of suggested values. Pass no
// arguments to clear it. Secret fields never show presets.
func (in *Input) SetPresets(values ...string) *Input {
	presets := make([]string, len(values))
	for i, value := range values {
		presets[i] = oneLine(value)
	}
	if !slices.Equal(in.presets, presets) {
		in.presets = presets
		in.popup.invalidate()
	}
	return in
}

func (in *Input) hasPresets() bool { return !in.secret && len(in.presets) != 0 }

func (in *Input) dropdownField() Focusable { return in }

func (in *Input) acceptsPreset(value string) bool {
	return !in.secret && (in.ed.limit == 0 || utf8.RuneCountInString(value) <= in.ed.limit) &&
		(in.Validate == nil || in.Validate(value) == nil)
}

// Open shows the preset dropdown. Browsing leaves the text untouched.
func (in *Input) Open() {
	if in.app == nil || in.popup != nil || !in.hasPresets() {
		return
	}
	// Blurring another field can make this field secret or remove its presets.
	anchor := in.app.focusAnchor(in)
	if anchor == nil || in.popup != nil || !in.hasPresets() {
		return
	}
	presets, limit := in.presets, in.ed.limit
	// SetPresets replaces the slice. Check the same choices and length
	// limit after caller validation, both when opening and when picking.
	currentMenu := func() bool {
		return in.hasPresets() && &in.presets[0] == &presets[0] && in.ed.limit == limit &&
			in.popup == nil && in.app == anchor.app && anchor.active()
	}
	items := make([]MenuItem, len(presets))
	selected, current := -1, in.Value()
	for i, value := range presets {
		disabled := !in.acceptsPreset(value)
		items[i] = MenuItem{Label: value, Disabled: disabled, Action: func() {
			// Validation may depend on other fields that changed while open.
			if in.acceptsPreset(value) && currentMenu() {
				in.replace(value)
			}
		}}
		if !disabled && value == current {
			selected = i
		}
	}
	if !currentMenu() {
		return
	}
	m := in.app.newPresetMenu(items, in.width, selected)
	locked := in.ReadOnly()
	in.unlock()
	in.popup = m
	m.open(anchor, func() {
		in.popup = nil
		if locked {
			in.original = nil
		}
	})
}
