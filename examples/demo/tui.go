package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mittwald/cli-kit/table"
	"github.com/mittwald/cli-kit/theme"
	"github.com/mittwald/cli-kit/tui"
)

func newTUICommand() *cobra.Command {
	var mouse, mainScreen bool
	var scheme, progress, bubbles string
	cmd := &cobra.Command{
		Use:   "tui",
		Short: "A ticket tool built from package tui, on made-up tickets (needs a terminal)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			var opts []tui.Option
			s, ok := theme.ParseScheme(scheme)
			if !ok {
				return fmt.Errorf("--theme %q is not one of %v", scheme, theme.Schemes)
			}
			opts = append(opts, tui.WithScheme(s))
			if mouse {
				opts = append(opts, tui.WithMouse())
			}
			if mainScreen {
				opts = append(opts, tui.WithoutAlternateScreen())
			}
			if progress != "top" && progress != "bottom" {
				return fmt.Errorf("--progress %q is neither top nor bottom", progress)
			}
			shape, ok := tui.ParseBubbleShape(bubbles)
			if !ok {
				return fmt.Errorf("--bubbles %q is not one of %v", bubbles, tui.BubbleShapeNames())
			}
			app := newTicketApp(progress == "top", shape, opts...)
			err := app.Run()
			if errors.Is(err, tui.ErrNotATerminal) {
				fmt.Fprintln(os.Stderr, "demo: tui needs a terminal")
				return nil
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&mouse, "mouse", false, "take clicks and the wheel")
	cmd.Flags().BoolVar(&mainScreen, "main-screen", false, "draw on the main screen and leave the last frame there, not on the alternate screen")
	cmd.Flags().StringVar(&scheme, "theme", string(theme.SchemeNexus), "the color scheme: default, muted, deep, pastel or nexus")
	cmd.Flags().StringVar(&bubbles, "bubbles", "filled", "the shape of the speech bubbles: filled, ruled or above (b cycles them)")
	cmd.Flags().StringVar(&progress, "progress", "bottom", "where the progress bar covers the list while it loads: top or bottom")
	return cmd
}

// ticket is a made-up ticket.
type ticket struct {
	id         string
	title      string
	customer   string
	status     string
	department string
	high       bool
	labels     []string
	assignee   string
	subscribed bool
	resubmit   string
	updated    time.Time
	messages   []message
}

type message struct {
	author   string
	at       time.Time
	internal bool
	text     string
}

var (
	statuses    = []string{"open", "inProgress", "waiting", "answered", "closed"}
	departments = []string{"KS", "SWT", "CH", "DEV"}
	allLabels   = []string{"Apps", "Backup", "Datenbank", "DNS", "Domains", "Mail", "Performance", "SSL", "Umzug", "mStudio"}
)

func sampleTickets() []*ticket {
	now := time.Now()
	titles := []string{
		"Serverperformance",
		"Anfrage auf Änderung des Versandlimits: seminarverwaltung@example.com",
		"Anfrage auf Änderung des Versandlimits: rechnung@example.com",
		"Umzug von https://www.example.org/",
		"mStudio sitedraft AI - Zugriff nicht mehr vorhanden",
		"Zertifikat läuft ab: shop.example.net",
		"Backup wiederherstellen für p-ab12cd",
		"DNS-Einträge für neue Domain",
		"Cronjob läuft nicht mehr seit Update",
		"Datenbank-Import bricht ab (max_allowed_packet)",
		"Kündigung Projekt p-zz99yy",
		"Mails landen im Spam 📬",
	}
	people := []string{"Thomas N.", "Arne H.", "Bianca B.", "Karl D.", "Olga E.", "Tim N."}
	var out []*ticket
	for i := range 40 {
		t := &ticket{
			id:         fmt.Sprintf("m-%07d", 3290102+i*7919%999983),
			title:      titles[i%len(titles)],
			customer:   people[i%len(people)],
			status:     statuses[i%len(statuses)],
			department: departments[i%len(departments)],
			high:       i%3 == 0,
			labels:     []string{allLabels[i%len(allLabels)], allLabels[(i*3+1)%len(allLabels)]},
			subscribed: i%2 == 0,
			updated:    now.Add(-time.Duration(i*37) * time.Minute),
		}
		for j := range 3 + i%5 {
			t.messages = append(t.messages, message{
				author:   []string{t.customer, "Support"}[j%2],
				at:       t.updated.Add(-time.Duration(5-j) * time.Hour),
				internal: j%4 == 3,
				text: fmt.Sprintf("Hallo,\n\ndies ist Nachricht %d zum Ticket „%s“. Sie ist lang genug, um im Fenster umzubrechen, "+
					"damit man sieht, wie die Ansicht scrollt und sucht.\n\nViele Grüße", j+1, t.title),
			})
		}
		out = append(out, t)
	}
	return out
}

// ticketApp is the state of the demo.
type ticketApp struct {
	app *tui.App
	// guide lines the titles of the panels up with the page name in the
	// title bar.
	guide   *tui.Guide
	pages   *tui.Pages
	tickets []*ticket
	list    *tui.List[*ticket]
	panel   *tui.Panel
	// wordmark shimmers all along, pausing while no key comes in; progress
	// fills while tickets load, over a row of the list, the first under the
	// header with progressTop and else the last.
	wordmark    *tui.Shimmer
	sendBtn     *tui.Button
	progress    *tui.ProgressBar
	progressTop bool
	// bubbles is the shape of the speech bubbles, by --bubbles or b.
	bubbles tui.BubbleShape
	overlay *tui.Overlay
	filters struct {
		statuses   map[string]bool
		department string
		mine       bool
		high       bool
	}

	// The detail page.
	current  *ticket
	thread   *tui.Viewport
	threadP  *tui.Panel
	reply    *tui.TextArea
	replyP   *tui.Panel
	internal *tui.Toggle
	details  *tui.List[detailRow]
}

// detailRow is a line of the details pane, with what Enter does on it.
type detailRow struct {
	label string
	value func() tui.Line
	edit  func()
}

// newTicketApp returns the application; with progressTop, the progress bar
// covers the first row under the header of the list, else its last row;
// bubbles is the shape of the speech bubbles.
func newTicketApp(progressTop bool, bubbles tui.BubbleShape, opts ...tui.Option) *tui.App {
	t := &ticketApp{tickets: sampleTickets(), progressTop: progressTop, bubbles: bubbles}
	t.filters.statuses = map[string]bool{"open": true, "inProgress": true, "waiting": true}
	t.wordmark = tui.NewShimmer("nexus-cli")
	t.guide = tui.NewGuide()
	t.pages = tui.NewPages()
	t.pages.Add("list", t.listPage())
	t.pages.Add("ticket", t.ticketPage())
	status := tui.NewStatusBar(
		func() tui.Line {
			sep := t.th().Separator
			return tui.Line{{Text: "demo", Style: theme.Bold}, {Text: " · ", Style: sep}, {Text: "tickets", Style: theme.Bold}}
		},
		func() tui.Line {
			pos := t.list.Position()
			if t.pages.Current() == "ticket" {
				pos = t.thread.Position()
			}
			// The slash of a position such as 6/24 recedes as separators do.
			var l tui.Line
			for i, part := range strings.Split(pos, "/") {
				if i > 0 {
					l = append(l, tui.Span{Text: "/", Style: t.th().Separator})
				}
				l = append(l, tui.Span{Text: part})
			}
			return append(l, tui.Span{Text: " "})
		})
	top := tui.NewTitleBar(
		func() tui.Line {
			// The titles of the panels line up with the page name.
			return append(t.wordmark.Line(), tui.Span{Text: tui.Tab}, tui.Span{Text: "conversations", Style: theme.Join(theme.Bold, t.app.Theme().Muted)})
		},
		func() tui.Line {
			return tui.Line{{Text: "support@example.com", Style: t.app.Theme().Muted}}
		}).SetGuide(t.guide)
	root := tui.VBox(tui.Fit(top), tui.Grow(t.pages), tui.Fit(tui.NewLegend()), tui.Fit(status))
	// The wordmark flows until nobody touched a key for half a minute.
	t.app = tui.New(root, append([]tui.Option{tui.WithIdlePause(30 * time.Second)}, opts...)...)
	t.app.Watch(t.wordmark)
	km := t.app.Keymap()
	km.Bind("quit", t.quit, "q").InGroup("General")
	km.Bind("suspend", t.app.Suspend, "ctrl+z").Hide().InGroup("General")
	t.refresh()
	t.reload()
	t.live()
	return t.app
}

// cycleBubbles shows the bubbles in the next shape.
func (t *ticketApp) cycleBubbles() {
	t.bubbles = (t.bubbles + 1) % tui.BubbleShape(len(tui.BubbleShapeNames()))
	t.thread.Relayout()
	t.app.Notifyf(tui.LevelInfo, "bubbles: %s", t.bubbles)
}

// liveEvery is how often the ticket shown is brought up to date.
const liveEvery = 30 * time.Second

// live brings the ticket shown up to date every liveEvery, as new messages
// or changes by others would come in: the ages in the thread and the
// details. Where the thread is scrolled to, the focus and the reply being
// written stay. The timer is armed again from the application's goroutine,
// so it stops when the application does.
func (t *ticketApp) live() {
	time.AfterFunc(liveEvery, func() {
		t.app.Post(func() {
			if t.current != nil && t.pages.Current() == "ticket" {
				t.thread.Relayout()
				t.fillDetails()
			}
			t.live()
		})
	})
}

func (t *ticketApp) quit() {
	if t.pages.Current() == "ticket" {
		t.back()
		return
	}
	t.app.Quit()
}

// th is the theme the application draws with, so the demo's colors follow
// the scheme and the terminal's background.
func (t *ticketApp) th() tui.Theme { return t.app.Theme() }

func (t *ticketApp) statusStyle(status string) theme.Style {
	th := t.th()
	switch status {
	case "open":
		return theme.Join(theme.Bold, th.Error)
	case "inProgress":
		return th.Info
	case "waiting":
		return th.Warning
	case "answered":
		return th.Success
	}
	return th.Muted
}

// statusLabels are the names a status is shown by, in place of the
// internal ones.
var statusLabels = map[string]string{
	"open": "open", "inProgress": "working", "waiting": "waiting", "answered": "answered", "closed": "closed",
}

// white is the text of a badge.
var white = theme.RGB(255, 255, 255)

// statusLabel is the name the status is shown by.
func statusLabel(status string) string {
	if label, ok := statusLabels[status]; ok {
		return label
	}
	return status
}

// statusLabelsOf is the names statuses are shown by, in their order.
func statusLabelsOf(statuses []string) []string {
	out := make([]string, len(statuses))
	for i, s := range statuses {
		out[i] = statusLabel(s)
	}
	return out
}

// statusBadgeStyle is the status as a badge style, its color with white text.
func (t *ticketApp) statusBadgeStyle(status string) theme.Style {
	return tui.SolidWith(t.statusStyle(status), white)
}

// ageStyle colors the age of a ticket by how long it waits: green for
// less than an hour, yellow for less than a day, red after that.
func (t *ticketApp) ageStyle(updated time.Time) theme.Style {
	return t.th().UrgencyStyle(time.Since(updated))
}

// departmentColor and labelColor give each department and each label a
// color of its own, the same on every row.
func departmentColor(d string) theme.Style { return theme.Hashed(d, tui.PastelColors) }

func labelColor(l string) theme.Style { return theme.Hashed(l, tui.PastelColors) }

func age(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// ago says how long ago t was: "Just now", "5m ago", "3h ago", "2d ago".
func ago(t time.Time) string {
	if time.Since(t) < time.Minute {
		return "Just now"
	}
	return age(t) + " ago"
}

// highStyle is the red "!" in front of the title of a ticket of high
// priority.
var highStyle = theme.Join(theme.Bold, theme.RGB(255, 40, 40))

// titleCell is the title of k, behind a red "!" where its priority is
// high.
func (t *ticketApp) titleCell(k *ticket) tui.Line {
	if k.high {
		return tui.Line{{Text: "! ", Style: highStyle}, {Text: k.title}}
	}
	return tui.Text(k.title, "")
}

func (t *ticketApp) listPage() tui.Widget {
	// The columns without colors of their own take the colors of a printed
	// table in turn, so the list looks like the listings of the tool.
	columns := table.NewPalette(os.Getenv, "DEMO").Columns
	t.list = tui.NewList[*ticket](nil).SetCells(func(k *ticket) []tui.Line {
		return []tui.Line{
			tui.Text(statusLabel(k.status), t.statusStyle(k.status)),
			tui.Text(k.id, ""),
			tui.Text(k.department, departmentColor(k.department)),
			t.titleCell(k),
			tui.Tags(k.labels, labelColor, t.th().Muted),
			tui.Text(k.customer, ""),
			tui.Text(age(k.updated), t.ageStyle(k.updated)),
		}
	}).SetColumns(
		tui.Column{Title: "STATUS"},
		tui.Column{Title: "ID", Style: columns[0]},
		tui.Column{Title: "DEPT"},
		tui.Column{Title: "TITLE", Grow: 1, Min: 12, Style: columns[1]},
		tui.Column{Title: "LABELS", Min: 6},
		tui.Column{Title: "CUSTOMER", Min: 6, Style: columns[3]},
		tui.Column{Title: "AGE", Align: tui.AlignRight},
	).SetEmpty("No tickets match the filters").
		SetRowStyle(func(k *ticket) theme.Style {
			if k.status == "closed" {
				return theme.Dim
			}
			return ""
		})
	t.list.OnSelect = t.open
	km := t.list.Keymap()
	km.Bind("filters", t.filterDialog, "f").InGroup("Tickets")
	km.Bind("actions", t.rowMenu, "m", ".").InGroup("Tickets")
	km.Bind("assign", func() { t.assign(t.list.Marked()...) }, "a").InGroup("Tickets")
	km.Bind("labels", func() { t.labelDialog(t.list.Marked()...) }, "l").InGroup("Tickets")
	km.Bind("priority", func() { t.togglePrio(t.list.Marked()...) }, "p").InGroup("Tickets")
	km.Bind("refresh", t.reload, "r", "ctrl+r").InGroup("Tickets")
	t.progress = tui.NewProgressBar("loading tickets", tui.PastelColors[0])
	t.overlay = tui.NewOverlay(t.list, t.progress)
	if t.progressTop {
		t.overlay.SetRow(1)
	}
	t.panel = tui.NewPanel("Tickets", t.overlay).SetGuide(t.guide)
	// The list has a gutter of its own, and the row under the cursor runs
	// from edge to edge.
	t.panel.SetPadding(0)
	return t.panel
}

// refresh applies the filters to the tickets.
func (t *ticketApp) refresh() {
	var shown []*ticket
	for _, k := range t.tickets {
		if len(t.filters.statuses) > 0 && !t.filters.statuses[k.status] {
			continue
		}
		if t.filters.department != "" && k.department != t.filters.department {
			continue
		}
		if t.filters.mine && k.assignee != "me" {
			continue
		}
		if t.filters.high && !k.high {
			continue
		}
		shown = append(shown, k)
	}
	slices.SortStableFunc(shown, func(a, b *ticket) int { return b.updated.Compare(a.updated) })
	t.list.SetItems(shown)
	var parts []string
	for _, s := range statuses {
		if t.filters.statuses[s] {
			parts = append(parts, statusLabel(s))
		}
	}
	if t.filters.mine {
		parts = append(parts, "mine")
	}
	title := tui.Line{{Text: "Tickets"}}
	if len(parts) > 0 {
		title = append(title, tui.Span{Text: strings.Join(parts, " · "), Style: t.th().Muted})
	}
	if t.filters.department != "" {
		if len(parts) > 0 {
			title = append(title, tui.Span{Text: " "})
		}
		title = append(title, tui.Badge(t.filters.department, tui.SolidWith(t.th().Accent, white)))
	}
	t.panel.SetTitleLine(title)
}

// reload pretends to fetch the tickets again, page by page, a bar filling
// over the list meanwhile.
func (t *ticketApp) reload() {
	done := t.app.Busy("loading tickets…")
	t.list.SetLoading(true)
	t.progress.SetValue(0)
	t.overlay.SetHidden(false)
	const pages = 8
	t.app.Go(func() func() {
		for i := range pages {
			time.Sleep(150 * time.Millisecond)
			t.app.Post(func() {
				t.progress.SetLabel(fmt.Sprintf("loading tickets · page %d of %d", i+1, pages)).SetValue(float64(i+1) / pages)
			})
		}
		time.Sleep(300 * time.Millisecond)
		return func() {
			done()
			t.list.SetLoading(false)
			t.overlay.SetHidden(true)
			t.refresh()
			t.app.Notifyf(tui.LevelSuccess, "%d tickets loaded", len(t.tickets))
		}
	})
}

func (t *ticketApp) filterDialog() {
	status := tui.NewCheckList(statusLabelsOf(statuses)).SetHorizontal(true)
	for i, s := range statuses {
		status.SetChecked(i, t.filters.statuses[s])
	}
	dept := tui.NewRadioGroup(append([]string{"any"}, departments...), 0).SetHorizontal(true)
	if i := slices.Index(departments, t.filters.department); i >= 0 {
		dept.SetSelected(i + 1)
	}
	mine := tui.NewSwitch("only assigned to me", t.filters.mine)
	high := tui.NewSwitch("only high priority", t.filters.high)
	form := tui.NewForm().
		Add("Status", status).
		Add("Department", dept).
		Add("Assigned", mine).
		Add("Priority", high)
	var d *tui.Dialog
	apply := func() {
		t.filters.statuses = map[string]bool{}
		for i, on := range status.Checked() {
			if on {
				t.filters.statuses[statuses[i]] = true
			}
		}
		t.filters.department = ""
		if dept.Selected() > 0 {
			t.filters.department = dept.Value()
		}
		t.filters.mine, t.filters.high = mine.Value(), high.Value()
		t.app.Close(d)
		t.refresh()
	}
	form.OnSubmit = apply
	reset := func() {
		t.filters.statuses = map[string]bool{}
		t.filters.department, t.filters.mine, t.filters.high = "", false, false
		t.app.Close(d)
		t.refresh()
	}
	d = tui.NewDialog("Filters", form, tui.NewButton("Apply", apply), tui.NewButton("Reset", reset)).
		SetKeys(tui.Hint("next", "tab"), tui.Hint("toggle", "space"), tui.Hint("apply", "ctrl+s"), tui.Hint("cancel", "esc"))
	t.app.Push(d, tui.LayerOptions{})
}

// rowMenu offers the actions on the marked tickets, or on the one under
// the cursor when none is marked.
func (t *ticketApp) rowMenu() {
	ks := t.list.Marked()
	if len(ks) == 0 {
		return
	}
	title, one, closeLabel := ks[0].id, len(ks) == 1, "Close ticket"
	if !one {
		title, closeLabel = fmt.Sprintf("%d tickets", len(ks)), "Close tickets"
	}
	open := slices.ContainsFunc(ks, func(k *ticket) bool { return k.status != "closed" })
	t.app.Menu(title, []tui.MenuItem{
		{Key: "enter", Label: "Open", Action: func() { t.open(ks[0]) }, Disabled: !one},
		{Key: "a", Label: "Assign to me", Action: func() { t.assign(ks...) }},
		{Key: "p", Label: "Toggle priority", Action: func() { t.togglePrio(ks...) }},
		{Key: "l", Label: "Labels…", Action: func() { t.labelDialog(ks...) }},
		{Key: "s", Label: "Status…", Action: func() { t.statusDialog(ks...) }},
		{Key: "w", Label: "Resubmission…", Action: func() { t.resubmitDialog(ks...) }},
		{Key: "r", Label: "Rename…", Action: func() { t.rename(ks[0]) }, Disabled: !one},
		{Separator: true},
		{Key: "c", Label: closeLabel, Action: func() { t.closeTickets(ks...) }, Disabled: !open},
	})
}

func (t *ticketApp) assign(ks ...*ticket) {
	for _, k := range ks {
		k.assignee = "me"
		if k.status == "open" {
			k.status = "inProgress"
		}
	}
	t.list.ClearMarks()
	t.refresh()
	t.app.Notifyf(tui.LevelSuccess, "Assigned %d ticket(s) to you", len(ks))
}

// togglePrio raises the priority of the tickets, or lowers it where all
// are high already, so the marked tickets end up alike.
func (t *ticketApp) togglePrio(ks ...*ticket) {
	high := slices.ContainsFunc(ks, func(k *ticket) bool { return !k.high })
	for _, k := range ks {
		k.high = high
	}
	t.list.ClearMarks()
	t.refresh()
}

func (t *ticketApp) labelDialog(ks ...*ticket) {
	if len(ks) == 0 {
		return
	}
	cl := tui.NewCheckList(allLabels)
	// A label is checked where every ticket has it.
	before := make([]bool, len(allLabels))
	for i, l := range allLabels {
		before[i] = !slices.ContainsFunc(ks, func(k *ticket) bool { return !slices.Contains(k.labels, l) })
		cl.SetChecked(i, before[i])
	}
	var d *tui.Dialog
	save := func() {
		// Only the labels toggled change: a label some of the tickets
		// have, left unchecked, stays where it is.
		after := cl.Checked()
		for _, k := range ks {
			for i, l := range allLabels {
				switch {
				case after[i] && !before[i] && !slices.Contains(k.labels, l):
					k.labels = append(k.labels, l)
				case !after[i] && before[i]:
					k.labels = slices.DeleteFunc(k.labels, func(x string) bool { return x == l })
				}
			}
			// The labels keep the order of allLabels.
			slices.SortFunc(k.labels, func(a, b string) int { return slices.Index(allLabels, a) - slices.Index(allLabels, b) })
		}
		t.app.Close(d)
		t.list.ClearMarks()
		// The details show a label a row, so the rows change.
		t.refreshDetails(ks)
		t.app.Notifyf(tui.LevelSuccess, "Labels of %d ticket(s) saved", len(ks))
	}
	form := tui.NewForm().Add("", cl)
	form.OnSubmit = save
	d = tui.NewDialog(fmt.Sprintf("Labels (%d tickets)", len(ks)), form, tui.NewButton("Save", save)).
		SetKeys(tui.Hint("check", "space"), tui.Hint("all", "a"), tui.Hint("none", "n"), tui.Hint("save", "ctrl+s"))
	t.app.Push(d, tui.LayerOptions{Focus: cl})
}

func (t *ticketApp) statusDialog(ks ...*ticket) {
	if len(ks) == 0 {
		return
	}
	title := "Status of " + ks[0].id
	if len(ks) > 1 {
		title = fmt.Sprintf("Status of %d tickets", len(ks))
	}
	t.app.Choose(title, statusLabelsOf(statuses), slices.Index(statuses, ks[0].status), func(i int) {
		for _, k := range ks {
			k.status = statuses[i]
		}
		t.list.ClearMarks()
		t.refresh()
		t.refreshDetails(ks)
		t.app.Notifyf(tui.LevelInfo, "%d ticket(s) %s now", len(ks), statusLabel(statuses[i]))
	})
}

func (t *ticketApp) resubmitDialog(ks ...*ticket) {
	if len(ks) == 0 {
		return
	}
	presets := []string{"in 24 hours", "in 48 hours", "tomorrow 8:00", "in a week", "none"}
	t.app.Choose("Resubmission", presets, -1, func(i int) {
		for _, k := range ks {
			k.resubmit = presets[i]
			if presets[i] == "none" {
				k.resubmit = ""
			}
		}
		t.list.ClearMarks()
		t.refreshDetails(ks)
	})
}

// refreshDetails fills the details again where they show one of ks.
func (t *ticketApp) refreshDetails(ks []*ticket) {
	if t.current != nil && slices.Contains(ks, t.current) {
		t.fillDetails()
	}
}

func (t *ticketApp) rename(k *ticket) {
	in := t.app.Prompt("Rename "+k.id, "Title", k.title, func(s string) {
		k.title = s
		t.app.Notify(tui.LevelSuccess, "Renamed")
	})
	in.Validate = func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("the title cannot be empty")
		}
		return nil
	}
}

func (t *ticketApp) closeTickets(ks ...*ticket) {
	if len(ks) == 0 {
		return
	}
	title, msg := "Close "+ks[0].id, "Close “"+ks[0].title+"”? The customer is notified."
	if len(ks) > 1 {
		title, msg = fmt.Sprintf("Close %d tickets", len(ks)), fmt.Sprintf("Close %d tickets? The customers are notified.", len(ks))
	}
	t.app.Confirm(title, msg, func() {
		for _, k := range ks {
			k.status = "closed"
		}
		t.list.ClearMarks()
		t.refresh()
		t.app.Notifyf(tui.LevelSuccess, "%d ticket(s) closed", len(ks))
	})
}

// The ticket page.

func (t *ticketApp) ticketPage() tui.Widget {
	// The scroll bar of the thread and a rule beside the reply make one
	// line down the whole page, between the messages and the details.
	t.thread = tui.NewViewport().SetTrack(true)
	t.threadP = tui.NewPanel("Conversation", t.thread).SetGuide(t.guide)
	t.threadP.SetPadding(0)
	t.reply = tui.NewTextArea().SetLimit(8000).SetPlaceholder("Write a reply… (Markdown)")
	t.internal = tui.NewSwitch("internal", true)
	// The button sends the reply, or takes the ticket while nobody has: it
	// says which, as the web interface does.
	t.sendBtn = tui.NewButton("", t.sendOrTake)
	// The switch sits at the left edge, its label in line with the text,
	// the button at the right one.
	bottom := tui.HBox(tui.Fit(t.internal), tui.Grow(tui.Spacer{}), tui.Fit(t.sendBtn), tui.Fixed(1, tui.Spacer{}))
	t.replyP = tui.NewPanel("Reply", tui.HBox(
		tui.Grow(tui.VBox(tui.Grow(tui.Pad(t.reply, 0, 1, 0, 1)), tui.Fit(bottom))),
		tui.Fixed(1, tui.VRule{}),
	)).SetGuide(t.guide)
	t.replyP.SetPadding(0)
	t.reply.OnChange = func(string) { t.replyFooter() }
	t.internal.OnChange = func(bool) { t.replyFooter() }
	// The fields of the ticket, a label and a value each, across the whole
	// pane: a badge runs to its right edge, the labels take a row each.
	t.details = tui.NewList[detailRow](nil).SetCells(func(r detailRow) []tui.Line {
		return []tui.Line{tui.Text(r.label, t.th().Muted), r.value()}
	}).SetColumns(tui.Column{}, tui.Column{Grow: 1, Fill: true}).SetGutter(1)
	t.details.OnSelect = func(r detailRow) {
		if r.edit != nil {
			r.edit()
		}
	}
	t.details.Keymap().Unbind("/")
	t.details.Keymap().Unbind("space")
	left := tui.VBox(tui.GrowBy(3, t.threadP), tui.GrowBy(2, t.replyP))
	right := tui.NewPanel("Details", t.details).SetGuide(t.guide)
	right.SetPadding(0)
	page := tui.NewKeyed(tui.HBox(tui.GrowBy(3, left), tui.GrowBy(1, right)))
	km := page.Keymap()
	km.Bind("back", t.back, "esc").InGroup("Ticket")
	km.Bind("send", t.send, "ctrl+s").InGroup("Ticket")
	km.Bind("internal", t.internal.Flip, "ctrl+t").InGroup("Ticket")
	km.Bind("reply", func() { t.app.Focus(t.reply) }, "r").InGroup("Ticket")
	km.Bind("assign", func() { t.assign(t.current); t.fillDetails() }, "a").InGroup("Ticket")
	km.Bind("labels", func() { t.labelDialog(t.current) }, "l").InGroup("Ticket")
	km.Bind("bubbles", t.cycleBubbles, "b").Hide().InGroup("Ticket")
	km.Bind("priority", func() { t.togglePrio(t.current); t.fillDetails() }, "p").InGroup("Ticket")
	km.Bind("edit reply", func() {
		t.app.EditText("Reply to "+t.current.id, t.reply.Value(), func(s string) { t.reply.SetValue(s); t.replyFooter() })
	}, "ctrl+e").Hide().InGroup("Ticket")
	return page
}

func (t *ticketApp) back() {
	t.pages.Show("list")
	t.app.Focus(t.list)
}

func (t *ticketApp) open(k *ticket) {
	t.current = k
	t.threadP.SetTitleLine(tui.Line{{Text: k.id}, {Text: k.title, Style: theme.Bold}})
	t.fillThread()
	t.fillDetails()
	t.reply.SetValue("")
	t.replyFooter()
	t.pages.Show("ticket")
	t.app.Focus(t.thread)
}

func (t *ticketApp) fillThread() {
	k := t.current
	// The messages are speech bubbles in the shape chosen: those of the
	// customer at the left, the answers at the right, notes only the team
	// sees in a color of their own.
	t.thread.SetLayout(func(width int) []tui.Line {
		th := t.th()
		var lines []tui.Line
		for _, m := range k.messages {
			// The name in bold, the department of an answer in its
			// color, then how long ago.
			head := tui.Line{{Text: m.author, Style: theme.Bold}}
			if m.author != k.customer {
				head = append(head, tui.Span{Text: " · ", Style: th.Separator}, tui.Span{Text: k.department, Style: departmentColor(k.department)})
			}
			head = append(head, tui.Span{Text: " · ", Style: th.Separator}, tui.Span{Text: ago(m.at), Style: th.Muted})
			kind := tui.MessageIn
			switch {
			case m.internal:
				kind = tui.MessageNote
				head = append(head, tui.Span{Text: " · ", Style: th.Separator}, tui.Span{Text: "internal", Style: theme.Join(theme.Bold, th.Warning)})
			case m.author != k.customer:
				kind = tui.MessageOut
			}
			var body []tui.Line
			for l := range strings.SplitSeq(m.text, "\n") {
				body = append(body, tui.Text(l, ""))
			}
			lines = append(lines, th.Bubble(tui.Bubble{Shape: t.bubbles, Kind: kind, Head: head, Body: body}, width)...)
			lines = append(lines, nil)
		}
		return lines
	})
	t.thread.ScrollBottom()
}

func (t *ticketApp) fillDetails() {
	k := t.current
	val := func(s string) tui.Line { return tui.Text(s, "") }
	rows := []detailRow{
		{label: "Status", value: func() tui.Line { return tui.Line{tui.Badge(statusLabel(k.status), t.statusBadgeStyle(k.status))} }, edit: func() { t.statusDialog(k) }},
		{label: "Assignee", value: func() tui.Line {
			if k.assignee == "" {
				return tui.Text("— (a to take)", t.th().Muted)
			}
			return val(k.assignee)
		}, edit: func() { t.assign(k); t.fillDetails() }},
		{label: "Priority", value: func() tui.Line {
			if k.high {
				return tui.Line{tui.Badge("high", tui.SolidWith(t.th().Error, white))}
			}
			return val("normal")
		}, edit: func() { t.togglePrio(k) }},
		{label: "Department", value: func() tui.Line { return tui.Text(k.department, departmentColor(k.department)) }, edit: func() {
			t.app.Choose("Department", departments, slices.Index(departments, k.department), func(i int) {
				k.department = departments[i]
				// The answers in the conversation name the department.
				if k == t.current {
					t.thread.Relayout()
				}
			})
		}},
	}
	// A label a row, so all show however narrow the pane.
	for i, l := range k.labels {
		name := ""
		if i == 0 {
			name = "Labels"
		}
		rows = append(rows, detailRow{label: name, value: func() tui.Line { return tui.Text(l, labelColor(l)) }, edit: func() { t.labelDialog(k) }})
	}
	if len(k.labels) == 0 {
		rows = append(rows, detailRow{label: "Labels", value: func() tui.Line { return tui.Text("—", t.th().Muted) }, edit: func() { t.labelDialog(k) }})
	}
	rows = append(rows, []detailRow{
		{label: "Resubmit", value: func() tui.Line {
			if k.resubmit == "" {
				return tui.Text("—", t.th().Muted)
			}
			return val(k.resubmit)
		}, edit: func() { t.resubmitDialog(k) }},
		{label: "Subscribed", value: func() tui.Line {
			if k.subscribed {
				return tui.Text("yes", t.th().Success)
			}
			return tui.Text("no", t.th().Muted)
		}, edit: func() { k.subscribed = !k.subscribed }},
		{label: "Customer", value: func() tui.Line { return val(k.customer) }},
		{label: "Messages", value: func() tui.Line { return val(fmt.Sprint(len(k.messages))) }},
	}...)
	t.details.SetItems(rows)
	// The button says whether it sends or takes the ticket.
	t.replyFooter()
}

// sendOrTake sends the reply, or takes the ticket while nobody has.
func (t *ticketApp) sendOrTake() {
	if t.current == nil {
		return
	}
	if t.current.assignee == "" {
		t.assign(t.current)
		t.fillDetails()
		return
	}
	t.send()
}

func (t *ticketApp) replyFooter() {
	style, what := t.th().Warning, "internal note"
	if !t.internal.Value() {
		style, what = t.th().Error, "visible to the customer"
	}
	switch {
	case t.current != nil && t.current.assignee == "":
		t.sendBtn.SetLabel("take ticket")
		t.sendBtn.SetStyle(t.th().Badge)
	case t.internal.Value():
		t.sendBtn.SetLabel("internal →")
		t.sendBtn.SetStyle(tui.SolidWith(t.th().Success, white))
	default:
		t.sendBtn.SetLabel("external →")
		t.sendBtn.SetStyle(tui.SolidWith(t.th().Success, white))
	}
	t.replyP.SetTitleLine(tui.Line{{Text: "Reply"}, {Text: what, Style: style}})
	t.replyP.SetFooter(tui.Text(fmt.Sprintf("%d/%d", t.reply.Len(), t.reply.Limit()), t.th().Muted))
}

func (t *ticketApp) send() {
	text := strings.TrimSpace(t.reply.Value())
	if text == "" {
		t.app.Notify(tui.LevelWarning, "Nothing to send")
		return
	}
	post := func() {
		done := t.app.Busy("sending…")
		k, internal := t.current, t.internal.Value()
		t.app.Go(func() func() {
			time.Sleep(500 * time.Millisecond)
			return func() {
				done()
				k.messages = append(k.messages, message{author: "me", at: time.Now(), internal: internal, text: text})
				if !internal {
					k.status = "answered"
				}
				k.updated = time.Now()
				t.refresh()
				// The user may have gone on meanwhile: only the draft sent
				// is cleared, and only the thread shown is filled again.
				if t.current != k {
					t.app.Notifyf(tui.LevelSuccess, "Sent to %s", k.id)
					return
				}
				if strings.TrimSpace(t.reply.Value()) == text {
					t.reply.SetValue("")
					t.replyFooter()
				}
				t.fillThread()
				t.app.Notify(tui.LevelSuccess, "Sent")
			}
		})
	}
	if t.internal.Value() {
		post()
		return
	}
	t.app.Confirm("Send to the customer", "The customer gets this reply by email. Send it?", post)
}
