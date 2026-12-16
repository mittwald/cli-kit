package tui

import (
	"strconv"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Theme is the set of styles the widgets draw with. Every field is a
// theme.Style; an empty one draws in the terminal's own colors.
//
// The built-in themes come by scheme, as the colors of package notice do:
// [Schemes] holds a dark and a light version of each, and [ThemeOf] picks
// the one for the terminal's background. Surfaces are backgrounds rather
// than outlines: a title bar carries the title of a panel as a badge, a
// dialog and the row under the cursor are filled.
type Theme struct {
	// Text is ordinary text.
	Text theme.Style
	// Muted is text that recedes: hints, placeholders, empty states.
	Muted theme.Style
	// Title is a heading inside a widget, such as a group of the help.
	Title theme.Style
	// Border is a rule or a separator, and the border of a panel given
	// one; FocusBorder the border of the panel holding the focus.
	Border      theme.Style
	FocusBorder theme.Style
	// TitleBar is the line at the top of the screen.
	TitleBar theme.Style
	// Bar is the title bar of a panel or a dialog; Badge the title on it
	// while it has the focus, BadgeBlurred without. DialogTitle is the
	// title of a dialog or a menu, set apart from the selection inside it.
	Bar          theme.Style
	Badge        theme.Style
	BadgeBlurred theme.Style
	DialogTitle  theme.Style
	// Header is the header row of a table, HeaderFill its background.
	Header     theme.Style
	HeaderFill theme.Style
	// Cursor is the row under the cursor of a focused list; Cursor
	// without focus, CursorBlurred, a quieter background. Give them a
	// background rather than reverse video or an underline: text drawn on
	// it keeps its color, in a shade that reads on that background.
	Cursor        theme.Style
	CursorBlurred theme.Style
	// Marked is the background of a row marked for a bulk action, under
	// the colors of its cells; Mark the bar in front of it, which
	// stands out.
	Marked theme.Style
	Mark   theme.Style
	// CursorMarked is the background of a marked row under the cursor:
	// between Marked and Cursor.
	CursorMarked theme.Style

	// Key is a key in the legend and the help, quiet, and KeyHelp what it
	// does, in color: the eye finds the command first. KeySep is the
	// bar between the keys of one action.
	Key     theme.Style
	KeyHelp theme.Style
	KeySep  theme.Style
	// Separator is a separator between items of a line, such as the
	// middle dot between the keys of the legend.
	Separator theme.Style
	// Accent marks something worth noticing, such as the active tab.
	Accent theme.Style
	// Match is the part of a row a filter matched.
	Match theme.Style
	// Field is a text field, a filled row; FieldFocused one that has the
	// focus.
	Field        theme.Style
	FieldFocused theme.Style
	// DatePart highlights the active part of a date or time field.
	// CalendarTitle colors month and year headings in calendar grids.
	// Empty styles use the marked row background and Title respectively.
	DatePart      theme.Style
	CalendarTitle theme.Style
	// On and Off are the two states of a switch.
	On  theme.Style
	Off theme.Style
	// Info, Success, Warning and Error color messages by severity; a
	// notice in the status bar fills the bar with its color.
	Info    theme.Style
	Success theme.Style
	Warning theme.Style
	Error   theme.Style
	// Scrollbar is the track of a scroll bar, ScrollThumb its thumb.
	Scrollbar   theme.Style
	ScrollThumb theme.Style
	// StatusBar is the line at the bottom of the screen.
	StatusBar theme.Style
	// Dialog is the background of a dialog or a menu.
	Dialog theme.Style
	// Urgency paints how urgent something is, such as by how long it
	// has waited: fresh in a muted lime by default, then a muted yellow, a
	// bright orange, and overdue in a bold bright red. Theme.UrgencyStyle
	// picks one by age.
	Urgency [4]theme.Style
	// BubbleIn, BubbleOut and BubbleNote fill the speech bubbles of a
	// conversation, which Theme.Bubble lays out, in BubbleFilled: a
	// message that came in, one that went out, and a note only the team
	// sees; the Border ones color the border of the other shapes.
	BubbleIn         theme.Style
	BubbleOut        theme.Style
	BubbleNote       theme.Style
	BubbleInBorder   theme.Style
	BubbleOutBorder  theme.Style
	BubbleNoteBorder theme.Style
}

// Scheme is a theme for terminals with a dark background and one for a
// light background.
type Scheme struct {
	Dark  Theme
	Light Theme
}

// defaultDark and defaultLight are the palettes of SchemeDefault, which
// NewTheme takes the colors left empty from.
var (
	defaultDark = Palette{
		Text: "#D0D0D8", Muted: "#8C8AA0", Border: "#4E4E62",
		TitleBar: "#16161E", Bar: "#3A3A52", Dialog: "#1E1E28", Status: "#1E1E28", Cursor: "#444470", Marked: "#5462C4",
		Badge: "#4B38E8", BadgeText: "#FFFFFF", BadgeBlurred: "#55557A",
		Accent: "#E7A086", Key: "#9C94FF",
		Info: "#5FAFD7", Success: "#5ECC96", Warning: "#F0BE64", Error: "#F06276",
	}
	defaultLight = Palette{
		Text: "#22262E", Muted: "#6A7080", Border: "#C4C8D0",
		TitleBar: "#DCDFE6", Bar: "#D3D4E0", Dialog: "#F2F3F6", Status: "#E6E8EE", Cursor: "#C4BCF6", Marked: "#B8CCFF",
		Badge: "#4B38E8", BadgeText: "#FFFFFF", BadgeBlurred: "#B4B8C6",
		Accent: "#B0502E", Key: "#4B38E8",
		Info: "#1F5F99", Success: "#2E7D32", Warning: "#A66B00", Error: "#C0392B",
	}
)

// Schemes are the built-in themes by the scheme they belong to, so one
// theme.Scheme picks the widgets' colors along with those of the other
// packages.
var Schemes = map[theme.Scheme]Scheme{
	theme.SchemeDefault: {
		Dark:  NewTheme(defaultDark),
		Light: NewTheme(defaultLight),
	},
	theme.SchemeMuted: {
		Dark: NewTheme(Palette{
			Text: "#E4E7EC", Muted: "#7A8290", Border: "#4A5160",
			TitleBar: "#1A1D23", Bar: "#2C3038", Dialog: "#23272E", Status: "#23272E", Cursor: "#3E5470", Marked: "#3F6FA8",
			Badge: "#4C8DB8", BadgeText: "#F2F8FC", BadgeBlurred: "#4A5160",
			Accent: "#A99BE0", Key: "#7FC4EA",
			Info: "#7FB2D6", Success: "#6CBF83", Warning: "#E6B85C", Error: "#E07A7A",
		}),
		Light: NewTheme(Palette{
			Text: "#333333", Muted: "#8A9099", Border: "#C9CDD3",
			TitleBar: "#DFE3E8", Bar: "#E9EBEF", Dialog: "#F4F5F7", Status: "#E9EBEF", Cursor: "#BFD0E4", Marked: "#BCD4F2",
			Badge: "#3B6E91", BadgeText: "#FFFFFF", BadgeBlurred: "#C9CDD3",
			Accent: "#5B4BA8", Key: "#2A6496",
			Info: "#3B6E91", Success: "#2F7A45", Warning: "#9A6E14", Error: "#A33A3A",
		}),
	},
	theme.SchemeDeep: {
		Dark: NewTheme(Palette{
			Text: "#DCEAF4", Muted: "#6B7484", Border: "#2E333C",
			TitleBar: "#0C1A26", Bar: "#102434", Dialog: "#0F1C28", Status: "#102434", Cursor: "#24507A", Marked: "#2A74B8",
			Badge: "#8FD0F2", BadgeText: "#102434", BadgeBlurred: "#2E333C",
			Accent: "#F2BD55", Key: "#8FD0F2",
			Info: "#8FD0F2", Success: "#77C26E", Warning: "#F2BD55", Error: "#E06C6C",
		}),
		Light: NewTheme(Palette{
			Text: "#202020", Muted: "#6B7484", Border: "#B8C2CE",
			TitleBar: "#C9D6E2", Bar: "#D3DEE8", Dialog: "#E6EDF3", Status: "#D3DEE8", Cursor: "#A2BFDA", Marked: "#A8CCEE",
			Badge: "#1D3B53", BadgeText: "#FFFFFF", BadgeBlurred: "#B8C2CE",
			Accent: "#7A4A00", Key: "#1D4F7A",
			Info: "#1D4F7A", Success: "#1C4A29", Warning: "#5E4512", Error: "#6E1C1C",
		}),
	},
	theme.SchemePastel: {
		Dark: pastelTheme(Palette{
			Text: "#E0E0E0", Muted: "#8A8F98", Border: "#4A4E58",
			TitleBar: "#2A2D34", Bar: "#3A3E46", Dialog: "#30333A", Status: "#30333A", Cursor: "#556078", Marked: "#5C78B0",
			Badge: "#B4D8F0", BadgeText: "#0D2638", BadgeBlurred: "#5A5F6A",
			Accent: "#F0B27A", Key: "#BBA8F0",
			Info: "#B4D8F0", Success: "#B8E6C2", Warning: "#F6D58E", Error: "#F4B4B4",
		}),
		Light: pastelTheme(Palette{
			Text: "#22262E", Muted: "#6A7080", Border: "#D3D8E0",
			TitleBar: "#E3F0F9", Bar: "#ECEFF3", Dialog: "#F7F8FA", Status: "#ECEFF3", Cursor: "#C4D6F0", Marked: "#BCD4F6",
			Badge: "#B4D8F0", BadgeText: "#0D2638", BadgeBlurred: "#D3D8E0",
			Accent: "#8A2A00", Key: "#5B2A9A",
			Info: "#1F6FA8", Success: "#2E7D3E", Warning: "#9A6A00", Error: "#B03030",
		}),
	},
	theme.SchemeNexus: nexus,
}

// Pastel pairs lavender in the field with the sky-blue selected day.
// Both use the same dark ink on light and dark terminals.
func pastelTheme(p Palette) Theme {
	th := NewTheme(p)
	// Give fields their own blue tint, separate from gray panel bars.
	idle, focused := "#333F68", "#46579B"
	if light(p) {
		idle, focused = "#E2EEFF", "#BDDBFF"
	}
	th.Field = theme.Join(hexColor("48", idle), th.Text)
	th.FieldFocused = theme.Join(hexColor("48", focused), th.Text)
	th.DatePart = theme.Join(theme.Bold, hexColor("48", "#BBA8F0"), hexColor("38", p.BadgeText))
	th.CalendarTitle = theme.Join(theme.Bold, th.KeyHelp)
	return th
}

// nexus are the colors of the Nexus web interface: indigo #3128E7,
// green #3C7E60, the salmon of internal notes and its grey surfaces; on a
// dark terminal the same hues on dark surfaces.
var nexus = Scheme{
	Dark: NewTheme(Palette{
		Text: "#E6E8EB", Muted: "#8B93A1", Border: "#3A3F47",
		TitleBar: "#15171C", Bar: "#2A2E36", Dialog: "#1E2127", Status: "#1E2127", Cursor: "#35317A", Marked: "#4A42C8",
		Badge: "#3128E7", BadgeText: "#FFFFFF", BadgeBlurred: "#474D5A",
		Accent: "#FF9A76", Key: "#8F88FF",
		Info: "#6CB4E4", Success: "#5BB58A", Warning: "#FF9A76", Error: "#F06A6A",
	}),
	Light: NewTheme(Palette{
		Text: "#303336", Muted: "#6B7280", Border: "#D0D7DE",
		TitleBar: "#EAEEF3", Bar: "#E4E8EE", Dialog: "#F6F8FA", Status: "#EAEEF3", Cursor: "#DCD9FB", Marked: "#C3BFF8",
		Badge: "#3128E7", BadgeText: "#FFFFFF", BadgeBlurred: "#C9CED6",
		Accent: "#D9542C", Key: "#3128E7",
		Info: "#1F6FA8", Success: "#3C7E60", Warning: "#D9542C", Error: "#C0392B",
	}),
}

// PlainTheme draws with attributes only, for a terminal that takes no
// colors: reverse video marks the cursor and the badges, bold the titles
// and the keys. An application without a theme of its own draws in it
// where NO_COLOR or the color mode turns colors off.
var PlainTheme = Theme{
	Title:         theme.Bold,
	Badge:         theme.Join(theme.Bold, theme.Reverse),
	BadgeBlurred:  theme.Bold,
	DialogTitle:   theme.Join(theme.Bold, theme.Reverse),
	Header:        theme.Bold,
	Cursor:        theme.Reverse,
	CursorBlurred: theme.Bold,
	Marked:        theme.Bold,
	KeyHelp:       theme.Bold,
	Accent:        theme.Bold,
	Match:         theme.Underline,
	Field:         theme.Underline,
	FieldFocused:  theme.Join(theme.Underline, theme.Bold),
	On:            theme.Bold,
	Info:          theme.Bold,
	Success:       theme.Bold,
	Warning:       theme.Bold,
	Error:         theme.Bold,
	Urgency:       [4]theme.Style{"", "", "", theme.Bold},
}

// ThemeOf returns the theme of scheme for the terminal's background, light
// where term.LightBackground says so and dark otherwise. An unknown scheme
// is theme.SchemeDefault.
func ThemeOf(scheme theme.Scheme) Theme {
	s, ok := Schemes[scheme]
	if !ok {
		s = Schemes[theme.SchemeDefault]
	}
	if term.LightBackground() {
		return s.Light
	}
	return s.Dark
}

// DefaultTheme is ThemeOf theme.SchemeDefault.
func DefaultTheme() Theme { return ThemeOf(theme.SchemeDefault) }

// Palette is the colors a theme is built from, each "#rrggbb", for a
// scheme of a tool's own: NewTheme makes the theme, as the built-in ones
// are made.
type Palette struct {
	// Text is ordinary text, Muted text that recedes, Border rules.
	Text, Muted, Border string
	// TitleBar is the line at the top, Bar the title bar of a panel,
	// Dialog the background of a dialog, Status the line at the bottom.
	// Whether TitleBar is light or dark says whether the theme is for a
	// light or a dark terminal.
	TitleBar, Bar, Dialog, Status string
	// Cursor is the row under the cursor, Marked a marked row.
	Cursor, Marked string
	// Badge is the title of a focused panel, BadgeText the text on it,
	// BadgeBlurred the title of the others.
	Badge, BadgeText, BadgeBlurred string
	// Accent marks what is worth noticing, Key what keys do.
	Accent, Key string
	// Info, Success, Warning and Error color messages by severity.
	Info, Success, Warning, Error string
	// Urgency are the four steps of Theme.Urgency, from fresh to overdue;
	// left empty, they are made from Success, Warning and Error.
	Urgency [4]string
}

// NewTheme builds the theme of p, as the built-in schemes are built. A
// color left empty is taken from the dark or the light palette of
// SchemeDefault, as TitleBar says; one that is not "#rrggbb" panics, as
// palettes are written in code.
func NewTheme(p Palette) Theme {
	p = p.withDefaults()
	fg := func(hex string) theme.Style { return hexColor("38", hex) }
	bg := func(hex string) theme.Style { return hexColor("48", hex) }
	return Theme{
		Text:             fg(p.Text),
		Muted:            fg(p.Muted),
		Title:            theme.Join(theme.Bold, fg(p.Text)),
		Border:           fg(p.Border),
		FocusBorder:      fg(p.Accent),
		TitleBar:         theme.Join(bg(p.TitleBar), fg(p.Text)),
		Bar:              theme.Join(bg(p.Bar), fg(p.Text)),
		Badge:            theme.Join(theme.Bold, bg(p.Badge), fg(p.BadgeText)),
		BadgeBlurred:     theme.Join(theme.Bold, bg(p.BadgeBlurred), fg(p.Text)),
		DialogTitle:      theme.Join(theme.Bold, bg(p.Badge), fg(p.BadgeText)),
		Header:           theme.Join(theme.Bold, fg(p.Text)),
		HeaderFill:       bg(headerStart(p)),
		Cursor:           theme.Join(bg(p.Cursor), fg(p.Text)),
		CursorBlurred:    theme.Join(bg(p.Bar), fg(p.Text)),
		Marked:           bg(p.Marked),
		Mark:             theme.Join(theme.Bold, fg(markColor(p))),
		CursorMarked:     bg(mixHex(p.Marked, p.Cursor, 0.5)),
		Key:              fg(p.Muted),
		KeyHelp:          fg(p.Key),
		KeySep:           fg(mixHex(p.Border, p.Muted, 0.25)),
		Separator:        fg(mixHex(p.Border, p.Muted, 0.85)),
		Accent:           fg(p.Accent),
		Match:            theme.Join(theme.Bold, fg(p.Accent)),
		Field:            theme.Join(bg(p.Bar), fg(p.Text)),
		FieldFocused:     theme.Join(bg(p.Cursor), fg(p.Text)),
		On:               theme.Join(theme.Bold, fg(p.Success)),
		Off:              fg(p.Muted),
		Info:             fg(p.Info),
		Success:          fg(p.Success),
		Warning:          fg(p.Warning),
		Error:            fg(p.Error),
		Scrollbar:        fg(p.Border),
		ScrollThumb:      fg(p.Muted),
		StatusBar:        theme.Join(bg(p.Status), fg(p.Text)),
		Dialog:           theme.Join(bg(p.Dialog), fg(p.Text)),
		BubbleIn:         theme.Join(bg(bubble(p, p.Info, 0.3)), fg(p.Text)),
		BubbleOut:        theme.Join(bg(bubble(p, p.Badge, 0.28)), fg(p.Text)),
		BubbleNote:       theme.Join(bg(bubble(p, p.Warning, 0.25)), fg(p.Text)),
		Urgency:          urgency(p),
		BubbleInBorder:   fg(p.Info),
		BubbleOutBorder:  fg(p.Key),
		BubbleNoteBorder: fg(p.Warning),
	}
}

// mixHex is a moved the fraction t of the way to b, both "#rrggbb".
func mixHex(a, b string, t float64) string {
	m := mix(hexRGB(a), hexRGB(b), t)
	return "#" + strconv.FormatUint(uint64(m.r)<<16|uint64(m.g)<<8|uint64(m.b)|1<<24, 16)[1:]
}

// bubble is the background of a speech bubble: the bar tinted the fraction
// t toward color on a dark background, enough that its title row, a shade
// darker, does not look like the bar itself; on a light one the dialog, tinted
// less, so the bubble stays pale.
func bubble(p Palette, color string, t float64) string {
	if light(p) {
		return mixHex(p.Dialog, color, t*0.6)
	}
	return mixHex(p.Bar, color, t)
}

// urgency are the four steps of Theme.Urgency, those of p, the last bold;
// a step p leaves empty is that of the defaults: muted lime, muted
// yellow, bright orange and bright red, darker on a light background, so
// they read.
func urgency(p Palette) [4]theme.Style {
	steps := [4]string{"#9CC46E", "#D6C36E", "#FF8C1A", "#FF3B3B"}
	if light(p) {
		steps = [4]string{"#5E8A3A", "#8F7A12", "#E06A00", "#D01818"}
	}
	var out [4]theme.Style
	for i, hex := range steps {
		if p.Urgency[i] != "" {
			hex = p.Urgency[i]
		}
		out[i] = hexColor("38", hex)
	}
	out[3] = theme.Join(theme.Bold, out[3])
	return out
}

// withDefaults is p with every color left empty taken from defaultDark,
// or from defaultLight where TitleBar is light.
func (p Palette) withDefaults() Palette {
	d := defaultDark
	if p.TitleBar != "" && light(p) {
		d = defaultLight
	}
	for _, f := range []struct {
		to   *string
		from string
	}{
		{&p.Text, d.Text}, {&p.Muted, d.Muted}, {&p.Border, d.Border},
		{&p.TitleBar, d.TitleBar}, {&p.Bar, d.Bar}, {&p.Dialog, d.Dialog}, {&p.Status, d.Status},
		{&p.Cursor, d.Cursor}, {&p.Marked, d.Marked},
		{&p.Badge, d.Badge}, {&p.BadgeText, d.BadgeText}, {&p.BadgeBlurred, d.BadgeBlurred},
		{&p.Accent, d.Accent}, {&p.Key, d.Key},
		{&p.Info, d.Info}, {&p.Success, d.Success}, {&p.Warning, d.Warning}, {&p.Error, d.Error},
	} {
		if *f.to == "" {
			*f.to = f.from
		}
	}
	return p
}

// markColor is the bar in front of a marked row: white on a dark
// background, near black on a light one.
func markColor(p Palette) string {
	if light(p) {
		return "#1A1A24"
	}
	return "#FFFFFF"
}

// headerStart is the background of the header of a table, a shade darker
// than the title bar of the panel above it.
func headerStart(p Palette) string {
	if light(p) {
		return mixHex(p.Bar, "#000000", 0.12)
	}
	return mixHex(p.Bar, "#000000", 0.35)
}

// light reports whether p is a theme for a light background.
func light(p Palette) bool { return luminance(hexRGB(p.TitleBar)) > 0.18 }

// hexRGB is "#rrggbb" as a color.
func hexRGB(hex string) rgb {
	if len(hex) != 7 || hex[0] != '#' {
		panic("tui: bad color " + hex)
	}
	ch := func(i int) uint8 {
		v, err := strconv.ParseUint(hex[i:i+2], 16, 8)
		if err != nil {
			panic("tui: bad color " + hex)
		}
		return uint8(v)
	}
	return rgb{ch(1), ch(3), ch(5)}
}

// hexColor is the SGR of "#rrggbb" as a 24-bit color, the foreground with
// layer 38 and the background with 48. The canvas turns it into the
// nearest of the 256 colors where the terminal takes no 24-bit colors.
func hexColor(layer, hex string) theme.Style {
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil || len(hex) != 7 || hex[0] != '#' {
		panic("tui: bad color " + hex)
	}
	return theme.Style(layer + ";2;" + strconv.FormatUint(v>>16, 10) + ";" + strconv.FormatUint(v>>8&0xff, 10) + ";" + strconv.FormatUint(v&0xff, 10))
}
