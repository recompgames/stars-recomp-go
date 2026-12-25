package widget

import (
	"cmp"
	"image"
	"math"
	"slices"
)

// Compact is the way windows are shown on a phone or a television, where the
// windows of the original do not fit or cannot be hit. The windows themselves
// do not change and know nothing about it: each keeps the places of its widgets,
// and a page shows these widgets one below the other, larger, and scrolls.
//
// Widgets that can have any size (buttons, fields, lists) are stretched. What
// paints by itself keeps its shape with everything that lies on it, a board, and
// is enlarged until its controls are far enough from each other for a finger.
type Compact struct {
	Target int  // the least size of what a finger hits, in logical pixels
	Remote bool // there are only the keys of a remote control
	// OnEdit is called when the player wants to write into a field; it may be nil.
	OnEdit func(f *TextField)

	touch   touch
	pages   map[Widget]*page // of the open windows, for where they are scrolled to
	cell    *cell            // the one that Stack.capture belongs to
	aimed   Widget           // what the remote control is at, when it cannot have the focus
	aiming  bool             // the arrows move the cross inside of it
	cross   image.Point      // on the screen
	crossOn Widget
	crossed int // ticks since select was pressed there
	last    image.Point
}

// Whole is a window that lays itself out for a compact screen, so that it gets no page.
type Whole interface{ Whole() bool }

// Shaped is a window or board that uses only a part of its Rect.
type Shaped interface{ Shape() image.Rectangle }

// Panner is a widget that a finger can move the content of.
type Panner interface {
	// Pan moves the content along with the finger, and tells whether it can.
	Pan(by image.Point) bool
}

// Aimed is a painted widget that says whether a click on it does something.
type Aimed interface{ Clickable() bool }

// stretchy widgets can be shown in any size.
type stretchy interface{ stretches() }

func (*click) stretches()     {}
func (*Label) stretches()     {}
func (*Picture) stretches()   {}
func (*List) stretches()      {}
func (*TextField) stretches() {}
func (*ScrollBar) stretches() {}
func (*Menu) stretches()      {}

// cell is a widget on a page.
type cell struct {
	w    Widget
	rect image.Rectangle // on the page
	// for a board:
	over []Widget        // what lies on it, besides its children
	from image.Rectangle // the part of the window that it shows
	zoom float64         // 0 = stretched
}

// page shows a window.
type page struct {
	root  Widget
	port  image.Rectangle // its place on the screen, below the title
	title string
	head  image.Rectangle
	back  func()
	whole bool // it covers the screen
	cells []*cell
	size  image.Point // of the content
	at    image.Point // how far it is scrolled
	fit   bool        // boards are not larger than the screen, for an overview
}

const pageGap = 6

func textOf(s string) string { s, _ = mnemonic(s); return s }

// page lays a window out; nil when it does that itself. float is a window that stays above the others.
func (s *Stack) page(root Widget, float bool) *page {
	c := s.Compact
	if c == nil || root == nil {
		return nil
	}
	if w, ok := root.(Whole); ok && w.Whole() {
		return nil
	}
	p := c.pages[root]
	if p == nil {
		p = &page{root: root}
		if c.pages == nil {
			c.pages = map[Widget]*page{}
		}
		c.pages[root] = p
	}
	p.cells, p.title, p.back, p.head = nil, "", nil, image.Rectangle{}
	screen := image.Rectangle{Max: s.Size}
	p.port = screen
	p.whole = true
	var content []Widget
	if d := dialogOf(root); d != nil {
		p.title = textOf(d.Title)
		p.head = image.Rect(0, 0, s.Size.X, c.Target)
		p.port.Min.Y = c.Target
		p.back = func() { s.leave(d) }
		content = d.Kids
		if Widget(d) != root { // a window with a painting of its own
			content = []Widget{root}
		}
	} else if panel, ok := root.(Container); ok && !isStretchy(root) && !isBoard(root) {
		content = panel.Children()
	} else {
		content = []Widget{root}
	}
	p.arrange(c, content)
	_, isDialog := root.(*Dialog)
	if popup := s.isPopup(root); popup || float { // only as high as it needs
		p.whole = false
		most := s.Size.Y * 7 / 8
		if float {
			most = s.Size.Y / 2
		}
		height := min(p.size.Y+p.head.Dy(), most)
		top := s.Size.Y - height
		if float {
			top = 0
		}
		p.head = p.head.Add(image.Pt(0, top))
		p.port = image.Rect(0, top+p.head.Dy(), s.Size.X, top+height)
	} else if !isDialog && p.size.Y < p.port.Dy() { // the first screen
		p.port.Min.Y += (p.port.Dy() - p.size.Y) / 2
	}
	p.scroll(image.Point{})
	return p
}

// leave does what the back key does in a dialog.
func (s *Stack) leave(d *Dialog) {
	switch {
	case d.Cancel != nil && !d.Cancel.Hidden:
		d.Cancel.Click()
	case d.OnEscape != nil:
		d.OnEscape()
	case d.Default != nil && !d.Default.Hidden:
		d.Default.Click()
	}
}

type dialogWindow interface{ dialog() *Dialog }

func (d *Dialog) dialog() *Dialog { return d }

// dialogOf finds the dialog that a window is, or is made of.
func dialogOf(w Widget) *Dialog {
	if d, ok := w.(dialogWindow); ok {
		return d.dialog()
	}
	return nil
}

func isStretchy(w Widget) bool {
	_, ok := w.(stretchy)
	return ok
}

// isBoard tells whether a widget paints more than a background.
func isBoard(w Widget) bool {
	if isStretchy(w) {
		return false
	}
	switch w.(type) {
	case *Panel, *GroupBox, *Dialog:
		return false
	}
	c, ok := w.(interface{ Plain() bool })
	return !ok || !c.Plain()
}

func (s *Stack) isPopup(root Widget) bool {
	return slices.ContainsFunc(s.layers, func(l *layer) bool { return l.root == root && l.popup })
}

// heading is the title of a group.
type heading struct {
	Label
}

// flatten lists what a page shows, and where the groups are: the widgets in them need not be their children.
func flatten(kids []Widget, out *[]Widget, groups *[]image.Rectangle) {
	for _, w := range kids {
		if w.Common().Hidden {
			continue
		}
		switch g := w.(type) {
		case *GroupBox:
			*groups = append(*groups, g.Rect)
			if g.Text != "" {
				h := &heading{Label{Text: g.Text, Style: Style{Bold: true}}}
				h.Rect = image.Rect(g.Rect.Min.X, g.Rect.Min.Y, g.Rect.Max.X, g.Rect.Min.Y+1)
				*out = append(*out, h)
			}
			flatten(g.Kids, out, groups)
		case *Panel:
			flatten(g.Kids, out, groups)
		default:
			if !w.Common().Rect.Empty() { // a clock has no place
				*out = append(*out, w)
			}
		}
	}
}

// arrange makes the cells.
func (p *page) arrange(c *Compact, content []Widget) {
	var all []Widget
	var groups []image.Rectangle
	flatten(content, &all, &groups)

	width := p.port.Dx() - 2*pageGap
	var cells []*cell
	taken := map[Widget]bool{}
	for n, w := range all {
		if !isBoard(w) || taken[w] {
			continue
		}
		b := &cell{w: w, from: w.Common().Rect}
		if s, ok := w.(Shaped); ok {
			b.from = s.Shape()
		}
		for m, o := range all {
			r := o.Common().Rect
			if o == w || taken[o] || !r.Min.Add(r.Max).Div(2).In(b.from) || isBoard(o) && m < n {
				continue
			}
			taken[o] = true
			b.over = append(b.over, o)
			b.from = b.from.Union(r)
		}
		taken[w] = true
		b.zoom = p.boardZoom(c, b, width)
		b.rect.Max = image.Pt(int(math.Ceil(float64(b.from.Dx())*b.zoom)), int(math.Ceil(float64(b.from.Dy())*b.zoom)))
		if b.clickable() && !c.Remote {
			b.rect.Max.X, b.rect.Max.Y = max(b.rect.Max.X, c.Target), max(b.rect.Max.Y, c.Target)
		}
		cells = append(cells, b)
	}
	for _, w := range all {
		if !taken[w] {
			cells = append(cells, &cell{w: w})
		}
	}

	origin := func(b *cell) image.Rectangle {
		if b.zoom > 0 {
			return b.from
		}
		return b.w.Common().Rect
	}
	// block is the smallest group around a cell, or the cell itself
	block := func(b *cell) image.Rectangle {
		r, found := origin(b), false
		center := r.Min.Add(r.Max).Div(2)
		for _, g := range groups {
			if center.In(g) && (!found || g.In(r)) {
				r, found = g, true
			}
		}
		return r
	}
	slices.SortStableFunc(cells, func(a, b *cell) int {
		ra, rb := block(a), block(b)
		if ra.Min != rb.Min {
			return cmp.Or(ra.Min.Y-rb.Min.Y, ra.Min.X-rb.Min.X)
		}
		return origin(a).Min.Y - origin(b).Min.Y
	})
	// Rows: what lay side by side stays so as long as there is room. A board and anything high has a row of its own,
	// and so has each group.
	y := pageGap
	for len(cells) > 0 {
		first := origin(cells[0])
		in := block(cells[0])
		grouped := slices.Contains(groups, in)
		row, rest := cells[:1:1], []*cell(nil)
		alone := func(b *cell) bool { return b.zoom > 0 || tall(b.w) }
		if !alone(cells[0]) {
			for _, b := range cells[1:] {
				r, same := origin(b), block(b) == in
				if !grouped {
					same = !slices.Contains(groups, block(b))
				}
				if same && !alone(b) && r.Min.Y+r.Max.Y < 2*first.Max.Y && r.Min.Y < first.Max.Y {
					row = append(row, b)
				} else {
					rest = append(rest, b)
				}
			}
			slices.SortStableFunc(row, func(a, b *cell) int { return origin(a).Min.X - origin(b).Min.X })
		} else {
			rest = cells[1:]
		}
		cells = rest
		y = p.row(c, row, width, y)
	}
	p.size.Y = y
	p.size.X = p.port.Dx()
	for _, b := range p.cells {
		p.size.X = max(p.size.X, b.rect.Max.X+pageGap)
	}
	if m, ok := p.root.(*Menu); ok && len(p.cells) == 1 {
		p.cells[0].rect = image.Rect(0, 0, p.port.Dx(), m.Rect.Dy())
		p.size = p.cells[0].rect.Max
	}
}

func tall(w Widget) bool {
	switch f := w.(type) {
	case *TextField:
		return f.Multiline
	case *ScrollBar:
		return false
	case *Label:
		return f.Rect.Dy() >= 3*LineHeight
	}
	_, list := w.(rowed)
	return list
}

// rowed is a List, also as a part of something else.
type rowed interface{ list() *List }

func (l *List) list() *List { return l }

// row places cells side by side, and in more lines when they are too wide.
func (p *page) row(c *Compact, row []*cell, width, y int) int {
	for len(row) > 0 {
		x, high, n := pageGap, 0, 0
		for ; n < len(row); n++ {
			b := row[n]
			size := b.rect.Size()
			if b.zoom == 0 {
				size = c.natural(b.w, width, p.port.Dy())
			}
			if n > 0 && x+size.X > pageGap+width {
				break
			}
			b.rect = image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(size)}
			x += size.X + pageGap
			high = max(high, size.Y)
		}
		for _, b := range row[:n] {
			if _, ok := b.w.(*Label); ok { // beside something higher it is in the middle
				b.rect = b.rect.Add(image.Pt(0, (high-b.rect.Dy())/2))
			}
			p.cells = append(p.cells, b)
		}
		row = row[n:]
		y += high + pageGap
	}
	return y
}

// natural is the size of a stretched widget on a page.
func (c *Compact) natural(w Widget, width, height int) image.Point {
	t, old := c.Target, w.Common().Rect.Size()
	if r, ok := w.(rowed); ok {
		l := r.list()
		rows := max(4, min(len(l.Rows), height*2/3/c.rowHeight(l)))
		wide := width
		if len(l.Columns) > 0 || l.DrawRow != nil {
			wide = max(width, old.X)
		}
		return image.Pt(wide, rows*c.rowHeight(l)+2)
	}
	words := func(s string, st Style) int { return st.Width(textOf(s)) }
	switch f := w.(type) {
	case *heading:
		return image.Pt(width, f.Style.Line()+pageGap)
	case *Label:
		width -= 4 // letters may be a bit wider when they are enlarged
		one := words(f.Text, f.Style) + 1
		if one <= width && len(f.Style.Wrap(textOf(f.Text), one)) == 1 {
			if len(f.Style.Wrap(textOf(f.Text), max(1, old.X))) > 1 || f.Style.Align != 0 {
				one = max(one, min(old.X, width))
			}
			return image.Pt(one, f.Style.Line())
		}
		return image.Pt(width, len(f.Style.Wrap(textOf(f.Text), width))*f.Style.Line())
	case *Picture:
		if f.Image != nil {
			return f.Image.Bounds().Size()
		}
		return old
	case *CheckBox:
		return image.Pt(min(width, max(t, boxSize+8+words(f.Text, Style{}))), t)
	case *Radio:
		return image.Pt(min(width, max(t, boxSize+8+words(f.Text, Style{}))), t)
	case *TextField:
		if f.Multiline {
			return image.Pt(width, max(old.Y, 3*t))
		}
		return image.Pt(min(width, max(old.X, 2*t)), t)
	case *DropDown:
		widest := old.X
		for _, r := range f.Rows {
			widest = max(widest, words(r, Style{})+BarSize+10)
		}
		return image.Pt(min(width, max(widest, 2*t)), t)
	case *ScrollBar:
		if f.Horizontal {
			return image.Pt(min(width, max(old.X, 4*t)), t)
		}
		return image.Pt(t, 2*t)
	}
	text := ""
	if b, ok := w.(interface{ caption() string }); ok {
		text = b.caption()
	}
	return image.Pt(min(width, max(t, old.X, words(text, Style{})+16)), max(t, min(old.Y, 2*t)))
}

func (b *Button) caption() string { return b.Text }

func (c *Compact) rowHeight(l *List) int { return max(c.Target, l.RowHeight) }

// ---- boards

func (b *cell) clickable() bool { return b.zoom > 0 && clickable(b.w) }

func clickable(w Widget) bool {
	if a, ok := w.(Aimed); ok {
		return a.Clickable()
	}
	return isBoard(w)
}

// controls are the widgets of a board that a finger or the remote control uses.
func (b *cell) controls() (out []Widget) {
	for _, w := range append([]Widget{b.w}, b.over...) {
		collectFocusable(w, &out)
	}
	return out
}

// rooms are where a finger means each of the controls, in the units of the window. Two that are close to each other
// have theirs on the far sides. apart tells whether none overlaps another one.
func rooms(all []Widget, target int, zoom float64) (out []image.Rectangle, apart bool) {
	least := int(math.Ceil(float64(target) / zoom))
	for _, w := range all {
		r := w.Common().Rect
		grow := image.Pt(max(0, least-r.Dx()+1), max(0, least-r.Dy()+1)).Div(2)
		out = append(out, image.Rectangle{Min: r.Min.Sub(grow), Max: r.Max.Add(grow)})
	}
	for n, w := range all {
		for m, o := range all[:n] {
			if !out[n].Overlaps(out[m]) {
				continue
			}
			a, b, first, second := o.Common().Rect, w.Common().Rect, m, n
			if a.Min.Y >= b.Max.Y || a.Min.X >= b.Max.X {
				a, b, first, second = b, a, n, m
			}
			by := image.Point{}
			middle := a.Max.Add(b.Min).Div(2)
			switch {
			case a.Max.Y <= b.Min.Y:
				by.Y = 1
			case a.Max.X <= b.Min.X:
				by.X = 1
			default: // one lies on the other
				continue
			}
			out[first] = out[first].Sub(image.Pt(by.X*max(0, out[first].Max.X-middle.X), by.Y*max(0, out[first].Max.Y-middle.Y)))
			out[second] = out[second].Add(image.Pt(by.X*max(0, middle.X-out[second].Min.X), by.Y*max(0, middle.Y-out[second].Min.Y)))
		}
	}
	apart = true
	for n, r := range out {
		apart = apart && all[n].Common().Rect.In(r) && !slices.ContainsFunc(out[:n], r.Overlaps)
	}
	return out, apart
}

// boardZoom finds the least size at which the rooms of the controls do not overlap.
func (p *page) boardZoom(c *Compact, b *cell, width int) float64 {
	const most, step = 5.0, 1.1
	fit := max(0.5, min(2.5, float64(width)/float64(max(1, b.from.Dx()))))
	if p.fit {
		return fit
	}
	zoom := max(1, fit)
	if all := b.controls(); len(all) == 0 && !b.clickable() { // only to look at
		return min(zoom, 1.4)
	}
	if c.Remote {
		return zoom
	}
	all := b.controls()
	for ; zoom < most; zoom *= step {
		_, apart := rooms(all, c.Target, zoom)
		if apart {
			break
		}
	}
	return zoom
}

// ---- places

// scroll moves the content and keeps it on the page.
func (p *page) scroll(by image.Point) bool {
	old := p.at
	most := p.size.Sub(p.port.Size())
	p.at.X = max(0, min(p.at.X+by.X, most.X))
	p.at.Y = max(0, min(p.at.Y+by.Y, most.Y))
	return p.at != old
}

// place is where a cell is on the screen.
func (p *page) place(b *cell) image.Rectangle { return b.rect.Sub(p.at).Add(p.port.Min) }

// cellAt finds the cell at a point of the screen.
func (p *page) cellAt(at image.Point) *cell {
	if !at.In(p.port) {
		return nil
	}
	for _, b := range slices.Backward(p.cells) {
		if at.In(p.place(b)) {
			return b
		}
	}
	return nil
}

// toWindow turns a point of the screen into one of the window, for a board.
func (p *page) toWindow(b *cell, at image.Point) image.Point {
	r := p.place(b)
	f := func(v int) int { return int(math.Floor((float64(v) + 0.5) / b.zoom)) }
	return b.from.Min.Add(image.Pt(f(at.X-r.Min.X), f(at.Y-r.Min.Y)))
}

// toScreen is where a part of the window of a board is on the screen.
func (p *page) toScreen(b *cell, r image.Rectangle) image.Rectangle {
	f := func(v int) int { return int(math.Round(float64(v) * b.zoom)) }
	r = r.Sub(b.from.Min)
	return image.Rect(f(r.Min.X), f(r.Min.Y), f(r.Max.X), f(r.Max.Y)).Add(p.place(b).Min)
}

// inside runs f while a stretched widget has the place of its cell, and lists have rows for a finger.
func (p *page) inside(c *Compact, b *cell, f func()) {
	if b.zoom > 0 {
		if !c.Remote {
			for _, w := range b.controls() {
				if r, ok := w.(rowed); ok {
					l := r.list()
					height := l.RowHeight
					l.RowHeight = max(l.rowHeight(), int(math.Ceil(float64(c.Target)/b.zoom)))
					defer func() { l.RowHeight = height }()
				}
			}
		}
		f()
		return
	}
	old := b.w.Common().Rect
	b.w.Common().Rect = p.place(b)
	placed := b.w.Common().Rect
	defer func() {
		if b.w.Common().Rect == placed { // else the window has moved it meanwhile
			b.w.Common().Rect = old
		}
	}()
	if r, ok := b.w.(rowed); ok {
		l := r.list()
		height := l.RowHeight
		l.RowHeight = c.rowHeight(l)
		defer func() { l.RowHeight = height }()
	}
	f()
}

// show scrolls a part of the screen into the page.
func (p *page) show(r image.Rectangle) {
	r = r.Inset(-pageGap)
	by := image.Point{}
	if r.Max.X > p.port.Max.X {
		by.X = r.Max.X - p.port.Max.X
	}
	if r.Min.X-by.X < p.port.Min.X {
		by.X = r.Min.X - p.port.Min.X
	}
	if r.Max.Y > p.port.Max.Y {
		by.Y = r.Max.Y - p.port.Max.Y
	}
	if r.Min.Y-by.Y < p.port.Min.Y {
		by.Y = r.Min.Y - p.port.Min.Y
	}
	p.scroll(by)
}

// spot is something to press on the screen.
type spot struct {
	w    Widget
	at   image.Rectangle // on the screen
	page *page           // nil in a window that has no page
	cell *cell
}

// spots lists what can be pressed on a page, from top to bottom.
func (p *page) spots(c *Compact) []spot {
	var out []spot
	for _, b := range p.cells {
		if b.zoom == 0 {
			if o := b.w.Common(); b.w.Focusable() && !o.Disabled {
				out = append(out, spot{b.w, p.place(b), p, b})
			}
			continue
		}
		if b.clickable() {
			out = append(out, spot{b.w, p.place(b), p, b})
		}
		all := b.controls()
		room, _ := rooms(all, c.Target, b.zoom)
		for n, w := range all {
			if w == b.w {
				continue
			}
			r := w.Common().Rect
			if !c.Remote {
				r = room[n]
			}
			out = append(out, spot{w, p.toScreen(b, r), p, b})
		}
	}
	return out
}

// draw paints the page.
func (p *page) draw(s *Stack, c *Canvas) {
	k := s.Compact
	if c.Fill(p.port.Union(p.head), Face); p.whole {
		c.Fill(image.Rectangle{Max: s.Size}, Face)
	}
	if !p.head.Empty() {
		c.Fill(p.head, Selection)
		st := Style{Bold: true, Color: White}
		r := p.head
		r.Min.X += pageGap
		if !k.Remote {
			c.TextIn(r, "\u2039", Style{Bold: true, Color: White, Size: 2 * TextSize})
			r.Min.X += k.Target / 2
		}
		c.Clip(p.head).TextIn(r, p.title, st)
	}
	port := c.Clip(p.port)
	for _, b := range p.cells {
		r := p.place(b)
		if !r.Overlaps(p.port) {
			continue
		}
		if b.zoom == 0 {
			p.inside(k, b, func() { b.w.Draw(port) })
			continue
		}
		in := port.Clip(r.Intersect(p.port))
		device := c.device(r).Min
		scale := c.Scale * b.zoom
		in.Scale = scale
		f := func(v int) int { return int(math.Round(float64(v) * scale)) }
		in.Offset = device.Sub(image.Pt(f(b.from.Min.X), f(b.from.Min.Y)))
		p.inside(k, b, func() {
			drawWidget(in, b.w)
			for _, w := range b.over {
				drawWidget(in, w)
			}
		})
	}
	if most := p.size.Y - p.port.Dy(); most > 0 { // where the page is
		high := max(LineHeight, p.port.Dy()*p.port.Dy()/p.size.Y)
		y := p.port.Min.Y + (p.port.Dy()-high)*p.at.Y/most
		c.Fill(image.Rect(p.port.Max.X-2, y, p.port.Max.X, y+high), Shadow)
	}
}

// pinch enlarges what is under the fingers: the map by itself, a page between its overview and the size for fingers.
func (s *Stack) pinch(e Event) bool {
	s.Compact.touch.state = touchNone
	p := s.pageAt(e.Pos)
	if p == nil {
		for _, w := range path(s.Top(), e.Pos) {
			if w.Handle(s, e) {
				return true
			}
		}
		return false
	}
	p.fit = e.Notches < 0
	return true
}

// PageSize is the size of what the page of the top window shows, and of its place on the screen.
func (s *Stack) PageSize() (content, room image.Point) {
	p := s.page(s.Top(), false)
	if p == nil {
		return image.Point{}, image.Point{}
	}
	return p.size, p.port.Size()
}
