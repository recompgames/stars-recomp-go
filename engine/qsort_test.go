package engine

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestQsort(t *testing.T) {
	type entry struct{ key, number int }
	byKey := func(a, b *entry) int { return a.key - b.key }
	random := rand.New(rand.NewPCG(1, 2))
	for length := range 60 {
		for range 20 {
			list := make([]entry, length)
			for n := range list {
				list[n] = entry{random.IntN(length/2 + 1), n}
			}
			sorted := slices.Clone(list)
			Qsort(sorted, byKey)
			if !slices.IsSortedFunc(sorted, func(a, b entry) int { return a.key - b.key }) {
				t.Fatalf("%v becomes %v", list, sorted)
			}
			slices.SortFunc(sorted, func(a, b entry) int { return a.number - b.number })
			if !slices.Equal(sorted, list) {
				t.Fatal("entries are lost")
			}
		}
	}
	// Worked out by hand: equal entries change places, but not in a list that is sorted already.
	list := []entry{{2, 0}, {2, 1}, {1, 2}}
	Qsort(list, byKey)
	if want := []entry{{1, 2}, {2, 1}, {2, 0}}; !slices.Equal(list, want) {
		t.Errorf("equal entries: %v, want %v", list, want)
	}
	list = []entry{{1, 0}, {1, 1}, {1, 2}, {2, 3}}
	Qsort(list, byKey)
	if want := []entry{{1, 0}, {1, 1}, {1, 2}, {2, 3}}; !slices.Equal(list, want) {
		t.Errorf("a sorted list: %v", list)
	}
}

func TestOrbitalAdjusters(t *testing.T) {
	g := &Game{}
	d := &g.ShipDesigns[1][3]
	d.SlotCount = 3
	d.Slots[0] = DesignSlot{Category: PartsRobots, Item: 7, Count: 2}
	d.Slots[1] = DesignSlot{Category: PartsRobots, Item: 6, Count: 5} // another robot
	d.Slots[2] = DesignSlot{Category: PartsRobots, Item: 7, Count: 1}
	d.Slots[3] = DesignSlot{Category: PartsRobots, Item: 7, Count: 9} // the hull has no such slot
	f := &Fleet{Owner: 1}
	f.ShipCount[3], f.ShipCount[4] = 4, 6
	if got := g.OrbitalAdjusters(f); got != 12 {
		t.Errorf("%d adjusters, want 12", got)
	}
}
