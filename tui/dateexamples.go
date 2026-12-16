package tui

type dateHints struct {
	text     string
	examples bool
}

// SetShowExamples toggles built-in examples below the field. They are
// off by default and follow any text supplied by SetHint.
func (d *DateTimeInput) SetShowExamples(show bool) *DateTimeInput {
	d.hints.examples = show
	return d
}

// SetHint displays a hint before any examples. An empty string clears it.
func (d *DateTimeInput) SetHint(text string) *DateTimeInput {
	d.hints.text = oneLine(text)
	return d
}

// SetShowExamples toggles built-in examples for the whole range.
// Examples are off by default and follow any text supplied by SetHint.
func (r *DateTimeRangeInput) SetShowExamples(show bool) *DateTimeRangeInput {
	r.hints.examples = show
	return r
}

// SetHint displays a hint for the whole range before any examples.
// An empty string clears the hint.
func (r *DateTimeRangeInput) SetHint(text string) *DateTimeRangeInput {
	r.hints.text = oneLine(text)
	return r
}

func (h dateHints) empty() bool { return h.text == "" && !h.examples }

// Keep counts, a hint and examples together when possible. Move each
// part to the next row if it would otherwise be cut short.
func (h dateHints) lines(th Theme, field *DateTimeInput, counts string, width, height int) []Line {
	var lines []Line
	add := func(part Line) {
		n := len(lines)
		if n == 0 || n < height && lines[n-1].Width()+3+part.Width() > width {
			lines = append(lines, part)
			return
		}
		lines[n-1] = append(lines[n-1], Span{Text: "   "})
		lines[n-1] = append(lines[n-1], part...)
	}
	if counts != "" {
		add(Text(counts, th.Muted))
	}
	if h.text != "" {
		add(Text(h.text, th.Muted))
	}
	if h.examples {
		add(dateExamples(th, field.mode, field.format, field.span != nil))
	}
	return lines
}

func dateExamples(th Theme, mode DateTimeMode, format DateFormat, pair bool) Line {
	var samples []string
	switch {
	case pair && mode == DateOnly:
		samples = []string{"today..+6d", "Mon-Fri"}
	case pair && mode == TimeOnly:
		samples = []string{"9am-5pm", "14:30..+90m"}
	case pair:
		samples = []string{"tomorrow 9am..11am", "Fri 18:00..+2d"}
	case mode == DateOnly:
		samples = []string{"3.12.", "24.12.26", "last Fri", "morgen", "+1mo"}
		if format == DateMDY {
			samples[0], samples[1] = "12/3", "12/24/26"
		}
	case mode == TimeOnly:
		samples = []string{"915", "2:30 pm", "noon", "17:45:30", "+90m"}
	default:
		samples = []string{"tomorrow 9am", "Fr. 14:30", "+2w 0930"}
	}
	// Keep the label and dots a little closer to the samples than the
	// separators in the key legend. Leave monochrome themes unchanged.
	label := th.KeySep
	sep, _, _ := colors(th.KeySep)
	muted, _, _ := colors(th.Muted)
	if sep.known && muted.known {
		label = paint(mix(sep.c, muted.c, 0.20), false)
	}
	line := Text("examples: ", label)
	for i, sample := range samples {
		if i > 0 {
			line = append(line, Span{Text: " · ", Style: label})
		}
		line = append(line, Span{Text: sample, Style: th.Muted})
	}
	return line
}
