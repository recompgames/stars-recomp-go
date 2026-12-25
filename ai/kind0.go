package ai

import "github.com/recompgames/stars-recomp-go/engine"

// The design slots of kind 0. The original does not build scouts for it.
const (
	mineLayer0      = 0
	colonyShip      = 1 // for all kinds
	warship0        = 2
	warshipLast0    = 5
	battleship0     = 6
	battleshipLast0 = 7
	bomber0         = 9
	bomberLast0     = 10
	freighter0      = 11
	freighterLast0  = 13
	raider0         = 14
	raiderLast0     = 15
)

// The lists of parts for its designs (gamedata), each the first of some.
const (
	morphLists             = 0
	morphFreighters        = 8
	privateers             = 14
	destroyers             = 16
	newDestroyers          = 20
	b52Bombers             = 24
	frigates               = 26
	battleships            = 27
	newBattleships         = 31
	battleshipBombers      = 36
	nubians                = 37
	listsOfAShip           = 4
	listsOfAMorph          = 6
	triesOfADesign         = 5
	kind0Lists             = "kind_0"
	noLevel           int8 = -128
)

// plan0 has the newest design of each group, or noDesign, and what there is of them.
type plan0 struct {
	raider, freighter, bomber, warship, battleship int
	freighters, colonizers                         int
	wantsColonyShip                                bool
	outdated                                       [shipDesigns]bool
}

func strength0(f *engine.Fleet) int16 {
	return strengthOf(f, warship0, warshipLast0, battleship0, battleshipLast0)
}

func bombers0(f *engine.Fleet) int16 { return int16(f.ShipCount[bomber0] + f.ShipCount[bomberLast0]) }

// playKind0 is the turn of kind 0: it settles, raids and sends big fleets with bombers against planets.
func (c *commander) playKind0() {
	const (
		quietTurns, percent  = 10, 15
		mergeFrom, splitFrom = 50, 80
		warshipsAtStart      = 4
		leastColonists       = 200
		mapObjectLimit       = 200 * 200
		freighterPlan        = 4
	)
	stations := c.renewStarbases()
	if c.turn() < quietTurns {
		c.chooseResearch(c.goals(kind0Lists), 0)
	} else {
		c.chooseResearch(c.goals(kind0Lists), percent)
	}
	if c.turn() > mergeFrom {
		c.mergeFleets(slots(warship0, battleshipLast0, bomber0, bomberLast0))
		c.mergeFleets(slots(mineLayer0, mineLayer0))
		c.mergeFleets(slots(raider0, raiderLast0))
	}
	c.limits = c.limitsFrom(warshipsAtStart)
	plan := c.countShips0()
	if c.turn() > splitFrom {
		c.splitFleets(&plan.outdated)
		c.splitFleets(slots(mineLayer0, mineLayer0))
		c.splitFleets(slots(colonyShip, colonyShip))
		c.splitFleets(slots(freighter0, freighterLast0))
	}
	c.createDesigns0()
	raiderFleets := 0
	for _, f := range c.Fleets {
		if f.Owner == c.me && plan.raider != noDesign && f.ShipCount[raider0]|f.ShipCount[raiderLast0] != 0 {
			raiderFleets++
		}
	}
	plan.wantsColonyShip, plan.colonizers = c.wantsColonyShip()
	c.ratePlanets0()
	for _, p := range c.own {
		if p.HasStarbase() && colonists(p) >= leastColonists {
			c.buildShips0(p, plan)
		}
	}

	var lists fleetLists
	for _, f := range c.Fleets {
		// QUIRK: a fleet of any player that goes to a map object far away is stopped.
		if headsFor(f, engine.WaypointMapObject) && squareBetween(fleetPlace(f), waypointPlace(&f.Waypoints[1])) > mapObjectLimit {
			c.dropWaypoints(f)
		}
		if f.Owner == c.me {
			c.lookAtFleet0(f, &lists)
		} else {
			lists.enemies = prepend(lists.enemies, f)
		}
	}
	for _, home := range c.own {
		if !home.HasStarbase() {
			continue
		}
		for _, f := range c.Fleets {
			if f.Owner != c.me || isUnderWay(f) || !c.hasFreighter(f) {
				continue
			}
			if f.BattlePlan != freighterPlan {
				c.selectFleet(f.ID)
				c.fleet.BattlePlan = freighterPlan
				c.storeSelected()
			}
			c.orderFreighter(f, c.hubOf(f, home))
		}
		break
	}
	for _, f := range c.Fleets {
		switch {
		case f.Owner != c.me || onlyOutdated(f, &plan.outdated) && c.retireFleet(f):
		case hasOneOf(f, slots(warship0, bomberLast0)):
			c.orderWarfleet0(f)
		case c.hasWarship(f) && !headsFor(f, engine.WaypointFleet):
			c.orderRaiders0(f, plan, raiderFleets, &lists)
		}
	}
	c.finishTurn(stations)
}

func (c *commander) countShips0() *plan0 {
	p, life := new(plan0), c.designLife()
	_, p.raider = c.retireDesigns(raider0, raiderLast0, life, &p.outdated)
	for slot := raider0; slot <= raiderLast0; slot++ {
		if d := c.design(slot); !d.IsFree() && d.Hull == hullNubian {
			p.outdated[slot] = false
		}
	}
	p.freighters, p.freighter = c.retireDesigns(freighter0, freighterLast0, life, &p.outdated)
	_, p.bomber = c.retireDesigns(bomber0, bomberLast0, life, &p.outdated)
	_, p.warship = c.retireDesigns(warship0, warshipLast0, life, &p.outdated)
	_, p.battleship = c.retireDesigns(battleship0, battleshipLast0, life*3/2, &p.outdated)
	return p
}

// isOlder tells whether the design in a slot is more than some turns old.
func (c *commander) isOlder(slot int, turns uint16) bool {
	return c.Header.Turn-c.design(slot).TurnDesigned > turns
}

// slotIsNext: a new design goes into a slot of a group only when the one before it is there for some time.
func (c *commander) slotIsNext(slot, first int, turns uint16) bool {
	return c.isFree(slot) && (slot == first || !c.isFree(slot-1) && c.isOlder(slot-1, turns))
}

func (c *commander) createDesigns0() {
	const any = noLevel
	random := func(slot int, hull uint16, first, count, tries int) bool {
		return c.tryLists(slot, hull, kind0Lists, first, count, tries)
	}
	for slot := freighter0; slot <= freighterLast0; slot++ {
		const wait, morphLevel = 14, 10
		level := int8(4 + 3*(slot-freighter0))
		switch {
		case !c.isFree(slot) || !c.hasTech(any, any, 2, level, any, any) || slot != freighter0 && !c.isOlder(slot-1, wait):
		case c.player().TechLevels[engine.TechConstruction] >= morphLevel:
			random(slot, hullMetaMorph, morphFreighters, listsOfAMorph, triesOfADesign)
		default:
			c.createFromList(slot, hullPrivateer, kind0Lists, privateers+min(slot-freighter0, 1))
		}
	}
	if c.isFree(raider0) && c.hasTech(2, 5, 6, 6, 6, any) {
		for range triesOfADesign { // QUIRK: when the nubian can be made it is made five times over
			if !c.createFromList(raider0, hullNubian, kind0Lists, nubians) && random(raider0, hullDestroyer, destroyers, listsOfAShip, 1) {
				break
			}
		}
	}
	if c.isFree(raiderLast0) && c.hasTech(any, 14, 9, 8, 10, any) && !c.createFromList(raiderLast0, hullNubian, kind0Lists, nubians) {
		random(raiderLast0, hullDestroyer, newDestroyers, listsOfAShip, triesOfADesign)
	}
	for slot := warship0; slot <= warshipLast0; slot++ {
		if c.hasTech(6, 10, 9, 10, any, any) && c.slotIsNext(slot, warship0, 12) {
			random(slot, hullMetaMorph, morphLists+slot%2*listsOfAShip, listsOfAShip, triesOfADesign)
		}
	}
	for n, first := range [...]int{battleships, newBattleships} {
		if slot := battleship0 + n; c.hasTech(6, 15, 12, 12, 10, 4) && c.slotIsNext(slot, battleship0, 20) {
			random(slot, hullBattleship, first, listsOfAShip, triesOfADesign)
		}
	}
	for slot := bomber0; slot <= bomberLast0; slot++ {
		if c.hasTech(any, 14, any, any, any, any) && c.slotIsNext(slot, bomber0, 15) && !c.createFromList(slot, hullBattleship, kind0Lists, battleshipBombers) {
			c.createFromList(slot, hullB52, kind0Lists, b52Bombers+slot-bomber0)
		}
	}
	if d := c.design(mineLayer0); d.Hull != hullFrigate && c.level() > 1 && d.TotalRemaining == 0 && c.hasTech(6, any, 6, 6, 5, 4) {
		c.dropDesign(mineLayer0)
		c.createFromList(mineLayer0, hullFrigate, kind0Lists, frigates)
	}
}

// ratePlanets0 notes what the planets of others are worth: more people and a starbase make a better target.
func (c *commander) ratePlanets0() {
	const peoplePerPoint, mostPoints = 250, 6
	for n := range c.Planets {
		p := &c.Planets[n]
		if !c.isForeign(nil, p) {
			continue
		}
		worth := min(p.PopulationEstimate&engine.PopulationEstimateMask/peoplePerPoint+1, mostPoints)
		if p.HasStarbase() {
			worth++
		}
		c.info[p.ID].attackWorth, c.info[p.ID].fleetBound = uint8(worth), true
	}
}

// queueColonyShips0: a big planet builds more at a time when the level is higher.
func (c *commander) queueColonyShips0(p *engine.Planet, plan *plan0) bool {
	const mostColonizers, firstTurn, busyTurns = 25, 5, 20
	if !plan.wantsColonyShip && (plan.colonizers > mostColonizers || c.below(len(c.hubs.list)*8) != 0) || c.turn() < firstTurn {
		return false
	}
	if c.turn() <= busyTurns {
		c.queueShips(colonyShip, 1)
	}
	c.queueShips(colonyShip, 1)
	growth, have := int32(c.player().GrowthPercent())*colonists(p), c.PlanetResources(p, c.me)
	if growth > 2300 && have > 35 && c.level() > 0 {
		c.queueShips(colonyShip, 1)
		if growth > 3600 && have > 50 && c.level() > 1 {
			c.queueShips(colonyShip, 1)
		}
	}
	return true
}

// buildShips0 is what a planet with a starbase builds. Bombers for a fleet that waits for them, or a warship that
// it cannot pay, end the list.
func (c *commander) buildShips0(p *engine.Planet, plan *plan0) {
	const much = 5000
	if !c.openShipQueue(p) {
		return
	}
	queued := false
	defer func() { c.closeQueue(queued) }()
	wanted := max(int(c.player().PlanetCount)/8, len(c.hubs.list)*4)
	if plan.freighter != noDesign && (wanted*8/10 > plan.freighters || plan.freighters < wanted && c.below(3) == 0) {
		c.queueShips(plan.freighter, 1)
		queued = true
	}
	if c.queueColonyShips0(p, plan) {
		queued = true
	}
	if c.design(mineLayer0).Hull == hullFrigate && c.below(4) == 0 && c.queueMineLayers(p.ID, mineLayer0, 4, 10) {
		queued = true
	}
	// QUIRK: a planet is rich when it has much of the first two minerals but not of the third.
	minerals := &p.SurfaceCargo
	rich := int32(minerals[0]) >= much && int32(minerals[1]) >= much && int32(minerals[2]) < much
	if plan.bomber != noDesign {
		if f := c.attackFleetAt(p.ID, strength0); f != nil && bombers0(f) < int16(c.limits.attackBombers) {
			count := uint16(4)
			if rich {
				count = 6
			}
			c.queueShips(plan.bomber, count)
			queued = true
			return
		}
	}
	planets := c.Header.PlanetCount
	if plan.warship != noDesign && (c.design(plan.warship).TotalRemaining < uint32(planets/7+6) || c.below(2) != 0) {
		design := plan.warship
		if plan.battleship != noDesign && c.below(2) == 0 {
			design = plan.battleship
		}
		left := c.budgetLeft(p)
		if !left.isEnough() {
			return
		}
		if left.pay(c.design(design), 3, 5) {
			count := uint16(1)
			if rich {
				count = 5
			}
			c.queueShips(design, count)
			queued = true
		}
	}
	if more, _ := c.keepInStock(p, plan.raider, planets/12+8); more {
		queued = true
	}
}

// lookAtFleet0 is the first look at an own fleet.
func (c *commander) lookAtFleet0(f *engine.Fleet, lists *fleetLists) {
	const minesFrom, scrapUntil, settleFrom = 40, 20, 5
	switch {
	case f.Ships(mineLayer0) > 0 && c.turn() > minesFrom && len(f.Waypoints) == 1:
		if c.orderMineLayer0(f) {
			return
		}
	case c.hasWarship(f):
		lists.own = prepend(lists.own, f)
		c.lookAtWarfleet0(f)
	case c.hasFreighter(f):
		c.lookAtFreighter0(f)
	}
	if c.turn() <= scrapUntil && f.Ships(mineLayer0) > 0 {
		c.scrap(f)
	} else if !isUnderWay(f) && f.ShipCount[colonyShip] != 0 && (c.turn() >= settleFrom || c.Header.StartingDistance == 0) {
		c.orderColonizer0(f)
	}
}

// orderMineLayer0 lets mine layers lay mines or, when there are many, now and then go to another planet first. It
// tells whether they lay mines.
func (c *commander) orderMineLayer0(f *engine.Fleet) bool {
	const many, reach = 7, 105
	if f.Ships(mineLayer0) >= many && c.below(5) == 0 {
		if planet := c.randomPlanetWithin(fleetPlace(f), reach, true); planet != none && planet != f.PlanetID {
			c.clearTask(f)
			c.setDestination(f, c.waypointAtPlanet(planet), false)
			return false
		}
	}
	if f.Waypoints[0].Task() != engine.TaskNone {
		return false
	}
	c.layMinesHere(f, mineYears)
	return true
}

// lookAtWarfleet0 stops a warfleet laying mines and notes its planet as taken.
func (c *commander) lookAtWarfleet0(f *engine.Fleet) {
	if f.Waypoints[0].Task() == engine.TaskLayMines {
		c.clearTask(f)
	}
	if !hasOneOf(f, slots(warship0, battleshipLast0)) {
		return
	}
	planet := f.PlanetID
	if headsFor(f, engine.WaypointPlanet) {
		planet = f.Waypoints[1].TargetID
	}
	if planet != none && c.info[planet].attackWorth != 0 {
		c.info[planet].attackWorth |= worthTaken
	}
}

// lookAtFreighter0 stops a freighter without colonists at or bound for a planet that is not the player's.
func (c *commander) lookAtFreighter0(f *engine.Fleet) {
	planet := planetAhead(f)
	if isUnderWay(f) && f.Waypoints[0].Task() != engine.TaskNone {
		planet = f.PlanetID
	}
	if planet == none {
		return
	}
	if p := c.PlanetByID(planet); p != nil && p.Owner == c.me || f.Cargo[engine.CargoColonists] != 0 {
		return
	}
	c.stopFleet(f)
}

// dropColonists0 drops the colonists of a fleet on the planet of somebody else where it is and sends it home.
func (c *commander) dropColonists0(f *engine.Fleet) bool {
	if c.level() <= 1 || f.PlanetID == none {
		return false
	}
	p := c.PlanetByID(f.PlanetID)
	if p == nil || !c.isForeign(nil, p) || int32(f.Cargo[engine.CargoColonists]) <= 0 || c.Players[p.Owner].LivesInStarbases() {
		return false
	}
	c.selectFleet(f.ID)
	*c.waypoint(0) = c.invasionWaypoint(p.ID, 0)
	c.storeSelected()
	if base := c.nearestPlanetThat(p, c.isOwnBase); base != nil {
		c.setDestination(f, c.waypointAtPlanet(base.ID), false)
	}
	return true
}

// orderColonizer0 gives a fleet with colony ships a planet, or a wormhole to look behind; else it is scrapped.
func (c *commander) orderColonizer0(f *engine.Fleet) {
	const aboard = 10
	if c.dropColonists0(f) {
		return
	}
	planet, hole := c.nearestToColonize(f, true)
	if planet == none && hole == nil {
		if f.PlanetID != none {
			c.scrap(f)
		}
		return
	}
	c.selectFleet(f.ID)
	if f.PlanetID != none {
		c.moveColonists(f, aboard)
	}
	if planet != none {
		c.sendColonizer(f, planet)
	} else {
		c.sendToMapObject(f, hole)
	}
}

func onlyOutdated(f *engine.Fleet, outdated *[shipDesigns]bool) bool {
	for slot := range outdated {
		if f.Ships(slot) > 0 && !outdated[slot] {
			return false
		}
	}
	return true
}

// retireFleet scraps an outdated fleet at an own planet, best at a starbase, or brings it there. It tells whether the
// fleet has its order.
func (c *commander) retireFleet(f *engine.Fleet) bool {
	if f.PlanetID != none {
		if p := c.PlanetByID(f.PlanetID); p != nil && p.Owner == c.me && (p.HasStarbase() || c.below(5) == 0) {
			c.scrap(f)
			return true
		}
	} else if headsFor(f, engine.WaypointPlanet) {
		return true
	}
	return c.sendToRefuel(f, false)
}

// orderRaiders0 lets raiders gather while there are many fleets of them; else they attack.
func (c *commander) orderRaiders0(f *engine.Fleet, plan *plan0, fleets int, lists *fleetLists) {
	const near, far, bigFleet, lateTurns = 36, 72, 20, 120
	many, tooMany := 60, 70
	if c.turn() > lateTurns {
		many, tooMany = 40, 50
	}
	if (fleets > tooMany || fleets > many && c.below(3) == 0) && (f.Ships(plan.raider) < bigFleet || c.below(20) == 0) &&
		c.followNearest(f, raider0, raiderLast0, near, far) {
		return
	}
	c.orderAttack(f, lists.own, lists.enemies, c.sparesComputers())
}

// orderWarfleet0 is for a fleet with warships or bombers. On its way to a planet it goes on, unless that is its own by
// now. At an own starbase it waits until it is strong enough, then it loads colonists and attacks. At a foreign planet
// a strong fleet lands them; a weak one goes home.
func (c *commander) orderWarfleet0(f *engine.Fleet) {
	const chaseLimit, reach, strong, fair = 250 * 250, 150, 120, 60
	next := waypointAt(engine.WaypointPlanet, 0, engine.Point{})
	if isUnderWay(f) {
		next = f.Waypoints[1]
		if next.TargetKind() == engine.WaypointFleet && squareBetween(fleetPlace(f), waypointPlace(&next)) <= chaseLimit {
			return
		}
		if next.TargetKind() == engine.WaypointPlanet {
			p := c.PlanetByID(next.TargetID)
			if p == nil || p.Owner != none && (p.Owner != c.me || p.HasStarbase()) || p.Turn != c.Header.Turn {
				return
			}
		}
	}
	strength, bombers, limits := strength0(f), bombers0(f), &c.limits
	isLucky := func(times, chance int) bool {
		return int(limits.attackWarships)*times < int(strength) && c.below(10) < chance
	}
	f.Flags |= engine.FleetOrdered
	c.selectFleet(f.ID)
	if f.PlanetID == none {
		c.sendToEnemyPlanet(f, reach)
		return
	}
	p, attack := c.PlanetByID(f.PlanetID), true
	switch {
	case p.Owner == c.me && p.HasStarbase():
		if int16(limits.attackWarships) <= strength && int16(limits.attackBombers) <= bombers {
			amount := int32(0)
			switch there := colonists(&c.cursor); {
			case there > 3000:
				amount = there / 10
			case there > 2000:
				amount = there / 15
			case there > 1000:
				amount = there / 20
			}
			if amount > 0 {
				c.moveColonists(f, int16(amount))
			}
		} else if c.level() <= 1 || int16(limits.attackWarships)*2 >= strength && strength < fair ||
			c.below(10) >= 5 && !isLucky(3, 7) && (strength <= strong || c.below(10) >= 7) {
			return
		}
	case int16(limits.pressOnWarships) <= strength && int16(limits.pressOnBombers) <= bombers:
		if p.Owner == c.me {
			if colonists(p) > 1000 {
				c.moveColonists(f, int16(colonists(p))/5)
			}
		} else if p.Owner != none {
			if _, _, land := landing(p.PopulationEstimate, int32(f.Cargo[engine.CargoColonists])); land != 0 {
				c.landColonists(f.ID, p.ID, int16(land))
				c.readFleet(f.ID)
			}
			return
		}
	default:
		c.waypoint(0).SetTask(engine.TaskNone)
		c.storeSelected()
		attack = c.level() > 1 && (isLucky(2, 5) || isLucky(4, 7) || strength > strong && c.below(10) < 7)
	}
	var target *engine.Planet
	if attack {
		target = c.planetToAttack(p)
	} else {
		target = c.nearestPlanetThat(p, c.isOwnBase)
	}
	// QUIRK: orders of the waypoint that is replaced stay in the new one.
	aim := func(w engine.Waypoint) engine.Waypoint {
		w.Orders, w.Flags = next.Orders, w.Flags|next.Flags&(engine.WaypointKeepsPlace|0xc000)
		return w
	}
	if target != nil {
		c.info[target.ID].attackWorth |= worthTaken
		c.setDestination(f, aim(c.waypointAtPlanet(target.ID)), false)
	} else if enemy := c.nearestFleet(f, func(f *engine.Fleet) bool { return f.Owner != c.me }); enemy != nil {
		c.setDestination(f, aim(waypointAt(engine.WaypointFleet, enemy.ID, fleetPlace(enemy))), false)
	}
}
