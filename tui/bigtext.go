package tui

import (
	"time"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// BigText is a heading that scales down to fit its available cells.
type BigText struct {
	text      string
	font      bigtext.Font
	height    int
	align     Align
	animation bigtext.Animation
	paused    bool
	app       *App
	stamp     time.Time
	elapsed   time.Duration
	style     theme.Style
	shadow    theme.Style
	gradient  []rgb
	// Size and Draw usually ask for the same heading on every frame.
	layout bigtext.Options
	rows   []string
	width  int
}

// NewBigText creates a left-aligned banner in the theme's accent.
func NewBigText(text string) *BigText { return (&BigText{}).SetText(text) }

// SetText changes the heading.
func (b *BigText) SetText(text string) *BigText {
	text = term.PlainLine(text)
	if b.text != text {
		b.text, b.rows = text, nil
		b.Replay()
	}
	return b
}

// SetFont chooses the largest font to use when space permits.
func (b *BigText) SetFont(font bigtext.Font) *BigText { b.font = font; return b }

// SetHeight limits the lettering to a number of rows. Zero removes the limit.
func (b *BigText) SetHeight(rows int) *BigText { b.height = max(0, rows); return b }

// SetAnimation restarts with a new intro, loop and timing.
func (b *BigText) SetAnimation(a bigtext.Animation) *BigText {
	b.animation = a
	return b.Replay()
}

// SetColors customizes the animation palette. No colors restores the preset.
func (b *BigText) SetColors(colors ...theme.Style) *BigText {
	b.animation = b.animation.WithColors(colors...)
	return b
}

// SetSpeed changes the playback multiplier without restarting the animation.
func (b *BigText) SetSpeed(speed float64) *BigText {
	old := b.animation.Rate()
	b.animation.Speed = speed
	b.elapsed = time.Duration(float64(b.elapsed) * old / b.animation.Rate())
	return b
}

// SetIntro selects the one-time reveal and replays it.
func (b *BigText) SetIntro(intro bigtext.Intro) *BigText {
	b.animation.Intro = intro
	return b.Replay()
}

// SetLoop changes the continuous effect without restarting the intro.
func (b *BigText) SetLoop(loop bigtext.Loop) *BigText {
	b.animation.Loop = loop
	b.stamp = time.Time{}
	return b
}

// Replay starts the animation over on the next draw.
func (b *BigText) Replay() *BigText {
	b.stamp, b.elapsed = time.Time{}, 0
	return b
}

// SetActive pauses or resumes the animation.
func (b *BigText) SetActive(active bool) *BigText {
	if b.paused == active {
		b.paused, b.stamp = !active, time.Time{}
	}
	return b
}

// Attach follows the application's idle pause.
func (b *BigText) Attach(a *App) { b.app = a }

// Animating reports whether the heading needs another frame.
func (b *BigText) Animating() bool {
	return !b.paused && b.text != "" && b.animation.Animating(b.elapsed) && (b.app == nil || !b.app.Resting())
}

// Interval is the redraw cadence during an intro or loop.
func (b *BigText) Interval() time.Duration { return 40 * time.Millisecond }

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
	if b.height > 0 {
		height = min(height, b.height)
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
	if height == 0 {
		return
	}
	if b.Animating() {
		now := time.Now()
		if !b.stamp.IsZero() {
			b.elapsed += now.Sub(b.stamp)
		}
		b.stamp = now
	} else {
		b.stamp = time.Time{}
	}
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
	a := b.animation
	if a.Background == "" && (a.Intro == bigtext.Fade || a.Loop == bigtext.Breathe || a.Loop == bigtext.Shine) {
		a.Background = b.app.fadeBackground(theme.Join(c.base, c.under, style))
	}
	frame := a.Frame(b.elapsed, width, height)
	for y := range height {
		row := b.rows[y]
		if !frame.Active() && !a.HasColors() && len(b.gradient) == 0 && height != bigtext.BannerHeight {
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
			shadow := height == bigtext.BannerHeight && g.text != "█" && g.text != " "
			if shadow {
				ink = b.shadowStyle(ink, c.Theme().Muted)
			}
			if color, visible := frame.Cell(col, y, ink, shadow); visible {
				if frame.Active() {
					c.exact(x+col, y, g.text, color)
				} else {
					c.Text(x+col, y, g.text, color)
				}
			}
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
