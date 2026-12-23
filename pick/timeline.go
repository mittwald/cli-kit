package pick

import (
	"os"
	"time"

	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// TimelineOptions configures a single day's alternating in and out punches.
// Reference counts a running final period through that time. Leave it zero
// to flag a missing end. Initial is the zero-based punch to focus.
type TimelineOptions struct {
	// ThemeCycle enables F4 and stores the current scheme across prompts.
	ThemeCycle             *theme.Scheme
	Prompt, Subject        string
	Punches                []time.Time
	Reference              time.Time
	Initial                int
	Horizontal, TypeToEdit bool
	Scheme                 theme.Scheme
}

// SelectPunch browses a read-only timeline and returns the chosen index.
// Enter or Space selects the focused punch.
func SelectPunch(in, out *os.File, opts TimelineOptions) (int, error) {
	p, day, err := newTimelinePrompt(opts, false)
	if err != nil {
		return -1, err
	}
	if err = p.run(in, out, opts.ThemeCycle); err != nil {
		return -1, err
	}
	return day.Selected(), nil
}

// Timeline edits existing periods and returns a new slice of punch times.
// Enter unlocks or saves a period. Esc undoes an edit or cancels the prompt.
// Ctrl-S or F10 accepts the whole day.
func Timeline(in, out *os.File, opts TimelineOptions) ([]time.Time, error) {
	p, day, err := newTimelinePrompt(opts, true)
	if err != nil {
		return nil, err
	}
	if err = p.run(in, out, opts.ThemeCycle); err != nil {
		return nil, err
	}
	return day.Value(), nil
}

func newTimelinePrompt(opts TimelineOptions, ranges bool) (*widgetPrompt, *tui.Timeline, error) {
	if len(opts.Punches) == 0 {
		return nil, nil, ErrNoItems
	}
	day := tui.NewTimeline(opts.Punches, opts.Reference).SetHorizontal(opts.Horizontal).SetRanges(ranges).SetTypeToEdit(opts.TypeToEdit)
	if err := day.Err(); err != nil {
		return nil, nil, err
	}
	p := newWidgetPrompt(day, opts.Prompt, opts.Subject, opts.Scheme)
	day.SetSelected(opts.Initial)
	p.app.Keymap().Bind("layout", func() { day.SetHorizontal(!day.Horizontal()) }, "f3")
	if ranges {
		p.legend, p.short = "enter edit/keep · tab move · F3 layout · ctrl-s/F10 save · esc undo/cancel", "enter edit · F10 save · esc"
		p.app.Keymap().Bind("save", func() {
			if day.Err() == nil {
				p.submitted = true
			}
		}, "ctrl+s", "f10")
	} else {
		p.legend = "arrows move · F3 layout · enter choose · esc cancel"
		day.OnSelect = func(int) { p.submitted = true }
	}
	return p, day, nil
}
