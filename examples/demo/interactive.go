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

// newPickCommand returns the pick command: a list to choose a release from,
// then a typed answer and a hidden one.
func newPickCommand() *cobra.Command {
	var fullScreen bool
	var name string
	cmd := &cobra.Command{
		Use:   "pick",
		Short: "Pick a release, enter a note and a hidden token inline",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scheme, ok := theme.ParseScheme(name)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", name, theme.Schemes)
			}
			if !fullScreen {
				return runPick(scheme)
			}
			var result releaseChoice
			app := newPickApp(scheme, &result)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), tui.NewHeadless(app, 80, 16).Screen())
				return err
			}
			if err == nil && result.version != "" {
				fmt.Println("Chose", theme.Active().For(os.Stdout).Value.Paint(result.version))
				printDeployment(result.note, result.tokenLength)
			}
			return err
		},
	}
	demoThemeFlag(cmd, &name)
	cmd.Flags().BoolVar(&fullScreen, "tui", false, "Browse releases in full-screen tabs and enter deployment details")
	return cmd
}

func releaseOptions() pick.Options {
	releases := []pick.Item{
		{Cells: []string{"1.4.2", "latest", "2 days ago"}, Action: "deploy", Groups: []string{"stable"}},
		{Cells: []string{"1.4.1", "current", "2 weeks ago"}, Action: "redeploy", Groups: []string{"stable"}},
		{Cells: []string{"1.5.0-rc.1", "release candidate", "yesterday"}, Action: "try", Groups: []string{"preview"}},
		{Cells: []string{"1.3.9", "end of life", "4 months ago"}, Action: "deploy", Muted: true, Groups: []string{"stable"}},
		{Cells: []string{"1.2.0", "withdrawn", ""}, Disabled: true, Groups: []string{"stable"}},
	}
	return pick.Options{
		Title:   "Deploy which version of %s?",
		Subject: "api",
		Note:    "Muted releases are old. Withdrawn releases cannot be chosen.",
		Items:   releases,
		Views: []pick.View{
			{Name: "all"},
			{Name: "stable", Groups: []string{"stable"}},
			{Name: "preview", Groups: []string{"preview"}},
		},
	}
}

func runPick(scheme theme.Scheme) error {
	opts := releaseOptions()
	opts.ThemeCycle = &scheme
	_, index, err := pick.SelectView(os.Stdin, os.Stderr, opts)
	switch {
	case errors.Is(err, pick.ErrNotATerminal):
		fmt.Println("pick needs a terminal: run it without a pipe or redirection.")
		return nil
	case errors.Is(err, pick.ErrAborted):
		fmt.Println("Nothing chosen.")
		return nil
	case err != nil:
		return err
	}
	th := theme.Active().For(os.Stdout)
	fmt.Println("Chose", th.Value.Paint(opts.Items[index].Cells[0]))

	note, err := pick.Input(os.Stdin, os.Stderr, pick.InputOptions{
		Prompt: "Note for the deployment of %s: ",
		// What a user typed is shown as plain text.
		Subject:    opts.Items[index].Cells[0],
		Value:      "routine update",
		ThemeCycle: &scheme,
	})
	if err != nil {
		return ignoreAbort(err)
	}
	token, err := pick.Input(os.Stdin, os.Stderr, pick.InputOptions{Prompt: "Token (hidden): ", Secret: true, ThemeCycle: &scheme})
	if err != nil {
		return ignoreAbort(err)
	}
	printDeployment(note, len([]rune(token)))
	return nil
}

func printDeployment(note string, tokenLength int) {
	th := theme.Active().For(os.Stdout)
	fmt.Printf("Note %q, token of %d characters %s\n",
		note, tokenLength, th.Muted.Paint("("+strings.Repeat("•", min(tokenLength, 8))+")"))
}

type releaseChoice struct {
	version, note string
	tokenLength   int
}

func newPickApp(scheme theme.Scheme, result *releaseChoice) *tui.App {
	opts := releaseOptions()
	var app *tui.App
	list := tui.NewList(func(item pick.Item) []tui.Span {
		return []tui.Span{{Text: item.Cells[0]}, {Text: item.Cells[1]}, {Text: item.Action}, {Text: item.Cells[2]}}
	}).SetColumns(tui.Column{Title: "Version"}, tui.Column{Title: "Status", Grow: 1, Min: 8}, tui.Column{Title: "Action"}, tui.Column{Title: "Released"})
	list.SetRowStyle(func(item pick.Item) theme.Style {
		if item.Muted || item.Disabled {
			return app.Theme().Muted
		}
		return ""
	})
	list.Keymap().Unbind("space")
	list.Keymap().Unbind("ctrl+a")
	tabs := tui.NewTabs()
	body := tui.Pad(tui.VBox(
		tui.Fit(tui.NewLabel(opts.Note, "").SetWrap(true)),
		tui.Grow(list),
	).Gap(1), 1, 2, 0, 2)
	// Reuse the list across views so the search follows the user.
	rows := make(map[string][]pick.Item)
	for _, view := range opts.Views {
		tabs.AddTab(view.Name, view.Name, body)
		for _, item := range opts.Items {
			if len(view.Groups) == 0 || slices.ContainsFunc(view.Groups, func(group string) bool { return slices.Contains(item.Groups, group) }) {
				rows[view.Name] = append(rows[view.Name], item)
			}
		}
	}
	list.SetItems(rows[tabs.Current()])
	tabs.OnChange = func(name string) {
		old, ok := list.Selected()
		list.SetItems(rows[name])
		i := slices.IndexFunc(list.Shown(), func(item pick.Item) bool { return ok && item.Cells[0] == old.Cells[0] })
		list.SetCursor(max(i, 0))
	}
	list.OnSelect = func(item pick.Item) {
		if item.Disabled {
			return
		}
		note := tui.NewInput()
		note.SetValue("routine update")
		token := tui.NewInput().SetSecret(true).SetPlaceholder("Use a dummy token")
		form := tui.NewForm().Add("Note", note).Add("Token", token)
		form.Keymap().Add(app.Keymap().Lookup(tui.Key{Code: tui.KeyF4}))
		form.OnSubmit = func() {
			*result = releaseChoice{version: item.Cells[0], note: note.Value(), tokenLength: len([]rune(token.Value()))}
			app.Quit()
		}
		note.OnSubmit = func(string) { app.Focus(token) }
		token.OnSubmit = func(string) { form.Submit() }
		dialog := tui.NewDialog(item.Action+" api "+item.Cells[0], form,
			tui.NewButton("Accept", form.Submit), tui.NewButton("Cancel", func() { app.Pop() })).
			SetWidth(58).SetKeys(tui.Hint("accept", "ctrl+s"), tui.Hint("back", "esc"))
		app.Push(dialog, tui.LayerOptions{Focus: note})
	}
	status := tui.NewDynamic(func() []tui.Line {
		item, ok := list.Selected()
		if !ok {
			return nil
		}
		if item.Disabled {
			return []tui.Line{tui.Text("  Withdrawn release · choose another version", app.Theme().Warning)}
		}
		return []tui.Line{tui.Text("  Enter to "+item.Action+" api "+item.Cells[0]+"   ·   Demo only", app.Theme().Muted)}
	})
	app = tabbedDemo("API releases", scheme, tabs, list, tui.Fit(status))
	return app
}

// ignoreAbort turns Esc or Ctrl-C at a prompt into a quiet exit.
func ignoreAbort(err error) error {
	if errors.Is(err, pick.ErrAborted) {
		fmt.Println("Canceled.")
		return nil
	}
	return err
}
