package widget

import "image"

// MenuItem is an entry of a menu. An empty Text is a line between entries.
type MenuItem struct {
	Text     string // "&" marks the letter to press
	Key      string // the shortcut, as Event.Shortcut writes it: "Ctrl+N", "F4"
	Action   func()
	Disabled bool
	Checked  bool
	Items    []MenuItem // a menu that opens beside this one
}

func (m *MenuItem) usable() bool { return !m.Disabled && (m.Action != nil || len(m.Items) > 0) }

const (
	menuRow  = 18
	menuLine = 7
	menuMark = 20 // room for the check mark
)

// Menu is an open menu. Show it with OpenMenu.
type Menu struct {
	Base
	Items []MenuItem
	Index int // the marked entry, -1 = none
	high  int // of an entry
	// side is called when the left or right arrow has nothing to do here
	side func(direction int)
}

// OpenMenu shows a menu with its upper left corner at p, moved so that it is on the screen.
func OpenMenu(s *Stack, p image.Point, items []MenuItem) *Menu {
	return openMenu(s, p, items, nil, nil)
}

func openMenu(s *Stack, p image.Point, items []MenuItem, outside func(Event) bool, closed func()) *Menu {
	m := &Menu{Items: items, Index: -1, high: menuRow}
	if s.Compact != nil {
		m.high = s.Compact.Target
	}
	width, height, keys := 0, 4, 0
	for _, item := range items {
		shown, _ := mnemonic(item.Text)
		width, keys = max(width, Style{}.Width(shown)), max(keys, Style{}.Width(item.Key))
		if height += m.high; item.Text == "" {
			height -= m.high - menuLine
		}
	}
	size := image.Pt(menuMark+width+20+keys+12, height)
	p.X, p.Y = max(0, min(p.X, s.Size.X-size.X)), max(0, min(p.Y, s.Size.Y-size.Y))
	m.Rect = image.Rectangle{Min: p, Max: p.Add(size)}
	s.Popup(m, outside, closed)
	s.SetFocus(m)
	return m
}

func (m *Menu) Focusable() bool { return true }

func (m *Menu) row(n int) image.Rectangle {
	r := image.Rect(m.Rect.Min.X+2, m.Rect.Min.Y+2, m.Rect.Max.X-2, m.Rect.Min.Y+2)
	for i := range n + 1 {
		r.Min.Y = r.Max.Y
		if r.Max.Y += m.high; m.Items[i].Text == "" {
			r.Max.Y -= m.high - menuLine
		}
	}
	return r
}

// marked is the place of the marked entry.
func (m *Menu) marked() image.Rectangle { return m.row(max(0, m.Index)) }

func (m *Menu) at(p image.Point) int {
	for n := range m.Items {
		if p.In(m.row(n)) {
			return n
		}
	}
	return -1
}

func (m *Menu) step(by int) {
	for range m.Items {
		if m.Index < 0 && by < 0 {
			m.Index = 0
		}
		m.Index = (m.Index + by + len(m.Items)) % len(m.Items)
		if m.Items[m.Index].Text != "" {
			return
		}
	}
}

func (m *Menu) choose(s *Stack, n int) {
	if n < 0 || !m.Items[n].usable() {
		return
	}
	m.Index = n
	item := m.Items[n]
	if len(item.Items) > 0 {
		r := m.row(n)
		sub := OpenMenu(s, image.Pt(r.Max.X, r.Min.Y-2), item.Items)
		sub.side = func(direction int) {
			if direction < 0 {
				s.Close(sub)
			} else if m.side != nil {
				m.side(direction)
			}
		}
		sub.step(1)
		return
	}
	s.ClosePopups()
	item.Action()
}

func (m *Menu) Handle(s *Stack, e Event) bool {
	switch e.Kind {
	case PointerMove:
		if n := m.at(e.Pos); n >= 0 {
			m.Index = n
		}
		return true
	case PointerDown:
		m.Index = m.at(e.Pos)
		return true
	case PointerUp:
		m.choose(s, m.at(e.Pos))
		return true
	case KeyDown:
		switch e.Key {
		case KeyUp:
			m.step(-1)
		case KeyDownArrow:
			m.step(1)
		case KeyEnter, KeySpace:
			m.choose(s, m.Index)
		case KeyLeft:
			if m.side != nil {
				m.side(-1)
			}
		case KeyRight:
			if m.Index >= 0 && len(m.Items[m.Index].Items) > 0 {
				m.choose(s, m.Index)
			} else if m.side != nil {
				m.side(1)
			}
		case KeyRune:
			e.Alt = true // in an open menu the letter is enough
			for n, item := range m.Items {
				if e.isMnemonic(item.Text) {
					m.choose(s, n)
					break
				}
			}
		default:
			return false
		}
		return true
	}
	return false
}

func (m *Menu) Draw(c *Canvas) {
	c.Raised(m.Rect)
	for n, item := range m.Items {
		r := m.row(n)
		if item.Text == "" {
			y := r.Min.Y + menuLine/2
			c.Fill(image.Rect(r.Min.X, y, r.Max.X, y+1), Shadow)
			continue
		}
		st := Style{}
		if n == m.Index {
			c.Fill(r, Selection)
			st.Color = White
		}
		if !item.usable() {
			st.Color = Shadow
		}
		if item.Checked {
			col := st.Color
			if col == nil {
				col = Black
			}
			p := r.Min.Add(image.Pt(6, (r.Dy()-8)/2))
			c.Line(p.Add(image.Pt(0, 3)), p.Add(image.Pt(3, 6)), 1.5, col)
			c.Line(p.Add(image.Pt(3, 6)), p.Add(image.Pt(8, 0)), 1.5, col)
		}
		r.Min.X, r.Max.X = r.Min.X+menuMark, r.Max.X-10
		c.caption(r, item.Text, st)
		if len(item.Items) > 0 {
			c.Text(image.Pt(r.Max.X, r.Min.Y+(r.Dy()-14)/2), "\u203a", st)
		}
		st.Align = 2
		c.TextIn(r, item.Key, st)
	}
}

// MenuBar is the row of menus of the main window.
type MenuBar struct {
	Base
	// Menus gives the menus as they are now: it is asked again whenever one is
	// opened or a shortcut is pressed. Each has a Text and Items.
	Menus func() []MenuItem
	index int // the open or marked menu
	open  bool
}

func (b *MenuBar) Focusable() bool { return true }

func (b *MenuBar) titles(menus []MenuItem) []image.Rectangle {
	var out []image.Rectangle
	x := b.Rect.Min.X + 4
	for _, m := range menus {
		shown, _ := mnemonic(m.Text)
		width := Style{}.Width(shown) + 16
		out = append(out, image.Rect(x, b.Rect.Min.Y+1, x+width, b.Rect.Max.Y-1))
		x += width
	}
	return out
}

func (b *MenuBar) titleAt(p image.Point) int {
	for n, r := range b.titles(b.Menus()) {
		if p.In(r) {
			return n
		}
	}
	return -1
}

func (b *MenuBar) show(s *Stack, n int) *Menu {
	menus := b.Menus()
	n = (n + len(menus)) % len(menus)
	r := b.titles(menus)[n]
	b.index, b.open = n, true
	m := openMenu(s, image.Pt(r.Min.X, r.Max.Y), menus[n].Items,
		func(e Event) bool { return b.titleAt(e.Pos) == n }, func() { b.open = false })
	m.side = func(direction int) {
		s.ClosePopups()
		b.show(s, n+direction).step(1)
	}
	return m
}

func (b *MenuBar) Handle(s *Stack, e Event) bool {
	switch e.Kind {
	case PointerDown:
		if n := b.titleAt(e.Pos); n >= 0 {
			b.show(s, n)
		}
		return true
	case KeyDown:
		count := len(b.Menus())
		switch e.Key {
		case KeyLeft:
			b.index = (b.index + count - 1) % count
		case KeyRight:
			b.index = (b.index + 1) % count
		case KeyEnter, KeySpace, KeyDownArrow:
			if e.Key == KeyDownArrow && !b.focused {
				return false
			}
			b.show(s, b.index).step(1)
		default:
			return false
		}
		return true
	}
	return false
}

// Shortcut opens a menu with Alt and its letter, or runs an entry by its key.
func (b *MenuBar) Shortcut(s *Stack, e Event) bool {
	menus := b.Menus()
	for n, m := range menus {
		if e.isMnemonic(m.Text) {
			b.show(s, n).step(1)
			return true
		}
	}
	key := e.Shortcut()
	return key != "" && runShortcut(menus, key)
}

func runShortcut(items []MenuItem, key string) bool {
	for _, item := range items {
		if item.Key == key && item.usable() && item.Action != nil {
			item.Action()
			return true
		}
		if !item.Disabled && runShortcut(item.Items, key) {
			return true
		}
	}
	return false
}

func (b *MenuBar) Draw(c *Canvas) {
	c.Fill(b.Rect, Face)
	c.Fill(image.Rect(b.Rect.Min.X, b.Rect.Max.Y-1, b.Rect.Max.X, b.Rect.Max.Y), Shadow)
	menus := b.Menus()
	for n, r := range b.titles(menus) {
		st := Style{Align: 1}
		if n == b.index && (b.open || b.focused) {
			c.Fill(r, Selection)
			st.Color = White
		}
		c.caption(r, menus[n].Text, st)
	}
}

// Tabs shows one of several pages.
type Tabs struct {
	Base
	Titles   []string
	Pages    []*Panel // each lies in Body
	Index    int
	OnChange func(int)
}

const tabHeight = 20

// Body is the place for the pages.
func (t *Tabs) Body() image.Rectangle {
	r := t.Rect
	r.Min.Y += tabHeight
	return r.Inset(2)
}

func (t *Tabs) Focusable() bool { return true }

// Children has all pages, so that they move together; the others are hidden.
func (t *Tabs) Children() []Widget {
	var out []Widget
	for n, p := range t.Pages {
		p.Hidden = n != t.Index
		out = append(out, p)
	}
	return out
}

// Show changes the page.
func (t *Tabs) Show(n int) {
	if n < 0 || n >= len(t.Titles) || n == t.Index {
		return
	}
	t.Index = n
	if t.OnChange != nil {
		t.OnChange(n)
	}
}

func (t *Tabs) titles() []image.Rectangle {
	var out []image.Rectangle
	x := t.Rect.Min.X + 2
	for _, title := range t.Titles {
		width := Style{}.Width(title) + 16
		out = append(out, image.Rect(x, t.Rect.Min.Y, x+width, t.Rect.Min.Y+tabHeight))
		x += width
	}
	return out
}

func (t *Tabs) Handle(_ *Stack, e Event) bool {
	switch {
	case e.Kind == PointerDown:
		for n, r := range t.titles() {
			if e.Pos.In(r) {
				t.Show(n)
				return true
			}
		}
	case e.Kind == KeyDown && t.focused && e.Key == KeyLeft && t.Index > 0:
		t.Show(t.Index - 1)
		return true
	case e.Kind == KeyDown && t.focused && e.Key == KeyRight && t.Index < len(t.Titles)-1:
		t.Show(t.Index + 1)
		return true
	}
	return false
}

func (t *Tabs) Draw(c *Canvas) {
	body := t.Rect
	body.Min.Y += tabHeight
	c.Raised(body)
	for n, r := range t.titles() {
		if n != t.Index {
			r.Min.Y += 2
		}
		c.Fill(r, Face)
		c.Frame(r, Light, Shadow)
		bottom := Light
		if n == t.Index {
			bottom = Face
		}
		c.Fill(image.Rect(r.Min.X+1, r.Max.Y-1, r.Max.X-1, r.Max.Y+1), bottom)
		c.TextIn(r, t.Titles[n], Style{Align: 1})
		if n == t.Index && t.focused {
			c.focusFrame(r.Inset(3))
		}
	}
	for _, p := range t.Children() {
		drawWidget(c, p)
	}
}
