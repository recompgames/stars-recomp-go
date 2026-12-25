package engine

import "slices"

// Numbers for the warp and the distance of a leg.
const (
	WarpOfLeg     = -1 // the warp that the waypoint at its end has
	DistanceOfLeg = -1
	EndlessRange  = 1000000000
)

const (
	noEngineUse    = 99999
	engineHydroRam = 10 // it radiates
	hullFuelTanker = 25 // these two make fuel
	hullSuperTank  = 26
	hullMineLayer  = 27
	hullSuperLayer = 28
	itemJumpGate   = 9 // mechanical
	beamGatling    = 2 // of Part.Kind
)

// designFuelUse is what the engines of a design need at a warp, for a light year and 200 kT.
func (g *Game) designFuelUse(d *ShipDesign, warp int, efficient bool) (use int32, radiates bool) {
	slot := slices.IndexFunc(d.Slots[:d.SlotCount], func(s DesignSlot) bool { return s.Category == PartsEngines })
	if slot < 0 {
		return noEngineUse, false
	}
	places, parts := g.Hull(d.Hull).Slots, d.Slots[slot]
	if slot < len(places) && places[slot].Max > parts.Count {
		return noEngineUse, false
	}
	use = int32(g.Part(PartsEngines, parts.Item).FuelUse[warp])
	if efficient {
		use += use * 15 / -100
	}
	return use, parts.Item == engineHydroRam
}

// FuelBurned is ten times the fuel that ships of a mass (kT) burn on their way.
func FuelBurned(use, distance, mass int32) int32 {
	const perKT = 0.0005 // fuel_per_kt of the rules
	way := use * distance
	if mass >= 200 && (way >= 500000 || mass >= 4000) && (way >= 100000 || mass >= 20000) {
		return F80FromInt64(int64(way) * int64(mass)).Mul(F80FromFloat64(perKT)).Ftol()
	}
	return way * mass / 2000
}

// burned is ten times the fuel for a way. The cargo is put into the ships that burn the least.
func (g *Game) burned(f *Fleet, warp int, distance int32) (total int32, radiates bool) {
	var uses [ShipDesignsPerPlayer]int32
	efficient := g.Players[f.Owner].HasTrait(LesserFuelEfficiency)
	for slot := range uses {
		if f.ShipCount[slot] != 0 {
			use, bad := g.designFuelUse(&g.ShipDesigns[f.Owner][slot], warp, efficient)
			uses[slot], radiates = use, radiates || bad
		}
	}
	cargo := int32(f.Cargo[0] + f.Cargo[1] + f.Cargo[2] + f.Cargo[3])
	const highest = 999999
	for use := int32(0); use != highest; {
		next := int32(highest)
		for slot := range uses {
			ships := int32(f.Ships(slot))
			if ships <= 0 {
				continue
			}
			if uses[slot] > use {
				next = min(next, uses[slot])
			}
			if uses[slot] != use {
				continue
			}
			d := &g.ShipDesigns[f.Owner][slot]
			carried := min(int32(int16(g.DesignCargo(d)))*ships, cargo)
			cargo -= carried
			if use > 0 {
				total += FuelBurned(use, distance, ships*int32(d.Mass)+carried)
			}
		}
		use = next
	}
	return total, radiates
}

func (f *Fleet) legWarp(leg, warp int) int {
	if warp == WarpOfLeg {
		return int(f.Waypoints[leg+1].Warp())
	}
	return warp
}

// FuelNeeded is the fuel in mg that a fleet needs for a distance, or for the leg from waypoint leg to the next.
// radiates tells whether the fleet has engines that harm colonists.
func (g *Game) FuelNeeded(f *Fleet, leg, warp int, distance int32) (fuel int32, radiates bool) {
	if distance == DistanceOfLeg {
		from, to := &f.Waypoints[leg], &f.Waypoints[leg+1]
		distance = int32(WholeDistance(DistanceBetween(from.X, from.Y, to.X, to.Y)))
	}
	total, radiates := g.burned(f, f.legWarp(leg, warp), distance)
	return (total + 9) / 10, radiates
}

// FleetRange is how many light years a fleet can go with its fuel, or EndlessRange.
func (g *Game) FleetRange(f *Fleet, leg, warp int) (distance int32, radiates bool) {
	const sample = 1000
	total, radiates := g.burned(f, f.legWarp(leg, warp), sample)
	if total /= 10; total == 0 {
		return EndlessRange, radiates
	}
	return Idiv32(int32(f.Fuel)*sample, total), radiates
}

// ScoopedFuel is the fuel that the ram scoops of a fleet collect on the way. An engine that needs no fuel at
// this warp makes 1, and 2, 3 and 4 more when it needs none at one, two and three warps above.
func (g *Game) ScoopedFuel(f *Fleet, warp int, distance int32) int32 {
	total := int32(0)
	for slot := range f.ShipCount {
		if warp > 8 || f.ShipCount[slot] == 0 {
			continue
		}
		engine, made := g.ShipDesigns[f.Owner][slot].Slots[0], int32(0)
		use := g.Part(PartsEngines, engine.Item).FuelUse
		for step := 0; step < 4 && warp+step <= 10 && use[warp+step] == 0; step++ {
			made += int32(step+1) * int32(engine.Count)
		}
		total += int32(f.Ships(slot)) * made
	}
	return total * distance
}

// GeneratedFuel is the fuel that the ships of a fleet make in a year.
func (g *Game) GeneratedFuel(f *Fleet) int32 {
	made := int32(0)
	for slot := range f.ShipCount {
		if f.ShipCount[slot] == 0 {
			continue
		}
		ships, d := int32(f.Ships(slot)), &g.ShipDesigns[f.Owner][slot]
		for _, s := range d.Slots[:d.SlotCount] {
			if s.Category == PartsElectrical && s.Item == itemAntimatterGenerator {
				made += ships * int32(s.Count) * 50
			}
		}
		if d.Hull == hullFuelTanker || d.Hull == hullSuperTank {
			made += ships * 200
		}
	}
	return made
}

// HasRamScoop: the engines of the design need no fuel at warp 4.
func (g *Game) HasRamScoop(d *ShipDesign) bool {
	return g.Part(PartsEngines, d.Slots[0].Item).FuelUse[4] == 0
}

// FleetMass is the mass of the ships of a fleet and of its cargo, in kT.
func (g *Game) FleetMass(f *Fleet) int32 {
	total := f.Cargo[0] + f.Cargo[1] + f.Cargo[2] + f.Cargo[3]
	for slot := range f.ShipCount {
		if ships := f.Ships(slot); ships > 0 {
			total += uint32(ships) * uint32(g.ShipDesigns[f.Owner][slot].Mass)
		}
	}
	return int32(total)
}

// RemoveWaypoint takes waypoint n away. With repeated orders it goes to the end of the list instead, unless
// there are only two or it leads to the same place as the last one.
func (f *Fleet) RemoveWaypoint(n int, repeat bool) {
	const neverRepeated = 86
	done, last := f.Waypoints[n], f.Waypoints[len(f.Waypoints)-1]
	again := repeat && n != neverRepeated && len(f.Waypoints) != 2 && (done.X != last.X || done.Y != last.Y)
	f.Waypoints = slices.Delete(f.Waypoints, n, n+1)
	if again {
		f.Waypoints = append(f.Waypoints, done)
	}
}

// Kinds of targets of a battle plan that a fleet can be.
const (
	TargetArmed = iota + 3
	TargetBombersAndFreighters
	TargetUnarmed
	TargetFuelTransports
	TargetFreighters
)

// FleetIsTarget tells whether a fleet has what a battle plan aims at; other answers for a target that is no
// kind of ship. A fleet counts as unarmed when it has no warship at all.
func (g *Game) FleetIsTarget(f *Fleet, target uint8, other bool) bool {
	const freighter, firstWarship, lastWarship, bomber, fuelTransport = 1, 2, 4, 5, 7
	if target < TargetArmed || target > TargetFreighters {
		return other
	}
	found := false
	for slot := range f.ShipCount {
		if found || f.ShipCount[slot] == 0 {
			continue
		}
		role := g.Hull(g.ShipDesigns[f.Owner][slot].Hull).Traits >> 10 & 15
		switch target {
		case TargetBombersAndFreighters:
			found = role == freighter || role == bomber
		case TargetFuelTransports:
			found = role == fuelTransport
		case TargetFreighters:
			found = role == freighter
		default:
			found = role >= firstWarship && role <= lastWarship
		}
	}
	return found != (target == TargetUnarmed)
}

// MainDesign is the design of which a fleet has the most ships, by which it is named; ShipDesignsPerPlayer
// without ships. count is the number of its designs.
func (g *Game) MainDesign(f *Fleet) (slot, count int) {
	slot = ShipDesignsPerPlayer
	most := int16(0)
	for n := range f.ShipCount {
		ships := f.Ships(n)
		if ships <= 0 {
			continue
		}
		count++
		if ships <= most {
			continue
		}
		slot, most = n, ships
		if hull := g.ShipDesigns[f.Owner][n].Hull; hull == hullFuelTanker || hull == hullSuperTank {
			most--
		}
	}
	return slot, count
}

// FleetNameCode is the name of a fleet as a value of a message: the design, whether there are others, and the
// number of the fleet.
func (g *Game) FleetNameCode(f *Fleet) uint16 {
	const manyDesigns = 1 << 13
	slot, count := g.MainDesign(f)
	code := f.ID&511 | uint16(slot)<<9
	if count > 1 {
		code |= manyDesigns
	}
	return code
}

// DesignBeamRating is how strong the beams of a design are against mines: the power times the square of the
// range. Gatling guns count with range 4, sappers not at all; a starbase reaches one square further.
func (g *Game) DesignBeamRating(d *ShipDesign) int32 {
	total := int32(0)
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Category != PartsBeams {
			continue
		}
		weapon := g.Part(PartsBeams, slot.Item)
		reach := int32(weapon.Value)
		if weapon.Kind&beamGatling != 0 {
			reach = 4
		} else if weapon.Kind&beamSapper != 0 {
			continue
		}
		if d.Hull >= FirstStarbaseHull {
			reach++
		}
		total += int32(slot.Count) * int32(weapon.Power) * reach * reach
	}
	return max(total, 0)
}

// FleetBeamRating is DesignBeamRating for all ships of a fleet.
func (g *Game) FleetBeamRating(f *Fleet) int32 {
	total := int32(0)
	for slot := range f.ShipCount {
		if ships := int32(f.Ships(slot)); ships > 0 {
			total += ships * g.DesignBeamRating(&g.ShipDesigns[f.Owner][slot])
		}
	}
	return max(total, 0)
}

// AllMines asks MinesLaid for all kinds together.
const AllMines = -1

// MinesLaid is how many mines of a kind (MineStandard...) a fleet lays in a year. A Multi Contained Munition
// lays standard mines too.
func (g *Game) MinesLaid(f *Fleet, kind int) int32 {
	const munitionRate, most, tooMany = 4, 10000000, 100000000
	first, last := uint8(0), uint8(9)
	switch kind {
	case MineStandard:
		last = 3
	case MineHeavy:
		first, last = 4, 6
	case MineSpeedTrap:
		first = 7
	}
	total := int32(0)
	for n := range f.ShipCount {
		ships := int32(f.Ships(n))
		if ships <= 0 {
			continue
		}
		d, rate := &g.ShipDesigns[f.Owner][n], int32(0)
		for _, slot := range d.Slots[:d.SlotCount] {
			if slot.Category == PartsMineLayers && slot.Item >= first && slot.Item <= last {
				rate += int32(slot.Count) * int32(g.Part(PartsMineLayers, slot.Item).Value)
			} else if kind <= MineStandard && slot.Category == PartsBeams && slot.Item == beamMunition {
				rate += int32(slot.Count) * munitionRate
			}
		}
		if IsMineLayer(d.Hull) {
			rate *= 2
		}
		total += ships * rate
	}
	if total > most || total < 0 {
		return tooMany
	}
	return total * 10
}

// IsMineLayer: the hull is made for laying mines.
func IsMineLayer(hull uint16) bool { return hull == hullMineLayer || hull == hullSuperLayer }

// OrbitalAdjusters is the number of Orbital Adjusters in a fleet.
func (g *Game) OrbitalAdjusters(f *Fleet) (total int32) {
	const itemOrbitalAdjuster = 7
	for slot := range f.ShipCount {
		ships := int32(f.Ships(slot))
		if ships <= 0 {
			continue
		}
		d := &g.ShipDesigns[f.Owner][slot]
		for _, s := range d.Slots[:d.SlotCount] {
			if s.Category == PartsRobots && s.Item == itemOrbitalAdjuster {
				total += ships * int32(s.Count)
			}
		}
	}
	return total
}

// NoStargate is the answer of PlanetStargate when there is none.
const NoStargate = None

// PlanetStargate is the item of the stargate of a planet's starbase.
func (g *Game) PlanetStargate(p *Planet) uint16 {
	const lastStargate = 6
	if p == nil || !p.HasStarbase() || p.Owner == None {
		return NoStargate
	}
	d := &g.StarbaseDesigns[p.Owner][p.StarbaseSlot()]
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Category == PartsOrbital && slot.Count != 0 && slot.Item <= lastStargate {
			return uint16(slot.Item)
		}
	}
	return NoStargate
}

// HasJumpGates: every ship of the fleet has a jump gate.
func (g *Game) HasJumpGates(f *Fleet) bool {
	for n := range f.ShipCount {
		d := &g.ShipDesigns[f.Owner][n]
		if f.Ships(n) > 0 && !slices.ContainsFunc(d.Slots[:d.SlotCount], func(s DesignSlot) bool {
			return s.Count != 0 && s.Category == PartsMechanical && s.Item == itemJumpGate
		}) {
			return false
		}
	}
	return true
}

// GateResult is what a jump from a stargate to another one does to a ship.
type GateResult int

const (
	GateArrives GateResult = iota // it can be damaged or lost
	GateAllLost
	GateTooFar // these two: the jump is refused
	GateTooHeavy
)

// StargateLoss is the damage in percent that a ship of a mass takes in a jump between two stargates, which are
// items of the orbital category. Up to the range of the first and the mass limits of both there is none; it
// grows up to five times as much, and what is beyond that is refused.
func (g *Game) StargateLoss(from, to uint16, distance, mass int16) (loss int16, result GateResult) {
	const over, whole = 5, 10000
	// part is what gets through, in 1/10000
	part := func(limit, load int32) int32 { return Idiv32((limit*over-load)*(whole/4), limit) }
	first, second := g.Part(PartsOrbital, uint8(from)), g.Part(PartsOrbital, uint8(to))
	reach := int32(first.Power)
	if reach == -1 {
		reach = 8000
	}
	if reach*over < int32(distance) {
		return 0, GateTooFar
	}
	limits := [2]int32{int32(first.Value), int32(second.Value)} // not above 0: any mass
	for _, limit := range limits {
		if limit > 0 && limit*over < int32(mass) {
			return 0, GateTooHeavy
		}
	}
	arrives := int32(whole)
	if reach < int32(distance) {
		if arrives = part(reach, int32(distance)); arrives <= 0 {
			return 100, GateAllLost
		}
	}
	for _, limit := range limits {
		if limit <= 0 || limit >= int32(mass) {
			continue
		}
		p := part(limit, int32(mass))
		if p <= 0 {
			return 100, GateAllLost
		}
		arrives = p * arrives / whole
	}
	return int16((whole - arrives) / 100), GateArrives
}

// PlanetAt is the id of the planet at a place, or None.
func (g *Game) PlanetAt(x, y uint16) uint16 {
	if n := slices.Index(g.Positions[:g.Header.PlanetCount], Point{X: x, Y: y}); n >= 0 {
		return uint16(n)
	}
	return None
}

// PlanetsWithin counts the planets in a circle.
func (g *Game) PlanetsWithin(x, y uint16, squaredRadius int32) int16 {
	count := int16(0)
	for _, p := range g.Positions[:g.Header.PlanetCount] {
		if DistanceSquared(p.X, p.Y, x, y) <= squaredRadius {
			count++
		}
	}
	return count
}

// RemoveMapObject takes an object out of the table.
func (g *Game) RemoveMapObject(m *MapObject) {
	if n := slices.Index(g.MapObjects, m); n >= 0 {
		g.MapObjects = slices.Delete(g.MapObjects, n, n+1)
	}
}

// StepToward goes from a place a part of the way to another one.
func StepToward(from, to Point, part F80) Point {
	step := func(from, to uint16) uint16 {
		half := 0.5
		if int16(to) <= int16(from) {
			half = -half
		}
		way := part.Mul(F80FromInt32(int32(int16(to - from))))
		return from + uint16(way.Add(F80FromFloat64(half)).Ftol())
	}
	return Point{X: step(from.X, to.X), Y: step(from.Y, to.Y)}
}

// WholeDistance is a distance rounded up, unless it is less than a ten thousandth above a whole number.
func WholeDistance(distance float64) int16 {
	const almostOne = 0.9999 // fuel_almost_one of the rules
	return int16(F80FromFloat64(distance).Add(F80FromFloat64(almostOne)).Ftol())
}

// BestWarp is the warp that suits the engines of all ships of a fleet: not a wasteful one and, unless fastest
// is wanted, a slower one that needs no fuel at all. It is 0 when a ship has no engine.
func (g *Game) BestWarp(f *Fleet, fastest bool) int {
	const (
		wasteful, topWarp, safeWarp = 120, 10, 9
		freeWarps, slowestFree      = 3, 4
		interspace10, transStar10   = 7, 9
		mizerScoop, galaxyScoop     = 14, 15
	)
	warp := topWarp
	for n := range f.ShipCount {
		if f.Ships(n) <= 0 {
			continue
		}
		d := &g.ShipDesigns[f.Owner][n]
		slot := slices.IndexFunc(d.Slots[:d.SlotCount], func(s DesignSlot) bool { return s.Category == PartsEngines })
		if slot < 0 {
			return 0
		}
		item := d.Slots[slot].Item
		use, scoop := g.Part(PartsEngines, item).FuelUse, item == mizerScoop || item == galaxyScoop
		for warp > 0 && use[warp] > wasteful {
			warp--
		}
		if warp > 0 && use[warp] > 0 && !fastest && !scoop {
			for less := 1; less <= freeWarps && warp >= slowestFree+less; less++ {
				if use[warp-less] == 0 {
					warp -= less
					break
				}
			}
		}
		if warp == topWarp && !scoop && (item < interspace10 || item > transStar10) {
			warp = safeWarp
		}
	}
	return warp
}

// EqualDesign is the ship design of a player with the same hull and parts as d, or -1.
func (g *Game) EqualDesign(d *ShipDesign, player uint16) int {
	const old = 128 // of ShipDesign.Flags; QUIRK: designs that the player can still build do not count
	same := func(a, b DesignSlot) bool { return a == b || a.Count == 0 && b.Count == 0 }
	return slices.IndexFunc(g.ShipDesigns[player][:], func(own ShipDesign) bool {
		return own.Flags&(DesignFree|old) == old && own.Hull == d.Hull && own.SlotCount == d.SlotCount &&
			slices.EqualFunc(own.Slots[:own.SlotCount], d.Slots[:d.SlotCount], same)
	})
}
