package pick

import (
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

const stepPromptWidth = 44

type stepEditor interface {
	tui.Widget
	tui.Sizer
	tui.Bindings
	PreferredWidth() int
	ReadOnly() bool
	Err() error
}

type stepPrompt[F stepEditor] struct {
	field                           F
	app                             *tui.App
	screen                          *tui.Headless
	paint                           painter
	prompt, subject                 string
	hint                            string
	height, presets                 int
	submitted, readOnly, typeToEdit bool
	text, secret                    bool
}

func newStepPrompt[F stepEditor](field F, paint painter, scheme theme.Scheme, prompt, subject, hint string, presets int, typeToEdit bool) *stepPrompt[F] {
	app := tui.New(tui.VBox(tui.Fit(field)), tui.WithTheme(paint.fieldTheme(scheme)), tui.WithoutHelp())
	return &stepPrompt[F]{field: field, app: app, screen: tui.NewHeadless(app, stepPromptWidth, 1), paint: paint, hint: hint,
		prompt: plainLine(prompt), subject: plainLine(subject),
		presets: presets, readOnly: field.ReadOnly(), typeToEdit: typeToEdit}
}

func (p *stepPrompt[F]) resize(_, height int) { p.height = max(1, height) }

func (p *stepPrompt[F]) canPaste() bool {
	_, ok := p.app.Focused().(tui.Paster)
	return ok
}

func (p *stepPrompt[F]) apply(k key) action {
	switch k.kind {
	case keyInterrupt:
		return actionInterrupt
	case keyBack:
		if p.app.Layers() == 0 && (!p.readOnly || p.field.ReadOnly()) {
			return actionBack
		}
		p.screen.Press("esc")
	case keyRune:
		p.app.HandleKey(tui.Key{Code: tui.KeyRune, Rune: k.rune})
	default:
		p.screen.Feed(k.sequence)
	}
	if p.submitted {
		return actionSelect
	}
	return actionNone
}

func (p *stepPrompt[F]) legend(w int) string {
	switch {
	case p.app.Layers() > 0:
		return fitHint("↑↓ preset · enter choose · esc close", "↑↓ · enter · esc", w)
	case p.field.ReadOnly():
		edit := "enter/e/i edit"
		if p.typeToEdit && p.text {
			edit = "type or enter"
		} else if p.typeToEdit {
			edit = "type or enter/e/i"
		}
		if p.presets > 0 {
			edit += " · F2 presets"
		}
		return cut(edit+" · esc cancel", w)
	case p.text:
		keys := "enter save · esc cancel"
		if p.readOnly {
			keys = "enter save · esc undo"
		}
		if p.presets > 0 {
			keys = "F2 presets · " + keys
		}
		return cut(keys, w)
	case p.field.Keymap().Lookup(tui.Key{Code: tui.KeyTab}) != nil:
		if p.readOnly {
			return fitHint("tab complete · enter save · esc undo", "tab complete · enter · esc", w)
		}
		return fitHint("tab complete · enter · esc cancel", "tab complete · enter · esc", w)
	case p.readOnly:
		return fitHint("↑↓ step · enter save · esc undo", "enter · esc undo", w)
	case p.presets > 0:
		return fitHint("↑↓ step · F2 presets · enter · esc cancel", "F2 presets · enter · esc", w)
	default:
		return fitHint("↑↓ step · PgUp/Dn ×10 · enter · esc cancel", "↑↓ step · enter · esc", w)
	}
}

func (p *stepPrompt[F]) render(cols int) []string {
	w := max(1, min(cols, max(stepPromptWidth, p.field.PreferredWidth())))
	var lines []string
	parts := promptParts(p.prompt, p.subject, p.paint.theme)
	if p.height > 1 && partsText(parts) != "" {
		lines = append(lines, drawParts(parts, cols, p.paint))
	}
	available := p.height - len(lines)
	_, rows := p.field.Size(w, available)
	if p.app.Layers() > 0 {
		if menu, ok := p.app.Focused().(tui.Sizer); ok {
			mw, mh := menu.Size(cols, available-1)
			w = max(w, mw)
			rows = min(available, 1+mh)
		}
	}
	p.screen.Resize(w, rows)
	fieldLines := p.screen.ANSILines(p.paint.color)
	if p.secret {
		// Inline secret entry reveals neither the text nor its length.
		fieldLines[0] = ""
	}
	lines = append(lines, fieldLines...)
	if p.app.Layers() == 0 && len(lines) < p.height {
		hint, style := p.hint, p.paint.theme.Muted
		if err := p.field.Err(); err != nil {
			hint, style = plainLine(err.Error()), p.paint.theme.Error
		}
		if hint != "" {
			lines = append(lines, p.paint.paint(style, cut(hint, w)))
		}
	}
	if len(lines) < p.height {
		if len(lines)+1 < p.height {
			lines = append(lines, "")
		}
		lines = append(lines, p.paint.paint(p.paint.theme.Muted, p.legend(w)))
	}
	return lines
}
