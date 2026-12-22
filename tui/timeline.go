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
	published                                []time.Time
	reference                                time.Time
	horizontal, ranges, disabled, typeToEdit bool
	selected                                 int
	pendingFocus                             bool
	app                                      *App
	keys                                     *Keymap
	fields                                   []Widget
	endpoints                                []*DateTimeInput
	configErr                                error
	referenceErr                             error
	refreshing                               bool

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
	// Explicit replacements establish a new baseline without notifying.
	s.referenceErr = nil
	s.published = slices.Clone(punches)
	s.resetFields(s.published)
}

func (s *Timeline) resetFields(punches []time.Time) {
	owner := s.focusLayer()
	s.selected = min(max(0, s.Selected()), max(0, len(punches)-1))
	// Children can outlive this day. Disconnect the callbacks installed
	// by makeFields before their indexes refer to different punches.
	for _, d := range s.endpoints {
		d.app, d.timeline, d.punchDraft = nil, nil, nil
		if d.span == nil {
			d.Validate, d.OnChange = nil, nil
		} else if d == d.span.start {
			d.span.Validate, d.span.OnChange = nil, nil
		}
		if d.session != nil {
			d.session.active = false
			d.session.punches = nil
		}
	}
	s.punches = punches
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

func checkPunches(punches []time.Time) error {
	for i, t := range punches {
		if t.Second() != 0 || t.Nanosecond() != 0 {
			return fmt.Errorf("punch %d: use whole minutes", i+1)
		}
		if t.Location() != punches[0].Location() || !civilDay(t).Equal(civilDay(punches[0])) {
			return errors.New("punches must share a day and location")
		}
		if i > 0 && !punches[i-1].Before(t) {
			return fmt.Errorf("punch %d must follow %s", i+1, timelineClock(punches[i-1]))
		}
	}
	return nil
}

func (s *Timeline) checkDay() error {
	if err := checkPunches(s.punches); err != nil {
		return err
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
// clock. Seconds are discarded. If a new reference cannot accommodate
// the day during editing, Err reports the conflict and the previous
// clock and drafts stay in effect until the next reference update.
func (s *Timeline) SetReference(ref time.Time) *Timeline {
	previous := s.reference
	s.referenceErr = nil
	s.reference = ref.Truncate(time.Minute)
	if len(s.punches)%2 == 0 {
		// Keep the clock for a later SetValue with an unmatched punch.
		return s
	}
	if s.configErr != nil {
		// A previously invalid undo may now be ready to publish.
		s.resetFields(s.punches)
		s.publish()
		return s
	}
	if s.running() {
		s.reference = s.reference.In(s.punches[0].Location())
	}
	// A clock before the final punch may still fit after re-evaluating
	// "now" or undoing a preview. Stage the entire change in that case.
	var restore func()
	if s.Editing() && s.checkDay() != nil {
		restore = s.checkpointDrafts()
	}
	// Recompute all drafts and any rollback as one change. Intermediate
	// periods can still refer to the previous clock.
	s.refreshing = true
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
			d := s.endpoints[last]
			s.edit(last, d.punchSession(), d.originalPunch())
		}
	}
	s.refreshing = false
	if restore != nil {
		if err := s.checkDay(); err != nil {
			restore()
			s.reference, s.referenceErr = previous, err
			return s
		}
	}
	s.publish()
	return s
}

// A refresh replaces punch slices, cached previews and sometimes whole
// text editors (when a pasted pair becomes parseable). Keep their original
// identities so a rejected clock cannot end an edit or change its undo.
func (s *Timeline) checkpointDrafts() func() {
	punches := s.punches
	var undo []func()
	for _, d := range s.endpoints {
		if d.ReadOnly() {
			continue
		}
		field := *d
		var original *datePair
		if d.span != nil {
			original = d.span.original
		}
		undo = append(undo, func() {
			*d = field
			if d.span != nil {
				d.span.original = original
			}
		})
	}
	return func() {
		s.punches = punches
		for _, revert := range undo {
			revert()
		}
	}
}

// The timeline stores the last validated period as a unit. Locking or
// hiding its editors must not commit an individually parseable endpoint.
func (d *DateTimeInput) resetPeriod() {
	punches := d.timeline.punches
	if r := d.span; r != nil {
		r.SetValue(punches[r.start.punchIndex], punches[r.end.punchIndex])
	} else {
		d.SetValue(punches[d.punchIndex])
	}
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
	if s.referenceErr != nil {
		return s.referenceErr
	}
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
				d.resetPeriod()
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
			start.timeline, start.punchIndex = s, i
			start.SetValue(s.punches[i])
			start.Validate = func(t time.Time) error { return s.validate(i, t) }
			start.OnChange = func(t time.Time) { s.edit(i, nil, t) }
			s.fields = append(s.fields, start)
			s.endpoints = append(s.endpoints, start)
			break
		}
		pair := NewDateTimeRangeInput(TimeOnly, s.clock()).SetReadOnly(true)
		pair.start.timeline, pair.start.punchIndex = s, i
		pair.end.timeline, pair.end.punchIndex = s, i+1
		pair.SetValue(s.punches[i], s.punches[i+1])
		pair.Validate = func(a, b time.Time) error { return s.validate(i, a, b) }
		pair.OnChange = func(a, b time.Time) { s.edit(i, nil, a, b) }
		s.fields = append(s.fields, pair)
		s.endpoints = append(s.endpoints, pair.start, pair.end)
	}
	for _, d := range s.endpoints {
		d.app = s.app
		d.SetDisabled(s.disabled).SetTypeToEdit(s.typeToEdit)
	}
}

// A pasted pair stores its original clocks separately from the text
// editors, which already hold the pasted start.
func (d *DateTimeInput) committedPunch() time.Time {
	if r := d.span; r != nil && r.original != nil {
		if d == r.start {
			return r.original.first
		}
		return r.original.last
	}
	return d.originalPunch()
}

// The editor survives changes to the text, but not Esc or a commit.
// Formatted adjustments and pasted pairs have their own undo owners.
func (d *DateTimeInput) draftID() any {
	if d.edit != nil {
		return d.edit
	}
	if d.session != nil && d.session.active {
		return d.session
	}
	if d.span != nil && d.span.original != nil {
		return d.span.original
	}
	return nil
}

// Only the same live draft can reuse a preview from before the edit.
type punchSnapshot struct {
	preview, committed time.Time
	draft              any
}

func (s *Timeline) snapshotPunches() []punchSnapshot {
	snapshot := make([]punchSnapshot, len(s.punches))
	for i, t := range s.punches {
		d := s.endpoints[i]
		snapshot[i] = punchSnapshot{t, d.committedPunch(), d.draftID()}
	}
	return snapshot
}

func (d *DateTimeInput) punchSession() *dateEditSession {
	if d.session != nil {
		return d.session
	}
	return d.punchDraft
}

// Undo may invalidate drafts on either side, including drafts started
// after this one. Restore just the overlapping periods from the snapshot.
// A saved edit is never rolled back to make another field fit.
func (s *Timeline) restoreNeighbors(next []time.Time, i int, original []punchSnapshot) bool {
	for _, step := range []int{-2, 2} {
		for j := i + step; j >= 0 && j < len(next); j += step {
			boundary := max(j, j-step)
			if next[boundary-1].Before(next[boundary]) {
				break
			}
			if len(original) != len(next) {
				return false
			}
			// A later edit may have been saved and reopened. Check the
			// actual boundary, not just whether the period is editing.
			if step < 0 {
				if !s.endpoints[boundary-1].committedPunch().Before(next[boundary]) {
					return false
				}
			} else if !next[boundary-1].Before(s.endpoints[boundary].committedPunch()) {
				return false
			}
			for k := j; k < min(j+2, len(next)); k++ {
				d := s.endpoints[k]
				committed := d.committedPunch()
				if !d.canRevert() || next[k].Equal(committed) {
					continue
				}
				if original[k].draft == d.draftID() && committed.Equal(original[k].committed) {
					next[k] = original[k].preview
				} else {
					next[k] = committed
				}
			}
		}
	}
	return checkPunches(next) == nil
}

func (s *Timeline) storePeriod(i int, clocks ...time.Time) bool {
	dst := s.punches[i : i+len(clocks)]
	if slices.Equal(dst, clocks) {
		return false
	}
	copy(dst, clocks)
	return true
}

// Only adjacent periods depend on a changed boundary. A previously
// overlapping draft may now fit and free up its own neighbor in turn.
func (s *Timeline) syncNeighbor(i int) bool {
	d := s.endpoints[i]
	if d.ReadOnly() {
		return false
	}
	if r := d.span; r != nil {
		if r.Err() != nil {
			return false
		}
		a, b := r.Value()
		return s.storePeriod(i, a, b)
	}
	return d.Err() == nil && s.storePeriod(i, d.Value())
}

// Esc restores the edit before validating it against its neighbors. The
// usual OnChange path only receives already valid periods, so it cannot
// resolve an overlap caused by the cancellation itself.
func (d *DateTimeInput) cancelPunch() {
	s, r, undo := d.timeline, d.span, d.punchSession()
	switch {
	case d.session != nil:
		d.session.active = false
		if r == nil {
			d.SetValue(undo.first)
		} else {
			r.SetValue(undo.first, undo.last)
		}
	case r != nil && r.original != nil:
		// Splitting a pair moves the draft into the end field.
		if r.end.punchDraft != nil {
			undo = r.end.punchDraft
		}
		r.SetValue(r.original.first, r.original.last)
	default:
		d.edit, d.punchDraft = nil, nil
		d.refreshEnd()
	}
	if undo == nil {
		undo = &dateEditSession{}
	}
	if r == nil {
		s.edit(d.punchIndex, undo, d.value)
	} else {
		a, b := r.Value()
		i := r.start.punchIndex
		// An unrelated invalid draft on the opposite endpoint must
		// neither block Esc nor replace its last valid preview.
		if r.start.edit != nil && (a.IsZero() || !a.Before(b) || i > 0 && !s.punches[i-1].Before(a)) {
			a = s.punches[i]
		}
		if r.end.edit != nil && (b.IsZero() || !a.Before(b) || i+2 < len(s.punches) && !b.Before(s.punches[i+2])) {
			b = s.punches[i+1]
		}
		if !a.Before(b) {
			a, b = r.start.committedPunch(), r.end.committedPunch()
		}
		s.edit(i, undo, a, b)
	}
	undo.punches = nil
}

// An undo snapshot belongs to the edit. A reference update can use it
// without ending the edit or consuming the snapshot.
func (s *Timeline) edit(i int, undo *dateEditSession, clocks ...time.Time) {
	d := s.endpoints[i]
	before := s.punches
	if slices.Equal(before[i:i+len(clocks)], clocks) {
		return
	}
	next := slices.Clone(before)
	copy(next[i:], clocks)
	if undo != nil {
		if !s.restoreNeighbors(next, i, undo.punches) {
			// A permanent editor shows the conflict for correction.
			// A locked editor must still agree with the stored period.
			if d.ReadOnly() {
				d.resetPeriod()
			}
			return
		}
	}
	s.punches = next
	// A relative start may fit again against the restored neighbor.
	if undo != nil && d.span == nil && d.edit != nil && d.Err() == nil {
		s.storePeriod(i, d.Value())
	}
	// Publish one consistent set of punches before notifying observers.
	for _, step := range []int{-2, 2} {
		for j := i + step; j >= 0 && j < len(s.endpoints); j += step {
			if !s.syncNeighbor(j) {
				break
			}
		}
	}
	if !s.refreshing {
		s.publish()
	}
}

// Publish only the final, validated day, including after reference changes.
func (s *Timeline) publish() {
	s.configErr = s.checkDay()
	if s.configErr != nil {
		return
	}
	if slices.Equal(s.published, s.punches) {
		s.updateLabels(time.Time{})
		return
	}
	// Edits clone the slice before writing. Advance the baseline before
	// invoking callbacks, which can themselves update the reference.
	s.published = s.punches
	s.lastEdit = time.Now()
	s.updateLabels(s.lastEdit)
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
