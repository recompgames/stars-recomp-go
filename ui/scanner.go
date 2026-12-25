package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	statusHeight = (widget.LineHeight + 12) * 2
	mapOrigin    = 1000 // the map lies between this and this plus its size
	flashTicks   = 9    // of 1/60 s
)

// scanner is the star map with its scroll bars and the two lines below it.
type scanner struct {
	widget.Base
	app          *App
	across, down *widget.ScrollBar
	sprites      *sprites
	fields       [3]*ebiten.Image // the hatching of the kinds of minefields

	// aim is set while the next click on a planet is the target of the mass
	// driver or of the new ships; the planet pane has the buttons for it.
	aim aimMode

	drag    dragMode
	found   client.Hit   // of the thing where the drag began
	hit     client.Hit   // of the thing at the mouse during a drag
	at      engine.Point // where the mouse is during a drag, on the map
	from    engine.Point // where a distance is measured from
	pressed image.Point  // where the drag began, in the window
	flashes int          // ticks for which the cross is shown
	mouse   widget.Event // where it is, for the cursor
	panned  image.Point  // by a finger, less than a step
}

type aimMode int

const (
	aimNothing aimMode = iota
	aimDriver
	aimRoute
)

type dragMode int

const (
	dragNothing      dragMode = iota
	dragWaiting               // on a waypoint, before the mouse has left it
	dragWaypoint              // which follows the mouse
	measureWaiting            // for the first move
	measureDistances          // from a place to the mouse
)

func newScanner(a *App) *scanner {
	s := &scanner{app: a, across: &widget.ScrollBar{Horizontal: true}, down: &widget.ScrollBar{}, sprites: newSprites(a.Assets)}
	for n := range s.fields {
		pattern, err := a.Assets.Data.Image.Bitmap(fmt.Sprint(460 + n))
		if err != nil {
			panic(err) // NewAssets has read it
		}
		img := image.NewRGBA(pattern.Bounds())
		for y := range 8 {
			for x := range 8 {
				if isBlack(pattern.At(x, y)) {
					img.Set(x, y, widget.White)
				}
			}
		}
		s.fields[n] = ebiten.NewImageFromImage(img)
	}
	return s
}

func (s *scanner) Children() []widget.Widget { return []widget.Widget{s.across, s.down} }

// barSize is the width of the scroll bars, which a compact screen does not have.
func (s *scanner) barSize() int {
	if s.app.layout != layoutDesktop {
		return 0
	}
	return widget.BarSize
}

// view is the part of the window with the map.
func (s *scanner) view() image.Rectangle {
	return image.Rect(s.Rect.Min.X, s.Rect.Min.Y, s.Rect.Max.X-s.barSize(), s.Rect.Max.Y-s.barSize()-statusHeight)
}

func (s *scanner) layout(r image.Rectangle) {
	middle := engine.Point{}
	if s.app.Game != nil && !s.Rect.Empty() {
		middle = s.middle()
	}
	s.Rect = r
	s.across.Rect = image.Rect(r.Min.X, r.Max.Y-widget.BarSize, r.Max.X-widget.BarSize, r.Max.Y)
	s.down.Rect = image.Rect(r.Max.X-widget.BarSize, r.Min.Y, r.Max.X, r.Max.Y-widget.BarSize)
	noBars := s.app.Game == nil || s.barSize() == 0
	s.across.Hidden, s.down.Hidden = noBars, noBars
	if s.app.Game != nil {
		s.setRange()
		if middle.X != 0 {
			s.across.Value, s.down.Value = min(s.across.Value, s.across.Max), min(s.down.Value, s.down.Max)
		}
	}
}

func (s *scanner) refresh() {}

// ---- places of the map and of the window

// size is the length of the map, extent that with its margins.
func (s *scanner) size() int   { return (int(s.app.Game.Game.Header.UniverseSize) + 1) * 400 }
func (s *scanner) extent() int { return s.size() + 2*mapOrigin }

func (s *scanner) pixels(length int) int {
	return int(client.MapToPixels(s.app.Game.Zoom, int16(length)))
}
func (s *scanner) units(pixels int) int {
	return int(client.PixelsToMap(s.app.Game.Zoom, int16(pixels)))
}

// scroll is the place of the map's upper left corner in the window; y counts
// from the upper edge down. It moves in steps of four.
func (s *scanner) scroll() (x, y int) {
	return s.across.Value&^3 + mapOrigin, s.down.Value&^3 + mapOrigin
}

func (s *scanner) toWindow(p engine.Point) image.Point {
	x, y := s.scroll()
	return s.Rect.Min.Add(image.Pt(s.pixels(int(p.X)-x), s.pixels(s.extent()-int(p.Y)-y)))
}

// toMap does not go beyond the right and the lower edge of the map.
func (s *scanner) toMap(p image.Point) engine.Point {
	x, y := s.scroll()
	p = p.Sub(s.Rect.Min)
	return engine.Point{X: uint16(min(s.units(p.X)+x, s.size()+mapOrigin)), Y: uint16(max(s.extent()-s.units(p.Y)-y, mapOrigin))}
}

// shown is how much of the map is in the window, in its units.
func (s *scanner) shown() (w, h int) {
	v := s.view()
	return s.units(v.Dx()), s.units(v.Dy())
}

// setRange fits the scroll bars to the window and the zoom.
func (s *scanner) setRange() {
	w, h := s.shown()
	page := min(w, h) / 3 &^ 3
	for bar, length := range map[*widget.ScrollBar]int{s.across: w, s.down: h} {
		bar.Max = (max(s.extent()-length-mapOrigin, mapOrigin)+3)&^3 - mapOrigin
		bar.Page, bar.Step = max(4, page), (page/8+2)&^3
		bar.Value = min(bar.Value, bar.Max)
	}
}

func (s *scanner) middle() engine.Point {
	w, h := s.shown()
	x, y := s.scroll()
	return engine.Point{X: uint16(x + w/2), Y: uint16(s.extent() - h/2 - y)}
}

// center scrolls a place to the middle, as far as the edges allow (scroll_map_to).
func (s *scanner) center(p engine.Point) {
	w, h := s.shown()
	extent := s.extent()
	upper := max(min(h/2+int(p.Y), extent-mapOrigin), h+mapOrigin)
	left := max(min(max(int(p.X)-w/2, mapOrigin), extent-w-mapOrigin), mapOrigin)
	s.across.Value = min((left+2)&^3-mapOrigin, s.across.Max)
	s.down.Value = min((max(extent-upper, mapOrigin)+2)&^3-mapOrigin, s.down.Max)
}

// intoView scrolls just as far that a place is at least ten units inside.
func (s *scanner) intoView(p engine.Point) {
	const inset = 10
	outside := func(v, low, high int) int { return min(v-low, 0) + max(v-high, 0) }
	w, h := s.shown()
	x, y := s.scroll()
	bottom := s.extent() - y - inset
	dx := outside(int(p.X), x+inset, x+w-2*inset)
	dy := outside(int(p.Y), bottom-h+2*inset, bottom)
	if dx != 0 || dy != 0 {
		m := s.middle()
		s.center(engine.Point{X: uint16(int(m.X) + dx), Y: uint16(int(m.Y) + dy)})
	}
}

// flash shows a cross over the selected place for a moment.
func (s *scanner) flash() { s.flashes = flashTicks }

func (s *scanner) Tick(*widget.Stack) { s.flashes = max(0, s.flashes-1) }

// ---- the mouse

func (s *scanner) Handle(st *widget.Stack, e widget.Event) bool {
	c := s.app.Game
	if c == nil {
		return false
	}
	switch e.Kind {
	case widget.Wheel:
		if e.Shift {
			return s.across.Handle(st, e)
		}
		return s.down.Handle(st, e)
	case widget.Pinch:
		s.pinch(e.Notches)
		return true
	case widget.PointerDown:
		st.SetFocus(nil) // the keys are for the map again
		if e.Pos.In(s.view()) {
			s.click(st, e)
		} else if !e.Right && e.Pos.Y < s.view().Max.Y+statusHeight/2 && c.Place.Kinds&(client.NearPlanets|client.NearFleets) != 0 {
			about := subject{Kind: subjectPlace, Planet: c.Place.Planet}
			if c.Place.First == client.NearFleets {
				about = subject{Kind: subjectFleet, Fleet: c.Game.Fleets[c.Place.Fleet]}
			}
			s.app.explain(about, e.Pos)
		}
		return true
	case widget.PointerMove:
		s.follow(e)
		return s.drag != dragNothing
	case widget.PointerUp:
		s.release()
		return true
	}
	return false
}

func (s *scanner) click(st *widget.Stack, e widget.Event) {
	c, at := s.app.Game, s.toMap(e.Pos)
	kinds := uint16(client.NearAll)
	if s.aim != aimNothing {
		kinds = client.NearPlanets
	}
	hit := c.Nearest(at, kinds)
	defer s.app.Refresh()
	switch {
	case !e.Right && (s.aim == aimDriver || s.aimsDriver(e)):
		c.Aim(hit.Planet, false)
		s.aim = aimNothing
	case !e.Right && (s.aim == aimRoute || c.HasPlanet() && e.Ctrl):
		c.Aim(hit.Planet, true)
		s.aim = aimNothing
	case e.Right && e.Shift:
		s.drag, s.from, s.at, s.hit = measureWaiting, hit.At, hit.At, hit
	case e.Right && s.app.layout == layoutTV:
		s.context(e.Pos)
	case e.Right:
		s.things(st, hit)
	case c.HasFleet() && (e.Shift || s.has(viewAdding)):
		c.AddWaypoint(at)
	default:
		before := c.Place.At
		c.SelectPlace(hit, true)
		if c.CanDrag(at) {
			c.Grab()
			s.drag, s.pressed, s.at, s.found = dragWaiting, e.Pos, c.Place.At, hit
			s.from = before
			return
		}
		c.Click(hit, before)
	}
}

func (s *scanner) aimsDriver(e widget.Event) bool {
	c := s.app.Game
	if !c.HasPlanet() || !e.Shift {
		return false
	}
	warp, _ := c.Game.MassDriverWarp(&c.Planet)
	return warp > 0
}

// things opens the menu of what is at a place.
func (s *scanner) things(st *widget.Stack, hit client.Hit) {
	c := s.app.Game
	list := c.ThingsAt(hit)
	widget.OpenMenu(st, s.toWindow(hit.At), s.app.thingMenu(list, hit.At, func(t client.Thing) { c.Choose(hit, t) }))
}

// thingMenu makes a menu of things, with lines between the kinds; the selected
// one is checked.
func (a *App) thingMenu(list []client.Thing, at engine.Point, choose func(client.Thing)) []widget.MenuItem {
	c := a.Game
	var items []widget.MenuItem
	for n, t := range list {
		if n > 0 && list[n-1].Kind != t.Kind {
			items = append(items, widget.MenuItem{})
		}
		items = append(items, widget.MenuItem{Text: noMnemonic(c.ThingName(t)), Checked: at == c.Place.At && t == c.PlaceThing(), Action: func() {
			choose(t)
			a.Refresh()
		}})
	}
	return items
}

// follow moves what is dragged to the mouse.
func (s *scanner) follow(e widget.Event) {
	c, v := s.app.Game, s.view()
	at := s.toMap(image.Pt(max(v.Min.X, min(e.Pos.X, v.Max.X)), max(v.Min.Y, min(e.Pos.Y, v.Max.Y))))
	switch s.drag {
	case dragWaiting:
		if e.Pos == s.pressed || c.CanDrag(at) {
			return
		}
		s.drag = dragWaypoint
	case dragNothing:
		return
	}
	s.hit = c.Drop(at, e.Shift)
	place := at
	if s.hit.First != 0 {
		place = s.hit.At
	}
	if s.drag == measureWaiting {
		const begin = 3
		if engine.Abs16(engine.Diff16(int16(place.X), int16(s.from.X))) < begin && engine.Abs16(engine.Diff16(int16(place.Y), int16(s.from.Y))) < begin {
			return
		}
		s.drag = measureDistances
	}
	s.at = place
}

func (s *scanner) release() {
	const deleteWaypoint = 97
	c, drag := s.app.Game, s.drag
	s.drag = dragNothing
	switch {
	case drag == dragWaiting, drag == dragWaypoint && s.at == c.Place.At:
		c.Click(s.found, s.from) // it was a click after all
	case drag == dragWaypoint:
		hit := s.hit
		hit.At = s.at
		if before, next := c.OnNeighbour(hit); before || next {
			s.app.Ask(deleteWaypoint, func() {
				c.DeleteWaypoint(before)
				s.app.Refresh()
			})
			return
		}
		c.MoveWaypoint(hit)
	}
	s.app.Refresh()
}

// cursor names the mouse pointer for where the mouse is.
func (s *scanner) cursor() string {
	c, e := s.app.Game, s.mouse
	switch {
	case s.drag == dragWaypoint || s.drag == dragWaiting:
		return "CLOSEGRABCUR"
	case c == nil || !e.Pos.In(s.view()):
		return ""
	case c.HasFleet() && (e.Shift || s.has(viewAdding)):
		return "SCANNERADD"
	case c.CanDrag(s.toMap(e.Pos)):
		return "OPENGRABCUR"
	case s.aim != aimNothing || s.aimsDriver(e) || c.HasPlanet() && e.Ctrl:
		return "SCANNERADD"
	}
	return "SCANNERCUR"
}

// ---- what is shown

// Bits of Settings.ScanMode. The lowest four are the number of the view.
const (
	viewSurface = iota + 1
	viewConcentration
	viewValue
	viewPopulation
	viewNoInformation

	viewMask        = 15
	viewAdding      = 1 << 4
	viewRanges      = 1 << 5
	viewMinefields  = 1 << 6
	viewPaths       = 1 << 7
	viewIdle        = 1 << 8
	viewDesigns     = 1 << 9
	viewNames       = 1 << 10
	viewClasses     = 1 << 11
	viewShipCounts  = 1 << 12
	minesOwn        = 1 // bits of Settings.ScanMines
	minesOfFriends  = 2
	minesOfNeutrals = 4
	minesOfEnemies  = 8
)

func (s *scanner) has(bit uint16) bool { return s.app.Settings.ScanMode&bit != 0 }
func (s *scanner) mode() uint16        { return s.app.Settings.ScanMode & viewMask }

// ships counts the ships of a fleet that the filters let through (count_filtered_ships).
func (s *scanner) ships(f *engine.Fleet) int {
	c, own, total := s.app.Game, f.Owner == s.app.Game.Player, 0
	if s.has(viewIdle) && !c.Idle(f) {
		return 0
	}
	for slot := range f.ShipCount {
		n := int(f.Ships(slot))
		if own && s.has(viewDesigns) || !own && s.has(viewClasses) {
			chosen := s.app.Settings.ScanFilter >> slot & 1
			if !own {
				class := c.Game.Hull(c.Game.ShipDesigns[f.Owner][slot].Hull).Traits >> 8 >> 2 & 15
				chosen = s.app.Settings.ScanEnemyFilter >> class & 1
			}
			if n <= 0 || chosen == 0 {
				continue
			}
		}
		total += n
	}
	return total
}

func (s *scanner) isShown(f *engine.Fleet) bool {
	c := s.app.Game
	return c.HasFleet() && c.ID == f.ID || c.Place.First == client.NearFleets && c.Game.Fleets[c.Place.Fleet] == f || s.ships(f) > 0
}

// side tells how the player sees another one.
type side int

const (
	own side = iota
	friend
	neutral
	enemy
)

func (a *App) side(player uint16) side {
	switch {
	case player == a.Game.Player:
		return own
	case a.Game.Me().Relations[player] == engine.RelationFriend:
		return friend
	case a.Game.Me().Relations[player] == engine.RelationNeutral:
		return neutral
	}
	return enemy
}

// populationRadius is how large the circle of a planet is; it takes the
// colonists in hundreds.
func populationRadius(hundreds uint32, zoom int) int {
	radius := 2
	for _, least := range [...]uint32{25, 50, 100, 200, 400, 800, 1000, 1500, 2250, 3000, 4000, 5000, 6000, 7500, 9000, 11000, 14000, 18000, 25000} {
		if hundreds >= least {
			radius++
		}
	}
	if zoom < client.Zoom200 {
		radius = (radius + 1) >> 1
	}
	return radius
}

// mineralBar is how high the bar of a mineral on the surface is; scale is what
// the highest one stands for.
func mineralBar(kt uint32, scale int) int {
	return int(min(20, (uint32(scale/40)+kt)/uint32(scale/20)))
}

func (s *scanner) Draw(c *widget.Canvas) {
	c.Fill(s.Rect, widget.Face)
	if s.app.Game == nil {
		return
	}
	v := s.view()
	s.drawMap(c.Clip(v))
	s.drawStatus(c, image.Rect(v.Min.X, v.Max.Y, v.Max.X, v.Max.Y+statusHeight))
	if s.barSize() > 0 {
		s.across.Draw(c)
		s.down.Draw(c)
	}
}

func (s *scanner) drawMap(c *widget.Canvas) {
	g, mode := s.app.Game.Game, s.mode()
	c.Fill(s.view(), widget.Black)
	if s.has(viewRanges) {
		s.drawRanges(c)
	}
	if s.has(viewMinefields) {
		s.drawMinefields(c)
	}
	if mode != viewNoInformation {
		s.drawObjects(c)
		if s.has(viewPaths) {
			s.drawPaths(c)
		}
	}
	s.drawPlanetDots(c)
	s.drawFlag(c)
	if mode != viewNoInformation {
		for n := range g.Planets {
			s.drawPlanet(c, &g.Planets[n])
		}
		s.drawFleets(c)
	}
	s.drawSelection(c)
	if s.flashes > 0 {
		const arm = 300
		p := s.toWindow(s.app.Game.Place.At)
		c.Line(p.Sub(image.Pt(arm, arm)), p.Add(image.Pt(arm, arm)), 1, yellow)
		c.Line(p.Add(image.Pt(-arm, arm)), p.Add(image.Pt(arm, -arm)), 1, yellow)
	}
}

func (s *scanner) disc(c *widget.Canvas, x, y uint16, radius int16, col color.RGBA) {
	if percent := s.app.Settings.ScanRadar; percent < 100 {
		radius = engine.MulDiv(radius, int16(percent), 100)
	}
	c.Disc(s.toWindow(engine.Point{X: x, Y: y}), float64(s.pixels(int(radius))), col)
}

// drawRanges shows what the player's scanners reach, and in another colour
// where they see inside planets.
func (s *scanner) drawRanges(c *widget.Canvas) {
	g, me := s.app.Game.Game, s.app.Game.Player
	for _, penetrating := range [...]bool{false, true} {
		col := darkRed
		if penetrating {
			col = olive
		}
		for n := range g.Planets {
			p := &g.Planets[n]
			if p.Owner != me {
				continue
			}
			reach, inside := g.PlanetScannerRange(p)
			if penetrating {
				if inside <= 0 {
					continue
				}
				reach >>= 1
			}
			at := g.Positions[p.ID]
			s.disc(c, at.X, at.Y, reach, col)
		}
		for _, f := range g.Fleets {
			if f.Owner != me {
				continue
			}
			ranges := g.FleetScanners(f)
			reach := ranges.Normal
			if penetrating {
				reach = ranges.Penetrating
			}
			if reach > 0 {
				s.disc(c, f.X, f.Y, reach, col)
			}
		}
	}
	if s.app.Game.Me().PrimaryTrait() != engine.TraitPacketPhysics {
		return
	}
	for _, o := range g.MapObjects {
		if o.Kind() != engine.KindPacket || o.Owner() != me {
			continue
		}
		if warp := client.PacketWarp(o); warp != 0 {
			s.disc(c, o.X, o.Y, int16(warp*warp), olive)
		}
	}
}

// showsField tells whether the fields of a player are to be shown.
func (s *scanner) showsField(of side) bool {
	return s.app.Settings.ScanMines&[...]uint8{minesOwn, minesOfFriends, minesOfNeutrals, minesOfEnemies}[of] != 0
}

func (s *scanner) drawMinefields(c *widget.Canvas) {
	g := s.app.Game.Game
	selected := s.app.Game.Object()
	if s.app.Game.Place.First != client.NearMapObjects {
		selected = nil
	}
	// in the order of the original, as a later field covers an earlier one
	for _, class := range [...]side{own, friend, neutral} {
		for kind := range s.fields {
			for detonating := range uint8(2) {
				for _, o := range g.MapObjects {
					if o.Kind() != engine.KindMinefield || int(o.MineType()) != kind || o.Detonating() != detonating {
						continue
					}
					of := s.app.side(o.Owner())
					if min(of, neutral) != class || !s.showsField(of) {
						continue
					}
					col := [...]color.RGBA{blue, yellow, red}[class]
					s.hatch(c, o, map[bool]color.RGBA{false: col, true: magenta}[detonating != 0])
					if g.PlanetAt(o.X, o.Y) == client.None {
						size, p := max(1, min(s.pixels(1), 3)), s.toWindow(engine.Point{X: o.X, Y: o.Y})
						box(c, p.X-size, p.Y-size, 2*size+1, 2*size+1, col)
					}
				}
			}
		}
	}
	if selected != nil && selected.Kind() == engine.KindMinefield {
		s.hatch(c, selected, cyan)
	}
}

// hatch fills the circle of a minefield with the pattern of its kind. The
// pattern moves with the map.
func (s *scanner) hatch(c *widget.Canvas, field *engine.MapObject, col color.RGBA) {
	middle := s.toWindow(engine.Point{X: field.X, Y: field.Y})
	radius := float64(s.pixels(client.MinefieldRadius(field))) + 0.5
	origin := s.toWindow(engine.Point{X: mapOrigin, Y: mapOrigin})
	const corners = 64
	r, g, b := float32(col.R)/255, float32(col.G)/255, float32(col.B)/255
	vertex := func(x, y float64) ebiten.Vertex {
		return ebiten.Vertex{DstX: float32(x * c.Scale), DstY: float32(y * c.Scale), SrcX: float32(x - float64(origin.X)), SrcY: float32(y - float64(origin.Y)),
			ColorR: r, ColorG: g, ColorB: b, ColorA: 1}
	}
	mx, my := float64(middle.X)+0.5, float64(middle.Y)+0.5
	vertices := []ebiten.Vertex{vertex(mx, my)}
	var indices []uint16
	for n := range uint16(corners) {
		sin, cos := math.Sincos(2 * math.Pi * float64(n) / corners)
		vertices = append(vertices, vertex(mx+radius*cos, my+radius*sin))
		indices = append(indices, 0, n+1, (n+1)%corners+1)
	}
	c.Image.DrawTriangles(vertices, indices, s.fields[field.MineType()], &ebiten.DrawTrianglesOptions{Address: ebiten.AddressRepeat})
}

// arrow is the picture of something that moves.
func (s *scanner) arrow(dx, dy int16, col color.RGBA) sprite {
	size, x := 7, 0
	if s.app.Game.Zoom >= client.Zoom100 {
		size, x = 9, 7
	}
	return sprite{size: image.Pt(size, size), picture: image.Pt(x, size*direction(dx, dy)), color: col}
}

// centered draws a sprite around a point.
func (s *scanner) centered(c *widget.Canvas, sp sprite, p image.Point) {
	s.sprites.draw(c, sp, p.Sub(sp.size.Div(2)))
}

func (s *scanner) drawObjects(c *widget.Canvas) {
	g, me := s.app.Game.Game, s.app.Game.Player
	for _, o := range g.MapObjects {
		p := s.toWindow(engine.Point{X: o.X, Y: o.Y})
		switch o.Kind() {
		case engine.KindWormhole:
			if *o.WormholePartner() > o.IDKind && *o.TraversedMask()>>me&1 != 0 {
				if other := g.MapObjectByID(*o.WormholePartner()); other != nil {
					c.Line(p, s.toWindow(engine.Point{X: other.X, Y: other.Y}), 1, purple)
				}
			}
			s.centered(c, masked(9, 9, 0, 92, 9, 92), p)
		case engine.KindTrader:
			s.centered(c, s.arrow(int16(*o.TraderTargetX()-o.X), int16(*o.TraderTargetY()-o.Y), cyan), p)
		case engine.KindPacket:
			radius := 2
			if s.app.Game.Zoom > client.Zoom150 {
				radius = 5
			} else if s.app.Game.Zoom > client.Zoom100 {
				radius = 3
			}
			if client.PacketWarp(o) == 0 {
				r := radius + 1
				corners := [...]image.Point{p.Add(image.Pt(0, -r)), p.Add(image.Pt(-r, 0)), p.Add(image.Pt(0, r)), p.Add(image.Pt(r, 0))}
				for n, corner := range corners {
					c.Line(corner, corners[(n+1)%4], 1, yellow)
				}
				continue
			}
			col := green
			if o.Owner() != me {
				col = red
			}
			c.Frame(image.Rect(p.X-radius, p.Y-radius, p.X+radius+1, p.Y+radius+1), col, col)
		}
	}
}

func waypointPlace(w *engine.Waypoint) engine.Point { return engine.Point{X: w.X, Y: w.Y} }

func (s *scanner) drawPaths(c *widget.Canvas) {
	const fullReport = 7
	for _, f := range s.app.Game.Game.Fleets {
		if f.Flags&engine.FleetEmpty != 0 || f.Version < fullReport || len(f.Waypoints) <= 1 || !s.isShown(f) {
			continue
		}
		for n := range f.Waypoints[1:] {
			c.Line(s.toWindow(waypointPlace(&f.Waypoints[n])), s.toWindow(waypointPlace(&f.Waypoints[n+1])), 1, blue)
		}
	}
}

// below is how much lower names and flags stand, to leave room for the circles.
func (s *scanner) below() int {
	if s.app.Game.Zoom >= client.Zoom200 && s.mode() == viewPopulation {
		return 11
	}
	return 0
}

// isCommanded tells whether the commanded thing is at a place.
func (s *scanner) isCommanded(p engine.Point) bool {
	return s.app.Game.Kind != 0 && s.app.Game.At == p
}

func (s *scanner) drawPlanetDots(c *widget.Canvas) {
	g, zoom := s.app.Game.Game, s.app.Game.Zoom
	near := s.view().Inset(-100)
	st := widget.Style{Align: 1, Color: widget.White}
	switch {
	case zoom == client.Zoom75:
		st.Size = 8
	case zoom == client.Zoom400:
		st.Bold, st.Size = true, 13
	case zoom == client.Zoom200:
		st.Bold = true
	}
	for id, at := range g.Positions {
		p := s.toWindow(at)
		if !p.In(near) {
			continue
		}
		if s.isCommanded(at) && s.mode() <= viewConcentration {
			s.centered(c, masked(11, 11, 0, 33, 0, 69), p)
		} else {
			s.centered(c, sprite{size: image.Pt(3, 3), picture: image.Pt(11, 15)}, p)
		}
		if !s.has(viewNames) || zoom < client.Zoom75 {
			continue
		}
		name := st
		if planet := g.PlanetByID(uint16(id)); s.app.Settings.PlayerColors && planet != nil && planet.Owner < engine.MaxPlayers && planet.Owner != s.app.Game.Player {
			name.Color = playerColors[planet.Owner]
		}
		text := s.app.Game.PlanetName(uint16(id))
		c.Text(image.Pt(p.X-st.Width(text)/2, p.Y+s.below()+5), text, name)
	}
}

// drawFlag marks the selected place: a flag when the commanded thing is there.
func (s *scanner) drawFlag(c *widget.Canvas) {
	place := &s.app.Game.Place
	p := s.toWindow(place.At)
	if s.isCommanded(place.At) {
		s.sprites.draw(c, masked(11, 12, 0, 57, 0, 80), p.Add(image.Pt(-5, s.below()+11)))
	} else if place.First != 0 {
		s.sprites.draw(c, masked(7, 8, 22, 49, 22, 80), p.Add(image.Pt(-3, s.below()+7)))
	}
}

func (s *scanner) drawPlanet(c *widget.Canvas, planet *engine.Planet) {
	at := s.app.Game.Game.Positions[planet.ID]
	p := s.toWindow(at)
	if !p.In(s.view().Inset(-40)) {
		return
	}
	switch mode := s.mode(); mode {
	case viewValue:
		s.drawValue(c, planet, p)
		return
	case viewSurface, viewConcentration:
		if planet.InfoLevel >= 4 || mode == viewConcentration && planet.InfoLevel >= 3 {
			s.drawBars(c, planet, p, mode == viewConcentration)
		}
	case viewPopulation:
		if planet.Owner != client.None {
			if planet.InfoLevel >= 3 {
				s.drawPopulation(c, planet, p)
			}
			return
		}
	}
	commanded := s.isCommanded(at)
	if planet.Owner == client.None {
		if !commanded {
			s.centered(c, sprite{size: image.Pt(3, 3), picture: image.Pt(11, 18)}, p)
		}
		return
	}
	of := min(s.app.side(planet.Owner), neutral)
	if commanded {
		s.centered(c, masked(11, 11, 0, [...]int{0, 22, 11}[of], 0, 69), p)
	} else {
		s.centered(c, sprite{size: image.Pt(5, 5), picture: image.Pt(11, [...]int{0, 10, 5}[of])}, p)
	}
	s.drawOrbit(c, planet, p, commanded)
}

// drawOrbit shows a starbase, its stargate and its mass driver.
func (s *scanner) drawOrbit(c *widget.Canvas, planet *engine.Planet, p image.Point, large bool) {
	const orbitalFort = 32
	g := s.app.Game.Game
	if !planet.HasStarbase() {
		return
	}
	base := yellow
	if g.StarbaseDesigns[planet.Owner][planet.StarbaseSlot()].Hull == orbitalFort {
		base = darkBlue
	}
	cross := func(x, y, size, middle int, col color.RGBA) {
		x, y = p.X+x, p.Y+y
		box(c, x, y, size, size, widget.Black)
		box(c, x+1, y, middle, size, col)
		box(c, x, y+1, size, middle, col)
	}
	warp, _ := g.MassDriverWarp(planet)
	gate := g.PlanetStargate(planet) != engine.NoStargate
	if large {
		cross(4, -6, 5, 3, base)
		if gate {
			cross(-7, -6, 5, 3, darkGreen)
		}
		if warp > 0 {
			cross(-2, -9, 5, 3, purple)
		}
		return
	}
	box(c, p.X+3, p.Y-4, 3, 3, base)
	if gate {
		cross(-5, -4, 3, 1, darkGreen)
	}
	if warp > 0 {
		cross(-1, -6, 3, 1, purple)
	}
}

func (s *scanner) drawBars(c *widget.Canvas, planet *engine.Planet, p image.Point, concentration bool) {
	left, up, size, width, step := 7, 12, 19, 4, 6
	small := s.app.Game.Zoom < client.Zoom100
	if small {
		left, up, size, width, step = 3, 10, 11, 2, 3
	}
	x, y := p.X-left, p.Y-up
	box(c, x-2, y, size, 1, widget.Face)
	box(c, x-2, y-size+1, 1, size, widget.Face)
	for n := range engine.Minerals {
		height := min(20, int(planet.MineralConcentration[n])/5)
		if !concentration {
			height = mineralBar(planet.SurfaceCargo[n], s.app.Settings.MineralScale)
		}
		if small {
			height /= 2
		}
		box(c, x+n*step, y-height, width, height, cargoColors[n])
	}
}

func (s *scanner) drawValue(c *widget.Canvas, planet *engine.Planet, p image.Point) {
	const ring, largest = 2, 10
	if planet.InfoLevel < 3 {
		return
	}
	g, me := s.app.Game.Game, s.app.Game.Me()
	value, changed := engine.PlanetValue(planet, me), false
	if adjuster := me.PrimaryTrait() == engine.TraitClaimAdjuster; value < 0 || adjuster {
		value = g.PlanetValueFor(planet, s.app.Game.Player)
		changed = value >= 0 && !adjuster
	}
	outer, inner, radius := darkGreen, green, int(value)/11
	if value < 0 {
		outer, inner, radius = darkRed, red, int(value)/-5
	} else if changed {
		outer, inner = darkYellow, yellow
	}
	radius = min(radius+ring, largest)
	c.Disc(p, float64(radius)+0.5, outer)
	if radius -= ring; radius < 3 {
		radius++
	}
	c.Disc(p, float64(radius)+0.5, inner)
	if planet.Owner != client.None {
		flag := [...]color.RGBA{blue, yellow, darkRed, red}[s.app.side(planet.Owner)]
		box(c, p.X-1, p.Y-20, 9, 8, widget.Black)
		box(c, p.X, p.Y-19, 1, 21, flag)
		box(c, p.X, p.Y-19, 7, 6, flag)
	}
}

// seenPopulation is what the player knows of the colonists, in hundreds.
func (a *App) seenPopulation(p *engine.Planet) uint32 {
	if p.Owner == a.Game.Player {
		return p.SurfaceCargo[engine.CargoColonists]
	}
	return uint32(p.PopulationEstimate&0xfff) * 4
}

func (s *scanner) drawPopulation(c *widget.Canvas, planet *engine.Planet, p image.Point) {
	of := min(s.app.side(planet.Owner), neutral)
	radius := float64(populationRadius(s.app.seenPopulation(planet), s.app.Game.Zoom)) + 0.5
	c.Disc(p, radius, [...]color.RGBA{darkGreen, darkYellow, red}[of])
	c.Disc(p, radius-1, [...]color.RGBA{green, yellow, red}[of])
}

func (s *scanner) drawFleets(c *widget.Canvas) {
	const bothSides = 3
	g := s.app.Game.Game
	orbits := map[uint16]int{}         // by planet: 1 own fleets, 2 others, 3 both
	counted := map[engine.Point]bool{} // where the number of ships is written already
	for _, f := range g.Fleets {
		if !s.isShown(f) {
			continue
		}
		at := engine.Point{X: f.X, Y: f.Y}
		p := s.toWindow(at)
		of, marked := s.app.side(f.Owner), s.isCommanded(at)
		look := min(int(of), 1)
		up := 7
		switch {
		case f.PlanetID != client.None:
			seen := orbits[f.PlanetID]
			if seen == bothSides || seen == look+1 || s.mode() > viewConcentration {
				continue
			}
			look += seen
			orbits[f.PlanetID] = look + 1
			if marked {
				s.centered(c, masked(19, 19, 29, look*19, 29, 69), p)
				up = 9 + 2
			} else {
				s.centered(c, masked(11, 11, 16, look*11, 16, 69), p)
			}
		case marked:
			s.centered(c, masked(11, 11, 11, 36+look*11, 11, 80), p)
		default:
			var dx, dy int16
			if of != own {
				if x, y, warp, known := client.Heading(f); known && warp != 0 {
					dx, dy = x, y
				}
			} else if len(f.Waypoints) > 1 && f.Waypoints[1].Warp() != 0 {
				dx, dy = int16(f.Waypoints[1].X-f.X), int16(f.Waypoints[1].Y-f.Y)
			}
			arrow := s.arrow(dx, dy, [...]color.RGBA{blue, yellow, red, red}[of])
			s.centered(c, arrow, p)
			up = arrow.size.Y/2 + 2
		}
		if s.has(viewShipCounts) && !counted[at] {
			counted[at] = true
			s.drawCount(c, at, p.Sub(image.Pt(0, up)))
		}
	}
}

// drawCount writes how many ships there are at a place, up to 99.
func (s *scanner) drawCount(c *widget.Canvas, at engine.Point, p image.Point) {
	const nobody, several = -1, -2
	owner, total := nobody, 0
	for _, f := range s.app.Game.Game.Fleets {
		if (engine.Point{X: f.X, Y: f.Y}) != at || f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		if n := s.ships(f); n > 0 {
			total += n
			if owner == nobody {
				owner = int(f.Owner)
			} else if owner != int(f.Owner) {
				owner = several
			}
		}
	}
	if total == 0 {
		return
	}
	col := widget.White
	if s.app.Settings.PlayerColors && owner >= 0 && owner != int(s.app.Game.Player) {
		col = playerColors[owner]
	}
	digit := func(n, x int) {
		s.sprites.draw(c, sprite{size: image.Pt(4, 7), picture: image.Pt(n*4, 0), bitmap: "249", color: col}, p.Add(image.Pt(x, -7)))
	}
	if total = min(total, 99); total > 9 {
		digit(total/10, -4)
		digit(total%10, 1)
	} else {
		digit(total, -1)
	}
}

// ---- the lines of the selection

func (s *scanner) drawSelection(c *widget.Canvas) {
	g := s.app.Game
	if dx, dy, warp, at, moves := s.motion(); moves {
		s.drawMotion(c, dx, dy, warp, at)
	}
	switch {
	case g.HasPlanet():
		const target = 1023 // 1 + the id; 0 = none
		aim := func(at uint16, col color.RGBA) {
			if at &= target; at != 0 {
				c.Line(s.toWindow(g.At), s.toWindow(g.Game.Positions[at-1]), 1, col)
			}
		}
		if g.Planet.HasStarbase() {
			aim(g.Planet.DriverTarget, purple)
		}
		aim(g.Planet.RouteTarget, darkGreen)
	case g.HasFleet():
		s.drawRoute(c)
	}
	if s.drag == measureDistances {
		c.Line(s.toWindow(s.from), s.toWindow(s.at), 1, green)
	}
}

// leg draws a line that stays clear of the waypoints at its ends.
func (s *scanner) leg(c *widget.Canvas, from, to engine.Point, col color.RGBA) {
	const clear = 5
	a, b := s.toWindow(from), s.toWindow(to)
	dx, dy := float64(b.X-a.X), float64(b.Y-a.Y)
	long := max(math.Abs(dx), math.Abs(dy))
	if long <= 2*clear {
		return
	}
	cut := image.Pt(int(math.Round(dx*(clear+1)/long)), int(math.Round(dy*(clear+1)/long)))
	c.Line(a.Add(cut), b.Sub(cut), 1, col)
}

func (s *scanner) drawRoute(c *widget.Canvas) {
	g := s.app.Game
	var route []engine.Point
	for n := range g.Fleet.Waypoints {
		route = append(route, waypointPlace(&g.Fleet.Waypoints[n]))
	}
	if s.drag == dragWaypoint {
		route[g.Waypoint] = s.at
	}
	type line [2]engine.Point
	flown := map[line]int{}
	for n := 1; n < len(route); n++ {
		flown[line{route[n-1], route[n]}]++
		flown[line{route[n], route[n-1]}]++
	}
	for n := 1; n < len(route); n++ {
		from, to := route[n-1], route[n]
		col := green
		if from != to && flown[line{from, to}] > 1 {
			col = widget.White
		}
		if s.has(viewPaths) {
			c.Line(s.toWindow(from), s.toWindow(to), 1, blue)
			if col == green {
				col = cyan // green over blue, as the original mixes them
			}
		}
		s.leg(c, from, to, col)
	}
}

// motion tells where the selected thing is going, when that is known.
func (s *scanner) motion() (dx, dy int16, warp uint16, at engine.Point, moves bool) {
	g := s.app.Game
	switch g.Place.First {
	case client.NearMapObjects:
		o := g.Object()
		at = engine.Point{X: o.X, Y: o.Y}
		switch o.Kind() {
		case engine.KindTrader:
			dx, dy, warp = int16(*o.TraderTargetX()-o.X), int16(*o.TraderTargetY()-o.Y), *o.TraderMotion()&engine.TraderWarpMask
		case engine.KindPacket:
			if warp = client.PacketWarp(o); warp != 0 {
				to := g.Game.Positions[*o.PacketTarget()&1023]
				dx, dy = int16(to.X-o.X), int16(to.Y-o.Y)
			}
		}
		return dx, dy, warp, at, dx != 0 || dy != 0
	case client.NearFleets:
		f := g.Game.Fleets[g.Place.Fleet]
		dx, dy, warp, known := client.Heading(f)
		return dx, dy, warp, engine.Point{X: f.X, Y: f.Y}, known && warp != 0 && (dx != 0 || dy != 0)
	}
	return
}

// drawMotion draws a line of five years ahead and five back, with an arrow for
// each year to come and a stroke for each one past.
func (s *scanner) drawMotion(c *widget.Canvas, dx, dy int16, warp uint16, at engine.Point) {
	const years, stroke, head = 5, 4.9, 5
	length := math.Hypot(float64(dx), float64(dy))
	ux, uy := float64(dx)/length, float64(dy)/length // y grows upwards
	speed := float64(int(warp) * int(warp) * years)
	end := image.Pt(s.pixels(int(ux*speed)), -s.pixels(int(uy*speed)))
	p := s.toWindow(at)
	c.Line(p.Sub(end), p.Add(end), 1, blue)
	point := func(x, y float64) image.Point { return image.Pt(int(math.Round(x)), int(math.Round(y))) }
	for year := 1; year <= years; year++ {
		part := point(float64(end.X*year)/years, float64(end.Y*year)/years)
		for _, turn := range [...]float64{-1, 1} { // to both sides, 45 degrees behind the point
			bx, by := (-ux+turn*uy)*head*math.Sqrt2/2, (-uy-turn*ux)*head*math.Sqrt2/2
			c.Line(p.Add(part).Add(point(bx, -by)), p.Add(part), 1, blue)
		}
		across := point(uy*stroke, ux*stroke)
		c.Line(p.Sub(part).Sub(across), p.Sub(part).Add(across), 1, blue)
	}
}

// ---- the lines below the map

// status is what the lines below the map tell: about what is dragged, or else
// about the selected place.
func (s *scanner) status(narrow bool) (number, x, y, name, distance string) {
	const deepSpace = 849
	c := s.app.Game
	hit, at, from := c.Place, c.Place.At, c.At
	moving := s.drag == dragWaypoint || s.drag == measureDistances
	if moving {
		if hit, at = s.hit, s.at; hit.First == client.NearWaypoints && hit.Kinds == 0 {
			hit = client.Hit{} // there is nothing under the mouse
		}
	}
	if !moving && hit.First == 0 {
		return
	}
	switch {
	case hit.First&client.NearPlanets != 0:
		number = fmt.Sprintf("ID #%d", hit.Planet+1)
	case hit.First == client.NearWaypoints:
		number = fmt.Sprintf("WP #%d", hit.Waypoint)
	}
	x, y = fmt.Sprintf("X: %d", at.X), fmt.Sprintf("Y: %d", at.Y)
	kinds, thing := hit.First, hit
	if kinds == client.NearWaypoints {
		kinds = c.Place.Kinds // QUIRK: those of the selection, even when the mouse is at another waypoint
		if !moving {
			thing.First = c.Shown()
		}
	}
	id := c.HitID(&thing)
	switch {
	case kinds&client.NearPlanets != 0:
		name = c.PlanetName(id)
	case kinds&client.NearFleets != 0:
		name = c.FleetName(id)
	case kinds&client.NearMapObjects != 0:
		name = c.ObjectName(id)
	case hit.First == client.NearWaypoints:
		name = "Deep Space Waypoint"
	default:
		name = s.app.Text(deepSpace)
	}
	if s.drag == measureDistances {
		from = s.from
	} else if c.Kind == 0 {
		return
	}
	if from == at {
		return
	}
	hundredths := int(engine.DistanceBetween(at.X, at.Y, from.X, from.Y)*100 + 0.5)
	distance = fmt.Sprintf("%d.%02d light years", hundredths/100, hundredths%100)
	if narrow {
		distance = fmt.Sprintf("%d.%02d ly", hundredths/100, hundredths%100)
	}
	if s.drag != measureDistances {
		thing := client.Thing{Kind: client.NearPlanets, ID: c.ID}
		if c.HasFleet() {
			thing.Kind = client.NearFleets
		}
		distance += " from " + c.ThingName(thing)
	}
	return
}

func (s *scanner) drawStatus(c *widget.Canvas, r image.Rectangle) {
	const numbersFrom, narrow, margin = 360, 350, 4
	c.Fill(r, widget.Face)
	box(c, r.Min.X, r.Min.Y, 1, r.Dy(), widget.Light)
	box(c, r.Min.X, r.Min.Y, r.Dx(), 1, widget.Light)
	number, x, y, name, distance := s.status(r.Dx() < narrow)
	left := r.Min.X + margin
	field := func(top, right int, text string) {
		f := image.Rect(left, top+margin, right, top+statusHeight/2-margin+1)
		c.Sunken(f, widget.Face)
		c.Clip(f.Inset(2)).Text(f.Min.Add(image.Pt(3, 2)), text, bold)
		left = right + margin - 1
	}
	if r.Dx() >= numbersFrom {
		field(r.Min.Y, left+bold.Width("ID #000")+7, number)
		wide := bold.Width("X: 0000") + 7
		field(r.Min.Y, left+wide, x)
		field(r.Min.Y, left+wide, y)
	}
	field(r.Min.Y, r.Max.X-margin, name)
	left = r.Min.X + margin
	field(r.Min.Y+statusHeight/2, r.Max.X-margin, distance)
}
