package bigtext

import (
	"math"

	"github.com/mittwald/cli-kit/internal/motion"
	"github.com/mittwald/cli-kit/theme"
)

type palette []motion.RGB

// WithColors returns an animation with a custom palette. Use RGB or
// 256-color foregrounds (indices 16–255). Static letters and reveals use
// a horizontal gradient. Fire reads the stops from coolest to hottest.
// A single color varies in brightness during color loops. Pass no colors
// to restore the preset. Colors controlled by the terminal are skipped.
func (a Animation) WithColors(colors ...theme.Style) Animation {
	var p palette
	for _, style := range colors {
		if r, g, b, ok := style.ForegroundRGB(); ok {
			p = append(p, motion.RGB{R: r, G: g, B: b})
		}
	}
	a.colors = nil
	if len(p) > 0 {
		a.colors = &p
	}
	return a
}

// HasColors reports whether the preset uses a custom palette.
func (a Animation) HasColors() bool { return a.colors != nil }

func (p palette) paint(ink theme.Style, pos float64, shadow, animate bool) theme.Style {
	pos = min(1, max(0, pos))
	brightness := 1.0
	if animate && len(p) == 1 {
		brightness = 0.35 + 0.65*pos
	}
	if shadow {
		brightness *= 0.55
	}
	t := pos * float64(len(p)-1)
	i := int(t)
	t -= float64(i)
	left, right := p[i], p[min(i+1, len(p)-1)]
	mix := func(a, b uint8) uint8 { return uint8(math.Round((float64(a)*(1-t) + float64(b)*t) * brightness)) }
	return theme.Join(ink, theme.RGB(mix(left.R, right.R), mix(left.G, right.G), mix(left.B, right.B)))
}
