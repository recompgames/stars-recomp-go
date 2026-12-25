package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	msgLoaded   = 43 // these two have a form for colonists behind them
	msgUnloaded = 45

	cargoKinds = engine.CargoFuel + 1
)

// Places in messages: the first word is one of these and the second an id, or they are x and y.
const (
	placeIsObject = 0xfffe
	placeIsID     = 0xffff // of a planet, or of a fleet with aboutTheFleet
)

// transport is a transport order that is carried out.
type transport struct {
	*placeOrders
	f       *engine.Fleet
	w       engine.Waypoint // a copy of the first waypoint; it is given back when the order is to go on
	loads   bool            // the even phases load, the odd ones unload
	rights  bool            // it may take cargo from the target
	target  *engine.Fleet
	object  *engine.MapObject
	place   [2]uint16 // of the target, for messages
	planet  planetHelp
	pass    int  // 1: minerals wait as dunnage for the second pass, 2: that pass
	dunnage bool // there is a fuel dunnage order

	satisfied bool // every order is done
	waitsDone bool // no "wait for percent" is unmet
}

// planetHelp: when the target is a fleet at a planet, the cargo can be that of the planet.
type planetHelp int

const (
	noHelp     planetHelp = iota
	minedByIt             // the target mines the planet
	minerFound            // the order aims at the planet without owner, and an own fleet that mines there stands in for it
	planetOnly            // the target cannot hold cargo: the own planet takes its place
)

// transport carries out a transport order (carry_out_transport).
func (o *placeOrders) transport(f *engine.Fleet) {
	t := &transport{placeOrders: o, f: f, w: f.Waypoints[0], loads: o.phase%2 == 0, satisfied: true, waitsDone: true}
	if f.PlanetID != engine.None {
		o.here = o.Planets[f.PlanetID]
	}
	if !t.findTarget() {
		o.finishOrder(f)
		return
	}
	for again := true; again; {
		for k := range cargoKinds {
			if t.slot(k) {
				o.finishOrder(f)
				return
			}
		}
		if t.dunnage && t.loads && t.pass != 1 && t.giveSurplusFuel() && t.satisfied && t.waitsDone {
			t.w.Orders[engine.CargoFuel] = 0
		}
		if !t.waitsDone && t.room(0) > 0 {
			t.satisfied = false
		}
		if again = t.satisfied && t.pass == 1 && (t.room(0) > 0 || t.dunnage); again {
			t.pass = 2
		}
	}
	if t.satisfied && t.loads {
		o.finishOrder(f)
		return
	}
	if t.planet == minerFound {
		setTarget(&t.w, engine.WaypointPlanet, o.here.ID)
	}
	f.Waypoints[0] = t.w
}

// findTarget finds what the order moves cargo to and from. It is false when the order is over.
//
// QUIRK: the original has messages about cargo that is stolen from other players, but no scanner ever gives the
// right to do it here.
func (t *transport) findTarget() bool {
	const notCargo = 286
	f := t.f
	t.place = [2]uint16{placeIsID, t.w.TargetID}
	switch t.w.TargetKind() {
	case engine.WaypointPlanet:
		t.rights = f.Owner == t.here.Owner
		if t.here.Owner != engine.None {
			break
		}
		n := slices.IndexFunc(t.Fleets, func(other *engine.Fleet) bool {
			return other != f && other.Flags&(engine.FleetEmpty|engine.FleetStayed) == engine.FleetStayed && other.Owner == f.Owner &&
				other.PlanetID == f.PlanetID && t.FleetMiningRate(other) > 0
		})
		if n >= 0 {
			t.target, t.planet, t.rights = t.Fleets[n], minerFound, true
			setTarget(&t.w, engine.WaypointFleet, t.target.ID)
			t.place[1] = t.target.ID | aboutTheFleet
		}
	case engine.WaypointFleet:
		if t.target = t.FleetByID(t.w.TargetID); t.target == nil {
			return false // the original goes astray
		}
		t.place[1] |= aboutTheFleet
		t.rights = t.target.Owner == f.Owner
		if !t.rights || t.target.Flags&engine.FleetStayed == 0 || f.PlanetID == engine.None {
			break
		}
		ownPlanet := t.here.Owner == f.Owner
		if (ownPlanet || t.here.Owner == engine.None) && t.FleetMiningRate(t.target) > 0 {
			t.planet = minedByIt
		} else if ownPlanet && t.FleetCargoCapacity(t.target) == 0 {
			t.planet = planetOnly
		}
	case engine.WaypointSpace:
		t.place, t.rights = [2]uint16{t.w.X, t.w.Y}, true
	case engine.WaypointMapObject:
		t.place[0], t.rights = placeIsObject, true
		if t.object = t.MapObjectByID(t.w.TargetID); t.object == nil {
			return false
		}
		if t.object.Kind() != engine.KindPacket {
			t.tellFleetOwner(f, notCargo, f.ID, t.object.IDKind>>13)
			return false
		}
	}
	return true
}

// tellMoved is a message about an amount of cargo and a place.
func (t *transport) tellMoved(message uint16, amount int32, k int, place ...uint16) {
	if k == engine.CargoColonists {
		message++
	}
	t.tellFleetOwner(t.f, message, append([]uint16{t.f.ID, uint16(amount), uint16(uint32(amount) >> 16), uint16(k)}, place...)...)
}

func cargoOf(f *engine.Fleet, k int) int32 {
	if k == engine.CargoFuel {
		return int32(f.Fuel)
	}
	return int32(f.Cargo[k])
}

// room is what fits into the fleet: fuel, or any other cargo.
func (t *transport) room(k int) int32 {
	if k == engine.CargoFuel {
		return t.FleetFuelCapacity(t.f) - int32(t.f.Fuel)
	}
	return t.FleetCargoCapacity(t.f) - int32(t.f.Cargo[0]+t.f.Cargo[1]+t.f.Cargo[2]+t.f.Cargo[3])
}

// changeCargo changes the cargo of a thing as far as it can give or take, and answers with the change
// (change_cargo). QUIRK: for a change of 0 the answer is what the thing has, and the callers do not know it.
func (y *year) changeCargo(kind, id uint16, k int, change int32) int32 {
	switch kind {
	case engine.ObjectFleet:
		if f := y.FleetByID(id); f != nil && change != 0 {
			return y.ChangeCargo(f, k, change)
		} else if f != nil {
			return cargoOf(f, k)
		}
	case engine.ObjectPlanet:
		if k == engine.CargoFuel {
			return 0
		}
		if change != 0 {
			return y.Planets[id].ChangeCargo(k, change)
		}
		return int32(y.Planets[id].SurfaceCargo[k])
	case engine.ObjectMapObject:
		m := y.MapObjectByID(id)
		if change != 0 {
			return m.ChangeCargo(k, change)
		}
		return int32(m.Mineral(k))
	case engine.ObjectSpace:
		if k != engine.CargoFuel {
			return max(change, 0)
		}
	}
	return 0
}

func (t *transport) changeTarget(k int, change int32) int32 {
	return t.changeCargo(t.w.TargetKind()>>8, t.w.TargetID, k, change)
}
func (t *transport) changeOwn(k int, change int32) int32 {
	return t.changeCargo(engine.ObjectFleet, t.f.ID, k, change)
}

// available is what the target has of a cargo.
func (t *transport) available(k int) int32 {
	switch kind := t.w.TargetKind(); {
	case kind == engine.WaypointMapObject && k < engine.Minerals:
		return int32(t.object.Mineral(k))
	case kind == engine.WaypointFleet && (t.planet == noHelp || k == engine.CargoFuel):
		return cargoOf(t.target, k)
	case (kind == engine.WaypointFleet || kind == engine.WaypointPlanet) && k != engine.CargoFuel:
		return int32(t.here.SurfaceCargo[k])
	}
	return 0
}

// percentOfCapacity. QUIRK: the callers load so much, whatever is on board already.
func (t *transport) percentOfCapacity(k int, percent int32) int32 {
	const most = 2000000
	capacity := t.FleetCargoCapacity(t.f)
	if k == engine.CargoFuel {
		capacity = t.FleetFuelCapacity(t.f)
	}
	if capacity = min(capacity, most); capacity > 65535 {
		return percent * (capacity / 100)
	}
	return int32(uint32(percent) * uint32(capacity) / 100)
}

// slot carries out the order for one kind of cargo. It is true when the whole order is over.
func (t *transport) slot(k int) (over bool) {
	const notEnough = 289 // with a form for colonists behind it
	action, amount := t.w.Orders[k]>>engine.OrderActionShift, int32(t.w.Orders[k]&engine.OrderAmountMask)
	kind := t.w.TargetKind()
	if t.pass == 2 && action != engine.OrderLoadDunnage || k == engine.CargoFuel && kind != engine.WaypointFleet && kind != engine.WaypointSpace ||
		k >= engine.CargoColonists && kind == engine.WaypointMapObject {
		return false
	}
	available, carried := t.available(k), cargoOf(t.f, k)
	switch action {
	case engine.OrderLoadAll:
		return t.load(k, action, available, available)
	case engine.OrderUnloadAll:
		return t.unload(k, carried)
	case engine.OrderLoadExact:
		return t.load(k, action, amount, available)
	case engine.OrderUnloadExact:
		return t.unload(k, int32(min(uint32(carried), uint32(amount))))
	case engine.OrderFillToPercent, engine.OrderWaitForPercent:
		return t.load(k, action, t.percentOfCapacity(k, amount), available)
	case engine.OrderLoadDunnage:
		if k == engine.CargoFuel {
			t.dunnage = true
		} else if t.loads && t.pass < 2 {
			t.pass = 1
		} else if available != 0 {
			return t.load(k, action, available, available)
		}
	case engine.OrderSetAmount:
		lacks := amount - carried
		if lacks < 0 {
			return t.unload(k, -lacks)
		}
		if t.loads && available < lacks {
			t.satisfied = false
			if t.phase == phaseLast {
				message := uint16(notEnough)
				if k == engine.CargoColonists {
					message++
				}
				t.tellFleetOwner(t.f, message, t.f.ID, uint16(k), uint16(amount), 0, t.place[0], t.place[1])
			}
		}
		return t.load(k, action, lacks, available)
	case engine.OrderSetWaypoint:
		if tooMuch := available - amount; tooMuch >= 0 {
			return t.load(k, action, tooMuch, available)
		} else {
			return t.unload(k, min(carried, -tooMuch))
		}
	}
	return false
}

// load takes cargo from the target. It is true when the order is over: in the last phase it was refused.
func (t *transport) load(k int, action uint16, amount, available int32) (over bool) {
	const (
		loadedByRobots                                   = 125
		cannotLoadPlanet, cannotLoadFleet, cannotInSpace = 287, 288, 291
	)
	if !t.loads {
		return false
	}
	amount = min(amount, t.room(k))
	if !t.rights || t.w.TargetKind() == engine.WaypointSpace {
		if t.phase == phaseLast {
			message := uint16(cannotInSpace)
			switch t.w.TargetKind() {
			case engine.WaypointPlanet:
				message = cannotLoadPlanet
			case engine.WaypointFleet:
				message = cannotLoadFleet
			}
			t.tellFleetOwner(t.f, message, t.f.ID, uint16(k))
			return true
		}
		t.satisfied = false
		return false
	}
	if amount == 0 {
		if action == engine.OrderWaitForPercent {
			if k == engine.CargoFuel {
				t.satisfied = false
			} else {
				t.waitsDone = false
			}
		}
		return false
	}
	moved := min(available, amount)
	taken := t.changeTarget(k, -moved)
	if taken != 0 {
		if moved = t.changeOwn(k, -taken); moved != 0 {
			t.tellMoved(msgLoaded, moved, k, t.place[:]...)
		}
	}
	if shortfall := taken + amount; t.planet != noHelp && shortfall != 0 {
		if taken = t.changeCargo(engine.ObjectPlanet, t.here.ID, k, -shortfall); taken == 0 {
			moved = 0
		} else if moved = t.changeOwn(k, -taken); t.planet == planetOnly {
			t.tellMoved(msgLoaded, moved, k, t.place[0], t.here.ID)
		} else {
			t.tellFleetOwner(t.f, loadedByRobots, t.f.ID, uint16(moved), uint16(uint32(moved)>>16), uint16(k), t.target.ID, t.here.ID)
		}
	}
	if moved != amount && (action == engine.OrderWaitForPercent || action == engine.OrderFillToPercent) {
		t.satisfied = false
	}
	return false
}

// unload gives cargo to the target. It is true when the order is over: a message says why.
func (t *transport) unload(k int, amount int32) (over bool) {
	const uninhabited, crewRefuses, starbaseThere, toOtherPlayer, toSpace = 85, 86, 309, 341, 357
	if t.loads {
		return false
	}
	f, kind := t.f, t.w.TargetKind()
	refuse := func(message, value uint16) bool {
		t.tellFleetOwner(f, message, f.ID, value)
		return true
	}
	switch {
	case k == engine.CargoColonists && kind == engine.WaypointPlanet && f.Owner != t.here.Owner: // an invasion
		switch {
		case t.here.Owner == engine.None && t.here.Flags&planetWasOwned == 0:
			return refuse(uninhabited, t.here.ID)
		case t.Players[f.Owner].LivesInStarbases():
			return refuse(crewRefuses, t.here.ID)
		case t.here.HasStarbase():
			return refuse(starbaseThere, t.here.ID)
		}
		t.addLanding(f, t.here.ID, amount)
	case k == engine.CargoColonists && kind == engine.WaypointFleet && f.Owner != t.target.Owner:
		return refuse(toOtherPlayer, t.here.ID)
	case kind == engine.WaypointFleet && t.Players[t.target.Owner].Relations[f.Owner] == engine.RelationEnemy:
		amount = 0
	case k == engine.CargoColonists && kind == engine.WaypointSpace:
		return refuse(toSpace, 0)
	case amount == 0:
	case t.planet == planetOnly && k != engine.CargoFuel: // QUIRK: what the planet took is not looked at; it takes all
		t.tellMoved(msgUnloaded, t.changeCargo(engine.ObjectPlanet, t.here.ID, k, amount), k, t.place[0], t.here.ID)
	default:
		if amount = t.changeTarget(k, amount); amount > 0 {
			t.tellMoved(msgUnloaded, amount, k, t.place[:]...)
		}
	}
	if amount != 0 {
		t.changeOwn(k, -amount)
	}
	t.w.Orders[k] &= engine.OrderAmountMask // the order is used up
	return false
}

// giveSurplusFuel: a fuel dunnage order gives the target the fuel that the fleet does not need for its next leg.
// It is false when the fleet itself has not enough.
func (t *transport) giveSurplusFuel() bool {
	const waitsForFuel, tanksTooSmall, cannotLoadFuel = 60, 61, 294
	f, need := t.f, int32(0)
	if len(f.Waypoints) > 1 {
		need, _ = t.FuelNeeded(f, 0, engine.WarpOfLeg, engine.DistanceOfLeg)
	}
	excess := int32(f.Fuel) - need
	if excess < 0 {
		t.satisfied = false
		if t.phase == phaseLast && !t.rights {
			t.tellFleetOwner(f, cannotLoadFuel, f.ID, t.place[0], t.place[1])
		} else if t.phase == 2 {
			lacks := uint32(-excess)
			if capacity := t.FleetFuelCapacity(f); capacity < need {
				t.tellFleetOwner(f, tanksTooSmall, f.ID, uint16(capacity), uint16(capacity>>16), uint16(need), uint16(need>>16))
			} else {
				if t.planet == minerFound {
					t.place[1] = t.here.ID
				}
				t.tellFleetOwner(f, waitsForFuel, t.place[0], t.place[1], f.ID, uint16(lacks), uint16(lacks>>16))
			}
		}
		return false
	}
	if excess == 0 {
		return true
	}
	if given := t.changeTarget(engine.CargoFuel, excess); given != 0 {
		if moved := t.changeOwn(engine.CargoFuel, -given); moved > 0 {
			t.tellMoved(msgLoaded, moved, engine.CargoFuel, t.place[:]...)
		} else if moved < 0 {
			t.tellMoved(msgUnloaded, -moved, engine.CargoFuel, t.place[:]...)
		}
	}
	return true
}

// addLanding: colonists of a fleet land on a planet when all fleets have done their orders (add_landing).
func (y *year) addLanding(f *engine.Fleet, planet uint16, colonists int32) {
	if colonists <= 0 {
		return
	}
	n := slices.IndexFunc(y.Landings, func(l engine.Landing) bool { return l.Fleet == f.ID && l.Planet == planet })
	if n < 0 {
		if n = len(y.Landings); n >= mostLandings {
			return
		}
		y.Landings = append(y.Landings, engine.Landing{Fleet: f.ID, Owner: f.Owner, Planet: planet, Flags: engine.LandingMaySettle})
	}
	y.Landings[n].Colonists += colonists
}
