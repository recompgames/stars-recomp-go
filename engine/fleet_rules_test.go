package engine

import (
	"math"
	"testing"
)

// fleetOfVector reads the columns of a fleet of player 1: see fleet_range in emit_vectors.c of the decomp.
func fleetOfVector(g *Game, in []int64) (*Fleet, []int64) {
	f := &Fleet{Owner: 1, Version: CurrentRecordVersion, Fuel: uint32(in[2])}
	g.Players[1].TraitBits = uint32(in[0])
	f.Cargo[0] = uint32(in[1])
	in = in[3:]
	for slot := range 3 {
		f.ShipCount[slot] = uint16(in[0])
		g.ShipDesigns[1][slot] = ShipDesign{Hull: uint16(in[1]), Mass: uint16(in[5]), SlotCount: 2, Slots: [DesignSlots]DesignSlot{
			{Category: PartsEngines, Item: uint8(in[2]), Count: uint8(in[3])}, {Category: PartsMechanical, Item: itemCargoPod, Count: uint8(in[4])}}}
		in = in[6:]
	}
	return f, in
}

func TestVectorsFleetRange(t *testing.T) {
	g := &Game{Data: gameData(t)}
	eachVector(t, "fleet_range", func(in []int64) []int64 {
		f, rest := fleetOfVector(g, in)
		fuel, _ := g.FuelNeeded(f, 0, int(rest[0]), int32(rest[1]))
		reach, radiates := g.FleetRange(f, 0, int(rest[0]))
		return []int64{int64(fuel), int64(reach), flag(radiates)}
	})
}

func TestVectorsFuelBurned(t *testing.T) {
	eachVector(t, "fuel_burned", func(in []int64) []int64 {
		return []int64{int64((FuelBurned(int32(in[0]), int32(in[1]), int32(in[2])) + 9) / 10)}
	})
}

func TestFuel(t *testing.T) {
	for _, c := range []struct{ use, distance, mass, want int32 }{{100, 49, 100, 25}, {100, 81, 2*100 + 210, 166}} {
		if got := (FuelBurned(c.use, c.distance, c.mass) + 9) / 10; got != c.want {
			t.Errorf("%d kT over %d ly need %d, want %d", c.mass, c.distance, got, c.want)
		}
	}
}

func TestFuelConstants(t *testing.T) {
	constants := gameData(t).Rules.Constants
	for name, want := range map[string]float64{"fuel_almost_one": 0.9999, "fuel_per_kt": 0.0005, "distance_round_up": 0.99999, "just_below_one": 0.9999} {
		if got := constants[name].Float64(); math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("%s is %v, want %v", name, got, want)
		}
	}
}

func TestEqualDesign(t *testing.T) {
	const old = 128
	g := &Game{}
	for n := range g.ShipDesigns[1] {
		g.ShipDesigns[1][n].Flags = DesignFree
	}
	d := ShipDesign{Hull: 3, SlotCount: 2, Slots: [DesignSlots]DesignSlot{{Category: PartsEngines, Item: 2, Count: 1}, {Item: 7}}}
	own := &g.ShipDesigns[1][4]
	*own = d
	if got := g.EqualDesign(&d, 1); got != -1 {
		t.Errorf("a design that can still be built counts: %d", got)
	}
	own.Flags = old
	own.Slots[1].Item = 9 // an empty slot has no part
	if got := g.EqualDesign(&d, 1); got != 4 {
		t.Errorf("slot %d, want 4", got)
	}
	own.Slots[0].Count = 2
	if got := g.EqualDesign(&d, 1); got != -1 {
		t.Errorf("another number of engines is equal: %d", got)
	}
}
