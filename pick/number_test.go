package pick

import (
	"errors"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/term"
)

func TestNumberPrompt(t *testing.T) {
	for _, tc := range []struct {
		keys string
		want float64
	}{
		{"\r", 1.25},
		{"\x1b[A\r", 1.5},
		{"\x1b[5~\r", 3.75},
		{"\x1b[F\r", 4},
		{"2,5\r", 2.5},
		{"7\r\x152.25\r", 2.25},
		{"3.125\r\x150.75\r", 0.75},
	} {
		p := newNumberPrompt(NumberOptions{
			Prompt: "CPU for %s", Subject: "app", Value: 1.25, Step: 0.25, Min: 0.25, Max: 4, Unit: "vCPU",
		}, painter{theme: th, color: true})
		var out strings.Builder
		input := &scriptedInput{chunks: [][]byte{[]byte(tc.keys + "next\r")}}
		if err := drive(p, &renderer{w: &out}, fixedSize(80, 16), 0, input); err != nil {
			t.Fatal(err)
		}
		if p.field.Value() != tc.want {
			t.Errorf("%q = %v, want %v", tc.keys, p.field.Value(), tc.want)
		}
		if got, _ := input.read(); string(got) != "next\r" {
			t.Errorf("%q left %q", tc.keys, got)
		}
	}
}

func TestInlineStepPromptIgnoresHelp(t *testing.T) {
	for _, key := range []string{"f1", "?"} {
		p := newNumberPrompt(NumberOptions{Value: 2}, painter{theme: th})
		p.resize(80, 12)
		p.screen.Press(key)
		lines := p.render(80)
		if p.app.Layers() != 0 || strings.Contains(lines[len(lines)-1], "preset") {
			t.Errorf("%s opened an overlay: %q", key, lines)
		}
		p.screen.Press("up", "enter")
		if !p.submitted || p.field.Value() != 3 {
			t.Errorf("%s intercepted subsequent input", key)
		}
	}
}

func TestNumberPromptLayout(t *testing.T) {
	p := newNumberPrompt(NumberOptions{
		Prompt: "Delay for %s", Subject: "api", Unit: "ms", Step: 0.01, Value: 5, Max: 20,
		Validate: func(v float64) error {
			if v == 0 {
				return errors.New("delay must be positive")
			}
			return nil
		},
	}, painter{theme: th, color: true})
	p.resize(0, 12)
	lines := p.render(100)
	if len(lines) != 5 || term.StripANSI(lines[0]) != "Delay for api" || !strings.Contains(term.StripANSI(lines[1]), "5.00 ms") ||
		!strings.Contains(term.StripANSI(lines[2]), "step 0.01") || lines[3] != "" || !strings.Contains(lines[4], "enter") {
		t.Fatal(lines)
	}
	p.screen.Type("0")
	p.screen.Press("enter")
	if lines = p.render(80); p.submitted || !strings.Contains(lines[2], "delay must be positive") {
		t.Fatal(lines)
	}
	for i := 1; i < 50; i++ {
		p.resize(0, i)
		lines = p.render(i)
		if len(lines) > i {
			t.Fatal(lines)
		}
		for _, line := range lines {
			if width(line) > i {
				t.Fatalf("width %d overflow: %q", i, line)
			}
		}
	}
	if p.apply(key{kind: keyBack}) != actionBack || p.apply(key{kind: keyInterrupt}) != actionInterrupt {
		t.Fatal("cancellation failed")
	}
}
