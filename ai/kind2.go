package ai

import "github.com/recompgames/stars-recomp-go/engine"

// The design slots of kind 2. All but the first two and the defender are pairs, and the newer one is built.
const (
	bomber2     = 2
	freighter2  = 4
	mineLayer2  = 6
	battleship2 = 9
	cruiser2    = 11
	defender2   = 14
)

const (
	kind2Lists  = "kind_2"
	noFuel      = 2 // less than this
	goodEngine  = 2
	colonyList2 = 0
	scoutList2  = 1
)

// plannedDesign is a design of kind 2: how often to try one of its lists of parts, and the levels that it waits for.
type plannedDesign struct {
	slot                int
	hull                uint16
	tries, first, lists int
	levels              [engine.TechFields]int8
}

var (
	firstDesigns2 = []plannedDesign{
		{freighter2, hullMediumFreighter, 1, 12, 0, [engine.TechFields]int8{0, 0, 5, 0, 0, 0}},
		{freighter2 + 1, hullSuperFreighter, 1, 16, 0, [engine.TechFields]int8{0, 0, 7, 0, 0, 0}},
		{defender2, hullDestroyer, 4, 2, 1, [engine.TechFields]int8{0, 5, 5, 4, 6, 0}},
	}
	laterDesigns2 = []plannedDesign{
		{mineLayer2, hullPrivateer, 1, 15, 0, [engine.TechFields]int8{0, 0, 5, 4, 0, 6}},
		{bomber2, hullB17, 1, 13, 0, [engine.TechFields]int8{0, 8, 7, 6, 7, 0}},
		{bomber2 + 1, hullB52, 1, 14, 0, [engine.TechFields]int8{0, 11, 9, 15, 12, 0}},
		{battleship2, hullBattleship, 5, 8, 4, [engine.TechFields]int8{0, 5, 7, 13, 6, 0}},
	}
)

// designs2 are the newest designs of the pairs, or noDesign.
type designs2 struct {
	cruiser, freighter, bomber, battleship int
	freighters                             int // ships
	goodPlanets                            uint32
}

func strength2(f *engine.Fleet) int16 {
	return strengthOf(f, cruiser2, cruiser2+1, battleship2, battleship2+1)
}

// playKind2 is the turn of kind 2: freighters from a few big starbases, and bombers with battleships.
func (c *commander) playKind2() {
	const quietTurns, percent, mergeDefendersFrom, mergeFrom, splitFrom, bigColony = 10, 20, 30, 50, 60, 1500
	stations := c.renewStarbases()
	if c.turn() < quietTurns {
		c.chooseResearch(c.goals(kind2Lists), 0)
	} else {
		c.chooseResearch(c.goals(kind2Lists), percent)
	}
	if c.turn() > mergeFrom {
		c.mergeFleets(slots(bomber2, bomber2+1, battleship2, cruiser2+1))
		c.mergeFleets(slots(mineLayer2, mineLayer2))
	}
	if c.turn() > mergeDefendersFrom {
		c.mergeFleets(slots(defender2, defender2))
	}
	c.limits = c.limitsOfTurn()
	var d designs2
	var outdated [shipDesigns]bool
	life := c.designLife()
	_, d.cruiser = c.retireDesigns(cruiser2, cruiser2+1, life, &outdated)
	d.freighters, d.freighter = c.retireDesigns(freighter2, freighter2+1, life, &outdated)
	_, d.bomber = c.retireDesigns(bomber2, bomber2+1, life, &outdated)
	_, d.battleship = c.retireDesigns(battleship2, battleship2+1, life, &outdated)
	if c.turn() > splitFrom {
		c.splitFleets(&outdated)
	}
	c.createDesigns2()
	d.goodPlanets = c.goodPlanets()
	for n := range c.Planets {
		p := &c.Planets[n]
		c.info[p.ID].fleetBound = true
		if c.noteWorth(p) && p.HasStarbase() && colonists(p) >= bigColony && c.openShipQueue(p) {
			c.closeQueue(c.build2(p, &d))
		}
	}
	var lists fleetLists
	for _, f := range c.Fleets {
		if f.Owner != c.me {
			lists.enemies = prepend(lists.enemies, f)
			continue
		}
		if c.hasWarship(f) {
			lists.own = prepend(lists.own, f)
		}
		f.Flags &^= engine.FleetOrdered
		c.checkTransport(f)
	}
	c.colonizeStatesNote = false
	// QUIRK: until a freighter has set it the original takes the end of its planet table for the planet from which a
	// warfleet in deep space looks for targets. Here that is a planet with number 0.
	home := new(engine.Planet)
	for _, f := range c.Fleets {
		if f.Owner == c.me && !c.orderFleet2(f, &home, &lists) {
			break
		}
	}
	c.finishTurn(stations)
}

func (c *commander) makePlanned(d *plannedDesign) {
	if !c.isFree(d.slot) || !c.hasTech(d.levels[0], d.levels[1], d.levels[2], d.levels[3], d.levels[4], d.levels[5]) {
		return
	}
	if d.lists == 0 {
		c.createFromList(d.slot, d.hull, kind2Lists, d.first)
	} else {
		c.tryLists(d.slot, d.hull, kind2Lists, d.first, d.lists, d.tries)
	}
}

// createDesigns2 also makes the scout and the colony ship anew whenever none is left.
func (c *commander) createDesigns2() {
	for n := range firstDesigns2 {
		c.makePlanned(&firstDesigns2[n])
	}
	for slot := colonyShip; slot >= scout; slot-- {
		if !c.isFree(slot) {
			if c.design(slot).TotalRemaining != 0 {
				continue
			}
			c.dropDesign(slot)
		}
		if slot == colonyShip {
			c.createFromList(colonyShip, hullMediumFreighter, kind2Lists, colonyList2)
		} else {
			c.createFromList(scout, hullScout, kind2Lists, scoutList2)
		}
	}
	for n := range laterDesigns2 {
		c.makePlanned(&laterDesigns2[n])
	}
}

// build2 queues ships at a big starbase and tells whether there are some.
func (c *commander) build2(p *engine.Planet, d *designs2) bool {
	const earlyTurns = 10
	queued := c.queueFreighter(d.freighter, d.freighters)
	if d.goodPlanets != 0 && c.design(colonyShip).TotalRemaining == 0 && c.turn() > earlyTurns {
		c.queueShips(colonyShip, 1)
		queued = true
	}
	if !c.isFree(mineLayer2) && c.below(3) == 0 && c.queueMineLayers(p.ID, mineLayer2, 3, 8) {
		queued = true
	}
	if d.bomber != noDesign {
		if f := c.attackFleetAt(p.ID, strength2); f != nil && int16(f.ShipCount[bomber2]+f.ShipCount[bomber2+1]) >= int16(c.limits.attackBombers) {
			c.queueShips(d.bomber, 4)
			return true
		}
	}
	planets := c.Header.PlanetCount
	some, paid := c.keepInStock(p, d.cruiser, planets/12+8)
	queued = queued || some
	if paid {
		some, _ = c.keepInStock(p, d.battleship, planets/24+4)
		queued = queued || some
	}
	return queued
}

// orderFleet2 gives a fleet its order; false when no other fleet is to get one.
func (c *commander) orderFleet2(f *engine.Fleet, home **engine.Planet, lists *fleetLists) bool {
	const fuelScoop, leastColonists, aboard = 10, 200, 150
	stranded := c.design(scout).Slots[0].Item < fuelScoop && int32(f.Fuel) < noFuel
	ships := &f.ShipCount
	switch {
	case isUnderWay(f):
		if stranded {
			c.scrap(f)
		}
	case ships[mineLayer2] != 0:
		if f.Waypoints[0].Task() == engine.TaskNone {
			c.layMinesHere(f, mineYears)
		}
	case ships[colonyShip] != 0:
		if c.design(colonyShip).Hull != hullMediumFreighter {
			c.scrap(f)
		} else if c.canColonize(f, leastColonists) {
			c.settle(f, aboard, false)
		}
	case c.hasFreighter(f):
		return c.sendFreighter(f, home)
	case ships[bomber2]|ships[bomber2+1] != 0:
		c.attackWhenReady(f, *home, hasEither(f, bomber2, 2) && hasEither(f, battleship2, 3), lists)
	case ships[scout] != 0:
		c.selectFleet(f.ID)
		if stranded {
			c.scrap(f)
		} else {
			c.orderScout(f, lists.own, lists.enemies, c.sparesComputers(), true)
		}
	}
	return true
}
