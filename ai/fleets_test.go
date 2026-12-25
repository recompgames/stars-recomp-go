package ai

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func kinds(orders []files.Order) (all []uint8) {
	for _, order := range orders {
		all = append(all, order.Kind)
	}
	return all
}

func TestSetDestination(t *testing.T) {
	c := world(2)
	f := c.addFleet(0, 0, 0, 1)
	if !c.setDestination(f, c.waypointAtPlanet(3), false) || !headsForTarget(f, engine.WaypointPlanet, 3) || f.Waypoints[1].Warp() != 4 {
		t.Fatalf("waypoints %+v", f.Waypoints)
	}
	c.setDestination(f, c.waypointAtPlanet(4), true)
	if len(f.Waypoints) != 3 || f.Waypoints[2].TargetID != 4 {
		t.Fatalf("waypoints %+v", f.Waypoints)
	}
	c.setDestination(f, c.waypointAtPlanet(2), false) // two less, and the second one is another
	if len(f.Waypoints) != 2 || f.Waypoints[1].TargetID != 2 {
		t.Fatalf("waypoints %+v", f.Waypoints)
	}
	// A waypoint where the fleet is takes the place of the first one, after the others are gone.
	c.setDestination(f, c.waypointAtPlanet(0), false)
	if len(f.Waypoints) != 1 || f.Waypoints[0].TargetID != 0 {
		t.Fatalf("waypoints %+v", f.Waypoints)
	}
	want := []uint8{files.OrderAddWaypoint, files.OrderAddWaypoint, files.OrderDeleteWaypoint, files.OrderDeleteWaypoint, files.OrderChangeWaypoint}
	if got := kinds(c.orders); !slices.Equal(got, want) {
		t.Errorf("orders %v, want %v", got, want)
	}
}

func TestTasks(t *testing.T) {
	c := world(2)
	f := c.addFleet(0, 0, 0, 1)
	c.layMinesHere(f, 5)
	if w := f.Waypoints[0]; w.Task() != engine.TaskLayMines || w.Orders != [5]uint16{5, 5} {
		t.Errorf("minelayer %+v", w)
	}
	c.scrap(f)
	if f.Waypoints[0].Task() != engine.TaskScrap || len(c.orders) != 1 {
		t.Errorf("scrapped: %+v, %d orders, want one that takes the place of the first", f.Waypoints[0], len(c.orders))
	}
	c.clearTask(f)
	if f.Waypoints[0].Task() != engine.TaskNone {
		t.Errorf("cleared: %+v", f.Waypoints[0])
	}
}

func TestSendAtBestWarp(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, 0, hullColony, engine.PartsEngines, 0).Slots[0].Item = 5
	f := c.addFleet(0, 0, 0, 1)
	warp := uint16(c.BestWarp(f, true))
	if !c.sendColonizer(f, 3) || f.Waypoints[1].Task() != engine.TaskColonize || f.Waypoints[1].Warp() != warp || f.Flags&engine.FleetOrdered == 0 {
		t.Errorf("colonizer %+v, best warp %d", f.Waypoints, warp)
	}
	hole := &engine.MapObject{IDKind: engine.KindWormhole<<13 | 1, X: 1100, Y: 1100}
	if !c.sendToMapObject(f, hole) || !headsForTarget(f, engine.WaypointMapObject, hole.IDKind) {
		t.Errorf("to a wormhole %+v", f.Waypoints)
	}
}

func TestWarpInMinefields(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, 0, hullScout, engine.PartsEngines, 0).Slots[0].Item = 5
	f := c.addFleet(0, 0, 0, 1)
	c.setDestination(f, c.waypointAtPlanet(5), false)
	field := &engine.MapObject{IDKind: engine.KindMinefield<<13 | 1<<9, X: f.X + 10, Y: f.Y}
	c.MapObjects = []*engine.MapObject{field}
	field.SetMineType(engine.MineHeavy)
	field.SetMineCount(101)
	if c.setAllWarps(); f.Waypoints[1].Warp() != 6 {
		t.Errorf("heavy mines: warp %d, want 6", f.Waypoints[1].Warp())
	}
	field.SetMineType(engine.MineStandard)
	seen := map[uint16]bool{}
	for range 100 {
		c.setAllWarps()
		seen[f.Waypoints[1].Warp()] = true
	}
	if len(seen) != 2 || !seen[4] || !seen[5] {
		t.Errorf("mines: warps %v, want 4 and 5", seen)
	}
	c.player().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitSuperStealth
	field.SetMineType(engine.MineHeavy)
	if c.setAllWarps(); f.Waypoints[1].Warp() != 7 {
		t.Errorf("super stealth: warp %d, want 7", f.Waypoints[1].Warp())
	}
	field.SetMineCount(100) // the fleet is at the edge, outside
	want := c.OptimalWarp(f, 1, &c.fleet, 0, true)
	if c.setAllWarps(); int(f.Waypoints[1].Warp()) != want {
		t.Errorf("outside: warp %d, want %d", f.Waypoints[1].Warp(), want)
	}
}

func TestWhatAFleetIs(t *testing.T) {
	c := rich(t, 2)
	for slot, d := range []struct {
		hull             uint16
		category         uint16
		rating           uint32
		warship, freight bool
	}{
		{hullFrigate, engine.PartsBeams, 10, true, false},
		{hullFrigate, engine.PartsEngines, 0, false, false},
		{hullBattleship, engine.PartsEngines, 0, true, false},
		{hullNubian, engine.PartsTorpedoes, 10, true, false},
		{hullSuperFreighter, engine.PartsEngines, 0, false, true},
		{hullRogue, engine.PartsEngines, 0, false, true},
		{hullScout, engine.PartsScanners, 0, false, false},
	} {
		c.addDesign(0, slot, d.hull, d.category, d.rating)
		ships := make([]uint16, slot+1)
		ships[slot] = 2
		f := c.addFleet(0, uint16(slot), 0, ships...)
		armed := d.category&(engine.PartsBeams|engine.PartsTorpedoes) != 0
		if c.hasWarship(f) != d.warship || c.hasFreighter(f) != d.freight || c.hasWeapons(f) != armed || c.hasScoutOrWarship(f) != (slot < 3 || slot == 6) {
			t.Errorf("hull %d: warship %v, freighter %v, weapons %v, scout or warship %v", d.hull, c.hasWarship(f), c.hasFreighter(f), c.hasWeapons(f), c.hasScoutOrWarship(f))
		}
		if c.rating(f) != int32(2*d.rating) || shipsIn(f) != 2 {
			t.Errorf("hull %d: rating %d, %d ships", d.hull, c.rating(f), shipsIn(f))
		}
	}
	c.addDesign(0, 8, hullFrigate, engine.PartsEngines, 1<<31)
	c.addDesign(0, 9, hullFrigate, engine.PartsEngines, 5)
	if got := c.rating(c.addFleet(0, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1)); got != -1<<31 {
		t.Errorf("a rating that ran over is %d", got)
	}
}

func TestMergeAndSplit(t *testing.T) {
	c := world(2)
	for slot := range 3 {
		c.addDesign(0, slot, hullScout, engine.PartsEngines, 0)
	}
	c.addFleet(0, 0, 1, 1)
	c.addFleet(0, 1, 1, 0, 1)
	c.addFleet(0, 2, 1, 1)
	c.addFleet(0, 3, 1, 1)
	c.addFleet(0, 4, 2, 1)
	c.mergeFleets(&[shipDesigns]bool{})
	if len(c.Fleets) != 5 {
		t.Fatal("merged without a design")
	}
	c.mergeFleets(&[shipDesigns]bool{0: true})
	// Fleet 2 goes into 0; 3, the one behind it, is passed over.
	if len(c.Fleets) != 4 || c.Fleets[0].ShipCount[0] != 2 || c.Fleets[2].ID != 3 {
		t.Fatalf("%d fleets, %d ships in the first", len(c.Fleets), c.Fleets[0].ShipCount[0])
	}
	if got := kinds(c.orders); !slices.Equal(got, []uint8{files.OrderMoveShips}) {
		t.Errorf("orders %v", got)
	}
	c.orders = nil
	mixed := c.Fleets[3]
	mixed.ShipCount = [shipDesigns]uint16{4, 2, 1}
	c.splitFleets(&[shipDesigns]bool{1: true, 2: true})
	if len(c.Fleets) != 5 || mixed.ShipCount != [shipDesigns]uint16{4} {
		t.Fatalf("%d fleets, %v ships left", len(c.Fleets), mixed.ShipCount)
	}
	created := c.Fleets[slices.IndexFunc(c.Fleets, func(f *engine.Fleet) bool { return f.ShipCount[2] == 1 })]
	if created.ShipCount != [shipDesigns]uint16{1: 2, 2: 1} || created.PlanetID != 2 {
		t.Errorf("the new fleet has %v ships at planet %d", created.ShipCount, created.PlanetID)
	}
	if got := kinds(c.orders); !slices.Equal(got, []uint8{files.OrderSplitFleet, files.OrderMoveShips}) {
		t.Errorf("orders %v", got)
	}
}

func TestMergeAtManyPlaces(t *testing.T) {
	c := world(2)
	c.addDesign(0, 0, hullScout, engine.PartsEngines, 0)
	place := func(n uint16) *engine.Fleet {
		f := c.addFleet(0, n, 0, 1)
		f.PlanetID, f.X = none, 2000+n%35
		return f
	}
	for n := range uint16(35) {
		place(n)
	}
	place(35 + 34) // where number 34 is, the third without room
	c.mergeFleets(&[shipDesigns]bool{0: true})
	if len(c.Fleets) != 35 || c.FleetByID(34).ShipCount[0] != 2 {
		t.Errorf("%d fleets, want 35", len(c.Fleets))
	}
}

func TestFollowNearest(t *testing.T) {
	c := world(2)
	c.addDesign(0, 3, hullScout, engine.PartsEngines, 0)
	first := c.addFleet(0, 0, 0, 0, 0, 0, 1)
	second := c.addFleet(0, 1, 2, 0, 0, 0, 1)
	if c.followNearest(first, 3, 4, 200, 300) {
		t.Error("the first fleet follows one behind it")
	}
	if c.followNearest(second, 4, 5, 200, 300) || c.followNearest(second, 3, 4, 50, 99) {
		t.Error("followed a fleet without the design, or one too far away")
	}
	if !c.followNearest(second, 3, 4, 100, 100) || !headsForTarget(second, engine.WaypointFleet, first.ID) || second.Waypoints[1].Warp() != 6 {
		t.Errorf("waypoints %+v", second.Waypoints)
	}
	followed := 0
	for range 200 {
		if c.followNearest(second, 3, 4, 50, 100) {
			followed++
		}
	}
	if followed < 70 || followed > 130 {
		t.Errorf("between the distances followed %d times in 200, want half", followed)
	}
}

func TestOrderAttack(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, 0, hullFrigate, engine.PartsBeams, 10).Slots[0].Item = 1
	c.addDesign(1, 0, hullFrigate, engine.PartsBeams, 10)
	f := c.addFleet(0, 0, 0, 5)
	f.Fuel = 100000
	near := c.addFleet(1, 0, 2, 1)
	far := c.addFleet(1, 1, 4, 1)
	own := []*engine.Fleet{f}
	// Player 1 is a computer too: it is attacked when there is nobody else.
	if !c.orderAttack(f, own, []*engine.Fleet{far, near}, true) || !headsForTarget(f, engine.WaypointFleet, near.ID) {
		t.Errorf("waypoints %+v", f.Waypoints)
	}
	// An enemy too far away: the fleet waits at the known planet nearest to it.
	far.X += 400
	if !c.orderAttack(f, own, []*engine.Fleet{far}, false) || !headsForTarget(f, engine.WaypointPlanet, 5) {
		t.Errorf("waypoints %+v", f.Waypoints)
	}
	if c.orderAttack(f, own, []*engine.Fleet{far}, false) {
		t.Error("a fleet that heads for a planet got another order")
	}
	// With little fuel it goes to a starbase first.
	f.Fuel, f.Waypoints = 0, f.Waypoints[:1]
	c.Planets[2].Owner = 0
	c.Planets[2].Flags |= engine.PlanetHasStarbase
	c.selectedKind = 0
	f.X += 90
	f.Waypoints[0].X = f.X
	if !c.orderAttack(f, own, []*engine.Fleet{far}, false) || !headsForTarget(f, engine.WaypointPlanet, 2) {
		t.Errorf("to refuel: waypoints %+v", f.Waypoints)
	}
	if c.sendToRefuel(f, true) != true || !headsForTarget(f, engine.WaypointPlanet, 0) { // only a big colony
		t.Errorf("to a big colony: waypoints %+v", f.Waypoints)
	}
}

func TestSendToEnemyPlanet(t *testing.T) {
	c := world(2)
	f := c.addFleet(0, 0, 0, 1)
	f.X += 60
	f.Waypoints[0].X = f.X
	if c.sendToEnemyPlanet(f, 200); !headsForTarget(f, engine.WaypointPlanet, 5) {
		t.Errorf("waypoints %+v", f.Waypoints)
	}
	if c.sendToEnemyPlanet(f, 100); !headsForTarget(f, engine.WaypointPlanet, 1) {
		t.Errorf("out of range: waypoints %+v", f.Waypoints)
	}
}

func TestOrderScout(t *testing.T) {
	c := rich(t, 2)
	c.addDesign(0, 0, hullScout, engine.PartsEngines, 0).Slots[0].Item = 1
	c.addDesign(0, 1, hullScout, engine.PartsBeams, 0)
	c.addDesign(1, 0, hullScout, engine.PartsEngines, 0)
	c.Planets = slices.Delete(c.Planets, 3, 5) // 3 and 4 are unexplored
	c.own[0] = &c.Planets[0]
	f := c.addFleet(0, 0, 0, 1)
	if ordered, hole := c.orderScout(f, nil, nil, true, false); !ordered || hole != nil || !headsForTarget(f, engine.WaypointPlanet, 3) {
		t.Errorf("waypoints %+v", f.Waypoints)
	}
	if ordered, _ := c.orderScout(f, nil, nil, true, false); ordered {
		t.Error("a scout under way got another order")
	}
	second := c.addFleet(0, 1, 0, 1)
	if c.orderScout(second, nil, nil, true, false); !headsForTarget(second, engine.WaypointPlanet, 4) {
		t.Errorf("the second scout: waypoints %+v", second.Waypoints)
	}
	// Everything is explored or a scout is bound for it: it watches the planet most worth an attack.
	c.info[5].attackWorth = 20
	third := c.addFleet(0, 2, 0, 1)
	if c.orderScout(third, nil, nil, true, false); !headsForTarget(third, engine.WaypointPlanet, 5) {
		t.Errorf("the third scout: waypoints %+v", third.Waypoints)
	}
	armed := c.addFleet(0, 3, 0, 0, 1)
	enemy := c.addFleet(1, 0, 2, 1)
	if c.orderScout(armed, nil, []*engine.Fleet{enemy}, true, false); !headsForTarget(armed, engine.WaypointFleet, enemy.ID) {
		t.Errorf("the armed scout: waypoints %+v", armed.Waypoints)
	}
	// An enemy too far away: it goes to the planet near that, or to a starbase first.
	enemy.X += 400
	armed.Fuel = 100000
	if c.orderScout(armed, nil, []*engine.Fleet{enemy}, false, false); !headsForTarget(armed, engine.WaypointPlanet, 5) {
		t.Errorf("near the enemy: waypoints %+v", armed.Waypoints)
	}
	armed.Fuel = 0
	if ordered, _ := c.orderScout(armed, nil, []*engine.Fleet{enemy}, false, false); !ordered || headsForTarget(armed, engine.WaypointPlanet, 5) {
		t.Errorf("to refuel: waypoints %+v", armed.Waypoints)
	}
}
