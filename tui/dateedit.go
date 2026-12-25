package tui

import (
	"strings"
	"time"
	"unicode"
)

type datePair struct {
	first, last time.Time
}

// A range shares one edit session so calendar picks and pasted pairs
// can be undone together, even after moving between endpoints.
type dateEditSession struct {
	active bool
	datePair
	// Punches before this preview, including periods edited later.
	punches []punchSnapshot
}

// SetReadOnly keeps the field focusable, requiring Enter, e or i before
// editing. While locked, the arrows move focus in Tab order.
// Calendar shortcuts unlock and open the calendar in one step.
// Enter saves and locks again. Esc restores the original value.
func (d *DateTimeInput) SetReadOnly(on bool) *DateTimeInput {
	if d.span != nil {
		d.span.SetReadOnly(on)
	} else if on != (d.session != nil) {
		d.session = nil
		if on {
			if d.timeline != nil {
				d.resetPeriod()
			} else {
				d.finishText()
			}
			d.session = &dateEditSession{}
		}
	}
	return d
}

// SetReadOnly protects both endpoints as one [DateTimeInput] edit.
// Tab can move between them. Enter saves both and Esc restores both.
func (r *DateTimeRangeInput) SetReadOnly(on bool) *DateTimeRangeInput {
	if on == (r.start.session != nil) {
		return r
	}
	var session *dateEditSession
	if on {
		if r.start.timeline != nil {
			r.start.resetPeriod()
		} else if r.original != nil && r.Err() != nil {
			r.SetValue(r.original.first, r.original.last)
		}
		r.start.finishText()
		r.end.finishText()
		r.original = nil
		session = &dateEditSession{}
	}
	r.start.session, r.end.session = session, session
	return r
}

// SetTypeToEdit lets a locked field start a replacement on a letter,
// digit, +, -, / or . Typing e or i still unlocks the existing value.
// The default leaves other printable keys available to application shortcuts.
func (d *DateTimeInput) SetTypeToEdit(on bool) *DateTimeInput {
	d.typeToEdit = on
	return d
}

// SetTypeToEdit enables direct entry on both locked endpoints.
func (r *DateTimeRangeInput) SetTypeToEdit(on bool) *DateTimeRangeInput {
	r.start.SetTypeToEdit(on)
	r.end.SetTypeToEdit(on)
	return r
}

func (d *DateTimeInput) startsEntry(r rune) bool {
	return d.typeToEdit && (unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("+-/.", r))
}

// ReadOnly reports whether the field is currently locked.
func (d *DateTimeInput) ReadOnly() bool { return d.session != nil && !d.session.active }

// ReadOnly reports whether the range is currently locked.
func (r *DateTimeRangeInput) ReadOnly() bool { return r.start.ReadOnly() }

func (d *DateTimeInput) beginEdit() {
	if !d.ReadOnly() {
		return
	}
	// Give each edit its own identity so an old calendar cannot apply
	// a selection to a later edit of the same field.
	s := &dateEditSession{active: true}
	d.pendingI = false
	if d.span == nil {
		d.session = s
		s.first = d.value
	} else {
		d.span.start.session, d.span.end.session = s, s
		s.first, s.last = d.span.start.value, d.span.end.value
	}
	if d.timeline != nil {
		s.punches = d.timeline.snapshotPunches()
	}
}

func (d *DateTimeInput) finishText() {
	if d.edit != nil {
		d.SetValue(d.calendarValue())
		if d.span != nil {
			d.span.acceptPair()
		}
	}
}

func (d *DateTimeInput) saveEdit() bool {
	if d.span != nil {
		if d.span.Err() != nil {
			return false
		}
		d.span.start.finishText()
		d.span.end.finishText()
	} else {
		if d.Err() != nil {
			return false
		}
		d.finishText()
	}
	d.session.active = false
	d.session.punches = nil
	return true
}

func (d *DateTimeInput) cancelEdit() {
	if d.timeline != nil {
		d.cancelPunch()
		return
	}
	s := d.session
	s.active = false
	if d.span != nil {
		d.span.SetValue(s.first, s.last)
		d.span.changed()
	} else {
		d.SetValue(s.first)
		d.changed()
	}
}

// Moving between endpoints or into a popup keeps the same edit alive.
// Leaving the control accepts valid input and drops an incomplete edit.
func (d *DateTimeInput) leaveFocus(next Focusable) {
	if d.session == nil || !d.session.active {
		return
	}
	if d.span != nil && (next == d.span.start || next == d.span.end) {
		return
	}
	if !d.saveEdit() {
		d.cancelEdit()
	}
}
