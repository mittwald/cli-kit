package notice

import (
	"bytes"
	"io"
	"slices"
	"strings"

	"github.com/mittwald/cli-kit/live"
	"github.com/mittwald/cli-kit/redact"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// RollOptions controls a live tail of a command's output.
type RollOptions struct {
	// Lines is the maximum number of rows to display (default 10, limit 1000).
	Lines int
	// Indent adds spaces before the muted "+ " prefix (0 to 128).
	Indent int
	// Clear erases the window on clean EOF. A read error leaves it visible.
	Clear bool
	// Log receives each complete line, plain and without a prefix, even
	// when it has already scrolled away. It must be a separate destination.
	Log io.Writer
}

func (p *Printer) colored() bool {
	if term.CurrentColorMode() == term.ColorAuto {
		return live.CanAnimate(p.options.Writer)
	}
	return term.Colored(p.options.Writer)
}

// Roll displays input in a rolling window on an interactive terminal and
// writes every line in order elsewhere. It is independent of Debug and
// always strips terminal controls, even with KeepEscapes. The printer owns
// the display until Roll returns. Do not write to it from the input reader.
func (p *Printer) Roll(input io.Reader, options RollOptions) error {
	r := &rolling{out: p.options.Writer, opts: options, redact: !p.options.NoRedact}
	if options.Lines < 1 {
		r.opts.Lines = 10
	}
	r.opts.Lines = min(1000, r.opts.Lines)
	r.prefix = strings.Repeat(" ", min(128, max(0, options.Indent))) + "+ "
	if live.CanAnimate(r.out) {
		if options.Log != nil && live.SameTerminal(r.out, options.Log) {
			r.opts.Log = nil
		}
		r.block = live.New(r.out)
		r.style = adapt(p.palette().Levels[LevelDebug].Label, term.TrueColor())
	}
	var err error
	draw := func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		_, err = io.Copy(r, input)
		if r.failed {
			return
		}
		if len(r.line) > 0 || r.overflow {
			err = firstError(err, r.finish())
		}
		if r.block != nil {
			if err == nil && options.Clear {
				err = r.block.Clear()
			} else {
				err = firstError(err, r.draw())
			}
		}
	}
	if p.options.Around != nil {
		p.options.Around(draw)
	} else {
		draw()
	}
	return err
}

// Roll calls the active printer's [Printer.Roll].
func Roll(input io.Reader, options RollOptions) error {
	return Active().Roll(input, options)
}

// RollFrame formats the last rows of a complete snapshot for a picker or
// dashboard that owns its own cursor. The caller clips the returned lines
// to its available width and redraws them. Clear and Log are ignored.
func (p *Printer) RollFrame(text string, options RollOptions) []string {
	text = term.Plain(text)
	if !p.options.NoRedact {
		text = redact.Patterns(text)
	}
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if options.Lines <= 0 {
		options.Lines = 10
	}
	lines = lines[max(0, len(lines)-min(1000, options.Lines)):]
	var style theme.Style
	if p.colored() {
		style = adapt(p.palette().Levels[LevelDebug].Label, term.TrueColor())
	}
	return rollFrame(lines, strings.Repeat(" ", min(128, max(0, options.Indent)))+"+ ", style, 0)
}

func firstError(first, next error) error {
	if first != nil {
		return first
	}
	return next
}

type rolling struct {
	out                                    io.Writer
	opts                                   RollOptions
	block                                  *live.Live
	prefix                                 string
	style                                  theme.Style
	redact                                 bool
	tail                                   []string
	line                                   []byte
	context                                string
	preview                                string
	replace, overflow, failed, lostContext bool
}

func (r *rolling) clean(commit bool) string {
	if r.lostContext {
		return redact.Marker
	}
	if r.overflow {
		// The discarded part may itself open a multiline assignment.
		if commit && r.redact {
			r.lostContext = true
		}
		return "[line exceeds 1 MiB]"
	}
	line := term.Plain(string(r.line))
	if !r.redact {
		return line
	}
	// A YAML block, JSON assignment or bearer value may continue on
	// later lines. Keep context only while it would redact a following
	// indented value. A partial redraw must never advance that context.
	text := r.context + line
	plain := redact.Patterns(text)
	result := plain
	if r.context != "" {
		var ok bool
		result, ok = strings.CutPrefix(plain, redact.Patterns(strings.TrimSuffix(r.context, "\n"))+"\n")
		if !ok {
			result = redact.Marker
		}
	}
	if commit {
		r.context = ""
		if strings.ContainsAny(text, ":=") || strings.HasSuffix(strings.ToLower(strings.TrimSpace(text)), "bearer") {
			// Probe a possible continuation using the same redaction rules
			// as ordinary notices. Do not retain an unbounded credential.
			// A numeric probe can be a JSON value, a YAML scalar or
			// a bearer token. Indent beyond any nested YAML key.
			indent := 1
			for row := range strings.SplitSeq(text, "\n") {
				indent = max(indent, len(row)-len(strings.TrimLeft(row, " -\t"))+1)
			}
			probe := "\n" + strings.Repeat(" ", indent) + "123456789"
			if !strings.HasSuffix(redact.Patterns(text+probe), probe) {
				if len(text) > 65536 {
					// The value may be an unclosed string or composite.
					// Fail closed for the rest of this stream.
					r.lostContext = true
				} else {
					r.context = text + "\n"
				}
			}
		}
		// JSON members may start on a new line. Preserve just the
		// preceding delimiter across whitespace, so a value at the
		// same indentation as its key is still recognized as JSON.
		if r.context == "" {
			trimmed := strings.TrimSpace(text)
			if strings.HasSuffix(trimmed, "{") || strings.HasSuffix(trimmed, ",") {
				r.context = trimmed[len(trimmed)-1:] + "\n"
			}
		}
	}
	return result
}

// Keep logical lines until drawing, so resizing can recover clipped text.
func (r *rolling) finish() error {
	s := r.clean(true)
	r.line = r.line[:0]
	r.overflow = false
	if r.opts.Log != nil {
		if _, err := io.WriteString(r.opts.Log, s+"\n"); err != nil {
			return err
		}
	}
	if r.block == nil {
		return r.plain(s, true)
	}
	if r.replace && len(r.tail) > 0 {
		r.tail = r.tail[:len(r.tail)-1]
	}
	if len(r.tail) >= r.opts.Lines {
		r.tail = r.tail[1:]
	}
	r.tail = append(r.tail, s)
	return nil
}

// Process CR progress updates and CRLF, including across reads. Draw once
// per batch, including incomplete prompts that are waiting for an answer.
func (r *rolling) Write(b []byte) (int, error) {
	n := len(b)
	for len(b) > 0 {
		i := bytes.IndexAny(b, "\r\n")
		if i < 0 {
			i = len(b)
		}
		if len(r.line)+i > 1<<20 {
			r.overflow = true
		} else if !r.overflow {
			r.line = append(r.line, b[:i]...)
		}
		if i == len(b) {
			break
		}
		// A terminal reset between CR and LF still ends the same row.
		// Wait for the delimiter so a split escape is stripped as a unit.
		if r.replace && b[i] == '\n' && !r.overflow && term.Plain(string(r.line)) == "" {
			r.line = r.line[:0]
		} else if err := r.finish(); err != nil {
			r.failed = true
			return n - len(b) + i, err
		}
		r.replace = b[i] == '\r'
		b = b[i+1:]
	}
	var err error
	if r.block != nil {
		err = r.draw()
	} else if r.prompt() {
		err = r.plain(r.clean(false), false)
	}
	if err != nil {
		r.failed = true
		return n, err
	}
	return n, nil
}

// Plain streams cannot erase text. Write only the extension of a prompt
// already shown, or start a fresh line if its sanitized form changed.
func (r *rolling) plain(line string, complete bool) error {
	text := r.prefix + line
	suffix, ok := strings.CutPrefix(text, r.preview)
	if !ok {
		suffix = "\n" + text
	}
	r.preview = text
	if complete {
		suffix += "\n"
		r.preview = ""
	}
	_, err := io.WriteString(r.out, suffix)
	return err
}

func (r *rolling) prompt() bool {
	line := bytes.TrimRight(r.line, " \t")
	return len(line) > 0 && !r.overflow && strings.ContainsRune("?:>]", rune(line[len(line)-1]))
}

func (r *rolling) draw() error {
	lines := r.tail
	// Only preview a pending prompt. A partial read of an ordinary line
	// can end halfway through a credential, before it can be recognized.
	if r.prompt() {
		if r.replace && len(lines) > 0 {
			lines = lines[:len(lines)-1]
		}
		if len(lines) >= r.opts.Lines {
			lines = lines[1:]
		}
		// Do not overwrite the stored tail with a partial line.
		lines = append(slices.Clip(lines), r.clean(false))
	}
	return r.block.Draw(rollFrame(lines, r.prefix, r.style, term.Columns(r.out, 80)))
}

func rollFrame(lines []string, prefix string, style theme.Style, width int) []string {
	frame := make([]string, len(lines))
	for i, line := range lines {
		s := prefix + line
		if width > 0 {
			s = term.Truncate(s, width)
		}
		frame[i] = style.Paint(s)
	}
	return frame
}
