package main

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newAgeCommand() *cobra.Command {
	var opts pick.AgeOptions
	var value, minimum, maximum, step, style, scheme string
	var presets []string
	cmd := &cobra.Command{
		Use:   "age",
		Short: "Pick an elapsed duration inline (needs a terminal)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			var ok bool
			if opts.Scheme, ok = theme.ParseScheme(scheme); !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", scheme, theme.Schemes)
			}
			opts.Format = tui.AgeFormat(style)
			opts.TypeToEdit = true
			for _, arg := range []struct {
				flag, text string
				dest       *time.Duration
			}{
				{"value", value, &opts.Value}, {"step", step, &opts.Step}, {"min", minimum, &opts.Min}, {"max", maximum, &opts.Max},
			} {
				d, err := tui.ParseAge(arg.text)
				if err != nil {
					return fmt.Errorf("--%s: %w", arg.flag, err)
				}
				*arg.dest = d
			}
			opts.Presets = nil
			for _, s := range presets {
				v, err := tui.ParseAge(s)
				if err != nil {
					return fmt.Errorf("--presets: %w", err)
				}
				opts.Presets = append(opts.Presets, v)
			}
			v, err := pick.Age(os.Stdin, os.Stderr, opts)
			if errors.Is(err, pick.ErrNotATerminal) {
				fmt.Fprintln(os.Stderr, "demo: age needs a terminal")
				return nil
			}
			if err != nil {
				return ignoreAbort(err)
			}
			fmt.Println(tui.FormatAge(v, opts.Format, 0))
			return nil
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.Prompt, "prompt", "Retention", "inline prompt")
	flags.StringVar(&scheme, "theme", string(theme.SchemeNexus), "color scheme")
	flags.StringVar(&value, "value", "2d3h15m", "initial age")
	flags.StringVar(&minimum, "min", "0s", "minimum age")
	flags.StringVar(&maximum, "max", "1y", "maximum age")
	flags.StringVar(&step, "step", "1h", "increment, e.g. 30s, 15m or 1d")
	flags.StringVar(&style, "format", "compact", "compact or long")
	flags.IntVar(&opts.MaxUnits, "units", 2, "maximum visible units, 0 for all")
	flags.StringSliceVar(&presets, "presets", []string{"1h", "12h", "1d", "7d", "30d"}, "dropdown choices, empty disables")
	flags.StringVar(&opts.Hint, "hint", "", "hint below the input")
	flags.BoolVar(&opts.ReadOnly, "read-only", false, "start locked, type or press Enter to edit")
	return cmd
}
