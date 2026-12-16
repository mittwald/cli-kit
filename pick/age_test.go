package pick

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/tui"
)

func TestAgePrompt(t *testing.T) {
	value := 26*time.Hour + 30*time.Minute
	for _, tc := range []struct {
		keys string
		want time.Duration
	}{
		{"\r\r", value},
		{"1d 15m\r", 24*time.Hour + 15*time.Minute},
		{"e\x1b[A\r", value + time.Hour},
		{"\x1bOQ\x1b[B\r\r", 12 * time.Hour},
		{"\x1b[1;3B\x1b[B\r\r", 12 * time.Hour},
		{"\x1b[1;2B\x1b[B\r\r", 12 * time.Hour},
		{"\x1b[1;5B\x1b[B\r\r", 12 * time.Hour},
		{" \x1b[B\r\r", 12 * time.Hour},
	} {
		p := newAgePrompt(AgeOptions{
			Prompt: "Retention", Value: value, Step: time.Hour, MaxUnits: 2, Format: tui.AgeLong, Max: 48 * time.Hour, ReadOnly: true, TypeToEdit: true, Hint: "Backups", Presets: []time.Duration{time.Hour, 12 * time.Hour},
		}, painter{theme: th, color: true})
		p.resize(80, 16)
		lines := p.render(80)
		if !strings.Contains(term.StripANSI(lines[1]), "1 day, 2 hours") || strings.TrimSpace(term.StripANSI(lines[2])) != "Backups" || !strings.Contains(lines[len(lines)-1], "F2 presets") {
			t.Fatal(lines)
		}
		var out strings.Builder
		source := &scriptedInput{chunks: [][]byte{[]byte(tc.keys + "tail")}}
		if err := drive(p, &renderer{w: &out}, fixedSize(80, 16), 0, source); err != nil {
			t.Fatal(tc.keys, err)
		}
		if p.field.Value() != tc.want || !p.field.ReadOnly() {
			t.Fatalf("%q = %s, want %s", tc.keys, p.field.Value(), tc.want)
		}
		if tail, _ := source.read(); string(tail) != "tail" {
			t.Fatalf("left %q", tail)
		}
	}
}

func TestInlinePresetsUndo(t *testing.T) {
	p := newNumberPrompt(NumberOptions{
		Prompt: "Storage", Value: 10, Unit: "GiB", Max: 200, ReadOnly: true, Hint: "Shared volume",
		Presets: []float64{10, 100, 200},
	}, painter{theme: th, color: true})
	p.resize(80, 16)
	p.render(80)
	p.screen.Press("f2", "down")
	lines := p.render(80)
	if !strings.Contains(term.StripANSI(lines[3]), "100 GiB") || !strings.Contains(lines[len(lines)-1], "enter choose") {
		t.Fatal(lines)
	}
	back := key{kind: keyBack}
	if p.apply(back) != actionNone || !p.field.ReadOnly() || p.field.Value() != 10 {
		t.Fatal("canceling dropdown should restore lock")
	}
	p.screen.Press("f2", "down", "enter")
	if p.submitted || p.field.Value() != 100 || p.field.ReadOnly() {
		t.Fatal("preset should leave an active edit")
	}
	if p.apply(back) != actionNone || p.field.Value() != 10 || !p.field.ReadOnly() {
		t.Fatal("failed to undo")
	}
	if p.apply(back) != actionBack {
		t.Fatal("locked esc should go back")
	}
}
