package ui

import (
	"image"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestArea(t *testing.T) {
	var got image.Rectangle
	a := &area{draw: func(_ *widget.Canvas, r image.Rectangle) { got = r }}
	a.Rect = image.Rect(1, 2, 30, 40)
	a.Draw(&widget.Canvas{Image: ebiten.NewImage(50, 50), Scale: 1})
	if got != a.Rect || a.Handle(nil, widget.Event{}) {
		t.Error("the area is painted at", got)
	}
	a.handle = func(*widget.Stack, widget.Event) bool { return true }
	if !a.Handle(nil, widget.Event{}) {
		t.Error("the area gets no events")
	}
}

func TestKeyOf(t *testing.T) {
	for k, want := range map[ebiten.Key]widget.Event{
		ebiten.KeyF12: {Key: widget.KeyF1 + 11}, ebiten.KeyC: {Key: widget.KeyRune, Rune: 'c'}, ebiten.KeyDigit7: {Key: widget.KeyRune, Rune: '7'},
		ebiten.KeyEnter: {Key: widget.KeyEnter}, ebiten.KeyShiftLeft: {},
	} {
		if key, r := keyOf(k); key != want.Key || r != want.Rune {
			t.Errorf("%v: %v %q", k, key, r)
		}
	}
}

func TestDoubleClick(t *testing.T) {
	d := &deviceInput{}
	at := image.Pt(10, 10)
	d.tick = 100
	for n, step := range []struct {
		wait   int
		at     image.Point
		right  bool
		clicks int
	}{{0, at, false, 1}, {5, at, false, 2}, {5, at, false, 1}, {5, at.Add(image.Pt(50, 0)), false, 1}, {5, at.Add(image.Pt(50, 0)), true, 1}, {500, at, true, 1}} {
		d.tick += step.wait
		if e := d.down(step.at, step.right); e.Clicks != step.clicks || e.Pos != step.at || e.Right != step.right {
			t.Errorf("click %d: %+v", n, e)
		}
	}
}

// TestUnusedEvents: what the main window has no use for goes on.
func TestUnusedEvents(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	m := a.main()
	for _, e := range []widget.Event{{Kind: widget.KeyDown, Key: widget.KeyRune, Rune: 'x', Alt: true}, {Kind: widget.KeyDown, Key: widget.KeyRune, Rune: 'x'}, {Kind: widget.KeyDown, Key: widget.KeyLeft}} {
		if m.Shortcut(a.Stack, e) {
			t.Errorf("%+v is used", e)
		}
	}
	if m.typed('x') || m.Handle(a.Stack, widget.Event{Kind: widget.PointerDown}) || m.scanner.Handle(a.Stack, widget.Event{Kind: widget.KeyDown}) {
		t.Error("an event is used")
	}
	a.ShowGame(nil, "")
	if a.main().scanner.Handle(a.Stack, widget.Event{Kind: widget.PointerDown}) {
		t.Error("the empty map is used")
	}
	// values in a message
	a.Say(538, 7)
	expect(t, a, a.Text(538, 7))
}

func TestPointerIsDrawn(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	a.Assets.Cursors["SCANNERCUR"] = Cursor{ebiten.NewImage(32, 32), 15, 15}
	for _, touch := range []bool{false, true} {
		*in = events{{Kind: widget.PointerMove, Pos: a.main().scanner.view().Min.Add(image.Pt(5, 5)), Touch: touch}}
		update(t, a)
		a.Draw(ebiten.NewImage(1000, 720))
		want := ebiten.CursorModeHidden
		if touch {
			want = ebiten.CursorModeVisible
		}
		if got := ebiten.CursorMode(); got != want {
			t.Errorf("touch %v: mode %v", touch, got)
		}
	}
	ebiten.SetCursorMode(ebiten.CursorModeCaptured)
	a.layout = layoutPhone
	if a.Draw(ebiten.NewImage(1000, 720)); ebiten.CursorMode() != ebiten.CursorModeCaptured {
		t.Error("a phone has a pointer")
	}
	ebiten.SetCursorMode(ebiten.CursorModeVisible)
}

// TestStatusLines reads the lines below the map.
func TestStatusLines(t *testing.T) {
	a, in, at := crowded(t)
	c, s := a.Game, a.main().scanner
	status := func(want ...string) {
		t.Helper()
		number, x, y, name, distance := s.status(false)
		if got := []string{number, x, y, name, distance}; !slices.Equal(got, want) {
			t.Errorf("%q, not %q", got, want)
		}
	}
	home := c.Me().HomePlanetID
	planet := c.PlanetName(home)
	c.Show(engine.ObjectPlanet, home)
	status("ID #"+itoa(home+1), "X: "+itoa(at.X), "Y: "+itoa(at.Y), planet, "")
	place(c, engine.Point{X: at.X + 40, Y: at.Y}, client.NearFleets)
	status("", "X: "+itoa(at.X+40), "Y: "+itoa(at.Y), c.FleetName(engine.FleetID(0, 1)), "40.00 light years from "+planet)
	if _, _, _, _, distance := s.status(true); distance != "40.00 ly from "+planet {
		t.Error("in a narrow window:", distance)
	}
	c.Kind = 0
	status("", "X: "+itoa(at.X+40), "Y: "+itoa(at.Y), c.FleetName(engine.FleetID(0, 1)), "")
	selectNothing(c)
	status("", "", "", "", "")
	c.Show(engine.ObjectFleet, engine.FleetID(0, 1))
	c.AddWaypoint(engine.Point{X: at.X + 40, Y: at.Y + 90})
	status("WP #1", "X: "+itoa(at.X+40), "Y: "+itoa(at.Y+90), "Deep Space Waypoint", "90.00 light years from "+c.FleetName(c.ID))

	// a press without a move is a click: the next one goes to the thing under the waypoint
	spot := s.toWindow(engine.Point{X: at.X + 40, Y: at.Y + 90})
	in.press(t, a, widget.Event{Pos: spot})
	if s.drag != dragNothing || len(c.Fleet.Waypoints) != 2 || c.Fleet.Waypoints[1].Y != at.Y+90 {
		t.Error("a click changes the route")
	}
	// at a planet the waypoint gets the planet's name
	c.AddWaypoint(at)
	c.Place.First = client.NearWaypoints
	status("WP #2", "X: "+itoa(at.X), "Y: "+itoa(at.Y), planet, "40.00 light years from "+c.FleetName(c.ID))
	c.DeleteWaypoint(true)
	// there and back again
	c.AddWaypoint(engine.Point{X: at.X + 40, Y: at.Y})
	c.AddWaypoint(engine.Point{X: at.X + 40, Y: at.Y + 90})
	written(a)
}

func TestMoreDrawing(t *testing.T) {
	a, _, at := crowded(t)
	c, s := a.Game, a.main().scanner
	planet := c.Game.PlanetByID(c.Me().HomePlanetID)
	base := &c.Game.StarbaseDesigns[0][planet.StarbaseSlot()]
	base.Slots[0] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 2, Count: 1}
	base.Slots[1] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 9, Count: 1}
	base.SlotCount = 2
	planet.RouteTarget, planet.DriverTarget = 5, 7
	c.Game.Fleets[0].ShipCount[1], c.Game.Fleets[0].ShipCount[0] = 60, 5
	for _, hull := range []uint16{33, 32} { // a dock and an orbital fort
		base.Hull = hull
		for _, commanded := range []bool{true, false} {
			c.Show(engine.ObjectFleet, engine.FleetID(0, 1))
			if commanded {
				c.Show(engine.ObjectPlanet, planet.ID)
			}
			a.Settings.ScanMode = viewShipCounts
			a.Refresh()
			expect(t, a, c.ThingName(c.PlaceThing())+" Summary")
		}
	}
	if !s.aimsDriver(widget.Event{Shift: true}) {
		c.Show(engine.ObjectPlanet, planet.ID)
		if !s.aimsDriver(widget.Event{Shift: true}) {
			t.Error("the mass driver cannot be aimed")
		}
	}
	// the colours of the value: too hot, and good after terraforming
	c.Me().EnvLow, c.Me().EnvCenter, c.Me().EnvHigh = [3]int8{20, 20, 20}, [3]int8{40, 40, 40}, [3]int8{60, 60, 60}
	a.Settings.ScanMode = viewValue
	planet.EnvCurrent, planet.EnvOriginal = [3]uint8{99, 99, 99}, [3]uint8{99, 99, 99}
	expect(t, a, "-45%")
	planet.EnvCurrent, planet.EnvOriginal = [3]uint8{61, 40, 40}, [3]uint8{61, 40, 40}
	c.Me().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	expect(t, a, "-1%")
	planet.EnvCurrent, planet.EnvOriginal = [3]uint8{40, 40, 40}, [3]uint8{40, 40, 40}
	c.Me().TechLevels = [engine.TechFields]int8{}
	planet.EnvCurrent[0], planet.EnvOriginal[0] = 62, 62
	expect(t, a, "-2%")
	planet.InfoLevel = 2
	written(a)
	planet.InfoLevel, planet.Flags = engine.InfoLevelEverything, 0 // the starbase is gone
	a.Settings.ScanMode = viewShipCounts | viewDesigns             // and no design is chosen
	a.Settings.ScanFilter = 0
	written(a)
	if s.isShown(c.Game.Fleets[1]) {
		t.Error("a fleet is not filtered")
	}
	a.Settings.ScanMode = 0

	// several designs in one fleet
	place(c, at, client.NearFleets)
	c.Game.Fleets[0].ShipCount[2], c.Game.Fleets[0].ShipCount[3] = 1, 1
	c.Game.ShipDesigns[0][2], c.Game.ShipDesigns[0][3] = c.Game.ShipDesigns[0][0], c.Game.ShipDesigns[0][0]
	expect(t, a, a.Text(538, 67))
	a.drawFleet(&widget.Canvas{Image: ebiten.NewImage(32, 32), Scale: 1}, image.Point{}, c.Game.Fleets[0], true)

	c.Game.Header.GameName = [32]byte{}
	a.Settings.RecentFiles = nil
	if files := a.menus()[0].Items; files[len(files)-1].Text == "" || filepath.Base(a.GameName) != "GOLD.M1" {
		t.Error("the menu ends with a line")
	}
}
