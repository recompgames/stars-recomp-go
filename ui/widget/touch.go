package widget

import (
	"image"
	"slices"
)

// touch turns what a finger does into what a mouse does: a tap is a click, a
// long press the other button. A finger that moves at once scrolls; one that
// rests first drags as the mouse does.
type touch struct {
	state    touchState
	down     Event
	at       image.Point
	ticks    int
	pressed  Widget // the top window when the finger came down
	consumed bool
}

type touchState uint8

const (
	touchNone touchState = iota
	touchWaiting
	touchResting   // long enough for the other button or for dragging
	touchDragging  // the widget has the pointer
	touchScrolling // the content moves
)

const (
	restTicks = 24 // of 1/60 s
	touchSlip = 6  // logical pixels
)

func (s *Stack) finger(e Event) bool {
	t := &s.Compact.touch
	switch e.Kind {
	case PointerDown:
		*t = touch{state: touchWaiting, down: e, at: e.Pos, pressed: s.Top()}
	case PointerMove:
		by := e.Pos.Sub(t.at)
		far := func() bool {
			d := e.Pos.Sub(t.down.Pos)
			return max(d.X, -d.X, d.Y, -d.Y) > touchSlip
		}
		switch t.state {
		case touchNone:
			return false
		case touchWaiting:
			if far() {
				t.state = touchScrolling
				s.pan(t.down.Pos, by)
			} else {
				return true
			}
		case touchResting:
			if far() {
				t.state = touchDragging
				s.point(t.down)
				s.point(e)
			}
		case touchDragging:
			s.point(e)
		case touchScrolling:
			s.pan(t.down.Pos, by)
		}
		t.at = e.Pos
	case PointerUp:
		state := t.state
		t.state = touchNone
		up := e
		switch state {
		case touchWaiting:
			s.tap(t.down, up)
		case touchResting:
			down := t.down
			down.Right, up.Right = true, true
			s.tap(down, up)
		case touchDragging:
			s.point(up)
		}
	}
	return true
}

// tap presses and releases. When the press has opened or closed a window, the release is not for that.
func (s *Stack) tap(down, up Event) {
	top, t := s.Top(), &s.Compact.touch
	t.down = down
	s.point(down)
	if s.Top() == top {
		up.Pos = t.down.Pos // which point has moved to the middle of what is meant
		s.point(up)
		return
	}
	s.capture = nil
}

func (s *Stack) tickTouch() {
	t := &s.Compact.touch
	if t.state != touchWaiting {
		return
	}
	if t.ticks++; t.ticks < restTicks {
		return
	}
	t.state = touchResting
	if sp := s.spotAt(t.down.Pos); sp != nil {
		if b, ok := sp.w.(interface{ repeats() bool }); ok && b.repeats() {
			t.state = touchDragging
			s.point(t.down)
		}
	}
}

func (b *Button) repeats() bool { return b.Repeat }

func (b *ScrollBar) repeats() bool { return true }

// spotAt finds what a finger means.
func (s *Stack) spotAt(at image.Point) *spot {
	all := s.spots()
	for n := range all {
		if sp := &all[len(all)-1-n]; at.In(sp.at) {
			return sp
		}
	}
	return nil
}

// spots lists all that can be pressed now: on the windows that stay above the others and in the top window.
func (s *Stack) spots() []spot {
	var out []spot
	if p := s.page(s.Top(), false); p != nil {
		out = p.spots(s.Compact)
	} else {
		for _, w := range s.Focusables() {
			out = append(out, spot{w: w, at: w.Common().Rect})
		}
		if len(out) == 0 && s.Top() != nil {
			Walk(s.Top(), func(w Widget) {
				if _, ok := w.(Snapper); ok {
					out = append(out, spot{w: w, at: w.Common().Rect})
				}
			})
		}
	}
	for _, f := range s.floats() {
		if f.Common().Hidden || f.Common().Rect.Empty() {
			continue
		}
		out = append(out, s.page(f, true).spots(s.Compact)...)
	}
	return out
}

// Targets calls f for everything that can be pressed now, with its room on the screen.
func (s *Stack) Targets(f func(w Widget, room image.Rectangle)) {
	for _, sp := range s.spots() {
		f(sp.w, sp.at)
	}
}

// floats are the windows above the one at the top: none while that is a menu or a pop-up.
func (s *Stack) floats() []Widget {
	if s.isPopup(s.Top()) {
		return nil
	}
	return s.Floats
}

// pageAt is the page under a point; covered is false for the main window without a page.
func (s *Stack) pageAt(at image.Point) *page {
	for _, f := range slices.Backward(s.floats()) {
		if f.Common().Hidden || f.Common().Rect.Empty() {
			continue
		}
		if p := s.page(f, true); at.In(p.port.Union(p.head)) {
			return p
		}
	}
	return s.page(s.Top(), false)
}

// pan moves the innermost thing under the finger that can move.
func (s *Stack) pan(from, by image.Point) {
	p := s.pageAt(from)
	if p == nil {
		for _, w := range path(s.Top(), from) {
			if m, ok := w.(Panner); ok && m.Pan(by) {
				return
			}
		}
		return
	}
	if b := p.cellAt(from); b != nil {
		used := false
		at := []Widget{b.w}
		if b.zoom > 0 { // a list on something painted
			at = b.path(p.toWindow(b, from))
		}
		p.inside(s.Compact, b, func() {
			for _, w := range at {
				m, ok := w.(Panner)
				if used = ok && m.Pan(by); used {
					return
				}
			}
		})
		if used {
			return
		}
	}
	p.scroll(by.Mul(-1))
}

// Pan scrolls the rows. On something enlarged they move a bit faster than the finger.
func (l *List) Pan(by image.Point) bool {
	l.layout()
	if l.bar.Max == 0 || max(by.X, -by.X) >= max(by.Y, -by.Y) {
		return false
	}
	l.panned -= by.Y
	rows := l.panned / l.rowHeight()
	l.panned -= rows * l.rowHeight()
	old := l.bar.Value
	l.bar.Set(old + rows)
	return rows == 0 || l.bar.Value != old
}

// point hands a mouse event to the widget it is for.
func (s *Stack) point(e Event) bool {
	c := s.Compact
	l := s.top()
	if w := s.capture; w != nil && e.Kind != PointerDown {
		b := c.cell
		if e.Kind == PointerUp {
			s.capture = nil
		}
		if b == nil {
			c.last = e.Pos
			return w.Handle(s, e)
		}
		used := false
		s.onCell(b, func(p *page, b *cell) {
			if b.zoom > 0 {
				e.Pos = p.toWindow(b, e.Pos)
			}
			c.last = e.Pos
			p.inside(c, b, func() { used = w.Handle(s, e) })
		})
		return used
	}
	p := s.pageAt(e.Pos)
	c.last = e.Pos
	c.cell = nil
	if p == nil {
		return s.dispatchPointer(l, e)
	}
	if e.Kind == PointerDown {
		s.capture = nil
	}
	if e.Pos.In(p.head) {
		if e.Kind == PointerDown && p.back != nil {
			p.back()
		}
		return true
	}
	if !e.Pos.In(p.port) {
		if l.popup && e.Kind == PointerDown {
			s.Close(l.root)
		}
		return true
	}
	b := p.cellAt(e.Pos)
	if b == nil || b.w.Common().Disabled {
		return true
	}
	there := func() bool { return s.top() == l }
	if b.zoom == 0 {
		p.inside(c, b, func() {
			if e.Kind == PointerDown && b.w.Focusable() {
				s.SetFocus(b.w)
			}
			if f, ok := b.w.(*TextField); ok && e.Kind == PointerDown {
				s.edit(f)
			}
			c.cell = b
			s.hand([]Widget{b.w}, e, there)
		})
		return true
	}
	screen := e.Pos
	e.Pos = p.toWindow(b, e.Pos)
	at := b.path(e.Pos)
	if e.Kind == PointerDown && !e.Right && !focusableIn(at) {
		if sp := s.spotAt(screen); sp != nil && sp.w != b.w && sp.cell != nil && sp.cell.w == b.w {
			r := sp.w.Common().Rect
			e.Pos = r.Min.Add(r.Max).Div(2)
			at = b.path(e.Pos)
			c.touch.down.Pos = p.toScreen(b, image.Rectangle{Min: e.Pos, Max: e.Pos.Add(image.Pt(1, 1))}).Min
		}
	}
	c.last = e.Pos
	for _, w := range at {
		if w.Common().Disabled {
			return true
		}
	}
	if e.Kind == PointerDown {
		for n := range at {
			if w := at[len(at)-1-n]; w.Focusable() {
				s.SetFocus(w)
				if f, ok := w.(*TextField); ok {
					s.edit(f)
				}
				break
			}
		}
	}
	c.cell = b
	p.inside(c, b, func() { s.hand(at, e, there) })
	return true
}

func (s *Stack) edit(f *TextField) {
	if s.Compact.OnEdit != nil && !f.ReadOnly && !f.Disabled {
		s.Compact.OnEdit(f)
	}
}

func focusableIn(at []Widget) bool {
	for _, w := range at {
		if w.Focusable() && !w.Common().Disabled {
			return true
		}
	}
	return false
}

// path is that of the board or of what lies on it.
func (b *cell) path(at image.Point) []Widget {
	for n := range b.over {
		if in := path(b.over[len(b.over)-1-n], at); in != nil {
			return in
		}
	}
	return path(b.w, at)
}

// onCell calls f with the present cell of the same widget, as pages are laid out anew all the time.
func (s *Stack) onCell(old *cell, f func(p *page, b *cell)) {
	pages := []*page{s.page(s.Top(), false)}
	for _, w := range s.Floats {
		pages = append(pages, s.page(w, true))
	}
	for _, p := range pages {
		if p == nil {
			continue
		}
		for _, b := range p.cells {
			if b.w == old.w {
				f(p, b)
				return
			}
		}
	}
}

// Point is the last place of the pointer, in the units of the window it was in.
func (s *Stack) Point() image.Point { return s.Compact.last }
