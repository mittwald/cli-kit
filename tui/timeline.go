package tui

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Timeline shows one day's alternating in and out punches. Gaps between
// periods are breaks. An odd final punch is running if a reference clock
// is supplied, otherwise its end is missing.
type Timeline struct {
	punches                                  []time.Time
	reference                                time.Time
	horizontal, ranges, disabled, typeToEdit bool
	selected                                 int
	pendingFocus                             bool
	app                                      *App
	keys                                     *Keymap
	fields                                   []Widget
	endpoints                                []*DateTimeInput
	configErr                                error

	stamps, durations []timelineLabel
	work, rest        timelineLabel
	lastEdit          time.Time
	hits              []timelineHit

	// OnChange receives a copy after each valid edit, including an undo.
	OnChange func([]time.Time)
	// OnSelect receives the index of the punch chosen with Enter or Space.
	OnSelect func(int)
}

// NewTimeline creates a read-only punch browser. Punches must be ordered
// whole minutes on one day, in the same location. A zero reference leaves
// an unmatched start uncounted. The reference is never itself a punch.
func NewTimeline(punches []time.Time, reference time.Time) *Timeline {
	s := &Timeline{keys: NewKeymap(), reference: reference.Truncate(time.Minute)}
	browse := s.CanFocus
	s.keys.Bind("prev", func() { s.SetSelected(s.selected - 1) }, "up", "left").When(browse).InGroup("Timeline")
	s.keys.Bind("next", func() { s.SetSelected(s.selected + 1) }, "down", "right").When(browse).InGroup("Timeline")
	s.keys.Bind("first", func() { s.SetSelected(0) }, "home").When(browse).Hide()
	s.keys.Bind("last", func() { s.SetSelected(len(s.punches) - 1) }, "end").When(browse).Hide()
	s.keys.Bind("choose", func() { s.OnSelect(s.selected) }, "enter", "space").When(func() bool { return browse() && s.OnSelect != nil }).InGroup("Timeline")
	s.SetValue(punches)
	return s
}

// NewTimelineInput creates a timeline of editable periods. Each period
// starts locked. Enter edits or saves, and Esc restores both endpoints.
func NewTimelineInput(punches []time.Time, reference time.Time) *Timeline {
	return NewTimeline(punches, reference).SetRanges(true)
}

// SetValue replaces all punches without calling OnChange. Check Err for
// invalid input. An empty slice displays an empty day.
func (s *Timeline) SetValue(punches []time.Time) {
	owner := s.focusLayer()
	s.selected = min(max(0, s.Selected()), max(0, len(punches)-1))
	// Children can outlive this day. Disconnect the callbacks installed
	// by makeFields before their indexes refer to different punches.
	for _, d := range s.endpoints {
		d.app, d.timelineRef, d.punchDraft = nil, nil, nil
		if d.span == nil {
			d.Validate, d.OnChange = nil, nil
		} else if d == d.span.start {
			d.span.Validate, d.span.OnChange = nil, nil
		}
		if d.session != nil {
			d.session.active = false
			d.session.neighbors = nil
		}
	}
	s.punches = slices.Clone(punches)
	s.fields, s.endpoints = nil, nil
	s.stamps = make([]timelineLabel, len(punches))
	s.durations = make([]timelineLabel, len(punches))
	s.lastEdit = time.Time{}
	s.work, s.rest = timelineLabel{}, timelineLabel{}
	s.configErr = s.checkDay()
	if s.configErr == nil && len(punches) > 0 {
		if s.ranges {
			s.makeFields()
		}
		s.updateLabels(time.Time{})
	}
	if owner != nil {
		s.focusSelected(owner)
	}
}

// Value returns a copy of the last valid punch times, including valid
// edits in progress. Check Err before accepting them.
func (s *Timeline) Value() []time.Time { return slices.Clone(s.punches) }

func (s *Timeline) checkDay() error {
	for i, t := range s.punches {
		if t.Second() != 0 || t.Nanosecond() != 0 {
			return fmt.Errorf("punch %d: use whole minutes", i+1)
		}
		if t.Location() != s.punches[0].Location() || !civilDay(t).Equal(civilDay(s.punches[0])) {
			return errors.New("punches must share a day and location")
		}
		if i > 0 && !s.punches[i-1].Before(t) {
			return fmt.Errorf("punch %d must follow %s", i+1, timelineClock(s.punches[i-1]))
		}
	}
	if s.running() {
		last := s.punches[len(s.punches)-1]
		now := s.reference.In(last.Location())
		if !civilDay(last).Equal(civilDay(now)) || now.Before(last) {
			return errors.New("reference must be on the same day at or after the last punch")
		}
		s.reference = now
	}
	return nil
}

func timelineMinutes(t time.Time) int { return t.Hour()*60 + t.Minute() }
func (s *Timeline) running() bool     { return len(s.punches)%2 == 1 && !s.reference.IsZero() }
func (s *Timeline) missing() bool     { return len(s.punches)%2 == 1 && s.reference.IsZero() }

// SetReference updates the provisional end of a running interval. A zero
// time marks a missing end. Completed days use the final punch as their
// clock. Seconds are discarded. If undo restores a punch later than the
// new reference, Err reports the conflict.
func (s *Timeline) SetReference(ref time.Time) *Timeline {
	s.reference = ref.Truncate(time.Minute)
	if len(s.punches)%2 == 0 {
		// Keep the clock for a later SetValue with an unmatched punch.
		return s
	}
	if s.configErr != nil {
		s.SetValue(s.punches)
		return s
	}
	if s.running() {
		s.reference = s.reference.In(s.punches[0].Location())
	}
	// Reparse live text and retry an adjustment that was beyond the old
	// reference. Changing the start also refreshes the end. Callers can
	// unlock multiple periods through Children, so visit each one once.
	for i := 0; i < len(s.endpoints); i += 2 {
		if d := s.endpoints[i]; s.ranges && !d.ReadOnly() {
			d.refreshEdit(false)
		}
	}
	if s.checkDay() != nil {
		// If the preview no longer fits, keep the edit open against the
		// original start when possible. Esc can then undo the preview.
		if last := len(s.endpoints) - 1; last >= 0 && !s.endpoints[last].ReadOnly() {
			s.edit(last, true, s.endpoints[last].originalPunch())
		}
		if s.checkDay() != nil {
			s.SetValue(s.punches)
			return s
		}
	}
	s.updateLabels(time.Time{})
	return s
}

// A permanently editable endpoint keeps its stored value during text
// previews. A locked field also snapshots adjustments for undo.
func (d *DateTimeInput) originalPunch() time.Time {
	if d.session == nil || !d.session.active {
		return d.value
	}
	if d.span != nil && d == d.span.end {
		return d.session.last
	}
	return d.session.first
}

func (s *Timeline) clock() time.Time {
	if s.running() {
		return s.reference
	}
	// Live previews update punches. Keep relative expressions anchored
	// to the last punch as it was when the edit began.
	last := len(s.punches) - 1
	if last < len(s.endpoints) {
		return s.endpoints[last].originalPunch()
	}
	return s.punches[last]
}

// Err reports invalid punch data or an invalid field being edited.
func (s *Timeline) Err() error {
	if s.configErr != nil {
		return s.configErr
	}
	if !s.ranges {
		return nil
	}
	for i := 0; i < len(s.endpoints); i += 2 {
		d := s.endpoints[i]
		if d.ReadOnly() {
			continue
		}
		if d.span == nil {
			return d.Err()
		}
		if err := d.span.Err(); err != nil {
			return err
		}
	}
	return nil
}

// SetHorizontal shows an elapsed-time strip when space permits.
func (s *Timeline) SetHorizontal(on bool) *Timeline { s.horizontal = on; return s }

// Horizontal reports whether the elapsed-time strip was requested.
func (s *Timeline) Horizontal() bool { return s.horizontal }

// SetRanges switches between the punch browser and editable periods.
func (s *Timeline) SetRanges(on bool) *Timeline {
	if s.ranges != on {
		owner := s.focusLayer()
		s.selected = max(0, s.Selected())
		if !on {
			// Finish sessions even under a popup. Canceling one can roll
			// back earlier previews, so reset permanent editors only after
			// all the stored punches have settled.
			for i := 0; i < len(s.endpoints); i += 2 {
				s.endpoints[i].leaveFocus(nil)
			}
			for i := 0; i < len(s.endpoints); i += 2 {
				d := s.endpoints[i]
				if d.session != nil {
					continue
				}
				if d.span != nil {
					d.span.SetValue(s.punches[i], s.punches[i+1])
				} else {
					d.SetValue(s.punches[i])
				}
			}
		}
		s.ranges = on
		if on && len(s.fields) == 0 && len(s.punches) > 0 && s.configErr == nil {
			s.makeFields()
		}
		if owner != nil {
			s.focusSelected(owner)
		} else {
			s.pendingFocus = on && s.selected > 0
		}
	}
	return s
}

// Ranges reports whether the editable periods are shown.
func (s *Timeline) Ranges() bool { return s.ranges }

// SetTypeToEdit lets typing or pasting start an edit of a locked time.
func (s *Timeline) SetTypeToEdit(on bool) *Timeline {
	s.typeToEdit = on
	for _, d := range s.endpoints {
		d.SetTypeToEdit(on)
	}
	return s
}

// SetDisabled removes the timeline and its fields from the focus order.
func (s *Timeline) SetDisabled(on bool) *Timeline {
	s.disabled = on
	for _, d := range s.endpoints {
		d.SetDisabled(on)
	}
	return s
}

// Attach connects focus navigation to the containing application.
func (s *Timeline) Attach(app *App) {
	if s.app != app {
		s.app = app
		for _, d := range s.endpoints {
			d.app = app
		}
	}
}

// Children returns the visible range fields.
func (s *Timeline) Children() []Widget {
	if s.ranges && s.configErr == nil {
		return s.fields
	}
	return nil
}

// CanFocus lets the browser take focus. The range editor focuses its fields.
func (s *Timeline) CanFocus() bool {
	return !s.disabled && !s.ranges && s.configErr == nil && len(s.punches) > 0
}

// Enter at a requested punch once, then use ordinary endpoint order.
// Explicit mouse focus on a different endpoint takes precedence.
func (s *Timeline) initialFocus() Focusable {
	if !s.pendingFocus || !s.ranges || s.disabled || s.configErr != nil || len(s.endpoints) == 0 {
		return nil
	}
	if s.focusLayer() != nil {
		s.pendingFocus = false
		return nil
	}
	return s.endpoints[s.selected]
}

// Keymap returns the browser shortcuts.
func (s *Timeline) Keymap() *Keymap { return s.keys }

// HandleKey leaves navigation to the keymap.
func (*Timeline) HandleKey(Key) bool { return false }

// A popup temporarily covers the timeline's focus. Keep its endpoint
// in sync with the selection without taking focus away from the popup.
func (s *Timeline) focusLayer() *layer {
	if s.app != nil {
		for _, l := range slices.Backward(s.app.layers) {
			if !l.closing && pathTo(s, l.focus) != nil && pathTo(l.w, s) != nil {
				return l
			}
		}
	}
	return nil
}

func (s *Timeline) rememberFocus(f Focusable) {
	for i, field := range s.endpoints {
		if field == f {
			s.selected, s.pendingFocus = i, false
			return
		}
	}
}

// Selected returns the focused punch index or -1 on an empty day.
func (s *Timeline) Selected() int {
	if len(s.punches) == 0 {
		return -1
	}
	return s.selected
}

// SetSelected moves to a punch, clamped to the available indexes.
func (s *Timeline) SetSelected(i int) {
	s.selected = min(max(i, 0), max(0, len(s.punches)-1))
	if owner := s.focusLayer(); owner != nil {
		s.focusSelected(owner)
	} else {
		s.pendingFocus = s.ranges
	}
}

func (s *Timeline) focusSelected(owner *layer) {
	s.pendingFocus = false
	if s.disabled || s.configErr != nil || len(s.punches) == 0 {
		return
	}
	if s.ranges {
		s.app.setFocus(owner, s.endpoints[s.selected])
	} else {
		s.app.setFocus(owner, s)
	}
}

// Editing reports whether a time range or unmatched start is unlocked.
func (s *Timeline) Editing() bool {
	if !s.ranges {
		return false
	}
	for _, d := range s.endpoints {
		if !d.ReadOnly() {
			return true
		}
	}
	return false
}

// A relative expression names an instant, even when two instants have
// the same wall clock. Only literal clocks need offset disambiguation.
func parseTimelineClock(text string, ref, base time.Time) (time.Time, error) {
	s := dateText(text)
	if delta, ok := clockDelta(s); ok {
		t := ref.In(base.Location()).Add(delta)
		if !civilDay(t).Equal(civilDay(base)) {
			return time.Time{}, errors.New("time must stay on the same day")
		}
		return t, nil
	}
	clock, ok := parseClock(s)
	if !ok {
		return time.Time{}, errors.New("use a time, e.g. 9:05, 1430 or 3pm")
	}
	if clock.Second() != 0 {
		return time.Time{}, errors.New("use whole minutes")
	}
	// Prefer the original UTC offset when a clock occurs twice. Resolve
	// against the value before the text edit, independent of previews.
	delta := timelineMinutes(clock) - timelineMinutes(base)
	if delta == 0 {
		return base, nil
	}
	candidate := base.Add(time.Duration(delta) * time.Minute)
	if civilDay(candidate).Equal(civilDay(base)) && timelineMinutes(candidate) == timelineMinutes(clock) {
		return candidate, nil
	}
	return combineDay(base, clock, base.Location())
}

func (s *Timeline) validate(i int, clocks ...time.Time) error {
	a := clocks[0]
	if i > 0 && !s.punches[i-1].Before(a) {
		return fmt.Errorf("start after %s", timelineClock(s.punches[i-1]))
	}
	if len(clocks) == 1 {
		if s.running() && (!civilDay(a).Equal(civilDay(s.reference)) || a.After(s.reference)) {
			return fmt.Errorf("start no later than %s", timelineClock(s.reference))
		}
		return nil
	}
	b := clocks[1]
	if !a.Before(b) {
		return errors.New("end must follow start")
	}
	if i+2 < len(s.punches) && !b.Before(s.punches[i+2]) {
		return fmt.Errorf("end before %s", timelineClock(s.punches[i+2]))
	}
	return nil
}

func (s *Timeline) makeFields() {
	for i := 0; i < len(s.punches); i += 2 {
		if i+1 == len(s.punches) {
			start := NewDateTimeInput(TimeOnly, s.clock()).SetReadOnly(true)
			start.timelineRef = s.clock
			start.SetValue(s.punches[i])
			start.Validate = func(t time.Time) error {
				// Undo must propagate the original value even if a changed
				// reference makes it invalid. Recheck the day on restoration.
				if start.restoringPunch() {
					return nil
				}
				return s.validate(i, t)
			}
			start.OnChange = func(t time.Time) { s.edit(i, start.restoringPunch(), t) }
			s.fields = append(s.fields, start)
			s.endpoints = append(s.endpoints, start)
			break
		}
		pair := NewDateTimeRangeInput(TimeOnly, s.clock()).SetReadOnly(true)
		pair.start.timelineRef, pair.end.timelineRef = s.clock, s.clock
		pair.SetValue(s.punches[i], s.punches[i+1])
		pair.Validate = func(a, b time.Time) error {
			// Undo also restores any previews that depended on this edit.
			if pair.ReadOnly() && len(pair.start.session.neighbors) > 0 {
				return nil
			}
			return s.validate(i, a, b)
		}
		pair.OnChange = func(a, b time.Time) { s.edit(i, pair.ReadOnly(), a, b) }
		s.fields = append(s.fields, pair)
		s.endpoints = append(s.endpoints, pair.start, pair.end)
	}
	for _, d := range s.endpoints {
		d.app = s.app
		d.SetDisabled(s.disabled).SetTypeToEdit(s.typeToEdit)
	}
}

func (s *Timeline) storePeriod(i int, session *dateEditSession, clocks ...time.Time) bool {
	changed := false
	for j, t := range clocks {
		if s.punches[i+j].Equal(t) {
			continue
		}
		if session != nil && session.active {
			if session.neighbors == nil {
				session.neighbors = make(map[int]time.Time)
			}
			if _, saved := session.neighbors[i+j]; !saved {
				session.neighbors[i+j] = s.punches[i+j]
			}
		}
		s.punches[i+j] = t
		changed = true
	}
	return changed
}

// Only adjacent periods depend on a changed boundary. A previously
// overlapping draft may now fit and free up its own neighbor in turn.
func (s *Timeline) syncNeighbor(i int, session *dateEditSession) bool {
	d := s.endpoints[i]
	if d.ReadOnly() {
		return false
	}
	if r := d.span; r != nil {
		if r.Err() != nil {
			return false
		}
		a, b := r.Value()
		return s.storePeriod(i, session, a, b)
	}
	return d.Err() == nil && s.storePeriod(i, session, d.Value())
}

// Esc locks a session-backed field or drops a permanent editor's text.
// Committing the text instead clears punchDraft in SetValue.
func (d *DateTimeInput) restoringPunch() bool {
	return d.ReadOnly() || d.punchDraft != nil && d.edit == nil
}

func (s *Timeline) edit(i int, rollback bool, clocks ...time.Time) {
	d := s.endpoints[i]
	session := d.session
	if session == nil && d.span == nil {
		if d.edit != nil && d.punchDraft == nil {
			d.punchDraft = &dateEditSession{active: true}
		}
		session = d.punchDraft
		if d.edit == nil {
			d.punchDraft = nil
		}
	}
	if !s.storePeriod(i, nil, clocks...) {
		return
	}
	// Esc and a retreating reference both restore the boundary and its
	// dependent previews together. Only Esc ends the edit session.
	if rollback && session != nil {
		for j, t := range session.neighbors {
			s.punches[j] = t
		}
		session.neighbors = nil
		// A relative start may now fit against the restored neighbor.
		// Resolve it before publishing the refreshed punches.
		if d.span == nil && d.edit != nil && d.Err() == nil {
			s.storePeriod(i, nil, d.Value())
		}
	}
	// Publish one consistent set of punches before notifying observers.
	for _, step := range []int{-2, 2} {
		for j := i + step; j >= 0 && j < len(s.endpoints); j += step {
			if !s.syncNeighbor(j, session) {
				break
			}
		}
	}
	if len(clocks) == 1 {
		s.configErr = s.checkDay()
	}
	if s.configErr == nil {
		s.lastEdit = time.Now()
		s.updateLabels(s.lastEdit)
	}
	if s.OnChange != nil {
		s.OnChange(s.Value())
	}
}

func (s *Timeline) duration(i int) int {
	if i+1 < len(s.punches) {
		return int(s.punches[i+1].Sub(s.punches[i]) / time.Minute)
	}
	if s.running() {
		return int(s.reference.Sub(s.punches[i]) / time.Minute)
	}
	return 0
}

// Totals returns elapsed presence and break durations. Missing out
// punches contribute no time. Invalid initial data has zero totals.
func (s *Timeline) Totals() (work, rest time.Duration) {
	if s.configErr == nil {
		for i := range s.punches {
			d := time.Duration(s.duration(i)) * time.Minute
			if i%2 == 0 {
				work += d
			} else {
				rest += d
			}
		}
	}
	return work, rest
}

func (s *Timeline) updateLabels(at time.Time) {
	for i, t := range s.punches {
		s.stamps[i].set(timelineClock(t), at)
		s.durations[i].set(timelineDuration(s.duration(i)), at)
	}
	work, rest := s.Totals()
	s.work.set(timelineDuration(int(work/time.Minute)), at)
	s.rest.set(timelineDuration(int(rest/time.Minute)), at)
}
