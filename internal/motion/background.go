package motion

import (
	"os"
	"strconv"
	"strings"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// RGB is a fade target in 8-bit sRGB.
type RGB struct{ R, G, B uint8 }

// Background resolves an explicit surface or falls back to COLORFGBG.
// Output-only renderers must not take over the caller's terminal input.
func Background(style theme.Style) RGB {
	if r, g, b, ok := style.BackgroundRGB(); ok {
		return RGB{r, g, b}
	}
	s := os.Getenv("COLORFGBG")
	n, err := strconv.ParseUint(strings.TrimSpace(s[strings.LastIndexByte(s, ';')+1:]), 10, 8)
	if err != nil {
		return RGB{}
	}
	if r, g, b, ok := term.PaletteRGB(uint8(n)); ok {
		return RGB{r, g, b}
	}
	// The first 16 entries are configurable. Approximate them with
	// the standard ANSI colors when the terminal gives only an index.
	return [...]RGB{
		{}, {128, 0, 0}, {0, 128, 0}, {128, 128, 0}, {0, 0, 128}, {128, 0, 128}, {0, 128, 128}, {192, 192, 192},
		{128, 128, 128}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {0, 0, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255},
	}[n]
}
