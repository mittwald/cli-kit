package tui

import (
	"maps"
	"strconv"
	"strings"
)

// KeyCode says which key was pressed. A key that types a character is
// [KeyRune], with the character in [Key.Rune].
type KeyCode int

// The keys a terminal reports.
const (
	KeyRune KeyCode = iota
	KeyEnter
	KeyTab
	KeyBackspace
	KeyEscape
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

// Mod is the set of modifier keys held with a key.
type Mod uint8

// The modifiers a terminal reports. Shift is reported only for keys that
// type no character: a shifted letter arrives as the capital letter.
const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
)

// Key is one keypress.
type Key struct {
	Code KeyCode
	// Rune is the character typed, for KeyRune: the letter of Ctrl-S is
	// 's' with ModCtrl.
	Rune rune
	Mod  Mod
}

var keyNames = map[KeyCode]string{
	KeyEnter:     "enter",
	KeyTab:       "tab",
	KeyBackspace: "backspace",
	KeyEscape:    "esc",
	KeyUp:        "up",
	KeyDown:      "down",
	KeyLeft:      "left",
	KeyRight:     "right",
	KeyHome:      "home",
	KeyEnd:       "end",
	KeyPageUp:    "pgup",
	KeyPageDown:  "pgdown",
	KeyInsert:    "insert",
	KeyDelete:    "delete",
}

// String names the key the way bindings name it: modifiers first, in the
// order ctrl, alt, shift, joined by "+", then the key: "ctrl+s",
// "shift+tab", "alt+enter", "f5", "space", "a", "A", "?".
func (k Key) String() string {
	var b strings.Builder
	if k.Mod&ModCtrl != 0 {
		b.WriteString("ctrl+")
	}
	if k.Mod&ModAlt != 0 {
		b.WriteString("alt+")
	}
	if k.Mod&ModShift != 0 {
		b.WriteString("shift+")
	}
	switch {
	case k.Code == KeyRune && k.Rune == ' ':
		b.WriteString("space")
	case k.Code == KeyRune:
		b.WriteRune(k.Rune)
	case k.Code >= KeyF1 && k.Code <= KeyF12:
		b.WriteString("f" + strconv.Itoa(int(k.Code-KeyF1)+1))
	default:
		b.WriteString(keyNames[k.Code])
	}
	return b.String()
}

// Printable reports whether the key types its rune into a text field: a
// character without Ctrl or Alt.
func (k Key) Printable() bool {
	return k.Code == KeyRune && k.Mod&(ModCtrl|ModAlt) == 0 && textRune(k.Rune)
}

// KeySymbols are how keys are shown in the legend, the help and the
// hints, by key name and for the modifiers ctrl, alt and shift: a symbol
// where one reads at a glance, such as ⏎ for enter, and the short name
// everyone knows otherwise, such as esc. WithKeySymbols changes them for an
// application, to suit its users' fonts.
type KeySymbols map[string]string

// defaultKeySymbols are what DefaultKeySymbols returns copies of.
var defaultKeySymbols = KeySymbols{
	"up":        "↑",
	"down":      "↓",
	"left":      "←",
	"right":     "→",
	"enter":     "⏎",
	"esc":       "esc",
	"tab":       "tab",
	"space":     "space",
	"backspace": "⇦",
	"delete":    "del",
	"home":      "home",
	"end":       "end",
	"pgup":      "pgup",
	"pgdown":    "pgdn",
	"ctrl":      "ctrl",
	"alt":       "alt",
	"shift":     "⇧",
}

// DefaultKeySymbols returns a copy of the symbols an application shows
// keys with unless WithKeySymbols changes them.
func DefaultKeySymbols() KeySymbols { return maps.Clone(defaultKeySymbols) }

// modifierOrder is the modifiers in the order Label shows them, as macOS
// menus do.
var modifierOrder = []string{"ctrl", "alt", "shift"}

// KeyLabel is the short form of a key name in DefaultKeySymbols, as
// KeySymbols.Label gives it.
func KeyLabel(name string) string { return defaultKeySymbols.Label(name) }

// Label is the short form of a key name for the legend: "↑" for "up", "⏎"
// for "enter", "ctrl-s" for "ctrl+s", "⇧-tab" for "shift+tab". Modifiers
// and the key are joined by "-"; a key without a symbol, such as "f1",
// comes back as it is.
func (s KeySymbols) Label(name string) string {
	if name == "+" || !strings.Contains(name, "+") {
		if label, ok := s[name]; ok {
			return label
		}
		return name
	}
	parts := strings.Split(name, "+")
	key := parts[len(parts)-1]
	if key == "" { // "ctrl++"
		key = "+"
		parts = parts[:len(parts)-1]
	}
	held := map[string]bool{}
	for _, m := range parts[:len(parts)-1] {
		held[m] = true
	}
	var b strings.Builder
	for _, m := range modifierOrder {
		if held[m] {
			if sym, ok := s[m]; ok {
				b.WriteString(sym)
			} else {
				b.WriteString(m)
			}
			b.WriteByte('-')
		}
	}
	if label, ok := s[key]; ok {
		key = label
	}
	b.WriteString(key)
	return b.String()
}

// Paste is text pasted into the terminal in one piece, with bracketed paste
// on. Line breaks are "\n"; every other control character but the tab is
// left out.
type Paste struct {
	Text string
	// cut says the paste was too long: Text holds its start, and the rest
	// up to its end is dropped as it arrives.
	cut bool
}

// MouseButton is the button of a mouse event.
type MouseButton int

// The buttons a terminal reports. A wheel turned is a press of WheelUp or
// WheelDown.
const (
	MouseNone MouseButton = iota
	MouseLeft
	MouseMiddle
	MouseRight
	MouseWheelUp
	MouseWheelDown
)

// MouseAction is what happened with the button.
type MouseAction int

// Mouse actions.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMotion
)

// Mouse is a mouse event, in cells from the top left corner of the screen,
// 0-based.
type Mouse struct {
	X, Y   int
	Button MouseButton
	Action MouseAction
	Mod    Mod
}

// Resize says the terminal changed size.
type Resize struct {
	Width, Height int
}
