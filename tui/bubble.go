package tui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/mittwald/cli-kit/theme"
)

// BubbleShape is how the speech bubbles of a conversation are drawn,
// chosen where they are laid out; the theme gives the colors.
type BubbleShape int

const (
	// BubbleFilled draws a bubble by its background alone, the head on a
	// row of a deeper shade.
	BubbleFilled BubbleShape = iota
	// BubbleRuled draws a rounded border around the bubble, the head
	// inside, set apart from the text by a rule.
	BubbleRuled
	// BubbleAbove draws a rounded border around the text, the head above
	// it, outside, on the side of the speaker.
	BubbleAbove
)

// bubbleShapeNames are the names of the shapes, in their order.
var bubbleShapeNames = [...]string{"filled", "ruled", "above"}

// String is the name of the shape: filled, ruled or above.
func (s BubbleShape) String() string {
	if s < 0 || int(s) >= len(bubbleShapeNames) {
		return "BubbleShape(" + strconv.Itoa(int(s)) + ")"
	}
	return bubbleShapeNames[s]
}

// ParseBubbleShape returns the shape of name, as String gives it, for a
// flag or a setting, and false where no shape has that name.
func ParseBubbleShape(name string) (BubbleShape, bool) {
	for i, n := range bubbleShapeNames {
		if n == name {
			return BubbleShape(i), true
		}
	}
	return BubbleFilled, false
}

// BubbleShapeNames lists the names of the shapes, for the help of a flag.
func BubbleShapeNames() []string { return slices.Clone(bubbleShapeNames[:]) }

// MessageKind is who a message of a conversation is from, which sets the
// color of its bubble.
type MessageKind int

const (
	// MessageIn came in, from the other side: at the left.
	MessageIn MessageKind = iota
	// MessageOut went out, an answer: at the right.
	MessageOut
	// MessageNote is a note only the team sees: at the right.
	MessageNote
)

// Bubble is a message of a conversation, as Theme.Bubble lays it out.
type Bubble struct {
	// Shape is how the bubble is drawn.
	Shape BubbleShape
	// Kind is who the message is from: it sets the color and the side.
	Kind MessageKind
	// Head is the line above the text, such as the author and the time.
	Head Line
	// Body is the text, wrapped to the bubble.
	Body []Line
	// MaxWidth is how wide the bubble grows at most, in cells; 0 for three
	// quarters of the line.
	MaxWidth int
}

// Bubble lays b out as a speech bubble in the colors of the theme, on a
// line width cells wide: as wide as its widest row, at most b.MaxWidth, at
// the left edge for a message that came in, at the right edge for one that
// went out or a note. Spans keep their own colors; a badge keeps its
// background. A filled bubble where the theme fills it with no background,
// as PlainTheme does, is ruled instead, so it still shows.
func (th Theme) Bubble(b Bubble, width int) []Line {
	shape, kind, head, body := b.Shape, b.Kind, b.Head, b.Body
	maxWidth := b.MaxWidth
	if maxWidth <= 0 {
		maxWidth = width * 3 / 4
	}
	fill, border := th.BubbleIn, th.BubbleInBorder
	switch kind {
	case MessageOut:
		fill, border = th.BubbleOut, th.BubbleOutBorder
	case MessageNote:
		fill, border = th.BubbleNote, th.BubbleNoteBorder
	}
	if shape == BubbleFilled && background(fill) == "" {
		shape = BubbleRuled
	}
	maxWidth = min(maxWidth, width)
	right := kind != MessageIn
	// Too narrow for the sides of a bubble and a cell of text, the message
	// shows plain rather than wider than asked, still on its side.
	if need := map[bool]int{true: 5, false: 3}[shape != BubbleFilled]; maxWidth < need {
		rows, _ := wrapAll(append([]Line{head}, body...), max(maxWidth, 1))
		for i, r := range rows {
			rows[i] = append(Line{indent(right, width, r.Width())}, r...)
		}
		return rows
	}
	switch shape {
	case BubbleRuled:
		return ruledBubble(head, body, maxWidth, width, right, border)
	case BubbleAbove:
		return aboveBubble(head, body, maxWidth, width, right, border)
	}
	return filledBubble(head, body, maxWidth, width, right, fill)
}

// wrapAll wraps every line to width and returns the rows and the widest.
// A cluster wider than width, which WrapLine leaves on a row of its own, is
// cut, so no row is wider.
func wrapAll(lines []Line, width int) ([]Line, int) {
	var rows []Line
	widest := 0
	for _, l := range lines {
		for _, r := range WrapLine(l, width) {
			if r.Width() > width {
				r = TruncateLine(r, width)
			}
			rows = append(rows, r)
			widest = max(widest, r.Width())
		}
	}
	return rows, widest
}

// indent is the space in front of a bubble total cells wide.
func indent(right bool, width, total int) Span {
	if !right {
		return Span{}
	}
	return Span{Text: strings.Repeat(" ", max(width-total, 0))}
}

// filledBubble fills every row with the background of fill and a cell of
// space at each side, the rows of head in a deeper shade of it.
func filledBubble(head Line, body []Line, maxWidth, width int, right bool, fill theme.Style) []Line {
	heads, hw := wrapAll([]Line{head}, maxWidth-2)
	rows, bw := wrapAll(body, maxWidth-2)
	inner := max(hw, bw)
	title := theme.Join(fill, deeper(fill))
	lead := indent(right, width, inner+2)
	out := make([]Line, 0, len(heads)+len(rows))
	for i, r := range append(heads, rows...) {
		bg := fill
		if i < len(heads) {
			bg = title
		}
		line := Line{lead, {Text: " ", Style: bg}}
		for _, sp := range r {
			line = append(line, Span{Text: sp.Text, Style: theme.Join(bg, sp.Style)})
		}
		line = append(line, Span{Text: strings.Repeat(" ", inner-r.Width()+1), Style: bg})
		out = append(out, line)
	}
	return out
}

// boxed puts rows between the sides of a border inner cells wide.
func boxed(lead Span, rows []Line, inner int, border theme.Style) []Line {
	out := make([]Line, 0, len(rows))
	for _, r := range rows {
		line := append(Line{lead, {Text: "│ ", Style: border}}, r...)
		line = append(line, Span{Text: strings.Repeat(" ", inner-r.Width())}, Span{Text: " │", Style: border})
		out = append(out, line)
	}
	return out
}

// edge is a horizontal edge of a border inner cells wide, from left to
// right.
func edge(lead Span, left, right string, inner int, border theme.Style) Line {
	return Line{lead, {Text: left + strings.Repeat("─", inner+2) + right, Style: border}}
}

// ruledBubble draws a rounded border around head and body, a rule between
// them.
func ruledBubble(head Line, body []Line, maxWidth, width int, right bool, border theme.Style) []Line {
	heads, hw := wrapAll([]Line{head}, maxWidth-4)
	rows, bw := wrapAll(body, maxWidth-4)
	inner := max(hw, bw)
	lead := indent(right, width, inner+4)
	out := []Line{edge(lead, "╭", "╮", inner, border)}
	out = append(out, boxed(lead, heads, inner, border)...)
	out = append(out, edge(lead, "├", "┤", inner, border))
	out = append(out, boxed(lead, rows, inner, border)...)
	return append(out, edge(lead, "╰", "╯", inner, border))
}

// aboveBubble draws a rounded border around body, head above it, in line
// with the text at the left or with the border at the right.
func aboveBubble(head Line, body []Line, maxWidth, width int, right bool, border theme.Style) []Line {
	heads, _ := wrapAll([]Line{head}, maxWidth-2)
	rows, bw := wrapAll(body, maxWidth-4)
	lead := indent(right, width, bw+4)
	var out []Line
	for _, h := range heads {
		if right {
			out = append(out, append(Line{indent(true, width, h.Width()+1)}, h...))
		} else {
			out = append(out, append(Line{{Text: " "}}, h...))
		}
	}
	out = append(out, edge(lead, "╭", "╮", bw, border))
	out = append(out, boxed(lead, rows, bw, border)...)
	return append(out, edge(lead, "╰", "╯", bw, border))
}

// deeper is the background of style a shade darker, more on a dark
// background than on a light one, where a little shows; nothing where
// style sets no background of known color.
func deeper(style theme.Style) theme.Style {
	_, bg, _ := colors(style)
	if !bg.known {
		return ""
	}
	t := 0.22
	if luminance(bg.c) > 0.18 {
		t = 0.08
	}
	c := mix(bg.c, rgb{}, t)
	return theme.BgRGB(c.r, c.g, c.b)
}
