package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/ics"
	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

type dateDemoOptions struct {
	showExamples, hideCounts, readOnly bool
	hint                               string
}

func newDateTimeCommand() *cobra.Command {
	var options dateDemoOptions
	var inline, hideExamples bool
	var dateFormat, schemeName, rangeMode, holidayFile, examples, hint string
	cmd := &cobra.Command{
		Use:   "datetime",
		Short: "Edit dates, times and ranges with calendar dropdowns (needs a terminal)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			options.hint = hint
			options.showExamples = !hideExamples && examples == "true"
			// Keep the original --examples=TEXT shorthand for a custom hint.
			if hint == "" && examples != "true" && examples != "false" {
				options.hint = examples
			}
			scheme, ok := theme.ParseScheme(schemeName)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", schemeName, theme.Schemes)
			}
			format := tui.DateFormat(strings.ToUpper(dateFormat))
			switch format {
			case tui.DateISO, tui.DateDMY, tui.DateMDY:
			default:
				return fmt.Errorf("invalid --date-format %q, use %s, %s or %s", dateFormat, tui.DateISO, tui.DateDMY, tui.DateMDY)
			}
			holidays, err := readHolidays(holidayFile)
			if err != nil {
				return fmt.Errorf("--holidays %q: %w", holidayFile, err)
			}
			if rangeMode != "" {
				opts := pick.DateTimeRangeOptions{
					Format: format, Calendar: pick.CalendarTwoMonths, Scheme: scheme,
					Holidays: holidays, ShowDayCounts: !options.hideCounts, AllowDayCountToggle: true,
					ReadOnly: options.readOnly, TypeToEdit: true,
					ShowExamples: options.showExamples, Hint: options.hint, AllowExampleToggle: true,
				}
				var layout string
				switch rangeMode {
				case "date":
					opts.Prompt, opts.Mode, layout = "Date range", pick.DateOnly, time.DateOnly
				case "time":
					opts.Prompt, opts.Mode, layout = "Time range", pick.TimeOnly, time.TimeOnly
				case "datetime":
					opts.Prompt, opts.Mode, layout = "Date and time range", pick.DateAndTime, time.RFC3339
				default:
					return fmt.Errorf("invalid --range %q, use date, time or datetime", rangeMode)
				}
				start, end, err := pick.DateTimeRange(os.Stdin, os.Stderr, opts)
				if err != nil {
					return datePromptError(err)
				}
				fmt.Printf("%s..%s\n", start.Format(layout), end.Format(layout))
				return nil
			}
			if inline {
				t, err := pick.DateTime(os.Stdin, os.Stderr, pick.DateTimeOptions{
					Prompt: "When?", Format: format, Calendar: pick.CalendarTwoMonths, Scheme: scheme,
					Holidays: holidays, ReadOnly: options.readOnly, TypeToEdit: true,
					ShowExamples: options.showExamples, Hint: options.hint, AllowExampleToggle: true,
				})
				if err != nil {
					return datePromptError(err)
				}
				fmt.Println(t.Format(time.RFC3339))
				return nil
			}
			app := newDateTimeApp(time.Now().Truncate(time.Minute), options, format, scheme, holidays...)
			err = app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				fmt.Fprintln(os.Stderr, "demo: datetime needs a terminal")
				return nil
			}
			return err
		},
	}
	cmd.Flags().StringVar(&hint, "hint", "", "text below the input, before any examples")
	cmd.Flags().StringVar(&examples, "examples", "", "show built-in examples after the hint")
	cmd.Flags().Lookup("examples").NoOptDefVal = "true"
	cmd.Flags().BoolVar(&hideExamples, "no-examples", false, "hide sample inputs below the fields")
	cmd.Flags().BoolVar(&options.hideCounts, "no-counts", false, "hide day and workday counts below range fields")
	cmd.Flags().BoolVar(&options.readOnly, "read-only", false, "start with arrow navigation, type or press Enter to edit")
	cmd.Flags().BoolVar(&inline, "inline", false, "prompt in place and print the chosen timestamp")
	cmd.Flags().StringVar(&rangeMode, "range", "", "prompt inline for a range (date, time or datetime)")
	cmd.Flags().StringVar(&holidayFile, "holidays", "", "bank holiday file (.ics all-day events or one YYYY-MM-DD per line)")
	cmd.Flags().StringVar(&schemeName, "theme", string(theme.SchemeNexus), "initial theme (default, muted, deep, pastel or nexus)")
	cmd.Flags().StringVar(&dateFormat, "date-format", string(tui.DateISO), "numeric date format (YYYY-MM-DD, DD.MM.YYYY or MM/DD/YYYY)")
	return cmd
}

func readHolidays(path string) ([]time.Time, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path) // #nosec G304 -- the user chooses the local calendar file.
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if strings.EqualFold(filepath.Ext(path), ".ics") {
		return ics.ReadHolidays(f)
	}
	var dates []time.Time
	scanner := bufio.NewScanner(f)
	for line := 1; scanner.Scan(); line++ {
		s, _, _ := strings.Cut(scanner.Text(), "#")
		if s = strings.TrimSpace(s); s == "" {
			continue
		}
		day, err := time.Parse(time.DateOnly, s)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", line, err)
		}
		dates = append(dates, day)
	}
	return dates, scanner.Err()
}

func datePromptError(err error) error {
	if errors.Is(err, pick.ErrNotATerminal) {
		fmt.Fprintln(os.Stderr, "demo: datetime needs a terminal")
		return nil
	}
	return ignoreAbort(err)
}

type dateField interface {
	tui.Widget
	Err() error
}

type dateForm struct{ *tui.Box }

func (f *dateForm) Draw(c tui.Canvas) {
	// Give wrapped hints the space between fields on short screens.
	if _, rows := f.Gap(1).Size(c.Width(), c.Height()+1); rows > c.Height() {
		f.Gap(0)
	}
	f.Box.Draw(c)
}

func newDateTimeApp(now time.Time, options dateDemoOptions, format tui.DateFormat, scheme theme.Scheme, holidays ...time.Time) *tui.App {
	when := tui.NewDateTimeInput(tui.DateTime, now).SetCalendar(tui.CalendarTwoMonths).SetHolidays(holidays...)
	date := tui.NewDateTimeInput(tui.DateOnly, now).SetHolidays(holidays...)
	clock := tui.NewDateTimeInput(tui.TimeOnly, now)
	dates := tui.NewDateTimeRangeInput(tui.DateOnly, now).SetHolidays(holidays...)
	times := tui.NewDateTimeRangeInput(tui.TimeOnly, now)
	both := tui.NewDateTimeRangeInput(tui.DateTime, now).SetHolidays(holidays...)
	dates.SetValue(now, now.AddDate(0, 0, 6))
	morning := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
	times.SetValue(morning, morning.Add(8*time.Hour))
	both.SetValue(now, now.Add(time.Hour))
	ranges := []*tui.DateTimeRangeInput{dates, times, both}
	singles := []*tui.DateTimeInput{when, date, clock}
	setExamples := func(show bool) {
		options.showExamples = show
		for _, field := range singles {
			field.SetHint(options.hint).SetShowExamples(show)
		}
		for _, span := range ranges {
			span.SetHint(options.hint).SetShowExamples(show)
		}
	}
	setExamples(options.showExamples)
	setCounts := func(show bool) {
		options.hideCounts = !show
		dates.SetShowDayCounts(show)
		both.SetShowDayCounts(show)
	}
	setCounts(!options.hideCounts)
	setReadOnly := func(on bool) {
		options.readOnly = on
		for _, field := range singles {
			field.SetReadOnly(on).SetTypeToEdit(true)
		}
		for _, span := range ranges {
			span.SetReadOnly(on).SetTypeToEdit(true)
		}
	}
	setReadOnly(options.readOnly)
	var app *tui.App
	row := func(label string, field dateField) tui.Item {
		message := tui.NewDynamic(func() []tui.Line {
			if err := field.Err(); err != nil {
				return []tui.Line{tui.Text(err.Error(), app.Theme().Error)}
			}
			return nil
		})
		return tui.Fit(tui.HBox(tui.Fixed(6, tui.NewLabel(label, theme.Bold)),
			tui.Grow(tui.VBox(tui.Fit(field), tui.Fit(message)))))
	}
	var statusDate string
	setFormat := func(f tui.DateFormat) {
		format = f
		when.SetDateFormat(f)
		date.SetDateFormat(f)
		for _, span := range ranges {
			span.SetDateFormat(f)
		}
		statusDate = "Monday, 2 January 2006  ·  15:04:05 MST"
		if f == tui.DateMDY {
			statusDate = "Monday, January 2, 2006  ·  15:04:05 MST"
		}
	}
	setFormat(format)
	form := &dateForm{tui.VBox(
		row("When", when), row("Date", date), row("Time", clock),
		tui.Fit(tui.NewLabel("Ranges", theme.Bold)),
		row("Dates", dates), row("Times", times), row("Both", both),
	)}

	// The three editors show the same instant. SetValue is silent, so
	// each edit can update its neighbors without a feedback loop.
	var clockErr error
	when.OnChange = func(t time.Time) {
		clockErr = nil
		date.SetValue(t)
		clock.SetValue(t)
	}
	// Resolve the clock on the chosen date, catching daylight saving gaps.
	update := func(time.Time) {
		if date.Err() != nil || clock.Err() != nil {
			return
		}
		s := date.Value().Format(time.DateOnly) + " " + clock.Value().Format(time.TimeOnly)
		t, err := tui.ParseDateTime(s, tui.DateTime, now)
		clockErr = err
		if err == nil {
			when.SetValue(t)
		}
	}
	date.OnChange, clock.OnChange = update, update
	title := tui.NewTitleBar(func() tui.Line {
		if w, _ := app.Size(); w < 104 || options.readOnly {
			return tui.Text("Date & time", theme.Bold)
		}
		return tui.Text("Date & time · Type or use arrows", theme.Bold)
	}, func() tui.Line {
		if w, _ := app.Size(); w < 80 {
			return tui.Text("F4 theme  F5 format  F6 counts  F7 examples", "")
		}
		return tui.Text(fmt.Sprintf("F4 theme %s · F5 format %s · F6 counts · F7 examples", scheme, format), "")
	})

	status := tui.NewStatusBar(func() tui.Line {
		for _, span := range ranges {
			if slices.Contains(span.Children(), tui.Widget(app.Focused())) {
				if err := span.Err(); err != nil {
					return tui.Text("Check the range", app.Theme().Error)
				}
				start, end := span.Value()
				layout := "Mon 2 Jan 15:04"
				switch span {
				case dates:
					layout = "Mon 2 Jan 2006"
				case times:
					layout = "15:04"
				}
				return tui.Text(start.Format(layout)+" → "+end.Format(layout), theme.Bold)
			}
		}
		if when.Err() != nil || date.Err() != nil || clock.Err() != nil {
			return tui.Text("Check the highlighted field", app.Theme().Error)
		}
		if clockErr != nil {
			return tui.Text(clockErr.Error(), app.Theme().Error)
		}
		return tui.Text(when.Value().Format(statusDate), theme.Bold)
	}, func() tui.Line {
		if cal, ok := app.Focused().(*tui.Calendar); ok && cal.RangeMode() {
			if cal.PickingRange() {
				return tui.Text("arrows extend  ·  space lock  ·  enter apply  ·  esc cancel", "")
			}
			if cal.RangeLocked() {
				return tui.Text("locked  ·  space restart  ·  enter apply  ·  esc cancel", "")
			}
			return tui.Text("arrows browse  ·  space start  ·  esc close", "")
		}
		if app.Layers() > 0 {
			return tui.Text("F3 view  ·  enter choose  ·  esc cancel", "")
		}
		if field, ok := app.Focused().(*tui.DateTimeInput); ok {
			switch {
			case field.ReadOnly():
				return tui.Text("arrows focus · type or enter/e/i edit · F8 unlock", "")
			case options.readOnly:
				return tui.Text("editing  ·  enter save  ·  esc undo", "")
			case field.Editing():
				return tui.Text("tab complete  ·  ctrl-c quit", "")
			}
		}
		return tui.Text("tab focus  ·  F8 lock  ·  ctrl-c quit", "")
	})
	root := tui.VBox(
		tui.Fit(title), tui.Grow(tui.Pad(form, 1, 2, 0, 1)),
		tui.Fit(tui.NewLegend()), tui.Fit(status),
	)
	app = tui.New(root, tui.WithScheme(scheme), tui.WithMouse(), tui.WithAlternateScreen())
	cycleTheme := app.Keymap().Bind("theme", func() {
		if app.Theme() != tui.PlainTheme {
			scheme = theme.Schemes[(slices.Index(theme.Schemes, scheme)+1)%len(theme.Schemes)]
			tui.WithScheme(scheme)(app)
		}
	}, "f4").InGroup("Demo")
	cycleFormat := app.Keymap().Bind("date format", func() {
		formats := []tui.DateFormat{tui.DateISO, tui.DateDMY, tui.DateMDY}
		setFormat(formats[(slices.Index(formats, format)+1)%len(formats)])
		if popup, ok := app.Focused().(*tui.Calendar); ok {
			popup.SetDateFormat(format)
		}
	}, "f5").InGroup("Demo")
	toggleCounts := app.Keymap().Bind("toggle day counts", func() {
		setCounts(options.hideCounts)
	}, "f6").InGroup("Demo")
	toggleExamples := app.Keymap().Bind("toggle examples", func() {
		setExamples(!options.showExamples)
	}, "f7").InGroup("Demo")
	app.Keymap().Bind("toggle read-only", func() {
		setReadOnly(!options.readOnly)
	}, "f8").InGroup("Demo")
	// Dropdown layers have their own keymaps.
	when.OnCalendarOpen = func(popup *tui.Calendar) {
		popup.Keymap().Add(cycleTheme, cycleFormat, toggleCounts, toggleExamples)
	}
	date.OnCalendarOpen = when.OnCalendarOpen
	for _, span := range ranges {
		span.OnCalendarOpen = when.OnCalendarOpen
		span.OnSubmit = func(time.Time, time.Time) {
			if !options.readOnly {
				app.FocusNext(1)
			}
		}
	}
	app.Keymap().Bind("quit", app.Quit, "esc")
	return app
}
