package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/mittwald/cli-kit/buildinfo"
	"github.com/mittwald/cli-kit/notice"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

type settings struct {
	layout, scheme, background, color, padding string
	labelWidth, labelRoles, infoAccents        string
	boldLabels                                 bool
	debug, noFill, noColon, noHighlight        bool
}

func setting(name, fallback string) string {
	if s := os.Getenv("CLI_NOTICE_" + name); s != "" {
		return s
	}
	return fallback
}

func (s settings) options() (notice.Options, error) {
	opts := notice.Options{Debug: s.debug}
	for _, t := range notice.Themes {
		if t.Name == s.layout {
			opts.Theme = t
			break
		}
	}
	if opts.Theme.Name == "" {
		return opts, errors.New("invalid theme (use line, badge, bar or block)")
	}
	scheme, ok := theme.ParseScheme(s.scheme)
	if !ok {
		return opts, errors.New("invalid scheme (use default, muted, deep, pastel or nexus)")
	}
	opts.Theme = opts.Theme.WithColors(notice.Schemes[scheme])
	switch s.background {
	case "dark":
		opts.Background = notice.BackgroundDark
	case "light":
		opts.Background = notice.BackgroundLight
	case "auto":
	default:
		return opts, errors.New("invalid background (use auto, dark or light)")
	}
	if s.padding != "" {
		l, r, _ := strings.Cut(s.padding, ",")
		left, errL := strconv.ParseUint(l, 10, 8)
		right, errR := strconv.ParseUint(r, 10, 8)
		if errL != nil || errR != nil {
			return opts, errors.New("invalid padding (use left,right in 0..255)")
		}
		opts.Theme = opts.Theme.WithPadding(int(left), int(right))
	}
	opts.Theme.NoFill = s.noFill
	width, err := strconv.ParseUint(s.labelWidth, 10, 8)
	if err != nil || width > 128 {
		return opts, errors.New("invalid label width (use 0..128)")
	}
	opts.LabelWidth = int(width)
	opts.BoldLabels = s.boldLabels
	if s.labelRoles != "" {
		opts.LabelRoles = make(map[string]notice.Role)
		for entry := range strings.SplitSeq(s.labelRoles, ",") {
			name, spec, _ := strings.Cut(entry, "=")
			name = term.PlainLine(name)
			role := parseRole(strings.TrimSpace(spec))
			if name == "" || role.Name() == "" {
				return opts, errors.New("invalid label roles (use label=role pairs separated by commas)")
			}
			opts.LabelRoles[name] = role
		}
	}
	if s.infoAccents != "" {
		opts.InfoAccents = make(map[string]notice.Accent)
		for entry := range strings.SplitSeq(s.infoAccents, ",") {
			name, spec, _ := strings.Cut(entry, "=")
			name = term.PlainLine(name)
			accent, ok := notice.PastelAccents[strings.TrimSpace(spec)]
			if name == "" || !ok {
				return opts, errors.New("invalid info accents (use label=color pairs separated by commas)")
			}
			opts.InfoAccents[name] = accent
		}
	}
	return opts, nil
}

func parseRole(name string) notice.Role {
	for _, role := range notice.Roles {
		if role.Name() == name {
			return role
		}
	}
	return notice.Role{}
}

// Only the roles are trusted. Never use message text as a format string.
func printMessage(p *notice.Printer, name, label string, args []any) error {
	format := strings.Repeat("%s", len(args))
	switch name {
	case "heading":
		p.Headingf(format, args...)
	case "muted":
		p.Mutedf(format, args...)
	case "text":
		p.Textf(format, args...)
	default:
		for _, level := range notice.Levels {
			if strings.ToLower(level.String()) == name {
				p.Labelf(level, label, format, args...)
				return nil
			}
		}
		return errors.New("unknown notice level")
	}
	return nil
}

func run(args []string, in io.Reader, out, stderr io.Writer) error {
	var s settings
	var probe string
	var roll, tee, keep bool
	var window notice.RollOptions
	var label string
	var stream, help, version bool
	flags := pflag.NewFlagSet("cli-notice", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&label, "label", "", "display this case-sensitive label in place of the level name")
	flags.StringVar(&s.labelWidth, "label-width", "0", "minimum label width in columns (0..128)")
	flags.StringVar(&s.labelRoles, "label-roles", "", "theme colors for line labels, e.g. Branch=ref,File=path")
	flags.StringVar(&s.infoAccents, "info-accents", "", "pastel colors for info labels and badges, e.g. Build=sky,Tests=peach")
	flags.BoolVar(&s.boldLabels, "bold-labels", false, "make line labels bold")
	flags.StringVar(&s.layout, "theme", "line", "line, badge, bar or block")
	flags.StringVar(&s.scheme, "scheme", "default", "default, muted, deep, pastel or nexus")
	flags.StringVar(&s.background, "background", "auto", "auto, dark or light")
	flags.StringVar(&s.color, "color", "auto", "auto, always or never")
	flags.StringVar(&s.padding, "padding", "1,1", "left,right badge padding")
	flags.BoolVar(&s.debug, "debug", false, "show debug messages")
	flags.BoolVar(&s.noFill, "no-fill", false, "stop backgrounds at the text")
	flags.BoolVar(&s.noColon, "no-colon", false, "omit the colon after the level in line and plain output")
	flags.BoolVar(&s.noHighlight, "no-highlight", false, "disable automatic value and separator highlighting")
	flags.BoolVar(&stream, "stream", false, "read framed notices from stdin and reply on stdout")
	flags.StringVar(&probe, "terminal", "", "silent test: interactive, pretty, input, stdin, stdout, stderr, controls, color or animate")
	flags.BoolVar(&roll, "roll", false, "display stdin or a command after -- in a rolling window")
	flags.IntVar(&window.Lines, "lines", 10, "maximum rolling rows (1..1000)")
	flags.IntVar(&window.Indent, "indent", 2, "spaces before the rolling + prefix (0..128)")
	flags.BoolVar(&tee, "tee", false, "also copy plain rolling output to stdout")
	flags.BoolVar(&keep, "keep", false, "keep the window after a successful command")
	flags.BoolVarP(&help, "help", "h", false, "show this help")
	flags.BoolVar(&version, "version", false, "show the version")
	if err := flags.Parse(args); err != nil {
		// Flag parser errors can contain arbitrary message text.
		return errors.New("invalid flag, see --help (use -- before literal messages)")
	}
	if help {
		_, err := fmt.Fprint(out, "Usage: cli-notice [flags] error|warn|info|ok|debug|muted|heading|text [--] MESSAGE...\n"+
			"       cli-notice --stream [flags]\n"+
			"       cli-notice --roll [flags] [-- COMMAND [ARG...]]\n"+
			"       cli-notice --terminal MODE\n\nPrint a notice on stderr. Flags override CLI_NOTICE_* settings.\n\n"+flags.FlagUsages())
		return err
	}
	if version {
		_, err := fmt.Fprintln(out, "cli-notice", buildinfo.Get())
		return err
	}
	// Keep flag defaults independent of the environment so --help never
	// copies arbitrary values from it into terminal output.
	flags.VisitAll(func(f *pflag.Flag) {
		if f.Changed {
			return
		}
		switch f.Name {
		case "theme", "scheme", "background", "color", "padding", "label-width", "label-roles", "info-accents":
			_ = f.Value.Set(setting(strings.ReplaceAll(strings.ToUpper(f.Name), "-", "_"), f.DefValue))
		case "bold-labels":
			s.boldLabels = setting("BOLD_LABELS", "0") == "1"
		case "debug":
			s.debug = setting("DEBUG", "0") == "1"
		case "no-fill":
			s.noFill = setting("NO_FILL", "0") == "1"
		case "no-colon":
			s.noColon = setting("NO_COLON", "0") == "1"
		case "no-highlight":
			s.noHighlight = setting("NO_HIGHLIGHT", "0") == "1"
		}
	})
	if probe != "" {
		if flags.NArg() != 0 || stream || roll {
			return errors.New("--terminal takes only a mode")
		}
		return terminal(probe, s.color, in, out, stderr)
	}
	if roll && (stream || flags.NArg() > 0 && flags.ArgsLenAtDash() != 0) {
		return errors.New("use --roll [-- COMMAND ...] without --stream")
	}
	opts, err := s.options()
	if err != nil {
		if !stream && !roll {
			return err
		}
		// Bad environment settings should not silence a script's diagnostics.
		fmt.Fprintln(stderr, "cli-notice:", err, "- using line/default")
		opts = notice.Options{Theme: notice.Line, Debug: s.debug}
	}
	opts.Labels = make(map[notice.Level]string)
	for _, level := range notice.Levels {
		word := label
		if !flags.Changed("label") {
			word = setting("LABEL_"+level.String(), "")
		}
		if word != "" {
			opts.Labels[level] = word
		}
	}
	opts.Theme.NoColon = s.noColon
	opts.Theme.AutoHighlight = !s.noHighlight
	mode, err := term.ParseColorMode(s.color)
	if err != nil {
		if !stream && !roll {
			return errors.New("invalid color mode (use auto, always or never)")
		}
		fmt.Fprintln(stderr, "cli-notice: invalid color mode - using auto")
		mode = term.ColorAuto
	}
	previous := term.CurrentColorMode()
	defer term.SetColorMode(previous)
	if stream {
		if flags.NArg() != 0 {
			return errors.New("--stream takes no positional arguments")
		}
		return serve(in, out, opts, mode)
	}
	if !roll && flags.NArg() < 2 {
		return errors.New("expected a level and a message, see --help")
	}
	term.SetColorMode(mode)
	opts.Writer = stderr
	if roll {
		if window.Lines < 1 || window.Lines > 1000 || window.Indent < 0 || window.Indent > 128 {
			return errors.New("expected --lines 1..1000 and --indent 0..128")
		}
		if tee {
			window.Log = out
		}
		p := notice.New(opts)
		if flags.NArg() == 0 {
			return p.Roll(in, window)
		}
		window.Clear = !keep
		return runCommand(p, window, in, flags.Args())
	}
	return printMessage(notice.New(opts), flags.Arg(0), "", []any{strings.Join(flags.Args()[1:], " ")})
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		if code, ok := silentStatus(err); ok {
			os.Exit(code)
		}
		fmt.Fprintln(os.Stderr, "cli-notice:", err)
		os.Exit(1)
	}
}
