package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newNumberCommand() *cobra.Command {
	var inline bool
	var name string
	opts := pick.NumberOptions{Prompt: "CPU per instance", TypeToEdit: true}
	cmd := &cobra.Command{
		Use:   "number",
		Short: "Adjust numbers with bounds, steps and units (needs a terminal)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			scheme, ok := theme.ParseScheme(name)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", name, theme.Schemes)
			}
			if inline {
				opts.Scheme = scheme
				v, err := pick.Number(os.Stdin, os.Stderr, opts)
				if errors.Is(err, pick.ErrNotATerminal) {
					fmt.Fprintln(os.Stderr, "demo: number needs a terminal")
					return nil
				}
				if err != nil {
					return ignoreAbort(err)
				}
				fmt.Println(v)
				return nil
			}
			err := newNumberApp(scheme, opts.ReadOnly, opts.Hint).Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				fmt.Fprintln(os.Stderr, "demo: number needs a terminal")
				return nil
			}
			return err
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&name, "theme", string(theme.SchemeNexus), "color scheme")
	flags.BoolVar(&inline, "inline", false, "prompt for one number in place")
	flags.Float64Var(&opts.Value, "value", 1, "initial inline value")
	flags.Float64Var(&opts.Min, "min", 0, "inline minimum")
	flags.Float64Var(&opts.Max, "max", 16, "inline maximum")
	flags.Float64Var(&opts.Step, "step", 0.25, "inline increment and decimal precision")
	flags.StringVar(&opts.Unit, "unit", "vCPU", "inline unit suffix")
	flags.StringVar(&opts.Prompt, "prompt", opts.Prompt, "inline prompt")
	flags.BoolVar(&opts.ReadOnly, "read-only", false, "start locked, type or press Enter to edit")
	flags.StringVar(&opts.Hint, "hint", "", "hint below the input")
	flags.Float64SliceVar(&opts.Presets, "presets", nil, "optional inline presets, e.g. 1,2,4,8")
	return cmd
}

func newNumberApp(scheme theme.Scheme, locked bool, hint string) *tui.App {
	count := tui.NewNumberInput(3).SetBounds(1, 50)
	cpu := tui.NewNumberInput(1.25).SetBounds(0.25, 16).SetStep(0.25).SetUnit("vCPU").SetPresets(0.5, 1, 2, 4, 8, 16)
	memory := tui.NewNumberInput(4).SetBounds(0.5, 64).SetStep(0.5).SetUnit("GiB").SetPresets(1, 2, 4, 8, 16, 32, 64)
	disk := tui.NewNumberInput(50).SetBounds(10, 500).SetStep(10).SetUnit("GiB").SetPresets(10, 50, 100, 250, 500)
	const day = 24 * time.Hour
	age := tui.NewAgeInput(2*day+3*time.Hour+15*time.Minute).SetBounds(0, 365*day).SetPresets(time.Hour, 12*time.Hour, day, 7*day, 30*day, 365*day)
	steps := []time.Duration{time.Second, time.Minute, time.Hour, day}
	step, units, style := 2, 2, tui.AgeCompact
	updateAge := func() {
		age.SetStep(steps[step]).SetMaxUnits(units).SetFormat(style)
		limit := [...]string{"all units", "1 unit", "2 units", "3 units"}[units]
		text := fmt.Sprintf("0s to 1y · step %s · %s · %s", tui.FormatAge(steps[step], tui.AgeCompact, 0), style, limit)
		if hint != "" {
			text = hint
		}
		age.SetHint(text)
	}
	updateAge()
	numbers := []*tui.NumberInput{count, cpu, memory, disk}
	defaults := []string{"1 to 50 · step 1", "0.25 to 16 · step 0.25 per instance", "0.5 to 64 · step 0.5 per instance", "10 to 500 · step 10 per instance"}
	for i, field := range numbers {
		text := defaults[i]
		if hint != "" {
			text = hint
		}
		field.SetHint(text)
	}
	setLocked := func(on bool) {
		locked = on
		for _, field := range numbers {
			field.SetReadOnly(on).SetTypeToEdit(true)
		}
		age.SetReadOnly(on).SetTypeToEdit(true)
	}
	setLocked(locked)
	form := tui.NewForm().
		Add("Instances", count).Add("CPU", cpu).Add("Memory", memory).Add("Storage", disk).Add("Retention", age)
	var app *tui.App
	title := tui.NewTitleBar(func() tui.Line {
		return tui.Text("Instance sizing", theme.Bold)
	}, func() tui.Line {
		lock := "lock"
		if locked {
			lock = "unlock"
		}
		return tui.Text("F4 theme "+string(scheme)+" · F5 format · F6 units · F7 step · F8 "+lock, "")
	})
	status := tui.NewStatusBar(func() tui.Line {
		if form.Err() != nil {
			return tui.Text("Check the highlighted field", theme.Bold)
		}
		if app.Focused() == age {
			parts := app.Theme().AgeLine(tui.FormatAge(age.Value(), tui.AgeCompact, 0))
			return append(tui.Text("Retention  ", theme.Bold), parts...)
		}
		total := count.Value()
		return tui.Text(fmt.Sprintf("Total  %.2f vCPU · %.1f GiB RAM · %.0f GiB storage",
			cpu.Value()*total, memory.Value()*total, disk.Value()*total), theme.Bold)
	}, func() tui.Line {
		if app.Layers() > 0 {
			return tui.Text("Enter choose · Esc close", "")
		}
		if locked {
			if f, ok := app.Focused().(interface{ ReadOnly() bool }); ok && !f.ReadOnly() {
				return tui.Text("Enter save · Esc undo", "")
			}
			return tui.Text("Arrows move · Type to edit", "")
		}
		return tui.Text("Tab next · Esc quit", "")
	})
	root := tui.VBox(
		tui.Fit(title), tui.Grow(tui.Pad(tui.HBox(tui.Fixed(55, form)), 1, 1, 0, 1)),
		tui.Fit(tui.NewLegend()), tui.Fit(status),
	)
	app = tui.New(root, tui.WithScheme(scheme), tui.WithAlternateScreen(), tui.WithMouse())
	next := func() {
		if !locked {
			app.FocusNext(1)
		}
	}
	for _, field := range numbers {
		field.OnSubmit = func(float64) { next() }
	}
	age.OnSubmit = func(time.Duration) { next() }
	app.Keymap().Bind("age format", func() {
		if style == tui.AgeCompact {
			style = tui.AgeLong
		} else {
			style = tui.AgeCompact
		}
		updateAge()
	}, "f5")
	app.Keymap().Bind("age units", func() { units = (units + 1) % 4; updateAge() }, "f6")
	app.Keymap().Bind("age step", func() { step = (step + 1) % len(steps); updateAge() }, "f7")
	app.Keymap().Bind("toggle read-only", func() { setLocked(!locked) }, "f8")
	app.Keymap().Bind("theme", func() {
		scheme = theme.Schemes[(slices.Index(theme.Schemes, scheme)+1)%len(theme.Schemes)]
		tui.WithScheme(scheme)(app)
	}, "f4")
	app.Keymap().Bind("quit", app.Quit, "esc")
	return app
}
