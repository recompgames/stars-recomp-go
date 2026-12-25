package client

import (
	"math"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Zoom steps of the map, from 25 to 400 percent.
const (
	Zoom25 = iota + 1
	Zoom38
	Zoom50
	Zoom75
	Zoom100
	Zoom125
	Zoom150
	Zoom200
	Zoom400
	ZoomDefault = Zoom75
)

// MapToPixels is a length of the map in pixels. The products wrap in 16 bits.
func MapToPixels(zoom int, length int16) int16 {
	switch zoom {
	case Zoom25:
		return length >> 2
	case Zoom38:
		return length * 3 >> 3
	case Zoom50:
		return length >> 1
	case Zoom75:
		return length * 3 >> 2
	case Zoom125:
		return length * 5 >> 2
	case Zoom150:
		return length * 3 >> 1
	case Zoom200:
		return length * 2
	case Zoom400:
		return length * 4
	}
	return length
}

// PixelsToMap is the reverse, rounded towards zero.
func PixelsToMap(zoom int, pixels int16) int16 {
	switch zoom {
	case Zoom25:
		return pixels * 4
	case Zoom38:
		return pixels * 8 / 3
	case Zoom50:
		return pixels * 2
	case Zoom75:
		return pixels * 4 / 3
	case Zoom125:
		return pixels * 4 / 5
	case Zoom150:
		return pixels * 2 / 3
	case Zoom200:
		return pixels >> 1
	case Zoom400:
		return pixels >> 2
	}
	return pixels
}

// What to look for on the map, and how. The kinds are also those of Hit and, 8 bits higher, of a waypoint's target.
const (
	NearPlanets    = 1
	NearFleets     = 2
	NearWaypoints  = 4 // of the commanded fleet
	NearMapObjects = 8
	NearAll        = 15
	NearExact      = 0x80 // only what is at the very place
	NearOnly       = 0x40 // only what is not farther than 20 pixels
	nearNoSecond   = 0x20
)

// None says that there is no such thing.
const None = engine.None

// Hit is what was found at a place: the nearest thing, and what else is exactly there.
type Hit struct {
	At       engine.Point
	First    uint16 // the kind of the nearest thing, 0 for nothing
	Kinds    uint16
	Planet   uint16 // id
	Fleet    uint16 // index in Game.Fleets
	Waypoint uint16 // number
	Object   uint16 // index in Game.MapObjects
}

func (h *Hit) set(kind, number uint16) {
	switch kind {
	case NearPlanets:
		h.Planet = number
	case NearFleets:
		h.Fleet = number
	case NearWaypoints:
		h.Waypoint = number
	default:
		h.Object = number
	}
	h.Kinds |= kind
}

func newHit(at engine.Point, kind, number uint16) Hit {
	h := Hit{At: at, First: kind, Planet: None, Fleet: None, Waypoint: None, Object: None}
	h.set(kind, number)
	return h
}

// Selection is what the player works on. The commanded thing is always the player's own; the place may hold anything.
type Selection struct {
	Kind     uint16        // engine.ObjectPlanet, engine.ObjectFleet or 0
	ID       uint16        // of the commanded thing
	At       engine.Point  // where it is
	Fleet    engine.Fleet  // a copy of the commanded fleet, or of the first own one at the commanded planet; ID None for none
	Planet   engine.Planet // a copy of the commanded planet, or of the one where the commanded fleet is; ID None for none
	Waypoint uint16        // the selected one of the commanded fleet, None without a fleet
	Place    Hit           // the selected place of the map
}

func (c *Client) nothingSelected() {
	c.Selection = Selection{
		ID: None, Fleet: engine.Fleet{ID: None}, Planet: engine.Planet{ID: None}, Waypoint: None,
		Place: Hit{Planet: None, Fleet: None, Waypoint: None, Object: None},
	}
}

// HasFleet and HasPlanet tell what is commanded.
func (s *Selection) HasFleet() bool  { return s.Kind == engine.ObjectFleet }
func (s *Selection) HasPlanet() bool { return s.Kind == engine.ObjectPlanet }

type search struct {
	at    engine.Point
	limit int32
	hit   Hit
}

// distance is the square of the distance to a place, or -1 when it is beyond the limit.
func (s *search) distance(to engine.Point) int32 {
	dx, dy := int32(int16(s.at.X-to.X)), int32(int16(s.at.Y-to.Y))
	if dx*dx > s.limit {
		return -1
	}
	if d := int32(uint32(dx*dx) + uint32(dy*dy)); d <= s.limit {
		return d
	}
	return -1
}

// offer takes a thing when it is nearer than the hit. When it is at the same place, or as near as a hit of none of
// the kinds in before, it only comes with the hit; better says whether it takes the place of one of its own kind.
func (s *search) offer(kind, before, number uint16, at engine.Point, better bool) {
	d := s.distance(at)
	switch {
	case d < 0:
	case d == s.limit && s.hit.First&before == 0 || at == s.hit.At:
		if s.hit.Kinds&kind != 0 && !better {
			return
		}
		if s.hit.First != 0 {
			s.hit.set(kind, number)
		} else {
			s.hit = newHit(at, kind, number)
		}
	case d < s.limit:
		s.limit = d
		s.hit = newHit(at, kind, number)
	}
}

// Nearest is what is nearest to a place of the map: planets, then fleets, map objects and the waypoints of the
// commanded fleet, and an earlier one keeps a tie (find_nearest_object).
func (c *Client) Nearest(at engine.Point, kinds uint16) Hit {
	const nearPixels, anywhere = 20, 1000000000
	g, s := c.Game, search{at, anywhere, Hit{Planet: None, Fleet: None, Waypoint: None, Object: None}}
	if kinds&NearOnly != 0 {
		reach := int32(PixelsToMap(c.Zoom, nearPixels))
		s.limit = reach * reach
	} else if kinds&NearExact != 0 {
		s.limit = 0
	}
	if kinds&NearPlanets != 0 {
		for n, p := range g.Positions[:g.Header.PlanetCount] {
			if d := s.distance(p); d >= 0 && (d != s.limit || d == 0) {
				s.limit = d
				s.hit = newHit(p, NearPlanets, uint16(n))
			}
		}
	}
	if kinds&NearFleets != 0 {
		for n, f := range g.Fleets {
			kept := s.hit.Fleet
			better := f.Owner == c.Player && (kept == None || g.Fleets[kept].Owner != c.Player)
			s.offer(NearFleets, NearPlanets, uint16(n), engine.Point{X: f.X, Y: f.Y}, better)
		}
	}
	if kinds&NearMapObjects != 0 {
		for n, m := range g.MapObjects {
			s.offer(NearMapObjects, NearPlanets|NearFleets, uint16(n), engine.Point{X: m.X, Y: m.Y}, false)
		}
	}
	if kinds&NearWaypoints != 0 && c.HasFleet() {
		for n := len(c.Fleet.Waypoints) - 1; n >= 0; n-- {
			s.offer(NearWaypoints, NearPlanets|NearFleets|NearMapObjects, uint16(n), c.waypointAt(n), c.Place.Waypoint == uint16(n))
		}
	}
	if kinds&nearNoSecond == 0 && s.hit.First != 0 {
		again := c.Nearest(s.hit.At, ^kinds&NearAll|NearExact|nearNoSecond)
		for kind, number := range map[uint16]uint16{
			NearPlanets: again.Planet, NearFleets: again.Fleet, NearWaypoints: again.Waypoint, NearMapObjects: again.Object,
		} {
			if number != None {
				s.hit.set(kind, number)
			}
		}
		s.hit.Kinds |= again.Kinds
	}
	return s.hit
}

func (c *Client) waypointAt(n int) engine.Point {
	w := &c.Fleet.Waypoints[n]
	return engine.Point{X: w.X, Y: w.Y}
}

// SelectPlace makes a place the selected one. A waypoint of the commanded fleet there becomes the selected waypoint.
// preferPlanet shows a planet first when there is one.
func (c *Client) SelectPlace(hit Hit, preferPlanet bool) {
	if hit == c.Place {
		return
	}
	c.Place = hit
	if hit.Kinds&NearPlanets != 0 && preferPlanet {
		c.Place.First = NearPlanets
	}
	if hit.Waypoint != None {
		c.Waypoint = hit.Waypoint
	}
}

// SelectWaypoint makes a waypoint of the commanded fleet the selected one.
func (c *Client) SelectWaypoint(n uint16) {
	if c.Waypoint == n {
		return
	}
	hit := c.Nearest(c.waypointAt(int(n)), NearWaypoints)
	hit.Waypoint = n
	c.SelectPlace(hit, true)
}

// Command makes a planet or a fleet the commanded thing (select_object). It answers false when there is no such thing.
func (c *Client) Command(kind, id uint16) bool {
	if kind == engine.ObjectPlanet {
		p := c.CopyPlanet(id)
		if p == nil {
			return false
		}
		c.Planet, c.Fleet = *p, engine.Fleet{ID: None}
		c.At = c.Game.Positions[id]
		c.Place.Waypoint, c.Waypoint = None, None
		for _, f := range c.Game.Fleets {
			if f.PlanetID == id && f.Owner == c.Player {
				c.Fleet = *c.CopyFleet(f.ID)
				break
			}
		}
	} else {
		f := c.CopyFleet(id)
		if f == nil {
			return false
		}
		c.Fleet, c.Planet = *f, engine.Planet{ID: None}
		c.At = engine.Point{X: f.X, Y: f.Y}
		if p := c.CopyPlanet(f.PlanetID); p != nil {
			c.Planet = *p
		}
		c.Waypoint = 0
	}
	c.Kind, c.ID = kind, id
	return true
}

// Show selects the place of a planet or a fleet and commands it when it is the player's (show_planet, show_fleet).
func (c *Client) Show(kind, id uint16) bool {
	if kind == engine.ObjectPlanet {
		if int(id) >= len(c.Game.Positions) {
			return false
		}
		c.SelectPlace(c.Nearest(c.Game.Positions[id], NearPlanets|NearExact), true)
		p := c.Game.PlanetByID(id)
		if p != nil && p.InfoLevel == engine.InfoLevelEverything && p.Owner == c.Player {
			return c.Command(kind, id)
		}
		return true
	}
	f := c.Game.FleetByID(id)
	if f == nil {
		return false
	}
	at := engine.Point{X: f.X, Y: f.Y}
	if f.Owner != c.Player {
		c.SelectPlace(c.Nearest(at, NearPlanets|NearFleets|NearExact), true)
		return true
	}
	c.SelectPlace(c.Nearest(at, NearFleets|NearExact), true)
	return c.Command(kind, id)
}

// ShowHome shows the home planet, or else the first own planet or fleet (select_home_object).
func (c *Client) ShowHome() bool {
	own := func(p *engine.Planet) bool { return p != nil && p.Owner == c.Player }
	if home := c.Me().HomePlanetID; own(c.Game.PlanetByID(home)) {
		return c.Show(engine.ObjectPlanet, home)
	}
	for n := range c.Game.Planets {
		if own(&c.Game.Planets[n]) {
			return c.Show(engine.ObjectPlanet, c.Game.Planets[n].ID)
		}
	}
	for _, f := range c.Game.Fleets {
		if f.Owner == c.Player {
			return c.Show(engine.ObjectFleet, f.ID)
		}
	}
	return false
}

// Thing is one line of the menu of what is at a place: the kind as in Hit and the id.
type Thing struct{ Kind, ID uint16 }

// ThingsAt lists the planet, the fleets and the map objects at the place of a hit. The menu has a line between the
// kinds, which counts too.
func (c *Client) ThingsAt(hit Hit) []Thing { return c.thingsAt(hit, 98, 100) }

func (c *Client) thingsAt(hit Hit, fleetsEnd, end int) (things []Thing) {
	lines := 0
	if hit.Kinds&NearPlanets != 0 {
		things, lines = append(things, Thing{NearPlanets, hit.Planet}), 2
	}
	for _, f := range c.Game.Fleets {
		if (engine.Point{X: f.X, Y: f.Y}) == hit.At && lines < fleetsEnd {
			things = append(things, Thing{NearFleets, f.ID})
			lines++
		}
	}
	if len(things) > 0 && things[len(things)-1].Kind == NearFleets {
		lines++
	}
	for _, m := range c.Game.MapObjects {
		if (engine.Point{X: m.X, Y: m.Y}) == hit.At && lines < end {
			things = append(things, Thing{NearMapObjects, m.IDKind})
			lines++
		}
	}
	return things
}

// at gives a hit whose first thing is another one of the place.
func (c *Client) at(hit Hit, thing Thing) Hit {
	hit.First = thing.Kind
	switch thing.Kind {
	case NearFleets:
		hit.Fleet = uint16(slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.ID == thing.ID }))
	case NearMapObjects:
		hit.Object = uint16(slices.IndexFunc(c.Game.MapObjects, func(m *engine.MapObject) bool { return m.IDKind == thing.ID }))
	}
	return hit
}

func (c *Client) isOwn(thing Thing) bool {
	switch thing.Kind {
	case NearPlanets:
		p := c.Game.PlanetByID(thing.ID)
		return p != nil && p.Owner == c.Player
	case NearFleets:
		return c.Game.FleetByID(thing.ID).Owner == c.Player
	}
	return false
}

// Choose takes a line of ThingsAt from the menu of the map: it is selected, and commanded when it is the player's.
func (c *Client) Choose(hit Hit, thing Thing) {
	hit = c.at(hit, thing)
	c.SelectPlace(hit, false)
	if thing.Kind != NearPlanets || c.isOwn(thing) {
		c.commandHit(hit)
	}
}

// ChooseHere takes a line of ThingsAt(c.Place) from the menu of the information panel.
func (c *Client) ChooseHere(thing Thing) { c.showThing(c.at(c.Place, thing), thing) }

func (c *Client) showThing(hit Hit, thing Thing) {
	c.SelectPlace(hit, false)
	if c.isOwn(thing) {
		c.Command(thing.Kind, thing.ID)
	}
}

// commandHit commands the first thing of a hit when it can be (select_found).
func (c *Client) commandHit(hit Hit) {
	id, kind := hit.Planet, hit.First
	switch kind {
	case NearFleets:
		f := c.Game.Fleets[hit.Fleet]
		if f.Owner != c.Player {
			return
		}
		id = f.ID
		hit.Waypoint = None
	case NearPlanets:
	default:
		return
	}
	c.SelectPlace(hit, true)
	c.Command(kind, id)
	if kind == NearFleets && hit.Kinds&NearPlanets != 0 {
		hit.First = NearPlanets
		c.SelectPlace(hit, true)
	}
}

// Click is a left click on the map that neither adds nor drags a waypoint: it selects the nearest thing; a second
// click at the same place commands the own things there one after the other. selected is the place as it was before
// the click and hit the thing found there; the caller has called SelectPlace(hit, true) already.
func (c *Client) Click(hit Hit, selected engine.Point) {
	if hit.At != selected || hit.First != NearFleets && hit.First != NearPlanets {
		return
	}
	if hit.At == c.At {
		if !c.nextAtPlace(&hit) {
			return
		}
	} else if hit.First == NearPlanets {
		p := c.Game.PlanetByID(hit.Planet)
		if p == nil {
			return
		}
		if p.Owner != c.Player || hit.Kinds&NearFleets != 0 && c.HasPlanet() && c.ID == hit.Planet {
			if hit.Kinds&NearFleets == 0 {
				return
			}
			hit.First = NearFleets
		}
	}
	c.commandHit(hit)
}

// nextAtPlace finds the next own thing where the commanded one is: the fleets one after the other, then the planet,
// then the first fleet again (cycle_selection_at_place).
func (c *Client) nextAtPlace(hit *Hit) bool {
	fleets, passed, n := c.Game.Fleets, !c.HasFleet(), 0
	isHere := func(f *engine.Fleet, at engine.Point) bool {
		return engine.Point{X: f.X, Y: f.Y} == at && f.Owner == c.Player
	}
	for ; n < len(fleets); n++ {
		if !passed {
			passed = fleets[n].ID == c.ID
		} else if isHere(fleets[n], c.At) {
			break
		}
	}
	if !passed {
		return false
	}
	if n == len(fleets) {
		if c.Planet.ID != None && c.Planet.Owner == c.Player {
			hit.First, hit.Planet = NearPlanets, c.Planet.ID
			return true
		}
		for n = 0; n < len(fleets) && !isHere(fleets[n], hit.At); n++ {
		}
		if n == len(fleets) || fleets[n].ID == c.ID {
			return false
		}
	}
	hit.Fleet, hit.First = uint16(n), NearFleets
	return true
}

// NextThing goes to the next thing at the selected place: through the fleets, the map objects and then the planet
// (the button of the information panel).
func (c *Client) NextThing() {
	things := c.thingsAt(c.Place, math.MaxInt, math.MaxInt) // no limit, as there is no menu
	n := slices.Index(things, c.PlaceThing())
	if n < 0 {
		return
	}
	next := things[(n+1)%len(things)]
	hit := c.at(c.Place, next)
	if !c.isOwn(next) || !c.HasFleet() {
		hit.Waypoint = c.Place.Waypoint
	} else {
		hit.Waypoint = 0
	}
	c.showThing(hit, next)
}

// PlaceThing is the thing of the selected place that is shown; Kind is 0 when there is none.
func (c *Client) PlaceThing() Thing {
	switch c.Place.First {
	case NearPlanets:
		return Thing{NearPlanets, c.Place.Planet}
	case NearFleets:
		return Thing{NearFleets, c.Game.Fleets[c.Place.Fleet].ID}
	case NearMapObjects:
		return Thing{NearMapObjects, c.Game.MapObjects[c.Place.Object].IDKind}
	}
	return Thing{}
}
