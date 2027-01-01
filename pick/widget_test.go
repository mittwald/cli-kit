package pick

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func driveWidget(t *testing.T, p *widgetPrompt, keys string) {
	t.Helper()
	p.init(painter{theme: th, color: true})
	input := &scriptedInput{chunks: [][]byte{[]byte(keys + "next\r")}}
	if err := drive(p, &renderer{w: io.Discard}, fixedSize(80, 16), 0, input); err != nil {
		t.Fatal(err)
	}
	if left, _ := input.read(); string(left) != "next\r" {
		t.Fatalf("lost typeahead: %q", left)
	}
}

func TestInlineTextArea(t *testing.T) {
	for _, save := range []string{"\x13", "\x1bOQ"} {
		p, field := newTextAreaPrompt(TextAreaOptions{Value: "Hello", Rows: 3})
		driveWidget(t, p, "\r世界"+save)
		if got := field.Value(); got != "Hello\n世界" {
			t.Fatalf("multiline text %q", got)
		}
	}
}

func TestInlineCalendar(t *testing.T) {
	day := time.Date(2028, 2, 28, 12, 0, 0, 0, time.UTC)
	p, cal := newCalendarPrompt(CalendarOptions{Reference: day, View: CalendarTwoMonths}, false)
	driveWidget(t, p, "\x1bOR\x1b[C\r")
	if cal.Value().Day() != 29 || cal.View() != CalendarMonth {
		t.Fatal(cal.Value(), cal.View())
	}
	p, cal = newCalendarPrompt(CalendarOptions{Reference: day}, true)
	driveWidget(t, p, " \x1b[D\x1b[D\r")
	a, b := cal.Range()
	if a.Day() != 26 || b.Day() != 28 {
		t.Fatal(a, b)
	}
}

func TestInlineActions(t *testing.T) {
	p, group := newRadioPrompt(RadioOptions{Options: []string{"a", "b", "c"}})
	driveWidget(t, p, "\x1b[B\r")
	if group.Selected() != 1 {
		t.Fatal(group.Value())
	}
	p, group = newRadioPrompt(RadioOptions{Options: []string{"a", "b", "c"}, Horizontal: true, Initial: 2})
	driveWidget(t, p, "\x1b[D ")
	if group.Selected() != 1 {
		t.Fatal(group.Value())
	}
	p, row := newButtonsPrompt(ButtonsOptions{Labels: []string{"One", "Two", "Three"}})
	driveWidget(t, p, "\t\x1b[C\r")
	if row.index != 2 {
		t.Fatal(row.index)
	}
	for keys, index := range map[string]int{"\r": 1, "Y": 0, "n": 1, "\x1b[D\r": 0} {
		p, row = newConfirmPrompt(ConfirmOptions{})
		driveWidget(t, p, keys)
		if row.index != index {
			t.Fatal(keys, row.index)
		}
	}
	if _, err := Buttons(nil, nil, ButtonsOptions{}); !errors.Is(err, ErrNoItems) {
		t.Fatal(err)
	}
	if _, err := Radio(nil, nil, RadioOptions{}); !errors.Is(err, ErrNoItems) {
		t.Fatal(err)
	}
}

func TestWidgetPromptFitting(t *testing.T) {
	text, _ := newTextAreaPrompt(TextAreaOptions{Prompt: "Notes", Value: "one\ntwo"})
	cal, _ := newCalendarPrompt(CalendarOptions{Prompt: "When", View: CalendarTwoMonths}, false)
	choices, _ := newRadioPrompt(RadioOptions{Prompt: "Select", Options: []string{"One", "Two", "Three"}})
	buttons, _ := newButtonsPrompt(ButtonsOptions{Prompt: "Action", Labels: []string{"One", "Two", "Three"}, Initial: 2})
	for _, p := range []*widgetPrompt{text, cal, choices, buttons} {
		p.init(painter{theme: th})
		for w := 1; w < 80; w++ {
			p.resize(0, 1+w%12)
			lines := p.render(w)
			if len(lines) > p.height {
				t.Fatal(lines)
			}
			for _, line := range lines {
				if width(line) > w {
					t.Fatalf("%d: %q", w, line)
				}
			}
		}
		if p.apply(key{kind: keyBack}) != actionBack || p.apply(key{kind: keyInterrupt}) != actionInterrupt {
			t.Fatal("cancellation lost")
		}
	}
	buttons.resize(0, 1)
	if line := buttons.render(10)[0]; !strings.Contains(line, "Three") {
		t.Fatal(line)
	}
}

func TestInlineCalendarKeepRange(t *testing.T) {
	a := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	b := a.AddDate(0, 0, 7)
	for _, keys := range []string{"\r", "\x1b[C\r"} {
		p, cal := newCalendarPrompt(CalendarOptions{Reference: a, Value: a, End: b}, true)
		driveWidget(t, p, keys)
		if start, end := cal.Range(); start != a || end != b {
			t.Fatal(start, end)
		}
	}
}

func TestInlineBracketedPaste(t *testing.T) {
	for _, multi := range []bool{false, true} {
		var state screenState
		var value func() string
		var changes []string
		changed := func(v string) { changes = append(changes, v) }
		save, want := "\r", "one two three"
		if multi {
			p, field := newTextAreaPrompt(TextAreaOptions{})
			p.init(painter{theme: th})
			field.OnChange = changed
			state, value = p, field.Value
			save, want = "\x13", "one\ntwo three"
		} else {
			p := newTextPrompt(InputOptions{Hint: "text"}, painter{theme: th})
			p.field.OnChange = changed
			state, value = p, p.field.Value
		}
		input := &scriptedInput{noGrace: true, chunks: [][]byte{
			[]byte("\x1b[2"), []byte("0"), []byte("0"), []byte("~one\r"),
			[]byte("\ntwo\tthr"), []byte("ee\x1b[20"), []byte("1~" + save + "next\r"),
		}}
		if err := drive(state, &renderer{w: io.Discard}, fixedSize(80, 16), 0, input); err != nil {
			t.Fatal(err)
		}
		if got := value(); got != want || len(changes) != 1 || changes[0] != want {
			t.Errorf("multiline %v: got %q, changes %q, want %q", multi, got, changes, want)
		}
		if left, _ := input.read(); string(left) != "next\r" {
			t.Fatal("lost typeahead", string(left))
		}
	}
}

func TestInlineAltBracketTimeout(t *testing.T) {
	p := newTextPrompt(InputOptions{Hint: "text"}, painter{theme: th})
	input := &scriptedInput{noGrace: true, chunks: [][]byte{[]byte("\x1b["), []byte("a\r")}}
	if err := drive(p, &renderer{w: io.Discard}, fixedSize(80, 16), 0, input); err != nil {
		t.Fatal(err)
	}
	if got := p.field.Value(); got != "a" {
		t.Fatalf("Alt+[ consumed the next key: got %q", got)
	}
}

func TestInlineEscapeBeforePaste(t *testing.T) {
	const data = "\x1b" + pasteStart + "one\ntwo" + pasteEnd + "\x13"
	for split := 0; split <= 1+len(pasteStart); split++ {
		input := &scriptedInput{chunks: [][]byte{[]byte(data)}}
		if split > 0 {
			input.chunks = [][]byte{[]byte(data[:split]), []byte(data[split:])}
			input.noGrace = split >= 4
		}
		first, field := newTextAreaPrompt(TextAreaOptions{})
		first.init(painter{theme: th})
		run := func(p *widgetPrompt) error {
			return drive(p, &renderer{w: io.Discard}, fixedSize(80, 16), 0, input)
		}
		if err := run(first); !errors.Is(err, ErrBack) || field.Value() != "" {
			t.Fatalf("split %d: first prompt got %q, %v", split, field.Value(), err)
		}
		next, field := newTextAreaPrompt(TextAreaOptions{})
		next.init(painter{theme: th})
		if err := run(next); err != nil || field.Value() != "one\ntwo" {
			t.Fatalf("split %d: next prompt got %q, %v", split, field.Value(), err)
		}
	}
}
