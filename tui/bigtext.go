package tui

import (
	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/theme"
)

// BigText is a heading that scales down to fit its available cells.
type BigText struct {
	text     string
	font     bigtext.Font
	align    Align
	style    theme.Style
	shadow   theme.Style
	gradient []rgb
	// Size and Draw usually ask for the same heading on every frame.
	layout bigtext.Options
	rows   []string
	width  int
}

// NewBigText creates a left-aligned banner in the theme's accent.
func NewBigText(text string) *BigText { return &BigText{text: text} }

// SetText changes the heading.
func (b *BigText) SetText(text string) *BigText {
	b.text, b.rows = text, nil
	return b
}

// SetFont chooses the largest font to use when space permits.
func (b *BigText) SetFont(font bigtext.Font) *BigText { b.font = font; return b }

// SetAlign aligns the entire heading as one rectangle.
func (b *BigText) SetAlign(align Align) *BigText { b.align = align; return b }

// SetStyle replaces the theme's accent. An empty style restores it.
func (b *BigText) SetStyle(style theme.Style) *BigText { b.style = style; return b }

// SetShadow colors the banner's outline. By default it follows the
// foreground color at reduced brightness.
func (b *BigText) SetShadow(style theme.Style) *BigText { b.shadow = style; return b }

// SetGradient colors columns with the same gradient as GradientText. Call without stops to
// return to a single color.
func (b *BigText) SetGradient(stops ...theme.Style) *BigText {
	b.gradient = stopColors(stops)
	return b
}

// Size returns the dimensions of the largest heading that fits.
func (b *BigText) Size(width, height int) (int, int) {
	if width <= 0 || height <= 0 {
		return 0, 0
	}
	opts := bigtext.Options{Font: b.font, Width: width, Height: height}
	// A Fit layout measures with all the available room, then draws
	// with just the dimensions we returned.
	if b.rows != nil && b.layout.Font == b.font && width >= b.width && width <= b.layout.Width &&
		height >= len(b.rows) && height <= b.layout.Height {
		return b.width, len(b.rows)
	}

	b.layout, b.width = opts, 0
	b.rows = bigtext.Render(b.text, opts)
	for _, row := range b.rows {
		b.width = max(b.width, textWidth(row))
	}
	return b.width, len(b.rows)
}

// Draw paints the heading, keeping all rows on the same column grid.
func (b *BigText) Draw(c Canvas) {
	width, height := b.Size(c.Width(), c.Height())
	x := 0
	switch b.align {
	case AlignCenter:
		x = (c.Width() - width) / 2
	case AlignRight:
		x = c.Width() - width
	}
	style := b.style
	if style == "" {
		style = c.Theme().Accent
	}
	for y := range height {
		row := b.rows[y]
		if len(b.gradient) == 0 && height != bigtext.BannerHeight {
			c.Text(x, y, row, style)
			continue
		}
		col := 0
		for g := range graphemes(row) {
			ink := style
			if len(b.gradient) > 0 {
				color := sample(b.gradient, float64(col)/float64(max(width, 8)))
				ink = theme.Join(b.style, paint(color, false))
			}
			if height == bigtext.BannerHeight && g.text != "█" && g.text != " " {
				ink = b.shadowStyle(ink, c.Theme().Muted)
			}
			c.Text(x+col, y, g.text, ink)
			col += g.width
		}
	}
}

func (b *BigText) shadowStyle(face, muted theme.Style) theme.Style {
	if b.shadow != "" {
		return b.shadow
	}
	if fg, _, _ := colors(face); fg.known {
		return paint(scale(fg.c, 0.62), false)
	}
	return muted
}
