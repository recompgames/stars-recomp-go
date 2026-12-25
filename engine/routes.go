package engine

// What a route costs, and the warp that a new leg of it gets.

// PlanetValueFor is the value of a planet for a player after the best terraforming that is possible now.
func (g *Game) PlanetValueFor(p *Planet, player uint16) int16 {
	race, better := &g.Players[player], *p
	lowest, highest, ok := g.TerraformLimits(p, player, true)
	if !ok {
		return PlanetValue(p, race)
	}
	for axis := range better.EnvCurrent {
		now, ideal, wanted := int16(int8(p.EnvCurrent[axis])), int16(race.EnvCenter[axis]), int16(-1)
		if race.EnvLow[axis] == -1 || ideal == now {
			continue
		}
		if ideal > now && highest[axis] > now {
			wanted = min(ideal, highest[axis])
		}
		if ideal < now && lowest[axis] != -1 && lowest[axis] < now {
			wanted = max(ideal, lowest[axis])
		}
		if wanted != -1 {
			better.EnvCurrent[axis] = uint8(wanted)
		}
	}
	return PlanetValue(&better, race)
}

// PlanetCapacityPercent is how full a planet is for a player, rounded, 999 at most.
func (g *Game) PlanetCapacityPercent(p *Planet, player uint16) int16 {
	const most = 999
	capacity := g.PlanetCapacity(p.ID, player)
	if capacity <= 0 {
		return 0
	}
	return int16(min(Idiv32(capacity/2+colonists(p)*100, capacity), most))
}

// WormholeInstability is 0 for a rock solid wormhole and 6 for one that is about to go.
func (m *MapObject) WormholeInstability() int16 {
	state := *m.WormholeState()
	return min(max(int16(state>>2&1023/5+state&3)-2, 0), 6)
}

// FleetCargoRoom is how much more cargo a fleet can take.
func (g *Game) FleetCargoRoom(f *Fleet) int32 {
	return g.FleetCargoCapacity(f) - int32(f.Cargo[0]+f.Cargo[1]+f.Cargo[2]+f.Cargo[3])
}

// madePerYear is the fuel that a fleet makes in a year at a warp.
// QUIRK: fuel transports are looked for among the designs of the player who looks, not of the fleet's owner.
func (g *Game) madePerYear(f *Fleet, warp int, player uint16) int32 {
	const byTransport = 200
	made := g.ScoopedFuel(f, warp, int32(warp*warp))
	for slot := range f.ShipCount {
		if hull := g.ShipDesigns[player][slot].Hull; f.Ships(slot) != 0 && (hull == hullFuelTanker || hull == hullSuperTank) {
			made += int32(f.Ships(slot)) * byTransport
		}
	}
	return made
}

// legFuel is the fuel for the way from a waypoint to the next. A way of more than a year is also worked out
// year by year, with the fuel that the fleet makes on it.
func (g *Game) legFuel(f *Fleet, leg int, player uint16) int32 {
	const roundUp, almostOne = 0.99999, 0.9999
	from, to := &f.Waypoints[leg], &f.Waypoints[leg+1]
	warp := int(to.Warp())
	if warp <= 0 || warp > 10 {
		return 0
	}
	length := F80FromFloat64(DistanceBetween(from.X, from.Y, to.X, to.Y)).Add(F80FromFloat64(roundUp))
	distance := int16(length.Ftol())
	time := F80FromInt32(1).Div(F80FromInt32(int32(warp * warp))).Mul(F80FromFloat64(length.Float64()))
	years := int32(int16(time.Add(F80FromFloat64(almostOne)).Ftol()))
	fuel, _ := g.FuelNeeded(f, leg, warp, DistanceOfLeg)
	if years <= 1 {
		return fuel
	}
	perYear := int32(warp * warp)
	yearFuel, _ := g.FuelNeeded(f, leg, warp, perYear)
	restFuel, _ := g.FuelNeeded(f, leg, warp, int32(int16(int32(distance)-(years-1)*perYear)))
	fuel = max(fuel, yearFuel*(years-1)+restFuel)
	made := g.madePerYear(f, warp, player)
	if made <= 0 {
		return fuel
	}
	if yearFuel > made {
		yearFuel += (yearFuel - made) * (years - 1)
	}
	return min(yearFuel, fuel)
}

// refuelsAt: the planet is one of the player's, and its starbase has a dock.
func (g *Game) refuelsAt(p *Planet, player uint16) bool {
	return p != nil && p.Owner == player && p.HasStarbase() && g.Hull(g.StarbaseDesigns[player][p.StarbaseSlot()].Hull).Hold != 0
}

// RouteFuel is the fuel that a fleet must have at the start to reach a waypoint, with stops at the starbases
// of player on the way.
func (g *Game) RouteFuel(f *Fleet, waypoint int, player uint16) int32 {
	since, most := int32(0), int32(0)
	for leg := range waypoint {
		since += g.legFuel(f, leg, player)
		most = max(most, since)
		if to := &f.Waypoints[leg+1]; to.TargetKind() == WaypointPlanet && g.refuelsAt(g.PlanetByID(to.TargetID), player) {
			since = 0
		}
	}
	return most
}

// Jump is what a jump through stargates does to a fleet: JumpUnknown, JumpNever, or JumpPossible with some of
// the two other bits.
type Jump int

const (
	JumpUnknown  Jump = -1
	JumpNever    Jump = 0
	JumpPossible Jump = 1
	JumpDanger   Jump = 2 // ships can be damaged or lost
	JumpUnload   Jump = 4 // the cargo cannot come along
)

// CheckJump tells whether a fleet can jump from one place to another. A fleet with jump gates needs no
// stargate at the start. What gates other players have is not known.
func (g *Game) CheckJump(f *Fleet, from, to Point) Jump {
	type end struct {
		isPlanet, own, deserted bool
		gate                    uint16
	}
	look := func(at Point) (e end) {
		e.gate = NoStargate
		id := g.PlanetAt(at.X, at.Y)
		e.isPlanet = id != None
		if p := g.PlanetByID(id); p != nil {
			e.own, e.deserted = p.Owner == f.Owner, p.Owner == None && p.Turn == g.Header.Turn
			if e.own {
				e.gate = g.PlanetStargate(p)
			}
		}
		return e
	}
	goal := look(to)
	if !goal.isPlanet || goal.deserted || goal.own && goal.gate == NoStargate {
		return JumpNever
	}
	start := look(from)
	if start.gate == NoStargate {
		if !g.HasJumpGates(f) {
			if !start.isPlanet || start.deserted || start.own {
				return JumpNever
			}
			return JumpUnknown
		}
		start.gate = goal.gate
	}
	if !goal.own {
		return JumpUnknown
	}
	result := JumpPossible
	if g.Players[f.Owner].PrimaryTrait() != TraitInterstellarTraveler && f.Cargo != [4]uint32{} {
		result |= JumpUnload
	}
	distance := int16(F80FromFloat64(DistanceBetween(from.X, from.Y, to.X, to.Y)).Ftol())
	for slot := range f.ShipCount {
		if f.ShipCount[slot] == 0 {
			continue
		}
		loss, answer := g.StargateLoss(start.gate, goal.gate, distance, int16(g.ShipDesigns[f.Owner][slot].Mass))
		if answer != GateArrives {
			return JumpNever
		}
		if loss > 0 {
			result |= JumpDanger
		}
	}
	return result
}

// fliesOneWay: the fleet does not come back: it colonizes, is scrapped, or carries a colony module.
func (g *Game) fliesOneWay(f *Fleet, w *Waypoint) bool {
	const lastColonyModule = 1
	if w.Task() == TaskColonize || w.Task() == TaskScrap {
		return true
	}
	for n := range f.ShipCount {
		d := &g.ShipDesigns[f.Owner][n]
		for _, slot := range d.Slots[:d.SlotCount] {
			if f.Ships(n) > 0 && slot.Category == PartsMechanical && slot.Item <= lastColonyModule {
				return true
			}
		}
	}
	return false
}

// OptimalWarp is the warp that leg number (from 1) of a fleet's route gets: as fast as the fuel allows, but no
// faster than its whole years need, and WarpStargate for a jump. The engines are those of the selected fleet,
// whatever fleet is given. For a computer player a fleet that comes back may use all its fuel too, but is held
// to the best warp of the engines, unless the leg ends at an own planet with another starbase than the smallest.
func (g *Game) OptimalWarp(f *Fleet, number int, selected *Fleet, player uint16, computer bool) int {
	const fastest = 9
	warp := g.BestWarp(selected, false)
	if number <= 0 {
		return warp
	}
	at, before := &f.Waypoints[number], &f.Waypoints[number-1]
	oneWay, limited := g.fliesOneWay(f, at), false
	if !oneWay && computer {
		oneWay, limited = true, true
	}
	if warp < fastest {
		p := g.PlanetByID(g.PlanetAt(at.X, at.Y))
		if !oneWay && (p == nil || p.Owner != None && p.Owner != player) {
			warp = g.fasterWarp(f, number, p, warp, player)
		} else {
			// QUIRK: whether the planet has a starbase at all is not asked
			if limited && p != nil && p.Owner == player && g.StarbaseDesigns[player][p.StarbaseSlot()].Hull != FirstStarbaseHull {
				limited = false
			}
			warp = g.warpForFuel(f, number, p, oneWay, warp, fastest, player)
		}
	}
	if limited {
		warp = min(warp, g.BestWarp(selected, true))
	}
	years := int16(2)
	if warp > 1 && at.TargetKind() != WaypointFleet {
		distance := int16(F80FromFloat64(DistanceBetween(at.X, at.Y, before.X, before.Y)).Ftol())
		yearsAt := func(warp int) int16 {
			perYear := int16(warp * warp)
			return Idiv16(int32(distance+perYear-1), perYear)
		}
		for years = yearsAt(warp); warp > 2 && yearsAt(warp-1) == years; {
			warp--
		}
	}
	if years > 1 && g.CheckJump(f, Point{before.X, before.Y}, Point{at.X, at.Y}) == JumpPossible {
		return WarpStargate
	}
	return warp
}

// warpForFuel is the highest warp above base that the fuel is enough for: all of it to an own dock or one way,
// else half of it.
func (g *Game) warpForFuel(f *Fleet, number int, p *Planet, oneWay bool, base, warp int, player uint16) int {
	at := &f.Waypoints[number]
	defer at.SetWarp(at.Warp())
	for ; warp > base; warp-- {
		at.SetWarp(uint16(warp))
		needed := g.RouteFuel(f, number, player)
		if int32(f.Fuel) >= needed && (oneWay || int32(f.Fuel)/2 >= needed || g.refuelsAt(p, player)) {
			break
		}
	}
	return warp
}

// fasterWarp is the warp for a leg into foreign or empty space: that of the leg before, and one more when most
// of the fuel is left.
func (g *Game) fasterWarp(f *Fleet, number int, p *Planet, base int, player uint16) int {
	const safeWarp = 10
	warp := base
	if before := int(f.Waypoints[number-1].Warp()); number > 1 && before <= safeWarp {
		warp = max(warp, before)
	}
	tank := g.FleetFuelCapacity(f)
	if tank/10 <= g.RouteFuel(f, number, player) || tank*7/10 > int32(f.Fuel) {
		return warp
	}
	return g.warpForFuel(f, number, p, false, base, warp+1, player)
}
