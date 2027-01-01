package tui

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// AgeFormat controls the display of an elapsed duration.
type AgeFormat string

const (
	// AgeCompact shows "1d 2h 30m".
	AgeCompact AgeFormat = "compact"
	// AgeLong shows "1 day, 2 hours, 30 minutes".
	AgeLong AgeFormat = "long"
)

const (
	dayDuration = 24 * time.Hour
	maxAge      = math.MaxInt64 - math.MaxInt64%time.Second
)

// As in format.Age, months and years are fixed spans, not calendar arithmetic.
var ageUnits = [...]struct {
	size        time.Duration
	short, name string
}{
	{365 * dayDuration, "y", "year"},
	{30 * dayDuration, "mo", "month"},
	{dayDuration, "d", "day"},
	{time.Hour, "h", "hour"},
	{time.Minute, "m", "minute"},
	{time.Second, "s", "second"},
}

// FormatAge displays a nonnegative age to whole seconds. A positive
// maxUnits limits the number of nonzero parts, rounding down.
func FormatAge(age time.Duration, style AgeFormat, maxUnits int) string {
	var parts []string
	for _, u := range ageUnits {
		count := age / u.size
		if count == 0 && (u.size != time.Second || len(parts) != 0) {
			continue
		}
		part := strconv.FormatInt(int64(count), 10)
		if style == AgeLong {
			part += " " + u.name
			if count != 1 {
				part += "s"
			}
		} else {
			part += u.short
		}
		parts = append(parts, part)
		if len(parts) == maxUnits {
			break
		}
		age %= u.size
	}
	if style == AgeLong {
		return strings.Join(parts, ", ")
	}
	return strings.Join(parts, " ")
}

// AgeLine uses the field's normal text color for numbers and the same
// muted style as a numeric input's unit for suffixes and full unit names.
func (th Theme) AgeLine(text string) Line {
	var line Line
	start := 0
	for _, m := range ageToken.FindAllStringSubmatchIndex(text, -1) {
		unit := text[m[2]:m[3]]
		if ageUnit(strings.ToLower(unit)) == 0 {
			continue
		}
		line = append(line,
			Span{Text: text[start:m[2]]},
			Span{Text: unit, Style: th.Muted})
		start = m[3]
	}
	if start < len(text) {
		line = append(line, Span{Text: text[start:]})
	}
	return line
}

var ageToken = regexp.MustCompile(`[0-9]*[.,]?[0-9]+\s*([a-zA-Z]+)`)

var agePart = regexp.MustCompile(`^([0-9]+(?:[.,][0-9]+)?|[.,][0-9]+)\s*([a-z]*)`)
var errAge = errors.New("enter an age, e.g. 2d 3h or 90m")

func ageUnit(name string) time.Duration {
	for _, u := range ageUnits {
		if name == u.short || name == u.name || name == u.name+"s" {
			return u.size
		}
	}
	switch name {
	case "sec", "secs":
		return time.Second
	case "min", "mins":
		return time.Minute
	case "hr", "hrs":
		return time.Hour
	case "w", "week", "weeks":
		return 7 * dayDuration
	}
	return 0
}

// ParseAge reads durations such as "1h30m", "1.5 hours" or "2 days, 5 minutes".
// Bare numbers are seconds. A day is 24 hours, a month 30 days and a year
// 365 days. Negative and fractional-second ages are rejected.
func ParseAge(text string) (time.Duration, error) {
	return parseAge(text, time.Second)
}

func parseAge(text string, bare time.Duration) (time.Duration, error) {
	s := strings.TrimSpace(strings.ToLower(text))
	s = strings.TrimPrefix(s, "+")
	var total time.Duration
	for first := true; ; first = false {
		m := agePart.FindStringSubmatch(s)
		if m == nil {
			return 0, errAge
		}
		s = strings.TrimSpace(s[len(m[0]):])
		unit := ageUnit(m[2])
		if m[2] == "" && first && s == "" {
			unit = bare
		}
		if unit == 0 {
			return 0, errAge
		}
		// Work in integer seconds to avoid both floating-point drift and
		// duration overflow on large or fractional input.
		whole, frac, _ := strings.Cut(strings.ReplaceAll(m[1], ",", "."), ".")
		num, err := strconv.ParseInt("0"+whole, 10, 64)
		if err != nil || num > int64((maxAge-total)/unit) {
			return 0, errors.New("age is too large")
		}
		total += time.Duration(num) * unit
		frac = strings.TrimRight(frac, "0")
		if frac != "" {
			if len(frac) > 9 {
				return 0, errors.New("use whole seconds")
			}
			f, _ := strconv.ParseInt(frac+strings.Repeat("0", 9-len(frac)), 10, 64)
			extra := time.Duration(f) * (unit / time.Second)
			if extra%time.Second != 0 {
				return 0, errors.New("use whole seconds")
			}
			if extra > maxAge-total {
				return 0, errors.New("age is too large")
			}
			total += extra
		}
		if s == "" {
			return total, nil
		}
		s = strings.TrimSpace(strings.TrimPrefix(s, ","))
	}
}

// AgeInput edits an elapsed duration, with the same keys, presets and
// read-only editing as NumberInput. A bare number uses the largest of
// days, hours, minutes or seconds that divides the step evenly. Tab
// formats typed text in place. Once formatted, Tab moves to the next field.
type AgeInput struct {
	stepInput[time.Duration, *AgeInput]
	style AgeFormat
	units int
}

// NewAgeInput starts with one-second steps and all units visible.
func NewAgeInput(value time.Duration) *AgeInput {
	n := &AgeInput{}
	n.init(n, value, 0, maxAge, time.Second)
	n.styleText = Theme.AgeLine
	n.keys.Bind("complete", func() {
		if n.Err() == nil {
			// Keep any read-only edit session open for Enter or Esc.
			n.SetValue(n.Value())
		}
	}, "tab").When(n.Editing).InGroup("Input")
	return n
}

// SetStep sets a positive, whole-second increment.
func (n *AgeInput) SetStep(step time.Duration) *AgeInput { n.step = step; return n }

// SetFormat selects AgeCompact (default) or AgeLong.
func (n *AgeInput) SetFormat(style AgeFormat) *AgeInput { n.style = style; return n }

// SetMaxUnits limits the visible parts. Zero shows all. The editable
// text, presets and returned value always preserve the full duration.
func (n *AgeInput) SetMaxUnits(limit int) *AgeInput { n.units = max(limit, 0); return n }

func (n *AgeInput) format(v time.Duration) string {
	if n.valid(v) != nil {
		return v.String()
	}
	return FormatAge(v, n.style, n.units)
}

func (n *AgeInput) exact(v time.Duration) string {
	if n.valid(v) != nil {
		return v.String()
	}
	return FormatAge(v, n.style, 0)
}

func (n *AgeInput) parse() (time.Duration, error) {
	if n.edit == nil {
		return n.value, n.valid(n.value)
	}
	for _, unit := range []time.Duration{dayDuration, time.Hour, time.Minute, time.Second} {
		if n.step%unit == 0 {
			return parseAge(n.edit.String(), unit)
		}
	}
	return 0, errAge
}

func (n *AgeInput) next(v time.Duration, steps int) time.Duration {
	if steps > 0 && n.step > (maxAge-v)/time.Duration(steps) {
		return maxAge
	}
	if steps < 0 && n.step > v/time.Duration(-steps) {
		return 0
	}
	return v + time.Duration(steps)*n.step
}

func (n *AgeInput) valid(v time.Duration) error {
	if v < 0 || v%time.Second != 0 {
		return errors.New("use a nonnegative age in whole seconds")
	}
	return nil
}

// ConfigErr checks bounds, step and display format.
func (n *AgeInput) ConfigErr() error {
	if n.step <= 0 || n.step%time.Second != 0 {
		return errors.New("use a positive step in whole seconds")
	}
	if n.min > n.max || n.valid(n.min) != nil || n.valid(n.max) != nil {
		return errors.New("invalid age bounds")
	}
	if n.style != "" && n.style != AgeCompact && n.style != AgeLong {
		return errors.New("invalid age format")
	}
	return nil
}
