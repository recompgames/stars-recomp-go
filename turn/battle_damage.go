package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

const (
	wholeShip   = 500 // the damage of a token is in 1/500 of the strength of a ship
	mostDamage  = wholeShip - 1
	percentMask = engine.FleetDamagePercentMask
)

// blow is damage that goes through the ships of a token, one after the other.
type blow struct {
	damage      int32
	hullDamage  int32 // more damage, which goes past the shields
	torpedoes   int32 // each of them destroys one ship at most
	effects     uint8
	onlyShields bool
}

// hitToken damages a token, its shields first, and records the hit. The result is the damage that is left.
func (f *fight) hitToken(step *files.BattleSteps, n int, b blow) int32 {
	t := &f.tokens[n]
	hit := engine.BattleHit{Stack: uint8(n), Effects: b.effects}
	if t.Shields != 0 {
		ships := int32(t.ShipCount)
		shields := ships * int32(t.Shields)
		absorbed := min(shields, b.damage)
		hit.ShieldDamage = engine.PackScoreCount(uint32(absorbed))
		if shields > b.damage {
			t.Shields = uint16((shields - b.damage) / ships)
		} else {
			t.Shields = 0
		}
		b.damage -= absorbed
	} else if b.onlyShields {
		return b.damage
	}
	if (b.damage == 0 || b.onlyShields) && b.hullDamage == 0 {
		hit.Damage = t.Damage
		if hit.Effects&hitTorpedo != 0 {
			hit.Effects |= hitAllDeflected | hitSomeDeflected
		}
	} else {
		b.damage += b.hullDamage
		if t.Kind == tokenStarbase {
			f.hitStarbase(t, &hit, b.damage)
			b.damage = 0
		} else {
			f.hitShips(t, &hit, &b)
			b.damage = max(b.damage-b.hullDamage, 0)
		}
	}
	step.Hits = append(step.Hits, hit)
	if len(step.Hits) == 1 {
		step.Target = uint8(n) // the one that the viewer shows
	}
	return b.damage
}

func damagePoints(damage uint16, strength int32) int32 {
	return int32(damage>>engine.FleetDamageShift) * strength / wholeShip
}

// hitStarbase destroys a starbase, and with it what the planet was going to build there, or notes its damage.
func (f *fight) hitStarbase(t *engine.BattleToken, hit *engine.BattleHit, damage int32) {
	planet, strength := f.g.PlanetByID(t.ObjectID), int32(f.design(t).Strength)
	damage += damagePoints(t.Damage, strength)
	if strength <= damage {
		hit.Damage = wholeShip << engine.FleetDamageShift & 0xffff
		hit.Killed = 1
		t.Flags &^= tokenAlive
		t.ShipCount = 0
		f.baseDestroyed = true
		if f.g.Players[planet.Owner].PrimaryTrait() != engine.TraitAlternateReality {
			planet.Flags &^= engine.PlanetHasStarbase
			dropQueuedShips(planet)
			dropQueuedPackets(planet)
		}
	} else {
		part := uint16(engine.Idiv32(damage*wholeShip, strength))
		if part == planet.StarbaseLow>>engine.StarbaseDamageShift {
			part++
		}
		planet.StarbaseLow = part<<engine.StarbaseDamageShift | planet.StarbaseSlot()
		hit.Damage = part << engine.FleetDamageShift
		f.baseDamaged = true
	}
	if hit.Damage != 0 {
		hit.Damage |= 100
		t.Damage = hit.Damage
	}
}

// destroyShips takes away ships of a certain strength while there is damage for them; the result is how many are left.
func (b *blow) destroyShips(ships int16, strength int32, losses *uint16) int16 {
	for strength <= b.damage && ships != 0 && b.torpedoes != 0 {
		b.damage -= strength
		ships--
		b.torpedoes--
		if *losses&lossCountMask < lossCountMask {
			*losses++
		}
	}
	return ships
}

// hitShips destroys some ships, the ones that were damaged before first; the rest of the damage is spread
// over all others.
func (f *fight) hitShips(t *engine.BattleToken, hit *engine.BattleHit, b *blow) {
	if tacticOf(t) == tacticDisengageIfChallenged {
		t.TacticAndRole &= 0xf0
		t.Flags = t.Flags&^tokenMovesMask | tokenEscapeIn7
	}
	strength, slot := int32(f.design(t).Strength), int(t.DesignSlot)
	losses := &f.losses[lossEntry(uint16(t.Owner), slot)]
	*losses |= lossWasHit
	ships, damaged, percent := b.throughShips(int16(t.ShipCount), t.Damage, strength, losses)
	fleet := f.g.FleetByID(t.ObjectID)
	hit.Killed = t.ShipCount - uint16(ships)
	if hit.Killed != 0 {
		f.loseShips(t, fleet, hit.Killed)
	}
	if ships != 0 {
		t.Damage = uint16(damaged)<<engine.FleetDamageShift | percent&percentMask
		fleet.Damage[slot] = t.Damage
		b.damage = 0
	}
	hit.Damage = t.Damage
}

// throughShips is what a blow does to so many ships with a damage word: how many are left, their new damage in
// 1/500 and the percent of them that have it.
func (b *blow) throughShips(ships int16, before uint16, strength int32, losses *uint16) (left, part int16, percent uint16) {
	damaged, oldPoints := int16(0), int32(0)
	if before>>engine.FleetDamageShift != 0 {
		damaged = max(int16(percentOf(int32(ships), int32(before&percentMask))), 0)
		if damaged == 0 {
			damaged = 1
		}
		if oldPoints = damagePoints(before, strength); oldPoints == 0 {
			oldPoints = 1
		}
	}
	if damaged != 0 {
		whole := ships - damaged
		damaged = b.destroyShips(damaged, strength-oldPoints, losses)
		ships = damaged + whole
	}
	ships = b.destroyShips(ships, strength, losses)
	if b.torpedoes <= 0 {
		b.damage = 0
	}
	count := int32(ships)
	if b.damage != 0 && ships != 0 {
		if damaged != 0 {
			b.damage += int32(damaged)*oldPoints + count - 1
		}
		each := b.damage / count
		if each == 0 {
			each = 1
		}
		part = int16(engine.Idiv32(each*wholeShip+strength-1, strength))
		if part == 0 {
			part = 1
		}
		percent = 100
	} else if damaged != 0 {
		percent = uint16(engine.Idiv32(100*int32(damaged)+count-1, count))
		part = int16(before >> engine.FleetDamageShift)
	}
	return ships, min(part, mostDamage), percent
}

// loseShips takes destroyed ships of a token out of their fleet, with their share of the cargo, which becomes salvage.
func (f *fight) loseShips(t *engine.BattleToken, fleet *engine.Fleet, count uint16) {
	slot := t.DesignSlot
	f.loot.addDesign(f.design(t), f.data)
	rest, lost := *fleet, engine.Fleet{}
	lost.ShipCount[slot] = count
	t.ShipCount = fleet.ShipCount[slot] - count
	rest.ShipCount[slot] = t.ShipCount
	if t.ShipCount == 0 {
		t.Flags &^= tokenAlive
		if countTokens(&rest) == 0 {
			fleet.Flags |= engine.FleetEmpty
			copy(lost.Cargo[:engine.Minerals], rest.Cargo[:])
		}
	}
	lost.Owner = rest.Owner
	gone := fleet.Flags&engine.FleetEmpty != 0
	if !gone {
		lost.Flags |= engine.FleetEmpty
		lost.Version = engine.CurrentRecordVersion
		f.g.ShareOutDamageAndCargo(&rest, &lost, f.data)
	}
	lost.X, lost.Y, lost.PlanetID = rest.X, rest.Y, rest.PlanetID
	salvageLostShips(f.g, f.data, &lost, &f.salvage)
	if !gone {
		*fleet = rest
	}
}

// salvageLostShips: a third of the minerals of destroyed ships, and their cargo, falls on the planet below or
// becomes salvage. A planet gets half of it, with a starbase four fifths; in space a quarter is lost.
func salvageLostShips(g *engine.Game, data *gamedata.Data, lost *engine.Fleet, heap **engine.MapObject) {
	reprice := g.Players[lost.Owner].HasTrait(engine.LesserBleedingEdge)
	var minerals [engine.Minerals]int32
	for slot := range lost.ShipCount {
		ships := int32(lost.Ships(slot))
		if ships <= 0 {
			continue
		}
		design := g.ShipDesigns[lost.Owner][slot]
		if reprice { // without the double price of new parts
			plainDesignPrice(g, data, &design, lost.Owner)
		}
		for kind := range minerals {
			minerals[kind] += ships * int32(design.Minerals[kind]) / 3
		}
	}
	for kind := range minerals {
		minerals[kind] += int32(lost.Cargo[kind])
	}
	if lost.PlanetID != engine.None {
		planet := g.PlanetByID(lost.PlanetID)
		tenths := int32(5)
		if planet.HasStarbase() {
			tenths = 8
		}
		for kind := range minerals {
			planet.SurfaceCargo[kind] += uint32(tenths * minerals[kind] / 10)
		}
		return
	}
	total := int32(0)
	for kind := range minerals {
		minerals[kind] -= minerals[kind] >> 2
		total += minerals[kind]
	}
	if total != 0 {
		addSalvage(g, heap, minerals, lost.Owner, lost.X, lost.Y)
	}
}

// dropQueued takes entries out of the production queue of a planet; a queue without entries goes away.
func dropQueued(p *engine.Planet, drop func(engine.ProdItem) bool) {
	if len(p.Queue) == 0 {
		return
	}
	if p.Queue = slices.DeleteFunc(p.Queue, drop); len(p.Queue) == 0 {
		p.Queue = nil
	}
}

// dropQueuedPackets: a planet lost its mass driver, so no packets are built any more.
func dropQueuedPackets(p *engine.Planet) {
	dropQueued(p, func(i engine.ProdItem) bool {
		return i.Class() == engine.ProdClassPlanet && i.Item() >= engine.ProdPacketIronium && i.Item() <= engine.ProdPacketMixed
	})
}

// dropQueuedShips: a planet lost its dock, so no ships are built any more, and starbases are begun anew.
func dropQueuedShips(p *engine.Planet) {
	dropQueued(p, func(i engine.ProdItem) bool {
		return i.Class() == engine.ProdClassShip && i.Item() < engine.StarbaseDesignBase
	})
	for n, i := range p.Queue {
		if i.Class() == engine.ProdClassShip {
			p.Queue[n] = i.WithPercent(0)
		}
	}
}

// abandonPlanet makes a planet nobody's: no people, queue, defenses, scanner or starbase. What a Claim Adjuster
// made of the environment turns back.
func abandonPlanet(g *engine.Game, p *engine.Planet) {
	if int16(p.Owner) >= 0 && g.Players[p.Owner].PrimaryTrait() == engine.TraitClaimAdjuster {
		p.EnvCurrent = p.EnvOriginal
	}
	p.Owner = engine.None
	p.SurfaceCargo[engine.CargoColonists] = 0
	p.Queue = nil
	p.Installations2 &^= engine.PlanetLeftoverResearchOnly
	p.SetDefenses(0)
	p.SetScanner(engine.PlanetNoScanner)
	p.Flags &^= engine.PlanetHasStarbase
	p.StarbaseLow, p.DriverTarget = 0, 0
}
