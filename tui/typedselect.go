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
	keys          *Keymap

	// AllowTyped optionally restricts which new values appear.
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
	s.keys.Bind("choose", func() { s.OnSelect(s.Chosen()) }, "enter").When(func() bool {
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
	if s.offered {
		l.items = l.items[:len(l.items)-1]
		s.offered = false
	}
	l.refilter()
	text := strings.TrimSpace(l.Filter())
	if text != "" && !slices.Contains(l.items, text) && (s.AllowTyped == nil || s.AllowTyped(text)) {
		s.offered = true
		l.shown = append(l.shown, len(l.items))
		l.items = append(l.items, text)
	}
	l.cursor, l.top = 0, 0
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
	if len(l.shown) == 0 {
		return
	}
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

// Chosen returns marked indexes in option order and custom values in
// creation order. With no marks it returns the row under the cursor.
func (s *TypedSelect) Chosen() (indexes []int, typed []string) {
	l := s.list
	if len(l.marks) == 0 {
		if i, text := s.Selected(); i >= 0 {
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
	if s.many && m.Button == MouseLeft && l.top+m.Y < len(l.shown) {
		s.mark()
	}
	return true
}

// Draw shows the options and search line.
func (s *TypedSelect) Draw(c Canvas) { s.list.draw(c, c.Focused(s)) }

// Size allows up to eight choices and a search line.
func (s *TypedSelect) Size(width, height int) (int, int) {
	return width, min(height, max(1, min(8, len(s.list.items)))+1)
}
