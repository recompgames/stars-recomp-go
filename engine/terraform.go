package engine

import "github.com/recompgames/stars-recomp-go/gamedata"

// axisLimits gives the lowest and the highest value that one axis can be brought to; -1: not in that direction.
func axisLimits(now, original, ideal, reach int16, better bool) (low, high int16) {
	low, high = original-reach, original+reach
	if now <= low {
		low = -1
	} else {
		low = max(low, 1)
	}
	if now >= high {
		high = -1
	} else {
		high = min(high, 99)
	}
	if better { // only towards the ideal value, and not past it
		if ideal <= now {
			high = -1
		}
		if ideal >= now {
			low = -1
		}
		if low != -1 {
			low = max(low, ideal)
		}
		if high != -1 {
			high = min(high, ideal)
		}
		return low, high
	}
	// only the direction that ends farther away; none when the planet is as far away already
	var awayLow, awayHigh int16
	if low != -1 {
		awayLow = Abs16(low - ideal)
	}
	if high != -1 {
		awayHigh = Abs16(high - ideal)
	}
	away := Abs16(now - ideal)
	farEnough := away >= awayLow && away >= awayHigh
	if farEnough || awayHigh > awayLow {
		low = -1
	}
	if farEnough || awayHigh <= awayLow {
		high = -1
	}
	return low, high
}

// TerraformLimits is how far a player can terraform a planet: towards the ideal values of the race or, when
// better is false, away from them. A limit is -1 where nothing can be done; ok tells whether anything can.
func (g *Game) TerraformLimits(planet *Planet, player uint16, better bool) (lowest, highest [3]int16, ok bool) {
	const totalItems, axisItems = 8, 4
	var reach [3]int16
	best := func(first, count int) (int16, bool) {
		for n := first + count - 1; n >= first; n-- {
			if g.ItemUsable(PartsTerraforming, uint8(n), player) == UsableNow {
				return g.Data.Parts[gamedata.PartTerraforming][n].Value, true
			}
		}
		return 0, false
	}
	if value, found := best(0, totalItems); found {
		reach = [3]int16{value, value, value}
	}
	for axis := range reach {
		if value, found := best(totalItems+axis*axisItems, axisItems); found {
			reach[axis] = max(reach[axis], value)
		}
	}
	race := &g.Players[player]
	for axis := range reach {
		lowest[axis], highest[axis] = -1, -1
		if reach[axis] != 0 && race.EnvLow[axis] != -1 {
			lowest[axis], highest[axis] = axisLimits(int16(int8(planet.EnvCurrent[axis])), int16(int8(planet.EnvOriginal[axis])), int16(race.EnvCenter[axis]), reach[axis], better)
		}
		ok = ok || lowest[axis] != -1 || highest[axis] != -1
	}
	return lowest, highest, ok
}

// TerraformStepsLeft is by how many points a player can still improve a planet, all axes together.
func (g *Game) TerraformStepsLeft(planet *Planet, player uint16) (steps int16) {
	lowest, highest, _ := g.TerraformLimits(planet, player, true)
	for axis, now := range planet.EnvCurrent {
		if lowest[axis] != -1 {
			steps += int16(int8(now)) - lowest[axis]
		}
		if highest[axis] != -1 {
			steps += highest[axis] - int16(int8(now))
		}
	}
	return steps
}

// BestTerraformAxis is the axis where a point of terraforming changes the value of a planet most for its
// owner: its number from 1, negative when the value has to go down, 0 when nothing can be done.
func (g *Game) BestTerraformAxis(planet *Planet, better bool) int16 {
	if planet.Owner == None {
		return 0
	}
	lowest, highest, ok := g.TerraformLimits(planet, planet.Owner, better)
	if !ok {
		return 0
	}
	owner := &g.Players[planet.Owner]
	value, best := PlanetValue(planet, owner), 0
	var effect [3]int16
	for axis := range effect {
		limit, now := lowest[axis], int16(int8(planet.EnvCurrent[axis]))
		if limit == -1 {
			limit = highest[axis]
		}
		if limit == -1 {
			continue
		}
		planet.EnvCurrent[axis] = uint8(limit)
		change := Abs16(PlanetValue(planet, owner) - value)
		effect[axis] = Idiv16(int32(change*100), Abs16(now-limit)) + 1
		planet.EnvCurrent[axis] = uint8(now)
		if effect[best] < effect[axis] {
			best = axis
		}
	}
	if lowest[best] != -1 {
		return int16(-1 - best)
	}
	return int16(best + 1)
}
