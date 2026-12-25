package widget

import (
	"image"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

const (
	titleHeight = 20
	dialogEdge  = 3
)

// Dialog is a window above the others. Its widgets lie in Body.
type Dialog struct {
	Panel
	Title string
	// Template is the number of the original's dialog, for who asks which one is open.
	Template string
	// Default is pressed by Enter, Cancel by Escape, unless the focused widget uses the key.
	Default, Cancel *Button
	// OnEscape is for dialogs without a Cancel button. Without both, Escape does nothing.
	OnEscape func()

	moving bool
	from   image.Point
}

// NewDialog makes a dialog with room for size. Place its widgets relative to Body().Min.
func NewDialog(title string, size image.Point) *Dialog {
	d := &Dialog{Title: title}
	d.Rect = image.Rectangle{Max: size.Add(image.Pt(2*dialogEdge, titleHeight+2*dialogEdge))}
	return d
}

// Body is the room for the widgets.
func (d *Dialog) Body() image.Rectangle {
	r := d.Rect.Inset(dialogEdge)
	r.Min.Y += titleHeight
	return r
}

// Show puts the dialog in the middle of the screen, above everything, with the
// focus on its first widget.
func (d *Dialog) Show(s *Stack) {
	d.center(s.Size)
	s.Push(d)
	if s.Focused() == nil {
		s.Next()
	}
}

func (d *Dialog) center(screen image.Point) {
	at := screen.Sub(d.Rect.Size()).Div(2)
	at.X, at.Y = max(0, at.X), max(0, at.Y)
	Move(d, at.Sub(d.Rect.Min))
}

// hasDefault tells whether Enter presses a button of the dialog.
func (d *Dialog) hasDefault() bool { return d.Default != nil && !d.Default.Hidden }

func (s *Stack) isRemote() bool { return s.Compact != nil && s.Compact.Remote }

// enterIsDefault tells whether Enter belongs to the default button of the window at the top. With a remote control it is
// the key that presses what has the focus.
func (s *Stack) enterIsDefault() bool {
	d, ok := s.Top().(*Dialog)
	return ok && d.hasDefault() && !s.isRemote()
}

func (d *Dialog) Handle(s *Stack, e Event) bool {
	// how far a dialog that is larger than the screen may go up and left
	most := s.Size.Sub(d.Rect.Size())
	large := most.X < 0 || most.Y < 0
	switch e.Kind {
	case PointerDown:
		d.moving, d.from = e.Pos.Y < d.Body().Min.Y || large, e.Pos // the title may be outside
		return true
	case PointerMove:
		if !d.moving {
			return false
		}
		by := e.Pos.Sub(d.from)
		if large { // any part of it can be brought onto the screen
			at := d.Rect.Min.Add(by)
			at.X = max(min(0, most.X), min(at.X, max(0, most.X)))
			at.Y = max(min(0, most.Y), min(at.Y, max(0, most.Y)))
			Move(d, at.Sub(d.Rect.Min))
			d.from = e.Pos
			return true
		}
		// the title stays on the screen
		title := d.Rect.Add(by)
		if title.Min.Y < 0 || title.Min.Y > s.Size.Y-titleHeight || title.Max.X < 40 || title.Min.X > s.Size.X-40 {
			return true
		}
		Move(d, by)
		d.from = e.Pos
		return true
	case PointerUp:
		d.moving = false
		return true
	case KeyDown:
		switch {
		case e.Key == KeyEnter && d.hasDefault():
			d.Default.Click()
		case e.Key == KeyEscape && d.Cancel != nil && !d.Cancel.Hidden:
			d.Cancel.Click()
		case e.Key == KeyEscape && d.OnEscape != nil:
			d.OnEscape()
		default:
			return false
		}
		return true
	}
	return false
}

func (d *Dialog) Draw(c *Canvas) {
	c.Raised(d.Rect)
	title := d.Rect.Inset(dialogEdge)
	title.Max.Y = title.Min.Y + titleHeight - 1
	c.Fill(title, Selection)
	c.TextIn(title, d.Title, Style{Bold: true, Color: White, Align: 1})
	d.Panel.Draw(c)
}

// Find returns the widget with a control number of the original inside w, or
// the zero value when there is none of that type.
func Find[T Widget](w Widget, id int) T {
	var none T
	if found, ok := w.(T); ok && w.Common().ID == id {
		return found
	}
	for _, c := range children(w) {
		if found := Find[T](c, id); Widget(found) != Widget(none) {
			return found
		}
	}
	return none
}

// The numbers of the buttons that every dialog of the original shares.
const (
	IDOK     = 1
	IDCancel = 2
	NoID     = 0xffff // of controls that the program does not address
)

// Units turns a rectangle in dialog units into logical pixels, for the
// original's font: 4 units are 6 pixels across, 8 are 13 down.
func Units(x, y, width, height int) image.Rectangle {
	across, down := func(v int) int { return (v*6 + 2) / 4 }, func(v int) int { return (v*13 + 4) / 8 }
	return image.Rect(across(x), down(y), across(x)+across(width), down(y)+down(height))
}

// FromTemplate builds a dialog of the original. The program's own additions
// (painted areas, controls made while it runs) are not in the template: Add
// them at Units(…).Add(d.Body().Min). Find gives the controls by number.
//
// Default and Cancel are the buttons with these roles; nothing closes the dialog
// by itself. Help buttons are left out. picture gives the icon that a control
// names; it may be nil.
func FromTemplate(t gamedata.DialogTemplate, picture func(name string) *ebiten.Image) *Dialog {
	const (
		visible, disabled, group = 0x10000000, 0x08000000, 0x00020000
		password, readOnly       = 0x20, 0x800
		wholeHeight              = 0x100
	)
	d := NewDialog(t.Caption, Units(0, 0, int(t.Width), int(t.Height)).Size())
	origin := d.Body().Min
	radios := NewRadioGroup()
	for _, ctl := range t.Controls {
		text := ctl.Text
		if ctl.Class == "BUTTON" && strings.ReplaceAll(text, "&", "") == "Help" {
			continue
		}
		if ctl.Style&group != 0 {
			radios = NewRadioGroup()
		}
		r := Units(int(ctl.X), int(ctl.Y), int(ctl.Width), int(ctl.Height)).Add(origin)
		var w Widget
		switch ctl.Class {
		case "BUTTON":
			switch kind := ctl.Style & 15; kind {
			case 2, 3, 5, 6:
				w = &CheckBox{Text: text}
			case 4, 9:
				w = radios.Add(r, text)
			case 7:
				w = &GroupBox{Text: text}
			default:
				b := NewButton(r, text, nil)
				if kind == 1 || ctl.ID == IDOK && d.Default == nil {
					d.Default = b
				}
				if ctl.ID == IDCancel {
					d.Cancel = b
				}
				w = b
			}
		case "EDIT":
			w = &TextField{Password: ctl.Style&password != 0, ReadOnly: ctl.Style&readOnly != 0, Multiline: ctl.Style&4 != 0}
		case "LISTBOX":
			l := NewList(r)
			if ctl.Style&wholeHeight == 0 { // Windows makes such a list end with a whole row
				r.Max.Y = r.Min.Y + l.Visible()*l.rowHeight() + 2
			}
			w = l
		case "COMBOBOX":
			// the template has the height of the open list
			r.Max.Y = r.Min.Y + 21
			w = NewDropDown(r)
		case "SCROLLBAR":
			w = &ScrollBar{Horizontal: ctl.Style&1 == 0}
		case "STATIC":
			switch kind := ctl.Style & 31; {
			case kind == 3:
				p := &Picture{}
				if picture != nil {
					p.Image = picture(strings.ToUpper(text))
				}
				if p.Image != nil { // an icon is always shown in its own size
					r.Max = r.Min.Add(p.Image.Bounds().Size())
				}
				w = p
			case kind <= 2:
				w = &Label{Text: text, Style: Style{Align: int(kind)}}
			default:
				w = &Label{Text: text}
			}
		default:
			w = &Panel{}
		}
		b := w.Common()
		b.Rect, b.ID = r, int(ctl.ID)
		// the original parks a control that it does not need below the dialog
		b.Hidden = ctl.Style&visible == 0 || !r.Overlaps(d.Rect)
		b.Disabled = ctl.Style&disabled != 0
		d.Add(w)
	}
	return d
}

// Message shows a text with buttons and calls done, which may be nil, with the
// number of the one that was pressed. Enter is the first button, Escape the last.
func Message(s *Stack, title, text string, buttons []string, done func(int)) *Dialog {
	const buttonWidth, gap, margin = 75, 8, 12
	width := max(260, min(420, Style{}.Width(text)+1), len(buttons)*(buttonWidth+gap)-gap)
	lines := len(Style{}.Wrap(text, width))
	d := NewDialog(title, image.Pt(width+2*margin, lines*LineHeight+3*margin+23))
	body := d.Body().Inset(margin)
	// the text is not ours: an "&" in it is an "&"
	label := &Label{Text: strings.ReplaceAll(text, "&", "&&")}
	label.Rect = image.Rect(body.Min.X, body.Min.Y, body.Max.X, body.Min.Y+lines*LineHeight)
	d.Add(label)
	x := body.Min.X + (width-len(buttons)*(buttonWidth+gap)+gap)/2
	for n, name := range buttons {
		b := NewButton(image.Rect(x, body.Max.Y-23, x+buttonWidth, body.Max.Y), name, func() {
			s.Close(d)
			if done != nil {
				done(n)
			}
		})
		if n == 0 {
			d.Default = b
		}
		d.Cancel = b
		d.Add(b)
		x += buttonWidth + gap
	}
	d.Show(s)
	return d
}
