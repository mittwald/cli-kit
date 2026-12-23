package pick

import (
	"strings"
	"testing"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func cyclePrompt(t *testing.T, state screenState, scheme *theme.Scheme, keys ...string) string {
	t.Helper()
	var out strings.Builder
	source := &scriptedInput{}
	for _, chunk := range keys {
		source.chunks = append(source.chunks, []byte(chunk))
	}
	if err := runPrompt(state, &renderer{w: &out}, fixedSize(80, 18), 0, source, scheme); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestThemeCycle(t *testing.T) {
	original := theme.Active()
	scheme := theme.SchemePastel
	list := newList(Options{Items: []Item{{Cells: []string{"Atlas"}}, {Cells: []string{"Beacon"}}}, TitleStyle: theme.Italic}, 16, true)
	out := cyclePrompt(t, list, &scheme, "bea", "\x1bOS", "\r")
	if scheme != theme.SchemeNexus || list.selected() != 1 || list.theme.Title != theme.Italic || !strings.Contains(out, "F4 theme · nexus") {
		t.Fatal(out)
	}
	input := newEditor(InputOptions{Secret: true}, true)
	out = cyclePrompt(t, input, &scheme, "private", "\x1b[14~", "text\r")
	if !strings.Contains(out, "F4 theme · nexus") || strings.Contains(out, "private") || input.answer() != "privatetext" || scheme != theme.SchemeDefault {
		t.Fatal("secret input or shared scheme lost")
	}
	radio, field := newRadioPrompt(RadioOptions{Options: []string{"Yes", "No"}})
	radio.init(painter{theme: th, color: true})
	cyclePrompt(t, radio, &scheme, "\x1b[B", "\x1b[[D", "\r")
	if field.Selected() != 1 || scheme != theme.SchemeMuted || radio.app.Theme() != tui.ThemeOf(scheme) {
		t.Fatal("radio reset during switch")
	}
	plain := newEditor(InputOptions{}, true)
	out = cyclePrompt(t, plain, nil, "a\x1bOS", "b\r")
	if plain.answer() != "ab" || strings.Contains(out, "F4 theme") || theme.Active() != original {
		t.Fatal("unrelated prompt changed")
	}
}

func TestThemeCycleInsideDropdown(t *testing.T) {
	scheme := theme.SchemeDeep
	paint := painter{color: true, theme: th}
	number := newNumberPrompt(NumberOptions{Value: 1, Presets: []float64{1, 2}}, paint)
	cyclePrompt(t, number, &scheme, "\x1bOQ\x1b[B", "\x1bOS", "\r\r")
	if number.field.Value() != 2 || number.app.Theme() != tui.ThemeOf(theme.SchemePastel) {
		t.Fatal("preset selection lost")
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	date := newDatePrompt(DateTimeOptions{Reference: now}, paint)
	cyclePrompt(t, date, &scheme, "\x1bOQ\x1b[C", "\x1bOS", "\r\r")
	if date.field.Value() != now.AddDate(0, 0, 1) || date.app.Theme() != tui.ThemeOf(theme.SchemeNexus) {
		t.Fatal("calendar selection lost")
	}
}

func TestEmptySubjectDoesNotReservePromptRow(t *testing.T) {
	paint := painter{theme: th}
	for _, state := range []screenState{
		newDatePrompt(DateTimeOptions{Prompt: "%s"}, paint),
		newNumberPrompt(NumberOptions{Prompt: "%s", Value: 12}, paint),
	} {
		state.resize(0, 2)
		if got := state.render(60); len(got) == 0 || strings.TrimSpace(got[0]) == "" {
			t.Errorf("%T left an empty row above the field: %q", state, got)
		}
	}
}
