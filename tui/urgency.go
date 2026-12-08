package tui

import (
	"time"

	"github.com/mittwald/cli-kit/theme"
)

// UrgencySteps are the ages at which Theme.UrgencyStyle turns from one
// step to the next: an hour, eight hours and a day.
var UrgencySteps = []time.Duration{time.Hour, 8 * time.Hour, 24 * time.Hour}

// UrgencyStyle is the step of Urgency for something that has waited this
// long, such as a ticket in a column of ages: the first below steps[0],
// the next from each step on, up to the last. Without steps, UrgencySteps
// apply. It is the reverse of the usual highlight of what is fresh: what
// has waited long stands out. A theme without Urgency, such as one made
// by hand, takes Success, Warning, Warning and Error in bold.
func (th Theme) UrgencyStyle(waited time.Duration, steps ...time.Duration) theme.Style {
	if len(steps) == 0 {
		steps = UrgencySteps
	}
	scale := th.Urgency
	if scale == ([4]theme.Style{}) {
		scale = [4]theme.Style{th.Success, th.Warning, th.Warning, theme.Join(theme.Bold, th.Error)}
	}
	i := 0
	for i < len(steps) && i < len(scale)-1 && waited >= steps[i] {
		i++
	}
	return scale[i]
}
