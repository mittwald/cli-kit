package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

// The numeric and duration fields share editing, focus, stepping and
// presets. Keep arithmetic in the field's own type.
type stepField[T float64 | time.Duration] interface {
	Focusable
	ConfigErr() error
	parse() (T, error)
	format(T) string
	exact(T) string
	valid(T) error
	next(T, int) T
}

type stepInput[T float64 | time.Duration, F stepField[T]] struct {
	owner                 F
	presets               []T
	arrow, width          int
	popup                 *presetMenu
	value, min, max, step T
	stepping              bool // The next adjustment continues the previous one.
	unit, hint            string
	styleText             func(Theme, string) Line
	keys                  *Keymap
	app                   *App
	edit                  *editor
	first, left, buttons  int
	disabled              bool
	readOnly, typeToEdit  bool
	original              *T // Set while editing a locked field.

	// OnChange receives valid edits, including live text previews.
	OnChange func(T)
	// OnSubmit receives the valid value on Enter.
	OnSubmit func(T)
	// Validate can impose additional restrictions on the value.
	Validate func(T) error
}

func (n *stepInput[T, F]) init(owner F, value, minimum, maximum, step T) {
	n.owner, n.value, n.min, n.max, n.step = owner, value, minimum, maximum, step
	n.keys = NewKeymap()
	k := n.keys
	hasPresets := func() bool { return len(n.presets) != 0 }
	k.Bind("presets", n.Open, "f2", "alt+down", "shift+down", "ctrl+down").When(hasPresets).InGroup("Input")
	k.Bind("presets", n.Open, "space").When(func() bool { return hasPresets() && n.edit == nil }).Hide().InGroup("Input")
	k.Bind("edit", n.unlock, "enter", "e", "i").When(n.ReadOnly).InGroup("Input")
	k.Bind("edit", n.unlock, "f2").When(func() bool { return !hasPresets() && n.ReadOnly() }).Hide().InGroup("Input")
	moves := func() bool { return n.ReadOnly() && n.app != nil }
	k.Bind("previous field", func() { n.app.FocusNext(-1) }, "left", "up").When(moves).Hide().InGroup("Input")
	k.Bind("next field", func() { n.app.FocusNext(1) }, "right", "down").When(moves).Hide().InGroup("Input")
	k.Bind("increase", func() { n.adjust(1) }, "up").When(n.TakesText).InGroup("Input")
	k.Bind("decrease", func() { n.adjust(-1) }, "down").When(n.TakesText).InGroup("Input")
	k.Bind("increase ×10", func() { n.adjust(10) }, "pgup").When(n.TakesText).InGroup("Input")
	k.Bind("decrease ×10", func() { n.adjust(-10) }, "pgdown").When(n.TakesText).InGroup("Input")
	k.Bind("minimum", func() { n.change(n.min) }, "home").When(func() bool { return n.TakesText() && n.edit == nil && finite(float64(n.min)) }).InGroup("Input")
	k.Bind("maximum", func() { n.change(n.max) }, "end").When(func() bool { return n.TakesText() && n.edit == nil && finite(float64(n.max)) }).InGroup("Input")
	k.Bind("revert", n.revert, "esc").When(func() bool { return n.Editing() || n.original != nil }).InGroup("Input")
	k.Bind("accept", n.submit, "enter").When(func() bool {
		return n.TakesText() && (n.Editing() || n.original != nil || n.OnSubmit != nil)
	}).InGroup("Input")
}

// SetBounds sets inclusive limits. Stepping stops at the limits.
// Typed values are validated.
func (n *stepInput[T, F]) SetBounds(minimum, maximum T) F {
	n.min, n.max = minimum, maximum
	n.stepping = false
	return n.owner
}

// SetHint displays muted text below the field. An empty string clears it.
func (n *stepInput[T, F]) SetHint(text string) F {
	n.hint = oneLine(text)
	return n.owner
}

// SetReadOnly locks the value until Enter, e, i or F2 starts editing.
// Arrows move focus while locked. Enter saves and Esc restores the
// original value, including after step or preset changes.
func (n *stepInput[T, F]) SetReadOnly(on bool) F {
	if on != n.readOnly {
		if on && n.edit != nil && !n.accept() {
			n.edit = nil
		}
		n.readOnly, n.original, n.stepping = on, nil, false
	}
	return n.owner
}

// SetTypeToEdit lets a digit, sign or decimal separator start a replacement
// while locked. The default leaves those keys available to the application.
func (n *stepInput[T, F]) SetTypeToEdit(on bool) F { n.typeToEdit = on; return n.owner }

// ReadOnly reports whether the field is currently locked.
func (n *stepInput[T, F]) ReadOnly() bool { return n.readOnly && n.original == nil }

func (n *stepInput[T, F]) unlock() {
	if n.ReadOnly() {
		n.original = new(n.value)
	}
}

// SetValue replaces the value without calling OnChange.
func (n *stepInput[T, F]) SetValue(value T) { n.value, n.edit, n.stepping = value, nil, false }

// SetDisabled keeps the field from taking focus.
func (n *stepInput[T, F]) SetDisabled(on bool) F { n.disabled = on; return n.owner }

// CanFocus reports whether the field is enabled.
func (n *stepInput[T, F]) CanFocus() bool { return !n.disabled }

// TakesText lets the field receive numeric input before application shortcuts.
func (n *stepInput[T, F]) TakesText() bool { return !n.ReadOnly() }

// Keymap returns the field's bindings.
func (n *stepInput[T, F]) Keymap() *Keymap { return n.keys }

// Editing reports whether the field is showing typed text.
func (n *stepInput[T, F]) Editing() bool { return n.edit != nil }

// Text returns the displayed value without the unit, including a live edit.
func (n *stepInput[T, F]) Text() string {
	if n.edit != nil {
		return n.edit.String()
	}
	return n.owner.format(n.value)
}

// Value returns the current value, including a parseable edit, or zero
// for invalid text. Check Err before using the value.
func (n *stepInput[T, F]) Value() T { v, _ := n.owner.parse(); return v }

// Err reports invalid text, excess precision, bounds or custom validation errors.
func (n *stepInput[T, F]) Err() error {
	if err := n.owner.ConfigErr(); err != nil {
		return err
	}
	v, err := n.owner.parse()
	if err != nil {
		return err
	}
	return n.validate(v)
}

func (n *stepInput[T, F]) validate(v T) error {
	if err := n.owner.valid(v); err != nil {
		return err
	}
	if v < n.min {
		return fmt.Errorf("minimum is %s", n.owner.exact(n.min))
	}
	if v > n.max {
		return fmt.Errorf("maximum is %s", n.owner.exact(n.max))
	}
	if n.Validate != nil {
		return n.Validate(v)
	}
	return nil
}

func (n *stepInput[T, F]) changed() {
	if n.OnChange != nil && n.Err() == nil {
		n.OnChange(n.Value())
	}
}

func (n *stepInput[T, F]) change(v T) {
	n.stepping = false
	n.applyValue(v)
}

func (n *stepInput[T, F]) applyValue(v T) {
	if finite(float64(v)) && (n.edit != nil || n.value != v) {
		n.value, n.edit = v, nil
		n.changed()
	}
}

func (n *stepInput[T, F]) adjust(steps int) {
	v, err := n.owner.parse()
	if err != nil || n.owner.ConfigErr() != nil {
		return
	}
	next := n.owner.next(v, steps)
	n.stepping = finite(float64(next)) && next >= n.min && next <= n.max
	n.applyValue(max(n.min, min(n.max, next)))
}

func (n *stepInput[T, F]) accept() bool {
	if n.Err() != nil {
		return false
	}
	n.SetValue(n.Value())
	n.original = nil
	return true
}

func (n *stepInput[T, F]) revert() {
	if n.original != nil {
		n.value, n.original = *n.original, nil
	}
	n.edit, n.stepping = nil, false
	n.changed()
}

func (n *stepInput[T, F]) submit() {
	if n.accept() && n.OnSubmit != nil {
		n.OnSubmit(n.value)
	}
}

func (n *stepInput[T, F]) leaveFocus(Focusable) {
	if n.original != nil {
		if !n.accept() {
			n.revert()
		}
	} else if n.edit != nil {
		n.accept()
	}
}

func (n *stepInput[T, F]) begin(replace bool) {
	if n.edit != nil {
		return
	}
	text := n.owner.exact(n.value)
	n.edit, n.first, n.stepping = newEditor(false), 0, false
	if !replace {
		n.edit.set(text)
	}
}

// HandleKey edits the value. Both a dot and a comma are decimal separators.
func (n *stepInput[T, F]) HandleKey(k Key) bool {
	if n.ReadOnly() && (!n.typeToEdit || !k.Printable()) {
		return false
	}
	if n.edit == nil && k.Printable() {
		if !strings.ContainsRune("0123456789+-.,", k.Rune) {
			return false
		}
		n.unlock()
		n.begin(true)
	}
	if n.edit == nil {
		switch k.String() {
		case "backspace", "shift+backspace", "ctrl+backspace", "ctrl+h", "left", "right", "ctrl+a", "ctrl+e", "ctrl+u":
			n.begin(false)
		case "delete":
			n.begin(true)
			return true
		default:
			return false
		}
	}
	took, changed := n.edit.handle(k)
	if changed {
		n.changed()
	}
	return took
}

// HandlePaste inserts text, stripping any configured unit suffix.
func (n *stepInput[T, F]) HandlePaste(text string) bool {
	text = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(oneLine(text)), n.unit))
	if n.ReadOnly() {
		if !n.typeToEdit || text == "" || !strings.ContainsRune("0123456789+-.,", rune(text[0])) {
			return true
		}
		n.unlock()
	}
	n.begin(true)
	n.edit.remember("")
	n.edit.insertText(text)
	n.changed()
	return true
}

// HandleMouse moves the caret or adjusts the value with the wheel or buttons.
func (n *stepInput[T, F]) HandleMouse(m Mouse) bool {
	if n.disabled || m.Action != MousePress || m.Y != 0 {
		return false
	}
	if m.Button == MouseLeft && n.arrow > 0 && m.X >= n.arrow {
		n.Open()
		return true
	}
	if n.ReadOnly() {
		return false
	}
	switch m.Button {
	case MouseWheelUp:
		n.adjust(1)
	case MouseWheelDown:
		n.adjust(-1)
	case MouseLeft:
		if n.buttons > 0 && m.X >= n.buttons {
			if m.X < n.buttons+3 {
				n.adjust(-1)
			} else {
				n.adjust(1)
			}
			return true
		}
		n.begin(false)
		line := n.edit.lines[0]
		n.first = min(n.first, len(line))
		n.edit.col = n.first + colAt(line[n.first:], max(0, m.X-n.left))
	default:
		return false
	}
	return true
}

func (n *stepInput[T, F]) inputRows(_, _ int) int { return 1 }

// Size reserves a row for the hint when there is no validation error.
func (n *stepInput[T, F]) Size(width, height int) (int, int) {
	if height > 1 && n.hint != "" && n.Err() == nil {
		return width, 2
	}
	return width, 1
}

func (n *stepInput[T, F]) valueWidth(text string) int {
	w := textWidth(text) + 1 // Room for the caret at the end.
	if unit := textWidth(n.unit); unit > 0 {
		w += 1 + unit
	}
	return w
}

// PreferredWidth returns the columns needed for the current text, unit and controls.
func (n *stepInput[T, F]) PreferredWidth() int {
	w := 1 + n.valueWidth(n.Text())
	if !n.ReadOnly() {
		w += 6 // Step buttons.
	}
	if len(n.presets) > 0 {
		w += 3 // Dropdown arrow.
	}
	return w
}

// Attach connects the stepInput to the application before keyboard input.
func (n *stepInput[T, F]) Attach(a *App) { n.app = a }

// Draw keeps the unit outside the editable area and drops the step
// buttons first when space is tight.
func (n *stepInput[T, F]) Draw(c Canvas) {
	th, focused := c.Theme(), c.Focused(n.owner)
	style := th.Field
	if focused || n.popup != nil {
		style = th.FieldFocused
	}
	c.FillRow(0, 0, style)
	w, text := c.Width(), n.Text()
	n.left, n.buttons, n.arrow, n.width = 0, 0, 0, w
	room := n.valueWidth(text)
	if len(n.presets) > 0 && w >= room+3 {
		n.arrow = w - 3
		w -= 3
		c.Text(n.arrow, 0, " ▾ ", style)
	}
	if !n.ReadOnly() && w >= room+7 {
		n.buttons = w - 6
		w -= 6
		button := func(x int, label string, available bool) {
			fg := th.Muted
			if available && !n.disabled {
				fg = th.Title
			}
			c.Text(x, 0, label, theme.Join(style, fg))
		}
		v, err := n.owner.parse()
		button(n.buttons, " − ", err == nil && v > n.min)
		button(n.buttons+3, " + ", err == nil && v < n.max)
	}
	if w > room {
		n.left = 1
		w--
	}
	if unitWidth := textWidth(n.unit); unitWidth > 0 && w >= room {
		w -= 1 + unitWidth
		c.Text(n.left+textWidth(text)+1, 0, n.unit, theme.Join(style, th.Muted))
	}
	invalid := n.Err() != nil
	if invalid {
		style = theme.Join(style, th.Error)
	} else if n.popup == nil && n.hint != "" && c.Height() > 1 {
		c.Line(0, 1, TruncateLine(Text(n.hint, th.Muted), c.Width()))
	}
	field := c.Sub(n.left, 0, w, 1)
	// An inline field can expand after the first frame of an edit.
	if n.first > 0 && textWidth(text) < w {
		n.first = 0
	}
	if n.styleText != nil && !invalid {
		x := 0
		if n.edit != nil {
			caret := n.edit.scrollLine(w, &n.first)
			x = -colWidth(n.edit.lines[0], n.first)
			if focused {
				field.ShowCursor(caret, 0)
			}
		}
		field.WithStyle(style).Line(x, 0, n.styleText(th, text))
	} else if n.edit != nil {
		drawLine(field, 0, 0, n.edit, &n.first, style, focused)
	} else {
		c.Text(n.left, 0, text, style)
	}
}

// SetPresets adds an optional dropdown in the supplied order. Values
// outside the bounds or rejected by validation are disabled. Passing
// no arguments removes the dropdown.
func (n *stepInput[T, F]) SetPresets(values ...T) F {
	if !slices.Equal(n.presets, values) {
		n.presets = slices.Clone(values)
		n.popup.invalidate()
	}
	return n.owner
}

type presetMenu struct {
	*menu
	width int
}

// Discard the labels and actions before closing, even if another popup
// covers this menu. A pending pick must no longer apply the old value.
func (m *presetMenu) invalidate() {
	if m == nil {
		return
	}
	m.items = nil
	for _, l := range m.app.layers {
		if l.w == m {
			m.app.dismiss(l)
			return
		}
	}
}

func (m *presetMenu) Size(w, h int) (int, int) {
	return min(w, m.width), min(max(1, h), len(m.items), 8)
}

func (m *presetMenu) open(anchor *dropdownAnchor, onClose func()) {
	m.app.push(m, LayerOptions{Anchor: anchor.owner, OnClose: onClose}, func() bool {
		return anchor.active() && len(m.items) != 0
	})
}

func (a *App) newPresetMenu(items []MenuItem, width, selected int) *presetMenu {
	for _, item := range items {
		width = max(width, textWidth(item.Label)+2)
	}
	m := &presetMenu{menu: a.newMenu(items), width: width}
	if selected >= 0 {
		m.cursor = selected
	}
	m.keymap.Bind("close", a.Pop, "f2")
	return m
}

func (n *stepInput[T, F]) dropdownField() Focusable { return n.owner }

// Open shows the preset dropdown. Moving through it leaves the value
// untouched until Enter or a click chooses an item.
func (n *stepInput[T, F]) Open() {
	if n.app == nil || n.popup != nil || len(n.presets) == 0 {
		return
	}
	anchor := n.app.focusAnchor(n.owner)
	if anchor == nil || n.popup != nil || len(n.presets) == 0 {
		return
	}
	presets := n.presets
	// SetPresets replaces the backing slice. Check its identity since a
	// disabled NaN entry would compare unequal even to itself.
	currentMenu := func() bool {
		return len(n.presets) != 0 && &n.presets[0] == &presets[0] &&
			n.popup == nil && n.app == anchor.app && anchor.active()
	}
	current, err := n.owner.parse()
	items := make([]MenuItem, len(presets))
	selected := -1
	for i, v := range presets {
		label := n.owner.exact(v)
		if n.unit != "" {
			label += " " + n.unit
		}
		items[i] = MenuItem{Label: label, Disabled: n.validate(v) != nil, Action: func() {
			if n.validate(v) != nil || !currentMenu() {
				return
			}
			n.unlock()
			n.change(v)
		}}
		if !items[i].Disabled && err == nil && v == current {
			selected = i
		}
	}
	if !currentMenu() {
		return
	}
	m := n.app.newPresetMenu(items, n.width, selected)
	m.styleLabel = n.styleText
	locked := n.ReadOnly()
	n.unlock()
	n.popup = m
	m.open(anchor, func() {
		n.popup = nil
		if locked {
			n.original = nil
		}
	})
}
