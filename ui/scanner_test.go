package ui

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestPopulationCircle(t *testing.T) {
	// 1000 hundreds reach seven of the steps
	if at200, below := populationRadius(1000, client.Zoom200), populationRadius(1000, client.Zoom150); at200 != 9 || below != 5 {
		t.Errorf("radius %d and %d, not 9 and 5", at200, below)
	}
	if none, most := populationRadius(0, client.Zoom400), populationRadius(math.MaxUint32, client.Zoom400); none != 2 || most != 21 {
		t.Errorf("from %d to %d", none, most)
	}
}

func TestMineralBar(t *testing.T) {
	for kt, want := range map[uint32]int{0: 0, 124: 0, 125: 1, 5000: 20, 90000: 20} {
		if got := mineralBar(kt, 5000); got != want {
			t.Errorf("%d kT: %d, not %d", kt, got, want)
		}
	}
}

func TestRulerStep(t *testing.T) {
	// scale, room, width of the number -> distance
	for in, want := range map[[3]int]int{{100, 400, 15}: 10, {500, 400, 15}: 50, {1000, 400, 20}: 100, {5000, 400, 20}: 500, {5000, 130, 20}: 1250, {10000, 400, 25}: 1000, {30000, 400, 25}: 3000} {
		if got := rulerStep(in[0], in[1], in[2]); got != want {
			t.Errorf("%v: %d, not %d", in, got, want)
		}
	}
}

func TestDirection(t *testing.T) {
	seen := map[int]bool{}
	for _, d := range [][2]int16{{0, 9}, {9, 9}, {9, 0}, {9, -9}, {0, -9}, {-9, -9}, {-9, 0}, {-9, 9}} {
		seen[direction(d[0], d[1])] = true
	}
	if len(seen) != 8 || direction(0, 0) != 0 {
		t.Errorf("directions %v", seen)
	}
}

func TestScrolling(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	s, c := a.main().scanner, a.Game
	home := c.Game.Positions[c.Me().HomePlanetID]
	for zoom := client.Zoom25; zoom <= client.Zoom400; zoom++ {
		a.main().setZoom(zoom)
		p := s.toWindow(home)
		if !p.In(s.view()) {
			t.Errorf("zoom %d: the home planet is at %v, outside", zoom, p)
		}
		back := s.toMap(p)
		if off := max(engine.Abs16(int16(back.X-home.X)), engine.Abs16(int16(back.Y-home.Y))); off > 4 {
			t.Errorf("zoom %d: %v becomes %v", zoom, home, back)
		}
	}
	a.main().setZoom(client.Zoom400) // no change
	corner := engine.Point{X: mapOrigin + 4, Y: mapOrigin + 4}
	s.intoView(corner)
	if p := s.toWindow(corner); !p.In(s.view()) {
		t.Errorf("the corner is at %v", p)
	}
	x, y := s.across.Value, s.down.Value
	s.intoView(s.middle())
	if s.across.Value != x || s.down.Value != y {
		t.Error("the map moves for a place that is in view")
	}
	at := s.view().Min.Add(image.Pt(50, 50))
	*in = events{{Kind: widget.Wheel, Pos: at, Notches: 1}, {Kind: widget.Wheel, Pos: at, Notches: -1, Shift: true}}
	update(t, a)
	if s.across.Value <= x || s.down.Value >= y {
		t.Errorf("the wheel moves from %d, %d to %d, %d", x, y, s.across.Value, s.down.Value)
	}
}

// crowded puts things of all kinds around the home planet.
func crowded(t *testing.T) (*App, *events, engine.Point) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	at := c.Game.Positions[c.Me().HomePlanetID]
	own := *c.Game.Fleets[0]
	add := func(owner, number uint16, dx, dy int) *engine.Fleet {
		f := own
		f.ID, f.Owner, f.X, f.Y, f.PlanetID = engine.FleetID(owner, number), owner, uint16(int(at.X)+dx), uint16(int(at.Y)+dy), client.None
		if dx == 0 && dy == 0 {
			f.PlanetID = c.Me().HomePlanetID
		}
		f.Waypoints = []engine.Waypoint{{X: f.X, Y: f.Y, TargetID: client.None}}
		c.Game.Fleets = append(c.Game.Fleets, &f)
		return &f
	}
	c.Game.Fleets = nil
	add(0, 0, 0, 0)
	add(0, 1, 40, 0)
	moving := add(0, 2, 60, 30)
	add(1, 0, 0, 0)
	seen := add(1, 1, -40, 10)
	c.Game.ShipDesigns[1] = c.Game.ShipDesigns[0]
	leg := moving.Waypoints[0]
	leg.X += 40
	leg.SetWarp(5)
	moving.Waypoints = append(moving.Waypoints, leg)
	seen.Version, seen.LastMove = 3, 16|6
	seen.Heading = [2]uint8{engine.FleetHeadingBias + 9, engine.FleetHeadingBias - 9}

	id := engine.MapObjectID
	object := func(id uint16, dx, dy int, data ...uint16) *engine.MapObject {
		o := &engine.MapObject{IDKind: id, X: uint16(int(at.X) + dx), Y: uint16(int(at.Y) + dy)}
		copy(o.Data[:], data)
		c.Game.MapObjects = append(c.Game.MapObjects, o)
		return o
	}
	c.Game.MapObjects = nil
	object(id(engine.KindPacket, 0, 1), 20, 40, 5<<10|1, 10, 20, 30)
	object(id(engine.KindPacket, 1, 1), 30, 50, 5<<10|1, 10, 20, 30)
	object(id(engine.KindPacket, 1, 2), 30, -50, 1, 10, 20, 30) // salvage
	field := object(id(engine.KindMinefield, 0, 1), -60, -60)
	field.SetMineCount(900)
	field = object(id(engine.KindMinefield, 1, 1), 60, -60)
	field.SetMineCount(400)
	field.SetMineType(engine.MineHeavy)
	field.SetDetonating(1)
	hole, end := object(id(engine.KindWormhole, 0, 0), -70, 40), object(id(engine.KindWormhole, 0, 1), -90, 80)
	*hole.WormholePartner(), *end.WormholePartner() = end.IDKind, hole.IDKind
	*hole.TraversedMask() = 1
	trader := object(id(engine.KindTrader, 0, 0), 80, 60)
	*trader.TraderTargetX(), *trader.TraderTargetY(), *trader.TraderMotion() = trader.X+100, trader.Y-100, 7
	s := a.main().scanner
	a.main().setZoom(client.Zoom100)
	s.center(at)
	return a, in, at
}

func TestMapMouse(t *testing.T) {
	a, in, at := crowded(t)
	c, s := a.Game, a.main().scanner
	home := c.Me().HomePlanetID
	spot := func(dx, dy int) image.Point {
		return s.toWindow(engine.Point{X: uint16(int(at.X) + dx), Y: uint16(int(at.Y) + dy)})
	}
	in.press(t, a, widget.Event{Pos: spot(40, 0)})
	if c.Place.First != client.NearFleets || c.Kind != engine.ObjectPlanet {
		t.Fatalf("one click selects %+v and commands %d", c.Place, c.Kind)
	}
	in.press(t, a, widget.Event{Pos: spot(40, 0)})
	if !c.HasFleet() || c.ID != engine.FleetID(0, 1) {
		t.Fatal("two clicks do not command the fleet but", c.Kind, c.ID)
	}
	if got := s.cursor(); got != "SCANNERCUR" { // where a fleet is cannot be changed
		t.Error("over the fleet the pointer is", got)
	}
	// Shift adds a waypoint, a drag moves it
	in.press(t, a, widget.Event{Pos: spot(40, 100), Shift: true})
	if s.mouse.Shift = false; len(c.Fleet.Waypoints) != 2 || s.cursor() != "OPENGRABCUR" {
		t.Fatal(len(c.Fleet.Waypoints), "waypoints; the pointer is", s.cursor())
	}
	if s.mouse.Shift = true; s.cursor() != "SCANNERADD" {
		t.Error("with Shift the pointer is", s.cursor())
	}
	from, to := spot(40, 100), spot(90, 110)
	*in = events{{Kind: widget.PointerDown, Pos: from, Clicks: 1}, {Kind: widget.PointerMove, Pos: from}, {Kind: widget.PointerMove, Pos: from.Add(image.Pt(30, 0))}, {Kind: widget.PointerMove, Pos: to, Shift: true}}
	update(t, a)
	if s.cursor() != "CLOSEGRABCUR" {
		t.Error("during the drag the pointer is", s.cursor())
	}
	expect(t, a, "X: "+itoa(at.X+90), a.Text(849))
	*in = events{{Kind: widget.PointerUp, Pos: to}}
	update(t, a)
	if w := c.Fleet.Waypoints[1]; w.X != at.X+90 || w.Y != at.Y+110 {
		t.Errorf("the waypoint is at %d, %d from the planet", int(w.X)-int(at.X), int(w.Y)-int(at.Y))
	}
	// over the waypoint before it the question comes whether to delete it
	*in = events{{Kind: widget.PointerDown, Pos: to, Clicks: 1}, {Kind: widget.PointerMove, Pos: spot(40, 0)}, {Kind: widget.PointerUp, Pos: spot(40, 0)}}
	update(t, a)
	d, ok := a.Stack.Top().(*widget.Dialog)
	if !ok {
		t.Fatal("no question")
	}
	d.Default.Click()
	if len(c.Fleet.Waypoints) != 1 {
		t.Error("the waypoint is still there")
	}

	// a menu of what is there, with lines between the kinds
	in.press(t, a, widget.Event{Pos: spot(0, 0), Right: true})
	menu := a.Stack.Top().(*widget.Menu)
	if len(menu.Items) != 4 || menu.Items[1].Text != "" {
		t.Errorf("menu %+v", menu.Items)
	}
	choose(t, a, c.FleetName(engine.FleetID(1, 0)))
	if f := c.Game.Fleets[c.Place.Fleet]; c.Place.First != client.NearFleets || f.Owner != 1 {
		t.Errorf("%+v is selected", c.Place)
	}

	// Shift and the right button measure
	*in = events{{Kind: widget.PointerDown, Pos: spot(0, 0), Right: true, Shift: true}, {Kind: widget.PointerMove, Pos: spot(1, 0)}, {Kind: widget.PointerMove, Pos: spot(40, 0)}}
	update(t, a)
	expect(t, a, "40.00 light years")
	*in = events{{Kind: widget.PointerMove, Pos: spot(0, 120)}}
	update(t, a)
	if _, _, _, name, distance := s.status(false); name != a.Text(849) || distance != "120.00 light years" {
		t.Errorf("measured %q to %q", distance, name)
	}
	*in = events{{Kind: widget.PointerUp, Pos: spot(0, 120), Right: true}}
	update(t, a)
	if s.drag != dragNothing || slices.Contains(written(a), "120.00 light years") {
		t.Error("the measuring goes on")
	}

	// the planet's targets
	c.Show(engine.ObjectPlanet, home)
	var other uint16
	for id, p := range c.Game.Positions {
		if uint16(id) != home && s.toWindow(p).In(s.view().Inset(20)) && c.Game.PlanetAt(p.X, p.Y) != client.None && len(c.ThingsAt(c.Nearest(p, client.NearAll))) == 1 {
			other = uint16(id)
		}
	}
	target := s.toWindow(c.Game.Positions[other])
	in.press(t, a, widget.Event{Pos: target, Ctrl: true})
	if c.Planet.RouteTarget&1023 != other+1 {
		t.Errorf("the route leads to %d, not %d", c.Planet.RouteTarget, other+1)
	}
	if s.mouse.Ctrl = true; s.cursor() != "SCANNERADD" {
		t.Error("the pointer for a route is", s.cursor())
	}
	for _, mode := range []aimMode{aimRoute, aimDriver} {
		s.aim = mode
		in.press(t, a, widget.Event{Pos: spot(0, 0)})
		if s.aim != aimNothing {
			t.Error("the map still waits for a target")
		}
	}
	if s.aimsDriver(widget.Event{Shift: true}) {
		t.Error("a planet without a driver aims it")
	}
	in.press(t, a, widget.Event{Pos: target})
	if c.Place.Planet != other || s.cursor() != "SCANNERCUR" {
		t.Error("the other planet is not selected, or the pointer is wrong:", s.cursor())
	}

	// the lines below the map explain what is selected
	var about subject
	a.explain = func(s subject, _ image.Point) { about = s }
	line := image.Pt(s.view().Min.X+150, s.view().Max.Y+8)
	in.press(t, a, widget.Event{Pos: line})
	if about.Kind != subjectPlace || about.Planet != other {
		t.Errorf("explained: %+v", about)
	}
	place(c, engine.Point{X: at.X + 40, Y: at.Y}, client.NearFleets)
	in.press(t, a, widget.Event{Pos: line})
	if about.Kind != subjectFleet || about.Fleet != c.Game.Fleets[1] {
		t.Errorf("explained: %+v", about)
	}
	if s.mouse.Pos = line; s.cursor() != "" {
		t.Error("the lines have a pointer")
	}
}

func itoa(n uint16) string { return strings.TrimSpace(client.Format("%d", n)) }

func TestFilters(t *testing.T) {
	a, _, _ := crowded(t)
	c, s := a.Game, a.main().scanner
	own, moving, foreign := c.Game.Fleets[1], c.Game.Fleets[2], c.Game.Fleets[4]
	all := s.ships(own)
	if all == 0 || !s.isShown(own) {
		t.Fatal("no ships")
	}
	a.Settings.ScanMode |= viewDesigns
	a.Settings.ScanFilter = 0
	if s.ships(own) != 0 || s.isShown(own) || s.ships(foreign) != all {
		t.Error("the designs are not filtered")
	}
	a.Settings.ScanFilter = 0xffff
	if s.ships(own) != all {
		t.Error("the designs that are chosen are not shown")
	}
	a.Settings.ScanMode |= viewClasses
	class := 0
	for n := range 16 {
		if a.Settings.ScanEnemyFilter = 1 << n; s.ships(foreign) == all {
			class++
		}
	}
	if class != 1 {
		t.Errorf("the fleet belongs to %d classes", class)
	}
	a.Settings.ScanMode = viewIdle
	if s.ships(own) != all || s.ships(moving) != 0 || s.ships(foreign) != all {
		t.Error("the filter for idle fleets")
	}
	c.Show(engine.ObjectFleet, moving.ID)
	if !s.isShown(moving) {
		t.Error("the commanded fleet is filtered")
	}
}

// TestDrawMap goes through the views, overlays and zooms; it reads the names,
// which are the only texts on the map.
func TestDrawMap(t *testing.T) {
	a, _, at := crowded(t)
	c, s := a.Game, a.main().scanner
	home := c.Me().HomePlanetID
	planet := c.Game.PlanetByID(home)
	name := c.PlanetName(home)
	c.Me().Relations[1] = engine.RelationNeutral
	a.Settings.PlayerColors = true

	// other planets around: of an enemy, of nobody, and one with everything in orbit
	near := 0
	for id, p := range c.Game.Positions {
		if uint16(id) == home || !s.toWindow(p).In(s.view()) {
			continue
		}
		if seen := c.Game.PlanetByID(uint16(id)); seen == nil {
			copied := *planet
			copied.ID, copied.InfoLevel, copied.PopulationEstimate = uint16(id), 3, 300
			copied.Owner = []uint16{1, client.None}[near%2]
			c.Game.Planets = append(c.Game.Planets, copied)
			near++
		}
	}
	if near < 2 {
		t.Fatal("no planets near the home planet")
	}
	c.Game.StarbaseDesigns[1] = c.Game.StarbaseDesigns[0]
	draw := func(shown bool) {
		t.Helper()
		got := false
		a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnText: func(p image.Point, text string) { got = got || text == name && p.In(s.view()) }})
		if got != shown {
			t.Errorf("zoom %d, mode %x: name written: %v", c.Zoom, a.Settings.ScanMode, got)
		}
	}
	thing := []func(){
		func() { c.Show(engine.ObjectPlanet, home) },
		func() { c.Show(engine.ObjectFleet, c.Game.Fleets[2].ID) },
		func() { place(c, engine.Point{X: at.X - 40, Y: at.Y + 10}, client.NearFleets) },
		func() { place(c, engine.Point{X: at.X + 60, Y: at.Y - 60}, client.NearMapObjects) },
		func() { place(c, engine.Point{X: at.X + 80, Y: at.Y + 60}, client.NearMapObjects) },
		func() { place(c, engine.Point{X: at.X + 30, Y: at.Y + 50}, client.NearMapObjects) },
	}
	for zoom := client.Zoom25; zoom <= client.Zoom400; zoom++ {
		for view := range uint16(6) {
			thing[(zoom+int(view))%len(thing)]()
			a.main().setZoom(zoom)
			s.center(at)
			a.Settings.ScanMode = view | viewRanges | viewMinefields | viewPaths | viewShipCounts | viewNames
			s.flash()
			draw(zoom >= client.Zoom75)
			a.Settings.ScanMode = view
			draw(false)
		}
	}

	// what a home planet alone does not show
	c.Me().Relations[1] = engine.RelationFriend
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitPacketPhysics
	a.Settings.ScanRadar = 50
	base := &c.Game.StarbaseDesigns[0][planet.StarbaseSlot()]
	base.Slots[0] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 2, Count: 1} // a stargate
	base.Slots[1] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 9, Count: 1} // and a mass driver
	base.SlotCount = 2
	planet.RouteTarget = 5
	planet.DriverTarget = 7
	c.Show(engine.ObjectPlanet, home)
	for view := range uint16(6) {
		a.Settings.ScanMode = view | viewRanges | viewNames
		draw(true)
	}
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitClaimAdjuster
	a.Settings.ScanMode = viewValue | viewNames
	draw(true)
}
