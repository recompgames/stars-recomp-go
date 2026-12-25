package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// What the dialogs of the files, races and the host share: templates, the pages
// of a wizard, frames with a title and small arrow buttons.

// dialog makes a dialog of the original. Its Cancel button closes it.
func (a *App) dialog(id string) *widget.Dialog {
	template, err := a.Assets.Data.Image.Dialog(id)
	if err != nil {
		panic(err) // the program was checked when it was imported
	}
	d := widget.FromTemplate(template, a.Assets.Icon)
	d.Template = id
	if d.Cancel != nil {
		d.Cancel.OnClick = func() { a.Stack.Close(d) }
	}
	return d
}

func button(d *widget.Dialog, id int) *widget.Button { return widget.Find[*widget.Button](d, id) }

func check(d *widget.Dialog, id int) *widget.CheckBox { return widget.Find[*widget.CheckBox](d, id) }

func field(d *widget.Dialog, id int) *widget.TextField { return widget.Find[*widget.TextField](d, id) }

// radios is the group of radio buttons to which a control belongs.
func radios(d *widget.Dialog, id int) *widget.RadioGroup {
	return widget.Find[*widget.Radio](d, id).Group
}

// The buttons that end a page of a wizard.
const (
	pageCancel = iota
	pageBack
	pageNext
	pageFinish
)

var pageButtons = [...]int{widget.IDCancel, 1070, 1071, 1072}

// wizard is a dialog of several pages that stays at its place.
type wizard struct {
	a     *App
	place string // the key of App.showAt
	page  *widget.Dialog
}

// open shows a page in the place of the one before. leave is called with the button that ends it.
func (w *wizard) open(id, title string, leave func(button int)) *widget.Dialog {
	d := w.a.dialog(id)
	d.Title = title
	for n, id := range pageButtons {
		button(d, id).OnClick = func() { leave(n) }
	}
	return d
}

// show takes the page that is ready.
func (w *wizard) show(d *widget.Dialog) {
	w.close()
	w.page = d
	w.a.showAt(d, w.place)
}

func (w *wizard) close() {
	if w.page != nil {
		w.a.Stack.Close(w.page)
		w.page = nil
	}
}

// behind puts painted parts below the controls of a dialog.
func behind(d *widget.Dialog, w ...widget.Widget) { d.Kids = append(w, d.Kids...) }

// around is the frame of the controls from one number to another.
func around(d *widget.Dialog, title string, first, last int) *widget.GroupBox {
	r := widget.Find[*widget.Radio](d, first).Rect.Union(widget.Find[*widget.Radio](d, last).Rect)
	g := &widget.GroupBox{Text: title}
	g.Rect = r.Inset(-widget.LineHeight)
	g.Rect.Max.Y -= widget.LineHeight / 2
	return g
}

func disable(all ...widget.Widget) {
	for _, w := range all {
		w.Common().Disabled = true
	}
}

// arrowButton is a small button with an arrow, which repeats while it is held.
type arrowButton struct {
	*widget.Button
	horizontal bool
	direction  int  // -1 left or up, 1 right or down
	shaft      bool // for a horizontal arrow in a button of 19 pixels
}

func newArrow(r image.Rectangle, horizontal bool, direction int, click func()) *arrowButton {
	b := &arrowButton{Button: widget.NewButton(r, "", click), horizontal: horizontal, direction: direction}
	b.Repeat, b.LeaveEnter = true, true
	return b
}

func (b *arrowButton) Draw(c *widget.Canvas) {
	b.Button.Draw(c)
	if !b.Disabled {
		b.arrow(c, b.Rect, widget.Black)
		return
	}
	b.arrow(c, b.Rect, widget.Light)
	b.arrow(c, b.Rect.Sub(image.Pt(1, 1)), widget.Shadow)
}

// arrow draws the head alone, or a head of seven pixels with a shaft (draw_button in src/ui/draw.c).
func (b *arrowButton) arrow(c *widget.Canvas, r image.Rectangle, col color.Color) {
	if !b.shaft {
		c.Arrow(r, b.horizontal, b.direction, col)
		return
	}
	const size, head = 7, 4
	at := r.Min.Add(image.Pt(6, 7))
	shaft := image.Rect(head, 2, size+1, size-2)
	if b.direction > 0 {
		shaft = shaft.Sub(image.Pt(head, 0))
	}
	c.Fill(shaft.Add(at), col)
	for n := range head {
		x := head - 1 - n
		if b.direction > 0 {
			x = head + n
		}
		c.Fill(image.Rect(x, n, x+1, size-n).Add(at), col)
	}
}

// upDown are two arrow buttons, one above the other, that change a number.
func upDown(at image.Point, change func(by int)) [2]*arrowButton {
	const width, height = 15, 9
	up := image.Rect(at.X, at.Y, at.X+width, at.Y+height)
	return [2]*arrowButton{newArrow(up, false, -1, func() { change(1) }), newArrow(up.Add(image.Pt(0, height)), false, 1, func() { change(-1) })}
}

// clock is a part of a dialog that does something again and again as long as the dialog is there.
type clock struct {
	widget.Base
	every time.Duration
	next  time.Time
	run   func()
}

func (c *clock) Draw(*widget.Canvas) {}

func (c *clock) Tick(*widget.Stack) {
	if now := time.Now(); now.After(c.next) {
		c.next = now.Add(c.every)
		c.run()
	}
}

// sayFile shows a message about a file.
func (a *App) sayFile(text int, name string) {
	widget.Message(a.Stack, "Stars!", a.fileText(text, name), []string{"OK"}, nil)
}

// fileText puts the name of a file into a text of the game.
func (a *App) fileText(text int, name string) string {
	return strings.NewReplacer(`\w`, name, `\r`, name, `\h`, name, `\f`, name, `\t`, name, `\y`, name).Replace(a.Assets.Text(text))
}

// sayError shows what this program says itself, for instance about the disk.
func (a *App) sayError(err error) {
	widget.Message(a.Stack, "Stars!", inWords(err), []string{"OK"}, nil)
}
