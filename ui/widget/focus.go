package widget

import (
	"image"
	"slices"
	"strconv"
	"strings"
)

// The remote control of a television has four arrows, select and back. The
// arrows go from one thing to the nearest one in their direction; in something
// painted, select starts a cross that the arrows move until back is pressed.

// Snapper is a painted widget that knows where the cross should go next. In it
// the cross is always there.
type Snapper interface {
	// Snap answers with the next place in a direction, on the screen.
	Snap(from, direction image.Point, held bool) image.Point
	// Start is where the cross is at first.
	Start() image.Point
}

const (
	crossStep  = 6 // logical pixels
	crossLarge = 24
	heldStep   = 10 // of a number, as Shift does with a mouse
)

func directionOf(k Key) image.Point {
	switch k {
	case KeyUp:
		return image.Pt(0, -1)
	case KeyDownArrow:
		return image.Pt(0, 1)
	case KeyLeft:
		return image.Pt(-1, 0)
	case KeyRight:
		return image.Pt(1, 0)
	}
	return image.Point{}
}

// onMap puts the cross at its first place, when it was not on this map.
func (c *Compact) onMap(at *spot, m Snapper) {
	if c.crossOn != at.w || !c.cross.In(at.at) {
		c.crossOn, c.cross = at.w, m.Start()
	}
}

// MoveCross puts the cross somewhere else on the map.
func (c *Compact) MoveCross(p image.Point) { c.cross = p }

// remote handles a key of the remote control; false leaves it to the usual way of keys.
func (s *Stack) remote(e Event) bool {
	c := s.Compact
	at := s.current()
	dir := directionOf(e.Key)
	if at != nil {
		if snap, ok := at.w.(Snapper); ok && at.page == nil {
			c.onMap(at, snap)
			switch {
			case dir != image.Point{}:
				c.cross = snap.Snap(c.cross, dir, e.Held)
				return true
			case e.Key == KeyEnter:
				s.click(c.cross, e.Right)
				return true
			}
			return false
		}
	}
	if c.aiming && (at == nil || at.w != c.aimed) {
		c.aiming = false
	}
	if c.aiming {
		switch {
		case dir != image.Point{}:
			step := crossStep
			if e.Held {
				step = crossLarge
			}
			r := at.at
			to := c.cross.Add(dir.Mul(step))
			c.cross = image.Pt(max(r.Min.X, min(to.X, r.Max.X-1)), max(r.Min.Y, min(to.Y, r.Max.Y-1)))
			before := at.page.at
			at.page.show(image.Rectangle{Min: c.cross, Max: c.cross.Add(image.Pt(1, 1))})
			c.cross = c.cross.Sub(at.page.at.Sub(before))
		case e.Key == KeyEnter:
			s.click(c.cross, e.Right)
		case e.Key == KeyEscape:
			c.aiming = false
		default:
			return false
		}
		return true
	}
	if e.Key == KeyEnter && at != nil {
		if at.w != s.Focused() {
			if at.cell.w == at.w && at.cell.zoom > 0 { // painted
				r := at.at.Intersect(at.page.port)
				c.aiming, c.crossOn, c.cross = true, at.w, r.Min.Add(r.Max).Div(2)
				return true
			}
			s.click(at.at.Min.Add(at.at.Max).Div(2), e.Right) // in a window above the others
			return true
		}
		if f, ok := at.w.(*TextField); ok && !e.Right && c.OnEdit != nil && !f.ReadOnly && (f.Accept == nil || !f.isNumber()) {
			c.OnEdit(f)
			return true
		}
		return false
	}
	if dir == (image.Point{}) {
		return false
	}
	if at != nil && at.w == s.Focused() {
		used := false
		var marked image.Rectangle
		s.inFocus(func() {
			used = s.keyTo(at.w, e)
			if m, ok := at.w.(*Menu); ok {
				marked = m.marked()
			}
		})
		if used {
			if !marked.Empty() {
				at.page.show(marked)
			}
			return true
		}
	}
	s.moveFocus(at, dir)
	return true
}

func (s *Stack) click(at image.Point, right bool) {
	clicks := 1
	c := s.Compact
	if c.crossed > 0 && !right {
		clicks = 2
	}
	c.crossed = 2 * restTicks
	if clicks == 2 {
		c.crossed = 0
	}
	e := Event{Kind: PointerDown, Pos: at, Right: right, Clicks: clicks, Touch: true}
	up := e
	up.Kind = PointerUp
	s.tap(e, up)
}

// keyTo gives an arrow to a widget. Text keeps the arrows to the sides for the caret, a number changes with them.
func (s *Stack) keyTo(w Widget, e Event) bool {
	if f, ok := w.(*TextField); ok && f.isNumber() {
		by := directionOf(e.Key).X
		if by == 0 {
			return false
		}
		if e.Held {
			by *= heldStep
		}
		return f.step(by)
	}
	switch w.(type) {
	case *Radio, *CheckBox:
		return false
	}
	return w.Handle(s, e)
}

// isNumber tells whether a field has a number: it accepts digits but no letters.
func (f *TextField) isNumber() bool {
	return f.Accept != nil && f.Accept('5') && !f.Accept('a') && !f.Multiline && !f.ReadOnly
}

// step changes the number in a field.
func (f *TextField) step(by int) bool {
	text := strings.TrimFunc(f.Text(), func(r rune) bool { return r != '-' && (r < '0' || r > '9') })
	n, _ := strconv.Atoi(text)
	n += by
	if n < 0 && !f.Accept('-') {
		n = 0
	}
	next := strconv.Itoa(n)
	if f.Limit > 0 && len(next) > f.Limit {
		return true
	}
	if next != f.Text() {
		f.replace(0, len(f.text), []rune(next))
	}
	return true
}

// current is what the remote control is at. When that is gone, it is the first thing of the window.
func (s *Stack) current() *spot {
	all := s.spots()
	focus := s.Focused()
	for n := range all {
		if w := all[n].w; w == s.Compact.aimed || s.Compact.aimed == nil && w == focus && focus != nil {
			return &all[n]
		}
	}
	s.Compact.aimed = nil
	for n := range all {
		if all[n].w == focus && focus != nil {
			return &all[n]
		}
	}
	if len(all) == 0 {
		return nil
	}
	s.aimAt(&all[0])
	return &all[0]
}

// aimAt moves the focus, and the page so that it can be seen.
func (s *Stack) aimAt(sp *spot) {
	c := s.Compact
	s.SetFocus(sp.w)
	c.aimed = nil
	if s.Focused() != sp.w {
		c.aimed = sp.w
		s.SetFocus(nil)
	}
	if sp.page != nil {
		r := sp.at
		if limit := sp.page.port.Dy() - 2*pageGap; r.Dy() > limit { // its beginning
			r.Max.Y = r.Min.Y + limit
		}
		if limit := sp.page.port.Dx() - 2*pageGap; r.Dx() > limit {
			r.Max.X = r.Min.X + limit
		}
		sp.page.show(r)
	}
}

// moveFocus goes to the nearest thing in a direction. Without one it takes the
// next or the previous thing in the order of the page, so that all can be reached.
func (s *Stack) moveFocus(at *spot, dir image.Point) {
	all := s.spots()
	if at == nil { // then there is nothing
		return
	}
	best, least, index := -1, 0, 0
	from := at.at
	if from.Dy() > 0 && slices.ContainsFunc(all, func(sp spot) bool { return sp.w != at.w && sp.at.In(from) }) {
		from.Max = from.Min.Add(image.Pt(from.Dx(), 1)) // what lies on something painted is below its upper edge
	}
	for n, sp := range all {
		if sp.w == at.w {
			index = n
			continue
		}
		if at.at.In(sp.at) { // this lies on it
			continue
		}
		along, across := away(from, sp.at, dir)
		if along <= 0 || dir.X != 0 && across > 0 { // to the sides only in the same row
			continue
		}
		if far := along + 3*across; best < 0 || far < least {
			best, least = n, far
		}
	}
	if best < 0 {
		best = (index + dir.X + dir.Y + len(all)) % len(all)
	}
	s.aimAt(&all[best])
}

// away tells how far b is from a in a direction, and how far beside it.
func away(a, b image.Rectangle, dir image.Point) (along, across int) {
	between := func(a0, a1, b0, b1 int) int { return max(0, b0-a1, a0-b1) }
	ca, cb := a.Min.Add(a.Max), b.Min.Add(b.Max) // twice the middle
	if dir.X != 0 {
		return (cb.X - ca.X) * dir.X / 2, between(a.Min.Y, a.Max.Y-1, b.Min.Y, b.Max.Y-1)
	}
	return (cb.Y - ca.Y) * dir.Y / 2, between(a.Min.X, a.Max.X-1, b.Min.X, b.Max.X-1)
}

// inFocus runs f while the focused widget has its place on the page.
func (s *Stack) inFocus(f func()) {
	p, w := s.page(s.Top(), false), s.Focused()
	if p != nil && w != nil {
		for _, b := range p.cells {
			if b.w == w {
				p.inside(s.Compact, b, f)
				return
			}
		}
	}
	f()
}

// drawRemote marks what the remote control is at.
func (s *Stack) drawRemote(c *Canvas) {
	k := s.Compact
	at := s.current()
	if at == nil {
		return
	}
	cross := k.aiming
	if snap, ok := at.w.(Snapper); ok && at.page == nil {
		cross = true
		k.onMap(at, snap)
	} else {
		in := c
		if at.page != nil {
			in = c.Clip(at.page.port)
		}
		for n := range 3 {
			col := Selection
			if n == 1 {
				col = White
			}
			in.Frame(at.at.Inset(-1+n), col, col)
		}
	}
	if cross {
		for _, l := range [...]struct {
			long  int
			thick float64
		}{{9, 3}, {8, 1}} {
			col := Black
			if l.thick == 1 {
				col = White
			}
			c.Line(k.cross.Sub(image.Pt(l.long, 0)), k.cross.Add(image.Pt(l.long, 0)), l.thick, col)
			c.Line(k.cross.Sub(image.Pt(0, l.long)), k.cross.Add(image.Pt(0, l.long)), l.thick, col)
		}
	}
}

// Aiming tells whether the arrows move the cross in something painted.
func (c *Compact) Aiming() bool { return c.aiming }

// BackToFloat is the back key while only a window that stays above the others could be left: the
// remote control goes to it, and from there it is closed, as with a finger. It answers false without one.
func (s *Stack) BackToFloat() bool {
	for _, f := range s.Floats {
		d := dialogOf(f)
		if d == nil || d.Hidden {
			continue
		}
		all := s.page(f, true).spots(s.Compact)
		if s.Compact.Remote && len(all) > 0 && !slices.ContainsFunc(all, func(sp spot) bool { return sp.w == s.Aimed() }) {
			s.aimAt(&all[0])
			return true
		}
		s.leave(d)
		return true
	}
	return false
}

// Aim puts the remote control at a widget.
func (s *Stack) Aim(w Widget) {
	for _, sp := range s.spots() {
		if sp.w == w {
			s.aimAt(&sp)
			return
		}
	}
}

// Aimed is what the remote control is at.
func (s *Stack) Aimed() Widget {
	if at := s.current(); at != nil {
		return at.w
	}
	return nil
}
