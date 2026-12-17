package tui

import (
	"time"

	"github.com/mittwald/cli-kit/spinner"
	"github.com/mittwald/cli-kit/theme"
)

// Spinner shows a looping animation followed by an optional label.
// The application's redraw loop drives it, with no goroutine per spinner.
type Spinner struct {
	animation spinner.Animation
	text      string
	style     theme.Style
	track     theme.Style
	app       *App
	active    bool
	stamp     time.Time
	elapsed   time.Duration
}

// NewSpinner starts the dots animation in the theme's accent color.
func NewSpinner(text string) *Spinner {
	return (&Spinner{active: true, stamp: time.Now()}).SetText(text)
}

// SetText changes the label. An empty label shows only the animation.
func (s *Spinner) SetText(text string) *Spinner { s.text = oneLine(text); return s }

// SetAnimation restarts with a built-in or custom animation.
func (s *Spinner) SetAnimation(a spinner.Animation) *Spinner {
	s.animation, s.elapsed, s.stamp = a, 0, time.Now()
	return s
}

// SetInterval changes the duration of a frame.
func (s *Spinner) SetInterval(d time.Duration) *Spinner {
	frame := int64(s.elapsed / s.Interval())
	s.animation = s.animation.WithInterval(d)
	s.elapsed = time.Duration(frame * int64(s.Interval()))
	return s
}

// SetCount changes the number of characters. Zero restores the default.
func (s *Spinner) SetCount(count int) *Spinner { s.animation = s.animation.WithCount(count); return s }

// SetFade switches color blending on or off.
func (s *Spinner) SetFade(on bool) *Spinner { s.animation = s.animation.WithFade(on); return s }

// SetPreset chooses a named palette and clears explicit color overrides.
func (s *Spinner) SetPreset(p spinner.Preset) *Spinner {
	s.style, s.track = "", ""
	s.animation = s.animation.WithPreset(p)
	return s
}

// SetColors sets a solid color or a sequence of colors. Pass no colors
// to restore the current theme's defaults.
func (s *Spinner) SetColors(colors ...theme.Style) *Spinner {
	s.style, s.track = "", ""
	s.animation = s.animation.WithColors(colors...)
	return s
}

// SetStyle colors the whole frame or, with SetTrackStyle, its highlight.
func (s *Spinner) SetStyle(style theme.Style) *Spinner { s.style = style; return s }

// SetTrackStyle colors the track of a marked animation such as Bounce.
// An empty style removes the track color override.
func (s *Spinner) SetTrackStyle(style theme.Style) *Spinner { s.track = style; return s }

// SetActive pauses or resumes the animation at the frame on screen.
func (s *Spinner) SetActive(active bool) *Spinner {
	if s.active != active {
		s.active, s.stamp = active, time.Now()
	}
	return s
}

// Attach follows the application's theme and idle pause.
func (s *Spinner) Attach(a *App) { s.app = a }

// Animating reports whether the spinner needs another frame.
func (s *Spinner) Animating() bool {
	return s.active && (s.app == nil || !s.app.Resting())
}

// Interval is how often the application should redraw this spinner.
func (s *Spinner) Interval() time.Duration { return s.animation.Interval() }

// Line returns the current frame and label for use in other widgets.
// Use App.Watch to keep it moving when the spinner itself is off screen.
func (s *Spinner) Line() Line {
	now := time.Now()
	if s.Animating() {
		s.elapsed += now.Sub(s.stamp)
	}
	s.stamp = now
	var p spinner.Palette
	if s.app != nil {
		p = s.app.Theme().SpinnerPalette()
	} else {
		p = DefaultTheme().SpinnerPalette()
	}
	line := spinnerLine(s.animation.WithStyles(s.style, s.track, p), s.elapsed, p)
	if s.text != "" {
		line = append(line, Span{Text: " " + s.text})
	}
	return line
}

// SpinnerPalette supplies the same colors to inline and full-screen spinners.
func (th Theme) SpinnerPalette() spinner.Palette {
	return spinner.Palette{Accent: th.Accent, Muted: th.Muted, Info: th.Info, Success: th.Success, Warning: th.Warning}
}

func spinnerLine(animation spinner.Animation, elapsed time.Duration, p spinner.Palette) Line {
	var line Line
	for part, style := range animation.StyledFrame(elapsed, p) {
		line = append(line, Span{Text: part, Style: style})
	}
	return line
}

// Draw shows the current frame and label.
func (s *Spinner) Draw(c Canvas) {
	s.app = c.App()
	c.Line(0, 0, TruncateLine(s.Line(), c.Width()))
}

// Size reserves the widest frame and the label on a single row.
func (s *Spinner) Size(width, _ int) (int, int) {
	w := s.animation.Width()
	if s.text != "" {
		w += 1 + textWidth(s.text)
	}
	return min(width, w), 1
}
