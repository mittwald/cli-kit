package tui

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func timelineTimes(minutes ...int) []time.Time {
	day := time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)
	var times []time.Time
	for _, m := range minutes {
		times = append(times, day.Add(time.Duration(m)*time.Minute))
	}
	return times
}

func TestTimelineClosedDay(t *testing.T) {
	original := timelineTimes(0, 60, 90, 120)
	day := NewTimelineInput(original, time.Time{})
	h := NewHeadless(New(day), 64, 16)
	if work, rest := day.Totals(); work != 90*time.Minute || rest != 30*time.Minute {
		t.Fatal(work, rest)
	}
	if strings.Contains(h.Screen(), "now") || strings.Contains(h.Screen(), "Missing") || !strings.Contains(h.Screen(), "10:00") {
		t.Fatal(h.Screen())
	}
	var changes int
	day.OnChange = func(v []time.Time) { changes++; v[0] = time.Time{} }
	day.SetSelected(3)
	h.Press("enter", "up")
	if !day.Editing() || day.Value()[3].Minute() != 1 || original[3].Minute() != 0 {
		t.Fatal(day.Value(), original)
	}
	h.Press("esc")
	if day.Editing() || !slices.Equal(day.Value(), original) || changes != 2 {
		t.Fatal(day.Value(), changes)
	}
	day.SetSelected(2)
	h.Press("enter")
	h.Paste("8:45..10:30")
	h.Press("enter")
	if !day.Editing() || day.Err() == nil || !slices.Equal(day.Value(), original) {
		t.Fatal(day.Err(), day.Value())
	}
	h.Press("esc")
	day.SetSelected(2)
	day.SetTypeToEdit(true)
	h.Paste("9:15..10:30")
	h.Press("enter")
	if day.Err() != nil || day.Editing() || !slices.Equal(day.Value(), timelineTimes(0, 60, 75, 150)) {
		t.Fatal(day.Err(), day.Value(), h.Screen())
	}
	day.SetRanges(false).SetHorizontal(true)
	h.Press("end")
	if !strings.Contains(h.Screen(), "10:30  Out") || strings.Contains(h.Screen(), "Now") {
		t.Fatal(h.Screen())
	}
}

func TestTimelineOpenDay(t *testing.T) {
	start := timelineTimes(0)[0]
	day := NewTimelineInput([]time.Time{start}, start).SetHorizontal(true)
	h := NewHeadless(New(day), 52, 10)
	if day.Err() != nil || !strings.Contains(h.Screen(), "Running at 08:00") {
		t.Fatal(day.Err(), h.Screen())
	}
	h.Press("enter", "up", "enter")
	if day.Err() == nil || day.Value()[0] != start {
		t.Fatal(day.Err(), day.Value())
	}
	h.Press("esc")
	day.SetReference(start.Add(2*time.Hour + 30*time.Second))
	if work, rest := day.Totals(); work != 2*time.Hour || rest != 0 {
		t.Fatal(work, rest)
	}
	day.SetReference(time.Time{})
	h.Press("enter", "up", "enter")
	if work, _ := day.Totals(); work != 0 || day.Value()[0].Minute() != 1 || !strings.Contains(h.Screen(), "Missing out punch") {
		t.Fatal(day.Value(), h.Screen())
	}
}

func TestTimelineReplaceAndValidate(t *testing.T) {
	start := timelineTimes(0)[0]
	day := NewTimelineInput(nil, time.Time{})
	h := NewHeadless(New(day), 64, 12)
	if day.Selected() != -1 || !strings.Contains(h.Screen(), "No punches") {
		t.Fatal(h.Screen())
	}
	for _, bad := range [][]time.Time{timelineTimes(60, 0), timelineTimes(0, 0), timelineTimes(0, 1500), {start.Add(time.Second)}} {
		day.SetValue(bad)
		if day.Err() == nil {
			t.Fatal("accepted", bad)
		}
	}
	day.SetValue(timelineTimes(0, 60))
	h.Press("enter", "down")
	day.SetValue(timelineTimes(90, 120))
	h.Press("esc")
	if day.Err() != nil || day.Editing() || !slices.Equal(day.Value(), timelineTimes(90, 120)) {
		t.Fatal(day.Err(), day.Value())
	}
	day.SetValue(timelineTimes(90))
	day.SetReference(start)
	if day.Err() == nil {
		t.Fatal("accepted reference before last punch")
	}
	day.SetReference(start.Add(2 * time.Hour))
	if day.Err() != nil {
		t.Fatal(day.Err())
	}
}

func TestTimelineNavigation(t *testing.T) {
	times := timelineTimes(0, 30, 40, 60)
	day := NewTimeline(times, time.Time{})
	times[0] = time.Time{}
	input := NewInput()
	app := New(VBox(Grow(day), Fit(input)), WithMouse())
	h := NewHeadless(app, 60, 18)
	var chosen int
	day.OnSelect = func(i int) { chosen = i }
	h.Click(8, 6)
	h.Press("space")
	if chosen != 1 || day.Value()[0].IsZero() {
		t.Fatal(chosen, day.Value())
	}
	h.Wheel(0, 0, 1)
	if day.Selected() != 2 {
		t.Fatal(day.Selected())
	}
	day.SetRanges(true)
	h.Press("right", "tab")
	if app.Focused() != input {
		t.Fatal("cannot tab out of day", day.Selected())
	}
	h.Press("shift+tab")
	day.SetHorizontal(true)
	h.Resize(60, 18)
	h.Click(3, 3)
	if day.Selected() != 0 {
		t.Fatal(day.Selected(), h.Screen())
	}
	day.SetDisabled(true)
	if app.Focused() != input {
		t.Fatal("disabled day retained focus")
	}
}

func TestTimelineDense(t *testing.T) {
	var punches []time.Time
	for i := range 80 {
		punches = append(punches, timelineTimes(i)[0])
	}
	day := NewTimeline(punches, time.Time{}).SetHorizontal(true)
	h := NewHeadless(New(day), 21, 9)
	for i := range punches {
		day.SetSelected(i)
		h.Resize(21, 9)
		if !strings.Contains(h.Lines()[2+2*(i%2)], punches[i].Format("15:04")) {
			t.Fatal(i, h.Screen())
		}
	}
	for _, ranges := range []bool{false, true} {
		day.SetRanges(ranges)
		for _, w := range []int{8, 18, 20, 50} {
			h.Resize(w, 1)
			if !strings.Contains(h.Screen(), "09:19") {
				t.Fatal(w, h.Screen())
			}
		}
	}
}

func TestTimelineDaylightSaving(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	a := time.Date(2026, 3, 8, 1, 30, 0, 0, loc)
	day := NewTimelineInput([]time.Time{a, a.Add(time.Hour)}, time.Time{})
	h := NewHeadless(New(day), 64, 10)
	if work, _ := day.Totals(); work != time.Hour || !strings.Contains(h.Screen(), "03:30") {
		t.Fatal(work, h.Screen())
	}
	h.Press("enter")
	h.Paste("02:30")
	h.Press("enter")
	if day.Err() == nil || day.Value()[0] != a {
		t.Fatal(day.Err(), day.Value())
	}
	h.Press("esc", "enter", "up", "enter")
	if day.Value()[0] != a.Add(time.Minute) {
		t.Fatal(day.Value())
	}
}

func TestTimelineRepeatedHourUndo(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	// The second 01:30, after clocks have moved back.
	a := time.Date(2026, 11, 1, 6, 30, 0, 0, time.UTC).In(loc)
	day := NewTimelineInput([]time.Time{a, a.Add(time.Hour)}, time.Time{})
	h := NewHeadless(New(day), 64, 10)
	h.Press("enter", "up")
	if day.Value()[0] != a.Add(time.Minute) {
		t.Fatal(day.Value())
	}
	h.Press("esc")
	if day.Value()[0] != a {
		t.Fatal(day.Value())
	}
}

func TestTimelineReferenceRevalidatesEdit(t *testing.T) {
	for _, mode := range []string{"typed", "adjusted", "relative"} {
		t.Run(mode, func(t *testing.T) {
			times := timelineTimes(0, 60, 61, 120)
			day := NewTimelineInput(times[:1], times[1])
			h := NewHeadless(New(day), 64, 10)
			h.Press("enter")
			want := times[2]
			switch mode {
			case "typed":
				h.Paste("09:01")
			case "adjusted":
				h.Press("left", "up", "right", "up")
			case "relative":
				h.Paste("now")
				want = times[3]
			}
			if mode != "relative" && day.Err() == nil {
				t.Fatal("future punch accepted")
			}
			var updates []time.Time
			day.OnChange = func(v []time.Time) { updates = append(updates, v[0]) }
			day.SetReference(times[3])
			h.Press("enter")
			work, _ := day.Totals()
			if day.Err() != nil || day.Editing() || day.Value()[0] != want || work != times[3].Sub(want) || !slices.Equal(updates, []time.Time{want}) {
				t.Fatalf("value %v, work %v, updates %v, error %v\n%s", day.Value(), work, updates, day.Err(), h.Screen())
			}
		})
	}
}

func TestTimelineRollbackOrder(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	a := time.Date(2026, 11, 1, 5, 45, 0, 0, time.UTC).In(loc)
	b := a.Add(30 * time.Minute) // 01:45 EDT to 01:15 EST.
	for _, running := range []bool{false, true} {
		punches := []time.Time{a, b}
		if running {
			punches = punches[:1]
		}
		day := NewTimelineInput(punches, b)
		if work, _ := day.Totals(); day.Err() != nil || work != 30*time.Minute {
			t.Errorf("running %v: work %v, error %v", running, work, day.Err())
			continue
		}
		h := NewHeadless(New(day), 64, 10)
		h.Press("enter", "up", "enter")
		if work, _ := day.Totals(); day.Err() != nil || day.Editing() || work != 29*time.Minute || day.Value()[0] != a.Add(time.Minute) {
			t.Fatal(day.Value(), day.Err(), h.Screen())
		}
		if !running {
			h.Press("right", "enter", "up", "enter")
			if work, _ := day.Totals(); day.Err() != nil || work != 30*time.Minute || day.Value()[1] != b.Add(time.Minute) {
				t.Fatal(day.Value(), day.Err(), h.Screen())
			}
		}
	}
	if NewTimeline([]time.Time{b, a}, time.Time{}).Err() == nil {
		t.Fatal("accepted reversed instants")
	}
}

func TestTimelineCancelAfterReferenceMovesBack(t *testing.T) {
	times := timelineTimes(0, 60, 120, 180)
	day := NewTimelineInput(times[2:3], times[3])
	h := NewHeadless(New(day), 64, 9)
	h.Press("enter")
	h.Paste("08:00")
	day.SetReference(times[1])
	if day.Err() != nil || day.Value()[0] != times[0] {
		t.Fatal(day.Value(), day.Err())
	}
	h.Press("esc")
	if day.Value()[0] != times[2] || day.Err() == nil || day.Editing() {
		t.Fatal(day.Value(), day.Err(), h.Screen())
	}
	if work, _ := day.Totals(); work != 0 {
		t.Fatal(work)
	}
	day.SetReference(times[3])
	h.Draw()
	if day.Err() != nil || !strings.Contains(h.Screen(), "10:00") {
		t.Fatal(day.Err(), h.Screen())
	}
}

func TestTimelineRollbackRelative(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	a := time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC).In(loc)
	ref := a.Add(90 * time.Minute)
	for _, tc := range []struct {
		text string
		work time.Duration
	}{{"now", 0}, {"jetzt", 0}, {"-15m", 15 * time.Minute}, {"-60m", time.Hour}} {
		t.Run(tc.text, func(t *testing.T) {
			day := NewTimelineInput([]time.Time{a}, ref)
			h := NewHeadless(New(day), 60, 10)
			h.Press("enter")
			h.Paste(tc.text)
			h.Press("tab", "enter")
			want := ref.Add(-tc.work)
			if work, _ := day.Totals(); day.Err() != nil || day.Editing() || day.Value()[0] != want || work != tc.work {
				t.Fatal(day.Value(), day.Err(), work, h.Screen())
			}
			h.Press("enter", "down", "esc")
			if day.Value()[0] != want {
				t.Fatal("undo changed the instant", day.Value())
			}
		})
	}
	day := NewTimelineInput([]time.Time{a, ref}, ref)
	h := NewHeadless(New(day), 60, 10)
	h.Press("enter")
	h.Paste("01:45..+30m")
	h.Press("enter")
	if work, _ := day.Totals(); day.Err() != nil || day.Editing() || work != 30*time.Minute || day.Value()[1] != a.Add(75*time.Minute) {
		t.Fatal(day.Value(), day.Err(), work, h.Screen())
	}
}

func TestTimelineInitialSelection(t *testing.T) {
	for _, sibling := range []bool{false, true} {
		day := NewTimelineInput(timelineTimes(0, 60, 90), time.Time{})
		day.SetSelected(1)
		var root Widget = day
		before := NewInput()
		if sibling {
			root = VBox(Fit(before), Grow(day))
		}
		app := New(root)
		h := NewHeadless(app, 60, 12)
		if sibling {
			if app.Focused() != before {
				t.Fatal("stole sibling focus")
			}
			h.Press("tab")
		}
		if day.Selected() != 1 || app.Focused() != day.endpoints[1] {
			t.Fatal(day.Selected(), h.Screen())
		}
		h.Press("left")
		if day.Selected() != 0 {
			t.Fatal("cannot return to first punch")
		}
	}
}

func TestTimelineReferenceRetreatsDuringPreview(t *testing.T) {
	times := timelineTimes(0, 60, 120)
	day := NewTimelineInput(times[:1], times[2])
	h := NewHeadless(New(day), 64, 9)
	h.Press("enter")
	h.Paste("now")
	var updates []time.Time
	day.OnChange = func(v []time.Time) { updates = append(updates, v[0]) }
	day.SetReference(times[1])
	if day.Err() != nil || !slices.Equal(updates, times[1:2]) {
		t.Fatal(day.Err(), updates)
	}
	h.Press("esc", "enter")
	h.Paste("08:50")
	day.SetReference(times[0])
	if day.Err() == nil || day.Value()[0] != times[0] || !day.Editing() {
		t.Fatal(day.Err(), day.Value())
	}
	h.Press("esc")
	if day.Err() != nil || day.Editing() || day.Value()[0] != times[0] {
		t.Fatal(day.Err(), day.Value())
	}
}

func TestTimelineSelectBeforeRangeMode(t *testing.T) {
	day := NewTimeline(timelineTimes(0, 30, 60, 90), time.Time{})
	day.SetSelected(2)
	day.SetRanges(true)
	app := New(day)
	h := NewHeadless(app, 60, 12)
	if day.Selected() != 2 || app.Focused() != day.endpoints[2] {
		t.Fatal(day.Selected(), h.Screen())
	}
	h.Press("left")
	if day.Selected() != 1 {
		t.Fatal("preselection changed the normal focus order")
	}
}

func TestTimelineHideRangesUnderPopup(t *testing.T) {
	for _, text := range []string{"08:15", "invalid"} {
		day := NewTimelineInput(timelineTimes(0, 60), time.Time{})
		app := New(day)
		h := NewHeadless(app, 60, 8)
		h.Press("enter")
		h.Paste(text)
		popup := NewInput()
		app.Push(popup, LayerOptions{})
		day.SetRanges(false)
		if app.Focused() != popup || day.Editing() || day.Err() != nil {
			t.Errorf("%s: editing %v, error %v", text, day.Editing(), day.Err())
		}
		app.Pop()
		day.SetRanges(true)
		want := 0
		if text != "invalid" {
			want = 15
		}
		if day.Editing() || day.Err() != nil || day.Value()[0].Minute() != want {
			t.Fatal(text, day.Value(), day.Err())
		}
	}
}

func TestTimelineRelativeEditKeepsOriginalClock(t *testing.T) {
	times := timelineTimes(0, 30, 60)
	day := NewTimelineInput(times[:1], time.Time{})
	h := NewHeadless(New(day), 64, 10)
	var updates []time.Time
	day.OnChange = func(v []time.Time) { updates = append(updates, v[0]) }
	for _, want := range times[1:] {
		h.Press("enter")
		h.Paste("+30m")
		day.SetReference(time.Time{}).SetReference(time.Time{})
		h.Press("enter")
		if day.Err() != nil || day.Value()[0] != want {
			t.Fatalf("want %v, got %v, updates %v", want, day.Value(), updates)
		}
	}
	if !slices.Equal(updates, times[1:]) {
		t.Fatal(updates)
	}
}

func TestTimelineRemembersEndpointWithoutDraw(t *testing.T) {
	day := NewTimelineInput(timelineTimes(0, 60), time.Time{})
	next := NewInput()
	app := New(VBox(Grow(day), Fit(next)))
	h := NewHeadless(app, 60, 12)
	h.Feed("\t\t")
	if app.Focused() != next || day.Selected() != 1 {
		t.Fatal(app.Focused(), day.Selected())
	}
	day.SetRanges(false)
	h.Press("shift+tab")
	if app.Focused() != day || day.Selected() != 1 {
		t.Fatal(day.Selected(), h.Screen())
	}
}

func TestTimelineSelectionUnderPopup(t *testing.T) {
	day := NewTimelineInput(timelineTimes(0, 60), time.Time{})
	app := New(VBox(Fit(NewInput()), Grow(day)))
	h := NewHeadless(app, 18, 12)
	h.Press("tab", "tab")
	for _, index := range []int{0, 1} {
		popup := NewInput()
		app.Push(popup, LayerOptions{})
		day.SetSelected(index)
		if app.Focused() != popup || day.Selected() != index {
			t.Fatal("popup focus or requested selection lost")
		}
		app.Pop()
		if app.Focused() != day.endpoints[index] || day.Selected() != index {
			t.Errorf("expected focus on endpoint %d", index)
		}
		h.Press("enter", "up", "enter")
		if day.Value()[index] != timelineTimes(index*60 + 1)[0] {
			t.Fatal("edited wrong punch", day.Value(), h.Screen())
		}
	}
}

func TestCompletedTimelineIgnoresReference(t *testing.T) {
	times := timelineTimes(0, 120, 210, 240)
	for _, ref := range []time.Time{{}, times[1]} {
		day := NewTimelineInput([]time.Time{times[0], times[3]}, ref)
		h := NewHeadless(New(day), 64, 10)
		var updates []time.Time
		day.OnChange = func(v []time.Time) { updates = append(updates, v[0]) }
		h.Press("enter")
		h.Paste("-30m")
		day.SetReference(times[1])
		h.Press("enter")
		if day.Err() != nil || day.Value()[0] != times[2] || !slices.Equal(updates, times[2:3]) {
			t.Fatal(ref, day.Value(), updates, day.Err())
		}
	}
}

func TestTimelineWithoutEditSessions(t *testing.T) {
	times := timelineTimes(0, 30, 60, 90)
	day := NewTimelineInput([]time.Time{times[0], times[2]}, time.Time{})
	h := NewHeadless(New(day), 60, 12)
	day.Children()[0].(*DateTimeRangeInput).SetReadOnly(false)
	h.Paste("-30m")
	if day.Err() != nil || day.Value()[0] != times[1] {
		t.Fatal(day.Value(), day.Err())
	}
	day.SetValue(times[2:3])
	day.SetReference(times[3])
	day.Children()[0].(*DateTimeInput).SetReadOnly(false)
	day.SetReference(times[1])
	if day.Err() == nil || day.Value()[0] != times[2] {
		t.Fatal("invalid reference should preserve punch", day.Value(), day.Err())
	}
	day.SetReference(times[3])
	if day.Err() != nil || day.Value()[0] != times[2] {
		t.Fatal(day.Value(), day.Err())
	}
}

func TestHidePermanentlyEditableTimeline(t *testing.T) {
	for _, text := range []string{"08:15", "invalid", "08:15..invalid", "08:15..08:45"} {
		t.Run(text, func(t *testing.T) {
			day := NewTimelineInput(timelineTimes(0, 60), time.Time{})
			span := day.Children()[0].(*DateTimeRangeInput).SetReadOnly(false)
			app := New(day)
			h := NewHeadless(app, 64, 10)
			h.Paste(text)
			want := day.Value()
			app.Push(NewInput(), LayerOptions{})
			day.SetRanges(false)
			if day.Editing() || day.Err() != nil || span.Editing() || !slices.Equal(day.Value(), want) {
				t.Fatal(day.Editing(), day.Err(), span.Editing(), day.Value(), want)
			}
			app.Pop()
			day.SetRanges(true)
			a, b := span.Value()
			if a != want[0] || b != want[1] || span.Err() != nil || span.ReadOnly() {
				t.Fatal(a, b, span.Err(), span.ReadOnly())
			}
		})
	}
}

func TestTimelineAdjacentPreviews(t *testing.T) {
	for _, tc := range []struct {
		index         int
		first, second string
		want          []time.Time
	}{
		{1, "10:15", "10:30", timelineTimes(0, 135, 150, 180)},
		{2, "08:45", "08:30", timelineTimes(0, 30, 45, 180)},
	} {
		day := NewTimelineInput(timelineTimes(0, 60, 120, 180), time.Time{})
		for _, field := range day.Children() {
			field.(*DateTimeRangeInput).SetReadOnly(false)
		}
		app := New(day)
		h := NewHeadless(app, 64, 12)
		var updates [][]time.Time
		day.OnChange = func(v []time.Time) { updates = append(updates, v) }
		app.Focus(day.endpoints[tc.index])
		h.Paste(tc.first)
		if day.Err() == nil || len(updates) != 0 {
			t.Fatal("accepted overlap", day.Value(), updates)
		}
		app.Focus(day.endpoints[3-tc.index])
		h.Paste(tc.second)
		work, rest := day.Totals()
		if day.Err() != nil || !slices.Equal(day.Value(), tc.want) || work != 165*time.Minute || rest != 15*time.Minute ||
			len(updates) != 1 || !slices.Equal(updates[0], tc.want) {
			t.Fatal(day.Err(), day.Value(), work, rest, updates)
		}
		day.SetRanges(false)
		if !slices.Equal(day.Value(), tc.want) {
			t.Fatal(day.Value())
		}
	}
}

func TestTimelineReferenceKeepsPopupFocus(t *testing.T) {
	day := NewTimelineInput(timelineTimes(-480, -470, -450), timelineTimes(-421)[0])
	app := New(day)
	h := NewHeadless(app, 64, 12)
	h.Press("enter")
	h.Paste("-1h..+5m")
	if day.Err() == nil {
		t.Fatal("accepted a start on the previous day")
	}
	popup := NewInput().SetReadOnly(true)
	app.Push(popup, LayerOptions{})
	h.Press("enter")
	h.Type("draft")
	day.SetReference(timelineTimes(-420)[0])
	if day.Err() != nil || !slices.Equal(day.Value(), timelineTimes(-480, -475, -450)) {
		t.Fatal(day.Err(), day.Value())
	}
	if app.Focused() != popup || !popup.Editing() || popup.Value() != "draft" {
		t.Fatal("lost popup edit", popup.Value(), popup.Editing())
	}
}

func TestTimelineAdjacentUndo(t *testing.T) {
	original := timelineTimes(0, 60, 120, 180)
	day := NewTimelineInput(original, time.Time{})
	day.Children()[0].(*DateTimeRangeInput).SetReadOnly(false)
	app := New(day)
	h := NewHeadless(app, 64, 12)
	app.Focus(day.endpoints[1])
	h.Paste("10:15")
	app.Focus(day.endpoints[2])
	h.Press("enter")
	h.Paste("10:30")
	if day.Err() != nil || !slices.Equal(day.Value(), timelineTimes(0, 135, 150, 180)) {
		t.Fatal("dependent preview", day.Value(), day.Err())
	}
	h.Press("esc")
	if day.Err() == nil || !slices.Equal(day.Value(), original) {
		t.Fatal(day.Value(), day.Err(), day.endpoints[2].Value())
	}
	app.Focus(day.endpoints[1])
	h.Press("esc")
	if day.Err() != nil || !slices.Equal(day.Value(), original) {
		t.Fatal("discarding remaining draft", day.Value(), day.Err())
	}
}

func TestTimelineDependentPreviewReferenceRollback(t *testing.T) {
	for _, tc := range []struct {
		text             string
		preview, retreat int
	}{
		{"10:30", 150, 120},
		// Once the dependent end has rolled back to 09:00, "now"
		// fits at 10:10 without waiting for another keystroke.
		{"now", 180, 130},
	} {
		for _, permanent := range []bool{false, true} {
			original := timelineTimes(0, 60, 120)
			preview := timelineTimes(0, 135, tc.preview)
			restored := timelineTimes(0, 60, tc.retreat)
			ref := timelineTimes(180)[0]
			day := NewTimelineInput(original, ref)
			first := day.Children()[0].(*DateTimeRangeInput).SetReadOnly(false)
			last := day.endpoints[2].SetReadOnly(!permanent)
			app := New(day)
			h := NewHeadless(app, 64, 12)
			app.Focus(day.endpoints[1])
			h.Paste("10:15")
			app.Focus(last)
			if !permanent {
				h.Press("enter")
			}
			h.Paste(tc.text)
			if day.Err() != nil || !slices.Equal(day.Value(), preview) {
				t.Fatal(day.Value(), day.Err())
			}
			var updates [][]time.Time
			day.OnChange = func(v []time.Time) { updates = append(updates, v) }
			// A rejected clock must leave both the live draft and the
			// neighbor snapshot available for the next, valid rollback.
			for _, bad := range timelineTimes(30, 60) {
				day.SetReference(bad)
				h.Draw()
				if day.Err() == nil || !slices.Equal(day.Value(), preview) || len(updates) != 0 {
					t.Fatal("invalid clock changed dependent previews", day.Err(), day.Value(), updates)
				}
			}
			day.SetReference(restored[2])
			if len(updates) != 1 || !slices.Equal(updates[0], restored) || !slices.Equal(day.Value(), restored) {
				t.Fatalf("%s permanent %v: invalid rollback %v, updates %v", tc.text, permanent, day.Value(), updates)
			}
			if len(day.Children()) != 2 || day.Children()[0] != first || !first.Editing() || !last.Editing() || day.Err() == nil {
				t.Fatal("lost the pending edits", day.Err())
			}
			day.SetReference(ref)
			if day.Err() != nil || len(updates) != 2 || !slices.Equal(updates[1], preview) {
				t.Fatal("did not recover preview", day.Err(), updates)
			}
			h.Press("esc")
			if !slices.Equal(day.Value(), original) {
				t.Fatal("undo after recovery", day.Value())
			}
		}
	}
}

func TestTimelineHideAfterDependentPreview(t *testing.T) {
	original := timelineTimes(0, 60, 120, 180)
	day := NewTimelineInput(original, time.Time{})
	first := day.Children()[0].(*DateTimeRangeInput).SetReadOnly(false)
	app := New(day)
	h := NewHeadless(app, 64, 12)
	app.Focus(day.endpoints[1])
	h.Paste("10:15")
	app.Focus(day.endpoints[2])
	h.Press("enter")
	h.Paste("10:30")
	h.Press("ctrl+u")
	if day.Err() == nil || !slices.Equal(day.Value(), timelineTimes(0, 135, 150, 180)) {
		t.Fatal(day.Err(), day.Value())
	}
	day.SetRanges(false).SetRanges(true)
	a, b := first.Value()
	if day.Err() != nil || !slices.Equal(day.Value(), original) || a != original[0] || b != original[1] {
		t.Fatal(day.Err(), day.Value(), a, b)
	}
}

func TestTimelineDetachedEditors(t *testing.T) {
	for _, replacement := range [][]time.Time{nil, timelineTimes(0, 60, 120, 180, 240)} {
		day := NewTimelineInput(timelineTimes(0, 60, 120, 180, 240), time.Time{})
		pair := day.Children()[1].(*DateTimeRangeInput).SetReadOnly(false)
		last := day.Children()[2].(*DateTimeInput).SetReadOnly(false)
		day.OnChange = func(v []time.Time) { t.Fatalf("detached edit published %v", v) }
		day.SetValue(replacement)
		if pair.Err() != nil || last.Err() != nil {
			t.Fatal(pair.Err(), last.Err())
		}
		pair.start.HandlePaste("10:15..11:15")
		last.HandlePaste("-30m")
		if !slices.Equal(day.Value(), replacement) {
			t.Fatal("modified replacement", day.Value())
		}
	}
}

func TestTimelineUndoAfterLaterNeighborEdit(t *testing.T) {
	for _, mode := range []string{"draft", "saved", "reopened"} {
		saved := mode != "draft"
		original := timelineTimes(0, 60, 120)
		day := NewTimelineInput(original, timelineTimes(180)[0])
		last := day.endpoints[2].SetReadOnly(false)
		app := New(day)
		h := NewHeadless(app, 64, 12)
		app.Focus(last)
		h.Paste("10:30")
		end := day.endpoints[1].SetReadOnly(saved)
		app.Focus(end)
		if saved {
			h.Press("enter")
		}
		h.Paste("10:15")
		if saved {
			h.Press("enter")
		}
		first := 0
		if mode == "reopened" {
			// A draft on the first start does not make its saved end a draft.
			app.Focus(day.endpoints[0].SetReadOnly(false))
			h.Paste("08:15")
			first = 15
		}
		app.Focus(last)
		preview := timelineTimes(first, 135, 150)
		if day.Err() != nil || !slices.Equal(day.Value(), preview) {
			t.Fatal(day.Err(), day.Value())
		}
		var updates [][]time.Time
		day.OnChange = func(v []time.Time) { updates = append(updates, v) }
		h.Press("esc")
		if len(day.Children()) != 2 || app.Focused() != last || day.Err() == nil {
			t.Fatalf("%s: lost editable conflict %v %v", mode, day.Err(), day.Value())
		}
		if saved {
			if len(updates) != 0 || !slices.Equal(day.Value(), preview) || end.Value() != preview[1] {
				t.Fatal("overwrote a saved edit", day.Value(), updates)
			}
			h.Paste("10:45")
			if day.Err() != nil || !slices.Equal(day.Value(), timelineTimes(first, 135, 165)) {
				t.Fatal("could not repair conflict", day.Err(), day.Value())
			}
		} else if len(updates) != 1 || !slices.Equal(updates[0], original) || !slices.Equal(day.Value(), original) {
			t.Fatal("dependent draft was not rolled back", day.Value(), updates)
		}
	}
}

func TestTimelineReferencePublishesFinalDay(t *testing.T) {
	day := NewTimelineInput(timelineTimes(0, 60, 120), timelineTimes(180)[0])
	day.endpoints[0].SetReadOnly(false)
	app := New(day)
	h := NewHeadless(app, 64, 12)
	h.Paste("-3h")
	app.Focus(day.endpoints[2])
	h.Press("enter")
	h.Paste("10:30")
	var updates [][]time.Time
	day.OnChange = func(v []time.Time) { updates = append(updates, v) }
	day.SetReference(timelineTimes(135)[0])
	want := timelineTimes(-45, 60, 120)
	if len(updates) != 1 || !slices.Equal(updates[0], want) || !slices.Equal(day.Value(), want) {
		t.Fatal(day.Value(), updates)
	}
	day.SetReference(timelineTimes(135)[0])
	if len(updates) != 1 {
		t.Fatal("unchanged reference duplicated update", updates)
	}
}

func TestTimelineRelockRestoresValidPeriod(t *testing.T) {
	for _, index := range []int{0, 2} {
		day := NewTimelineInput(timelineTimes(0, 60, 120), timelineTimes(180)[0])
		field := day.endpoints[index].SetReadOnly(false)
		app := New(day)
		h := NewHeadless(app, 64, 12)
		app.Focus(field)
		valid, invalid := "08:15", "09:30"
		if index == 2 {
			valid, invalid = "10:15", "11:30"
		}
		h.Paste(valid)
		want := day.Value()
		h.Press("ctrl+u")
		h.Paste(invalid)
		if day.Err() == nil {
			t.Fatal("accepted invalid draft")
		}
		field.SetReadOnly(true)
		if day.Err() != nil || !field.ReadOnly() || field.Value() != want[index] || !slices.Equal(day.Value(), want) {
			t.Fatal(day.Err(), field.Value(), day.Value(), want)
		}
	}
}

func TestTimelineUndoPreservesSavedNeighbor(t *testing.T) {
	day := NewTimelineInput(timelineTimes(0, 60, 120), timelineTimes(180)[0])
	last := day.endpoints[2].SetReadOnly(false)
	end := day.endpoints[1]
	app := New(day)
	h := NewHeadless(app, 64, 12)
	app.Focus(last)
	h.Paste("10:30")
	app.Focus(end)
	h.Press("enter")
	h.Paste("09:45")
	h.Press("enter")
	end.SetReadOnly(false)
	h.Paste("10:15")
	if !slices.Equal(day.Value(), timelineTimes(0, 135, 150)) {
		t.Fatal(day.Value(), day.Err())
	}
	app.Focus(last)
	var updates [][]time.Time
	day.OnChange = func(v []time.Time) { updates = append(updates, v) }
	h.Press("esc")
	want := timelineTimes(0, 105, 120)
	if len(updates) != 1 || !slices.Equal(updates[0], want) || !slices.Equal(day.Value(), want) {
		t.Fatal("lost saved end", day.Value(), updates)
	}
	day.SetRanges(false).SetRanges(true)
	if day.Err() != nil || end.Value() != want[1] || !slices.Equal(day.Value(), want) {
		t.Fatal(day.Err(), end.Value(), day.Value())
	}
}

func TestTimelinePublishesRecoveredUndo(t *testing.T) {
	times := timelineTimes(0, 60, 120, 180)
	day := NewTimelineInput(times[2:3], times[3])
	h := NewHeadless(New(day), 64, 10)
	var updates []time.Time
	day.OnChange = func(v []time.Time) { updates = append(updates, v[0]) }
	h.Press("enter")
	h.Paste("08:00")
	day.SetReference(times[1])
	h.Press("esc")
	day.SetReference(times[1])
	if day.Err() == nil || !slices.Equal(updates, times[:1]) {
		t.Fatal("published invalid undo", updates)
	}
	day.SetReference(times[3]).SetReference(times[3])
	if day.Err() != nil || !slices.Equal(updates, timelineTimes(0, 120)) {
		t.Fatal("missing or duplicate recovery", day.Err(), updates)
	}
	day.SetValue(times[:1])
	day.SetReference(times[3])
	if len(updates) != 2 {
		t.Fatal("SetValue should stay silent", updates)
	}
}

func TestTimelineUndoKeepsEarlierValidDraft(t *testing.T) {
	day := NewTimelineInput(timelineTimes(0, 60, 120), timelineTimes(180)[0])
	last := day.endpoints[2].SetReadOnly(false)
	end := day.endpoints[1].SetReadOnly(false)
	app := New(day)
	h := NewHeadless(app, 64, 12)
	app.Focus(end)
	h.Paste("09:15")
	app.Focus(last)
	h.Paste("10:30")
	app.Focus(end)
	h.Press("ctrl+u")
	h.Paste("10:15")
	app.Focus(last)
	h.Press("esc")
	if !slices.Equal(day.Value(), timelineTimes(0, 75, 120)) || day.Err() == nil {
		t.Fatal(day.Value(), day.Err())
	}
	app.Focus(end)
	h.Press("esc")
	if !slices.Equal(day.Value(), timelineTimes(0, 60, 120)) || day.Err() != nil {
		t.Fatal(day.Value(), day.Err())
	}
}

func TestTimelineInvalidReferencePreservesDraft(t *testing.T) {
	for _, permanent := range []bool{false, true} {
		original := timelineTimes(0, 60, 120)
		ref := timelineTimes(180)[0]
		day := NewTimelineInput(original, ref)
		first := day.endpoints[0].SetReadOnly(!permanent)
		app := New(day)
		h := NewHeadless(app, 64, 12)
		if !permanent {
			h.Press("enter")
		}
		h.Paste("-3h")
		var updates [][]time.Time
		day.OnChange = func(v []time.Time) { updates = append(updates, v) }
		for _, bad := range timelineTimes(60, 90) {
			day.SetReference(bad)
			h.Draw()
			if day.Err() == nil || !slices.Equal(day.Value(), original) || len(updates) != 0 {
				t.Fatal("invalid clock changed punches", day.Err(), day.Value(), updates)
			}
		}
		day.SetReference(ref)
		h.Draw()
		if day.Err() != nil || len(updates) != 0 || !slices.Equal(day.Value(), original) ||
			!first.Editing() || first.edit.String() != "-3h" || app.Focused() != first {
			t.Fatal("lost relative draft", day.Err(), day.Value(), updates, h.Screen())
		}
		day.SetReference(ref.Add(15 * time.Minute))
		if len(updates) != 1 || !slices.Equal(updates[0], timelineTimes(15, 60, 120)) {
			t.Fatal("did not resume live preview", updates)
		}
	}
}

func TestTimelineUndoDoesNotReviveDiscardedDraft(t *testing.T) {
	original := timelineTimes(0, 60, 120)
	day := NewTimelineInput(original, timelineTimes(180)[0])
	last := day.endpoints[2].SetReadOnly(false)
	end := day.endpoints[1].SetReadOnly(false)
	app := New(day)
	h := NewHeadless(app, 64, 12)
	app.Focus(end)
	h.Paste("09:15")
	app.Focus(last)
	h.Paste("10:30")
	app.Focus(end)
	h.Press("esc")
	h.Paste("10:15")
	app.Focus(last)
	var updates [][]time.Time
	day.OnChange = func(v []time.Time) { updates = append(updates, v) }
	h.Press("esc")
	if len(updates) != 1 || !slices.Equal(updates[0], original) || !slices.Equal(day.Value(), original) {
		t.Fatal("revived discarded draft", day.Value(), updates)
	}
	day.SetRanges(false).SetRanges(true)
	if day.Err() != nil || end.Value() != original[1] {
		t.Fatal(day.Err(), end.Value())
	}
}

func TestTimelineCancelPermanentRangeRestoresNeighbors(t *testing.T) {
	for _, tc := range []struct {
		index         int
		first, second string
		preview       []time.Time
	}{
		{1, "10:15", "10:30", timelineTimes(0, 135, 150, 180)},
		{2, "08:45", "08:30", timelineTimes(0, 30, 45, 180)},
		{1, "10:15", "10:30..11:15", timelineTimes(0, 135, 150, 195)},
	} {
		original := timelineTimes(0, 60, 120, 180)
		day := NewTimelineInput(original, time.Time{})
		for _, field := range day.Children() {
			field.(*DateTimeRangeInput).SetReadOnly(false)
		}
		app := New(day)
		h := NewHeadless(app, 64, 12)
		app.Focus(day.endpoints[tc.index])
		h.Paste(tc.first)
		app.Focus(day.endpoints[3-tc.index])
		h.Paste(tc.second)
		if day.Err() != nil || !slices.Equal(day.Value(), tc.preview) {
			t.Fatal("missing preview", day.Value(), day.Err())
		}
		var updates [][]time.Time
		day.OnChange = func(v []time.Time) { updates = append(updates, v) }
		h.Press("esc")
		if day.Err() == nil || len(updates) != 1 || !slices.Equal(updates[0], original) || !slices.Equal(day.Value(), original) {
			t.Fatal("canceled preview survived", tc.second, day.Value(), day.Err(), updates)
		}
		day.SetRanges(false).SetRanges(true)
		if day.Err() != nil || !slices.Equal(day.Value(), original) {
			t.Fatal(day.Value(), day.Err())
		}
	}
}

func TestTimelineReferenceRetainsActiveUndo(t *testing.T) {
	for _, permanent := range []bool{false, true} {
		original := timelineTimes(0, 60, 120)
		day := NewTimelineInput(original, timelineTimes(180)[0])
		end := day.endpoints[1].SetReadOnly(false)
		last := day.endpoints[2].SetReadOnly(!permanent)
		app := New(day)
		h := NewHeadless(app, 64, 12)
		app.Focus(end)
		h.Paste("10:15")
		app.Focus(last)
		if !permanent {
			h.Press("enter")
		}
		h.Paste("now")
		day.SetReference(timelineTimes(130)[0])
		if !slices.Equal(day.Value(), timelineTimes(0, 60, 130)) || !last.Editing() {
			t.Fatal("missing reference rollback", day.Value())
		}
		if permanent {
			app.Focus(end)
			h.Press("ctrl+u")
			h.Paste("10:05")
			app.Focus(last)
		} else {
			end.HandleKey(Key{Code: KeyRune, Rune: 'u', Mod: ModCtrl})
			end.HandlePaste("10:05")
		}
		if day.Err() != nil || !slices.Equal(day.Value(), timelineTimes(0, 125, 130)) {
			t.Fatal("missing new preview", day.Value(), day.Err())
		}
		h.Press("esc")
		if !slices.Equal(day.Value(), original) || last.Value() != original[2] {
			t.Fatal("lost undo", day.Value(), last.Value(), day.Err())
		}
	}
}

func TestTimelineCancelBesideInvalidEndpoint(t *testing.T) {
	for _, invalid := range []string{"unfinished", "10:15"} {
		day := NewTimelineInput(timelineTimes(0, 60, 120, 180), time.Time{})
		start := day.endpoints[0].SetReadOnly(false)
		end := day.endpoints[1]
		app := New(day)
		h := NewHeadless(app, 64, 12)
		h.Paste("08:15")
		app.Focus(end)
		h.Paste("09:30")
		h.Press("ctrl+u")
		h.Paste(invalid)
		app.Focus(start)
		h.Press("esc")
		if day.Err() == nil || !slices.Equal(day.Value(), timelineTimes(0, 90, 120, 180)) {
			t.Fatal("cancellation lost sibling preview", invalid, day.Err(), day.Value())
		}
	}
}
