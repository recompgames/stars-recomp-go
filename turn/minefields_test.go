package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func addField(y *year, owner uint16, mineType uint8, mines int32, at uint16) *engine.MapObject {
	m := y.CreateMapObject(owner, engine.KindMinefield)
	m.X, m.Y = at, at
	m.SetMineType(mineType)
	m.SetMineCount(mines)
	return m
}

func TestMineChance(t *testing.T) {
	for warp, chances := range map[int16][3]uint16{5: {3, 0, 0}, 7: {9, 10, 70}, 10: {18, 40, 175}} {
		for mineType, chance := range chances {
			y, _ := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
			var fields [3]crossings
			fields[mineType].add(4, 5) // one light year
			for range 20000 {
				roll := engine.Random(y.Random)
				want := chance != 0 && roll.Below(1000) < chance
				if at, _, hit := y.firstHit(&fields, warp, 0); hit != want || hit && at != 4 || y.Random != roll {
					t.Fatalf("type %d at warp %d: hit %t, want %t with a chance of %d; generator %v, want %v", mineType, warp, hit, want, chance, y.Random, roll)
				}
				if chance == 0 {
					break
				}
			}
		}
	}
	for trait, draws := range map[int8]bool{engine.TraitSpaceDemolition: false, engine.TraitJackOfAllTrades: true} {
		y, f := oneFleet(t, 1, 1, trait)
		addField(y, 1, engine.MineStandard, 10000, 1000)
		f.Waypoints = append(f.Waypoints, to(1200, 1000, 5))
		before := y.Random
		y.hitsMinefield(f, 25)
		if y.Random != before != draws {
			t.Errorf("trait %d at warp 5: draws %t, want %t", trait, !draws, draws)
		}
	}
}

func TestCrossings(t *testing.T) {
	var c crossings
	for _, part := range []crossing{{20, 30}, {5, 10}, {31, 35}, {11, 12}, {40, 50}, {34, 41}} {
		c.add(part.from, part.to)
	}
	if want := (crossings{{5, 10}, {11, 12}, {20, 30}, {31, 50}}); len(c) != len(want) || c[3] != want[3] || c[0] != want[0] {
		t.Errorf("%v, want %v", c, want)
	}
}

func TestMineDecay(t *testing.T) {
	for _, c := range []struct {
		mines     int32
		planets   int
		trait     int8
		detonates uint8
		want      int32
	}{{1000, 2, 9, 0, 900}, {1000, 2, engine.TraitSpaceDemolition, 0, 960}, {1000, 2, 9, 1, 650}, {300, 0, 9, 0, 290}} {
		y, _ := oneFleet(t, 1, 1, c.trait)
		m := addField(y, 0, engine.MineStandard, c.mines, 1300)
		m.SetDetonating(c.detonates)
		for n := range c.planets {
			y.Positions = append(y.Positions, engine.Point{X: 1300 + uint16(n), Y: 1300})
			y.Header.PlanetCount++
		}
		if y.wearDownMinefields(); m.MineCount() != c.want {
			t.Errorf("%+v: %d mines are left", c, m.MineCount())
		}
	}
}

func TestMineDamage(t *testing.T) {
	for _, c := range []struct {
		ships   uint16
		engines uint8
		want    int32
	}{{1, 1, 500}, {5, 1, 5 * 100}, {1, 2, 1000}} {
		y, f := oneFleet(t, c.ships, c.engines, engine.TraitJackOfAllTrades)
		b := blast{fleet: f, mineType: engine.MineStandard}
		if y.damageByMines(&b); b.damage != c.want || b.killed != 0 {
			t.Errorf("%d ships with %d engines: damage %d, want %d; %d killed", c.ships, c.engines, b.damage, c.want, b.killed)
		}
	}
}

// TestMineSalvage: the survivors lose all minerals, which go to the salvage that is there.
func TestMineSalvage(t *testing.T) {
	y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	f.Cargo = [4]uint32{100, 0, 50, 25}
	heap := y.CreateMapObject(1, engine.KindPacket)
	heap.X, heap.Y = 1100, 1100
	b := blast{fleet: f, killed: 1, x: 1100, y: 1100}
	y.leaveMineSalvage(&b)
	if f.Cargo != [4]uint32{3: 25} || b.salvage != heap || heap.Mineral(0) != 100 || heap.Mineral(2) != 50 {
		t.Errorf("on board %v, salvage %+v", f.Cargo, b.salvage)
	}
}
