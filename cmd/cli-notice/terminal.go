package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/mittwald/cli-kit/live"
	"github.com/mittwald/cli-kit/notice"
	"github.com/mittwald/cli-kit/term"
)

var errNegative = errors.New("terminal test was false")

func terminal(probe, color string, in io.Reader, out, stderr io.Writer) error {
	previous := term.CurrentColorMode()
	defer term.SetColorMode(previous)
	mode, err := term.ParseColorMode(color)
	if err != nil {
		mode = term.ColorNever
	}
	term.SetColorMode(mode)
	var ok bool
	switch probe {
	case "stdin":
		ok = term.IsTerminal(in)
	case "input":
		if tty, valid := in.(io.Writer); valid {
			ok = live.Interactive(tty)
		}
	case "stdout":
		ok = live.Interactive(out)
	case "stderr":
		ok = live.Interactive(stderr)
	case "controls":
		ok = live.Interactive(stderr) && term.Controls(stderr)
	case "interactive":
		ok = term.IsTerminal(in) && live.Interactive(out)
	case "pretty":
		ok = term.IsTerminal(in) && live.Interactive(out) && live.CanAnimate(stderr)
	case "color":
		ok = live.CanAnimate(out)
	case "animate":
		ok = live.CanAnimate(stderr)
	default:
		return errors.New("invalid terminal mode, see --help")
	}
	if !ok {
		return errNegative
	}
	return nil
}

// Share one pipe so stdout and stderr stay ordered. A failed command
// closes it with its exit error, which leaves the window in place.
func runCommand(p *notice.Printer, opts notice.RollOptions, in io.Reader, args []string) error {
	// Ctrl-C goes to the whole foreground process group. Let the command
	// handle its own interrupt and keep draining any cleanup diagnostics.
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	defer signal.Stop(interrupt)
	reader, writer := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // Explicit command after --, passed as argv without a shell.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, writer, writer
	cmd.WaitDelay = 2 * time.Second
	done := make(chan error, 1)
	go func() {
		err := cmd.Run()
		// A successful child may leave a daemon holding the pipe open.
		// Report the command's status once the drain deadline expires.
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil
		}
		_ = writer.CloseWithError(err)
		done <- err
	}()
	err := p.Roll(reader, opts)
	cancel()
	_ = reader.Close()
	child := <-done
	if err != nil {
		return err
	}
	return child
}

func silentStatus(err error) (int, bool) {
	if errors.Is(err, errNegative) {
		return 1, true
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		if status, valid := exit.Sys().(syscall.WaitStatus); valid && status.Signaled() {
			return 128 + int(status.Signal()), true
		}
		return max(1, exit.ExitCode()), true
	}
	return 0, false
}
