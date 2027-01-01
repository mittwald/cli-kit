package motion

import (
	"math"
	"time"

	"github.com/mittwald/cli-kit/theme"
)

// PulseDuration and PulseInterval keep single color pulses in sync.
const (
	PulseDuration = 500 * time.Millisecond
	PulseInterval = time.Second / 30
)

// PulseStrength rises smoothly from zero to one and falls back to zero.
func PulseStrength(elapsed time.Duration) float64 {
	if elapsed <= 0 || elapsed >= PulseDuration {
		return 0
	}
	k := math.Sin(math.Pi * float64(elapsed) / float64(PulseDuration))
	return k * k
}

// PulseForeground moves only the foreground toward the accent and back.
func PulseForeground(style, accent theme.Style, elapsed time.Duration) theme.Style {
	k := PulseStrength(elapsed)
	if k == 0 {
		return style
	}
	r, g, b, ok := style.ForegroundRGB()
	ar, ag, ab, known := accent.ForegroundRGB()
	if !ok || !known {
		return style
	}
	mix := func(a, b uint8) uint8 { return uint8(math.Round(float64(a) + (float64(b)-float64(a))*k)) }
	return theme.Join(style, theme.RGB(mix(r, ar), mix(g, ag), mix(b, ab)))
}
