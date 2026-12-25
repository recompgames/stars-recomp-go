package ai

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// warfleet is a commander of kind 0 with a warfleet at a planet. Planet 5 is the one to attack, 0 has a starbase.
func warfleet(planet uint16, warships, bombers uint16) (*commander, *engine.Fleet) {
	c := world(0)
	c.limits = c.limitsFrom(4)
	c.Planets[0].Flags |= engine.PlanetHasStarbase
	c.info[5].attackWorth = 3
	f := c.addFleet(0, 0, planet)
	f.ShipCount[warship0], f.ShipCount[bomber0] = warships, bombers
	return c, f
}

func TestWarfleetAtHome(t *testing.T) {
	for people, want := range map[uint32]uint32{3100: 310, 2100: 140, 1100: 55, 1000: 0} {
		c, f := warfleet(0, 4, 6)
		c.Data = gameData(t) // the hold of a freighter
		c.addDesign(0, warship0, hullSuperFreighter, engine.PartsEngines, 0)
		c.Planets[0].SurfaceCargo[engine.CargoColonists] = people
		c.orderWarfleet0(f)
		if got := f.Cargo[engine.CargoColonists]; got != want || !headsForTarget(f, engine.WaypointPlanet, 5) {
			t.Errorf("%d people: %d aboard, want %d; %+v", people, got, want, f.Waypoints)
		}
	}
	c, f := warfleet(0, 3, 6)
	c.orderWarfleet0(f)
	if len(c.orders) != 0 {
		t.Error("a weak fleet leaves home")
	}
	// Without enough bombers a big fleet goes sometimes, but never at a low level.
	went := func(level uint8) (times int) {
		for n := range int32(50) {
			c, f := warfleet(0, 200, 0)
			c.player().StatusFlags = engine.PlayerStatusComputer | level<<engine.PlayerAILevelShift
			c.Random = engine.Random{A: 1000 * (n + 1), B: 77 * (n + 1)}
			if c.orderWarfleet0(f); len(f.Waypoints) == 2 {
				times++
			}
		}
		return times
	}
	if times := went(1); times != 0 {
		t.Errorf("at level 1 it goes %d times", times)
	}
	if times := went(3); times < 35 || times == 50 { // 1 - 0.5 * 0.3 * 0.3
		t.Errorf("at level 3 it goes %d times of 50, want most but not all", times)
	}
}

func TestWarfleetElsewhere(t *testing.T) {
	c, f := warfleet(5, 2, 2) // lands its people on planet 5
	c.Data = gameData(t)
	c.addDesign(0, warship0, hullSuperFreighter, engine.PartsEngines, 0)
	f.Cargo[engine.CargoColonists] = 500
	c.Planets[5].PopulationEstimate = 1
	c.orderWarfleet0(f)
	if len(c.orders) != 1 || c.orders[0].Kind != files.OrderCargoWords && c.orders[0].Kind != files.OrderCargoBytes || f.Cargo[engine.CargoColonists] != 250 {
		t.Errorf("no landing: orders %v, %d aboard", kinds(c.orders), f.Cargo[engine.CargoColonists])
	}

	c, f = warfleet(2, 1, 0) // too weak: home
	c.orderWarfleet0(f)
	if !headsForTarget(f, engine.WaypointPlanet, 0) {
		t.Errorf("a weak fleet does not go home: %+v", f.Waypoints)
	}

	c, f = warfleet(2, 2, 2) // nothing to attack but a fleet
	c.info[5].attackWorth = 0
	c.orderWarfleet0(f)
	if len(c.orders) != 0 {
		t.Error("a fleet without a target goes")
	}
	enemy := c.addFleet(1, 0, 4, 1)
	c.orderWarfleet0(f)
	if !headsForTarget(f, engine.WaypointFleet, enemy.ID) {
		t.Errorf("it does not go for the enemy fleet: %+v", f.Waypoints)
	}
	c.orderWarfleet0(f)
	if len(c.orders) != 1 {
		t.Error("it stops chasing")
	}

	c, f = warfleet(2, 2, 2) // on its way to a planet that is its own by now
	f.Waypoints = append(f.Waypoints, c.waypointAtPlanet(3))
	f.Waypoints[1].Flags |= engine.WaypointKeepsPlace
	f.Waypoints[1].Orders[2] = 7
	c.Planets[3].Owner = 1
	c.orderWarfleet0(f)
	if len(c.orders) != 0 {
		t.Error("a fleet leaves its way to a foreign planet")
	}
	c.Planets[3].Owner = 0
	c.orderWarfleet0(f)
	if w := f.Waypoints[1]; w.TargetID != 5 || w.Orders[2] != 7 || w.Flags&engine.WaypointKeepsPlace == 0 {
		t.Errorf("the next target is not planet 5 with the remains of the old waypoint: %+v", w)
	}

	c, f = warfleet(2, 2, 2) // loads people of an own planet without a starbase
	c.Data = gameData(t)
	c.addDesign(0, warship0, hullSuperFreighter, engine.PartsEngines, 0)
	c.Planets[2].Owner, c.Planets[2].SurfaceCargo[engine.CargoColonists] = 0, 1005
	c.orderWarfleet0(f)
	if got := f.Cargo[engine.CargoColonists]; got != 201 {
		t.Errorf("%d colonists aboard, want 201", got)
	}
}

func TestNubiansStay(t *testing.T) {
	c := world(0)
	c.Header.Turn = 90
	for slot, hull := range map[int]uint16{raider0: hullNubian, raiderLast0: hullDestroyer} {
		c.addDesign(0, slot, hull, engine.PartsEngines, 0).TotalRemaining = 1
	}
	if plan := c.countShips0(); plan.outdated[raider0] || !plan.outdated[raiderLast0] {
		t.Errorf("outdated: %v, want only slot 15", plan.outdated)
	}
}

func TestColonyShipsKind0(t *testing.T) {
	for _, test := range []struct {
		turn, people uint16
		level        uint8
		want         int
	}{{4, 4000, 3, 0}, {10, 100, 3, 2}, {30, 100, 3, 1}, {30, 1000, 3, 3}, {30, 1000, 1, 2}, {30, 1000, 0, 1}} {
		c := world(0)
		c.Header.Turn = test.turn
		c.player().StatusFlags = engine.PlayerStatusComputer | test.level<<engine.PlayerAILevelShift
		c.player().GrowthRate = 20
		c.player().Attrs[0] = 7 // more resources from the people
		c.Planets[0].SurfaceCargo[engine.CargoColonists] = uint32(test.people)
		c.selectPlanet(0)
		c.openQueue()
		c.closeQueue(c.queueColonyShips0(&c.Planets[0], &plan0{wantsColonyShip: true}))
		if got := queuedOf(&c.Planets[0], colonyShip); got != test.want {
			t.Errorf("%+v: %d colony ships", test, got)
		}
	}
}

func TestMineLayersMoveOn(t *testing.T) {
	lays, moves := 0, 0
	for n := range int32(60) {
		c := world(0)
		c.Random = engine.Random{A: 1000 * (n + 1), B: 77 * (n + 1)}
		f := c.addFleet(0, 0, 2, 7)
		switch isLaying := c.orderMineLayer0(f); {
		case isLaying && f.Waypoints[0].Task() == engine.TaskLayMines:
			lays++
		case !isLaying && len(f.Waypoints) == 2 && f.Waypoints[1].TargetID <= 4:
			moves++
		}
	}
	if lays+moves != 60 || moves == 0 || moves > 25 {
		t.Errorf("%d lay mines and %d move on, want one in five", lays, moves)
	}
}

func TestRichPlanetBuildsMoreBombers(t *testing.T) {
	for germanium, want := range map[uint32]int{4999: 6, 5000: 4} { // QUIRK: rich only without the third mineral
		c := rich(t, 0)
		c.limits = c.limitsFrom(4)
		c.Header.Turn = 3 // no colony ships
		c.Planets[0].SurfaceCargo = [4]uint32{5000, 5000, germanium, 1000}
		c.addDesign(0, bomber0, hullB52, engine.PartsEngines, 0)
		c.addFleet(0, 0, 0).ShipCount[warship0] = 4
		c.buildShips0(&c.Planets[0], &plan0{raider: noDesign, freighter: noDesign, bomber: bomber0, warship: noDesign, battleship: noDesign})
		if got := queuedOf(&c.Planets[0], bomber0); got != want {
			t.Errorf("%d germanium: %d bombers, want %d", germanium, got, want)
		}
	}
}

func TestWarfleetStopsLayingMines(t *testing.T) {
	c := world(0)
	c.addDesign(0, raider0, hullDestroyer, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 0)
	f.ShipCount[raider0] = 1
	f.Waypoints[0].SetTask(engine.TaskLayMines)
	lists := new(fleetLists)
	c.lookAtFleet0(f, lists)
	if f.Waypoints[0].Task() != engine.TaskNone || len(lists.own) != 1 {
		t.Errorf("task %d, %d own warfleets", f.Waypoints[0].Task(), len(lists.own))
	}
}

func TestRaidersGather(t *testing.T) {
	for _, test := range []struct {
		turn   uint16
		fleets int
		want   bool
	}{{120, 71, true}, {120, 60, false}, {121, 51, true}, {121, 40, false}} {
		c := world(0)
		c.Header.Turn = test.turn
		c.addDesign(0, raider0, hullDestroyer, engine.PartsEngines, 0)
		c.addFleet(0, 0, 1).ShipCount[raider0] = 1
		f := c.addFleet(0, 1, 1)
		f.ShipCount[raider0] = 1
		f.X, f.PlanetID, f.Waypoints[0].X = f.X+10, none, f.X+10
		c.orderRaiders0(f, &plan0{raider: raider0}, test.fleets, new(fleetLists))
		if got := headsForTarget(f, engine.WaypointFleet, c.Fleets[0].ID); got != test.want {
			t.Errorf("%+v: follows %v", test, got)
		}
	}
}
