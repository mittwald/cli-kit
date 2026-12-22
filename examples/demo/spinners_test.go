package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/bigtext"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func TestSpinnersDemo(t *testing.T) {
	h := tui.NewHeadless(newSpinnersApp(theme.SchemeNexus, "Academy", spinnerSettings{preset: "theme"}), 80, 24)
	for _, s := range []string{"█████╗  ██████╗", "100%", "100 ms", "wave", "colors theme", "scan", "squares", "slants", "arrows", "space pause"} {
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

func TestBigTextDemo(t *testing.T) {
	app := newBigTextApp(theme.SchemeNexus, "CLI-KIT", bigtext.Options{Font: bigtext.Banner}, bigtext.Animation{Intro: bigtext.Wipe, Loop: bigtext.Aurora})
	h := tui.NewHeadless(app, 80, 24)
	h.Press("f5", "i", "l", "s", "c", "space")
	for _, label := range []string{"block", "split", "fire", "paused", "150%", "mittwald"} {
		if !strings.Contains(h.Screen(), label) {
			t.Fatalf("missing %q:\n%s", label, h.Screen())
		}
	}
	h.Press("r", "f4")
	if strings.Contains(h.Screen(), "paused") {
		t.Fatal("replay didn't resume")
	}
	h.Press("q")
	if quit, _ := h.Quit(); !quit {
		t.Fatal("q failed to quit")
	}
}

func TestBigTextInline(t *testing.T) {
	var out bytes.Buffer
	cmd := newBigTextCommand()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--intro", "split", "--loop", "fire", "--colors", "63,81,195", "--speed", "0.5", "--height", "3", "Hi"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if rows := strings.Count(out.String(), "\n"); rows != 3 {
		t.Fatalf("expected 3 rows, got %q", out.String())
	}
}

func TestBigTextDefaultRedirected(t *testing.T) {
	var out bytes.Buffer
	cmd := newBigTextCommand()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	want := strings.Join(bigtext.Render("CLI-KIT", bigtext.Options{}), "\n") + "\n"
	if out.String() != want {
		t.Fatalf("expected one plain heading, got %q", out.String())
	}
}
