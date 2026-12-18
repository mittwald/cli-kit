package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mittwald/cli-kit/internal/motion"
	"github.com/mittwald/cli-kit/theme"
)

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

func (l timelineLabel) span(style, accent theme.Style) Span {
	return Span{Text: l.text, Style: motion.PulseForeground(style, accent, time.Since(l.changed))}
}

// Animating reports whether changed labels are pulsing.
func (s *Timeline) Animating() bool { return time.Since(s.lastEdit) < motion.PulseDuration }

// Interval returns the redraw interval during a pulse.
func (*Timeline) Interval() time.Duration { return motion.PulseInterval }

// One connector-only line above and below each duration in vertical layouts.
const verticalStep = 4

func timelineClock(t time.Time) string { return t.Format("15:04") }
func timelineDuration(m int) string {
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %02dm", m/60, m%60)
}

type timelineHit struct{ x, y, width, index int }

// HandleMouse navigates punches by click or wheel, including on the strip.
func (s *Timeline) HandleMouse(m Mouse) bool {
	if s.disabled || s.configErr != nil || len(s.punches) == 0 || m.Action != MousePress {
		return false
	}
	switch m.Button {
	case MouseWheelUp, MouseWheelDown:
		delta := 1
		if m.Button == MouseWheelUp {
			delta = -1
		}
		s.SetSelected(s.Selected() + delta)
	case MouseLeft:
		for _, hit := range s.hits {
			if m.Y == hit.y && m.X >= hit.x && m.X < hit.x+hit.width {
				s.SetSelected(hit.index)
				if s.ranges && !s.hasFocus() && s.app != nil {
					s.focusSelected()
				}
				return true
			}
		}
		return false
	default:
		return false
	}
	return true
}

// Size requests enough rows for the day. Shorter views follow the selection.
func (s *Timeline) Size(width, height int) (int, int) {
	if len(s.punches) == 0 || s.configErr != nil {
		return width, min(1, height)
	}
	rows := 3 + verticalStep*(len(s.punches)-1)
	if len(s.punches)%2 == 1 {
		rows += verticalStep
	}
	if s.ranges {
		rows = 3 + verticalStep*(len(s.fields)-1)
	}
	if width < 51 && len(s.punches)%2 == 1 {
		rows++
	}
	if s.horizontal && width >= 20 {
		rows = 9
		if s.ranges {
			rows = max(rows, 8+2*(len(s.fields)-1))
		}
	}
	return width, min(rows, height)
}

// Draw renders the day using the surrounding theme and available space.
func (s *Timeline) Draw(c Canvas) {
	th := c.Theme()
	s.hits = s.hits[:0]
	if s.configErr != nil {
		c.Text(0, 0, s.configErr.Error(), th.Error)
		return
	}
	if len(s.punches) == 0 {
		c.Text(0, 0, "No punches", th.Muted)
		return
	}
	selected := s.Selected()
	s.selected = selected
	status, ink := "", th.Info
	if s.running() {
		status = "Running at " + timelineClock(s.reference)
	} else if s.missing() {
		status, ink = "Missing out punch", th.Error
	}
	y := 0
	if c.Height() >= 2 {
		c.Line(0, 0, Line{
			{Text: "Presence ", Style: th.Muted}, s.work.span(th.Success, th.Accent),
			{Text: "   Break ", Style: th.Muted}, s.rest.span(th.Text, th.Accent),
		})
		y = min(2, c.Height()-1)
		if c.Width() < 51 && status != "" && y > 1 {
			c.Text(0, 1, status, ink)
			if !s.horizontal && c.Height() > y+1 {
				y++ // Keep a blank line below the wrapped status.
			}
		} else {
			c.Text(34, 0, status, ink)
		}
		if s.ranges {
			if err := s.Err(); err != nil {
				c.FillRow(0, 0, "")
				c.Text(0, 0, err.Error(), th.Error)
			}
		}
	}
	if s.horizontal && c.Width() >= 20 && c.Height() >= 9 {
		s.drawStrip(c.Sub(0, y, min(c.Width(), 110), 3), selected, y)
		y += 5
		if !s.ranges {
			s.drawDetail(c, selected, y)
			return
		}
	}
	if s.ranges {
		s.drawRanges(c.Sub(0, y, c.Width(), max(0, c.Height()-y)), selected)
		return
	}
	// Give each punch the same room so short breaks remain legible.
	body := c.Sub(0, y, c.Width(), max(0, c.Height()-y))
	end := verticalStep * (len(s.punches) - 1)
	if status != "" {
		end += verticalStep
	}
	first := max(0, min(verticalStep*selected-body.Height()/2, end+1-body.Height()))
	if selected == len(s.punches)-1 && body.Height() > verticalStep {
		first = max(0, end+1-body.Height())
	}
	for i := range s.punches {
		row := verticalStep*i - first
		if row <= -verticalStep || row >= body.Height() {
			continue
		}
		s.drawPunch(body, i, row, i == selected && c.Focused(s))
		if row >= 0 {
			s.hits = append(s.hits, timelineHit{0, y + row, c.Width(), i})
		}
	}
	if status != "" {
		body.Text(1, end-first, s.lastLabel(), ink)
	}
}

func (s *Timeline) lastLabel() string {
	if s.missing() {
		return "--:--  ?  Missing out punch"
	}
	return timelineClock(s.reference) + "  ◌  Now"
}

func (s *Timeline) drawDetail(c Canvas, i, y int) {
	th := c.Theme()
	from, to, kind, ink := "In", "Out", "Presence", th.Success
	if i%2 == 1 {
		from, to, kind, ink = "Out", "In", "Break", th.Muted
	}
	if i == len(s.punches)-1 && i%2 == 1 {
		c.Line(0, y, Line{s.stamps[i].span(th.Text, th.Accent), {Text: "  Out", Style: th.Text}})
		return
	}
	next := Span{Text: timelineClock(s.reference), Style: th.Text}
	if i+1 < len(s.punches) {
		next = s.stamps[i+1].span(th.Text, th.Accent)
	} else if s.missing() {
		c.Line(0, y, Line{s.stamps[i].span(th.Error, th.Accent), {Text: "  In   →   --:--  Missing out punch", Style: th.Error}})
		return
	} else {
		to = "Now"
	}
	c.Line(0, y, Line{
		s.stamps[i].span(th.Text, th.Accent), {Text: "  " + from, Style: th.Text},
		{Text: "   →   ", Style: th.Muted},
		next, {Text: "  " + to, Style: th.Text},
	})
	c.Line(0, y+1, Line{{Text: kind + "   ", Style: ink}, s.durations[i].span(ink, th.Accent)})
}

// x is the first digit. Keep it fixed when the highlight moves.
func (l timelineLabel) drawTime(c Canvas, x, y int, style theme.Style, selected bool) {
	if selected {
		x--
		l.text = " " + l.text + " "
		style = c.Theme().FieldFocused
	}
	c.Line(x, y, Line{l.span(style, c.Theme().Accent)})
}

func (s *Timeline) drawPunch(c Canvas, i, y int, selected bool) {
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
	if i == len(s.punches)-1 && i%2 == 1 {
		return
	}
	for row := y + 1; row < y+verticalStep; row++ {
		c.Text(8, row, bar, ink)
	}
	gap := y + verticalStep/2
	if s.duration(i) > 0 {
		c.Text(11, gap, kind, ink)
		c.Line(22, gap, Line{s.durations[i].span(th.Muted, th.Accent)})
	}
}

func (s *Timeline) drawRanges(c Canvas, index int) {
	if c.Width() < 20 {
		c.Sub(0, 0, c.Width(), 1).Draw(s.endpoints[index])
		return
	}
	selected := index / 2
	th := c.Theme()
	width := min(29, max(17, c.Width()-13))
	step := verticalStep
	if s.horizontal {
		step = 2
	}
	height := step*(len(s.fields)-1) + 1
	first := max(0, min(selected*step-c.Height()/2, height-c.Height()))
	for i, field := range s.fields {
		y := step*i - first
		if y <= -step || y >= c.Height() {
			continue
		}
		if i+1 < len(s.fields) {
			for row := y + 1; row < y+step; row++ {
				c.Text(0, row, "│", th.Muted)
			}
			c.Line(4, y+step/2, Line{
				{Text: "Break   ", Style: th.Muted},
				s.durations[2*i+1].span(th.Muted, th.Accent),
			})
		}
		if y < 0 {
			continue
		}
		dot := th.Success
		if i == selected && c.HasFocus(s) {
			dot = th.Accent
		}
		c.Text(0, y, "●", dot)
		d := s.duration(i * 2)
		if 2*i+1 == len(s.punches) {
			w := (width - 3) / 2
			c.Sub(3, y, w, 1).Draw(field)
			end, style := " →  now", th.Info
			if s.missing() {
				end, style = " →  --:--", th.Error
			}
			c.Text(3+w, y, end, style)
		} else {
			c.Sub(3, y, width, 1).Draw(field)
		}
		if d > 0 {
			c.Line(width+5, y, Line{s.durations[2*i].span(th.Success, th.Accent)})
		}
	}
}

// The strip uses elapsed time. Keep a distinct column for every punch
// and stagger labels, giving the focused punch priority on tight screens.
func (s *Timeline) drawStrip(c Canvas, selected, y int) {
	th := c.Theme()
	times := s.punches
	if s.running() {
		times = append(slices.Clip(times), s.reference)
	}
	const left = 3
	right := c.Width() - 1 - left
	// If even one cell per dot won't fit, follow the cursor in a window.
	count := min(len(times), right-left+1)
	first := max(0, min(selected-count/2, len(times)-count))
	times = times[first : first+count]
	span := max(1, int(times[count-1].Sub(times[0])/time.Minute))
	positions := make([]int, count)
	prev := left - 1
	for i, t := range times {
		elapsed := int(t.Sub(times[0]) / time.Minute)
		x := left + (elapsed*(right-left)+span/2)/span
		positions[i] = min(right-(count-1-i), max(prev+1, x))
		prev = positions[i]
	}
	for j, x := range positions {
		i := first + j
		dot, style := "●", th.Text
		if i == len(s.punches) {
			dot, style = "◌", th.Info
		} else {
			s.hits = append(s.hits, timelineHit{x, y + 1, 1, i})
		}
		if i == selected && c.HasFocus(s) {
			style = th.Accent
		}
		if j+1 < count {
			bar, ink := "━", th.Success
			if i%2 == 1 {
				bar, ink = "─", th.Muted
			}
			if i == len(s.punches)-1 {
				bar = "┄"
			}
			c.Text(x+1, 1, strings.Repeat(bar, positions[j+1]-x-1), ink)
		}
		c.Text(x, 1, dot, style)
	}
	for row := range 2 {
		last := -6
		for j := (row + first) % 2; j < count; j += 2 {
			i, x := first+j, positions[j]
			if i != selected && (x-last < 6 || row == selected%2 && i < selected && positions[selected-first]-x < 6) {
				continue
			}
			if i == len(s.punches) {
				c.Text(x-2, row*2, " now ", th.Muted)
			} else {
				s.stamps[i].drawTime(c, x-2, row*2, th.Muted, i == selected && c.HasFocus(s))
				s.hits = append(s.hits, timelineHit{x - 2, y + row*2, 5, i})
			}
			last = x
		}
	}
}
