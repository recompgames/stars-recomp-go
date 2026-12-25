package ai

import (
	"encoding/binary"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// turnsAtWarp5 is how long a trip takes, a part of a turn counting as a whole one.
func turnsAtWarp5(from, to engine.Point) int32 {
	const perTurn = 25
	return (engine.F80FromInt32(squareBetween(from, to)).Sqrt().Ftol() + perTurn - 1) / perTurn
}

func atLeastOneTurn(from, to engine.Point) int32 { return max(turnsAtWarp5(from, to), 1) }

// holdPercent is what part of the hold an amount fills, at most what is free.
func holdPercent(amount, capacity int32, used int16) int16 {
	return min(int16(engine.Idiv32(amount*100, capacity)), 100-used)
}

// tripScore is the worth of a trip: 100 times the percentage for each turn it takes.
func tripScore(percent int16, turns int32) int32 { return int32(percent*100) / turns }

// How the three minerals count: all in full, the scarce one in full and the others half, or only the scarce one.
const (
	freightAll = iota
	preferScarce
	onlyScarce
)

const leastFreight = 10

// freighter is a fleet that brings minerals to a home planet.
type freighter struct {
	fleet          *engine.Fleet
	home           *engine.Planet
	mode           int
	scarce         int // a mineral
	usedPercent    int16
	capacity, room int32
}

// scarceMineral is the mineral that the home planet has least of, and how badly it needs that.
// QUIRK: it is compared with the lowest one before it only, not with the second lowest.
func scarceMineral(home *engine.Planet) (scarce, mode int) {
	lowest, second := int32(1000000000), int32(1000000000)
	for kind, there := range home.SurfaceCargo[:engine.Minerals] {
		if amount := int32(there); amount < lowest {
			scarce, lowest, second = kind, amount, lowest
		}
	}
	switch {
	case second>>2 > lowest:
		return scarce, onlyScarce
	case second>>1 > lowest:
		return scarce, preferScarce
	}
	return scarce, freightAll
}

// amountFor is how much of three minerals counts for the freighter.
func (f *freighter) amountFor(minerals [engine.Minerals]int32) (amount int32) {
	if f.mode == onlyScarce {
		return minerals[f.scarce]
	}
	for kind, there := range minerals {
		if f.mode != freightAll && kind != f.scarce {
			there >>= 1
		}
		amount += there
	}
	return amount
}

// collectSalvage picks up the salvage where a freighter is, and looks for salvage nearby that is worth more than
// best. Salvage is a mineral packet that does not move.
// QUIRK: only its distance to the west and south is limited; the differences keep their signs.
func (c *commander) collectSalvage(f *freighter, best int32) (pickedUp bool, found *engine.MapObject) {
	const reach = 200
	for _, m := range c.MapObjects {
		if m.Kind() != engine.KindPacket || *m.PacketTarget()&engine.TargetWarpMask != 0 {
			continue
		}
		dx, dy := int16(f.fleet.X-m.X), int16(f.fleet.Y-m.Y)
		if dx == 0 && dy == 0 {
			load := func(kind int) {
				if amount := m.Mineral(kind); amount != 0 {
					c.moveCargo(thing{engine.ObjectMapObject, m.IDKind}, fleetThing(f.fleet), kind, amount)
				}
			}
			if f.mode != freightAll {
				load(f.scarce)
			}
			for kind := 0; kind < engine.Minerals && f.mode != onlyScarce; kind++ {
				load(kind)
			}
			pickedUp = true
			c.readFleet(f.fleet.ID)
			continue
		}
		if max(dx, dy) > reach {
			continue
		}
		var minerals [engine.Minerals]int32
		for kind := range minerals {
			minerals[kind] = int32(m.Mineral(kind))
		}
		amount := f.amountFor(minerals)
		if amount < leastFreight {
			continue
		}
		score := tripScore(holdPercent(amount, f.capacity, f.usedPercent), atLeastOneTurn(fleetPlace(f.fleet), objectPlace(m)))
		if score > best {
			best, found = score, m
		}
	}
	return pickedUp, found
}

// noteFreighters notes which planets a fleet with the same first design is on its way to, but for the home planet.
func (c *commander) noteFreighters(f *freighter) {
	for id := range c.info {
		c.info[id].freighterBound = false
	}
	slot := 0
	for slot < shipDesigns && f.fleet.Ships(slot) <= 0 {
		slot++
	}
	for _, other := range c.Fleets {
		if other.Owner != c.me || other == f.fleet || !headsFor(other, engine.WaypointPlanet) {
			continue
		}
		ships := other.Damage[0] // for a fleet without ships the original reads the word behind the counts
		if slot < shipDesigns {
			ships = other.ShipCount[slot]
		}
		if target := other.Waypoints[1].TargetID; ships != 0 && target != f.home.ID {
			c.info[target].freighterBound = true
		}
	}
}

func buildsStarbase(p *engine.Planet) bool { return len(p.Queue) > 0 && hasStarbaseQueued(p.Queue[:1]) }

// planetTripScore is the worth of sending a freighter to a planet, 0 when it does not go there.
func (c *commander) planetTripScore(f *freighter, p *engine.Planet) int32 {
	const (
		first            = 25000
		colonistsPercent = 65
		unownedWeight    = 500
		holdWeight       = 20
		littleUsed       = 35
	)
	info, home := &c.info[p.ID], f.home
	atHome := f.fleet.PlanetID == home.ID
	from, to := fleetPlace(f.fleet), c.near(p)
	if p.Owner == none && info.unownedWorth&worthTaken != 0 {
		return int32(int16(info.unownedWorth&^worthTaken)*unownedWeight) / atLeastOneTurn(from, to)
	}
	if p.Owner != c.me {
		if c.kind() == 0 && atHome { // an invasion
			people, defenders := colonists(home), p.PopulationEstimate&engine.PopulationEstimateMask
			if people > 1100 && defenders < 62 || people > 300 && defenders < 15 {
				return tripScore(colonistsPercent, atLeastOneTurn(from, to))
			}
		}
		if info.foreignWorth == 0 || info.foreignWorth&worthTaken != 0 || !atHome {
			return 0
		}
	}
	if p == home {
		if f.usedPercent == 100 {
			return first
		}
		turns := turnsAtWarp5(from, to)
		if f.usedPercent < littleUsed || turns == 0 {
			return 0
		}
		return int32(f.usedPercent*holdWeight) / turns
	}
	if p.HasStarbase() || buildsStarbase(p) {
		return 0
	}
	if info.ownWorth != 0 && info.ownWorth&worthTaken == 0 && atHome {
		return first
	}
	amount := f.amountFor([engine.Minerals]int32{int32(p.SurfaceCargo[0]), int32(p.SurfaceCargo[1]), int32(p.SurfaceCargo[2])})
	if amount < leastFreight {
		return 0
	}
	return tripScore(holdPercent(amount, f.capacity, f.usedPercent), atLeastOneTurn(from, to))
}

// colonistsToTake is how many colonists of the home planet a freighter takes along to another own planet.
func colonistsToTake(atHome, there int32) int32 {
	if there >= 1000 || there*3/2 >= atHome || atHome <= 500 {
		return 0
	}
	percent := (atHome - 400) / 100
	switch {
	case atHome > 2000:
		percent = 10
	case atHome > 1500:
		percent = 8
	case atHome > 1000:
		percent = 5
	}
	return atHome * percent / 100
}

func setCargoOrder(w *engine.Waypoint, cargo int, action uint16) {
	w.Orders[cargo] = w.Orders[cargo]&engine.OrderAmountMask | action<<engine.OrderActionShift
}

// takeColonists loads colonists at the home planet for a trip, for the kinds 0 and 1, and orders to unload them
// at its end. to is nil for salvage.
func (c *commander) takeColonists(f *freighter, to *engine.Planet, w *engine.Waypoint) {
	atHome := colonists(f.home)
	leaving, inhabited := f.fleet.PlanetID == f.home.ID, to != nil && to.Owner != none
	switch c.kind() {
	case 0:
		if !leaving || !inhabited {
			return
		}
		load := int32(100)
		if to.Owner == c.me {
			load = colonistsToTake(atHome, colonists(to))
		} else if atHome > 900 {
			load = 300
		}
		if load == 0 {
			return
		}
		c.selectFleet(f.fleet.ID)
		c.moveColonists(f.fleet, int16(load))
		setCargoOrder(w, engine.CargoColonists, engine.OrderUnloadAll)
	case 1:
		if leaving {
			c.selectFleet(f.fleet.ID)
			load := int16(0)
			if atHome > 1200 && inhabited && colonists(to) < atHome {
				load = 1000
			}
			c.moveColonists(f.fleet, load)
		}
		if inhabited && to != f.home {
			setCargoOrder(w, engine.CargoColonists, engine.OrderUnloadAll)
		}
	}
}

// setMineralOrders: at home the freighter unloads all. Elsewhere it loads all, but when a mineral is scarce only that,
// if there is enough to fill the hold, or else two thirds of it and a third of each of the others.
func (f *freighter) setMineralOrders(w *engine.Waypoint, to *engine.Planet) {
	chooses := to != nil && to != f.home && f.mode != freightAll
	only := chooses && (f.mode == onlyScarce || int32(to.SurfaceCargo[f.scarce]) >= f.room)
	for kind := range engine.Minerals {
		action, percent := uint16(engine.OrderLoadAll), uint16(0)
		switch {
		case to == f.home:
			action = engine.OrderUnloadAll
		case only && kind != f.scarce:
			action = engine.OrderNone
		case only:
		case chooses && to.Owner != none:
			action, percent = engine.OrderFillToPercent, 33
			if kind == f.scarce {
				percent = 66
			}
		}
		w.Orders[kind] = action<<engine.OrderActionShift | percent
	}
}

// orderFreighter sends a freighter to the planet or the salvage whose minerals are worth most for each turn of
// travel, or back home. It answers with the id of the target, none when nothing was ordered.
func (c *commander) orderFreighter(fleet *engine.Fleet, home *engine.Planet) uint16 {
	f := &freighter{fleet: fleet, home: home, capacity: c.FleetCargoCapacity(fleet), room: c.FleetCargoRoom(fleet)}
	f.scarce, f.mode = scarceMineral(home)
	c.noteFreighters(f)
	if f.capacity <= 0 {
		return none
	}
	f.usedPercent = int16(f.room*-100/f.capacity + 100)
	var target *engine.Planet
	best := int32(0)
	for n := range c.Planets {
		p := &c.Planets[n]
		if p.ID == fleet.PlanetID || c.info[p.ID].freighterBound {
			continue
		}
		if score := c.planetTripScore(f, p); score > best {
			target, best = p, score
		}
	}
	pickedUp, salvage := c.collectSalvage(f, best)
	if pickedUp && c.FleetCargoRoom(fleet) == 0 {
		target, salvage = home, nil // the salvage here has filled the hold
	}
	var w engine.Waypoint
	switch {
	case salvage != nil:
		target = nil
		w = waypointAt(engine.WaypointMapObject, salvage.IDKind, objectPlace(salvage))
		w.Flags &^= engine.WaypointNotDone
	case target != nil:
		w = c.waypointAtPlanet(target.ID)
		w.SetTask(engine.TaskTransport)
	default:
		return none
	}
	f.setMineralOrders(&w, target)
	c.takeColonists(f, target, &w)
	if !c.setDestination(fleet, w, false) {
		return none
	}
	return w.TargetID
}

// freightHubs are the planets that collect minerals, each with its freighters. They are the memory of the kinds
// that have them: a word with the bytes in use, the number of hubs, and the hubs.
type freightHubs struct {
	used uint16
	list []engine.FreightHub
}

const (
	hubSize      = 20
	hubsAt       = 4
	emptyMemory  = 2
	memorySize   = 8192
	fleetsOfHubs = 4 // where the fleet ids start in a hub
)

var le = binary.LittleEndian

func readHubs(memory []byte) (h freightHubs) {
	h.used = le.Uint16(memory)
	count := int16(le.Uint16(memory[2:]))
	if h.used <= emptyMemory || count < 0 || count > mostHubs {
		count = 0
	}
	for n := range int(count) {
		b := memory[hubsAt+n*hubSize:]
		hub := engine.FreightHub{PlanetID: le.Uint16(b), FleetCount: int16(le.Uint16(b[2:]))}
		for k := range hub.FleetIDs {
			hub.FleetIDs[k] = le.Uint16(b[fleetsOfHubs+2*k:])
		}
		h.list = append(h.list, hub)
	}
	return h
}

func (h *freightHubs) write(memory []byte) {
	le.PutUint16(memory, h.used)
	le.PutUint16(memory[2:], uint16(len(h.list)))
	for n := range h.list {
		b, hub := memory[hubsAt+n*hubSize:], &h.list[n]
		le.PutUint16(b, hub.PlanetID)
		le.PutUint16(b[2:], uint16(hub.FleetCount))
		for k, id := range hub.FleetIDs {
			le.PutUint16(b[fleetsOfHubs+2*k:], id)
		}
	}
}

// find is the number of the hub of a planet, or the number of hubs when it has none.
func (h *freightHubs) find(planet uint16) int {
	for n := range h.list {
		if h.list[n].PlanetID == planet {
			return n
		}
	}
	return len(h.list)
}

func (h *freightHubs) add(planet uint16) {
	// QUIRK: the ids of a hub that was here before stay behind the fleets in use. They go into the history file.
	h.list = slices.Grow(h.list, 1)[:len(h.list)+1]
	hub := &h.list[len(h.list)-1]
	hub.PlanetID, hub.FleetCount = planet, 0
}

// makesAHub: a planet without a starbase that is a good hub by its people, minerals, mines and factories.
func (c *commander) makesAHub(p *engine.Planet) bool {
	const leastColonists, leastWorth, leastBuildings = 80, 7000, 20
	if p.Owner != c.me || p.HasStarbase() || colonists(p) < leastColonists {
		return false
	}
	worth := int32(0)
	for kind, there := range p.MineralConcentration {
		worth += int32(there)*int32(there)*4 + int32(p.SurfaceCargo[kind])
	}
	return worth >= leastWorth && p.Mines() >= leastBuildings && p.Factories() >= leastBuildings
}

// assignFreighters keeps the list of hubs and gives every freighter fleet to one of them, from turn 20 on. The kinds
// 4 and 5 have no hubs.
func (c *commander) assignFreighters() {
	const firstTurn = 20
	if c.kind() == 4 || c.kind() == 5 || c.turn() < firstTurn {
		return
	}
	c.dropLostHubs()
	c.addHubs()
	c.giveFreightersAHub()
	c.shareFreighters()
	c.hubs.used = uint16(len(c.hubs.list)*hubSize + hubsAt)
}

func (c *commander) dropLostHubs() {
	h, kept := &c.hubs, 0
	for _, hub := range h.list {
		if hub.FleetCount < 0 || hub.FleetCount > mostFleetsOfHub {
			hub.FleetCount = 0
		}
		if p := c.PlanetByID(hub.PlanetID); p != nil && p.Owner == c.me {
			h.list[kept] = hub
			kept++
		}
	}
	h.list = h.list[:kept]
}

// addHubs makes every planet with a starbase a hub, then the good planets, for kind 0 only those that are not within
// 50 light years of a hub.
func (c *commander) addHubs() {
	const nearSquared = 50 * 50
	h := &c.hubs
	for _, p := range c.own {
		if p.HasStarbase() && h.find(p.ID) == len(h.list) && len(h.list) < mostHubs {
			h.add(p.ID)
		}
	}
	for n := range c.Planets {
		p := &c.Planets[n]
		if len(h.list) >= mostHubs || !c.makesAHub(p) {
			continue
		}
		near := slices.ContainsFunc(h.list, func(hub engine.FreightHub) bool {
			return hub.PlanetID == p.ID || c.kind() == 0 && squareBetween(c.Positions[hub.PlanetID], c.near(p)) < nearSquared
		})
		if !near {
			h.add(p.ID)
		}
	}
}

func (c *commander) giveFreightersAHub() {
	h := &c.hubs
	for _, f := range c.Fleets {
		if f.Owner != c.me || !c.hasFreighter(f) || slices.ContainsFunc(h.list, func(hub engine.FreightHub) bool {
			return slices.Contains(hub.FleetIDs[:hub.FleetCount], f.ID)
		}) {
			continue
		}
		var nearest *engine.FreightHub
		best := int32(farAway)
		for n := range h.list {
			hub := &h.list[n]
			if squared := squareBetween(c.Positions[hub.PlanetID], fleetPlace(f)); hub.FleetCount < mostFleetsOfHub && squared < best {
				nearest, best = hub, squared
			}
		}
		if nearest != nil {
			nearest.FleetIDs[nearest.FleetCount] = f.ID
			nearest.FleetCount++
		}
	}
}

// shareFreighters gives a hub with few fleets one of the first hub that has at least 2 more.
func (c *commander) shareFreighters() {
	const few = 4
	list := c.hubs.list
	for n := range list {
		hub := &list[n]
		rich := slices.IndexFunc(list, func(other engine.FreightHub) bool { return other.FleetCount >= hub.FleetCount+2 })
		if hub.FleetCount >= few || rich < 0 {
			continue
		}
		from := &list[rich]
		from.FleetCount--
		hub.FleetIDs[hub.FleetCount] = from.FleetIDs[from.FleetCount]
		hub.FleetCount++
	}
}
