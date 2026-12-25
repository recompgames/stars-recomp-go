package turn

import "github.com/recompgames/stars-recomp-go/engine"

// The messages about bombs, to the player who bombs and to the one who is bombed. bombed... are added to the
// killed... ones.
const (
	msgBombsKilled         = 96
	msgFleetsKilled        = 358 // more than one fleet
	msgKilledByBombs       = 106
	msgKilledByFleets      = 368
	msgBombsKilledAll      = 143
	msgFleetsKilledAll     = 380
	msgAllKilledByBombs    = 144
	msgAllKilledByFleets   = 381
	msgRetroBombed         = 302
	msgFleetsRetroBombed   = 378
	msgRetroBombedByFleets = 379

	bombedInstallation  = 1
	bombedInstallations = 2
	bombedPeopleToo     = 2
	bombsWereStopped    = 5
)

// bombPlanets: all fleets with bombs drop them on the planets below them, when their battle plans attack the
// owner and no starbase is there. The fleets of a player at one planet bomb together.
func bombPlanets(g *engine.Game, send messageSink) {
	for _, f := range g.Fleets {
		if f.Flags&(engine.FleetEmpty|fleetLeftOut) != 0 || f.PlanetID == engine.None {
			continue
		}
		planet := g.PlanetByID(f.PlanetID)
		if planet.Owner == f.Owner || planet.Owner == engine.None || !planAttacksPlayer(g, f, planet.Owner) || planet.HasStarbase() {
			continue
		}
		fleets := bombingTogether(f)
		bombs := g.FleetsBombs(fleets)
		if bombs != (engine.Bombs{}) {
			r := raid{g: g, fleet: f, planet: planet, many: len(fleets) > 1, bombs: bombs}
			r.leaks, r.smartLeaks = g.PlanetDefenseLeaks(planet)
			r.drop(send)
		}
	}
}

// bombingTogether gives the fleets of the owner of f at its place and marks them, so that they do not bomb again.
func bombingTogether(f *engine.Fleet) (fleets []*engine.Fleet) {
	for _, other := range fleetRing(f) {
		if other == f || other.Flags&engine.FleetEmpty == 0 && other.Owner == f.Owner {
			other.Flags |= fleetLeftOut
			fleets = append(fleets, other)
		}
	}
	return fleets
}

// raid: the fleets of one player bomb a planet.
type raid struct {
	g                 *engine.Game
	fleet             *engine.Fleet
	planet            *engine.Planet
	many              bool // more than one fleet
	bombs             engine.Bombs
	leaks, smartLeaks float32 // the part of the bombs that the defenses let through

	people, defenses, factories, mines int32 // what is lost
}

func (r *raid) drop(send messageSink) {
	if r.leaks < 1 {
		r.passDefenses()
	}
	r.bombInstallations()
	r.bombPeople()
	r.takeLosses()
	r.undoTerraforming(send)
	r.report(send)
	if r.planet.SurfaceCargo[engine.CargoColonists] == 0 {
		abandonPlanet(r.g, r.planet)
	}
}

var half = engine.F80FromFloat64(0.5)

func (r *raid) stopped() engine.F80 {
	return engine.F80FromInt32(1).Sub(engine.F80FromFloat32(r.leaks))
}

func whatLeaks(bombs int32, leaks float32) int32 {
	if bombs <= 0 {
		return bombs
	}
	return engine.F80FromInt32(bombs).Mul(engine.F80FromFloat32(leaks)).Add(half).Ftol()
}

// passDefenses: the defenses stop some of the bombs. Those against installations meet half of the defenses.
func (r *raid) passDefenses() {
	b := &r.bombs
	b.Normal = whatLeaks(b.Normal, r.leaks)
	b.Least = whatLeaks(b.Least, r.leaks)
	b.Smart = whatLeaks(b.Smart, r.smartLeaks)
	if b.Installations > 0 {
		part := engine.F80FromInt32(1).Sub(r.stopped().Mul(half))
		b.Installations = part.Mul(engine.F80FromInt32(b.Installations)).Add(half).Ftol()
	}
}

// shareOfBombs is how many installations of one kind are hit: their share of all of them, where a fraction is
// a chance of one more.
func (r *raid) shareOfBombs(count, bombs, total int32) int32 {
	product := count * bombs
	lost, rest := product/total, product%total
	if rest > 0 && int32(int16(r.g.Random.Below(int16(total)))) < rest {
		lost++
	}
	return min(lost, count)
}

func (r *raid) bombInstallations() {
	mines, factories, defenses := int32(r.planet.Mines()), int32(r.planet.Factories()), int32(r.planet.Defenses())
	total, bombs := mines+factories+defenses, r.bombs.Installations
	if bombs <= 0 || total <= 0 {
		return
	}
	r.factories = r.shareOfBombs(factories, bombs, total)
	r.defenses = r.shareOfBombs(defenses, bombs, total)
	r.mines = min(bombs-r.defenses-r.factories, mines)
}

// bombPeople: smart bombs leave somebody alive; the others then kill a part of the rest.
func (r *raid) bombPeople() {
	b, colonists := &r.bombs, int32(r.planet.SurfaceCargo[engine.CargoColonists])
	if b.Normal <= 0 && b.Least <= 0 && b.Smart <= 0 || colonists <= 0 {
		return
	}
	bySmart := min(colonists*b.Smart/1000, colonists-1)
	product := (colonists - bySmart) * b.Normal
	people, rest := product/1000, product%1000
	if rest > 0 && int32(r.g.Random.Below(1000)) <= rest {
		people++
	}
	people += bySmart
	if b.Normal > 0 && people <= 0 {
		people = 1
	}
	r.people = min(max(people, b.Least), colonists)
}

func (r *raid) takeLosses() {
	p := r.planet
	if r.people > 0 {
		p.SurfaceCargo[engine.CargoColonists] -= uint32(r.people)
	}
	p.SetFactories(p.Factories() - uint16(max(r.factories, 0)))
	p.SetMines(p.Mines() - uint16(max(r.mines, 0)))
	p.SetDefenses(p.Defenses() - uint16(max(r.defenses, 0)))
}

// tellBoth sends a message to the player who bombs and one to the player who is bombed.
func (r *raid) tellBoth(send messageSink, message, toVictim uint16, a, b, c uint16) {
	fleet, planet := r.fleet.ID, r.planet.ID
	send(r.fleet.Owner, message, fleet|aboutTheFleet, fleet, planet, a, b, c)
	send(r.planet.Owner, toVictim, planet, fleet, planet, a, b, c)
}

// undoTerraforming: retro bombs bring the environment back towards what it was before it was terraformed.
func (r *raid) undoTerraforming(send messageSink) {
	bombs := r.bombs.Retro
	if bombs <= 0 {
		return
	}
	bombs -= r.stopped().Mul(engine.F80FromInt32(bombs)).Mul(half).Ftol()
	undone := int32(0)
	for axis := range r.planet.EnvCurrent {
		now := &r.planet.EnvCurrent[axis]
		change := int32(int8(*now)) - int32(int8(r.planet.EnvOriginal[axis]))
		back := min(max(change, -change), bombs, 500)
		if change > 0 {
			*now -= uint8(back)
		} else {
			*now += uint8(back)
		}
		undone += back
	}
	if undone <= 0 {
		return
	}
	if r.many {
		r.tellBoth(send, msgFleetsRetroBombed, msgRetroBombedByFleets, uint16(undone), 0, 0)
	} else {
		r.tellBoth(send, msgRetroBombed, msgRetroBombed, uint16(undone), 0, 0)
	}
}

func (r *raid) report(send messageSink) {
	destroyed, people := r.defenses+r.factories+r.mines, uint16(r.people)
	if destroyed <= 0 && r.people <= 0 {
		return
	}
	message, toVictim := uint16(msgBombsKilled), uint16(msgKilledByBombs)
	allKilled, toAllKilled := uint16(msgBombsKilledAll), uint16(msgAllKilledByBombs)
	if r.many {
		message, toVictim, allKilled, toAllKilled = msgFleetsKilled, msgKilledByFleets, msgFleetsKilledAll, msgAllKilledByFleets
	}
	outcome, stopped := uint16(0), uint16(0)
	if int32(r.planet.SurfaceCargo[engine.CargoColonists]) <= 0 {
		message, toVictim = allKilled, toAllKilled
	} else if destroyed > 0 {
		outcome = bombedInstallation
		if destroyed > 1 {
			outcome = bombedInstallations
		}
		if r.people > 0 {
			outcome += bombedPeopleToo
		}
		if r.leaks != 1 {
			stopped = uint16(r.stopped().Mul(engine.F80FromInt32(10000)).Ftol())
			outcome += bombsWereStopped
		}
		if r.people <= 0 {
			r.tellBoth(send, message+outcome, toVictim+outcome, uint16(destroyed), stopped, 0)
			return
		}
	}
	r.tellBoth(send, message+outcome, toVictim+outcome, people, uint16(max(destroyed, 0)), stopped)
}
