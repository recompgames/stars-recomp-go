package turn

import (
	"errors"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// The checks of Options.StrictOrders: what the client of the original does not let a player do, and the host of
// the original does not look for. For each kind of order: whose is it, where is it, may this race do it.
//
//	cargo                 own thing first; both at one place; not more than there is; of map objects packets only
//	waypoints             own fleet; the first waypoint stays where the fleet is, with a target that is there; the
//	                      others may be anywhere, as the turn itself follows their targets
//	repeat, task, name,
//	plan, split           own fleet; the place and the race do not matter
//	move ships, merge     own fleets at one place; not more ships than there are
//	design                hull and parts that the player may use now, as the slots take them; engines are complete
//	                      when the log ends; not while one is being built
//	production            own planet (always checked); new entries of a person only of what can be built there; the
//	                      turn itself checks installations, terraforming, packets and the technology of designs
//	detonate              own standard minefield of a race with Space Demolition
//	battle plan, research, planet settings, password, relations, default production
//	                      only the player's own records, always checked
//
// Not checked: whether a player knows the thing that an order names.
var (
	errElsewhere = errors.New("it is not at that place")
	errRace      = errors.New("the race cannot do that")
	errParts     = errors.New("a design that the player cannot make")
	errBegun     = errors.New("a design that is being built")
	errNoEngines = errors.New("a design without all of its engines")
	errCannot    = errors.New("the planet cannot build that")
)

func placeOf(f *engine.Fleet) engine.Point { return engine.Point{X: f.X, Y: f.Y} }

// place is where the thing is; space is everywhere.
func (o *orders) place(t *thing, other engine.Point) engine.Point {
	switch t.kind {
	case engine.ObjectFleet:
		return placeOf(&t.fleet)
	case engine.ObjectPlanet:
		return o.Positions[t.id]
	case engine.ObjectMapObject:
		return engine.Point{X: t.object.X, Y: t.object.Y}
	}
	return other
}

func (o *orders) checkSamePlace(ids ...uint16) error {
	self := o.FleetByID(ids[0])
	for _, id := range ids[1:] {
		if f := o.FleetByID(id); self != nil && f != nil && placeOf(f) != placeOf(self) {
			return errElsewhere
		}
	}
	return nil
}

// checkFirstWaypoint: the first waypoint is where the fleet is. The target may stay what it was: a fleet that it
// names can have gone on. Computer players leave old targets there, which do no harm without a task.
func (o *orders) checkFirstWaypoint(f *engine.Fleet, w *engine.Waypoint) error {
	at, now := placeOf(f), &f.Waypoints[0]
	if at != (engine.Point{X: w.X, Y: w.Y}) {
		return errElsewhere
	}
	if w.TargetKind() == now.TargetKind() && w.TargetID == now.TargetID || o.Players[o.player].IsComputer() {
		return nil
	}
	there := true // a planet is always where its waypoint is: checkWaypoint
	switch w.TargetKind() {
	case engine.WaypointFleet:
		target := o.FleetByID(w.TargetID)
		there = target != nil && placeOf(target) == at
	case engine.WaypointMapObject:
		m := o.MapObjectByID(w.TargetID)
		there = m != nil && at == engine.Point{X: m.X, Y: m.Y}
	}
	if !there {
		return errElsewhere
	}
	return nil
}

func (o *orders) checkWaypoint(c files.WaypointOrder) error {
	// A fleet that arrives beside its planet would leave a host file that nobody can read.
	w := &c.Waypoint
	if w.TargetKind() == engine.WaypointPlanet && int(w.TargetID) < len(o.Positions) && o.Positions[w.TargetID] != (engine.Point{X: w.X, Y: w.Y}) {
		return errElsewhere
	}
	if f := o.FleetByID(c.Fleet); f != nil && c.Number == 0 {
		return o.checkFirstWaypoint(f, w)
	}
	return nil
}

func (o *orders) checkDeletedWaypoint(c files.DeleteWaypointOrder) error {
	next := 1
	if c.Two {
		next = 2
	}
	if f := o.FleetByID(c.Fleet); f != nil && c.Number == 0 && next < len(f.Waypoints) {
		return o.checkFirstWaypoint(f, &f.Waypoints[next])
	}
	return nil
}

// checkDesign: what the ship designer lets a player make. An empty engine slot is let through, because the client
// stores a new design before the player has filled it: see dropUnfinished.
func (o *orders) checkDesign(c files.DesignOrder) error {
	p := &o.Players[o.player]
	if c.Delete {
		// Where people live in starbases a colony that loses its own has room for nobody, and the original divides by that.
		slot := int(c.Number) - engine.StarbaseDesignBase
		if slot >= 0 && p.LivesInStarbases() && slices.ContainsFunc(o.Planets, func(p engine.Planet) bool {
			return p.Owner == o.player && p.HasStarbase() && int(p.StarbaseSlot()) == slot
		}) {
			return errLivedIn
		}
		return nil
	}
	for n := range o.Planets {
		if p := &o.Planets[n]; p.Owner == o.player && slices.ContainsFunc(p.Queue, func(i engine.ProdItem) bool {
			return i.Class() == engine.ProdClassShip && i.Item() == uint16(c.Number) && i.Percent() != 0
		}) {
			return errBegun
		}
	}
	d := &c.Design
	if !o.DesignUsable(d, o.player) {
		return errParts
	}
	hull := o.Hull(d.Hull)
	for n, s := range d.Slots[:d.SlotCount] {
		if s.Count == 0 {
			continue
		}
		if n >= len(hull.Slots) || hull.Slots[n].Categories&s.Category == 0 || s.Count > hull.Slots[n].Max || !fitsHull(d.Hull, hull.Traits, s) {
			return errParts
		}
		if s.Category == engine.PartsEngines && s.Count != hull.Slots[n].Max {
			return errNoEngines
		}
	}
	return nil
}

// fitsHull: some parts are for certain hulls only (Designer.WhyNot and Client.PartsFor of the client).
func fitsHull(hull, traits uint16, s engine.DesignSlot) bool {
	const (
		miniColonizer, colonizer                             = 14, 15
		armedHulls                                           = 960 // bits of Hull.Traits
		settlersDelight, orbitalConstruction, transportCloak = 0, 1, 0
		tachyonDetector, antiMatterGenerator                 = 15, 16 // for ships only
	)
	switch s.Category {
	case engine.PartsEngines:
		return s.Item != settlersDelight || hull == miniColonizer
	case engine.PartsMechanical:
		return s.Item != orbitalConstruction || hull == colonizer
	case engine.PartsElectrical:
		if s.Item == transportCloak {
			return traits&armedHulls == 0
		}
		return hull < engine.FirstStarbaseHull || s.Item != tachyonDetector && s.Item != antiMatterGenerator
	}
	return true
}

// dropUnfinished takes away the ship designs of the log that have no engines at its end. The designer refuses to
// keep one; without this the turn would give the ships one engine for nothing (repairFirstSlots).
func (o *orders) dropUnfinished(log []files.Order) (rejected []Rejected) {
	for slot := range o.ShipDesigns[o.player] {
		d := &o.ShipDesigns[o.player][slot]
		if d.IsFree() || d.Slots[0].Category == engine.PartsEngines && d.Slots[0].Count != 0 {
			continue
		}
		for n := len(log) - 1; n >= 0; n-- {
			c, _ := log[n].Decode(o.tables)
			if c, ok := c.(files.DesignOrder); ok && uint16(c.Player) == o.player && int(c.Number) == slot {
				o.removeDesign(uint16(slot))
				rejected = append(rejected, Rejected{o.player, n, errNoEngines})
				break
			}
		}
	}
	return rejected
}

// checkProduction: an entry that is not in the queue yet must be one that the client offers for the planet
// (Production.offer). Computer players order ships without looking at the dock, and the Genesis Device without
// knowing it; the host itself makes their orders, so they are let through.
func (o *orders) checkProduction(c files.ProductionOrder) error {
	p := o.PlanetByID(c.Planet)
	if p == nil || p.Owner != o.player || o.Players[o.player].IsComputer() {
		return nil // changeProduction sees to the owner
	}
	for _, i := range c.Queue {
		if slices.ContainsFunc(p.Queue, func(had engine.ProdItem) bool { return had.Class() == i.Class() && had.Item() == i.Item() }) {
			continue
		}
		item := i.Item()
		switch {
		case i.Class() == engine.ProdClassShip && item < engine.StarbaseDesignBase:
			if !p.HasStarbase() {
				return errCannot
			}
			dock := o.Hull(o.StarbaseDesigns[o.player][p.StarbaseSlot()].Hull).Hold
			if dock == 0 || dock < o.ShipDesigns[o.player][item].Mass {
				return errCannot
			}
		case i.Class() != engine.ProdClassPlanet:
		case item == engine.ProdGenesisDevice:
			const planetGenesis = 14
			if o.ItemUsable(engine.PartsPlanetary, planetGenesis, o.player) != engine.UsableNow {
				return errCannot
			}
		case item >= engine.ProdScannerFirst && item <= engine.ProdScannerLast:
			if o.ItemUsable(engine.PartsPlanetary, uint8(item-engine.ProdScannerFirst), o.player) != engine.UsableNow {
				return errCannot
			}
		}
	}
	return nil
}

// honestProgress lowers what an entry claims to have done to what was done of such an item. Each old entry counts
// once: the one that is the same, or else the one with the most.
func honestProgress(old, queue []engine.ProdItem) {
	old = slices.Clone(old)
	for n, item := range queue {
		best := -1
		for k, had := range old {
			if had.Percent() == 0 || had.Class() != item.Class() || had.Item() != item.Item() {
				continue
			}
			if had.Percent() == item.Percent() {
				best = k
				break
			}
			if best < 0 || had.Percent() > old[best].Percent() {
				best = k
			}
		}
		if item.Percent() != 0 && best >= 0 {
			queue[n] = item.WithPercent(min(item.Percent(), old[best].Percent()))
			old[best] = old[best].WithPercent(0)
		}
	}
}
