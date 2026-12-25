package turn

import "github.com/recompgames/stars-recomp-go/engine"

// The phases of a year in which orders are carried out: 1 and 2 before the fleets move, 3 and 4 after it.
const (
	phaseFirst     = 1
	phaseAfterMove = 3
	phaseLast      = 4
)

const oldTechnology = 0x80 // of ShipDesign.Flags: its owner cannot build it any more, or got it as a gift; its ships are worth a quarter

// placeOrders carries out the orders of one phase.
type placeOrders struct {
	*year
	phase int
	here  engine.Planet // the planet of the fleet, as it was when its order began; in space still that of an earlier fleet
}

// executeWaypointOrders carries out the tasks of the waypoints where fleets are: phases 1 and 2 before the
// move, 3 and 4 after it; the odd ones unload, the even ones load (steps 1 and 12, execute_waypoint_orders).
func (y *year) executeWaypointOrders(phase int) {
	o := &placeOrders{year: y, phase: phase}
	for n := 0; n < len(y.Fleets); n++ {
		f := y.Fleets[n]
		if phase == phaseFirst {
			f.LastMove &^= engine.LastMoveSplit | engine.LastMoveFollowed
		}
		if f.Flags&engine.FleetEmpty != 0 || f.LastMove&engine.LastMoveOrderDone != 0 {
			continue
		}
		switch task := f.Waypoints[0].Task(); task {
		case engine.TaskNone, engine.TaskLayMines:
			if phase == phaseAfterMove && y.layMines(f) {
				y.finishOrder(f)
			}
		case engine.TaskTransport:
			o.transport(f)
		case engine.TaskColonize:
			o.scrapFleet(f, true)
		case engine.TaskScrap:
			if phase == phaseFirst {
				o.scrapFleet(f, false)
			}
		case engine.TaskRemoteMining:
			if phase == phaseAfterMove && f.Flags&engine.FleetStayed != 0 {
				y.mineRemotely(f)
			}
		case engine.TaskRoute:
			if o.routeOnward(f) {
				o.merge(f)
			}
		case engine.TaskMerge:
			o.merge(f)
		case engine.TaskTransfer:
			if phase == phaseLast && y.transferFleet(f) {
				n++ // the new fleet stands before this one
			}
		}
	}
}

// finishOrder ends an order that is done or cannot be done. The owner of a fleet that has nothing left to do
// is told so, once.
func (y *year) finishOrder(f *engine.Fleet) {
	here := &f.Waypoints[0]
	if len(f.Waypoints) == 1 && f.Flags&engine.FleetEmpty == 0 && here.Task() != engine.TaskNone {
		y.takeBackOrdersDone(f)
		y.tellFleetOwner(f, msgOrdersDone, f.ID)
	}
	here.SetTask(engine.TaskNone)
}

func (y *year) takeBackOrdersDone(f *engine.Fleet) {
	y.takeBack(f.Owner, msgOrdersDone, f.ID|aboutTheFleet)
}

// refuse tells the owner why an order cannot be carried out, and ends it.
func (y *year) refuse(f *engine.Fleet, message uint16, values ...uint16) {
	y.tellFleetOwner(f, message, append([]uint16{f.ID}, values...)...)
	y.finishOrder(f)
}

// mineRemotely: a fleet that has stayed at a planet without owner mines it.
func (y *year) mineRemotely(f *engine.Fleet) {
	const noRobots, inhabited, inSpace = 117, 118, 119
	if f.PlanetID == engine.None {
		y.refuse(f, inSpace)
		return
	}
	p := &y.Planets[f.PlanetID]
	switch rate := y.FleetMiningRate(f); {
	case rate == 0:
		y.refuse(f, noRobots, p.ID)
	case p.Owner == engine.None:
		y.MineralOutput(p, rate, &y.Random, true)
	case !y.Players[f.Owner].LivesInStarbases(): // the robots of the others work with the mines of their own planet
		y.refuse(f, inhabited, p.ID)
	}
}

// routeOnward sends a fleet on from a planet that routes its fleets to another one. In the last phase a fleet
// that has come to the end of its route may begin to mine; the answer is true when it is to join another one.
func (o *placeOrders) routeOnward(f *engine.Fleet) (merges bool) {
	const routed, routedNoFuel = 295, 296
	if len(f.Waypoints) != 1 || f.PlanetID == engine.None {
		return false
	}
	p := &o.Planets[f.PlanetID]
	if route := p.RouteTarget & engine.TargetPlanetMask; p.Owner == f.Owner && route != 0 {
		o.routeFleetFromPlanet(f, p)
		message := uint16(routed)
		if f.Waypoints[1].Warp() == 0 {
			message = routedNoFuel
		}
		o.tellFleetOwner(f, message, f.ID, f.PlanetID, route-1)
		return false
	}
	if o.phase != phaseLast {
		return false
	}
	o.setMiningTask(f, p)
	return f.Waypoints[0].Task() == engine.TaskMerge
}

// merge: the fleet joins the one of the same player that its waypoint aims at (merge_order, merge_fleet_into).
func (o *placeOrders) merge(f *engine.Fleet) {
	const noTarget, ofOtherPlayer, merged = 245, 246, 247
	if o.phase%2 != 0 {
		return
	}
	var target *engine.Fleet
	if w := &f.Waypoints[0]; w.TargetKind() == engine.WaypointFleet {
		target = o.FleetByID(w.TargetID)
	}
	switch {
	case target == nil || target.Flags&engine.FleetEmpty != 0:
		o.refuse(f, noTarget)
	case target == f:
		o.finishOrder(f)
	case target.Owner != f.Owner:
		o.refuse(f, ofOtherPlayer)
	default:
		o.tellFleetOwner(target, merged, o.FleetNameCode(f), target.ID)
		o.takeBackOrdersDone(f)
		all, none := *target, *f
		for n := range all.ShipCount {
			all.ShipCount[n] += none.ShipCount[n]
			none.ShipCount[n] = 0
		}
		o.ShareOutDamageAndCargo(&all, &none)
		*target, *f = all, none
		f.Flags |= engine.FleetEmpty
		o.finishOrder(f)
	}
}

// transferFleet gives a fleet to another person who is not at war with its owner. The designs that the new
// owner lacks go to free slots. before: the new fleet stands before the old one in the list.
func (y *year) transferFleet(f *engine.Fleet) (before bool) {
	const (
		toNobody, hasColonists, noRoom, noRoomHere = 328, 329, 330, 331
		snubbed, given, received                   = 332, 333, 334
		asPlayer                                   = 48 // or-ed to a player to name them in a message
	)
	to := f.Waypoints[0].Orders[0] // counted without the owner
	if int16(f.Owner) <= int16(to) {
		to++
	}
	if int16(to) < 0 || to >= y.Header.PlayerCount || y.Players[to].TurnFlags&engine.PlayerTurnOut != 0 {
		y.refuse(f, toNobody)
		return false
	}
	taker := &y.Players[to]
	if taker.IsComputer() || taker.Relations[f.Owner] == engine.RelationEnemy {
		y.tellFleetOwner(f, snubbed, to|asPlayer)
		y.finishOrder(f)
		return false
	}
	if int32(f.Cargo[engine.CargoColonists]) > 0 {
		y.refuse(f, hasColonists)
		return false
	}
	cramped := func() bool {
		y.tellFleetOwner(f, noRoom, f.ID, to|asPlayer)
		y.send(to, noRoomHere, aboutNothing, f.Owner|asPlayer)
		y.finishOrder(f)
		return false
	}
	own, theirs := &y.ShipDesigns[f.Owner], &y.ShipDesigns[to]
	var slots [engine.ShipDesignsPerPlayer]int
	free := -1
	for n := range slots {
		if f.ShipCount[n] == 0 {
			continue
		}
		if slots[n] = y.EqualDesign(&own[n], to); slots[n] >= 0 {
			continue
		}
		for free++; free < len(theirs) && !theirs[free].IsFree(); free++ {
		}
		if free >= len(theirs) {
			return cramped()
		}
		slots[n] = free
	}
	if taker.FleetCount() >= engine.MaxFleetsPerPlayer {
		return cramped()
	}
	gift := y.CreateFleet(to, f.PlanetID)
	gift.X, gift.Y, gift.Cargo, gift.Fuel = f.X, f.Y, f.Cargo, f.Fuel
	gift.Waypoints[0].X, gift.Waypoints[0].Y = f.X, f.Y
	for n, slot := range slots {
		ships := f.Ships(n)
		if ships <= 0 {
			continue
		}
		d := &theirs[slot]
		if d.IsFree() {
			*d = own[n]
			d.Flags = d.Flags&^engine.DesignNumberMask | uint8(slot<<engine.DesignNumberShift)&engine.DesignNumberMask | oldTechnology
			d.TotalBuilt, d.TotalRemaining = 0, 0
			taker.DesignCount++
		}
		gift.ShipCount[slot] += uint16(ships)
		gift.Damage[slot] = f.Damage[n]
		d.TotalBuilt += uint32(ships)
		d.TotalRemaining += uint32(ships)
	}
	f.Flags |= engine.FleetEmpty
	y.send(f.Owner, given, gift.ID|aboutTheFleet, y.FleetNameCode(f), to|asPlayer)
	y.send(to, received, gift.ID|aboutTheFleet, f.Owner|asPlayer, y.FleetNameCode(gift))
	return int16(f.Owner) > int16(to)
}
