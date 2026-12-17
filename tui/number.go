package tui

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/mittwald/cli-kit/term"
)

// NumberInput edits a number with optional inclusive bounds and a unit.
// Type to replace, or press Left or Right to edit the formatted number.
// Up and Down adjust one step, PgUp and PgDown ten. Home and End jump
// to the bounds outside text editing. Esc discards a text edit.
type NumberInput struct {
	stepInput[float64, *NumberInput]
	places int
	total  big.Rat
}

// NewNumberInput starts at value with step 1 and no bounds.
func NewNumberInput(value float64) *NumberInput {
	n := &NumberInput{}
	n.init(n, value, math.Inf(-1), math.Inf(1), 1)
	return n
}

// SetStep sets a positive increment and the number of decimal places.
// For example, 0.25 displays 2 as 2.00. Typed numbers can fall between
// steps as long as they fit the precision and bounds. Small steps accumulate
// even when a single step rounds to the same float64.
func (n *NumberInput) SetStep(step float64) *NumberInput {
	n.step = step
	n.stepping = false
	_, fraction, _ := strings.Cut(decimal(step), ".")
	n.places = len(fraction)
	return n
}

// SetUnit displays a non-editable suffix such as "ms" or "GiB".
func (n *NumberInput) SetUnit(unit string) *NumberInput {
	n.unit = term.PlainLine(unit)
	return n
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func decimal(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (n *NumberInput) format(v float64) string {
	if v == 0 {
		v = 0 // Drop the sign of negative zero.
	}
	// Pad the shortest round-trip decimal. Formatting the float directly
	// at high precision can expose digits the editor rejects as inexact.
	s := decimal(v)
	_, fraction, dot := strings.Cut(s, ".")
	if !finite(v) || len(fraction) >= n.places {
		return s
	}
	if !dot {
		s += "."
	}
	return s + strings.Repeat("0", n.places-len(fraction))
}

func (n *NumberInput) exact(v float64) string { return n.format(v) }

func (n *NumberInput) next(v float64, steps int) float64 {
	// Keep the decimal total across adjustments. Feeding the rounded
	// float64 back into the sum can lose an entire step each time.
	if !n.stepping {
		n.total.SetString(decimal(v))
	}
	var delta big.Rat
	delta.SetString(decimal(n.step))
	delta.Mul(&delta, big.NewRat(int64(steps), 1))
	next, _ := n.total.Add(&n.total, &delta).Float64()
	// A slight overshoot can round to the bound itself. Discard only
	// the excess so steps away from that bound still accumulate.
	if finite(next) && (next == n.min || next == n.max) {
		var bound big.Rat
		bound.SetString(decimal(next))
		cmp := n.total.Cmp(&bound)
		if (next == n.min && cmp < 0) || (next == n.max && cmp > 0) {
			n.total.Set(&bound)
		}
	}
	return next
}

func (n *NumberInput) valid(v float64) error {
	if !finite(v) {
		return errors.New("enter a number")
	}
	if n.excess(decimal(v)) {
		return errors.New("too many decimal places")
	}
	return nil
}

func (n *NumberInput) excess(s string) bool {
	_, fraction, _ := strings.Cut(s, ".")
	return len(strings.TrimRight(fraction, "0")) > n.places
}

func (n *NumberInput) parse() (float64, error) {
	v, s := n.value, decimal(n.value)
	if n.edit != nil {
		s = strings.ReplaceAll(n.edit.String(), ",", ".")
		var err error
		v, err = strconv.ParseFloat(s, 64)
		if err != nil || strings.Trim(s, "+-0123456789.") != "" {
			return 0, errors.New("enter a number")
		}
	}
	if !finite(v) {
		return 0, errors.New("enter a number")
	}
	if n.excess(s) {
		if n.places == 0 {
			return 0, errors.New("enter a whole number")
		}
		return 0, fmt.Errorf("use at most %d decimal places", n.places)
	}
	// A long integer or fraction can round to a different decimal
	// when parsed as float64. Never silently commit that other value.
	if n.edit != nil && len(s) > 15 && significantDigits(s) != significantDigits(decimal(v)) {
		return 0, errors.New("too many significant digits")
	}
	return v, nil
}

func significantDigits(s string) string {
	s = strings.TrimLeft(s, "+-0")
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// ConfigErr checks the step and bounds independently of the current
// value. Both limits must be expressible at the step's precision.
func (n *NumberInput) ConfigErr() error {
	if !finite(n.step) || n.step <= 0 {
		return errors.New("step must be positive and finite")
	}
	if !(n.min <= n.max) || math.IsInf(n.min, 1) || math.IsInf(n.max, -1) {
		return errors.New("invalid number bounds")
	}
	if n.excess(decimal(n.min)) || n.excess(decimal(n.max)) {
		return errors.New("bounds have more decimal places than the step")
	}
	return nil
}
