package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	costKinds     = engine.Minerals + 1 // three minerals and the resources
	costResources = engine.Minerals

	msgQueueDone = 62
	msgNoQueue   = 63
)

// payment is an amount of each mineral and of resources.
type payment [costKinds]int32

// outcome of the work on an entry of a queue. From stoppedAfterSome on nothing is left for the entries behind it.
type outcome int

const (
	allBuilt outcome = iota
	autoBuilt
	autoHadNothing
	autoBuiltNoMinerals
	autoNoMinerals
	stoppedAfterSome
	stoppedWithProgress
	stoppedWithoutProgress
)

// runPlanetProduction: mining, production, research and growth of all planets for a year, and the random events.
// QUIRK: a planet that has a queue without entries gives nothing to research.
func (y *year) runPlanetProduction() {
	for n := range y.Planets {
		y.MineralOutput(&y.Planets[n], engine.NoRobots, &y.Random, true)
	}
	for player := range y.Header.PlayerCount {
		y.Players[player].ResearchLastYear = 0
	}
	for n := range y.Planets {
		p := &y.Planets[n]
		switch {
		case p.Owner == engine.None:
		case p.Queue == nil:
			y.tellOwner(p, msgNoQueue, 0)
			y.addResearch(p.Owner, y.resourcesThisYear(p))
		case len(p.Queue) != 0:
			y.produce(p)
		}
	}
	y.changePopulations()
	y.doResearch(true)
	if y.Header.Options()&engine.GameNoRandomEvents == 0 {
		y.runRandomEvents()
	}
}

func (y *year) addResearch(player uint16, resources int32) {
	y.Players[player].ResearchLastYear += uint32(resources)
}

// resourcesThisYear are those of the planet with those of the ships that were scrapped there.
func (y *year) resourcesThisYear(p *engine.Planet) int32 {
	resources, scrap := int32(y.PlanetResources(p, p.Owner)), int32(y.scrap[p.ID])
	if resources == 0 || scrap == 0 {
		return resources
	}
	return resources + engine.Idiv32(scrap*resources, scrap+resources)
}

// produce is the year of a planet with a queue: the share of research first, unless the planet gives only what
// is left, then production, then the rest for research.
func (y *year) produce(p *engine.Planet) {
	owner := p.Owner
	stock := payment{costResources: y.resourcesThisYear(p)}
	for kind := range engine.Minerals {
		stock[kind] = int32(p.SurfaceCargo[kind])
	}
	if stock[costResources] == 0 {
		return
	}
	if p.Installations2&engine.PlanetLeftoverResearchOnly == 0 {
		share := int32(y.Players[owner].ResearchPercent) * stock[costResources] / 100
		stock[costResources] -= share
		y.addResearch(owner, share)
	}
	if y.runQueue(p, &stock) {
		y.tellOwner(p, msgQueueDone, 0)
	}
	for kind := range engine.Minerals {
		p.SurfaceCargo[kind] = uint32(stock[kind])
	}
	y.addResearch(owner, stock[costResources])
}

// runQueue works through the queue of a planet and tells whether every order is done.
func (y *year) runQueue(p *engine.Planet, stock *payment) bool {
	withAlchemy, allDone, n := false, true, 0
	var remainder engine.ProdItem
	for p.Queue != nil && len(p.Queue) > n {
		result := allBuilt
		if p.Queue[n].Quantity() != 0 && y.checkEntry(p, n) {
			if isPlanetItem(p.Queue[n], engine.ProdAutoAlchemy) && len(p.Queue)-1 > n { // it helps the entry behind it
				withAlchemy = true
				n++
				continue
			}
			result = y.workOnEntry(p, n, stock, withAlchemy, &remainder)
			if result == autoBuiltNoMinerals || result == autoNoMinerals {
				allDone = false
			}
			if result >= stoppedAfterSome {
				if remainder.Quantity() != 0 {
					p.Queue = slices.Insert(p.Queue, 0, remainder)
				}
				break
			}
		}
		if result == allBuilt {
			done := 1
			if withAlchemy {
				done = 2
			}
			n += 1 - done
			removeEntries(p, n, done)
		} else {
			n++
		}
		withAlchemy = false
	}
	return p.Queue == nil || len(p.Queue) <= n && allDone
}

// removeEntries takes entries out of the queue. When a new starbase has dropped entries in front of them, so
// that they are not there any more, the original takes the last ones instead.
func removeEntries(p *engine.Planet, n, count int) {
	switch entries := len(p.Queue); {
	case entries == count:
		p.Queue = nil
	case entries > n+count:
		p.Queue = slices.Delete(p.Queue, n, n+count)
	default:
		p.Queue = p.Queue[:entries-count]
	}
}

func isPlanetItem(entry engine.ProdItem, item uint16) bool {
	return entry.Class() == engine.ProdClassPlanet && entry.Item() == item
}

func isAutomatic(entry engine.ProdItem) bool {
	return entry.Class() == engine.ProdClassPlanet && entry.Item() < engine.ProdFactory
}

func (y *year) canSendPackets(p *engine.Planet) bool {
	warp, _ := y.MassDriverWarp(p)
	return warp != 0 && p.DriverTarget&engine.TargetPlanetMask != 0
}

// checkEntry looks at an entry before work starts: false when it cannot be carried out and has to go. A
// quantity that is too high is reduced.
func (y *year) checkEntry(p *engine.Planet, n int) bool {
	const scannerThere, noDriver, tooMany, tooMuchTerraforming = 185, 297, 298, 303
	entry := p.Queue[n]
	if entry.Class() != engine.ProdClassPlanet {
		return true
	}
	message, room := uint16(tooMany), int16(0)
	switch item := entry.Item(); {
	case item >= engine.ProdScannerFirst && item <= engine.ProdScannerBest:
		if p.Scanner() == engine.PlanetNoScanner {
			return true
		}
		y.tellOwner(p, scannerThere, 0)
		return false
	case item >= engine.ProdPacketIronium && item <= engine.ProdPacketMixed:
		if y.canSendPackets(p) {
			return true
		}
		y.tellOwner(p, noDriver, 0)
		return false
	case item == engine.ProdFactory:
		room = max(y.MaxFactories(p, p.Owner, true), y.FullFactories(p, p.Owner)) - int16(p.Factories())
	case item == engine.ProdMine:
		room = max(y.MaxMines(p, p.Owner, true), y.FullMines(p, p.Owner)) - int16(p.Mines())
	case item == engine.ProdDefense:
		room = max(y.MaxDefenses(p, p.Owner, true), y.FullDefenses(p, p.Owner)) - int16(p.Defenses())
	case item == engine.ProdTerraform:
		room, message = y.TerraformStepsLeft(p, p.Owner), tooMuchTerraforming
	default:
		return true
	}
	if int16(entry.Quantity()) <= room {
		return true
	}
	y.tellOwner(p, message, 0)
	if room <= 0 {
		return false
	}
	p.Queue[n] = entry.WithQuantity(uint16(room))
	return true
}

// workOnEntry works on entry n with the stock of the planet and gives the planet what is ready.
func (y *year) workOnEntry(p *engine.Planet, n int, stock *payment, withAlchemy bool, remainder *engine.ProdItem) outcome {
	*remainder = remainder.WithQuantity(0)
	work := y.payForEntry(p, p.Queue[n], stock, withAlchemy, remainder)
	p.Queue[n] = work.entry
	if work.transmuted != 0 {
		const alchemyReport = 140
		y.tellOwner(p, alchemyReport, work.transmuted)
	}
	if work.built > 0 && !y.deliver(p, work.entry.Class(), work.entry.Item(), work.built) && !isAutomatic(work.entry) {
		p.Queue[n] = p.Queue[n].WithQuantity(0)
	}
	return work.result
}

// automaticLimit is what an automatic entry builds, and how many of it the planet can use now.
func (y *year) automaticLimit(p *engine.Planet, item uint16) (builds uint16, limit int16) {
	const noLimit = 1000
	switch item {
	case engine.ProdAutoMines:
		return engine.ProdMine, y.MaxMines(p, p.Owner, true) - int16(p.Mines())
	case engine.ProdAutoFactories:
		return engine.ProdFactory, y.MaxFactories(p, p.Owner, true) - int16(p.Factories())
	case engine.ProdAutoDefenses:
		return engine.ProdDefense, y.MaxDefenses(p, p.Owner, true) - int16(p.Defenses())
	case engine.ProdAutoAlchemy:
		return engine.ProdAlchemy, noLimit
	case engine.ProdAutoPackets:
		if y.canSendPackets(p) {
			return engine.ProdPacketMixed, noLimit
		}
		return engine.ProdPacketMixed, 0
	}
	limit = y.TerraformStepsLeft(p, p.Owner)
	// the least terraforming is enough when the colony does not shrink and can live there
	if limit > 0 && item == engine.ProdAutoMinTerraform && y.PopulationChange(p) >= 0 && engine.PlanetValue(p, &y.Players[p.Owner]) > 0 {
		limit = 0
	}
	return engine.ProdTerraform, limit
}

func (paid *payment) canFinish(cost, stock *payment) bool {
	for k := range cost {
		if cost[k]-paid[k] > stock[k] {
			return false
		}
	}
	return true
}

// shortage is why a piece cannot be finished: the percentage that can be reached, how much is missing of what
// limits it, and what was found missing.
type shortage struct {
	percent, missing    int32
	minerals, resources bool
}

func (paid *payment) shortage(cost, stock *payment) shortage {
	lack := shortage{percent: 100}
	for k := range cost {
		if cost[k] <= 0 {
			continue
		}
		percent := int32(100)
		if cost[k] > stock[k] {
			percent = engine.PercentPaid(paid[k]+stock[k], cost[k])
		}
		if percent >= lack.percent {
			continue
		}
		lack.percent, lack.missing = percent, cost[k]-paid[k]-stock[k]
		if k == costResources {
			lack.resources = true
		} else {
			lack.minerals = true
		}
	}
	return lack
}

// transmute turns resources into minerals until the shortage is gone. The result is the kT of each mineral.
func (stock *payment) transmute(price, missing int32) int32 {
	amount := min(stock[costResources]/price, missing)
	if amount <= 0 {
		return amount
	}
	for k := range engine.Minerals {
		stock[k] += amount
	}
	stock[costResources] -= amount * price
	return amount
}

// entryWork is what was done for an entry in a year.
type entryWork struct {
	entry      engine.ProdItem // what is left of it
	built      int16
	transmuted uint16 // kT of each mineral
	result     outcome
}

// payForEntry pays for as many pieces of an entry as the stock allows, and for a part of the next one. An
// automatic entry does not change; the piece that it began goes to remainder as an ordinary entry. With
// alchemy missing minerals are made from resources; when these end first, remainder becomes an entry for the
// part of the next alchemy. Nothing but stock and remainder is changed, so it serves forecasts too.
func (y *year) payForEntry(p *engine.Planet, before engine.ProdItem, stock *payment, withAlchemy bool, remainder *engine.ProdItem) entryWork {
	entry, automatic := before, isAutomatic(before)
	cost := payment(y.ItemCost(p, entry, p.Owner))
	work, builds, noMinerals := entryWork{}, uint16(0), false
	if automatic {
		var limit int16
		builds, limit = y.automaticLimit(p, entry.Item())
		limit = max(limit, 0)
		if entry.Quantity() > uint16(limit) || entry.Item() == engine.ProdAutoAlchemy {
			entry = entry.WithQuantity(uint16(limit))
		}
	}
	var paid payment
	for k := range cost {
		paid[k] = int32(uint32(int32(entry.Percent())*cost[k]) / 100)
	}
	for entry.Quantity() != 0 {
		if paid.canFinish(&cost, stock) {
			work.built++
			entry = entry.WithQuantity(entry.Quantity() - 1).WithPercent(0)
			for k := range cost {
				stock[k] += paid[k] - cost[k]
				paid[k] = 0
			}
			continue
		}
		lack := paid.shortage(&cost, stock)
		if lack.minerals && automatic {
			if noMinerals = !withAlchemy; noMinerals {
				break
			}
		} else {
			for k := range cost {
				part := engine.Idiv32(cost[k]*lack.percent, 100) - paid[k]
				stock[k] -= part
				paid[k] += part
			}
			entry = entry.WithPercent(uint16(lack.percent))
			if !withAlchemy || lack.resources {
				break
			}
		}
		price := int32(100)
		if y.Players[p.Owner].HasTrait(engine.LesserMineralAlchemy) {
			price = 25
		}
		made := stock.transmute(price, lack.missing)
		if made > 0 {
			work.transmuted += uint16(made)
		}
		if made == lack.missing {
			continue
		}
		if stock[costResources] > 0 {
			percent := engine.PercentPaid(stock[costResources], price)
			*remainder = engine.PackProdItem(engine.ProdAlchemy, 1, engine.ProdClassPlanet).WithPercent(uint16(percent))
			stock[costResources] += percent * price / -100
		}
		break
	}
	if work.built > 0 && (isPlanetItem(entry, engine.ProdAlchemy) || isPlanetItem(entry, engine.ProdAutoAlchemy)) {
		work.transmuted += uint16(work.built)
		for k := range engine.Minerals {
			stock[k] += int32(work.built)
		}
	}
	switch {
	case noMinerals && work.built > 0:
		work.result = autoBuiltNoMinerals
	case noMinerals:
		work.result = autoNoMinerals
	case automatic && entry.Quantity() == 0 && work.built > 0:
		work.result = autoBuilt
	case automatic && entry.Quantity() == 0:
		work.result = autoHadNothing
	case work.built == 0 && entry.Percent() == before.Percent():
		work.result = stoppedWithoutProgress
	case work.built == 0:
		work.result = stoppedWithProgress
	case entry.Quantity() != 0:
		work.result = stoppedAfterSome
	}
	work.entry = entry
	if automatic {
		work.entry = before
		if remainder.Quantity() == 0 && entry.Percent() != 0 {
			const replaced = 0x1ffff // quantity and item
			*remainder = entry&^replaced | engine.PackProdItem(builds, 1, 0)
		}
	}
	return work
}

// changePopulations: the colonies grow or shrink, and planets without colonists are given up.
// QUIRK: whether an empty colony died or left depends on the last change that was counted, which can be that of
// an earlier planet.
func (y *year) changePopulations() {
	const decreased, overcrowded = 37, 38
	change := int32(0)
	for n := range y.Planets {
		p := &y.Planets[n]
		if p.Owner != engine.None && p.SurfaceCargo[engine.CargoColonists] != 0 {
			change = y.GrowPopulation(p)
			left := int32(p.SurfaceCargo[engine.CargoColonists])
			if change < 0 && left > 0 {
				if before := left - change; engine.PlanetValue(p, &y.Players[p.Owner]) < 0 {
					y.send(p.Owner, decreased, p.ID, p.ID, uint16(before), uint16(before>>16), uint16(left), uint16(left>>16))
				} else {
					y.send(p.Owner, overcrowded, p.ID, p.ID, uint16(-change), uint16(-change>>16))
				}
			}
		}
		if p.Owner != engine.None && p.SurfaceCargo[engine.CargoColonists] == 0 {
			message := uint16(msgColonistsLeft)
			if change < 0 {
				message = msgColonistsDied
			}
			if y.Players[p.Owner].LivesInStarbases() {
				message++
			}
			y.tellOwner(p, message, 0)
			abandonPlanet(y.Game, p)
		}
		if p.Owner == engine.None {
			abandonPlanet(y.Game, p)
		}
	}
}
