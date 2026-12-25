package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newInputsCommand() *cobra.Command {
	var inline bool
	var name string
	cmd := &cobra.Command{
		Use:   "inputs",
		Short: "Explore every input in tabs or walk through all inline prompts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scheme, ok := theme.ParseScheme(name)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", name, theme.Schemes)
			}
			if inline {
				return runResultDemo(cmd, &scheme, func() (string, error) {
					steps := inputSteps(os.Stdin, os.Stderr, &scheme)
					return walkInputs(cmd.OutOrStdout(), steps, func(advance string) resultAction {
						return resultButtons(cmd.OutOrStdout(), &scheme, advance)
					})
				})
			}
			app := newInputsApp(scheme)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), tui.NewHeadless(app, 80, 20).Screen())
			}
			return err
		},
	}
	demoThemeFlag(cmd, &name)
	cmd.Flags().BoolVar(&inline, "inline", false, "Walk through every input at the terminal cursor")
	return cmd
}

var (
	projects         = []string{"Atlas", "Beacon", "Orion"}
	tagNames         = []string{"Design", "Engineering", "Research", "Support"}
	weekdays         = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	activities       = []string{"Planning", "Research", "Support"}
	priorities       = []string{"Low", "Normal", "High"}
	channels         = []string{"Email", "Chat", "SMS"}
	actions          = []string{"Save", "Discard"}
	cpuChoices       = []float64{0.5, 1, 2, 4, 8, 16}
	retentionChoices = []time.Duration{time.Hour, 12 * time.Hour, 24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour}
)

// Both tours use the same examples, formats and initial ranges.
type dateExample struct {
	name       string
	mode       tui.DateTimeMode
	layout     string
	start, end time.Time
}

func dateExamples(now time.Time) []dateExample {
	morning := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
	return []dateExample{
		{"Date", tui.DateOnly, time.DateOnly, now, now.AddDate(0, 0, 6)},
		{"Time", tui.TimeOnly, "15:04", morning, morning.Add(8 * time.Hour)},
		{"Date & time", tui.DateTime, "2006-01-02 15:04", now, now.Add(time.Hour)},
	}
}

// Keep Tab navigation intact on short screens. When the complete form
// won't fit, draw only the active row, including during its dropdown.
type inputForm struct {
	*tui.Form
	labels []string
	active int
}

func newInputForm() *inputForm { return &inputForm{Form: tui.NewForm()} }

func (f *inputForm) add(label string, w tui.Widget) *inputForm {
	f.Add(label, w)
	f.labels = append(f.labels, label)
	return f
}

func (f *inputForm) Draw(c tui.Canvas) {
	fields := f.Children()
	for i, field := range fields {
		if c.HasFocus(field) {
			f.active = i
		}
	}
	if _, h := f.Size(c.Width(), c.Height()+1); h > c.Height() {
		tui.NewForm().Add(f.labels[f.active], fields[f.active]).Draw(c)
		return
	}
	f.Form.Draw(c)
}

func newInputsApp(scheme theme.Scheme) *tui.App {
	tabs := tui.NewTabs()
	var app *tui.App
	values := make(map[string]func() []string)
	page := func(name, help string, body tui.Widget, live func() []string) {
		tabs.AddTab(name, name, tui.Pad(tui.VBox(
			tui.Fit(tui.NewDynamic(func() []tui.Line {
				if _, height := app.Size(); height < 16 {
					return nil
				}
				return []tui.Line{tui.Text(help, "")}
			}).SetWrap(true)), tui.Grow(body),
		).Gap(1), 1, 2, 0, 2))
		values[name] = live
	}
	project := tui.NewSelectOrType(projects)
	tags := tui.NewSelectManyOrType(tagNames)
	days := tui.NewList(func(day string) []tui.Span { return tui.Text(day, "") }).SetRangeMode(true)
	days.SetItems(weekdays)
	plan := func() []string {
		return []string{"Project    " + project.Value(), "Tags       " + strings.Join(tags.Values(), ", "), "Days       " + strings.Join(days.Marked(), ", ")}
	}
	page("Project", "Type to filter. Choose an existing project or the + row to use your text.", project, plan)
	page("Tags", "Space marks a tag. Ctrl-U clears the search and keeps your marks.", tags, plan)
	page("Days", "Press Enter to start a range, move to either end and press Enter again.", days, plan)
	project.OnSelect = func([]int, []string) { tabs.Next() }
	tags.OnSelect = func([]int, []string) { tabs.Next() }

	task := tui.NewInput().SetReadOnly(true).SetTypeToEdit(true).SetPresets(activities...)
	task.SetValue(activities[0])
	secret := tui.NewInput().SetSecret(true).SetPlaceholder("Use a dummy value")
	notes := tui.NewTextArea().SetPlaceholder("What needs doing?")
	cpu := tui.NewNumberInput(1.25).SetStep(0.25).SetBounds(0.25, 16).SetUnit("vCPU").SetPresets(cpuChoices...)
	age := tui.NewAgeInput(51*time.Hour).SetStep(time.Hour).SetBounds(0, 365*24*time.Hour).SetMaxUnits(2).SetPresets(retentionChoices...)
	text := newInputForm().add("Task", task).add("Password", secret).add("CPU", cpu).add("Retention", age).
		add("Notes", tui.VBox(tui.Fixed(3, notes)))
	page("Form", "Type to edit the task. F2 opens presets. Enter adds a line in Notes.", text, func() []string {
		return []string{fmt.Sprintf("%.2f vCPU   ·   %s   ·   %s", cpu.Value(), tui.FormatAge(age.Value(), tui.AgeCompact, 0), task.Value()),
			"Notes   " + term.PlainLine(notes.Value())}
	})

	billable := tui.NewCheckbox("Billable", true)
	notify := tui.NewSwitch("Notify team", false)
	priority := tui.NewRadioGroup(priorities, 1).SetHorizontal(true)
	via := tui.NewCheckList(channels).SetHorizontal(true)
	via.SetChecked(0, true)
	kind := tui.NewSelect("Activity", activities, 0)
	page("Options", "Space toggles a choice. Enter opens the activity dropdown.", newInputForm().
		add("", billable).add("", notify).add("Priority", priority).add("Channels", via).add("Activity", kind), func() []string {
		return []string{fmt.Sprintf("%s   ·   %s priority   ·   billable %t   ·   notify %t", kind.Value(), priority.Value(), billable.Value(), notify.Value()), "Channels   " + strings.Join(via.Values(), ", ")}
	})

	now := time.Now().Truncate(time.Minute)
	dates := newInputForm()
	examples := dateExamples(now)
	var singles []*tui.DateTimeInput
	var ranges []*tui.DateTimeRangeInput
	for _, example := range examples {
		field := tui.NewDateTimeInput(example.mode, now).SetCalendar(tui.CalendarTwoMonths)
		field.SetValue(example.start)
		span := tui.NewDateTimeRangeInput(example.mode, now).SetShowDayCounts(true)
		span.SetValue(example.start, example.end)
		singles, ranges = append(singles, field), append(ranges, span)
		dates.add(example.name, field)
	}
	for i, span := range ranges {
		dates.add(examples[i].name+" range", span)
	}
	page("Dates", "F2 opens the calendar. Try tomorrow, 9am or Mon..Fri. Tab completes text.", dates, func() []string {
		for i, example := range examples {
			if app.Focused() == singles[i] {
				return []string{singles[i].Value().Format(example.layout)}
			}
			for _, endpoint := range ranges[i].Children() {
				if app.Focused() == endpoint {
					start, end := ranges[i].Value()
					return []string{start.Format(example.layout) + " → " + end.Format(example.layout)}
				}
			}
		}
		return nil
	})

	day := tui.NewCalendar(tui.CalendarWeek, now)
	span := tui.NewCalendar(tui.CalendarTwoMonths, now)
	span.SetRange(now, now.AddDate(0, 0, 6))
	page("Calendar", "Tab switches between day and range. Space sets each end. F3 changes view.", tui.VBox(
		tui.GrowBy(2, day), tui.GrowBy(3, span),
	).Gap(1), func() []string {
		start, end := span.Range()
		return []string{day.Value().Format(time.DateOnly) + "   ·   " + start.Format(time.DateOnly) + " → " + end.Format(time.DateOnly)}
	})

	punches, reference := sampleTimeline()
	timeline := tui.NewTimeline(punches, reference)
	timeline.Keymap().Bind("layout", func() { timeline.SetHorizontal(!timeline.Horizontal()) }, "f3")
	timeline.Keymap().Bind("mode", func() { timeline.SetRanges(!timeline.Ranges()) }, "f5")
	timeline.OnSelect = func(int) { timeline.SetRanges(true) }
	page("Timeline", "F5 switches punches and periods. F3 changes layout. Enter edits or saves.", timeline, func() []string {
		return []string{formatPunches(timeline.Value())}
	})

	list := tui.NewList(func(item service) []tui.Span {
		return []tui.Span{{Text: item.Name}, {Text: item.Status}, {Text: item.Image}}
	})
	list.SetColumns(tui.Column{Title: "Service"}, tui.Column{Title: "Status"}, tui.Column{Title: "Image", Grow: 1})
	list.SetItems(services)
	result := "No action taken"
	buttons := tui.NewForm()
	for _, action := range actions {
		buttons.AddButtons(tui.NewButton(action, func() {
			if item, ok := list.Selected(); ok {
				app.Confirm(action, action+" changes to "+item.Name+"?", func() { result = action + " confirmed for " + item.Name })
			}
		}))
	}
	page("Actions", "Choose a service, then Tab to an action. Changes stay in this demo.", tui.VBox(
		tui.Grow(list), tui.Fit(buttons),
	), func() []string {
		item, _ := list.Selected()
		return []string{item.Name + "   ·   " + result}
	})

	summary := tui.NewDynamic(func() []tui.Line {
		if _, height := app.Size(); height < 12 {
			return nil
		}
		var lines []tui.Line
		for _, line := range values[tabs.Current()]() {
			lines = append(lines, tui.Text("  "+line, app.Theme().Muted))
		}
		return lines
	})
	app = tabbedDemo("Inputs", scheme, tabs, project, tui.Fit(summary))
	return app
}
