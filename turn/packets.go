package turn

import "github.com/recompgames/stars-recomp-go/engine"

// packetMoved in a packet's target: it has flown. In that of salvage: it is new and loses nothing this year.
const packetMoved = 1 << 14

// objectMoves is one walk over the map objects.
type objectMoves struct {
	*year
	after      bool
	any        bool   // a packet or a trader has moved
	turnedBack bool   // a trader has turned back
	crowding   uint16 // of the last place that was tried for a wormhole
}

// moveMapObjects: packets fly in both phases of the turn, traders in the first and wormholes in the second
// (steps 4 and 10, move_map_objects).
func (y *year) moveMapObjects(after bool) {
	w := &objectMoves{year: y, after: after}
	for n := 0; n < len(y.MapObjects); {
		m, gone := y.MapObjects[n], false
		switch kind := m.Kind(); {
		case kind == engine.KindWormhole && after:
			w.moveWormhole(m)
		case kind == engine.KindTrader && !after:
			gone = w.moveTrader(m)
		case kind == engine.KindPacket:
			gone = w.movePacket(m)
		}
		if gone {
			y.RemoveMapObject(m)
		} else {
			n++
		}
	}
	if w.any {
		y.retargetAllWaypoints()
	}
}

// flyTo moves an object on a straight line and tells whether it gets there; then it stays where it was.
func flyTo(m *engine.MapObject, target engine.Point, speed int16) (distance int16, arrives bool) {
	exact := engine.DistanceBetween(m.X, m.Y, target.X, target.Y)
	distance = int16(exact)
	if distance <= speed {
		return distance, true
	}
	place := engine.StepToward(engine.Point{X: m.X, Y: m.Y}, target, engine.F80FromInt32(int32(speed)).Div(engine.F80FromFloat64(exact)))
	if place == target {
		return distance, true
	}
	m.X, m.Y = place.X, place.Y
	return distance, false
}

func isSalvage(m *engine.MapObject) bool { return *m.PacketTarget()&engine.TargetWarpMask == 0 }

func packetWarp(m *engine.MapObject) int16 {
	return int16(*m.PacketTarget()&engine.TargetWarpMask>>engine.TargetWarpShift) + engine.TargetWarpBase
}

// movePacket tells whether the packet is gone. A new one flies half as far, in the second phase.
func (w *objectMoves) movePacket(m *engine.MapObject) bool {
	if isSalvage(m) || w.after && *m.PacketTarget()&packetMoved != 0 {
		return false
	}
	if m.Mineral(0) == 0 && m.Mineral(1) == 0 && m.Mineral(2) == 0 {
		return true
	}
	*m.PacketTarget() |= packetMoved
	w.any = true
	speed := packetWarp(m) * packetWarp(m)
	if w.after {
		speed /= 2
	}
	distance, arrives := flyTo(m, w.Positions[*m.PacketTarget()&engine.TargetPlanetMask], speed)
	if !arrives {
		return w.after && w.wearDownPacket(m, 50)
	}
	percent := max(min(engine.MulDiv(distance, 100, speed), 100), 0) // of a year
	if w.after {
		percent /= 2
	}
	if !w.wearDownPacket(m, percent) {
		w.packetArrives(m)
	}
	return true
}

// packetArrives: the mass drivers of the planet catch as much of a packet as the square of their warp is of
// that of its warp. A ninth of the rest lands too, but the rest does damage.
func (y *year) packetArrives(m *engine.MapObject) {
	const (
		all = 1000

		partlyCaughtHurt, partlyCaughtDefensesLost, hurt, defensesLost = 214, 215, 216, 217

		caughtAll, annihilated, harmless = 213, 218, 326
	)
	p := &y.Planets[*m.PacketTarget()&engine.TargetPlanetMask]
	sender := m.Owner()
	physics := y.Players[sender].PrimaryTrait() == engine.TraitPacketPhysics
	catcher, two := y.MassDriverWarp(p)
	if two != 0 {
		catcher++
	}
	if catcher > 0 && physics {
		y.StarbaseDesigns[p.Owner][p.StarbaseSlot()].SeenByPlayers |= 1 << sender
	}
	power, packetPower := catcher*catcher, packetWarp(m)*packetWarp(m)
	if p.Owner != engine.None && y.Players[p.Owner].PrimaryTrait() == engine.TraitInterstellarTraveler {
		power /= 2
	}
	caught, resistance := int16(0), catcher // QUIRK: the warp, but its square when a part is caught
	if packetPower <= power {
		caught = all
	} else if catcher > 0 {
		resistance = power
		caught = int16(int32(power) * all / int32(packetPower))
	}
	var missed [engine.Minerals]int16
	for kind := range missed {
		missed[kind] = int16(int32(m.Mineral(kind)) * int32(all-caught) / all)
	}
	landing, size := (all-caught)/9+caught, int32(0)
	for kind := range engine.Minerals {
		amount := int32(max(m.Mineral(kind), 0))
		size += amount
		p.SurfaceCargo[kind] += uint32(amount * int32(landing) / all)
	}
	sizeLow, sizeHigh := uint16(size), uint16(size>>16)
	if caught != all {
		if physics {
			y.packetTerraforms(p, sender, &missed)
		}
		if p.Owner == engine.None {
			return
		}
		damage := int32(packetPower-resistance) * size / 160
		leaks, _ := y.PlanetDefenseLeaks(p)
		kills := engine.F80FromFloat32(leaks).Mul(engine.F80FromInt32(damage)).Ftol() // thousandths of what is there
		if kills != 0 && !y.Players[p.Owner].LivesInStarbases() {
			colonists := int32(p.SurfaceCargo[engine.CargoColonists])
			dead := max(colonists*kills/all, kills)
			if colonists <= dead || dead < 0 {
				y.tellOwner(p, annihilated, sender)
				abandonPlanet(y.Game, p)
				return
			}
			defenses := int32(p.Defenses())
			destroyed := defenses * kills / all
			if destroyed == 0 && defenses != 0 && int32(y.Random.Below(20)) < kills {
				destroyed = 1
			}
			destroyed = min(max(destroyed, kills/20), defenses)
			message := uint16(hurt)
			switch {
			case destroyed != 0 && resistance != 0:
				message = partlyCaughtDefensesLost
			case destroyed != 0:
				message = defensesLost
			case resistance != 0:
				message = partlyCaughtHurt
			}
			y.send(p.Owner, message, p.ID, p.ID, sizeLow, sizeHigh, sender, uint16(dead), uint16(destroyed))
			p.SetDefenses(uint16(defenses - destroyed))
			p.SurfaceCargo[engine.CargoColonists] -= uint32(dead)
			return
		}
	}
	message := uint16(harmless)
	if resistance > 0 {
		message = caughtAll
	}
	y.send(p.Owner, message, p.ID, p.ID, sender, sizeLow, sizeHigh)
}

// packetTerraforms: what is not caught of the packets of a packet physics race terraforms. Each 100 kT of a
// mineral may change its axis of the environment by a point, and some of these points also for ever.
func (y *year) packetTerraforms(p *engine.Planet, sender uint16, missed *[engine.Minerals]int16) {
	const forEver, now = 305, 307
	race := &y.Players[sender]
	for axis, left := range missed {
		steps, lasting := int16(0), int16(0)
		for ; left > 0; left -= 100 {
			if min(left, 100) <= int16(y.Random.Below(200)) {
				continue
			}
			steps++
			if y.Random.Below(10) == 0 {
				lasting++
			}
		}
		original, immune := int16(int8(p.EnvOriginal[axis])), race.EnvLow[axis] < 0
		if lasting > 0 {
			shift, ideal := int16(0), int16(race.EnvCenter[axis])
			switch {
			case immune:
				shift = towardsExtreme(original, original, lasting)
			case original < ideal:
				shift = min(lasting, ideal-original)
			default:
				shift = max(-lasting, ideal-original)
			}
			if shift != 0 {
				y.environmentMessage(forEver, sender, p, shift > 0, axis, uint16(engine.Abs16(shift)))
				p.EnvOriginal[axis] += uint8(shift)
			}
		}
		if steps == 0 {
			continue
		}
		lowest, highest, possible := y.TerraformLimits(p, sender, true)
		if !possible {
			continue
		}
		value, shift := int16(int8(p.EnvCurrent[axis])), int16(0)
		switch {
		case immune:
			shift = towardsExtreme(int16(int8(p.EnvOriginal[axis])), value, steps/2)
		case lowest[axis] != -1:
			shift = -min(value-lowest[axis], steps)
		case highest[axis] != -1:
			shift = min(highest[axis]-value, steps)
		}
		if shift != 0 {
			p.EnvCurrent[axis] += uint8(shift)
			y.environmentMessage(now, sender, p, shift > 0, axis, uint16(int8(p.EnvCurrent[axis]))|uint16(axis)<<8)
		}
	}
}

// towardsExtreme: a race that is immune wants an extreme value, on the side of the middle where the original
// one is.
func towardsExtreme(original, value, steps int16) int16 {
	if original < 50 {
		return -min(value-1, steps)
	}
	return min(99-value, steps)
}

// environmentMessage tells the sender of a packet how it changed a planet.
// QUIRK: the next message is for the owner of the planet, but the sender gets that one too.
func (y *year) environmentMessage(id, sender uint16, p *engine.Planet, rises bool, axis int, value uint16) {
	up := uint16(0)
	if rises {
		up = 1
	}
	y.send(sender, id, p.ID, up, uint16(axis), p.ID, value)
	if p.Owner != engine.None && p.Owner != sender {
		y.send(sender, id+1, p.ID, up, uint16(axis), p.ID, value)
	}
}

// wearDownPacket: a packet that is faster than is safe for it loses 10, 25 or 50 percent of each mineral in a
// year and at least 10 kT, half of that for a packet physics race. It tells whether nothing is left.
func (y *year) wearDownPacket(m *engine.MapObject, percent int16) bool {
	rate, least := [4]int32{0, 10, 25, 50}[*m.PacketSize()>>engine.PacketOverWarpShift], uint16(10)
	if rate == 0 {
		return false
	}
	if y.Players[m.Owner()].PrimaryTrait() == engine.TraitPacketPhysics {
		rate, least = rate/2, 5
	}
	return loseMinerals(m, func(amount int16) int16 {
		return amount - min(int16(max(uint16(int32(amount)*rate*int32(percent)/10000), least)), amount)
	})
}

// wearDownSalvage: salvage loses a tenth of each mineral and at least 10 kT, but nothing in its first year.
func wearDownSalvage(m *engine.MapObject) bool {
	if *m.PacketTarget()&packetMoved != 0 {
		*m.PacketTarget() &^= packetMoved
		return false
	}
	return loseMinerals(m, func(amount int16) int16 { return max(amount-max(amount/10, 10), 0) })
}

// loseMinerals changes the minerals and the size of an object and tells whether nothing is left.
func loseMinerals(m *engine.MapObject, left func(amount int16) int16) bool {
	total := int32(0)
	for kind := range engine.Minerals {
		if amount := m.Mineral(kind); amount != 0 {
			m.SetMineral(kind, left(amount))
			total += int32(m.Mineral(kind))
		}
	}
	if total == 0 {
		return true
	}
	*m.PacketSize() = *m.PacketSize()&^engine.PacketSizeMask | uint16((total+9)/10)&engine.PacketSizeMask
	return false
}

// wearDownMapObjects: a year goes by for packets, salvage and minefields, and fields go off (step 7,
// wear_down_map_objects).
// QUIRK: the walk is as long as the table was at the start, so for each heap of salvage that a detonation
// leaves, the last object of the table is not visited.
func (y *year) wearDownMapObjects() {
	for _, f := range y.Fleets {
		f.Flags &^= fleetBlownUp
	}
	end := len(y.MapObjects)
	for n := 0; n < end; n++ {
		m, gone := y.MapObjects[n], false
		switch kind := m.Kind(); {
		case kind == engine.KindMinefield:
			gone = y.wearDownMinefield(m)
		case kind == engine.KindPacket && isSalvage(m):
			gone = wearDownSalvage(m)
		case kind == engine.KindPacket:
			gone = y.wearDownPacket(m, 100)
		}
		if gone {
			y.RemoveMapObject(m)
			n--
			end--
		}
	}
}
