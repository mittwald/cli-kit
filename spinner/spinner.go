package spinner

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/mittwald/cli-kit/live"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Options configures an inline spinner. Palette defaults to the active
// theme. Style alone overrides the whole animation with a single color.
// Add TrackStyle for a second color.
type Options struct {
	Animation         Animation
	Palette           *Palette
	Style, TrackStyle theme.Style
}

// Spinner owns one terminal line until Stop or Finish returns. Its methods
// are safe for concurrent use. Keep other output off that terminal meanwhile.
type Spinner struct {
	out  io.Writer
	once sync.Once
	stop chan struct{}
	done chan struct{}
	mu   sync.Mutex
	text string
}

// Start draws a spinner immediately and animates it until Stop or Finish.
// Defer Stop to restore the cursor on early returns. On a pipe, file or
// terminal without animation only the final message from Finish is written.
func Start(w io.Writer, text string, opts Options) *Spinner {
	return start(w, text, opts, term.CanAnimate(w))
}

func start(w io.Writer, text string, opts Options, animate bool) *Spinner {
	s := &Spinner{out: w}
	if !animate {
		return s
	}
	s.stop, s.done = make(chan struct{}), make(chan struct{})
	s.SetText(text)
	th := theme.Active()
	palette := Palette{Accent: th.Accent, Muted: th.Muted, Info: th.Info, Success: th.Success, Warning: th.Warning}
	if opts.Palette != nil {
		palette = *opts.Palette
	}
	animation := opts.Animation.WithStyles(opts.Style, opts.TrackStyle, palette)
	cursor := live.NewCursor(w)
	write := func(line string) {
		cursor.Lock()
		defer cursor.Unlock()
		fmt.Fprint(w, "\r\x1b[2K", line)
	}
	draw := func(elapsed time.Duration) {
		s.mu.Lock()
		label := s.text
		s.mu.Unlock()
		var frame strings.Builder
		for part, style := range animation.DisplayFrame(elapsed, palette) {
			frame.WriteString(style.Paint(part))
		}
		line := frame.String()
		if !term.TrueColor() {
			line = term.Sanitize(line)
		}
		if label != "" {
			line += " " + label
		}
		write(term.Truncate(line, max(1, term.Columns(w, 80)-1)))
	}
	cursor.Hide()
	started := time.Now()
	draw(0)
	go func() {
		defer close(s.done)
		defer cursor.Show()
		ticker := time.NewTicker(opts.Animation.RefreshInterval())
		defer ticker.Stop()
		for {
			select {
			case <-s.stop:
				write("")
				return
			case now := <-ticker.C:
				draw(now.Sub(started))
			}
		}
	}()
	return s
}

// SetText changes the label on the next frame.
func (s *Spinner) SetText(text string) {
	s.mu.Lock()
	s.text = term.PlainLine(text)
	s.mu.Unlock()
}

// Stop clears the line and restores the cursor. Repeated calls do nothing.
func (s *Spinner) Stop() { s.Finish("") }

// Finish stops the animation and writes a nonempty result on its own line.
// Only the first call to Finish or Stop takes effect.
func (s *Spinner) Finish(result string) {
	s.once.Do(func() {
		if s.stop != nil {
			close(s.stop)
			<-s.done
		}
		if text := term.PlainLine(result); text != "" {
			fmt.Fprintln(s.out, text)
		}
	})
}
