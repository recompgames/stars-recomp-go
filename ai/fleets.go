package ai

import (
	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	fleetWarp = 4        // of orders that do not ask for the best warp
	farAway   = 10000000 // more than any square of a distance
	tooFar    = 1000000  // the same, where the original has this number
	bigHold   = 500
)

func fleetPlace(f *engine.Fleet) engine.Point           { return engine.Point{X: f.X, Y: f.Y} }
func objectPlace(m *engine.MapObject) engine.Point      { return engine.Point{X: m.X, Y: m.Y} }
func waypointPlace(w *engine.Waypoint) engine.Point     { return engine.Point{X: w.X, Y: w.Y} }
func squareBetween(a, b engine.Point) int32             { return engine.DistanceSquared(a.X, a.Y, b.X, b.Y) }
func (c *commander) near(p *engine.Planet) engine.Point { return c.Positions[p.ID] }

// headsFor tells whether a fleet is under way to a kind of target, engine.WaypointPlanet and so on.
func headsFor(f *engine.Fleet, kind uint16) bool {
	return len(f.Waypoints) > 1 && f.Waypoints[1].TargetKind() == kind
}

func headsForTarget(f *engine.Fleet, kind, id uint16) bool {
	return headsFor(f, kind) && f.Waypoints[1].TargetID == id
}

// A waypointAt is a new waypoint at warp 4 without a task. Everywhere in this package the fields that the
// original forgets to set are 0; it writes there what its stack held.
func waypointAt(kind, id uint16, place engine.Point) engine.Waypoint {
	return engine.Waypoint{X: place.X, Y: place.Y, TargetID: id, Flags: kind | engine.WaypointNotDone | fleetWarp<<engine.WaypointWarpShift}
}

func (c *commander) waypointAtPlanet(id uint16) engine.Waypoint {
	return waypointAt(engine.WaypointPlanet, id, c.Positions[id])
}

// setDestination selects a fleet and gives it one new waypoint behind its first (or its last) one; the rest goes.
// A waypoint at the same place as the one before it takes the place of that.
func (c *commander) setDestination(f *engine.Fleet, wanted engine.Waypoint, afterLast bool) bool {
	c.selectFleet(f.ID)
	before := 0
	if afterLast {
		before = len(c.fleet.Waypoints) - 1
	}
	if waypointPlace(c.waypoint(before)) != waypointPlace(&wanted) {
		before++
	} else if len(c.fleet.Waypoints) > 1 {
		c.fleet.Waypoints = c.fleet.Waypoints[:1]
		c.storeSelected()
	}
	*c.waypoint(before) = wanted
	c.fleet.Waypoints = c.fleet.Waypoints[:before+1]
	return c.storeSelected()
}

// sendAtBestWarp is setDestination at the best warp of the fleet, which then counts as having its orders.
func (c *commander) sendAtBestWarp(f *engine.Fleet, wanted engine.Waypoint) bool {
	wanted.SetWarp(uint16(c.BestWarp(f, true)))
	if !c.setDestination(f, wanted, false) {
		return false
	}
	f.Flags |= engine.FleetOrdered
	return true
}

// sendColonizer sends a fleet to colonize a planet, sendToMapObject to a wormhole.
func (c *commander) sendColonizer(f *engine.Fleet, planet uint16) bool {
	c.selectFleet(f.ID)
	w := c.waypointAtPlanet(planet)
	w.SetTask(engine.TaskColonize)
	return c.sendAtBestWarp(f, w)
}

func (c *commander) sendToMapObject(f *engine.Fleet, m *engine.MapObject) bool {
	c.selectFleet(f.ID)
	return c.sendAtBestWarp(f, engine.Waypoint{X: m.X, Y: m.Y, TargetID: m.IDKind, Flags: engine.WaypointMapObject})
}

// clearTask takes away the task at the place where a fleet is.
func (c *commander) clearTask(f *engine.Fleet) {
	c.selectFleet(f.ID)
	c.waypoint(0).SetTask(engine.TaskNone)
	c.storeSelected()
}

func (c *commander) scrap(f *engine.Fleet) {
	c.selectFleet(f.ID)
	c.waypoint(0).SetTask(engine.TaskScrap)
	c.storeSelected()
}

// layMinesHere orders a fleet to lay mines for some years.
func (c *commander) layMinesHere(f *engine.Fleet, years uint16) {
	c.selectFleet(f.ID)
	w := c.waypoint(0)
	w.SetTask(engine.TaskLayMines)
	w.Orders[0], w.Orders[1] = years, years
	c.storeSelected()
}

func isMinefieldOfOthers(m *engine.MapObject, me uint16) bool {
	return m.Kind() == engine.KindMinefield && m.Owner() != me && m.MineType() != engine.MineSpeedTrap
}

// setWarp slows a fleet down when it is in a dangerous minefield, else it gets the best warp for its trip.
func (c *commander) setWarp(f *engine.Fleet) {
	var inside *engine.MapObject
	for _, m := range c.MapObjects {
		if isMinefieldOfOthers(m, c.me) && m.MineCount() > squareBetween(fleetPlace(f), objectPlace(m)) {
			inside = m
			break
		}
	}
	c.selectFleet(f.ID)
	var warp int
	switch {
	case inside == nil:
		warp = c.OptimalWarp(f, 1, &c.fleet, c.me, true)
	case inside.MineType() == engine.MineHeavy:
		warp = 6
	case c.below(10) < 4:
		warp = 4
	default:
		warp = 5
	}
	if inside != nil && c.player().PrimaryTrait() == engine.TraitSuperStealth {
		warp++
	}
	if int(f.Waypoints[1].Warp()) != warp {
		c.waypoint(1).SetWarp(uint16(warp))
		c.storeSelected()
	}
}

// setAllWarps does setWarp for all fleets that are under way.
func (c *commander) setAllWarps() {
	for _, f := range c.Fleets {
		if f.Owner == c.me && len(f.Waypoints) > 1 {
			c.setWarp(f)
		}
	}
}

// hasShipThat asks about the designs of a fleet of the player, from the first slot on, until one answers yes.
func (c *commander) hasShipThat(f *engine.Fleet, is func(d *engine.ShipDesign) bool) bool {
	for slot := range f.ShipCount {
		if f.Ships(slot) > 0 && is(c.design(slot)) {
			return true
		}
	}
	return false
}

func (c *commander) hold(d *engine.ShipDesign) int16 { return int16(c.DesignCargo(d)) }

// hasWarship: a destroyer to dreadnought, or an armed nubian or meta morph without a big hold. A frigate
// decides at once: armed or not.
func (c *commander) hasWarship(f *engine.Fleet) (answer bool) {
	c.hasShipThat(f, func(d *engine.ShipDesign) bool {
		switch hull := int16(d.Hull); {
		case hull == hullFrigate:
			answer = int32(d.Rating) > 0
			return true
		case hull > hullFrigate && hull <= hullDreadnought, (hull == hullMetaMorph || hull == hullNubian) && c.hold(d) < bigHold && int32(d.Rating) > 0:
			answer = true
		}
		return answer
	})
	return answer
}

func (c *commander) hasScoutOrWarship(f *engine.Fleet) bool {
	return c.hasShipThat(f, func(d *engine.ShipDesign) bool { return d.Hull >= hullScout && d.Hull <= hullDreadnought })
}

// hasFreighter: a freighter, a privateer to galleon, or an armed meta morph with a big hold.
func (c *commander) hasFreighter(f *engine.Fleet) bool {
	return c.hasShipThat(f, func(d *engine.ShipDesign) bool {
		return d.Hull <= hullSuperFreighter || d.Hull >= hullPrivateer && d.Hull <= hullGalleon ||
			d.Hull == hullMetaMorph && c.hold(d) >= bigHold && int32(d.Rating) > 0
	})
}

// hasWeapons is for fleets of all players.
func (c *commander) hasWeapons(f *engine.Fleet) bool {
	for slot := range f.ShipCount {
		d := &c.ShipDesigns[f.ID>>9&15][slot]
		for _, part := range d.Slots[:d.SlotCount] {
			if f.ShipCount[slot] != 0 && part.Category&(engine.PartsBeams|engine.PartsTorpedoes) != 0 && part.Count != 0 {
				return true
			}
		}
	}
	return false
}

// rating is how strong a fleet is. Adding stops when the sum runs over into the sign.
func (c *commander) rating(f *engine.Fleet) (total int32) {
	for slot := range f.ShipCount {
		if total < 0 {
			break
		}
		total += int32(f.Ships(slot)) * int32(c.ShipDesigns[f.Owner][slot].Rating)
	}
	return total
}

// shipsIn are the ships of all designs of a fleet.
func shipsIn(f *engine.Fleet) int16 {
	total := uint16(0)
	for _, ships := range f.ShipCount {
		total += ships
	}
	return int16(total)
}

// mergeFleets merges the player's fleets that are at the same place and have a ship of one of the chosen designs.
// It remembers 32 places; when there are more it begins again with the first fleet that found no room.
// QUIRK: the fleet behind one that was merged away is passed over.
func (c *commander) mergeFleets(chosen *[shipDesigns]bool) {
	const mostPlaces = 32
	if *chosen == ([shipDesigns]bool{}) {
		return
	}
	var places []*engine.Fleet
	var left *engine.Fleet
	leftIndex := 0
	for n := 0; ; n++ {
		var f *engine.Fleet
		if n < len(c.Fleets) {
			f = c.Fleets[n]
		} else if left != nil {
			f, n = left, leftIndex
			left, places = nil, nil
		} else {
			return
		}
		if f.Owner != c.me || !hasOneOf(f, chosen) {
			continue
		}
		var there *engine.Fleet
		for _, p := range places {
			if there == nil && p.PlanetID == f.PlanetID && fleetPlace(p) == fleetPlace(f) {
				there = p
			}
		}
		switch {
		case there != nil:
			c.mergeFleet(there, f)
		case len(places) < mostPlaces:
			places = append(places, f)
		case left == nil:
			left, leftIndex = f, n
		}
	}
}

// splitFleets moves the ships of the chosen designs out of all fleets that also have others, each time into a new
// fleet. It stops when the player has more than 500 fleets.
func (c *commander) splitFleets(chosen *[shipDesigns]bool) {
	const mostFleets = 500
	var others [shipDesigns]bool
	for slot := range others {
		others[slot] = !chosen[slot]
	}
	for c.player().FleetCount() <= mostFleets {
		var mixed *engine.Fleet
		for _, f := range c.Fleets {
			if mixed == nil && f.Owner == c.me && f.Flags&engine.FleetEmpty == 0 && hasOneOf(f, chosen) && hasOneOf(f, &others) {
				mixed = f
			}
		}
		if mixed == nil {
			return
		}
		c.selectFleet(mixed.ID)
		created := *c.splitFleet()
		for slot, moves := range chosen {
			if moves {
				created.ShipCount[slot], c.fleet.ShipCount[slot] = c.fleet.ShipCount[slot], 0
			}
		}
		c.ShareOutDamageAndCargo(&c.fleet, &created)
		c.storeSelected()
		c.storeFleet(&created)
	}
}

// followNearest sends a fleet after the nearest fleet of the player with ships in the slots first to last, so that
// they gather: always up to the distance near, one time in two up to far. Only fleets before this one in the
// table count, so that two do not follow each other.
func (c *commander) followNearest(f *engine.Fleet, first, last int, near, far int32) bool {
	const warp = 6
	var nearest *engine.Fleet
	distance := int32(9999999)
	for _, other := range c.Fleets {
		if other == f {
			break
		}
		if other.Owner != c.me || !hasDesignBetween(other, first, last) {
			continue
		}
		if squared := squareBetween(fleetPlace(f), fleetPlace(other)); squared < distance {
			nearest, distance = other, squared
		}
	}
	if nearest == nil || near*near < distance && (far*far < distance || c.below(2) == 0) {
		return false
	}
	c.clearTask(f)
	w := waypointAt(engine.WaypointFleet, nearest.ID, fleetPlace(nearest))
	w.SetWarp(warp)
	c.setDestination(f, w, false)
	return true
}

func hasDesignBetween(f *engine.Fleet, first, last int) bool {
	for slot := first; slot <= last; slot++ {
		if f.ShipCount[slot] != 0 {
			return true
		}
	}
	return false
}

// sendToRefuel sends a fleet to the nearest own starbase; big: only to planets with more than 25000 colonists.
func (c *commander) sendToRefuel(f *engine.Fleet, big bool) bool {
	base := c.nearestBase(f, big)
	return base != none && c.setDestination(f, c.waypointAtPlanet(base), false)
}

// refuelsFirst sends a fleet whose tank is less than half full to a starbase, if there is one.
func (c *commander) refuelsFirst(f *engine.Fleet) bool {
	return c.FleetFuelCapacity(f)/2 > int32(f.Fuel) && c.sendToRefuel(f, false)
}

// sendToEnemyPlanet sends a fleet to the nearest foreign planet in range, else to the nearest planet of all.
func (c *commander) sendToEnemyPlanet(f *engine.Fleet, reach int32) {
	distance := int32(farAway)
	goal := c.nearestForeign(waypointPlace(&f.Waypoints[0]), &distance)
	if goal == none || reach*reach < distance {
		goal = c.nearestPlanet(fleetPlace(f))
	}
	if goal != none && goal != f.PlanetID {
		c.setDestination(f, c.waypointAtPlanet(goal), false)
	}
}

const attackRangeSquared = 180 * 180

// orderAttack sends a warfleet to an enemy fleet nearer than 180 light years, else to a planet from which it can
// go on. own and enemies are fleets in the order in which the kind lists them. With spareComputers the fleets of
// computer players are left alone unless there is nothing else. It tells whether an order was stored; a fleet
// that heads for a planet keeps that.
func (c *commander) orderAttack(f *engine.Fleet, own, enemies []*engine.Fleet, spareComputers bool) bool {
	enemy, distance := c.chooseEnemy(f, own, enemies, spareComputers, shipsIn(f))
	switch {
	case distance < attackRangeSquared:
		return c.setDestination(f, waypointAt(engine.WaypointFleet, enemy.ID, fleetPlace(enemy)), false)
	case enemy == nil && spareComputers:
		return c.orderAttack(f, own, enemies, false)
	case enemy != nil && c.refuelsFirst(f):
		return true
	}
	goal := c.planetToWaitAt(f, own, enemy)
	return !headsFor(f, engine.WaypointPlanet) && c.setDestination(f, c.waypointAtPlanet(goal), false)
}

// orderScout sends a scout to the nearest unexplored planet or, with wormholes, now and then to a wormhole, which
// it answers with. An armed one does what orderAttack does for the nearest enemy.
func (c *commander) orderScout(f *engine.Fleet, own, enemies []*engine.Fleet, spareComputers, wormholes bool) (ordered bool, hole *engine.MapObject) {
	const all = 32767 // so many ships that it does not matter how many others there are
	goal := uint16(none)
	var w engine.Waypoint
	aimed := false
	if c.hasWeapons(f) {
		enemy, distance := c.chooseEnemy(f, own, enemies, spareComputers, all)
		switch {
		case distance < attackRangeSquared:
			w, aimed = waypointAt(engine.WaypointFleet, enemy.ID, fleetPlace(enemy)), true
		case enemy == nil && spareComputers:
			return c.orderScout(f, own, enemies, false, wormholes)
		case enemy != nil:
			if c.refuelsFirst(f) {
				return true, nil
			}
			if goal = c.planetNearEnemy(f, own, enemy); goal == f.PlanetID {
				goal = none
			}
		}
	}
	if !aimed && goal == none {
		goal, hole = c.nearestUnexplored(f, wormholes)
		if hole != nil {
			w, aimed = waypointAt(engine.WaypointMapObject, hole.IDKind, objectPlace(hole)), true
		} else if goal == none {
			goal = c.planetToWatch()
		}
	}
	if !aimed {
		if headsFor(f, engine.WaypointPlanet) {
			return false, nil
		}
		w = c.waypointAtPlanet(goal)
		c.info[goal].colonizeState = colonizeBound
	}
	w.SetWarp(uint16(c.BestWarp(f, true)))
	return c.setDestination(f, w, false), hole
}
