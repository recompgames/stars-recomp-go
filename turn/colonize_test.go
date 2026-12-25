package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestColonize(t *testing.T) {
	y, f := oneFleet(t, 2, 1, engine.TraitJackOfAllTrades)
	d := &y.ShipDesigns[0][0]
	d.Slots[1], d.SlotCount = engine.DesignSlot{Category: engine.PartsMechanical, Item: 0, Count: 1}, 2
	d.Minerals = [engine.Minerals]uint16{10, 7, 25}
	p := &y.Planets[0]
	for axis := range p.EnvCurrent { // the best place for the race
		y.Players[0].EnvLow[axis], y.Players[0].EnvCenter[axis], y.Players[0].EnvHigh[axis] = 15, 50, 85
		p.EnvCurrent[axis], p.EnvOriginal[axis] = 50, 50
	}
	f.PlanetID, f.X, f.Y, f.Cargo = 0, y.Positions[0].X, y.Positions[0].Y, [4]uint32{3, 0, 0, 25}
	f.Waypoints[0] = engine.Waypoint{X: f.X, Y: f.Y, Flags: engine.WaypointPlanet | engine.TaskColonize}
	if value := engine.PlanetValue(p, &y.Players[0]); value <= 0 {
		t.Fatalf("the planet has the value %d", value)
	}
	y.executeWaypointOrders(phaseAfterMove)
	y.resolveLandings()
	// two ships: 20 * 3 / 4 + 3 on board, 14 * 3 / 4, 50 * 3 / 4
	if want := [4]uint32{18, 10, 37, 25}; p.Owner != 0 || p.SurfaceCargo != want {
		t.Errorf("owner %d with %v, want 0 with %v", p.Owner, p.SurfaceCargo, want)
	}
	if f.Flags&engine.FleetEmpty == 0 {
		t.Error("the colony ships are still there")
	}
}

func TestScrapWithoutRoomForSalvage(t *testing.T) {
	const scrappedInSpace = 91
	y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	f.Waypoints[0].SetTask(engine.TaskScrap)
	y.MapObjects = make([]*engine.MapObject, engine.MaxMapObjects)
	for n := range y.MapObjects {
		y.MapObjects[n] = &engine.MapObject{}
	}
	y.executeWaypointOrders(phaseFirst)
	if f.Flags&engine.FleetEmpty == 0 || len(y.messages) != 1 || y.messages[0].ID != scrappedInSpace {
		t.Errorf("flags %#x, messages %+v", f.Flags, y.messages)
	}
}
