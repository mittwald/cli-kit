package main

import (
	"strings"
	"testing"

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
