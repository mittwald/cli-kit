package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/term"
)

func TestHighlightSettings(t *testing.T) {
	t.Setenv("CLI_NOTICE_COLOR", "always")
	t.Setenv("CLI_NOTICE_THEME", "line")
	t.Setenv("CLI_NOTICE_NO_COLON", "1")
	t.Setenv("CLI_NOTICE_NO_HIGHLIGHT", "1")
	const message = "Read /tmp/log · v1.2.3"
	for _, tc := range []struct {
		flags     []string
		prefix    string
		highlight bool
	}{
		{nil, "INFO ", false},
		{[]string{"--no-colon=false", "--no-highlight=false"}, "INFO: ", true},
		{[]string{"--no-colon=false", "--color=never"}, "INFO: ", false},
		{[]string{"--no-colon", "--color=never", "--theme=bar"}, "INFO ", false},
	} {
		var out, stderr bytes.Buffer
		if err := run(append(tc.flags, "info", message), nil, &out, &stderr); err != nil {
			t.Fatal(err)
		}
		got := stderr.String()
		if out.Len() != 0 || term.StripANSI(got) != tc.prefix+message+"\n" ||
			strings.Contains(got, "/tmp/log\x1b[0m") != tc.highlight {
			t.Errorf("%v: got %q", tc.flags, got)
		}
	}
}

func TestAutomaticStreamHighlights(t *testing.T) {
	t.Setenv("CLI_NOTICE_THEME", "line")
	t.Setenv("CLI_NOTICE_NO_COLON", "1")
	t.Setenv("CLI_NOTICE_NO_HIGHLIGHT", "0")
	frame := strings.Join([]string{"info", "0", "see /tmp/a · ", "ref", "09:30 - 42%", "text", " | 09:30", "", ""}, "\x00")
	var output, stderr bytes.Buffer
	err := run([]string{"--stream", "--color=always"}, strings.NewReader(frame), &output, &stderr)
	if err != nil || stderr.Len() != 0 {
		t.Fatalf("stream: %v, %q", err, stderr.String())
	}
	got := output.String()
	if term.StripANSI(got) != "ready/1\x00INFO see /tmp/a · 09:30 - 42% | 09:30\n\x00" {
		t.Fatalf("stream text changed: %q", got)
	}
	for _, part := range []string{"/tmp/a", "·", "09:30 - 42%", "|", "09:30"} {
		if !strings.Contains(got, "m"+part+"\x1b[0m") {
			t.Errorf("missing highlight for %q in %q", part, got)
		}
	}
}

func TestNoHighlightKeepsExplicitValues(t *testing.T) {
	frame := strings.Join([]string{"debug", "0", "09:30 - ", "path", "09:30", "", ""}, "\x00")
	var output, stderr bytes.Buffer
	err := run([]string{"--stream", "--theme=line", "--debug", "--color=always", "--no-highlight"},
		strings.NewReader(frame), &output, &stderr)
	if err != nil || !strings.Contains(output.String(), "+ 09:30 - \x1b[") {
		t.Fatalf("explicit debug value: got %q, err %v", output.String(), err)
	}
}
