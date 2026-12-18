package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newTabsCommand() *cobra.Command {
	var schemeName string
	cmd := &cobra.Command{
		Use:   "tabs",
		Short: "Edit and review a time entry across named tabs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scheme, ok := theme.ParseScheme(schemeName)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", schemeName, theme.Schemes)
			}
			app := newTabsApp(time.Now(), scheme)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				h := tui.NewHeadless(app, 80, 16)
				_, err = fmt.Fprintln(cmd.OutOrStdout(), strings.TrimRight(h.Screen(), " \n"))
			}
			return err
		},
	}
	cmd.Flags().StringVar(&schemeName, "theme", string(theme.SchemeNexus), fmt.Sprint("initial theme ", theme.Schemes))
	return cmd
}

func newTabsApp(now time.Time, scheme theme.Scheme) *tui.App {
	project := tui.NewInput().SetPlaceholder("Project name").
		SetReadOnly(true).SetTypeToEdit(true).
		SetPresets("Atlas", "Beacon", "Orion").
		SetHint("Type a project name or choose one with F2")
	task := tui.NewInput().SetPlaceholder("What did you work on?").
		SetPresets("Planning", "Development", "Code review", "Support")
	billable := tui.NewCheckbox("Billable", true)
	details := tui.NewForm().Add("Project", project).Add("Task", task).Add("", billable)

	day := tui.NewDateTimeInput(tui.DateOnly, now).SetReadOnly(true).SetTypeToEdit(true)
	hours := tui.NewDateTimeRangeInput(tui.TimeOnly, now)
	hours.SetValue(time.Time{}.Add(9*time.Hour), time.Time{}.Add(17*time.Hour))
	pause := tui.NewNumberInput(30).SetBounds(0, 480).SetStep(5).SetUnit("min").SetPresets(0, 15, 30, 45, 60)
	pause.Validate = func(minutes float64) error {
		start, end := hours.Value()
		if hours.Err() == nil && minutes > end.Sub(start).Minutes() {
			return errors.New("break exceeds working hours")
		}
		return nil
	}
	schedule := tui.NewForm().Add("Date", day).Add("Hours", hours).Add("Break", pause)

	review := tui.NewDynamic(func() []tui.Line {
		billing := "Non-billable"
		if billable.Value() {
			billing = "Billable"
		}
		lines := []tui.Line{
			tui.Text(cmp.Or(project.Value(), "Untitled project"), theme.Bold),
			tui.Text(cmp.Or(task.Value(), "No task entered"), ""),
			nil, tui.Text(billing, ""),
		}
		if err := schedule.Err(); err != nil {
			return append(lines, tui.Text("Check Schedule · "+err.Error(), ""))
		}
		start, end := hours.Value()
		work := end.Sub(start) - time.Duration(pause.Value())*time.Minute
		return append(lines,
			tui.Text(day.Value().Format("Monday, 2 January 2006"), ""),
			tui.Text(fmt.Sprintf("%s – %s   ·   %.0f min break", start.Format("15:04"), end.Format("15:04"), pause.Value()), ""),
			nil, tui.Text(fmt.Sprintf("%dh %02dm worked", work/time.Hour, work%time.Hour/time.Minute), theme.Bold),
		)
	})

	tabs := tui.NewTabs()
	tabs.AddTab("details", "Details", tui.Pad(details, 1, 2, 0, 2))
	tabs.AddTab("schedule", "Schedule", tui.Pad(schedule, 1, 2, 0, 2))
	tabs.AddTab("review", "Review", tui.Pad(review, 1, 2, 0, 2))
	// Some terminals reserve both Ctrl-Tab and Alt-number for their own tabs.
	tabs.Keymap().Bind("previous tab", tabs.Previous, "f7").Hide().InGroup("Tabs")
	tabs.Keymap().Bind("next tab", tabs.Next, "f8").Hide().InGroup("Tabs")
	header := tui.NewTitleBar(func() tui.Line {
		return tui.Text("CLI-KIT   /   Time entry", theme.Bold)
	}, func() tui.Line { return tui.Text(string(scheme), "") })
	var app *tui.App
	shortcuts := tui.NewDynamic(func() []tui.Line {
		return []tui.Line{tui.Hints(app.Theme(),
			tui.Hint("prev", "f7"), tui.Hint("next", "f8"), tui.Hint("field", "tab"),
			tui.Hint("theme", "f4"), tui.Hint("quit", "esc"),
		)}
	})
	root := tui.VBox(
		tui.Fit(header), tui.Grow(tabs),
		tui.Fit(shortcuts), tui.Fit(tui.NewLegend()),
	)
	app = tui.New(root, tui.WithAlternateScreen(), tui.WithMouse(), tui.WithScheme(scheme))
	app.Focus(project)
	app.Keymap().Bind("theme", func() {
		scheme = theme.Schemes[(slices.Index(theme.Schemes, scheme)+1)%len(theme.Schemes)]
		tui.WithScheme(scheme)(app)
	}, "f4").Hide()
	app.Keymap().Bind("quit", app.Quit, "esc").Hide()
	return app
}
