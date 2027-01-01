package pick

import (
	"os"
	"strings"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// Modes, date formats and calendar views for [DateTimeOptions].
const (
	DateAndTime = tui.DateTime
	DateOnly    = tui.DateOnly
	TimeOnly    = tui.TimeOnly

	DateISO = tui.DateISO
	DateDMY = tui.DateDMY
	DateMDY = tui.DateMDY

	CalendarMonth     = tui.CalendarMonth
	CalendarTwoMonths = tui.CalendarTwoMonths
	CalendarWeek      = tui.CalendarWeek
	CalendarLine      = tui.CalendarLine
)

// DateTimeOptions configures an inline date or time prompt.
type DateTimeOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle *theme.Scheme
	// Prompt appears on its own line above the field. A single %s in
	// Prompt is replaced with Subject.
	Prompt, Subject string
	// Mode defaults to DateAndTime. DateOnly returns local midnight and
	// TimeOnly returns a clock on January 1 of year zero in UTC.
	Mode tui.DateTimeMode
	// Reference supplies the location and meaning of "today" and "now".
	// Zero uses the local time to the minute. Value defaults to Reference.
	Reference, Value time.Time
	// Format defaults to DateISO. DateMDY reads slash dates month-first.
	Format tui.DateFormat
	// Calendar is the initial dropdown view, one month by default.
	// The field follows the view's width, even with the dropdown closed.
	Calendar tui.CalendarView
	// Holidays marks bank holidays like weekends in the dropdown.
	Holidays []time.Time
	// ReadOnly starts locked. Enter, e, i or a calendar shortcut starts editing.
	ReadOnly bool
	// TypeToEdit also lets date and time text start a replacement when locked.
	TypeToEdit bool
	// ShowExamples adds built-in examples below the field, off by default.
	ShowExamples bool
	// Hint appears below the input, before any built-in examples.
	Hint string
	// AllowExampleToggle lets F7 show and hide examples.
	AllowExampleToggle bool
	// Scheme sets the editor's color scheme for the terminal background.
	Scheme theme.Scheme
	// Validate keeps the prompt open and shows the error until corrected.
	Validate func(time.Time) error
}

// DateTime edits a date, a time or both in place and erases the prompt
// before returning. Type to replace, use the arrows to adjust parts or
// press F2 to open a calendar. Tab completes typed text without submitting.
// Enter in the calendar picks a day. Enter
// in the field submits. Esc closes the calendar or returns [ErrBack].
// Ctrl-C and Ctrl-D return [ErrInterrupted].
func DateTime(in, out *os.File, opts DateTimeOptions) (time.Time, error) {
	s, err := openTerminal(in, out, true)
	if err != nil {
		return time.Time{}, err
	}
	defer s.close()
	p := newDatePrompt(opts, painter{color: s.color, theme: s.theme})
	if err := s.drive(p, 0, opts.ThemeCycle); err != nil {
		return time.Time{}, err
	}
	return p.field.Value(), nil
}

// DateTimeRangeOptions configures an inline range prompt. Reference, Mode,
// Format, Calendar and Scheme work as in [DateTimeOptions]. Start defaults
// to Reference and End defaults to Start.
type DateTimeRangeOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle            *theme.Scheme
	Prompt, Subject       string
	Reference, Start, End time.Time
	Mode                  tui.DateTimeMode
	Format                tui.DateFormat
	Calendar              tui.CalendarView
	// Holidays marks bank holidays and excludes them from the workday count.
	Holidays []time.Time
	// ShowDayCounts displays days and workdays below date and datetime ranges.
	ShowDayCounts bool
	// ShowExamples adds built-in range examples, off by default.
	ShowExamples bool
	// Hint appears below the input, before any built-in examples.
	Hint string
	// AllowExampleToggle lets F7 show and hide examples.
	AllowExampleToggle bool
	// ReadOnly protects both endpoints until enter, e, i or a calendar shortcut.
	ReadOnly bool
	// TypeToEdit also lets date and time text start a replacement when locked.
	TypeToEdit bool
	// AllowDayCountToggle lets F6 toggle the count line during a date or datetime prompt.
	AllowDayCountToggle bool
	Scheme              theme.Scheme
	Validate            func(start, end time.Time) error
}

// DateTimeRange asks for two endpoints. Type a pair like "9am..5pm" or "9am-5pm"
// or press Enter to move from start to end. In the shared calendar Space
// sets one endpoint, locks the other, then starts over. Enter applies
// the highlighted range after either endpoint is set.
func DateTimeRange(in, out *os.File, opts DateTimeRangeOptions) (time.Time, time.Time, error) {
	s, err := openTerminal(in, out, true)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	defer s.close()
	p := newDateRangePrompt(opts, painter{color: s.color, theme: s.theme})
	if err := s.drive(p, 0, opts.ThemeCycle); err != nil {
		return time.Time{}, time.Time{}, err
	}
	start, end := p.field.Value()
	return start, end, nil
}

type dateEditor interface {
	tui.Widget
	tui.Sizer
	CalendarSize(width, height int) (int, int)
	Editing() bool
	ReadOnly() bool
	Err() error
}

type datePrompt[T dateEditor] struct {
	app             *tui.App
	screen          *tui.Headless
	field           T
	prompt, subject string
	paint           painter
	height          int
	submitted       bool
	mode            tui.DateTimeMode
	rangeMode       bool
	countToggle     bool
	exampleToggle   bool
	readOnly        bool
	typeToEdit      bool
}

func newDatePrompt(opts DateTimeOptions, paint painter) *datePrompt[*tui.DateTimeInput] {
	field := tui.NewDateTimeInput(opts.Mode, opts.Reference).SetDateFormat(opts.Format).SetCalendar(opts.Calendar).SetHolidays(opts.Holidays...)
	if !opts.Value.IsZero() {
		field.SetValue(opts.Value)
	}
	field.Validate = opts.Validate
	field.SetReadOnly(opts.ReadOnly).SetTypeToEdit(opts.TypeToEdit)
	p := &datePrompt[*tui.DateTimeInput]{field: field, mode: opts.Mode, readOnly: opts.ReadOnly, typeToEdit: opts.TypeToEdit}
	field.OnSubmit = func(time.Time) { p.submitted = true }
	p.init(opts.Prompt, opts.Subject, paint, opts.Scheme)
	field.SetHint(opts.Hint).SetShowExamples(opts.ShowExamples)
	if opts.AllowExampleToggle {
		toggle := p.bindExamples(opts.ShowExamples, func(show bool) { field.SetShowExamples(show) })
		field.OnCalendarOpen = func(cal *tui.Calendar) { cal.Keymap().Add(toggle) }
	}
	return p
}

func newDateRangePrompt(opts DateTimeRangeOptions, paint painter) *datePrompt[*tui.DateTimeRangeInput] {
	// Resolve defaults from the civil date itself. A missing local
	// midnight makes a DateOnly field's parsed value the zero time.
	if opts.Reference.IsZero() {
		opts.Reference = time.Now().Truncate(time.Minute)
	}
	field := tui.NewDateTimeRangeInput(opts.Mode, opts.Reference).SetDateFormat(opts.Format).SetCalendar(opts.Calendar).SetHolidays(opts.Holidays...)
	field.SetShowDayCounts(opts.ShowDayCounts)
	if opts.Start.IsZero() {
		opts.Start = opts.Reference
	}
	if opts.End.IsZero() {
		opts.End = opts.Start
	}
	field.SetValue(opts.Start, opts.End)
	field.Validate = opts.Validate
	field.SetReadOnly(opts.ReadOnly).SetTypeToEdit(opts.TypeToEdit)
	p := &datePrompt[*tui.DateTimeRangeInput]{field: field, mode: opts.Mode, rangeMode: true, readOnly: opts.ReadOnly, typeToEdit: opts.TypeToEdit}
	field.OnSubmit = func(time.Time, time.Time) { p.submitted = true }
	p.init(opts.Prompt, opts.Subject, paint, opts.Scheme)
	var toggles []*tui.Binding
	field.SetHint(opts.Hint).SetShowExamples(opts.ShowExamples)
	if opts.AllowExampleToggle {
		toggles = append(toggles, p.bindExamples(opts.ShowExamples, func(show bool) { field.SetShowExamples(show) }))
	}
	if opts.AllowDayCountToggle && opts.Mode != TimeOnly {
		p.countToggle = true
		show := opts.ShowDayCounts
		toggle := p.app.Keymap().Bind("toggle day counts", func() {
			show = !show
			field.SetShowDayCounts(show)
		}, "f6")
		toggles = append(toggles, toggle)
	}
	field.OnCalendarOpen = func(cal *tui.Calendar) { cal.Keymap().Add(toggles...) }
	return p
}

func (p *datePrompt[T]) bindExamples(show bool, set func(bool)) *tui.Binding {
	p.exampleToggle = true
	return p.app.Keymap().Bind("toggle examples", func() {
		show = !show
		set(show)
	}, "f7")
}

func (p *datePrompt[T]) init(prompt, subject string, paint painter, scheme theme.Scheme) {
	p.prompt, p.subject = plainLine(prompt), plainLine(subject)
	p.paint = paint
	p.app = tui.New(tui.VBox(tui.Fit(p.field)), tui.WithTheme(paint.fieldTheme(scheme)))
	p.screen = tui.NewHeadless(p.app, 80, 1)
}

func (p painter) fieldTheme(scheme theme.Scheme) tui.Theme {
	if !p.color || p.theme == theme.Plain {
		return tui.PlainTheme
	}
	return tui.ThemeOf(scheme)
}

func (p *datePrompt[T]) resize(_, height int) { p.height = max(1, height) }

func (p *datePrompt[T]) interval() time.Duration {
	if cal, ok := p.app.Focused().(*tui.Calendar); ok && cal.Animating() {
		return cal.Interval()
	}
	return 0
}

func (p *datePrompt[T]) canPaste() bool {
	_, ok := p.app.Focused().(tui.Paster)
	return ok
}

func (p *datePrompt[T]) apply(k key) action {
	switch k.kind {
	case keyInterrupt:
		return actionInterrupt
	case keyBack:
		if p.app.Layers() == 0 {
			if p.readOnly && !p.field.ReadOnly() {
				p.app.HandleKey(tui.Key{Code: tui.KeyEscape})
				return actionNone
			}
			return actionBack
		}
		p.app.Pop()
	case keyRune:
		p.app.HandleKey(tui.Key{Code: tui.KeyRune, Rune: k.rune})
	default:
		// Keep modifiers such as Shift+PgUp and Alt+Down. The session
		// splits one key at a time so typeahead stays with the next prompt.
		p.screen.Feed(k.sequence)
	}
	if p.submitted {
		return actionSelect
	}
	return actionNone
}

func (p *datePrompt[T]) render(n int) []string {
	available := p.height
	var lines []string
	parts := promptParts(p.prompt, p.subject, p.paint.theme)
	if available > 1 && partsText(parts) != "" {
		lines = append(lines, drawParts(parts, n, p.paint))
		available--
	}
	// Reserve the input row first. The calendar can shrink to a single
	// line, and the hint takes a spare row only when one remains.
	w, rows := p.field.CalendarSize(max(n, 1), available-1)
	_, height := p.field.Size(w, available)
	hint := fitHint("F2 calendar  ·  ↑↓ adjust  ·  enter accept  ·  esc cancel", "F2 calendar · enter · esc", w)
	if p.mode == TimeOnly {
		hint = fitHint("↑↓ adjust  ·  enter accept  ·  esc cancel", "↑↓ adjust · enter · esc", w)
	}
	if p.rangeMode {
		hint = fitHint("tab switch  ·  enter next/accept  ·  esc cancel", "tab switch · enter · esc", w)
		if p.countToggle {
			hint = fitHint("F2 calendar · F6 counts · tab switch · enter accept · esc cancel", "F2 calendar · F6 counts · enter", w)
		} else if p.mode != TimeOnly {
			hint = fitHint("F2 calendar  ·  tab switch  ·  enter next/accept  ·  esc cancel", "F2 calendar · tab switch · enter", w)
		}
	}
	if p.exampleToggle {
		switch {
		case p.mode == TimeOnly:
			hint = fitHint("↑↓ adjust · F7 examples · enter accept · esc cancel", "F7 examples · enter · esc", w)
		case p.countToggle:
			hint = fitHint("F2 calendar · F6 counts · F7 examples · tab switch · enter · esc", "F2 cal · F6 counts · F7 examples", w)
		default:
			hint = fitHint("F2 calendar · F7 examples · enter accept · esc cancel", "F2 calendar · F7 examples", w)
		}
	}
	style := p.paint.theme.Muted
	legend := true
	if cal, ok := p.app.Focused().(*tui.Calendar); ok {
		height = min(available, rows+height)
		hint = fitHint("enter choose  ·  F3 view  ·  esc close", "enter choose · F3 view · esc", w)
		if cal.PickingRange() {
			hint = fitHint("arrows extend  ·  space lock  ·  enter apply  ·  esc cancel", "space lock · enter apply", w)
		} else if cal.RangeLocked() {
			hint = fitHint("locked  ·  space restart  ·  enter apply  ·  esc cancel", "space restart · enter apply", w)
		} else if cal.RangeMode() {
			hint = fitHint("arrows browse  ·  space start  ·  esc close", "space start · esc close", w)
		}
	} else if p.app.Layers() > 0 {
		height = min(available, 16)
		hint = ""
	} else if p.field.ReadOnly() {
		edit := "enter/e/i edit"
		if p.typeToEdit {
			edit = "type or enter/e/i"
		}
		hint = edit + " · esc cancel"
		if p.mode != TimeOnly {
			hint = fitHint(edit+" · F2 calendar · esc cancel", edit+" · F2 calendar", w)
			if p.countToggle {
				hint = fitHint(edit+" · F2 calendar · F6 counts · esc cancel", edit+" · F2 cal · F6", w)
			}
		}
	} else if err := p.field.Err(); err != nil {
		legend = false
		hint, style = plainLine(err.Error()), p.paint.theme.Error
	} else if p.field.Editing() {
		hint = fitHint("tab complete  ·  enter accept  ·  esc cancel", "tab complete · enter · esc", w)
	} else if p.readOnly {
		hint = fitHint("↑↓ adjust · enter save · esc undo", "enter save · esc undo", w)
		if p.rangeMode {
			hint = fitHint("tab switch · enter save · esc undo", "tab switch · enter · esc undo", w)
		}
	}
	p.screen.Resize(w, height)
	lines = append(lines, p.screen.ANSILines(p.paint.color)...)
	for len(lines) > 1 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) < p.height && hint != "" {
		if legend && len(lines)+1 < p.height {
			lines = append(lines, "")
		}
		lines = append(lines, p.paint.paint(style, cut(hint, w)))
	}
	return lines
}
