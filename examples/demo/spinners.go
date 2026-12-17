package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/spinner"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

var fonts = []bigtext.Font{bigtext.Banner, bigtext.Block, bigtext.Large, bigtext.Compact, bigtext.Dots}

func newBigTextCommand() *cobra.Command {
	var font string
	var width int
	cmd := &cobra.Command{
		Use:   "bigtext [text...]",
		Short: "Print a large terminal heading",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !slices.Contains(fonts, bigtext.Font(font)) || width < 0 {
				return fmt.Errorf("choose a font from %v and a nonnegative width", fonts)
			}
			text := strings.Join(args, " ")
			if len(args) == 0 {
				text = "CLI-KIT"
			}
			// The handbook's ember wordmark and darker outline.
			face, shadow := theme.Fg256(208), theme.Fg256(130)
			if term.TrueColor() {
				face, shadow = theme.RGB(232, 116, 59), theme.RGB(150, 72, 38)
			}
			return bigtext.Write(cmd.OutOrStdout(), text, bigtext.Options{Font: bigtext.Font(font), Width: width}, face, shadow)
		},
	}
	cmd.Flags().StringVar(&font, "font", "banner", "lettering: banner, block, large, compact or dots")
	cmd.Flags().IntVar(&width, "width", 0, "available columns (default terminal width)")
	return cmd
}

var animations = []struct {
	name      string
	animation spinner.Animation
}{
	{"dots", spinner.Dots}, {"orbit", spinner.Orbit}, {"bars", spinner.Bars},
	{"wave", spinner.Wave},
	{"bounce", spinner.Bounce}, {"scan", spinner.Scan},
}

type spinnerSettings struct {
	preset spinner.Preset
	count  int
	fade   bool
	colors []theme.Style
}

func (s spinnerSettings) configure(a spinner.Animation) spinner.Animation {
	a = a.WithCount(s.count).WithFade(s.fade)
	if len(s.colors) > 0 {
		return a.WithColors(s.colors...)
	}
	return a.WithPreset(s.preset)
}

func newSpinnersCommand() *cobra.Command {
	var name string
	var colors []string
	var settings spinnerSettings
	var schemeName, inline, title string
	cmd := &cobra.Command{
		Use: "spinners", Aliases: []string{"spinner"},
		Short: "Compare spinner animations and large headings",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			scheme, ok := theme.ParseScheme(schemeName)
			if !ok {
				return fmt.Errorf("invalid theme %q, choose from %v", schemeName, theme.Schemes)
			}
			settings.preset = spinner.Preset(name)
			if !slices.Contains(spinner.Presets, settings.preset) {
				return fmt.Errorf("unknown preset %q, choose from %v", name, spinner.Presets)
			}
			if settings.count < 0 || settings.count > 4096 {
				return fmt.Errorf("choose a count from 0 to 4096")
			}
			settings.colors = nil
			for _, spec := range colors {
				style, ok := theme.ParseStyle(spec)
				if !ok {
					return fmt.Errorf("invalid color %q", spec)
				}
				settings.colors = append(settings.colors, style)
			}
			if inline != "" {
				for _, item := range animations {
					if item.name != inline {
						continue
					}
					w := cmd.ErrOrStderr()
					palette := tui.ThemeOf(scheme).SpinnerPalette()
					s := spinner.Start(w, "Resolving dependencies", spinner.Options{
						Animation: settings.configure(item.animation), Palette: &palette,
					})
					defer s.Stop()
					if term.CanAnimate(w) {
						time.Sleep(1200 * time.Millisecond)
						s.SetText("Installing packages")
						time.Sleep(1200 * time.Millisecond)
					}
					s.Finish("Packages installed")
					return nil
				}
				return fmt.Errorf("unknown spinner %q", inline)
			}
			app := newSpinnersApp(scheme, title, settings)
			err := app.Run()
			if !errors.Is(err, tui.ErrNotATerminal) {
				return err
			}
			w := cmd.OutOrStdout()
			if err := bigtext.Write(w, title, bigtext.Options{}, "", ""); err != nil {
				return err
			}
			for _, item := range animations {
				fmt.Fprintf(w, "%-10s %s\n", item.name, settings.configure(item.animation).Frame(0))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&schemeName, "theme", string(theme.SchemeNexus), "initial color scheme")
	cmd.Flags().StringVar(&inline, "inline", "", "show one inline spinner: dots, orbit, bars, wave, bounce, scan")
	cmd.Flags().StringVar(&name, "preset", string(spinner.Themed), "colors: theme, mono, plain, rainbow, police, aurora, ember")
	cmd.Flags().StringSliceVar(&colors, "colors", nil, "one color or comma-separated colors, overriding the preset")
	cmd.Flags().IntVar(&settings.count, "count", 0, "characters per spinner (zero uses each default)")
	cmd.Flags().BoolVar(&settings.fade, "fade", false, "blend spinner colors")
	cmd.Flags().StringVar(&title, "title", "Spinners", "large heading above the animations")
	return cmd
}

func newSpinnersApp(scheme theme.Scheme, title string, settings spinnerSettings) *tui.App {
	var app *tui.App
	heading := tui.NewBigText(title).SetGradient(tui.MittwaldGradient...)
	var widgets []*tui.Spinner
	for _, item := range animations {
		widgets = append(widgets, tui.NewSpinner("").SetAnimation(settings.configure(item.animation)))
	}
	font, speed := 0, 1
	rates := []int{50, 100, 150, 200}
	active, gradient := true, true
	header := tui.NewTitleBar(func() tui.Line {
		return tui.Text(" CLI-KIT   /   Motion", theme.Bold)
	}, func() tui.Line {
		return tui.Text(fmt.Sprintf("%s   ·   %s   ·   %d%% ", scheme, fonts[font], rates[speed]), "")
	})
	rows := tui.NewDynamic(func() []tui.Line {
		th := app.Theme()
		preview := max(12, settings.count) + 4
		color := string(settings.preset)
		if len(settings.colors) > 0 {
			color = "custom"
		}
		count := "auto"
		if settings.count > 0 {
			count = fmt.Sprint(settings.count)
		}
		fade := "off"
		if settings.fade {
			fade = "on"
		}
		lines := []tui.Line{
			{{Text: "c ", Style: th.Key}, {Text: "colors " + color, Style: th.KeyHelp},
				{Text: "   f ", Style: th.Key}, {Text: "fade " + fade, Style: th.KeyHelp},
				{Text: "   −/+ ", Style: th.Key}, {Text: "count " + count, Style: th.KeyHelp},
				{Text: "   0 ", Style: th.Key}, {Text: "reset", Style: th.KeyHelp}}, nil,
			tui.Text(fmt.Sprintf("Animation     %-*sFrame time", preview, "Preview"), th.Muted), nil,
		}
		for i, w := range widgets {
			line := tui.Text(fmt.Sprintf("%-14s", animations[i].name), th.Text)
			frame := w.Line()
			line = append(line, frame...)
			line = append(line, tui.Span{Text: strings.Repeat(" ", preview-frame.Width()) + fmt.Sprintf("%3d ms", w.Interval().Milliseconds()), Style: th.Muted})
			lines = append(lines, line)
		}
		return lines
	})
	body := tui.VBox(tui.Fit(heading), tui.Fixed(1, tui.Spacer{}), tui.Fit(rows))
	root := tui.VBox(tui.Fit(header), tui.Grow(tui.Pad(body, 1, 2, 0, 2)), tui.Fit(tui.NewLegend()))
	app = tui.New(root, tui.WithAlternateScreen(), tui.WithScheme(scheme))
	for _, w := range widgets {
		app.Watch(w)
	}
	keys := app.Keymap()
	keys.Bind("colors", func() {
		settings.colors = nil
		settings.preset = spinner.Presets[(slices.Index(spinner.Presets, settings.preset)+1)%len(spinner.Presets)]
		for _, w := range widgets {
			w.SetPreset(settings.preset)
		}
	}, "c").Hide()
	keys.Bind("fade", func() {
		settings.fade = !settings.fade
		for _, w := range widgets {
			w.SetFade(settings.fade)
		}
	}, "f").Hide()
	setCount := func(n int) {
		settings.count = max(0, min(4096, n))
		for _, w := range widgets {
			w.SetCount(settings.count)
		}
	}
	keys.Bind("longer", func() {
		n := settings.count
		if n == 0 {
			for _, item := range animations {
				n = max(n, item.animation.Width())
			}
		}
		setCount(n + 1)
	}, "+", "=").Hide()
	keys.Bind("shorter", func() { setCount(max(1, settings.count-1)) }, "-").Hide()
	keys.Bind("default widths", func() { setCount(0) }, "0").Hide()
	keys.Bind("pause", func() {
		active = !active
		for _, w := range widgets {
			w.SetActive(active)
		}
	}, "space")
	keys.Bind("speed", func() {
		speed = (speed + 1) % len(rates)
		for i, w := range widgets {
			w.SetInterval(animations[i].animation.Interval() * 100 / time.Duration(rates[speed]))
		}
	}, "s")
	keys.Bind("theme", func() {
		scheme = theme.Schemes[(slices.Index(theme.Schemes, scheme)+1)%len(theme.Schemes)]
		tui.WithScheme(scheme)(app)
	}, "f4")
	keys.Bind("font", func() {
		font = (font + 1) % len(fonts)
		heading.SetFont(fonts[font])
	}, "f5")
	keys.Bind("gradient", func() {
		gradient = !gradient
		if gradient {
			heading.SetGradient(tui.MittwaldGradient...)
		} else {
			heading.SetGradient()
		}
	}, "g")
	keys.Bind("quit", app.Quit, "q", "esc")
	return app
}
