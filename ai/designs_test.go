package ai

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func TestCreateDesign(t *testing.T) {
	c := rich(t, 0)
	if !c.createFromList(3, hullScout, "kind_0", 0) {
		t.Skip("the first list of kind 0 is not for a scout")
	}
	d := c.design(3)
	if d.IsFree() || d.Hull != hullScout || d.TurnDesigned != 50 || d.Mass == 0 || c.isFree(3) {
		t.Errorf("design %+v", d)
	}
	if got := kinds(c.orders); !slices.Equal(got, []uint8{files.OrderDesign}) {
		t.Errorf("orders %v", got)
	}
	c.dropDesign(3)
	if !c.isFree(3) || len(c.orders) != 2 {
		t.Errorf("the dropped design has flags %#x, %d orders", c.design(3).Flags, len(c.orders))
	}
	c.player().TechLevels = [engine.TechFields]int8{}
	if c.createFromList(4, hullBattleship, "kind_0", 0) {
		t.Error("a battleship without technology")
	}
}

func TestStarbaseFamilies(t *testing.T) {
	c := rich(t, 2)
	for slot, want := range []bool{true, false, false, false, false, true, true, true, true, true} {
		if got := c.starbase(slot).IsFree(); got != want {
			t.Errorf("slot %d is free: %v", slot, got)
		}
	}
	for slot := 1; slot <= 4; slot++ {
		if fort := c.starbase(slot).Hull == engine.FirstStarbaseHull; fort != isFort(slot) {
			t.Errorf("slot %d has hull %d", slot, c.starbase(slot).Hull)
		}
	}
	// 40 turns later the other family is made.
	c.Header.Turn = 89
	if c.updateStarbaseDesigns(); !c.starbase(5).IsFree() {
		t.Error("made anew after 39 turns")
	}
	c.Header.Turn = 90
	c.updateStarbaseDesigns()
	for slot := 5; slot < 10; slot++ {
		if c.starbase(slot).IsFree() || c.starbase(slot).TurnDesigned != 90 {
			t.Errorf("slot %d is not made anew", slot)
		}
	}
	if c.newestStation() != 5 || c.newestFort() != 6 {
		t.Errorf("newest station %d, newest fort %d", c.newestStation(), c.newestFort())
	}
	// While one of the old family is in use that stays.
	c.Header.Turn = 130
	c.starbase(2).TotalRemaining = 1
	c.starbase(3).TotalRemaining = 1
	c.updateStarbaseDesigns()
	if c.starbase(4).TurnDesigned != 50 || c.starbase(1).TurnDesigned != 50 {
		t.Error("a family in use was made anew")
	}
}

func TestStarbaseStates(t *testing.T) {
	c := rich(t, 5)
	c.player().TraitBits = 1 << engine.LesserImprovedStarbases // without it some hulls are missing
	for slot := range c.StarbaseDesigns[0] {
		c.starbase(slot).Flags = engine.DesignFree
	}
	c.noteStarbaseStates()
	for slot := 1; slot < 10; slot++ {
		if c.starbase(slot).IsFree() {
			t.Errorf("slot %d is empty", slot)
		}
	}
	// Both groups are of the same turn: the second one counts as the older.
	if got := c.starbaseStates; got[1] != designReady || got[4] != designReady || got[7] != designOld || got[9] != designOld {
		t.Errorf("states %v", got)
	}
	for slot := range c.StarbaseDesigns[0] {
		c.starbase(slot).TotalRemaining = 1
	}
	c.Header.Turn = 85
	c.starbase(2).TurnDesigned = 40
	c.starbase(4).TurnDesigned = 80
	c.noteStarbaseStates()
	// Of 1 (35 turns), 2 (45 turns) and 3 only the oldest is old; the second group is outdated.
	if got := c.starbaseStates; got[2] != designOld || got[1] != designReady || got[7] != designOutdated {
		t.Errorf("states %v", got)
	}
	c.starbase(3).TurnDesigned = 35
	c.starbase(4).Hull = engine.FirstStarbaseHull + 2
	c.noteStarbaseStates()
	if got := c.starbaseStates; got[2] != designOld || got[3] != designOld {
		t.Errorf("with small hulls: states %v", got)
	}
}

func TestRetireDesigns(t *testing.T) {
	c := world(0)
	for slot, turn := range []uint16{30, 45, 10} {
		c.addDesign(0, slot, hullDestroyer, engine.PartsBeams, 1).TurnDesigned = turn
		c.design(slot).TotalRemaining = uint32(2 - slot)
	}
	var outdated [shipDesigns]bool
	if ships, newest := c.retireDesigns(0, 3, 15, &outdated); ships != 3 || newest != 1 {
		t.Errorf("%d ships, newest %d, want 3 and 1", ships, newest)
	}
	if outdated != [shipDesigns]bool{0: true} || !c.isFree(2) || len(c.orders) != 1 {
		t.Errorf("outdated %v, %d orders; the design without ships is free: %v", outdated, len(c.orders), c.isFree(2))
	}
	if ships, newest := c.retireDesigns(4, 5, 15, &outdated); ships != 0 || newest != noDesign {
		t.Errorf("free slots: %d ships, newest %d", ships, newest)
	}
}

func TestWantsColonyShip(t *testing.T) {
	for _, test := range []struct {
		name       string
		change     func(c *commander)
		wanted     bool
		colonizers int
	}{
		{"one of them", func(*commander) {}, true, 1},
		{"early", func(c *commander) { c.Header.Turn = 29 }, true, 0},
		{"easy, odd turn", func(c *commander) { c.Header.Turn, c.player().StatusFlags = 29, 2 }, false, 0},
		{"no design", func(c *commander) { c.design(0).Hull = hullScout }, false, 0},
		{"many", func(c *commander) {
			for n := range uint16(10) {
				c.addFleet(0, n+1, 0, 1)
			}
		}, false, 11},
		{"few planets left", func(c *commander) {
			c.Players[1].PlanetCount = 4
			c.Players[1].StatusFlags |= engine.PlayerStatusInFile
		}, false, 1},
		{"many lost", func(c *commander) {
			c.design(0).TotalBuilt = 100
			for n := range uint16(4) {
				c.addFleet(0, n+1, 0, 1)
			}
			c.Header.PlanetCount = 100
		}, false, 5},
	} {
		c := world(2)
		c.addDesign(0, 0, hullColony, engine.PartsEngines, 0).TotalBuilt = 1
		c.addFleet(0, 0, 0, 1)
		test.change(c)
		if wanted, colonizers := c.wantsColonyShip(); wanted != test.wanted || colonizers != test.colonizers {
			t.Errorf("%s: %v, %d, want %v, %d", test.name, wanted, colonizers, test.wanted, test.colonizers)
		}
	}
}
