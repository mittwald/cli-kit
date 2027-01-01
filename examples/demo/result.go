package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Unwind to the current gallery, or open one after a direct invocation.
var errDemoMenu = errors.New("return to demo menu")

type resultAction func() (retry bool, err error)

// A redirected command still prints one answer and exits. In the walkthrough
// the first button advances to the next question instead of repeating it.
func resultButtons(out io.Writer, scheme *theme.Scheme, advance string) resultAction {
	if !term.Controls(out) || !term.Interactive(os.Stdin, os.Stderr) {
		return nil
	}
	labels := []string{"Try again", "Demo menu"}
	if advance != "" {
		labels = append([]string{advance}, labels...)
	}
	return func() (bool, error) {
		i, err := pick.Buttons(os.Stdin, os.Stderr, pick.ButtonsOptions{Labels: labels, ThemeCycle: scheme})
		if err != nil {
			return false, err
		}
		if i == len(labels)-1 {
			return false, errDemoMenu
		}
		return i == len(labels)-2, nil
	}
}

// Show the returned value before opening the next prompt. Only successful
// answers offer another attempt. The caller decides how to present secrets.
func showAnswer(out io.Writer, ask func() (string, error), after resultAction) error {
	for {
		answer, err := ask()
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, answer); err != nil {
			return err
		}
		if after == nil {
			return nil
		}
		retry, err := after()
		if err != nil || !retry {
			return err
		}
	}
}

func runResultDemo(cmd *cobra.Command, scheme *theme.Scheme, ask func() (string, error)) error {
	out := cmd.OutOrStdout()
	err := showAnswer(out, ask, resultButtons(out, scheme, ""))
	if errors.Is(err, pick.ErrNotATerminal) {
		fmt.Fprintf(cmd.ErrOrStderr(), "demo: %s needs a terminal\n", cmd.Name())
		return nil
	}
	if errors.Is(err, pick.ErrAborted) {
		return nil
	}
	return err
}
