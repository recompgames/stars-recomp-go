package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// ForecastNever is the answer of Forecast for what is not built in 99 years.
const ForecastNever = 100

// Forecast tells in which years from now the first and the last piece of entry target of the queue of a planet
// get built, found by playing the years on a copy. Automatic alchemy that is not the last entry gives -1 and
// -1: it only makes minerals for the entry behind it.
func Forecast(g *engine.Game, planet *engine.Planet, target int) (first, last int16) {
	y, p := &year{Game: g}, *planet
	p.Queue = slices.Clone(planet.Queue)
	var remainder engine.ProdItem
	for now := int16(1); now < ForecastNever; now++ {
		y.MineralOutput(&p, engine.NoRobots, nil, true)
		var stock payment
		for kind := range engine.Minerals {
			stock[kind] = int32(p.SurfaceCargo[kind])
		}
		resources := int32(y.PlanetResources(&p, p.Owner))
		if p.Installations2&engine.PlanetLeftoverResearchOnly == 0 {
			resources -= int32(y.Players[p.Owner].ResearchPercent) * resources / 100
		}
		stock[costResources] = resources
		if y.forecastYear(&p, target, now, &stock, &remainder, &first, &last) {
			return first, last
		}
		for kind := range engine.Minerals {
			p.SurfaceCargo[kind] = uint32(stock[kind])
		}
		y.GrowPopulation(&p)
	}
	if first == 0 {
		first = ForecastNever
	}
	return first, ForecastNever
}

// YearlyResearch is what a planet of a player spends on research in a year: the share of the budget and, with a
// queue, what production leaves.
func YearlyResearch(g *engine.Game, planet *engine.Planet) int16 {
	y, p := &year{Game: g}, *planet
	p.Queue = slices.Clone(planet.Queue)
	if len(p.Queue) == 0 {
		return y.PlanetResources(&p, p.Owner)
	}
	y.MineralOutput(&p, engine.NoRobots, nil, true)
	var stock payment
	for kind := range engine.Minerals {
		stock[kind] = int32(p.SurfaceCargo[kind])
	}
	resources, research := int32(y.PlanetResources(&p, p.Owner)), int32(0)
	if p.Installations2&engine.PlanetLeftoverResearchOnly == 0 {
		research = int32(y.Players[p.Owner].ResearchPercent) * resources / 100
	}
	stock[costResources] = resources - research
	var first, last int16
	y.forecastYear(&p, -1, 1, &stock, new(engine.ProdItem), &first, &last)
	return int16(stock[costResources] + research)
}

// forecastYear spends the stock of a year on the queue: what remained of automatic entries, then the entries.
// It tells whether the target has its answer.
func (y *year) forecastYear(p *engine.Planet, target int, now int16, stock *payment, remainder *engine.ProdItem, first, last *int16) bool {
	const mostOfAnItem = 1020
	withAlchemy := false
	for n := -1; n < len(p.Queue); n++ {
		entry, rest := remainder, new(engine.ProdItem)
		if n >= 0 {
			entry, rest = &p.Queue[n], remainder
		}
		if entry.Quantity() == 0 {
			continue
		}
		if isPlanetItem(*entry, engine.ProdAutoAlchemy) {
			switch n {
			case len(p.Queue) - 1:
				*entry = entry.WithQuantity(mostOfAnItem)
			case target:
				*first, *last = -1, -1
				return true
			default:
				withAlchemy = true
				continue
			}
		}
		if n >= 0 {
			*rest = rest.WithQuantity(0)
		}
		work := y.payForEntry(p, *entry, stock, withAlchemy, rest)
		*entry = work.entry
		if n == target {
			if work.built > 0 && *first == 0 {
				*first = now
			}
			switch work.result {
			case autoHadNothing:
				if *first != 0 {
					*last = now - 1
				}
				return true
			case allBuilt, autoBuilt:
				*last = now
				return true
			}
		}
		withAlchemy = false
		if entry.Class() == engine.ProdClassPlanet {
			switch entry.Item() {
			case engine.ProdMine, engine.ProdAutoMines:
				p.SetMines(p.Mines() + uint16(work.built))
			case engine.ProdFactory, engine.ProdAutoFactories:
				p.SetFactories(p.Factories() + uint16(work.built))
			}
		}
		if work.result >= stoppedAfterSome {
			break
		}
	}
	return false
}
