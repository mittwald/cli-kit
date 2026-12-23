package pick

import (
	"slices"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// F4 may arrive as SS3, CSI, a numbered function key or a Linux console key.
func isThemeKey(seq string) bool {
	switch seq {
	case "\x1bOS", "\x1b[S", "\x1b[1;1S", "\x1b[1S", "\x1b[14~", "\x1b[14;1~", "\x1b[[D":
		return true
	}
	return false
}

func nextScheme(s theme.Scheme) theme.Scheme {
	i := max(0, slices.Index(theme.Schemes, s))
	return theme.Schemes[(i+1)%len(theme.Schemes)]
}

// The same scheme paints the native inline controls and the embedded
// widgets. Keep the palette local to this prompt, including its popups.
type promptPalette struct {
	inline theme.Theme
	field  tui.Theme
}

func applyScheme(state screenState, scheme theme.Scheme) string {
	if !slices.Contains(theme.Schemes, scheme) {
		scheme = theme.SchemeDefault
	}
	t := tui.ThemeOf(scheme)
	th := theme.Theme{
		Title: t.Title, Subject: t.Match, Muted: t.Muted, Status: t.Muted,
		Qualifier: t.Muted, Value: t.Text, Detail: t.Info,
		Selected: t.Cursor, SelectedQualifier: t.Cursor, SelectedAction: t.Cursor,
		Action: t.Success, Accent: t.Accent, Flag: t.Warning,
		Info: t.Info, Success: t.Success, Warning: t.Warning, Error: t.Error,
	}
	state.setPalette(promptPalette{th, t})
	return t.Muted.Paint("F4 theme · " + string(scheme))
}

func (l *list) setPalette(p promptPalette) {
	l.theme = p.inline
	l.theme.Title = firstStyle(l.titleStyle, l.theme.Title)
}
func (s *switches) setPalette(p promptPalette) { s.theme = p.inline }
func (e *editor) setPalette(p promptPalette)   { e.theme = p.inline }

func (p *widgetPrompt) setPalette(colors promptPalette) {
	p.paint.theme = colors.inline
	tui.WithTheme(colors.field)(p.app)
}
func (p *stepPrompt[F]) setPalette(colors promptPalette) {
	p.paint.theme = colors.inline
	tui.WithTheme(colors.field)(p.app)
}
func (p *datePrompt[T]) setPalette(colors promptPalette) {
	p.paint.theme = colors.inline
	tui.WithTheme(colors.field)(p.app)
}
