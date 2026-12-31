package notice

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/term"
	"github.com/mittwald/cli-kit/theme"
)

func TestUnprefixedLines(t *testing.T) {
	colored(t)
	for _, layout := range Themes {
		var buf bytes.Buffer
		count := 0
		p := printer(&buf, Options{Theme: layout.WithAutoHighlight(), Around: func(write func()) {
			count++
			write()
		}})
		p.Headingf("\x1b[2JStage %d\nNext", 1)
		p.Mutedf("  Reading %s\n09:30", Path("/tmp/data"))
		p.Textf("  %s at 09:30", Path("data file"))
		p.Debugf("hidden")
		pal := Default.Dark
		want := theme.Bold.Paint("Stage 1") + "\n" + theme.Bold.Paint("Next") + "\n" +
			pal.Levels[LevelDebug].Label.PaintLines("  Reading /tmp/data\n09:30\n") +
			"  " + pal.Values[RolePath].Paint("data file") + " at " + pal.Values[RoleTime].Paint("09:30") + "\n"
		if got := buf.String(); got != want || count != 3 {
			t.Errorf("%s: got %q (%d writes), want %q (3 writes)", layout.Name, got, count, want)
		}
	}
}

func TestPlainLines(t *testing.T) {
	var buf bytes.Buffer
	p := printer(&buf, Options{Theme: Block})
	for _, write := range []func(string, ...any){p.Headingf, p.Mutedf, p.Textf} {
		write("  100%%\npassword=%s", Detail("private"))
	}
	if want := strings.Repeat("  100%\npassword=[REDACTED]\n", 3); buf.String() != want {
		t.Errorf("got %q, want %q", buf.String(), want)
	}
}

func TestStatusColumns(t *testing.T) {
	colored(t)
	var buf bytes.Buffer
	roles := map[string]Role{"待機": RoleRef}
	p := printer(&buf, Options{Theme: Line.WithoutColon(), LabelRoles: roles, LabelWidth: 7, BoldLabels: true, Debug: true})
	delete(roles, "待機")
	p.Labelf(LevelInfo, "待機", "first\nsecond")
	p.Debugf("trace")
	want := theme.Join(theme.Bold, Default.Dark.Values[RoleRef]).Paint("   待機") + " first\n        second\n" +
		Default.Dark.Levels[LevelDebug].Label.Paint("+ trace") + "\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	buf.Reset()
	p = printer(&buf, Options{Theme: Badge, LabelWidth: 7})
	p.Labelf(LevelOK, "OK", "short")
	p.Labelf(LevelOK, "Complete", "long")
	if got, want := term.StripANSI(buf.String()), " OK       short\n Complete  long\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestInfoAccents(t *testing.T) {
	colored(t)
	accent := PastelAccents["peach"]
	for _, layout := range Themes {
		for _, background := range []Background{BackgroundDark, BackgroundLight} {
			var actual, reference bytes.Buffer
			opts := Options{Theme: layout, Background: background, Debug: true, LabelWidth: 7}
			plain := printer(&reference, opts)
			opts.InfoAccents = map[string]Accent{"Build": accent}
			p := printer(&actual, opts)
			delete(opts.InfoAccents, "Build")
			for _, level := range Levels {
				if level != LevelInfo || layout.Layout == LayoutBlock {
					p.Labelf(level, "Build", "done")
					plain.Labelf(level, "Build", "done")
				}
			}
			p.Labelf(LevelInfo, "build", "other")
			plain.Labelf(LevelInfo, "build", "other")
			if actual.String() != reference.String() {
				t.Errorf("%s: changed other levels or unmatched labels", layout.Name)
			}
			if layout.Layout == LayoutBlock {
				continue
			}
			actual.Reset()
			p.Labelf(LevelInfo, "Build", "one\ntwo")
			want := theme.Join(theme.Bold, accent.Background, accent.Text).Paint(" Build   ")
			if layout.Layout == LayoutLine {
				color := accent.Dark
				if background == BackgroundLight {
					color = accent.Light
				}
				want = color.Paint("  Build")
			}
			if !strings.HasPrefix(actual.String(), want) {
				t.Errorf("%s: got %q, want prefix %q", layout.Name, actual.String(), want)
			}
		}
	}
}

func TestDistinctPastelAccents(t *testing.T) {
	seen := map[theme.Style]string{}
	for name, accent := range PastelAccents {
		color := adapt(accent.Background, false)
		if previous := seen[color]; previous != "" {
			t.Errorf("%s and %s share background %q", name, previous, color)
		}
		seen[color] = name
	}
}

func TestThemeAccents(t *testing.T) {
	colored(t)
	for name, colors := range Schemes {
		for _, bg := range []Background{BackgroundDark, BackgroundLight} {
			var buf bytes.Buffer
			p := printer(&buf, Options{Theme: Line.WithColors(colors).WithoutColon(), Background: bg,
				LabelRoles: map[string]Role{"Build": RolePrimary, "Tests": RoleSecondary}})
			p.Labelf(LevelInfo, "Build", "one")
			p.Labelf(LevelInfo, "Tests", "two")
			p.Textf("%s %s", Primary("one"), Secondary("two"))
			values := p.palette().Values
			a, b := values[RolePrimary], values[RoleSecondary]
			want := a.Paint("Build") + " one\n" + b.Paint("Tests") + " two\n" + a.Paint("one") + " " + b.Paint("two") + "\n"
			if got := buf.String(); got != want || a == b {
				t.Errorf("%s %v: got %q, want %q with distinct accents", name, bg, got, want)
			}
		}
	}
}
