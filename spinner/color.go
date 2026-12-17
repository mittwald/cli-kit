package spinner

import (
	"iter"
	"math"
	"time"

	"github.com/rivo/uniseg"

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
	Ember   Preset = "ember"
)

// Presets lists the color choices in display order.
var Presets = []Preset{Themed, Mono, Plain, Rainbow, Police, Aurora, Ember}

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
	case Ember:
		return []theme.Style{theme.Fg256(220), theme.Fg256(208), theme.Fg256(202), theme.Fg256(160)}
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
	}
	return []theme.Style{p.Accent}
}

// StyledFrame yields pieces of a frame with their colors. Like Frame,
// it adds no escape sequences. Labels keep their own style.
func (a Animation) StyledFrame(elapsed time.Duration, p Palette) iter.Seq2[string, theme.Style] {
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
		gs := uniseg.NewGraphemes(frame)
		start := 0
		var prev theme.Style
		for i := 0; gs.Next(); i++ {
			pos, _ := gs.Positions()
			style := a.tone(stops, elapsed, i)
			if pos > start && style != prev {
				if !yield(frame[start:pos], prev) {
					return
				}
				start = pos
			}
			prev = style
		}
		yield(frame[start:], prev)
	}
}

// tone follows the moving glyph for themed and custom colors. Named
// palettes travel across the frame, including a one-cell spinner.
func (a Animation) tone(stops []theme.Style, elapsed time.Duration, i int) theme.Style {
	w := a.Width()
	tick := float64(max(0, elapsed)) / float64(a.Interval())
	var t float64
	switch a.preset {
	case Police:
		// Red and blue swap sides every four frames.
		t = tick/4 + float64(2*i/max(1, w))
	case Rainbow, Aurora, Ember:
		t = tick/3 + float64(i*len(stops))/float64(max(6, w))
	default:
		var distance float64
		switch a.pattern {
		case bounce, scan:
			distance = math.Abs(float64(i-a.position(elapsed))) / float64(w-1)
		case bars:
			distance = math.Abs(float64((i+a.tick(elapsed, 6))%6-3)) / 3
		case wave:
			distance = math.Abs(float64((i+a.tick(elapsed, 8))%8)-3.5) / 3.5
		default:
			distance = (1 - math.Cos((tick/10+float64(i)/float64(max(1, w)))*2*math.Pi)) / 2
		}
		if len(stops) == 1 {
			return blend(stops[0], stops[0], distance)
		}
		t = distance * float64(len(stops)-1)
		if !a.fade {
			t = math.Round(t)
		}
	}
	index := int(math.Mod(math.Floor(t), float64(len(stops))))
	if !a.fade {
		return stops[index]
	}
	return blend(stops[index], stops[(index+1)%len(stops)], t-math.Floor(t))
}

// A single color fades to a dimmer shade of itself. For colors selected
// by the terminal, use its dim attribute or the nearer palette stop.
func blend(from, to theme.Style, t float64) theme.Style {
	if t == 0 {
		return from
	}
	r, g, b, ok := from.ForegroundRGB()
	r2, g2, b2, other := to.ForegroundRGB()
	if !ok || !other {
		if t < 0.5 {
			return from
		}
		if from == to {
			return theme.Join(from, theme.Dim)
		}
		return to
	}
	if from == to {
		r2, g2, b2 = r/3, g/3, b/3
	}
	channel := func(a, b uint8) uint8 {
		return uint8(math.Round(float64(a)*(1-t) + float64(b)*t))
	}
	return theme.Join(from, theme.RGB(channel(r, r2), channel(g, g2), channel(b, b2)))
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
