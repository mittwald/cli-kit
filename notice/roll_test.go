package notice

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mittwald/cli-kit/live"
	"github.com/mittwald/cli-kit/term"
)

func TestRollPlain(t *testing.T) {
	var out, log bytes.Buffer
	p := New(Options{Writer: &out, KeepEscapes: true})
	input := "a\r\x1b[0m\nb\rc\n\x1b[2Jpassword=secret\n100% %s"
	fail := errors.New("command failed")
	src := io.MultiReader(iotest.OneByteReader(strings.NewReader(input)), iotest.ErrReader(fail))
	err := p.Roll(src, RollOptions{Lines: 1, Indent: 2, Clear: true, Log: &log})
	if !errors.Is(err, fail) || out.String() != "  + a\n  + b\n  + c\n  + password=[REDACTED]\n  + 100% %s\n" ||
		log.String() != "a\nb\nc\npassword=[REDACTED]\n100% %s\n" {
		t.Fatalf("output %q log %q error %v", out.String(), log.String(), err)
	}
}

func TestRollMultiline(t *testing.T) {
	for _, text := range []string{"password:\n  hunter2", "password: |\n  secret1\n  hunter2", "{\"token\":\n  \"hunter2\"}", "Bearer\n  hunter222",
		"{\n  \"token\":\n  \"hunter2\"\n}", "{\n\"id\":1,\n\n  \"password\":\n\"hunter2\"\n}"} {
		var out, log bytes.Buffer
		p := New(Options{Writer: &out})
		if err := p.Roll(iotest.OneByteReader(strings.NewReader(text+"\nnext\n")), RollOptions{Log: &log}); err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{out.String(), log.String()} {
			if strings.Contains(s, "hunter") || strings.Contains(s, "secret1") || !strings.Contains(s, "[REDACTED]") || !strings.HasSuffix(s, "next\n") {
				t.Errorf("%q leaked or lost data: %q", text, s)
			}
		}
	}
}

func TestRollLimit(t *testing.T) {
	var secret bytes.Buffer
	r := New(Options{Writer: &secret})
	if err := r.Roll(strings.NewReader("{\"token\": [\n\""+strings.Repeat("x", 65537)+"\",\n\"hunter2\"]}"), RollOptions{}); err != nil || strings.Contains(secret.String(), "hunter2") {
		t.Fatalf("%v: secret leaked", err)
	}
	var out bytes.Buffer
	p := New(Options{Writer: &out})
	err := p.Roll(strings.NewReader("password: \""+strings.Repeat("x", 1<<20)+"\nhunter2\""), RollOptions{})
	if err != nil || out.String() != "+ [line exceeds 1 MiB]\n+ [REDACTED]\n" {
		t.Fatalf("%v %q", err, out.String())
	}
}

func TestRollingReplacesProgress(t *testing.T) {
	var out bytes.Buffer
	r := rolling{opts: RollOptions{Lines: 2}, out: &out, block: live.New(&out)}
	for _, s := range []string{"before\nfirst\r", "\n1%\r", "50%\r", "100%\n", "last?"} {
		if _, err := io.WriteString(&r, s); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.HasSuffix(out.String(), "100%\nlast?\n") {
		t.Fatal(out.String())
	}
	if _, err := io.WriteString(&r, " word\n"+strings.Repeat("語", 75)+"\n"); err != nil {
		t.Fatal(err)
	}
	_, last, _ := strings.Cut(out.String(), "last? word\n")
	if term.VisibleWidth(strings.TrimSpace(last)) > 80 {
		t.Fatal(last)
	}
}
