package pick

import (
	"fmt"
	"os"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// NumberOptions configures an inline numeric field.
type NumberOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle *theme.Scheme
	// Prompt appears above the field. One %s is replaced with Subject.
	Prompt, Subject string
	// Value is the initial number.
	Value float64
	// Min and Max are inclusive. Both zero leaves the field unbounded.
	// Use math.Inf(-1) or math.Inf(1) for a single open end.
	Min, Max float64
	// Step defaults to 1. Its precision determines the decimal places.
	Step float64
	// Unit is shown after the number, for example "ms".
	Unit string
	// Hint appears below the value, above the step and bounds.
	Hint string
	// Presets optionally opens a list of suggested numbers with F2.
	Presets []float64
	// ReadOnly locks the field until Enter, e, i or a preset shortcut.
	ReadOnly bool
	// TypeToEdit also lets numeric input unlock a read-only field.
	TypeToEdit bool
	Scheme     theme.Scheme
	// Validate keeps the prompt open until the number passes.
	Validate func(float64) error
}

// Number asks for a number in place. Type to replace, use Up and Down
// to move by Step, PgUp and PgDown for ten steps, or Home and End for
// the limits. Enter accepts, Esc returns ErrBack, Ctrl-C or Ctrl-D
// returns ErrInterrupted.
func Number(in, out *os.File, opts NumberOptions) (float64, error) {
	s, err := openTerminal(in, out, true)
	if err != nil {
		return 0, err
	}
	defer s.close()
	p := newNumberPrompt(opts, painter{color: s.color, theme: s.theme})
	if err := p.field.ConfigErr(); err != nil {
		return 0, err
	}
	if err := s.drive(p, 0, opts.ThemeCycle); err != nil {
		return 0, err
	}
	return p.field.Value(), nil
}

func newNumberPrompt(opts NumberOptions, paint painter) *stepPrompt[*tui.NumberInput] {
	if opts.Step == 0 {
		opts.Step = 1
	}
	field := tui.NewNumberInput(opts.Value).SetStep(opts.Step).SetUnit(opts.Unit)
	hint := fmt.Sprintf("step %g", opts.Step)
	if opts.Min != 0 || opts.Max != 0 {
		field.SetBounds(opts.Min, opts.Max)
		hint = fmt.Sprintf("%g to %g  ·  %s", opts.Min, opts.Max, hint)
	}
	field.Validate = opts.Validate
	field.SetHint(opts.Hint).SetPresets(opts.Presets...).SetReadOnly(opts.ReadOnly).SetTypeToEdit(opts.TypeToEdit)
	p := newStepPrompt(field, paint, opts.Scheme, opts.Prompt, opts.Subject, hint, len(opts.Presets), opts.TypeToEdit)
	field.OnSubmit = func(float64) { p.submitted = true }
	return p
}
