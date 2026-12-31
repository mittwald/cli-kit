package notice

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/term"
)

func TestLabels(t *testing.T) {
	colored(t)
	labels := map[Level]string{LevelInfo: "Queued", LevelWarn: "On Hold"}
	var buf bytes.Buffer
	p := printer(&buf, Options{Labels: labels, Theme: Line.WithAutoHighlight()})
	labels[LevelInfo] = "changed"
	p.Infof("item 1")
	p.Labelf(LevelInfo, "Working", "item %d at 09:30", 2)
	p.Infof("item 3")
	p.Warnf("wait")
	p.Labelf(LevelDebug, "Trace", "hidden")
	got := buf.String()
	want := "Queued: item 1\nWorking: item 2 at 09:30\nQueued: item 3\nOn Hold: wait\n"
	if term.StripANSI(got) != want || !strings.Contains(got, Default.Dark.Levels[LevelInfo].Label.Paint("Working")) ||
		!strings.Contains(got, Default.Dark.Values[RoleTime].Paint("09:30")) {
		t.Errorf("got %q, want %q with info and time colors", got, want)
	}
}

func TestLabelAlignment(t *testing.T) {
	colored(t)
	for _, layout := range Themes {
		for _, mode := range []term.ColorMode{term.ColorNever, term.ColorAlways} {
			term.SetColorMode(mode)
			var buf bytes.Buffer
			p := printer(&buf, Options{Theme: layout.WithoutFill(), Labels: map[Level]string{LevelWarn: "Working"}})
			p.Labelf(LevelInfo, "待機", "a\nb")
			p.Labelf(LevelInfo, "処理中です", "a\nb")
			want := "待機: a\n      b\n処理中です: a\n            b\n"
			if layout.Layout != LayoutLine && mode == term.ColorAlways {
				end := "\n"
				if layout.Layout != LayoutBadge {
					end = " \n"
				}
				want = " 待機     a" + end + "          b" + end + " 処理中です  a" + end + "             b" + end
			}
			if got := term.StripANSI(buf.String()); got != want {
				t.Errorf("%s %v: got %q, want %q", layout.Name, mode, got, want)
			}
		}
	}
}

func TestLabelCleanup(t *testing.T) {
	var buf bytes.Buffer
	p := printer(&buf, Options{KeepEscapes: true})
	p.Labelf(LevelWarn, "\x1b[31mWor\u202eking\x1b[0m\n  50%", "item")
	p.Labelf(LevelInfo, "\x1b[2J\t", "item")
	p.Labelf(LevelError, "Authorization", "%s", Detail("Bearer hidden"))
	p.Labelf(LevelOK, "password=secret", "item")
	if want := "Working 50%: item\nINFO: item\nAuthorization: [REDACTED]\npassword=[REDACTED]: [REDACTED]\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestLabelRedactionWithoutColon(t *testing.T) {
	var buf bytes.Buffer
	p := printer(&buf, Options{Theme: Line.WithoutColon()})
	p.Labelf(LevelInfo, "Bearer", "abcdefgh123456")
	p.Labelf(LevelWarn, "token:", "%s", Ref("private"))
	if want := "Bearer [REDACTED]\ntoken: [REDACTED]\n"; buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestRedactAcrossLabelAndMessage(t *testing.T) {
	colored(t)
	for _, layout := range Themes {
		for _, mode := range []term.ColorMode{term.ColorNever, term.ColorAlways} {
			term.SetColorMode(mode)
			var buf bytes.Buffer
			p := printer(&buf, Options{Theme: layout, Labels: map[Level]string{LevelInfo: "Authorization: Basic"}})
			p.Infof("%s", Detail("private-value"))
			p.Labelf(LevelError, "Authorization: Bearer", "private-value")
			p.Labelf(LevelWarn, "Authorization", "Basic %s", Ref("private-value"))
			if got := buf.String(); strings.Contains(got, "private-value") || !strings.Contains(got, "[REDACTED]") {
				t.Errorf("%s %v: leaking split credentials: %q", layout.Name, mode, got)
			}
		}
	}
}

func TestLabeledDebug(t *testing.T) {
	colored(t)
	var buf bytes.Buffer
	p := printer(&buf, Options{Debug: true, Theme: Block.WithAutoHighlight().WithoutColon()})
	p.Labelf(LevelDebug, "tRaCe", "GET /x")
	if got, want := buf.String(), Default.Dark.Levels[LevelDebug].Label.Paint("+ tRaCe GET /x")+"\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
