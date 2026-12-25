package ui

import (
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The remote control of a television sends its arrows as arrow keys, which
// Ebitengine reports. Select and back do not get through to it (seen on an
// Android TV emulator, API level 36), so the activity passes them on.

const longPress = 30 // ticks of 1/60 s

// remoteKeys makes events of what the activity passes on.
type remoteKeys struct {
	held  bool
	ticks int
	long  bool // told already
	out   []widget.Event
}

// events must be called once in each Update.
func (r *remoteKeys) events() []widget.Event {
	if r.held && !r.long {
		if r.ticks++; r.ticks >= longPress {
			r.long = true
			r.out = append(r.out, widget.Event{Kind: widget.KeyDown, Key: widget.KeyEnter, Right: true})
		}
	}
	out := r.out
	r.out = nil
	return out
}

func (r *remoteKeys) selectKey(down bool) {
	if !down && r.held && !r.long {
		r.out = append(r.out, widget.Event{Kind: widget.KeyDown, Key: widget.KeyEnter})
	}
	if down != r.held { // a held key is reported again and again
		r.held, r.long, r.ticks = down, false, 0
	}
}

// Select is the middle key of the remote control. It, Back, TypeText and TypeKey
// may be called from any goroutine.
func (a *App) Select(down bool) { a.Do(func() { a.remote.selectKey(down) }) }

// Back is the back key, or the gesture for it.
func (a *App) Back() {
	a.Do(func() { a.remote.out = append(a.remote.out, widget.Event{Kind: widget.KeyDown, Key: widget.KeyEscape}) })
}

// TypeText writes what comes from the keyboard of the screen.
func (a *App) TypeText(s string) {
	a.Do(func() {
		for _, r := range s {
			a.remote.out = append(a.remote.out, widget.Event{Kind: widget.Char, Rune: r})
		}
	})
}

// TypeKey is backspace, or enter, which takes the keyboard away.
func (a *App) TypeKey(backspace bool) {
	a.Do(func() {
		if backspace {
			a.remote.out = append(a.remote.out, widget.Event{Kind: widget.KeyDown, Key: widget.KeyBackspace})
			return
		}
		a.keyboard(false)
	})
}

func (a *App) keyboard(show bool) {
	if a.shell.ShowKeyboard != nil {
		a.shell.ShowKeyboard(show)
	}
}

// dispatch hands an event to the windows.
func (a *App) dispatch(e widget.Event) {
	if a.layout == layoutDesktop {
		if e.Kind <= widget.PointerUp {
			a.mouse = e
		}
		a.Stack.Dispatch(e)
		return
	}
	if e.Kind == widget.KeyDown && e.Key == widget.KeyEscape {
		a.keyboard(false)
		if a.backInMain() {
			return
		}
	}
	a.Stack.Dispatch(e)
	a.mouse = widget.Event{Kind: e.Kind, Pos: a.Stack.Point(), Shift: e.Shift, Ctrl: e.Ctrl, Alt: e.Alt, Touch: true}
}
