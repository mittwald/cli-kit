package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newTimelineCommand() *cobra.Command {
	var horizontal, ranges, inline bool
	var schemeName string
	cmd := &cobra.Command{
		Use:   "timeline",
		Short: "Explore a sample day as punches or editable time ranges",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scheme, ok := theme.ParseScheme(schemeName)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", schemeName, theme.Schemes)
			}
			if inline {
				return runInlineTimeline(cmd, horizontal, ranges, scheme)
			}
			app := newTimelineApp(horizontal, ranges, scheme)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				height := 24
				if !horizontal && !ranges {
					height = 34 // Fit all seven punches and the final clock in plain output.
				}
				h := tui.NewHeadless(app, 80, height)
				_, err = fmt.Fprintln(cmd.OutOrStdout(), strings.TrimRight(h.Screen(), " \n"))
			}
			return err
		},
	}
	cmd.Flags().StringVar(&schemeName, "theme", string(theme.SchemeNexus), fmt.Sprint("initial theme ", theme.Schemes))
	cmd.Flags().BoolVar(&horizontal, "horizontal", false, "show elapsed time across the screen")
	cmd.Flags().BoolVar(&ranges, "ranges", false, "start with editable periods")
	cmd.Flags().BoolVar(&inline, "inline", false, "choose a punch or edit the day at the terminal cursor")
	return cmd
}

func sampleTimeline() ([]time.Time, time.Time) {
	day := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	var punches []time.Time
	for _, m := range []int{8*60 + 37, 9*60 + 11, 9*60 + 35, 9*60 + 47, 10*60 + 44, 13*60 + 7, 14*60 + 29} {
		punches = append(punches, day.Add(time.Duration(m)*time.Minute))
	}
	return punches, day.Add((15*60 + 20) * time.Minute)
}

func runInlineTimeline(cmd *cobra.Command, horizontal, ranges bool, scheme theme.Scheme) error {
	punches, now := sampleTimeline()
	opts := pick.TimelineOptions{Prompt: "Choose a punch", Punches: punches, Reference: now, Horizontal: horizontal, Scheme: scheme}
	if !ranges {
		i, err := pick.SelectPunch(os.Stdin, os.Stderr, opts)
		if err != nil {
			return ignoreAbort(err)
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), punches[i].Format("15:04"))
		return err
	}
	opts.Prompt = "Edit work periods"
	edited, err := pick.Timeline(os.Stdin, os.Stderr, opts)
	if err != nil {
		return ignoreAbort(err)
	}
	var times []string
	for _, t := range edited {
		times = append(times, t.Format("15:04"))
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), strings.Join(times, " "))
	return err
}

func newTimelineApp(horizontal, ranges bool, scheme theme.Scheme) *tui.App {
	punches, now := sampleTimeline()
	s := tui.NewTimeline(punches, now).SetHorizontal(horizontal).SetRanges(ranges)
	missing := false
	header := tui.NewTitleBar(func() tui.Line { return tui.Text(" CLI-KIT   /   Timeline", theme.Bold) }, func() tui.Line {
		mode, layout := "Punches", "Vertical"
		if s.Ranges() {
			mode = "Ranges"
		}
		if s.Horizontal() {
			layout = "Horizontal"
		}
		return tui.Text(mode+"   ·   "+layout+"   ·   "+string(scheme)+" ", "")
	})
	root := tui.VBox(tui.Fit(header), tui.Grow(tui.Pad(s, 1, 2, 0, 2)), tui.Fit(tui.NewLegend()))
	app := tui.New(root, tui.WithAlternateScreen(), tui.WithMouse(), tui.WithScheme(scheme))
	keys := app.Keymap()
	keys.Bind("layout", func() { s.SetHorizontal(!s.Horizontal()) }, "v")
	keys.Bind("ranges", func() { s.SetRanges(true) }, "r").When(func() bool { return !s.Ranges() })
	keys.Bind("punches", func() { s.SetRanges(false) }, "r").When(s.Ranges)
	keys.Bind("theme", func() {
		scheme = theme.Schemes[(slices.Index(theme.Schemes, scheme)+1)%len(theme.Schemes)]
		tui.WithScheme(scheme)(app)
	}, "f4")
	keys.Bind("missing", func() {
		if missing {
			s.SetReference(now)
		} else {
			s.SetReference(time.Time{})
		}
		missing = !missing
	}, "m")
	keys.Bind("quit", app.Quit, "q", "esc")
	return app
}
