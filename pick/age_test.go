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

func TestInlineAgeTabCompletion(t *testing.T) {
	p := newAgePrompt(AgeOptions{Step: time.Hour}, painter{theme: th})
	p.resize(80, 8)
	p.screen.Type("2d4h")
	if lines := p.render(80); !strings.Contains(lines[len(lines)-1], "tab complete") {
		t.Fatal(lines)
	}
	if p.apply(key{kind: keyTab, sequence: "\t"}) != actionNone || p.field.Text() != "2d 4h" || p.field.Editing() {
		t.Fatal(p.render(80))
	}
	if p.apply(key{kind: keyEnter, sequence: "\r"}) != actionSelect || p.field.Value() != 52*time.Hour {
		t.Fatal("Enter did not submit the completed age")
	}
}

func TestInlineAgeLongEdit(t *testing.T) {
	value, err := tui.ParseAge("1y 2mo 15d 12h 10m 15s")
	if err != nil {
		t.Fatal(err)
	}
	p := newAgePrompt(AgeOptions{
		Format: AgeLong, MaxUnits: 2, Value: value,
	}, painter{theme: th, color: true})
	p.resize(100, 12)
	if line := term.StripANSI(p.render(100)[0]); !strings.Contains(line, "1 year, 2 months") || strings.Contains(line, "15 days") {
		t.Fatalf("unexpected collapsed age: %q", line)
	}
	p.screen.Press("right")
	want := tui.FormatAge(value, AgeLong, 0)
	for _, cols := range []int{100, 32, 100} {
		line := term.StripANSI(p.render(cols)[0])
		if cols == 32 {
			if width(line) > cols || !strings.Contains(line, "15 seconds") {
				t.Errorf("missing end of narrow edit: %q", line)
			}
		} else if !strings.Contains(line, want) {
			t.Errorf("missing start of expanded edit: %q", line)
		}
	}
}

func TestInlineAgeLongPresets(t *testing.T) {
	first, err := tui.ParseAge("1y 2mo 15d 12h 10m 15s")
	if err != nil {
		t.Fatal(err)
	}
	presets := []time.Duration{first, first + time.Second}
	p := newAgePrompt(AgeOptions{
		Format: AgeLong, Value: time.Minute, Presets: presets,
	}, painter{theme: th, color: true})
	p.resize(100, 12)
	p.render(100)
	p.screen.Press("f2")
	for _, cols := range []int{100, 40, 80} {
		lines := p.render(cols)
		for i, v := range presets {
			got := strings.TrimSpace(term.StripANSI(lines[1+i]))
			want := tui.FormatAge(v, AgeLong, 0)
			if width(lines[1+i]) > cols || (width(want)+2 <= cols && got != want) {
				t.Errorf("preset %d at width %d: %q", i, cols, got)
			}
		}
	}
	p.screen.Press("down", "enter")
	if line := term.StripANSI(p.render(80)[0]); !strings.Contains(line, tui.FormatAge(presets[1], AgeLong, 0)) {
		t.Errorf("truncated age field: %q", line)
	}
	p.screen.Press("enter")
	if !p.submitted || p.field.Value() != presets[1] {
		t.Fatal("second preset did not submit its full duration")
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
