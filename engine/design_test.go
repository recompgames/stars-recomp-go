package engine

import "testing"

// design makes a design of hull with parts, and its mass and cost by the prices of the tables.
func design(g *Game, hull uint16, parts ...DesignSlot) *ShipDesign {
	d := &ShipDesign{Hull: hull, SlotCount: uint8(len(parts))}
	copy(d.Slots[:], parts)
	g.RecomputeDesignStats(d, None)
	return d
}

func TestComputersAndJammers(t *testing.T) {
	for _, c := range []struct {
		percent int16
		count   uint8
		want    int16
	}{{20, 3, 48}, {30, 2, 51}} {
		if got := BetterAccuracy(0, c.percent, c.count); got != c.want {
			t.Errorf("%d computers of %d percent: %d, want %d", c.count, c.percent, got, c.want)
		}
	}
	g := &Game{Data: gameData(t)}
	jammer := func(percent int16) uint8 {
		for item := uint8(electricalFirstJammer); item <= electricalLastJammer; item++ {
			if g.Part(PartsElectrical, item).Value == percent {
				return item
			}
		}
		t.Fatalf("no jammer of %d percent", percent)
		return 0
	}
	for _, c := range []struct {
		percent        int16
		count          uint8
		ship, starbase uint8
	}{{20, 2, 36, 27}, {50, 4, 94, 71}, {50, 6, 95, 72}} {
		slot := DesignSlot{PartsElectrical, jammer(c.percent), c.count}
		if got := g.BattleJamming(design(g, 9, slot)); got != c.ship {
			t.Errorf("%d jammers of %d percent: %d, want %d", c.count, c.percent, got, c.ship)
		}
		if got := g.BattleJamming(design(g, 34, slot)); got != c.starbase {
			t.Errorf("%d jammers of %d percent on a starbase: %d, want %d", c.count, c.percent, got, c.starbase)
		}
	}
	d := design(g, 9, DesignSlot{PartsElectrical, electricalFirstComputer, 3})
	initiative, accuracy := g.DesignInitiative(d)
	if want := int16(g.Hull(9).Traits&63) + 3; initiative != want || accuracy != 48 {
		t.Errorf("three computers: initiative %d, accuracy %d, want %d, 48", initiative, accuracy, want)
	}
}

func TestJamPercent(t *testing.T) {
	g := &Game{Data: gameData(t)}
	for item := uint8(electricalFirstJammer); item <= electricalLastJammer; item++ {
		if g.Part(PartsElectrical, item).Value == 20 {
			if got := g.DesignJamPercent(design(g, 9, DesignSlot{PartsElectrical, item, 2})); got != 36 {
				t.Errorf("%d, want 36", got)
			}
			return
		}
	}
	t.Error("no jammer of 20 percent")
}

func TestCloak(t *testing.T) {
	for _, c := range [][2]int{{70, 35}, {100, 50}, {101, 50}, {140, 55}, {300, 75}, {540, 85}, {612, 88}, {1124, 96}, {1892, 98}} {
		if got := CloakPercent(int16(c[0])); int(got) != c[1] {
			t.Errorf("%d units: %d, want %d", c[0], got, c[1])
		}
	}
	if got := CloakedRange(300*300, 75); got != 5625 {
		t.Errorf("range 300 against 75 percent: %d, want 5625", got)
	}
}

// vectorDesign makes a design from the columns behind those of its builder.
func vectorDesign(in []int64) *ShipDesign {
	d := &ShipDesign{Version: InfoLevelEverything, Hull: uint16(in[0]), SlotCount: uint8(in[1])}
	for n := range d.Slots[:d.SlotCount] {
		d.Slots[n] = DesignSlot{uint16(in[2+3*n]), uint8(in[3+3*n]), uint8(in[4+3*n])}
	}
	return d
}

func TestVectorsDesignStats(t *testing.T) {
	data := gameData(t)
	eachVector(t, "recompute_design_stats", func(in []int64) []int64 {
		d := vectorDesign(in[8:])
		vectorBuilder(t, data, in).RecomputeDesignStats(d, 1)
		return []int64{int64(d.Mass), int64(d.Resources), int64(d.Minerals[0]), int64(d.Minerals[1]), int64(d.Minerals[2]), int64(d.Strength)}
	})
}

func TestVectorsJamPercent(t *testing.T) {
	data := gameData(t)
	eachVector(t, "design_jam_percent", func(in []int64) []int64 {
		return []int64{int64(vectorBuilder(t, data, in).DesignJamPercent(vectorDesign(in[8:])))}
	})
}

func TestVectorsDesignValues(t *testing.T) {
	data := gameData(t)
	eachVector(t, "design_values", func(in []int64) []int64 {
		g, d := vectorBuilder(t, data, in), vectorDesign(in[8:])
		g.RecomputeDesignStats(d, 1)
		s := g.DesignScannerRanges(d, 1)
		percent, stealer := g.DesignCloakPercent(d, 1)
		return []int64{
			int64(g.DesignShieldStrength(d, 1)), int64(int32(g.BattleRating(d))), int64(s.Normal), int64(s.Penetrating), int64(s.CloakLeft),
			flag(s.StealsFromFleets) + 2*flag(s.StealsFromPlanets), int64(percent), int64(stealer),
		}
	})
}

func TestVectorsItemUsable(t *testing.T) {
	data := gameData(t)
	eachVector(t, "check_item_usable", func(in []int64) []int64 {
		g := vectorBuilder(t, data, in)
		g.Players[1].ResearchFields, g.Players[1].SpecialParts = uint8(in[8]), uint16(in[9])
		return []int64{int64(g.ItemUsable(uint16(in[10]), uint8(in[11]), 1))}
	})
}
