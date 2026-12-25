package ai

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestNearestToColonize(t *testing.T) {
	c := world(2)
	f := c.addFleet(0, 0, 0, 1)
	bound := c.addFleet(0, 1, 0, 1)
	c.setDestination(bound, c.waypointAtPlanet(1), false)
	c.Players[0].EnvCenter = [3]int8{50, 50, 50}
	c.Players[0].EnvLow, c.Players[0].EnvHigh = [3]int8{40, 40, 40}, [3]int8{60, 60, 60}
	for n := range c.Planets {
		c.Planets[n].EnvCurrent = [3]uint8{50, 50, 50}
	}
	c.Planets[2].EnvCurrent = [3]uint8{0, 0, 0}
	if got, _ := c.nearestToColonize(f, false); got != 3 { // 1 has a fleet on its way, on 2 nobody can live
		t.Errorf("planet %d, want 3", got)
	}
	for id, want := range []uint8{colonizeOwn, colonizeBound, colonizeHostile, colonizeFree, colonizeFree, colonizeForeign} {
		if got := c.info[id].colonizeState; got != want {
			t.Errorf("planet %d has state %d, want %d", id, got, want)
		}
	}
	// Kind 0 is not choosy, and only a fleet that colonizes keeps it away.
	c.player().StatusFlags &^= engine.PlayerAIKindMask
	if got, _ := c.nearestToColonize(f, false); got != 1 {
		t.Errorf("kind 0: planet %d, want 1", got)
	}
}

func TestWormholes(t *testing.T) {
	c := world(2)
	hole := &engine.MapObject{IDKind: engine.KindWormhole << 13, X: 1010, Y: 1000}
	c.MapObjects = []*engine.MapObject{hole}
	taken := 0
	for range 1000 {
		if c.wormholeWorthTrying(c.Positions[0], 2500) == hole {
			taken++
		}
	}
	if taken < 860 || taken > 940 {
		t.Errorf("a near one is taken %d times in 1000, want about 900", taken)
	}
	hole.X = 1101 // more than twice as far as the planet
	if c.wormholeWorthTrying(c.Positions[0], 2500) != nil {
		t.Error("took a wormhole too far away")
	}
	hole.X = 1010
	f := c.addFleet(0, 0, 0, 1)
	for range 100 {
		if planet, found := c.nearestToColonize(f, true); (found == nil) == (planet == none) {
			t.Fatalf("planet %d and wormhole %v", planet, found)
		}
	}
}

func TestChooseEnemy(t *testing.T) {
	c := world(2)
	f, other := c.addFleet(0, 0, 0, 1), c.addFleet(0, 1, 0, 30)
	near, far := c.addFleet(1, 0, 2, 1), c.addFleet(1, 1, 3, 1)
	enemies := []*engine.Fleet{far, near}
	if got, distance := c.chooseEnemy(f, nil, enemies, false, 1); got != near || distance != 100*100 {
		t.Errorf("fleet %v at %d", got, distance)
	}
	if got, _ := c.chooseEnemy(f, nil, enemies, true, 1); got != nil {
		t.Error("a computer player is not spared")
	}
	c.setDestination(other, waypointAt(engine.WaypointFleet, near.ID, fleetPlace(near)), false)
	passed := 0
	for range 1000 {
		if got, _ := c.chooseEnemy(f, []*engine.Fleet{f, other}, enemies, false, 1); got == far {
			passed++
		}
	}
	if passed < 320 || passed > 440 { // 1/3 + 2/3 * 1/15 = 38 percent
		t.Errorf("an enemy that others are after is passed over %d times in 1000, want about 378", passed)
	}
}

func TestScores(t *testing.T) {
	c := world(2)
	home, enemy := &c.Planets[0], &c.Planets[5]
	c.info[5].attackWorth = 10
	if got := c.scoreAttack(home, enemy); got != 12 { // 250 light years
		t.Errorf("score %d, want 12", got)
	}
	if c.scoreAttack(enemy, enemy) != 0 || c.scoreAttack(home, &c.Planets[1]) != 0 {
		t.Error("the planet itself or a worthless one scores")
	}
	if c.scoreHuman(home, enemy) != 0 || c.scoreHuman(home, &c.Planets[1]) != 0 {
		t.Error("a planet of a computer player scores as that of a person")
	}
	c.Header.Flags80 = engine.GameComputersAllied
	if c.planetToAttack(home) != enemy {
		t.Error("without a person's planet the best one is not attacked")
	}
	c.Players[1].StatusFlags = 0
	c.info[4].attackWorth, c.Planets[4].Owner = 100, 1
	if c.planetToAttack(home) != &c.Planets[4] || !c.canInvadeForTest(3) {
		t.Error("a person's planet is not attacked")
	}
	c.info[1].unownedWorth, c.info[2].unownedWorth = 5, 5
	if c.bestPlanet(home, c.scoreMining) != &c.Planets[1] {
		t.Error("of equal planets the nearest one is not taken")
	}
	c.info[1].unownedWorth |= worthTaken
	busy := 0
	for range 1000 {
		if c.scoreMining(home, &c.Planets[1]) != 0 {
			busy++
		}
	}
	if busy < 200 || busy > 300 {
		t.Errorf("a planet with miners scores %d times in 1000, want 250", busy)
	}
}

func (c *commander) canInvadeForTest(id int) bool {
	c.info[id].attackWorth, c.info[id].foreignWorth = 1, 1
	return c.canInvade(&c.Planets[0], &c.Planets[id]) && !c.canInvade(&c.Planets[id], &c.Planets[id])
}

func TestLimitsOfTurn(t *testing.T) {
	for turn, want := range map[uint16]fleetLimits{
		50: {3, 1, 6, 2}, 130: {3, 1, 7, 2}, 131: {3, 1, 7, 2}, 200: {7, 3, 10, 3}, 2000: {50, 25, 12, 3},
	} {
		c := world(3)
		c.Header.Turn = turn
		if got := c.limitsOfTurn(); got != want {
			t.Errorf("turn %d: %v, want %v", turn, got, want)
		}
	}
}

func TestNearestThings(t *testing.T) {
	c := world(2)
	base := &c.Planets[4]
	base.Owner = 0
	base.Flags |= engine.PlanetHasStarbase
	f := c.addFleet(0, 0, 0, 1)
	other := c.addFleet(1, 0, 3, 1)
	if c.nearestPlanetThat(&c.Planets[0], c.isOwnBase) != base || c.nearestBase(f, false) != 4 || c.nearestBase(f, true) != none {
		t.Error("the nearest starbase")
	}
	if c.nearestFleet(f, func(f *engine.Fleet) bool { return f.Owner == 1 }) != other {
		t.Error("the nearest fleet of player 1")
	}
	seen := map[uint16]int{}
	for range 300 {
		seen[c.randomPlanetWithin(c.Positions[0], 100, false)]++
	}
	if len(seen) != 3 || seen[0] < 60 || seen[1] < 60 || seen[2] < 60 {
		t.Errorf("random planets %v, want 0, 1 and 2", seen)
	}
	if got := c.randomPlanetWithin(engine.Point{X: 5000, Y: 5000}, 100, true); got != none {
		t.Errorf("far from all planets: %d", got)
	}
	if got := c.randomPlanetWithin(c.Positions[4], 10, true); got != 4 { // the third try stands
		t.Errorf("only a starbase in range: %d", got)
	}
	c.info[0].fleetBound = true
	c.Planets[5].Owner = none
	if got := c.planetToWaitAt(f, nil, nil); got != 1 {
		t.Errorf("wait at %d, want 1", got)
	}
}

func TestFreePlanetInReach(t *testing.T) {
	c := world(2)
	if !c.freePlanetInReach(&c.Planets[0]) {
		t.Error("in turn 50 a colony ship is always worth it")
	}
	c.Header.Turn = 60
	for id := range c.info {
		c.info[id].taken = id != 1
	}
	for distance, want := range map[uint16][2]int{250: {1000, 1000}, 300: {430, 570}, 350: {200, 300}, 351: {0, 0}} {
		c.Positions[1].X = 1000 + distance
		worth := 0
		for range 1000 {
			if c.freePlanetInReach(&c.Planets[0]) {
				worth++
			}
		}
		if worth < want[0] || worth > want[1] {
			t.Errorf("%d light years: %d times in 1000, want %v", distance, worth, want)
		}
	}
}

func TestNoteBombers(t *testing.T) {
	c := world(2)
	c.addDesign(1, 0, hullMiniBomber, engine.PartsBombs, 0)
	c.addDesign(1, 1, hullScout, engine.PartsEngines, 0)
	c.addFleet(1, 0, 0, 0, 1)
	if c.noteBombers(); c.info[0].bombersAbove {
		t.Error("a scout counts as a bomber")
	}
	c.addFleet(1, 1, 0, 1)
	c.addFleet(1, 2, 5, 1)
	if c.noteBombers(); !c.info[0].bombersAbove || c.info[5].bombersAbove {
		t.Error("the bombers over planet 0 are not noted, or those over their own planet")
	}
}
