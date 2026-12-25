package newgame

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// The templates of ships that players start with, by number.
const (
	shipShadowTransport = iota + 1
	shipPeepingTom
	shipArmedProbe
	shipLongRangeScout
	shipShadowSleuth
	shipTeamster
	shipStalwartDefender
	shipSwashbuckler
	shipSantaMaria
	shipPinta
	shipMayflower
	shipSporeCloud
	shipGadfly
	shipCottonPicker
	shipPotatoBug
	shipLittleHen
	shipChangeOfHeart
	shipSpeedTurtle
)

// makeStartingFleets gives every player ship designs and the first fleets.
func (g *game) makeStartingFleets() {
	for player := range g.Header.PlayerCount {
		for n := range g.ShipDesigns[player] {
			g.ShipDesigns[player][n].Flags |= engine.DesignFree
		}
		p := &g.Players[player]
		home := &g.Planets[p.HomePlanetID]
		g.addScouts(player, home.ID)
		if p.PrimaryTrait() == engine.TraitPacketPhysics {
			setDriverSpeed(home)
		}
		g.addColonyShips(player, home.ID)
		g.addSpecialShips(player, home)
		g.improveDesigns(player)
		if p.LivesInStarbases() {
			home.SetScanner(engine.PlanetNoScanner)
		}
	}
}

// addShips makes a template the player's next design and puts one new fleet of it above a planet for each of count.
func (g *game) addShips(player, planet uint16, template, count int) {
	p := &g.Players[player]
	slot := p.DesignCount
	p.DesignCount++
	d := &g.ShipDesigns[player][slot]
	*d = engine.DesignFromTemplate(&g.Data.Hulls.ShipTemplates[template])
	setDesignNumber(d, slot)
	for range count {
		g.addShip(player, planet, slot)
	}
}

func (g *game) addShip(player, planet uint16, slot uint8) {
	d := &g.ShipDesigns[player][slot]
	d.TotalRemaining++
	d.TotalBuilt++
	f := g.CreateFleet(player, planet)
	f.ShipCount[slot] = 1
	f.Fuel = uint32(g.FleetFuelCapacity(f))
}

func (g *game) addScouts(player, home uint16) {
	p := &g.Players[player]
	add := func(template int) { g.addShips(player, home, template, 1) }
	switch p.PrimaryTrait() {
	case engine.TraitPacketPhysics:
		add(shipLongRangeScout)
	case engine.TraitWarMonger:
		add(shipArmedProbe)
		if p.TechLevels[engine.TechConstruction] >= 3 {
			add(shipStalwartDefender)
			add(shipGadfly)
		}
	case engine.TraitJackOfAllTrades:
		add(shipArmedProbe)
		add(shipLongRangeScout)
	case engine.TraitSuperStealth:
		if p.TechLevels[engine.TechEnergy] >= 2 {
			add(shipShadowSleuth)
		} else {
			add(shipPeepingTom)
		}
		if !p.IsComputer() {
			add(shipShadowTransport)
		}
	default:
		add(shipPeepingTom)
	}
}

func (g *game) addColonyShips(player, home uint16) {
	switch g.Players[player].PrimaryTrait() {
	case engine.TraitHyperExpansion:
		g.addShips(player, home, shipSporeCloud, 3)
	case engine.TraitInterstellarTraveler:
		g.addShips(player, home, shipMayflower, 1)
	case engine.TraitAlternateReality:
		g.addShips(player, home, shipPinta, 1)
	default:
		g.addShips(player, home, shipSantaMaria, 1)
	}
}

func (g *game) addSpecialShips(player uint16, home *engine.Planet) {
	p := &g.Players[player]
	add := func(template int) { g.addShips(player, home.ID, template, 1) }
	switch p.PrimaryTrait() {
	case engine.TraitSpaceDemolition:
		add(shipLittleHen)
		add(shipSpeedTurtle)
	case engine.TraitClaimAdjuster:
		add(shipChangeOfHeart)
	case engine.TraitInterstellarTraveler:
		add(shipStalwartDefender)
		add(shipSwashbuckler)
		if g.hasSecondPlanets() {
			g.addSecondPlanet(player, home)
		}
	case engine.TraitPacketPhysics:
		if g.hasSecondPlanets() {
			g.addSecondPlanet(player, home)
		}
	case engine.TraitJackOfAllTrades:
		if p.TechLevels[engine.TechConstruction] >= 4 {
			add(shipSwashbuckler)
		} else {
			add(shipTeamster)
		}
		add(shipStalwartDefender)
		add(shipCottonPicker)
	}
	if p.HasTrait(engine.LesserAdvancedRemoteMining) && !p.HasTrait(engine.LesserOnlyBasicRemoteMining) {
		g.addShips(player, home.ID, shipPotatoBug, 2)
	}
}

// setDriverSpeed sets the lowest warp but one of the mass driver.
func setDriverSpeed(p *engine.Planet) {
	p.DriverTarget = p.DriverTarget&^engine.TargetWarpMask | 1<<engine.TargetWarpShift
}

// findSecondPlanet gives a free planet between 15 and 23 percent of the universe's width away from the home world,
// else the closest one that is not.
func (g *game) findSecondPlanet(home *engine.Planet) *engine.Planet {
	size := int32(g.size())
	low, high := size*15/100, size*23/100
	var chosen, closest *engine.Planet
	best, found := int32(10000000), int16(0)
	at := g.Positions[home.ID]
	for n := range g.Planets {
		p, to := &g.Planets[n], g.Positions[n]
		if p.Owner != engine.None {
			continue
		}
		distance := engine.DistanceSquared(to.X, to.Y, at.X, at.Y)
		if distance >= low*low && distance <= high*high {
			if found++; g.roll(found) == 0 {
				chosen = p
			}
		} else if chosen == nil && distance < best {
			best, closest = distance, p
		}
	}
	if chosen == nil {
		return closest
	}
	return chosen
}

// makeHabitable changes a planet until it is worth 10 percent to the player; after 100 tries it gets the environment
// of the home world, even when the last try was good.
func (g *game) makeHabitable(p *engine.Planet, race *engine.Player, home *engine.Planet) {
	const worth, most = 10, 100
	tries := 0
	for ; tries < most && engine.PlanetValue(p, race) < worth; tries++ {
		for axis := range p.EnvOriginal {
			p.EnvOriginal[axis] = uint8(g.roll(97)) + 2
		}
		p.EnvCurrent = p.EnvOriginal
	}
	if tries == most {
		p.EnvCurrent, p.EnvOriginal = home.EnvCurrent, home.EnvOriginal
	}
}

// addSecondPlanet gives races with stargates or packets another planet, with a starbase and two fifths of the colonists.
func (g *game) addSecondPlanet(player uint16, home *engine.Planet) {
	p := g.findSecondPlanet(home)
	setDriverSpeed(p)
	g.makeHabitable(p, &g.Players[player], home)
	p.Owner = player
	p.Flags |= engine.PlanetHasStarbase
	p.StarbaseLow = p.StarbaseLow&^engine.StarbaseDesignMask | 1
	p.Installations2 &^= engine.PlanetHasArtifact
	p.SetFactories(4)
	p.SetMines(10)
	colonists := home.SurfaceCargo[engine.CargoColonists]
	p.SurfaceCargo[engine.CargoColonists] = colonists * 2 / 5
	setPopulationEstimate(p)
	for kind := range engine.Minerals {
		p.SurfaceCargo[kind] = uint32(g.roll(200)) + 100
	}
	p.SetScanner(0)
	home.SurfaceCargo[engine.CargoColonists] = colonists * 4 / 5
	setPopulationEstimate(home)
	g.addShip(player, p.ID, 0)
}

// betterParts gives the parts to try in a slot, best first, when it holds one of the simplest parts of its kind.
func betterParts(s engine.DesignSlot, hull uint16, radiation int8) []uint8 {
	const colonizer, standsRadiation = 15, 85
	if s.Item > 1 {
		return nil
	}
	switch s.Category {
	case engine.PartsEngines:
		if s.Item != 1 {
			return nil
		}
		if hull == colonizer && radiation != -1 && radiation < standsRadiation {
			return []uint8{4, 2, 3} // without the engine that harms colonists
		}
		return []uint8{10, 4, 2, 3}
	case engine.PartsScanners:
		return []uint8{4, 2, 1}
	case engine.PartsShields, engine.PartsArmor:
		return []uint8{2, 1}
	case engine.PartsBeams:
		return []uint8{3, 1}
	case engine.PartsTorpedoes, engine.PartsBombs:
		if s.Item == 0 {
			return []uint8{1}
		}
	case engine.PartsRobots:
		return []uint8{2, 0}
	}
	return nil
}

// improveDesigns puts the best parts that the player can build into the first designs.
func (g *game) improveDesigns(player uint16) {
	p := &g.Players[player]
	for n := range p.DesignCount {
		d := &g.ShipDesigns[player][n]
		for k := range d.SlotCount {
			s := &d.Slots[k]
			parts := betterParts(*s, d.Hull, p.EnvCenter[2])
			usable := func(item uint8) bool { return g.ItemUsable(s.Category, item, player) == engine.UsableNow }
			if best := slices.IndexFunc(parts, usable); best >= 0 {
				s.Item = parts[best]
			}
		}
	}
}
