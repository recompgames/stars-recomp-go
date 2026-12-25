package ai

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// plan is a plan of kind 5 without any designs.
func plan(c *commander) *plan5 {
	return &plan5{commander: c, raider: noDesign, miner: noDesign, freighter: noDesign, bomber: noDesign, warship: noDesign, battleship: noDesign, lastBattleship: battleshipLast5}
}

func TestKeepsTarget(t *testing.T) {
	c := world(5)
	f := c.addFleet(0, 0, 0)
	if c.keepsTarget(f) {
		t.Error("a fleet without a target keeps it")
	}
	for _, test := range []struct {
		kind, id uint16
		x        uint16
		want     bool
	}{
		{engine.WaypointFleet, 512, 1250, true}, {engine.WaypointFleet, 512, 1251, false}, {engine.WaypointMapObject, 0, 1000, false},
		{engine.WaypointPlanet, 99, 1000, true}, {engine.WaypointPlanet, 1, 1050, false}, {engine.WaypointPlanet, 5, 1250, true},
	} {
		f.Waypoints = append(f.Waypoints[:1], waypointAt(test.kind, test.id, engine.Point{X: test.x, Y: 1000}))
		if got := c.keepsTarget(f); got != test.want {
			t.Errorf("%+v: %v", test, got)
		}
	}
}

func TestStrengthKind5(t *testing.T) {
	c := world(5)
	c.limits = fleetLimits{10, 5, 6, 2}
	c.addDesign(0, bomber5, hullBattleship, engine.PartsBombs, 1)
	c.addDesign(0, bomberLast5, hullB52, engine.PartsBombs, 1)
	p := plan(c)
	p.weakStrength = -1
	f := c.addFleet(0, 0, 0)
	for _, test := range []struct {
		warships, battleships, bombers, oldBombers uint16
		strength, bombs                            int16
	}{{4, 3, 0, 0, 10, 0}, {4, 0, 3, 5, -1, 8}, {4, 0, 4, 0, 12, 4}, {4, 0, 0, 9, -1, 9}} {
		f.ShipCount[warship5], f.ShipCount[battleshipLast5] = test.warships, test.battleships
		f.ShipCount[bomber5], f.ShipCount[bomberLast5] = test.bombers, test.oldBombers
		if strength, bombs := p.strength5(f); strength != test.strength || bombs != test.bombs {
			t.Errorf("%+v: %d %d", test, strength, bombs)
		}
	}
}

func TestFreightersKind5(t *testing.T) {
	setup := func() (*commander, *engine.Fleet) {
		c := rich(t, 5)
		c.addDesign(0, freighter5, hullLargeFreighter, engine.PartsEngines, 0)
		f := c.addFleet(0, 0, 0)
		f.ShipCount[freighter5] = 1
		return c, f
	}
	c, f := setup() // nowhere to go
	if c.orderFreighter5(f); goalOf(f) != stays {
		t.Errorf("the only planet: %v", goalOf(f))
	}

	c, f = setup() // no planet is very short of a mineral
	c.Planets[0].SurfaceCargo = [4]uint32{3000, 0, 0, 100}
	c.Planets[1].Owner, c.Planets[1].SurfaceCargo[0] = 0, 500
	c.own = append(c.own, &c.Planets[1])
	if target := c.loadMinerals5(f, &c.Planets[0]); target != nil || f.Cargo[0] != 0 {
		t.Errorf("minerals for %v", target)
	}
	c.Planets[1].SurfaceCargo[0] = 100
	if c.orderFreighter5(f); goalOf(f) != toPlanet(1) || f.Cargo[0] != 600 || f.Waypoints[1].Orders[0] != engine.OrderUnloadAll<<engine.OrderActionShift {
		t.Errorf("minerals: %v, %d aboard", f.Waypoints, f.Cargo[0])
	}

	c, f = setup() // a full hold
	c.Planets[0].SurfaceCargo[engine.CargoColonists] = 9000
	f.Cargo[0] = uint32(c.FleetCargoCapacity(f))
	if target := c.loadColonists5(f, &c.Planets[0]); target != nil {
		t.Errorf("a full freighter goes to %d", target.ID)
	}
}

// TestCreateDesignsKind5: the engine with a galaxy scoop, which not every race can build, brings new colony ships.
func TestCreateDesignsKind5(t *testing.T) {
	withScoop := func() *commander {
		c := rich(t, 5)
		c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
		c.player().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality // that of kind 5; the lists need it
		c.player().TraitBits |= 1 << engine.LesserFuelEfficiency
		c.player().SpecialParts |= 1 << engine.LootAlienMiner
		if !c.canBuild(engine.PartsEngines, galaxyScoop) || !c.canBuild(engine.PartsRobots, alienMiner) {
			t.Fatal("the parts cannot be built")
		}
		return c
	}
	c := withScoop()
	c.addDesign(0, colonyShip, hullColony, engine.PartsEngines, 0)
	if c.createDesigns5(); !c.hasGalaxyScoop(colonyShip) {
		t.Errorf("the colony ship has engine %d", c.design(colonyShip).Slots[0].Item)
	}
	c.Header.Turn = 30
	c.addDesign(0, spareColonyShip, hullColony, engine.PartsEngines, 0)
	if c.playKind5(); c.spareIsColonyShip() && c.design(spareColonyShip).Slots[0].Item != galaxyScoop {
		t.Error("the old spare design stays")
	}

	c = withScoop() // the miners
	for _, test := range []struct {
		first, last   uint8 // the robots
		engine        uint8
		ships         uint32
		gone          int
		outdatedFirst bool
	}{
		{0, 0, 0, 0, robotMiner, false}, {0, 0, 0, 3, noDesign, true}, {alienMiner, 0, 0, 0, robotMinerLast, false},
		{alienMiner, 0, 0, 3, noDesign, true}, {alienMiner, alienMiner, 0, 0, noDesign, false}, {alienMiner, 0, galaxyScoop, 0, noDesign, false},
	} {
		for slot, robot := range map[int]uint8{robotMiner: test.first, robotMinerLast: test.last} {
			d := c.addDesign(0, slot, hullUltraMiner, engine.PartsEngines, 0)
			d.Slots[2], d.TotalRemaining = engine.DesignSlot{Category: engine.PartsRobots, Item: robot, Count: 1}, test.ships
		}
		c.design(robotMiner).Slots[0].Item = test.engine
		p := plan(c)
		p.replaceMiner()
		for slot := robotMiner; slot <= robotMinerLast; slot++ {
			if c.isFree(slot) != (slot == test.gone) {
				t.Errorf("%+v: slot %d free %v", test, slot, c.isFree(slot))
			}
		}
		if p.outdated[robotMiner] != test.outdatedFirst {
			t.Errorf("%+v: outdated %v", test, p.outdated)
		}
	}
}

func TestBomberWithoutMuchTechnology(t *testing.T) {
	c := rich(t, 5)
	c.player().TechLevels = [engine.TechFields]int8{15, 15, 15, 15, 15, 15}
	if c.createDesigns5(); c.isFree(bomber5) || c.design(bomber5).Hull != hullB52 {
		t.Error("no B-52")
	}
}

// TestSplitOff: QUIRK the list of the chosen designs runs into that of the outdated ones.
func TestSplitOff(t *testing.T) {
	c := world(5)
	for slot := range shipDesigns {
		c.addDesign(0, slot, hullDestroyer, engine.PartsEngines, 0)
	}
	p := plan(c)
	p.outdated[bomber5] = true
	p.splitOff(freighter5, freighterLast5)
	if want := *slots(0, 1, bomber5, bomber5); p.outdated != want {
		t.Errorf("outdated %v", p.outdated)
	}
	mixed := c.addFleet(0, 0, 0)
	mixed.ShipCount[freighter5], mixed.ShipCount[mineLayer5] = 1, 1
	p.splitOff(robotMiner, robotMinerLast) // the freighters are still chosen
	if len(c.Fleets) != 2 {
		t.Errorf("%d fleets", len(c.Fleets))
	}
}

func TestLateTurnKind5(t *testing.T) {
	c := rich(t, 5)
	c.Header.Turn = 200
	c.addDesign(0, raider5, hullNubian, engine.PartsBeams, 1).TotalRemaining = 1
	c.addDesign(0, mineLayer5, hullFrigate, engine.PartsMineLayers, 0).TotalRemaining = 1
	c.design(mineLayer5).TurnDesigned = 190
	c.addFleet(0, 0, 0, 1).ShipCount[raider5] = 1
	old := c.addFleet(0, 1, 0)
	c.addDesign(0, freighterLast5, hullLargeFreighter, engine.PartsEngines, 0).TotalRemaining = 1
	old.ShipCount[freighterLast5] = 1
	c.playKind5()
	if len(c.Fleets) != 3 || taskOf(old) != engine.TaskScrap {
		t.Errorf("%d fleets, the old one does %d", len(c.Fleets), taskOf(old))
	}
	for _, f := range c.Fleets {
		if f.Ships(raider5) > 0 && taskOf(f) == engine.TaskScrap {
			t.Error("a nubian is never out of date")
		}
	}
}

func TestThrowPacketKind5(t *testing.T) {
	fastDriver := func(c *commander, p *engine.Planet) {
		for hull := range 5 {
			for level := baseTop; level > 0; level-- {
				if c.makeStarbase(4, level, int(c.Data.AI.Kind4LargeStarbaseLists[min(max(hull, 2), 4)]), min(max(hull, 2), 4)) {
					p.Flags |= engine.PlanetHasStarbase
					p.StarbaseLow = 4
					if warp, _ := c.MassDriverWarp(p); warp >= 10 {
						return
					}
				}
			}
		}
		t.Skip("no fast mass driver")
	}
	thrown := false
	for seed := range int32(60) {
		c := rich(t, 5)
		c.Random.A, c.Header.Turn = seed*7919+1, 130
		c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
		from, to := &c.Planets[0], &c.Planets[1]
		fastDriver(c, from)
		to.Owner, to.Flags, to.StarbaseLow = 0, from.Flags, from.StarbaseLow
		c.own = append(c.own, to)
		from.SurfaceCargo = [4]uint32{100, 6000, 100, 20000}
		c.selectPlanet(0)
		c.openQueue()
		if seed%3 == 1 {
			from.SurfaceCargo[1] = 5000 // not plenty
		} else if seed%3 == 2 {
			to.SurfaceCargo[1] = 4000 // the other one has enough
		}
		if !c.throwPacket(from) {
			continue
		}
		thrown = true
		if seed%3 != 0 || len(from.Queue) != 1 || from.Queue[0].Item() != engine.ProdPacketIronium+1 || from.Queue[0].Quantity() != 12 ||
			from.DriverTarget != engine.PackDriverTarget(1, 11) || c.queueOpen {
			t.Fatalf("seed %d: queue %v, target %d", seed, from.Queue, from.DriverTarget)
		}
	}
	if !thrown {
		t.Error("no packet in 20 years")
	}
}

func TestWantsKind5(t *testing.T) {
	c := rich(t, 5)
	c.limits = fleetLimits{10, 5, 6, 2}
	c.addDesign(0, warship5, hullCruiser, engine.PartsBeams, 1)
	home := &c.Planets[0]
	p := plan(c)
	p.bomber = bomber5
	c.addFleet(1, 0, 0) // a foreign one does not count
	if p.wantsBombers(home, 100) {
		t.Error("bombers for no fleet")
	}
	f := c.addFleet(0, 0, 0)
	f.ShipCount[warship5] = 10
	if !p.wantsBombers(home, 100) {
		t.Error("no bombers for a fleet without")
	}
	f.ShipCount[bomber5] = 6
	if p.wantsBombers(home, 100) {
		t.Error("bombers for a fleet with enough")
	}
	if p.warfleets = 60; p.wantsBombers(home, 2000) {
		t.Error("bombers of a poor planet")
	}
	p.warfleets = 111
	tryUntil(t, "bombers for many warfleets", func(int32) bool { return p.wantsBombers(home, 2001) })

	home.SurfaceCargo = [4]uint32{100, 100, 100, 20000}
	c.openQueue()
	home.MineralConcentration = [3]uint8{4, 4, 4}
	if p.genesisDevices = 1; !p.wantsGenesisDevice(home) {
		t.Error("no genesis device for an empty planet")
	}
	home.MineralConcentration = [3]uint8{20, 20, 20}
	if p.wantsGenesisDevice(home) {
		t.Error("a genesis device for a good planet")
	}
}

// TestBuildShipsKind5: a planet rich in the first two minerals builds many bombers, or many warships, and stops there.
func TestBuildShipsKind5(t *testing.T) {
	build := func(seed int32, change func(p *plan5, home *engine.Planet)) (*plan5, map[int]uint16) {
		c := rich(t, 5)
		c.Random.A, c.Header.Turn = seed, 50
		c.limits = fleetLimits{10, 5, 6, 2}
		home := &c.Planets[0]
		home.SurfaceCargo = [4]uint32{9000, 9000, 1000, 20000}
		for _, slot := range []int{warship5, battleship5, bomber5, raider5} {
			c.addDesign(0, slot, hullCruiser, engine.PartsBeams, 1)
		}
		p := plan(c)
		p.warship, p.colonizers, p.wantsColonyShip = warship5, 0, false
		change(p, home)
		c.selectPlanet(0)
		c.openQueue()
		p.buildShips5(home, 100)
		counts := map[int]uint16{}
		for _, item := range c.queue {
			counts[int(item.Class())*100+int(item.Item())] += item.Quantity()
		}
		return p, counts
	}
	const ship, thing = 200, 100
	_, counts := build(1, func(p *plan5, home *engine.Planet) {
		p.bomber = bomber5
		p.addFleet(0, 0, 0).ShipCount[warship5] = 10
	})
	if counts[ship+bomber5] != 12 || counts[ship+warship5] != 0 {
		t.Errorf("bombers: %v", counts)
	}
	if _, counts = build(1, func(*plan5, *engine.Planet) {}); counts[ship+warship5] != 10 {
		t.Errorf("warships: %v", counts)
	}
	tryUntil(t, "a battleship", func(seed int32) bool {
		_, counts := build(seed, func(p *plan5, _ *engine.Planet) { p.battleship = battleship5 })
		return counts[ship+battleship5] == 10
	})
	p, counts := build(1, func(p *plan5, home *engine.Planet) {
		p.warship, p.genesisDevices = noDesign, 1
		home.SurfaceCargo = [4]uint32{500, 500, 500, 20000}
	})
	if counts[thing+engine.ProdGenesisDevice] != 1 || counts[thing+engine.ProdTerraform] != 75 || p.genesisDevices != 0 {
		t.Errorf("genesis device: %v", counts)
	}
}

func TestGatheringKind5(t *testing.T) {
	setup := func(slot int, hull uint16, ships uint16) (*plan5, *engine.Fleet) {
		c := rich(t, 5)
		c.Header.Turn = 130
		c.addDesign(0, slot, hull, engine.PartsBeams, 1)
		c.addFleet(0, 0, 1).ShipCount[slot] = 1
		f := c.addFleet(0, 1, 0)
		f.ShipCount[slot] = ships
		return plan(c), f
	}
	first := toFleet(engine.FleetID(0, 0))

	p, f := setup(warship5, hullCruiser, 1)
	p.warfleets = 101
	if p.orderWarfleet5(f); goalOf(f) != first {
		t.Errorf("warfleet: %v", goalOf(f))
	}
	p, f = setup(raider5, hullDestroyer, 1)
	p.raiderFleets, p.raider = 51, raider5
	tryUntil(t, "gathering of raiders", func(int32) bool { // it is more than 36 light years to the others
		f.Waypoints, p.weakStrength = f.Waypoints[:1], 0
		p.orderRaiders5(f, new(fleetLists))
		return goalOf(f) == first && p.weakStrength == 0
	})
	p, f = setup(raider5, hullDestroyer, 1)
	p.raiderFleets = 51 // QUIRK: without a design its place counts as many ships
	joined, chances := 0, 300
	for range chances {
		f.Waypoints = f.Waypoints[:1]
		if p.orderRaiders5(f, new(fleetLists)); goalOf(f) == first {
			joined++
		}
	}
	if joined == 0 || joined > chances/5 || p.weakStrength != -1 {
		t.Errorf("raiders without a design join %d times", joined)
	}
	p, f = setup(robotMiner, hullUltraMiner, 1)
	if p.minerFleets = 59; p.orderMiners5(f) || goalOf(f) != first {
		t.Errorf("miners: %v", goalOf(f))
	}
	p, f = setup(mineLayer5, hullFrigate, 1)
	if p.layersAtStart = 56; p.orderMineLayers5(f) || goalOf(f) != first {
		t.Errorf("mine layers: %v", goalOf(f))
	}
	f.Waypoints[0].SetTask(engine.TaskLayMines)
	if p.orderMineLayers5(f) || taskOf(f) != engine.TaskNone || goalOf(f) != first {
		t.Errorf("mine layers under way: %+v", f.Waypoints)
	}
}

func TestMinersLeavePoorGround(t *testing.T) {
	c := rich(t, 5)
	c.addDesign(0, robotMiner, hullUltraMiner, engine.PartsRobots, 0)
	c.Planets[0].MineralConcentration, c.Planets[1].MineralConcentration = [3]uint8{5, 5, 5}, [3]uint8{50, 50, 50}
	c.Planets[1].Owner = 0
	c.own = append(c.own, &c.Planets[1])
	f := c.addFleet(0, 0, 0)
	f.ShipCount[robotMiner] = 1
	if p := plan(c); p.orderMiners5(f) || taskOf(f) != engine.TaskRemoteMining || goalOf(f) != stays {
		t.Errorf("first they mine: %+v", f.Waypoints)
	} else if p.orderMiners5(f) || goalOf(f) != toPlanet(1) || f.Waypoints[1].Warp() != minerWarp {
		t.Errorf("then they go: %+v", f.Waypoints)
	}
}

func TestColonizersKind5(t *testing.T) {
	c := rich(t, 5)
	c.addDesign(0, spareColonyShip, hullColony, engine.PartsEngines, 0)
	c.addDesign(0, colonyShip, hullColony, engine.PartsEngines, 0)
	p := plan(c)
	p.hasSpare, p.colonyShip, p.outdated[spareColonyShip] = true, spareColonyShip, true
	f := c.addFleet(0, 0, 1)
	f.ShipCount[spareColonyShip] = 1
	f.Waypoints = append(f.Waypoints, c.waypointAtPlanet(3))
	if p.orderColonizer5(f); goalOf(f) != toPlanet(0) {
		t.Errorf("an old one goes home: %v", goalOf(f))
	}
	c.Planets[0].SurfaceCargo[engine.CargoColonists] = 251 // enough for sendToRefuel's big planets
	empty := c.addFleet(0, 1, 1, 0, 1)
	if p.orderColonizer5(empty); goalOf(empty) != toPlanet(0) || taskOf(empty) != engine.TaskNone {
		t.Errorf("an empty one fetches colonists: %+v", empty.Waypoints)
	}
	full := c.addFleet(0, 2, 1, 0, 1)
	full.Cargo[engine.CargoColonists] = 5
	if p.orderColonizer5(full); goalOf(full) != stays || taskOf(full) != engine.TaskColonize {
		t.Errorf("a full one settles: %+v", full.Waypoints)
	}
}

// TestGenesisDevicesKind5: QUIRK it asks for the engine with the number of the genesis device.
func TestGenesisDevicesKind5(t *testing.T) {
	c := rich(t, 5)
	c.Header.Turn = 130
	c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	home := &c.Planets[0]
	c.player().PlanetCount = 40
	c.player().SpecialParts |= 1 << engine.LootGenesisDevice // else the next look at the queue takes it out
	home.MineralConcentration, home.SurfaceCargo = [3]uint8{1, 1, 1}, [4]uint32{100, 100, 100, 20000}
	c.playKind5()
	if !queueHas(home.Queue, engine.ProdClassPlanet, engine.ProdGenesisDevice, engine.ProdGenesisDevice) {
		t.Errorf("no genesis device: %v", home.Queue)
	}
}
