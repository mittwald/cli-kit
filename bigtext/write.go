package bigtext

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/rivo/uniseg"

	"github.com/mittwald/cli-kit/live"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

var outline = regexp.MustCompile(`[╗╚╔╝║═]+`)

// Write prints a heading with a separate color for the shadow of Banner.
// Empty styles use the active theme's accent and muted text. A width of
// zero uses the terminal width when known. Pipes get plain rows under
// automatic color selection.
func Write(w io.Writer, text string, opts Options, face, shadow theme.Style) error {
	if opts.Width == 0 {
		opts.Width = term.Columns(w, 0)
	}
	face, shadow = styles(w, face, shadow)
	rows := Render(text, opts)
	for _, row := range rows {
		line := face.Paint(row)
		if len(rows) == BannerHeight {
			line = shadow.PaintMatches(line, outline)
		}
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	return nil
}

func styles(w io.Writer, face, shadow theme.Style) (theme.Style, theme.Style) {
	th := theme.Active()
	if face == "" {
		face = th.Accent
	}
	if shadow == "" {
		shadow = th.Muted
	}
	return face.For(w), shadow.For(w)
}

// Play draws the intro once and runs the loop until ctx is done. It leaves
// the complete static heading on screen. Cancellation ends playback normally.
// Pipes and terminals without animation receive one static heading.
func (a Animation) Play(ctx context.Context, w io.Writer, text string, opts Options, face, shadow theme.Style) error {
	if !a.Animating(0) || !term.CanAnimate(w) || ctx.Err() != nil {
		if !a.HasColors() || !term.Colored(w) {
			return Write(w, text, opts, face, shadow)
		}
		if opts.Width == 0 {
			opts.Width = term.Columns(w, 0)
		}
		rows := Render(text, opts)
		face, shadow = styles(w, face, shadow)
		a.Intro, a.Loop = None, None
		frame := a.Frame(0, term.VisibleWidth(strings.Join(rows, "\n")), len(rows))
		for _, row := range frame.lines(rows, face, shadow) {
			if _, err := fmt.Fprintln(w, row); err != nil {
				return err
			}
		}
		return nil
	}
	face, shadow = styles(w, face, shadow)
	block := live.New(w)
	cursor := live.NewCursor(w)
	cursor.Hide()
	defer cursor.Show()
	draw := func(lines []string) error {
		cursor.Lock()
		defer cursor.Unlock()
		return block.Draw(lines)
	}
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	start := time.Now()
	var rows []string
	var layout Options
	var width int
	for {
		cols, height := term.Size(w)
		fit := opts
		if cols > 0 && (fit.Width <= 0 || fit.Width > cols) {
			fit.Width = cols
		}
		if height > 0 && (fit.Height <= 0 || fit.Height >= height) {
			fit.Height = max(1, height-1)
		}
		if rows == nil || layout != fit {
			layout = fit
			rows = Render(text, fit)
			if len(rows) == 0 {
				return nil
			}
			width = term.VisibleWidth(strings.Join(rows, "\n"))
		}
		if ctx.Err() != nil || height == 1 {
			a.Intro, a.Loop = None, None
		}
		frame := a.Frame(time.Since(start), width, len(rows))
		if err := draw(frame.lines(rows, face, shadow)); err != nil || !frame.Active() {
			return err
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func (f Frame) lines(rows []string, face, shadow theme.Style) []string {
	lines := make([]string, len(rows))
	trueColor := term.TrueColor()
	for y, row := range rows {
		var line strings.Builder
		var current theme.Style
		x := 0
		gs := uniseg.NewGraphemes(row)
		for gs.Next() {
			ch := gs.Str()
			shaded := len(rows) == BannerHeight && ch != "█" && ch != " "
			ink := face
			if shaded {
				ink = shadow
			}
			color, visible := f.Cell(x, y, ink, shaded)
			if !visible {
				ch, color = strings.Repeat(" ", gs.Width()), ""
			}
			if color != current {
				if current != "" {
					line.WriteString(theme.Reset)
				}
				line.WriteString(color.Sequence())
				current = color
			}
			line.WriteString(ch)
			x += gs.Width()
		}
		if current != "" {
			line.WriteString(theme.Reset)
		}
		lines[y] = line.String()
		if !trueColor {
			lines[y] = term.Sanitize(lines[y])
		}
	}
	return lines
}
