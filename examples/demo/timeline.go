package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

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
				h := tui.NewHeadless(app, 80, 24)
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
}

const sampleNow = 15*60 + 20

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
	keys.Bind("missing", func() { s.missing = !s.missing }, "m")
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
			start.OnChange = func(t time.Time) { s.punches[i] = minute(t) }
			s.fields = append(s.fields, start)
			s.endpoints = append(s.endpoints, start)
			continue
		}
		pair := tui.NewDateTimeRangeInput(tui.TimeOnly, clock(sampleNow)).SetReadOnly(true)
		pair.SetValue(clock(s.punches[i]), clock(s.punches[i+1]))
		pair.Validate = validate
		pair.OnChange = func(a, b time.Time) { s.punches[i], s.punches[i+1] = minute(a), minute(b) }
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

func (s *timelineSketch) Draw(c tui.Canvas) {
	th := c.Theme()
	selected := s.index(c.App())
	work, rest := 0, 0
	for i := range s.punches {
		if i%2 == 0 {
			work += s.duration(i)
		} else {
			rest += s.duration(i)
		}
	}
	status, ink := "Running at "+timelineClock(sampleNow), th.Info
	if s.missing {
		status, ink = "Missing out punch", th.Error
	}
	c.Line(0, 0, tui.Line{
		{Text: "Presence ", Style: th.Muted}, {Text: timelineDuration(work), Style: th.Success},
		{Text: "   Break ", Style: th.Muted}, {Text: timelineDuration(rest), Style: th.Text},
	})
	if c.Width() < 51 {
		c.Text(0, 1, status, ink)
	} else {
		c.Text(34, 0, status, ink)
	}
	if s.ranges {
		if err := s.fields[selected/2].Err(); err != nil {
			c.FillRow(0, 0, "")
			c.Text(0, 0, err.Error(), th.Error)
		}
	}
	y := 2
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
	first := max(0, min(2*selected-body.Height()/2, 2*len(s.punches)+1-body.Height()))
	for i := range s.punches {
		s.drawPunch(body, i, 2*i-first, i == selected)
	}
	body.Text(0, 2*len(s.punches)-first, s.lastLabel(), ink)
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
	next := sampleNow
	if i+1 < len(s.punches) {
		next = s.punches[i+1]
	} else if s.missing {
		c.Text(0, y, timelineClock(s.punches[i])+"  In   →   --:--  Missing out punch", th.Error)
		return
	} else {
		to = "Now"
	}
	c.Line(0, y, tui.Line{
		{Text: timelineClock(s.punches[i]) + "  " + from, Style: th.Text},
		{Text: "   →   ", Style: th.Muted},
		{Text: timelineClock(next) + "  " + to, Style: th.Text},
	})
	c.Text(0, y+1, kind+"   "+timelineDuration(s.duration(i)), ink)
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
	dot, style := "●", th.Text
	if selected {
		dot, style = "◆", th.FieldFocused
	}
	c.Text(0, y, timelineClock(s.punches[i]), style)
	c.Text(7, y, dot, ink)
	c.Text(10, y, action, th.Text)
	c.Text(7, y+1, bar, ink)
	if d := s.duration(i); d > 0 {
		c.Text(10, y+1, kind, ink)
		c.Text(21, y+1, timelineDuration(d), th.Muted)
	}
}

func (s *timelineSketch) drawRanges(c tui.Canvas, selected int) {
	th := c.Theme()
	width := min(29, max(17, c.Width()-13))
	first := max(0, min(selected*2-c.Height()/2, 2*len(s.fields)-1-c.Height()))
	for i, field := range s.fields {
		y := 2*i - first
		if y < 0 || y >= c.Height() {
			continue
		}
		marker := "●"
		if i == selected {
			marker = "▶"
		}
		c.Text(0, y, marker, th.Success)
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
			c.Text(0, y+1, "│", th.Muted)
			c.Text(4, y+1, "Break   "+timelineDuration(s.duration(2*i+1)), th.Muted)
		}
		if d > 0 {
			c.Text(width+5, y, timelineDuration(d), th.Success)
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
	right := c.Width() - 3
	positions := make([]int, len(times))
	prev := 1
	for i, t := range times {
		x := 2 + ((t-times[0])*(right-2)+span/2)/span
		positions[i] = min(right-(len(times)-1-i), max(prev+1, x))
		prev = positions[i]
	}
	for i, x := range positions {
		dot, style := "●", th.Text
		if i == len(s.punches) {
			dot, style = "◌", th.Info
		}
		if i == selected {
			dot, style = "◆", th.FieldFocused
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
			style := th.Muted
			if i == selected {
				style = th.FieldFocused
			}
			label := timelineClock(times[i])
			if i == len(s.punches) {
				label = " now "
			}
			c.Text(x-2, row*2, label, style)
			last = x
		}
	}
}
