package tui

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mittwald/cli-kit/spinner"
	"github.com/mittwald/cli-kit/theme"
)

// ErrNotATerminal is what [App.Run] returns when its input or output is not
// a terminal.
var ErrNotATerminal = errors.New("tui: not a terminal")

// ErrInputClosed is what [App.Run] returns when the terminal went away
// before the application quit.
var ErrInputClosed = errors.New("tui: input closed")

// escapeGrace is how long the rest of a split escape sequence may take
// before a pending ESC counts as the Esc key.
const escapeGrace = 40 * time.Millisecond

// noticeTime is how long a notice stays in the status bar.
const noticeTime = 4 * time.Second

// tickInterval is how often the screen is redrawn while something moves on
// it: a spinner, or a notice that is to go.
const tickInterval = 100 * time.Millisecond

// Level is the severity of a notice.
type Level int

// The levels of a notice.
const (
	LevelInfo Level = iota
	LevelSuccess
	LevelWarning
	LevelError
)

// String is the label a notice of the level carries in the status bar:
// INFO, OK, WARN or ERROR, as package notice labels its notices.
func (l Level) String() string {
	switch l {
	case LevelSuccess:
		return "OK"
	case LevelWarning:
		return "WARN"
	case LevelError:
		return "ERROR"
	}
	return "INFO"
}

// Notice is a message shown in the status bar for a while.
type Notice struct {
	Level Level
	Text  string
	until time.Time
}

// LayerOptions shape a layer pushed with [App.Push].
type LayerOptions struct {
	// Width and Height are the size of the layer in cells. Zero takes what
	// the widget asks for as a [Sizer], or else two thirds of the screen.
	// The layer is never larger than the screen.
	Width, Height int
	// Anchor places the layer below this widget, or above it where
	// there is more room. Without a visible anchor the layer is centered.
	Anchor Widget
	// NoEscape keeps Esc from closing the layer, for a layer that binds Esc
	// itself or must be answered.
	NoEscape bool
	// Focus is the widget that takes the focus, the first one that can
	// when nil.
	Focus Focusable
	// OnClose is called once the layer is closed, however that happens.
	OnClose func()
}

// layer is the root widget or a widget pushed over it.
type layer struct {
	w          Widget
	opts       LayerOptions
	focus      Focusable
	announced  Focusable // Last widget sent FocusChanged(true).
	suspending bool
	closing    bool
}

// Option configures an App.
type Option func(*App)

// WithTheme sets the styles the widgets draw with; DefaultTheme otherwise,
// or PlainTheme where the terminal takes no colors.
func WithTheme(t Theme) Option { return func(a *App) { a.theme, a.themed = t, true } }

// WithScheme draws in the theme of scheme for the terminal's background,
// as ThemeOf picks it, or in PlainTheme where the terminal takes no colors,
// as without a theme.
func WithScheme(s theme.Scheme) Option {
	return func(a *App) { a.theme, a.themed = ThemeOf(s), false }
}

// WithIdlePause lets the application rest once no key, click or paste came
// in for d, until the next one does: Animated widgets stand still and the
// screen is not redrawn for them, so an application left alone costs
// nothing. A spinner and a notice go on. 0, the default, never rests.
func WithIdlePause(d time.Duration) Option { return func(a *App) { a.idlePause = d } }

// WithKeySymbols shows keys with symbols, in the legend, the help and the
// hints: those of DefaultKeySymbols, changed by symbols, such as
// KeySymbols{"enter": "enter"} for a font without ⏎.
func WithKeySymbols(symbols KeySymbols) Option {
	return func(a *App) {
		a.keySymbols = DefaultKeySymbols()
		maps.Copy(a.keySymbols, symbols)
	}
}

// KeySymbols returns the symbols the application shows keys with, its
// own: a change to them shows in this application only.
func (a *App) KeySymbols() KeySymbols {
	if a == nil {
		return DefaultKeySymbols()
	}
	if a.keySymbols == nil {
		a.keySymbols = DefaultKeySymbols()
	}
	return a.keySymbols
}

// WithMouse turns the mouse on: clicks focus widgets and reach Clickers,
// the wheel scrolls. Text can then be selected with Shift held, in most
// terminals.
func WithMouse() Option { return func(a *App) { a.mouse = true } }

// WithTerminal makes the application run on in and out rather than on
// os.Stdin and os.Stdout. Both must be the same terminal.
func WithTerminal(in, out *os.File) Option {
	return func(a *App) { a.in, a.out = in, out }
}

// WithAlternateScreen draws on the terminal's alternate screen, as a
// full-screen editor does: the shell's screen comes back as it was once
// the application ends, and nothing of it is left.
//
// Without it the application draws on the main screen: what the screen
// showed before scrolls up into the scrollback, and the last frame stays
// on the screen, above the shell's prompt, once the application ends or is
// suspended. Text that scrolled away, such as the lines before a resize,
// may be left in the scrollback.
func WithAlternateScreen() Option { return func(a *App) { a.altScreen = true } }

// WithoutHelp leaves out the "?" binding that shows the help.
func WithoutHelp() Option { return func(a *App) { a.noHelp = true } }

// WithBusySpinner chooses the status bar animation for App.Busy.
func WithBusySpinner(animation spinner.Animation) Option {
	return func(a *App) { a.busySpinner = animation }
}

// App runs a full-screen application: it takes the terminal over, draws
// the widget tree for every change and hands keys, pastes and the mouse to
// the widgets.
//
// Everything about the application, its widgets included, belongs to the
// goroutine that runs it. Work that blocks, such as a request, goes through
// [App.Go]; other goroutines reach the application through [App.Post].
type App struct {
	root         *layer
	layers       []*layer
	layerVersion uint64
	keymap       *Keymap
	theme        Theme
	themed       bool
	mouse        bool
	// altScreen draws on the alternate screen rather than the main one.
	altScreen bool
	noHelp    bool
	in        *os.File
	out       *os.File

	// queue holds what Post handed over, and wake says it holds something.
	queueMu sync.Mutex
	queue   []func()
	wake    chan struct{}
	pending sync.WaitGroup
	panics  chan any

	quit   bool
	err    error
	width  int
	height int
	prev   *buffer
	// lastInput is when the last key, click or paste came in; idlePause
	// how long after it the application rests, 0 for never.
	lastInput time.Time
	idlePause time.Duration
	// keySymbols show the keys, nil for DefaultKeySymbols.
	keySymbols KeySymbols
	// watched are widgets shown through another's text, which animate
	// with it.
	watched []Widget
	// spare is a buffer no longer shown, which the next frame draws into;
	// readable caches what readable makes of a style across frames.
	spare    *buffer
	readable map[theme.Style]theme.Style
	regions  []region
	input    []byte
	// skipPaste drops input up to the end of a paste that was too long.
	skipPaste bool

	notice      *Notice
	busy        []string
	busySpinner spinner.Animation
	fade        fadeSurface
	started     time.Time
	// redraw asks for the whole screen to be drawn again.
	redraw bool
	// suspend is set by Suspend for the loop to act on.
	suspend bool
}

// New returns an application that shows root.
func New(root Widget, opts ...Option) *App {
	a := &App{
		root:    &layer{w: root},
		keymap:  NewKeymap(),
		theme:   DefaultTheme(),
		wake:    make(chan struct{}, 1),
		panics:  make(chan any, 1),
		started: time.Now(),
	}
	a.layers = []*layer{a.root}
	for _, o := range opts {
		o(a)
	}
	attach(a, root)
	a.keymap.Bind("quit", a.Quit, "ctrl+c").Hide().InGroup("General")
	if !a.noHelp {
		a.keymap.Bind("help", a.ShowHelp, "?", "f1").InGroup("General")
	}
	return a
}

// Keymap returns the bindings of the whole application. They apply when
// no widget on the focus path took the key, and not while a layer is
// pushed. Ctrl-C quits and "?" shows the help unless WithoutHelp was given.
func (a *App) Keymap() *Keymap { return a.keymap }

// Theme returns the styles the widgets draw with.
func (a *App) Theme() Theme { return a.theme }

// Root returns the widget the application shows.
func (a *App) Root() Widget { return a.root.w }

// SetRoot shows w instead of the root widget, with the focus on its first
// focusable widget.
func (a *App) SetRoot(w Widget) {
	a.root.w = w
	a.layerVersion++
	a.setFocus(a.root, nil)
	attach(a, w)
	a.ensureFocus(a.root)
}

// Size is the size of the screen in cells.
func (a *App) Size() (width, height int) { return a.width, a.height }

// Quit ends Run once the current event is handled.
func (a *App) Quit() { a.quit = true }

// QuitWith ends Run, which then returns err.
func (a *App) QuitWith(err error) { a.quit, a.err = true, err }

// Post runs fn on the application's goroutine. It may be called from any
// goroutine; fn may change widgets, and the screen is redrawn after it.
func (a *App) Post(fn func()) {
	a.queueMu.Lock()
	a.queue = append(a.queue, fn)
	a.queueMu.Unlock()
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

// runPosted runs what Post handed over, also what those functions post.
func (a *App) runPosted() {
	for {
		a.queueMu.Lock()
		fns := a.queue
		a.queue = nil
		a.queueMu.Unlock()
		if len(fns) == 0 {
			return
		}
		for _, fn := range fns {
			fn()
		}
	}
}

// Go runs work on a goroutine of its own and the function it returns back
// on the application's goroutine, where it may change widgets:
//
//	app.Go(func() func() {
//		tickets, err := client.List(ctx, query) // blocks
//		return func() { list.SetItems(tickets); ... }
//	})
//
// A panic in work is raised again on the application's goroutine, where
// Run puts the terminal back before the program ends.
func (a *App) Go(work func() func()) {
	a.pending.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				select {
				case a.panics <- r:
				default:
				}
				a.Post(func() {})
			}
		}()
		if done := work(); done != nil {
			a.Post(done)
		}
	})
}

// Busy shows text with a spinner in the status bar until the function it
// returns is called: around work started with Go.
func (a *App) Busy(text string) (done func()) {
	a.busy = append(a.busy, text)
	var once sync.Once
	return func() {
		once.Do(func() {
			for i, t := range a.busy {
				if t == text {
					a.busy = append(a.busy[:i], a.busy[i+1:]...)
					break
				}
			}
		})
	}
}

// Notify shows text in the status bar for a few seconds.
func (a *App) Notify(level Level, text string) {
	a.notice = &Notice{Level: level, Text: text, until: time.Now().Add(noticeTime)}
}

// Notifyf is Notify with a format.
func (a *App) Notifyf(level Level, format string, args ...any) {
	a.Notify(level, fmt.Sprintf(format, args...))
}

// Status returns the notice to show now, if any, and what the application
// is busy with, with a spinner frame for it: what a [StatusBar] draws.
func (a *App) Status() (notice *Notice, busy string) {
	notice, line := a.statusLine()
	return notice, line.String()
}

func (a *App) statusLine() (notice *Notice, busy Line) {
	if a.notice != nil && time.Now().After(a.notice.until) {
		a.notice = nil
	}
	if len(a.busy) > 0 {
		animation := a.busySpinner
		if animation.NeedsBackground() {
			animation = animation.WithBackground(a.fadeBackground(a.theme.StatusBar))
		}
		busy = spinnerLine(animation, time.Since(a.started), a.theme.SpinnerPalette())
		busy = append(busy, Span{Text: " " + a.busy[len(a.busy)-1], Style: a.theme.Accent})
	}
	return a.notice, busy
}

// top is the layer that takes the keys.
func (a *App) top() *layer { return a.layers[len(a.layers)-1] }

// Push shows w over everything else, until Esc or Pop closes it. Keys go
// to the layer only.
func (a *App) Push(w Widget, opts LayerOptions) {
	a.push(w, opts, nil)
}

func (a *App) push(w Widget, opts LayerOptions, ready func() bool) {
	l := &layer{w: w, opts: opts}
	attach(a, w)
	a.top().blur()
	// A blur callback can move focus or push another popup. Suspend the
	// actual replacement. Further redirects on that layer only take
	// effect when uncovered, so two blur handlers cannot bounce focus.
	for a.top().announced != nil {
		covered := a.top()
		covered.suspending = true
		covered.blur()
		covered.suspending = false
	}
	// A blur callback can invalidate a dropdown before it has a layer
	// to dismiss. Cancel it without ever handing it the keyboard.
	if ready != nil && !ready() {
		if opts.OnClose != nil {
			opts.OnClose()
		}
		a.ensureFocus(a.top())
		a.top().gain()
		return
	}
	a.layers = append(a.layers, l)
	a.layerVersion++
	if opts.Focus != nil {
		a.setFocus(l, opts.Focus)
	}
	a.ensureFocus(l)
}

// notifyFocus tells w, where it wants to know, that it gained or lost the
// focus.
func notifyFocus(w Focusable, focused bool) {
	if f, ok := w.(Focuser); ok {
		f.FocusChanged(focused)
	}
}

// Keep notifications separate from the focus target. A callback can read
// or redirect focus, or push a popup, before the next field gains focus.
func (l *layer) blur() {
	prev := l.announced
	l.announced = nil
	notifyFocus(prev, false)
}

func (l *layer) gain() {
	if !l.closing && !l.suspending && l.announced == nil && l.focus != nil {
		l.announced = l.focus
		notifyFocus(l.focus, true)
	}
}

// Pop closes the topmost layer. The root widget is never closed.
func (a *App) Pop() {
	a.dismiss(a.top())
}

// Focus and edit callbacks can close this layer again, or push a new
// one. Remove only the original layer and restore focus only if exposed.
func (a *App) dismiss(l *layer) {
	if l == a.root || l.closing {
		return
	}
	l.closing = true
	a.setFocus(l, nil)
	// Resolve any lost focus while the layer is still covered. This ends
	// discarded edits without sending a second blur to the old field.
	if l == a.top() {
		a.ensureFocus(a.layers[len(a.layers)-2])
	}
	i := slices.Index(a.layers, l)
	if i <= 0 {
		return
	}
	a.layers = slices.Delete(a.layers, i, i+1)
	a.layerVersion++
	if i == len(a.layers) {
		a.top().gain()
	}
	if l.opts.OnClose != nil {
		l.opts.OnClose()
	}
}

// Close closes the layer showing w, and the layers above it.
func (a *App) Close(w Widget) {
	for i := len(a.layers) - 1; i > 0; i-- {
		if same(a.layers[i].w, w) {
			// Callbacks may change the stack while closing these layers.
			for _, l := range slices.Backward(slices.Clone(a.layers[i:])) {
				a.dismiss(l)
			}
			return
		}
	}
}

// Layers reports how many layers are pushed over the root widget.
func (a *App) Layers() int { return len(a.layers) - 1 }

// Focused returns the widget with the focus, nil if none can take it.
func (a *App) Focused() Focusable {
	if l := a.focusedLayer(); l != nil {
		return l.focus
	}
	return nil
}

// Repairing focus can finish an edit and run callbacks that change the
// layer stack, visible page or enabled fields. After a repair, traverse
// the current tree again before dispatching input.
func (a *App) focusedLayer() *layer {
	// A container can return a fresh, unidentifiable widget on every
	// traversal. Drop the unstable target instead of blocking the loop.
	for range 8 {
		l, version := a.top(), a.layerVersion
		if !a.ensureFocus(l) && version == a.layerVersion {
			return l
		}
	}
	return nil
}

// Focus gives the focus to w, which must be part of the topmost layer.
func (a *App) Focus(w Focusable) {
	a.setFocus(a.top(), w)
}

// An embedding widget inherits the field's bindings and this method.
// The wrapper owns focus and its screen region anchors the dropdown.
func ownsField(owner, field Widget) bool {
	if same(owner, field) {
		return true
	}
	f, ok := owner.(interface{ dropdownField() Focusable })
	return ok && same(f.dropdownField(), field)
}

// A dropdown belongs to the field, its possibly embedded focus owner,
// and the layer in which it was opened. Callbacks can replace any of them.
type dropdownAnchor struct {
	app          *App
	layer        *layer
	owner, field Focusable
}

func (d *dropdownAnchor) valid() bool {
	return !d.layer.closing && same(d.layer.focus, d.owner) && ownsField(d.owner, d.field) &&
		d.field.CanFocus() && d.owner.CanFocus() && pathTo(d.layer.w, d.owner) != nil
}

func (d *dropdownAnchor) active() bool {
	return d.app.top() == d.layer && d.valid()
}

func (a *App) focusAnchor(field Focusable) *dropdownAnchor {
	if !field.CanFocus() {
		return nil
	}
	l := a.top()
	for _, owner := range focusables(l.w) {
		if ownsField(owner, field) {
			anchor := &dropdownAnchor{a, l, owner, field}
			a.Focus(owner)
			if anchor.active() {
				return anchor
			}
			break
		}
	}
	return nil
}

func (a *App) setFocus(l *layer, w Focusable) {
	if same(l.focus, w) {
		return
	}
	// Publish the incoming focus before any callback can inspect it.
	previous := l.focus
	l.focus = w
	// A key can expose a new page and focus a child before the next
	// frame. Initialize its focus path before dispatching more input.
	for _, node := range pathTo(l.w, w) {
		if at, ok := node.(Attached); ok {
			at.Attach(a)
		}
		if parent, ok := node.(interface{ rememberFocus(Focusable) }); ok {
			parent.rememberFocus(w)
		}
	}
	// Changing a covered layer's focus ends its edit. Covering it alone
	// keeps the edit alive and only suspends focus notifications.
	if prev, ok := previous.(interface{ leaveFocus(Focusable) }); ok {
		prev.leaveFocus(w)
	}
	if l == a.top() && same(l.focus, w) {
		l.blur()
		if l == a.top() {
			l.gain()
		}
	}
}

// ensureFocus moves the focus of l to its first focusable widget when the
// widget that had it went or cannot take it any more. It reports whether
// a focus transition was needed.
func (a *App) ensureFocus(l *layer) bool {
	if l.closing {
		return false
	}
	list := focusables(l.w)
	if contains(list, l.focus) || len(list) == 0 && l.focus == nil {
		return false
	}
	if len(list) == 0 {
		a.setFocus(l, nil)
	} else {
		a.setFocus(l, list[0])
	}
	return true
}

// FocusNext moves the focus to the next focusable widget of the topmost
// layer, by delta steps: 1 forward, -1 back.
func (a *App) FocusNext(delta int) {
	l := a.top()
	list := focusables(l.w)
	if len(list) == 0 {
		return
	}
	i := 0
	for j, f := range list {
		if same(f, l.focus) {
			i = j
			break
		}
	}
	i = ((i+delta)%len(list) + len(list)) % len(list)
	a.setFocus(l, list[i])
}

// focusPath is the widgets from the root of the topmost layer down to the
// focused one.
func (a *App) focusPath() []Widget {
	l := a.focusedLayer()
	if l == nil {
		return []Widget{a.top().w}
	}
	if l.focus == nil {
		return []Widget{l.w}
	}
	if p := pathTo(l.w, l.focus); p != nil {
		return p
	}
	return []Widget{l.w}
}

// takesText reports whether w takes typed characters as text.
func takesText(w Widget) bool {
	t, ok := w.(interface{ TakesText() bool })
	return ok && t.TakesText()
}

// printableKey reports whether a key name types a character.
func printableKey(name string) bool {
	return utf8.RuneCountInString(name) == 1 || name == "space"
}

// ActiveBindings returns the bindings that apply now, the focused widget's
// first, each key once: what the legend shows. While a text field has the
// focus, the bindings of its parents to plain characters are left out,
// since the field takes those keys.
func (a *App) ActiveBindings() []*Binding {
	path := a.focusPath()
	focused := path[len(path)-1]
	text := takesText(focused)
	reserved, _ := focused.(interface{ reservesKey(string) bool })
	seen := map[string]bool{}
	var out []*Binding
	add := func(km *Keymap, own bool) {
		for _, b := range km.Bindings() {
			var keys []string
			for _, k := range b.Keys {
				if !seen[k] && (!text || !printableKey(k) || own && reserved != nil && reserved.reservesKey(k)) {
					keys = append(keys, k)
				}
			}
			if len(keys) == 0 {
				continue
			}
			for _, k := range b.Keys {
				seen[k] = true
			}
			if len(keys) < len(b.Keys) {
				// The keys the field takes are left out of the label.
				short := *b
				short.Keys = keys
				b = &short
			}
			out = append(out, b)
		}
	}
	for i, w := range slices.Backward(path) {
		if b, ok := w.(Bindings); ok {
			add(b.Keymap(), i == len(path)-1)
		}
	}
	if len(a.layers) == 1 {
		add(a.keymap, false)
	} else {
		for _, b := range a.keymap.Bindings() {
			if b.Keys[0] == "ctrl+c" {
				add(&Keymap{bindings: []*Binding{b}}, false)
			}
		}
	}
	return out
}

// HandleKey hands k to the widgets as a key typed: the bindings on the
// focus path from the focused widget up, the focused widget, Tab and Esc
// of the layer, and the application's bindings. It reports whether
// anything took the key.
func (a *App) HandleKey(k Key) bool {
	a.lastInput = time.Now()
	path := a.focusPath()
	focused := path[len(path)-1]
	name := k.String()
	// A widget that takes text now, such as a field or a list whose filter
	// is open, gets the key before its own bindings, so a binding to "j"
	// does not take the letter typed.
	own := func() bool {
		// A widget that cannot take the focus, standing in for the focus
		// as the root of a layer, takes no keys of its own either.
		if f, ok := focused.(Focusable); ok && !f.CanFocus() {
			return false
		}
		if b, ok := focused.(Bindings); ok {
			if bind := b.Keymap().Lookup(k); bind != nil {
				bind.Action()
				return true
			}
		}
		return false
	}
	typed := func() bool {
		f, ok := focused.(Focusable)
		return ok && f.CanFocus() && f.HandleKey(k)
	}
	// Extended terminals distinguish these editing keys. Let explicit
	// bindings use the modifiers before falling back to the editor.
	text := takesText(focused)
	fallback := text && (name == "shift+enter" || name == "ctrl+backspace")
	if fallback {
		if own() {
			return true
		}
	} else if text {
		if typed() || own() {
			return true
		}
	} else if own() || typed() {
		return true
	}
	for i := len(path) - 2; i >= 0; i-- {
		if b, ok := path[i].(Bindings); ok {
			if bind := b.Keymap().Lookup(k); bind != nil {
				bind.Action()
				return true
			}
		}
	}
	switch name {
	case "tab":
		a.FocusNext(1)
		return true
	case "shift+tab":
		a.FocusNext(-1)
		return true
	case "esc":
		if len(a.layers) > 1 && !a.top().opts.NoEscape {
			a.Pop()
			return true
		}
	}
	if len(a.layers) == 1 || name == "ctrl+c" {
		if bind := a.keymap.Lookup(k); bind != nil {
			bind.Action()
			return true
		}
	}
	if fallback && typed() {
		return true
	}
	if name == "shift+enter" {
		return a.HandleKey(Key{Code: KeyEnter})
	}
	return false
}

// handlePaste hands pasted text to the focused widget, or, where it takes no
// paste, as keys.
func (a *App) handlePaste(text string) {
	if p, ok := a.Focused().(Paster); ok && p.HandlePaste(text) {
		return
	}
	for _, r := range text {
		switch r {
		case '\n':
			a.HandleKey(Key{Code: KeyEnter})
		case '\t':
			a.HandleKey(Key{Code: KeyTab})
		default:
			a.HandleKey(Key{Code: KeyRune, Rune: r})
		}
	}
}

// handleMouse gives m to the widget under it, the topmost first. Only the
// widgets of the topmost layer take the mouse: a click beside a dialog
// reaches nothing.
func (a *App) handleMouse(m Mouse) {
	layer, version := a.top(), a.layerVersion
	for _, r := range slices.Backward(a.regions) {
		if version != a.layerVersion {
			return
		}
		if m.X < r.x || m.Y < r.y || m.X >= r.x+r.w2 || m.Y >= r.y+r.h {
			continue
		}
		if pathTo(layer.w, r.w) == nil {
			continue
		}
		rel := m
		rel.X, rel.Y = m.X-r.x, m.Y-r.y
		// A focusable container may only own part of its rectangle.
		// Check before moving focus, even if a child declined the click.
		if hit, ok := r.w.(interface{ mouseHit(x, y int) bool }); ok && !hit.mouseHit(rel.X, rel.Y) {
			continue
		}
		if m.Action == MousePress && m.Button == MouseLeft {
			if f, ok := r.w.(Focusable); ok && f.CanFocus() {
				a.setFocus(layer, f)
				// Leaving the previous field can open a popup or switch
				// pages. Do not deliver this click to a covered or removed target.
				if version != a.layerVersion || pathTo(layer.w, f) == nil || !f.CanFocus() {
					return
				}
			}
		}
		if c, ok := r.w.(Clicker); ok {
			if c.HandleMouse(rel) {
				return
			}
		}
	}
}

// handle hands one decoded event to the application.
func (a *App) handle(ev any) {
	switch ev := ev.(type) {
	case Key:
		a.HandleKey(ev)
	case Paste:
		a.lastInput = time.Now()
		a.handlePaste(ev.Text)
	case Mouse:
		a.lastInput = time.Now()
		a.handleMouse(ev)
	}
}

// feed decodes the bytes read and hands their events over. Bytes that
// start a sequence not complete yet are kept for the next read; more=false
// decodes them as they are.
func (a *App) feed(data []byte, more bool) {
	a.input = append(a.input, data...)
	for len(a.input) > 0 {
		if a.skipPaste {
			end := strings.Index(string(a.input), pasteEnd)
			if end < 0 {
				// The end marker may be split across reads: its start is
				// kept.
				keep := min(len(a.input), len(pasteEnd)-1)
				a.input = append([]byte(nil), a.input[len(a.input)-keep:]...)
				return
			}
			a.input = a.input[end+len(pasteEnd):]
			a.skipPaste = false
			continue
		}
		if !more && pasteOpen(a.input) {
			// A paste that pauses is not cut short: it waits for its end,
			// up to the size a paste may have.
			return
		}
		if a.fade.asked && a.input[0] == 0x1b {
			if n := a.fade.reply(a.input, more); n >= 0 {
				if n == 0 {
					return
				}
				a.input = a.input[n:]
				continue
			}
		}
		ev, n := decode(a.input, more)
		if n == 0 {
			return
		}
		a.input = a.input[n:]
		if p, ok := ev.(Paste); ok && p.cut {
			a.skipPaste = true
		}
		if ev != nil {
			a.handle(ev)
		}
	}
	a.input = nil
}

// pasteOpen reports whether buf starts a bracketed paste whose end has
// not arrived yet, and that may still grow.
func pasteOpen(buf []byte) bool {
	s := string(buf)
	return strings.HasPrefix(s, pasteStart) && !strings.Contains(s, pasteEnd) && len(buf) < maxPaste
}

// layerRect is where a layer goes on a screen of w×h.
func layerRect(l *layer, w, h int, regions []region) (x, y, lw, lh int) {
	var anchor region
	if l.opts.Anchor != nil {
		for _, r := range slices.Backward(regions) {
			if same(r.w, l.opts.Anchor) {
				anchor = r
				// A dropdown can cover its field's hints without removing
				// those rows from the surrounding layout.
				if field, ok := r.w.(interface{ inputRows(int, int) int }); ok {
					anchor.h = field.inputRows(r.w2, r.h)
				} else if s, ok := r.w.(Sizer); ok && r.h == h {
					_, rows := s.Size(r.w2, r.h)
					anchor.h = min(r.h, max(1, rows))
				}
				break
			}
		}
	}
	below := h - anchor.y - anchor.h
	lw, lh = l.opts.Width, l.opts.Height
	if s, ok := l.w.(Sizer); ok && (lw == 0 || lh == 0) {
		// Let dropdowns choose a compact view that fits on one side.
		availableW, availableH := w-2, h-2
		if anchor.w != nil {
			availableW, availableH = w, max(anchor.y, below)
		}
		sw, sh := s.Size(availableW, availableH)
		if lw == 0 {
			lw = sw
		}
		if lh == 0 {
			lh = sh
		}
	}
	if lw <= 0 {
		lw = w * 2 / 3
	}
	if lh <= 0 {
		lh = h * 2 / 3
	}
	lw, lh = min(lw, w), min(lh, h)
	if anchor.w != nil {
		x, y = min(anchor.x, w-lw), anchor.y+anchor.h
		if lh > below && anchor.y > below {
			y = anchor.y - lh
		}
		return x, max(0, min(y, h-lh)), lw, lh
	}
	return (w - lw) / 2, (h - lh) / 3, lw, lh
}

// render draws a frame of the whole application.
func (a *App) render(w, h int) (*buffer, *frame) {
	// Allow each popup to disappear during layout and one extra pass
	// for guides. A widget that keeps changing layers must not stall input.
	for retries := len(a.layers); ; retries-- {
		version := a.layerVersion
		buf, f := a.renderOnce(w, h)
		moved := f.settle()
		if retries == 0 || version == a.layerVersion && !moved {
			return buf, f
		}
		a.spare = buf
	}
}

// clearRegions is regions emptied for a new frame, its widgets let go of
// so a widget no longer shown is not kept alive.
func clearRegions(regions []region) []region {
	clear(regions)
	return regions[:0]
}

// renderOnce draws a frame, its titles aligned to the guides of the last.
func (a *App) renderOnce(w, h int) (*buffer, *frame) {
	version := a.layerVersion
	buf := a.spare.reuse(w, h)
	a.spare = nil
	if a.readable == nil || len(a.readable) > 4096 {
		a.readable = map[theme.Style]theme.Style{}
	}
	path := a.focusPath()
	f := &frame{buf: buf, theme: a.theme, cursorX: -1, cursorY: -1, readable: a.readable, regions: clearRegions(a.regions)}
	f.focusPath = path
	f.focus = path[len(path)-1]
	f.app = a
	app := Canvas{f: f, w: w, h: h}
	for i, l := range a.layers {
		// Drawing a field can invalidate its menu and shift or clear
		// the remaining slots. Rebuild the focus path and regions afresh.
		if version != a.layerVersion {
			break
		}
		// A widget shown now, such as on a page just switched to, has
		// its application before it is sized.
		attach(a, l.w)
		if i == 0 {
			app.Draw(l.w)
			continue
		}
		x, y, lw, lh := layerRect(l, w, h, f.regions)
		c := app.Sub(x, y, lw, lh).WithStyle(a.theme.Dialog)
		c.Fill("")
		if i < len(a.layers)-1 {
			// A layer below the top one draws without the focus.
			saved := f.focusPath
			f.focusPath = nil
			c.Draw(l.w)
			f.focusPath = saved
			continue
		}
		c.Draw(l.w)
	}
	a.regions = f.regions
	return buf, f
}

// moving reports whether the screen changes without an event: a spinner
// turns, a notice is to go or a widget is Animated.
func (a *App) moving() bool { return a.pace() > 0 }

// pace is how often the screen is redrawn without an event, 0 for never:
// the shortest interval requested by the status bar and animated widgets.
func (a *App) pace() time.Duration {
	var d time.Duration
	if len(a.busy) > 0 {
		d = a.busySpinner.RefreshInterval()
	}
	if a.notice != nil && (d == 0 || d > tickInterval) {
		d = tickInterval
	}
	if a.Resting() {
		return d
	}
	roots := make([]Widget, 0, len(a.layers)+len(a.watched))
	for _, l := range a.layers {
		roots = append(roots, l.w)
	}
	for _, w := range append(roots, a.watched...) {
		if i := animationPace(w); i > 0 && (d == 0 || i < d) {
			d = i
		}
	}
	return d
}

// Watch redraws the application while ws are Animating, widgets whose text
// another one shows rather than drawing them itself, such as a Shimmer
// whose Line the text of a title bar holds.
func (a *App) Watch(ws ...Widget) {
	for _, w := range ws {
		attach(a, w)
	}
	a.watched = append(a.watched, ws...)
}

// Resting reports whether the application rests, as WithIdlePause has
// it: an Animated widget that would flow stands still while it does.
func (a *App) Resting() bool { return a.idlePause > 0 && a.Idle() >= a.idlePause }

// Idle is how long ago the last key, click or paste came in.
func (a *App) Idle() time.Duration {
	if a.lastInput.IsZero() {
		return time.Since(a.started)
	}
	return time.Since(a.lastInput)
}

// ShowHelp shows every binding that applies now, grouped, in a layer.
func (a *App) ShowHelp() {
	a.Push(newHelp(a), LayerOptions{})
}

// Suspend hands the terminal back to the shell, as Ctrl-Z does in other
// programs, and takes it again once the shell continues the program. It
// does nothing where the system has no job control.
func (a *App) Suspend() { a.suspend = true }

// drainPanics raises again a panic that happened in work started with Go.
func (a *App) drainPanics() {
	select {
	case p := <-a.panics:
		panic(p)
	default:
	}
}

// Run takes the terminal over and runs the application until Quit, and
// puts the terminal back as it found it before returning, also on a panic
// and on a signal that ends the process. It returns ErrNotATerminal where
// input or output is not a terminal.
func (a *App) Run() error {
	in, out := a.in, a.out
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}
	t, err := openTerminal(in, out, a.mouse, !a.altScreen)
	if err != nil {
		return err
	}
	defer t.close()
	if !a.themed && !t.colored() {
		a.theme = PlainTheme
	}
	return a.loop(t)
}

// driver is the terminal a loop runs on: a seam for tests.
type driver interface {
	size() (int, int)
	write(s string) error
	input() <-chan []byte
	resized() <-chan struct{}
	suspend()
	colored() bool
}

func (a *App) loop(t driver) error {
	a.ensureFocus(a.root)
	escape := time.NewTimer(time.Hour)
	escape.Stop()
	defer escape.Stop()
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	paced := tickInterval
	for !a.quit {
		a.drainPanics()
		if err := a.draw(t); err != nil {
			return err
		}
		var tick <-chan time.Time
		if d := a.pace(); d > 0 {
			if d != paced {
				ticker.Reset(d)
				paced = d
			}
			tick = ticker.C
		}
		select {
		case data, ok := <-t.input():
			if !ok {
				return ErrInputClosed
			}
			a.feed(data, true)
			if len(a.input) > 0 {
				escape.Reset(escapeGrace)
			}
		case <-escape.C:
			a.feed(nil, false)
		case <-t.resized():
			a.redraw = true
		case <-a.wake:
		case <-tick:
		}
		// Whatever was posted is handled before the next draw.
		a.runPosted()
		if a.suspend {
			a.suspend = false
			t.suspend()
			a.prev = nil
		}
	}
	return a.err
}

// draw draws a frame and writes what changed.
func (a *App) draw(t driver) error {
	w, h := t.size()
	a.width, a.height = w, h
	buf, f := a.render(w, h)
	prev := a.prev
	if a.redraw {
		prev, a.redraw = nil, false
	}
	out := buf.diff(prev, t.colored())
	if a.fade.needed && !a.fade.asked && t.colored() {
		a.fade.asked = true
		out += backgroundQuery
	}
	if f.cursorX >= 0 {
		out += fmt.Sprintf("\x1b[%d;%dH\x1b[?25h", f.cursorY+1, f.cursorX+1)
	} else {
		out += "\x1b[?25l"
	}
	a.prev, a.spare = buf, a.prev
	return t.write(out)
}
