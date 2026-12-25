package newgame

import (
	"github.com/recompgames/stars-recomp-go/engine"
)

const removedY = 0xff9c // -100, of a planet that is taken out of the table

// wantedPlanets is the number of planets for the size and the density of the universe.
func (g *game) wantedPlanets() int16 {
	const areaPerPlanet, packed = 5000, 3
	size, density := int32(g.size()), int16(g.Header.PlanetDensity)
	count := int16(size * size / areaPerPlanet)
	count += count / 4 * (density - 1)
	if density >= packed {
		count += count / 4
	}
	return min(count, engine.MaxPlanets)
}

// scatterPlanets puts planets at random places, one seventh more than wanted, and thins them out.
func (g *game) scatterPlanets() {
	wanted := g.wantedPlanets()
	places := g.randomPlaces(int(min(wanted/7+wanted, engine.MaxPlanets)))
	sortPlanets(places)
	removed := removeClosePlanets(places)
	for removed < len(places)-int(wanted) {
		if p := &places[g.roll(int16(len(places)))]; p.Y != removedY {
			p.Y = removedY
			removed++
		}
	}
	for _, p := range places {
		if p.Y != removedY {
			g.Positions = append(g.Positions, p)
		}
	}
	g.Header.PlanetCount = uint16(len(g.Positions))
}

func (g *game) randomPlaces(count int) []engine.Point {
	const margin = 10
	reach := g.size() - (2*margin - 1)
	places := make([]engine.Point, count)
	for n := range places {
		places[n].X = g.Random.Below(reach) + engine.UniverseOrigin + margin
		places[n].Y = g.Random.Below(reach) + engine.UniverseOrigin + margin
	}
	return places
}

// removeClosePlanets takes out the planets that are too close to one before them in the sorted table.
func removeClosePlanets(places []engine.Point) (removed int) {
	const spacing = 12
	for n, one := range places {
		if places[n].Y == removedY {
			continue
		}
		for k := n + 1; k < len(places) && places[k].X <= one.X+spacing; k++ {
			if engine.DistanceSquared(one.X, one.Y, places[k].X, places[k].Y) <= spacing*spacing {
				places[k].Y = removedY
				removed++
			}
		}
	}
	return removed
}

// sortPlanets sorts by x with the qsort of the original's compiler: planets with the same x may change places, so
// the order depends on its way of dividing.
func sortPlanets(places []engine.Point) {
	for n := 1; n < len(places); n++ {
		if places[n].X < places[n-1].X {
			sortPart(places)
			return
		}
	}
}

// sortPart divides the table around its first entry, and then the two parts.
func sortPart(p []engine.Point) {
	if len(p) < 2 {
		return
	}
	last := len(p) - 1
	up, down, lowerEnd, upperStart := 0, len(p), 0, last
	for pivot := p[0].X; ; {
		for up++; up != last && p[up].X <= pivot; up++ {
			if p[up].X < pivot {
				lowerEnd = up
			}
		}
		for down--; down != 0 && p[down].X >= pivot; down-- {
			if p[down].X > pivot {
				upperStart = down
			}
		}
		if down <= up {
			break
		}
		p[up], p[down] = p[down], p[up]
		upperStart, lowerEnd = down, up
	}
	p[0], p[down] = p[down], p[0]
	sortPart(p[:lowerEnd+1])
	sortPart(p[upperStart:])
}

// drawPlanetsTogether moves planets towards their nearest neighbours, the more the farther away these are.
func (g *game) drawPlanetsTogether() {
	const stays, fifth, third, half = 12 * 12, 18 * 18, 25 * 25, 40 * 40
	for range g.Positions {
		moved := int(g.roll(int16(len(g.Positions))))
		place := &g.Positions[moved]
		best, nearest := int32(10000000), 0
		for k, other := range g.Positions {
			if distance := engine.DistanceSquared(place.X, place.Y, other.X, other.Y); k != moved && distance < best {
				best, nearest = distance, k
			}
		}
		if best <= stays {
			continue
		}
		own, other := uint16(4), uint16(1)
		if best > third {
			own = 1
		} else if best > fifth {
			own = 2
		}
		if best > half {
			other = 2
		}
		to := g.Positions[nearest]
		place.X = (place.X*own + to.X*other) / (own + other)
		place.Y = (place.Y*own + to.Y*other) / (own + other)
	}
	sortPlanets(g.Positions)
}

// namePlanets gives every planet another name of the 999; the tutorial may use one more.
func (g *game) namePlanets() {
	names := int16(999)
	var used [1000]bool
	for range g.Positions {
		name := g.roll(names)
		for used[name] {
			if name++; name >= names && !(g.option(engine.GameTutorial) && name == names) {
				name = 0
			}
		}
		used[name] = true
		g.PlanetNames = append(g.PlanetNames, uint16(name))
	}
}

func (g *game) makePlanets() {
	g.Planets = make([]engine.Planet, len(g.Positions))
	for n := range g.Planets {
		p := &g.Planets[n]
		p.ID, p.Owner, p.InfoLevel = uint16(n), engine.None, engine.InfoLevelEverything
		p.SetScanner(engine.PlanetNoScanner)
		if !g.option(engine.GameNoRandomEvents) && g.roll(3) == 0 {
			p.Installations2 |= engine.PlanetHasArtifact
		}
		g.makeEnvironment(p)
		g.makeMinerals(p)
	}
}

// makeEnvironment draws gravity, temperature and radiation.
func (g *game) makeEnvironment(p *engine.Planet) {
	const steps, spread, radiationSteps = 90, 10, 99
	for axis := range 2 {
		p.EnvCurrent[axis] = uint8(g.roll(steps)) + 1
		p.EnvCurrent[axis] += uint8(g.roll(spread))
	}
	p.EnvCurrent[2] = uint8(g.roll(radiationSteps)) + 1
	if g.option(engine.GameTutorial) {
		switch p.ID { // two planets of the lessons
		case 5:
			for axis := range p.EnvCurrent {
				p.EnvCurrent[axis] -= 5
			}
		case 11:
			p.EnvCurrent[0] += 20
		}
	}
	p.EnvOriginal = p.EnvCurrent
}

// makeMinerals draws the concentrations: high radiation makes a planet richer, and two planets of three lack
// something.
func (g *game) makeMinerals(p *engine.Planet) {
	const halfRange, least, radiating, rich, full = 45, 31, 90, 99, 100
	for kind := range p.MineralConcentration {
		c := &p.MineralConcentration[kind]
		if g.option(engine.GameMaximumMinerals) {
			*c = full
			continue
		}
		*c = uint8(g.roll(halfRange)+g.roll(halfRange)) + least
		if int8(p.EnvCurrent[2]) >= radiating {
			*c += uint8(g.roll(rich-int16(*c)) / 2)
		}
		if g.option(engine.GameFastStart) && *c < 40 {
			*c += 5
		}
	}
	if g.option(engine.GameMaximumMinerals) {
		return
	}
	chance := g.roll(27)
	switch {
	case chance >= 18:
	case chance >= 9:
		g.makeScarce(p)
	default:
		for chance++; chance < 16; chance <<= 1 {
			g.makeScarce(p)
		}
	}
}

func (g *game) makeScarce(p *engine.Planet) {
	amount := uint8(g.roll(30)) + 1
	p.MineralConcentration[g.roll(engine.Minerals)] = amount
}

// makeStartingMinerals puts minerals on the ground of planet 0; every home world gets a copy of them.
func (g *game) makeStartingMinerals() {
	p := &g.Planets[0]
	for kind, concentration := range p.MineralConcentration {
		amount := g.roll(int16(concentration)*10) + 10
		if amount < 200 {
			amount += g.roll(150) + 155
		}
		if g.option(engine.GameFastStart) {
			amount += amount / 4
		}
		p.SurfaceCargo[kind] = uint32(amount)
	}
}
