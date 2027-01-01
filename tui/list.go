package tui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Column is a column of a list shown as a table.
type Column struct {
	// Title is the header of the column.
	Title string
	// Width is the width of the column in cells. Zero sizes the column to
	// its widest cell among the rows, unless Grow is set.
	Width int
	// Grow makes the column share the room the other columns leave, by
	// weight, like [GrowBy].
	Grow int
	// Min is the narrowest the column gets when room is short.
	Min int
	// Align aligns the cells.
	Align Align
	// Fill runs the background a cell starts with, such as of a badge, to
	// the end of the column, so the cell reads as a bar across it.
	Fill bool
	// Style paints the cells of the column under their own styles, such as
	// a color for a column whose cells have none, as the columns of a
	// printed table take the colors of table.Palette in turn.
	Style theme.Style
}

// List shows rows to choose from, as a list or as a table with a header,
// and filters them as you type. It is generic over the type of its items:
// the cells of a row come from a function of the item.
//
//	↑/↓ k/j               move
//	pgup/pgdown ctrl+b/f  page up/down
//	ctrl+u/d              half a page up/down
//	g/G home/end          first/last row
//	enter                 choose the row (OnSelect)
//	space                 mark the row, for an action on several
//	ctrl+a                mark every row shown, or none if all are marked
//	/                     filter; enter keeps the filter, esc clears it
//	esc                   clear the filter, else the marks
type List[T any] struct {
	items []T
	shown []int
	cells func(T) []Line
	// guide is what the second column sets, nil for none.
	guide *Guide
	// gutterW is the width of the gutter SetGutter set, -1 for the default.
	gutterW   int
	match     func(T) string
	columns   []Column
	style     func(T) theme.Style
	marks     map[int]bool
	keymap    *Keymap
	rangeMode bool
	anchor    int // Index among shown rows, -1 until the first endpoint.

	cursor   int
	top      int
	height   int
	disabled bool

	filtering   bool
	filter      *editor
	filterFirst int
	empty       string
	loading     bool
	total       int

	// OnSelect is called with the item Enter was pressed on.
	OnSelect func(item T)
	// OnRange receives the two original item indexes when a range is
	// confirmed. Marked returns the visible items between them.
	OnRange func(first, last int)
	// OnCursor is called with the item under the cursor whenever it
	// changes, such as for a preview.
	OnCursor func(item T)
	// OnFilter is called with the filter after every change, for a list
	// whose rows come from a search on a server. Leave Match unset then, so
	// the list does not filter the rows itself as well.
	OnFilter func(filter string)
	// OnEnd is called when the cursor comes within a page of the last row,
	// to load more rows.
	OnEnd func()
}

// NewList returns a list whose rows cells makes from its items, one Span
// per column. For cells of several styles, pass nil and call SetCells.
func NewList[T any](cells func(item T) []Span) *List[T] {
	l := &List[T]{marks: map[int]bool{}, keymap: NewKeymap(), filter: newEditor(false), empty: "Nothing to show", gutterW: -1}
	l.anchor = -1
	l.SetCells(func(item T) []Line {
		spans := cells(item)
		out := make([]Line, len(spans))
		for i, s := range spans {
			out[i] = Line{s}
		}
		return out
	})
	l.match = func(item T) string {
		var b strings.Builder
		for _, cell := range l.cells(item) {
			b.WriteString(cell.String())
			b.WriteByte(' ')
		}
		return b.String()
	}
	k := l.keymap
	k.Bind("move", func() { l.Move(-1) }, "up", "k").InGroup("List")
	k.Bind("move", func() { l.Move(1) }, "down", "j").Hide().InGroup("List")
	k.Bind("page up", func() { l.Move(-l.page()) }, "pgup", "ctrl+b").Hide().InGroup("List")
	k.Bind("page down", func() { l.Move(l.page()) }, "pgdown", "ctrl+f").Hide().InGroup("List")
	k.Bind("half page up", func() { l.Move(-max(l.height/2, 1)) }, "ctrl+u").Hide().InGroup("List")
	k.Bind("half page down", func() { l.Move(max(l.height/2, 1)) }, "ctrl+d").Hide().InGroup("List")
	k.Bind("first", func() { l.SetCursor(0) }, "g", "home").Hide().InGroup("List")
	k.Bind("last", func() { l.SetCursor(len(l.shown) - 1) }, "G", "end").Hide().InGroup("List")
	k.Bind("start range", l.selectRange, "enter", "space").When(func() bool { return l.rangeMode && l.anchor < 0 && len(l.shown) > 0 }).InGroup("List")
	k.Bind("finish range", l.selectRange, "enter", "space").When(func() bool { return l.anchor >= 0 }).InGroup("List")
	k.Bind("open", l.choose, "enter").When(func() bool { return !l.rangeMode && l.OnSelect != nil && len(l.shown) > 0 }).InGroup("List")
	canMark := func() bool { return !l.rangeMode && len(l.shown) > 0 }
	k.Bind("mark", l.toggleMark, "space").When(canMark).InGroup("List")
	k.Bind("mark all", l.toggleAll, "ctrl+a").When(canMark).Hide().InGroup("List")
	k.Bind("filter", l.openFilter, "/").InGroup("List")
	k.Bind("clear", l.clear, "esc").When(func() bool { return l.Filter() != "" || len(l.marks) > 0 || l.anchor >= 0 }).InGroup("List")
	return l
}

// Keymap returns the keys of the list.
func (l *List[T]) Keymap() *Keymap { return l.keymap }

// SetCells sets the cells of a row, one Line per column, for cells of
// several styles, such as labels each in its own color. Lists made by NewList
// have cells of one Span each.
func (l *List[T]) SetCells(cells func(item T) []Line) *List[T] {
	l.cells = cells
	l.refilter()
	return l
}

// SetGuide has the second column of the table set g, so the titles of the
// panels following g line up with it.
func (l *List[T]) SetGuide(g *Guide) *List[T] { l.guide = g; return l }

// SetGutter sets how many cells are left of the rows, for the mark: 1 by
// default, so the text lines up with the title of a panel around the list.
func (l *List[T]) SetGutter(n int) *List[T] { l.gutterW = max(n, 0); return l }

// header reports whether the list draws a header row: where it has columns
// and one of them a title.
func (l *List[T]) header() bool {
	for _, c := range l.columns {
		if c.Title != "" {
			return true
		}
	}
	return false
}

// gutter is how many cells left of the rows hold the mark.
func (l *List[T]) gutter() int {
	if l.gutterW >= 0 {
		return l.gutterW
	}
	// One cell for the mark, so the text lines up with the title of a
	// panel around the list.
	return 1
}

// SetColumns shows the list as a table with these columns, one per cell.
func (l *List[T]) SetColumns(columns ...Column) *List[T] { l.columns = columns; return l }

// SetMatch sets the text the filter is matched against, the cells
// otherwise. A nil fn leaves filtering to OnFilter.
func (l *List[T]) SetMatch(fn func(item T) string) *List[T] {
	if l.rangeMode && l.Filter() != "" {
		l.ClearMarks()
	}
	l.match = fn
	l.refilter()
	return l
}

// SetRowStyle sets a style for whole rows, such as a muted one for closed
// tickets.
func (l *List[T]) SetRowStyle(fn func(item T) theme.Style) *List[T] { l.style = fn; return l }

// SetEmpty sets what the list says when there are no rows.
func (l *List[T]) SetEmpty(text string) *List[T] { l.empty = term.PlainLine(text); return l }

// SetLoading shows that rows are being loaded.
func (l *List[T]) SetLoading(loading bool) { l.loading = loading }

// SetTotal sets how many items there are in all, where the list holds only
// the first of them, for the position to show "20/52541".
func (l *List[T]) SetTotal(n int) { l.total = n }

// SetDisabled keeps the list from taking the focus.
func (l *List[T]) SetDisabled(disabled bool) *List[T] { l.disabled = disabled; return l }

// SetItems replaces the items. The cursor stays on the row it was on where
// it can, and the marks go.
func (l *List[T]) SetItems(items []T) {
	l.items = items
	l.ClearMarks()
	// The index under the cursor may stay while the item there changed:
	// the cursor is announced once, whether refilter moved it or not.
	if !l.refilter() {
		if item, ok := l.Selected(); ok && l.OnCursor != nil {
			l.OnCursor(item)
		}
	}
}

// AppendItems adds items at the end, as a page loaded after OnEnd. The
// cursor and the marks stay.
func (l *List[T]) AppendItems(items ...T) {
	l.items = append(l.items, items...)
	l.refilter()
}

// Items returns every item, those filtered out included.
func (l *List[T]) Items() []T { return l.items }

// Shown returns the items the filter lets through, in order.
func (l *List[T]) Shown() []T {
	out := make([]T, len(l.shown))
	for i, j := range l.shown {
		out[i] = l.items[j]
	}
	return out
}

// Selected returns the item under the cursor, and false when there is
// none.
func (l *List[T]) Selected() (T, bool) {
	var zero T
	if l.cursor < 0 || l.cursor >= len(l.shown) {
		return zero, false
	}
	return l.items[l.shown[l.cursor]], true
}

// Marked returns the marked items, or the item under the cursor when none
// is marked: what an action on several items acts on.
func (l *List[T]) Marked() []T {
	var out []T
	for row, i := range l.shown {
		if l.marked(row) {
			out = append(out, l.items[i])
		}
	}
	if len(out) == 0 {
		if item, ok := l.Selected(); ok {
			out = append(out, item)
		}
	}
	return out
}

// ClearMarks removes every mark and cancels any range in progress.
func (l *List[T]) ClearMarks() {
	clear(l.marks)
	l.anchor = -1
}

// SetRangeMode switches between individual marks and a contiguous range
// of visible rows. Press Enter or Space to anchor, move in either direction
// and press again to confirm. Esc clears the selection.
func (l *List[T]) SetRangeMode(on bool) *List[T] {
	if l.rangeMode != on {
		l.ClearMarks()
		l.rangeMode = on
	}
	return l
}

func (l *List[T]) marked(row int) bool {
	if l.anchor >= 0 {
		return row >= min(l.anchor, l.cursor) && row <= max(l.anchor, l.cursor)
	}
	return l.marks[l.shown[row]]
}

// Range returns the original indexes of the highlighted endpoints in
// display order, or the cursor twice if no range is marked. An empty
// list returns (-1, -1).
func (l *List[T]) Range() (first, last int) {
	if len(l.shown) == 0 {
		return -1, -1
	}
	if l.anchor >= 0 {
		return l.shown[min(l.anchor, l.cursor)], l.shown[max(l.anchor, l.cursor)]
	}
	first, last = -1, -1
	for _, index := range l.shown {
		if l.marks[index] {
			if first < 0 {
				first = index
			}
			last = index
		}
	}
	if first < 0 {
		return l.shown[l.cursor], l.shown[l.cursor]
	}
	return first, last
}

func (l *List[T]) selectRange() {
	if l.anchor < 0 {
		l.ClearMarks()
		l.anchor = l.cursor
		return
	}
	first, last := l.Range()
	for _, i := range l.shown[min(l.anchor, l.cursor) : max(l.anchor, l.cursor)+1] {
		l.marks[i] = true
	}
	l.anchor = -1
	if l.OnRange != nil {
		l.OnRange(first, last)
	}
}

// Cursor returns the index of the row under the cursor among the rows
// shown.
func (l *List[T]) Cursor() int { return l.cursor }

// SetCursor puts the cursor on the row of index i among the rows shown.
func (l *List[T]) SetCursor(i int) {
	if len(l.shown) == 0 {
		l.cursor = 0
		return
	}
	i = min(max(i, 0), len(l.shown)-1)
	moved := i != l.cursor
	l.cursor = i
	if moved && l.OnCursor != nil {
		l.OnCursor(l.items[l.shown[i]])
	}
	if l.OnEnd != nil && i >= len(l.shown)-max(l.height, 1) {
		l.OnEnd()
	}
}

// Move moves the cursor n rows down, or up for a negative n.
func (l *List[T]) Move(n int) { l.SetCursor(l.cursor + n) }

// Filter returns the filter.
func (l *List[T]) Filter() string { return l.filter.String() }

// SetFilter sets the filter.
func (l *List[T]) SetFilter(s string) {
	l.filter.set(term.PlainLine(s))
	l.filterChanged()
}

// Filtering reports whether the filter line is open for typing.
func (l *List[T]) Filtering() bool { return l.filtering }

// CanFocus reports whether the list takes the focus.
func (l *List[T]) CanFocus() bool { return !l.disabled }

// TakesText reports whether the filter line takes typed characters now.
func (l *List[T]) TakesText() bool { return l.filtering }

func (l *List[T]) page() int { return max(l.height-1, 1) }

func (l *List[T]) choose() {
	if item, ok := l.Selected(); ok && l.OnSelect != nil {
		l.OnSelect(item)
	}
}

func (l *List[T]) toggleMark() {
	if l.cursor >= len(l.shown) {
		return
	}
	i := l.shown[l.cursor]
	if l.marks[i] {
		delete(l.marks, i)
	} else {
		l.marks[i] = true
	}
	l.Move(1)
}

func (l *List[T]) toggleAll() {
	all := true
	for _, i := range l.shown {
		all = all && l.marks[i]
	}
	for _, i := range l.shown {
		if all {
			delete(l.marks, i)
		} else {
			l.marks[i] = true
		}
	}
}

func (l *List[T]) openFilter() { l.filtering = true }

func (l *List[T]) clear() {
	if l.rangeMode && (l.anchor >= 0 || len(l.marks) > 0) {
		l.ClearMarks()
		return
	}
	if l.Filter() != "" {
		l.SetFilter("")
		return
	}
	l.ClearMarks()
}

func (l *List[T]) filterChanged() {
	if l.rangeMode {
		l.ClearMarks()
	}
	l.refilter()
	if l.OnFilter != nil {
		l.OnFilter(l.Filter())
	}
}

// refilter works out the rows the filter lets through, keeping the cursor
// on the item it was on where it is still shown.
// It reports whether it announced a new cursor item to OnCursor.
func (l *List[T]) refilter() (notified bool) {
	// Like the cursor, a range anchor follows its item across changes
	// to the visible rows. If that item disappears, cancel the range.
	anchorItem := -1
	if l.anchor >= 0 {
		anchorItem = l.shown[l.anchor]
	}
	// Confirmed ranges span every visible row between their two items.
	first, last := -1, -1
	if l.rangeMode && len(l.marks) > 0 {
		first, last = l.Range()
	}
	at := -1
	if l.cursor < len(l.shown) {
		at = l.shown[l.cursor]
	}
	defer func() {
		now := -1
		if l.cursor < len(l.shown) {
			now = l.shown[l.cursor]
		}
		if now != at && now >= 0 && l.OnCursor != nil {
			l.OnCursor(l.items[now])
			notified = true
		}
	}()
	terms := strings.Fields(strings.ToLower(l.Filter()))
	l.shown = l.shown[:0]
	for i, item := range l.items {
		if len(terms) > 0 && l.match != nil {
			text := strings.ToLower(l.match(item))
			ok := true
			for _, t := range terms {
				if !strings.Contains(text, t) {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
		}
		l.shown = append(l.shown, i)
	}
	if anchorItem >= 0 {
		l.anchor = slices.Index(l.shown, anchorItem)
	}
	if first >= 0 {
		clear(l.marks)
		from, to := slices.Index(l.shown, first), slices.Index(l.shown, last)
		if from >= 0 && to >= from {
			for _, i := range l.shown[from : to+1] {
				l.marks[i] = true
			}
		}
	}
	if i := slices.Index(l.shown, at); i >= 0 {
		l.cursor = i
	} else {
		l.cursor = min(l.cursor, max(len(l.shown)-1, 0))
	}
	return false
}

// HandleKey edits the filter while its line is open.
func (l *List[T]) HandleKey(k Key) bool {
	if !l.filtering {
		return false
	}
	switch k.String() {
	case "enter", "down", "up", "tab":
		l.filtering = false
		if k.Code == KeyDown || k.Code == KeyUp {
			return false
		}
		return k.Code == KeyEnter
	case "esc":
		l.filtering = false
		l.SetFilter("")
		return true
	}
	took, changed := l.filter.handle(k)
	if changed {
		l.filterChanged()
	}
	// Characters the editor did not take are swallowed rather than taken
	// for bindings; Ctrl and Alt keys go on, so Ctrl-C still quits.
	return took || k.Printable()
}

// HandlePaste takes pasted text into the filter while its line is open.
func (l *List[T]) HandlePaste(text string) bool {
	if !l.filtering {
		return false
	}
	l.filter.remember("")
	if l.filter.insertText(text) {
		l.filterChanged()
	}
	return true
}

// HandleMouse moves the cursor to the row clicked, and scrolls with the
// wheel.
func (l *List[T]) HandleMouse(m Mouse) bool {
	if l.disabled {
		return false
	}
	switch {
	case m.Button == MouseWheelUp:
		l.Move(-3)
	case m.Button == MouseWheelDown:
		l.Move(3)
	case m.Button == MouseLeft && m.Action == MousePress:
		y := m.Y
		if l.header() {
			y--
		}
		if y >= 0 && y < l.height && l.top+y < len(l.shown) {
			l.SetCursor(l.top + y)
		}
	default:
		return false
	}
	return true
}

// Position is where the cursor is, as "3/20", or "3/20 of 52541" with a
// total set.
func (l *List[T]) Position() string {
	if len(l.shown) == 0 {
		return "0/0"
	}
	s := strconv.Itoa(l.cursor+1) + "/" + strconv.Itoa(len(l.shown))
	if l.total > len(l.items) {
		s += " of " + strconv.Itoa(l.total)
	}
	return s
}

// widths works out the width of each column in width cells.
func (l *List[T]) widths(width int, rows [][]Line) []int {
	n := len(l.columns)
	out := make([]int, n)
	gaps := max(n-1, 0)
	left := width - gaps - l.gutter()
	grow := 0
	for i, c := range l.columns {
		switch {
		case c.Width > 0:
			out[i] = c.Width
		case c.Grow > 0:
			grow += c.Grow
			out[i] = c.Min
		default:
			// A title keeps a blank after it, so it never runs into the
			// block of the next column.
			w := textWidth(c.Title)
			if w > 0 {
				w++
			}
			for _, r := range rows {
				if i < len(r) {
					w = max(w, oneLineOf(r[i]).Width())
				}
			}
			out[i] = w
		}
		left -= out[i]
	}
	if grow > 0 && left > 0 {
		given, last := 0, -1
		for i, c := range l.columns {
			if c.Grow > 0 {
				share := left * c.Grow / grow
				out[i] += share
				given += share
				last = i
			}
		}
		out[last] += left - given
	}
	// Short of room, the widest columns give way first, down to their
	// minimum.
	for left < 0 {
		widest := -1
		for i, c := range l.columns {
			if out[i] > max(c.Min, 1) && (widest < 0 || out[i] > out[widest]) {
				widest = i
			}
		}
		if widest < 0 {
			break
		}
		out[widest]--
		left++
	}
	return out
}

// drawHeader draws the titles of the columns, on HeaderFill across the
// whole row where it sets a background.
func (l *List[T]) drawHeader(c Canvas, th Theme, widths []int) {
	style := th.Header
	if fill := background(th.HeaderFill); fill != "" {
		c.FillRow(0, 0, fill)
		style = theme.Join(th.Header, fill)
	}
	x := l.gutter()
	for i, col := range l.columns {
		if i >= len(widths) {
			break
		}
		w := widths[i]
		drawCells(c, x, 0, []Line{{{Text: col.Title}}}, []int{w}, []Column{col}, style, false)
		x += w + 1
	}
}

// drawCells draws the cells of a row into the columns.
// With styled, a column's Style lies between base and the cells' styles.
func drawCells(c Canvas, x, y int, cells []Line, widths []int, columns []Column, base theme.Style, styled bool) {
	for i, w := range widths {
		if i >= len(cells) {
			break
		}
		cell := TruncateLine(oneLineOf(cells[i]), w)
		off := 0
		switch columns[i].Align {
		case AlignRight:
			off = w - cell.Width()
		case AlignCenter:
			off = (w - cell.Width()) / 2
		}
		under := base
		if styled && columns[i].Style != "" {
			under = theme.Join(base, columns[i].Style)
		}
		if columns[i].Fill {
			// The background the cell is drawn on, its own or the
			// column's or the row's, fills the column.
			first := under
			if len(cell) > 0 {
				first = theme.Join(under, cell[0].Style)
			}
			if background(first) != "" {
				c.Sub(x, 0, w, c.Height()).FillRow(0, y, first)
			}
		}
		if len(cell) > 0 && background(cell[0].Style) != "" {
			if columns[i].Fill || i == 0 && columns[0].Align == AlignLeft {
				// The cell is one block on the background of its first
				// span, as the list fills it: the spans after it stay on
				// it, unless they set one of their own.
				under = theme.Join(under, background(cell[0].Style))
			}
		}
		c.Line(x+off, y, onBase(cell, under))
		x += w + 1
	}
}

// leadStyle is the style of the first span of a row where it sets a
// background and starts the row, so the gutter takes it on: the first
// column aligned left, or no columns.
func leadStyle(cells []Line, columns []Column) theme.Style {
	if len(cells) == 0 || len(cells[0]) == 0 || len(columns) > 0 && columns[0].Align != AlignLeft {
		return ""
	}
	if s := cells[0][0].Style; background(s) != "" {
		return s
	}
	return ""
}

// oneLineOf is l with the text of every span made safe for one line.
func oneLineOf(l Line) Line {
	out := make(Line, len(l))
	for i, s := range l {
		out[i] = Span{Text: oneLine(s.Text), Style: s.Style}
	}
	return out
}

// onBase is l with base under the style of every span.
func onBase(l Line, base theme.Style) Line {
	if base == "" {
		return l
	}
	out := make(Line, len(l))
	for i, s := range l {
		out[i] = Span{Text: s.Text, Style: theme.Join(base, s.Style)}
	}
	return out
}

// Draw draws the header, the rows in view, the scroll bar and the filter
// line.
func (l *List[T]) Draw(c Canvas) {
	l.draw(c, c.Focused(l))
}

func (l *List[T]) draw(c Canvas, focused bool) {
	th := c.Theme()
	y0 := 0
	height := c.Height()
	showFilter := l.filtering || l.Filter() != ""
	if showFilter {
		height--
	}
	if l.header() && height > 0 {
		y0 = 1
		height--
	}
	// Navigation still needs a cursor position when the filter takes
	// the entire viewport. Only real item rows can be drawn or clicked.
	l.height = max(height, 0)
	page := max(l.height, 1)
	if l.cursor < l.top {
		l.top = l.cursor
	}
	if l.cursor >= l.top+page {
		l.top = l.cursor - page + 1
	}
	l.top = min(l.top, max(len(l.shown)-page, 0))
	rows := make([][]Line, 0, l.height)
	for i := l.top; i < len(l.shown) && i < l.top+l.height; i++ {
		rows = append(rows, l.cells(l.items[l.shown[i]]))
	}
	width := c.Width() - 1
	var widths []int
	if l.columns != nil {
		widths = l.widths(width, rows)
	}
	if y0 > 0 && len(widths) > 1 {
		// The titles of the guide line up with the second column.
		l.guide.propose(c.f, c.x+l.gutter()+widths[0]+1, rankTable)
	}
	if y0 > 0 {
		l.drawHeader(c, th, widths)
	}
	if l.height > 0 && len(l.shown) == 0 {
		text := l.empty
		if l.loading {
			text = "Loading…"
		}
		c.Text(l.gutter(), y0, text, th.Muted)
	}
	for r, cells := range rows {
		i := l.top + r
		y := y0 + r
		item := l.items[l.shown[i]]
		base := theme.Style("")
		if l.style != nil {
			base = l.style(item)
		}
		marked := l.marked(i)
		// A row under the cursor or marked runs on a background of its
		// own across the whole width, the scroll bar included. Its cells
		// keep the colors they have on any other row, and a cell with a
		// background of its own, such as a badge, keeps that.
		var under theme.Style
		if marked {
			under = th.Marked
		}
		if i == l.cursor {
			cursor := th.CursorBlurred
			if focused {
				cursor = th.Cursor
			}
			// Its colors and attributes lie under the cell's own, its
			// background over every cell without one.
			under = cursor
			if marked && th.CursorMarked != "" {
				// A marked row under the cursor is told from both.
				under = theme.Join(cursor, th.CursorMarked)
			}
		}
		rc := c.withUnder(under)
		if under != "" {
			rc.FillRow(0, y, "")
			if background(base) != "" {
				// The row's own background gives way to it.
				base = theme.Join(base, "49")
			}
		}
		// A first cell that starts on a background of its own, such as a
		// badge, runs left across the gutter and right to the end of its
		// column.
		if lead := leadStyle(cells, l.columns); lead != "" {
			// It fills its column, so cells of different widths make one
			// block; the gap to the next column stays.
			span := l.gutter() + cells[0].Width()
			if len(widths) > 0 {
				span = l.gutter() + widths[0]
			}
			c.Sub(0, 0, min(span, width), c.Height()).FillRow(0, y, theme.Join(base, lead))
		}
		if marked {
			// The mark sits on what is under it, a badge included, in its
			// own color as given, so it stands out the same on every row.
			// A bar on what is under it, a badge included, in the
			// color of the mark as given, so it shows the same on every row.
			c.exact(0, y, "▌", theme.Join(c.bgAt(0, y), th.Mark))
		}
		if l.columns != nil {
			drawCells(rc.Sub(0, 0, width, c.Height()), l.gutter(), y, cells, widths, l.columns, base, true)
			continue
		}
		x := l.gutter()
		for j, cell := range cells {
			under := base
			if j == 0 && len(cell) > 0 {
				// The leading cell stays one block on the background of
				// its first span, as the list fills it.
				under = theme.Join(base, background(cell[0].Style))
			}
			x += rc.Sub(0, 0, width, c.Height()).Line(x, y, onBase(oneLineOf(cell), under))
		}
		if x > width {
			rc.Text(width-1, y, term.Ellipsis, base)
		}
	}
	c.Sub(0, y0, c.Width(), l.height).VScrollbar(c.Width()-1, l.top, l.height, len(l.shown))
	if showFilter {
		y := c.Height() - 1
		x := c.Text(0, y, "/", th.Key)
		style := th.Text
		if !l.filtering {
			style = th.Accent
		}
		drawLine(c, x, y, l.filter, &l.filterFirst, style, l.filtering && focused)
	}
}
