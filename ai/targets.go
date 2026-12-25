package ai

import (
	"github.com/recompgames/stars-recomp-go/engine"
)

// colonizesAnything: two kinds do not look at how good a planet is, and count unknown planets as free.
func (c *commander) colonizesAnything() bool { return c.kind() == 0 || c.kind() == 5 }

// noteColonizeStates notes what a colonizer has to know about each planet.
func (c *commander) noteColonizeStates(f *engine.Fleet) {
	unknown := uint8(colonizeUnknown)
	if c.colonizesAnything() {
		unknown = colonizeFree
	}
	for n := range c.info {
		c.info[n].colonizeState = unknown
	}
	for n := range c.Planets {
		p := &c.Planets[n]
		state := uint8(colonizeFree)
		switch {
		case p.Owner == c.me:
			state = colonizeOwn
		case p.Owner != none:
			state = colonizeForeign
		case !c.colonizesAnything() && c.PlanetValueFor(p, c.me) < 0:
			state = colonizeHostile
		}
		c.info[p.ID].colonizeState = state
	}
	for _, other := range c.Fleets {
		if other.Owner == c.me && other != f && headsFor(other, engine.WaypointPlanet) &&
			(!c.colonizesAnything() || other.Waypoints[1].Task() == engine.TaskColonize) {
			c.info[other.Waypoints[1].TargetID].colonizeState = colonizeBound
		}
	}
}

// nearestInState is the nearest planet with a colonizeState, or none, and the square of its distance.
func (c *commander) nearestInState(from engine.Point, state uint8) (nearest uint16, distance int32) {
	nearest, distance = none, 99999999
	for id := range c.info {
		if c.info[id].colonizeState != state {
			continue
		}
		if squared := squareBetween(from, c.Positions[id]); squared < distance {
			nearest, distance = uint16(id), squared
		}
	}
	return nearest, distance
}

// nearestToColonize is the nearest planet that a colonizer can take, or none. The states of the planets are
// noted once a turn, for the kinds that are not choosy each time. With wormholes a fleet that is still at an own
// planet may get a wormhole instead in the first 120 turns.
func (c *commander) nearestToColonize(f *engine.Fleet, wormholes bool) (planet uint16, hole *engine.MapObject) {
	const wormholeTurns = 120
	if c.colonizesAnything() || !c.colonizeStatesNote {
		c.noteColonizeStates(f)
	}
	c.colonizeStatesNote = true
	planet, distance := c.nearestInState(fleetPlace(f), colonizeFree)
	if wormholes && f.PlanetID != none && c.turn() < wormholeTurns {
		if p := c.PlanetByID(f.PlanetID); p != nil && p.Owner == c.me {
			hole = c.wormholeWorthTrying(fleetPlace(f), distance)
		}
	}
	if hole != nil {
		planet = none
	}
	return planet, hole
}

// nearestUnexplored is the nearest planet that the player knows nothing about, or now and then a wormhole.
func (c *commander) nearestUnexplored(f *engine.Fleet, wormholes bool) (planet uint16, hole *engine.MapObject) {
	const wormholePercent = 5
	if !c.colonizeStatesNote {
		c.nearestToColonize(f, false)
	}
	planet, distance := c.nearestInState(fleetPlace(f), colonizeUnknown)
	if wormholes && f.PlanetID != none && c.below(100) < wormholePercent {
		hole = c.wormholeWorthTrying(fleetPlace(f), distance)
	}
	if hole != nil {
		planet = none
	}
	return planet, hole
}

// wormholeWorthTrying picks a wormhole near a place, or nil. Those farther than twice the distance to the best
// planet do not count. One that the player went through is worth 10 to 70 percent by its stability, another one
// 90 when it is nearer than the planet, else 50; the best one is then taken with that probability.
// QUIRK: the square of the distance is cut to 16 bits, so some far wormholes look near.
func (c *commander) wormholeWorthTrying(place engine.Point, planetDistance int32) (best *engine.MapObject) {
	const reachSquared = 216 * 216
	bestChance, bestDistance := int16(0), int32(tooFar)
	for _, m := range c.MapObjects {
		distance := int32(int16(squareBetween(place, objectPlace(m))))
		if m.Kind() != engine.KindWormhole || distance > planetDistance*4 || distance > reachSquared {
			continue
		}
		chance := int16(50)
		if *m.TraversedMask()>>c.me&1 != 0 {
			chance = (7 - m.WormholeInstability()) * 10
		} else if distance <= planetDistance {
			chance = 90
		}
		if chance > bestChance || chance == bestChance && distance < bestDistance {
			best, bestChance, bestDistance = m, chance, distance
		}
	}
	if best != nil && c.below(100) >= int(bestChance) {
		return nil
	}
	return best
}

// freePlanetInReach: there is a planet near enough that is not taken, so that a colony ship is worth building:
// always in the first 60 turns, later up to 250 light years, up to 300 one time in two, up to 350 one in four.
func (c *commander) freePlanetInReach(p *engine.Planet) bool {
	const earlyTurns, nearSquared, middleSquared, farSquared = 60, 250 * 250, 300 * 300, 350 * 350
	if c.turn() < earlyTurns {
		return true
	}
	nearest := int32(farAway)
	for id := range c.info {
		if !c.info[id].taken {
			nearest = min(nearest, squareBetween(c.Positions[id], c.near(p)))
		}
	}
	if nearest > farSquared || nearest > middleSquared && c.below(2) != 0 {
		return false
	}
	return nearest <= nearSquared || c.below(2) == 0
}

// chooseEnemy is the nearest enemy fleet, or nil, and the square of its distance. One that other fleets of the
// player are after is passed over one time in three, and one that far more ships are after than the fleet has one
// time in fifteen.
func (c *commander) chooseEnemy(f *engine.Fleet, own, enemies []*engine.Fleet, spareComputers bool, ships int16) (chosen *engine.Fleet, distance int32) {
	distance = tooFar
	for _, enemy := range enemies {
		if spareComputers && c.Players[enemy.Owner].IsComputer() {
			continue
		}
		others := int16(0)
		for _, o := range own {
			if o != f && headsForTarget(o, engine.WaypointFleet, enemy.ID) {
				others += shipsIn(o)
			}
		}
		if others > 0 && c.below(3) == 0 || others*5 > ships && c.below(15) == 0 {
			continue
		}
		if squared := squareBetween(fleetPlace(enemy), fleetPlace(f)); squared < distance {
			chosen, distance = enemy, squared
		}
	}
	return chosen, distance
}

// planetNearEnemy is the known planet nearest to an enemy that no other of the own fleets heads for.
func (c *commander) planetNearEnemy(f *engine.Fleet, own []*engine.Fleet, enemy *engine.Fleet) uint16 {
	goal, best := uint16(none), int32(tooFar)
	for n := range c.Planets {
		p := &c.Planets[n]
		squared := squareBetween(c.near(p), fleetPlace(enemy))
		visited := squared >= best
		for _, o := range own {
			visited = visited || o != f && headsForTarget(o, engine.WaypointPlanet, p.ID)
		}
		if !visited {
			goal, best = p.ID, squared
		}
	}
	return goal
}

// nearestForeign is the planet of another player nearest to a place, or none. distance is the square of its
// distance, and before the call how near it must be.
func (c *commander) nearestForeign(place engine.Point, distance *int32) uint16 {
	nearest := uint16(none)
	for n := range c.Planets {
		p := &c.Planets[n]
		if p.Owner == none || p.Owner == c.me {
			continue
		}
		if squared := squareBetween(c.near(p), place); squared < *distance {
			nearest, *distance = p.ID, squared
		}
	}
	return nearest
}

// nearestPlanet is the planet of the universe nearest to a place.
func (c *commander) nearestPlanet(place engine.Point) uint16 {
	nearest, distance := uint16(none), int32(1000000000)
	for id, at := range c.Positions {
		if squared := squareBetween(at, place); squared < distance {
			nearest, distance = uint16(id), squared
		}
	}
	return nearest
}

// planetToWaitAt is the planet from which a warfleet can go on: near the enemy, or else the nearest foreign one,
// the nearest that no fleet is bound for, or any.
func (c *commander) planetToWaitAt(f *engine.Fleet, own []*engine.Fleet, enemy *engine.Fleet) uint16 {
	goal := uint16(none)
	if enemy != nil {
		goal = c.planetNearEnemy(f, own, enemy)
	}
	if goal == none || goal == f.PlanetID {
		distance := int32(tooFar)
		goal = c.nearestForeign(fleetPlace(f), &distance)
	}
	if goal == none || goal == f.PlanetID {
		goal = none
		best := int32(tooFar)
		for id := range c.info {
			if squared := squareBetween(c.Positions[id], fleetPlace(f)); !c.info[id].fleetBound && squared < best {
				goal, best = uint16(id), squared
			}
		}
	}
	if goal == none {
		return uint16(c.below(int(c.Header.PlanetCount)))
	}
	return goal
}

// planetToWatch is where a scout goes when all planets are explored: the one most worth an attack, seen from the
// home planet, or any.
func (c *commander) planetToWatch() uint16 {
	if home := c.PlanetByID(c.player().HomePlanetID); home != nil {
		if best := c.bestPlanet(home, c.scoreAttack); best != nil {
			return best.ID
		}
	}
	return uint16(c.below(int(c.Header.PlanetCount)))
}

// nearestFleet is the fleet nearest to another one that a filter accepts, nearestPlanetThat that for planets.
func (c *commander) nearestFleet(from *engine.Fleet, accepts func(f *engine.Fleet) bool) (nearest *engine.Fleet) {
	best := int32(farAway)
	for _, f := range c.Fleets {
		if squared := squareBetween(fleetPlace(from), fleetPlace(f)); squared < best && accepts(f) {
			nearest, best = f, squared
		}
	}
	return nearest
}

func (c *commander) nearestPlanetThat(from *engine.Planet, accepts func(from, p *engine.Planet) bool) (nearest *engine.Planet) {
	best := int32(farAway)
	for n := range c.Planets {
		p := &c.Planets[n]
		if squared := squareBetween(c.near(from), c.near(p)); squared < best && accepts(from, p) {
			nearest, best = p, squared
		}
	}
	return nearest
}

func (c *commander) isOwnBase(_, p *engine.Planet) bool { return p.Owner == c.me && p.HasStarbase() }

// bestPlanet is the known planet that a function rates highest, of equal ones the nearest; nil when none scores
// more than 0.
func (c *commander) bestPlanet(from *engine.Planet, score func(from, p *engine.Planet) uint8) (chosen *engine.Planet) {
	best, distance := uint8(1), int32(farAway)
	for n := range c.Planets {
		p := &c.Planets[n]
		squared := squareBetween(c.near(from), c.near(p))
		if points := score(from, p); points > best || points == best && squared < distance {
			chosen, best, distance = p, points, squared
		}
	}
	return chosen
}

// scoreAttack is what a planet is worth an attack and how near it is. One that a fleet is bound for already counts
// only one time in four.
func (c *commander) scoreAttack(from, p *engine.Planet) uint8 {
	score := c.info[p.ID].attackWorth
	if p == from || score == 0 {
		return 0
	}
	squared := squareBetween(c.near(from), c.near(p))
	for n, below := range [...]int32{50, 100, 150, 200, 300, 500} {
		if squared < below*below {
			score += [...]uint8{7, 5, 4, 3, 2, 1}[n]
			break
		}
	}
	if score&worthTaken != 0 && c.below(4) != 0 {
		return 0
	}
	return score
}

// scoreHuman is scoreAttack for planets of players that are no computer players.
func (c *commander) scoreHuman(from, p *engine.Planet) uint8 {
	if p.Owner == none || c.Players[p.Owner].IsComputer() {
		return 0
	}
	return c.scoreAttack(from, p)
}

// scoreMining is for a planet to mine from orbit. One that miners are at already counts only one time in four.
func (c *commander) scoreMining(from, p *engine.Planet) uint8 {
	score := c.info[p.ID].unownedWorth
	if p == from || score == 0 || c.below(100) >= 25 && score&worthTaken != 0 {
		return 0
	}
	return score
}

// canInvade: a planet without a starbase where the race can live, to drop colonists on.
func (c *commander) canInvade(from, p *engine.Planet) bool {
	info := &c.info[p.ID]
	return p != from && info.attackWorth == 1 && info.foreignWorth != 0 && (p.Owner == none || !c.Players[p.Owner].LivesInStarbases())
}

// planetToAttack is the planet that a warfleet at the planet from attacks next, or nil. When the computer players
// are allied one of the others goes first.
func (c *commander) planetToAttack(from *engine.Planet) *engine.Planet {
	if c.sparesComputers() {
		if p := c.bestPlanet(from, c.scoreHuman); p != nil {
			return p
		}
	}
	return c.bestPlanet(from, c.scoreAttack)
}

func (c *commander) sparesComputers() bool {
	return c.Header.Options()&engine.GameComputersAllied != 0
}

// limitsOfTurn are the sizes of warfleets that kinds 2, 3 and 4 want, by the turn.
func (c *commander) limitsOfTurn() fleetLimits { return c.limitsFrom(3) }

// limitsFrom is limitsOfTurn with another number of warships to start from.
func (c *commander) limitsFrom(warships int) fleetLimits {
	bombers := 6
	if c.turn() > 130 {
		warships = min((c.turn()-120)/20+warships, 50)
	}
	if c.turn() > 115 {
		bombers = min((c.turn()-100)/22+6, 12)
	}
	return fleetLimits{uint8(warships), uint8(warships >> 1), uint8(bombers), uint8(min(bombers/2-1, 3))}
}

// randomPlanetWithin is a random planet of the universe within a distance of a place, or none. With avoidBases a
// planet that is known to have a starbase is drawn again, at most twice.
func (c *commander) randomPlanetWithin(place engine.Point, radius int32, avoidBases bool) uint16 {
	for again := 0; ; again++ {
		chosen, found := uint16(none), 0
		for id, at := range c.Positions {
			if squareBetween(place, at) <= radius*radius {
				if found++; c.below(found) == 0 {
					chosen = uint16(id)
				}
			}
		}
		if chosen == none || !avoidBases || again == 2 {
			return chosen
		}
		if p := c.PlanetByID(chosen); p == nil || !p.HasStarbase() {
			return chosen
		}
	}
}

// nearestBase is the nearest own planet with a starbase; big: only planets with more than 25000 colonists.
func (c *commander) nearestBase(f *engine.Fleet, big bool) uint16 {
	const bigColony = 250
	nearest, best := uint16(none), int32(farAway)
	for n := range c.Planets {
		p := &c.Planets[n]
		squared := squareBetween(waypointPlace(&f.Waypoints[0]), c.near(p))
		if squared < best && c.isOwnBase(nil, p) && (!big || colonists(p) > bigColony) {
			nearest, best = p.ID, squared
		}
	}
	return nearest
}

// noteBombers marks the own planets that bombers of another player orbit.
func (c *commander) noteBombers() {
	for _, f := range c.Fleets {
		if f.Owner == c.me || f.PlanetID == none {
			continue
		}
		for slot := range f.ShipCount {
			hull := c.ShipDesigns[f.Owner][slot].Hull
			if f.Ships(slot) <= 0 || hull < hullMiniBomber || hull > hullB52 {
				continue
			}
			if p := c.PlanetByID(f.PlanetID); p != nil && p.Owner == c.me {
				c.info[p.ID].bombersAbove = true
			}
			break
		}
	}
}

// squareMinefields makes the number of mines of every minefield the square of a whole number, a bit more than its
// radius.
func (c *commander) squareMinefields() {
	const rounding = 10.5
	for _, m := range c.MapObjects {
		if m.Kind() == engine.KindMinefield {
			radius := engine.F80FromInt32(m.MineCount()).Sqrt().Add(engine.F80FromFloat64(rounding)).Ftol()
			m.SetMineCount(radius * radius)
		}
	}
}

// landing works out how many of the carried colonists to land on a planet of somebody else, 0 when it is of no use:
// from its Planet.PopulationEstimate, the percentage that the defenses let through and the number needed.
func landing(estimate uint16, carried int32) (leak, needed, land int32) {
	const perUnit, most = 400, 30000
	leak = (-1-int32(estimate>>engine.DefenseEstimateShift))*18/4 + 100
	needed = int32(estimate&engine.PopulationEstimateMask) * perUnit / leak
	if needed >= carried/5 && (needed >= 200 || carried <= 350) && (needed >= 10 || carried <= 150) {
		return leak, needed, 0
	}
	return leak, needed, min(max(carried/2, needed*5/4), carried, most)
}
