package live

import (
	"io"
	"os"
	"runtime"
	"strings"

	"github.com/mittwald/cli-kit/term"
)

// SameTerminal reports whether a and b are known to share a terminal.
func SameTerminal(a, b io.Writer) bool {
	first, ok := terminalID(innermost(a))
	if !ok {
		return false
	}
	second, ok := terminalID(innermost(b))
	return ok && first == second
}

// Interactive reports whether w is a foreground terminal outside a CI job.
// Check the input separately with term.IsTerminal before asking a question.
// A plain terminal is still suitable for questions.
func Interactive(w io.Writer) bool {
	return term.IsTerminal(w) && foreground(w) && !inCI()
}

func inCI() bool {
	for _, key := range []string{"CI", "CONTINUOUS_INTEGRATION", "GITHUB_ACTIONS", "GITLAB_CI", "BUILDKITE", "TF_BUILD", "JENKINS_URL"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
		case "", "false", "no", "off", "0":
		default:
			return true
		}
	}
	return false
}

// DisplayAllowed reports whether the environment permits automatic styling
// of a terminal. A client writing replies to its own terminal can use this
// even when the renderer itself only has pipes.
func DisplayAllowed() bool {
	return !inCI() && term.ColorAllowed() && os.Getenv("TERM") != "unknown" &&
		(runtime.GOOS == "windows" || os.Getenv("TERM") != "")
}

// CanAnimate reports whether w supports in-place updates. Forced color
// never enables cursor motion on a pipe, in CI or on a background terminal.
func CanAnimate(w io.Writer) bool {
	if !DisplayAllowed() || !term.CanAnimate(w) || !foreground(w) {
		return false
	}
	width, height := term.Size(w)
	return width != 1 && height != 1
}
