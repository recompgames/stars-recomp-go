package turn

import "github.com/recompgames/stars-recomp-go/engine"

func (y *year) valueToOwner(p *engine.Planet) int16 {
	return engine.PlanetValue(p, &y.Players[p.Owner])
}

// improveOriginal: now and then the lasting environment of a planet comes one point nearer to what its owner
// likes, less often for small colonies.
func (y *year) improveOriginal(p *engine.Planet) {
	const improved, largeColony = 348, 1000
	axis := y.Random.Below(3)
	ideal, original := y.Players[p.Owner].EnvCenter[axis], int8(p.EnvOriginal[axis])
	if ideal == -1 || ideal == original || y.Random.Below(10) != 0 {
		return
	}
	if colonists := int32(p.SurfaceCargo[engine.CargoColonists]); colonists < largeColony && int16(colonists) <= int16(y.Random.Below(largeColony)) {
		return
	}
	if ideal < original {
		p.EnvOriginal[axis]--
	} else {
		p.EnvOriginal[axis]++
	}
	y.tellOwner(p, improved, axis)
}

// terraformForClaimAdjusters: the planets of these races become as good as their technology allows, for
// nothing (step 15, terraform_for_claim_adjusters).
func (y *year) terraformForClaimAdjusters() {
	const terraformedTo = 342
	for n := range y.Planets {
		p := &y.Planets[n]
		if p.Owner == engine.None || y.Players[p.Owner].PrimaryTrait() != engine.TraitClaimAdjuster {
			continue
		}
		y.improveOriginal(p)
		lowest, highest, ok := y.TerraformLimits(p, p.Owner, true)
		if !ok {
			continue
		}
		for axis := range p.EnvCurrent {
			if lowest[axis] != -1 {
				p.EnvCurrent[axis] = uint8(lowest[axis])
			} else if highest[axis] != -1 {
				p.EnvCurrent[axis] = uint8(highest[axis])
			}
		}
		y.tellOwner(p, terraformedTo, uint16(y.valueToOwner(p)))
	}
}

func (y *year) orbitalAdjusters(f *engine.Fleet) (total int32) {
	const itemOrbitalAdjuster = 7
	for slot := range f.ShipCount {
		ships := int32(f.Ships(slot))
		if ships <= 0 {
			continue
		}
		d := &y.ShipDesigns[f.Owner][slot]
		for _, s := range d.Slots[:d.SlotCount] {
			if s.Category == engine.PartsRobots && s.Item == itemOrbitalAdjuster {
				total += ships * int32(s.Count)
			}
		}
	}
	return total
}

// terraformFromOrbit: fleets with orbital adjusters improve the planets of friends below them, and spoil those
// of others that have no starbase (step 16, terraform_from_orbit).
func (y *year) terraformFromOrbit() {
	for _, f := range y.Fleets {
		if f.Flags&engine.FleetEmpty != 0 || f.PlanetID == engine.None {
			continue
		}
		p := &y.Planets[f.PlanetID]
		if p.Owner == engine.None {
			continue
		}
		if adjusters := y.orbitalAdjusters(f); adjusters > 0 {
			y.adjustPlanet(f, p, adjusters)
		}
	}
}

func (y *year) adjustPlanet(f *engine.Fleet, p *engine.Planet, adjusters int32) {
	const improved, degraded = 300, 346 // the messages behind them: nothing could be changed
	own := p.Owner == f.Owner
	friendly := own || y.isFriend(f.Owner, p.Owner)
	if !friendly && p.HasStarbase() {
		return
	}
	before := y.valueToOwner(p)
	for ; adjusters > 0; adjusters-- {
		axis := y.bestAdjusterAxis(p, f.Owner, friendly)
		if axis == 0 {
			break
		}
		step := int16(1)
		if axis < 0 {
			step = -1
		}
		shiftEnvironment(&p.EnvCurrent[engine.Abs16(axis)-1], step)
	}
	after, message := y.valueToOwner(p), uint16(degraded)
	if friendly {
		message = improved
	}
	if after == before {
		y.send(f.Owner, message+1, f.ID|aboutTheFleet, f.ID, p.ID, uint16(before), uint16(after))
		return
	}
	y.send(f.Owner, message, f.ID|aboutTheFleet, f.ID, p.ID, uint16(before), uint16(after))
	if !own {
		y.send(p.Owner, message, p.ID, f.ID, p.ID, uint16(before), uint16(after))
	}
}

// bestAdjusterAxis: which axis of a planet the orbital adjusters of a player should change. For that question
// the owner of the planet gets the technology and the traits of the player, but not their environment.
func (y *year) bestAdjusterAxis(p *engine.Planet, player uint16, better bool) int16 {
	owner := &y.Players[p.Owner]
	kept := *owner
	*owner = y.Players[player]
	owner.EnvCenter, owner.EnvLow, owner.EnvHigh = kept.EnvCenter, kept.EnvLow, kept.EnvHigh
	axis := y.BestTerraformAxis(p, better)
	*owner = kept
	return axis
}
