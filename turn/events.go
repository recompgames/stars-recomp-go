package turn

import "github.com/recompgames/stars-recomp-go/engine"

// runRandomEvents: comets, climate, minerals and the coming of a trader (step 9, run_random_events).
func (y *year) runRandomEvents() {
	y.strikeWithComet()
	y.changeClimate()
	y.findMinerals()
	y.sendMysteryTrader()
}

func (y *year) randomPlanet() *engine.Planet {
	return &y.Planets[y.Random.Below(int16(y.Header.PlanetCount))]
}

// isColony: these are safe from disasters in the first 20 years.
func isColony(p *engine.Planet) bool {
	return p.Owner != engine.None && int32(p.SurfaceCargo[engine.CargoColonists]) > 50
}

// shiftForEver changes an axis of the environment of a planet by some points up or down.
func (y *year) shiftForEver(p *engine.Planet, axis int, step int16) {
	if y.Random.Below(2) != 0 {
		step = -step
	}
	shiftEnvironment(&p.EnvCurrent[axis], step)
	shiftEnvironment(&p.EnvOriginal[axis], step)
}

// keepAutomaticProduction: a disaster ends all production but the automatic entries.
func keepAutomaticProduction(p *engine.Planet) {
	p.DropQueued(func(i engine.ProdItem) bool { return !isAutomatic(i) })
}

// strikeWithComet: in one year of twenty a comet falls on a planet, but not on an empty one in the first 10
// years. It changes as many minerals and axes as its size + 1, at most all.
func (y *year) strikeWithComet() {
	const hitPlanet, hitYourPlanet, huge = 131, 135, 3
	if y.Random.Below(20) != 0 {
		return
	}
	p, safe := y.randomPlanet(), uint16(10)
	if isColony(p) {
		safe = 20
	}
	if y.Header.Turn < safe {
		return
	}
	size := int(y.Random.Below(4))
	axes, kinds := [3]uint16{0, 1, 2}, [engine.Minerals]uint16{0, 1, 2}
	for n := range axes {
		other := y.Random.Below(3)
		axes[n], axes[other] = axes[other], axes[n]
	}
	var amounts [engine.Minerals]int32
	for n := range amounts {
		amounts[n] = int32(y.Random.Below(250) + 50)
	}
	for n := range len(kinds) - 1 {
		other := n + int(y.Random.Below(int16(len(kinds)-n)))
		kinds[n], kinds[other] = kinds[other], kinds[n]
	}
	hits := p.Owner != engine.None && !y.Players[p.Owner].LivesInStarbases()
	for player := range y.Header.PlayerCount {
		message := uint16(hitPlanet)
		if hits && p.Owner == player {
			message = hitYourPlanet
		}
		y.send(player, message+uint16(size), p.ID, p.ID, axes[0], axes[1], axes[2])
	}
	if hits {
		colonists := int32(p.SurfaceCargo[engine.CargoColonists])
		p.SurfaceCargo[engine.CargoColonists] = uint32(colonists + colonists*int32(size*20+25)/-100)
	}
	changes := min(size+1, 3)
	for _, kind := range kinds[:changes] {
		amounts[kind] += int32(y.Random.Below(17000) + 3000)
		richer := y.Random.Below(50) + 50
		if size == huge {
			richer += y.Random.Below(15) + 15
		}
		p.MineralConcentration[kind] = uint8(min(uint16(p.MineralConcentration[kind])+richer, 200))
	}
	for kind, amount := range amounts {
		p.SurfaceCargo[kind] += uint32(amount >> 4)
	}
	for axis := range changes { // QUIRK: always the first ones, although the message names others
		step := int16(y.Random.Below(3) + 3)
		if size == huge {
			step += int16(y.Random.Below(3) + 3)
		}
		y.shiftForEver(p, axis, step)
	}
	keepAutomaticProduction(p)
}

// changeClimate: in one year of twenty an axis of the environment of a planet changes for ever.
func (y *year) changeClimate() {
	const climateChanged = 253
	if y.Random.Below(20) != 0 {
		return
	}
	p := y.randomPlanet()
	if isColony(p) && y.Header.Turn < 20 {
		return
	}
	axis := y.Random.Below(3)
	y.tellOwner(p, climateChanged, axis)
	step := int16(y.Random.Below(3) + 3)
	if step == 3 {
		step += int16(y.Random.Below(3) + 3)
	}
	y.shiftForEver(p, int(axis), step)
	keepAutomaticProduction(p)
}

// findMinerals: now and then, more often in a large universe, a planet gets richer in one mineral.
// QUIRK: the owner hears of it also when the planet is so rich already that nothing changes.
func (y *year) findMinerals() {
	const depositFound = 254
	if y.Random.Below(15-int16(y.Header.UniverseSize)) != 0 {
		return
	}
	p := y.randomPlanet()
	if y.Header.Turn < 10 {
		return
	}
	kind := y.Random.Below(engine.Minerals)
	y.tellOwner(p, depositFound, kind)
	if concentration := &p.MineralConcentration[kind]; *concentration < 180 {
		*concentration += uint8(y.Random.Below(15) + 5)
	}
}

// traderOdds: the chance of a trader in this year is one in so many; 0 is none.
func traderOdds(turn uint16) int16 {
	switch {
	case turn < 40:
		return 0
	case turn%100 == 71:
		return 2
	case turn%100 == 33:
		return 3
	case turn&127 == 49:
		return 4
	case turn&1 != 0:
		return 0
	}
	return 7
}

// sendMysteryTrader: a trader may enter the universe and flies to the opposite edge. Everybody hears of it.
func (y *year) sendMysteryTrader() {
	const traderSeen, border = 299, 20
	odds := traderOdds(y.Header.Turn)
	if odds == 0 || y.Random.Below(odds) != 0 {
		return
	}
	m := y.CreateMapObject(0, engine.KindTrader)
	if m == nil {
		return
	}
	warp := y.Random.Below(5) + 8
	*m.TraderMotion() = warp
	length := y.mapWidth() - 2*border
	var along [2]uint16
	for n := range along {
		along[n] = y.Random.Below(int16(length+1)) + mapStart + border
	}
	from, to := uint16(mapStart+border), mapStart+border+length
	if y.Random.Below(2) != 0 {
		from, to = to, from
	}
	if y.Random.Below(2) != 0 {
		m.X, m.Y, *m.TraderTargetX(), *m.TraderTargetY() = from, along[0], to, along[1]
	} else {
		m.X, m.Y, *m.TraderTargetX(), *m.TraderTargetY() = along[0], from, along[1], to
	}
	*m.TraderOffer() = y.chooseTraderOffer(warp)
	for player := range y.Header.PlayerCount {
		y.send(player, traderSeen, aboutTheMapObject, m.IDKind, 0)
	}
}

// chooseTraderOffer: a special part, ships or, more often if the trader is slow and early, research (0).
func (y *year) chooseTraderOffer(warp uint16) uint16 {
	turn, chance := y.Header.Turn, uint16(2) // in ten
	if turn < 100 {
		chance = 5
	} else if turn < 250 {
		chance = 3
	}
	if warp <= 9 {
		chance++
	} else if warp >= 11 {
		chance--
	}
	if y.Random.Below(10) < chance {
		if y.Random.Below(6) == 0 {
			return giftOfShips
		}
		return 0
	}
	switch offer := y.randomTraderPart(); offer {
	default:
		return offer
	case 1 << engine.LootAntiMatterTorpedo, 1 << engine.LootMultiContainedMunition, 1 << engine.LootGenesisDevice, 1 << engine.LootJumpGate:
	}
	offer, from := y.randomTraderPart(), uint16(0) // the rare ones are drawn twice, and come later in the game
	switch offer {
	case 1 << engine.LootMultiContainedMunition:
		from = 120
	case 1 << engine.LootGenesisDevice:
		from = 150
	case 1 << engine.LootJumpGate:
		from = 180
	}
	if turn < from && y.Random.Below(2) != 0 {
		return 0
	}
	return offer
}
