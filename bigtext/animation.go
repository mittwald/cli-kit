package bigtext

import (
	"math"
	"time"

	"github.com/mittwald/cli-kit/internal/motion"
	"github.com/mittwald/cli-kit/theme"
)

// Intro selects how a heading first appears.
type Intro string

// Loop selects a continuous color effect after the intro.
type Loop string

// None disables either effect, as does its zero value.
const None = "none"

// Built-in reveals and continuous color effects.
const (
	Wipe     Intro = "wipe"
	Split    Intro = "split"
	Dissolve Intro = "dissolve"
	Fade     Intro = "fade"

	Shine   Loop = "shine"
	Breathe Loop = "breathe"
	Rainbow Loop = "rainbow"
	Aurora  Loop = "aurora"
	Fire    Loop = "fire"
)

// Intros and Loops list the available effects in display order.
var (
	Intros = []Intro{None, Wipe, Split, Dissolve, Fade}
	Loops  = []Loop{None, Shine, Breathe, Rainbow, Aurora, Fire}
)

// Animation plays an optional reveal once, followed by an optional loop.
// The zero value is static. Nonpositive durations use 750 ms and 3 s.
type Animation struct {
	Intro                 Intro
	Loop                  Loop
	IntroDuration, Period time.Duration
	// Speed multiplies playback speed. Zero means normal speed.
	Speed float64
	// Background supplies the surface for fades, e.g. theme.BgRGB.
	Background theme.Style
	colors     *palette
}

// Frame describes the effect at a single instant. Its zero value leaves
// every cell visible in its original style.
type Frame struct {
	intro         Intro
	loop          Loop
	phase         float64
	width, height int
	bg            motion.RGB
	colors        *palette
}

// Rate is the effective speed multiplier.
func (a Animation) Rate() float64 {
	if a.Speed > 0 && !math.IsInf(a.Speed, 0) {
		return a.Speed
	}
	return 1
}

func (a Animation) at(elapsed time.Duration) Frame {
	elapsed = max(0, elapsed)
	if speed := a.Rate(); speed != 1 {
		elapsed = time.Duration(float64(elapsed) * speed)
	}
	switch a.Intro {
	case Wipe, Split, Dissolve, Fade:
		d := a.IntroDuration
		if d <= 0 {
			d = 750 * time.Millisecond
		}
		if elapsed < d {
			return Frame{intro: a.Intro, phase: float64(elapsed) / float64(d)}
		}
		elapsed -= d
	}
	switch a.Loop {
	case Shine, Breathe, Rainbow, Aurora, Fire:
		d := a.Period
		if d <= 0 {
			d = 3 * time.Second
		}
		return Frame{loop: a.Loop, phase: float64(elapsed%d) / float64(d)}
	}
	return Frame{}
}

// Animating reports whether another frame is needed.
func (a Animation) Animating(elapsed time.Duration) bool { return a.at(elapsed).Active() }

// Frame samples the animation for a heading of width by height cells.
func (a Animation) Frame(elapsed time.Duration, width, height int) Frame {
	f := a.at(elapsed)
	f.width, f.height = max(1, width), max(1, height)
	f.colors = a.colors
	if f.intro == Fade || f.loop == Breathe || f.loop == Shine {
		f.bg = motion.Background(a.Background)
	}
	return f
}

// Active reports whether an effect is being applied.
func (f Frame) Active() bool { return f.intro != "" || f.loop != "" }

// Cell returns the style and visibility at a zero-based heading position.
// Pass the underlying face or shadow style, including any gradient.
func (f Frame) Cell(x, y int, ink theme.Style, shadow bool) (theme.Style, bool) {
	if !f.Active() && f.colors == nil {
		return ink, true
	}
	u := (float64(x) + 0.5) / float64(f.width)
	v := float64(y) / float64(max(1, f.height-1))
	t := f.phase
	if f.colors != nil && f.loop != Fire && f.loop != Rainbow && f.loop != Aurora {
		ink = f.colors.paint(ink, float64(x)/float64(max(1, f.width-1)), shadow, false)
	}
	switch f.intro {
	case Wipe:
		return ink, u <= t
	case Split:
		return ink, math.Abs(2*u-1) <= t && t > 0
	case Dissolve:
		// Stable thresholds keep previously revealed pixels in place.
		n := uint32(x&0xffff)*0x9e3779b9 + uint32(y&0xffff)*0x85ebca6b + 1
		n = (n ^ (n >> 16)) * 0x7feb352d
		n = (n ^ (n >> 15)) * 0x846ca68b
		return ink, float64(n>>16)/65536 < t
	case Fade:
		return f.tint(ink, 1-t), t > 0
	}

	var r, g, b float64
	switch f.loop {
	case "":
		return ink, true
	case Shine:
		d := (u + 0.12*v - 1.6*t + 0.24) / 0.15
		return f.tint(ink, -0.85*math.Pow(max(0, 1-d*d), 2)), true
	case Breathe:
		return f.tint(ink, 0.26*(1-math.Cos(2*math.Pi*t))), true
	case Fire:
		h := motion.Heat(t, float64(x), 1-v)
		if f.colors != nil {
			return f.colors.paint(ink, h, shadow, true), true
		}
		r, g, b = min(255, 145+300*h), 240*h*h, max(0, 500*h-400)
	case Rainbow, Aurora:
		angle := 2 * math.Pi * (u - t + 0.09*v)
		if f.colors != nil {
			pos := (1 - math.Cos(angle)) / 2
			if f.loop == Aurora {
				pos = 0.5 + 0.32*math.Sin(angle) + 0.18*math.Sin(2*angle+v)
			}
			return f.colors.paint(ink, pos, shadow, true), true
		}
		if f.loop == Rainbow {
			r, g, b = 172+83*math.Cos(angle), 172+83*math.Cos(angle-2*math.Pi/3), 172+83*math.Cos(angle+2*math.Pi/3)
		} else {
			r, g, b = 115+60*math.Sin(angle), 188+64*math.Cos(angle), 225+30*math.Sin(2*angle)
		}
	}
	if shadow {
		r, g, b = r*0.55, g*0.55, b*0.55
	}
	return theme.Join(ink, theme.RGB(uint8(r), uint8(g), uint8(b))), true
}

// Positive amounts shade toward the background, negative toward a highlight.
func (f Frame) tint(ink theme.Style, amount float64) theme.Style {
	if amount == 0 {
		return ink
	}
	r, g, b, ok := ink.ForegroundRGB()
	if !ok {
		switch {
		case amount > 0.25:
			return theme.Join(ink, theme.Dim)
		case amount < -0.25:
			return theme.Join(ink, theme.Bold)
		}
		return ink
	}
	bg := f.bg
	if r, g, b, ok := ink.BackgroundRGB(); ok {
		bg = motion.RGB{R: r, G: g, B: b}
	}
	if amount < 0 {
		if 299*int(bg.R)+587*int(bg.G)+114*int(bg.B) < 128000 {
			bg = motion.RGB{R: 255, G: 255, B: 255}
		} else {
			bg = motion.RGB{}
		}
	}
	mix := func(c, target uint8) uint8 {
		return uint8(math.Round(float64(c) + (float64(target)-float64(c))*math.Abs(amount)))
	}
	return theme.Join(ink, theme.RGB(mix(r, bg.R), mix(g, bg.G), mix(b, bg.B)))
}
