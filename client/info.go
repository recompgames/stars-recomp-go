package client

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
)

// SeveralThings tells whether there is more than one thing at the selected
// place, so that NextThing goes somewhere (several_things_at_place).
func (c *Client) SeveralThings() bool { return len(c.thingsAt(c.Place, math.MaxInt, math.MaxInt)) > 1 }

// YearlyOutput is what is mined on a planet in a year: by its mines, or on a
// planet without an owner by the player's fleets.
func (c *Client) YearlyOutput(p *engine.Planet) (mined [engine.Minerals]int32) {
	if p.Owner == c.Player {
		return c.Game.MineralOutput(p, engine.NoRobots, nil, false)
	}
	if p.Owner != None {
		return mined
	}
	for _, f := range c.Game.Fleets {
		if f.PlanetID != p.ID || f.Owner != c.Player || f.Flags&engine.FleetEmpty != 0 || f.Waypoints[0].Task() != engine.TaskRemoteMining {
			continue
		}
		if robots := c.Game.FleetMiningRate(f); robots > 0 {
			for n, amount := range c.Game.MineralOutput(p, robots, nil, false) {
				mined[n] += amount
			}
		}
	}
	return mined
}

// MinefieldRadius is the radius in light years.
func MinefieldRadius(field *engine.MapObject) int { return int(math.Sqrt(float64(field.MineCount()))) }

// MinefieldDecay is how many mines a field loses in a year: more for each
// planet in it and for one that detonates.
func (c *Client) MinefieldDecay(field *engine.MapObject) int32 {
	const most, detonating, leastMines = 50, 25, 10
	perPlanet := int16(4)
	if c.Game.Players[field.Owner()].PrimaryTrait() == engine.TraitSpaceDemolition {
		perPlanet = 1
	}
	percent := int32(min(most, c.Game.PlanetsWithin(field.X, field.Y, field.MineCount())*perPlanet+2))
	if field.Detonating() != 0 {
		percent += detonating
	}
	mines := max(percent, engine.Mul32(field.MineCount(), percent)/100)
	if field.MineType() != engine.MineSpeedTrap {
		mines = max(mines, leastMines)
	}
	return mines
}

// MinefieldNumber tells which of the player's fields this is, from 1, and how
// many there are.
func (c *Client) MinefieldNumber(id uint16) (number, count int) {
	for _, o := range c.Game.MapObjects {
		if o.Kind() == engine.KindMinefield && o.Owner() == c.Player {
			if count++; o.IDKind == id {
				number = count
			}
		}
	}
	return number, count
}

// CanDetonate tells whether the player may let a minefield explode: his own
// standard field, when the race is made for it.
func (c *Client) CanDetonate(o *engine.MapObject) bool {
	return o.Kind() == engine.KindMinefield && o.MineType() == engine.MineStandard && o.Owner() == c.Player &&
		c.Me().PrimaryTrait() == engine.TraitSpaceDemolition
}

// Object is the selected map object, or nil; it is only shown when Shown is
// NearMapObjects.
func (c *Client) Object() *engine.MapObject {
	if int(c.Place.Object) < len(c.Game.MapObjects) {
		return c.Game.MapObjects[c.Place.Object]
	}
	return nil
}

// Shown is the kind of thing that the information panel shows.
func (c *Client) Shown() uint16 {
	kind := c.Place.First
	if kind == NearWaypoints {
		for _, k := range [...]uint16{NearPlanets, NearFleets, NearMapObjects} {
			if c.Place.Kinds&k != 0 {
				return k
			}
		}
		return 0
	}
	return kind
}

// PlanetWithDock is the next or the previous planet of the player, by its id,
// whose starbase can build ships; behind the last one follows the first. The
// answer is None when there is none (neighbour_with_dock).
func (c *Client) PlanetWithDock(next bool) uint16 {
	first, last, before, after := None, None, None, None
	for n := range c.Game.Planets {
		p := &c.Game.Planets[n]
		if p.Owner != c.Player || !p.HasStarbase() || c.Game.Hull(c.Game.StarbaseDesigns[c.Player][p.StarbaseSlot()].Hull).Hold == 0 {
			continue
		}
		if p.ID > c.ID && after == None {
			after = p.ID
		}
		if p.ID < c.ID {
			before = p.ID
		}
		if first == None {
			first = p.ID
		}
		last = p.ID
	}
	if next {
		if after != None {
			return after
		}
		return first
	}
	if before != None {
		return before
	}
	return last
}

// Idle tells whether a fleet stays where it is with nothing to do, or, for that
// of another player, whether it moves: what the filter for idle fleets shows.
func (c *Client) Idle(f *engine.Fleet) bool {
	if f.Owner != c.Player {
		return f.LastMove&15 != 0
	}
	if len(f.Waypoints) != 1 {
		return false
	}
	switch f.Waypoints[0].Task() {
	case engine.TaskLayMines, engine.TaskScrap, engine.TaskRemoteMining, engine.TaskPatrol:
		return false
	}
	return true
}

// Heading is the direction in which a fleet of another player was seen to
// move, and its warp; known is false when nothing is known of it.
func Heading(f *engine.Fleet) (dx, dy int16, warp uint16, known bool) {
	const headingKnown = 16
	return int16(f.Heading[0]) - engine.FleetHeadingBias, int16(f.Heading[1]) - engine.FleetHeadingBias, uint16(f.LastMove & 15), f.LastMove&headingKnown != 0
}

// Find selects what has a name: a planet, the own fleet with a number such as
// "Fleet #12", "#12" or "12", a fleet, or a planet whose name begins like that
// (find_by_name). It answers false when there is nothing.
func (c *Client) Find(name string) bool {
	begins := -1
	for n := range c.Game.Positions {
		planet := c.PlanetName(uint16(n))
		if strings.EqualFold(planet, name) {
			c.SelectPlace(c.Nearest(c.Game.Positions[n], NearPlanets), true)
			return true
		}
		if begins < 0 && len(planet) >= len(name) && strings.EqualFold(planet[:len(name)], name) {
			begins = n
		}
	}
	fleet := c.fleetNumbered(name)
	for n := 0; fleet == nil && n < len(c.Game.Fleets); n++ {
		if f := c.Game.Fleets[n]; strings.EqualFold(c.FleetName(f.ID), name) {
			fleet = f
		}
	}
	switch {
	case fleet != nil:
		hit := c.Nearest(engine.Point{X: fleet.X, Y: fleet.Y}, NearFleets)
		hit.Fleet = uint16(slices.Index(c.Game.Fleets, fleet))
		c.SelectPlace(hit, false)
	case begins >= 0:
		c.SelectPlace(c.Nearest(c.Game.Positions[begins], NearPlanets), true)
	default:
		return false
	}
	return true
}

func (c *Client) fleetNumbered(name string) *engine.Fleet {
	const word, highest = "Fleet", 512
	if len(name) >= len(word) && strings.EqualFold(name[:len(word)], word) {
		name = name[min(len(name), len(word)+1):]
	}
	name = strings.TrimLeft(strings.TrimPrefix(strings.TrimLeft(name, " "), "#"), " ")
	if end := strings.IndexFunc(name, func(r rune) bool { return r < '0' || r > '9' }); end >= 0 {
		name = name[:end]
	}
	n, err := strconv.Atoi(name)
	if err != nil || name[0] == '0' || n > highest {
		return nil
	}
	return c.Game.FleetByID(engine.FleetID(c.Player, uint16(n-1)))
}
