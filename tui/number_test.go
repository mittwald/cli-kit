package tui_test

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/mittwald/cli-kit/tui"
)

func TestNumberSteps(t *testing.T) {
	n := tui.NewNumberInput(0).SetBounds(-1, 1).SetStep(0.1).SetUnit("°C")
	var changes []float64
	n.OnChange = func(v float64) { changes = append(changes, v) }
	h := tui.NewHeadless(tui.New(n), 25, 1)
	for i := 1; i <= 10; i++ {
		h.Press("up")
		if n.Value() != float64(i)/10 {
			t.Fatalf("step %d: %v", i, n.Value())
		}
	}
	h.Press("up")
	if len(changes) != 10 || !strings.Contains(h.Screen(), "1.0 °C") {
		t.Fatalf("unexpected changes %v, %s", changes, h.Screen())
	}
	h.Press("pgdown")
	if n.Value() != 0 || n.Text() != "0.0" {
		t.Fatal(h.Screen())
	}
	h.Press("home", "down")
	if n.Value() != -1 {
		t.Fatal(h.Screen())
	}
	h.Press("end", "down")
	if n.Value() != 0.9 {
		t.Fatal(h.Screen())
	}
	h.Wheel(2, 0, 1)
	h.Click(20, 0)
	if n.Value() != 0.7 {
		t.Fatal(h.Screen())
	}
	h.Click(23, 0)
	if n.Value() != 0.8 {
		t.Fatal(h.Screen())
	}
}

func TestNumberHighPrecisionSteps(t *testing.T) {
	n := tui.NewNumberInput(123456789.1).SetStep(4e-8)
	h := tui.NewHeadless(tui.New(n), 40, 1)
	for _, tc := range []struct {
		key  string
		want float64
	}{
		{"down", 123456789.09999996},
		{"up", 123456789.1},
		{"pgdown", 123456789.0999996},
		{"pgup", 123456789.1},
	} {
		h.Press(tc.key)
		if n.Err() != nil || n.Value() != tc.want {
			t.Fatalf("%s: got %s (%v), want %.8f", tc.key, n.Text(), n.Err(), tc.want)
		}
	}
}

func TestNumberAccumulatesSmallSteps(t *testing.T) {
	const start, lower = 123456789.1, 123456789.09999990
	n := tui.NewNumberInput(start).SetStep(1e-8)
	h := tui.NewHeadless(tui.New(n), 40, 1)
	for range 10 {
		h.Press("down")
	}
	if n.Value() != lower || n.Err() != nil {
		t.Fatalf("ten down steps: %s (%v)", n.Text(), n.Err())
	}
	h.Press("pgup")
	if n.Value() != start {
		t.Fatalf("page up: %s", n.Text())
	}
	n.SetBounds(lower, start)
	h.Press("pgdown", "down", "down")
	if n.Value() != lower {
		t.Fatalf("lower bound: %s", n.Text())
	}
	for range 10 {
		h.Press("up")
	}
	if n.Value() != start {
		t.Fatalf("ten up steps from lower bound: %s", n.Text())
	}

	// A step below this minimum rounds back to the minimum. It must
	// not cancel the first step back into the allowed range.
	n.SetBounds(start, start+1)
	h.Press("down", "up")
	if n.Value() != 123456789.10000001 {
		t.Fatalf("step away from minimum: %s", n.Text())
	}
}

func TestNumberResetsSmallSteps(t *testing.T) {
	const start = 123456789.1
	n := tui.NewNumberInput(start).SetStep(1e-8).SetPresets(start)
	h := tui.NewHeadless(tui.New(n), 40, 5)
	for _, reset := range []string{"set", "preset", "edit", "cancel", "step"} {
		n.SetValue(start)
		h.Press("down")
		switch reset {
		case "set":
			n.SetValue(start)
		case "preset":
			h.Press("f2", "enter")
		case "edit":
			h.Type("123456789.1")
			h.Press("enter")
		case "cancel":
			n.SetReadOnly(true)
			h.Press("enter", "down", "esc")
			n.SetReadOnly(false)
		case "step":
			n.SetStep(4e-8).SetStep(1e-8)
		}
		h.Press("down")
		if n.Value() != start {
			t.Errorf("%s retained a previous step: %s", reset, n.Text())
		}
	}
}

func TestNumberEditRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		value float64
		want  string
	}{
		{123456789.1, "123456789.10000000"},
		{-123456789.1, "-123456789.10000000"},
		{1, "1.00000000"},
		{math.Copysign(0, -1), "0.00000000"},
	} {
		n := tui.NewNumberInput(tc.value).SetStep(1e-8)
		h := tui.NewHeadless(tui.New(n), 40, 1)
		for _, key := range []string{"left", "right"} {
			h.Press(key)
			if !n.Editing() || n.Err() != nil || n.Text() != tc.want {
				t.Fatalf("%s on %v: %q, error %v", key, tc.value, n.Text(), n.Err())
			}
			h.Press("enter")
			if n.Editing() || n.Value() != tc.value {
				t.Fatalf("changed %v to %v", tc.value, n.Value())
			}
		}
	}
}

func TestNumberText(t *testing.T) {
	n := tui.NewNumberInput(2).SetStep(0.25).SetUnit("GiB").SetBounds(0, 10)
	other := tui.NewInput()
	form := tui.NewForm().Add("Memory", n).Add("Name", other)
	app := tui.New(form)
	h := tui.NewHeadless(app, 50, 6)
	var submitted float64
	n.OnSubmit = func(value float64) { submitted = value }
	if !strings.Contains(h.Screen(), "2.00 GiB") {
		t.Fatal(h.Screen())
	}
	h.Type("3,5")
	h.Press("enter")
	if submitted != 3.5 || n.Text() != "3.50" || n.Editing() {
		t.Fatal(h.Screen())
	}
	h.Type("-2")
	h.Press("enter")
	if form.Err() == nil || !strings.Contains(h.Screen(), "minimum") || submitted != 3.5 {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if form.Err() != nil || n.Value() != 3.5 {
		t.Fatal(h.Screen())
	}
	h.Paste(" 4.75 GiB ")
	h.Press("tab")
	if app.Focused() != other || n.Value() != 4.75 || n.Editing() {
		t.Fatal(h.Screen())
	}
	h.Press("shift+tab", "left", "backspace")
	h.Type("2")
	h.Press("enter")
	if submitted != 4.25 {
		t.Fatal(h.Screen())
	}
	n.Validate = func(v float64) error {
		if v > 5 {
			return errors.New("over quota")
		}
		return nil
	}
	h.Type("6")
	h.Press("enter")
	if submitted != 4.25 || !strings.Contains(h.Screen(), "over quota") {
		t.Fatal(h.Screen())
	}
}

func TestNumberValidation(t *testing.T) {
	n := tui.NewNumberInput(1).SetStep(0.01).SetBounds(-2, 3)
	h := tui.NewHeadless(tui.New(n), 24, 1)
	for _, text := range []string{"", "-", "+", ".", "1.234", "1.2.3", "-2.01", "3.01", "1e2", "0x1p0", "NaN", "Inf", "1 kg"} {
		h.Paste(text)
		h.Press("enter")
		if n.Err() == nil || !n.Editing() {
			t.Errorf("accepted %q", text)
		}
		h.Press("esc")
	}
	n.SetStep(1)
	h.Type("1.2")
	if n.Err() == nil {
		t.Fatal("fractional integer accepted")
	}
	h.Press("esc")
	n.SetStep(0.00001)
	h.Press("down")
	if n.Text() != "0.99999" {
		t.Fatal(h.Screen())
	}
	for _, step := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if n.SetStep(step).Err() == nil {
			t.Fatalf("accepted step %v", step)
		}
	}
	if n.SetStep(1).SetBounds(4, 2).Err() == nil {
		t.Fatal("accepted reversed bounds")
	}
}

func TestNumberNarrow(t *testing.T) {
	n := tui.NewNumberInput(12).SetUnit("週\n\x1b[31m")
	h := tui.NewHeadless(tui.New(n), 20, 1)
	if !strings.Contains(h.Screen(), "12 週") {
		t.Fatal(h.Screen())
	}
	h.Type("123456789")
	for width := 1; width <= 30; width++ {
		h.Resize(width, 1)
		h.Press("home", "end")
	}
	h.Press("esc")
	n.SetDisabled(true)
	h.Click(29, 0)
	h.Wheel(1, 0, -1)
	if n.Value() != 12 {
		t.Fatal(h.Screen())
	}
}

func TestNumberDoesNotSilentlyChangeText(t *testing.T) {
	n := tui.NewNumberInput(0)
	h := tui.NewHeadless(tui.New(n), 34, 1)
	for _, s := range []string{"1e3", "9007199254740993"} {
		h.Type(s)
		h.Press("enter")
		if !n.Editing() || n.Err() == nil || n.Text() != s {
			t.Errorf("changed %q to %q", s, n.Text())
		}
		h.Press("esc")
	}
	h.Type("0000000000000000012")
	h.Press("enter")
	if n.Value() != 12 || n.Editing() {
		t.Fatal(h.Screen())
	}
}

func TestNumberReadOnly(t *testing.T) {
	n := tui.NewNumberInput(2).SetStep(0.25).SetReadOnly(true).SetHint("Per  instance\n\x1b[31m✓")
	other := tui.NewNumberInput(1).SetReadOnly(true)
	app := tui.New(tui.VBox(tui.Fit(n), tui.Fit(other)))
	h := tui.NewHeadless(app, 32, 8)
	if h.Lines()[1] != "Per  instance ✓" {
		t.Fatal(h.Screen())
	}
	h.Type("8")
	h.Paste("42")
	h.Press("pgup", "end", "delete")
	h.Click(30, 0)
	h.Wheel(2, 0, -1)
	if !n.ReadOnly() || n.Value() != 2 {
		t.Fatal(h.Screen())
	}
	h.Press("down")
	if app.Focused() != other {
		t.Fatal("did not move to next field")
	}
	h.Press("left")
	for _, key := range []string{"e", "i", "enter", "f2"} {
		h.Press(key, "up", "pgup")
		if n.ReadOnly() || n.Value() != 4.75 {
			t.Fatal(key, h.Screen())
		}
		h.Press("esc")
		if !n.ReadOnly() || n.Value() != 2 {
			t.Fatal(key, h.Screen())
		}
	}
	n.SetTypeToEdit(true)
	h.Type("-2,5")
	h.Press("enter")
	if n.Value() != -2.5 || !n.ReadOnly() {
		t.Fatal(h.Screen())
	}
	h.Paste("3.25")
	h.Press("tab")
	if n.Value() != 3.25 || !n.ReadOnly() {
		t.Fatal(h.Screen())
	}
	h.Press("shift+tab")
	h.Type(".")
	h.Press("tab")
	if n.Value() != 3.25 || !n.ReadOnly() || n.Err() != nil {
		t.Fatal(h.Screen())
	}
	n.SetHint("")
	if _, rows := n.Size(32, 8); rows != 1 {
		t.Fatal("empty hint used a row")
	}
}

func TestNumberPresets(t *testing.T) {
	n := tui.NewNumberInput(10).SetUnit("GiB").SetBounds(1, 100).SetPresets(10, 200, 100).SetReadOnly(true)
	app := tui.New(tui.VBox(tui.Fit(n)))
	h := tui.NewHeadless(app, 32, 10)
	for _, key := range []string{"f2", "alt+down", "ctrl+down", "shift+down", "space"} {
		h.Press(key, "down")
		if app.Layers() != 1 || n.ReadOnly() || n.Value() != 10 || !strings.Contains(h.Lines()[3], "100 GiB") {
			t.Fatalf("%s: %s", key, h.Screen())
		}
		h.Press("esc")
		if app.Layers() != 0 || !n.ReadOnly() || n.Value() != 10 {
			t.Fatal(key, h.Screen())
		}
	}
	h.Click(30, 0)
	h.Press("down", "enter")
	if n.ReadOnly() || n.Value() != 100 || app.Focused() != n {
		t.Fatal(h.Screen())
	}
	h.Press("esc")
	if !n.ReadOnly() || n.Value() != 10 {
		t.Fatal(h.Screen())
	}
	h.Press("f2")
	h.Click(2, 3)
	h.Press("enter")
	if !n.ReadOnly() || n.Value() != 100 {
		t.Fatal(h.Screen())
	}
	h.Press("f2")
	n.SetPresets()
	if app.Layers() != 0 || !n.ReadOnly() || n.Value() != 100 {
		t.Fatal("clearing presets left a menu or changed the value")
	}
	h.Press("f2")
	if app.Layers() != 0 || strings.Contains(h.Screen(), "▾") {
		t.Fatal(h.Screen())
	}
}
