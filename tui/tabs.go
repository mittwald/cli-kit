package tui

import (
	"slices"
	"strconv"

	"github.com/mittwald/cli-kit/theme"
)

// Tabs shows one page at a time under a row of named tabs. Each page can
// hold any widget, including a [Form] or [VBox]. The tab bar is one stop
// before the page's fields in the focus order. On the bar, Left and Right
// browse pages and Enter returns to the last focused field.
//
// Ctrl-Tab and Ctrl-Shift-Tab cycle through pages. Alt-1 to Alt-9 jump
// directly to a page. Ctrl-PageDown, Ctrl-PageUp, Ctrl-Right, Ctrl-Left,
// "]" and "[" also cycle when the focused widget leaves those keys free.
type Tabs struct {
	*Pages
	titles map[string]string
	keymap *Keymap
	app    *App
	last   map[string]Focusable
	hits   []tabHit
}

type tabHit struct {
	from, to int
	name     string
}

// NewTabs returns empty tabs.
func NewTabs() *Tabs {
	t := &Tabs{
		Pages: NewPages(), titles: map[string]string{},
		keymap: NewKeymap(), last: map[string]Focusable{},
	}
	onBar := func() bool { return t.app != nil && t.app.top().focus == t }
	t.keymap.Bind("previous", func() { t.Pages.Show(t.adjacent(-1)) }, "left").When(onBar).InGroup("Tabs")
	t.keymap.Bind("next", func() { t.Pages.Show(t.adjacent(1)) }, "right").When(onBar).InGroup("Tabs")
	t.keymap.Bind("enter page", func() { t.Show(t.current) }, "enter", "down").When(func() bool {
		return onBar() && len(focusables(t.pages[t.current])) > 0
	}).InGroup("Tabs")
	t.keymap.Bind("next tab", t.Next, "ctrl+tab", "ctrl+pgdown", "]").InGroup("Tabs")
	t.keymap.Bind("previous tab", t.Previous, "ctrl+shift+tab", "ctrl+pgup", "[").InGroup("Tabs")
	// Editors take these for word movement, so omit them from the legend.
	t.keymap.Bind("next tab", t.Next, "ctrl+right").Hide().InGroup("Tabs")
	t.keymap.Bind("previous tab", t.Previous, "ctrl+left").Hide().InGroup("Tabs")
	for i := 1; i <= 9; i++ {
		n := strconv.Itoa(i)
		t.keymap.Bind("tab "+n, func() {
			if i <= len(t.names) {
				t.Show(t.names[i-1])
			}
		}, "alt+"+n).Hide().InGroup("Tabs")
	}
	return t
}

// AddTab adds a page with the title its tab shows. An empty title uses name.
func (t *Tabs) AddTab(name, title string, w Widget) {
	t.Add(name, w)
	t.titles[name] = oneLine(title)
	delete(t.last, name)
}

// Attach gives the tabs the application whose focus they manage.
func (t *Tabs) Attach(a *App) { t.app = a }

// CanFocus gives the bar one focus stop whenever it has tabs.
func (t *Tabs) CanFocus() bool { return len(t.names) > 0 }

// HandleKey leaves navigation to the keymap.
func (t *Tabs) HandleKey(Key) bool { return false }

// Keymap returns the keys that switch tabs.
func (t *Tabs) Keymap() *Keymap { return t.keymap }

// Show switches to the named page, keeping focus inside the tabs if it was there.
func (t *Tabs) Show(name string) { t.show(name, false) }

// Next shows the next page, wrapping at the end.
func (t *Tabs) Next() { t.Show(t.adjacent(1)) }

// Previous shows the previous page, wrapping at the start.
func (t *Tabs) Previous() { t.Show(t.adjacent(-1)) }

func (t *Tabs) show(name string, activate bool) {
	if _, ok := t.pages[name]; !ok {
		return
	}
	// A programmatic page change can happen under a popup. Move focus
	// within the layer containing these tabs, leaving the popup alone.
	a := t.app
	var owner *layer
	if a != nil {
		for _, l := range slices.Backward(a.layers) {
			if pathTo(l.w, t) != nil {
				owner = l
				break
			}
		}
	}
	if owner == nil || owner != a.top() && name == t.current {
		t.Pages.Show(name)
		return
	}
	a.ensureFocus(owner)
	prev := owner.focus
	inside := pathTo(t, prev) != nil
	if inside && prev != t {
		t.last[t.current] = prev
	}
	t.Pages.Show(name)
	// Respect a focus change made by OnChange.
	if (!inside && !activate) || t.current != name || !same(owner.focus, prev) || !slices.Contains(a.layers, owner) {
		return
	}
	fields := focusables(t.pages[name])
	switch {
	case len(fields) == 0:
		a.setFocus(owner, t)
	case contains(fields, t.last[name]):
		a.setFocus(owner, t.last[name])
	default:
		a.setFocus(owner, fields[0])
	}
}

func (t *Tabs) adjacent(delta int) string {
	if i := slices.Index(t.names, t.current); i >= 0 {
		return t.names[(i+delta+len(t.names))%len(t.names)]
	}
	return t.current
}

func (t *Tabs) title(name string) string {
	if title := t.titles[name]; title != "" {
		return title
	}
	return oneLine(name)
}

func (t *Tabs) barWidth() int {
	width := 0
	for _, name := range t.names {
		width += textWidth(t.title(name)) + 3
	}
	return max(0, width-1)
}

// Size allows one row for the titles above the current page.
func (t *Tabs) Size(width, height int) (int, int) {
	w, h := width, max(0, height-1)
	page := t.pages[t.current]
	if s, ok := page.(Sizer); ok {
		w, h = s.Size(width, h)
	} else if page == nil {
		w, h = 0, 0
	}
	return min(width, max(w, t.barWidth())), min(height, h+1)
}

// Draw draws the tab bar and the current page.
func (t *Tabs) Draw(c Canvas) {
	// Tab and mouse navigation can move focus to the bar before Show runs.
	if f, ok := c.f.focus.(Focusable); ok && f != t && c.HasFocus(t) {
		t.last[t.current] = f
	}
	bar := c.Sub(0, 0, c.Width(), 1).WithStyle(c.Theme().Bar)
	bar.Fill("")
	t.hits = t.hits[:0]
	t.drawBar(bar)
	c.Sub(0, 1, c.Width(), c.Height()-1).Draw(t.pages[t.current])
}

func (t *Tabs) drawBar(bar Canvas) {
	th := bar.Theme()
	draw := func(x int, name, label string, style theme.Style) int {
		end := x + bar.Text(x, 0, label, style)
		t.hits = append(t.hits, tabHit{x, end, name})
		return end
	}
	x, end, first := 0, bar.Width(), 0
	if t.barWidth() > end {
		// Reserve the ends for clickable arrows. Fit as many complete
		// preceding tabs as possible without displacing the active title.
		if end >= 5 && len(t.names) > 1 {
			x, end = 1, end-1
		}
		first = slices.Index(t.names, t.current)
		room := end - x - textWidth(t.title(t.current)) - 2
		for first > 0 {
			room -= textWidth(t.title(t.names[first-1])) + 3
			if room < 0 {
				break
			}
			first--
		}
		if first > 0 && x > 0 {
			draw(0, t.names[first-1], "‹", th.Muted)
		}
	}
	for _, name := range t.names[first:] {
		title, style := t.title(name), th.Muted
		if name == t.current {
			style = th.BadgeBlurred
			if bar.Focused(t) {
				style = th.Badge
			}
		} else if textWidth(title)+2 > end-x {
			if end < bar.Width() {
				draw(end, name, "›", th.Muted)
			}
			break
		}
		if end-x >= 3 {
			title = " " + truncate(title, end-x-2) + " "
		} else {
			title = truncate(title, end-x)
		}
		x = draw(x, name, title, style) + 1
	}
}

func (*Tabs) mouseHit(_, y int) bool { return y == 0 }

// HandleMouse selects tabs by click or wheel on the title row.
func (t *Tabs) HandleMouse(m Mouse) bool {
	if !t.mouseHit(m.X, m.Y) || m.Action != MousePress {
		return false
	}
	switch m.Button {
	case MouseWheelUp:
		t.show(t.adjacent(-1), true)
	case MouseWheelDown:
		t.show(t.adjacent(1), true)
	case MouseLeft:
		for _, hit := range t.hits {
			if hit.from <= m.X && m.X < hit.to {
				t.show(hit.name, true)
				return true
			}
		}
		return false
	default:
		return false
	}
	return true
}
