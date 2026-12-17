package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/internal/motion"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

// This is a layout sketch. Only the sample day changes, in memory.
func newTimelineCommand() *cobra.Command {
	var horizontal, ranges bool
	cmd := &cobra.Command{
		Use:   "timeline",
		Short: "Explore a sample day as punches or editable time ranges",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			app := newTimelineApp(horizontal, ranges)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				height := 24
				if !horizontal && !ranges {
					height = 34 // Fit all seven punches and the final clock in plain output.
				}
				h := tui.NewHeadless(app, 80, height)
				_, err = fmt.Fprintln(cmd.OutOrStdout(), strings.TrimRight(h.Screen(), " \n"))
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&horizontal, "horizontal", false, "show elapsed time across the screen")
	cmd.Flags().BoolVar(&ranges, "ranges", false, "start with editable periods")
	return cmd
}

type timelineSketch struct {
	horizontal, ranges, missing bool
	selected                    int
	punches                     []int // minutes since midnight, alternating in and out
	fields                      []dateField
	endpoints                   []tui.Focusable
	stamps, durations           []timelineLabel
	work, rest                  timelineLabel
	lastEdit                    time.Time
}

// Track labels by the punch or interval they describe, independent of
// the layout and of which rows happen to be visible.
type timelineLabel struct {
	text    string
	changed time.Time
}

func (l *timelineLabel) set(text string, at time.Time) {
	if l.text != text {
		l.text, l.changed = text, at
	}
}

func (l timelineLabel) span(style, accent theme.Style) tui.Span {
	return tui.Span{Text: l.text, Style: motion.PulseForeground(style, accent, time.Since(l.changed))}
}

func (s *timelineSketch) Animating() bool       { return time.Since(s.lastEdit) < motion.PulseDuration }
func (*timelineSketch) Interval() time.Duration { return motion.PulseInterval }

const sampleNow = 15*60 + 20

// One connector-only line above and below each duration in vertical layouts.
const verticalStep = 4

func timelineClock(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }
func timelineDuration(m int) string {
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %02dm", m/60, m%60)
}

func newTimelineApp(horizontal, ranges bool) *tui.App {
	s := &timelineSketch{
		horizontal: horizontal, ranges: ranges,
		punches: []int{8*60 + 37, 9*60 + 11, 9*60 + 35, 9*60 + 47, 10*60 + 44, 13*60 + 7, 14*60 + 29},
	}
	s.stamps = make([]timelineLabel, len(s.punches))
	s.durations = make([]timelineLabel, len(s.punches))
	s.updateLabels(time.Time{})
	s.makeFields()
	header := tui.NewTitleBar(func() tui.Line { return tui.Text(" CLI-KIT   /   Timeline", theme.Bold) }, func() tui.Line {
		mode, layout := "Punches", "Vertical"
		if s.ranges {
			mode = "Ranges"
		}
		if s.horizontal {
			layout = "Horizontal"
		}
		return tui.Text(mode+"   ·   "+layout+" ", "")
	})
	root := tui.VBox(tui.Fit(header), tui.Grow(tui.Pad(s, 1, 2, 0, 2)), tui.Fit(tui.NewLegend()))
	app := tui.New(root, tui.WithAlternateScreen(), tui.WithScheme(theme.SchemeNexus))
	keys := app.Keymap()
	punches := func() bool { return !s.ranges }
	keys.Bind("prev", func() { s.selected = max(0, s.selected-1) }, "up", "left").When(punches)
	keys.Bind("next", func() { s.selected = min(len(s.punches)-1, s.selected+1) }, "down", "right").When(punches)
	keys.Bind("layout", func() { s.horizontal = !s.horizontal }, "v")
	toggleMode := func() {
		s.selected = s.index(app)
		s.ranges = !s.ranges
		if s.ranges {
			app.Focus(s.endpoints[s.selected])
		}
	}
	keys.Bind("ranges", toggleMode, "r").When(punches)
	keys.Bind("punches", toggleMode, "r").When(func() bool { return s.ranges })
	keys.Bind("missing", func() {
		s.missing = !s.missing
		s.updateLabels(time.Time{})
	}, "m")
	keys.Bind("quit", app.Quit, "q", "esc")
	return app
}

func (s *timelineSketch) makeFields() {
	clock := func(m int) time.Time { return time.Date(0, 1, 1, m/60, m%60, 0, 0, time.UTC) }
	minute := func(t time.Time) int { return t.Hour()*60 + t.Minute() }
	for i := 0; i < len(s.punches); i += 2 {
		validate := func(a, b time.Time) error {
			if a.Second() != 0 || b.Second() != 0 {
				return errors.New("use whole minutes")
			}
			if !a.Before(b) {
				return errors.New("end must follow start")
			}
			if i > 0 && minute(a) <= s.punches[i-1] {
				return fmt.Errorf("start after %s", timelineClock(s.punches[i-1]))
			}
			if i+2 < len(s.punches) && minute(b) >= s.punches[i+2] {
				return fmt.Errorf("end before %s", timelineClock(s.punches[i+2]))
			}
			return nil
		}
		if i+1 == len(s.punches) {
			// The sample clock is a reference, never a recorded punch.
			start := tui.NewDateTimeInput(tui.TimeOnly, clock(sampleNow)).SetReadOnly(true)
			start.SetValue(clock(s.punches[i]))
			start.Validate = func(t time.Time) error { return validate(t, clock(sampleNow)) }
			start.OnChange = func(t time.Time) { s.edit(i, minute(t)) }
			s.fields = append(s.fields, start)
			s.endpoints = append(s.endpoints, start)
			continue
		}
		pair := tui.NewDateTimeRangeInput(tui.TimeOnly, clock(sampleNow)).SetReadOnly(true)
		pair.SetValue(clock(s.punches[i]), clock(s.punches[i+1]))
		pair.Validate = validate
		pair.OnChange = func(a, b time.Time) { s.edit(i, minute(a), minute(b)) }
		s.fields = append(s.fields, pair)
		for _, child := range pair.Children() {
			if field, ok := child.(tui.Focusable); ok {
				s.endpoints = append(s.endpoints, field)
			}
		}
	}
}

func (s *timelineSketch) Children() []tui.Widget {
	if !s.ranges {
		return nil
	}
	var fields []tui.Widget
	for _, field := range s.fields {
		fields = append(fields, field)
	}
	return fields
}

func (s *timelineSketch) index(app *tui.App) int {
	if s.ranges {
		focus := app.Focused()
		for i, field := range s.endpoints {
			if field == focus {
				return i
			}
		}
	}
	return s.selected
}

// A running interval contributes a provisional duration. A missing end
// provides no evidence of how long the person stayed.
func (s *timelineSketch) duration(i int) int {
	if i+1 < len(s.punches) {
		return s.punches[i+1] - s.punches[i]
	}
	if s.missing {
		return 0
	}
	return sampleNow - s.punches[i]
}

func (s *timelineSketch) edit(i int, values ...int) {
	if slices.Equal(s.punches[i:i+len(values)], values) {
		return
	}
	copy(s.punches[i:], values)
	s.lastEdit = time.Now()
	s.updateLabels(s.lastEdit)
}

// Recompute once per valid edit, so moving both ends of a range together
// leaves its unchanged duration alone.
func (s *timelineSketch) updateLabels(at time.Time) {
	work, rest := 0, 0
	for i, m := range s.punches {
		d := s.duration(i)
		s.stamps[i].set(timelineClock(m), at)
		s.durations[i].set(timelineDuration(d), at)
		if i%2 == 0 {
			work += d
		} else {
			rest += d
		}
	}
	s.work.set(timelineDuration(work), at)
	s.rest.set(timelineDuration(rest), at)
}

func (s *timelineSketch) Draw(c tui.Canvas) {
	th := c.Theme()
	selected := s.index(c.App())
	status, ink := "Running at "+timelineClock(sampleNow), th.Info
	if s.missing {
		status, ink = "Missing out punch", th.Error
	}
	c.Line(0, 0, tui.Line{
		{Text: "Presence ", Style: th.Muted}, s.work.span(th.Success, th.Accent),
		{Text: "   Break ", Style: th.Muted}, s.rest.span(th.Text, th.Accent),
	})
	y := 2
	if c.Width() < 51 {
		c.Text(0, 1, status, ink)
		if !s.horizontal && c.Height() > y+1 {
			y++ // Keep a blank line below the wrapped status.
		}
	} else {
		c.Text(34, 0, status, ink)
	}
	if s.ranges {
		if err := s.fields[selected/2].Err(); err != nil {
			c.FillRow(0, 0, "")
			c.Text(0, 0, err.Error(), th.Error)
		}
	}
	if s.horizontal && c.Width() >= 20 && c.Height() >= 9 {
		s.drawStrip(c.Sub(0, y, min(c.Width(), 110), 3), selected)
		y += 5
		if !s.ranges {
			s.drawDetail(c, selected, y)
			return
		}
	}
	if s.ranges {
		s.drawRanges(c.Sub(0, y, c.Width(), max(0, c.Height()-y)), selected/2)
		return
	}
	// Give each punch the same room so short breaks remain legible.
	body := c.Sub(0, y, c.Width(), max(0, c.Height()-y))
	end := verticalStep * len(s.punches)
	first := max(0, min(verticalStep*selected-body.Height()/2, end+1-body.Height()))
	if selected == len(s.punches)-1 && body.Height() > verticalStep {
		first = max(0, end+1-body.Height())
	}
	for i := range s.punches {
		s.drawPunch(body, i, verticalStep*i-first, i == selected)
	}
	body.Text(1, end-first, s.lastLabel(), ink)
}

func (s *timelineSketch) lastLabel() string {
	if s.missing {
		return "--:--  ?  Missing out punch"
	}
	return timelineClock(sampleNow) + "  ◌  Now"
}

func (s *timelineSketch) drawDetail(c tui.Canvas, i, y int) {
	th := c.Theme()
	from, to, kind, ink := "In", "Out", "Presence", th.Success
	if i%2 == 1 {
		from, to, kind, ink = "Out", "In", "Break", th.Muted
	}
	next := tui.Span{Text: timelineClock(sampleNow), Style: th.Text}
	if i+1 < len(s.punches) {
		next = s.stamps[i+1].span(th.Text, th.Accent)
	} else if s.missing {
		c.Line(0, y, tui.Line{s.stamps[i].span(th.Error, th.Accent), {Text: "  In   →   --:--  Missing out punch", Style: th.Error}})
		return
	} else {
		to = "Now"
	}
	c.Line(0, y, tui.Line{
		s.stamps[i].span(th.Text, th.Accent), {Text: "  " + from, Style: th.Text},
		{Text: "   →   ", Style: th.Muted},
		next, {Text: "  " + to, Style: th.Text},
	})
	c.Line(0, y+1, tui.Line{{Text: kind + "   ", Style: ink}, s.durations[i].span(ink, th.Accent)})
}

// x is the first digit. Keep it fixed when the highlight moves.
func (l timelineLabel) drawTime(c tui.Canvas, x, y int, style theme.Style, selected bool) {
	if selected {
		x--
		l.text = " " + l.text + " "
		style = c.Theme().FieldFocused
	}
	c.Line(x, y, tui.Line{l.span(style, c.Theme().Accent)})
}

func (s *timelineSketch) drawPunch(c tui.Canvas, i, y int, selected bool) {
	th := c.Theme()
	action, kind, bar, ink := "In", "Presence", "┃", th.Success
	if i%2 == 1 {
		action, kind, bar, ink = "Out", "Break", "│", th.Muted
	}
	if i == len(s.punches)-1 {
		bar = "┊"
	}
	dot := ink
	if selected {
		dot = th.Accent
	}
	s.stamps[i].drawTime(c, 1, y, th.Text, selected)
	c.Text(8, y, "●", dot)
	c.Text(11, y, action, th.Text)
	for row := y + 1; row < y+verticalStep; row++ {
		c.Text(8, row, bar, ink)
	}
	gap := y + verticalStep/2
	if s.duration(i) > 0 {
		c.Text(11, gap, kind, ink)
		c.Line(22, gap, tui.Line{s.durations[i].span(th.Muted, th.Accent)})
	}
}

func (s *timelineSketch) drawRanges(c tui.Canvas, selected int) {
	th := c.Theme()
	width := min(29, max(17, c.Width()-13))
	step := verticalStep
	if s.horizontal {
		step = 2
	}
	height := step*(len(s.fields)-1) + step/2
	first := max(0, min(selected*step-c.Height()/2, height-c.Height()))
	for i, field := range s.fields {
		y := step*i - first
		if i+1 < len(s.fields) {
			for row := y + 1; row < y+step; row++ {
				c.Text(0, row, "│", th.Muted)
			}
			c.Line(4, y+step/2, tui.Line{
				{Text: "Break   ", Style: th.Muted},
				s.durations[2*i+1].span(th.Muted, th.Accent),
			})
		}
		if y < 0 || y >= c.Height() {
			continue
		}
		dot := th.Success
		if i == selected {
			dot = th.Accent
		}
		c.Text(0, y, "●", dot)
		d := s.duration(i * 2)
		if i == len(s.fields)-1 {
			w := (width - 3) / 2
			c.Sub(3, y, w, 1).Draw(field)
			end, style := " →  now", th.Info
			if s.missing {
				end, style = " →  --:--", th.Error
			}
			c.Text(3+w, y, end, style)
		} else {
			c.Sub(3, y, width, 1).Draw(field)
		}
		if d > 0 {
			c.Line(width+5, y, tui.Line{s.durations[2*i].span(th.Success, th.Accent)})
		}
	}
}

// The strip uses elapsed time. Keep a distinct column for every punch
// and stagger labels, giving the focused punch priority on tight screens.
func (s *timelineSketch) drawStrip(c tui.Canvas, selected int) {
	th := c.Theme()
	times := append([]int(nil), s.punches...)
	if !s.missing {
		times = append(times, sampleNow)
	}
	span := times[len(times)-1] - times[0]
	// Reserve both ends of the strip for a centered " HH:MM " label.
	const left = 3
	right := c.Width() - 1 - left
	positions := make([]int, len(times))
	prev := left - 1
	for i, t := range times {
		x := left + ((t-times[0])*(right-left)+span/2)/span
		positions[i] = min(right-(len(times)-1-i), max(prev+1, x))
		prev = positions[i]
	}
	for i, x := range positions {
		dot, style := "●", th.Text
		if i == len(s.punches) {
			dot, style = "◌", th.Info
		}
		if i == selected {
			style = th.Accent
		}
		if i+1 < len(times) {
			bar, ink := "━", th.Success
			if i%2 == 1 {
				bar, ink = "─", th.Muted
			}
			if i == len(s.punches)-1 {
				bar = "┄"
			}
			c.Text(x+1, 1, strings.Repeat(bar, positions[i+1]-x-1), ink)
		}
		c.Text(x, 1, dot, style)
	}
	for row := range 2 {
		last := -6
		for i := row; i < len(times); i += 2 {
			x := positions[i]
			if i != selected && (x-last < 6 || row == selected%2 && i < selected && positions[selected]-x < 6) {
				continue
			}
			if i == len(s.punches) {
				c.Text(x-2, row*2, " now ", th.Muted)
			} else {
				s.stamps[i].drawTime(c, x-2, row*2, th.Muted, i == selected)
			}
			last = x
		}
	}
}
