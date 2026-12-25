package ai

import (
	"fmt"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Cases that no golden game reaches; each test names the C function that says what happens.

// name_new_design: after 20 names that are taken it adds a number, drawn before the last name.
func TestNumberedNames(t *testing.T) {
	c := rich(t, 0)
	const first = 0
	text, _ := c.Data.Text(first)
	for slot := range 5 {
		c.addDesign(0, slot, hullScout, engine.PartsEngines, 0).Name.Set(text)
		c.design(slot).Picture = uint16(slot % 4)
	}
	after := c.Random
	after.Below(4) // the picture
	for range 20 {
		after.Below(1)
	}
	d := engine.ShipDesign{Hull: hullScout}
	c.nameDesign(&d, first, 1)
	var want engine.Text32
	want.Set(fmt.Sprintf("%s %d", text, after.Below(100)))
	if d.Name != want {
		t.Errorf("the name is %q, want %q", d.Name.String(), want.String())
	}
}

// note_starbase_states (update_starbase_designs): a slot of the newer group that is still empty is missing.
func TestMissingStarbases(t *testing.T) {
	c := world(5)
	for n := range c.Data.Hulls.Starbases {
		c.Data.Hulls.Starbases[n].Tech[0] = 27 // no level is enough, so nothing can be designed
	}
	c.noteStarbaseStates()
	want := []uint8{designMissing, designMissing, designMissing, designOutdated, designOutdated, designOutdated} // the second group counts as the older
	if got := c.starbaseStates[4:10]; !slices.Equal(got, want) {
		t.Errorf("states %v without any design, want %v", got, want)
	}
}

// Orders to a fleet that is gone are not stored: set_fleet_destination answers 0.
func TestFleetIsGone(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, 0, hullColony, engine.PartsEngines, 0).Slots[0].Item = 5
	f := c.addFleet(0, 0, 0, 1)
	c.Fleets = nil
	if c.sendColonizer(f, 3) || f.Flags&engine.FleetOrdered != 0 || len(c.orders) != 0 {
		t.Errorf("flags %#x, %d orders", f.Flags, len(c.orders))
	}
	c, f = freightWorld(t, 2, 0)
	c.Planets[2].Owner = 0
	c.Planets[2].SurfaceCargo = [4]uint32{50, 400, 50, 100}
	c.Fleets = nil
	if got := c.orderFreighter(f, &c.Planets[0]); got != none {
		t.Errorf("a freighter that is gone flies to %d", got)
	}
}

// order_scout: an armed scout at the planet nearest to the enemy explores instead.
func TestArmedScoutExplores(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, 0, hullScout, engine.PartsBeams, 0)
	c.addDesign(1, 0, hullScout, engine.PartsEngines, 0)
	c.Planets = slices.Delete(c.Planets, 3, 4) // 3 is unexplored
	c.own[0] = &c.Planets[0]
	f := c.addFleet(0, 0, 5, 1)
	f.Fuel = 100000
	enemy := c.addFleet(1, 0, 5, 1)
	enemy.X += 200
	if ordered, _ := c.orderScout(f, nil, []*engine.Fleet{enemy}, false, false); !ordered || !headsForTarget(f, engine.WaypointPlanet, 3) {
		t.Errorf("waypoints %+v, want planet 3", f.Waypoints)
	}
}

// drop_lost_hubs: a number of fleets that cannot be becomes 0.
func TestHubsWithBadNumbers(t *testing.T) {
	c := world(1)
	c.hubs.list = []engine.FreightHub{{PlanetID: 0, FleetCount: -1}, {PlanetID: 5, FleetCount: 1}, {PlanetID: 0, FleetCount: 9}, {PlanetID: 0, FleetCount: 8}}
	c.dropLostHubs()
	var counts []int16
	for _, h := range c.hubs.list {
		counts = append(counts, h.FleetCount)
	}
	if !slices.Equal(counts, []int16{0, 0, 8}) {
		t.Errorf("fleets of the hubs: %v, want [0 0 8]", counts)
	}
}

func TestEmptyQueueIsStored(t *testing.T) {
	c := rich(t, 2)
	p := &c.Planets[0]
	p.Queue = []engine.ProdItem{planetItem(engine.ProdMine, 1)}
	c.selectPlanet(0)
	c.openQueue()
	c.queue = c.queue[:0]
	if c.closeQueue(true); p.Queue != nil || len(c.orders) != 1 {
		t.Errorf("queue %v, %d orders", p.Queue, len(c.orders))
	}
}

// queue_finish_turns: automatic alchemy before another item is never done.
func TestAlchemyIsNeverDone(t *testing.T) {
	c := rich(t, 2)
	c.Planets[0].Queue = []engine.ProdItem{planetItem(engine.ProdAutoAlchemy, 1), planetItem(engine.ProdFactory, 1)}
	c.selectPlanet(0)
	if a, b := c.turnsUntilDone(0, 600), c.turnsUntilDone(1, 600); a != 600 || b >= 600 {
		t.Errorf("alchemy after %d turns, the factory after %d", a, b)
	}
}

// planet_is_packet_target.
func TestPacketTargets(t *testing.T) {
	c := world(2)
	p := &c.Planets[5]
	for _, s := range []struct {
		defenses, people uint16
		want             bool
	}{{0, 0, true}, {13, 4000, true}, {14, 749, true}, {14, 750, false}, {15, 4000, false}} {
		p.PopulationEstimate = s.defenses<<engine.DefenseEstimateShift | s.people
		if got := c.isPacketTarget(p); got != s.want {
			t.Errorf("defenses %d, population %d: %v", s.defenses, s.people, got)
		}
	}
	p.PopulationEstimate = 0
	c.Players[1].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	if c.isPacketTarget(p) {
		t.Error("a race that lives in starbases is a target")
	}
}

// choose_packet_target and queue_mineral_packet: three times the range with more than 12500 of a mineral.
func TestRangeOfPackets(t *testing.T) {
	c := rich(t, 2)
	from, target := &c.Planets[0], &c.Planets[5]
	reach := c.Data.AI.PacketRangeSquared[0]
	distance := uint16(1)
	for int32(distance)*int32(distance) <= reach {
		distance++
	}
	c.Positions[5] = engine.Point{X: 1000, Y: 1000 + distance}
	if got := c.packetTarget(from, 0); got != nil {
		t.Errorf("planet %d is a target outside of the range", got.ID)
	}
	from.SurfaceCargo[1] = 12500
	if c.packetTarget(from, 0) != nil {
		t.Error("12500 of a mineral throw farther")
	}
	from.SurfaceCargo[1] = 12501
	if c.packetTarget(from, 0) != target {
		t.Error("12501 of a mineral do not throw farther")
	}

	c.starbase(2).Slots[0] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 11, Count: 1}
	target.Owner = none
	c.selectPlanet(0)
	c.openQueue()
	for range 40 {
		if c.queueMineralPacket(from, budget{4000, 5000, 4000, 100}) {
			t.Fatal("a packet without a target")
		}
	}
}

// queue_spare_minerals: more than 20000 germanium give 80 packets more, two times out of three.
func TestMuchGermanium(t *testing.T) {
	c := rich(t, 2)
	c.Planets[0].SurfaceCargo = [4]uint32{40000, 40000, 40000, 2000}
	c.selectPlanet(0)
	more := 0
	for range 60 {
		c.openQueue()
		c.queue = nil
		random := c.Random
		extra := random.Below(3) != 0
		want := []engine.ProdItem{planetItem(engine.ProdPacketMixed, 30)}
		if extra {
			want = slices.Insert(want, 0, planetItem(engine.ProdPacketGermanium, 80))
			more++
		}
		if c.queueSpareMinerals(budget{4000, 5000, 20001}); !slices.Equal(c.queue, want) {
			t.Fatalf("queue %x, want %x", c.queue, want)
		}
		c.closeQueue(false)
	}
	if more == 0 || more == 60 {
		t.Errorf("%d of 60 times", more)
	}
}

// queue_one_item: kind 4 upgrades the starbases of planets that it has given a worth.
func TestUpgradeAtWorthyPlanets(t *testing.T) {
	for kind, want := range map[uint8]bool{2: false, 4: true} {
		c := rich(t, kind)
		p := &c.Planets[0]
		c.info[0].ownWorth = 1
		upgraded := false
		for range 200 {
			c.selectPlanet(0)
			c.openQueue()
			c.queueOneItem(p, 0, budget{})
			upgraded = upgraded || hasStarbaseQueued(c.queue)
			c.closeQueue(false)
			c.selectedKind = 0
		}
		if upgraded != want {
			t.Errorf("kind %d: an upgrade is queued: %v, want %v", kind, upgraded, want)
		}
	}
}

// queue_installations: in the tutorial factories cost all three minerals.
func TestTutorialFactories(t *testing.T) {
	c := rich(t, 4)
	c.TutorialRuns = true
	p := &c.Planets[0]
	p.SetMines(10)
	p.SetFactories(10)
	price := c.ItemCost(p, planetItem(engine.ProdFactory, 1), 0)
	if price[0] <= 0 || price[1] <= 0 {
		t.Fatalf("a factory costs %v in the tutorial", price)
	}
	p.SurfaceCargo = [4]uint32{uint32(3*price[0] + price[0]/2), 10000, 10000, 5000}
	c.selectPlanet(0)
	c.openQueue()
	c.queueInstallations(p)
	at := slices.IndexFunc(c.queue, func(e engine.ProdItem) bool { return e.Item() == engine.ProdFactory })
	if at < 0 || c.queue[at].Quantity() != 3 {
		t.Errorf("queue %x, want 3 factories", c.queue)
	}
}

// planet_to_wait_at: when fleets are bound for all planets and nobody else has one, any will do.
func TestWaitAnywhere(t *testing.T) {
	c := world(2)
	c.Planets[5].Owner = none
	for n := range c.info {
		c.info[n].fleetBound = true
	}
	f := c.addFleet(0, 0, 0, 1)
	random := c.Random
	if got, want := c.planetToWaitAt(f, nil, nil), random.Below(6); int(got) != int(want) || c.Random != random {
		t.Errorf("planet %d, want %d", got, want)
	}
}
