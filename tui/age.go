package tui

import (
	"time"

	"github.com/mittwald/cli-kit/theme"
)

// AgeSteps are the ages at which Theme.AgeStyle turns from fresh to the
// next step: an hour, eight hours and a day.
var AgeSteps = [3]time.Duration{time.Hour, 8 * time.Hour, 24 * time.Hour}

// AgeStyle is the style of Ages for how long something has waited, such as
// the age of a ticket in a column: the first below steps[0], the last from
// steps[2] on. Without steps, AgeSteps apply. It is the reverse of the
// usual highlight of what is fresh: what has waited long stands out.
func (th Theme) AgeStyle(waited time.Duration, steps ...time.Duration) theme.Style {
	limits := AgeSteps[:]
	if len(steps) > 0 {
		limits = steps
	}
	i := 0
	for i < len(limits) && i < len(th.Ages)-1 && waited >= limits[i] {
		i++
	}
	return th.Ages[i]
}
