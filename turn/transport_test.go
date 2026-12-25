package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// freighter is a year with one fleet at the own planet 0 that has room for 500 kT; the planet has 300 kT of each
// mineral and 300 hundreds of colonists.
func freighter(t *testing.T, action, amount uint16) (*year, *engine.Fleet) {
	y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	d := &y.ShipDesigns[0][0]
	d.Slots[1], d.SlotCount = engine.DesignSlot{Category: engine.PartsMechanical, Item: 4, Count: 2}, 2
	for hull := uint16(0); y.FleetCargoCapacity(f) != 500; hull++ { // 2 pods of 250 kT and a hull without a hold
		d.Hull = hull
	}
	p := &y.Planets[0]
	p.Owner, p.SurfaceCargo = 0, [4]uint32{300, 300, 300, 300}
	f.PlanetID, f.X, f.Y = 0, y.Positions[0].X, y.Positions[0].Y
	f.Waypoints[0] = engine.Waypoint{X: f.X, Y: f.Y, TargetID: 0, Flags: engine.WaypointPlanet | engine.TaskTransport, Orders: [5]uint16{action<<engine.OrderActionShift | amount}}
	return y, f
}

func TestTransportActions(t *testing.T) {
	for _, c := range []struct {
		name                 string
		action, amount       uint16
		phase                int
		before, after, there uint32
		over                 bool
	}{
		{"load all", engine.OrderLoadAll, 0, 2, 0, 300, 0, true},                              // min(available 300, room 500)
		{"load all, little room", engine.OrderLoadAll, 0, 2, 400, 500, 200, true},             // min(300, room 500 - 400)
		{"unload all", engine.OrderUnloadAll, 0, 1, 120, 0, 420, false},                       // carried 120; the load phase ends the order
		{"load exactly", engine.OrderLoadExact, 80, 2, 10, 90, 220, true},                     // 80 more
		{"load exactly too much", engine.OrderLoadExact, 400, 2, 0, 300, 0, true},             // min(400, available 300) is good enough
		{"unload exactly", engine.OrderUnloadExact, 50, 1, 120, 70, 350, false},               // min(carried 120, 50)
		{"unload exactly too much", engine.OrderUnloadExact, 200, 1, 120, 0, 420, false},      // min(120, 200)
		{"fill to percent", engine.OrderFillToPercent, 40, 2, 0, 200, 100, true},              // 40 * 500 / 100
		{"fill to percent, too little", engine.OrderFillToPercent, 80, 2, 0, 300, 0, false},   // 80 * 500 / 100 = 400 > 300: goes on
		{"wait for percent", engine.OrderWaitForPercent, 60, 2, 0, 300, 0, true},              // 60 * 500 / 100
		{"wait for percent, too little", engine.OrderWaitForPercent, 90, 2, 0, 300, 0, false}, // 450 > 300: goes on
		{"dunnage", engine.OrderLoadDunnage, 0, 2, 100, 400, 0, true},                         // min(300, room 400), in the second pass
		{"set amount to, more", engine.OrderSetAmount, 150, 2, 100, 150, 250, true},           // loads 150 - 100
		{"set amount to, less", engine.OrderSetAmount, 60, 1, 100, 60, 340, false},            // unloads 100 - 60
		{"set waypoint to, less", engine.OrderSetWaypoint, 120, 2, 0, 180, 120, true},         // loads 300 - 120
		{"set waypoint to, more", engine.OrderSetWaypoint, 350, 1, 100, 50, 350, false},       // unloads min(100, 350 - 300)
	} {
		y, f := freighter(t, c.action, c.amount)
		f.Cargo[0] = c.before
		y.executeWaypointOrders(c.phase)
		over := f.Waypoints[0].Task() == engine.TaskNone
		if there := y.Planets[0].SurfaceCargo[0]; f.Cargo[0] != c.after || there != c.there || over != c.over {
			t.Errorf("%s: carries %d and leaves %d, over %v; want %d, %d, %v", c.name, f.Cargo[0], there, over, c.after, c.there, c.over)
		}
	}
}

func TestPercentOrderQuirk(t *testing.T) {
	y, f := freighter(t, engine.OrderFillToPercent, 50)
	f.Cargo[0] = 100
	y.executeWaypointOrders(2)
	if f.Cargo[0] != 350 { // 100 + 50 * 500 / 100
		t.Errorf("loads %d, want 250", int(f.Cargo[0])-100)
	}
}

// TestLargeFleetPercent: above 65535 kT the capacity is divided first.
func TestLargeFleetPercent(t *testing.T) {
	y, f := freighter(t, 0, 0)
	f.ShipCount[0] = 1001 // 500500 kT
	tr := &transport{placeOrders: &placeOrders{year: y}, f: f}
	if got := tr.percentOfCapacity(0, 33); got != 33*5005 {
		t.Errorf("33 percent of 500500 are %d", got)
	}
}

func TestTargetIsGone(t *testing.T) {
	y, f := freighter(t, engine.OrderLoadAll, 0)
	setTarget(&f.Waypoints[0], engine.WaypointFleet, 77)
	y.executeWaypointOrders(2)
	if f.Waypoints[0].Task() != engine.TaskNone || f.Cargo[0] != 0 {
		t.Errorf("the order goes on: %+v", f.Waypoints[0])
	}
	if got := y.changeCargo(engine.ObjectFleet, 77, 0, 5); got != 0 {
		t.Errorf("a fleet that is gone takes %d", got)
	}
}

func TestLoadFromEmptyPlanet(t *testing.T) {
	y, f := freighter(t, engine.OrderLoadExact, 80)
	y.Planets[0].SurfaceCargo[0] = 0
	y.executeWaypointOrders(2)
	if f.Cargo[0] != 0 || y.Planets[0].SurfaceCargo[0] != 0 || f.Waypoints[0].Task() != engine.TaskNone {
		t.Errorf("carries %d, the planet has %d", f.Cargo[0], y.Planets[0].SurfaceCargo[0])
	}
}

// TestWaitsForFuelOfMiners: a fuel dunnage order at a planet without owner takes the fleet that mines there as
// the target; the message about the fuel that is missing names the planet, which the waypoint keeps.
func TestWaitsForFuelOfMiners(t *testing.T) {
	const waitsForFuel = 60
	y, f := freighter(t, 0, 0)
	y.Planets[0].Owner = engine.None
	f.Waypoints[0].Orders = [5]uint16{engine.CargoFuel: engine.OrderLoadDunnage << engine.OrderActionShift}
	f.Waypoints, f.Fuel = append(f.Waypoints, to(1385, 1390, 9)), 0
	y.ShipDesigns[0][1] = y.ShipDesigns[0][0]
	y.ShipDesigns[0][1].Slots[1] = engine.DesignSlot{Category: engine.PartsRobots, Item: 1, Count: 1}
	miner := y.CreateFleet(0, 0)
	miner.ShipCount[1], miner.Flags = 1, engine.FleetStayed
	y.executeWaypointOrders(2)
	if len(y.messages) != 1 || y.messages[0].ID != waitsForFuel || y.messages[0].Values[1] != 0 || f.Waypoints[0].TargetKind() != engine.WaypointPlanet {
		t.Errorf("messages %+v, waypoint %+v", y.messages, f.Waypoints[0])
	}
}

func TestNoFuelFromOtherPlayer(t *testing.T) {
	const cannotLoadFuel = 294
	y, f := freighter(t, 0, 0)
	other := y.CreateFleet(1, 0)
	setTarget(&f.Waypoints[0], engine.WaypointFleet, other.ID)
	f.Waypoints[0].Orders = [5]uint16{engine.CargoFuel: engine.OrderLoadDunnage << engine.OrderActionShift}
	f.Waypoints, f.Fuel = append(f.Waypoints, to(1385, 1390, 9)), 0
	y.executeWaypointOrders(phaseLast)
	if len(y.messages) != 1 || y.messages[0].ID != cannotLoadFuel || f.Waypoints[0].Task() != engine.TaskTransport {
		t.Errorf("messages %+v, waypoint %+v", y.messages, f.Waypoints[0])
	}
}

func TestLandingsAreFull(t *testing.T) {
	y, f := freighter(t, 0, 0)
	y.Landings = make([]engine.Landing, mostLandings)
	for n := range y.Landings {
		y.Landings[n].Planet = 9
	}
	y.addLanding(f, 0, 5)
	if len(y.Landings) != mostLandings {
		t.Errorf("%d landings", len(y.Landings))
	}
	y.addLanding(f, 9, 5)
	if y.Landings[0].Colonists != 5 {
		t.Errorf("a second landing of the fleet is not added: %+v", y.Landings[0])
	}
}
