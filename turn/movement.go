package turn

import "github.com/recompgames/stars-recomp-go/engine"

const (
	fleetFollows = engine.FleetOrdered // Fleet.Flags: its only waypoint is a fleet

	engineInterspace10 = 7 // the engines that stand warp 10
	engineEnigmaPulsar = 8
	engineTransStar10  = 9
	engineMizerScoop   = 14
	engineGalaxyScoop  = 15
)

const (
	msgNoFuel              = 39
	msgOrdersDone          = 78
	msgRadiation           = 116
	msgSlower              = 139
	msgKilledByWarp        = 193
	msgOneShipLostAtWarp10 = 223
	msgShipsLostAtWarp10   = 224
	msgFleetLostAtWarp10   = 225
	msgEnginesFail         = 242
	msgScoopsMadeFuel      = 243
	msgWormholeGone        = 248
	msgFollowed            = 311
	msgLeaderStays         = 312
)

// tellFleetOwner sends the owner of a fleet a message about it.
func (y *year) tellFleetOwner(f *engine.Fleet, id uint16, values ...uint16) {
	y.send(f.Owner, id, f.ID|aboutTheFleet, values...)
}

func onlyFollows(f *engine.Fleet) bool {
	return len(f.Waypoints) == 1 && f.Waypoints[0].TargetKind() == engine.WaypointFleet
}

// markFollowers marks the fleets whose only waypoint is a fleet and tells whether there is one (mark_followers).
func (y *year) markFollowers() bool {
	found := false
	for _, f := range y.Fleets {
		f.Flags &^= engine.FleetHurt | fleetFollows
		if onlyFollows(f) {
			found = true
			f.Flags |= fleetFollows
		}
	}
	return found
}

// resolveFollowers gives followers the route of the fleet they follow, but with their own orders
// (resolve_followers). One that follows a follower gets it in a later pass.
func (y *year) resolveFollowers() {
	for pass, changed := 0, true; pass < 8 && changed; pass++ {
		changed = false
		for _, f := range y.Fleets {
			if f.Flags&fleetFollows == 0 || len(f.Waypoints) != 1 {
				continue
			}
			if !onlyFollows(f) {
				f.Flags &^= fleetFollows
				continue
			}
			leader := y.FleetByID(f.Waypoints[0].TargetID)
			if leader == nil || len(leader.Waypoints) == 1 && !onlyFollows(leader) {
				y.tellFleetOwner(f, msgLeaderStays, f.ID)
				f.Flags &^= fleetFollows
			} else if len(leader.Waypoints) != 1 {
				changed = true
				next := leader.Waypoints[1]
				next.Orders = f.Waypoints[0].Orders
				f.Waypoints = append(f.Waypoints, next)
			}
		}
	}
}

func setTarget(w *engine.Waypoint, kind, id uint16) {
	w.Flags = w.Flags&^engine.WaypointTargetMask | kind
	w.TargetID = id
}

// retargetAllWaypoints makes the waypoints agree with where the fleets and their targets are (before the year
// and step 18, retarget_all_waypoints).
func (y *year) retargetAllWaypoints() {
	last := (y.Header.UniverseSize+1)*engine.UniverseSizeUnit + engine.UniverseOrigin
	inside := func(at, waypoint *uint16) {
		if to := uint16(min(max(int16(*at), engine.UniverseOrigin), int16(last))); to != *at {
			*at, *waypoint = to, to
		}
	}
	for _, f := range y.Fleets {
		here := &f.Waypoints[0]
		if task := here.Task(); here.TargetKind() != engine.WaypointPlanet && task != engine.TaskTransport && task != engine.TaskMerge && f.Flags&fleetFollows == 0 {
			if f.PlanetID == engine.None {
				setTarget(here, engine.WaypointSpace, 0)
			} else {
				setTarget(here, engine.WaypointPlanet, f.PlanetID)
			}
		}
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		inside(&f.X, &here.X)
		inside(&f.Y, &here.Y)
		first := 1
		if f.Flags&fleetFollows != 0 {
			first = 0
		}
		for k := first; k < len(f.Waypoints); k++ {
			switch w := &f.Waypoints[k]; {
			case w.TargetKind() == engine.WaypointMapObject:
				y.retargetToMapObject(f, w, uint16(k))
			case w.TargetKind() == engine.WaypointFleet && w.Flags&engine.WaypointKeepsPlace == 0:
				y.retargetToFleet(f, w)
			}
		}
	}
}

// retargetToMapObject: the waypoint goes where the object is now. A wormhole that jumped away while the owner
// did not see its end is lost, and the waypoint becomes a place in space.
func (y *year) retargetToMapObject(f *engine.Fleet, w *engine.Waypoint, number uint16) {
	if m := y.MapObjectByID(w.TargetID); m != nil {
		if m.Kind() != engine.KindWormhole || m.X == w.X && m.Y == w.Y || *m.SeenMask()>>f.Owner&1 != 0 {
			w.X, w.Y = m.X, m.Y
			return
		}
		y.tellFleetOwner(f, msgWormholeGone, f.ID)
	}
	setTarget(w, engine.WaypointSpace, number)
}

// retargetToFleet: the waypoint stays with its fleet while that is where the waypoint is, else it takes
// another one that is there.
func (y *year) retargetToFleet(f *engine.Fleet, w *engine.Waypoint) {
	target := y.FleetByID(w.TargetID)
	if target == nil || target.X != w.X || target.Y != w.Y || target.LastMove&engine.LastMoveSplit != 0 && target.Owner != f.Owner {
		if target = y.chooseFleetToFollow(f, w); target == nil {
			return
		}
		w.TargetID, w.X, w.Y = target.ID, target.X, target.Y
	}
	target.LastMove |= engine.LastMoveFollowed
}

// chooseFleetToFollow: of the fleets of the same player at the place, the heaviest that the battle plan aims
// at, else any one. The draws depend on what was found before.
func (y *year) chooseFleetToFollow(f *engine.Fleet, w *engine.Waypoint) *engine.Fleet {
	aim := y.BattlePlans[f.Owner][f.BattlePlan].PrimaryTarget()
	var best, any *engine.Fleet
	var bestMass int32
	candidates := int16(0)
	for _, other := range y.Fleets {
		if other.X != w.X || other.Y != w.Y || other.ID&^511 != w.TargetID&^511 {
			continue
		}
		if y.FleetIsTarget(other, aim, false) {
			if mass := y.FleetMass(other); mass > bestMass || mass == bestMass && y.Random.Below(2) == 0 {
				best, bestMass = other, mass
			}
		}
		candidates++
		if y.Random.Below(candidates) == 0 && (candidates == 1 || other.LastMove&engine.LastMoveFollowed == 0 || y.Random.Below(2) != 0) {
			any = other
		}
	}
	if best != nil {
		return best
	}
	return any
}

// moves is what move_fleets keeps from fleet to fleet.
type moves struct {
	*year
	allDone bool
	// enoughFuel: the fleet had enough for its whole leg.
	// QUIRK: a fleet that takes a stargate finds the answer of the one that travelled before it. For the first
	// one the original reads what the stack holds; here it is "no".
	enoughFuel bool
	radiates   bool // the last fuel figure found engines that harm colonists
}

func (m *moves) fuelNeeded(f *engine.Fleet, warp int, distance int32) (fuel int32) {
	fuel, m.radiates = m.FuelNeeded(f, 0, warp, distance)
	return fuel
}

// moveFleets: every fleet moves a year on its way (step 5, move_fleets). Fleets that follow others need more
// passes.
func (y *year) moveFleets() {
	m := &moves{year: y}
	for pass := 0; pass < 11 && !m.allDone; pass++ {
		m.allDone = true
		for _, f := range y.Fleets {
			m.moveFleet(f, pass)
		}
	}
	y.updateFleetWaypoints()
}

// moveFleet is one fleet in one pass.
func (m *moves) moveFleet(f *engine.Fleet, pass int) {
	if pass == 0 {
		f.Heading, f.LastMove, f.Unknown77 = [2]uint8{}, 0, 0
		f.Flags |= engine.FleetStayed
	}
	if f.Flags&engine.FleetEmpty != 0 || pass > 0 && f.Flags&engine.FleetHandled != 0 {
		return
	}
	f.Flags |= engine.FleetHandled
	here := &f.Waypoints[0]
	if task := here.Task(); task == engine.TaskTransport || task == engine.TaskLayMines || len(f.Waypoints) <= 1 { // it is not done here
		return
	}
	goal := &f.Waypoints[1]
	warp := goal.Warp()
	if warp == 0 {
		return
	}
	if pass == 0 && warp > 6 && warp != engine.WarpStargate && m.Players[f.Owner].HasTrait(engine.LesserCheapEngines) && m.Random.Below(10) == 0 {
		m.tellFleetOwner(f, msgEnginesFail, f.ID)
		return
	}
	arrives := true
	if warp < engine.WarpStargate {
		var stops bool
		if arrives, stops = m.travel(f, pass, goal); stops {
			return
		}
	} else {
		m.radiates = false
		if !m.entersStargate(f, here, goal) {
			return
		}
	}
	if arrives {
		f.X, f.Y, f.PlanetID = goal.X, goal.Y, engine.None
		if goal.TargetKind() == engine.WaypointPlanet {
			f.PlanetID = goal.TargetID
		}
		if pass > 0 {
			f.Next.Flags |= engine.FleetHandled
		}
	}
	if m.radiates && int32(f.Cargo[engine.CargoColonists]) > 0 && pass <= 1 {
		m.radiationKills(f)
	}
	m.goThroughWormhole(f, goal)
	if f.PlanetID == engine.None {
		f.PlanetID = m.PlanetAt(f.X, f.Y)
	}
	here.X, here.Y = f.X, f.Y
	kind := uint16(engine.WaypointPlanet)
	if f.PlanetID == engine.None {
		kind = engine.WaypointSpace
	}
	setTarget(here, kind, f.PlanetID)
	if !m.enoughFuel {
		return
	}
	// Rounding must not leave it without the fuel for the rest.
	if needed := m.fuelNeeded(f, engine.WarpOfLeg, engine.DistanceOfLeg); int32(f.Fuel) < needed {
		f.Fuel = uint32(min(needed, m.FleetFuelCapacity(f)))
	}
}

// travel moves a fleet through space. One that follows another waits for it: it moves in the later passes, a
// fifth of its way at a time until the other one has made its move. stops: there is nothing more to do for it.
func (m *moves) travel(f *engine.Fleet, pass int, goal *engine.Waypoint) (arrives, stops bool) {
	const roundUp = 0.99999 // distance_round_up of the rules
	leader := f.Next        // in the first pass this is something else
	if pass > 0 && goal.Flags&engine.WaypointKeepsPlace == 0 {
		goal.X, goal.Y = leader.X, leader.Y
	}
	start, target := engine.Point{X: f.X, Y: f.Y}, engine.Point{X: goal.X, Y: goal.Y}
	year := int32(goal.Warp()) * int32(goal.Warp())
	reach, radiates := m.FleetRange(f, 0, engine.WarpOfLeg)
	m.radiates = radiates
	m.enoughFuel = int32(f.Fuel) >= m.fuelNeeded(f, engine.WarpOfLeg, engine.DistanceOfLeg)
	if m.enoughFuel && year >= reach {
		reach = year
	}
	move := year
	if pass == 0 {
		m.travelKillsColonists(f)
		if goal.Warp() == 10 && !m.survivesWarp10(f) {
			return false, true
		}
		if goal.TargetKind() == engine.WaypointFleet {
			if f.Next = m.FleetByID(goal.TargetID); f.Next != nil {
				m.allDone = false
				f.Flags &^= engine.FleetHandled
				f.ChaseLeft, f.ChaseDone, f.ChaseFuel = uint16(year), 0, 0
				return false, true
			}
		}
	} else {
		left := int16(f.ChaseLeft)
		fifth := int16(int32(left)+int32(f.ChaseDone)+4) / 5
		if leader.Flags&engine.FleetHandled != 0 || fifth > left {
			fifth = left
		}
		move = int32(fifth)
		reach = max(reach-int32(int16(f.ChaseDone)), 0)
	}
	distance := engine.DistanceBetween(start.X, start.Y, target.X, target.Y)
	move = min(move, int32(engine.WholeDistance(distance)))
	used := int32(1)
	if move > reach {
		f.Fuel, move = 0, reach
	} else {
		before := int32(0)
		if pass > 0 { // the fuel is worked out for the whole way again
			f.Fuel += f.ChaseFuel
			before = int32(int16(f.ChaseDone))
		}
		used = m.fuelNeeded(f, engine.WarpOfLeg, move+before)
		if pass > 0 {
			f.ChaseFuel = uint32(used)
		}
		f.Fuel = uint32(max(int32(f.Fuel)-used, 0))
	}
	far, up := engine.F80FromFloat64(distance), engine.F80FromFloat64(roundUp)
	outOfFuel := f.Fuel == 0 && used > 0 && !m.enoughFuel && (reach == 0 || !far.Less(engine.F80FromInt32(move).Add(up)))
	if outOfFuel {
		m.slowDown(f, goal)
	}
	if reach == 0 {
		return false, true
	}
	f.Flags &^= engine.FleetStayed
	noteHeading(f, int16(target.X-start.X), int16(target.Y-start.Y), uint8(goal.Warp()))
	toGo := far.Sub(up).Ftol()
	hitAt, hit := m.hitsMinefield(f, int16(min(toGo, move)))
	if hit {
		f.ChaseLeft = 0
		if f.Flags&engine.FleetEmpty != 0 {
			return false, true
		}
		if int32(hitAt) < toGo {
			move = int32(hitAt)
		}
	} else if !outOfFuel {
		m.scoopFuel(f, int(goal.Warp()), min(toGo, move))
	}
	if toGo < move || toGo <= 0 {
		return true, false
	}
	part := engine.F80FromInt32(move).Div(far).Float64()
	at := engine.StepToward(start, target, engine.F80FromFloat64(part))
	f.X, f.Y, f.PlanetID = at.X, at.Y, engine.None
	if pass > 0 && int16(f.ChaseLeft) > 0 {
		f.ChaseDone += uint16(move)
		f.ChaseLeft -= uint16(move)
		if int16(f.ChaseLeft) > 0 && !outOfFuel {
			m.allDone = false
			f.Flags &^= engine.FleetHandled
		}
	}
	return false, false
}

// travelKillsColonists: three percent of the colonists of an alternate reality race die in space in a year.
func (y *year) travelKillsColonists(f *engine.Fleet) {
	const safe = 10
	colonists := int32(f.Cargo[engine.CargoColonists])
	if colonists <= safe || !y.Players[f.Owner].LivesInStarbases() {
		return
	}
	if dead := (colonists + safe + 1) * 3 / 100; dead > 0 {
		f.Cargo[engine.CargoColonists] -= uint32(dead)
		y.tellFleetOwner(f, msgKilledByWarp, uint16(dead), uint16(dead>>16), f.ID)
	}
}

// loseShips takes ships away from a fleet, with their part of the damage, the fuel and the cargo. left is the
// fleet with the ships that remain.
func (y *year) loseShips(f, left *engine.Fleet, lost [engine.ShipDesignsPerPlayer]uint16) {
	gone := engine.Fleet{Owner: f.Owner, Flags: engine.FleetEmpty, Version: engine.CurrentRecordVersion, ShipCount: lost}
	y.ShareOutDamageAndCargo(left, &gone)
	*f = *left
}

// survivesWarp10: one ship in ten is lost, but not those with an engine made for it. It is false when the
// whole fleet is lost.
func (y *year) survivesWarp10(f *engine.Fleet) bool {
	left, lost := *f, [engine.ShipDesignsPerPlayer]uint16{}
	count, all := uint16(0), true
	for slot := range left.ShipCount {
		switch y.ShipDesigns[f.Owner][slot].Slots[0].Item {
		case engineInterspace10, engineEnigmaPulsar, engineTransStar10, engineMizerScoop, engineGalaxyScoop:
		default:
			for range f.ShipCount[slot] {
				if y.Random.Below(10) == 0 {
					count++
					left.ShipCount[slot]--
					lost[slot]++
				}
			}
		}
		if left.Ships(slot) > 0 {
			all = false
		}
	}
	switch {
	case all:
		f.Flags |= engine.FleetEmpty
		y.tellFleetOwner(f, msgFleetLostAtWarp10, f.ID)
		return false
	case int16(count) > 0:
		y.loseShips(f, &left, lost)
		if count == 1 {
			y.tellFleetOwner(f, msgOneShipLostAtWarp10, f.ID)
		} else {
			y.tellFleetOwner(f, msgShipsLostAtWarp10, count, f.ID)
		}
	}
	return true
}

// slowDown: a fleet without fuel goes on at the fastest warp that takes none.
func (m *moves) slowDown(f *engine.Fleet, goal *engine.Waypoint) {
	warp := 1
	for m.fuelNeeded(f, warp, engine.DistanceOfLeg) == 0 && warp < 10 {
		warp++
	}
	if warp--; warp > 0 {
		goal.SetWarp(uint16(warp))
		m.tellFleetOwner(f, msgSlower, f.ID, uint16(warp))
	} else {
		m.tellFleetOwner(f, msgNoFuel, f.ID)
	}
}

func noteHeading(f *engine.Fleet, dx, dy int16, warp uint8) {
	const middle = engine.FleetHeadingBias
	if dx == 0 && dy == 0 {
		return
	}
	for engine.Abs16(dx) > middle || engine.Abs16(dy) > middle {
		dx, dy = dx/2, dy/2
	}
	f.Heading = [2]uint8{uint8(dx + middle), uint8(dy + middle)}
	f.LastMove = f.LastMove&0xe0 | engine.LastMoveHeadingKnown | warp
}

func (y *year) scoopFuel(f *engine.Fleet, warp int, distance int32) {
	const mostShown = 32500
	room := y.FleetFuelCapacity(f) - int32(f.Fuel)
	if room <= 0 {
		return
	}
	if made := y.ScoopedFuel(f, warp, distance); made > 0 {
		f.Fuel += uint32(min(made, room))
		y.tellFleetOwner(f, msgScoopsMadeFuel, f.ID, uint16(min(made, mostShown)))
	}
}

// radiationKills: engines that radiate kill colonists, unless the race likes radiation of 85 and more.
func (y *year) radiationKills(f *engine.Fleet) {
	const radiation, tolerable = 2, 85
	race := &y.Players[f.Owner]
	sum := int32(race.EnvHigh[radiation]) + int32(race.EnvLow[radiation])
	if sum >= 2*tolerable || race.EnvHigh[radiation] == -1 {
		return
	}
	colonists, percent := int32(f.Cargo[engine.CargoColonists]), (tolerable+1-sum/2)>>1
	dead := min(max(colonists*percent/100, 1), colonists)
	y.tellFleetOwner(f, msgRadiation, uint16(dead), f.ID)
	f.Cargo[engine.CargoColonists] -= uint32(dead)
}

// goThroughWormhole: a fleet that is at the wormhole it was sent to comes out at the other end.
func (y *year) goThroughWormhole(f *engine.Fleet, goal *engine.Waypoint) {
	if f.X != goal.X || f.Y != goal.Y || goal.TargetKind() != engine.WaypointMapObject {
		return
	}
	hole := y.MapObjectByID(goal.TargetID)
	if hole == nil || hole.Kind() != engine.KindWormhole {
		return
	}
	other := y.MapObjectByID(*hole.WormholePartner())
	y.freezeWaypointsAt(f)
	*hole.TraversedMask() |= playerBit(f.Owner)
	*other.TraversedMask() |= playerBit(f.Owner)
	*other.SeenMask() |= playerBit(f.Owner)
	f.X, f.Y = other.X, other.Y
	goal.X, goal.Y = other.X, other.Y
}

// freezeWaypointsAt: a fleet jumps, and the fleets of other players that follow it go on to where it was.
func (y *year) freezeWaypointsAt(f *engine.Fleet) {
	for _, other := range y.Fleets {
		if other.Owner == f.Owner {
			continue
		}
		for k := 1; k < len(other.Waypoints); k++ {
			if w := &other.Waypoints[k]; w.TargetKind() == engine.WaypointFleet && w.TargetID == f.ID {
				w.Flags |= engine.WaypointKeepsPlace
				w.X, w.Y = f.X, f.Y
			}
		}
	}
}

// updateFleetWaypoints takes the waypoints away that were reached, and tells the owners of fleets without
// orders (update_fleet_waypoints).
func (y *year) updateFleetWaypoints() {
	for _, f := range y.Fleets {
		if len(f.Waypoints) <= 1 {
			continue
		}
		if f.Flags&fleetFollows != 0 {
			f.RemoveWaypoint(1, false)
			y.tellFleetOwner(f, msgFollowed, f.ID)
			continue
		}
		y.followFleets(f)
		here, next := &f.Waypoints[0], f.Waypoints[1]
		if next.X != f.X || next.Y != f.Y {
			continue
		}
		*here = next
		atFleet := next.TargetKind() == engine.WaypointFleet
		if atFleet && next.Task() != engine.TaskTransport && next.Task() != engine.TaskMerge {
			if f.PlanetID == engine.None {
				setTarget(here, engine.WaypointSpace, 0)
			} else {
				setTarget(here, engine.WaypointPlanet, f.PlanetID)
			}
		}
		patrolChase := atFleet && next.Task() == engine.TaskPatrol
		f.RemoveWaypoint(1, !patrolChase && f.Flags&engine.FleetRepeatsOrders != 0)
		if len(f.Waypoints) == 1 && y.hasNoOrders(f) {
			y.tellFleetOwner(f, msgOrdersDone, f.ID)
		}
	}
}

// followFleets: the waypoints at a fleet move with it; when that fleet is gone they become places in space.
func (y *year) followFleets(f *engine.Fleet) {
	for k := 1; k < len(f.Waypoints); k++ {
		w := &f.Waypoints[k]
		if w.TargetKind() != engine.WaypointFleet {
			continue
		}
		if target := y.FleetByID(w.TargetID); target == nil {
			setTarget(w, engine.WaypointSpace, 0)
		} else if w.Flags&engine.WaypointKeepsPlace == 0 {
			w.X, w.Y = target.X, target.Y
		}
	}
}

// hasNoOrders: a fleet with only one waypoint left has done all it was told.
func (y *year) hasNoOrders(f *engine.Fleet) bool {
	switch f.Waypoints[0].Task() {
	case engine.TaskRoute:
		if f.PlanetID == engine.None {
			return true
		}
		p := y.PlanetByID(f.PlanetID)
		return p.Owner != f.Owner || p.RouteTarget&engine.TargetPlanetMask == 0
	case engine.TaskTransport, engine.TaskColonize, engine.TaskRemoteMining, engine.TaskScrap, engine.TaskLayMines, engine.TaskPatrol:
		return false
	}
	return true
}

// canRefuel: the fleet is at a starbase with a dock, of its owner or of a friend.
func (y *year) canRefuel(f *engine.Fleet) bool {
	if f.PlanetID == engine.None {
		return false
	}
	p := y.PlanetByID(f.PlanetID)
	if !p.HasStarbase() || p.Owner == engine.None || p.Owner != f.Owner && !y.isFriend(p.Owner, f.Owner) {
		return false
	}
	return y.Hull(y.StarbaseDesigns[p.Owner][p.StarbaseSlot()].Hull).Hold != 0
}

// isFriend tells whether a player regards another one as a friend.
func (y *year) isFriend(player, other uint16) bool {
	return y.Players[player].Relations[other] == engine.RelationFriend
}

// regenerateFleetFuel fills the tanks of the fleets at friendly starbases; the others get what their ships
// make (step 11, regenerate_fleet_fuel).
func (y *year) regenerateFleetFuel() {
	for _, f := range y.Fleets {
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		if y.canRefuel(f) {
			f.Fuel = uint32(y.FleetFuelCapacity(f))
		} else if made := y.GeneratedFuel(f); made != 0 {
			f.Fuel = uint32(min(int32(f.Fuel)+made, y.FleetFuelCapacity(f)))
		}
	}
}
