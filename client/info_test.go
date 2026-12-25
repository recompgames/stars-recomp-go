package client

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestPlanetWithDock(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	home := c.Me().HomePlanetID
	c.ShowHome()
	// one dock: both ways lead back to it
	if c.PlanetWithDock(true) != home || c.PlanetWithDock(false) != home {
		t.Error("the only dock is not found")
	}
	base := c.Game.PlanetByID(home)
	first, last := *base, *base
	first.ID, last.ID = home-1, home+1
	fort := *base
	fort.ID, fort.StarbaseLow = home+2, fort.StarbaseLow&^15|9
	c.Game.StarbaseDesigns[c.Player][9] = engine.ShipDesign{Hull: 32} // an orbital fort builds no ships
	c.Game.Planets = []engine.Planet{first, *base, last, fort}
	for _, step := range []struct{ at, next, before uint16 }{{home - 1, home, home + 1}, {home, home + 1, home - 1}, {home + 1, home - 1, home}} {
		c.ID = step.at
		if next, before := c.PlanetWithDock(true), c.PlanetWithDock(false); next != step.next || before != step.before {
			t.Errorf("from %d to %d and %d", step.at, next, before)
		}
	}
	c.Game.Planets = nil
	if c.PlanetWithDock(true) != None || c.PlanetWithDock(false) != None {
		t.Error("a dock where there is none")
	}
}

func TestIdleAndHeading(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	own := *c.Game.Fleets[0]
	own.Waypoints = own.Waypoints[:1:1]
	for task, want := range map[uint16]bool{0: true, engine.TaskTransport: true, engine.TaskPatrol: false, engine.TaskScrap: false} {
		own.Waypoints[0].SetTask(task)
		if c.Idle(&own) != want {
			t.Errorf("task %d: idle %v", task, !want)
		}
	}
	own.Waypoints = append(own.Waypoints, own.Waypoints[0])
	if c.Idle(&own) {
		t.Error("a fleet with a route is idle")
	}
	other := engine.Fleet{Owner: c.Player + 1, Heading: [2]uint8{engine.FleetHeadingBias + 5, engine.FleetHeadingBias - 7}, LastMove: 16 | 6}
	if !c.Idle(&other) { // the filter shows those that move
		t.Error("a foreign fleet that moves is not shown")
	}
	if dx, dy, warp, known := Heading(&other); dx != 5 || dy != -7 || warp != 6 || !known {
		t.Error("heading", dx, dy, warp, known)
	}
	other.LastMove = 0
	if _, _, _, known := Heading(&other); known || c.Idle(&other) {
		t.Error("a fleet that never moved has a heading")
	}
}

func TestFind(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	home := c.Me().HomePlanetID
	name := c.PlanetName(home)
	for _, typed := range []string{name, name[:len(name)-1]} {
		c.nothingSelected()
		if !c.Find(typed) || c.Place.Planet != home || c.Place.First != NearPlanets {
			t.Errorf("%q leads to %+v", typed, c.Place)
		}
	}
	want := c.Game.Fleets[1]
	for _, typed := range []string{"Fleet #2", "fleet 2", "#2", " 2", "2nd", c.FleetName(want.ID)} {
		c.nothingSelected()
		if !c.Find(typed) || c.Place.First != NearFleets || c.Game.Fleets[c.Place.Fleet] != want {
			t.Errorf("%q leads to %+v", typed, c.Place)
		}
	}
	for _, typed := range []string{"no such thing", "#02", "600", "fleet"} {
		if c.Find(typed) {
			t.Errorf("%q is found", typed)
		}
	}
	// a name of its own
	c.Game.Fleets[0].Name = "Armada"
	if !c.Find("armada") || c.Place.Fleet != 0 {
		t.Error("the fleet with a name is not found")
	}
}

func TestEmptyExchange(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.halfOfTransfer(cargoChange{id: 1})
	c.halfOfTransfer(cargoChange{id: 2})
	if len(c.Log()) != 0 || c.waitingCargo != nil {
		t.Error("an exchange of nothing is logged")
	}
}
