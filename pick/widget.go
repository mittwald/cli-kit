package pick

import (
	"os"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// widgetPrompt embeds one TUI control in the same inline session as the
// other pick prompts. The session keeps typeahead after the accepting key.
type widgetPrompt struct {
	field           tui.Widget
	app             *tui.App
	screen          *tui.Headless
	paint           painter
	prompt, subject string
	legend, short   string
	scheme          theme.Scheme
	height, rows    int
	submitted       bool
}

func newWidgetPrompt(field tui.Widget, prompt, subject string, scheme theme.Scheme) *widgetPrompt {
	return &widgetPrompt{
		field: field, app: tui.New(field, tui.WithoutHelp()),
		prompt: plainLine(prompt), subject: plainLine(subject), scheme: scheme,
		height: 1, short: "enter · esc",
	}
}

func (p *widgetPrompt) init(paint painter) {
	p.paint = paint
	tui.WithTheme(paint.fieldTheme(p.scheme))(p.app)
	p.screen = tui.NewHeadless(p.app, 80, 1)
}

func (p *widgetPrompt) run(in, out *os.File, cycle *theme.Scheme) error {
	s, err := openTerminal(in, out, true)
	if err != nil {
		return err
	}
	defer s.close()
	p.init(painter{color: s.color, theme: s.theme})
	return s.drive(p, 0, cycle)
}

func (p *widgetPrompt) resize(_, height int) { p.height = max(1, height) }

func (p *widgetPrompt) interval() time.Duration {
	if a, ok := p.field.(tui.Paced); ok && a.Animating() {
		return a.Interval()
	}
	return 0
}

func (p *widgetPrompt) canPaste() bool {
	_, ok := p.app.Focused().(tui.Paster)
	return ok
}

func (p *widgetPrompt) apply(k key) action {
	switch k.kind {
	case keyInterrupt:
		return actionInterrupt
	case keyBack:
		if p.app.HandleKey(tui.Key{Code: tui.KeyEscape}) {
			return actionNone
		}
		return actionBack
	case keyRune:
		p.app.HandleKey(tui.Key{Code: tui.KeyRune, Rune: k.rune})
	default:
		p.screen.Feed(k.sequence)
	}
	if p.submitted {
		return actionSelect
	}
	return actionNone
}

func (p *widgetPrompt) render(cols int) []string {
	cols = max(cols, 1)
	var lines []string
	if p.height > 1 && p.prompt != "" {
		lines = append(lines, drawParts(promptParts(p.prompt, p.subject, p.paint.theme), cols, p.paint))
	}
	room := p.height - len(lines)
	if _, ok := p.field.(*tui.Timeline); ok && room > 5 {
		room -= 2 // Leave space for the keys on scrolling days.
	}
	w, h := cols, min(room, max(1, p.rows))
	if s, ok := p.field.(tui.Sizer); ok {
		w, h = s.Size(cols, room)
	}
	p.screen.Resize(max(1, w), max(1, h))
	lines = append(lines, p.screen.ANSILines(p.paint.color)...)
	if len(lines)+1 < p.height {
		lines = append(lines, "")
	}
	if len(lines) < p.height {
		lines = append(lines, p.paint.paint(p.paint.theme.Muted, fitHint(p.legend, p.short, cols)))
	}
	return lines
}

// TextAreaOptions configures a multiline prompt. Rows defaults to six
// and Limit caps the length in characters, with zero meaning unlimited.
type TextAreaOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle         *theme.Scheme
	Prompt, Subject    string
	Value, Placeholder string
	Rows, Limit        int
	Scheme             theme.Scheme
}

// TextArea edits multiple lines. Enter inserts a newline, Ctrl-S or F2
// accepts the full text and Esc cancels.
func TextArea(in, out *os.File, opts TextAreaOptions) (string, error) {
	p, field := newTextAreaPrompt(opts)
	if err := p.run(in, out, opts.ThemeCycle); err != nil {
		return "", err
	}
	return field.Value(), nil
}

func newTextAreaPrompt(opts TextAreaOptions) (*widgetPrompt, *tui.TextArea) {
	field := tui.NewTextArea().SetPlaceholder(opts.Placeholder).SetLimit(opts.Limit)
	field.SetValue(opts.Value)
	p := newWidgetPrompt(field, opts.Prompt, opts.Subject, opts.Scheme)
	p.rows = opts.Rows
	if p.rows <= 0 {
		p.rows = 6
	}
	p.legend, p.short = "enter new line · ctrl-s/F2 save · esc cancel", "F2 save · esc"
	field.Keymap().Bind("save", func() { p.submitted = true }, "ctrl+s", "f2")
	return p, field
}

// CalendarOptions configures an inline calendar. Reference supplies today
// and the location. Value defaults to today. End defaults to Value and
// applies only to CalendarRange.
type CalendarOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle            *theme.Scheme
	Prompt, Subject       string
	Reference, Value, End time.Time
	View                  tui.CalendarView
	Format                tui.DateFormat
	Holidays              []time.Time
	Scheme                theme.Scheme
}

// Calendar picks a day directly in a calendar. The result uses the
// midnight convention of [tui.Calendar.Value].
func Calendar(in, out *os.File, opts CalendarOptions) (time.Time, error) {
	p, cal := newCalendarPrompt(opts, false)
	if err := p.run(in, out, opts.ThemeCycle); err != nil {
		return time.Time{}, err
	}
	return cal.Value(), nil
}

// CalendarRange picks an inclusive range in chronological order.
// Space anchors the first day and Enter accepts the range.
func CalendarRange(in, out *os.File, opts CalendarOptions) (time.Time, time.Time, error) {
	p, cal := newCalendarPrompt(opts, true)
	if err := p.run(in, out, opts.ThemeCycle); err != nil {
		return time.Time{}, time.Time{}, err
	}
	start, end := cal.Range()
	return start, end, nil
}

func newCalendarPrompt(opts CalendarOptions, span bool) (*widgetPrompt, *tui.Calendar) {
	if opts.Reference.IsZero() {
		opts.Reference = time.Now()
	}
	if opts.Value.IsZero() {
		opts.Value = opts.Reference
	}
	cal := tui.NewCalendar(opts.View, opts.Reference).SetDateFormat(opts.Format).SetHolidays(opts.Holidays...)
	p := newWidgetPrompt(cal, opts.Prompt, opts.Subject, opts.Scheme)
	if span {
		if opts.End.IsZero() {
			opts.End = opts.Value
		}
		cal.SetRange(opts.Value, opts.End)
		// While browsing, the calendar leaves Enter unbound. Accept the
		// existing range even if the cursor has moved off it.
		p.app.Keymap().Bind("accept", func() { p.submitted = true }, "enter")
		p.legend, p.short = "space anchor · F3 view · enter accept · esc cancel", "space anchor · enter · esc"
	} else {
		cal.SetValue(opts.Value)
		p.legend = "arrows move · F3 view · enter choose · esc cancel"
	}
	cal.OnSelect = func(time.Time) { p.submitted = true }
	return p, cal
}
