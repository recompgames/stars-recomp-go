// Package widget has the windows, buttons, lists and dialogs of the interface.
//
// Everything is laid out in logical pixels of 96 per inch; the Canvas scales
// them to the screen. A Stack holds the main window and what lies above it
// (dialogs, menus), and hands every Event to the widget it is meant for. No
// widget asks a device for its state, so tests and other kinds of input only
// have to make events.
package widget

import (
	"image"
	"strconv"
	"strings"
	"unicode"
)

// Input is a source of events: mouse and keyboard, touch, a remote control.
type Input interface {
	// Events returns what happened since the last call, in order.
	Events() []Event
}

type Kind uint8

const (
	PointerDown Kind = iota
	PointerMove      // also without a button held
	PointerUp
	Wheel
	KeyDown // also for each repeat of a key that is held
	Char    // a character was typed
	Pinch   // two fingers: Notches 1 enlarges, -1 makes smaller
)

// Key is a key with a meaning for widgets. Letters and digits are KeyRune with
// the lower case character in Event.Rune.
type Key uint8

const (
	KeyNone Key = iota
	KeyRune
	KeyUp // the four arrows and the D-pad of a remote control
	KeyDownArrow
	KeyLeft
	KeyRight
	KeyEnter  // also "select" of a remote control
	KeyEscape // also "back"
	KeySpace
	KeyTab
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyBackspace
	KeyDelete
	KeyPlus
	KeyMinus
	KeyF1 // to KeyF1 + 11
)

type Event struct {
	Kind             Kind
	Pos              image.Point // pointer events and Wheel
	Right            bool        // the other mouse button, or a long press
	Clicks           int         // PointerDown: 2 for a double click
	Notches          int         // Wheel: up is positive
	Key              Key         // KeyDown
	Rune             rune        // Char, and KeyDown with KeyRune
	Shift, Ctrl, Alt bool
	Touch            bool // a finger, so there is no mouse pointer
	Held             bool // KeyDown: the key is held, this is a repeat
}

// Shortcut writes a KeyDown as menus do: "Ctrl+N", "F4".
func (e Event) Shortcut() string {
	var name string
	switch {
	case e.Key == KeyRune:
		name = string(unicode.ToUpper(e.Rune))
	case e.Key >= KeyF1 && e.Key < KeyF1+12:
		name = "F" + strconv.Itoa(int(e.Key-KeyF1)+1)
	case e.Key == KeyDelete:
		name = "Del"
	default:
		return ""
	}
	var b strings.Builder
	if e.Ctrl {
		b.WriteString("Ctrl+")
	}
	if e.Alt {
		b.WriteString("Alt+")
	}
	if e.Shift {
		b.WriteString("Shift+")
	}
	return b.String() + name
}

// mnemonic splits a text such as "&File" in the text to show and the place of
// the underlined character in it (-1 for none). "&&" is a single "&".
func mnemonic(s string) (string, int) {
	if !strings.Contains(s, "&") {
		return s, -1
	}
	var out []rune
	at, marked := -1, false
	for _, r := range s {
		if r == '&' && !marked {
			marked = true
			continue
		}
		if marked && r != '&' && at < 0 {
			at = len(out)
		}
		marked = false
		out = append(out, r)
	}
	return string(out), at
}

// isMnemonic says whether e is Alt and the underlined letter of a text.
func (e Event) isMnemonic(s string) bool {
	if e.Kind != KeyDown || !e.Alt || e.Key != KeyRune {
		return false
	}
	text, at := mnemonic(s)
	return at >= 0 && unicode.ToLower([]rune(text)[at]) == e.Rune
}
