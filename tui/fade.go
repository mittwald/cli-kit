package tui

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/mittwald/cli-kit/theme"
)

// Query once through the app's normal input loop. An unsupported OSC 11
// never blocks a draw or starts a competing reader on the terminal.
const backgroundQuery = "\x1b]11;?\x1b\\"

type fadeSurface struct {
	needed, asked bool
	color         theme.Style
}

func (a *App) fadeBackground(surface theme.Style) theme.Style {
	if bg := background(surface); bg != "" {
		return bg
	}
	if a == nil {
		return ""
	}
	a.fade.needed = true
	return a.fade.color
}

// reply consumes an OSC 11 response terminated by BEL or ST. A negative
// count means ordinary keyboard input, zero means a split response.
func (f *fadeSurface) reply(data []byte, more bool) int {
	const prefix = "\x1b]11;"
	if len(data) < len(prefix) {
		if more && len(data) > 1 && bytes.HasPrefix([]byte(prefix), data) {
			return 0
		}
		return -1
	}
	if !bytes.HasPrefix(data, []byte(prefix)) {
		return -1
	}
	end := bytes.IndexAny(data[len(prefix):], "\a\x1b")
	if end < 0 {
		if more && len(data) < 64 {
			return 0
		}
		return len(data)
	}
	end += len(prefix)
	n := end + 1
	if data[end] == '\x1b' {
		if n == len(data) && more {
			return 0
		}
		if n < len(data) && data[n] == '\\' {
			n++
		} else {
			return end
		}
	}
	if color, ok := parseBackground(string(data[len(prefix):end])); ok {
		f.color = color
	}
	return n
}

func parseBackground(s string) (theme.Style, bool) {
	s, ok := strings.CutPrefix(s, "rgb:")
	channels := strings.Split(s, "/")
	if !ok || len(channels) != 3 {
		return "", false
	}
	var rgb [3]uint8
	for i, part := range channels {
		if len(part) < 1 || len(part) > 4 {
			return "", false
		}
		n, err := strconv.ParseUint(part, 16, 16)
		if err != nil {
			return "", false
		}
		maximum := uint64(1)<<(4*len(part)) - 1
		rgb[i] = uint8(min(255, (255*n+maximum/2)/maximum))
	}
	return theme.BgRGB(rgb[0], rgb[1], rgb[2]), true
}
