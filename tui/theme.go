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
	// Ages paint how long something has waited, worse as it grows:
	// fresh in a muted lime, then a muted yellow, a bright orange, and
	// overdue in a bold bright red. Theme.AgeStyle picks one.
	Ages [4]theme.Style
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

// Schemes are the built-in themes by the scheme they belong to, so one
// theme.Scheme picks the widgets' colors along with those of the other
// packages.
var Schemes = map[theme.Scheme]Scheme{
	theme.SchemeDefault: {
		Dark: build(palette{
			text: "#D0D0D8", muted: "#8C8AA0", border: "#4E4E62",
			titleBar: "#16161E", bar: "#3A3A52", dialog: "#1E1E28", status: "#1E1E28", cursor: "#444470", marked: "#5462C4",
			badge: "#4B38E8", badgeText: "#FFFFFF", badgeBlurred: "#55557A",
			accent: "#E7A086", key: "#9C94FF",
			info: "#5FAFD7", success: "#5ECC96", warning: "#F0BE64", error: "#F06276",
		}),
		Light: build(palette{
			text: "#22262E", muted: "#6A7080", border: "#C4C8D0",
			titleBar: "#DCDFE6", bar: "#D3D4E0", dialog: "#F2F3F6", status: "#E6E8EE", cursor: "#C4BCF6", marked: "#B8CCFF",
			badge: "#4B38E8", badgeText: "#FFFFFF", badgeBlurred: "#B4B8C6",
			accent: "#B0502E", key: "#4B38E8",
			info: "#1F5F99", success: "#2E7D32", warning: "#A66B00", error: "#C0392B",
		}),
	},
	theme.SchemeMuted: {
		Dark: build(palette{
			text: "#E4E7EC", muted: "#7A8290", border: "#4A5160",
			titleBar: "#1A1D23", bar: "#2C3038", dialog: "#23272E", status: "#23272E", cursor: "#3E5470", marked: "#3F6FA8",
			badge: "#4C8DB8", badgeText: "#F2F8FC", badgeBlurred: "#4A5160",
			accent: "#A99BE0", key: "#7FC4EA",
			info: "#7FB2D6", success: "#6CBF83", warning: "#E6B85C", error: "#E07A7A",
		}),
		Light: build(palette{
			text: "#333333", muted: "#8A9099", border: "#C9CDD3",
			titleBar: "#DFE3E8", bar: "#E9EBEF", dialog: "#F4F5F7", status: "#E9EBEF", cursor: "#BFD0E4", marked: "#BCD4F2",
			badge: "#3B6E91", badgeText: "#FFFFFF", badgeBlurred: "#C9CDD3",
			accent: "#5B4BA8", key: "#2A6496",
			info: "#3B6E91", success: "#2F7A45", warning: "#9A6E14", error: "#A33A3A",
		}),
	},
	theme.SchemeDeep: {
		Dark: build(palette{
			text: "#DCEAF4", muted: "#6B7484", border: "#2E333C",
			titleBar: "#0C1A26", bar: "#102434", dialog: "#0F1C28", status: "#102434", cursor: "#24507A", marked: "#2A74B8",
			badge: "#8FD0F2", badgeText: "#102434", badgeBlurred: "#2E333C",
			accent: "#F2BD55", key: "#8FD0F2",
			info: "#8FD0F2", success: "#77C26E", warning: "#F2BD55", error: "#E06C6C",
		}),
		Light: build(palette{
			text: "#202020", muted: "#6B7484", border: "#B8C2CE",
			titleBar: "#C9D6E2", bar: "#D3DEE8", dialog: "#E6EDF3", status: "#D3DEE8", cursor: "#A2BFDA", marked: "#A8CCEE",
			badge: "#1D3B53", badgeText: "#FFFFFF", badgeBlurred: "#B8C2CE",
			accent: "#7A4A00", key: "#1D4F7A",
			info: "#1D4F7A", success: "#1C4A29", warning: "#5E4512", error: "#6E1C1C",
		}),
	},
	theme.SchemePastel: {
		Dark: build(palette{
			text: "#E0E0E0", muted: "#8A8F98", border: "#4A4E58",
			titleBar: "#2A2D34", bar: "#3A3E46", dialog: "#30333A", status: "#30333A", cursor: "#556078", marked: "#5C78B0",
			badge: "#B4D8F0", badgeText: "#0D2638", badgeBlurred: "#5A5F6A",
			accent: "#F0B27A", key: "#BBA8F0",
			info: "#B4D8F0", success: "#B8E6C2", warning: "#F6D58E", error: "#F4B4B4",
		}),
		Light: build(palette{
			text: "#22262E", muted: "#6A7080", border: "#D3D8E0",
			titleBar: "#E3F0F9", bar: "#ECEFF3", dialog: "#F7F8FA", status: "#ECEFF3", cursor: "#C4D6F0", marked: "#BCD4F6",
			badge: "#B4D8F0", badgeText: "#0D2638", badgeBlurred: "#D3D8E0",
			accent: "#8A2A00", key: "#5B2A9A",
			info: "#1F6FA8", success: "#2E7D3E", warning: "#9A6A00", error: "#B03030",
		}),
	},
	theme.SchemeNexus: nexus,
}

// nexus are the colors of the Nexus web interface: indigo #3128E7,
// green #3C7E60, the salmon of internal notes and its grey surfaces; on a
// dark terminal the same hues on dark surfaces.
var nexus = Scheme{
	Dark: build(palette{
		text: "#E6E8EB", muted: "#8B93A1", border: "#3A3F47",
		titleBar: "#15171C", bar: "#2A2E36", dialog: "#1E2127", status: "#1E2127", cursor: "#35317A", marked: "#4A42C8",
		badge: "#3128E7", badgeText: "#FFFFFF", badgeBlurred: "#474D5A",
		accent: "#FF9A76", key: "#8F88FF",
		info: "#6CB4E4", success: "#5BB58A", warning: "#FF9A76", error: "#F06A6A",
	}),
	Light: build(palette{
		text: "#303336", muted: "#6B7280", border: "#D0D7DE",
		titleBar: "#EAEEF3", bar: "#E4E8EE", dialog: "#F6F8FA", status: "#EAEEF3", cursor: "#DCD9FB", marked: "#C3BFF8",
		badge: "#3128E7", badgeText: "#FFFFFF", badgeBlurred: "#C9CED6",
		accent: "#D9542C", key: "#3128E7",
		info: "#1F6FA8", success: "#3C7E60", warning: "#D9542C", error: "#C0392B",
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
	Ages:          [4]theme.Style{"", "", "", theme.Bold},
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

// palette is the colors a built-in theme is built from, each "#rrggbb".
type palette struct {
	text, muted, border                           string
	titleBar, bar, dialog, status, cursor, marked string
	badge, badgeText, badgeBlurred, accent, key   string
	info, success, warning, error                 string
}

func build(p palette) Theme {
	fg := func(hex string) theme.Style { return hexColor("38", hex) }
	bg := func(hex string) theme.Style { return hexColor("48", hex) }
	return Theme{
		Text:             fg(p.text),
		Muted:            fg(p.muted),
		Title:            theme.Join(theme.Bold, fg(p.text)),
		Border:           fg(p.border),
		FocusBorder:      fg(p.accent),
		TitleBar:         theme.Join(bg(p.titleBar), fg(p.text)),
		Bar:              theme.Join(bg(p.bar), fg(p.text)),
		Badge:            theme.Join(theme.Bold, bg(p.badge), fg(p.badgeText)),
		BadgeBlurred:     theme.Join(theme.Bold, bg(p.badgeBlurred), fg(p.text)),
		DialogTitle:      theme.Join(theme.Bold, bg(p.badge), fg(p.badgeText)),
		Header:           theme.Join(theme.Bold, fg(p.text)),
		HeaderFill:       bg(headerStart(p)),
		Cursor:           theme.Join(bg(p.cursor), fg(p.text)),
		CursorBlurred:    theme.Join(bg(p.bar), fg(p.text)),
		Marked:           bg(p.marked),
		Mark:             theme.Join(theme.Bold, fg(markColor(p))),
		CursorMarked:     bg(mixHex(p.marked, p.cursor, 0.5)),
		Key:              fg(p.muted),
		KeyHelp:          fg(p.key),
		KeySep:           fg(mixHex(p.border, p.muted, 0.25)),
		Separator:        fg(mixHex(p.border, p.muted, 0.85)),
		Accent:           fg(p.accent),
		Match:            theme.Join(theme.Bold, fg(p.accent)),
		Field:            theme.Join(bg(p.bar), fg(p.text)),
		FieldFocused:     theme.Join(bg(p.cursor), fg(p.text)),
		On:               theme.Join(theme.Bold, fg(p.success)),
		Off:              fg(p.muted),
		Info:             fg(p.info),
		Success:          fg(p.success),
		Warning:          fg(p.warning),
		Error:            fg(p.error),
		Scrollbar:        fg(p.border),
		ScrollThumb:      fg(p.muted),
		StatusBar:        theme.Join(bg(p.status), fg(p.text)),
		Dialog:           theme.Join(bg(p.dialog), fg(p.text)),
		BubbleIn:         theme.Join(bg(bubble(p, p.info, 0.3)), fg(p.text)),
		BubbleOut:        theme.Join(bg(bubble(p, p.badge, 0.28)), fg(p.text)),
		BubbleNote:       theme.Join(bg(bubble(p, p.warning, 0.25)), fg(p.text)),
		Ages:             ages(p),
		BubbleInBorder:   fg(p.info),
		BubbleOutBorder:  fg(p.key),
		BubbleNoteBorder: fg(p.warning),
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
func bubble(p palette, color string, t float64) string {
	if light(p) {
		return mixHex(p.dialog, color, t*0.6)
	}
	return mixHex(p.bar, color, t)
}

// ages are the four steps of Theme.Ages: muted lime, muted yellow, bright
// orange, bold bright red; darker on a light background, so they read.
func ages(p palette) [4]theme.Style {
	fg := func(hex string) theme.Style { return hexColor("38", hex) }
	if light(p) {
		return [4]theme.Style{fg("#5E8A3A"), fg("#8F7A12"), fg("#E06A00"), theme.Join(theme.Bold, fg("#D01818"))}
	}
	return [4]theme.Style{fg("#9CC46E"), fg("#D6C36E"), fg("#FF8C1A"), theme.Join(theme.Bold, fg("#FF3B3B"))}
}

// markColor is the bar in front of a marked row: white on a dark
// background, near black on a light one.
func markColor(p palette) string {
	if light(p) {
		return "#1A1A24"
	}
	return "#FFFFFF"
}

// headerStart is the background of the header of a table, a shade darker
// than the title bar of the panel above it.
func headerStart(p palette) string {
	if light(p) {
		return mixHex(p.bar, "#000000", 0.12)
	}
	return mixHex(p.bar, "#000000", 0.35)
}

// light reports whether p is a theme for a light background.
func light(p palette) bool { return luminance(hexRGB(p.titleBar)) > 0.18 }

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
