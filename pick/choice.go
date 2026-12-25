package pick

import (
	"os"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// RadioOptions configures a group of radio buttons. Initial is the
// zero-based selected index, or -1 to start with no marked option.
type RadioOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle      *theme.Scheme
	Prompt, Subject string
	Options         []string
	Initial         int
	Horizontal      bool
	Scheme          theme.Scheme
}

// Radio chooses one option by index. The arrows move the cursor and
// Space or Enter accepts. An empty group returns ErrNoItems.
func Radio(in, out *os.File, opts RadioOptions) (int, error) {
	if len(opts.Options) == 0 {
		return -1, ErrNoItems
	}
	p, field := newRadioPrompt(opts)
	if err := p.run(in, out, opts.ThemeCycle); err != nil {
		return -1, err
	}
	return field.Selected(), nil
}

func newRadioPrompt(opts RadioOptions) (*widgetPrompt, *tui.RadioGroup) {
	initial := min(max(-1, opts.Initial), len(opts.Options)-1)
	field := tui.NewRadioGroup(opts.Options, initial).SetHorizontal(opts.Horizontal)
	p := newWidgetPrompt(field, opts.Prompt, opts.Subject, opts.Scheme)
	p.legend = "arrows move · space/enter choose · esc cancel"
	field.OnChange = func(int) { p.submitted = true }
	return p, field
}

// ButtonsOptions configures an inline row of actions. Initial is the
// zero-based index of the initially focused button.
type ButtonsOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle      *theme.Scheme
	Prompt, Subject string
	Labels          []string
	Initial         int
	Scheme          theme.Scheme
}

// Buttons returns the index of the button pressed. A single label gives
// a single action. An empty set returns ErrNoItems.
func Buttons(in, out *os.File, opts ButtonsOptions) (int, error) {
	if len(opts.Labels) == 0 {
		return -1, ErrNoItems
	}
	p, buttons := newButtonsPrompt(opts)
	if err := p.run(in, out, opts.ThemeCycle); err != nil {
		return -1, err
	}
	return buttons.index, nil
}

// ConfirmOptions configures a yes/no question. No is focused by default.
type ConfirmOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle      *theme.Scheme
	Prompt, Subject string
	Default         bool
	Scheme          theme.Scheme
}

// Confirm returns true for Yes and false for No. Esc returns ErrBack,
// keeping cancellation distinct from a negative answer.
func Confirm(in, out *os.File, opts ConfirmOptions) (bool, error) {
	p, buttons := newConfirmPrompt(opts)
	if err := p.run(in, out, opts.ThemeCycle); err != nil {
		return false, err
	}
	return buttons.index == 0, nil
}

func newConfirmPrompt(opts ConfirmOptions) (*widgetPrompt, *buttonRow) {
	initial := 1
	if opts.Default {
		initial = 0
	}
	p, buttons := newButtonsPrompt(ButtonsOptions{
		Prompt: opts.Prompt, Subject: opts.Subject, Scheme: opts.Scheme,
		Labels: []string{"Yes", "No"}, Initial: initial,
	})
	p.app.Keymap().Bind("yes", buttons.items[0].Press, "y", "Y")
	p.app.Keymap().Bind("no", buttons.items[1].Press, "n", "N")
	p.legend, p.short = "y yes · n no · enter choose · esc cancel", "y/n · esc"
	return p, buttons
}

type buttonRow struct {
	items []*tui.Button
	index int
}

func newButtonsPrompt(opts ButtonsOptions) (*widgetPrompt, *buttonRow) {
	row := &buttonRow{index: -1}
	p := newWidgetPrompt(row, opts.Prompt, opts.Subject, opts.Scheme)
	for i, label := range opts.Labels {
		row.items = append(row.items, tui.NewButton(label, func() {
			row.index, p.submitted = i, true
		}))
	}
	p.app.Focus(row.items[min(max(0, opts.Initial), len(row.items)-1)])
	p.legend = "←→ move · enter press · esc cancel"
	return p, row
}

func (b *buttonRow) Children() []tui.Widget {
	out := make([]tui.Widget, len(b.items))
	for i, button := range b.items {
		out[i] = button
	}
	return out
}

func (b *buttonRow) Size(width, height int) (int, int) {
	total := len(b.items) - 1
	for _, button := range b.items {
		w, _ := button.Size(width, height)
		total += w
	}
	if total > width {
		return width, min(height, len(b.items))
	}
	return total, 1
}

func (b *buttonRow) Draw(c tui.Canvas) {
	// Stack buttons when they don't fit in a row. Even a single available
	// line must show the focused action.
	w, h := b.Size(c.Width(), len(b.items))
	if h > 1 {
		top := 0
		for i, button := range b.items {
			if c.Focused(button) {
				top = max(0, i-c.Height()+1)
			}
		}
		for i, button := range b.items[top:] {
			c.Sub(0, i, w, 1).Draw(button)
		}
		return
	}
	x := 0
	for _, button := range b.items {
		width, _ := button.Size(w, 1)
		c.Sub(x, 0, width, 1).Draw(button)
		x += width + 1
	}
}
