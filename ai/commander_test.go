package ai

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func TestMoveCargo(t *testing.T) {
	c := world(2)
	c.addDesign(0, 0, hullSuperFreighter, engine.PartsEngines, 0)
	c.Data.Hulls.Ships[hullSuperFreighter].Hold = 300
	c.Data.Hulls.Ships[hullSuperFreighter].Slots = nil
	f := c.addFleet(0, 0, 0, 1)
	hold := c.FleetCargoCapacity(f)
	if hold < 200 {
		t.Fatalf("hold %d", hold)
	}
	if got := c.moveCargo(planetOf(f), fleetThing(f), 0, 150); got != 150 || f.Cargo[0] != 150 || c.Planets[0].SurfaceCargo[0] != 850 {
		t.Errorf("loaded %d, aboard %d, left %d", got, f.Cargo[0], c.Planets[0].SurfaceCargo[0])
	}
	if got := c.moveCargo(planetOf(f), fleetThing(f), 0, -1000); got != 150 || c.Planets[0].SurfaceCargo[0] != 1000 {
		t.Errorf("unloaded %d", got)
	}
	if got := c.moveCargo(planetOf(f), fleetThing(f), 0, 0) + c.moveCargo(fleetThing(f), planetOf(f), 0, 5); got != 0 {
		t.Errorf("moved %d of nothing", got)
	}
	want := []uint8{files.OrderCargoWords, files.OrderCargoWords}
	if got := kinds(c.orders); !slices.Equal(got, want) {
		t.Errorf("orders %v, want %v", got, want)
	}
	c.moveColonists(f, 100)
	if c.fleet.Cargo[engine.CargoColonists] != 100 {
		t.Error("the copy of the fleet was not read again")
	}
	if got := c.landColonists(f.ID, 5, 500); got != 100 || c.Planets[5].SurfaceCargo[engine.CargoColonists] != 2100 {
		t.Errorf("landed %d", got)
	}
	if got := c.landColonists(f.ID, 5, 500) + c.landColonists(f.ID, 5, 0); got != 0 || len(c.orders) != 4 {
		t.Errorf("landed %d more, %d orders", got, len(c.orders))
	}
	// Things that are not there, and fuel of a packet.
	if c.changeCargo(engine.ObjectFleet, 99, 0, 5) != 0 || c.changeCargo(engine.ObjectPlanet, 99, 0, 5) != 0 || c.changeCargo(engine.ObjectMapObject, 99, 0, 5) != 0 {
		t.Error("changed the cargo of nothing")
	}
}

func TestStoreForNoPlanetCompletesATransfer(t *testing.T) {
	c := world(2)
	nowhere := engine.Planet{ID: none}
	c.storePlanet(&nowhere)
	if len(c.orders) != 0 {
		t.Error("an order without a change")
	}
	c.logCargo(cargoHalf{id: 3, kind: engine.ObjectFleet, amounts: [5]int32{-7}})
	c.storePlanet(&nowhere)
	if len(c.orders) != 1 || c.cargoWaits != nil {
		t.Errorf("%d orders", len(c.orders))
	}
}

func TestStoreFleetAndPlanet(t *testing.T) {
	c := world(2)
	f := c.addFleet(0, 0, 0, 1)
	changed := *f
	changed.BattlePlan = 2
	changed.Flags |= engine.FleetRepeatsOrders
	c.storeFleet(&changed)
	if got := kinds(c.orders); !slices.Equal(got, []uint8{files.OrderFleetPlan, files.OrderRepeat}) || f.BattlePlan != 2 {
		t.Errorf("orders %v", got)
	}
	changed.ID = 77
	if c.storeFleet(&changed) {
		t.Error("stored a fleet that is not there")
	}
	c.orders = nil
	p := c.Planets[0]
	p.Installations2 |= engine.PlanetLeftoverResearchOnly
	p.DriverTarget = 5
	c.storePlanet(&p)
	p.Queue = []engine.ProdItem{planetItem(engine.ProdMine, 1)}
	c.storePlanet(&p)
	p.Queue = nil
	c.storePlanet(&p)
	if got := kinds(c.orders); !slices.Equal(got, []uint8{files.OrderPlanetSettings, files.OrderProduction, files.OrderProduction}) {
		t.Errorf("orders %v", got)
	}
	if got := planetSettings(&p); got != 5<<1|1 {
		t.Errorf("settings %#x", got)
	}
}

func TestSelection(t *testing.T) {
	c := world(2)
	c.addDesign(0, 0, hullScout, engine.PartsEngines, 0)
	f := c.addFleet(0, 0, 0, 1)
	c.selectPlanet(0)
	if c.fleet.ID != f.ID || c.cursor.ID != 0 {
		t.Errorf("planet 0: fleet %d, planet %d", c.fleet.ID, c.cursor.ID)
	}
	c.selectPlanet(1)
	if c.fleet.ID != none || c.cursor.ID != 1 {
		t.Errorf("planet 1: fleet %d, planet %d", c.fleet.ID, c.cursor.ID)
	}
	c.selectPlanet(77)
	c.selectFleet(77)
	if c.selectedKind != engine.ObjectPlanet || c.selectedID != 1 {
		t.Error("selected something that is not there")
	}
	c.selectFleet(f.ID)
	if c.cursor.ID != 0 {
		t.Errorf("the fleet is at planet 0, the cursor at %d", c.cursor.ID)
	}
	space := c.addFleet(0, 1, 0, 1)
	space.PlanetID = none
	if c.selectFleet(space.ID); c.cursor.ID != none {
		t.Errorf("a fleet in space: the cursor is at %d", c.cursor.ID)
	}
	c.deleteFleet(space, f.ID)
	if c.fleet.ID != f.ID || len(c.Fleets) != 1 {
		t.Errorf("after deleting the selected fleet %d is selected", c.fleet.ID)
	}
}
