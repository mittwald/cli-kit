package tui

import (
	"slices"
	"strings"

	"github.com/mittwald/cli-kit/term"
)

// TypedSelect filters options as the user types and offers the filter
// itself as a new value. The multi-select version keeps marks across
// searches, including custom values.
type TypedSelect struct {
	list          *List[string]
	given         int
	many, offered bool
	// A redraw can revoke the cursor row, the marks, or both. Space
	// acts on the cursor even when Enter would submit surviving marks.
	lostCursor, lostMarks bool
	candidate             string
	keys                  *Keymap

	// AllowTyped optionally restricts custom values. Changing eligibility
	// removes disallowed offers and marks, leaving built-in options intact.
	AllowTyped func(string) bool
	// OnSelect receives the result of Chosen on Enter.
	OnSelect func(indexes []int, typed []string)
}

// NewSelectOrType returns a single-choice list that accepts custom values.
func NewSelectOrType(options []string) *TypedSelect {
	s := &TypedSelect{given: len(options), keys: NewKeymap()}
	l := NewList(func(value string) []Span {
		if s.offered && value == s.list.items[len(s.list.items)-1] {
			return []Span{{Text: "+ " + value}}
		}
		return []Span{{Text: value}}
	})
	s.list = l
	l.filtering = true
	l.SetMatch(func(value string) string { return value })
	items := make([]string, len(options))
	for i, value := range options {
		items[i] = term.PlainLine(value)
	}
	l.SetItems(items)
	s.keys.Bind("previous", func() { l.Move(-1) }, "up").InGroup("Choice")
	s.keys.Bind("next", func() { l.Move(1) }, "down").InGroup("Choice")
	s.keys.Bind("page up", func() { l.Move(-l.page()) }, "pgup").Hide()
	s.keys.Bind("page down", func() { l.Move(l.page()) }, "pgdown").Hide()
	s.keys.Bind("clear", s.clear, "esc").When(func() bool { return l.Filter() != "" || len(l.marks) > 0 }).InGroup("Choice")
	s.keys.Bind("choose", func() {
		if indexes, typed := s.Chosen(); len(indexes)+len(typed) > 0 {
			s.OnSelect(indexes, typed)
		}
	}, "enter").When(func() bool {
		return s.OnSelect != nil && (len(l.shown) > 0 || len(l.marks) > 0)
	}).InGroup("Choice")
	return s
}

// NewSelectManyOrType returns a list where Space toggles a mark and
// Ctrl-U clears the search for the next value.
func NewSelectManyOrType(options []string) *TypedSelect {
	s := NewSelectOrType(options)
	s.many = true
	s.keys.Bind("mark", s.mark, "space").InGroup("Choice")
	return s
}

// Keymap returns the selection and navigation bindings.
func (s *TypedSelect) Keymap() *Keymap { return s.keys }

// SetDisabled prevents the list from taking focus.
func (s *TypedSelect) SetDisabled(on bool) *TypedSelect { s.list.SetDisabled(on); return s }

// CanFocus reports whether the list is enabled.
func (s *TypedSelect) CanFocus() bool { return s.list.CanFocus() }

// TakesText lets the search take typed characters before app shortcuts.
func (*TypedSelect) TakesText() bool { return true }

func (s *TypedSelect) reservesKey(key string) bool { return s.many && key == "space" }

// Filter returns the current search text.
func (s *TypedSelect) Filter() string { return s.list.Filter() }

// SetFilter replaces the search text.
func (s *TypedSelect) SetFilter(text string) {
	s.list.filter.set(oneLine(text))
	s.refresh()
}

func (s *TypedSelect) refresh() {
	l := s.list
	s.lostCursor, s.lostMarks = false, false
	if s.offered {
		l.items = l.items[:len(l.items)-1]
		s.offered = false
	}
	s.candidate = strings.TrimSpace(l.Filter())
	if slices.Contains(l.items[:s.given], s.candidate) {
		s.candidate = ""
	}
	s.updateChoices()
	l.refilter()
	l.cursor, l.top = 0, 0
}

// AllowTyped may depend on another field. Only rebuild the visible rows
// when eligibility changes. Remember a vanished choice until the next
// action, regardless of how often the list is sized or drawn.
func (s *TypedSelect) revalidate() {
	l := s.list
	current, selected := l.Selected()
	marked := len(l.marks) > 0
	if !s.updateChoices() {
		return
	}
	if marked && len(l.marks) == 0 {
		s.lostMarks = true
	}
	l.refilter()
	if value, ok := l.Selected(); !selected || ok && value == current {
		return
	}
	// Removing a custom choice can change the indexes of later rows.
	row := slices.Index(l.shown, slices.Index(l.items, current))
	if row < 0 {
		s.lostCursor = true
		return
	}
	l.cursor = row
}

// updateChoices reports whether the filter needs to run again.
func (s *TypedSelect) updateChoices() bool {
	l := s.list
	end := len(l.items)
	if s.offered {
		end--
	}
	offer := s.candidate != ""
	// Compact custom choices in creation order, taking their marks along.
	n := s.given
	for i := s.given; i < end; i++ {
		value := l.items[i]
		if s.AllowTyped != nil && !s.AllowTyped(value) {
			delete(l.marks, i)
			continue
		}
		if value == s.candidate {
			offer = false
		}
		if n != i {
			l.items[n] = value
			if l.marks[i] {
				l.marks[n] = true
				delete(l.marks, i)
			}
		}
		n++
	}
	offer = offer && (s.AllowTyped == nil || s.AllowTyped(s.candidate))
	if n == end && offer == s.offered {
		return false
	}
	l.items = l.items[:n]
	s.offered = offer
	if offer {
		l.items = append(l.items, s.candidate)
	}
	return true
}

func (s *TypedSelect) clear() {
	if s.list.Filter() != "" {
		s.SetFilter("")
	} else {
		s.list.ClearMarks()
	}
}

func (s *TypedSelect) mark() {
	l := s.list
	s.revalidate()
	if s.lostCursor || len(l.shown) == 0 {
		s.lostCursor = false
		return
	}
	s.lostMarks = false
	index := l.shown[l.cursor]
	if l.marks[index] {
		delete(l.marks, index)
	} else {
		l.marks[index] = true
		if index == len(l.items)-1 {
			s.offered = false // Keep this custom row when the search changes.
		}
	}
}

// Selected returns the original option index or -1 and the custom text.
// With no visible option it returns (-1, "").
func (s *TypedSelect) Selected() (int, string) {
	s.revalidate()
	return s.selected()
}

func (s *TypedSelect) selected() (int, string) {
	l := s.list
	if len(l.shown) == 0 {
		return -1, ""
	}
	i := l.shown[l.cursor]
	if i < s.given {
		return i, ""
	}
	return -1, l.items[i]
}

// Losing every mark or the unmarked cursor row invalidates the pending
// submission, even if a redraw already moved the cursor to another row.
func (s *TypedSelect) validSelection() bool {
	s.revalidate()
	return len(s.list.marks) > 0 || !s.lostCursor && !s.lostMarks
}

// Chosen returns marked indexes in option order and custom values in
// creation order. With no marks it returns the row under the cursor.
func (s *TypedSelect) Chosen() (indexes []int, typed []string) {
	if !s.validSelection() {
		return nil, nil
	}
	l := s.list
	if len(l.marks) == 0 {
		if i, text := s.selected(); i >= 0 {
			return []int{i}, nil
		} else if text != "" {
			return nil, []string{text}
		}
		return nil, nil
	}
	for i, value := range l.items {
		if l.marks[i] {
			if i < s.given {
				indexes = append(indexes, i)
			} else {
				typed = append(typed, value)
			}
		}
	}
	return indexes, typed
}

// Value returns the text under the cursor.
func (s *TypedSelect) Value() string {
	s.revalidate()
	value, _ := s.list.Selected()
	return value
}

// Values returns all chosen labels, including typed values.
func (s *TypedSelect) Values() []string {
	indexes, typed := s.Chosen()
	values := make([]string, 0, len(indexes)+len(typed))
	for _, i := range indexes {
		values = append(values, s.list.items[i])
	}
	return append(values, typed...)
}

// HandleKey edits the search line.
func (s *TypedSelect) HandleKey(k Key) bool {
	name := k.String()
	if name == "enter" && !s.validSelection() {
		s.lostCursor, s.lostMarks = false, false
		return true
	}
	switch name {
	case "up", "down", "pgup", "pgdown":
		s.lostCursor, s.lostMarks = false, false
	}
	if s.reservesKey(name) {
		return false
	}
	if name == "ctrl+u" {
		s.SetFilter("")
		return true
	}
	took, changed := s.list.filter.handle(k)
	if changed {
		s.refresh()
	}
	return took
}

// HandlePaste inserts text into the search.
func (s *TypedSelect) HandlePaste(text string) bool {
	s.list.filter.remember("")
	s.list.filter.insertText(oneLine(text))
	s.refresh()
	return true
}

// HandleMouse moves to a row or toggles its mark in a multi-select.
func (s *TypedSelect) HandleMouse(m Mouse) bool {
	l := s.list
	if l.disabled || m.Y >= l.height {
		return false
	}
	if !l.HandleMouse(m) {
		return false
	}
	s.lostCursor, s.lostMarks = false, false
	if s.many && m.Button == MouseLeft && l.top+m.Y < len(l.shown) {
		s.mark()
	}
	return true
}

// Draw shows the options and search line.
func (s *TypedSelect) Draw(c Canvas) {
	s.revalidate()
	s.list.draw(c, c.Focused(s))
}

// Size allows up to eight choices and a search line.
func (s *TypedSelect) Size(width, height int) (int, int) {
	s.revalidate()
	return width, min(height, max(1, min(8, len(s.list.items)))+1)
}
