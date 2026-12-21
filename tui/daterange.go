package tui

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

// DateTimeRangeInput edits two endpoints with a shared calendar. Tab moves
// between formatted endpoints. Enter advances from the start to the end,
// then submits the range. Type ".." or "-" between the endpoints.
type DateTimeRangeInput struct {
	start, end    *DateTimeInput
	original      *datePair // Before a typed or pasted pair, until accepted.
	updating      bool
	showDayCounts bool
	hints         dateHints
	validateOrder func(start, end time.Time) error // For clocks with known dates and offsets.

	// OnChange receives valid edits, including live previews.
	OnChange func(start, end time.Time)
	// OnSubmit receives a valid range on Enter in the end field, or
	// from either field when saving a read-only edit.
	OnSubmit func(start, end time.Time)
	// Validate can impose additional restrictions on a range.
	Validate func(start, end time.Time) error
	// OnCalendarOpen can customize the shared dropdown before it appears.
	OnCalendarOpen func(*Calendar)
}

// NewDateTimeRangeInput starts both endpoints at ref, as in [NewDateTimeInput].
// DateOnly selects inclusive days. TimeOnly uses a single day. Use DateTime
// for intervals that cross midnight.
func NewDateTimeRangeInput(mode DateTimeMode, ref time.Time) *DateTimeRangeInput {
	start := NewDateTimeInput(mode, ref)
	end := NewDateTimeInput(mode, start.ref)
	r := &DateTimeRangeInput{start: start, end: end}
	start.span, end.span = r, r
	start.OnChange = func(time.Time) { r.changed() }
	end.OnChange = start.OnChange
	start.OnSubmit = func(time.Time) {
		if start.app != nil {
			start.app.Focus(end)
		}
	}
	end.OnSubmit = func(time.Time) {
		if r.Err() != nil {
			return
		}
		// A mouse click can leave a live start edit behind.
		r.start.finishText()
		if r.OnSubmit != nil {
			r.OnSubmit(r.Value())
		}
	}
	return r.SetCalendar(CalendarTwoMonths)
}

// Children returns the endpoints in focus order.
func (r *DateTimeRangeInput) Children() []Widget { return []Widget{r.start, r.end} }

// SetValue replaces both endpoints without calling OnChange.
func (r *DateTimeRangeInput) SetValue(start, end time.Time) {
	r.original = nil
	r.start.SetValue(start)
	r.end.SetValue(end)
}

// Value returns both endpoints, including live edits. Check Err before use.
func (r *DateTimeRangeInput) Value() (time.Time, time.Time) {
	return r.start.Value(), r.end.Value()
}

// Err checks the two inputs, their order, and any custom validation.
func (r *DateTimeRangeInput) Err() error {
	if err := r.start.Err(); err != nil {
		return err
	}
	if err := r.end.Err(); err != nil {
		return err
	}
	start, end := r.Value()
	a, b := start, end
	if r.start.mode == DateOnly {
		a, b = civilDay(a), civilDay(b)
	}
	if r.validateOrder != nil {
		if err := r.validateOrder(start, end); err != nil {
			return err
		}
	} else if b.Before(a) {
		return errors.New("end must be on or after start")
	}
	if r.Validate != nil {
		return r.Validate(start, end)
	}
	return nil
}

func (r *DateTimeRangeInput) changed() {
	if r.updating {
		return
	}
	r.acceptPair()
	if r.OnChange != nil && r.Err() == nil {
		r.OnChange(r.Value())
	}
}

func (r *DateTimeRangeInput) acceptPair() {
	if r.original != nil && !r.Editing() && r.Err() == nil {
		r.original = nil
	}
}

// Editing reports whether either endpoint is showing free text.
func (r *DateTimeRangeInput) Editing() bool { return r.start.Editing() || r.end.Editing() }

// SetDisabled keeps both endpoints from taking focus.
func (r *DateTimeRangeInput) SetDisabled(disabled bool) *DateTimeRangeInput {
	r.start.SetDisabled(disabled)
	r.end.SetDisabled(disabled)
	return r
}

// SetDateFormat changes the numeric format of both endpoints and the calendar.
func (r *DateTimeRangeInput) SetDateFormat(format DateFormat) *DateTimeRangeInput {
	r.start.SetDateFormat(format)
	r.end.SetDateFormat(format)
	if cal := r.popup(); cal != nil {
		cal.SetDateFormat(format)
	}
	return r
}

// SetCalendar selects the dropdown view, two months by default.
func (r *DateTimeRangeInput) SetCalendar(view CalendarView) *DateTimeRangeInput {
	r.start.SetCalendar(view)
	r.end.SetCalendar(view)
	return r
}

// SetHolidays marks bank holidays and excludes them from the workday count.
func (r *DateTimeRangeInput) SetHolidays(days ...time.Time) *DateTimeRangeInput {
	r.start.SetHolidays(days...)
	r.end.holidays = r.start.holidays
	if r.end.popup != nil {
		r.end.popup.holidays = r.end.holidays
	}
	return r
}

// SetShowDayCounts adds a muted line of inclusive days and workdays below
// the fields when space permits. The calendar shows its own counts while open.
// The line is off by default and never shown for time-only ranges.
func (r *DateTimeRangeInput) SetShowDayCounts(show bool) *DateTimeRangeInput {
	r.showDayCounts = show
	return r
}

// DayCountsText formats the live range for a custom hint line, abbreviating
// the units to fit width. Zero uses full labels. Invalid and time-only ranges
// return an empty string.
func (r *DateTimeRangeInput) DayCountsText(width int) string {
	if r.start.mode == TimeOnly || r.Err() != nil {
		return ""
	}
	start, end := r.Value()
	days, work := countDays(civilDay(start), civilDay(end), r.start.holidays)
	return formatDayCounts(days, work, width)
}

func (r *DateTimeRangeInput) popup() *Calendar {
	if r.start.popup != nil {
		return r.start.popup
	}
	return r.end.popup
}

// CalendarSize returns the size of the shared dropdown.
func (r *DateTimeRangeInput) CalendarSize(width, height int) (int, int) {
	if cal := r.popup(); cal != nil {
		return cal.Size(width, height)
	}
	return r.start.CalendarSize(width, height)
}

// A four-digit year can also be a clock (2026 is 20:26). Wait until
// the first dash cannot belong to an ISO date before splitting a pair.
var (
	isoDatePrefix = regexp.MustCompile(`^\d{4}-\d{0,2}(?:$|-)`)
	isoZonePrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}[Tt]\d{2}:\d{2}:\d{2}(?:[.,]\d+)?-`)
)

func cutRange(text string, mode DateTimeMode) (string, string, bool) {
	for _, separator := range []string{"..", " to ", " – ", " - ", " → "} {
		if left, right, ok := strings.Cut(text, separator); ok {
			return left, right, true
		}
	}
	text = strings.TrimSpace(text)
	// Skip a signed offset, ISO date separators and a negative RFC 3339 zone.
	start := 0
	if strings.HasPrefix(text, "-") {
		start = 1
	} else if mode != TimeOnly {
		start = len(isoDatePrefix.FindString(text))
		if mode == DateTime && start > 0 {
			start = max(start, len(isoZonePrefix.FindString(text)))
		}
	}
	i := strings.IndexByte(text[start:], '-')
	if i < 0 {
		return "", "", false
	}
	i += start
	return text[:i], text[i+1:], true
}

// Type or paste a pair into the first field. A clock on its own in the
// second half then inherits the start date, even for "tomorrow 9am..11am".
func (r *DateTimeRangeInput) split(text string) bool {
	left, right, ok := cutRange(text, r.start.mode)
	if !ok {
		return false
	}
	t, err := r.start.format.parseDateTime(left, r.start.mode, r.start.ref, r.start.value, false)
	if err != nil {
		return false
	}
	// The end inherits the new start as its base. Keep both old values
	// for Esc unless the read-only edit session already owns the undo.
	if r.original == nil && r.start.session == nil {
		r.original = &datePair{r.start.value, r.end.value}
	}
	r.start.SetValue(t)
	r.end.SetValue(t)
	if r.start.app != nil {
		r.start.app.Focus(r.end)
	}
	r.end.HandlePaste(strings.TrimSpace(right))
	return true
}

// An end that depends on the start must wait for a valid start. Calendar
// words like "today" still refer to the field's fixed reference date.
func (r *DateTimeRangeInput) endReference(text string) (time.Time, time.Time, error) {
	start, err := r.start.parsed()
	s := strings.ToLower(strings.Join(strings.Fields(text), " "))
	if strings.HasPrefix(s, "+") || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "in ") {
		return start, start, err
	}
	// "Mon..Fri" ends on the Friday following that Monday.
	day := s
	if m := datedClock.FindStringSubmatch(s); m != nil {
		day = m[1]
	}
	ref, base := r.end.ref, r.end.value
	if nameIndex(weekdays[:], strings.TrimSuffix(day, ".")) >= 0 {
		return start, base, err
	}
	if r.end.mode == DateTime && (err != nil || civilDay(base).Before(civilDay(start))) {
		if _, ok := parseClock(s); ok && !shortNumber.MatchString(s) {
			return ref, start, err
		}
	}
	return ref, base, nil
}

func (r *DateTimeRangeInput) configureCalendar(cal *Calendar, active *DateTimeInput) {
	start, end := r.start.calendarValue(), r.end.calendarValue()
	if active == r.start {
		cal.SetRange(end, start)
	} else {
		cal.SetRange(start, end)
	}
	cal.OnSelect = func(time.Time) {
		first, last := cal.bounds()
		active.app.Pop()
		// Commit together. Keep any nonexistent local clock editable.
		r.updating = true
		r.start.setDay(first, start, first.Day())
		r.end.setDay(last, end, last.Day())
		r.updating = false
		active.app.Focus(active)
		r.changed()
	}
	if r.OnCalendarOpen != nil {
		r.OnCalendarOpen(cal)
	}
}

func (r *DateTimeRangeInput) inputRows(width, height int) int {
	field := max(len(r.start.layout(r.start.value)), len(r.end.layout(r.end.value))) + 2
	if r.start.hasArrow() {
		field += 2
	}
	if width < 2*field+3 && height >= 2 {
		return 2
	}
	return 1
}

func (r *DateTimeRangeInput) layout(width, height int, th Theme) (fields, inset int, hints []Line) {
	fields = r.inputRows(width, height)
	if fields == 2 && width >= len(r.end.layout(r.end.value))+9 {
		inset = 5
	}
	showCounts := r.showDayCounts && r.start.mode != TimeOnly
	if fields >= height || (!showCounts && r.hints.empty()) || r.Err() != nil {
		return fields, inset, nil
	}
	width -= inset
	var counts string
	if showCounts {
		counts = r.DayCountsText(width)
	}
	return fields, inset, r.hints.lines(th, r.start, counts, width, height-fields)
}

// Size keeps the endpoints side by side or stacks them on narrow screens.
func (r *DateTimeRangeInput) Size(width, height int) (int, int) {
	fields, _, hints := r.layout(width, height, PlainTheme)
	return width, fields + len(hints)
}

// Draw gives both endpoints equal space and access to the shared calendar.
func (r *DateTimeRangeInput) Draw(c Canvas) {
	w := c.Width()
	fields, inset, hints := r.layout(w, c.Height(), c.Theme())
	if fields == 2 {
		if inset > 0 {
			c.Text(0, 0, "From", c.Theme().Muted)
			c.Text(0, 1, "To", c.Theme().Muted)
		}
		c.Sub(inset, 0, w-inset, 1).Draw(r.start)
		c.Sub(inset, 1, w-inset, 1).Draw(r.end)
	} else {
		left := max((w-3)/2, 0)
		c.Sub(0, 0, left, 1).Draw(r.start)
		c.Text(left, 0, " → ", c.Theme().Muted)
		c.Sub(left+3, 0, w-left-3, 1).Draw(r.end)
	}
	if r.popup() == nil {
		for i, line := range hints {
			c.Line(inset, fields+i, TruncateLine(line, w-inset))
		}
	}
}
