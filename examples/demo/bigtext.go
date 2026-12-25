package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newBigTextCommand() *cobra.Command {
	var font, intro, loop, schemeName string
	var colors []string
	var opts bigtext.Options
	var anim bigtext.Animation
	var duration time.Duration
	var demo bool
	cmd := &cobra.Command{
		Use:   "bigtext [text...]",
		Short: "Browse fonts and effects, or pass text to print a heading",
		RunE: func(cmd *cobra.Command, args []string) error {
			scheme, ok := theme.ParseScheme(schemeName)
			if !ok {
				return fmt.Errorf("invalid --theme %q, choose from %v", schemeName, theme.Schemes)
			}
			opts.Font, anim.Intro, anim.Loop = bigtext.Font(font), bigtext.Intro(intro), bigtext.Loop(loop)
			if !slices.Contains(bigtext.Fonts, opts.Font) {
				return fmt.Errorf("choose a font from %v", bigtext.Fonts)
			}
			if !slices.Contains(bigtext.Intros, anim.Intro) || !slices.Contains(bigtext.Loops, anim.Loop) {
				return fmt.Errorf("choose an intro from %v and a loop from %v", bigtext.Intros, bigtext.Loops)
			}
			if opts.Width < 0 || opts.Height < 0 || duration < 0 || anim.IntroDuration <= 0 || anim.Period <= 0 {
				return errors.New("sizes and duration must be nonnegative and animation intervals positive")
			}
			if err := checkSpeed(anim.Speed); err != nil {
				return err
			}
			var stops []theme.Style
			for _, spec := range colors {
				style, _ := theme.ParseStyle(spec)
				if _, _, _, ok := style.ForegroundRGB(); !ok {
					return fmt.Errorf("invalid palette color %q, use a hex color or a palette index from 16 to 255", spec)
				}
				stops = append(stops, style)
			}
			anim = anim.WithColors(stops...)
			text := strings.Join(args, " ")
			if len(args) == 0 {
				text = "CLI-KIT"
			}
			preview := demo
			if !cmd.Flags().Changed("demo") {
				preview = len(args) == 0 && !cmd.Flags().Changed("duration")
			}
			if preview && term.IsTerminal(cmd.OutOrStdout()) {
				if !cmd.Flags().Changed("intro") {
					anim.Intro = bigtext.Wipe
				}
				if !cmd.Flags().Changed("loop") {
					anim.Loop = bigtext.Shine
				}
				err := newBigTextApp(scheme, text, opts, anim, stops...).Run()
				if !errors.Is(err, tui.ErrNotATerminal) {
					return err
				}
				anim.Intro, anim.Loop = bigtext.None, bigtext.None
			}
			// The handbook's orange wordmark and darker outline.
			face, shadow := theme.Fg256(208), theme.Fg256(130)
			if term.TrueColor() {
				face, shadow = theme.RGB(232, 116, 59), theme.RGB(150, 72, 38)
			}
			ctx := cmd.Context()
			if duration > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, duration)
				defer cancel()
			}
			return anim.Play(ctx, cmd.OutOrStdout(), text, opts, face, shadow)
		},
	}
	demoThemeFlag(cmd, &schemeName)
	flags := cmd.Flags()
	flags.StringVar(&font, "font", "banner", fmt.Sprint("lettering ", bigtext.Fonts))
	flags.StringSliceVar(&colors, "colors", nil, "palette of comma-separated hex colors or indices 16–255")
	flags.Float64Var(&anim.Speed, "speed", 1, "playback multiplier (0.5 for half speed, 2 for double)")
	flags.IntVar(&opts.Width, "width", 0, "maximum columns (default terminal width)")
	flags.IntVar(&opts.Height, "height", 0, "maximum rows (zero for natural height)")
	flags.StringVar(&intro, "intro", "none", fmt.Sprint("one-time reveal ", bigtext.Intros))
	flags.StringVar(&loop, "loop", "none", fmt.Sprint("continuous effect ", bigtext.Loops))
	flags.DurationVar(&anim.IntroDuration, "intro-duration", 750*time.Millisecond, "time to reveal the heading")
	flags.DurationVar(&anim.Period, "period", 3*time.Second, "time per loop")
	flags.DurationVar(&duration, "duration", 0, "stop inline animation after this time (zero for no limit)")
	flags.BoolVar(&demo, "demo", false, "open the interactive preview (default without text or --duration)")
	return cmd
}

func newBigTextApp(scheme theme.Scheme, text string, opts bigtext.Options, anim bigtext.Animation, custom ...theme.Style) *tui.App {
	var app *tui.App
	active := true
	palette := "preset"
	if anim.HasColors() {
		palette = "custom"
	}
	heading := tui.NewBigText(text).SetFont(opts.Font).SetHeight(opts.Height).SetAnimation(anim)
	header := tui.NewTitleBar(func() tui.Line {
		return tui.Text(" CLI-KIT   /   Big text", theme.Bold)
	}, func() tui.Line {
		return tui.Text(fmt.Sprintf("%s   ·   %.0f%% ", scheme, anim.Rate()*100), "")
	})
	settings := tui.NewDynamic(func() []tui.Line {
		th := app.Theme()
		state := ""
		if !active {
			state = "   paused"
		}
		return []tui.Line{{
			{Text: "Font  ", Style: th.Muted}, {Text: string(opts.Font), Style: th.Text},
			{Text: "   Intro  ", Style: th.Muted}, {Text: string(anim.Intro), Style: th.Text},
			{Text: "   Loop  ", Style: th.Muted}, {Text: string(anim.Loop), Style: th.Text},
			{Text: "   Colors  ", Style: th.Muted}, {Text: palette, Style: th.Text},
			{Text: state, Style: th.Warning},
		}}
	})
	var preview tui.Widget = heading
	if opts.Width > 0 {
		preview = tui.HBox(tui.Fixed(opts.Width, heading))
	}
	body := tui.VBox(tui.Fit(settings), tui.Fixed(2, tui.Spacer{}), tui.Grow(preview))
	root := tui.VBox(tui.Fit(header), tui.Grow(tui.Pad(body, 1, 2, 0, 2)), tui.Fit(tui.NewLegend()))
	app = tui.New(root, tui.WithAlternateScreen(), tui.WithScheme(scheme))
	keys := app.Keymap()
	keys.Bind("font", func() {
		opts.Font = bigtext.Fonts[(slices.Index(bigtext.Fonts, opts.Font)+1)%len(bigtext.Fonts)]
		heading.SetFont(opts.Font)
	}, "f5", "f")
	replay := func() { active = true; heading.SetActive(true).SetAnimation(anim) }
	keys.Bind("intro", func() {
		anim.Intro = bigtext.Intros[(slices.Index(bigtext.Intros, anim.Intro)+1)%len(bigtext.Intros)]
		replay()
	}, "i")
	keys.Bind("loop", func() {
		anim.Loop = bigtext.Loops[(slices.Index(bigtext.Loops, anim.Loop)+1)%len(bigtext.Loops)]
		heading.SetLoop(anim.Loop)
	}, "l")
	keys.Bind("colors", func() {
		var stops []theme.Style
		switch palette {
		case "preset":
			palette, stops = "mittwald", tui.MittwaldGradient
		case "mittwald":
			palette = "ice"
			stops = []theme.Style{theme.Fg256(63), theme.Fg256(81), theme.Fg256(195)}
		case "ice":
			palette = "preset"
			if len(custom) > 0 {
				palette, stops = "custom", custom
			}
		case "custom":
			palette = "preset"
		}
		anim = anim.WithColors(stops...)
		heading.SetColors(stops...)
	}, "c")
	keys.Bind("speed", func() {
		anim.Speed = nextSpeed(anim.Rate())
		heading.SetSpeed(anim.Speed)
	}, "s")
	keys.Bind("replay", replay, "r")
	keys.Bind("pause", func() { active = !active; heading.SetActive(active) }, "space")
	bindTheme(app, &scheme)
	keys.Bind("quit", app.Quit, "q", "esc")
	return app
}
