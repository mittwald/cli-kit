package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestSpinnersDemo(t *testing.T) {
	h := tui.NewHeadless(newSpinnersApp(theme.SchemeNexus, "Academy", spinnerSettings{preset: "theme"}), 80, 24)
	for _, s := range []string{"█████╗  ██████╗", "100%", "100 ms", "wave", "colors theme", "scan", "space pause"} {
		if !strings.Contains(h.Screen(), s) {
			t.Fatalf("missing %q:\n%s", s, h.Screen())
		}
	}
	h.Press("space", "f4", "f5", "g", "s")
	for _, s := range []string{"block", "default", "150%", " 66 ms"} {
		if !strings.Contains(h.Screen(), s) {
			t.Fatalf("missing %q:\n%s", s, h.Screen())
		}
	}
	h.Resize(35, 18)
	h.Press("space", "f5", "f5", "f5", "f5", "q")
	if quit, _ := h.Quit(); !quit {
		t.Fatal("q failed to quit")
	}
}

func TestSpinnersInline(t *testing.T) {
	var out bytes.Buffer
	cmd := newSpinnersCommand()
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--inline", "orbit"})
	if err := cmd.Execute(); err != nil || out.String() != "Packages installed\n" {
		t.Fatalf("inline output: %q, %v", out.String(), err)
	}
}

func TestSpinnerControls(t *testing.T) {
	h := tui.NewHeadless(newSpinnersApp(theme.SchemeNexus, "Spinners", spinnerSettings{count: 12, preset: "rainbow"}), 80, 24)
	h.Type("cf-")
	for _, s := range []string{"colors police", "fade on", "count 11"} {
		if !strings.Contains(h.Screen(), s) {
			t.Fatalf("missing %s: %s", s, h.Screen())
		}
	}
	h.Type("+")
	if !strings.Contains(h.Screen(), "count 12") {
		t.Fatal(h.Screen())
	}
	h.Type("0")
	if !strings.Contains(h.Screen(), "count auto") {
		t.Fatal(h.Screen())
	}
}
