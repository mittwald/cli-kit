package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/notice"
	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

// Compare the wire protocol to a caller of the public Go API, including every
// reset, indent, padding space and erase-to-end-of-line escape.
func TestMatchesNotice(t *testing.T) {
	was := term.CurrentColorMode()
	t.Cleanup(func() { term.SetColorMode(was) })
	t.Setenv("CLI_NOTICE_COLOR", "always")
	t.Setenv("CLI_NOTICE_DEBUG", "1")
	t.Setenv("CLI_NOTICE_PADDING", "")
	t.Setenv("CLI_NOTICE_NO_FILL", "")
	t.Setenv("CLI_NOTICE_NO_COLON", "")
	t.Setenv("CLI_NOTICE_NO_HIGHLIGHT", "")
	for _, layout := range notice.Themes {
		for _, scheme := range theme.Schemes {
			for _, bg := range []string{"dark", "light"} {
				for _, depth := range []string{"truecolor", "256"} {
					t.Run(layout.Name+"/"+string(scheme)+"/"+bg+"/"+depth, func(t *testing.T) {
						t.Setenv("CLI_NOTICE_THEME", layout.Name)
						t.Setenv("CLI_NOTICE_SCHEME", string(scheme))
						t.Setenv("CLI_NOTICE_BACKGROUND", bg)
						t.Setenv("COLORTERM", depth)
						background := notice.BackgroundDark
						if bg == "light" {
							background = notice.BackgroundLight
						}
						term.SetColorMode(term.ColorAlways)
						var in, want, got bytes.Buffer
						printer := notice.New(notice.Options{
							Writer: &want, Debug: true, Background: background,
							Theme: layout.WithColors(notice.Schemes[scheme]).WithAutoHighlight(),
						})
						want.WriteString("ready/1\x00")
						for _, level := range notice.Levels {
							printer.Notify(level, "100%%\t%s %s %s\n%s %s", notice.Date("30.12."), notice.Time("10:30"),
								notice.Detail("✓"), notice.Ref("main"), notice.Path("a b"))
							want.WriteByte(0)
							in.WriteString(strings.Join([]string{
								strings.ToLower(level.String()), "0", "100%\t", "date", "30.12.", "text", " ",
								"time", "10:30", "text", " ", "detail", "✓", "text", "\n", "ref", "main",
								"text", " ", "path", "a b", "", "",
							}, "\x00"))
						}
						if err := run([]string{"--stream"}, &in, &got, &bytes.Buffer{}); err != nil {
							t.Fatal(err)
						}
						if !bytes.Equal(got.Bytes(), want.Bytes()) {
							t.Fatalf("got %q, want %q", got.Bytes(), want.Bytes())
						}
					})
				}
			}
		}
	}
}
