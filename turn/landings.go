package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// How a message names a player: one of these with the number.
const (
	asName        = 0x20
	asPlural      = 0x30
	asPluralStart = 0xb0 // at the start of a sentence
)

// invasion is the fight for a planet between its owner and all who have landed there.
type invasion struct {
	*year
	p              *engine.Planet
	defender       uint16 // the owner before the landing
	leaks          float32
	landed         [engine.MaxPlayers]int32
	strength       [engine.MaxPlayers]int32 // of those that the defenses let through
	total, defense int32
	best, second   int32
	winner, sides  uint16
	tie            bool
}

// resolveLandings: the colonists that fleets dropped fight for the planets or settle there (steps 1 and 12,
// resolve_landings). All landings on a planet are taken together.
func (y *year) resolveLandings() {
	landings := y.Landings
	y.Landings = nil
	for first, l := range landings {
		seen := func(before engine.Landing) bool { return before.Planet == l.Planet && before.Colonists != 0 }
		if l.Colonists == 0 || slices.ContainsFunc(landings[:first], seen) {
			continue
		}
		place := y.PlanetByID(l.Planet)
		planet := *place // when nobody can land on an empty colony, it stays as it is
		leaks, _ := y.PlanetDefenseLeaks(&planet)
		v := &invasion{year: y, p: &planet, defender: planet.Owner, leaks: engine.TroopLeaks(leaks), best: -1}
		for _, l := range landings[first:] {
			if l.Planet == planet.ID {
				v.land(l)
			}
		}
		if planet.Owner == engine.None || !v.defend() {
			v.findWinner()
			if v.best < 0 {
				continue
			}
			v.takePlanet()
		}
		y.findArtifact(&planet)
		*place = planet
	}
}

// land lets the colonists of one landing down.
func (v *invasion) land(l engine.Landing) {
	const notColonized, cannotLiveThere, killedByStarbase = 2, 87, 88
	owned, maySettle := v.p.Owner != engine.None, l.Flags&engine.LandingMaySettle != 0
	race := &v.Players[l.Owner]
	switch {
	case race.LivesInStarbases() && (!maySettle || owned):
		v.send(l.Owner, cannotLiveThere, v.p.ID, v.p.ID)
		return
	case !owned && !maySettle:
		v.send(l.Owner, notColonized, v.p.ID, uint16(l.Colonists), uint16(l.Colonists>>16), v.p.ID)
		return
	case owned && v.p.HasStarbase():
		v.send(l.Owner, killedByStarbase, v.p.ID, v.p.ID)
		return
	}
	percent := int32(110)
	switch race.PrimaryTrait() {
	case engine.TraitWarMonger:
		percent = 165
	case engine.TraitAlternateReality:
		percent = 0
	}
	strength := l.Colonists * percent / 100
	strength = engine.F80FromInt32(strength).Mul(engine.F80FromFloat32(v.leaks)).Ftol()
	v.landed[l.Owner] += l.Colonists
	v.strength[l.Owner] += strength
	v.total += strength
}

// defend tells whether the owner keeps the planet. If not, it is given up.
func (v *invasion) defend() bool {
	colonists, percent := int32(v.p.SurfaceCargo[engine.CargoColonists]), int32(100)
	if v.Players[v.p.Owner].PrimaryTrait() == engine.TraitInnerStrength {
		percent = 200
	}
	v.defense = colonists * percent / 100
	if v.defense <= v.total {
		abandonPlanet(v.Game, v.p)
		return false
	}
	v.reportRepelled()
	v.p.SurfaceCargo[engine.CargoColonists] = uint32(colonists - colonists*v.total/v.defense)
	return true
}

// eachLanded calls do for the players who have colonists on the planet.
func (v *invasion) eachLanded(do func(player uint16, colonists int32)) {
	for player, colonists := range v.landed {
		if colonists != 0 {
			do(uint16(player), colonists)
		}
	}
}

func (v *invasion) reportRepelled() {
	const massacred, massacredAfterDefenses, repelled, repelledWithDefenses = 0, 1, 3, 4
	planet, owner := v.p.ID, v.p.Owner
	v.eachLanded(func(player uint16, landed int32) {
		low, high := uint16(landed), uint16(landed>>16)
		if v.leaks == 1 {
			v.send(player, massacred, planet, low, high, planet, owner|asPlural)
			v.send(owner, repelled, planet, planet, low, high, player|asPlural)
			return
		}
		shot := engine.F80FromInt32(1).Sub(engine.F80FromFloat32(v.leaks)).Mul(engine.F80FromInt32(10000)).Ftol()
		v.send(player, massacredAfterDefenses, planet, low, high, planet, uint16(shot), owner|asPlural)
		v.send(owner, repelledWithDefenses, planet, planet, low, high, player|asPlural)
	})
}

// findWinner: two attackers of the same strength kill each other, unless a stronger one comes behind them.
// QUIRK: second is the one that was the best before the winner, which is not always the second strongest.
func (v *invasion) findWinner() {
	v.eachLanded(func(player uint16, _ int32) {
		strength := v.strength[player]
		v.sides++
		if strength < v.best {
			return
		}
		if v.tie = strength == v.best; !v.tie {
			v.second, v.best, v.winner = v.best, strength, player
		}
	})
}

func (v *invasion) takePlanet() {
	if v.tie {
		v.reportTie()
		return
	}
	if v.defender != engine.None {
		v.reportConquest()
	} else {
		v.reportSettlement()
	}
	v.setDefaultQueue()
	v.p.Owner = v.winner
	if v.Players[v.winner].LivesInStarbases() { // the colony lives in a starbase of the first design
		v.p.Flags |= engine.PlanetHasStarbase
		v.p.StarbaseLow &^= engine.StarbaseDesignMask
		d := &v.StarbaseDesigns[v.winner][0]
		d.TotalRemaining++
		d.TotalBuilt++
	}
	v.p.SurfaceCargo[engine.CargoColonists] = uint32(v.survivors())
}

// survivors are the colonists of the winner who are alive after the fights with the defender and the second.
func (v *invasion) survivors() int32 {
	left := v.landed[v.winner]
	if v.total != 0 && v.best != 0 {
		strength := engine.Idiv32((v.total-v.defense)*v.best, v.total)
		left = engine.Idiv32(left*strength, v.best)
	}
	if v.second > 0 {
		left = engine.Idiv32((v.best-v.second)*left, v.best)
	}
	return max(left, 1)
}

func (v *invasion) reportTie() {
	const allKilled, nobodySurvived = 5, 6
	v.eachLanded(func(player uint16, _ int32) { v.send(player, nobodySurvived, v.p.ID, v.sides, v.p.ID) })
	v.send(v.defender, allKilled, v.p.ID, v.sides, v.p.ID)
}

// reportConquest: the winner can also learn from the technology of the defender.
func (v *invasion) reportConquest() {
	const conquered, landedInVain, learnedOnPlanet = 12, 13, 239
	planet := v.p.ID
	v.eachLanded(func(player uint16, _ int32) {
		if player == v.winner {
			v.send(player, conquered, planet, v.defender|asName, planet)
		} else {
			v.send(player, landedInVain, planet, planet)
		}
	})
	landed := v.landed[v.winner]
	v.send(v.defender, msgInvaded, planet, v.winner|asPlural, planet, uint16(landed), uint16(landed>>16))
	var loot lootTally
	for field, level := range v.Players[v.defender].TechLevels {
		loot.tech[field] = int16(level)
	}
	loot.learnFromWreckage(v.Game, v.winner, engine.None, planet, learnedOnPlanet, v.send)
}

func (v *invasion) reportSettlement() {
	const wonRace, lostRace, settled, settledInOrbit = 8, 9, 10, 11
	planet := v.p.ID
	if v.sides <= 1 {
		message := uint16(settled)
		if v.Players[v.winner].LivesInStarbases() {
			message = settledInOrbit
		}
		v.send(v.winner, message, planet, planet)
		return
	}
	v.eachLanded(func(player uint16, _ int32) {
		if player == v.winner {
			v.send(player, wonRace, planet, v.sides, planet)
		} else {
			v.send(player, lostRace, planet, v.sides, planet, v.winner|asPluralStart)
		}
	})
}

// setDefaultQueue: a new colony gets the default production of its owner, without what the race cannot use.
func (v *invasion) setDefaultQueue() {
	p := &v.Players[v.winner]
	v.p.Installations2 &^= engine.PlanetLeftoverResearchOnly
	if p.ZipProduction[0]&1 != 0 {
		v.p.Installations2 |= engine.PlanetLeftoverResearchOnly
	}
	count := int(p.ZipProduction[1])
	if count == 0 {
		return
	}
	v.p.Queue = make([]engine.ProdItem, 0, count)
	for n := range count {
		order := uint16(p.ZipProduction[2+2*n]) | uint16(p.ZipProduction[3+2*n])<<8
		item := order & 63
		switch p.PrimaryTrait() {
		case engine.TraitAlternateReality:
			if item <= engine.ProdAutoDefenses {
				continue
			}
		case engine.TraitClaimAdjuster:
			if item == engine.ProdAutoMinTerraform || item == engine.ProdAutoMaxTerraform {
				continue
			}
		}
		v.p.Queue = append(v.p.Queue, engine.PackProdItem(item, order>>6, engine.ProdClassPlanet))
	}
}

// findArtifact: the first colony of a planet finds what is hidden there: resources for a field of research.
func (y *year) findArtifact(p *engine.Planet) {
	const artifactFound, smallColony = 94, 10
	if p.Owner == engine.None || p.Installations2&engine.PlanetHasArtifact == 0 {
		return
	}
	p.Installations2 &^= engine.PlanetHasArtifact
	if y.Header.Options()&engine.GameNoRandomEvents != 0 {
		return
	}
	field := y.Random.Below(engine.TechFields)
	resources := int16(y.Random.Below(301) + 100)
	if colonists := int32(p.SurfaceCargo[engine.CargoColonists]); colonists < smallColony {
		resources = int16(colonists) * resources / smallColony
	}
	y.send(p.Owner, artifactFound, aboutTheTech, p.ID, field, uint16(resources))
	y.Players[p.Owner].TechProgress[field] += uint32(int32(resources))
}

// growColonistsInFleets: the colonists of the inner strength races have children on their ships, at half the
// growth rate of the race (step 8, grow_colonists_in_fleets). Who finds no room goes down to an own planet.
func (y *year) growColonistsInFleets() {
	const bornOnBoard, newbornLanded = 251, 344
	for _, f := range y.Fleets {
		colonists, p := int32(f.Cargo[engine.CargoColonists]), &y.Players[f.Owner]
		if f.Flags&engine.FleetEmpty != 0 || p.PrimaryTrait() != engine.TraitInnerStrength || colonists == 0 {
			continue
		}
		born := colonists * int32(p.GrowthRate) / 200
		if born <= 0 {
			if y.Random.Below(3) != 0 {
				continue
			}
			born = 1
		}
		stay := y.ChangeCargo(f, engine.CargoColonists, born)
		if stay > 0 {
			y.send(f.Owner, bornOnBoard, f.ID|aboutTheFleet, f.ID, uint16(stay))
		}
		if stay >= born || f.PlanetID == engine.None || y.Planets[f.PlanetID].Owner != f.Owner {
			continue
		}
		land := uint32(born - stay)
		y.Planets[f.PlanetID].SurfaceCargo[engine.CargoColonists] += land
		y.send(f.Owner, newbornLanded, f.ID|aboutTheFleet, f.ID, uint16(land), uint16(land>>16), f.PlanetID)
	}
}
