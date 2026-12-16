package tui

import (
	"fmt"
	"math"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

// CalendarView is the amount of a [Calendar] to show when there is room.
type CalendarView int

const (
	// CalendarMonth shows one month.
	CalendarMonth CalendarView = iota
	// CalendarTwoMonths shows consecutive months side by side or stacked.
	CalendarTwoMonths
	// CalendarWeek shows the selected week under its month and weekdays.
	CalendarWeek
	// CalendarLine shows the week on a single line.
	CalendarLine
)

type calendarMode int

const (
	singleDay calendarMode = iota
	browseRange
	extendRange
	lockedRange
)

// Calendar is a Monday-first date picker. The arrows move by day and
// week, Home and End go to Monday and Sunday, PgUp and PgDown move by
// month (with Shift by year), t goes to today and F3 cycles the views.
// Enter, Space or a click chooses the day under the cursor.
type Calendar struct {
	view              CalendarView
	format            DateFormat
	today, day, first time.Time
	anchor, endpoint  time.Time
	holidays          map[time.Time]bool
	mode              calendarMode
	preferred         int
	keys              *Keymap
	cells             []calendarCell
	lastDay, pulse    time.Time
	headers           [2]calendarHeader

	// OnChange is called when the user moves to another day.
	OnChange func(time.Time)
	// OnSelect is called when the user chooses the day.
	OnSelect func(time.Time)
}

type calendarCell struct {
	x, y, width int
	day         time.Time
}

// Each visible month has its own heading. Crossing December can change
// the year of just one of the two headings.
type calendarHeader struct {
	date, monthPulse, yearPulse time.Time
}

// NewCalendar returns a calendar with today selected.
// SetValue moves the cursor without changing the day marked as today.
func NewCalendar(view CalendarView, today time.Time) *Calendar {
	cal := &Calendar{today: today, view: view, keys: NewKeymap()}
	cal.SetValue(today)
	k := cal.keys
	k.Bind("start", cal.startRange, "space").When(func() bool { return cal.mode == browseRange }).InGroup("Calendar")
	k.Bind("lock", cal.lockRange, "space").When(cal.PickingRange).InGroup("Calendar")
	k.Bind("restart", cal.startRange, "space").When(cal.RangeLocked).InGroup("Calendar")
	k.Bind("choose", cal.choose, "enter").When(func() bool { return cal.mode != browseRange }).InGroup("Calendar")
	k.Bind("choose", cal.choose, "space").When(func() bool { return !cal.RangeMode() }).Hide().InGroup("Calendar")
	k.Bind("view", cal.CycleView, "f3").InGroup("Calendar")
	k.Bind("today", func() { cal.move(civilDay(today), today.Day()) }, "t", ".").InGroup("Calendar")
	k.Bind("day", func() { cal.days(-1) }, "left", "h").InGroup("Calendar")
	k.Bind("day", func() { cal.days(1) }, "right", "l").Hide().InGroup("Calendar")
	k.Bind("week", func() { cal.days(-7) }, "up", "k").InGroup("Calendar")
	k.Bind("week", func() { cal.days(7) }, "down", "j").Hide().InGroup("Calendar")
	k.Bind("Monday", func() { cal.days(-mondayIndex(cal.day)) }, "home").Hide().InGroup("Calendar")
	k.Bind("Sunday", func() { cal.days(6 - mondayIndex(cal.day)) }, "end").Hide().InGroup("Calendar")
	bindMonths(k, cal.months, nil)
	return cal
}

func bindMonths(k *Keymap, move func(int), enabled func() bool) {
	k.Bind("previous month", func() { move(-1) }, "pgup").When(enabled).Hide().InGroup("Calendar")
	k.Bind("next month", func() { move(1) }, "pgdown").When(enabled).Hide().InGroup("Calendar")
	k.Bind("previous year", func() { move(-12) }, "shift+pgup", "ctrl+pgup").When(enabled).Hide().InGroup("Calendar")
	k.Bind("next year", func() { move(12) }, "shift+pgdown", "ctrl+pgdown").When(enabled).Hide().InGroup("Calendar")
}

func mondayIndex(d time.Time) int { return (int(d.Weekday()) + 6) % 7 }

// View returns the requested view, before fitting it to the screen.
func (cal *Calendar) View() CalendarView { return cal.view }

// SetDateFormat sets the compact numeric date and the month/day order
// in the long footer. Weeks still start on Monday.
func (cal *Calendar) SetDateFormat(format DateFormat) *Calendar {
	cal.format = format
	return cal
}

// SetHolidays replaces the bank holidays. Each date is read in its own
// location, ignoring clock time. Holidays use the weekend color.
func (cal *Calendar) SetHolidays(days ...time.Time) *Calendar {
	cal.holidays = holidayDates(days)
	return cal
}

func holidayDates(days []time.Time) map[time.Time]bool {
	if len(days) == 0 {
		return nil
	}
	dates := make(map[time.Time]bool, len(days))
	for _, day := range days {
		dates[civilDay(day)] = true
	}
	return dates
}

// SetView switches views, keeping the cursor on the same day.
func (cal *Calendar) SetView(view CalendarView) {
	cal.view = view
	cal.first = cal.firstMonth()
}

func (cal *Calendar) firstMonth() time.Time {
	if cal.view == CalendarTwoMonths && cal.day.Year() == 9999 && cal.day.Month() == time.December {
		return shiftMonth(cal.day, -1, 1)
	}
	return shiftMonth(cal.day, 0, 1)
}

// CycleView switches from two months to one month, a week, a line and back.
func (cal *Calendar) CycleView() {
	switch cal.view {
	case CalendarTwoMonths:
		cal.SetView(CalendarMonth)
	case CalendarMonth:
		cal.SetView(CalendarWeek)
	case CalendarWeek:
		cal.SetView(CalendarLine)
	default:
		cal.SetView(CalendarTwoMonths)
	}
}

// Value returns the selected day at midnight in the location of today.
// If local midnight does not exist, it returns the same civil day in UTC.
func (cal *Calendar) Value() time.Time {
	return cal.localDay(cal.day)
}

func (cal *Calendar) localDay(day time.Time) time.Time {
	t, err := combineDay(day, time.Time{}, cal.today.Location())
	if err != nil {
		return day // Calendar days are stored at UTC midnight.
	}
	return t
}

// SetValue returns to single-day selection without calling OnChange.
func (cal *Calendar) SetValue(day time.Time) {
	cal.mode = singleDay
	cal.day, cal.preferred = civilDay(day), day.Day()
	cal.first = cal.firstMonth()
}

// SetRange highlights every day between anchor and cursor, inclusive.
// Moving the cursor preserves this range until Space sets a new anchor.
// A second Space locks the other endpoint. A third starts a new range.
// Enter applies the highlighted range with or without the second Space
// and calls OnSelect with the second endpoint.
// Read Range for both dates. Two clicks also select a range.
func (cal *Calendar) SetRange(anchor, cursor time.Time) {
	cal.SetValue(cursor)
	cal.mode, cal.anchor, cal.endpoint = browseRange, civilDay(anchor), cal.day
	if cal.view == CalendarTwoMonths && cal.anchor.Before(cal.first) && !cal.anchor.Before(cal.first.AddDate(0, -1, 0)) {
		cal.first = cal.first.AddDate(0, -1, 0)
	}
}

// RangeMode reports whether the calendar selects an interval.
func (cal *Calendar) RangeMode() bool { return cal.mode != singleDay }

// PickingRange reports whether moving the cursor extends a new range.
func (cal *Calendar) PickingRange() bool { return cal.mode == extendRange }

// RangeLocked reports whether both endpoints are fixed pending confirmation.
func (cal *Calendar) RangeLocked() bool { return cal.mode == lockedRange }

func (cal *Calendar) startRange() {
	cal.anchor, cal.mode = cal.day, extendRange
}

func (cal *Calendar) lockRange() {
	cal.endpoint, cal.mode = cal.day, lockedRange
}

func (cal *Calendar) bounds() (time.Time, time.Time) {
	if !cal.RangeMode() {
		return cal.day, cal.day
	}
	end := cal.endpoint
	if cal.PickingRange() {
		end = cal.day
	}
	if cal.anchor.Before(end) {
		return cal.anchor, end
	}
	return end, cal.anchor
}

// Range returns the selected days in chronological order, using the
// same midnight convention as Value.
func (cal *Calendar) Range() (time.Time, time.Time) {
	start, end := cal.bounds()
	return cal.localDay(start), cal.localDay(end)
}

// DayCounts counts both endpoints of the highlighted range. Workdays
// are Monday through Friday, excluding dates supplied by SetHolidays.
func (cal *Calendar) DayCounts() (days, workdays int) {
	start, end := cal.bounds()
	return countDays(start, end, cal.holidays)
}

func countDays(start, end time.Time, holidays map[time.Time]bool) (days, workdays int) {
	// Civil dates are UTC midnights. Subtract Unix seconds to avoid
	// time.Duration's limit of roughly 292 years.
	days = int((end.Unix()-start.Unix())/86400) + 1
	workdays = days / 7 * 5
	for i := range days % 7 {
		if (mondayIndex(start)+i)%7 < 5 {
			workdays++
		}
	}
	for day := range holidays {
		if mondayIndex(day) < 5 && !day.Before(start) && !day.After(end) {
			workdays--
		}
	}
	return days, workdays
}

func (cal *Calendar) countsText(width int) string {
	days, work := cal.DayCounts()
	return formatDayCounts(days, work, width)
}

func formatDayCounts(days, work, width int) string {
	count := func(n int, unit string) string {
		if n != 1 {
			unit += "s"
		}
		return fmt.Sprintf("%d %s", n, unit)
	}
	label := count(days, "day") + " · " + count(work, "workday")
	if width == 0 || textWidth(label) <= width {
		return label
	}
	return fmt.Sprintf("%dd · %dwd", days, work)
}

func (cal *Calendar) days(n int) {
	d := cal.day.AddDate(0, 0, n)
	cal.move(d, d.Day())
}

func (cal *Calendar) months(n int) {
	cal.move(shiftMonth(cal.day, n, cal.preferred), cal.preferred)
}

func (cal *Calendar) move(d time.Time, preferred int) {
	if d.Equal(cal.day) || !validYear(d) {
		return
	}
	cal.day, cal.preferred = d, preferred
	// Keep both months stationary as the cursor crosses between them.
	if d.Before(cal.first) || cal.view != CalendarTwoMonths {
		cal.first = shiftMonth(d, 0, 1)
	} else if !d.Before(cal.first.AddDate(0, 2, 0)) {
		cal.first = shiftMonth(d, -1, 1)
	}
	if cal.OnChange != nil {
		cal.OnChange(cal.Value())
	}
}

func (cal *Calendar) choose() {
	if cal.PickingRange() {
		cal.lockRange()
	}
	selected := cal.day
	if cal.RangeLocked() {
		selected, cal.mode = cal.endpoint, browseRange
	}
	if cal.OnSelect != nil {
		cal.OnSelect(cal.localDay(selected))
	}
}

// Keymap returns the calendar's bindings.
func (cal *Calendar) Keymap() *Keymap { return cal.keys }

// CanFocus reports that the calendar takes focus.
func (*Calendar) CanFocus() bool { return true }

// HandleKey leaves keys outside the calendar's bindings to its parent.
func (*Calendar) HandleKey(Key) bool { return false }

// HandleMouse chooses a day on click and scrolls the calendar with the wheel.
func (cal *Calendar) HandleMouse(m Mouse) bool {
	if m.Action != MousePress {
		return false
	}
	switch m.Button {
	case MouseLeft:
		for _, cell := range cal.cells {
			if m.Y == cell.y && m.X >= cell.x && m.X < cell.x+cell.width {
				cal.move(cell.day, cell.day.Day())
				if cal.RangeMode() && !cal.PickingRange() {
					cal.startRange()
				} else {
					cal.choose()
				}
				return true
			}
		}
	case MouseWheelUp, MouseWheelDown:
		n := 1
		if m.Button == MouseWheelUp {
			n = -1
		}
		if cal.view == CalendarLine || cal.view == CalendarWeek {
			cal.days(7 * n)
		} else {
			cal.months(n)
		}
		return true
	}
	return false
}

const (
	monthWidth  = 32 // Eight four-cell columns, each with one space on either side.
	monthHeight = 8  // Month, weekday names and up to six weeks, before the footer.
	weekHeight  = 3
	minGrid     = 21
)

// Size fits two months side by side or stacked, falling back to one
// month, a week or a single line on small terminals.
func (cal *Calendar) Size(width, height int) (int, int) {
	if cal.view == CalendarTwoMonths && height >= monthHeight {
		if width >= 2*minGrid+2 {
			return min(width, 2*monthWidth+2), min(height, monthHeight+1)
		}
		if width >= minGrid && height >= 2*monthHeight+1 {
			return min(width, monthWidth), 2*monthHeight + 1
		}
	}
	if cal.view != CalendarLine && width >= minGrid && height >= weekHeight {
		if cal.view != CalendarWeek && height >= monthHeight {
			return min(width, monthWidth), min(height, monthHeight+1)
		}
		return min(width, monthWidth), min(height, weekHeight+1)
	}
	return min(width, 59), 1
}

const calendarPulse = 500 * time.Millisecond

// Animating reports whether the selection or a heading is still pulsing.
func (cal *Calendar) Animating() bool {
	now := time.Now()
	for _, h := range cal.headers {
		if now.Sub(h.monthPulse) < calendarPulse || now.Sub(h.yearPulse) < calendarPulse {
			return true
		}
	}
	return now.Sub(cal.pulse) < calendarPulse
}

// Interval is the time between frames of a calendar pulse.
func (*Calendar) Interval() time.Duration { return time.Second / 30 }

func pulseStrength(elapsed time.Duration) float64 {
	if elapsed <= 0 || elapsed >= calendarPulse {
		return 0
	}
	k := math.Sin(math.Pi * float64(elapsed) / float64(calendarPulse))
	return k * k
}

func (h *calendarHeader) draw(c Canvas, date time.Time, short bool) {
	style, month := c.Theme().Title, date.Format("January")
	if short {
		style, month = c.Theme().Badge, date.Format("Jan")
	} else if c.Theme().CalendarTitle != "" {
		style = c.Theme().CalendarTitle
	}
	fg, _, reverse := colors(style)
	accent, _, _ := colors(c.Theme().Accent)
	now := time.Now()
	if fg.known && accent.known && !reverse && !h.date.IsZero() {
		if h.date.Month() != date.Month() {
			h.monthPulse = now
		}
		if h.date.Year() != date.Year() {
			h.yearPulse = now
		}
	}
	h.date = date
	ink := func(start time.Time) theme.Style {
		if k := pulseStrength(now.Sub(start)); k > 0 {
			return theme.Join(style, paint(mix(fg.c, accent.c, k), false))
		}
		return style
	}
	c.Text(1, 0, month, ink(h.monthPulse))
	c.Text(len(month)+2, 0, date.Format("2006"), ink(h.yearPulse))
}

// Track the day drawn so keyboard moves and edits in a linked field both
// pulse once. Opening the calendar or cycling its views stays still.
func (cal *Calendar) selection(c Canvas) theme.Style {
	style := c.Theme().BadgeBlurred
	if c.Focused(cal) {
		style = c.Theme().Badge
	}
	now := time.Now()
	if !cal.day.Equal(cal.lastDay) {
		if !cal.lastDay.IsZero() {
			cal.pulse = now
		}
		cal.lastDay = cal.day
	}
	fg, bg, reverse := colors(style)
	if !bg.known || !fg.known || reverse {
		cal.pulse = time.Time{}
		return style
	}
	// Keep the badge colors without its bold weight.
	style = theme.Join(style, "22")
	if k := pulseStrength(now.Sub(cal.pulse)); k > 0 {
		style = theme.Join(style, paint(mix(bg.c, fg.c, 0.3*k), true))
	}
	return style
}

// Draw draws the calendar and, when space permits, the selected date below it.
func (cal *Calendar) Draw(c Canvas) {
	cal.cells = cal.cells[:0]
	w, h := cal.Size(c.Width(), c.Height())
	x := (c.Width() - w) / 2
	// A layout change can shift a heading without changing the date.
	two := h > monthHeight+1 || h > 1 && w > monthWidth
	wasTwo := !cal.headers[1].date.IsZero()
	if two != wasTwo {
		cal.headers = [2]calendarHeader{}
	}
	if h == 1 {
		cal.line(c, x, w)
		return
	}
	bar := c.Sub(x, 0, w, h).WithStyle(c.Theme().Bar)
	bar.FillRow(0, 0, "")
	switch {
	case h > monthHeight+1:
		cal.grid(c, x, 0, w, cal.first, false, 0)
		bar.FillRow(0, monthHeight, "")
		cal.grid(c, x, monthHeight, w, cal.first.AddDate(0, 1, 0), false, 1)
	case w > monthWidth:
		half := (w - 2) / 2
		cal.grid(c, x, 0, half, cal.first, false, 0)
		cal.grid(c, x+w-half, 0, half, cal.first.AddDate(0, 1, 0), false, 1)
	default:
		cal.grid(c, x, 0, w, cal.day, h < monthHeight, 0)
	}
	if h == monthHeight || h == weekHeight {
		// When there is no footer, use spare space in the first heading.
		if cal.RangeMode() {
			heading := w
			if two {
				heading = (w - 2) / 2
			}
			available := heading - len(cal.headers[0].date.Format("January 2006")) - 4
			if counts := cal.countsText(available); textWidth(counts) <= available {
				bar.Text(heading-1-textWidth(counts), 0, counts, "")
			}
		}
		return
	}
	bar.FillRow(0, h-1, "")
	if cal.RangeMode() {
		cal.rangeFooter(bar, h-1, w)
		return
	}
	long, short := "Monday, 2 January 2006", "Mon, 2 Jan 2006"
	if cal.format == DateMDY {
		long, short = "Monday, January 2, 2006", "Mon, Jan 2, 2006"
	}
	date := cal.day.Format(long)
	if len(date) > w-2 {
		date = cal.day.Format(short)
	}
	bar.Text(1, h-1, date, "")
}

func (cal *Calendar) rangeFooter(bar Canvas, row, w int) {
	start, end := cal.bounds()
	layout := cal.format.layout()
	date := start.Format(layout) + " → " + end.Format(layout)
	counts := cal.countsText(w - textWidth(date) - 4)
	x := w - 1 - textWidth(counts)
	if textWidth(date)+3 > x {
		layout = "02 Jan"
		if cal.format == DateMDY {
			layout = "Jan 02"
		}
		date = start.Format(layout) + " → " + end.Format(layout)
	}
	if textWidth(date)+3 > x {
		// In the narrowest grids the two dates are in the fields above.
		bar.Text(1, row, cal.countsText(w-2), "")
		return
	}
	bar.Text(1, row, date, "")
	bar.Text(x, row, counts, "")
}

func (cal *Calendar) grid(c Canvas, x, y, w int, day time.Time, week bool, index int) {
	th := c.Theme()
	start := shiftMonth(day, 0, 1)
	rows := 6
	if week {
		start, rows = day, 1
	}
	start = start.AddDate(0, 0, -mondayIndex(start))
	header := c.Sub(x, y, w, 1).WithStyle(th.Bar)
	cal.headers[index].draw(header, day, false)
	left := x
	if w == monthWidth {
		left += 4
		for row := range rows {
			monday := start.AddDate(0, 0, 7*row)
			if row > 0 && monday.Month() != day.Month() {
				break
			}
			_, n := monday.ISOWeek()
			c.Text(x+1, y+2+row, fmt.Sprintf("%02d", n), th.Muted)
		}
	}
	// Each day supplies its own leading space. Spread spare cells between
	// columns on narrow screens so the outer padding stays fixed.
	span := max(18, x+w-left-4)
	column := func(i int) int { return left + i*span/6 }
	for i, label := range []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"} {
		style := th.Muted
		if i >= 5 {
			style = th.Accent
		}
		c.Text(column(i)+1, y+1, label, style)
	}
	for i := range rows * 7 {
		d := start.AddDate(0, 0, i)
		if !week && d.Month() != day.Month() {
			continue
		}
		col := i % 7
		right := x + w
		if col < 6 {
			right = column(col + 1)
		}
		cal.cell(c, column(col), y+2+i/7, right-column(col), d, false)
	}
}

func (cal *Calendar) line(c Canvas, x, w int) {
	if w < minGrid+10 {
		cal.headers[0] = calendarHeader{}
		c.Text(x, 0, truncate(cal.day.Format(cal.format.layout()+" Mon"), w), cal.selection(c))
		return
	}
	header := c.Sub(x, 0, 10, 1)
	header.Fill(c.Theme().Badge)
	cal.headers[0].draw(header, cal.day, true)
	if cal.RangeMode() {
		counts := cal.countsText(w - 10 - 7*4 - 2)
		if available := w - textWidth(counts) - 2; available >= minGrid+10 {
			c.Text(x+available+1, 0, counts, c.Theme().Text)
			w = available
		}
	}
	step := min(7, (w-10)/7)
	start := cal.day.AddDate(0, 0, -mondayIndex(cal.day))
	for i := range 7 {
		cal.cell(c, x+10+i*step, 0, step, start.AddDate(0, 0, i), step >= 7)
	}
}

func (cal *Calendar) cell(c Canvas, x, y, w int, day time.Time, withName bool) {
	if !validYear(day) {
		return
	}
	cal.cells = append(cal.cells, calendarCell{x, y, w, day})
	th := c.Theme()
	label := fmt.Sprintf("%2d", day.Day())
	if withName {
		label = day.Format("Mon")[:2] + " " + label
	}
	style := th.Text
	if mondayIndex(day) >= 5 || cal.holidays[day] {
		style = th.Accent
	}
	if day.Equal(civilDay(cal.today)) {
		style = th.Success
	}
	if day.Equal(cal.day) {
		style = cal.selection(c)
		c.Sub(x, y, w, 1).Fill(style)
	} else if cal.RangeMode() {
		start, end := cal.bounds()
		if !day.Before(start) && !day.After(end) {
			fill := th.CursorMarked
			if fill == "" {
				fill = theme.Reverse
			}
			style = theme.Join(fill, style)
			if cal.PickingRange() && day.Equal(cal.anchor) {
				style = th.Badge
			} else if day.Equal(start) || day.Equal(end) {
				style = theme.Join(style, th.Marked)
			}
			c.Sub(x, y, w, 1).Fill(style)
		}
	}
	c.Text(x+1, y, label, style)
}
