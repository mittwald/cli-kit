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
	dots pattern = iota
	repeat
	orbit
	bars
	wave
	bounce
	scan
	squares
	slants
	arrows
)

// Animation is a sequence of fixed-width frames. Its zero value uses Dots.
// The With methods return copies, leaving the original animation unchanged.
type Animation struct {
	frames     []string
	marker     string
	interval   time.Duration
	pattern    pattern
	width      int
	count      int
	preset     Preset
	colors     []theme.Style
	fade       bool
	background theme.Style
}

// New copies the frames, removes terminal escapes and pads them to the
// widest frame so a label beside them stays put. An empty list uses Dots.
func New(interval time.Duration, frames ...string) Animation {
	if len(frames) == 0 {
		return Animation{interval: interval}
	}
	a := Animation{interval: interval, pattern: repeat, frames: make([]string, len(frames))}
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

// WithCount sets the character count. Dots and Orbit stagger their glyphs.
// Custom animations repeat the whole frame. Bars and Wave use at least
// two cells, Bounce and Scan at least three. Scrolling animations reserve
// at least one unlit cell. A nonpositive count restores the preset size.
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

// WithFade blends colors and fades cells away from the moving highlight.
func (a Animation) WithFade(on bool) Animation { a.fade = on; return a }

// WithBackground sets the surface that fades approach without painting
// it. Pass a background style such as theme.BgRGB, or "" for detection.
func (a Animation) WithBackground(style theme.Style) Animation {
	a.background = style
	return a
}

// Fading reports whether the animation uses per-cell fading.
func (a Animation) Fading() bool { return a.fade && a.preset != Plain }

// NeedsBackground reports whether a renderer should supply its surface color.
func (a Animation) NeedsBackground() bool {
	if !a.Fading() || a.background != "" {
		return false
	}
	for _, style := range a.colors {
		if _, _, _, ok := style.BackgroundRGB(); !ok {
			return true
		}
	}
	return len(a.colors) == 0
}

// Width is the number of terminal cells reserved for each frame.
func (a Animation) Width() int {
	switch a.pattern {
	case dots, orbit:
		return max(1, a.count)
	case repeat:
		return a.width * max(1, a.count)
	}
	if a.count == 0 {
		return a.width
	}
	switch a.pattern {
	case bounce, scan, squares:
		return max(3, a.count)
	case slants, arrows:
		return max(4, a.count)
	}
	return max(2, a.count)
}

// RefreshInterval is the redraw cadence. Multiple Dots or Orbit glyphs
// take turns advancing within one frame interval, in up to three groups.
func (a Animation) RefreshInterval() time.Duration {
	if (a.pattern == dots || a.pattern == orbit) && a.count > 1 {
		return max(1, a.Interval()/time.Duration(min(3, a.count)))
	}
	return a.Interval()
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
	barLevels  = []rune("▁▂▃▄▅▆▇█")
	waveCycle  = []rune("⠁⠂⠄⡀⢀⠠⠐⠈")
	scanLevels = []rune("█▓▒░")
)

// Each column follows its own rhythm of sharp attacks and slower decays.
// Offset later groups so wide equalizers don't repeat the same peaks.
var rhythms = [...]string{
	"1864323286532432",
	"3254321764216543",
	"5438643232176432",
	"7536432185432143",
	"5423765421438653",
	"3642135427643212",
	"2176532431864321",
	"4321653186432542",
}

func (a Animation) barHeight(elapsed time.Duration, column int) int {
	rhythm := rhythms[column%len(rhythms)]
	offset := column / len(rhythms) * 5
	return int(rhythm[(a.tick(elapsed, len(rhythm))+offset)%len(rhythm)] - '1')
}

// The three horizontal windows follow the examples in
// https://github.com/sorinirimies/tui-spinner/blob/main/examples/spinner.rs.
func (a Animation) window() (on, off rune, lit int) {
	switch a.pattern {
	case squares:
		return '■', '□', 2
	case slants:
		return '▰', '▱', 3
	default:
		return '▶', '▷', 3
	}
}

// Frame returns the plain frame at elapsed time since the animation started.
func (a Animation) Frame(elapsed time.Duration) string {
	switch a.pattern {
	case bars:
		row := make([]rune, a.Width())
		for i := range row {
			row[i] = barLevels[a.barHeight(elapsed, i)]
		}
		return string(row)
	case wave:
		start := a.tick(elapsed, len(waveCycle))
		row := make([]rune, a.Width())
		for i := range row {
			row[i] = waveCycle[(start+i)%len(waveCycle)]
		}
		return string(row)
	case squares, slants, arrows:
		on, off, lit := a.window()
		row := make([]rune, a.Width())
		start := a.tick(elapsed, len(row))
		for i := range row {
			row[i] = off
			if (i-start+len(row))%len(row) < lit {
				row[i] = on
			}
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
	case repeat:
		return strings.Repeat(a.frames[a.tick(elapsed, len(a.frames))], max(1, a.count))
	default:
		frames := a.frames
		if len(frames) == 0 {
			frames = Dots.frames
		}
		tick := a.tick(elapsed, len(frames))
		if a.count <= 1 {
			return frames[tick]
		}
		// Scramble the starting angles so this reads as independent
		// spinners rather than a wave moving through the row.
		angles := [...]int{0, 6, 3, 5, 8, 2, 7, 1, 4, 9}
		groups := min(3, a.count)
		phase := int(max(0, elapsed) % a.Interval() / a.RefreshInterval())
		var row strings.Builder
		for i := range a.count {
			idx := tick + angles[i%len(angles)] + i/len(angles)
			if i%groups+phase >= groups {
				idx++
			}
			row.WriteString(frames[idx%len(frames)])
		}
		return row.String()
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
	Dots    = Animation{pattern: dots, interval: 100 * time.Millisecond, frames: []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}}
	Orbit   = Animation{pattern: orbit, frames: []string{"◜", "◝", "◞", "◟"}, interval: 110 * time.Millisecond}
	Bars    = Animation{pattern: bars, width: 3, interval: 90 * time.Millisecond}
	Wave    = Animation{pattern: wave, width: 4, interval: 85 * time.Millisecond}
	Bounce  = Animation{pattern: bounce, width: 5, interval: 95 * time.Millisecond, marker: "●"}
	Scan    = Animation{pattern: scan, width: 5, interval: 80 * time.Millisecond}
	Squares = Animation{pattern: squares, width: 4, interval: 100 * time.Millisecond}
	Slants  = Animation{pattern: slants, width: 5, interval: 65 * time.Millisecond}
	Arrows  = Animation{pattern: arrows, width: 6, interval: 35 * time.Millisecond}
)
