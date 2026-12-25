package widget

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// painting is a widget that paints by itself, with controls on it.
type painting struct {
	Base
	Kids  []Widget
	heard []Event
	idle  bool // a click does nothing
	pans  bool
}

func (p *painting) Children() []Widget { return p.Kids }
func (p *painting) Draw(c *Canvas)     { c.Fill(p.Rect, Black) }
func (p *painting) Clickable() bool    { return !p.idle }
func (p *painting) Pan(by image.Point) bool {
	return p.pans && by.X != 0
}
func (p *painting) Handle(_ *Stack, e Event) bool {
	p.heard = append(p.heard, e)
	return e.Kind == PointerDown || e.Kind == Pinch
}

const finger = 40 // logical pixels

// phoneStack is a phone of 300 by 600 logical pixels with a dialog; television makes it a television.
func phoneStack(kids ...Widget) (*Stack, *Dialog) {
	s := &Stack{Size: image.Pt(300, 600), Compact: &Compact{Target: finger}}
	d := NewDialog("Title", image.Pt(400, 300))
	for _, w := range kids {
		w.Common().Rect = w.Common().Rect.Add(d.Body().Min)
		d.Add(w)
	}
	d.Show(s)
	return s, d
}

func television(kids ...Widget) (*Stack, *Dialog) {
	s, d := phoneStack(kids...)
	s.Compact.Remote = true
	return s, d
}

func drawn(s *Stack) (out []string) {
	s.Draw(&Canvas{Image: ebiten.NewImage(s.Size.X, s.Size.Y), Scale: 1, OnText: func(_ image.Point, text string) { out = append(out, text) }})
	return out
}

func room(t *testing.T, s *Stack, w Widget) image.Rectangle {
	t.Helper()
	var out image.Rectangle
	s.Targets(func(x Widget, r image.Rectangle) {
		if x == w {
			out = r
		}
	})
	if out.Empty() {
		t.Fatalf("a %T cannot be pressed", w)
	}
	return out
}

func center(r image.Rectangle) image.Point { return r.Min.Add(r.Max).Div(2) }

func at(p image.Point, f func(x, y int) Event) Event { return f(p.X, p.Y) }

func rest(s *Stack) {
	for range restTicks {
		s.Tick()
	}
}

func rect(x, y, width, height int) image.Rectangle { return image.Rect(x, y, x+width, y+height) }

func TestPageOfControls(t *testing.T) {
	clicks := 0
	ok := NewButton(rect(10, 10, 60, 20), "OK", func() { clicks++ })
	beside := NewButton(rect(80, 10, 60, 20), "Beside", nil)
	off := NewButton(rect(150, 10, 60, 20), "Off", func() { t.Error("a grey button works") })
	off.Disabled = true
	label := &Label{Text: strings.Repeat("many words ", 20)}
	label.Rect = rect(10, 40, 380, 40)
	short := &Label{Text: "short"}
	short.Rect = rect(10, 90, 80, 13)
	picture := &Picture{}
	picture.Rect = rect(100, 90, 20, 20)
	image2 := &Picture{Image: ebiten.NewImage(17, 9)}
	image2.Rect = rect(130, 90, 20, 20)
	bar := &ScrollBar{Max: 10}
	bar.Rect = rect(10, 120, 10, 60)
	flat := &ScrollBar{Max: 10, Horizontal: true}
	flat.Rect = rect(30, 120, 100, 10)
	group := &GroupBox{Text: "&Group"}
	group.Rect = rect(10, 190, 300, 60)
	note := NewTextField(rect(10, 200, 90, 20), "", 0)
	note.Multiline = true
	one := NewTextField(rect(110, 200, 90, 20), "", 0)
	drop := NewDropDown(rect(210, 200, 60, 20), "a", "rather long entry")
	group.Kids = []Widget{note, one, drop}
	s, d := phoneStack(ok, beside, off, label, short, picture, image2, bar, flat, group)
	back := 0
	d.OnEscape = func() { back++ }

	texts := drawn(s)
	for _, want := range []string{"Title", "Group", "OK"} {
		if !slices.Contains(texts, want) {
			t.Errorf("%q is not in %q", want, texts)
		}
	}
	if n := len(slices.DeleteFunc(texts, func(s string) bool { return !strings.HasPrefix(s, "many words") })); n < 2 {
		t.Error("the long text is not wrapped but has", n, "lines")
	}
	s.Targets(func(w Widget, r image.Rectangle) {
		if r.Dx() < finger || r.Dy() < finger || r.Min.X < 0 || r.Max.X > 300 {
			t.Errorf("%T has %v", w, r)
		}
		if w == Widget(off) {
			t.Error("a grey button is offered")
		}
	})
	if a, b := room(t, s, ok), room(t, s, beside); a.Min.Y != b.Min.Y || a.Max.X > b.Min.X {
		t.Errorf("%v and %v are not side by side", a, b)
	}

	old := ok.Rect
	in := center(room(t, s, ok))
	send(s, at(in, down), at(in, up))
	if clicks != 1 || ok.Rect != old {
		t.Errorf("%d clicks, the button is at %v instead of %v", clicks, ok.Rect, old)
	}
	in = center(room(t, s, beside)).Add(image.Pt(room(t, s, beside).Dx()+4, 0)) // the grey one
	send(s, at(in, down), at(in, up))

	// a finger scrolls the page
	s.Size.Y = 200
	most := s.page(d, false)
	most.scroll(image.Pt(0, 1<<20))
	if most.at.Y == 0 {
		t.Fatal("the page is not higher than the screen")
	}
	most.at = image.Point{}
	send(s, down(4, 150), move(4, 147), move(4, 100), move(4, 90), up(4, 90))
	if got := s.page(d, false).at.Y; got != 60 {
		t.Error("scrolled by", got)
	}
	drawn(s) // with the mark beside it, and without what is out of sight
	send(s, move(4, 50))
	if got := s.page(d, false).at.Y; got != 60 {
		t.Error("a move without a finger scrolls to", got)
	}

	// back
	send(s, down(10, 10), up(10, 10))
	if back != 1 {
		t.Error("the arrow in the title does not lead back")
	}
	cancel := 0
	d.OnEscape, d.Default = nil, NewButton(image.Rectangle{}, "Default", func() { cancel++ })
	send(s, down(10, 10), up(10, 10))
	d.Cancel = NewButton(image.Rectangle{}, "Cancel", func() { cancel += 10 })
	send(s, down(10, 10), up(10, 10))
	if cancel != 11 {
		t.Error("the buttons for back:", cancel)
	}
	if s.pageAt(image.Pt(5, 5)).cellAt(image.Pt(5, 5)) != nil {
		t.Error("the title is a cell")
	}
}

func TestFingers(t *testing.T) {
	p := &painting{pans: true}
	p.Rect = rect(0, 0, 200, 200)
	low := &painting{}
	low.Rect = rect(0, 210, 200, 80)
	s, d := phoneStack(p, low)
	in := center(room(t, s, p))

	// a long press is the other button
	send(s, at(in, down))
	rest(s)
	send(s, at(in, move), at(in, up))
	if len(p.heard) != 2 || !p.heard[0].Right || !p.heard[1].Right || p.heard[0].Pos != center(p.Rect) {
		t.Errorf("a long press gives %+v", p.heard)
	}

	// a finger that rests first drags
	p.heard = nil
	send(s, at(in, down))
	rest(s)
	far := in.Add(image.Pt(30, 0))
	send(s, at(far, move), at(far, move), at(far, up))
	if len(p.heard) != 4 || p.heard[0].Kind != PointerDown || p.heard[0].Right || p.heard[3].Kind != PointerUp || p.heard[3].Pos == p.heard[0].Pos {
		t.Errorf("dragging gives %+v", p.heard)
	}

	// one that moves at once moves the content, here of the widget
	p.heard = nil
	send(s, at(in, down), at(far, move), at(far, up))
	if len(p.heard) != 0 || s.page(d, false).at != (image.Point{}) {
		t.Errorf("a quick move gives %+v", p.heard)
	}

	// two fingers show the whole
	s.Dispatch(Event{Kind: Pinch, Pos: in, Notches: -1})
	if !s.page(d, false).fit {
		t.Error("no overview")
	}
	s.Dispatch(Event{Kind: Pinch, Pos: in, Notches: 1})
	if s.page(d, false).fit {
		t.Error("still an overview")
	}

	// the main window has no page
	m := &wholeWindow{}
	m.Rect = image.Rect(0, 0, 300, 600)
	m.pans = true
	s.Push(m)
	send(s, down(50, 50), move(90, 50), up(90, 50))
	if !s.Dispatch(Event{Kind: Pinch, Pos: in, Notches: 1}) || len(m.heard) != 1 {
		t.Errorf("the window heard %+v", m.heard)
	}
	m.pans = false
	send(s, down(50, 50), move(90, 50), up(90, 50))
	if s.Dispatch(Event{Kind: Pinch, Pos: image.Pt(-5, -5), Notches: 1}) {
		t.Error("a pinch beside the window is used")
	}
	send(s, down(50, 50))
	rest(s)
	send(s, move(90, 50), up(90, 50))
	if n := len(m.heard); n != 4 {
		t.Errorf("dragging in the window: %+v", m.heard)
	}
}

type wholeWindow struct{ painting }

func (*wholeWindow) Whole() bool { return true }

func TestBoard(t *testing.T) {
	a, b := 0, 0
	first := NewButton(rect(10, 10, 12, 12), "", func() { a++ })
	second := NewButton(rect(30, 10, 12, 12), "", func() { b++ })
	field := NewTextField(rect(10, 60, 60, 16), "", 0)
	off := NewButton(rect(80, 60, 20, 16), "", func() { t.Error("a grey button works") })
	off.Disabled = true
	p := &painting{idle: true}
	p.Rect = rect(0, 0, 150, 100)
	p.Kids = []Widget{first}
	s, d := phoneStack(p, second, field, off)
	first.Rect = rect(10, 10, 12, 12).Add(p.Rect.Min)
	var edited *TextField
	s.Compact.OnEdit = func(f *TextField) { edited = f }
	drawn(s)
	ra, rb := room(t, s, first), room(t, s, second)
	if ra.Overlaps(rb) || ra.Dx() < finger || rb.Dy() < finger {
		t.Errorf("the rooms are %v and %v", ra, rb)
	}
	// beside the small button, but in its room
	tap := func(p image.Point) { send(s, at(p, down), at(p, up)) }
	tap(rb.Max.Sub(image.Pt(3, 3)))
	tap(center(ra))
	if a != 1 || b != 1 {
		t.Error("clicks:", a, b)
	}
	tap(center(room(t, s, field)))
	if edited != field || s.Focused() != Widget(field) {
		t.Error("the field is not edited")
	}
	page := s.page(d, false)
	tap(center(page.toScreen(page.cells[0], off.Rect)))
	if !slices.ContainsFunc(page.cells, func(c *cell) bool { return c.w == Widget(p) && c.zoom > 1 }) {
		t.Error("the board is not enlarged")
	}
	// the finger goes away from the button while it is pressed
	send(s, at(center(ra), down))
	rest(s)
	send(s, move(290, 590), up(290, 590))
	if a != 1 {
		t.Error("a release elsewhere clicks")
	}
	// a stretched field
	plain := NewTextField(rect(0, 0, 60, 16), "", 0)
	s, _ = phoneStack(plain)
	edited = nil
	s.Compact.OnEdit = func(f *TextField) { edited = f }
	tapped := center(room(t, s, plain))
	send(s, at(tapped, down), at(tapped, up))
	if edited != plain {
		t.Error("the plain field is not edited")
	}
}

func TestTapsThatChangeWindows(t *testing.T) {
	var s *Stack
	over := NewDialog("Over", image.Pt(100, 50))
	open := NewButton(rect(10, 10, 60, 20), "Open", nil)
	s, _ = phoneStack(open)
	p := &painting{}
	p.Rect = rect(0, 40, 100, 100)
	open.OnClick = func() { over.Show(s) }
	in := center(room(t, s, open))
	send(s, at(in, down), at(in, up))
	if s.Top() != Widget(over) || s.capture != nil {
		t.Error("the button does not open")
	}
	s.Close(over)

	// one that opens at the press, as a menu does
	early := &opener{open: func() { over.Show(s); s.capture = open }}
	early.Rect = rect(0, 0, 100, 100)
	s, _ = phoneStack(early)
	in = center(room(t, s, early))
	send(s, at(in, down), at(in, up))
	if s.capture != nil {
		t.Error("the closed window still has the pointer")
	}

	// a pop-up is only as high as it needs, and a tap elsewhere closes it
	s, _ = phoneStack(open)
	small := &Panel{}
	small.Kids = []Widget{NewButton(rect(0, 0, 60, 20), "In", nil)}
	small.Rect = rect(0, 0, 100, 40)
	s.Popup(small, nil, nil)
	port := s.page(small, false).port
	if port.Dy() > 100 || port.Max.Y != 600 {
		t.Error("the pop-up has", port)
	}
	send(s, down(100, 100), up(100, 100))
	if s.Top() == Widget(small) {
		t.Error("the pop-up is still there")
	}

	// windows above the others
	gone, float := NewDialog("Gone", image.Pt(100, 50)), NewDialog("Float", image.Pt(200, 80))
	gone.Hidden = true
	clicks := 0
	in2 := NewButton(rect(10, 30, 60, 20), "Do", func() { clicks++ })
	bar := &ScrollBar{Max: 100, Page: 0}
	bar.Rect = rect(10, 60, 100, 16)
	bar.Horizontal = true
	float.Add(in2)
	float.Add(bar)
	s.Floats = []Widget{gone, float}
	in = center(room(t, s, in2))
	send(s, at(in, down), at(in, up))
	if clicks != 1 {
		t.Error("the button above the window does not work")
	}
	in = center(room(t, s, bar))
	send(s, at(in, down))
	rest(s)
	send(s, at(in.Add(image.Pt(20, 0)), move), at(in, up))
	if s.capture != nil {
		t.Error("the bar still has the pointer")
	}
	if !slices.Contains(drawn(s), "Float") {
		t.Error("the window above is not drawn")
	}
	if s.pageAt(image.Pt(150, 500)).root != s.Top() {
		t.Error("the window below has no page")
	}

	// a widget that goes away while it has the finger
	s, d := phoneStack(&painting{Base: Base{Rect: rect(0, 0, 100, 100)}})
	w := d.Kids[len(d.Kids)-1]
	in = center(room(t, s, w))
	send(s, at(in, down))
	rest(s)
	send(s, at(in.Add(image.Pt(20, 0)), move))
	w.Common().Hidden = true
	if s.Dispatch(at(in, up)) && s.capture != nil {
		t.Error("the pointer is kept")
	}
}

type opener struct {
	painting
	open func()
}

func (o *opener) Handle(*Stack, Event) bool { o.open(); return true }

func TestListByFinger(t *testing.T) {
	rows := strings.Split(strings.Repeat("row ", 40), " ")
	l := NewList(rect(0, 0, 200, 100), rows...)
	s, _ := phoneStack(l)
	in := center(room(t, s, l))
	drawn(s)
	send(s, at(in, down), at(in.Sub(image.Pt(0, 2*finger+5)), move), at(in, up))
	if l.bar.Value != 2 {
		t.Error("the list is at row", l.bar.Value)
	}
	if l.Pan(image.Pt(5, 0)) {
		t.Error("a list moves to the side")
	}
	s.Dispatch(at(in, down))
	s.Dispatch(at(in, up))
	if l.Index < 2 || l.RowHeight == finger {
		t.Error("row", l.Index, "of height", l.RowHeight)
	}
	if NewList(rect(0, 0, 200, 100), "a").Pan(image.Pt(0, 50)) {
		t.Error("a short list scrolls")
	}
}

func TestListOnBoard(t *testing.T) {
	p := &painting{idle: true}
	p.Rect = rect(0, 0, 150, 100)
	l := NewList(rect(10, 10, 100, 80), strings.Split(strings.Repeat("row ", 40), " ")...)
	s, d := phoneStack(p, l)
	page := s.page(d, false)
	r := page.toScreen(page.cells[0], l.Rect)
	tap := r.Min.Add(image.Pt(20, finger+finger/2)) // in the middle of the second row
	send(s, at(tap, down), at(tap, up))
	if l.Index != 1 || l.RowHeight != 0 {
		t.Error("row", l.Index, "is chosen, of height", l.RowHeight)
	}
	drawn(s)
	from := center(r)
	send(s, at(from, down), at(from.Sub(image.Pt(0, 3*finger)), move), at(from, up))
	if l.bar.Value < 3 {
		t.Error("the finger moves the list to", l.bar.Value)
	}
}

func TestArrowsInPages(t *testing.T) {
	number := NewTextField(rect(10, 10, 60, 16), "5", 3)
	number.Accept = func(r rune) bool { return r >= '0' && r <= '9' }
	signed := NewTextField(rect(10, 40, 60, 16), "0", 2)
	signed.Accept = func(r rune) bool { return r == '-' || r >= '0' && r <= '9' }
	text := NewTextField(rect(10, 70, 60, 16), "ab", 0)
	check := &CheckBox{Text: "On"}
	check.Rect = rect(10, 100, 60, 16)
	p := &painting{}
	p.Rect = rect(10, 130, 100, 600)
	s, d := television(number, signed, text, check, p)
	s.Dispatch(key(KeyLeft))
	held := key(KeyLeft)
	held.Held = true
	s.Dispatch(held)
	if number.Text() != "0" {
		t.Error("a number goes below 0 to", number.Text())
	}
	number.SetText("999")
	s.Dispatch(key(KeyRight))
	if number.Text() != "999" {
		t.Error("a number gets too long:", number.Text())
	}
	s.Dispatch(key(KeyDownArrow))
	s.Dispatch(key(KeyLeft))
	if s.Aimed() != Widget(signed) || signed.Text() != "-1" {
		t.Errorf("%T has %q", s.Aimed(), signed.Text())
	}
	var edited *TextField
	s.Compact.OnEdit = func(f *TextField) { edited = f }
	s.Dispatch(key(KeyDownArrow))
	s.Dispatch(key(KeyEnter))
	if edited != text {
		t.Error("select does not edit the text")
	}
	s.Dispatch(key(KeyDownArrow))
	s.Dispatch(key(KeyEnter))
	if !check.Checked {
		t.Error("select does not mark the box")
	}
	s.Dispatch(key(KeyTab)) // no arrow

	// the cross in a painting
	s.Aim(p)
	if s.Aimed() != Widget(p) || s.Focused() != nil || s.Compact.Aiming() {
		t.Fatalf("aimed at %T", s.Aimed())
	}
	drawn(s)
	s.Dispatch(key(KeyEnter))
	if !s.Compact.Aiming() {
		t.Fatal("no cross")
	}
	from := s.Compact.cross
	s.Dispatch(key(KeyRight))
	right := key(KeyRight)
	right.Held = true
	s.Dispatch(right)
	if by := s.Compact.cross.X - from.X; by != crossStep+crossLarge {
		t.Error("the cross moved by", by)
	}
	for range 200 {
		s.Dispatch(key(KeyDownArrow))
	}
	if s.page(d, false).at.Y == 0 || !s.Compact.cross.In(s.page(d, false).port) {
		t.Error("the page does not follow the cross at", s.Compact.cross)
	}
	drawn(s)
	s.Dispatch(key(KeyEnter))
	s.Dispatch(key(KeyEnter))
	s.Dispatch(key(KeyEnter))
	var clicks []int
	for _, e := range p.heard {
		if e.Kind == PointerDown {
			clicks = append(clicks, e.Clicks)
		}
	}
	if !slices.Equal(clicks, []int{1, 2, 1}) {
		t.Error("clicks", clicks)
	}
	s.Dispatch(key(KeyTab)) // goes the usual way
	s.Aim(p)
	s.Dispatch(key(KeyEnter))
	s.Dispatch(key(KeyEscape))
	if s.Compact.Aiming() || s.Top() != Widget(d) {
		t.Error("back does not end the cross")
	}
	s.Dispatch(key(KeyEnter))
	p.Hidden = true // the painting goes away while the cross is in it
	s.Dispatch(key(KeyRight))
	if s.Compact.Aiming() {
		t.Error("the cross is still there")
	}
}

type mapWindow struct{ wholeWindow }

func (m *mapWindow) Start() image.Point { return image.Pt(50, 50) }
func (m *mapWindow) Snap(from, dir image.Point, held bool) image.Point {
	return from.Add(dir.Mul(100))
}

func TestArrowsOnTheMap(t *testing.T) {
	m := &mapWindow{}
	m.Rect = image.Rect(0, 0, 300, 600)
	s := &Stack{Size: m.Rect.Max, Compact: &Compact{Target: finger, Remote: true}}
	if s.BackToFloat() || s.Aimed() != nil {
		t.Error("something is there without a window")
	}
	s.moveFocus(nil, image.Pt(1, 0))
	drawn(s)
	s.Push(m)
	s.Compact.cross = image.Pt(-1, -1)
	drawn(s)
	if s.Compact.cross != m.Start() {
		t.Error("the cross is at", s.Compact.cross)
	}
	s.Compact.cross = image.Pt(-1, -1)
	s.Dispatch(key(KeyRight))
	s.Dispatch(key(KeyEnter))
	if len(m.heard) != 2 || m.heard[0].Pos != image.Pt(150, 50) {
		t.Errorf("the map heard %+v", m.heard)
	}
	if s.Dispatch(key(KeyTab)); s.Compact.cross != image.Pt(150, 50) {
		t.Error("another key moves the cross")
	}

	// a window above it
	clicks := 0
	f := NewDialog("Float", image.Pt(200, 80))
	b, c := NewButton(rect(10, 30, 60, 20), "Do", func() { clicks++ }), NewButton(rect(80, 30, 60, 20), "Too", nil)
	f.Add(b)
	f.Add(c)
	f.OnEscape = func() { f.Hidden = true }
	s.Floats = []Widget{&Panel{}, f}
	if !s.BackToFloat() || s.Aimed() != Widget(b) {
		t.Fatalf("back leads to %T", s.Aimed())
	}
	s.Dispatch(key(KeyEnter))
	if clicks != 1 {
		t.Error("the button is not pressed")
	}
	s.Dispatch(key(KeyRight))
	if s.Aimed() != Widget(c) {
		t.Errorf("right leads to %T", s.Aimed())
	}
	if !s.BackToFloat() || !f.Hidden || s.BackToFloat() {
		t.Error("back does not close it")
	}
}

// Two arrows of 15 by 9 pixels, one on the other, as beside many numbers.
func TestSmallNeighbours(t *testing.T) {
	pressed := ""
	upper := NewButton(rect(100, 40, 15, 9), "", func() { pressed += "u" })
	lower := NewButton(rect(100, 49, 15, 9), "", func() { pressed += "d" })
	left := NewButton(rect(20, 100, 15, 19), "", func() { pressed += "l" })
	right := NewButton(rect(36, 100, 15, 19), "", func() { pressed += "r" })
	p := &painting{idle: true}
	p.Rect = rect(0, 0, 200, 150)
	s, d := phoneStack(p, lower, upper, right, left)
	drawn(s)
	page := s.page(d, false)
	if z := page.cells[0].zoom; z > 3 {
		t.Errorf("the board is enlarged %.1f times", z)
	}
	var all []image.Rectangle
	for _, b := range []*Button{upper, lower, left, right} {
		r := room(t, s, b)
		if r.Dx() < finger || r.Dy() < finger || !page.toScreen(page.cells[0], b.Rect).In(r) {
			t.Errorf("the room of %v is %v", b.Rect, r)
		}
		for _, o := range all {
			if r.Overlaps(o) {
				t.Errorf("%v overlaps %v", r, o)
			}
		}
		all = append(all, r)
	}
	for _, at := range []image.Point{{center(all[0]).X, all[0].Min.Y + 2}, {center(all[1]).X, all[1].Max.Y - 3}, {all[2].Min.X + 2, center(all[2]).Y}, {all[3].Max.X - 3, center(all[3]).Y}} {
		send(s, down(at.X, at.Y), up(at.X, at.Y))
	}
	if pressed != "udlr" {
		t.Errorf("pressed: %q", pressed)
	}
}

func TestCompactTitle(t *testing.T) {
	s, d := phoneStack()
	d.Title = "A & B"
	if got := drawn(s); !slices.Contains(got, "A & B") {
		t.Errorf("the texts are %q", got)
	}
}

func TestPageSize(t *testing.T) {
	s, _ := phoneStack(NewButton(rect(0, 0, 60, 20), "a", nil))
	if content, room := s.PageSize(); content.Y <= 0 || room != image.Pt(300, 600-finger) {
		t.Errorf("%v on %v", content, room)
	}
	s.Push(&wholeWindow{})
	if content, _ := s.PageSize(); content != (image.Point{}) {
		t.Errorf("a window without a page has %v", content)
	}
}
