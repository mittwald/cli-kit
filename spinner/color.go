package spinner

import (
	"iter"
	"math"
	"strings"
	"time"

	"github.com/rivo/uniseg"

	"github.com/mittwald/cli-kit/internal/motion"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Preset chooses an animation's colors independently of its shape.
type Preset string

// Built-in color presets. Themed follows each spinner's role in the
// active theme. Mono uses just its accent, Plain leaves the frame unstyled.
const (
	Themed  Preset = "theme"
	Mono    Preset = "mono"
	Plain   Preset = "plain"
	Rainbow Preset = "rainbow"
	Police  Preset = "police"
	Aurora  Preset = "aurora"
	Fire    Preset = "fire"
)

// Presets lists the color choices in display order.
var Presets = []Preset{Themed, Mono, Plain, Rainbow, Police, Aurora, Fire}

// WithPreset selects a palette, replacing any explicit colors.
func (a Animation) WithPreset(p Preset) Animation {
	a.preset, a.colors = p, nil
	return a
}

// Palette supplies the theme roles used by the built-in animations.
type Palette struct {
	Accent, Muted, Info, Success, Warning theme.Style
}

func (a Animation) palette(p Palette) []theme.Style {
	if len(a.colors) > 0 {
		return a.colors
	}
	switch a.preset {
	case Plain:
		return []theme.Style{""}
	case Mono:
		return []theme.Style{p.Accent}
	case Rainbow:
		return []theme.Style{theme.Fg256(203), theme.Fg256(215), theme.Fg256(227), theme.Fg256(84), theme.Fg256(81), theme.Fg256(111), theme.Fg256(177)}
	case Police:
		return []theme.Style{theme.Fg256(196), theme.Fg256(33)}
	case Aurora:
		return []theme.Style{theme.Fg256(85), theme.Fg256(80), theme.Fg256(75), theme.Fg256(141)}
	case Fire:
		return []theme.Style{theme.Fg256(124), theme.Fg256(202), theme.Fg256(208), theme.Fg256(220), theme.Fg256(229)}
	}
	if a.marker != "" {
		return []theme.Style{p.Accent, p.Muted}
	}
	switch a.pattern {
	case orbit:
		return []theme.Style{p.Info}
	case bars:
		return []theme.Style{p.Success}
	case wave:
		return []theme.Style{p.Info, p.Accent}
	case scan:
		return []theme.Style{p.Warning, p.Muted}
	case squares:
		return []theme.Style{p.Info, p.Muted}
	case slants:
		return []theme.Style{p.Success, p.Muted}
	case arrows:
		return []theme.Style{p.Accent, p.Muted}
	}
	return []theme.Style{p.Accent}
}

// StyledFrame yields pieces of a frame with their colors. Like Frame,
// it adds no escape sequences. Labels keep their own style.
func (a Animation) StyledFrame(elapsed time.Duration, p Palette) iter.Seq2[string, theme.Style] {
	return a.styledFrame(elapsed, p, false)
}

// DisplayFrame is StyledFrame for terminal output. It blanks fully faded
// cells so they disappear even if the terminal rounds the background to a
// palette color or cannot report it. The width stays the same.
func (a Animation) DisplayFrame(elapsed time.Duration, p Palette) iter.Seq2[string, theme.Style] {
	return a.styledFrame(elapsed, p, true)
}

func (a Animation) styledFrame(elapsed time.Duration, p Palette, display bool) iter.Seq2[string, theme.Style] {
	return func(yield func(string, theme.Style) bool) {
		stops := a.palette(p)
		left, primary, right := a.Parts(elapsed)
		if len(stops) == 1 && (!a.fade || stops[0] == "") {
			yield(left+primary+right, stops[0])
			return
		}
		if (left != "" || right != "") && !a.fade && len(stops) == 2 && a.preset != Police {
			if left != "" && !yield(left, stops[1]) {
				return
			}
			if !yield(primary, stops[0]) {
				return
			}
			if right != "" {
				yield(right, stops[1])
			}
			return
		}
		frame := left + primary + right
		var bg motion.RGB
		if a.fade {
			bg = motion.Background(a.background)
		}
		gs := uniseg.NewGraphemes(frame)
		start := 0
		var prev theme.Style
		var hidden bool
		emit := func(part string) bool {
			if display && hidden {
				part = strings.Repeat(" ", term.VisibleWidth(part))
			}
			return yield(part, prev)
		}
		for i := 0; gs.Next(); i++ {
			pos, _ := gs.Positions()
			style, invisible := a.tone(stops, elapsed, i, bg)
			if pos > start && (style != prev || invisible != hidden) {
				if !emit(frame[start:pos]) {
					return
				}
				start = pos
			}
			prev, hidden = style, invisible
		}
		emit(frame[start:])
	}
}

// tone follows the moving glyph for themed and custom colors. Named
// palettes travel across the frame, including a one-cell spinner.
func (a Animation) tone(stops []theme.Style, elapsed time.Duration, i int, bg motion.RGB) (theme.Style, bool) {
	w := a.Width()
	tick := float64(max(0, elapsed)) / float64(a.Interval())
	var distance float64
	switch a.pattern {
	case squares, slants, arrows:
		_, _, lit := a.window()
		offset := (i - a.tick(elapsed, w) + w) % w
		switch {
		case offset >= lit:
			distance = 1
		case a.fade:
			// The leading edge stays bright as the tail wraps around.
			distance = float64(lit-1-offset) / float64(lit)
		}
	case bounce, scan:
		head := a.position(elapsed)
		span := w - 1
		if a.fade {
			// Reach the background at the farther edge, or after eight
			// cells on wide tracks.
			span = min(8, max(head, w-1-head))
		}
		distance = min(1, math.Abs(float64(i-head))/float64(span))
	case bars:
		distance = 1 - float64(a.barHeight(elapsed, i))/float64(len(barLevels)-1)
	case wave:
		distance = math.Abs(float64((i+a.tick(elapsed, 8))%8)-3.5) / 3.5
	default:
		distance = (1 - math.Cos((tick/10+float64(i)/float64(max(1, w)))*2*math.Pi)) / 2
	}
	var t float64
	switch a.preset {
	case Police:
		// Red and blue swap sides every four frames.
		t = tick/4 + float64(2*i/max(1, w))
	case Fire:
		t = motion.Heat(tick/24, float64(i), 0.45) * float64(len(stops)-1)
		if !a.fade {
			t = math.Round(t)
		}
	case Rainbow, Aurora:
		t = tick/3 + float64(i*len(stops))/float64(max(6, w))
	default:
		t = distance * float64(len(stops)-1)
		if !a.fade {
			t = math.Round(t)
		}
	}
	index := int(math.Mod(math.Floor(t), float64(len(stops))))
	if !a.fade {
		return stops[index], false
	}
	// Ease toward the exact background independently of the palette.
	fade := distance * (1.5 - 0.5*distance)
	if a.pattern == scan || a.pattern == bounce {
		fade = 1 - (1-distance)*(1-distance)*(1-distance)
	}
	from, to := stops[index], stops[(index+1)%len(stops)]
	if from == "" && to == "" {
		return "", false
	}
	return blend(from, to, t-math.Floor(t), fade, bg), fade >= 1
}

// Blend the two colors, then fade toward the terminal background.
// For terminal-defined colors, use the nearer stop and the dim attribute.
func blend(from, to theme.Style, t, fade float64, bg motion.RGB) theme.Style {
	if t == 0 && fade == 0 {
		return from
	}
	if r, g, b, ok := from.BackgroundRGB(); ok {
		bg = motion.RGB{R: r, G: g, B: b}
	}
	if fade >= 1 {
		return theme.Join(from, theme.RGB(bg.R, bg.G, bg.B))
	}
	r, g, b, ok := from.ForegroundRGB()
	r2, g2, b2, other := to.ForegroundRGB()
	if !ok || !other {
		if t >= 0.5 {
			from = to
		}
		if fade >= 0.4 && from != "" {
			return theme.Join(from, theme.Dim)
		}
		return from
	}
	channel := func(a, b, target uint8) uint8 {
		value := float64(a)*(1-t) + float64(b)*t
		return uint8(math.Round(value*(1-fade) + float64(target)*fade))
	}
	return theme.Join(from, theme.RGB(channel(r, r2, bg.R), channel(g, g2, bg.G), channel(b, b2, bg.B)))
}

// WithStyles applies optional style overrides. A lone primary color covers
// the entire frame. An empty pair keeps the animation's current palette.
func (a Animation) WithStyles(primary, track theme.Style, p Palette) Animation {
	if track != "" {
		if primary == "" {
			primary = p.Accent
		}
		return a.WithColors(primary, track)
	}
	if primary != "" {
		return a.WithColors(primary)
	}
	return a
}
