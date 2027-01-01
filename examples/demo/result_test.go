package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
)

func TestResultActions(t *testing.T) {
	var out strings.Builder
	attempts := 0
	ask := func() (string, error) {
		attempts++
		return []string{"2h", "2d 4h"}[attempts-1], nil
	}
	err := showAnswer(&out, ask, func() (bool, error) {
		if attempts == 1 {
			if out.String() != "2h\n" {
				t.Fatal("result missing before retry")
			}
			return true, nil
		}
		return false, errDemoMenu
	})
	if !errors.Is(err, errDemoMenu) || out.String() != "2h\n2d 4h\n" {
		t.Fatalf("%v: %q", err, out.String())
	}

	out.Reset()
	err = showAnswer(&out, func() (string, error) { return "unused", pick.ErrBack }, func() (bool, error) {
		t.Fatal("asked to retry a canceled prompt")
		return false, nil
	})
	if !errors.Is(err, pick.ErrBack) || out.Len() != 0 {
		t.Fatalf("%v: %q", err, out.String())
	}
}

func TestRedirectedDemoResult(t *testing.T) {
	var out strings.Builder
	cmd := newAgeCommand()
	cmd.SetOut(&out)
	scheme := theme.SchemeNexus
	if err := runResultDemo(cmd, &scheme, func() (string, error) { return "2h", nil }); err != nil || out.String() != "2h\n" {
		t.Fatalf("%v: %q", err, out.String())
	}
}

func TestWalkInputsRetry(t *testing.T) {
	var out strings.Builder
	attempts := 0
	steps := []inputStep{
		{"Project", func(string) (string, error) {
			attempts++
			return []string{"Atlas", "Beacon"}[attempts-1], nil
		}},
		{"Notes", func(string) (string, error) { return "one\ntwo", nil }},
	}
	var actions []string
	summary, err := walkInputs(&out, steps, func(advance string) resultAction {
		return func() (bool, error) {
			actions = append(actions, advance)
			return len(actions) == 1, nil
		}
	})
	if err != nil || strings.Join(actions, ",") != "Next,Next,Summary" || out.String() != "Project  Atlas\nProject  Beacon\nNotes  one two\n" {
		t.Fatalf("%v: %v %q", err, actions, out.String())
	}
	if strings.Contains(summary, "Atlas") || !strings.Contains(summary, "Beacon") || !strings.Contains(summary, "one two") {
		t.Fatal(summary)
	}
}
