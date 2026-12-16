package pick

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/tui"
)

func TestDateTimePrompt(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		opts       DateTimeOptions
		keys, want string
	}{
		{"combined", DateTimeOptions{}, "tomorrow 2pm", "2027-01-01 14:00:00"},
		{"complete then adjust", DateTimeOptions{Mode: TimeOnly}, "2pm\t\x1b[A", "0000-01-01 14:01:00"},
		{"US date", DateTimeOptions{Mode: DateOnly, Format: DateMDY}, "3/4/27", "2027-03-04 00:00:00"},
		{"clock", DateTimeOptions{Mode: TimeOnly}, "2:03 pm", "0000-01-01 14:03:00"},
		{"initial", DateTimeOptions{Value: ref.AddDate(0, 0, 2)}, "9pm", "2027-01-02 21:00:00"},
		{"relative", DateTimeOptions{Value: ref.AddDate(0, 0, 2)}, "+1", "2027-01-01 09:15:00"},
		{"calendar", DateTimeOptions{Calendar: CalendarWeek}, "\x1b[1;3B\x1bOR\x1b[C\r", "2027-01-01 09:15:00"},
		{"year", DateTimeOptions{}, "\x1b[6;2~", "2027-12-31 09:15:00"},
		{"locked calendar", DateTimeOptions{ReadOnly: true}, "\x1b[A\x1b[1;2B\x1b[C\r", "2027-01-01 09:15:00"},
		{"locked clock", DateTimeOptions{ReadOnly: true, Mode: TimeOnly}, "12i2pm", "0000-01-01 14:00:00"},
		{"direct clock", DateTimeOptions{ReadOnly: true, TypeToEdit: true, Mode: TimeOnly}, "2pm", "0000-01-01 14:00:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Reference = ref
			p := newDatePrompt(tc.opts, painter{theme: th, color: true})
			input := &scriptedInput{chunks: [][]byte{[]byte(tc.keys + "\rnext\r")}}
			if err := drive(p, &renderer{w: io.Discard}, fixedSize(50, 10), 0, input); err != nil {
				t.Fatal(err)
			}
			if got := p.field.Value().Format(time.DateTime); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
			if got, _ := input.read(); string(got) != "next\r" {
				t.Errorf("typeahead = %q", got)
			}
		})
	}
}

func TestDateTimePromptAbort(t *testing.T) {
	if _, err := DateTime(nil, nil, DateTimeOptions{}); !errors.Is(err, ErrNotATerminal) {
		t.Fatal(err)
	}
	for keys, want := range map[string]error{"bad\x1b": ErrBack, "\x03": ErrInterrupted, "\x1bOQ\x04": ErrInterrupted, "": ErrInterrupted} {
		input := &scriptedInput{chunks: [][]byte{[]byte(keys)}}
		p := newDatePrompt(DateTimeOptions{}, painter{theme: th})
		err := drive(p, &renderer{w: io.Discard}, fixedSize(80, 24), 0, input)
		if !errors.Is(err, want) {
			t.Errorf("%q returned %v, want %v", keys, err, want)
		}
	}
}

func TestDateTimePromptDraw(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	p := newDatePrompt(DateTimeOptions{
		Prompt: "When for %s?", Subject: "app\x1b[2J", Reference: ref, Format: DateDMY,
		Validate: func(v time.Time) error {
			if v.Before(ref) {
				return errors.New("too early\x1b[2J")
			}
			return nil
		},
	}, painter{theme: th, color: true})
	input := &scriptedInput{chunks: [][]byte{[]byte("yesterday\r"), []byte("\x15tomorrow"), []byte("\x1bOQ"), []byte("\x1b"), []byte("\r")}, noGrace: true}
	var out strings.Builder
	if err := drive(p, &renderer{w: &out}, fixedSize(80, 15), 0, input); err != nil {
		t.Fatal(err)
	}
	drawn := term.StripANSI(out.String())
	for _, s := range []string{"When for app?\r\n 31.12.2026  09:15", "too early", "January", "01.01.2027"} {
		if !strings.Contains(drawn, s) || strings.Contains(out.String(), "\x1b[2J") {
			t.Fatalf("want safe output containing %q, got %q", s, drawn)
		}
	}
	if !p.field.Value().Equal(ref.AddDate(0, 0, 1)) {
		t.Fatal(p.field.Value())
	}
	p.field.Open()
	for _, w := range []int{1, 8, 24, 50} {
		for _, h := range []int{1, 3, 10} {
			p.resize(0, h)
			lines := p.render(w)
			if len(lines) > h {
				t.Errorf("got %d rows for height %d", len(lines), h)
			}
			for _, line := range lines {
				if width(line) > w {
					t.Errorf("line wider than %d: %q", w, line)
				}
			}
		}
	}
}

func TestInlineDateTimeViewWidth(t *testing.T) {
	p := newDatePrompt(DateTimeOptions{
		Prompt: "When for %s?", Subject: "app", Calendar: CalendarTwoMonths,
		Reference: time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC),
	}, painter{theme: th, color: true})
	p.resize(0, 24)
	check := func(cols, want int, open bool) {
		t.Helper()
		lines := p.render(cols)
		if got := term.StripANSI(lines[0]); got != "When for app?" {
			t.Fatalf("prompt row = %q", got)
		}
		if got := term.StripANSI(lines[1]); width(got) != want || !strings.HasPrefix(got, " 2026-12-31  09:15") {
			t.Fatalf("field = %q, want %d cells", got, want)
		}
		if open && width(lines[2]) != want {
			t.Errorf("calendar header width = %d, want %d", width(lines[2]), want)
		}
		if lines[len(lines)-2] != "" {
			t.Errorf("missing blank line before key legend: %q", lines)
		}
		if got := width(lines[len(lines)-1]); got > want {
			t.Errorf("hint width = %d, want at most %d", got, want)
		}
	}
	check(120, 66, false)
	p.screen.Press("f2")
	check(120, 66, true)
	check(50, 50, true)
	check(40, 32, true) // Stacked months.
	for _, want := range []int{32, 32, 59, 66} {
		p.screen.Press("f3")
		check(120, want, true)
		p.screen.Press("esc")
		check(120, want, false)
		p.screen.Press("f2")
		check(120, want, true)
	}
	p.screen.Press("f3", "enter")
	check(120, 32, false)
}

func TestInlineDateTimeNoPrompt(t *testing.T) {
	p := newDatePrompt(DateTimeOptions{Mode: TimeOnly, Reference: time.Date(2026, 1, 1, 9, 15, 0, 0, time.UTC)}, painter{theme: th})
	p.resize(0, 24)
	if lines := p.render(120); len(lines) != 3 || lines[1] != "" || !strings.HasPrefix(term.StripANSI(lines[0]), " 09:15") {
		t.Fatalf("unexpected empty prompt row: %q", lines)
	}
	p.resize(80, 2)
	if lines := p.render(80); len(lines) != 2 || !strings.Contains(lines[1], "enter") {
		t.Fatalf("missing key legend on short terminal: %q", lines)
	}
}

func TestInlineReadOnlyUndo(t *testing.T) {
	p := newDatePrompt(DateTimeOptions{ReadOnly: true}, painter{theme: th, color: true})
	p.resize(80, 14)
	start := p.field.Value()
	if lines := p.render(80); !strings.Contains(term.StripANSI(lines[2]), "enter/e/i edit") {
		t.Fatal(lines)
	}
	p.screen.Press("enter", "up")
	if p.field.ReadOnly() || p.field.Value().Equal(start) {
		t.Fatal("expected editable field")
	}
	if p.apply(key{kind: keyBack}) != actionNone || !p.field.ReadOnly() || !p.field.Value().Equal(start) {
		t.Fatal("first escape should undo")
	}
	if p.apply(key{kind: keyBack}) != actionBack {
		t.Fatal("second escape should cancel")
	}
}

func TestInlineDateTimeRange(t *testing.T) {
	if _, _, err := DateTimeRange(nil, nil, DateTimeRangeOptions{}); !errors.Is(err, ErrNotATerminal) {
		t.Fatal(err)
	}
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	for _, tc := range []struct {
		opts                              DateTimeRangeOptions
		first, second, wantStart, wantEnd string
	}{
		{DateTimeRangeOptions{Mode: DateOnly, Calendar: CalendarTwoMonths}, "\x1bOQ", " \x1b[C\r\r\r", "2026-12-31 00:00", "2027-01-01 00:00"},
		{DateTimeRangeOptions{Mode: DateOnly, Calendar: CalendarTwoMonths}, "\t\x1bOQ", " \x1b[C\r\r", "2026-12-31 00:00", "2027-01-01 00:00"},
		{DateTimeRangeOptions{Mode: DateOnly, ReadOnly: true}, "\x1bOQ", " \x1b[C\r\r", "2026-12-31 00:00", "2027-01-01 00:00"},
		{DateTimeRangeOptions{Mode: TimeOnly, ReadOnly: true}, "e10am..", "4pm\r", "0000-01-01 10:00", "0000-01-01 16:00"},
		{DateTimeRangeOptions{Mode: DateOnly, ReadOnly: true, TypeToEdit: true}, "tomorrow..", "+1d\r", "2027-01-01 00:00", "2027-01-02 00:00"},
		{DateTimeRangeOptions{Mode: TimeOnly, ReadOnly: true, TypeToEdit: true}, "9am-", "5pm\r", "0000-01-01 09:00", "0000-01-01 17:00"},
		{DateTimeRangeOptions{Mode: TimeOnly}, "10am..9am\r", "4pm\r", "0000-01-01 10:00", "0000-01-01 16:00"},
		{DateTimeRangeOptions{}, "tomorrow 2pm\r", "+90m\r", "2027-01-01 14:00", "2027-01-01 15:30"},
	} {
		tc.opts.Reference = ref
		p := newDateRangePrompt(tc.opts, painter{theme: th, color: true})
		input := &scriptedInput{chunks: [][]byte{[]byte(tc.first), []byte(tc.second + "next\r")}}
		var out strings.Builder
		if err := drive(p, &renderer{w: &out}, fixedSize(70, 16), 0, input); err != nil {
			t.Fatal(err)
		}
		start, end := p.field.Value()
		if start.Format("2006-01-02 15:04") != tc.wantStart || end.Format("2006-01-02 15:04") != tc.wantEnd {
			t.Fatalf("%v..%v\n%s", start, end, term.StripANSI(out.String()))
		}
		if got, _ := input.read(); string(got) != "next\r" {
			t.Errorf("typeahead = %q", got)
		}
	}
}

func TestInlineDateRangeMissingMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	ref := time.Date(2026, 9, 6, 12, 0, 0, 0, loc)
	for _, end := range []time.Time{{}, ref.AddDate(0, 0, 2)} {
		p := newDateRangePrompt(DateTimeRangeOptions{
			Mode: DateOnly, Reference: ref, End: end, Calendar: CalendarTwoMonths,
		}, painter{theme: th})
		p.resize(80, 14)
		lines := p.render(80)
		want := "2026-09-06"
		if !end.IsZero() {
			want = end.Format(time.DateOnly)
		}
		left, right, ok := strings.Cut(term.StripANSI(lines[0]), "→")
		if !ok || !strings.Contains(left, "2026-09-06") || !strings.Contains(right, want) {
			t.Errorf("incorrect initial dates: %q", lines[0])
		}
		p.screen.Press("enter", "enter")
		if p.submitted || p.field.Err() == nil {
			t.Fatalf("submitted an invalid midnight: %q", lines)
		}
		p.screen.Paste("tomorrow..+1d")
		p.screen.Press("enter")
		if a, b := p.field.Value(); !p.submitted || a.Day() != 7 || b.Day() != 8 || a.Location() != loc || b.Location() != loc {
			t.Fatalf("corrected dates = %v..%v (%v)", a, b, p.field.Err())
		}
	}
}

func TestInlineRangeHoliday(t *testing.T) {
	start := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	p := newDateRangePrompt(DateTimeRangeOptions{
		Mode: DateOnly, Calendar: CalendarTwoMonths, Reference: start,
		End: start.AddDate(0, 0, 1), Holidays: []time.Time{start.AddDate(0, 0, 1)}, ShowDayCounts: true,
	}, painter{theme: th, color: true})
	p.resize(80, 14)
	if lines := p.render(80); !strings.HasPrefix(term.StripANSI(lines[1]), "2 days · 1 workday") {
		t.Fatal(lines)
	}
	p.screen.Press("f2")
	if lines := p.render(80); strings.Count(term.StripANSI(strings.Join(lines, "\n")), "2 days · 1 workday") != 1 {
		t.Fatal(lines)
	}
	p.screen.Press("space", "enter")
	if lines := p.render(80); !strings.HasPrefix(term.StripANSI(lines[1]), "1 day · 1 workday") {
		t.Fatal(lines)
	}
}

func TestInlineDayCountToggle(t *testing.T) {
	for _, mode := range []tui.DateTimeMode{DateOnly, DateAndTime, TimeOnly} {
		p := newDateRangePrompt(DateTimeRangeOptions{
			Mode: mode, Calendar: CalendarTwoMonths, AllowDayCountToggle: true,
			Reference: time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC),
		}, painter{theme: th, color: true})
		p.resize(80, 14)
		check := func(show bool) {
			t.Helper()
			text := term.StripANSI(strings.Join(p.render(80), "\n"))
			if strings.Contains(text, "F6 counts") != (mode != TimeOnly) || strings.Contains(text, "1 day · 1 workday") != show {
				t.Fatal(text)
			}
		}
		check(false)
		p.screen.Feed("\x1b[17~")
		check(mode != TimeOnly)
		p.screen.Press("f2", "f6")
		if mode != TimeOnly {
			p.screen.Press("esc")
		}
		check(false)
	}
}

func TestInlineRangeNarrow(t *testing.T) {
	p := newDateRangePrompt(DateTimeRangeOptions{Prompt: "When?"}, painter{theme: th, color: true})
	p.resize(0, 14)
	lines := p.render(80)
	if len(lines) != 5 || lines[3] != "" || !strings.HasPrefix(term.StripANSI(lines[1]), "From") || !strings.HasPrefix(term.StripANSI(lines[2]), "To") {
		t.Fatal(lines)
	}
	p.screen.Press("f2", "right", "enter")
	lines = p.render(80)
	if !strings.Contains(term.StripANSI(lines[len(lines)-1]), "space start") {
		t.Fatal(lines)
	}
	for _, line := range lines {
		if width(line) > 32 {
			t.Errorf("range exceeded calendar width: %q", line)
		}
	}
	p.screen.Press("space")
	lines = p.render(80)
	if !strings.Contains(term.StripANSI(lines[len(lines)-1]), "space lock") {
		t.Fatal(lines)
	}
	p.screen.Press("right", "space")
	lines = p.render(80)
	if !strings.Contains(term.StripANSI(lines[len(lines)-1]), "space restart") {
		t.Fatal(lines)
	}
}

func TestInlineDateExamples(t *testing.T) {
	p := newDatePrompt(DateTimeOptions{
		Mode: TimeOnly, Calendar: CalendarTwoMonths, AllowExampleToggle: true, Hint: "Local time",
	}, painter{theme: th, color: true})
	p.resize(80, 14)
	if lines := p.render(80); len(lines) != 4 || strings.TrimSpace(term.StripANSI(lines[1])) != "Local time" || lines[2] != "" || !strings.Contains(term.StripANSI(lines[3]), "F7 examples") {
		t.Fatal(lines)
	}
	p.screen.Feed("\x1b[18~")
	if lines := p.render(80); len(lines) != 4 || !strings.HasPrefix(term.StripANSI(lines[1]), "Local time   examples: 915 · 2:30 pm") {
		t.Fatal(lines)
	}
	r := newDateRangePrompt(DateTimeRangeOptions{
		Mode: DateOnly, Hint: "Choose two dates", ShowExamples: true, AllowExampleToggle: true,
		ShowDayCounts: true, AllowDayCountToggle: true, Calendar: CalendarTwoMonths,
	}, painter{theme: th, color: true})
	r.resize(80, 14)
	check := func(show bool) {
		t.Helper()
		text := term.StripANSI(strings.Join(r.render(80), "\n"))
		if !strings.Contains(text, "Choose two dates") || strings.Contains(text, "examples:") != show || !strings.Contains(text, "workday") {
			t.Fatal(text)
		}
	}
	check(true)
	r.screen.Press("f2", "f7", "esc")
	check(false)
	r.screen.Press("f7")
	check(true)
}
