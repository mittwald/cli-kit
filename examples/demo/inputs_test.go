package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/pick"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestInputsDemo(t *testing.T) {
	h := tui.NewHeadless(newInputsApp(theme.SchemePastel), 80, 22)
	h.Type("New project")
	h.Press("enter", "space")
	h.Type("Quality")
	h.Press("space", "enter", "down", "enter", "down", "down", "enter")
	for _, text := range []string{"New project", "Design, Quality", "Tuesday, Wednesday, Thursday"} {
		if !strings.Contains(h.Screen(), text) {
			t.Fatalf("missing %q:\n%s", text, h.Screen())
		}
	}
	h.Press("f7", "f7", "f4")
	if !strings.Contains(h.Screen(), "New project") || strings.Contains(h.Screen(), "pastel") {
		t.Fatal(h.Screen())
	}
}

func TestInputPages(t *testing.T) {
	app := newInputsApp(theme.SchemeNexus)
	h := tui.NewHeadless(app, 80, 24)
	want := func(text string) {
		t.Helper()
		if !strings.Contains(h.Screen(), text) {
			t.Fatalf("missing %q:\n%s", text, h.Screen())
		}
	}
	h.Press("alt+4", "f2", "down", "enter", "enter", "tab")
	h.Type("dummy-password")
	if strings.Contains(h.Screen(), "dummy-password") {
		t.Fatal("password exposed")
	}
	h.Press("tab", "up", "tab", "up", "tab")
	h.Type("Quick note")
	want("1.50 vCPU")
	want("2d 4h")
	want("Quick note")
	h.Press("f8", "space", "tab", "space", "tab", "right", "space", "tab", "right", "space", "tab", "enter", "down", "enter")
	want("Research")
	want("High priority")
	want("Email, Chat")
	want("billable false")
	want("notify true")
	h.Press("f8", "f2")
	if app.Layers() != 1 {
		t.Fatal(h.Screen())
	}
	h.Press("esc", "tab", "tab", "tab")
	want("Date & time range")
	want("7 days")
	h.Press("f8", "tab", "space", "right", "space")
	if cal, ok := app.Focused().(*tui.Calendar); !ok || !cal.RangeLocked() {
		t.Fatal(h.Screen())
	}
	h.Press("f8", "f3", "f5", "enter", "up", "enter")
	want("08:38")
	h.Press("f5", "f8", "down", "tab", "enter")
	want("Save changes to worker?")
	h.Press("y")
	want("Save confirmed for worker")
	h.Press("f8")
	want("Type to filter")
	h.Press("alt+4")
	want("Quick note")
}

func TestInputsCompact(t *testing.T) {
	h := tui.NewHeadless(newInputsApp(theme.SchemePastel), 44, 12)
	h.Press("alt+4", "tab", "tab", "tab", "tab")
	h.Type("Notes here")
	if !strings.Contains(h.Screen(), "Notes here") {
		t.Fatal(h.Screen())
	}
	h.Press("alt+6")
	for _, name := range []string{"Date", "Time", "Date & time", "Date range", "Date range", "Time range", "Time range", "Date & time range", "Date & time range"} {
		if !strings.Contains(h.Screen(), name) {
			t.Fatalf("missing %s:\n%s", name, h.Screen())
		}
		h.Press("tab")
	}
}

func TestInlineInputTour(t *testing.T) {
	scheme := theme.SchemeNexus
	steps := inputSteps(nil, nil, &scheme)
	noButtons := func(string) resultAction { return nil }
	names := []string{"Project", "Tags", "Days", "Task", "Password", "Notes", "CPU", "Retention", "Billable", "Notifications", "Priority", "Channels", "Activity", "Date", "Time", "Date & time", "Date range", "Time range", "Date & time range", "Calendar", "Calendar range", "Punch", "Work periods", "Service", "Action", "Confirm"}
	if len(steps) != len(names) {
		t.Fatal(len(steps))
	}
	var out strings.Builder
	for i, name := range names {
		steps[i].ask = func(title string) (string, error) {
			if title != fmt.Sprintf("[%d/%d] %s", i+1, len(names), name) {
				t.Fatal(title)
			}
			return "one\ntwo", nil
		}
	}
	if summary, err := walkInputs(&out, steps, noButtons); err != nil || strings.Count(summary, "one two") != len(names) || out.Len() != 0 {
		t.Fatalf("%v %q", err, summary)
	}
	out.Reset()
	steps[1].ask = func(string) (string, error) { return "", pick.ErrBack }
	if summary, err := walkInputs(&out, steps, noButtons); !errors.Is(err, pick.ErrBack) || summary != "" || out.Len() != 0 {
		t.Fatalf("%v %q", err, out.String())
	}
}

func TestDemoMenu(t *testing.T) {
	root := newDemoCommand()
	menu := demoMenu(root)
	if menu.Items[menu.Initial].Cells[0] != "inputs" {
		t.Fatal("expected playground on Enter")
	}
	seen := map[string]bool{}
	for _, item := range menu.Items {
		name := item.Cells[0]
		args := strings.Fields(name)
		cmd, rest, err := newDemoCommand().Find(args)
		if err != nil || cmd.Name() != args[0] || cmd.ParseFlags(rest) != nil || cmd.ValidateArgs(cmd.Flags().Args()) != nil {
			t.Fatalf("invalid menu entry %q (%v)", name, err)
		}
		if seen[name] {
			t.Fatalf("duplicate demo %s", name)
		}
		seen[name] = true
	}
	for _, name := range []string{"inputs", "inputs --inline", "timeline --inline --ranges", "datetime --range time", "spinners --inline wave", "bigtext", "table", "tabs", "tui", "pick", "pick --tui", "notice", "term", "theme", "progress", "live", "age", "number", "number --inline"} {
		if !seen[name] {
			t.Errorf("missing demo %s", name)
		}
	}
}
