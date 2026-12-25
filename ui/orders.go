package ui

import (
	"image"
	"image/color"
	"slices"
	"unicode"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	line        = widget.LineHeight
	comboHeight = 21
	columnStep  = 198
	tileLeft    = 4
	tileWidth   = 190
	tileGap     = 4
	tileMargin  = 4
	titleButton = 17
	buttonGap   = 8
	tileButton  = line/2 + line // the height of a button

	noneText      = 605
	countOfText   = 733
	gaugeWarpText = 856
	planetSheet   = "112" // pictures of planets, 64 pixels wide
)

// orderCommands is for the panes and dialogs of planets and fleets: it sets
// a.commandPane and handles CmdProduction and CmdRename.
func orderCommands(a *App) {
	p := newCommandPane(a)
	a.commandPane = p
	a.handle(CmdProduction, handler{
		run:     func() { a.editProduction() },
		enabled: func() bool { return a.Game != nil && a.Game.HasPlanet() },
	})
	a.handle(CmdRename, handler{
		run:     func() { a.renameFleet() },
		enabled: func() bool { return a.Game != nil && a.Game.HasFleet() },
	})
}

// tile is a part of the pane of the commanded thing that can be closed and moved to another place.
type tile struct {
	letter       rune
	second, open bool // in the second column; shows more than its title
	height       int
	saved        int // the height that it needs less in a small layout
	title        func() string
	kids         []widget.Widget
	layout       func(r image.Rectangle) // gives the kids their places in the tile below the title
	draw         func(c *widget.Canvas, r image.Rectangle)
	over         func(c *widget.Canvas, r image.Rectangle)    // above the kids; may be nil, as draw and click
	click        func(e widget.Event, r image.Rectangle) bool // a click beside the kids

	rect image.Rectangle
}

func (t *tile) inside() image.Rectangle {
	return image.Rect(t.rect.Min.X+tileMargin, t.rect.Min.Y+line+4, t.rect.Max.X-tileMargin, t.rect.Max.Y)
}

// commandPane shows the commanded planet or fleet in tiles.
type commandPane struct {
	widget.Base
	app           *App
	planet, fleet []*tile
	other         client.Thing // chosen in the list of the fleets here

	drag  func(at image.Point) // follows the mouse until its button is up
	drop  func(at image.Point)
	frame image.Rectangle // the outline of a tile that is moved
	// pulled is the fuel that is moved with the gauge of the other fleet: from that to the commanded one
	pulled *client.Transfer
	// asking is set while click only has to tell which pointer there is in a place: it goes to pointer
	asking  bool
	pointer string
}

func newCommandPane(a *App) *commandPane {
	p := &commandPane{app: a}
	p.planet = []*tile{p.pictureTile(), p.mineralsTile(), p.statusTile(), p.othersTile(false), p.productionTile(), p.starbaseTile()}
	p.fleet = []*tile{p.pictureTile(), p.locationTile(), p.waypointTile(), p.taskTile(), p.cargoTile(), p.compositionTile(), p.othersTile(true)}
	return p
}

func (p *commandPane) compact() bool { return p.app.Settings.Layout == 2 }

// smaller is a distance that is less in a small layout.
func (p *commandPane) smaller(normal, small int) int {
	if p.compact() {
		return small
	}
	return normal
}

// tiles are those of the commanded thing in their order: the first column, then the second one.
func (p *commandPane) tiles() []*tile {
	switch c := p.app.Game; {
	case c == nil:
		return nil
	case c.HasFleet():
		return p.fleet
	case c.HasPlanet():
		return p.planet
	}
	return nil
}

func (p *commandPane) Children() (kids []widget.Widget) {
	for _, t := range p.tiles() {
		if t.open {
			kids = append(kids, t.kids...)
		}
	}
	return kids
}

func (p *commandPane) layout(r image.Rectangle) {
	p.Rect = r
	arrangeTiles(p.planet, p.app.Settings.PlanetTiles)
	arrangeTiles(p.fleet, p.app.Settings.ShipTiles)
	p.stack()
}

// stack gives the tiles their places from top to bottom.
func (p *commandPane) stack() {
	tops := [2]int{tileGap, tileGap}
	for _, t := range p.tiles() {
		column, height := 0, line+3
		if t.second && p.app.layout != layoutPhone {
			column = 1
		}
		if t.open {
			height = t.height - p.smaller(0, t.saved)
		}
		at := p.Rect.Min.Add(image.Pt(column*columnStep+tileLeft, tops[column]))
		t.rect = image.Rectangle{Min: at, Max: at.Add(image.Pt(tileWidth, height))}
		tops[column] += height + tileGap
		if t.open {
			t.layout(t.inside())
		}
	}
}

func (p *commandPane) refresh() { p.stack() }

// arrangeTiles puts tiles in the order of the settings: a letter for each, a capital when it is open; a star begins
// the second column. Tiles that are not named follow.
func arrangeTiles(tiles []*tile, order string) {
	placed, second := 0, false
	for _, letter := range order {
		if letter == '*' {
			second = true
			continue
		}
		n := slices.IndexFunc(tiles[placed:], func(t *tile) bool { return t.letter == unicode.ToUpper(letter) })
		if n < 0 {
			continue
		}
		t := tiles[placed+n]
		copy(tiles[placed+1:], tiles[placed:placed+n])
		t.second, t.open = second, unicode.IsUpper(letter)
		tiles[placed] = t
		placed++
	}
	for _, t := range tiles[placed:] {
		t.second = t.second || second
		second = t.second
	}
}

func tileOrder(tiles []*tile) (order string) {
	second := false
	for _, t := range tiles {
		if t.second && !second {
			order, second = order+"*", true
		}
		letter := t.letter
		if !t.open {
			letter = unicode.ToLower(letter)
		}
		order += string(letter)
	}
	return order
}

func (p *commandPane) Draw(c *widget.Canvas) {
	p.stack() // what is shown may have changed without a call of refresh
	c = c.Clip(p.Rect)
	c.Fill(p.Rect, widget.Face)
	g := p.app.Game
	if g != nil && p.tiles() == nil && g.Me().IsOut() {
		const deceased = 783
		diagonal(c, p.Rect, p.app.Text(deceased), widget.Black)
	}
	for _, t := range p.tiles() {
		c.Raised(t.rect)
		title := image.Rect(t.rect.Min.X+1, t.rect.Min.Y+1, t.rect.Max.X-1, t.rect.Min.Y+line+3)
		c.Raised(title)
		c.TextIn(title, t.title(), widget.Style{Bold: true, Align: 1})
		button := image.Rect(t.rect.Max.X-titleButton, title.Min.Y, t.rect.Max.X-1, title.Max.Y)
		box(c, button.Min.X-1, button.Min.Y, 1, button.Dy(), widget.Shadow)
		direction := 1
		if t.open {
			direction = -1
		}
		c.Arrow(button, false, direction, widget.Black)
		if !t.open {
			continue
		}
		if t.draw != nil {
			t.draw(c, t.inside())
		}
		for _, w := range t.kids {
			if !w.Common().Hidden {
				w.Draw(c)
			}
		}
		if t.over != nil {
			t.over(c, t.inside())
		}
	}
	if !p.frame.Empty() {
		c.Frame(p.frame, widget.Black, widget.Black)
	}
}

func (p *commandPane) Handle(_ *widget.Stack, e widget.Event) bool {
	switch e.Kind {
	case widget.PointerDown:
		p.drag, p.drop = nil, nil
		for _, t := range p.tiles() {
			if !e.Pos.In(t.rect) {
				continue
			}
			if e.Pos.Y < t.rect.Min.Y+line+4 && !e.Right {
				p.pressTitle(t, e.Pos)
				return true
			}
			return t.open && t.click != nil && t.click(e, t.inside())
		}
	case widget.PointerMove:
		if p.drag != nil {
			p.drag(e.Pos)
			return true
		}
	case widget.PointerUp:
		if drop := p.drop; drop != nil {
			p.drag, p.drop = nil, nil
			drop(e.Pos)
			return true
		}
	}
	return false
}

// explain opens the pop-up about something, act does something else; or they give the pointer for that.
func (p *commandPane) explain(s subject, at image.Point) {
	if p.asking {
		p.pointer = "264"
		return
	}
	p.app.explain(s, at)
}

func (p *commandPane) act(run func()) {
	if p.asking {
		p.pointer = "265"
		return
	}
	run()
}

// cursor is the pointer in a place.
func (p *commandPane) cursor(at image.Point) string {
	p.asking, p.pointer = true, ""
	defer func() { p.asking = false }()
	for _, t := range p.tiles() {
		if t.open && t.click != nil && at.In(t.rect) && at.Y >= t.rect.Min.Y+line+4 {
			t.click(widget.Event{Pos: at}, t.inside())
		}
	}
	return p.pointer
}

// pressTitle opens or closes a tile with the button at its right end, or lets it follow the mouse.
func (p *commandPane) pressTitle(t *tile, from image.Point) {
	if from.X >= t.rect.Max.X-titleButton {
		p.drop = func(at image.Point) {
			if at.X >= t.rect.Max.X-titleButton && at.In(t.rect) && at.Y < t.rect.Min.Y+line+4 {
				t.open = !t.open
				p.tilesChanged()
			}
		}
		return
	}
	p.drag = func(at image.Point) { p.frame = t.rect.Add(at.Sub(from)) }
	p.drop = func(at image.Point) {
		to := t.rect.Min.Add(t.rect.Max).Div(2).Add(at.Sub(from)).Sub(p.Rect.Min)
		p.frame = image.Rectangle{}
		if at != from {
			p.moveTile(t, to)
		}
	}
}

// moveTile puts a tile before the first one of a column whose middle is lower.
func (p *commandPane) moveTile(t *tile, middle image.Point) {
	tiles, second := p.tiles(), middle.X >= columnStep
	to := slices.IndexFunc(tiles, func(o *tile) bool {
		y := (o.rect.Min.Y+o.rect.Max.Y)/2 - p.Rect.Min.Y
		return o.second && !second || o.second == second && y > middle.Y
	})
	if to < 0 {
		to = len(tiles)
	}
	from := slices.Index(tiles, t)
	if to > from {
		to--
	}
	t.second = second
	copy(tiles, slices.Insert(slices.Delete(slices.Clone(tiles), from, from+1), to, t))
	p.tilesChanged()
}

func (p *commandPane) tilesChanged() {
	p.app.Settings.PlanetTiles, p.app.Settings.ShipTiles = tileOrder(p.planet), tileOrder(p.fleet)
	p.stack()
	p.app.SaveSettings()
}

// value writes a caption and a value at the right end of a line of a tile.
func value(c *widget.Canvas, r image.Rectangle, y int, caption, s string, col color.Color) {
	c.Text(image.Pt(r.Min.X, y), caption, bold)
	textRight(c, r.Max.X, y, s, widget.Style{Color: col})
}

// divide draws a line across a tile.
func divide(c *widget.Canvas, r image.Rectangle, y int) {
	box(c, r.Min.X-tileMargin, y, r.Dx()+2*tileMargin, 1, widget.Shadow)
}

// thirds gives three buttons their places beside each other.
func thirds(r image.Rectangle, y int, buttons ...*widget.Button) {
	width := (r.Dx() - 2*buttonGap) / 3
	for n, b := range buttons {
		x := r.Min.X + n*(width+buttonGap)
		b.Rect = image.Rect(x, y, x+width, y+tileButton)
	}
}

// inLine tells which line of a tile, from a height on, the mouse is on; -1 for none.
func inLine(e widget.Event, y, lines int) int {
	if e.Pos.Y < y || e.Pos.Y >= y+lines*line {
		return -1
	}
	return (e.Pos.Y - y) / line
}

// step is how much a click moves: 1, with Shift 10, with Ctrl 100, with both most.
func (a *App) step(most int) int {
	switch e := a.mouse; {
	case e.Shift && e.Ctrl:
		return most
	case e.Ctrl:
		return 100
	case e.Shift:
		return 10
	}
	return 1
}

// pullGauge lets a value follow the mouse over a gauge with a border of a pixel. It starts with the value that is shown
// (run_drag).
func (p *commandPane) pullGauge(e widget.Event, r image.Rectangle, shown, total, least, most int, set, done func(int)) {
	if p.asking {
		p.pointer = "265"
		return
	}
	most, least = min(most, total), max(least, 0)
	width := r.Dx() - 2
	half := width / (total + 1) / 2
	p.drag = func(at image.Point) {
		v := max(least, min(most, (at.X-r.Min.X+half)*total/width))
		if v != shown {
			shown = v
			set(v)
		}
	}
	p.drop = func(image.Point) { done(shown) }
	p.drag(e.Pos)
}

// ---- tiles that planets and fleets share

func (p *commandPane) button(text int, run func()) *widget.Button {
	return widget.NewButton(image.Rectangle{}, p.app.Text(text), run)
}

func (p *commandPane) pictureTile() *tile {
	const (
		prev, next, rename      = 415, 416, 417
		margin, edge, fromLeft  = 12, 70, 95
		firstPicture, pictures  = 8, 28
		inRow, height, smallest = 7, line + 85, 10
		phoneGap                = 7
	)
	a := p.app
	step := func(forward bool) { a.main().neighbour(forward, a.mouse.Shift) }
	buttons := []*widget.Button{p.button(prev, func() { step(false) }), p.button(next, func() { step(true) }), p.button(rename, func() { a.Command(CmdRename) })}
	return &tile{
		letter: 'A', open: true, height: height, saved: smallest,
		title: func() string {
			if a.Game.HasFleet() {
				return a.Game.FleetName(a.Game.ID)
			}
			return a.Game.PlanetName(a.Game.ID)
		},
		kids: []widget.Widget{buttons[0], buttons[1], buttons[2]},
		layout: func(r image.Rectangle) {
			x, y, h := r.Min.X+margin-tileMargin+fromLeft, r.Min.Y+p.smaller(2, 0), tileButton-p.smaller(0, 2)
			for _, b := range buttons {
				b.Rect = image.Rect(x, y, r.Max.X-margin+tileMargin, y+h)
				y += h + p.smaller(3, 2)
				if a.layout == layoutPhone { // three fingers' breadths, so that the pane needs not be wider than the screen
					y += phoneGap
				}
			}
			buttons[2].Hidden = !a.Game.HasFleet()
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			at := image.Pt(r.Min.X+margin-tileMargin, r.Min.Y+p.smaller(6, 2))
			if a.Game.HasFleet() {
				fleetFrame(c, at)
				a.drawFleet(c, at.Add(image.Pt(2, 2)), &a.Game.Fleet, false)
				return
			}
			frame := image.Rectangle{Min: at, Max: at.Add(image.Pt(edge, edge))}
			c.Frame(frame, widget.Shadow, widget.Light)
			c.Frame(frame.Inset(1), widget.Shadow, widget.Light)
			c.Fill(frame.Inset(2), widget.Black)
			at = at.Add(image.Pt(3, 3))
			n := (int(a.Game.ID) + firstPicture) % pictures
			a.Assets.part(c, planetSheet, square(pictureSize, n%inRow, n/inRow), at)
		},
	}
}

// fleetFrame is the frame around the picture of a fleet, 68 pixels wide (draw_picture_frame).
func fleetFrame(c *widget.Canvas, at image.Point) {
	const edge, inner = 68, 66
	box(c, at.X, at.Y, edge, 2, widget.Shadow)
	box(c, at.X, at.Y, 2, edge, widget.Shadow)
	box(c, at.X+2, at.Y+inner, inner, 1, widget.Light) // QUIRK: there is no second line below it
	box(c, at.X+inner, at.Y+2, 1, inner-2, widget.Light)
	box(c, at.X+inner+1, at.Y+1, 1, inner-1, widget.Light)
}

// othersTile lists the fleets in the orbit of a planet, or the other ones where a fleet is.
func (p *commandPane) othersTile(ofFleet bool) *tile {
	const (
		cargo, goTo, merge   = 411, 412, 413
		inOrbit, others      = 807, 808
		cargoText, fuelText  = 728, 729
		fullyKnown, rowsHigh = 7, line + 4
	)
	a := p.app
	fuel, hold := image.Rectangle{}, image.Rectangle{}
	things := &widget.DropDown{Index: -1}
	picked := func() (f *engine.Fleet, o *engine.MapObject) {
		if p.other.Kind == client.NearFleets {
			return a.Game.Game.FleetByID(p.other.ID), nil
		}
		return nil, a.Game.Game.MapObjectByID(p.other.ID)
	}
	transfer := func() {
		if things.Index >= 0 {
			a.transfer(a.Game.OpenTransferWith(p.other))
		}
	}
	buttons := []*widget.Button{
		p.button(goTo, func() { a.main().show(engine.ObjectFleet, p.other.ID) }),
		p.button(merge, func() { a.transfer(a.Game.OpenShips(a.Game.ID, p.other.ID)) }),
		p.button(cargo, transfer),
	}
	things.OnChange = func(n int) {
		p.other = a.Game.ThingsHere()[n]
		p.refresh()
	}
	things.RowStyle = func(n int) widget.Style { // those of others are red
		if here := a.Game.ThingsHere(); n < len(here) && here[n].Kind == client.NearFleets && here[n].ID>>9 != a.Game.Player {
			return widget.Style{Color: red}
		}
		return widget.Style{}
	}
	t := &tile{letter: 'F', second: true, open: true, height: 6*line + 22, saved: 2 * rowsHigh, kids: []widget.Widget{things, buttons[0], buttons[1], buttons[2]}}
	if ofFleet {
		t.letter = 'I'
	}
	t.title = func() string {
		if ofFleet {
			return a.Text(others)
		}
		return a.Text(inOrbit)
	}
	t.layout = func(r image.Rectangle) {
		here := a.Game.ThingsHere()
		things.Rows, things.Index = nil, slices.Index(here, p.other)
		for _, o := range here {
			things.Rows = append(things.Rows, a.Game.ThingName(o))
		}
		if things.Index < 0 {
			p.other = client.Thing{ID: client.None}
			if len(here) > 0 {
				things.Index, p.other = 0, here[0]
			}
		}
		y := r.Min.Y + 2
		things.Rect = image.Rect(r.Min.X, y, r.Max.X, y+comboHeight)
		y += comboHeight + 3
		f, o := picked()
		left := r.Min.X + bold.Width(a.Text(cargoText))
		fuel, hold = image.Rectangle{}, image.Rectangle{}
		if !p.compact() {
			if f != nil && f.Version == fullyKnown {
				fuel = image.Rect(left, y, r.Max.X, y+line)
				hold = fuel.Add(image.Pt(0, rowsHigh))
			} else if o != nil {
				hold = image.Rect(left, y, r.Max.X, y+line)
			}
			y += 2 * rowsHigh
		}
		thirds(r, y, buttons...)
		own := f != nil && f.Owner == a.Game.Player
		buttons[0].Disabled, buttons[1].Disabled, buttons[2].Disabled = !own, !own, things.Index < 0
		buttons[1].Hidden = !ofFleet
	}
	t.draw = func(c *widget.Canvas, r image.Rectangle) {
		f, o := picked()
		if !fuel.Empty() {
			c.Text(image.Pt(r.Min.X, fuel.Min.Y), a.Text(fuelText), bold)
			if p.pulled != nil {
				a.drawFuel(c, fuel, p.pulled.Sides[0].Fleet)
			} else {
				a.drawFuel(c, fuel, f)
			}
		}
		if hold.Empty() {
			return
		}
		c.Text(image.Pt(r.Min.X, hold.Min.Y), a.Text(cargoText), bold)
		if f != nil {
			a.drawCargo(c, hold, f)
		} else {
			a.drawPacket(c, hold, o)
		}
	}
	t.click = func(e widget.Event, _ image.Rectangle) bool {
		switch f, _ := picked(); {
		case e.Right:
		case e.Pos.In(hold):
			p.act(transfer)
		case e.Pos.In(fuel) && ofFleet && f.Owner == a.Game.Player:
			p.act(func() { p.pullFuel(e, fuel) })
		}
		return true
	}
	return t
}

// pullFuel moves fuel between the commanded fleet and the chosen one with the gauge of that.
func (p *commandPane) pullFuel(e widget.Event, r image.Rectangle) {
	c := p.app.Game
	tr := c.OpenTransfer(engine.ObjectFleet, p.other.ID, engine.ObjectFleet, c.ID)
	here, there := tr.Amount(0, engine.CargoFuel), tr.Amount(1, engine.CargoFuel)
	total, _ := tr.Capacity(0, engine.CargoFuel)
	room, _ := tr.Capacity(1, engine.CargoFuel)
	p.pulled = tr
	p.pullGauge(e, r, int(here), int(total), int(here+there-room), int(here+there), func(v int) {
		tr.Move(0, engine.CargoFuel, int32(v)-tr.Amount(0, engine.CargoFuel))
	}, func(int) {
		p.pulled = nil
		p.app.done(tr.Accept())
	})
}

// done shows the game after an order, or what went wrong.
func (a *App) done(err error) {
	if err != nil {
		widget.Message(a.Stack, "Stars!", err.Error(), []string{"OK"}, nil)
	}
	a.Refresh()
}

// drawPacket shows the minerals of a packet or salvage in a gauge.
func (a *App) drawPacket(c *widget.Canvas, r image.Rectangle, o *engine.MapObject) {
	const ofCargo, unit = 858, 10
	total, sum := int32(*o.PacketSize()&engine.PacketSizeMask)*unit, uint32(0)
	amounts := make([]uint32, engine.Minerals)
	for n := range amounts {
		amounts[n] = uint32(o.Mineral(n))
		sum += amounts[n]
	}
	drawGauge(c, r, amounts, cargoColors[:3], total, a.Text(ofCargo, sum, total))
}
