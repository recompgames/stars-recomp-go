package ai

import "github.com/recompgames/stars-recomp-go/engine"

// The design slots of kind 3, pairs again. It makes no designs of its own.
const (
	miner3    = 7
	warfleet3 = 13
)

// playKind3 is the turn of kind 3: a small version of kind 2 with remote miners.
func (c *commander) playKind3() {
	const quietTurns, percent, bigColony = 20, 15, 1000
	stations := c.renewStarbases()
	if c.turn() < quietTurns {
		c.chooseResearch(nil, 0)
	} else {
		c.chooseResearch(nil, percent)
	}
	colonizerQueued := false // one a turn
	goodPlanets := c.goodPlanets()
	for n := range c.Planets {
		p := &c.Planets[n]
		c.info[p.ID].fleetBound = true
		c.noteMiningWorth(p)
		if !c.noteWorth(p) || !p.HasStarbase() || colonists(p) < bigColony {
			continue
		}
		c.selectPlanet(p.ID)
		c.openQueue()
		queued := false
		// QUIRK: the starbase of design 0 is not noticed. In the first turn the original queues two scouts and throws
		// the queue away again.
		if have := c.design(colonyShip).TotalRemaining; !queueHas(c.queue, engine.ProdClassShip, engine.StarbaseDesignBase+1, 127) &&
			c.turn() != 0 && !colonizerQueued && (have == 0 || have+1 < goodPlanets) {
			colonizerQueued, queued = true, true
			c.queueShips(colonyShip, 1)
		}
		c.closeQueue(queued)
	}
	var lists fleetLists
	for _, f := range c.Fleets {
		if f.Owner != c.me {
			lists.enemies = prepend(lists.enemies, f)
			continue
		}
		if c.hasScoutOrWarship(f) {
			lists.own = prepend(lists.own, f)
		}
		f.Flags &^= engine.FleetOrdered
		if !hasMiners3(f) {
			c.checkTransport(f)
		} else if !c.takeForMiners(f) {
			c.stopFleet(f)
		}
	}
	c.colonizeStatesNote = false
	// QUIRK: until a freighter has set it the original has a pointer to no planet at all here; then a warfleet in deep
	// space gets no target.
	var home *engine.Planet
	for _, f := range c.Fleets {
		if f.Owner == c.me && !c.orderFleet3(f, &home, &lists) {
			break
		}
	}
	c.finishTurn(stations)
}

func hasMiners3(f *engine.Fleet) bool { return f.ShipCount[miner3]|f.ShipCount[miner3+1] != 0 }

// orderFleet3 gives a fleet its order; false when no other fleet is to get one.
func (c *commander) orderFleet3(f *engine.Fleet, home **engine.Planet, lists *fleetLists) bool {
	const secondEngine, leastColonists, aboard = 1, 50, 25
	ships := &f.ShipCount
	switch {
	case hasMiners3(f):
		c.sendMinerOn(f)
	case isUnderWay(f):
	case ships[colonyShip] != 0:
		if c.canColonize(f, leastColonists) {
			c.settle(f, aboard, c.design(colonyShip).Slots[0].Item >= goodEngine)
		}
	case c.hasFreighter(f):
		return c.sendFreighter(f, home)
	case ships[warfleet3]|ships[warfleet3+1] != 0:
		c.attackWhenReady(f, *home, hasEither(f, warfleet3, 2), lists)
	case ships[scout] != 0:
		c.selectFleet(f.ID)
		if c.design(scout).Slots[0].Item == secondEngine && int32(f.Fuel) < noFuel {
			c.scrap(f)
		} else {
			c.orderScout(f, lists.own, lists.enemies, c.sparesComputers(), true)
		}
	}
	return true
}
