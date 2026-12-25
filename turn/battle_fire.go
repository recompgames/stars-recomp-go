package turn

import (
	"math"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// Part.Kind of a beam, and BattleHit.Effects.
const (
	beamOnlyShields = 1
	beamHitsAll     = 2

	hitBeam          = 1
	hitBlueBeam      = 2 // of power 200 and more
	hitTorpedo       = 4
	hitAllDeflected  = 64
	hitSomeDeflected = 128
)

func withCapacitors(t *engine.BattleToken, damage int32) int32 {
	if t.BeamPower != 0 {
		return percentOf(damage, int32(t.BeamPower))
	}
	return damage
}

func pastDeflectors(target *engine.BattleToken, damage int32) int32 {
	if target.BeamDamageTaken < 100 {
		return percentOf(damage, int32(target.BeamDamageTaken))
	}
	return damage
}

// torpedoHits is how many of some torpedoes hit. Up to 200 of them have their own luck, more hit as the odds
// say. Computers and jammers cancel each other out.
func (f *fight) torpedoHits(torpedoes int32, target *engine.BattleToken, accuracy, computer int16) int32 {
	if torpedoes == 0 || accuracy == 0 {
		return 0
	}
	chance := hitChance(int32(accuracy), int32(target.Jamming), int32(computer))
	switch {
	case chance >= 100:
		return torpedoes
	case torpedoes > 200:
		return percentOf(torpedoes, chance)
	}
	hits := int32(0)
	for range torpedoes {
		if int32(f.g.Random.Below(100)) < chance {
			hits++
		}
	}
	return hits
}

// hitChance is an accuracy in percent with a computer that betters it against jammers, at least 1.
func hitChance(accuracy, jamming, computer int32) int32 {
	if jamming != 0 && computer != 0 {
		jamming, computer = max(jamming-computer, 0), max(computer-jamming, 0)
	}
	if computer != 0 {
		accuracy = percentOf(accuracy-100, 100-computer) + 100
	} else if jamming != 0 {
		accuracy = percentOf(accuracy, 100-jamming)
	}
	return max(accuracy, 1)
}

// battery is the weapons of one slot of a token while they fire.
type battery struct {
	t       *engine.BattleToken
	step    *files.BattleSteps
	weapon  *gamedata.Part
	slot    engine.DesignSlot
	reach   int16
	enemies playerSet
	missile bool // it does double damage to a target without shields
}

// fireAll fires all weapons, those with the highest initiative first. The result is the players that are left.
func (f *fight) fireAll() playerSet {
	players := playerSet(math.MaxUint16) // without any weapon the battle goes on
	for initiative := int(f.highest); initiative >= int(f.lowest); initiative-- {
		if !f.initiatives[initiative] {
			continue
		}
		n := len(f.tokens) - 1
		for ; n >= 0; n-- {
			t := &f.tokens[n]
			if int(t.FirstInitiative) > initiative || int(t.LastInitiative) < initiative {
				continue
			}
			if players = f.playersAlive(); atMostOne(players) {
				break
			}
			if !isAlive(t) {
				continue
			}
			f.addStep(n).Square = t.Square
			if f.fireWeapons(n, int16(initiative)) {
				t.Flags &^= tokenRoundBit
			} else {
				f.dropStep()
			}
		}
		f.staleWord = uint16(n)
	}
	return players
}

// fireWeapons fires the weapons of a token that have a certain initiative; the result is whether it hit something.
func (f *fight) fireWeapons(n int, initiative int16) bool {
	t, step := &f.tokens[n], &f.steps[len(f.steps)-1]
	d := f.design(t)
	for _, slot := range d.Slots[:d.SlotCount] {
		if !isWeapon(slot) {
			continue
		}
		weapon := engine.PartRecord(f.data, slot.Category, slot.Item)
		if weaponInitiative(t, weapon) != initiative {
			continue
		}
		const firstMissile, lastMissile = 8, 11
		b := battery{t: t, step: step, weapon: weapon, slot: slot, reach: weaponRange(t, weapon), enemies: f.enemies[t.Owner],
			missile: slot.Item >= firstMissile && slot.Item <= lastMissile}
		switch {
		case slot.Category == engine.PartsTorpedoes:
			f.fireTorpedoes(&b)
		case weapon.Kind&beamHitsAll != 0:
			f.fireAtAll(&b)
		default:
			f.fireBeams(&b)
		}
	}
	return len(step.Hits) != 0
}

func (b *battery) reaches(other *engine.BattleToken) bool {
	return isEnemy(b.t, other, b.enemies) && squareDistance(other.Square, b.t.Square) <= b.reach
}

// beamStrength is the damage of all beams of the slot.
func (b *battery) beamStrength() int32 {
	return int32(b.t.ShipCount) * int32(b.weapon.Power) * int32(b.slot.Count)
}

func (f *fight) hitWithBeams(b *battery, n int, damage int32) (left int32) {
	effects := uint8(hitBeam)
	if b.weapon.Power >= 200 {
		effects = hitBlueBeam
	}
	return f.hitToken(b.step, n, blow{damage: damage, effects: effects, onlyShields: b.weapon.Kind&beamOnlyShields != 0, torpedoes: math.MaxInt32})
}

// fireAtAll: some beams hit every enemy in range with their full power.
func (f *fight) fireAtAll(b *battery) {
	damage := withCapacitors(b.t, b.beamStrength())
	for n := range f.tokens {
		other := &f.tokens[n]
		if b.reaches(other) && (isTarget(other, mainTargets(b.t)) || isTarget(other, otherTargets(b.t))) {
			f.hitWithBeams(b, n, pastDeflectors(other, damage))
		}
	}
}

// torpedoEffort is how many torpedoes, in hundredths, it takes to destroy a target, as the original reckons
// it; 0: they cannot.
func (b *battery) torpedoEffort(target *engine.BattleToken, shields, hull int32) int32 {
	computer, jamming, accuracy := int32(b.t.ComputerAccuracy), int32(target.Jamming), int32(b.weapon.Kind)
	if jamming <= computer {
		accuracy += percentOf(computer-jamming, 100-accuracy)
	} else {
		accuracy += (jamming - computer) * accuracy / -100
	}
	if accuracy <= 0 {
		return 0
	}
	perHit := accuracy
	if b.missile {
		perHit *= 2
	}
	forShields := engine.Idiv32(shields*100, accuracy/2+(100-accuracy)/8)
	hullLeft := forShields*accuracy/-200 + hull
	return min(engine.Idiv32(hullLeft*100, perHit)+forShields, engine.Idiv32(hull*200, accuracy))
}

// attraction is how good a target is: what it has cost for each point of damage that it takes to destroy it;
// 0: the weapon does nothing to it.
// QUIRK: the cost of the ships is reckoned with 16 bits.
func (f *fight) attraction(b *battery, target *engine.BattleToken) int32 {
	d := f.design(target)
	cost := int32((d.Resources+d.Minerals[engine.CargoBoranium])*target.ShipCount) * 100
	shields := int32(target.ShipCount) * int32(target.Shields)
	hull := f.hull(target)
	if b.slot.Category == engine.PartsTorpedoes {
		effort := b.torpedoEffort(target, shields, max(hull, 1))
		if effort <= 0 {
			return 0
		}
		return max(cost/effort, 1)
	}
	cost = pastDeflectors(target, cost)
	switch {
	case b.weapon.Kind&beamOnlyShields == 0:
		return max(engine.Idiv32(cost*100, max(hull, 1)+shields+1), 1)
	case shields <= 0:
		return 0
	}
	return (cost*100 + shields - 1) / shields
}

// hull is the damage that the ships of a token can take without their shields.
func (f *fight) hull(t *engine.BattleToken) int32 {
	strength := int32(f.design(t).Strength)
	hull := int32(t.ShipCount) * strength
	if t.Damage != 0 {
		hull += lackingStrength(t, strength)
	}
	return hull
}

// bestTarget is the number of the best target in range, one of the main targets if there is any; -1: there is none.
func (f *fight) bestTarget(b *battery) int {
	for _, kind := range []uint8{mainTargets(b.t), otherTargets(b.t)} {
		best, chosen := int32(0), -1
		for n := range f.tokens {
			other := &f.tokens[n]
			if !b.reaches(other) || !isTarget(other, kind) {
				continue
			}
			if attraction := f.attraction(b, other); attraction > best {
				best, chosen = attraction, n
			}
		}
		if chosen >= 0 {
			return chosen
		}
	}
	return -1
}

// beamsLeft: the part of the beams that was not needed for one target can be used for the next one.
func beamsLeft(beams, left, fired int32) int32 {
	const needsFloat = 65536
	if left <= 0 || fired <= 0 {
		return 0
	}
	var rest int32
	if beams >= needsFloat || left >= needsFloat {
		rest = engine.F80FromInt32(beams).Div(engine.F80FromInt32(fired)).Mul(engine.F80FromInt32(left)).Ftol()
	} else {
		rest = beams * left / fired
	}
	return min(beams-1, rest)
}

// fireBeams fires at one target after the other until nothing is left.
func (f *fight) fireBeams(b *battery) {
	for beams := b.beamStrength(); ; {
		n := f.bestTarget(b)
		if n < 0 {
			return
		}
		target := &f.tokens[n]
		distance := squareDistance(b.t.Square, target.Square)
		damage := beamDamage(b.t, target, beams, distance, b.weapon.Value)
		beams = beamsLeft(beams, f.hitWithBeams(b, n, damage), damage)
		if beams <= 0 {
			return
		}
	}
}

// beamDamage is what beams do to a target: a tenth of their power is lost on the way to the end of the range.
func beamDamage(t, target *engine.BattleToken, beams int32, distance, reach int16) int32 {
	damage := pastDeflectors(target, withCapacitors(t, beams))
	if distance > 0 && reach > 0 {
		damage = percentOf(damage, 100-int32(distance)*10/int32(reach))
	}
	return damage
}

// enoughTorpedoes: when there are more torpedoes than it takes, only so many are fired that the target is destroyed.
func enoughTorpedoes(torpedoes, hits, power, shields, hull int32, ships int16) (fewerHits, misses int32) {
	for fired := ships; ; {
		fewerHits = engine.Idiv32(hits*int32(fired)+torpedoes-1, torpedoes)
		misses = int32(fired) - fewerHits
		left := max(shields-misses*power/8, 0)
		damage := fewerHits * power / 2
		if left -= damage; left < 0 {
			damage -= left
		}
		fired++
		if damage >= hull || int32(fired) > torpedoes {
			return fewerHits, misses
		}
	}
}

// fireTorpedoes fires at one target after the other until nothing is left. Half the damage of a hit goes to the
// shields first, and a miss does an eighth of its damage to them.
func (f *fight) fireTorpedoes(b *battery) {
	for torpedoes := int32(b.t.ShipCount) * int32(b.slot.Count); ; {
		n := f.bestTarget(b)
		if n < 0 {
			return
		}
		target := &f.tokens[n]
		hits := f.torpedoHits(torpedoes, target, b.weapon.Kind, int16(b.t.ComputerAccuracy))
		misses := torpedoes - hits
		shields, hull, power := int32(target.ShipCount)*int32(target.Shields), f.hull(target), int32(b.weapon.Power)
		if b.missile && shields <= 0 {
			power *= 2
		}
		if ships := int16(target.ShipCount); int32(ships) < torpedoes && hits*power > hull {
			hits, misses = enoughTorpedoes(torpedoes, hits, power, shields, hull, ships)
		}
		if splash := misses * power / 8; splash > 0 {
			f.hitToken(b.step, n, blow{damage: splash, effects: hitTorpedo | hitSomeDeflected, onlyShields: true, torpedoes: math.MaxInt32})
		}
		half, fired := hits*power/2, hits+misses
		f.hitToken(b.step, n, blow{damage: half, hullDamage: half, effects: hitTorpedo, torpedoes: fired})
		if torpedoes -= fired; torpedoes <= 0 {
			return
		}
	}
}
