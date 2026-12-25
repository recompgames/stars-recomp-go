package ai

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func TestWarfleetKind0(t *testing.T) {
	c := rich(t, 0)
	c.Header.Turn = 200
	c.play()
	if want := (fleetLimits{8, 4, 10, 3}); c.limits != want {
		t.Errorf("limits %v, want %v", c.limits, want)
	}
}

func TestWarfleetKind2(t *testing.T) {
	c := rich(t, 2)
	c.Header.Turn = 130
	c.play()
	if want := (fleetLimits{3, 1, 7, 2}); c.limits != want {
		t.Errorf("limits %v, want %v", c.limits, want)
	}
}

func queuedOf(p *engine.Planet, slot uint16) (count int) {
	for _, e := range p.Queue {
		if e.Class() == engine.ProdClassShip && e.Item() == slot {
			count += int(e.Quantity())
		}
	}
	return count
}

func TestScoutsKind1(t *testing.T) {
	for planets, want := range map[int]int{0: 0, 1: 1, 30: 1, 31: 2, 190: 7, 191: 5, 250: 6} {
		if got := scoutsAtStart(planets); got != want {
			t.Errorf("%d planets: %d scouts, want %d", planets, got, want)
		}
	}
	c := rich(t, 1)
	c.addDesign(0, scout, hullFrigate, engine.PartsEngines, 0).TotalRemaining = 1
	c.Header.Turn, c.Header.PlanetCount = 0, 250
	c.info = make([]planetInfo, 250)
	c.buildShips1(&c.Planets[0], &plan1{freighter: noDesign, bomber: noDesign, battleship: noDesign, oldWarship: noDesign, destroyer: noDesign, rogue: noDesign})
	if got := queuedOf(&c.Planets[0], scout); got != 6 {
		t.Errorf("250 planets: %d scouts, want 6", got)
	}
}

func TestLaterScoutsKind1(t *testing.T) {
	for _, test := range []struct {
		name             string
		remaining, built uint32
		hull             uint16
		want             bool
	}{
		{"few", 3, 10, hullFrigate, true},
		{"enough", 25, 25, hullFrigate, false},
		{"too many are lost", 3, 30, hullFrigate, false},
		{"old hull", 3, 10, hullScout, false},
	} {
		c := rich(t, 1)
		c.Header.PlanetCount = 100
		d := c.addDesign(0, scout, test.hull, engine.PartsEngines, 0)
		d.TotalRemaining, d.TotalBuilt = test.remaining, test.built
		c.selectPlanet(0)
		c.openQueue()
		got := c.queueScouts1()
		c.closeQueue(got)
		if got != test.want || (queuedOf(&c.Planets[0], scout) == 1) != test.want {
			t.Errorf("%s: queued %v, want %v", test.name, got, test.want)
		}
	}
}

func TestDesignLife(t *testing.T) {
	c := world(0)
	for turn, want := range map[uint16]uint16{119: 50, 120: 70, 199: 70, 200: 100} {
		if c.Header.Turn = turn; c.designLife() != want {
			t.Errorf("turn %d: %d, want %d", turn, c.designLife(), want)
		}
	}
}

func TestPlanetAhead(t *testing.T) {
	c := world(0)
	f := c.addFleet(0, 0, 2, 1)
	if got := planetAhead(f); got != 2 {
		t.Errorf("waiting: %d, want 2", got)
	}
	f.Waypoints = append(f.Waypoints, c.waypointAtPlanet(4))
	if got := planetAhead(f); got != 4 {
		t.Errorf("under way: %d, want 4", got)
	}
	f.Waypoints[1].Flags = engine.WaypointSpace
	if got := planetAhead(f); got != none {
		t.Errorf("to space: %d, want none", got)
	}
}

func TestHubOf(t *testing.T) {
	c := world(0)
	f, home := c.addFleet(0, 7, 0, 1), &c.Planets[0]
	c.hubs.list = []engine.FreightHub{{PlanetID: 1, FleetCount: 0, FleetIDs: [8]uint16{f.ID}}, {PlanetID: 3, FleetCount: 2, FleetIDs: [8]uint16{99, f.ID}}}
	if got := c.hubOf(f, home); got != &c.Planets[3] {
		t.Errorf("hub at planet %d, want 3", got.ID)
	}
	c.hubs.list[1].PlanetID = 77 // not known
	if got := c.hubOf(f, home); got != home {
		t.Errorf("a hub that is not known: planet %d, want home", got.ID)
	}
}

func TestBudgetPay(t *testing.T) {
	b, d := budget{10, 10, 10, 10}, &engine.ShipDesign{Minerals: [3]uint16{5, 6, 7}, Resources: 8}
	if !b.pay(d, 3, 5) || b != (budget{7, 7, 6, 6}) {
		t.Errorf("three fifths leave %v, want 7 7 6 6", b)
	}
	if b.pay(d, 1, 1) {
		t.Error("6 pay for 7")
	}
	if !(&budget{}).isEnough() || (&budget{0, 0, 0, -1}).isEnough() {
		t.Error("0 is enough and -1 is not")
	}
}

// The unowned planet 2 has minerals, so remote miners at planet 1 go there.
func TestMinersGoOn(t *testing.T) {
	for _, kind := range []uint8{1, 3} {
		c := world(kind)
		slot := miner1
		if kind == 3 {
			slot = miner3
		}
		c.addDesign(0, slot, hullMiner, engine.PartsEngines, 0)
		f := c.addFleet(0, 0, 1)
		f.ShipCount[slot] = 2
		order := func() {
			if kind == 1 {
				c.orderFleets1(nil, new(fleetLists))
			} else {
				var home *engine.Planet
				c.orderFleet3(f, &home, new(fleetLists))
			}
		}
		order() // nothing is worth it
		c.info[1].unownedWorth, c.info[2].unownedWorth = 4, 40
		order() // still good
		if len(c.orders) != 0 {
			t.Fatalf("kind %d: the miners leave a good planet or go to a bad one", kind)
		}
		c.info[1].unownedWorth = worthTaken | 3
		order() // taken counts too
		c.info[1].unownedWorth = 3
		order()
		if !headsForTarget(f, engine.WaypointPlanet, 2) || f.Waypoints[1].Task() != engine.TaskRemoteMining || f.Waypoints[1].Warp() != 6 {
			t.Errorf("kind %d: the miners do not go to planet 2: %+v", kind, f.Waypoints)
		}
		if c.info[1].unownedWorth != 0 || c.info[2].unownedWorth != 40|worthTaken {
			t.Errorf("kind %d: worth %d and %d", kind, c.info[1].unownedWorth, c.info[2].unownedWorth)
		}
		space := c.addFleet(0, 1, 1)
		space.PlanetID = none
		c.sendMinerOn(space)
		if len(space.Waypoints) != 1 {
			t.Errorf("kind %d: miners in space got an order", kind)
		}
	}
}

func TestMinersFirstLook(t *testing.T) {
	mining := func(c *commander, planet uint16) *engine.Fleet {
		f := c.addFleet(0, 0, planet, 0, 0, 1)
		f.Waypoints[0].SetTask(engine.TaskRemoteMining)
		return f
	}
	c := world(1)
	mining(c, 1)
	c.lookAtFleet1(c.Fleets[0], new(fleetLists))
	if c.info[1].unownedWorth != worthTaken || len(c.orders) != 0 {
		t.Error("the planet of the miners is not taken")
	}
	c = world(1)
	f := mining(c, 5)
	c.lookAtFleet1(f, new(fleetLists))
	if f.Waypoints[0].Task() != engine.TaskNone {
		t.Error("miners go on at a planet of somebody else")
	}
	c = world(1)
	f = mining(c, 1)
	f.PlanetID = none
	c.lookAtFleet1(f, new(fleetLists))
	if c.info[1].unownedWorth != 0 {
		t.Error("miners in space took a planet")
	}
	f.Waypoints = append(f.Waypoints, c.waypointAtPlanet(3))
	f.Waypoints[1].SetTask(engine.TaskScrap)
	c.lookAtFleet1(f, new(fleetLists))
	if c.info[3].unownedWorth != worthTaken || f.Waypoints[1].Task() != engine.TaskRemoteMining || len(c.orders) != 0 {
		t.Errorf("miners on their way: worth %d, task %d, %d orders", c.info[3].unownedWorth, f.Waypoints[1].Task(), len(c.orders))
	}
	c = rich(t, 3)
	f = c.addFleet(0, 0, 5)
	f.ShipCount[miner3] = 1
	f.Waypoints[0].SetTask(engine.TaskRemoteMining)
	c.play()
	if f.Waypoints[0].Task() != engine.TaskNone {
		t.Error("kind 3: miners go on at a planet of somebody else")
	}
}

// A fleet under way with colonists to planet 5, which is of player 1.
func transport(c *commander, slot int, hull uint16) *engine.Fleet {
	c.addDesign(0, slot, hull, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 1)
	f.ShipCount[slot] = 1
	f.Cargo[engine.CargoColonists] = 10
	f.Waypoints = append(f.Waypoints, c.waypointAtPlanet(5))
	return f
}

func TestCheckTarget(t *testing.T) {
	look := map[uint8]func(*commander, *engine.Fleet){1: (*commander).checkTarget1, 2: (*commander).checkTransport}
	freighter := map[uint8]int{1: freighter1, 2: freighter2}
	for kind, check := range look {
		type change func(c *commander, f *engine.Fleet)
		run := func(slot int, hull uint16, before change) (*commander, *engine.Fleet) {
			c := world(kind)
			f := transport(c, slot, hull)
			c.info[5].foreignWorth = 20
			before(c, f)
			check(c, f)
			return c, f
		}
		for _, slot := range []int{colonyShip, freighter[kind]} {
			hull := uint16(hullLargeFreighter)
			if slot == colonyShip {
				hull = hullColony
			}
			c, f := run(slot, hull, func(*commander, *engine.Fleet) {})
			if len(f.Waypoints) != 2 || f.Waypoints[1].Task() != engine.TaskTransport || f.Waypoints[1].Orders[engine.CargoColonists] != engine.OrderUnloadAll<<12 || c.info[5].foreignWorth != 20|worthTaken {
				t.Errorf("kind %d slot %d: no invasion: %+v", kind, slot, f.Waypoints)
			}
			_, f = run(slot, hull, func(_ *commander, f *engine.Fleet) { f.Cargo[engine.CargoColonists] = 0 })
			if len(f.Waypoints) != 1 {
				t.Errorf("kind %d slot %d: an empty fleet goes on", kind, slot)
			}
			_, f = run(slot, hull, func(c *commander, _ *engine.Fleet) { c.info[5].foreignWorth = 0 })
			if len(f.Waypoints) != 1 {
				t.Errorf("kind %d slot %d: a fleet goes to a planet where nobody can live", kind, slot)
			}
			c, f = run(slot, hull, func(c *commander, _ *engine.Fleet) { c.Planets[5].Owner = none })
			if len(f.Waypoints) != 2 || len(c.orders) != 0 {
				t.Errorf("kind %d slot %d: a planet that is free again stops the fleet", kind, slot)
			}
			c, f = run(slot, hull, func(c *commander, f *engine.Fleet) { f.Waypoints[1].Flags = engine.WaypointSpace })
			if stops := kind == 1 && slot == freighter1; (len(f.Waypoints) == 1) != stops {
				t.Errorf("kind %d slot %d: on the way to space it stops: %v, want %v", kind, slot, !stops, stops)
			}
			c, f = run(slot, hull, func(c *commander, f *engine.Fleet) { // it is there already
				f.PlanetID, f.Waypoints = 5, []engine.Waypoint{c.waypointAtPlanet(5)}
			})
			if len(f.Waypoints) != 1 || f.Waypoints[0].Task() != engine.TaskTransport {
				t.Errorf("kind %d slot %d: no landing where it is: %+v", kind, slot, f.Waypoints)
			}
		}
		c, _ := run(colonyShip, hullColony, func(c *commander, f *engine.Fleet) { c.Planets = c.Planets[:5] })
		if len(c.orders) != 0 && kind == 1 {
			t.Errorf("kind %d: a target that is not known stops colonists", kind)
		}
		c, _ = run(battleship2, hullBattleship, func(*commander, *engine.Fleet) {})
		if kind == 2 && len(c.orders) != 0 {
			t.Error("warships are no transport")
		}
	}
}

// Bombers go only when they are enough, and leave a foreign planet only when warships come.
func TestBombersWait(t *testing.T) {
	setup := func(planet uint16, bombers, battleships uint16) (*commander, *engine.Fleet) {
		c := world(1)
		c.Planets[0].Flags |= engine.PlanetHasStarbase
		c.limits = c.limitsOfTurn()
		c.info[5].attackWorth = 1
		c.Planets[4].Owner = 1
		f := c.addFleet(0, 0, planet)
		f.ShipCount[bomber1], f.ShipCount[battleship1] = bombers, battleships
		return c, f
	}
	goes := func(c *commander, f *engine.Fleet) bool {
		lists := new(fleetLists)
		for _, f := range c.Fleets {
			if f.Owner != c.me {
				lists.enemies = prepend(lists.enemies, f)
			}
		}
		c.orderFleets1(&c.Planets[0], lists)
		return headsForTarget(f, engine.WaypointPlanet, 5)
	}
	if goes(setup(0, 5, 1)) || goes(setup(0, 6, 0)) || !goes(setup(0, 6, 1)) {
		t.Error("at home it takes 6 bombers and 1 battleship")
	}
	if !goes(setup(1, 1, 0)) {
		t.Error("at a free planet bombers go on")
	}
	if goes(setup(4, 1, 0)) {
		t.Error("bombers leave the planet that they bomb")
	}
	c, f := setup(4, 1, 0)
	c.addFleet(1, 0, 4, 1)
	c.addDesign(1, 0, hullBattleship, engine.PartsEngines, 0)
	if goes(c, f) {
		t.Error("the designs of the other player count")
	}
	c.addDesign(0, 0, hullBattleship, engine.PartsEngines, 0)
	if !goes(c, f) {
		t.Error("bombers wait for the warships that come")
	}
	c, f = setup(1, 1, 0)
	c.info[5].attackWorth = 0
	if goes(c, f) {
		t.Error("bombers go without a target")
	}
	f.PlanetID = none
	c.attackWhenReady(f, nil, true, new(fleetLists))
	if len(f.Waypoints) != 1 {
		t.Error("bombers in space without a home go")
	}
}

func TestColonizersWithoutPeople(t *testing.T) {
	order := map[uint8]func(*commander, *engine.Fleet){
		1: func(c *commander, f *engine.Fleet) { c.orderColonizer1(f, &c.Planets[0]) },
		2: func(c *commander, f *engine.Fleet) {
			var home *engine.Planet
			c.orderFleet2(f, &home, new(fleetLists))
		},
		3: func(c *commander, f *engine.Fleet) {
			var home *engine.Planet
			c.orderFleet3(f, &home, new(fleetLists))
		},
		7: (*commander).settle7,
	}
	for kind, give := range order {
		setup := func(planet uint16, engineItem uint8, base bool) (*commander, *engine.Fleet) {
			c := world(kind)
			hull := uint16(hullColony)
			if kind == 2 {
				hull = hullMediumFreighter
			}
			c.addDesign(0, colonyShip, hull, engine.PartsEngines, 0).Slots[0].Item = engineItem
			c.Planets[0].SurfaceCargo[engine.CargoColonists] = 40
			if base {
				c.Planets[0].Flags |= engine.PlanetHasStarbase
			}
			f := c.addFleet(0, 0, planet, 0, 1)
			c.selectFleet(f.ID)
			return c, f
		}
		c, f := setup(0, 3, true)
		give(c, f)
		if waits := kind != 7; (f.Waypoints[0].Task() == engine.TaskNone) != waits || len(f.Waypoints) != 1 {
			t.Errorf("kind %d: at a starbase without people: %+v", kind, f.Waypoints)
		}
		c, f = setup(2, 3, true)
		give(c, f)
		if !headsForTarget(f, engine.WaypointPlanet, 0) {
			t.Errorf("kind %d: an empty colony ship does not go home", kind)
		}
		c, f = setup(2, 3, false)
		give(c, f)
		if f.Waypoints[0].Task() != engine.TaskScrap {
			t.Errorf("kind %d: without a starbase to go to it is not scrapped", kind)
		}
		c, f = setup(2, 1, true)
		give(c, f)
		if scrapped := f.Waypoints[0].Task() == engine.TaskScrap; scrapped != (kind != 7) {
			t.Errorf("kind %d: with a bad engine it is scrapped: %v", kind, scrapped)
		}
		c = rich(t, kind) // enough people
		hull := uint16(hullColony)
		if kind == 2 {
			hull = hullMediumFreighter
		}
		c.addDesign(0, colonyShip, hull, engine.PartsEngines, 0)
		f = c.addFleet(0, 0, 0, 0, 1)
		c.selectFleet(f.ID)
		c.Planets[2].InfoLevel = 3
		give(c, f)
		if got, want := f.Cargo[engine.CargoColonists], map[uint8]uint32{1: 25, 2: 150, 3: 25, 7: 25}[kind]; got != want || f.Waypoints[len(f.Waypoints)-1].Task() != engine.TaskColonize {
			t.Errorf("kind %d: %d aboard, want %d, and %+v", kind, got, want, f.Waypoints)
		}
	}
	c := world(2) // the colony ship of the start
	c.addDesign(0, colonyShip, hullColony, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 0, 0, 1)
	order[2](c, f)
	if f.Waypoints[0].Task() != engine.TaskScrap {
		t.Error("kind 2 keeps the colony ship of the start")
	}
}

func TestStrandedScouts(t *testing.T) {
	for kind, item := range map[uint8]uint8{2: 9, 3: 1, 7: 1} {
		for fuel, want := range map[uint32]uint16{1: engine.TaskScrap, 2: engine.TaskNone} {
			c := world(kind)
			c.addDesign(0, scout, hullScout, engine.PartsEngines, 0).Slots[0].Item = item
			f := c.addFleet(0, 0, 2, 1)
			f.Fuel = fuel
			home := &c.Planets[0]
			switch kind {
			case 2:
				c.orderFleet2(f, &home, new(fleetLists))
			case 3:
				c.orderFleet3(f, &home, new(fleetLists))
			case 7:
				c.selectFleet(f.ID)
				c.explore7(f)
			}
			if got := f.Waypoints[0].Task(); got != want {
				t.Errorf("kind %d with %d fuel: task %d, want %d", kind, fuel, got, want)
			}
		}
	}
	c := world(2)
	c.addDesign(0, scout, hullScout, engine.PartsEngines, 0).Slots[0].Item = 9
	f := c.addFleet(0, 0, 2, 1)
	f.Waypoints = append(f.Waypoints, c.waypointAtPlanet(4))
	home := &c.Planets[0]
	c.orderFleet2(f, &home, new(fleetLists))
	if f.Waypoints[0].Task() != engine.TaskScrap {
		t.Error("kind 2: a scout without fuel on its way is not scrapped")
	}
}

func TestFreighterWithoutHomeEndsOrders(t *testing.T) {
	for kind, slot := range map[uint8]int{1: freighter1, 2: freighter2, 3: freighter2} {
		c := rich(t, kind)
		c.Planets[0].Flags &^= engine.PlanetHasStarbase
		c.own = nil
		c.addDesign(0, slot, hullLargeFreighter, engine.PartsEngines, 0)
		c.addDesign(0, mineLayer1, hullFrigate, engine.PartsEngines, 0)
		c.addDesign(0, scout, hullScout, engine.PartsEngines, 0)
		c.addFleet(0, 0, 0).ShipCount[slot] = 1
		next := c.addFleet(0, 1, 2, 1)
		if kind == 1 {
			next.ShipCount = [shipDesigns]uint16{mineLayer1: 1}
			c.orderFleets1(nil, new(fleetLists))
		} else {
			next.Fuel = 1
			c.play()
		}
		if len(next.Waypoints) != 1 || next.Waypoints[0].Task() != engine.TaskNone {
			t.Errorf("kind %d: the fleet behind the freighter has an order", kind)
		}
	}
}

func TestFleetsOfTheStartKind1(t *testing.T) {
	for slot, hull := range map[int]uint16{miner1: hullMiner, freighter1: hullLargeFreighter} {
		c := world(1)
		c.Header.Turn = 0
		c.addDesign(0, slot, hull, engine.PartsEngines, 0)
		f := c.addFleet(0, 0, 0)
		f.ShipCount[slot] = 1
		c.orderFleets1(&c.Planets[0], new(fleetLists))
		if f.Waypoints[0].Task() != engine.TaskScrap {
			t.Errorf("slot %d is not scrapped in the first turn", slot)
		}
	}
	c := world(1)
	c.player().TechLevels[engine.TechConstruction] = 6
	c.addDesign(0, scout, hullScout, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 0, 1)
	c.orderFleets1(&c.Planets[0], new(fleetLists))
	if f.Waypoints[0].Task() != engine.TaskScrap {
		t.Error("an old scout is not scrapped when there is a better one")
	}
	c = world(1)
	f = c.addFleet(0, 0, 0)
	f.ShipCount[mineLayer1] = 1
	c.orderFleets1(&c.Planets[0], new(fleetLists))
	if f.Waypoints[0].Task() != engine.TaskLayMines || f.Waypoints[0].Orders[0] != 5 {
		t.Errorf("mine layers do not lay mines for 5 years: %+v", f.Waypoints[0])
	}
}

func TestInvadeWithColonyShips(t *testing.T) {
	c := world(1)
	for n := 1; n < 5; n++ {
		c.Planets[n].Owner = 1
	}
	c.info[4] = planetInfo{attackWorth: 1, foreignWorth: 9}
	c.addDesign(0, colonyShip, hullColony, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 2, 0, 1)
	f.Cargo[engine.CargoColonists] = 25
	c.orderColonizer1(f, nil)
	if len(f.Waypoints) != 1 {
		t.Error("without a home there is no target")
	}
	c.orderColonizer1(f, &c.Planets[0])
	if !headsForTarget(f, engine.WaypointPlanet, 4) || f.Waypoints[1].Task() != engine.TaskTransport || c.info[4].attackWorth != 1|worthTaken {
		t.Errorf("colonists do not invade planet 4: %+v", f.Waypoints)
	}
}

func TestSmallPlanetKind1(t *testing.T) {
	c := world(1)
	p := &c.Planets[0]
	c.setSmallPlanet1(p, 3000)
	if p.Installations2&engine.PlanetLeftoverResearchOnly == 0 || !slices.Equal(kinds(c.orders), []uint8{files.OrderPlanetSettings}) {
		t.Errorf("a small planet gives to research: orders %v", kinds(c.orders))
	}
	c.setSmallPlanet1(p, 3000)
	c.setSmallPlanet1(p, 200)
	if p.Installations2&engine.PlanetLeftoverResearchOnly != 0 || len(c.orders) != 2 {
		t.Errorf("a bigger planet gives nothing to research: %d orders", len(c.orders))
	}
}

func TestUninhabitableOwnPlanet(t *testing.T) {
	c := rich(t, 1)
	c.player().EnvLow, c.player().EnvHigh, c.player().EnvCenter = [3]int8{90, 90, 90}, [3]int8{98, 98, 98}, [3]int8{94, 94, 94}
	c.lookAtPlanet1(&c.Planets[0], new(plan1))
	if c.info[0].ownWorth != 1 {
		t.Error("kind 1 does not note a planet to supply")
	}
	c.info[0].ownWorth = 0
	if c.noteWorth(&c.Planets[0]) || c.info[0].ownWorth != 1 {
		t.Error("kinds 2 and 3 do not note a planet to supply")
	}
}

func TestBuildBombers(t *testing.T) {
	c := rich(t, 1)
	c.limits = c.limitsOfTurn()
	f := c.addFleet(0, 0, 0)
	f.ShipCount[battleship1], f.ShipCount[bomber1] = 3, 6 // slot 4 is a warship of kind 0
	c.addDesign(0, bomber1, hullStealthBomber, engine.PartsEngines, 0)
	plan := &plan1{freighter: noDesign, bomber: bomber1, battleship: noDesign, oldWarship: noDesign, destroyer: noDesign, rogue: noDesign}
	c.buildShips1(&c.Planets[0], plan)
	if got := queuedOf(&c.Planets[0], bomber1); got != 4 {
		t.Errorf("kind 1: %d bombers, want 4", got)
	}
	c = rich(t, 2)
	c.limits = c.limitsOfTurn()
	f = c.addFleet(0, 0, 0)
	f.ShipCount[battleship2], f.ShipCount[bomber2+1] = 2, 6
	c.addDesign(0, bomber2, hullB17, engine.PartsEngines, 0)
	c.selectPlanet(0)
	c.openQueue()
	c.closeQueue(c.build2(&c.Planets[0], &designs2{cruiser: noDesign, freighter: noDesign, bomber: bomber2, battleship: noDesign}))
	if got := queuedOf(&c.Planets[0], bomber2); got != 4 {
		t.Errorf("kind 2: %d bombers, want 4", got)
	}
}

func TestStockIsLimited(t *testing.T) {
	for _, test := range []struct {
		price   uint16
		wanted  uint16
		queue   uint16 // of what is queued already
		ships   int
		isPaid  bool
		perShip string
	}{{1, 9, 0, 5, true, "cheap"}, {1, 0, 0, 0, true, "enough"}, {400, 9, 0, 2, false, "two can be paid"}, {1, 9, 9999, 0, false, "the queue takes all"}} {
		c := rich(t, 1)
		c.Planets[0].SurfaceCargo[0], c.Planets[0].MineralConcentration = 1000, [3]uint8{}
		d := c.addDesign(0, 5, hullBattleship, engine.PartsEngines, 0)
		d.Minerals[0] = test.price
		if test.queue != 0 {
			other := c.addDesign(0, 6, hullBattleship, engine.PartsEngines, 0)
			other.Minerals[0] = test.queue
			c.Planets[0].Queue = []engine.ProdItem{shipItem(6, 1)}
		}
		c.selectPlanet(0)
		c.openQueue()
		some, paid := c.keepInStock(&c.Planets[0], 5, test.wanted)
		c.closeQueue(some)
		if got := queuedOf(&c.Planets[0], 5); got != test.ships || paid != test.isPaid || some != (test.ships > 0) {
			t.Errorf("%s: %d ships, paid %v; want %d, %v", test.perShip, got, paid, test.ships, test.isPaid)
		}
	}
}

func TestPlayKind7(t *testing.T) {
	c := rich(t, 7)
	c.colonizeStatesNote = true
	c.addDesign(0, scout, hullScout, engine.PartsEngines, 0)
	c.addDesign(0, colonyShip, hullColony, engine.PartsEngines, 0)
	c.addDesign(0, 5, hullBattleship, engine.PartsEngines, 0)
	for n := 1; n < 4; n++ {
		c.Planets[n].InfoLevel, c.Planets[n].Owner = 3, 1
	}
	c.Planets[3].Owner = none
	c.Planets = slices.Delete(c.Planets, 4, 5) // nobody was at planet 4 yet
	scouts := c.addFleet(0, 0, 0, 1)
	settlers := c.addFleet(0, 1, 0, 0, 1)
	busy := c.addFleet(0, 2, 0, 1)
	busy.Waypoints = append(busy.Waypoints, c.waypointAtPlanet(2))
	battleships := c.addFleet(0, 3, 0, 0, 0, 0, 0, 0, 1)
	for _, f := range []*engine.Fleet{scouts, settlers} {
		f.Fuel, f.Flags = 50, engine.FleetOrdered
	}
	c.play()
	if !headsForTarget(scouts, engine.WaypointPlanet, 4) {
		t.Errorf("the scout does not go to planet 4: %+v", scouts.Waypoints)
	}
	if !headsForTarget(settlers, engine.WaypointPlanet, 3) || settlers.Waypoints[1].Task() != engine.TaskColonize || settlers.Cargo[engine.CargoColonists] == 0 {
		t.Errorf("the colony ship does not settle planet 3: %+v", settlers)
	}
	if !headsForTarget(busy, engine.WaypointPlanet, 2) || len(battleships.Waypoints) != 1 {
		t.Error("other fleets have new orders")
	}
	if c.player().ResearchPercent != 15 {
		t.Errorf("%d percent for research, want 15", c.player().ResearchPercent)
	}
	c = rich(t, 7)
	c.Header.Turn = 19
	c.play()
	if c.player().ResearchPercent != 0 {
		t.Error("research before turn 20")
	}
}

func TestDesignsAtTopTech(t *testing.T) {
	c := rich(t, 1)
	c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	c.player().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitSuperStealth
	c.player().TraitBits = 1 << 2 // advanced remote mining
	c.createDesigns1()
	for slot, hull := range map[int]uint16{colonyShip: hullColony, scout: hullFrigate, freighter1: hullRogue, freighterLast1: hullGalleon, miner1: hullMiner,
		mineLayer1: hullPrivateer, bomber1: hullStealthBomber, bomberLast1: hullStealthBomber, battleship1: hullBattleship, rogue1: hullRogue} {
		if d := c.design(slot); d.IsFree() || d.Hull != hull {
			t.Errorf("kind 1 slot %d: free %v, hull %d, want %d", slot, d.IsFree(), d.Hull, hull)
		}
	}
	c = rich(t, 2)
	c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	c.player().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitInnerStrength
	c.createDesigns2()
	for slot, hull := range map[int]uint16{colonyShip: hullMediumFreighter, scout: hullScout, freighter2: hullMediumFreighter, freighter2 + 1: hullSuperFreighter,
		mineLayer2: hullPrivateer, bomber2: hullB17, bomber2 + 1: hullB52, battleship2: hullBattleship} {
		if d := c.design(slot); d.IsFree() || d.Hull != hull {
			t.Errorf("kind 2 slot %d: free %v, hull %d, want %d", slot, d.IsFree(), d.Hull, hull)
		}
	}
}

func TestWarfleetsOfKinds2And3(t *testing.T) {
	for kind, ships := range map[uint8][shipDesigns]uint16{2: {bomber2: 2, battleship2 + 1: 3}, 3: {warfleet3 + 1: 2}} {
		order := (*commander).orderFleet2
		if kind == 3 {
			order = (*commander).orderFleet3
		}
		for _, enough := range []bool{true, false} {
			c := world(kind)
			c.Planets[0].Flags |= engine.PlanetHasStarbase
			c.info[5].attackWorth = 1
			f := c.addFleet(0, 0, 0)
			f.ShipCount = ships
			for slot := range ships {
				c.addDesign(0, slot, hullBattleship, engine.PartsEngines, 0)
			}
			if !enough {
				f.ShipCount = [shipDesigns]uint16{bomber2: 2, warfleet3: 1}
				if kind == 3 {
					f.ShipCount[bomber2] = 0
				}
			}
			home := &c.Planets[0]
			order(c, f, &home, new(fleetLists))
			if got := headsForTarget(f, engine.WaypointPlanet, 5); got != enough {
				t.Errorf("kind %d: goes %v, want %v", kind, got, enough)
			}
		}
	}
}

func TestNowhereToGoKind7(t *testing.T) {
	c := world(7)
	for n := range c.Planets { // all are settled
		c.Planets[n].Owner, c.Planets[n].InfoLevel = 1, 3
	}
	c.addDesign(0, colonyShip, hullColony, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 2, 0, 1)
	f.Fuel = 10
	c.selectFleet(f.ID)
	c.settle7(f)
	if len(f.Waypoints) != 1 || len(c.orders) != 0 {
		t.Errorf("a colony ship goes though no planet is free: %+v", f.Waypoints)
	}
	c.addDesign(0, scout, hullScout, engine.PartsEngines, 0)
	s := c.addFleet(0, 1, 2, 1)
	s.Fuel = 10
	c.selectFleet(s.ID)
	c.explore7(s)
	if len(s.Waypoints) != 1 || len(c.orders) != 0 {
		t.Errorf("a scout goes though all planets are known: %+v", s.Waypoints)
	}
}

func TestScoutIntoWormholeKind7(t *testing.T) {
	for n := range int32(200) {
		c := world(7)
		c.Planets = c.Planets[:5]
		c.Random = engine.Random{A: 1000 * (n + 1), B: 77 * (n + 1)}
		c.addDesign(0, scout, hullScout, engine.PartsEngines, 0)
		c.MapObjects = []*engine.MapObject{{IDKind: engine.KindWormhole << 13, X: 1010, Y: 1000}}
		f := c.addFleet(0, 0, 0, 1)
		f.Fuel = 50
		c.selectFleet(f.ID)
		c.explore7(f)
		if headsForTarget(f, engine.WaypointMapObject, engine.KindWormhole<<13) {
			return
		}
		if !headsForTarget(f, engine.WaypointPlanet, 5) {
			t.Fatalf("the scout goes neither to planet 5 nor to the wormhole: %+v", f.Waypoints)
		}
	}
	t.Error("no scout of 200 tries the wormhole")
}

func TestOwnWarfleetKind2(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, defender2, hullDestroyer, engine.PartsEngines, 0).TotalRemaining = 1
	f := c.addFleet(0, 0, 0)
	f.ShipCount[defender2] = 1
	f.Flags = engine.FleetOrdered
	c.play()
	if len(f.Waypoints) != 1 || f.Flags&engine.FleetOrdered != 0 {
		t.Errorf("a defender leaves or keeps its mark: %+v", f)
	}
}
