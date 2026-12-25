package ai

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// The rules here look like mistakes of the port, but are those of the original.

func TestNubianIsMadeFiveTimes(t *testing.T) {
	c := rich(t, 0)
	c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	c.createDesigns0()
	made := 0
	for _, o := range c.orders {
		command, err := o.Decode(files.NewTables(c.Data))
		if err != nil {
			t.Fatal(err)
		}
		if d, is := command.(files.DesignOrder); is && d.Number == raider0 && !d.Delete {
			made++
		}
	}
	if made != 5 || c.design(raider0).Hull != hullNubian {
		t.Errorf("the raider is made %d times, hull %d", made, c.design(raider0).Hull)
	}
}

// Kind 1 counts the strength in the slots 2 to 7, where kind 0 has its warships: here miners.
func TestMinersCountAsWarshipsKind1(t *testing.T) {
	c := rich(t, 1)
	c.limits = c.limitsOfTurn()
	f := c.addFleet(0, 0, 0)
	f.ShipCount[miner1], f.ShipCount[bomber1] = 3, 6
	c.addDesign(0, bomber1, hullStealthBomber, engine.PartsEngines, 0)
	c.buildShips1(&c.Planets[0], &plan1{freighter: noDesign, bomber: bomber1, battleship: noDesign, oldWarship: noDesign, destroyer: noDesign, rogue: noDesign})
	if got := queuedOf(&c.Planets[0], bomber1); got != 4 {
		t.Errorf("%d bombers, want 4", got)
	}
}

func TestColonistsTakeNoRoomKind5(t *testing.T) {
	c := rich(t, 5)
	c.addDesign(0, freighter5, hullLargeFreighter, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 0)
	f.ShipCount[freighter5] = 1
	f.Cargo = [4]uint32{10, 20, 30, 400}
	if room, want := c.loadFor(f, 1000000), c.FleetCargoCapacity(f)-60; room != want {
		t.Errorf("room for %d, want %d", room, want)
	}
}

// Genesis devices need the engine with their number in a queue, which a race without ram scoops cannot build.
func TestGenesisDevicesNeedAnEngine(t *testing.T) {
	c := rich(t, 5)
	c.Header.Turn = 130
	p, home := c.player(), &c.Planets[0]
	p.TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	p.PlanetCount = 40
	p.SpecialParts |= 1 << engine.LootGenesisDevice
	p.TraitBits |= 1 << engine.LesserNoRamScoops
	home.MineralConcentration, home.SurfaceCargo = [3]uint8{1, 1, 1}, [4]uint32{100, 100, 100, 20000}
	if !c.canBuild(engine.PartsPlanetary, engine.ProdGenesisDevice) || c.canBuild(engine.PartsEngines, engine.ProdGenesisDevice) {
		t.Fatal("wrong parts")
	}
	c.playKind5()
	if queueHas(home.Queue, engine.ProdClassPlanet, engine.ProdGenesisDevice, engine.ProdGenesisDevice) {
		t.Errorf("a genesis device: %v", home.Queue)
	}
}

func TestForeignFleetsAreStopped(t *testing.T) {
	for _, kind := range []uint8{0, 5} {
		for distance, stopped := range map[uint16]bool{199: false, 201: true} {
			c := rich(t, kind)
			f := c.addFleet(1, 0, 5)
			f.Waypoints = append(f.Waypoints, engine.Waypoint{X: f.X + distance, Y: f.Y, Flags: engine.WaypointMapObject})
			if c.play(); len(f.Waypoints) == 1 != stopped {
				t.Errorf("kind %d, %d light years: %d waypoints", kind, distance, len(f.Waypoints))
			}
		}
	}
}

// Without a design of a raider kind 5 takes the Y of a fleet for its number of ships.
func TestRaidersWithoutDesign(t *testing.T) {
	for y, always := range map[uint16]bool{19: true, 20: false} {
		gathered := 0
		const tries = 40
		for seed := range int32(tries) {
			c := rich(t, 5)
			c.Random.A = seed*7919 + 1
			first, f := c.addFleet(0, 0, 0), c.addFleet(0, 1, 0)
			for _, raiders := range []*engine.Fleet{first, f} {
				raiders.ShipCount[raider5], raiders.Y, raiders.Waypoints[0].Y = 1, y, y
			}
			f.X, f.PlanetID, f.Waypoints[0].X = f.X+10, none, f.X+10
			p := plan(c)
			p.raiderFleets, p.raider = 71, noDesign
			p.orderRaiders5(f, new(fleetLists))
			if goalOf(f) == toFleet(first.ID) {
				gathered++
			}
		}
		if gathered == tries != always {
			t.Errorf("Y %d: %d of %d gather", y, gathered, tries)
		}
	}
}

// Kind 5 asks how many robot miners there are before it queues mine layers.
func TestMinersLimitLayersKind5(t *testing.T) {
	for _, test := range []struct {
		miners, layers uint32
		want           bool
	}{{7499, 7500, true}, {7500, 0, false}} {
		c := world(5)
		c.addDesign(0, mineLayer5, hullFrigate, engine.PartsEngines, 0).TotalRemaining = test.layers
		c.addDesign(0, robotMiner, hullUltraMiner, engine.PartsEngines, 0).TotalRemaining = test.miners
		p := plan(c)
		p.miner = robotMiner
		queues := false
		for range 100 {
			queues = queues || p.mayQueueLayers()
		}
		if queues != test.want {
			t.Errorf("%+v: %v", test, queues)
		}
	}
}

// A warfleet of kind 2 in deep space looks for targets from planet 0 when no freighter has set another one.
func TestWarfleetInSpaceKind2(t *testing.T) {
	c := rich(t, 2)
	const nearFirst, nearSecond = 4, 5
	c.Positions[1].X, c.Positions[nearFirst].X, c.Positions[nearSecond].X = 2000, 1100, 1900
	c.Planets[nearFirst].Owner = 1
	c.Planets[nearFirst].SurfaceCargo = c.Planets[nearSecond].SurfaceCargo
	c.addDesign(0, bomber2, hullB17, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 0)
	f.ShipCount[bomber2] = 1
	f.X, f.PlanetID, f.Waypoints[0] = 1850, none, engine.Waypoint{X: 1850, Y: 1000, TargetID: none, Flags: engine.WaypointSpace}
	if c.play(); goalOf(f) != toPlanet(nearFirst) {
		t.Errorf("goes to %v", goalOf(f))
	}
}
