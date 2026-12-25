package engine

import "github.com/recompgames/stars-recomp-go/gamedata"

// Colonists are in hundreds here; Planet.ColonistHundredths has the rest.

func colonists(p *Planet) int32 { return int32(p.SurfaceCargo[CargoColonists]) }

// PlanetCapacity is how many colonists planet id can hold for a player. Like the original it looks at the
// planet in the table, also where the caller works on a changed copy.
func (g *Game) PlanetCapacity(id, player uint16) int32 {
	const smallestValue, lowest = 5, 500
	planet, race := g.PlanetByID(id), &g.Players[player]
	if planet == nil {
		return 0
	}
	var people int32
	if race.LivesInStarbases() {
		if planet.Owner != player || !planet.HasStarbase() {
			return 0
		}
		hull := g.StarbaseDesigns[player][planet.StarbaseSlot()].Hull
		people = g.Data.Rules.ColonistsByStarbaseHull[hull-FirstStarbaseHull]
	} else {
		people = lowest
		if value := PlanetValue(planet, race); value >= smallestValue {
			people = int32(value) * 100
		}
		switch race.PrimaryTrait() {
		case TraitHyperExpansion:
			people -= people / 2
		case TraitJackOfAllTrades:
			people += people / 5
		}
	}
	if race.HasTrait(LesserOnlyBasicRemoteMining) {
		people += people / 10
	}
	return people
}

// peopleOf gives the colonists of a planet, now or after a year of growth.
func (g *Game) peopleOf(p *Planet, nextYear bool) int32 {
	if nextYear {
		return colonists(p) + g.PopulationChange(p)
	}
	return colonists(p)
}

// fullWorks is the number of mines or factories that a planet full of people can use.
func (g *Game) fullWorks(p *Planet, player uint16, attr int) int16 {
	race := &g.Players[player]
	works := int32(race.Attrs[attr]) * g.PlanetCapacity(p.ID, player) / 100
	switch {
	case race.LivesInStarbases():
		return 0
	case works < 10:
		return 10
	}
	return int16(works)
}

// maxWorks is the number that the colonists can operate.
func (g *Game) maxWorks(p *Planet, player uint16, nextYear bool, attr int) int16 {
	race := &g.Players[player]
	works := min(int32(race.Attrs[attr])*g.peopleOf(p, nextYear)/100, int32(g.fullWorks(p, player, attr)))
	switch {
	case race.LivesInStarbases():
		return 0
	case int16(works) <= 0:
		return 1
	}
	return int16(works)
}

// FullMines, FullFactories and FullDefenses are the numbers that a planet full of people can use.
func (g *Game) FullMines(p *Planet, player uint16) int16 {
	return g.fullWorks(p, player, RaceAttrMinesOperated)
}
func (g *Game) FullFactories(p *Planet, player uint16) int16 {
	return g.fullWorks(p, player, RaceAttrFactoriesOperated)
}
func (g *Game) FullDefenses(p *Planet, player uint16) int16 {
	if g.Players[player].LivesInStarbases() {
		return 0
	}
	return min(max(PlanetValue(p, &g.Players[player])*4, 10), 100)
}

// MaxMines, MaxFactories and MaxDefenses are the numbers that the colonists can operate now, or with
// nextYear after a year of growth.
func (g *Game) MaxMines(p *Planet, player uint16, nextYear bool) int16 {
	return g.maxWorks(p, player, nextYear, RaceAttrMinesOperated)
}
func (g *Game) MaxFactories(p *Planet, player uint16, nextYear bool) int16 {
	return g.maxWorks(p, player, nextYear, RaceAttrFactoriesOperated)
}
func (g *Game) MaxDefenses(p *Planet, player uint16, nextYear bool) int16 {
	const crew, most = 25, 1000
	manned := int16(min((g.peopleOf(p, nextYear)+crew-1)/crew, most))
	return min(manned, g.FullDefenses(p, player))
}

// OperatedMines is the number of mines at work; for alternate reality the root of the colonists.
func (g *Game) OperatedMines(p *Planet) int16 {
	switch {
	case p.Owner == None:
		return 0
	case g.Players[p.Owner].LivesInStarbases():
		return int16(F80FromInt32(colonists(p)).Sqrt().Ftol())
	}
	return min(int16(p.Mines()), g.MaxMines(p, p.Owner, false))
}

// OperatedFactories is the number of factories at work.
func (g *Game) OperatedFactories(p *Planet) int16 {
	if p.Owner == None || g.Players[p.Owner].LivesInStarbases() {
		return 0
	}
	return min(int16(p.Factories()), g.MaxFactories(p, p.Owner, false))
}

// PlanetResources is what a planet makes in a year for a player, 1 at least where people live. People above
// the capacity work half, those above twice the capacity not at all.
func (g *Game) PlanetResources(p *Planet, player uint16) int16 {
	const worstValue = 25
	people := colonists(p)
	if people == 0 {
		return 0
	}
	race := &g.Players[player]
	if capacity := g.PlanetCapacity(p.ID, player); capacity < people {
		people = min((people-capacity)/2+capacity, 2*capacity)
	}
	each := int32(race.Attrs[RaceAttrColonistsPerResource])
	var resources int16
	if race.LivesInStarbases() {
		energy, value := max(int32(race.TechLevels[TechEnergy]), 1), max(int32(PlanetValue(p, race)), worstValue)
		made := F80FromInt32(people).Div(F80FromInt32(each)).Mul(F80FromInt32(energy)).Sqrt()
		made = made.Mul(F80FromInt32(value)).Mul(F80FromFloat64(aTenth))
		resources = int16(made.Add(F80FromFloat64(resourcesRound)).Ftol())
	} else {
		factories := int32(min(int16(p.Factories()), g.MaxFactories(p, player, false)))
		resources = int16(Idiv32(people, each)) + int16((int32(race.Attrs[RaceAttrFactoryOutput])*factories+9)/10)
	}
	if resources == 0 {
		return 1
	}
	return resources
}

// PopulationChange is how many colonists (in hundreds) a planet gets or loses in a year.
func (g *Game) PopulationChange(p *Planet) int32 {
	whole, _ := g.growth(p)
	return whole
}

// GrowPopulation lets a year of growth happen and returns the change.
func (g *Game) GrowPopulation(p *Planet) int32 {
	whole, rest := g.growth(p)
	p.SurfaceCargo[CargoColonists] += uint32(whole)
	p.SetColonistHundredths(rest)
	return whole
}

func (g *Game) growth(p *Planet) (whole int32, rest uint8) {
	if p.Owner == None || colonists(p) == 0 {
		return 0, p.ColonistHundredths()
	}
	race := &g.Players[p.Owner]
	value := PlanetValue(p, race)
	capacity := int32(0)
	if value >= 0 {
		capacity = g.PlanetCapacity(p.ID, p.Owner)
	}
	return populationChange(colonists(p), p.ColonistHundredths(), value, race.GrowthPercent()*value, capacity)
}

// populationChange works in hundredths of a unit. On a bad planet a tenth of its negative value in percent dies.
func populationChange(colonists int32, hundredths uint8, value, normalRate int16, capacity int32) (whole int32, rest uint8) {
	const aboutFull, big = 10, 10000000
	var change int32
	if value < 0 {
		change = -max(-int32(value)*colonists/10, 1)
	} else {
		if colonists >= capacity && colonists < capacity+aboutFull {
			return 0, hundredths
		}
		rate := crowdedRate(int32(normalRate), colonists, capacity)
		change = rate / 100 * colonists
		if change < big {
			change = rate * colonists / 100
		}
		if change == 0 {
			change = 1
		}
	}
	whole = change / 100
	left := int16(hundredths) + int16(change%100)
	if left >= 100 && value >= 0 {
		whole++
		left -= 100
	} else if left < 0 {
		whole--
		left += 100
	}
	return whole, uint8(left)
}

// crowdedRate: a planet more than a quarter full grows slower, and above its capacity people die.
func crowdedRate(rate, colonists, capacity int32) int32 {
	if capacity/4 >= colonists {
		return rate
	}
	filled := Idiv32(colonists*1000, capacity)
	if colonists < capacity {
		return (1000 - filled) * (1000 - filled) * rate / (750 * 750)
	}
	return max(99-filled/10, -300) * 4
}

// NoRobots makes MineralOutput mine with the planet's own mines.
const NoRobots int32 = -1

// MineralOutput is how much of each mineral (kT) is mined on a planet in a year, by its own mines
// (NoRobots) or by robots with the given rate. Without owner or colonists the mines give -1 of each.
// A part of a kT becomes a whole one by chance; the original draws only when there is such a part, and only
// while a turn is made: random is nil for a forecast. With mine set the planet is changed.
// The own mines of a planet of alternate reality include the fleets of its owner that mine there.
func (g *Game) MineralOutput(p *Planet, robots int32, random *Random, mine bool) [Minerals]int32 {
	const leastOfHomeWorld = 30
	byFleet := robots != NoRobots
	alternateReality := p.Owner != None && g.Players[p.Owner].LivesInStarbases()
	rate, factor := robots, int32(10)
	if !byFleet {
		if p.Owner == None || colonists(p) == 0 {
			return [Minerals]int32{-1, -1, -1}
		}
		rate = int32(g.OperatedMines(p))
		if !alternateReality {
			factor = int32(g.Players[p.Owner].Attrs[RaceAttrMineOutput])
		}
	}
	var output [Minerals]int32
	for n := range output {
		concentration := int32(p.MineralConcentration[n])
		if p.Flags&PlanetHomeWorld != 0 && (!byFleet || alternateReality) {
			concentration = max(concentration, leastOfHomeWorld)
		}
		mined, amount := concentration*rate, concentration*rate
		if !byFleet {
			amount = factor * mined / 10
		}
		output[n] = wholeKT(amount, random)
		if mine {
			p.SurfaceCargo[n] += uint32(output[n])
			p.useUpMineral(n, mined/100)
		}
	}
	if !alternateReality || byFleet {
		return output
	}
	for _, f := range g.Fleets {
		if len(f.Waypoints) > 1 {
			continue
		}
		rate := g.miningRateAt(f, p, p.Owner)
		if rate <= 0 {
			continue
		}
		for n, amount := range g.MineralOutput(p, rate, random, mine) {
			output[n] += amount
		}
		if mine {
			f.Flags &^= FleetStayed
		}
	}
	return output
}

// miningRateAt is the rate of the robots of a fleet when it mines this planet for that player, else 0.
func (g *Game) miningRateAt(f *Fleet, p *Planet, owner uint16) int32 {
	if f.PlanetID != p.ID || f.Owner != owner || f.Flags&FleetEmpty != 0 || f.Waypoints[0].Task() != TaskRemoteMining {
		return 0
	}
	return g.FleetMiningRate(f)
}

// FleetMiningRate is what a fleet with mining robots takes out of a planet each year, in percent of the
// concentration.
func (g *Game) FleetMiningRate(f *Fleet) int32 {
	const orbitalAdjuster, most = 7, 4000
	total := int32(0)
	for slot := range f.ShipCount {
		if f.Ships(slot) <= 0 {
			continue
		}
		design, rate := &g.ShipDesigns[f.Owner][slot], int32(0)
		for _, s := range design.Slots[:design.SlotCount] {
			if s.Category == PartsRobots && s.Item < orbitalAdjuster {
				rate += int32(g.Data.Parts[gamedata.PartMiningRobots][s.Item].Value) * int32(s.Count)
			}
		}
		total += int32(f.Ships(slot)) * rate
	}
	return min(total, most)
}

func wholeKT(hundredths int32, random *Random) int32 {
	amount, rest := hundredths/100, hundredths%100
	if rest != 0 && random != nil && int32(random.Below(100)) < rest {
		amount++
	}
	return amount
}

func (p *Planet) useUpMineral(mineral int, mined int32) {
	c, f := UseUpMineral(p.MineralConcentration[mineral], p.MineralFraction[mineral], mined)
	p.MineralConcentration[mineral], p.MineralFraction[mineral] = c, f
}

// UseUpMineral makes a mineral rarer as it is mined and returns the new concentration and fraction. mined is
// in units of the concentration. The fraction is in 1/256 of a point; 0 is a whole one.
func UseUpMineral(concentration, fraction uint8, mined int32) (uint8, uint8) {
	const wholePoint, ktOfAPoint = 256, 12500
	for mined > 0 && concentration > 1 {
		left := int32(fraction)
		if left == 0 {
			left = wholePoint
		}
		speed := int32(concentration)
		switch {
		case speed > 100:
			speed = 100
		case speed < 5:
			speed = 10
		case speed < 25:
			speed = 25
		}
		rest := left * ktOfAPoint / wholePoint / speed
		if rest > mined {
			rest = min(max((rest-mined)*wholePoint/(ktOfAPoint/speed), 1), left-1)
			if rest == 0 {
				concentration--
			}
			return concentration, uint8(rest)
		}
		concentration--
		fraction = 0
		mined -= rest
	}
	return concentration, fraction
}
