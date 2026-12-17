package bigtext

import (
	"fmt"
	"io"
	"regexp"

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
	th := theme.Active()
	if face == "" {
		face = th.Accent
	}
	if shadow == "" {
		shadow = th.Muted
	}
	face, shadow = face.For(w), shadow.For(w)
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
