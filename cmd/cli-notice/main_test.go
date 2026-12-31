package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/notice"
	"github.com/mittwald/cli-kit/term"
)

func TestCommand(t *testing.T) {
	t.Setenv("CLI_NOTICE_COLOR", "always")
	t.Setenv("CLI_NOTICE_DEBUG", "0")
	t.Setenv("CLI_NOTICE_THEME", "line")
	t.Setenv("CLI_NOTICE_SCHEME", "default")
	t.Setenv("CLI_NOTICE_BACKGROUND", "dark")
	t.Setenv("CLI_NOTICE_PADDING", "")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"info", "--color=never", "100%", "%s"}, "INFO: 100% %s\n"},
		{[]string{"--color=never", "error", "--", "--secret", "password=private"}, "ERROR: --secret password=[REDACTED]\n"},
		{[]string{"debug", "silent"}, ""},
		{[]string{"--color=never", "debug", "--debug", "shown"}, "+ shown\n"},
		{[]string{"--color=never", "heading", "Stage", "1"}, "Stage 1\n"},
		{[]string{"--color=never", "muted", "password=secret"}, "password=[REDACTED]\n"},
		{[]string{"--color=never", "text", "  50%"}, "  50%\n"},
		{[]string{"--label-width=7", "--label=Queued", "--no-colon", "--color=never", "info", "job"}, " Queued job\n"},
		{[]string{"--label-roles=Branch=ref", "--bold-labels", "--label=Branch", "--no-colon", "info", "job"}, "\x1b[1;38;5;218mBranch\x1b[0m job\n"},
	} {
		var out, stderr bytes.Buffer
		if err := run(tc.args, nil, &out, &stderr); err != nil || out.Len() != 0 || stderr.String() != tc.want {
			t.Errorf("%v: stdout %q, stderr %q, err %v", tc.args, out.String(), stderr.String(), err)
		}
	}
	var out, stderr bytes.Buffer
	err := run([]string{"warn", "--theme", "badge", "--scheme", "nexus", "retry"}, nil, &out, &stderr)
	if err != nil || out.Len() != 0 || !strings.Contains(stderr.String(), "\x1b[") {
		t.Fatalf("badge: stdout %q, stderr %q, err %v", out.String(), stderr.String(), err)
	}
	for _, flag := range []string{"--help", "--version"} {
		out.Reset()
		stderr.Reset()
		if err := run([]string{flag}, nil, &out, &stderr); err != nil || stderr.Len() != 0 || !strings.Contains(out.String(), "cli-notice") {
			t.Fatalf("%s: stdout %q, stderr %q, err %v", flag, out.String(), stderr.String(), err)
		}
	}
}

func TestLabel(t *testing.T) {
	t.Setenv("CLI_NOTICE_LABEL_INFO", "Queued")
	t.Setenv("CLI_NOTICE_LABEL_WARN", "Wait")
	t.Setenv("CLI_NOTICE_COLOR", "never")
	t.Setenv("CLI_NOTICE_NO_COLON", "0")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"info", "job"}, "Queued: job\n"},
		{[]string{"--label", "Working", "info", "job"}, "Working: job\n"},
		{[]string{"warn", "--label=IN Progress", "--no-colon", "job"}, "IN Progress job\n"},
		{[]string{"--label=", "warn", "job"}, "WARN: job\n"},
	} {
		var out, stderr bytes.Buffer
		if err := run(tc.args, nil, &out, &stderr); err != nil || out.Len() != 0 || stderr.String() != tc.want {
			t.Errorf("%v: got %q, want %q, err %v", tc.args, stderr.String(), tc.want, err)
		}
	}
}

func TestInfoAccents(t *testing.T) {
	t.Setenv("CLI_NOTICE_INFO_ACCENTS", "Build=aqua,Tests=peach")
	t.Setenv("CLI_NOTICE_THEME", "badge")
	t.Setenv("CLI_NOTICE_COLOR", "always")
	t.Setenv("COLORTERM", "truecolor")
	frame := "info:Build\x001\x00running\x00\x00info:Tests\x001\x00running\x00\x00ok:Build\x001\x00done\x00\x00"
	var out, stderr bytes.Buffer
	if err := run([]string{"--stream"}, strings.NewReader(frame), &out, &stderr); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"aqua", "peach"} {
		seq := string(notice.PastelAccents[name].Background)
		if strings.Count(out.String(), seq) != 1 || !strings.Contains(strings.Split(out.String(), "\x00")[i+1], seq) {
			t.Errorf("expected %s on info frame %d only, got %q", name, i+1, out.String())
		}
	}
	out.Reset()
	if err := run([]string{"--info-accents=Build=rose", "--label=Build", "info", "job"}, nil, &out, &stderr); err != nil ||
		!strings.Contains(stderr.String(), string(notice.PastelAccents["rose"].Background)) {
		t.Errorf("flag override: %q, %v", stderr.String(), err)
	}
}

func TestInvalidArgs(t *testing.T) {
	for _, args := range [][]string{
		{}, {"info"}, {"private", "message"}, {"--stream", "private"},
		{"--theme=private"}, {"--scheme=private"}, {"--padding=1,256"},
		{"--background=private"}, {"--color=private"}, {"--debug=private"}, {"--private"},
		{"--label-width=129", "info", "test"}, {"--label-roles=private", "info", "test"},
		{"--info-accents=Build=private", "info", "test"}, {"--info-accents==sky", "info", "test"},
	} {
		var out, stderr bytes.Buffer
		err := run(args, nil, &out, &stderr)
		if err == nil || strings.Contains(err.Error()+stderr.String()+out.String(), "private") {
			t.Errorf("%v: expected a safe error, got %v, %q, %q", args, err, out.String(), stderr.String())
		}
	}
}

func TestBadFrames(t *testing.T) {
	const prefix = "info\x000\x00"
	for _, frame := range []string{
		"info", "info\x00", prefix, prefix + "missing terminator", prefix + "text\x00",
		prefix + "text\x00date\x00", "private\x000\x00\x00\x00", "ok\x00x\x00\x00\x00",
		prefix + "\x00private\x00x\x00\x00", prefix + strings.Repeat("x", maxRequest) + "\x00\x00",
		prefix + "\x00" + strings.Repeat("ref\x00x\x00", maxPairs+1) + "\x00",
	} {
		var out bytes.Buffer
		err := serve(strings.NewReader(frame), &out, notice.Options{}, term.ColorNever)
		if err == nil || strings.Contains(err.Error(), "private") || out.String() != "ready/1\x00" {
			t.Errorf("bad frame of length %d produced %v, %d bytes", len(frame), err, out.Len())
		}
	}
}

func FuzzStream(f *testing.F) {
	f.Add("info:Queued\x000\x00message\x00\x00")
	f.Add("info\x000\x00message\x00\x00")
	f.Add("ok\x001\x00on \x00date\x00today\x00\x00warn\x000\x00\x00\x00")
	f.Add("warn\x00")
	f.Fuzz(func(t *testing.T, data string) {
		previous := term.CurrentColorMode()
		defer term.SetColorMode(previous)
		// Parser errors must describe the protocol without echoing input.
		err := serve(strings.NewReader(data), io.Discard, notice.Options{}, term.ColorNever)
		if err != nil && len(err.Error()) > 100 {
			t.Errorf("unexpectedly long diagnostic (%d bytes)", len(err.Error()))
		}
	})
}
