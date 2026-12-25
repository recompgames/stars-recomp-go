package engine

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

func TestResearchCost(t *testing.T) {
	g := &Game{Data: gameData(t)}
	p := &g.Players[0]
	p.TechLevels = [TechFields]int8{3, 3, 3, 3, 3, 3}
	for f, price := range []int8{0, 1, 2} {
		p.Attrs[RaceAttrResearchCosts+f] = price
	}
	for field, want := range []uint32{683, 390, 195} {
		if got := g.ResearchLevelCost(field, 4, 0); got != want {
			t.Errorf("field %d: %d, want %d", field, got, want)
		}
	}
	g.Header.Flags80 = GameSlowTech
	if got := g.ResearchLevelCost(1, 4, 0); got != 780 {
		t.Errorf("slow technology: %d, want 780", got)
	}
}

func TestPercentPaid(t *testing.T) {
	for _, c := range [][3]int32{{3, 10, 39}, {33, 100, 33}, {9, 120, 7}} {
		if got := PercentPaid(c[0], c[1]); got != c[2] {
			t.Errorf("%d of %d: %d, want %d", c[0], c[1], got, c[2])
		}
	}
}

func TestMiniaturizedCost(t *testing.T) {
	for _, c := range []struct {
		cost         uint16
		levels       int16
		bleedingEdge bool
		want         uint16
	}{{100, 3, false, 88}, {10, 4, false, 8}, {7, 4, false, 6}, {2, 19, false, 1}, {50, 19, true, 10}, {100, 0, false, 100}, {0, 5, false, 0}} {
		if got := MiniaturizedCost(c.cost, c.levels, c.bleedingEdge); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

func TestItemCost(t *testing.T) {
	g := &Game{Data: gameData(t)}
	p := &g.Players[0]
	*p = *plainRace()
	planet := &Planet{}
	entry := func(class, item uint32) ProdItem { return ProdItem(class<<17 | item<<10 | 1) }
	check := func(name string, entry ProdItem, want [4]int32) {
		t.Helper()
		if got := g.ItemCost(planet, entry, 0); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	factory := [4]int32{2: 4, 3: int32(p.Attrs[RaceAttrFactoryCost])}
	check("factory", entry(ProdClassPlanet, ProdFactory), factory)
	check("mine", entry(ProdClassPlanet, ProdMine), [4]int32{3: int32(p.Attrs[RaceAttrMineCost])})
	check("packet", entry(ProdClassPlanet, ProdPacketBoranium), [4]int32{1: 110, 3: 10})
	check("terraforming", entry(ProdClassPlanet, ProdTerraform), [4]int32{3: 100})
	p.TraitBits |= 1<<LesserLightFactories | 1<<LesserTotalTerraforming | 1<<LesserMineralAlchemy
	factory[2] = 3
	check("light factory", entry(ProdClassPlanet, ProdAutoFactories), factory)
	check("alchemy", entry(ProdClassPlanet, ProdAlchemy), [4]int32{3: 25})
	p.Attrs[RaceAttrPrimaryTrait] = TraitClaimAdjuster
	check("cheap terraforming", entry(ProdClassPlanet, ProdTerraform), [4]int32{3: 35})
	defense := g.ItemCost(planet, entry(ProdClassPlanet, ProdDefense), 0)
	p.Attrs[RaceAttrPrimaryTrait] = TraitInnerStrength
	check("defense", entry(ProdClassPlanet, ProdDefense), [4]int32{defense[0] * 3 / 5, defense[1] * 3 / 5, defense[2] * 3 / 5, defense[3] * 3 / 5})
	p.Attrs[RaceAttrPrimaryTrait] = TraitPacketPhysics
	check("mixed packet", entry(ProdClassPlanet, ProdPacketMixed), [4]int32{25, 25, 25, 5})

	g.ShipDesigns[0][3] = ShipDesign{Minerals: [3]uint16{1, 2, 3}, Resources: 4}
	check("ship", entry(ProdClassShip, 3), [4]int32{1, 2, 3, 4})
	g.ShipDesigns[0][3].Flags = DesignFree
	check("no design", entry(ProdClassShip, 3), [4]int32{})
}

// The numbers follow from economy.md 9.3 by hand.
func TestStarbaseCost(t *testing.T) {
	g := &Game{Data: gameData(t)}
	*(&g.Players[0]) = *plainRace()
	lasers := func(hull uint16, item, count uint8) *ShipDesign {
		d := &ShipDesign{Hull: hull, SlotCount: 1}
		d.Slots[0] = DesignSlot{PartsBeams, item, count}
		g.RecomputeDesignStats(d, 0)
		return d
	}
	halves := func(c Cost) Cost {
		for n := range c {
			c[n] = (c[n] + 1) / 2
		}
		return c
	}
	part := func(item uint8, count uint16) Cost {
		c, _ := g.PartCost(PartsBeams, item, 0, false)
		for n := range c {
			c[n] *= count
		}
		return c
	}
	old := lasers(34, 0, 4)
	check := func(name string, d, old *ShipDesign, want Cost) {
		t.Helper()
		if got := g.StarbaseCost(d, old, 0); got != halves(want) {
			t.Errorf("%s: %v, want %v", name, got, halves(want))
		}
	}
	check("new", old, nil, old.Cost())
	check("the same", old, old, Cost{})
	check("six more", lasers(34, 0, 10), old, part(0, 6))
	check("fewer", lasers(34, 0, 1), old, Cost{})
	want, back := part(5, 4), part(0, 4)
	for n := range want {
		want[n] = max(want[n]-back[n]*8/10, want[n]*2/10)
	}
	check("another weapon", lasers(34, 5, 4), old, want)
	larger := lasers(36, 0, 4)
	want = larger.Cost()
	for n, back := range old.Cost() {
		want[n] = max(want[n]-back/2, want[n]/2)
	}
	check("another hull", larger, old, want)
	g.Players[0].TraitBits |= 1 << LesserImprovedStarbases
	want = old.Cost()
	for n := range want {
		want[n] -= want[n] / 5
	}
	check("improved starbases", old, nil, want)
}

// vectorBuilder makes player 1 from the first eight columns.
func vectorBuilder(t *testing.T, data *gamedata.Data, in []int64) *Game {
	t.Helper()
	g := &Game{Data: data}
	p := &g.Players[1]
	p.Attrs[RaceAttrPrimaryTrait], p.TraitBits = int8(in[0]), uint32(in[1])
	for f := range p.TechLevels {
		p.TechLevels[f] = int8(in[2+f])
	}
	return g
}

func TestVectorsResearchLevelCost(t *testing.T) {
	data := gameData(t)
	eachVector(t, "research_level_cost", func(in []int64) []int64 {
		g := &Game{Data: data}
		p := &g.Players[1]
		for f := range p.TechLevels {
			p.TechLevels[f] = int8(in[2+f])
		}
		p.Attrs[RaceAttrResearchCosts+in[0]] = int8(in[8])
		if in[9] != 0 {
			g.Header.Flags80 = GameSlowTech
		}
		return []int64{int64(int32(g.ResearchLevelCost(int(in[0]), int(in[1]), 1)))}
	})
}

func TestVectorsPartCost(t *testing.T) {
	data := gameData(t)
	eachVector(t, "part_cost", func(in []int64) []int64 {
		c, doubled := vectorBuilder(t, data, in).PartCost(uint16(in[8]), uint8(in[9]), 1, false)
		return []int64{int64(c[0]), int64(c[1]), int64(c[2]), int64(c[3]), flag(doubled)}
	})
}
