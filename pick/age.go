package pick

import (
	"os"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// Formats for AgeOptions.
const (
	AgeCompact = tui.AgeCompact
	AgeLong    = tui.AgeLong
)

// AgeOptions configures an inline age in whole seconds.
type AgeOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle      *theme.Scheme
	Prompt, Subject string
	Value           time.Duration
	// Min and Max are inclusive. Both zero leaves the age unrestricted.
	Min, Max time.Duration
	// Step defaults to one second.
	Step time.Duration
	// Format defaults to tui.AgeCompact. MaxUnits limits only the display.
	Format   tui.AgeFormat
	MaxUnits int
	// Presets are optional suggestions available with F2.
	Presets []time.Duration
	Hint    string
	// ReadOnly and TypeToEdit behave as in NumberOptions.
	ReadOnly, TypeToEdit bool
	Scheme               theme.Scheme
	Validate             func(time.Duration) error
}

// Age asks for an elapsed duration such as "2d 3h". It uses the same keys
// as Number. Enter submits the exact duration, including any hidden units.
func Age(in, out *os.File, opts AgeOptions) (time.Duration, error) {
	s, err := openTerminal(in, out, true)
	if err != nil {
		return 0, err
	}
	defer s.close()
	p := newAgePrompt(opts, painter{color: s.color, theme: s.theme})
	if err := p.field.ConfigErr(); err != nil {
		return 0, err
	}
	if err := s.drive(p, 0, opts.ThemeCycle); err != nil {
		return 0, err
	}
	return p.field.Value(), nil
}

func newAgePrompt(opts AgeOptions, paint painter) *stepPrompt[*tui.AgeInput] {
	if opts.Step == 0 {
		opts.Step = time.Second
	}
	field := tui.NewAgeInput(opts.Value).SetStep(opts.Step).SetFormat(opts.Format).SetMaxUnits(opts.MaxUnits)
	hint := "step " + tui.FormatAge(opts.Step, tui.AgeCompact, 0)
	if opts.Min != 0 || opts.Max != 0 {
		field.SetBounds(opts.Min, opts.Max)
		hint = tui.FormatAge(opts.Min, tui.AgeCompact, 0) + " to " + tui.FormatAge(opts.Max, tui.AgeCompact, 0) + "  ·  " + hint
	}
	field.SetHint(opts.Hint).SetPresets(opts.Presets...).SetReadOnly(opts.ReadOnly).SetTypeToEdit(opts.TypeToEdit)
	field.Validate = opts.Validate
	p := newStepPrompt(field, paint, opts.Scheme, opts.Prompt, opts.Subject, hint, len(opts.Presets), opts.TypeToEdit)
	field.OnSubmit = func(time.Duration) { p.submitted = true }
	return p
}
