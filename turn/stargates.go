package turn

import "github.com/recompgames/stars-recomp-go/engine"

const (
	msgNoGateHere           = 222
	msgNoGateThere          = 226
	msgGateTooFar           = 227
	msgGateTooHeavy         = 228
	msgGateThereForeign     = 229
	msgGateHereForeign      = 230
	msgNeverArrived         = 231
	msgGateFewLost          = 232
	msgGateSomeLost         = 233
	msgGateManyLost         = 234
	msgGateUnbelievableLoss = 235
	msgMineralsUnloaded     = 236
	msgColonistsUnloaded    = 237
	msgBothUnloaded         = 238
	msgNoPlanetThere        = 327
	msgHasColonists         = 350

	namesPlanet = 0xffff // in a place for a message: the other word is a planet id
)

// entersStargate: a fleet jumps from the stargate of the planet where it is, or with jump gates of its own.
// When it cannot, a message says why.
func (y *year) entersStargate(f *engine.Fleet, here, goal *engine.Waypoint) bool {
	placeX, placeY := here.X, here.Y
	var start *engine.Planet
	if here.TargetKind() == engine.WaypointPlanet {
		placeX, placeY = namesPlanet, here.TargetID
		start = y.PlanetByID(here.TargetID)
	}
	gateHere := y.PlanetStargate(start)
	ownGates := gateHere == engine.NoStargate
	if ownGates && !y.HasJumpGates(f) {
		y.tellFleetOwner(f, msgNoGateHere, f.ID, placeX, placeY)
		return false
	}
	if !ownGates && start.Owner != f.Owner && !y.isFriend(start.Owner, f.Owner) {
		y.tellFleetOwner(f, msgGateHereForeign, f.ID, start.ID, start.ID)
		return false
	}
	goalID := y.goalPlanet(goal)
	if goalID == engine.None {
		y.tellFleetOwner(f, msgNoPlanetThere, f.ID, goal.X, goal.Y)
		return false
	}
	planet := y.PlanetByID(goalID)
	gateThere := y.PlanetStargate(planet)
	if gateThere == engine.NoStargate {
		y.tellFleetOwner(f, msgNoGateThere, f.ID, planet.ID, namesPlanet, goalID)
		return false
	}
	if planet.Owner != f.Owner && !y.isFriend(planet.Owner, f.Owner) {
		y.tellFleetOwner(f, msgGateThereForeign, f.ID, planet.ID, planet.ID, planet.ID)
		return false
	}
	if !ownGates && y.Players[f.Owner].PrimaryTrait() != engine.TraitInterstellarTraveler {
		if int32(f.Cargo[engine.CargoColonists]) > 0 && start.Owner != f.Owner {
			y.tellFleetOwner(f, msgHasColonists, f.ID, start.ID)
			return false
		}
		y.unloadAtStargate(f, start)
	}
	if ownGates {
		gateHere = gateThere
	}
	distance := engine.F80FromFloat64(engine.DistanceBetween(here.X, here.Y, goal.X, goal.Y)).Ftol()
	if !y.jump(f, gateHere, gateThere, int16(distance), goalID) {
		return false
	}
	f.Flags &^= engine.FleetStayed
	y.freezeWaypointsAt(f)
	return true
}

// goalPlanet is the planet that a waypoint aims at, or the one at its place.
func (y *year) goalPlanet(w *engine.Waypoint) uint16 {
	if w.TargetKind() == engine.WaypointPlanet {
		return w.TargetID
	}
	return y.PlanetAt(w.X, w.Y)
}

// unloadAtStargate moves the cargo of a fleet to the planet, because it cannot go through the stargate.
func (y *year) unloadAtStargate(f *engine.Fleet, p *engine.Planet) {
	colonists := f.Cargo[engine.CargoColonists]
	minerals := f.Cargo[0] + f.Cargo[1] + f.Cargo[2]
	for kind := range f.Cargo {
		p.SurfaceCargo[kind] += f.Cargo[kind]
		f.Cargo[kind] = 0
	}
	tell := func(player, subject uint16) {
		switch {
		case colonists != 0 && minerals != 0:
			y.send(player, msgBothUnloaded, subject, f.ID, uint16(colonists), uint16(colonists>>16), uint16(minerals), uint16(minerals>>16), p.ID)
		case colonists != 0:
			y.send(player, msgColonistsUnloaded, subject, f.ID, uint16(colonists), uint16(colonists>>16), p.ID)
		case minerals != 0:
			y.send(player, msgMineralsUnloaded, subject, f.ID, uint16(minerals), uint16(minerals>>16), p.ID)
		}
	}
	tell(f.Owner, f.ID|aboutTheFleet)
	if p.Owner != f.Owner {
		tell(p.Owner, p.ID)
	}
}

// jump: ships are damaged or lost when the distance or their mass is more than the gates are made for. It is
// false when the fleet stays where it is or is lost (apply_stargate_losses).
func (y *year) jump(f *engine.Fleet, from, to uint16, distance int16, destination uint16) bool {
	arriving := *f
	tell := func(message uint16, values ...uint16) {
		y.tellFleetOwner(f, message, append([]uint16{f.ID, f.PlanetID, destination}, values...)...)
	}
	var losses [engine.ShipDesignsPerPlayer]int16
	designs, ships := 0, int32(0)
	for slot := range f.ShipCount {
		if f.ShipCount[slot] == 0 {
			continue
		}
		designs++
		ships += int32(f.Ships(slot))
		loss, result := y.StargateLoss(from, to, distance, int16(y.ShipDesigns[f.Owner][slot].Mass))
		losses[slot] = loss
		switch result {
		case engine.GateTooFar:
			tell(msgGateTooFar)
			return false
		case engine.GateTooHeavy:
			tell(msgGateTooHeavy, uint16(slot))
			return false
		case engine.GateAllLost:
			designs--
		default:
			arriving.Flags |= engine.FleetHurt
		}
	}
	var lost [engine.ShipDesignsPerPlayer]uint16
	lostShips := int32(0)
	if designs != 0 {
		for slot, loss := range losses {
			if f.ShipCount[slot] == 0 || loss == 0 {
				continue
			}
			if loss == 100 {
				arriving.ShipCount[slot], arriving.Damage[slot] = 0, 0
			} else {
				y.damageJumpers(&arriving, slot, loss)
			}
			// QUIRK: a design that is lost for certain is taken off a second time, so with one such design and
			// one other the whole fleet is lost.
			if arriving.ShipCount[slot] == 0 {
				designs--
			}
			lost[slot] = f.ShipCount[slot] - arriving.ShipCount[slot]
			lostShips += int32(f.Ships(slot)) - int32(arriving.Ships(slot))
		}
	}
	if designs == 0 {
		f.Flags |= engine.FleetEmpty
		tell(msgNeverArrived)
		return false
	}
	if lostShips == 0 {
		*f = arriving
		return true
	}
	message := uint16(msgGateSomeLost)
	switch {
	case lostShips>>16 != 0:
		message = msgGateUnbelievableLoss
	case ships/4 > lostShips:
		message = msgGateFewLost
	case ships/2 < lostShips:
		message = msgGateManyLost
	}
	tell(message, uint16(lostShips), uint16(lostShips>>16))
	y.loseShips(f, &arriving, lost)
	return true
}

func atLeast1(v int32) int32 {
	if v == 0 {
		return 1
	}
	return v
}

// damageJumpers: every ship of a design is lost with a chance of a third of the percentage, but never with the
// interstellar travelers. What the others take can finish those that were damaged before.
func (y *year) damageJumpers(f *engine.Fleet, slot int, percent int16) {
	const unit = 500
	strength := int32(int16(y.ShipDesigns[f.Owner][slot].Strength))
	damage, ships := f.Damage[slot], f.Ships(slot)
	old := damage >> engine.FleetDamageShift
	left, damaged := ships, int16(0)
	if damage != 0 {
		damaged = int16(atLeast1(int32(damage&engine.FleetDamagePercentMask) * int32(ships) / 100))
	}
	chance := percent / 3
	if y.Players[f.Owner].PrimaryTrait() == engine.TraitInterstellarTraveler {
		chance = 0
	}
	if chance != 0 {
		for range ships {
			if int16(y.Random.Below(100)) >= chance {
				continue
			}
			left--
			if damaged != 0 && y.Random.Below(unit) < old {
				damaged--
			}
		}
	}
	if left != 0 {
		had := int16(0)
		if damage != 0 {
			had = int16(atLeast1(int32(int16(int32(old) * strength / unit))))
		}
		takes := int16(atLeast1(int32(int16(int32(percent) * strength / 100))))
		if damaged != 0 && int32(takes+had) >= strength {
			left -= damaged
		}
		if left != 0 {
			each := engine.Idiv32(int32(takes)*int32(left)+int32(had)*int32(damaged), int32(left))
			share := uint16(atLeast1(int32(uint16(engine.Idiv32(each*unit, strength)))))
			f.Damage[slot] = share<<engine.FleetDamageShift | 100 // now all of them are damaged
		}
	}
	f.ShipCount[slot] = uint16(left)
	if left == 0 {
		f.Damage[slot] = 0
	}
}
