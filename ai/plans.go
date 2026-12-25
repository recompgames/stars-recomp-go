package ai

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// What the turns of several kinds do in the same way.

const (
	attackWarp = fleetWarp
	minerWarp  = 6
	mineYears  = 5
	knownWell  = 3 // engine.Planet.InfoLevel
)

// slots makes a set of design slots from pairs of a first and a last one.
func slots(pairs ...int) *[shipDesigns]bool {
	var set [shipDesigns]bool
	for n := 0; n < len(pairs); n += 2 {
		for slot := pairs[n]; slot <= pairs[n+1]; slot++ {
			set[slot] = true
		}
	}
	return &set
}

// designLife is after how many turns a design is out of date.
func (c *commander) designLife() uint16 {
	switch {
	case c.turn() < 120:
		return 50
	case c.turn() < 200:
		return 70
	}
	return 100
}

// tryLists makes a design with one of count lists of parts picked at random; the player may not have the parts of
// all of them, so it tries again.
func (c *commander) tryLists(slot int, hull uint16, kind string, first, count, tries int) bool {
	for range tries {
		if c.createFromList(slot, hull, kind, first+c.below(count)) {
			return true
		}
	}
	return false
}

func isUnderWay(f *engine.Fleet) bool { return len(f.Waypoints) > 1 }

// planetAhead is the planet to which a fleet goes, or where it is when it does not go; none on the way elsewhere.
func planetAhead(f *engine.Fleet) uint16 {
	switch {
	case !isUnderWay(f):
		return f.PlanetID
	case headsFor(f, engine.WaypointPlanet):
		return f.Waypoints[1].TargetID
	}
	return none
}

// stopFleet takes the waypoints and the task of a fleet away.
func (c *commander) stopFleet(f *engine.Fleet) {
	c.dropWaypoints(f)
	c.clearTask(f)
}

func (c *commander) dropWaypoints(f *engine.Fleet) {
	c.selectFleet(f.ID)
	c.fleet.Waypoints = c.fleet.Waypoints[:1]
	c.storeSelected()
}

// invasionWaypoint is a waypoint at a planet where all colonists are dropped.
func (c *commander) invasionWaypoint(planet, warp uint16) engine.Waypoint {
	w := c.waypointAtPlanet(planet)
	w.SetTask(engine.TaskTransport)
	w.SetWarp(warp)
	w.Orders[engine.CargoColonists] = engine.OrderUnloadAll << engine.OrderActionShift
	return w
}

// isForeign can be a question of nearestPlanetThat.
func (c *commander) isForeign(_, p *engine.Planet) bool { return p.Owner != none && p.Owner != c.me }

// atOwnPlanet is for the fleet that is selected.
func (c *commander) atOwnPlanet(f *engine.Fleet) bool {
	return f.PlanetID != none && c.cursor.Owner == c.me
}

// keepInStock queues up to five ships of a design at a planet while there are fewer of them than wanted. It is not
// paid when the planet cannot afford all five.
func (c *commander) keepInStock(p *engine.Planet, design int, wanted uint16) (queued, paid bool) {
	const mostAtOnce = 5
	if design == noDesign || c.design(design).TotalRemaining >= uint32(wanted) {
		return false, true
	}
	left := c.budgetLeft(p)
	if !left.isEnough() {
		return false, false
	}
	for range mostAtOnce {
		if !left.pay(c.design(design), 1, 1) {
			return queued, false
		}
		c.queueShips(design, 1)
		queued = true
	}
	return queued, true
}

func (b *budget) isEnough() bool { return slices.Min(b[:]) >= 0 }

// pay takes a part of the price of a design from the budget and tells whether there was enough.
func (b *budget) pay(d *engine.ShipDesign, part, of uint16) bool {
	for kind, price := range [budgetSize]uint16{d.Minerals[0], d.Minerals[1], d.Minerals[2], d.Resources} {
		if b[kind] -= int32(price * part / of); b[kind] < 0 {
			return false
		}
	}
	return true
}

// queueMineLayers perhaps queues mine layers at a planet: the more the first own fleet with some has there already,
// the less likely.
func (c *commander) queueMineLayers(planet uint16, design int, count uint16, oddsWhenMany int) bool {
	const many, enough = 10, 17
	have := 0
	for _, f := range c.Fleets {
		if f.PlanetID == planet && f.Ships(design) > 0 && f.Owner == c.me {
			have = int(f.Ships(design))
			break
		}
	}
	if have >= many && (have >= enough || c.below(oddsWhenMany) != 0) || c.below(have*2+1) != 0 {
		return false
	}
	c.queueShips(design, count)
	return true
}

// strengthOf is what a fleet can fight with: a cruiser counts one, a battleship two. Both sets are pairs of slots.
func strengthOf(f *engine.Fleet, cruiser, cruiserLast, battleship, battleshipLast int) int16 {
	sum := uint16(0)
	for slot := cruiser; slot <= cruiserLast; slot++ {
		sum += f.ShipCount[slot]
	}
	for slot := battleship; slot <= battleshipLast; slot++ {
		sum += 2 * f.ShipCount[slot]
	}
	return int16(sum)
}

// attackFleetAt is the first own fleet at a planet with enough warships to attack, or nil.
func (c *commander) attackFleetAt(planet uint16, strength func(f *engine.Fleet) int16) *engine.Fleet {
	for _, f := range c.Fleets {
		if f.PlanetID == planet && f.Owner == c.me && int16(c.limits.attackWarships) <= strength(f) {
			return f
		}
	}
	return nil
}

// openShipQueue selects a planet and opens its queue, unless that has a ship already.
func (c *commander) openShipQueue(p *engine.Planet) bool {
	c.selectPlanet(p.ID)
	c.openQueue()
	if queueHas(c.queue, engine.ProdClassShip, 0, engine.StarbaseDesignBase-1) {
		c.closeQueue(false)
		return false
	}
	return true
}

// hubOf is the planet of the hub that a freighter belongs to, or home.
func (c *commander) hubOf(f *engine.Fleet, home *engine.Planet) *engine.Planet {
	for n := range c.hubs.list {
		hub := &c.hubs.list[n]
		if slices.Contains(hub.FleetIDs[:max(hub.FleetCount, 0)], f.ID) {
			if p := c.PlanetByID(hub.PlanetID); p != nil {
				return p
			}
			break
		}
	}
	return home
}

// noteMiningWorth notes how good an unowned planet is for remote miners.
func (c *commander) noteMiningWorth(p *engine.Planet) {
	const rich, richWorth, mostWorth = 66, 75, 127
	if p.Owner != none || p.InfoLevel < knownWell {
		return
	}
	worth := uint8(0)
	for _, concentration := range p.MineralConcentration {
		if concentration > rich {
			worth += richWorth
		} else {
			worth += concentration / 2
		}
	}
	c.info[p.ID].unownedWorth = min(worth, mostWorth)
}

// sendMinerOn sends remote miners to the next planet when little is left at the one where they are.
func (c *commander) sendMinerOn(f *engine.Fleet) {
	const stillWorthIt = 4
	if f.PlanetID == none {
		return
	}
	c.selectFleet(f.ID)
	if c.info[f.PlanetID].unownedWorth >= stillWorthIt {
		return
	}
	target := c.bestPlanet(&c.cursor, c.scoreMining)
	if target == nil {
		return
	}
	w := c.waypointAtPlanet(target.ID)
	w.SetTask(engine.TaskRemoteMining)
	w.SetWarp(minerWarp)
	c.setDestination(f, w, true)
	c.info[target.ID].unownedWorth |= worthTaken
	c.info[f.PlanetID].unownedWorth &= worthTaken
}

// attackFrom sends a warfleet to the best foreign planet, seen from another one.
func (c *commander) attackFrom(from *engine.Planet, f *engine.Fleet) {
	target := c.planetToAttack(from)
	if target == nil {
		return
	}
	c.info[target.ID].attackWorth |= worthTaken
	c.setDestination(f, c.waypointAtPlanet(target.ID), false)
}

// warfleetHere: a warfleet of the list is where a fleet is. QUIRK: what a foreign fleet is made of is looked up in the
// player's own designs.
func (c *commander) warfleetHere(f *engine.Fleet, enemies []*engine.Fleet) bool {
	return slices.ContainsFunc(enemies, func(e *engine.Fleet) bool { return fleetPlace(e) == fleetPlace(f) && c.hasWarship(e) })
}

// goodPlanets counts the unowned planets that the player knows well and could live on, if need be after terraforming.
func (c *commander) goodPlanets() (count uint32) {
	for n := range c.Planets {
		if p := &c.Planets[n]; p.Owner == none && p.InfoLevel >= knownWell && c.PlanetValueFor(p, c.me) > 0 {
			count++
		}
	}
	return count
}

// fleetLists are the fleets that the attacks look at, the last of the table first.
type fleetLists struct{ own, enemies []*engine.Fleet }

func (c *commander) finishTurn(stations int) {
	c.planProduction(stations)
	c.queueMinesAndFactories()
}

func prepend(list []*engine.Fleet, f *engine.Fleet) []*engine.Fleet { return slices.Insert(list, 0, f) }

// queueFreighter queues a freighter when there are too few for the planets and the hubs.
func (c *commander) queueFreighter(design, have int) bool {
	const level = 5
	wanted := max(int(c.player().PlanetCount)/10, len(c.hubs.list)*2)
	if c.player().TechLevels[engine.TechPropulsion] < level || design == noDesign || have >= wanted && (wanted*10/7 <= have || c.below(4) != 0) {
		return false
	}
	c.queueShips(design, 1)
	return true
}

// takeForMiners notes the planet of remote miners as taken; false when it belongs to somebody by now.
func (c *commander) takeForMiners(f *engine.Fleet) bool {
	planet := f.PlanetID
	if planet != none {
		if c.PlanetByID(planet).Owner != none {
			return false
		}
	} else {
		if !isUnderWay(f) {
			return true
		}
		planet = f.Waypoints[1].TargetID
	}
	c.info[planet].unownedWorth |= worthTaken
	return true
}

// attackWhenReady is for a warfleet without orders. At an own starbase it waits until it is enough, and it leaves a
// foreign planet only when a warfleet comes; otherwise it gets the next target, seen from home when it is in
// deep space.
func (c *commander) attackWhenReady(f *engine.Fleet, home *engine.Planet, enough bool, lists *fleetLists) {
	c.selectFleet(f.ID)
	if f.PlanetID != none {
		home = c.PlanetByID(f.PlanetID)
		if home.Owner == c.me {
			if home.HasStarbase() && !enough {
				return
			}
			c.readFleet(f.ID)
		} else if home.Owner != none && !c.warfleetHere(f, lists.enemies) {
			return
		}
	}
	if home != nil {
		c.attackFrom(home, f)
	}
}

// noteWorth notes a foreign planet that the player could live on as a target, and an own one where nobody can live as
// one to supply. True when it is not one of these.
func (c *commander) noteWorth(p *engine.Planet) bool {
	info := &c.info[p.ID]
	switch {
	case c.isForeign(nil, p):
		info.attackWorth = 1
		if p.HasStarbase() {
			info.attackWorth = 2
		}
		if c.PlanetValueFor(p, c.me) > 0 {
			info.foreignWorth = 1
		}
		return false
	case p.Owner == c.me && engine.PlanetValue(p, c.player()) < 0:
		info.ownWorth = 1
		return false
	}
	return true
}

// checkTransport looks at freighters and colony ships bound for a planet that another player has taken: colonists
// aboard invade a planet that is noted as a target, all others stop.
func (c *commander) checkTransport(f *engine.Fleet) {
	freighter := c.hasFreighter(f)
	planet := planetAhead(f)
	if !freighter && f.ShipCount[colonyShip] == 0 || planet == none {
		return
	}
	p, info := c.PlanetByID(planet), &c.info[planet]
	if p == nil && !freighter || p != nil && !c.isForeign(nil, p) {
		return
	}
	if info.foreignWorth == 0 || int32(f.Cargo[engine.CargoColonists]) <= 0 || c.Players[p.Owner].LivesInStarbases() {
		c.stopFleet(f)
		return
	}
	c.selectFleet(f.ID)
	n := 1
	if c.waypoint(0).TargetID == planet {
		n = 0
	}
	*c.waypoint(n) = c.invasionWaypoint(planet, 0)
	c.storeSelected()
	info.foreignWorth |= worthTaken
}

// canColonize tells whether a fleet with colony ships and without orders can go: it has colonists, or is at an own
// planet with enough of them. An empty one waits at a starbase or goes to one, and is scrapped when it cannot.
func (c *commander) canColonize(f *engine.Fleet, leastColonists int32) bool {
	c.selectFleet(f.ID)
	if c.atOwnPlanet(f) && colonists(&c.cursor) >= leastColonists || f.Cargo[engine.CargoColonists] != 0 {
		return true
	}
	if !(c.atOwnPlanet(&c.fleet) && c.cursor.HasStarbase()) && (c.design(colonyShip).Slots[0].Item < goodEngine || !c.sendToRefuel(f, false)) {
		c.scrap(f)
	}
	return false
}

// settle loads colonists and sends the fleet to colonize a planet, or into a wormhole.
func (c *commander) settle(f *engine.Fleet, aboard int16, wormholes bool) {
	planet, hole := c.nearestToColonize(f, wormholes)
	if c.atOwnPlanet(f) {
		c.selectFleet(f.ID)
		c.moveColonists(f, aboard)
	}
	if planet != none {
		c.sendColonizer(f, planet)
		c.info[planet].colonizeState = colonizeBound
	} else if hole != nil {
		c.sendToMapObject(f, hole)
	}
}

// sendFreighter gives a freighter an order from its hub or from home, which becomes the first own starbase; false
// when there is none.
func (c *commander) sendFreighter(f *engine.Fleet, home **engine.Planet) bool {
	*home = nil
	for n := range c.Planets {
		if p := &c.Planets[n]; c.isOwnBase(nil, p) {
			*home = p
			c.orderFreighter(f, c.hubOf(f, p))
			return true
		}
	}
	return false
}

// hasEither: a fleet has so many ships of a design or of the one behind it.
func hasEither(f *engine.Fleet, slot int, count int16) bool {
	return f.Ships(slot) >= count || f.Ships(slot+1) >= count
}
