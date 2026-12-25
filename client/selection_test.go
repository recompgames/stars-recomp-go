package client

import (
	"fmt"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestMapToPixels(t *testing.T) {
	for n, want := range []int16{25, 37, 50, 75, 100, 125, 150, 200, 400} {
		if got := MapToPixels(n+1, 100); got != want {
			t.Errorf("zoom %d: %d, not %d", n+1, got, want)
		}
	}
	for n, want := range []int16{400, 266, 200, 133, 100, 80, 66, 50, 25} {
		if got := PixelsToMap(n+1, 100); got != want {
			t.Errorf("pixels at zoom %d: %d, not %d", n+1, got, want)
		}
	}
	if MapToPixels(Zoom400, 10000) != -25536 {
		t.Error("the product does not wrap")
	}
}

// crowd is a game with this at one place: the home planet, the player's fleets 0 and 1, a foreign fleet
// and a packet; the own fleet 2 is far away.
func crowd(t *testing.T) (*Client, engine.Point) {
	c := openGolden(t, "turn_1", 1)
	home := c.Me().HomePlanetID
	at := c.Game.Positions[home]
	own := *c.Game.Fleets[0]
	fleet := func(owner, number uint16, at engine.Point, planet uint16) *engine.Fleet {
		f := own
		f.ID, f.Owner, f.X, f.Y, f.PlanetID = engine.FleetID(owner, number), owner, at.X, at.Y, planet
		f.Waypoints = []engine.Waypoint{{X: at.X, Y: at.Y, TargetID: planet, Flags: NearPlanets << 8}}
		return &f
	}
	far := engine.Point{X: at.X + 300, Y: at.Y + 7}
	c.Game.Fleets = []*engine.Fleet{fleet(0, 0, at, home), fleet(0, 1, at, home), fleet(0, 2, far, None), fleet(1, 4, at, home)}
	c.Game.MapObjects = []*engine.MapObject{{IDKind: engine.MapObjectID(engine.KindPacket, 0, 1), X: at.X, Y: at.Y}}
	return c, at
}

func (c *Client) state() string {
	return fmt.Sprint(c.Kind, c.ID, c.Place.First, c.Place.Fleet, c.Waypoint)
}

func TestClick(t *testing.T) {
	c, at := crowd(t)
	click := func(want string) {
		t.Helper()
		before := c.Place.At
		hit := c.Nearest(at, NearAll)
		c.SelectPlace(hit, true)
		c.Click(hit, before)
		if got := c.state(); got != want {
			t.Errorf("after the click %s, not %s", got, want)
		}
	}
	first, second := engine.FleetID(0, 0), engine.FleetID(0, 1)
	home := c.Me().HomePlanetID
	click(fmt.Sprint(0, None, NearPlanets, 0, None)) // only shows the place
	click(fmt.Sprint(engine.ObjectPlanet, home, NearPlanets, 0, None))
	click(fmt.Sprint(engine.ObjectFleet, first, NearPlanets, 0, 0))
	click(fmt.Sprint(engine.ObjectFleet, second, NearPlanets, 1, 0))
	click(fmt.Sprint(engine.ObjectPlanet, home, NearPlanets, 0, None))

	// Without the planet the fleets follow each other.
	c.Command(engine.ObjectFleet, second)
	c.Planet.Owner = 1
	hit := c.Place
	if !c.nextAtPlace(&hit) || c.Game.Fleets[hit.Fleet].ID != first {
		t.Error("the first fleet does not follow the last one")
	}
	c.Game.Fleets = c.Game.Fleets[1:]
	if hit = c.Place; c.nextAtPlace(&hit) {
		t.Error("a fleet follows itself")
	}
	c.ID = 400
	if c.nextAtPlace(&hit) {
		t.Error("something follows a fleet that is not there")
	}
}

func TestClickElsewhere(t *testing.T) {
	c, at := crowd(t)
	home := c.Me().HomePlanetID
	planet := func(owner uint16) { c.Game.PlanetByID(home).Owner = owner }
	c.Command(engine.ObjectFleet, engine.FleetID(0, 2)) // far away
	hit := c.Nearest(at, NearAll)
	planet(1)
	c.SelectPlace(hit, true)
	c.Click(hit, hit.At)
	if c.ID != engine.FleetID(0, 0) {
		t.Errorf("above a foreign planet %s is commanded", c.state())
	}
	c.Command(engine.ObjectFleet, engine.FleetID(0, 2))
	alone := hit
	alone.Kinds = NearPlanets
	c.Click(alone, alone.At)
	alone.Planet = 999
	c.Click(alone, alone.At)
	hit.First, hit.Fleet = NearFleets, 3 // a foreign fleet
	c.Click(hit, hit.At)
	hit.First = NearMapObjects
	c.Click(hit, hit.At)
	if c.ID != engine.FleetID(0, 2) {
		t.Errorf("%s is commanded", c.state())
	}
	c.Command(engine.ObjectFleet, 400)
	if c.ID != engine.FleetID(0, 2) || c.Command(engine.ObjectPlanet, 999) {
		t.Error("something that does not exist is commanded")
	}
	c.Game.Fleets = c.Game.Fleets[:1]
	c.Command(engine.ObjectFleet, engine.FleetID(0, 0))
	c.ID, c.At = 77, at
	hit = c.Nearest(at, NearAll)
	c.Click(hit, hit.At) // the commanded fleet is gone
	if c.ID != 77 {
		t.Error("a click where the commanded thing is gone does something")
	}
}

func TestThings(t *testing.T) {
	c, at := crowd(t)
	home, packet := c.Me().HomePlanetID, c.Game.MapObjects[0].IDKind
	hit := c.Nearest(at, NearAll)
	things := c.ThingsAt(hit)
	want := []Thing{{NearPlanets, home}, {NearFleets, engine.FleetID(0, 0)}, {NearFleets, engine.FleetID(0, 1)}, {NearFleets, engine.FleetID(1, 4)}, {NearMapObjects, packet}}
	if fmt.Sprint(things) != fmt.Sprint(want) {
		t.Fatalf("at the place are %v, not %v", things, want)
	}
	if c.NextThing(); c.Place.First != 0 || (c.PlaceThing() != Thing{}) {
		t.Error("there is a next thing where nothing is selected")
	}
	c.SelectPlace(hit, true)
	for n := 1; n <= len(want); n++ {
		c.NextThing()
		if got := c.PlaceThing(); got != want[n%len(want)] {
			t.Errorf("thing %d is %v", n, got)
		}
	}
	if c.Kind != engine.ObjectPlanet || c.ID != home {
		t.Errorf("%s is commanded", c.state())
	}
	for _, thing := range want {
		id, kind := c.ID, c.Kind
		if c.isOwn(thing) {
			id, kind = thing.ID, engine.ObjectFleet
			if thing.Kind == NearPlanets {
				kind = engine.ObjectPlanet
			}
		}
		c.ChooseHere(thing)
		if c.PlaceThing() != thing || c.ID != id || c.Kind != kind {
			t.Errorf("the panel's menu with %v: %s", thing, c.state())
		}
		c.Command(engine.ObjectFleet, engine.FleetID(0, 2))
		c.Choose(hit, thing)
		if own := c.isOwn(thing); own != (c.ID == thing.ID) {
			t.Errorf("the map's menu with %v: %s", thing, c.state())
		}
	}
	for n := range uint16(120) { // the menu ends, but not the button
		f := *c.Game.Fleets[0]
		f.ID = engine.FleetID(0, 5+n)
		c.Game.Fleets = append(c.Game.Fleets, &f)
	}
	if n, all := len(c.ThingsAt(hit)), len(c.thingsAt(hit, 1000, 1000)); n != 98 || all != 125 {
		t.Errorf("%d lines of %d", n, all)
	}
}

func TestShow(t *testing.T) {
	c, at := crowd(t)
	home := c.Me().HomePlanetID
	expect := func(what string, ok bool, kind, id uint16, place engine.Point) {
		t.Helper()
		if !ok || c.Kind != kind || c.ID != id || c.Place.At != place {
			t.Errorf("%s: %v %s at %v", what, ok, c.state(), c.Place.At)
		}
	}
	far, own := c.Game.Fleets[2], engine.FleetID(0, 2)
	expect("home", c.ShowHome(), engine.ObjectPlanet, home, at)
	if !c.HasPlanet() || c.Fleet.ID != engine.FleetID(0, 0) {
		t.Error("the first own fleet at the planet is not there")
	}
	expect("own fleet", c.Show(engine.ObjectFleet, own), engine.ObjectFleet, own, engine.Point{X: far.X, Y: far.Y})
	expect("foreign fleet", c.Show(engine.ObjectFleet, engine.FleetID(1, 4)), engine.ObjectFleet, own, at)
	foreign := (home + 1) % c.Game.Header.PlanetCount
	expect("another planet", c.Show(engine.ObjectPlanet, foreign), engine.ObjectFleet, own, c.Game.Positions[foreign])
	if c.Show(engine.ObjectFleet, 400) || c.Show(engine.ObjectPlanet, 5000) {
		t.Error("something that does not exist is shown")
	}
	c.Me().HomePlanetID = 5000
	expect("first planet", c.ShowHome(), engine.ObjectPlanet, home, at)
	c.Game.PlanetByID(home).Owner = 1
	expect("first fleet", c.ShowHome(), engine.ObjectFleet, engine.FleetID(0, 0), at)
	c.Game.Fleets = c.Game.Fleets[3:]
	if c.ShowHome() {
		t.Error("a home of nothing")
	}
}

func TestAim(t *testing.T) {
	c, _ := crowd(t)
	home := c.Me().HomePlanetID
	c.Command(engine.ObjectPlanet, home)
	c.Aim(home+1, false)
	c.Aim(home+2, true)
	p := c.Game.PlanetByID(home)
	if p.DriverTarget&engine.TargetPlanetMask != home+2 || p.RouteTarget&engine.TargetPlanetMask != home+3 {
		t.Errorf("the targets are %d and %d", p.DriverTarget, p.RouteTarget)
	}
	c.Aim(home, true)
	if p = c.Game.PlanetByID(home); p.RouteTarget&engine.TargetPlanetMask != 0 {
		t.Errorf("the planet itself as the target gives %d", p.RouteTarget)
	}
	if c.CanDrag(c.At) || c.DeleteWaypoint(true) || c.ChangeWarp(1) {
		t.Error("a planet has waypoints")
	}
}

func TestWaypointLimits(t *testing.T) {
	c, _ := crowd(t)
	c.Command(engine.ObjectFleet, engine.FleetID(0, 2))
	at := c.At
	if c.CanDrag(at) {
		t.Error("the place of the fleet can be dragged")
	}
	if !c.AddWaypoint(engine.Point{X: at.X + 60, Y: at.Y}) || !c.AddWaypoint(at) {
		t.Fatal("no waypoint")
	}
	if c.SelectWaypoint(0); !c.CanDrag(at) {
		t.Error("the later waypoint at the fleet cannot be dragged")
	}
	if c.Grab(); c.Waypoint != 2 {
		t.Errorf("waypoint %d is dragged", c.Waypoint)
	}
	c.Fleet.Waypoints[2].SetWarp(0)
	if c.ChangeWarp(-1) {
		t.Error("a warp below 0")
	}
	for len(c.Fleet.Waypoints) < MostWaypoints {
		c.Fleet.Waypoints = append(c.Fleet.Waypoints, c.Fleet.Waypoints[1])
	}
	shown := 0
	c.Notify = func(text int, _ ...int) { shown = text }
	if c.AddWaypoint(engine.Point{X: at.X, Y: at.Y + 90}) || shown != TextTooManyWaypoints {
		t.Error("too many waypoints")
	}
}

func TestWaypointOnObject(t *testing.T) {
	c, _ := crowd(t)
	c.Command(engine.ObjectFleet, engine.FleetID(0, 2))
	object := c.Game.MapObjects[0]
	object.X, object.Y = c.At.X+40, c.At.Y
	at := engine.Point{X: object.X, Y: object.Y}
	c.AddWaypoint(engine.Point{X: at.X + 2, Y: at.Y})
	if w := c.Fleet.Waypoints[1]; w.TargetKind() != engine.WaypointMapObject || w.TargetID != object.IDKind {
		t.Errorf("the target is %d %d", w.TargetKind(), w.TargetID)
	}
	near := engine.Point{X: at.X + 1, Y: at.Y}
	if hit := c.Drop(near, false); hit.At != at {
		t.Errorf("dropped near the object: %v", hit)
	}
	if hit := c.Drop(near, true); hit.At != near || hit.Waypoint != 1 {
		t.Errorf("dropped with exact: %v", hit)
	}
}

func TestNewLegThroughGates(t *testing.T) {
	c, _ := crowd(t)
	c.Command(engine.ObjectFleet, engine.FleetID(0, 0))
	home := *c.Game.PlanetByID(c.Me().HomePlanetID)
	base := &c.Game.StarbaseDesigns[0][home.StarbaseSlot()]
	base.Slots[base.SlotCount] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 6, Count: 1}
	base.SlotCount++
	c.Fleet.Cargo = [4]uint32{}
	home.ID++ // another own planet with the same starbase
	c.Game.Planets = append(slices.DeleteFunc(c.Game.Planets, func(p engine.Planet) bool { return p.ID >= home.ID }), home)
	w := c.Fleet.Waypoints[0]
	setTarget(&w, c.Game.Positions[home.ID], NearPlanets, home.ID)
	c.Fleet.Waypoints = append(c.Fleet.Waypoints[:1], w)
	if warp := c.legWarp(1); warp != engine.WarpStargate {
		t.Errorf("warp %d between two gates", warp)
	}
}
