package ai

import "github.com/recompgames/stars-recomp-go/engine"

// playKind7 is the turn of kind 7, the seat of a person that the computer plays: it only scouts and settles.
func (c *commander) playKind7() {
	const quietTurns, percent = 20, 15
	stations := c.renewStarbases()
	if c.turn() < quietTurns {
		c.chooseResearch(nil, 0)
	} else {
		c.chooseResearch(nil, percent)
	}
	c.colonizeStatesNote = false
	for _, f := range c.Fleets {
		if f.Owner != c.me || isUnderWay(f) {
			continue
		}
		f.Flags &^= engine.FleetOrdered
		c.selectFleet(f.ID)
		switch {
		case c.hasShipThat(f, func(d *engine.ShipDesign) bool { return d.Hull >= hullScout && d.Hull <= hullDestroyer }):
			c.explore7(f)
		case c.hasShipThat(f, func(d *engine.ShipDesign) bool { return d.Hull == hullMiniColony || d.Hull == hullColony }):
			c.settle7(f)
		}
	}
	c.finishTurn(stations)
}

// explore7 sends a scout to an unexplored planet or into a wormhole. Without fuel and not at home it is scrapped.
func (c *commander) explore7(f *engine.Fleet) {
	if int32(f.Fuel) < noFuel && !c.atOwnPlanet(f) {
		c.scrap(f)
		return
	}
	planet, hole := c.nearestUnexplored(f, true)
	if planet == none {
		if hole != nil {
			c.sendToMapObject(f, hole)
		}
		return
	}
	c.setDestination(f, c.waypointAtPlanet(planet), false)
	c.info[planet].colonizeState = colonizeBound
}

// settle7 sends a colony ship to a planet. Without fuel it goes to a starbase first, or it is scrapped.
func (c *commander) settle7(f *engine.Fleet) {
	const leastColonists, aboard = 50, 25
	if !(c.atOwnPlanet(f) && colonists(&c.cursor) >= leastColonists) && f.Fuel == 0 {
		if c.atOwnPlanet(&c.fleet) && c.cursor.HasStarbase() || !c.sendToRefuel(f, false) {
			c.scrap(f)
		}
		return
	}
	planet, _ := c.nearestToColonize(f, false)
	if planet == none {
		return
	}
	c.selectFleet(f.ID)
	if c.atOwnPlanet(f) {
		c.moveColonists(f, aboard)
	}
	c.sendColonizer(f, planet)
	c.info[planet].colonizeState = colonizeBound
}
