package widget

import (
	"image"
	"image/color"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

// Panel holds other widgets. Color is what it is filled with; nil is nothing.
type Panel struct {
	Base
	Color color.Color
	Kids  []Widget
}

func (p *Panel) Children() []Widget { return p.Kids }

// Add puts widgets above those that are there.
func (p *Panel) Add(w ...Widget) { p.Kids = append(p.Kids, w...) }

func (p *Panel) Draw(c *Canvas) {
	if p.Color != nil {
		c.Fill(p.Rect, p.Color)
	}
	for _, w := range p.Kids {
		drawWidget(c, w)
	}
}

// Label is a text, broken into lines. "&" marks the letter that, with Alt,
// gives the focus to the widget behind the label.
type Label struct {
	Base
	Text  string
	Style Style
}

func (l *Label) Draw(c *Canvas) {
	if text, at := mnemonic(l.Text); at >= 0 && len(l.Style.Wrap(text, l.Rect.Dx())) == 1 {
		r := l.Rect
		r.Max.Y = r.Min.Y + l.Style.Line()
		c.caption(r, l.Text, l.Style)
		return
	}
	c.TextBox(l.Rect, l.Text, l.Style)
}

// Picture shows an image in its own size, in the middle.
type Picture struct {
	Base
	Image *ebiten.Image
}

func (p *Picture) Draw(c *Canvas) {
	if p.Image == nil {
		return
	}
	size := p.Image.Bounds().Size()
	at := p.Rect.Min.Add(p.Rect.Size().Sub(size).Div(2))
	c.Picture(p.Image, image.Rectangle{Min: at, Max: at.Add(size)})
}

// GroupBox is a frame with a title around other widgets.
type GroupBox struct {
	Panel
	Text string
}

func (g *GroupBox) Draw(c *Canvas) {
	r := g.Rect
	r.Min.Y += LineHeight / 2
	c.Frame(r, Shadow, Light)
	c.Frame(r.Inset(1), Light, Shadow)
	if g.Text != "" {
		title := image.Rect(r.Min.X+8, g.Rect.Min.Y, r.Min.X+12+Style{}.Width(g.Text), g.Rect.Min.Y+LineHeight)
		c.Fill(title, Face)
		c.TextIn(title.Inset(2), g.Text, Style{})
	}
	g.Panel.Draw(c)
}

// click is the behaviour of everything that is pressed: the pointer goes down
// and up inside, or Enter or Space. With leaveEnter Enter goes on to the default button of the dialog, if it has one.
type click struct {
	Base
	held, inside bool
}

func (b *click) Focusable() bool { return true }

func (b *click) handle(s *Stack, e Event, leaveEnter bool) (pressed, used bool) {
	switch e.Kind {
	case PointerDown:
		if e.Right {
			return false, false
		}
		b.held, b.inside = true, true
		return false, true
	case PointerMove:
		b.inside = e.Pos.In(b.Rect)
		return false, b.held
	case PointerUp:
		was := b.held
		b.held = false
		return was && e.Pos.In(b.Rect), was
	case KeyDown:
		if e.Key == KeySpace || e.Key == KeyEnter && !(leaveEnter && s.enterIsDefault()) {
			return true, true
		}
	}
	return false, false
}

// Button runs OnClick. With Repeat it does so again and again while it is held,
// as the original's stepping buttons do.
type Button struct {
	click
	Text   string
	Image  *ebiten.Image // instead of the text
	Repeat bool
	// LeaveEnter is for a button that is only an arrow: Enter presses the default button of the dialog.
	LeaveEnter bool
	Down       bool  // stays pressed, for toolbars
	Style      Style // of the text, which is always in the middle
	OnClick    func()
	ticks      int
}

const (
	repeatFirst = 24 // ticks of 1/60 s
	repeatNext  = 5  // the original's 80 ms
)

func NewButton(r image.Rectangle, text string, onClick func()) *Button {
	b := &Button{Text: text, OnClick: onClick}
	b.Rect = r
	return b
}

func (b *Button) Handle(s *Stack, e Event) bool {
	pressed, used := b.handle(s, e, b.LeaveEnter)
	if e.Kind == PointerDown && used {
		b.ticks = 0
		if b.Repeat {
			b.Click()
		}
	}
	if pressed && !(b.Repeat && e.Kind == PointerUp) {
		b.Click()
	}
	return used
}

// Click does what a click does.
func (b *Button) Click() {
	if !b.Disabled && b.OnClick != nil {
		b.OnClick()
	}
}

func (b *Button) Tick(*Stack) {
	if !b.Repeat || !b.held {
		return
	}
	b.ticks++
	if b.inside && b.ticks >= repeatFirst && (b.ticks-repeatFirst)%repeatNext == 0 {
		b.Click()
	}
}

func (b *Button) Shortcut(s *Stack, e Event) bool {
	if !e.isMnemonic(b.Text) {
		return false
	}
	s.SetFocus(b)
	b.Click()
	return true
}

func (b *Button) Draw(c *Canvas) {
	c.Raised(b.Rect)
	r := b.Rect
	if b.Down || b.held && b.inside {
		c.Fill(b.Rect, Face)
		c.Frame(b.Rect, Black, Light)
		r = r.Add(image.Pt(1, 1))
	}
	if b.Image != nil {
		p := Picture{Base{Rect: r}, b.Image}
		p.Draw(c)
	} else {
		st := b.Style
		st.Align = 1
		c.captionFor(&b.Base, r, b.Text, st)
	}
	if b.focused {
		c.focusFrame(b.Rect.Inset(3))
	}
}

const boxSize = 13

// markRect is the place of the box or circle in front of a text.
func markRect(r image.Rectangle) image.Rectangle {
	y := r.Min.Y + (r.Dy()-boxSize)/2
	return image.Rect(r.Min.X, y, r.Min.X+boxSize, y+boxSize)
}

func drawMarkText(c *Canvas, b *Base, text string) {
	r := b.Rect
	r.Min.X += boxSize + 4
	c.captionFor(b, r, text, Style{})
	if b.focused {
		shown, _ := mnemonic(text)
		r.Max.X = min(r.Max.X, r.Min.X+Style{}.Width(shown)+2)
		y := (r.Dy() - LineHeight) / 2
		r.Min, r.Max = r.Min.Add(image.Pt(-2, y-1)), r.Max.Add(image.Pt(0, 1-y))
		c.focusFrame(r)
	}
}

// CheckBox is on or off.
type CheckBox struct {
	click
	Text     string
	Checked  bool
	OnChange func(bool)
}

func (b *CheckBox) toggle() {
	b.Checked = !b.Checked
	if b.OnChange != nil {
		b.OnChange(b.Checked)
	}
}

func (b *CheckBox) Handle(s *Stack, e Event) bool {
	pressed, used := b.handle(s, e, true)
	if pressed {
		b.toggle()
	}
	return used
}

func (b *CheckBox) Shortcut(s *Stack, e Event) bool {
	if !e.isMnemonic(b.Text) {
		return false
	}
	s.SetFocus(b)
	b.toggle()
	return true
}

func (b *CheckBox) Draw(c *Canvas) {
	m := markRect(b.Rect)
	c.Sunken(m, White)
	if b.Checked {
		c.Line(m.Min.Add(image.Pt(3, 6)), m.Min.Add(image.Pt(5, 9)), 1.5, Black)
		c.Line(m.Min.Add(image.Pt(5, 9)), m.Min.Add(image.Pt(9, 3)), 1.5, Black)
	}
	drawMarkText(c, &b.Base, b.Text)
}

// RadioGroup has the choices of which one is on.
type RadioGroup struct {
	Buttons  []*Radio
	Index    int // -1 = none
	OnChange func(int)
}

// NewRadioGroup makes an empty group without a choice.
func NewRadioGroup() *RadioGroup { return &RadioGroup{Index: -1} }

// Add makes a button of the group.
func (g *RadioGroup) Add(r image.Rectangle, text string) *Radio {
	b := &Radio{Text: text, Group: g, index: len(g.Buttons)}
	b.Rect = r
	g.Buttons = append(g.Buttons, b)
	return b
}

// Choose switches a button on, and tells OnChange when that is a change.
func (g *RadioGroup) Choose(index int) {
	if g.Index == index {
		return
	}
	g.Index = index
	if g.OnChange != nil {
		g.OnChange(index)
	}
}

// Radio is one of the buttons of a RadioGroup.
type Radio struct {
	click
	Text  string
	Group *RadioGroup
	index int
}

// Index is the button's place in its group.
func (b *Radio) Index() int { return b.index }

// standsForGroup tells whether Tab stops here: at the chosen button, or at the first one that can be used.
func (b *Radio) standsForGroup(usable []Widget) bool {
	first := -1
	for n, other := range b.Group.Buttons {
		if slices.Contains(usable, Widget(other)) && (first < 0 || n == b.Group.Index) {
			first = n
		}
	}
	return first == b.index
}

// walk chooses the next button of the group that can be used, round at the ends.
func (b *Radio) walk(s *Stack, by int) {
	all, usable := b.Group.Buttons, s.Focusables()
	for n := range all {
		next := all[(b.index+by*(n+1)+len(all)*2)%len(all)]
		if slices.Contains(usable, Widget(next)) {
			s.SetFocus(next)
			b.Group.Choose(next.index)
			return
		}
	}
}

func (b *Radio) Handle(s *Stack, e Event) bool {
	if e.Kind == KeyDown && s.Compact == nil {
		switch e.Key {
		case KeyUp, KeyLeft:
			b.walk(s, -1)
			return true
		case KeyDownArrow, KeyRight:
			b.walk(s, 1)
			return true
		}
	}
	pressed, used := b.handle(s, e, true)
	if pressed {
		b.Group.Choose(b.index)
	}
	return used
}

func (b *Radio) Shortcut(s *Stack, e Event) bool {
	if !e.isMnemonic(b.Text) {
		return false
	}
	s.SetFocus(b)
	b.Group.Choose(b.index)
	return true
}

func (b *Radio) Draw(c *Canvas) {
	m := markRect(b.Rect)
	middle := m.Min.Add(image.Pt(boxSize/2, boxSize/2))
	c.Disc(middle, 6, White)
	c.Circle(middle, 5.5, 1, Shadow)
	if b.Group.Index == b.index {
		c.Disc(middle, 2.5, Black)
	}
	drawMarkText(c, &b.Base, b.Text)
}
