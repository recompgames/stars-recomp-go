// Package ai plays the turns of the computer players. A computer player sees what a person in its seat sees,
// the player's turn file, and gives the same orders as a person's client.
package ai

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const (
	none            = engine.None
	mostHubs        = 64
	mostFleetsOfHub = 8
	shipDesigns     = engine.ShipDesignsPerPlayer
)

// What a planet is for a colonizer: planetInfo.colonizeState.
const (
	colonizeFree    = 0
	colonizeOwn     = 1
	colonizeForeign = 2
	colonizeBound   = 4 // a fleet is on its way
	colonizeHostile = 8 // nobody can live there
	colonizeUnknown = 16
)

// planetInfo is what a computer player notes about a planet for one turn. In the four worths the bit
// worthTaken says that a fleet is there or on its way already.
type planetInfo struct {
	unownedWorth, ownWorth, foreignWorth uint8 // for freighters and miners
	attackWorth                          uint8
	bombersAbove, fleetBound             bool
	taken, freighterBound                bool
	colonizeState                        uint8
}

const worthTaken = 128

// Session is what the original keeps in globals from one computer player to the next. A program that ran
// several turns has other values there than one that was just started, so a host keeps one Session.
type Session struct {
	limits             fleetLimits                    // of attacks
	designs            [shipDesigns]engine.ShipDesign // see keepOldDesigns
	colonizeStatesNote bool                           // planetInfo.colonizeState is noted; the kinds 1, 2, 3, 4 and 7 clear it when they start, 0 and 5 do not
}

// fleetLimits are the sizes that a warfleet should have before it attacks, and to go on when it lost ships.
type fleetLimits struct{ attackWarships, pressOnWarships, attackBombers, pressOnBombers uint8 }

// cargoHalf and shipsHalf are one side of an exchange; the order is made when the other side is known.
type cargoHalf struct {
	id      uint16
	kind    uint8
	amounts [5]int32
}
type shipsHalf struct {
	id     uint16
	counts [shipDesigns]int16
}

// commander is a computer player at work. Like the original it changes the game through two copies, the selected
// fleet and the cursor planet: storing a copy logs what is different as orders. A copy that is not read again
// after the table changed stays as it was, and storing it undoes such changes; that is part of the rules.
type commander struct {
	*engine.Game
	*Session
	me     uint16
	orders []files.Order

	selectedKind uint8 // engine.ObjectPlanet, engine.ObjectFleet or 0
	selectedID   uint16
	fleet        engine.Fleet  // the selected fleet, or the first own one at the selected planet; ID none for none
	cursor       engine.Planet // the selected planet, or where the selected fleet is; ID none for none

	cargoWaits *cargoHalf
	shipsWait  *shipsHalf

	queueOpen       bool
	queue           []engine.ProdItem // the edited copy of the cursor planet's queue
	available       []engine.ProdItem // what can be added to it, each with how many
	leftoversBefore uint32

	info           []planetInfo // by planet id
	own            []*engine.Planet
	memory         []byte // memorySize bytes that the player keeps from year to year
	hubs           freightHubs
	starbaseStates [16]uint8 // kind 5: designReady and so on, by the starbase slot of a planet, which has 4 bits
}

func (c *commander) player() *engine.Player { return &c.Players[c.me] }
func (c *commander) kind() uint8            { return c.player().AIKind() }
func (c *commander) turn() int              { return int(c.Header.Turn) }

// level is 0 to 3 from the easiest on; the standard levels of the game are 1 to 3 and a kind 7 has any.
func (c *commander) level() int { return int(c.player().AILevel()) }

func (c *commander) design(slot int) *engine.ShipDesign   { return &c.ShipDesigns[c.me][slot] }
func (c *commander) starbase(slot int) *engine.ShipDesign { return &c.StarbaseDesigns[c.me][slot] }
func (c *commander) isFree(slot int) bool                 { return c.design(slot).IsFree() }

// below is a random number from 0 to limit - 1.
func (c *commander) below(limit int) int { return int(int16(c.Random.Below(int16(limit)))) }

func colonists(p *engine.Planet) int32 { return int32(p.SurfaceCargo[engine.CargoColonists]) }

func (c *commander) add(command files.Command) { c.orders = append(c.orders, command.Encode()) }

// replaceLast takes the last order back when it is one of the kind that begins with these words: the order that
// follows says the same again with a newer value.
func (c *commander) replaceLast(kind uint8, ids ...uint16) {
	if len(c.orders) == 0 {
		return
	}
	last := c.orders[len(c.orders)-1]
	if last.Kind != kind || len(last.Data) < 2*len(ids) {
		return
	}
	for n, id := range ids {
		if uint16(last.Data[2*n])|uint16(last.Data[2*n+1])<<8 != id {
			return
		}
	}
	c.orders = c.orders[:len(c.orders)-1]
}

// selectPlanet and selectFleet do nothing when the thing is selected already: the copy is not read again.
func (c *commander) selectPlanet(id uint16) {
	if c.selectedKind == engine.ObjectPlanet && c.selectedID == id || !c.readPlanet(id) {
		return
	}
	n := slices.IndexFunc(c.Fleets, func(f *engine.Fleet) bool { return f.PlanetID == id && f.Owner == c.me })
	if n >= 0 {
		c.copyFleet(c.Fleets[n])
	} else {
		c.fleet.ID = none
	}
	c.selectedKind, c.selectedID = engine.ObjectPlanet, id
}

func (c *commander) selectFleet(id uint16) {
	if c.selectedKind == engine.ObjectFleet && c.selectedID == id || !c.readFleet(id) {
		return
	}
	if at := c.fleet.PlanetID; at == none || at != c.cursor.ID && !c.readPlanet(at) {
		c.cursor.ID = none
	}
	c.selectedKind, c.selectedID = engine.ObjectFleet, id
}

func (c *commander) copyFleet(from *engine.Fleet) {
	waypoints := append(c.fleet.Waypoints[:0], from.Waypoints...)
	c.fleet = *from
	c.fleet.Waypoints = waypoints
}

// readFleet reads a fleet into the copy of the selected one, readPlanet a planet into the cursor.
func (c *commander) readFleet(id uint16) bool {
	f := c.FleetByID(id)
	if f == nil {
		return false
	}
	c.copyFleet(f)
	return true
}

func (c *commander) readPlanet(id uint16) bool {
	p := c.PlanetByID(id)
	if p == nil {
		return false
	}
	c.cursor = *p
	c.cursor.Queue = slices.Clone(p.Queue)
	return true
}

// waypoint is waypoint n of the selected fleet, where n can be one more than there are. When it is to be a new
// one the caller sets it and the number of waypoints.
func (c *commander) waypoint(n int) *engine.Waypoint {
	if n >= cap(c.fleet.Waypoints) {
		c.fleet.Waypoints = slices.Grow(c.fleet.Waypoints, n+1-len(c.fleet.Waypoints))
	}
	return &c.fleet.Waypoints[:n+1][n]
}

// storeSelected writes the selected fleet back.
func (c *commander) storeSelected() bool { return c.storeFleet(&c.fleet) }

// storeFleet writes a copy of a fleet back to the table and logs what is different.
func (c *commander) storeFleet(changed *engine.Fleet) bool {
	f := c.FleetByID(changed.ID)
	if f == nil {
		return false
	}
	c.logFleet(f, changed)
	old := *f
	*f = *changed
	f.Waypoints = slices.Clone(changed.Waypoints)
	f.Next, f.ChaseLeft, f.ChaseDone, f.ChaseFuel = old.Next, old.ChaseLeft, old.ChaseDone, old.ChaseFuel
	f.Heading, f.LastMove, f.Unknown77, f.Name = old.Heading, old.LastMove, old.Unknown77, old.Name
	return true
}

// logFleet: ships and cargo that moved are half of an exchange, and then nothing else is looked at.
func (c *commander) logFleet(before, after *engine.Fleet) {
	ships := shipsHalf{id: before.ID}
	for slot := range ships.counts {
		ships.counts[slot] = int16(after.ShipCount[slot] - before.ShipCount[slot])
	}
	if ships.counts != [shipDesigns]int16{} {
		if first := c.shipsWait; first != nil {
			c.shipsWait = nil
			c.add(files.MoveShipsOrder{From: first.id, To: ships.id, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet, Counts: first.counts})
		} else {
			c.shipsWait = &ships
		}
		return
	}
	cargo := cargoHalf{id: before.ID, kind: engine.ObjectFleet}
	for kind := range before.Cargo {
		cargo.amounts[kind] = int32(after.Cargo[kind] - before.Cargo[kind])
	}
	cargo.amounts[engine.CargoFuel] = int32(after.Fuel - before.Fuel)
	if c.logCargo(cargo) {
		return
	}
	if before.BattlePlan != after.BattlePlan {
		c.add(files.FleetPlanOrder{Fleet: after.ID, Plan: uint16(after.BattlePlan)})
	}
	if repeats := after.Flags & engine.FleetRepeatsOrders; before.Flags&engine.FleetRepeatsOrders != repeats {
		c.add(files.RepeatOrder{Fleet: after.ID, Value: uint16(repeats) / engine.FleetRepeatsOrders})
	}
	c.logWaypoints(before, after)
}

func (c *commander) logWaypoints(before, after *engine.Fleet) {
	had, has, first := len(before.Waypoints), len(after.Waypoints), 0
	for first < had && first < has && before.Waypoints[first] == after.Waypoints[first] {
		first++
	}
	switch {
	case first == had && has == had:
	case has < had:
		c.add(files.DeleteWaypointOrder{Fleet: after.ID, Number: uint16(first), Two: had-has == 2})
	default:
		if has == had {
			c.replaceLast(files.OrderChangeWaypoint, after.ID, uint16(first))
		}
		c.add(files.WaypointOrder{Add: has > had, Fleet: after.ID, Number: uint16(first), Waypoint: after.Waypoints[first]})
	}
}

// logCargo takes one side of a transfer. The first one waits, the second makes the order; its amounts are those
// of the first. It tells whether there was a change.
func (c *commander) logCargo(half cargoHalf) bool {
	if half.amounts == [5]int32{} {
		return false
	}
	if first := c.cargoWaits; first != nil {
		c.cargoWaits = nil
		c.add(files.CargoOrder{From: first.id, To: half.id, FromKind: first.kind, ToKind: half.kind, Amounts: first.amounts})
	} else {
		c.cargoWaits = &half
	}
	return true
}

// storePlanet writes a copy of a planet back and logs what is different. For no planet it completes a transfer:
// what left the other thing went into space.
func (c *commander) storePlanet(changed *engine.Planet) {
	if changed.ID == none {
		if first := c.cargoWaits; first != nil {
			space := cargoHalf{id: none, kind: engine.ObjectSpace}
			for kind, amount := range first.amounts {
				space.amounts[kind] = -amount
			}
			c.logCargo(space)
		}
		return
	}
	p := c.PlanetByID(changed.ID)
	c.logPlanet(p, changed)
	*p = *changed
	p.Queue = slices.Clone(changed.Queue)
}

func (c *commander) logPlanet(before, after *engine.Planet) {
	cargo := cargoHalf{id: before.ID, kind: engine.ObjectPlanet}
	for kind := range before.SurfaceCargo {
		cargo.amounts[kind] = int32(after.SurfaceCargo[kind] - before.SurfaceCargo[kind])
	}
	c.logCargo(cargo)
	switch {
	case after.Queue == nil && before.Queue != nil:
		c.add(files.ProductionOrder{Planet: before.ID})
	case after.Queue != nil && (before.Queue == nil || !slices.Equal(before.Queue, after.Queue)):
		c.replaceLast(files.OrderProduction, before.ID)
		c.add(files.ProductionOrder{Planet: before.ID, Queue: after.Queue})
	}
	if settings := planetSettings(after); settings != planetSettings(before) {
		c.add(files.PlanetSettingsOrder{Planet: after.ID, Settings: settings})
	}
}

func planetSettings(p *engine.Planet) uint32 {
	const driverShift, routeShift, driverMask = 1, 15, 0x3fff
	settings := uint32(p.DriverTarget&driverMask)<<driverShift | uint32(p.RouteTarget&engine.TargetPlanetMask)<<routeShift
	if p.Installations2&engine.PlanetLeftoverResearchOnly != 0 {
		settings |= 1
	}
	return settings
}

// changeCargo changes the cargo of a thing in the table as far as that can give or take, and answers with what was
// changed; for a change of 0 it answers with how much there is. The copies of the selected things are not
// changed.
func (c *commander) changeCargo(kind uint8, id uint16, cargo int, change int32) int32 {
	switch kind {
	case engine.ObjectFleet:
		if f := c.FleetByID(id); f != nil {
			if change == 0 {
				return int32(f.Cargo[cargo])
			}
			changed := *f
			if change = c.ChangeCargo(&changed, cargo, change); change != 0 {
				c.storeFleet(&changed)
			}
			return change
		}
	case engine.ObjectPlanet:
		if p := c.PlanetByID(id); p != nil {
			if change == 0 {
				return int32(p.SurfaceCargo[cargo])
			}
			changed := *p
			if change = changed.ChangeCargo(cargo, change); change != 0 {
				c.storePlanet(&changed)
			}
			return change
		}
	case engine.ObjectMapObject:
		if m := c.MapObjectByID(id); m != nil && cargo < engine.Minerals {
			if change == 0 {
				return int32(m.Mineral(cargo))
			}
			if change = m.ChangeCargo(cargo, change); change != 0 {
				half := cargoHalf{id: id, kind: engine.ObjectMapObject}
				half.amounts[cargo] = change
				c.logCargo(half)
			}
			return change
		}
	}
	return 0
}

// thing is something that holds cargo.
type thing struct {
	kind uint8
	id   uint16
}

func planetOf(f *engine.Fleet) thing { return thing{engine.ObjectPlanet, f.PlanetID} }
func fleetThing(f *engine.Fleet) thing {
	return thing{engine.ObjectFleet, f.ID}
}

// moveCargo moves up to amount of a cargo from one thing to another, below 0 the other way, and answers with what
// was moved.
func (c *commander) moveCargo(from, to thing, cargo int, amount int16) int16 {
	if amount < 0 {
		from, to, amount = to, from, -amount
	}
	if amount == 0 {
		return 0
	}
	if there := c.changeCargo(from.kind, from.id, cargo, 0); there < int32(amount) {
		amount = int16(there)
	}
	if amount == 0 {
		return 0
	}
	moved := int16(c.changeCargo(to.kind, to.id, cargo, int32(amount)))
	if moved != 0 {
		c.changeCargo(from.kind, from.id, cargo, int32(-moved))
	}
	return moved
}

// moveColonists loads colonists from the planet where a fleet is, below 0 it unloads them, and reads the fleet
// into the copy of the selected one.
func (c *commander) moveColonists(f *engine.Fleet, amount int16) {
	c.moveCargo(planetOf(f), fleetThing(f), engine.CargoColonists, amount)
	c.readFleet(f.ID)
}

// landColonists moves up to amount colonists from a fleet to a planet, whoever owns that.
func (c *commander) landColonists(fleet, planet uint16, amount int16) int16 {
	if amount == 0 {
		return 0
	}
	if aboard := c.changeCargo(engine.ObjectFleet, fleet, engine.CargoColonists, 0); aboard < int32(amount) {
		amount = int16(aboard)
	}
	if amount != 0 {
		c.changeCargo(engine.ObjectFleet, fleet, engine.CargoColonists, int32(-amount))
		c.changeCargo(engine.ObjectPlanet, planet, engine.CargoColonists, int32(amount))
	}
	return amount
}

// deleteFleet takes a fleet out of the table. When its copy is the selected one the fleet next is selected.
func (c *commander) deleteFleet(gone *engine.Fleet, next uint16) {
	c.DeleteFleet(gone, c.me)
	if c.fleet.ID == gone.ID {
		c.selectedKind = 0
		c.selectFleet(next)
	}
}

// mergeFleet puts all ships of a fleet into another one.
func (c *commander) mergeFleet(target, source *engine.Fleet) {
	into, from := *target, *source
	for slot := range into.ShipCount {
		into.ShipCount[slot] += from.ShipCount[slot]
		from.ShipCount[slot] = 0
	}
	c.ShareOutDamageAndCargo(&into, &from)
	c.storeFleet(&into)
	c.storeFleet(&from)
	c.deleteFleet(source, target.ID)
}

// splitFleet makes an empty fleet with the place and the waypoints of the selected one.
func (c *commander) splitFleet() *engine.Fleet {
	created := c.DuplicateFleet(&c.fleet)
	c.add(files.SplitFleetOrder{Fleet: c.fleet.ID})
	return created
}
