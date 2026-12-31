package notice

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

func TestHighlights(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{"Reading /etc/config.yaml · ~/workspace - ./src | ../bin", []string{
			"path:/etc/config.yaml", "separator:·", "path:~/workspace", "separator:-", "path:./src", "separator:|", "path:../bin"}},
		{"See (https://example.org/a/v1.2.3?q=2#42), also \"C:\\Logs\\app.txt\".", []string{
			"path:https://example.org/a/v1.2.3?q=2#42", `path:C:\Logs\app.txt`}},
		{"owner/repo#42, group/project!123 #43 !44 at abc1234", []string{
			"ref:owner/repo#42", "ref:group/project!123", "ref:#43", "ref:!44", "ref:abc1234"}},
		{"2026-12-31T14:30:45Z / 31.12.2026 (14:30)", []string{
			"date:2026-12-31", "time:14:30:45Z", "date:31.12.2026", "time:14:30"}},
		{"main.go:12:34: undefined: x at 12:34", []string{"time:12:34"}},
		{"main.go:12:34 2026-12-31Total 2026-12-31T12:34:56+01:00", []string{
			"date:2026-12-31", "time:12:34:56+01:00"}},
		{"v1.2.3-rc.2+linux 42.5% 128 MiB 10kB 1.5 GB.", []string{
			"detail:v1.2.3-rc.2+linux", "detail:42.5%", "detail:128 MiB", "detail:10kB", "detail:1.5 GB"}},
		{"a – b — c • d │ e -> f → g :: h", []string{
			"separator:–", "separator:—", "separator:•", "separator:│", "separator:->", "separator:→", "separator:::"}},
		{"- a-b x|y α·β --flag A/B 127.0.0.1 24:83 12345678 build1234567 42%off foo#4x |", nil},
	} {
		got := highlight(nil, tc.text)
		if plainText(got) != tc.text {
			t.Errorf("changed %q to %q", tc.text, plainText(got))
		}
		var values []string
		for _, r := range got {
			if r.value {
				values = append(values, r.role.Name()+":"+r.text)
			}
		}
		if !slices.Equal(values, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.text, values, tc.want)
		}
	}
}

func TestHighlightPrecedence(t *testing.T) {
	colored(t)
	var buf bytes.Buffer
	th := Line.WithAutoHighlight().WithPatterns(Pattern{Match: regexp.MustCompile(`v1\.2\.3`), Role: RoleRef})
	printer(&buf, Options{Theme: th}).Infof("v1.2.3 | %s - 09:30", Path("at 12:00 · #42"))
	pal := Default.Dark
	got := buf.String()
	for _, part := range []string{
		pal.Values[RoleRef].Paint("v1.2.3"), pal.Values[RolePath].Paint("at 12:00 · #42"),
		pal.Values[RoleTime].Paint("09:30"), pal.Separator.Paint("|"), pal.Separator.Paint("-"),
	} {
		if !strings.Contains(got, part) {
			t.Errorf("%q missing from %q", part, got)
		}
	}

	buf.Reset()
	printer(&buf, Options{Theme: th}).Infof("v1.2.3 · /tmp/log password=%s", Detail("private"))
	if !strings.HasSuffix(buf.String(), " v1.2.3 · /tmp/log password=[REDACTED]\n") {
		t.Errorf("redaction must take priority over formatting: %q", buf.String())
	}
}

func TestHighlightPreservesEscapes(t *testing.T) {
	colored(t)
	var buf bytes.Buffer
	link := term.Hyperlink("https://e.org", "docs")
	p := printer(&buf, Options{Theme: Line.WithAutoHighlight(), KeepEscapes: true})
	p.Infof("See %s", link)
	if !strings.HasSuffix(buf.String(), " See "+link+"\n") {
		t.Errorf("changed hyperlink: %q", buf.String())
	}
}

func TestMutedSeparators(t *testing.T) {
	colored(t)
	for _, layout := range Themes {
		for _, scheme := range Schemes {
			for _, bg := range []Background{BackgroundDark, BackgroundLight} {
				var buf bytes.Buffer
				p := printer(&buf, Options{Theme: layout.WithColors(scheme).WithAutoHighlight(), Background: bg})
				p.Infof("one · two")
				style := p.palette().Separator
				if layout.Layout == LayoutBlock {
					style = theme.Dim
				}
				if !strings.Contains(buf.String(), style.Paint("·")) {
					t.Errorf("%s on %v: got %q, missing %q", layout.Name, bg, buf.String(), style.Paint("·"))
				}
			}
		}
	}
}

func TestWithoutColon(t *testing.T) {
	colored(t)
	for _, level := range Levels {
		for _, mode := range []term.ColorMode{term.ColorAlways, term.ColorNever} {
			term.SetColorMode(mode)
			var buf bytes.Buffer
			p := printer(&buf, Options{Theme: Line.WithoutColon(), Debug: true})
			p.Notify(level, "a: b\nc")
			prefix := level.String() + " "
			if level == LevelDebug {
				prefix = "+ "
			}
			want := prefix + "a: b\n" + strings.Repeat(" ", len(prefix)) + "c\n"
			if got := term.StripANSI(buf.String()); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		}
	}
}

func FuzzHighlight(f *testing.F) {
	f.Add("v1.2.3 · https://host/42 | #42 - 12:45")
	f.Add(" /... 09:45:00Z\n 1.2 MiB")
	f.Fuzz(func(t *testing.T, text string) {
		if plainText(highlight(nil, text)) != text {
			t.Fatal("automatic highlighting changed the message")
		}
	})
}
