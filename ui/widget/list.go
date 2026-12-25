package widget

import (
	"image"
	"image/color"
	"strings"
)

// BarSize is the width of a scroll bar.
const BarSize = 16

// ScrollBar moves Value between 0 and Max.
type ScrollBar struct {
	Base
	Horizontal bool
	Value, Max int
	Page       int // how much is visible; 0 = the bar only sets a number
	Step       int // of an arrow; 0 = 1
	OnChange   func(int)

	part  int // what the pointer holds: -2 page up, -1 arrow up, 1 arrow down, 2 page down, 3 thumb
	grab  int // place in the thumb
	ticks int
}

// Focusable: a bar that belongs to a list is not reached by itself.
func (b *ScrollBar) Focusable() bool { return b.Page == 0 && b.Max > 0 }

// Set changes the value, within its limits.
func (b *ScrollBar) Set(v int) {
	v = max(0, min(v, b.Max))
	if v == b.Value {
		return
	}
	b.Value = v
	if b.OnChange != nil {
		b.OnChange(v)
	}
}

// along gives a point's or the bar's place in the direction of the bar.
func (b *ScrollBar) along(p image.Point) int {
	if b.Horizontal {
		return p.X - b.Rect.Min.X
	}
	return p.Y - b.Rect.Min.Y
}

// track returns the length of the bar, of an arrow and of the thumb, and the thumb's place.
func (b *ScrollBar) track() (length, arrow, thumb, at int) {
	length = b.along(b.Rect.Max)
	broad := b.Rect.Dx()
	if b.Horizontal {
		broad = b.Rect.Dy()
	}
	arrow = min(max(BarSize, broad), length/2) // wider only on a compact screen
	free := length - 2*arrow
	thumb = min(BarSize, free)
	if b.Page > 0 {
		thumb = min(free, max(8, free*b.Page/(b.Max+b.Page)))
	}
	at = arrow
	if b.Max > 0 {
		at += (free - thumb) * b.Value / b.Max
	}
	return length, arrow, thumb, at
}

func (b *ScrollBar) act() {
	step, page := max(1, b.Step), max(1, b.Page, b.Step*10, 10*min(1, b.Max/20))
	switch b.part {
	case -2:
		b.Set(b.Value - page)
	case -1:
		b.Set(b.Value - step)
	case 1:
		b.Set(b.Value + step)
	case 2:
		b.Set(b.Value + page)
	}
}

func (b *ScrollBar) Handle(_ *Stack, e Event) bool {
	length, arrow, thumb, at := b.track()
	p := b.along(e.Pos)
	switch e.Kind {
	case PointerDown:
		switch {
		case p < arrow:
			b.part = -1
		case p >= length-arrow:
			b.part = 1
		case p < at:
			b.part = -2
		case p >= at+thumb:
			b.part = 2
		default:
			b.part, b.grab = 3, p-at
		}
		b.ticks = 0
		b.act()
		return true
	case PointerMove:
		if free := length - 2*arrow - thumb; b.part == 3 && free > 0 {
			b.Set(((p-b.grab-arrow)*b.Max + free/2) / free)
		}
		return b.part != 0
	case PointerUp:
		b.part = 0
		return true
	case Wheel:
		b.Set(b.Value - 3*e.Notches*max(1, b.Step))
		return true
	case KeyDown:
		less, more := KeyUp, KeyDownArrow
		if b.Horizontal {
			less, more = KeyLeft, KeyRight
		}
		part := map[Key]int{less: -1, more: 1, KeyPageUp: -2, KeyPageDown: 2}[e.Key]
		if part == 0 {
			return false
		}
		b.part = part
		b.act()
		b.part = 0
		return true
	}
	return false
}

func (b *ScrollBar) Tick(*Stack) {
	if b.part == 0 || b.part == 3 {
		return
	}
	if b.ticks++; b.ticks >= repeatFirst && (b.ticks-repeatFirst)%repeatNext == 0 {
		b.act()
	}
}

func (b *ScrollBar) Draw(c *Canvas) {
	length, arrow, thumb, at := b.track()
	piece := func(from, to int) image.Rectangle {
		if b.Horizontal {
			return image.Rect(b.Rect.Min.X+from, b.Rect.Min.Y, b.Rect.Min.X+to, b.Rect.Max.Y)
		}
		return image.Rect(b.Rect.Min.X, b.Rect.Min.Y+from, b.Rect.Max.X, b.Rect.Min.Y+to)
	}
	c.Fill(b.Rect, Track)
	first, last := piece(0, arrow), piece(length-arrow, length)
	c.Raised(first)
	c.Raised(last)
	c.Arrow(first, b.Horizontal, -1, Black)
	c.Arrow(last, b.Horizontal, 1, Black)
	if b.Max > 0 {
		c.Raised(piece(at, at+thumb))
	}
	if b.focused {
		c.focusFrame(piece(at, at+thumb).Inset(3))
	}
}

// Arrow draws a small triangle; direction 1 points down or right.
func (c *Canvas) Arrow(r image.Rectangle, horizontal bool, direction int, col color.Color) {
	middle := r.Min.Add(r.Size().Div(2))
	for n := range 4 {
		across, along := n, -direction*(n-2)
		if horizontal {
			c.Fill(image.Rect(middle.X+along, middle.Y-across, middle.X+along+1, middle.Y+across+1), col)
		} else {
			c.Fill(image.Rect(middle.X-across, middle.Y+along, middle.X+across+1, middle.Y+along+1), col)
		}
	}
}

// List shows rows, of which one is selected. A tab in a row goes to the next column.
type List struct {
	Base
	Rows      []string
	Columns   []int // where the columns start, from the left edge
	RowHeight int   // 0 = LineHeight + 1
	Index     int   // the selected row, -1 = none
	OnSelect  func(int)
	OnOpen    func(int) // double click or Enter
	// Toggle is for a list of which several rows are chosen: a click, Space or the select key of a remote control
	// turns a row on or off, and Index is only the mark that the arrows move.
	Toggle func(int)
	// DrawRow draws a row instead of its text; the background is painted already.
	DrawRow func(c *Canvas, row int, r image.Rectangle, selected bool)

	bar    ScrollBar
	panned int // by a finger, less than a row
	inBar  bool
}

// NewList makes a list without a selected row.
func NewList(r image.Rectangle, rows ...string) *List {
	l := &List{Rows: rows, Index: -1}
	l.Rect = r
	return l
}

func (l *List) Focusable() bool { return true }

func (l *List) rowHeight() int {
	if l.RowHeight > 0 {
		return l.RowHeight
	}
	return LineHeight + 1
}

// Visible is the number of rows that fit.
func (l *List) Visible() int { return max(1, (l.Rect.Dy()-2)/l.rowHeight()) }

// Top is the first row that is shown.
func (l *List) Top() int {
	l.layout()
	return l.bar.Value
}

func (l *List) layout() {
	l.bar.Rect = image.Rect(l.Rect.Max.X-BarSize-1, l.Rect.Min.Y+1, l.Rect.Max.X-1, l.Rect.Max.Y-1)
	l.bar.Page = l.Visible()
	l.bar.Max = max(0, len(l.Rows)-l.Visible())
	l.bar.Set(l.bar.Value)
	if l.Index >= len(l.Rows) {
		l.Index = len(l.Rows) - 1
	}
}

// ScrollTo makes a row the first one, as far as the rows behind it allow.
func (l *List) ScrollTo(row int) {
	l.layout()
	l.bar.Set(row)
}

// Select chooses a row, shows it, and tells OnSelect when that is a change.
func (l *List) Select(row int) {
	if row < -1 || row >= len(l.Rows) {
		return
	}
	l.layout()
	if row >= 0 && row < l.bar.Value {
		l.bar.Set(row)
	} else if row >= l.bar.Value+l.Visible() {
		l.bar.Set(row - l.Visible() + 1)
	}
	if row == l.Index {
		return
	}
	l.Index = row
	if l.OnSelect != nil {
		l.OnSelect(row)
	}
}

// RowAt is the row at a place, or -1.
func (l *List) RowAt(p image.Point) int {
	l.layout()
	row := l.bar.Value + (p.Y-l.Rect.Min.Y-1)/l.rowHeight()
	if !p.In(l.Rect.Inset(1)) || row >= len(l.Rows) {
		return -1
	}
	return row
}

func (l *List) open() bool {
	if l.OnOpen == nil || l.Index < 0 {
		return false
	}
	l.OnOpen(l.Index)
	return true
}

func (l *List) Handle(s *Stack, e Event) bool {
	l.layout()
	switch e.Kind {
	case PointerDown:
		if l.inBar = l.bar.Max > 0 && e.Pos.In(l.bar.Rect); l.inBar {
			return l.bar.Handle(s, e)
		}
		if row := l.RowAt(e.Pos); row >= 0 {
			l.Select(row)
			if l.Toggle != nil {
				l.Toggle(row)
			}
			if e.Clicks == 2 && !e.Right {
				l.open()
			}
		}
		return true
	case PointerMove, PointerUp:
		if l.inBar {
			l.inBar = e.Kind == PointerMove
			return l.bar.Handle(s, e)
		}
	case Wheel:
		if l.bar.Max == 0 {
			return false
		}
		return l.bar.Handle(s, e)
	case KeyDown:
		to := l.Index
		if l.Toggle != nil && to >= 0 && (e.Key == KeySpace || e.Key == KeyEnter && s.isRemote()) {
			l.Toggle(to)
			return true
		}
		switch e.Key {
		case KeyUp:
			to--
		case KeyDownArrow:
			to++
		case KeyPageUp:
			to = max(0, to-l.Visible())
		case KeyPageDown:
			to = min(len(l.Rows)-1, to+l.Visible())
		case KeyHome:
			to = 0
		case KeyEnd:
			to = len(l.Rows) - 1
		case KeyEnter:
			return l.open()
		default:
			return false
		}
		if to < 0 || to >= len(l.Rows) {
			return false // at the ends the arrows leave the list
		}
		l.Select(to)
		return true
	}
	return false
}

func (l *List) Tick(s *Stack) { l.bar.Tick(s) }

func (l *List) Draw(c *Canvas) {
	l.layout()
	c.Sunken(l.Rect, White)
	inner := l.Rect.Inset(1)
	if l.bar.Max > 0 {
		inner.Max.X -= BarSize
		l.bar.Draw(c)
	}
	clip := c.Clip(inner)
	for n := l.bar.Value; n < len(l.Rows) && n <= l.bar.Value+l.Visible(); n++ {
		y := inner.Min.Y + (n-l.bar.Value)*l.rowHeight()
		r := image.Rect(inner.Min.X, y, inner.Max.X, y+l.rowHeight())
		st := Style{}
		if n == l.Index {
			clip.Fill(r, Selection)
			st.Color = White
		}
		if l.DrawRow != nil {
			l.DrawRow(clip, n, r, n == l.Index)
			continue
		}
		for i, cell := range strings.Split(l.Rows[n], "\t") {
			at := r
			at.Min.X += 3
			if i < len(l.Columns) {
				at.Min.X += l.Columns[i]
			}
			clip.TextIn(at, cell, st)
		}
	}
	if l.focused {
		c.focusFrame(l.Rect.Inset(1))
	}
}

// DropDown shows one of its rows and opens a list of them. The arrows change
// the focus, not the choice, so that a remote control can leave it.
type DropDown struct {
	click
	Rows     []string
	Index    int // -1 = none
	OnChange func(int)
	RowStyle func(row int) Style // may be nil
}

func (d *DropDown) style(row int, selected bool) (st Style) {
	if d.RowStyle != nil {
		st = d.RowStyle(row)
	}
	if selected {
		st.Color = White
	}
	return st
}

func NewDropDown(r image.Rectangle, rows ...string) *DropDown {
	d := &DropDown{Rows: rows}
	d.Rect = r
	return d
}

// Choose changes the choice, and tells OnChange when that is a change.
func (d *DropDown) Choose(index int) {
	if d.Index == index {
		return
	}
	d.Index = index
	if d.OnChange != nil {
		d.OnChange(index)
	}
}

func (d *DropDown) Handle(s *Stack, e Event) bool {
	if e.Kind == PointerDown && !e.Right {
		d.open(s)
		return true
	}
	pressed, used := d.handle(s, e, true)
	if pressed {
		d.open(s)
	}
	return used
}

func (d *DropDown) open(s *Stack) {
	if len(d.Rows) == 0 {
		return
	}
	list := NewList(image.Rectangle{}, d.Rows...)
	list.DrawRow = func(c *Canvas, row int, r image.Rectangle, selected bool) {
		r.Min.X += 3
		c.TextIn(r, d.Rows[row], d.style(row, selected))
	}
	height := min(len(d.Rows), 12)*list.rowHeight() + 2
	r := image.Rect(d.Rect.Min.X, d.Rect.Max.Y, d.Rect.Max.X, d.Rect.Max.Y+height)
	if r.Max.Y > s.Size.Y && d.Rect.Min.Y-height >= 0 {
		r = r.Add(image.Pt(0, -height-d.Rect.Dy()))
	}
	list.Rect = r
	list.Select(d.Index)
	p := &popupList{List: list}
	p.choose = func(row int) {
		s.Close(p)
		d.Choose(row)
	}
	list.OnOpen = p.choose
	s.Popup(p, func(e Event) bool { return e.Pos.In(d.Rect) }, nil)
	s.SetFocus(p)
}

// popupList is a list that one click chooses from.
type popupList struct {
	*List
	choose func(int)
}

func (p *popupList) Handle(s *Stack, e Event) bool {
	used := p.List.Handle(s, e)
	if row := p.RowAt(e.Pos); e.Kind == PointerDown && !p.inBar && row >= 0 {
		p.choose(row)
	}
	return used
}

func (d *DropDown) Draw(c *Canvas) {
	c.Sunken(d.Rect, White)
	r := d.Rect.Inset(1)
	button := image.Rect(r.Max.X-BarSize, r.Min.Y, r.Max.X, r.Max.Y)
	c.Raised(button)
	c.Arrow(button, false, 1, Black)
	r.Max.X = button.Min.X
	if d.focused {
		c.Fill(r.Inset(1), Selection)
	}
	if d.Index >= 0 && d.Index < len(d.Rows) {
		st := d.style(d.Index, d.focused)
		if d.Disabled {
			st.Color = Shadow
		}
		r.Min.X += 3
		c.Clip(r).TextIn(r, d.Rows[d.Index], st)
	}
}
