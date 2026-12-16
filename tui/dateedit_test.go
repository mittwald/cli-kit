package tui

import (
	"testing"
	"time"
)

func TestReadOnlyDateKeys(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	for _, mode := range []DateTimeMode{DateOnly, DateTime, TimeOnly} {
		d := NewDateTimeInput(mode, ref).SetReadOnly(true)
		original := d.Value()
		changes, submits := 0, 0
		d.OnChange = func(time.Time) { changes++ }
		d.OnSubmit = func(time.Time) { submits++ }
		app := New(VBox(Fit(d)))
		h := NewHeadless(app, 42, 14)
		h.Press("up", "down", "pgdown", "shift+pgup", "delete", "backspace", "ctrl+u")
		h.Type("123")
		h.Paste("enter")
		h.Click(40, 0)
		h.Wheel(5, 0, 1)
		if !d.ReadOnly() || d.Editing() || d.TakesText() || changes != 0 || !d.Value().Equal(original) || app.Layers() != 0 {
			t.Fatalf("changed locked value: %s", h.Screen())
		}
		for _, key := range []string{"e", "i", "enter"} {
			h.Press(key, "up")
			if d.ReadOnly() || d.Editing() || d.Value().Equal(original) || submits != 0 {
				t.Fatalf("%s failed to unlock %v: %s", key, mode, h.Screen())
			}
			h.Press("esc")
			if !d.ReadOnly() || !d.Value().Equal(original) {
				t.Fatalf("%s failed to undo: %s", key, h.Screen())
			}
		}
		h.Press("enter", "up", "enter")
		saved := d.Value()
		if !d.ReadOnly() || saved.Equal(original) || submits != 1 {
			t.Fatalf("failed to save: %s", h.Screen())
		}
		h.Press("i")
		h.Type("invalid")
		h.Press("enter")
		if d.ReadOnly() || d.Err() == nil || submits != 1 {
			t.Fatal("invalid input saved")
		}
		h.Press("esc")
		if !d.ReadOnly() || !d.Value().Equal(saved) {
			t.Fatal("lost saved value")
		}
		if mode == TimeOnly {
			h.Press("f2")
			if d.ReadOnly() || app.Layers() != 0 {
				t.Fatal("clock did not unlock directly")
			}
		}
		d.SetReadOnly(false)
		h.Press("up")
		if d.ReadOnly() || d.Value().Equal(saved) {
			t.Fatal("could not disable read-only mode")
		}
	}
}

func TestDateTypeToEdit(t *testing.T) {
	ref := time.Date(2026, 12, 14, 9, 15, 0, 0, time.UTC)
	d := NewDateTimeInput(DateTime, ref).SetTypeToEdit(true).SetReadOnly(true)
	app := New(VBox(Fit(d)))
	h := NewHeadless(app, 66, 14)
	for _, s := range []string{"31.12", "24/12", "tomorrow", "übermorgen", "9am", "-2w", "+1d", ".", "in 2 days", "in 30 minutes"} {
		h.Type(s)
		want, err := ParseDateTime(s, DateTime, ref)
		if err != nil || d.ReadOnly() || !d.Editing() || !d.Value().Equal(want) || d.edit.String() != s {
			t.Fatalf("direct entry %q: %v, %v, want %v\n%s", s, d.Value(), err, want, h.Screen())
		}
		h.Press("tab", "esc")
		if !d.ReadOnly() || !d.Value().Equal(ref) {
			t.Fatalf("undo after %s", s)
		}
	}
	for _, s := range []string{"-", "/", ".", "5", "ü"} {
		h.Type(s)
		if !d.Editing() || d.edit.String() != s {
			t.Fatalf("lost initial %q", s)
		}
		h.Press("esc")
	}
	h.Press("ctrl+u", "alt+t", "delete", "!")
	if !d.ReadOnly() {
		t.Fatal("unrelated shortcut started editing")
	}
	h.Press("i")
	h.Type("now")
	if d.edit.String() != "now" || d.Err() != nil {
		t.Fatal(h.Screen())
	}
	h.Press("esc", "e")
	h.Type("10am")
	h.Press("enter")
	if !d.ReadOnly() || d.Value().Hour() != 10 {
		t.Fatal(h.Screen())
	}
}

func TestRangeTypeToEdit(t *testing.T) {
	ref := time.Date(2026, 12, 14, 9, 15, 0, 0, time.UTC)
	r := NewDateTimeRangeInput(TimeOnly, ref).SetReadOnly(true).SetTypeToEdit(true)
	app := New(VBox(Fit(r)))
	h := NewHeadless(app, 66, 4)
	h.Paste("9am..5pm")
	h.Press("enter", "left", "right")
	if a, b := r.Value(); !r.ReadOnly() || a.Hour() != 9 || b.Hour() != 17 || app.Focused() != r.end {
		t.Fatal(h.Screen())
	}
	h.Type("+90m")
	h.Press("enter")
	if _, b := r.Value(); !r.ReadOnly() || b.Hour() != 10 || b.Minute() != 30 {
		t.Fatal(h.Screen())
	}
}

func TestReadOnlyArrowNavigation(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	date := NewDateTimeInput(DateOnly, ref).SetReadOnly(true)
	skip := NewDateTimeInput(DateTime, ref).SetDisabled(true)
	span := NewDateTimeRangeInput(DateTime, ref).SetReadOnly(true)
	clock := NewDateTimeInput(TimeOnly, ref).SetReadOnly(true)
	app := New(VBox(Fit(date), Fit(skip), Fit(span), Fit(clock)))
	h := NewHeadless(app, 80, 14)
	move := func(key string, want *DateTimeInput) {
		t.Helper()
		h.Press(key)
		if app.Focused() != want || !want.ReadOnly() {
			t.Fatalf("unexpected focus after %s:\n%s", key, h.Screen())
		}
	}
	move("down", span.start)
	move("right", span.end)
	move("down", clock)
	move("right", date)
	move("up", clock)
	move("left", span.end)
	move("up", span.start)
	move("left", date)
	if a, b := span.Value(); !a.Equal(ref) || !b.Equal(ref) || !date.Value().Equal(civilDay(ref)) || !clock.Value().Equal(normalizeTime(ref, TimeOnly)) {
		t.Fatal("navigation changed a locked value")
	}
	h.Press("enter", "up")
	if app.Focused() != date || !date.Value().Equal(civilDay(ref).AddDate(0, 0, 1)) {
		t.Fatal("up should adjust the unlocked date")
	}
	h.Press("esc")
	move("down", span.start)
	h.Press("shift+down")
	if app.Layers() != 1 || span.ReadOnly() {
		t.Fatal("modified down should still unlock and open the calendar")
	}
}

func TestReadOnlyCalendarShortcuts(t *testing.T) {
	ref := time.Date(2026, 12, 31, 9, 15, 0, 0, time.UTC)
	d := NewDateTimeInput(DateTime, ref).SetReadOnly(true)
	app := New(VBox(Fit(d)))
	h := NewHeadless(app, 70, 14)
	for _, key := range []string{"f2", "shift+down", "alt+down", "ctrl+down", "space"} {
		h.Press(key)
		if d.ReadOnly() || app.Layers() != 1 {
			t.Fatalf("%s did not open and unlock", key)
		}
		h.Press("right", "esc")
		if !d.ReadOnly() || !d.Value().Equal(ref) {
			t.Fatal("cancel should return to locked field")
		}
		h.Press(key, "right", "enter")
		if app.Focused() != d || d.ReadOnly() || !d.Value().Equal(ref.AddDate(0, 0, 1)) {
			t.Fatal("calendar should return to editable field")
		}
		h.Press("f2", "esc")
		if d.ReadOnly() {
			t.Fatal("closing calendar relocked an existing edit")
		}
		h.Press("esc")
		if !d.ReadOnly() || !d.Value().Equal(ref) {
			t.Fatal("undo did not restore original date")
		}
	}
}

func TestReadOnlyRangeSession(t *testing.T) {
	ref := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	last := ref.AddDate(0, 0, 3)
	r := NewDateTimeRangeInput(DateOnly, ref).SetReadOnly(true)
	r.SetValue(ref, last)
	submits := 0
	r.OnSubmit = func(time.Time, time.Time) { submits++ }
	other := NewInput()
	app := New(VBox(Fit(r), Fit(other)))
	h := NewHeadless(app, 80, 14)
	h.Press("tab", "shift+down", "space", "right", "enter")
	if r.ReadOnly() || app.Focused() != r.end {
		t.Fatal(h.Screen())
	}
	h.Press("shift+tab", "down", "esc")
	if a, b := r.Value(); !r.ReadOnly() || !a.Equal(ref) || !b.Equal(last) {
		t.Fatalf("failed to undo both dates: %s", h.Screen())
	}
	h.Press("e")
	h.Paste("tomorrow..+1w")
	h.Press("tab", "esc")
	if a, b := r.Value(); !r.ReadOnly() || !a.Equal(ref) || !b.Equal(last) {
		t.Fatalf("could not undo pasted pair: %s", h.Screen())
	}
	h.Press("shift+tab", "i", "up", "tab", "up", "enter")
	if a, b := r.Value(); !r.ReadOnly() || !a.Equal(ref.AddDate(0, 0, 1)) || !b.Equal(last.AddDate(0, 0, 1)) || submits != 1 {
		t.Fatalf("failed to save: %s", h.Screen())
	}
	h.Press("enter", "up", "tab")
	if _, b := r.Value(); !r.ReadOnly() || !b.Equal(last.AddDate(0, 0, 2)) || app.Focused() != other || submits != 1 {
		t.Fatalf("did not lock after leaving: %s", h.Screen())
	}
}
