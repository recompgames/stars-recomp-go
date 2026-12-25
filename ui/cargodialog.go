package ui

import (
	"image"
	"image/color"
	"strconv"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	rowHeight     = line + 6
	captionsEnd   = 75
	valuesStart   = 81
	sideMargin    = 4
	eightChars    = 48 // the width of a number with its unit
	kilotonsValue = 875
)

// transferDialog moves cargo or ships between two things (TRANSFERDLG).
type transferDialog struct {
	*client.Transfer
	app     *App
	body    *area
	buttons []*giveButton
	kind    int // of the gauge that is dragged, -1 for none
	side    int
}

// giveButton gives to a side while it is held.
type giveButton struct {
	*arrowButton
	side, what int
}

// transfer opens the dialog; nothing happens without a transfer.
func (a *App) transfer(t *client.Transfer) {
	const dialog, shipsTitle, most = "91", 854, 1000
	if t == nil {
		return
	}
	d := a.dialog(dialog)
	if t.Ships {
		d.Title = a.Text(shipsTitle)
	}
	x := &transferDialog{Transfer: t, app: a, kind: -1}
	x.body = &area{draw: x.draw, handle: x.handle}
	x.body.Rect = d.Body()
	d.Kids = append([]widget.Widget{x.body}, d.Kids...)
	rows := x.rows()
	for _, what := range rows {
		for side := range x.Sides {
			left := d.Body().Min.X + d.Body().Dx()/2 - line - 2 + side*(line+2)
			y := x.rowY(what)
			b := &giveButton{newArrow(image.Rect(left, y, left+line+3, y+line+3), true, 2*side-1, func() {
				if amount := a.step(most); t.Ships {
					t.MoveShips(side, what, int16(amount))
				} else {
					t.Move(side, what, int32(amount))
				}
				x.enable()
			}), side, what}
			x.buttons = append(x.buttons, b)
			d.Add(b)
		}
	}
	x.enable()
	d.Default.OnClick = func() {
		a.Stack.Close(d)
		a.done(t.Accept())
	}
	d.Cancel.OnClick = func() {
		a.Stack.Close(d)
		t.Cancel()
		a.Refresh()
	}
	a.showAt(d, cargoPlace)
}

// rows lists what has a line with buttons: designs, or kinds of cargo. A packet takes only minerals.
func (x *transferDialog) rows() []int {
	switch {
	case x.Ships:
		return x.Designs()
	case x.Sides[1].Object != nil:
		return []int{0, 1, 2}
	}
	return []int{0, 1, 2, engine.CargoColonists, engine.CargoFuel}
}

func (x *transferDialog) enable() {
	for _, b := range x.buttons {
		b.Disabled = !x.CanReceive(b.side, b.what)
	}
}

// place is the frame of a side, without the room for the buttons.
func (x *transferDialog) place(side int) image.Rectangle {
	const margin = 7
	r := x.body.Rect
	middle := r.Min.X + r.Dx()/2
	r.Min.Y += sideMargin
	r.Max.Y -= sideMargin
	if side == 0 {
		r.Min.X += margin - 1
		r.Max.X = middle - margin - line
	} else {
		r.Min.X = middle + margin + line
		r.Max.X -= margin - 1
	}
	return r
}

// rowY is where the line of a design or a kind of cargo begins: fuel, all cargo, and then the kinds.
func (x *transferDialog) rowY(what int) int {
	y := x.body.Rect.Min.Y + sideMargin + 1 + line + 2 + 3
	if x.Ships {
		for n, slot := range x.Designs() {
			if slot == what {
				y += n * rowHeight
			}
		}
		return y
	}
	if what == engine.CargoFuel {
		return y
	}
	return y + (what+2)*rowHeight
}

func (x *transferDialog) gauge(side, kind int) image.Rectangle {
	r := x.place(side)
	return image.Rect(r.Min.X+sideMargin+valuesStart, x.rowY(kind), r.Max.X-sideMargin, x.rowY(kind)+line)
}

func (x *transferDialog) handle(_ *widget.Stack, e widget.Event) bool {
	switch {
	case e.Kind == widget.PointerDown && !e.Right:
		x.kind = -1
		for _, kind := range x.rows() {
			for side := range x.Sides {
				if x.CanDrag(side, kind) && e.Pos.In(x.gauge(side, kind)) {
					x.kind, x.side = kind, side
					x.pull(e.Pos)
				}
			}
		}
		return x.kind >= 0
	case e.Kind == widget.PointerMove && x.kind >= 0:
		x.pull(e.Pos)
		return true
	case e.Kind == widget.PointerUp:
		x.kind = -1
	}
	return false
}

// pull makes a gauge end where the mouse is, as far as there is cargo and room.
func (x *transferDialog) pull(at image.Point) {
	r := x.gauge(x.side, x.kind)
	capacity, _ := x.Capacity(x.side, x.kind)
	wanted := int32(int64(at.X-r.Min.X) * int64(capacity) / int64(r.Dx()-2))
	x.Move(x.side, x.kind, wanted-x.Amount(x.side, x.kind))
	x.enable()
}

func (x *transferDialog) draw(c *widget.Canvas, r image.Rectangle) {
	const space = 849
	a := x.app
	box(c, r.Min.X+r.Dx()/2, r.Min.Y, 1, r.Dy(), widget.Black)
	for side, s := range x.Sides {
		at := x.place(side)
		title := at.Inset(1)
		title.Max.Y = title.Min.Y + line + 2
		// QUIRK: the original draws the outer frame as high as the side is wide, except for ships.
		if !x.Ships {
			at.Max.Y = at.Min.Y + at.Dx()
		}
		c.Raised(at)
		c.Raised(title)
		name := ""
		switch {
		case s.Fleet != nil:
			name = a.Game.FleetName(s.Fleet.ID)
		case s.Object != nil:
			name = a.Game.ObjectName(s.Object.IDKind)
		case s.Planet.ID != client.None:
			name = a.Game.PlanetName(s.Planet.ID)
		default:
			name = a.Text(space)
		}
		c.TextIn(title, name, widget.Style{Bold: true, Align: 1})
		if x.Ships {
			x.drawShips(c, side, at)
		} else {
			x.drawCargo(c, side, at)
		}
	}
}

func (x *transferDialog) drawShips(c *widget.Canvas, side int, at image.Rectangle) {
	left := at.Max.X - eightChars - 6
	for _, slot := range x.Designs() {
		name := x.app.Game.Game.ShipDesigns[x.app.Game.Player][slot].Name
		textRight(c, left-8, x.rowY(slot), client.Text(name[:]), bold)
		boxed(c, left, left+eightChars, x.rowY(slot), strconv.Itoa(int(x.Sides[side].Fleet.ShipCount[slot])))
	}
}

// boxed writes a number into a frame.
func boxed(c *widget.Canvas, left, right, y int, s string) {
	c.Raised(image.Rect(left-2, y-1, right+2, y+line+1))
	textRight(c, right, y, s, bold)
}

func (x *transferDialog) drawCargo(c *widget.Canvas, side int, at image.Rectangle) {
	const firstCaption, packetShell, milligrams = 424, 430, 876
	a, s := x.app, x.Sides[side]
	all := x.gauge(side, -1) // all cargo, above the first kind
	captions, first := []int{engine.CargoFuel, -1, 0, 1, 2, engine.CargoColonists}, 0
	switch {
	case s.Planet != nil:
		first = 2
	case s.Object != nil:
		captions, first = captions[:5], 1
	}
	for n := first; n < len(captions); n++ {
		text := firstCaption + n
		if s.Object != nil && n == 1 {
			text = packetShell
		}
		textRight(c, at.Min.X+sideMargin+captionsEnd, x.rowY(captions[n]), a.Text(text), bold)
	}
	foreign := s.Fleet != nil && s.Fleet.Owner != a.Game.Player
	switch {
	case s.Object != nil:
		a.drawPacket(c, all, s.Object)
	case s.Fleet != nil && !foreign:
		a.drawCargo(c, all, s.Fleet)
		a.drawFuel(c, x.gauge(side, engine.CargoFuel), s.Fleet)
	}
	for _, kind := range captions[first:] {
		amount := uint32(0)
		if kind >= 0 {
			amount = uint32(x.Amount(side, kind))
		}
		r := x.gauge(side, kind)
		switch capacity, ok := x.Capacity(side, kind); {
		case kind < 0:
		case s.Planet != nil:
			boxed(c, r.Min.X, r.Min.X+eightChars+12, r.Min.Y, a.Text(kilotonsValue, amount))
		case foreign && kind == engine.CargoFuel:
			boxed(c, r.Min.X, r.Min.X+eightChars, r.Min.Y, a.Text(milligrams, amount))
		case foreign:
			boxed(c, r.Min.X, r.Min.X+eightChars, r.Min.Y, a.Text(kilotonsValue, amount))
		case ok && kind != engine.CargoFuel:
			drawGauge(c, r, []uint32{amount}, []color.RGBA{cargoColors[kind]}, capacity, a.Text(kilotonsValue, amount))
		}
	}
}
