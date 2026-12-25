package tui

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mittwald/cli-kit/theme"
)

// DateTimeInput is a one-line field with optional hints and examples.
// Type or paste to replace its value
// using [ParseDateTime]. While typing, the resolved value appears alongside
// the text where there is room. Enter accepts the edit, Esc discards it.
// In DateTime mode replacing just the date keeps the clock and vice versa.
//
// Left and Right select a part of the formatted value, Up and Down change
// it. PgUp and PgDown move by month, with Shift by year. F2, Alt+Down,
// Shift+Down or Ctrl+Down opens a [Calendar] for dates. Tab completes
// free text in place. Once formatted, Tab moves to the next field.
type DateTimeInput struct {
	mode         DateTimeMode
	format       DateFormat
	ref, value   time.Time
	timeline     *Timeline // Timeline clocks retain their date and offset.
	punchIndex   int
	punchDraft   *dateEditSession // Undo for a permanently editable punch.
	part         string           // Selected Go layout token, independent of display order.
	preferred    int
	edit         *editor
	preview      time.Time
	parseErr     error
	first, width int
	offset       int // Cells scrolled off the formatted value.
	view         CalendarView
	holidays     map[time.Time]bool
	popup        *Calendar
	span         *DateTimeRangeInput
	keys         *Keymap
	app          *App
	disabled     bool
	session      *dateEditSession
	typeToEdit   bool
	pendingI     bool
	hints        dateHints

	// OnChange is called for valid changes, including live previews.
	OnChange func(time.Time)
	// OnSubmit is called on Enter with a valid value.
	OnSubmit func(time.Time)
	// OnCalendarOpen can customize the dropdown before it appears.
	OnCalendarOpen func(*Calendar)
	// Validate can impose further restrictions on a parsed value.
	Validate func(time.Time) error
}

// NewDateTimeInput starts at ref, which also supplies the location and
// the meaning of "today" and "now" for the lifetime of the field. A zero
// ref uses the current local time to the minute. Use SetValue to start
// with another value.
func NewDateTimeInput(mode DateTimeMode, ref time.Time) *DateTimeInput {
	if ref.IsZero() {
		ref = time.Now().Truncate(time.Minute)
	}
	d := &DateTimeInput{mode: mode, ref: ref, keys: NewKeymap()}
	d.SetValue(ref)
	k := d.keys
	k.Bind("edit", d.beginEdit, "enter", "e").When(d.ReadOnly).InGroup("Input")
	k.Bind("edit", func() {
		d.beginEdit()
		d.pendingI = d.typeToEdit
	}, "i").When(d.ReadOnly).Hide().InGroup("Input")
	moves := func() bool { return d.ReadOnly() && d.app != nil }
	k.Bind("previous field", func() { d.app.FocusNext(-1) }, "left", "up").When(moves).Hide().InGroup("Input")
	k.Bind("next field", func() { d.app.FocusNext(1) }, "right", "down").When(moves).Hide().InGroup("Input")
	if mode != TimeOnly {
		k.Bind("calendar", d.Open, "f2", "alt+down", "shift+down", "ctrl+down").InGroup("Date")
		k.Bind("calendar", d.Open, "space").When(d.ReadOnly).Hide().InGroup("Date")
		bindMonths(k, d.months, d.TakesText)
	} else {
		k.Bind("edit", d.beginEdit, "f2").When(d.ReadOnly).Hide().InGroup("Input")
	}
	k.Bind("part", func() { d.movePart(-1) }, "left").When(d.formatted).InGroup("Input")
	k.Bind("part", func() { d.movePart(1) }, "right").When(d.formatted).Hide().InGroup("Input")
	k.Bind("increase", func() { d.adjust(1) }, "up").When(d.TakesText).InGroup("Input")
	k.Bind("decrease", func() { d.adjust(-1) }, "down").When(d.TakesText).Hide().InGroup("Input")
	k.Bind("apply", d.submit, "enter").When(func() bool { return !d.ReadOnly() && (d.session != nil || d.edit != nil || d.OnSubmit != nil) }).InGroup("Input")
	k.Bind("revert", d.revert, "esc").When(d.canRevert).InGroup("Input")
	return d
}

// Keymap returns the field's bindings.
func (d *DateTimeInput) Keymap() *Keymap { return d.keys }

// CanFocus reports whether the field is enabled.
func (d *DateTimeInput) CanFocus() bool { return !d.disabled }

// TakesText reports that the field takes typed characters.
func (d *DateTimeInput) TakesText() bool { return !d.ReadOnly() }

// Editing reports whether the field is showing free text.
func (d *DateTimeInput) Editing() bool { return d.edit != nil }

// SetDisabled keeps the field from taking focus.
func (d *DateTimeInput) SetDisabled(disabled bool) *DateTimeInput { d.disabled = disabled; return d }

// SetCalendar sets the initial dropdown view, one month by default.
func (d *DateTimeInput) SetCalendar(view CalendarView) *DateTimeInput {
	d.view = view
	return d
}

// SetHolidays marks the given dates like weekends in the dropdown.
func (d *DateTimeInput) SetHolidays(days ...time.Time) *DateTimeInput {
	d.holidays = holidayDates(days)
	if d.popup != nil {
		d.popup.holidays = d.holidays
	}
	return d
}

// CalendarSize fits the current calendar view into the space available
// for the dropdown, including while it is closed.
func (d *DateTimeInput) CalendarSize(width, height int) (int, int) {
	if d.popup != nil {
		return d.popup.Size(width, height)
	}
	return (&Calendar{view: d.view}).Size(width, height)
}

// SetDateFormat sets the numeric format for the field, preview and calendar.
// The default is [DateISO]. [DateMDY] also reads slash dates month-first.
func (d *DateTimeInput) SetDateFormat(format DateFormat) *DateTimeInput {
	if d.mode != TimeOnly && d.format != format {
		d.format = format
		if d.edit != nil {
			d.changed()
		}
	}
	return d
}

// SetValue replaces the value without calling OnChange. DateTime shows
// the instant in the reference location. DateOnly and TimeOnly take the
// date or clock as displayed in t's location.
func (d *DateTimeInput) SetValue(t time.Time) {
	if d.mode == DateTime {
		t = t.In(d.ref.Location())
	}
	d.value = d.normalize(t)
	d.punchDraft = nil
	d.edit, d.first, d.preferred = nil, 0, t.Day()
	d.part = dayPart
	if d.mode == TimeOnly {
		d.part = minutePart
	}
	d.refreshEnd()
}

func (d *DateTimeInput) reference() time.Time {
	if d.timeline != nil {
		return d.timeline.clock()
	}
	return d.ref
}

func (d *DateTimeInput) normalize(t time.Time) time.Time {
	if d.timeline != nil {
		return t
	}
	return normalizeTime(t, d.mode)
}

func (d *DateTimeInput) parse(text string, ref, base time.Time, rangeEnd bool) (time.Time, error) {
	if d.timeline != nil {
		return parseTimelineClock(text, ref, base)
	}
	return d.format.parseDateTime(text, d.mode, ref, base, rangeEnd)
}

func (d *DateTimeInput) parsed() (time.Time, error) {
	if d.edit == nil {
		if d.mode == DateOnly {
			// Keep the supplied civil date visible even if midnight is missing.
			return combineDay(d.value, time.Time{}, d.value.Location())
		}
		return d.value, nil
	}
	return d.preview, d.parseErr
}

func (d *DateTimeInput) calendarValue() time.Time {
	if t, err := d.parsed(); err == nil {
		return t
	}
	return d.value
}

// Value returns the current value, including a valid edit, or the zero
// time for incomplete or invalid text. Check Err before using the value.
func (d *DateTimeInput) Value() time.Time {
	v, _ := d.parsed()
	return v
}

// Err reports a parse or validation error for the field, if any.
func (d *DateTimeInput) Err() error {
	t, err := d.parsed()
	if err == nil && d.Validate != nil {
		return d.Validate(t)
	}
	return err
}

// Forms ask for validation several times per frame. Parse only when
// the text or the reference for a relative end changes.
func (d *DateTimeInput) refreshPreview(text string) {
	ref, base := d.reference(), d.value
	rangeEnd := d.span != nil && d == d.span.end
	if rangeEnd {
		var err error
		ref, base, err = d.span.endReference(text)
		if err != nil {
			d.preview, d.parseErr = time.Time{}, err
			return
		}
	}
	d.preview, d.parseErr = d.parse(text, ref, base, rangeEnd)
}

func (d *DateTimeInput) refreshEnd() {
	if r := d.span; r != nil && d == r.start && r.end.edit != nil {
		r.end.refreshPreview(r.end.edit.String())
	}
}

func (d *DateTimeInput) changed() {
	d.refreshEdit(true)
}

// A clock update can make a pasted range parseable in the background.
// Only an interactive edit should transfer focus to its second half.
func (d *DateTimeInput) refreshEdit(interactive bool) {
	if d.edit != nil {
		text := d.edit.String()
		if d.span != nil && d == d.span.start && d.span.split(text, interactive) {
			return
		}
		if d.timeline != nil && d.session == nil && d.punchDraft == nil {
			d.punchDraft = &dateEditSession{punches: d.timeline.snapshotPunches()}
		}
		d.refreshPreview(text)
	}
	d.refreshEnd()
	if d.OnChange != nil && d.Err() == nil {
		d.OnChange(d.Value())
	}
}

func (d *DateTimeInput) canRevert() bool {
	return d.edit != nil || d.session != nil && d.session.active || d.span != nil && d.span.original != nil
}

func (d *DateTimeInput) revert() {
	if d.session != nil || d.timeline != nil {
		d.cancelEdit()
		return
	}
	if r := d.span; r != nil && r.original != nil {
		r.SetValue(r.original.first, r.original.last)
		r.changed()
		return
	}
	d.edit = nil
	d.changed()
}

func (d *DateTimeInput) submit() {
	if d.session != nil {
		if !d.saveEdit() {
			return
		}
		if d.span != nil {
			if d.span.OnSubmit != nil {
				d.span.OnSubmit(d.span.Value())
			}
		} else if d.OnSubmit != nil {
			d.OnSubmit(d.Value())
		}
		return
	}
	if d.Err() != nil {
		return
	}
	d.finishText()
	if d.OnSubmit != nil {
		d.OnSubmit(d.Value())
	}
}

func (d *DateTimeInput) dropdownField() Focusable { return d }

// Open drops a calendar below the field. Escape leaves even a partial
// edit untouched. Choosing a day keeps the clock time.
func (d *DateTimeInput) Open() {
	if d.app == nil || d.mode == TimeOnly || d.popup != nil {
		return
	}
	app := d.app
	anchor := app.focusAnchor(d)
	if anchor == nil || d.popup != nil {
		return
	}
	locked := d.ReadOnly()
	d.beginEdit()
	session := d.session
	t := d.calendarValue()
	cal := NewCalendar(d.view, d.ref).SetDateFormat(d.format)
	cal.holidays = d.holidays
	d.popup = cal
	cal.SetValue(t)
	cal.keys.Bind("cancel", app.Pop, "esc", "f2").InGroup("Calendar")
	cal.keys.Bind("help", app.ShowHelp, "f1", "?").InGroup("Calendar")
	var placement Widget = anchor.owner
	customize := d.OnCalendarOpen
	cal.OnSelect = func(time.Time) { d.setDay(cal.day, t, cal.day.Day()) }
	if d.span != nil {
		placement = d.span
		customize = d.span.OnCalendarOpen
		d.span.configureCalendar(cal, d)
	}
	sameEdit := func() bool { return d.app == app && d.session == session && !d.ReadOnly() }
	selecting := false
	selectDay := cal.OnSelect
	cal.OnSelect = func(day time.Time) {
		if app.top().w != cal || len(app.layers) < 2 {
			return
		}
		selecting = app.layers[len(app.layers)-2] == anchor.layer && anchor.valid() && sameEdit()
		app.Pop()
		// Restoring focus runs caller code, which can change pages,
		// start another edit or put a new popup over this one.
		if selecting && anchor.active() && sameEdit() && d.popup == nil {
			selectDay(day)
		} else if locked && session != nil {
			session.active = false
		}
	}
	if customize != nil {
		customize(cal)
	}
	app.push(cal, LayerOptions{Anchor: placement, OnClose: func() {
		if locked && !selecting && session != nil {
			session.active = false
		}
		d.view, d.popup = cal.View(), nil
		if d.span != nil {
			d.span.SetCalendar(d.view)
		}
	}}, func() bool { return anchor.active() && sameEdit() })
}

func (d *DateTimeInput) hasArrow() bool {
	return d.mode != TimeOnly
}

const (
	dateTimeGap = "  "
	yearPart    = "2006"
	monthPart   = "01"
	dayPart     = "02"
	hourPart    = "15"
	minutePart  = "04"
	secondPart  = "05"
)

func (d *DateTimeInput) formatted() bool { return !d.ReadOnly() && d.edit == nil }

func (d *DateTimeInput) layout(t time.Time) string {
	if d.mode == DateOnly {
		return d.format.layout()
	}
	clock := "15:04"
	if d.value.Second() != 0 || t.Second() != 0 || d.part == secondPart {
		clock = time.TimeOnly
	}
	if d.mode == TimeOnly {
		return clock
	}
	return d.format.layout() + dateTimeGap + clock
}

// Each part is a fixed-width number in display order.
func (d *DateTimeInput) parts() []string {
	return strings.FieldsFunc(d.layout(d.value), func(r rune) bool { return r < '0' || r > '9' })
}

func (d *DateTimeInput) movePart(delta int) {
	parts := d.parts()
	i := slices.Index(parts, d.part)
	d.part = parts[max(0, min(i+delta, len(parts)-1))]
}

func (d *DateTimeInput) months(n int) {
	t, err := d.parsed()
	if err != nil {
		return
	}
	want := d.preferred
	if d.edit != nil {
		want = t.Day()
	}
	d.setDay(shiftMonth(t, n, want), t, want)
}

func (d *DateTimeInput) setDay(day, clock time.Time, preferred int) {
	if !validYear(day) {
		return
	}
	loc := clock.Location()
	if d.mode == DateOnly {
		clock = time.Time{}
	}
	t, err := combineDay(day, clock, loc)
	if err != nil {
		// Keep a nonexistent local clock visible for correction.
		d.edit = newEditor(false)
		text := day.Format(d.format.layout())
		if d.mode == DateTime {
			text += dateTimeGap + clock.Format(time.TimeOnly)
		}
		d.edit.set(text)
		d.changed()
		return
	}
	d.value, d.preferred, d.edit = t, preferred, nil
	d.changed()
}

func (d *DateTimeInput) adjust(n int) {
	t, err := d.parsed()
	if err != nil {
		return
	}
	switch d.part {
	case yearPart:
		d.months(n * 12)
	case monthPart:
		d.months(n)
	case dayPart:
		day := civilDay(t).AddDate(0, 0, n)
		d.setDay(day, t, day.Day())
	default:
		unit := time.Minute
		switch d.part {
		case hourPart:
			unit = time.Hour
		case secondPart:
			unit = time.Second
		}
		t = t.Add(time.Duration(n) * unit)
		if d.timeline != nil && !civilDay(t).Equal(civilDay(d.value)) {
			return
		}
		if d.mode == TimeOnly || validYear(t) {
			d.punchDraft = nil
			d.value, d.edit, d.preferred = d.normalize(t), nil, t.Day()
			d.changed()
		}
	}
}

// HandleKey edits free text, leaving the field's other keys to its bindings.
func (d *DateTimeInput) HandleKey(k Key) bool {
	if d.ReadOnly() {
		if !k.Printable() || !d.startsEntry(k.Rune) {
			return false
		}
		d.beginEdit()
	}
	// "i" normally unlocks the field. Restore it for "in 2 days" once
	// the space distinguishes that prefix from i followed by "now".
	if d.pendingI {
		if d.edit != nil && k.String() == "space" && d.edit.String() == "n" {
			d.edit.set("in")
		}
		d.pendingI = d.edit == nil && k.String() == "n"
	}
	if d.edit == nil {
		switch k.String() {
		case "home":
			d.part = d.parts()[0]
			return true
		case "end":
			parts := d.parts()
			d.part = parts[len(parts)-1]
			return true
		case "space":
			if d.mode != TimeOnly {
				d.Open()
				return true
			}
			return false
		case "delete", "ctrl+u":
			d.edit = newEditor(false)
			d.first = 0
			d.changed()
			return true
		case "backspace", "shift+backspace", "ctrl+backspace", "ctrl+h":
			d.edit = newEditor(false)
			d.edit.set(d.value.Format(d.layout(d.value)))
		default:
			if !k.Printable() {
				return false
			}
			d.edit = newEditor(false)
		}
		d.first = 0
	}
	if k.Code == KeyTab {
		if d.Err() == nil {
			d.finishText()
		}
		// Keep incomplete edits here for correction. Shift+Tab still
		// passes through to backward focus navigation.
		return k.Mod == 0
	}
	took, changed := d.edit.handle(k)
	if changed {
		d.changed()
	}
	return took
}

// HandlePaste starts a replacement or inserts text at the editing cursor.
func (d *DateTimeInput) HandlePaste(text string) bool {
	if d.ReadOnly() {
		first, _ := utf8.DecodeRuneInString(strings.TrimSpace(text))
		if !d.startsEntry(first) {
			return true
		}
		d.beginEdit()
	}
	d.pendingI = false
	if d.edit == nil {
		d.edit, d.first = newEditor(false), 0
	}
	d.edit.remember("")
	d.edit.insertText(oneLine(text))
	d.changed()
	return true
}

// HandleMouse selects a part, places the editing cursor, opens the
// dropdown with its arrow or adjusts the selected part with the wheel.
func (d *DateTimeInput) HandleMouse(m Mouse) bool {
	if d.disabled || d.ReadOnly() || m.Y != 0 || m.Action != MousePress {
		return false
	}
	switch m.Button {
	case MouseWheelUp:
		d.adjust(1)
	case MouseWheelDown:
		d.adjust(-1)
	case MouseLeft:
		if d.hasArrow() && m.X >= d.width-3 {
			d.Open()
		} else if d.edit != nil {
			line := d.edit.lines[0]
			d.first = min(d.first, len(line))
			d.edit.col = d.first + colAt(line[d.first:], max(0, m.X-1))
		} else {
			x := max(0, m.X-1+d.offset)
			layout := d.layout(d.value)
			for _, part := range d.parts() {
				if strings.Index(layout, part) > x {
					break
				}
				d.part = part
			}
		}
	default:
		return false
	}
	return true
}

func (d *DateTimeInput) inputRows(_, _ int) int { return 1 }

func (d *DateTimeInput) hintLines(width, height int, th Theme) []Line {
	if height <= 1 || d.hints.empty() || d.Err() != nil {
		return nil
	}
	return d.hints.lines(th, d, "", width, height-1)
}

// Size reserves space below the field for the hint and examples.
func (d *DateTimeInput) Size(width, height int) (int, int) {
	return width, 1 + len(d.hintLines(width, height, PlainTheme))
}

// drawDateText softens date separators while keeping the clock intact.
func drawDateText(c Canvas, x int, text []string, style theme.Style) {
	muted := theme.Join(style, c.Theme().Muted)
	for _, cl := range text {
		if x >= c.Width() {
			break
		}
		st := style
		if cl == "-" || cl == "." || cl == "/" {
			st = muted
		}
		x += c.Text(x, 0, cl, st)
	}
}

// By default use the same highlight as marked list rows. Some palettes put
// that color very close to the focused field, so deepen it slightly.
func datePartStyle(th Theme) theme.Style {
	if th.DatePart != "" {
		return theme.Join(th.FieldFocused, th.DatePart)
	}
	mark := background(th.Marked)
	fg, field, _ := colors(th.FieldFocused)
	_, selected, _ := colors(mark)
	if fg.known && field.known && selected.known && contrast(field.c, selected.c) < 1.25 {
		mark = paint(mix(selected.c, fg.c, 0.22), true)
	}
	if mark == "" {
		mark = theme.Reverse
	}
	return theme.Join(th.FieldFocused, mark, theme.Bold)
}

// Attach connects the DateTimeInput to the application before keyboard input.
func (d *DateTimeInput) Attach(a *App) { d.app = a }

// Draw draws the selected part or the text being edited and its preview.
func (d *DateTimeInput) Draw(c Canvas) {
	d.width = c.Width()
	th := c.Theme()
	if d.popup == nil {
		for i, line := range d.hintLines(d.width, c.Height(), th) {
			c.Line(0, 1+i, TruncateLine(line, d.width))
		}
	}
	focused := c.Focused(d)
	style := th.Field
	if focused {
		style = th.FieldFocused
	} else if d.popup != nil || d.span != nil && d.span.popup() != nil {
		// Soften the focus color while the calendar owns the cursor.
		style = th.FieldFocused
		_, active, _ := colors(style)
		_, idle, _ := colors(th.Field)
		if active.known && idle.known {
			style = theme.Join(style, paint(mix(active.c, idle.c, 0.30), true))
		}
	}
	c.FillRow(0, 0, style)
	w := d.width - 2
	if d.hasArrow() {
		c.Text(d.width-2, 0, "▾", style)
		w -= 2
	}
	field := c.Sub(1, 0, w, 1)
	if d.edit != nil {
		if t, err := d.parsed(); err == nil {
			preview := "→ " + t.Format(d.layout(t))
			// A single cell for the caret keeps "tomorrow" and its
			// preview together even in a one-month-wide field.
			if x := w - textWidth(preview); x >= textWidth(d.edit.String())+1 {
				drawDateText(field, x, clusters(preview), theme.Join(style, th.Success))
			}
		} else {
			style = theme.Join(style, th.Error)
		}
		caret := d.edit.scrollLine(field.Width(), &d.first)
		drawDateText(field, 0, d.edit.lines[0][d.first:], style)
		if focused {
			field.ShowCursor(caret, 0)
		}
		return
	}
	layout := d.layout(d.value)
	s := d.value.Format(layout)
	start := strings.Index(layout, d.part)
	end := start + len(d.part)
	d.offset = max(0, end-w)
	drawDateText(field, -d.offset, clusters(s), style)
	if focused && !d.ReadOnly() {
		field.Text(start-d.offset, 0, s[start:end], datePartStyle(th))
	}
	if d.mode != TimeOnly && w >= len(s)+5 {
		field.Text(len(s)+2, 0, d.value.Format("Mon"), theme.Join(style, th.Muted))
	}
}
