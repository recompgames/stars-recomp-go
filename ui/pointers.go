package ui

import (
	"image"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Pointers of the original in its dialogs, by the numbers of their resources (load_cursors in src/app/startup.c).
const (
	pointerCarry  = "121" // a part that cannot be dropped here
	pointerRemove = "122" // a part that will be taken out of the design
	pointerInfo   = "264" // a press explains something
	pointerHot    = "265" // a press does something
	pointerGrab   = "CLOSEGRABCUR"
)

// pointers is a part of a dialog that says which pointer the mouse has at a place; "" is the usual arrow.
type pointers struct {
	widget.Base
	at func(p image.Point) string
}

func (*pointers) Draw(*widget.Canvas) {}

// over answers with a pointer where a condition holds.
func over(pointer string, is func(p image.Point) bool) *pointers {
	return &pointers{at: func(p image.Point) string {
		if is(p) {
			return pointer
		}
		return ""
	}}
}

// overMarks is for a page whose players' marks or drawn arrows can be used with the mouse.
func overMarks(d *widget.Dialog) *pointers {
	return over(pointerHot, func(p image.Point) bool {
		for _, w := range d.Kids {
			switch b := w.(type) {
			case *playerMark:
				if !b.Disabled && p.In(b.Rect) {
					return true
				}
			case *arrowButton:
				if !b.Disabled && p.In(b.Rect) {
					return true
				}
			}
		}
		return false
	})
}

// pointer is the pointer of the original under the mouse, "" for the arrow of the system.
func (a *App) pointer() (found string) {
	if a.mouse.Touch {
		return ""
	}
	root := a.Stack.Under(a.mouse.Pos)
	if m, ok := root.(*mainScreen); ok {
		return m.cursor(a.mouse.Pos)
	}
	widget.Walk(root, func(w widget.Widget) {
		if p, ok := w.(*pointers); ok && found == "" {
			found = p.at(a.mouse.Pos)
		}
	})
	return found
}
