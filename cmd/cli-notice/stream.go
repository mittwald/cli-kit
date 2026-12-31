package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/mittwald/cli-kit/live"
	"github.com/mittwald/cli-kit/notice"
	"github.com/mittwald/cli-kit/term"
)

// Each request is a sequence of NUL-terminated fields: level[:label], terminal
// flag, initial text, pairs of role and value, then an empty role. Limit
// the whole request as well as the number of values to render.
const (
	maxRequest = 1 << 20
	maxPairs   = 1024
)

func splitField(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return 0, nil, nil
}

// message reads the rest of the frame after the level field.
func message(in *bufio.Scanner) (bool, []any, error) {
	size := len(in.Bytes()) + 1
	next := func() (string, error) {
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return "", err
			}
			return "", io.ErrUnexpectedEOF
		}
		size += len(in.Bytes()) + 1
		if size > maxRequest {
			return "", errors.New("notice exceeds 1 MiB")
		}
		return in.Text(), nil
	}
	tty, err := next()
	if err != nil {
		return false, nil, err
	}
	if tty != "0" && tty != "1" {
		return false, nil, errors.New("invalid terminal flag")
	}
	text, err := next()
	if err != nil {
		return false, nil, err
	}
	args := []any{text}
	for {
		name, err := next()
		if err != nil {
			return false, nil, err
		}
		if name == "" {
			return tty == "1", args, nil
		}
		if len(args) > maxPairs {
			return false, nil, errors.New("too many notice values")
		}
		value, err := next()
		if err != nil {
			return false, nil, err
		}
		if name == "text" {
			args = append(args, value)
			continue
		}
		role := parseRole(name)
		if role.Name() == "" {
			return false, nil, errors.New("unknown notice role")
		}
		args = append(args, notice.Value(role, value))
	}
}

func serve(input io.Reader, output io.Writer, opts notice.Options, mode term.ColorMode) error {
	in := bufio.NewScanner(input)
	in.Buffer(nil, maxRequest)
	in.Split(splitField)
	var buf bytes.Buffer
	opts.Writer = &buf
	printer := notice.New(opts)
	if _, err := io.WriteString(output, "ready/1\x00"); err != nil {
		return err
	}
	for in.Scan() {
		name, label, _ := strings.Cut(in.Text(), ":")
		tty, args, err := message(in)
		if err != nil {
			return err
		}
		// The client writes to its current stderr, which can change between
		// messages. The buffer where we collect the result is never a terminal.
		paint := mode == term.ColorAlways || (mode == term.ColorAuto && tty && live.DisplayAllowed() &&
			(!term.IsTerminal(os.Stderr) || live.Interactive(os.Stderr)))
		// On Windows, enable virtual-terminal processing on the inherited
		// console before the client writes any ANSI escapes to it.
		if paint && term.ShouldColor(term.ColorAlways, os.Stderr) {
			term.SetColorMode(term.ColorAlways)
		} else {
			term.SetColorMode(term.ColorNever)
		}
		if name == "window" {
			message, ok := args[0].(string)
			if !ok || len(args) != 1 {
				return errors.New("window takes one plain text field")
			}
			for _, row := range printer.RollFrame(message, notice.RollOptions{Indent: 2}) {
				buf.WriteString(row)
				buf.WriteByte('\n')
			}
		} else if err := printMessage(printer, name, label, args); err != nil {
			return err
		}
		buf.WriteByte(0)
		if _, err := buf.WriteTo(output); err != nil {
			return err
		}
	}
	return in.Err()
}
