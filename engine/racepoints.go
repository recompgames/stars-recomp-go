package engine

import "github.com/recompgames/stars-recomp-go/gamedata"

// axisSamples are the values of one environment axis that are looked at.
type axisSamples struct{ low, width, count int16 }

func samplesOf(race *Player, axis int, terraforming int16) axisSamples {
	const immuneValue, samples = 50, 11
	if race.EnvCenter[axis] < 0 {
		return axisSamples{immuneValue, samples, 1}
	}
	low := max(int16(race.EnvLow[axis])-terraforming, 0)
	return axisSamples{low, min(int16(race.EnvHigh[axis])+terraforming, 100) - low, samples}
}

// value is one of the values, after the planet has been terraformed. change becomes the distance that is
// left to the ideal value; it stays as it was when nothing can be done.
func (s axisSamples) value(center, n, terraforming int16, change *int16) uint8 {
	value := s.low
	if n > 0 {
		value += Idiv16(int32(n*s.width), s.count-1)
	}
	if terraforming == 0 || center < 0 {
		return uint8(value)
	}
	switch missing := center - value; {
	case Abs16(missing) <= terraforming:
		*change = 0
	case missing < 0:
		*change = missing + terraforming
	default:
		*change = missing - terraforming
	}
	return uint8(center - *change)
}

// weighAxis is what the sum over an axis counts: the more, the wider the axis is.
func weighAxis(race *Player, axis int, s axisSamples, sum float64) F80 {
	weight := F80FromFloat64(racePointsImmune)
	if race.EnvCenter[axis] >= 0 {
		weight = F80FromInt32(int32(s.width)).Mul(F80FromFloat64(racePointsPercent))
	}
	return weight.Mul(F80FromFloat64(sum))
}

// ratePlanets rates all planets that the race could find, terraformed by so much.
func ratePlanets(race *Player, terraforming int16, weight int32, changes *[3]int16) F80 {
	var planet Planet
	var axes [3]axisSamples
	for axis := range axes {
		axes[axis] = samplesOf(race, axis, terraforming)
	}
	sample := func(axis int, n int16) {
		planet.EnvCurrent[axis] = axes[axis].value(int16(race.EnvCenter[axis]), n, terraforming, &changes[axis])
	}
	gravitySum := 0.0
	for i := range axes[0].count {
		sample(0, i)
		temperatureSum := 0.0
		for j := range axes[1].count {
			sample(1, j)
			sum := int32(0)
			for k := range axes[2].count {
				sample(2, k)
				value := int32(PlanetValue(&planet, race))
				if all := changes[0] + changes[1] + changes[2]; all > terraforming {
					value = max(value-int32(all-terraforming), 0)
				}
				sum += value * value * weight
			}
			if race.EnvCenter[2] < 0 {
				sum *= racePointsImmune
			} else {
				sum = sum * int32(axes[2].width) / 100
			}
			temperatureSum = F80FromInt32(sum).Add(F80FromFloat64(temperatureSum)).Float64()
		}
		gravitySum = weighAxis(race, 1, axes[1], temperatureSum).Add(F80FromFloat64(gravitySum)).Float64()
	}
	return weighAxis(race, 0, axes[0], gravitySum)
}

// RateEnvironment tells how good the planets of a universe are for a race: at the start, after some
// terraforming, and after all that is possible.
func RateEnvironment(race *Player) int32 {
	var changes [3]int16
	var rating F80
	for _, stage := range [...]struct {
		normal, total int16
		weight        int32
	}{{0, 0, 7}, {5, 8, 5}, {15, 17, 6}} {
		terraforming := stage.normal
		if race.HasTrait(LesserTotalTerraforming) {
			terraforming = stage.total
		}
		rating = ratePlanets(race, terraforming, stage.weight, &changes).Add(F80FromFloat64(rating.Float64()))
	}
	return rating.Mul(F80FromFloat64(aTenth)).Add(F80FromFloat64(half)).Ftol()
}

// RacePoints counts the advantage points that a race has left; below 0 it is not allowed.
func RacePoints(race *Player, data *gamedata.Data) int16 {
	return int16(racePointsBeforeDivision(race, data) / 3)
}

func racePointsBeforeDivision(race *Player, data *gamedata.Data) int32 {
	attr := func(n int) int16 { return int16(race.Attrs[n]) }
	growth := min(max(int16(race.GrowthRate), 1), 20)
	rating := RateEnvironment(race) / 2000

	points := startingPoints(growth) - rating*growthWeight(growth)/24
	immunities := 0
	for _, center := range race.EnvCenter {
		if center < 0 {
			immunities++
		} else {
			points += int32(Abs16(int16(center)-50)) * 4
		}
	}
	if immunities > 1 {
		points -= 150
	}
	points += factoryGrowthPoints(attr, growth, immunities) + int32(colonistPoints(attr(RaceAttrColonistsPerResource))) + int32(factoryPoints(attr))
	if race.HasTrait(LesserLightFactories) {
		points -= 175
	}
	points += int32(minePoints(attr)) - int32(data.Rules.RacePointsPrimaryTraits[race.PrimaryTrait()])
	points += lesserTraitPoints(race, data) + researchPoints(attr, data)
	if race.HasTrait(LesserHeadStart) {
		points -= 180
	}
	if race.LivesInStarbases() && attr(RaceAttrResearchCosts) == 2 { // it lives on its energy technology
		points -= 100
	}
	return points
}

func startingPoints(growth int16) int32 {
	const start = 1650
	switch {
	case growth <= 5:
		return start + (6-int32(growth))*4200
	case growth <= 9:
		return [...]int32{5250, 3900, 2250, 1875}[growth-6]
	}
	return start
}

func growthWeight(growth int16) int32 {
	switch {
	case growth <= 5:
		return int32(growth)
	case growth <= 13:
		return int32(2*growth - 5)
	case growth < 20:
		return int32(3 * (growth - 6))
	}
	return 45
}

// factoryGrowthPoints: many good factories cost more for a race that grows fast.
func factoryGrowthPoints(attr func(int) int16, growth int16, immunities int) int32 {
	operated, output := attr(RaceAttrFactoriesOperated), attr(RaceAttrFactoryOutput)
	if operated <= 10 && output <= 10 {
		return 0
	}
	operated, output = max(operated-9, 1), max(output-9, 1)
	if attr(RaceAttrPrimaryTrait) == TraitHyperExpansion {
		output *= 3
	} else {
		output *= 2
	}
	divisor := int32(9)
	if immunities >= 2 {
		divisor = 2
	}
	return -(int32(output) * int32(operated) * int32(growth) / divisor)
}

func colonistPoints(colonists int16) int16 {
	switch {
	case colonists <= 7:
		return -2400
	case colonists == 8:
		return -1260
	case colonists == 9:
		return -600
	}
	return (min(colonists, 25) - 10) * 120
}

// twoSided is for a number that costs more on one side of its normal value than on the other.
func twoSided(below, forBelow, forAbove int16) int16 {
	if below > 0 {
		return below * forBelow
	}
	return below * forAbove
}

func factoryPoints(attr func(int) int16) int16 {
	// how far each number is below its normal value
	output, cost, operated := 10-attr(RaceAttrFactoryOutput), 10-attr(RaceAttrFactoryCost), 10-attr(RaceAttrFactoriesOperated)
	points := twoSided(output, 100, 121)
	if cost < 0 {
		points += cost * -55
	} else {
		points += cost * cost * -60
	}
	points += twoSided(operated, 40, 35)
	if points > 700 {
		points = (points-700)/3 + 700
	}
	switch {
	case operated < -14:
		points -= 360
	case operated < -11:
		points += (operated + 7) * 45
	case operated <= -7:
		points += (operated + 6) * 30
	}
	if output <= -3 {
		points += (output + 2) * 60
	}
	return points
}

func minePoints(attr func(int) int16) int16 {
	output, cost, operated := 10-attr(RaceAttrMineOutput), 3-attr(RaceAttrMineCost), 10-attr(RaceAttrMinesOperated)
	forCost := int16(-360)
	if cost <= 0 {
		forCost = cost*-65 + 80
	}
	return twoSided(output, 100, 169) + forCost + twoSided(operated, 40, 35)
}

// lesserTraitPoints: each trait has its price; many of them, or many more of one kind than of the other, cost more.
func lesserTraitPoints(race *Player, data *gamedata.Data) int32 {
	var points, good, bad int32
	for trait, price := range data.Rules.RacePointsLesserTraits {
		if !race.HasTrait(uint(trait)) {
			continue
		}
		if price < 0 {
			good++
		} else {
			bad++
		}
		points += int32(price)
	}
	if all := good + bad; all > 4 {
		points -= all * (all - 4) * 10
	}
	if bad-good > 3 {
		points -= (bad - good - 3) * 60
	}
	if good-bad > 3 {
		points -= (good - bad - 3) * 40
	}
	if race.HasTrait(LesserNoAdvancedScanners) {
		switch race.PrimaryTrait() {
		case TraitPacketPhysics:
			points -= 280
		case TraitSuperStealth:
			points -= 200
		case TraitJackOfAllTrades:
			points -= 40
		}
	}
	return points
}

func researchPoints(attr func(int) int16, data *gamedata.Data) int32 {
	cheap := int16(0)
	for field := range TechFields {
		cheap += attr(RaceAttrResearchCosts+field) - 1
	}
	switch {
	case cheap > 0:
		points := int32(cheap * cheap * -130)
		if cheap == 6 {
			points += 1430
		} else if cheap == 5 {
			points += 520
		}
		return points
	case cheap == 0:
		return 0
	}
	points := int32(data.Rules.RacePointsResearch[int(-cheap)])
	if cheap < -4 && attr(RaceAttrColonistsPerResource) < 10 {
		points -= 190
	}
	return points
}
