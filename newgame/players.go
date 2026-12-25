package newgame

import "github.com/recompgames/stars-recomp-go/engine"

const traitRandomRace = 30 // of Player.TraitBits: the race is made up when the game is made

// setStartingTechnology gives a player the technology of the race.
func (g *game) setStartingTechnology(p *engine.Player) {
	p.TurnFlags, p.SpecialParts = 0, 0
	p.TechLevels, p.TechProgress = [engine.TechFields]int8{}, [engine.TechFields]uint32{}
	level := &p.TechLevels
	switch p.PrimaryTrait() {
	case engine.TraitSuperStealth:
		level[engine.TechElectronics] = 5
	case engine.TraitWarMonger:
		level[engine.TechWeapons], level[engine.TechPropulsion], level[engine.TechEnergy] = 6, 1, 1
	case engine.TraitClaimAdjuster:
		*level = [engine.TechFields]int8{1, 1, 1, 2, 0, 6}
	case engine.TraitSpaceDemolition:
		level[engine.TechPropulsion], level[engine.TechBiotechnology] = 2, 2
	case engine.TraitPacketPhysics:
		level[engine.TechEnergy] = 4
	case engine.TraitInterstellarTraveler:
		level[engine.TechPropulsion], level[engine.TechConstruction] = 5, 5
	case engine.TraitAlternateReality:
		level[engine.TechEnergy] = 1
	case engine.TraitJackOfAllTrades:
		*level = [engine.TechFields]int8{3, 3, 3, 3, 3, 3}
	}
	if p.HasTrait(engine.LesserHeadStart) {
		least := int8(3)
		if p.PrimaryTrait() == engine.TraitJackOfAllTrades {
			least = 4
		}
		for field := range level {
			if p.Attrs[engine.RaceAttrResearchCosts+field] == 0 {
				level[field] = max(level[field], least)
			}
		}
	}
	if p.HasTrait(engine.LesserCheapEngines) {
		level[engine.TechPropulsion]++
	}
	if p.HasTrait(engine.LesserFuelEfficiency) && !g.option(engine.GameTutorial) {
		level[engine.TechPropulsion]++
	}
}

// preparePlayers deals the home worlds out at random and makes the random races.
func (g *game) preparePlayers(homes []uint16) {
	for n := range homes {
		p, other := &g.Players[n], int(g.roll(int16(len(homes)-n)))+n
		homes[n], homes[other] = homes[other], homes[n]
		if p.HasTrait(traitRandomRace) {
			randomizeRace(p, g.Data, &g.Random)
		}
		g.setStartingTechnology(p)
	}
}

func (g *game) makeHomeWorlds(homes []uint16) {
	for n, number := range homes {
		p, home := &g.Players[n], &g.Planets[number]
		g.settleHomeWorld(uint16(n), home)
		points := min(engine.RacePoints(p, g.Data), mostPoints)
		if p.IsComputer() {
			points = mostPoints
		}
		g.addColonists(p, home)
		spendLeftoverPoints(p, home, points)
		if p.LivesInStarbases() {
			home.SetFactories(0)
			home.SetMines(0)
			home.SetDefenses(0)
		}
		g.resetPlayer(uint16(n), home)
		g.makeStarbases(uint16(n), home)
	}
}

// settleHomeWorld makes the home world as every player gets it: like planet 0, but never with too little in the ground.
func (g *game) settleHomeWorld(player uint16, home *engine.Planet) {
	home.Owner = player
	home.Flags |= engine.PlanetHasStarbase | engine.PlanetHomeWorld
	home.Installations2 &^= engine.PlanetHasArtifact
	home.SetFactories(10)
	home.SetMines(10)
	home.SetDefenses(10)
	home.SurfaceCargo[engine.CargoColonists] = 250
	if g.Players[player].HasTrait(engine.LesserLowStartingPopulation) {
		home.SurfaceCargo[engine.CargoColonists] = 175
	}
	setPopulationEstimate(home)
	least := uint8(30)
	if g.TutorialRuns {
		least = 25
	}
	model := &g.Planets[0]
	for kind := range engine.Minerals {
		home.SurfaceCargo[kind] = model.SurfaceCargo[kind]
		home.MineralConcentration[kind] = max(model.MineralConcentration[kind], least)
	}
	home.SetScanner(0)
}

// setPopulationEstimate stores what others see of the population: a quarter of the colonists.
func setPopulationEstimate(p *engine.Planet) {
	const mask = engine.PopulationEstimateMask
	p.PopulationEstimate = p.PopulationEstimate&^mask | uint16(p.SurfaceCargo[engine.CargoColonists])>>2&mask
}

// addColonists gives more colonists to computer players of the highest level, and in a game with a fast start.
func (g *game) addColonists(p *engine.Player, home *engine.Planet) {
	const expert, estimateBits, quarterBits = 3, 0xf000, 0x3ff
	colonists := &home.SurfaceCargo[engine.CargoColonists]
	if p.IsComputer() && p.AILevel() >= expert {
		*colonists += *colonists / 10
	}
	if g.option(engine.GameFastStart) {
		*colonists = *colonists * uint32((p.GrowthPercent()+5)*2) / 10
		home.PopulationEstimate = home.PopulationEstimate&quarterBits<<2 | home.PopulationEstimate&estimateBits
	}
}

// spendLeftoverPoints improves the home world with the advantage points that the race did not use, in the way it chose.
func spendLeftoverPoints(p *engine.Player, home *engine.Planet, points int16) {
	const concentrations, mines, factories, defenses, tough = 1, 2, 3, 4, 2
	switch p.Attrs[engine.RaceAttrSparePoints] {
	case concentrations:
		spendOnConcentrations(home, points)
	case mines:
		home.SetMines(home.Mines() + uint16(points>>1))
	case factories:
		home.SetFactories(home.Factories() + uint16(points/5))
	case defenses:
		home.SetDefenses(home.Defenses() + uint16((points+5)/10))
	default:
		spendOnMinerals(home, points)
		if p.IsComputer() && p.AILevel() >= tough {
			spendOnConcentrations(home, points)
		}
	}
}

// spendOnMinerals adds minerals on the ground, most of the scarcest one.
func spendOnMinerals(home *engine.Planet, points int16) {
	iron, boron, german := home.SurfaceCargo[engine.CargoIronium], home.SurfaceCargo[engine.CargoBoranium], home.SurfaceCargo[engine.CargoGermanium]
	amount := points * 10
	quarter := amount >> 2
	scarcest := engine.CargoGermanium
	if boron > iron && german > iron {
		scarcest = engine.CargoIronium
	} else if boron <= iron && boron < german {
		scarcest = engine.CargoBoranium
	}
	home.SurfaceCargo[scarcest] += uint32(quarter + amount&3)
	for kind := range engine.Minerals {
		home.SurfaceCargo[kind] += uint32(quarter)
	}
}

// spendOnConcentrations adds to the concentrations, most to the lowest one.
func spendOnConcentrations(home *engine.Planet, points int16) {
	c := &home.MineralConcentration
	amount := points / 2
	if points > 0 && points < 3 {
		amount = 1
	}
	lowest := 0
	for kind := range c {
		if c[lowest] > c[kind] {
			lowest = kind
		}
	}
	c[lowest] += uint8(amount)
	for kind := range c {
		c[kind] += uint8((amount + 1) / 2)
	}
}

// resetPlayer sets what the player's record says at the start, and gives the home world the ideal environment of
// the race, with any value on an axis that does not matter to it.
func (g *game) resetPlayer(player uint16, home *engine.Planet) {
	const personResearch, sameField = 15, 6 << 4
	p := &g.Players[player]
	p.PlayerID, p.HomePlanetID = uint8(player), home.ID
	for axis := range home.EnvOriginal {
		low, high := int16(p.EnvLow[axis]), int16(p.EnvHigh[axis])
		value := low + (high-low)/2
		if high == -1 {
			value = g.roll(99) + 1
		}
		home.EnvOriginal[axis] = uint8(value)
	}
	home.EnvCurrent = home.EnvOriginal
	if !p.IsComputer() {
		p.ResearchPercent = personResearch
	}
	p.ResearchFields, p.ResearchLastYear, p.Rank = sameField|engine.TechEnergy, 0, 0
	clear(p.Relations[:g.Header.PlayerCount])
	p.FleetAndSBCounts &= engine.PlayerFleetCountMask
	p.AddStarbaseDesigns(1)
}

func setDesignNumber(d *engine.ShipDesign, number uint8) {
	d.Flags = d.Flags&^engine.DesignNumberMask | number<<engine.DesignNumberShift
}

// hasSecondPlanets: in a tiny universe no race starts with two planets.
func (g *game) hasSecondPlanets() bool { return g.Header.UniverseSize > 0 }

// makeStarbases gives a player the first starbase designs: one above the home world, and what the primary trait
// adds to it.
func (g *game) makeStarbases(player uint16, home *engine.Planet) {
	const gateBase, colonyBase, massDriver, stargate = 2, 3, 7, 0
	designs := &g.StarbaseDesigns[player]
	for n := range designs {
		if n < len(g.Data.Hulls.StarbaseTemplates) {
			designs[n] = engine.DesignFromTemplate(&g.Data.Hulls.StarbaseTemplates[n])
		}
		if n > 0 {
			designs[n].Flags |= engine.DesignFree
		}
	}
	first, second := &designs[0], &designs[1]
	first.TotalBuilt, first.TotalRemaining = 1, 1
	add := func(d *engine.ShipDesign, built uint32) {
		d.Flags &^= engine.DesignFree
		d.TotalBuilt, d.TotalRemaining = built, built
		g.Players[player].AddStarbaseDesigns(1)
	}
	switch g.Players[player].PrimaryTrait() {
	case engine.TraitPacketPhysics:
		first.Slots[0].Item, first.Slots[0].Count = massDriver, 1
		if g.hasSecondPlanets() {
			add(second, 1)
		}
	case engine.TraitInterstellarTraveler:
		if g.option(engine.GameTutorial) {
			return
		}
		first.Slots[0].Item, first.Slots[0].Count = stargate, 1
		if g.hasSecondPlanets() {
			*second = designs[gateBase]
			setDesignNumber(second, engine.StarbaseDesignBase+1)
			add(second, 1)
		}
	case engine.TraitAlternateReality:
		*second = *first
		setDesignNumber(second, engine.StarbaseDesignBase+1)
		*first = designs[colonyBase]
		setDesignNumber(first, engine.StarbaseDesignBase)
		add(first, 0)
		home.StarbaseLow = home.StarbaseLow&^engine.StarbaseDesignMask | 1
	}
}
