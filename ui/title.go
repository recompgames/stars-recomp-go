package ui

import (
	"image"
	"image/color"
	"os"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// title is what the main window shows on a desktop while no game is open: a picture and four buttons (TITLEWNDPROC in
// src/app/main_window.c). The two small buttons for network games are new.
type title struct {
	app     *App
	buttons [4]*widget.Button
	network [2]*widget.Button
}

func newTitle(a *App) *title {
	const texts = 475
	t := &title{app: a}
	for n, run := range [...]func(){
		func() { a.Command(CmdNew) }, func() { a.Command(CmdOpen) }, func() { a.openRecent(0) }, func() { a.Command(CmdExit) },
	} {
		t.buttons[n] = widget.NewButton(image.Rectangle{}, a.Text(texts+n), run)
	}
	last := t.buttons[2]
	last.Disabled = true
	if files := a.Settings.RecentFiles; len(files) > 0 {
		_, err := os.Stat(files[0])
		last.Disabled = err != nil
	}
	t.network[0] = widget.NewButton(image.Rectangle{}, "&Host Network Game...", func() { a.Command(CmdNetHost) })
	t.network[1] = widget.NewButton(image.Rectangle{}, "&Join Network Game...", func() { a.Command(CmdNetJoin) })
	return t
}

// titled tells whether the title is shown.
func (m *mainScreen) titled() bool { return m.app.Game == nil && m.app.layout == layoutDesktop }

func (t *title) children() (out []widget.Widget) {
	for _, b := range append(t.buttons[:len(t.buttons):len(t.buttons)], t.network[:]...) {
		out = append(out, b)
	}
	return out
}

func (t *title) layout(size image.Point) {
	const (
		count              = len(t.buttons)
		leastWidth         = 120
		small, low         = 500, 650 // heights
		below              = 5 * line / 2
		margin, lessHeight = 4, below - 2*4
	)
	width := max(leastWidth, size.X>>3)
	if size.Y < low {
		width += width / 6
	}
	gap := (size.X - count*width) >> 2
	height := 2 * line
	if size.Y > small {
		height = 5 * line / 2
	}
	x := gap >> 1
	for n, b := range t.buttons {
		y := size.Y - below - height
		b.Rect = image.Rect(x, y, x+width, y+height)
		b.Style = widget.Style{Bold: true}
		if size.Y >= small { // the font of the system, which is larger
			b.Style.Size = titleSize
		}
		if n == 1 || n == 2 {
			t.network[n-1].Rect = image.Rect(x, size.Y-margin-lessHeight, x+width, size.Y-margin)
		}
		x += gap + width
	}
}

const titleSize = widget.TextSize * 10 / 8 // 10 point

func (t *title) draw(c *widget.Canvas, r image.Rectangle) {
	const (
		picture                      = "449"
		version                      = 551
		dataSegment, rights, letters = 35, 1012, 34
	)
	a := t.app
	c.Picture(a.Assets.Bitmaps[picture], r)
	st := widget.Style{Size: titleSize, Bold: true, Align: 1, Color: color.RGBA{255, 127, 255, 255}}
	r.Min.Y = t.buttons[0].Rect.Min.Y - 9*line/2
	r.Max.Y = r.Min.Y + 3*line/2
	c.TextIn(r, a.Text(version, 2, 60, 'i'), st)
	c.TextIn(r.Add(image.Pt(0, 3*line/2)), string(a.Assets.Data.Image.Segment(dataSegment)[rights:rights+letters]), st)
	for _, b := range t.children() {
		b.Draw(c)
	}
}
