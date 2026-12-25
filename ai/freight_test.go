package ai

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestFreightTrip(t *testing.T) {
	for distance, want := range map[uint16]int32{26: 2, 25: 1, 0: 0} {
		if got := turnsAtWarp5(engine.Point{X: 1000, Y: 1000}, engine.Point{X: 1000 + distance, Y: 1000}); got != want {
			t.Errorf("%d light years take %d turns, want %d", distance, got, want)
		}
	}
	if got := tripScore(holdPercent(150, 200, 40), 2); got != 3000 { // 75 percent, of which 60 fit
		t.Errorf("score %d, want 3000", got)
	}
}

func TestLanding(t *testing.T) {
	for _, test := range []struct {
		estimate                    uint16
		carried, leak, needed, land int32
	}{
		{100 | 3<<engine.DefenseEstimateShift, 1000, 82, 487, 0},
		{20, 1000, 96, 83, 500},
		{100, 1000, 96, 416, 0},
		{45, 1000, 96, 187, 500}, // below 200 with more than 350 carried
		{0, 100, 96, 0, 50},
		{120, 90000, 96, 500, 30000},
	} {
		if leak, needed, land := landing(test.estimate, test.carried); leak != test.leak || needed != test.needed || land != test.land {
			t.Errorf("landing(%#x, %d) = %d, %d, %d, want %d, %d, %d", test.estimate, test.carried, leak, needed, land, test.leak, test.needed, test.land)
		}
	}
}

func TestScarceMineral(t *testing.T) {
	for _, test := range []struct {
		surface      [4]uint32
		scarce, mode int
	}{
		{[4]uint32{100, 100, 100}, 0, onlyScarce}, // the first one is always compared with a thousand millions
		{[4]uint32{100, 90, 200}, 1, freightAll},
		{[4]uint32{100, 49, 200}, 1, preferScarce},
		{[4]uint32{100, 90, 20}, 2, onlyScarce},
	} {
		if scarce, mode := scarceMineral(&engine.Planet{SurfaceCargo: test.surface}); scarce != test.scarce || mode != test.mode {
			t.Errorf("%v: mineral %d, mode %d, want %d, %d", test.surface, scarce, mode, test.scarce, test.mode)
		}
	}
}

func TestColonistsToTake(t *testing.T) {
	for _, test := range [][3]int32{{3000, 1000, 0}, {500, 0, 0}, {900, 600, 0}, {900, 100, 45}, {1100, 0, 55}, {1600, 0, 128}, {3000, 900, 300}} {
		if got := colonistsToTake(test[0], test[1]); got != test[2] {
			t.Errorf("%d at home, %d there: %d, want %d", test[0], test[1], got, test[2])
		}
	}
}

// freightWorld has a freighter with a hold of 210 at planet 1.
func freightWorld(t *testing.T, kind uint8, at uint16) (*commander, *engine.Fleet) {
	c := rich(t, kind)
	if !c.createFromList(0, hullMediumFreighterForTest, "kind_0", 0) {
		d := c.addDesign(0, 0, hullMediumFreighterForTest, engine.PartsEngines, 0)
		d.Slots[0] = engine.DesignSlot{Category: engine.PartsEngines, Item: 1, Count: 1}
	}
	c.orders = nil
	f := c.addFleet(0, 0, at, 1)
	f.Fuel = 100
	return c, f
}

const hullMediumFreighterForTest = 1

func TestOrderFreighter(t *testing.T) {
	c, f := freightWorld(t, 2, 0)
	c.Planets[2].Owner = 0
	c.Planets[2].SurfaceCargo = [4]uint32{50, 400, 50, 100}
	c.Planets[0].SurfaceCargo = [4]uint32{1000, 100, 1000, 2000}
	if got := c.orderFreighter(f, &c.Planets[0]); got != 2 {
		t.Fatalf("the freighter goes to %d, want 2", got)
	}
	w := f.Waypoints[1]
	load := uint16(engine.OrderLoadAll) << engine.OrderActionShift
	if len(f.Waypoints) != 2 || w.TargetID != 2 || w.Task() != engine.TaskTransport || w.Warp() != 4 || w.Orders != [5]uint16{0, load} {
		t.Errorf("waypoint %+v", w)
	}
	if len(c.orders) != 1 {
		t.Errorf("%d orders, want 1", len(c.orders))
	}
	// Another freighter does not go to the same planet; the salvage where it is fills its hold and it goes home.
	other := c.addFleet(0, 1, 1, 1)
	salvage := &engine.MapObject{IDKind: engine.KindPacket<<13 | 7, X: other.X, Y: other.Y}
	salvage.SetMineral(1, 500)
	*salvage.PacketSize() = 50
	c.MapObjects = []*engine.MapObject{salvage}
	if got := c.orderFreighter(other, &c.Planets[0]); got != 0 {
		t.Fatalf("the full freighter goes to %d, want 0", got)
	}
	if hold := c.FleetCargoCapacity(other); int32(other.Cargo[1]) != hold || int32(salvage.Mineral(1)) != 500-hold {
		t.Errorf("%d kT aboard, %d left, hold %d", other.Cargo[1], salvage.Mineral(1), hold)
	}
	if unload := uint16(engine.OrderUnloadAll) << engine.OrderActionShift; other.Waypoints[1].Orders != [5]uint16{unload, unload, unload} {
		t.Errorf("orders at home %x", other.Waypoints[1].Orders)
	}
	// Salvage nearby is worth more than nothing.
	third := c.addFleet(0, 2, 3, 1)
	c.MapObjects[0] = &engine.MapObject{IDKind: engine.KindPacket<<13 | 8, X: third.X + 20, Y: third.Y}
	c.MapObjects[0].SetMineral(1, 100)
	if got := c.orderFreighter(third, &c.Planets[0]); got != engine.KindPacket<<13|8 || third.Waypoints[1].TargetKind() != engine.WaypointMapObject {
		t.Errorf("the third freighter goes to %d", got)
	}
	// Without a hold there is nothing to do.
	c.addDesign(0, 1, hullScout, engine.PartsEngines, 0)
	if got := c.orderFreighter(c.addFleet(0, 3, 3, 0, 1), &c.Planets[0]); got != none {
		t.Errorf("a scout goes to %d", got)
	}
}

func TestFreighterTakesColonists(t *testing.T) {
	for _, kind := range []uint8{0, 1} {
		c, f := freightWorld(t, kind, 0)
		c.Planets[2].Owner = 0
		c.Planets[2].SurfaceCargo = [4]uint32{200, 200, 200, 100}
		for n := range c.Planets {
			c.Planets[n].PopulationEstimate = 100 // too many for an invasion, also where nobody lives
		}
		if got := c.orderFreighter(f, &c.Planets[0]); got != 2 {
			t.Fatalf("kind %d: the freighter goes to %d, want 2", kind, got)
		}
		want := uint32(160) // 8 percent of 2000
		if kind == 1 {
			want = uint32(c.FleetCargoCapacity(f)) // up to 1000
		}
		if f.Cargo[engine.CargoColonists] != want || c.Planets[0].SurfaceCargo[engine.CargoColonists] != 2000-want {
			t.Errorf("kind %d: %d colonists aboard, want %d", kind, f.Cargo[engine.CargoColonists], want)
		}
		if f.Waypoints[1].Orders[engine.CargoColonists] != engine.OrderUnloadAll<<engine.OrderActionShift || len(c.orders) != 2 {
			t.Errorf("kind %d: orders %x, %d in the log", kind, f.Waypoints[1].Orders, len(c.orders))
		}
	}
}

func TestHubs(t *testing.T) {
	c := world(1)
	c.addDesign(0, 0, hullSuperFreighter, engine.PartsEngines, 0)
	c.Planets[0].Flags |= engine.PlanetHasStarbase
	good := &c.Planets[2]
	good.Owner, good.SurfaceCargo = 0, [4]uint32{3000, 3000, 1000, 80}
	good.SetMines(20)
	good.SetFactories(20)
	c.own = append(c.own, good)
	for n := range uint16(9) {
		c.addFleet(0, n, 0, 1)
	}
	c.hubs = freightHubs{used: 24, list: []engine.FreightHub{{PlanetID: 5, FleetCount: 1}, {PlanetID: 4, FleetCount: 1}}} // lost ones
	c.assignFreighters()
	if h := c.hubs.list; len(h) != 2 || h[0].PlanetID != 0 || h[1].PlanetID != 2 || h[0].FleetCount != 7 || h[1].FleetCount != 2 {
		t.Fatalf("hubs %+v", h) // eight for the first, one for the second, and that gets one more
	}
	if ids := c.hubs.list[1].FleetIDs[:2]; !slices.Equal(ids, []uint16{8, 7}) {
		t.Errorf("fleets of the second hub: %v", ids)
	}
	if c.hubs.used != 44 || c.hubs.find(2) != 1 || c.hubs.find(3) != 2 {
		t.Errorf("%d bytes, planet 2 is hub %d", c.hubs.used, c.hubs.find(2))
	}
	c.hubs.write(c.memory)
	if got := readHubs(c.memory); got.used != 44 || !slices.Equal(got.list, c.hubs.list) {
		t.Errorf("read back as %+v", got)
	}
	// Kind 0 takes no good planet within 50 light years of a hub; kind 4 has no hubs.
	c.player().StatusFlags &^= engine.PlayerAIKindMask
	c.Positions[2] = engine.Point{X: 1049, Y: 1000}
	c.hubs = freightHubs{}
	if c.assignFreighters(); len(c.hubs.list) != 1 {
		t.Errorf("kind 0 has %d hubs, want 1", len(c.hubs.list))
	}
	c.player().StatusFlags |= 4 << engine.PlayerAIKindShift
	c.hubs = freightHubs{}
	if c.assignFreighters(); len(c.hubs.list) != 0 {
		t.Error("kind 4 has hubs")
	}
}

func TestMineralOrders(t *testing.T) {
	load, fill := uint16(engine.OrderLoadAll<<engine.OrderActionShift), uint16(engine.OrderFillToPercent<<engine.OrderActionShift)
	home, own := &engine.Planet{Owner: 0}, &engine.Planet{Owner: 0, SurfaceCargo: [4]uint32{100, 100, 100}}
	unowned := &engine.Planet{Owner: none}
	for _, test := range []struct {
		mode int
		to   *engine.Planet
		room int32
		want [3]uint16
	}{
		{freightAll, own, 210, [3]uint16{load, load, load}},
		{preferScarce, own, 210, [3]uint16{fill | 33, fill | 66, fill | 33}},
		{preferScarce, own, 100, [3]uint16{0, load, 0}},
		{preferScarce, unowned, 210, [3]uint16{load, load, load}},
		{onlyScarce, own, 210, [3]uint16{0, load, 0}},
		{onlyScarce, nil, 210, [3]uint16{load, load, load}}, // salvage
	} {
		f := &freighter{home: home, mode: test.mode, scarce: 1, room: test.room}
		var w engine.Waypoint
		if f.setMineralOrders(&w, test.to); [3]uint16(w.Orders[:3]) != test.want {
			t.Errorf("mode %d: %x, want %x", test.mode, w.Orders[:3], test.want)
		}
	}
	for mode, want := range []int32{60, 40, 20} {
		f := &freighter{mode: mode, scarce: 1}
		if got := f.amountFor([3]int32{10, 20, 30}); got != want {
			t.Errorf("mode %d: amount %d, want %d", mode, got, want)
		}
	}
}

func TestPlanetTripScore(t *testing.T) {
	c := world(1)
	home := &c.Planets[0]
	f := &freighter{fleet: c.addFleet(0, 0, 0, 1), home: home, capacity: 200, room: 200}
	c.info[1].unownedWorth = worthTaken | 10
	c.Planets[2].Owner = 0
	c.info[2].ownWorth = 1
	c.info[5].foreignWorth = 1
	c.Planets[5].SurfaceCargo = [4]uint32{100}
	c.Planets[3].Owner = 0
	c.Planets[3].Queue = []engine.ProdItem{shipItem(engine.StarbaseDesignBase, 1)}
	c.Planets[3].SurfaceCargo = [4]uint32{100}
	for planet, want := range []int32{0, 2500, 25000, 0, 0, 500} { // 5: half the hold in 10 turns
		if got := c.planetTripScore(f, &c.Planets[planet]); got != want {
			t.Errorf("planet %d scores %d, want %d", planet, got, want)
		}
	}
	away := c.addFleet(0, 1, 4, 1)
	for used, want := range map[int16]int32{34: 0, 50: 125, 100: 25000} { // 8 turns
		f := &freighter{fleet: away, home: home, usedPercent: used, capacity: 200}
		if got := c.planetTripScore(f, home); got != want {
			t.Errorf("home with %d percent aboard scores %d, want %d", used, got, want)
		}
	}
}
