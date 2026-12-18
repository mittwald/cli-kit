package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newInputsCommand() *cobra.Command {
	var inline bool
	var name string
	cmd := &cobra.Command{
		Use:   "inputs",
		Short: "Try custom choices and row ranges, or a series of inline prompts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scheme, ok := theme.ParseScheme(name)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", name, theme.Schemes)
			}
			if inline {
				err := runInlineInputs(scheme)
				if errors.Is(err, pick.ErrNotATerminal) {
					fmt.Fprintln(cmd.ErrOrStderr(), "demo: inline inputs need a terminal")
					return nil
				}
				return ignoreAbort(err)
			}
			app := newInputsApp(scheme)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), tui.NewHeadless(app, 80, 20).Screen())
			}
			return err
		},
	}
	cmd.Flags().StringVar(&name, "theme", string(theme.SchemeNexus), "color scheme")
	cmd.Flags().BoolVar(&inline, "inline", false, "try radio, calendar, multiline text, buttons and confirmation")
	return cmd
}

func newInputsApp(scheme theme.Scheme) *tui.App {
	project := tui.NewSelectOrType([]string{"Atlas", "Beacon", "Orion"})
	tags := tui.NewSelectManyOrType([]string{"Design", "Engineering", "Research", "Support"})
	days := tui.NewList(func(day string) []tui.Span { return []tui.Span{{Text: day}} }).SetRangeMode(true)
	days.SetItems([]string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"})

	tabs := tui.NewTabs()
	page := func(help string, field tui.Widget) tui.Widget {
		return tui.Pad(tui.VBox(
			tui.Fit(tui.NewLabel(help, "").SetWrap(true)),
			tui.Fixed(8, field),
		).Gap(1), 1, 2, 0, 2)
	}
	tabs.AddTab("project", "Project", page("Type to filter. Choose an existing project or the + row to use your text.", project))
	tabs.AddTab("tags", "Tags", page("Space marks a tag. Ctrl-U clears the search and keeps your marks.", tags))
	tabs.AddTab("days", "Days", page("Press Enter to start a range, move to either end and press Enter again.", days))
	tabs.Keymap().Bind("previous tab", tabs.Previous, "f7").Hide()
	tabs.Keymap().Bind("next tab", tabs.Next, "f8").Hide()
	project.OnSelect = func([]int, []string) { tabs.Next() }
	tags.OnSelect = func([]int, []string) { tabs.Next() }

	header := tui.NewTitleBar(func() tui.Line { return tui.Text("CLI-KIT   /   Work plan", theme.Bold) },
		func() tui.Line { return tui.Text(string(scheme), "") })
	summary := tui.NewDynamic(func() []tui.Line {
		return []tui.Line{
			tui.Text("  Project    "+project.Value(), theme.Bold),
			tui.Text("  Tags       "+strings.Join(tags.Values(), ", "), ""),
			tui.Text("  Days       "+strings.Join(days.Marked(), ", "), ""),
		}
	})
	root := tui.VBox(tui.Fit(header), tui.Grow(tabs), tui.Fit(summary),
		tui.Fit(tui.NewLabel("  F7/F8 pages   F4 theme   Esc clear or exit", "")), tui.Fit(tui.NewLegend()))
	app := tui.New(root, tui.WithAlternateScreen(), tui.WithMouse(), tui.WithScheme(scheme))
	app.Focus(project)
	app.Keymap().Bind("theme", func() {
		scheme = theme.Schemes[(slices.Index(theme.Schemes, scheme)+1)%len(theme.Schemes)]
		tui.WithScheme(scheme)(app)
	}, "f4").Hide()
	app.Keymap().Bind("quit", app.Quit, "esc").Hide()
	return app
}

func runInlineInputs(scheme theme.Scheme) error {
	in, out := os.Stdin, os.Stderr
	kinds := []string{"Planning", "Research", "Support"}
	kind, err := pick.Radio(in, out, pick.RadioOptions{Prompt: "Activity", Options: kinds, Scheme: scheme})
	if err != nil {
		return err
	}
	day, err := pick.Calendar(in, out, pick.CalendarOptions{Prompt: "Start day", View: pick.CalendarMonth, Scheme: scheme})
	if err != nil {
		return err
	}
	start, end, err := pick.CalendarRange(in, out, pick.CalendarOptions{
		Prompt: "Choose a work period", Value: day, View: pick.CalendarTwoMonths, Scheme: scheme,
	})
	if err != nil {
		return err
	}
	notes, err := pick.TextArea(in, out, pick.TextAreaOptions{Prompt: "Notes", Placeholder: "What needs doing?", Rows: 4, Scheme: scheme})
	if err != nil {
		return err
	}
	priority := []string{"Low", "Normal", "High"}
	index, err := pick.Buttons(in, out, pick.ButtonsOptions{Prompt: "Priority", Labels: priority, Initial: 1, Scheme: scheme})
	if err != nil {
		return err
	}
	ok, err := pick.Confirm(in, out, pick.ConfirmOptions{Prompt: "Print the plan?", Scheme: scheme})
	if err == nil && ok {
		fmt.Printf("%s · %s – %s · %s\n%s\n", kinds[kind], start.Format("02 Jan 2006"), end.Format("02 Jan 2006"), priority[index], notes)
	}
	return err
}
