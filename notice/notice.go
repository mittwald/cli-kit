package notice

import (
	"io"
	"maps"
	"os"
	"sync"
	"sync/atomic"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Background is the background of the terminal a notice goes to, which
// picks between a theme's Dark and Light colors.
type Background int

// The backgrounds.
const (
	// BackgroundAuto reads COLORFGBG, which some terminals set, and takes
	// the dark colors when it does not tell.
	BackgroundAuto Background = iota
	// BackgroundDark takes the dark colors.
	BackgroundDark
	// BackgroundLight takes the light colors.
	BackgroundLight
)

// Options configure a [Printer]. The zero Options print the [Line] theme to
// os.Stderr.
type Options struct {
	// Theme is how notices look. The zero Theme is [Line]; a Theme without
	// dark colors of its own takes [Default].
	Theme Theme
	// Labels replaces the default words for individual levels, preserving case.
	// An empty label uses the built-in word. A debug label follows the "+".
	Labels map[Level]string
	// LabelWidth right-aligns line and plain labels in at least this many
	// display columns (up to 128). It also sets a minimum badge width.
	// Debug lines keep their own prefix and spacing.
	LabelWidth int
	// LabelRoles gives specific line labels a value role's theme color.
	// Keys are case-sensitive display labels. Debug lines and colored
	// badges keep the theme's styles.
	LabelRoles map[string]Role
	// InfoAccents colors individual info labels in line, badge and bar
	// layouts. Keys are case-sensitive display labels. Other levels keep
	// their usual colors. LabelRoles takes precedence on lines.
	InfoAccents map[string]Accent
	// BoldLabels makes line labels bold. It leaves debug lines unchanged.
	BoldLabels bool
	// Background picks the theme's dark or light colors.
	Background Background
	// Colors are set over the theme's colors, one color at a time: a color
	// they leave empty keeps the theme's. As in a theme, a color Light
	// leaves empty is taken from Dark.
	Colors Colors
	// Writer is where notices go; os.Stderr when nil. Whether they are
	// painted automatically requires an interactive color terminal.
	Writer io.Writer
	// Debug turns on the debug notices, usually with a --verbose flag.
	Debug bool
	// Around, when set, writes each notice: it gets a function that writes
	// it and calls that function, so a progress bar or a live display can
	// step aside first, as progress.Bar.WithCleared does.
	Around func(write func())
	// KeepEscapes leaves escape sequences and control characters in the
	// text of a message and its arguments instead of making it plain with
	// term.Plain. It disables automatic highlighting to preserve sequences
	// such as terminal hyperlinks.
	//
	// Use it only for text the program wrote itself. Text from a server, a
	// file or an error can then move the cursor, rewrite earlier lines or
	// change the terminal's title.
	KeepEscapes bool
	// NoRedact leaves recognizable credentials, such as password=… or a
	// Bearer token, in the text instead of replacing them with
	// redact.Patterns.
	//
	// Use it only for text that cannot carry a credential; otherwise a
	// notice can put a secret on the screen and into a terminal's
	// scrollback or a CI log.
	NoRedact bool
}

// Printer writes notices. It is safe for concurrent use; notices from
// several goroutines never interleave.
type Printer struct {
	options    Options
	badgeWidth int
	mu         sync.Mutex
}

// New returns a Printer with options.
func New(options Options) *Printer {
	if options.Writer == nil {
		options.Writer = os.Stderr
	}
	switch t := options.Theme; {
	case t.Name == "" && t.Layout == LayoutLine && t.Colors.Dark.Levels == nil && t.Colors.Light.Levels == nil &&
		t.Padding == (Padding{}) && !t.NoFill && !t.NoColon && !t.AutoHighlight && len(t.Patterns) == 0:
		options.Theme = Line // the zero Theme
	case t.Colors.Dark.Levels == nil:
		options.Theme.Colors = Default // a theme that sets no colors of its own
	}
	options.LabelWidth = min(128, max(0, options.LabelWidth))
	options.LabelRoles = maps.Clone(options.LabelRoles)
	options.InfoAccents = maps.Clone(options.InfoAccents)
	p := &Printer{options: options, badgeWidth: max(labelWidth, options.LabelWidth)}
	if options.Labels != nil {
		p.options.Labels = make(map[Level]string, len(options.Labels))
		for level, word := range options.Labels {
			label := term.PlainLine(word)
			p.options.Labels[level] = label
			if level != LevelDebug {
				p.badgeWidth = max(p.badgeWidth, term.VisibleWidth(p.displayLabel(label)))
			}
		}
	}
	return p
}

var active atomic.Pointer[Printer]

// Use installs p as the Printer of the package-level functions, [Errorf]
// and the rest, for the whole process. Call it once at start-up.
func Use(p *Printer) { active.Store(p) }

// Active returns the Printer [Use] installed, or one with the zero
// [Options].
func Active() *Printer {
	if p := active.Load(); p != nil {
		return p
	}
	p := New(Options{})
	if active.CompareAndSwap(nil, p) {
		return p
	}
	return active.Load()
}

// Errorf writes an error notice. Arguments are formatted as fmt.Sprintf
// formats them; mark the values the message carries with [Value] or its
// shorthands, such as [Date] and [Path], to color them.
func (p *Printer) Errorf(format string, args ...any) { p.Notify(LevelError, format, args...) }

// Warnf writes a warning notice; see [Printer.Errorf].
func (p *Printer) Warnf(format string, args ...any) { p.Notify(LevelWarn, format, args...) }

// Infof writes an informational notice; see [Printer.Errorf].
func (p *Printer) Infof(format string, args ...any) { p.Notify(LevelInfo, format, args...) }

// Successf writes an OK notice; see [Printer.Errorf].
func (p *Printer) Successf(format string, args ...any) { p.Notify(LevelOK, format, args...) }

// Debugf writes a debug notice when [Options] Debug is set; see
// [Printer.Errorf].
func (p *Printer) Debugf(format string, args ...any) { p.Notify(LevelDebug, format, args...) }

// Mutedf writes an unprefixed line in the debug color, even when Debug is off.
func (p *Printer) Mutedf(format string, args ...any) {
	var style theme.Style
	if p.colored() {
		style = adapt(p.palette().Levels[LevelDebug].Label, term.TrueColor())
	}
	p.write(style.PaintLines(renderPlain("", p.runs("", format, args, false))))
}

// Headingf writes an unprefixed heading, bold on color terminals.
func (p *Printer) Headingf(format string, args ...any) {
	var style theme.Style
	if p.colored() {
		style = theme.Bold
	}
	p.write(style.PaintLines(renderPlain("", p.runs("", format, args, false))))
}

// Textf writes unprefixed text with the theme's value highlights.
func (p *Printer) Textf(format string, args ...any) {
	p.write(p.renderText(format, args))
}

// Error writes err as an error notice. A nil err writes nothing.
func (p *Printer) Error(err error) {
	if err != nil {
		p.Notify(LevelError, "%v", err)
	}
}

// Warn writes err as a warning notice. A nil err writes nothing.
func (p *Printer) Warn(err error) {
	if err != nil {
		p.Notify(LevelWarn, "%v", err)
	}
}

// Notify writes a notice of level; see [Printer.Errorf].
func (p *Printer) Notify(level Level, format string, args ...any) {
	p.Labelf(level, "", format, args...)
}

// Labelf writes a notice with a one-off label, keeping the level's colors
// and debug behavior. The label is literal, case-sensitive text on one line,
// limited to 128 display columns. An empty label uses the printer's default.
// The message is formatted as in [Printer.Errorf].
func (p *Printer) Labelf(level Level, label, format string, args ...any) {
	if level == LevelDebug && !p.options.Debug {
		return
	}
	if label = term.PlainLine(label); label == "" {
		label = p.options.Labels[level]
	}
	colored := p.colored()
	p.write(p.render(level, label, format, args, colored))
}

func (p *Printer) write(text string) {
	write := func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		_, _ = io.WriteString(p.options.Writer, text)
	}
	if p.options.Around != nil {
		p.options.Around(write)
		return
	}
	write()
}

// Labelf writes a notice with a custom label using the [Active] Printer.
// See [Printer.Labelf].
func Labelf(level Level, label, format string, args ...any) {
	Active().Labelf(level, label, format, args...)
}

// Errorf writes an error notice with the [Active] Printer.
func Errorf(format string, args ...any) { Active().Errorf(format, args...) }

// Warnf writes a warning notice with the [Active] Printer.
func Warnf(format string, args ...any) { Active().Warnf(format, args...) }

// Infof writes an informational notice with the [Active] Printer.
func Infof(format string, args ...any) { Active().Infof(format, args...) }

// Successf writes an OK notice with the [Active] Printer.
func Successf(format string, args ...any) { Active().Successf(format, args...) }

// Debugf writes a debug notice with the [Active] Printer.
func Debugf(format string, args ...any) { Active().Debugf(format, args...) }

// Mutedf writes a muted line with the [Active] Printer.
func Mutedf(format string, args ...any) { Active().Mutedf(format, args...) }

// Headingf writes a heading with the [Active] Printer.
func Headingf(format string, args ...any) { Active().Headingf(format, args...) }

// Textf writes unprefixed text with the [Active] Printer.
func Textf(format string, args ...any) { Active().Textf(format, args...) }

// Error writes err as an error notice with the [Active] Printer.
func Error(err error) { Active().Error(err) }

// Warn writes err as a warning notice with the [Active] Printer.
func Warn(err error) { Active().Warn(err) }

// light reports whether the light colors apply.
func (p *Printer) light() bool {
	switch p.options.Background {
	case BackgroundLight:
		return true
	case BackgroundDark:
		return false
	}
	return term.LightBackground()
}
