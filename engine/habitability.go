package engine

// The floating point constants of the formulas; each is the double that the original has in its data.
const (
	aThird            = 1.0 / 3
	planetValueRound  = 0.9
	racePointsPercent = 0.01
	racePointsImmune  = 11
	aTenth            = 0.1
	half              = 0.5
	resourcesRound    = 0.999
)

// PlanetValue is how good a planet is for a race: 100 is ideal, below 0 nobody can live there.
func PlanetValue(planet *Planet, race *Player) int16 {
	const one, worst = 10000, 15
	squares, outside, factor := int32(0), int32(0), int32(one)
	for axis := range planet.EnvCurrent {
		now := int16(int8(planet.EnvCurrent[axis]))
		ideal, low, high := int16(race.EnvCenter[axis]), int16(race.EnvLow[axis]), int16(race.EnvHigh[axis])
		switch {
		case high < 0: // immune
			squares += one
		case low <= now && now <= high:
			away, reach := Abs16(now-ideal), high-ideal
			if ideal > now {
				reach = ideal - low
			}
			good := int32(100 - Idiv16(int32(away*100), reach))
			squares += good * good
			if outer := 2*away - reach; outer > 0 {
				factor = Idiv32(int32(2*reach-outer)*factor, int32(2*reach))
			}
		case low > now:
			outside += int32(min(low-now, worst))
		default:
			outside += int32(min(now-high, worst))
		}
	}
	if outside != 0 {
		return int16(-outside)
	}
	root := F80FromInt32(squares).Mul(F80FromFloat64(aThird)).Sqrt()
	mean := root.Add(F80FromFloat64(planetValueRound)).Ftol()
	return int16(mean * factor / one)
}
