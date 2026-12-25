package ai

import "github.com/recompgames/stars-recomp-go/engine"

// The design slots of kind 1.
const (
	scout           = 0 // for the kinds 1 to 3
	miner1          = 2
	minerLast1      = 3
	battleship1     = 4
	battleshipLast1 = 5
	oldWarship1     = 6
	oldWarshipLast1 = 7
	freighter1      = 8
	freighterLast1  = 9
	destroyer1      = 10
	destroyerLast1  = 11
	mineLayer1      = 12
	bomber1         = 13
	bomberLast1     = 14
	rogue1          = 15
)

const kind1Lists = "kind_1"

// plan1 has the newest design of each group, or noDesign, and the number of freighters and of planets where the
// race can live.
type plan1 struct {
	oldWarship, freighter, bomber, battleship, rogue, destroyer int
	freighters                                                  int
	goodPlanets, foreignPlanets                                 uint32
	outdated                                                    [shipDesigns]bool
}

// playKind1 is the turn of kind 1: scouts and remote miners, later bombers.
func (c *commander) playKind1() {
	const percent, splitFrom = 15, 60
	stations := c.renewStarbases()
	c.chooseResearch(c.goals(kind1Lists), percent)
	if !c.isFree(bomber1) {
		c.mergeFleets(slots(bomber1, rogue1, battleship1, oldWarshipLast1))
	}
	if !c.isFree(mineLayer1) {
		c.mergeFleets(slots(mineLayer1, mineLayer1))
	}
	if !c.isFree(destroyer1) {
		c.mergeFleets(slots(destroyer1, destroyerLast1))
	}
	if !c.isFree(miner1) {
		c.mergeFleets(slots(miner1, minerLast1))
	}
	c.limits = c.limitsOfTurn()
	plan := c.countShips1()
	if c.turn() > splitFrom {
		c.splitFleets(&plan.outdated)
	}
	c.createDesigns1()
	plan.goodPlanets = c.goodPlanets()
	for n := range c.Planets {
		c.lookAtPlanet1(&c.Planets[n], plan)
	}
	var home *engine.Planet // the first own planet with a starbase, else the last one
	for _, home = range c.own {
		if home.HasStarbase() {
			break
		}
	}
	var lists fleetLists
	for _, f := range c.Fleets {
		if f.Owner == c.me {
			c.lookAtFleet1(f, &lists)
		} else {
			lists.enemies = prepend(lists.enemies, f)
		}
	}
	c.colonizeStatesNote = false
	c.orderFleets1(home, &lists)
	c.finishTurn(stations)
}

func (c *commander) countShips1() *plan1 {
	const minerLevel = 7
	p, life := new(plan1), c.designLife()
	_, p.oldWarship = c.retireDesigns(oldWarship1, oldWarshipLast1, life, &p.outdated)
	p.freighters, p.freighter = c.retireDesigns(freighter1, freighterLast1, life, &p.outdated)
	_, p.bomber = c.retireDesigns(bomber1, bomberLast1, life, &p.outdated)
	_, p.battleship = c.retireDesigns(battleship1, battleshipLast1, life, &p.outdated)
	c.retireDesigns(mineLayer1, mineLayer1, life, &p.outdated)
	_, p.rogue = c.retireDesigns(rogue1, rogue1, life, &p.outdated)
	if c.player().TechLevels[engine.TechConstruction] >= minerLevel {
		c.retireDesigns(miner1, minerLast1, life, &p.outdated)
	}
	_, p.destroyer = c.retireDesigns(destroyer1, destroyerLast1, life, &p.outdated)
	return p
}

func (c *commander) createDesigns1() {
	const (
		any             = noLevel
		colonyList      = 0
		frigateList     = 1
		destroyerList   = 2
		battleshipFirst = 8
		rogueList       = 12
		bomberList      = 13
		mineLayerList   = 14
		galleonList     = 15
		minerList       = 17
	)
	create := func(slot int, hull uint16, list int) bool { return c.createFromList(slot, hull, kind1Lists, list) }
	isUnused := func(slot int) bool { return c.isFree(slot) || c.design(slot).TotalRemaining == 0 }
	if c.isFree(freighter1) && c.hasTech(any, any, 5, 8, any, any) {
		create(freighter1, hullRogue, rogueList)
	}
	if c.isFree(freighterLast1) && c.hasTech(any, any, 7, 11, any, any) {
		create(freighterLast1, hullGalleon, galleonList)
	}
	if c.isFree(destroyer1) && c.hasTech(any, 5, 5, 4, 5, any) {
		c.tryLists(destroyer1, hullDestroyer, kind1Lists, destroyerList, 1, 4)
	}
	if isUnused(colonyShip) {
		if !c.isFree(colonyShip) && c.design(colonyShip).Hull != hullPrivateer {
			c.dropDesign(colonyShip)
		}
		create(colonyShip, hullColony, colonyList)
	}
	if isUnused(scout) {
		if !c.isFree(scout) {
			c.dropDesign(scout)
		}
		create(scout, hullFrigate, frigateList)
	}
	if isUnused(miner1) && c.hasTech(any, any, any, 7, 4, any) {
		if !c.isFree(miner1) {
			c.dropDesign(miner1)
		}
		create(miner1, hullMiner, minerList)
	}
	if isUnused(mineLayer1) && c.hasTech(any, any, any, 4, any, 4) {
		create(mineLayer1, hullPrivateer, mineLayerList)
	}
	if c.isFree(bomber1) && c.hasTech(any, 8, any, 6, 7, any) {
		create(bomber1, hullStealthBomber, bomberList)
	}
	if c.isFree(bomberLast1) && c.hasTech(any, 11, 9, 15, 12, any) {
		create(bomberLast1, hullStealthBomber, bomberList)
	}
	if c.isFree(battleship1) && c.hasTech(any, 5, 7, 13, 6, any) {
		c.tryLists(battleship1, hullBattleship, kind1Lists, battleshipFirst, listsOfAShip, triesOfADesign)
	}
	if c.isFree(rogue1) && c.hasTech(any, 5, 7, 13, 6, any) {
		for made, n := false, 0; n < triesOfADesign && !made; n++ {
			made = create(rogue1, hullRogue, rogueList)
		}
	}
}

// scoutsAtStart is how many scouts a planet builds in the first turn.
func scoutsAtStart(planets int) (scouts int) {
	const big, stepWhenBig, step = 190, 100, 30
	for planets > 0 {
		if planets > big {
			planets -= stepWhenBig
		} else {
			planets -= step
		}
		scouts++
	}
	return scouts
}

// queueScouts1 queues many scouts in the first turn, later a new one unless too many are lost.
func (c *commander) queueScouts1() bool {
	const mostScouts, planetsPerScout, lossFactor = 32, 4, 10
	planets := int(c.Header.PlanetCount)
	if c.turn() == 0 {
		for range scoutsAtStart(planets) {
			c.queueShips(scout, 1)
		}
		return planets > 0
	}
	d := c.design(scout)
	if d.IsFree() || d.Hull != hullFrigate || d.TotalRemaining >= uint32(min(planets/planetsPerScout, mostScouts)) || d.TotalBuilt/lossFactor >= d.TotalRemaining {
		return false
	}
	c.queueShips(scout, 1)
	return true
}

// buildShips1 is what a planet with a starbase builds.
func (c *commander) buildShips1(p *engine.Planet, plan *plan1) {
	const colonyShips = 4
	if !c.openShipQueue(p) {
		return
	}
	queued := c.queueScouts1()
	defer func() { c.closeQueue(queued) }()
	if c.queueFreighter(plan.freighter, plan.freighters) {
		queued = true
	}
	if (plan.goodPlanets != 0 || plan.foreignPlanets != 0) && c.design(colonyShip).TotalRemaining < 2 {
		for range colonyShips {
			c.queueShips(colonyShip, 1)
		}
		queued = true
	}
	if !c.isFree(mineLayer1) && c.below(3) == 0 && c.queueMineLayers(p.ID, mineLayer1, 3, 8) {
		queued = true
	}
	if plan.bomber != noDesign {
		// QUIRK: the strength is counted in the slots that kind 0 has for its warships.
		if f := c.attackFleetAt(p.ID, strength0); f != nil && bombers1(f) >= int16(c.limits.attackBombers) {
			c.queueShips(plan.bomber, 4)
			queued = true
			return
		}
	}
	planets := c.Header.PlanetCount
	rogue := plan.rogue
	if c.isFree(rogue1) {
		rogue = noDesign
	}
	for _, stock := range [...]struct {
		design int
		wanted uint16
	}{{plan.battleship, planets/24 + 4}, {plan.oldWarship, planets/12 + 8}, {plan.destroyer, planets/4 + 12}, {rogue, planets/12 + 8}} {
		some, paid := c.keepInStock(p, stock.design, stock.wanted)
		queued = queued || some
		if !paid {
			return
		}
	}
}

func bombers1(f *engine.Fleet) int16 { return int16(f.ShipCount[bomber1] + f.ShipCount[bomberLast1]) }

// setSmallPlanet1: a small planet gives research only what its queue leaves.
func (c *commander) setSmallPlanet1(p *engine.Planet, colonistsNeeded int32) {
	c.selectPlanet(p.ID)
	c.cursor.Installations2 &^= engine.PlanetLeftoverResearchOnly
	if colonists(p) < colonistsNeeded {
		c.cursor.Installations2 |= engine.PlanetLeftoverResearchOnly
	}
	if (p.Installations2^c.cursor.Installations2)&engine.PlanetLeftoverResearchOnly != 0 {
		c.storePlanet(&c.cursor)
	}
}

// lookAtPlanet1 notes what a planet is worth, and lets an own one build.
func (c *commander) lookAtPlanet1(p *engine.Planet, plan *plan1) {
	const colonistsToBuild = 200
	info := &c.info[p.ID]
	info.fleetBound = true
	switch {
	case p.Owner == c.me:
		switch {
		case engine.PlanetValue(p, c.player()) < 0:
			info.ownWorth = 1
		case p.HasStarbase() && colonists(p) >= colonistsToBuild:
			c.buildShips1(p, plan)
		default:
			c.setSmallPlanet1(p, colonistsToBuild)
		}
	case p.Owner != none:
		info.attackWorth = 1
		if p.HasStarbase() {
			info.attackWorth = 2
		}
		if value := c.PlanetValueFor(p, c.me); value > 0 {
			info.foreignWorth = uint8(value)
			plan.foreignPlanets++
		}
	default:
		c.noteMiningWorth(p)
	}
}

// checkTarget1 looks at a fleet that carries colonists or freight when its target may have changed hands: colonists
// go on to invade, the others stop.
func (c *commander) checkTarget1(f *engine.Fleet) {
	planet := planetAhead(f)
	colonizer := f.ShipCount[freighter1] == 0 && f.ShipCount[freighterLast1] == 0
	if colonizer && f.ShipCount[colonyShip] == 0 {
		return
	}
	if planet == none {
		if !colonizer && headsFor(f, engine.WaypointSpace) {
			c.stopFleet(f)
		}
		return
	}
	p, info := c.PlanetByID(planet), &c.info[planet]
	switch {
	case p != nil && !c.isForeign(nil, p) || p == nil && colonizer:
		return
	case info.foreignWorth == 0 || int32(f.Cargo[engine.CargoColonists]) <= 0 || c.Players[p.Owner].LivesInStarbases() || p.HasStarbase():
		c.stopFleet(f)
		return
	}
	c.selectFleet(f.ID)
	n := 1
	if here := c.waypoint(0); here.TargetID == planet && here.TargetKind() == engine.WaypointPlanet {
		n = 0
	}
	*c.waypoint(n) = c.invasionWaypoint(planet, 0)
	c.storeSelected()
	info.foreignWorth |= worthTaken
	c.sendToRefuel(f, false)
}

func hasMiners1(f *engine.Fleet) bool { return f.ShipCount[miner1]|f.ShipCount[minerLast1] != 0 }

// lookAtFleet1 is the first look at an own fleet.
func (c *commander) lookAtFleet1(f *engine.Fleet, lists *fleetLists) {
	if c.hasScoutOrWarship(f) {
		lists.own = prepend(lists.own, f)
	}
	f.Flags &^= engine.FleetOrdered
	if !hasMiners1(f) || f.Waypoints[len(f.Waypoints)-1].Task() == engine.TaskNone {
		c.checkTarget1(f)
		return
	}
	if f.PlanetID == none && isUnderWay(f) {
		f.Waypoints[1].SetTask(engine.TaskRemoteMining) // without an order
	}
	if !c.takeForMiners(f) {
		c.stopFleet(f)
	}
}

// orderFleets1 gives the fleets their orders. QUIRK: a freighter without a home planet ends the orders for all
// fleets behind it.
func (c *commander) orderFleets1(home *engine.Planet, lists *fleetLists) {
	for _, f := range c.Fleets {
		ships := &f.ShipCount
		switch {
		case f.Owner != c.me:
		case hasMiners1(f) && c.turn() == 0:
			c.scrap(f)
		case hasMiners1(f):
			c.sendMinerOn(f)
		case isUnderWay(f):
		case ships[colonyShip] != 0:
			c.orderColonizer1(f, home)
		case ships[freighter1]|ships[freighterLast1] != 0:
			if c.turn() == 0 {
				c.scrap(f)
			} else if home == nil {
				return
			} else {
				c.orderFreighter(f, c.hubOf(f, home))
			}
		case ships[bomber1]|ships[bomberLast1] != 0:
			c.orderBomber1(f, home, lists)
		case ships[scout]|ships[destroyer1]|ships[destroyerLast1] != 0:
			c.orderScout1(f, lists)
		case ships[mineLayer1] != 0 && f.Waypoints[0].Task() == engine.TaskNone:
			c.layMinesHere(f, mineYears)
		}
	}
}

// orderColonizer1 sends colony ships to a planet that can be colonized, else to a weak planet of somebody else.
func (c *commander) orderColonizer1(f *engine.Fleet, home *engine.Planet) {
	const enough, aboard, slowEngine = 50, 25, 2
	c.selectFleet(f.ID)
	if !(c.atOwnPlanet(f) && colonists(&c.cursor) >= enough) && f.Cargo[engine.CargoColonists] == 0 {
		if c.atOwnPlanet(&c.fleet) && c.cursor.HasStarbase() {
			return
		}
		if c.design(colonyShip).Slots[0].Item <= slowEngine || !c.sendToRefuel(f, false) {
			c.scrap(f)
		}
		return
	}
	planet, _ := c.nearestToColonize(f, false)
	if c.atOwnPlanet(f) {
		c.selectFleet(f.ID)
		c.moveColonists(f, aboard)
		home = c.PlanetByID(f.PlanetID)
	}
	if planet != none {
		c.sendColonizer(f, planet)
		c.info[planet].colonizeState = colonizeBound
		return
	}
	if home == nil {
		return
	}
	if target := c.nearestPlanetThat(home, c.canInvade); target != nil {
		c.info[target.ID].attackWorth |= worthTaken
		c.setDestination(f, c.invasionWaypoint(target.ID, minerWarp), false)
	}
}

// orderBomber1: bombers wait at an own starbase until they are enough, and go on from a foreign planet only when a
// warfleet comes; otherwise they get the next target.
func (c *commander) orderBomber1(f *engine.Fleet, home *engine.Planet, lists *fleetLists) {
	battleships := int16(f.ShipCount[battleship1] + f.ShipCount[battleshipLast1])
	enough := bombers1(f) >= int16(c.limits.attackBombers) && battleships >= int16(c.limits.pressOnWarships)
	c.attackWhenReady(f, home, enough, lists)
}

// orderScout1: the scouts of the start are scrapped when there are better ones to build.
func (c *commander) orderScout1(f *engine.Fleet, lists *fleetLists) {
	const betterLevel = 6
	if f.ShipCount[scout] != 0 && c.player().TechLevels[engine.TechConstruction] >= betterLevel && c.design(scout).Hull == hullScout {
		c.scrap(f)
		return
	}
	c.selectFleet(f.ID)
	c.orderScout(f, lists.own, lists.enemies, c.sparesComputers(), true)
}
