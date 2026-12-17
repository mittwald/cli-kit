package spinner

import (
	"slices"
	"strings"
	"time"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

type pattern uint8

const (
	repeat pattern = iota
	orbit
	bars
	wave
	bounce
	scan
)

// Animation is a sequence of fixed-width frames. Its zero value uses Dots.
// The With methods return copies, leaving the original animation unchanged.
type Animation struct {
	frames   []string
	marker   string
	interval time.Duration
	pattern  pattern
	width    int
	count    int
	preset   Preset
	colors   []theme.Style
	fade     bool
}

// New copies the frames, removes terminal escapes and pads them to the
// widest frame so a label beside them stays put. An empty list uses Dots.
func New(interval time.Duration, frames ...string) Animation {
	a := Animation{interval: interval, frames: make([]string, len(frames))}
	for i, frame := range frames {
		frame = strings.ReplaceAll(term.Plain(frame), "\n", " ")
		a.frames[i] = frame
		a.width = max(a.width, term.VisibleWidth(frame))
	}
	for i, frame := range a.frames {
		a.frames[i] = term.PadRight(frame, a.width)
	}
	return a
}

// WithInterval returns the same frames at a new pace. A nonpositive
// interval uses 100 milliseconds.
func (a Animation) WithInterval(d time.Duration) Animation {
	a.interval = d
	return a
}

// Interval is the time between frames.
func (a Animation) Interval() time.Duration {
	if a.interval <= 0 {
		return 100 * time.Millisecond
	}
	return a.interval
}

// WithCount sets the character count. Dots, Orbit and custom animations
// repeat the whole frame. Bars and Wave use at least two cells, Bounce
// and Scan at least three. A nonpositive count restores the preset size.
func (a Animation) WithCount(count int) Animation {
	a.count = max(count, 0)
	return a
}

// WithColors sets one solid color or a palette running from the moving
// highlight to the track. Pass a single empty style for plain text or
// no arguments to restore the theme colors.
func (a Animation) WithColors(colors ...theme.Style) Animation {
	a.colors, a.preset = slices.Clone(colors), Themed
	return a
}

// WithFade blends the highlight into the track as the animation moves.
func (a Animation) WithFade(on bool) Animation { a.fade = on; return a }

// Width is the number of terminal cells reserved for each frame.
func (a Animation) Width() int {
	if a.pattern == repeat || a.pattern == orbit {
		width := a.width
		if len(a.frames) == 0 {
			width = Dots.width
		}
		return width * max(1, a.count)
	}
	if a.count == 0 {
		return a.width
	}
	if a.pattern == bounce || a.pattern == scan {
		return max(3, a.count)
	}
	return max(2, a.count)
}

func (a Animation) tick(elapsed time.Duration, period int) int {
	return int(int64(max(0, elapsed)/a.Interval()) % int64(period))
}

func (a Animation) position(elapsed time.Duration) int {
	last := a.Width() - 1
	tick := a.tick(elapsed, 2*last)
	return min(tick, 2*last-tick)
}

var (
	barCycle   = []rune("▁▃▅▇▅▃")
	waveCycle  = []rune("⠁⠂⠄⡀⢀⠠⠐⠈")
	scanLevels = []rune("█▓▒░")
)

// Frame returns the plain frame at elapsed time since the animation started.
func (a Animation) Frame(elapsed time.Duration) string {
	switch a.pattern {
	case bars, wave:
		cycle := waveCycle
		if a.pattern == bars {
			cycle = barCycle
		}
		start := a.tick(elapsed, len(cycle))
		row := make([]rune, a.Width())
		for i := range row {
			row[i] = cycle[(start+i)%len(cycle)]
		}
		return string(row)
	case bounce:
		head := a.position(elapsed)
		return strings.Repeat("·", head) + "●" + strings.Repeat("·", a.Width()-head-1)
	case scan:
		head := a.position(elapsed)
		row := make([]rune, a.Width())
		for i := range row {
			row[i] = scanLevels[min(3, max(i-head, head-i))]
		}
		return string(row)
	default:
		frames := a.frames
		if len(frames) == 0 {
			frames = Dots.frames
		}
		return strings.Repeat(frames[a.tick(elapsed, len(frames))], max(1, a.count))
	}
}

// WithMarker colors the first occurrence of marker in each frame with
// the primary style and the surrounding text with the track style.
func (a Animation) WithMarker(marker string) Animation {
	a.marker = marker
	return a
}

// Parts splits the frame into the track before the marker, the marker,
// and the track after it. Without a marker the entire frame is primary.
func (a Animation) Parts(elapsed time.Duration) (before, primary, after string) {
	frame := a.Frame(elapsed)
	if a.marker != "" {
		if left, right, ok := strings.Cut(frame, a.marker); ok {
			return left, a.marker, right
		}
	}
	return "", frame, ""
}

// Built-in animations at their default widths and speeds.
var (
	Dots   = New(100*time.Millisecond, "⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏")
	Orbit  = Animation{pattern: orbit, frames: []string{"◜", "◝", "◞", "◟"}, interval: 110 * time.Millisecond, width: 1}
	Bars   = Animation{pattern: bars, width: 3, interval: 90 * time.Millisecond}
	Wave   = Animation{pattern: wave, width: 4, interval: 85 * time.Millisecond}
	Bounce = Animation{pattern: bounce, width: 5, interval: 95 * time.Millisecond, marker: "●"}
	Scan   = Animation{pattern: scan, width: 5, interval: 80 * time.Millisecond}
)
