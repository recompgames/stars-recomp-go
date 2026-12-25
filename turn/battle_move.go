package turn

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const (
	boardLast   = 9 // the board has 10 rows and columns
	noSquare    = 255
	worstRating = 30000000
)

func squareOf(x, y int16) uint8 { return uint8(y<<4 | x&15) }
func onBoard(n int16) int16     { return max(0, min(n, boardLast)) }

// squareDistance is how many steps it is from one square to another; a step can be diagonal.
func squareDistance(a, b uint8) int16 {
	return max(engine.Abs16(int16(a&15)-int16(b&15)), engine.Abs16(int16(a>>4)-int16(b>>4)))
}

// isEnemy: other is in the battle and belongs to one of the enemies.
func isEnemy(t, other *engine.BattleToken, enemies playerSet) bool {
	return isAlive(other) && other.Owner != t.Owner && enemies&playerBit(uint16(other.Owner)) != 0
}

// isTarget tells whether a token is one of a kind of targets of a battle plan.
func isTarget(t *engine.BattleToken, kind uint8) bool {
	role := t.TacticAndRole >> 4
	switch kind {
	case 1:
		return true
	case 2:
		return t.Kind == tokenStarbase
	case 4:
		return role == roleBomber || role == roleFreighter
	case 5:
		return role >= roleUnarmed && role <= roleFreighter
	case 3, 6, 7:
		return role == kind
	}
	return false
}

func mainTargets(t *engine.BattleToken) uint8  { return t.Targets & 15 }
func otherTargets(t *engine.BattleToken) uint8 { return t.Targets >> 4 }

// lackingStrength is what the damaged ships of a token lack of their strength, as a negative number.
func lackingStrength(t *engine.BattleToken, strength int32) int32 {
	lacking := int32(t.Damage>>engine.FleetDamageShift) * strength / -10
	lacking = lacking * int32(t.Damage&engine.FleetDamagePercentMask) / 10
	return int32(t.ShipCount) * lacking / 500
}

// estimateDamage is what all weapons of a token that reach another one would do to it. Mostly averages, but
// torpedoHits can draw random numbers here too (one ship with a slot of one torpedo). With anyDistance the
// weapons that do not reach count for a part, and the damage can be more than the target can take.
func (f *fight) estimateDamage(t, target *engine.BattleToken, distance int16, anyDistance bool) int32 {
	if !anyDistance && int16(t.WeaponRanges&15) < distance {
		return 0
	}
	total, ships := int32(0), int32(t.ShipCount)
	d := f.design(t)
	for _, slot := range d.Slots[:d.SlotCount] {
		if !isWeapon(slot) {
			continue
		}
		weapon := engine.PartRecord(f.data, slot.Category, slot.Item)
		reach := weaponRange(t, weapon)
		if reach < distance && !anyDistance {
			continue
		}
		var damage int32
		count, power := int32(slot.Count), int32(weapon.Power)
		if slot.Category == engine.PartsBeams {
			damage = count * power
			if t.BeamPower != 0 {
				damage = percentOf(damage, int32(t.BeamPower))
			}
			if distance > 0 && reach > 0 {
				damage += damage * int32(distance) / -10 / int32(reach)
			}
			damage = pastDeflectors(target, damage)
			// QUIRK: the shields of one enemy ship times the ships that shoot, not the ships of the enemy.
			if weapon.Kind&beamOnlyShields != 0 {
				damage = min(damage, ships*int32(target.Shields))
			}
		} else {
			shots := ships * count * 200
			hits := f.torpedoHits(shots, target, weapon.Kind, int16(t.ComputerAccuracy))
			damage = hits * power / 200
			if target.Shields != 0 {
				damage += (shots - hits) * power / 1600
			}
		}
		if reach < distance {
			damage = max(engine.Idiv32(damage, int32(distance)+10-int32(reach)), count)
		}
		if slot.Category == engine.PartsBeams {
			damage *= ships
		}
		total += damage
	}
	if !anyDistance {
		total = min(total, f.health(target))
	}
	return total
}

// health is the damage that a token can take.
func (f *fight) health(t *engine.BattleToken) int32 {
	strength := int32(f.design(t).Strength)
	health := int32(t.ShipCount) * (strength + int32(t.Shields))
	if t.Damage != 0 && health > 0 {
		health = max(health+lackingStrength(t, strength), 1)
	}
	return health
}

func (f *fight) hasMainTarget(t *engine.BattleToken, enemies playerSet) bool {
	for n := range f.tokens {
		if other := &f.tokens[n]; isEnemy(t, other, enemies) && isTarget(other, mainTargets(t)) {
			return true
		}
	}
	return false
}

// rangeAgainstHulls is the longest range of the beams that do more than take shields down, -1 without any.
func (f *fight) rangeAgainstHulls(t *engine.BattleToken) int16 {
	longest := int16(-1)
	d := f.design(t)
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Category == engine.PartsBeams && slot.Count != 0 {
			if weapon := engine.PartRecord(f.data, slot.Category, slot.Item); weapon.Kind&beamOnlyShields == 0 {
				longest = max(longest, weapon.Value)
			}
		}
	}
	return longest
}

// findTargetSquare looks for an enemy to go to. radius is how many squares around it the token looks at; found
// is the square of the nearest enemy that it can damage, or noSquare when there is none or one can be reached now.
func (f *fight) findTargetSquare(t *engine.BattleToken, enemies playerSet) (radius int16, found uint8) {
	const shieldBeamRange = 3
	steps, longest, shortest := stepsLeft(t), uint16(t.WeaponRanges&15), uint16(t.WeaponRanges>>4)
	reach, kind := longest+steps, otherTargets(t)
	if f.hasMainTarget(t, enemies) {
		kind = mainTargets(t)
	}
	hullRange := longest
	if longest == shieldBeamRange {
		hullRange = uint16(f.rangeAgainstHulls(t))
	}
	if shortest < longest && (tacticOf(t) == tacticMostDamage || tacticOf(t) == tacticNetDamage) {
		reach = shortest + steps
	}
	nearest := uint16(10)
	found = noSquare
	for n := range f.tokens {
		other := &f.tokens[n]
		if !isEnemy(t, other, enemies) || !isTarget(other, kind) {
			continue
		}
		distance := uint16(squareDistance(t.Square, other.Square))
		if stepsLeft(other) >= steps {
			distance++
		}
		if distance <= reach && (other.Shields != 0 || longest == hullRange || steps+hullRange >= distance) {
			return int16(steps), noSquare
		}
		if nearest <= distance || f.estimateDamage(t, other, 0, false) <= 0 {
			continue
		}
		nearest, found = distance, other.Square
	}
	return 1, found
}

// rateExchange is how bad an exchange of shots is for a token with a certain tactic; less is better.
func rateExchange(done, taken int32, tactic uint8) int32 {
	switch tactic {
	case tacticDisengage, tacticLeastDamageToSelf:
		return taken
	case tacticDisengageIfChallenged, tacticMostDamage:
		return -done
	case tacticNetDamage, tacticDamageRatio:
		if done == 0 {
			return taken
		}
		if ratio := engine.Idiv32(-done*100, taken+1); ratio < 0 {
			return ratio
		}
		return -1
	}
	return 0
}

// distancesTo are the distances to a square that an enemy can have after it has moved, too.
func distancesTo(enemy *engine.BattleToken, square uint8, steps uint16) (nearest, farthest int16) {
	distance := squareDistance(enemy.Square, square)
	if stepsLeft(enemy) < steps {
		return distance, distance
	}
	nearest, farthest = max(distance-1, 0), distance
	for across := int16(-1); across <= 1; across += 2 {
		for down := int16(-1); down <= 1; down += 2 {
			corner := squareOf(onBoard(int16(enemy.Square&15)+across), onBoard(int16(enemy.Square>>4)+down))
			farthest = max(farthest, squareDistance(square, corner))
		}
	}
	return nearest, farthest
}

// rateSquare is how bad it is for a token to be on a square, when each enemy chooses the distance that its own
// tactic likes best; less is better. An exchange that no enemy would choose leaves the numbers of the enemy before.
func (f *fight) rateSquare(t *engine.BattleToken, square uint8, mainTarget bool, enemies playerSet) int32 {
	kind := otherTargets(t)
	if mainTarget {
		kind = mainTargets(t)
	}
	var mostDone, allTaken, chosenDone, chosenTaken int32
	for n := range f.tokens {
		enemy := &f.tokens[n]
		if !isEnemy(t, enemy, enemies) {
			continue
		}
		nearest, farthest := distancesTo(enemy, square, stepsLeft(t))
		wanted := isTarget(enemy, kind)
		best := int32(worstRating)
		for distance := nearest; distance <= farthest; distance++ {
			done := int32(0)
			if wanted {
				done = f.estimateDamage(t, enemy, distance, false)
			}
			taken := f.estimateDamage(enemy, t, distance, tacticOf(t) == tacticDisengage)
			if rating := rateExchange(taken, done, tacticOf(enemy)); rating <= best {
				best, chosenDone, chosenTaken = rating, done, taken
			}
		}
		mostDone = max(mostDone, chosenDone)
		allTaken += chosenTaken
	}
	return rateExchange(mostDone, allTaken, tacticOf(t))
}

// position is where a token is, and the ratings of the squares around it: x - 1 (three values of y), x, x + 1.
type position struct {
	x, y    int16
	ratings [9]int32
}

// bestSquare is the best square within radius, the nearest of equals; chance decides between equals at the
// same distance.
func (f *fight) bestSquare(t *engine.BattleToken, p *position, radius int16, enemies playerSet, mainTarget bool) (chosen uint8, best int32) {
	bestDistance, equals := int16(0), int16(0)
	chosen, best = t.Square, worstRating
	for x := onBoard(p.x - radius); x <= onBoard(p.x+radius); x++ {
		for y := onBoard(p.y - radius); y <= onBoard(p.y+radius); y++ {
			square := squareOf(x, y)
			rating := f.rateSquare(t, square, mainTarget, enemies)
			if tacticOf(t) == tacticDisengage { // it keeps away from its friends, and rather moves than stays
				for n := range f.tokens {
					if f.tokens[n].Square == square && f.tokens[n].Owner == t.Owner {
						rating += 2
					}
				}
				if t.Square == square {
					rating--
				}
			}
			distance := squareDistance(t.Square, square)
			if distance <= 1 {
				p.ratings[(x-p.x)*3+y-p.y+4] = rating
			}
			if rating > best || rating == best && distance > bestDistance {
				continue
			}
			if rating == best && distance == bestDistance {
				equals++
				if f.g.Random.Below(equals) != 0 {
					continue
				}
			} else {
				equals, best, bestDistance = 1, rating, distance
			}
			chosen = square
		}
	}
	return chosen, best
}

// bestOfThree is the best of three squares beside each other, as -1, 0 or 1; chance decides between equals.
func (f *fight) bestOfThree(ratings [3]int32) int16 {
	best, equals := min(ratings[0], ratings[1], ratings[2]), int16(0)
	for _, rating := range ratings {
		if rating == best {
			equals++
		}
	}
	skip := f.g.Random.Below(equals)
	for n, rating := range ratings {
		if rating == best {
			if skip == 0 {
				return int16(n) - 1
			}
			skip--
		}
	}
	return 2
}

// stepTowards is the first step to a square that is more than one step away.
func (f *fight) stepTowards(p *position, square uint8) uint8 {
	across, down := int16(square&15)-p.x, int16(square>>4)-p.y
	x, y := int16(-1), int16(-1) // the diagonal step
	if across > 0 {
		x = 1
	}
	if down > 0 {
		y = 1
	}
	at := func(x, y int16) int32 { return p.ratings[(x+1)*3+y+1] }
	switch {
	case across == 0:
		x = f.bestOfThree([3]int32{at(-1, y), at(0, y), at(1, y)})
	case down == 0:
		y = f.bestOfThree([3]int32{at(x, -1), at(x, 0), at(x, 1)})
	case engine.Abs16(across) != engine.Abs16(down):
		// The diagonal step, or the straight one along the longer way when that is better.
		straightX, straightY := x, int16(0)
		if engine.Abs16(down) > engine.Abs16(across) {
			straightX, straightY = 0, y
		}
		diagonal, straight := at(x, y), at(straightX, straightY)
		if straight < diagonal || straight == diagonal && f.g.Random.Below(2) != 0 {
			x, y = straightX, straightY
		}
	}
	return squareOf(p.x+x, p.y+y)
}

// moveToken makes one step, to the best square around the token or towards the nearest enemy.
func (f *fight) moveToken(t *engine.BattleToken) {
	enemies := f.enemies[t.Owner]
	p := position{x: int16(t.Square & 15), y: int16(t.Square >> 4)}
	for n := range p.ratings {
		p.ratings[n] = worstRating
	}
	mainTarget := f.hasMainTarget(t, enemies)
	radius, found := f.findTargetSquare(t, enemies)
	square, best := f.bestSquare(t, &p, radius, enemies, mainTarget)
	if found != noSquare {
		square = found
	}
	if squareDistance(t.Square, square) > 1 {
		square = f.stepTowards(&p, square)
	}
	if best != worstRating && square&15 <= boardLast && square>>4 <= boardLast {
		t.Square = square
	}
	t.Flags |= tokenRoundBit
}

// stepsInRound is how many squares a token moves in a round. The speed counts quarters of a square; the odd
// quarters are spread over the rounds.
func stepsInRound(speed, round uint16) uint16 {
	steps, turn := (speed+2)>>2, round&3
	if speed&3 == 0 && round&1 == 0 || speed&3 == 1 && turn != 2 || speed&3 == 3 && turn == 0 {
		steps++
	}
	return steps
}

// addStep begins a step of the recording; its square is not set.
func (f *fight) addStep(n int) *files.BattleSteps {
	moves := f.tokens[n].Flags >> tokenMovesShift & 15
	f.steps = append(f.steps, files.BattleSteps{BattleStep: engine.BattleStep{Stack: uint8(n), Target: uint8(n), RoundAndMoves: uint8(f.round&15 | moves<<4)}})
	return &f.steps[len(f.steps)-1]
}

func (f *fight) dropStep() { f.steps = f.steps[:len(f.steps)-1] }

// takeStep is one step of a token. A token that disengages leaves the battle when it has made enough moves.
func (f *fight) takeStep(n int) {
	t, step := &f.tokens[n], f.addStep(n)
	flees, oldSquare := tacticOf(t) == tacticDisengage, t.Square
	if flees {
		if t.Flags&tokenMovesMask == 0 {
			step.Square = noSquare
			t.Flags &^= tokenAlive
			return
		}
		t.Flags -= 1 << tokenMovesShift
	}
	f.moveToken(t)
	t.Flags -= 1 << tokenStepsShift
	if t.Square == oldSquare && !flees && t.FirstInitiative != noWeapon {
		f.dropStep()
	} else {
		step.Square = t.Square
	}
}

// luckyMass decides who moves first: the luck of the round makes the mass up to 14 percent more or less.
func luckyMass(t *engine.BattleToken) uint16 {
	luck := int32(t.Flags&tokenLuckMask>>tokenLuckShift) - 7
	return uint16(int32(t.Mass) + int32(t.Mass)*luck*2/100)
}

// moveTokens moves the tokens in three passes, the heaviest first. In the first pass only those with three
// steps move, in the last one all that have any.
// QUIRK: tokens with a lucky mass above 30000 never move, nor do tokens of mass 0.
func (f *fight) moveTokens() {
	const starbaseMass, moreThanAny = 0xffff, 30000
	for steps := uint16(3); steps > 0; steps-- {
		for mass := uint16(moreThanAny); mass != 0; {
			next := uint16(0)
			for n := range f.tokens {
				t := &f.tokens[n]
				if !isAlive(t) || t.Mass == starbaseMass {
					continue
				}
				this := luckyMass(t)
				if this > next && this < mass && stepsInRound(uint16(t.Speed&15), f.round) != 0 {
					next = this
				}
				if this == mass && stepsLeft(t) >= steps {
					f.takeStep(n)
				}
			}
			mass = next
		}
	}
}
