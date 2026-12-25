package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// Keep the menu and --help in sync. Only visual demos get a group.
// Offer a direct shortcut to the second mode of each interactive demo.
func addDemos(root *cobra.Command, category string, demos ...*cobra.Command) {
	root.AddGroup(&cobra.Group{ID: category, Title: category})
	for _, demo := range demos {
		demo.GroupID = category
		root.AddCommand(demo)
	}
}

func demoMenu(root *cobra.Command) pick.Options {
	menu := pick.Options{
		Title: "CLI-KIT   /   Demos", Note: "Type to filter · Tab changes category · Esc exits",
		Views: []pick.View{{Name: "All"}}, MaxVisible: 12,
	}
	for _, group := range root.Groups() {
		menu.Views = append(menu.Views, pick.View{Name: group.Title, Groups: []string{group.ID}})
		for _, cmd := range root.Commands() {
			if cmd.GroupID != group.ID {
				continue
			}
			add := func(name, description string) {
				menu.Items = append(menu.Items, pick.Item{Cells: []string{name, description}, Match: name, Groups: []string{group.ID}})
			}
			if cmd.Name() == "inputs" {
				menu.Initial = len(menu.Items)
			}
			add(cmd.Name(), cmd.Short)
			for _, mode := range []string{"inline", "tui"} {
				if f := cmd.Flags().Lookup(mode); f != nil && f.Value.Type() == "bool" {
					add(cmd.Name()+" --"+mode, f.Usage)
				}
			}
			switch cmd.Name() {
			case "timeline":
				add("timeline --inline --ranges", "Edit a day of work periods inline")
			case "datetime":
				for _, mode := range []string{"date", "time", "datetime"} {
					add("datetime --range "+mode, "Choose a "+mode+" range inline")
				}
			case "spinners":
				add("spinners --inline wave", "Run a spinner at the terminal cursor")
			case "bigtext":
				add("bigtext CLI-KIT", "Print a large heading")
			}
		}
	}
	return menu
}

func runGallery(root *cobra.Command, _ []string) error {
	if !term.IsTerminal(os.Stdin) || !term.IsTerminal(os.Stdout) || !term.IsTerminal(os.Stderr) {
		return root.Help()
	}
	menu := demoMenu(root)
	scheme := theme.SchemeNexus
	menu.ThemeCycle = &scheme
	for {
		view, index, err := pick.SelectView(os.Stdin, os.Stderr, menu)
		if errors.Is(err, pick.ErrAborted) {
			return nil
		}
		if err != nil {
			return err
		}
		menu.View, menu.Initial = view, index
		// Execute the same command as a direct invocation, with fresh flag
		// state for each visit. Menu entries come from the command tree.
		args := strings.Fields(menu.Items[index].Cells[0])
		// The notice demo calls its message layout a theme.
		selected, _, err := root.Find(args)
		if err != nil {
			return err
		}
		if selected.Name() != "notice" && selected.Flags().Lookup("theme") != nil {
			args = append(args, "--theme="+string(scheme))
		}
		for _, name := range []string{"color", "links"} {
			if f := root.Flag(name); f.Changed {
				args = append(args, "--"+name+"="+f.Value.String())
			}
		}
		cmd := newDemoCommand()
		cmd.SetArgs(args)
		if err := cmd.ExecuteContext(root.Context()); err != nil && !errors.Is(err, errDemoMenu) {
			return err
		}
	}
}

func demoThemeFlag(cmd *cobra.Command, name *string) {
	cmd.Flags().StringVar(name, "theme", string(theme.SchemeNexus), fmt.Sprint("initial theme ", theme.Schemes))
}

func bindTheme(app *tui.App, scheme *theme.Scheme) *tui.Binding {
	return app.Keymap().Bind("theme", func() {
		if app.Theme() != tui.PlainTheme {
			*scheme = theme.Schemes[(slices.Index(theme.Schemes, *scheme)+1)%len(theme.Schemes)]
			tui.WithScheme(*scheme)(app)
		}
	}, "f4").InGroup("Demo")
}

func tabbedDemo(title string, scheme theme.Scheme, tabs *tui.Tabs, first tui.Focusable, footer ...tui.Item) *tui.App {
	tabs.Keymap().Bind("previous tab", tabs.Previous, "f7").Hide().InGroup("Tabs")
	tabs.Keymap().Bind("next tab", tabs.Next, "f8").Hide().InGroup("Tabs")
	header := tui.NewTitleBar(func() tui.Line {
		return tui.Text(" CLI-KIT   /   "+title, theme.Bold)
	}, func() tui.Line { return tui.Text(string(scheme)+" ", "") })
	var app *tui.App
	shortcuts := tui.NewDynamic(func() []tui.Line {
		return []tui.Line{tui.Hints(app.Theme(),
			tui.Hint("prev", "f7"), tui.Hint("next", "f8"), tui.Hint("field", "tab"),
			tui.Hint("theme", "f4"), tui.Hint("quit", "esc"),
		)}
	})
	rows := []tui.Item{tui.Fit(header), tui.Grow(tabs)}
	rows = append(rows, footer...)
	rows = append(rows, tui.Fit(shortcuts), tui.Fit(tui.NewLegend()))
	app = tui.New(tui.VBox(rows...), tui.WithAlternateScreen(), tui.WithMouse(), tui.WithScheme(scheme))
	app.Focus(first)
	bindTheme(app, &scheme).Hide()
	app.Keymap().Bind("quit", app.Quit, "esc").Hide()
	return app
}
