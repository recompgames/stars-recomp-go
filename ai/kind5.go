package ai

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// The design slots of kind 5. The last slot of the battleships has a second design of a colony ship until it is needed.
const (
	mineLayer5      = 0
	warship5        = 2
	warshipLast5    = 4
	battleship5     = 5
	battleshipLast5 = 7
	spareColonyShip = 7
	bomber5         = 8
	bomberLast5     = 9
	freighter5      = 10
	freighterLast5  = 11
	raider5         = 12
	raiderLast5     = 13
	robotMiner      = 14
	robotMinerLast  = 15
)

// The lists of parts for its designs (gamedata), some the first of four.
const (
	kind5Lists         = "kind_5"
	destroyers5        = 0
	newDestroyers5     = 4
	b52s5              = 8
	frigates5          = 10
	battleships5       = 11
	newBattleships5    = 15
	battleshipBombers5 = 19
	colonyShips5       = 20
	miners5            = 21
	ultraMiners5       = 22
	miniMiners5        = 23
	freighters5        = 24
	cruisers5          = 25
	nubianBattleships5 = 29
	nubianRaiders5     = 30
)

const (
	hullMiniMiner  = 21
	hullMaxiMiner  = 23
	hullUltraMiner = 24
	galaxyScoop    = 15
	alienMiner     = 6
)

// plan5 has the newest design of each group, or noDesign, and what there is of them.
type plan5 struct {
	*commander
	raider, miner, freighter, bomber, warship, battleship int

	colonyShip      int // the design to build
	lastBattleship  int
	hasSpare        bool // there is, or may be, a second design of a colony ship
	wantsColonyShip bool
	outdated        [shipDesigns]bool

	raiders, colonizers, genesisDevices                                int
	minerFleets, layerFleets, freighterFleets, raiderFleets, warfleets int
	weakStrength                                                       int16 // see strength5
	layersAtStart                                                      int   // the mine layer fleets before the planets built more
}

func sumOfConcentrations(p *engine.Planet) int {
	return int(p.MineralConcentration[0]) + int(p.MineralConcentration[1]) + int(p.MineralConcentration[2])
}

// firstShort is the first mineral of which a planet has less than this, or engine.Minerals.
func firstShort(p *engine.Planet, wanted int32) int {
	for kind := range engine.Minerals {
		if int32(p.SurfaceCargo[kind]) < wanted {
			return kind
		}
	}
	return engine.Minerals
}

func (c *commander) canBuild(category uint16, item uint8) bool {
	return c.ItemUsable(category, item, c.me) == engine.UsableNow
}
func (c *commander) hasGalaxyScoop(slot int) bool { return c.design(slot).Slots[0].Item == galaxyScoop }
func (c *commander) hasNoShips(slot int) bool     { return c.design(slot).TotalRemaining == 0 }

// strength5 is the strength of a fleet and how many bombers it has.
// QUIRK: the original forgets to set the strength when it is not enough to attack, and goes on with what its stack
// held. weakStrength follows that by the rule in GOLDEN_GAMES.md: such a fleet counts as very strong until the first
// raiders got their orders, and again after a fleet was scrapped.
func (t *plan5) strength5(f *engine.Fleet) (strength, bombers int16) {
	strength, enough := t.strongEnough(f)
	if !enough {
		strength = t.weakStrength
	}
	return strength, bombersOf5(f)
}

func bombersOf5(f *engine.Fleet) int16 { return int16(f.ShipCount[bomber5] + f.ShipCount[bomberLast5]) }

// strongEnough: a fleet has enough warships to attack. Battleships with bombs help when they are needed.
func (c *commander) strongEnough(f *engine.Fleet) (strength int16, enough bool) {
	needed := int16(c.limits.attackWarships)
	strength = strengthOf(f, warship5, warshipLast5, battleship5, battleshipLast5)
	if needed <= strength {
		return strength, true
	}
	for slot := bomber5; slot <= bomberLast5; slot++ {
		if !c.isFree(slot) && c.design(slot).Hull == hullBattleship {
			strength += int16(2 * f.ShipCount[slot])
		}
	}
	if needed >= strength {
		return 0, false
	}
	return strength, true
}

// sendToRichGround sends robot miners to the own planet within 72 light years that has the richest ground, if that is
// a fifth better than where they are.
func (c *commander) sendToRichGround(f *engine.Fleet) {
	const reach = 72 * 72
	var best *engine.Planet
	here, most := 0, 0
	for _, p := range c.own {
		if squareBetween(fleetPlace(f), c.near(p)) >= reach {
			continue
		}
		ground := &p.MineralConcentration
		score := int(ground[0])*8 + int(ground[1])*10 + int(ground[2])*7
		if f.PlanetID == p.ID {
			here = score
		}
		if most < score {
			best, most = p, score
		}
	}
	if best != nil && here*6/5 < most {
		w := c.waypointAtPlanet(best.ID)
		w.SetWarp(minerWarp)
		c.setDestination(f, w, false)
	}
}

// loadFor is the part of a cargo that a freighter takes: what fits in its hold.
// QUIRK: the colonists aboard do not count.
func (c *commander) loadFor(f *engine.Fleet, share int32) int32 {
	room := c.FleetCargoCapacity(f)
	for kind := range engine.Minerals {
		room -= int32(f.Cargo[kind])
	}
	return min(share, room)
}

// resourcesOf is how much less a planet makes in a year without some of its colonists.
func (c *commander) resourcesOf(p engine.Planet, people int32) int16 {
	with := c.PlanetResources(&p, c.me)
	p.SurfaceCargo[engine.CargoColonists] -= uint32(people)
	return with - c.PlanetResources(&p, c.me)
}

// byTrip picks one of four numbers by the square of the length of a trip, that for the shortest first.
func byTrip(squared int32, percents [4]int32) int32 {
	const middle, long, far = 50 * 50, 100 * 100, 150 * 150
	switch {
	case squared > far:
		return percents[3]
	case squared > long:
		return percents[2]
	case squared > middle:
		return percents[1]
	}
	return percents[0]
}

const freighterReach = 200 * 200

// loadColonists5 moves colonists from a full planet to the one where they work best; some die on a long trip. It
// answers with that planet, or nil when it is not worth it.
func (c *commander) loadColonists5(f *engine.Fleet, start *engine.Planet) (target *engine.Planet) {
	const fullPercent, leastLeft = 25, 1000
	if start.Owner != c.me || c.PlanetCapacityPercent(start, c.me) <= fullPercent || colonists(start) < leastLeft {
		return nil
	}
	amount := c.loadFor(f, colonists(start)/20)
	if amount <= 0 {
		return nil
	}
	loss, most := c.resourcesOf(*start, amount), int16(0)
	for _, p := range c.own {
		squared := squareBetween(fleetPlace(f), c.near(p))
		if p == start || c.info[p.ID].freighterBound || squared > freighterReach {
			continue
		}
		arriving := amount - byTrip(squared, [4]int32{3, 6, 9, 12})*amount/100
		then := *p
		then.SurfaceCargo[engine.CargoColonists] += uint32(arriving)
		if gain := c.resourcesOf(then, arriving); gain > most {
			target, most = p, gain
		}
	}
	if target == nil || loss+5 > most || loss+10 > most && c.turn() > 80 || loss+15 > most && c.turn() > 160 {
		return nil
	}
	c.selectFleet(f.ID)
	c.moveColonists(f, int16(amount))
	c.info[target.ID].freighterBound = true
	return target
}

// loadMinerals5 takes a mineral from a planet that has plenty to the one that has least of it; nil when no planet is
// that short.
func (c *commander) loadMinerals5(f *engine.Fleet, start *engine.Planet) (target *engine.Planet) {
	const plenty, little, veryLittle = 2500, 1000, 200
	kind := 0
	for kind < engine.Minerals && int32(start.SurfaceCargo[kind]) < plenty {
		kind++
	}
	if kind == engine.Minerals {
		return nil
	}
	least := int32(little)
	for _, p := range c.own {
		if have := int32(p.SurfaceCargo[kind]); p != start && squareBetween(fleetPlace(f), c.near(p)) <= freighterReach && have < least {
			target, least = p, have
		}
	}
	if target == nil || least >= veryLittle {
		return nil
	}
	amount := c.loadFor(f, int32(start.SurfaceCargo[kind])/5)
	if amount > 0 {
		c.selectFleet(f.ID)
	}
	c.moveCargo(planetOf(f), fleetThing(f), kind, int16(amount))
	c.readFleet(f.ID)
	return target
}

// fullestPlanet: far planets count a few percent less.
func (c *commander) fullestPlanet(f *engine.Fleet, here *engine.Planet) (target *engine.Planet) {
	most := int16(0)
	for _, p := range c.own {
		squared := squareBetween(fleetPlace(f), c.near(p))
		if p == here || squared > freighterReach {
			continue
		}
		if percent := c.PlanetCapacityPercent(p, c.me) - int16(byTrip(squared, [4]int32{0, 2, 4, 6})); most < percent {
			target, most = p, percent
		}
	}
	return target
}

// orderFreighter5 loads a freighter with colonists or minerals and sends it to the planet that needs them; an empty
// one goes to a full planet.
func (c *commander) orderFreighter5(f *engine.Fleet) {
	here := c.PlanetByID(f.PlanetID)
	var target *engine.Planet
	if here != nil {
		if target = c.loadColonists5(f, here); target == nil {
			target = c.loadMinerals5(f, here)
		}
	}
	if target == nil {
		target = c.fullestPlanet(f, here)
	}
	if target == nil {
		return
	}
	w := c.waypointAtPlanet(target.ID)
	w.SetTask(engine.TaskTransport)
	for cargo := engine.CargoIronium; cargo <= engine.CargoColonists; cargo++ {
		setCargoOrder(&w, cargo, engine.OrderUnloadAll)
	}
	c.setDestination(f, w, false)
}

func (c *commander) make5(slot int, hull uint16, list int) bool {
	return c.createFromList(slot, hull, kind5Lists, list)
}

// random5 makes a design with one of four lists of parts.
func (c *commander) random5(slot int, hull uint16, first int) {
	c.tryLists(slot, hull, kind5Lists, first, 4, 5)
}

func (c *commander) createDesigns5() {
	const any = noLevel
	tech, good := &c.player().TechLevels, c.level() >= 2
	for slot := robotMiner; slot <= robotMinerLast; slot++ {
		const secondLevel = 15
		hull, list, smallHull, smallList := uint16(hullMaxiMiner), miners5, uint16(hullMiniMiner), miniMiners5
		if good {
			hull, list, smallHull, smallList = hullUltraMiner, ultraMiners5, hullMiner, ultraMiners5
		}
		if !c.isFree(slot) || good && slot == robotMinerLast && tech[engine.TechConstruction] < secondLevel {
			continue
		}
		if !c.make5(slot, hull, list) && slot == robotMiner {
			c.make5(slot, smallHull, smallList)
		}
	}
	if c.isFree(raider5) && c.hasTech(any, 5, 6, any, any, any) && !c.make5(raider5, hullNubian, nubianRaiders5) {
		c.random5(raider5, hullDestroyer, destroyers5)
	}
	if c.isFree(raiderLast5) && c.hasTech(any, 10, 9, any, any, any) && !c.make5(raiderLast5, hullNubian, nubianRaiders5) {
		c.random5(raiderLast5, hullDestroyer, newDestroyers5)
	}
	if c.isFree(freighter5) && !c.make5(freighter5, hullLargeFreighter, freighters5) {
		c.make5(freighter5, hullMediumFreighter, freighters5)
	}
	if c.isFree(freighterLast5) {
		c.make5(freighterLast5, hullLargeFreighter, freighters5)
	}
	if c.turn() < 20 && !c.isFree(warship5) && c.hasNoShips(warship5) {
		c.dropDesign(warship5)
	}
	for slot := warship5; slot <= warshipLast5; slot++ {
		if c.isFree(slot) && (slot == warship5 || c.isOlder(slot-1, 20)) {
			c.random5(slot, hullCruiser, cruisers5)
		}
	}
	if c.turn() < 40 && c.isFree(spareColonyShip) {
		c.make5(spareColonyShip, hullColony, colonyShips5)
	}
	if c.canBuild(engine.PartsEngines, galaxyScoop) && !c.isFree(colonyShip) && c.hasNoShips(colonyShip) && !c.hasGalaxyScoop(colonyShip) {
		c.dropDesign(colonyShip)
		c.make5(colonyShip, hullColony, colonyShips5)
	}
	for slot := battleship5; slot <= battleshipLast5; slot++ {
		if !c.slotIsNext(slot, battleship5, 20) {
			continue
		}
		list := newBattleships5
		if slot == battleship5 || slot == battleshipLast5 && c.below(2) != 0 {
			list = battleships5
		}
		if c.below(3) == 0 || !c.make5(slot, hullNubian, nubianBattleships5) {
			c.random5(slot, hullBattleship, list)
		}
	}
	for slot := bomber5; slot <= bomberLast5; slot++ {
		if tech[engine.TechWeapons] >= 14 && c.slotIsNext(slot, bomber5, 15) && !c.make5(slot, hullBattleship, battleshipBombers5) {
			c.make5(slot, hullB52, b52s5+slot-bomber5)
		}
	}
	if c.design(mineLayer5).Hull != hullFrigate && c.level() > 1 && c.hasNoShips(mineLayer5) && c.hasTech(6, any, 6, 6, 5, 4) {
		c.dropDesign(mineLayer5)
		c.make5(mineLayer5, hullFrigate, frigates5)
	}
}

// replaceMiner makes room for a better robot miner: with the alien miner, or with the galaxy scoop.
func (t *plan5) replaceMiner() {
	const robots = 2 // the slot of the hull
	hasAliens := func(slot int) bool { return t.design(slot).Slots[robots].Item == alienMiner }
	if t.isFree(robotMinerLast) || !t.canBuild(engine.PartsRobots, alienMiner) {
		return
	}
	slot := robotMiner
	if hasAliens(robotMiner) {
		if slot = robotMinerLast; hasAliens(slot) || !t.canBuild(engine.PartsEngines, galaxyScoop) || t.hasGalaxyScoop(robotMiner) {
			return
		}
	}
	if t.hasNoShips(slot) {
		t.dropDesign(slot)
	} else {
		t.outdated[robotMiner] = true // QUIRK: also when it is the last one
	}
}

// splitOff splits the ships of these designs off from fleets with others. In the original the list of the chosen
// designs lies in front of the outdated ones.
// QUIRK: they share six bytes, and only ten of the 16 of the list are cleared, so the last six slots stay chosen, and
// choosing one makes one of the first six designs outdated.
func (t *plan5) splitOff(designs ...int) {
	const cleared = 10
	var chosen [shipDesigns]bool
	copy(chosen[cleared:], t.outdated[:])
	for _, slot := range designs {
		chosen[slot] = true
	}
	copy(t.outdated[:], chosen[cleared:])
	t.splitFleets(&chosen)
}

func (t *plan5) renewDesigns() {
	const minerLife, splitFrom = 5000, 80
	life := t.designLife()
	t.raiders, t.raider = t.retireDesigns(raider5, raiderLast5, life, &t.outdated)
	for slot := raider5; slot <= raiderLast5; slot++ {
		if d := t.design(slot); !d.IsFree() && d.Hull == hullNubian {
			t.outdated[slot] = false
		}
	}
	_, t.miner = t.retireDesigns(robotMiner, robotMinerLast, minerLife, &t.outdated)
	t.replaceMiner()
	_, t.freighter = t.retireDesigns(freighter5, freighterLast5, life, &t.outdated)
	_, t.bomber = t.retireDesigns(bomber5, bomberLast5, life, &t.outdated)
	_, t.warship = t.retireDesigns(warship5, warshipLast5, life, &t.outdated)
	_, t.battleship = t.retireDesigns(battleship5, t.lastBattleship, life, &t.outdated)
	if t.turn() > splitFrom {
		t.splitFleets(&t.outdated)
		t.splitOff(mineLayer5)
		t.splitOff(colonyShip)
		t.splitOff(robotMiner, robotMinerLast)
		t.splitOff(freighter5, freighterLast5)
	}
	t.createDesigns5()
	t.noteStarbaseStates()
	t.wantsColonyShip, t.colonizers = t.commander.wantsColonyShip()
	t.colonyShip = spareColonyShip
	if t.hasGalaxyScoop(colonyShip) || !t.spareIsColonyShip() {
		t.colonyShip = colonyShip
		if t.hasSpare && t.isOlder(colonyShip, 5) {
			t.outdated[spareColonyShip] = true
		}
	}
}

func (c *commander) spareIsColonyShip() bool {
	return !c.isFree(spareColonyShip) && c.design(spareColonyShip).Hull == hullColony
}

func (t *plan5) countFleets() {
	for n := range t.info {
		t.info[n].freighterBound = false
	}
	for _, f := range t.Fleets {
		if f.Owner != t.me {
			continue
		}
		if t.miner != noDesign && hasDesignBetween(f, robotMiner, robotMinerLast) {
			t.minerFleets++
		}
		if f.ShipCount[mineLayer5] != 0 {
			t.layerFleets++
		}
		if t.raider != noDesign && hasDesignBetween(f, raider5, raiderLast5) {
			t.raiderFleets++
		}
		if t.freighter != noDesign && hasDesignBetween(f, freighter5, freighterLast5) {
			t.freighterFleets++
			if f.PlanetID == none && headsFor(f, engine.WaypointPlanet) && int32(f.Cargo[engine.CargoColonists]) > 0 {
				t.info[f.Waypoints[1].TargetID].freighterBound = true
			}
		}
		if hasDesignBetween(f, warship5, bomberLast5) {
			t.warfleets++
		}
	}
	t.layersAtStart = t.layerFleets
}

// throwPacket: a rich planet may throw a fifth of a mineral to the planet in range with the least of it; both need a
// fast mass driver. When it does the queue is closed.
func (c *commander) throwPacket(from *engine.Planet) bool {
	const firstTurn, leastWarp, leastColonists, plenty, little = 120, 10, 10000, 5000, 100000
	const reach, most, inAPacket, packetWarp = 302 * 302, 20000, 100, 11
	fast := func(p *engine.Planet) bool {
		warp, _ := c.MassDriverWarp(p)
		return warp >= leastWarp
	}
	if c.turn() <= firstTurn || !fast(from) || colonists(from) <= leastColonists || c.below(4) != 0 ||
		queueHas(c.queue, engine.ProdClassPlanet, engine.ProdPacketIronium, engine.ProdPacketMixed) {
		return false
	}
	start, tried := c.below(engine.Minerals), 0
	for tried < engine.Minerals && int32(from.SurfaceCargo[(start+tried)%engine.Minerals]) <= plenty {
		tried++
	}
	if tried == engine.Minerals {
		return false
	}
	kind := (start + tried) % engine.Minerals
	var target *engine.Planet
	least := int32(little)
	for _, p := range c.own {
		if have := int32(p.SurfaceCargo[kind]); have < least && fast(p) && c.apart(from, p) < reach {
			target, least = p, have
		}
	}
	share := int32(from.SurfaceCargo[kind]) / 5
	if target == nil || share <= least {
		return false
	}
	c.queueOnPlanet(uint16(engine.ProdPacketIronium+kind), int16(min(share, most)/inAPacket), queueEnd)
	c.closeQueue(true)
	c.aim(target.ID, packetWarp)
	return true
}

// queueColonyShips5 queues one colony ship, and up to two more at a planet that grows fast. goesOn is false when the
// planet is too poor to build any ship.
func (t *plan5) queueColonyShips5(p *engine.Planet, have int16) (queued, goesOn bool) {
	const leastMinerals, lateTurns, percentAnyway, firstTurns = 30, 120, 8, 5
	late := t.turn() > lateTurns
	enough := !t.wantsColonyShip || t.colonizers > 40 && (late || t.colonizers > 100)
	if enough && t.below(100) >= percentAnyway || t.colonizers >= 50 && late {
		return false, true
	}
	if firstShort(p, leastMinerals) < engine.Minerals {
		return false, false
	}
	if !t.freePlanetInReach(p) {
		return false, true
	}
	t.colonizers++
	t.queueShips(t.colonyShip, 1)
	if t.turn() < firstTurns {
		return true, false
	}
	growth := int32(t.player().GrowthPercent()) * colonists(p)
	if growth > 2300 && have > 35 && t.level() > 0 {
		t.colonizers++
		t.queueShips(t.colonyShip, 1)
		if growth > 3600 && have > 50 && t.level() > 1 {
			t.queueShips(t.colonyShip, 1)
		}
	}
	return true, true
}

const mostFleets5 = 60 // of miners, of mine layers

func (t *plan5) wantsMiner(p *engine.Planet) bool {
	const mostShips, enoughRate, leastValue = 5000, 1000, 150
	if t.miner == noDesign || t.minerFleets >= mostFleets5 || t.design(t.miner).TotalRemaining >= mostShips || t.below(2) != 0 {
		return false
	}
	rate := int32(0)
	at := slices.IndexFunc(t.Fleets, func(f *engine.Fleet) bool { return f.PlanetID == p.ID && f.Ships(t.miner) > 0 && f.Owner == t.me })
	if at >= 0 {
		rate = t.FleetMiningRate(t.Fleets[at])
	}
	value := int32(sumOfConcentrations(p) * 3)
	return rate <= enoughRate && (value > rate && value > leastValue || t.minerFleets < mostFleets5/2 && t.below(10) != 0)
}

// mayQueueLayers: QUIRK it asks how many robot miners there are, not mine layers. Without a design of a miner the
// original reads what is in front of its designs; here that is no ship.
func (t *plan5) mayQueueLayers() bool {
	const mostShips = 7500
	return t.design(mineLayer5).Hull == hullFrigate && t.layerFleets < mostFleets5 &&
		(t.miner == noDesign || t.design(t.miner).TotalRemaining < mostShips) && t.below(4) == 0
}

// wantsBombers: for a warfleet at the planet that has not enough of them, or when there are very many warfleets.
func (t *plan5) wantsBombers(p *engine.Planet, have int16) bool {
	const mostWarfleets, manyWarfleets, someWarfleets, isRich = 140, 110, 60, 2000
	if t.bomber == noDesign || t.warfleets >= mostWarfleets || t.warfleets >= someWarfleets && have <= isRich {
		return false
	}
	if t.warfleets > manyWarfleets && t.below(3) == 0 {
		return true
	}
	for _, f := range t.Fleets {
		if f.PlanetID != p.ID || f.Owner != t.me {
			continue
		}
		if _, enough := t.strongEnough(f); enough {
			return bombersOf5(f) < int16(t.limits.attackBombers)
		}
	}
	return false
}

// wantsGenesisDevice: for a big planet whose ground is empty.
func (t *plan5) wantsGenesisDevice(p *engine.Planet) bool {
	const leastColonists, leastMinerals = 10000, 2000
	if t.genesisDevices <= 0 || colonists(p) <= leastColonists ||
		queueHas(t.queue, engine.ProdClassPlanet, engine.ProdGenesisDevice, engine.ProdGenesisDevice) ||
		firstShort(p, leastMinerals) == engine.CargoGermanium {
		return false
	}
	left := sumOfConcentrations(p)
	return left < 15 || left < 30 && t.below(3) != 0 || left < 60 && t.below(5) != 0
}

// affordableShips is how many ships of a design a planet can pay for beyond its queue.
func (c *commander) affordableShips(p *engine.Planet, design int) (ships uint16) {
	const most = 20
	left := c.budgetLeft(p)
	if !left.isEnough() {
		return 0
	}
	for ships < most && left.pay(c.design(design), 1, 1) {
		ships++
	}
	return ships
}

// buildShips5 fills the open queue of a planet and tells whether something was added.
func (t *plan5) buildShips5(p *engine.Planet, have int16) (queued bool) {
	const plenty, isRich, mostRaiders, terraforming, minesAtOnce, warshipsFrom, lateTurns = 5000, 2000, 2000, 75, 4, 20, 120
	add := func(slot int, count uint16) {
		t.queueShips(slot, count)
		queued = true
	}
	if t.freighter != noDesign && t.freighterFleets < 64 && int(t.player().PlanetCount)/4 > t.freighterFleets && t.below(3) == 0 {
		t.freighterFleets++
		add(t.freighter, 1)
	}
	colonizers, goesOn := t.queueColonyShips5(p, have)
	queued = queued || colonizers
	if !goesOn {
		return queued
	}
	if t.wantsMiner(p) {
		t.minerFleets++
		add(t.miner, 1)
	}
	if t.mayQueueLayers() && t.queueMineLayers(p.ID, mineLayer5, minesAtOnce, 10) {
		t.layerFleets += 3
		queued = true
	}
	many := firstShort(p, plenty) == engine.CargoGermanium // the other two are for warships
	count := func(some, much uint16) uint16 {
		if many {
			return much
		}
		return some
	}
	if t.wantsBombers(p, have) {
		t.warfleets += 2
		add(t.bomber, count(4, 12))
		return queued
	}
	if t.wantsGenesisDevice(p) {
		t.genesisDevices--
		t.queueOnPlanet(engine.ProdGenesisDevice, 1, queueEnd)
		t.queueOnPlanet(engine.ProdTerraform, terraforming, queueEnd)
		queued = true
	}
	if t.warship != noDesign && t.warfleets < 130 && t.turn() > warshipsFrom && (t.warfleets < 50 || have > isRich) && (many || t.below(3) == 0) {
		design := t.warship
		if t.battleship != noDesign && t.below(3) == 0 {
			design = t.battleship
		}
		t.warfleets++
		add(design, count(2, 10))
		if many {
			return queued
		}
	}
	mostRaiderFleets := 60
	if t.turn() < lateTurns {
		mostRaiderFleets = 80
	}
	if t.raider != noDesign && t.raiderFleets < mostRaiderFleets && t.raiders < mostRaiders {
		if ships := t.affordableShips(p, t.raider); ships > 0 {
			add(t.raider, ships)
			t.raiderFleets++
		}
	}
	return queued
}

func (t *plan5) lookAtPlanet5(p *engine.Planet) {
	const leastColonists, fortsUntil, fullQueue = 200, 25, 24
	base := p.StarbaseSlot()
	if !p.HasStarbase() || colonists(p) < leastColonists || base == 0 || base == 1 && t.turn() > fortsUntil {
		return
	}
	if t.selectPlanet(p.ID); len(p.Queue) >= fullQueue || !t.openShipQueue(p) {
		return
	}
	if have := t.PlanetResources(p, t.me); !t.throwPacket(p) {
		t.closeQueue(t.buildShips5(p, have))
	}
}

// orderMineLayers5 lets mine layers lay mines where they are; big groups move on now and then. It tells whether
// orderColonizer5 looks at the fleet too.
func (t *plan5) orderMineLayers5(f *engine.Fleet) bool {
	if isUnderWay(f) {
		if f.Waypoints[0].Task() != engine.TaskNone {
			t.clearTask(f)
		}
		return false
	}
	if t.joinsOthers(f, t.layersAtStart, 55, 40, mineLayer5, mineLayer5) {
		return false
	}
	if t.movesMinelayers(f, mineLayer5) || f.Waypoints[0].Task() == engine.TaskLayMines {
		return true
	}
	t.layMinesHere(f, layYears)
	return false
}

// orderMiners5 lets robot miners mine where they are; from an own planet with poor ground they go to a better one. The
// answer is that of orderMineLayers5.
func (t *plan5) orderMiners5(f *engine.Fleet) bool {
	if t.joinsOthers(f, t.minerFleets, 58, 48, robotMiner, robotMinerLast) {
		return false
	}
	if f.Waypoints[0].Task() != engine.TaskRemoteMining {
		t.selectFleet(f.ID)
		t.waypoint(0).SetTask(engine.TaskRemoteMining)
		t.storeSelected()
		return false
	}
	if p := t.PlanetByID(f.PlanetID); p != nil && p.Owner == t.me {
		if left := sumOfConcentrations(p); left < 30 || left < 60 && t.below(3) == 0 {
			t.sendToRichGround(f)
			return false
		}
	}
	if t.below(10) == 0 {
		t.sendToRichGround(f)
	}
	return true
}

// lookAtWarfleet5 notes the planet that a warfleet is at or goes to as taken.
func (t *plan5) lookAtWarfleet5(f *engine.Fleet) {
	if !hasOneOf(f, slots(warship5, t.lastBattleship)) {
		return
	}
	planet := f.PlanetID
	if headsFor(f, engine.WaypointPlanet) {
		planet = f.Waypoints[1].TargetID
	}
	if planet != none && t.info[planet].attackWorth != 0 {
		t.info[planet].attackWorth |= worthTaken
	}
}

// findPlace gives a colony ship colonists and a planet, or a wormhole to look behind; else it is scrapped where it is.
func (c *commander) findPlace(f *engine.Fleet) {
	const mostColonists = 25
	planet, hole := c.nearestToColonize(f, true)
	if planet == none && hole == nil {
		if f.PlanetID != none {
			c.scrap(f)
		}
		return
	}
	c.selectFleet(f.ID)
	if f.PlanetID != none {
		aboard := int32(0)
		if here := c.PlanetByID(f.PlanetID); here != nil {
			aboard = min(colonists(here)/10, mostColonists)
		}
		c.moveColonists(f, int16(aboard))
	}
	if planet != none {
		c.sendColonizer(f, planet)
	} else {
		c.sendToMapObject(f, hole)
	}
}

// orderColonizer5 is for the colony ships; in the first turns the other ships are scrapped.
func (t *plan5) orderColonizer5(f *engine.Fleet) {
	const firstTurns, fewPeople = 10, 50
	hasSpare := t.hasSpare && f.ShipCount[spareColonyShip] != 0
	if t.turn() <= firstTurns && (f.Ships(mineLayer5) > 0 || f.ShipCount[warship5] != 0) {
		t.scrap(f)
		return
	}
	if isUnderWay(f) {
		if hasSpare && t.outdated[spareColonyShip] {
			t.dropWaypoints(f)
			t.sendToRefuel(f, false)
		}
		return
	}
	if f.ShipCount[colonyShip] == 0 && !hasSpare {
		return
	}
	if f.PlanetID != none && t.hasSpare && t.colonyShip == colonyShip {
		t.scrap(f)
		return
	}
	if p := t.PlanetByID(f.PlanetID); p != nil && t.level() > 1 {
		switch {
		case p.Owner == none && f.Cargo[engine.CargoColonists] == 0:
			t.sendToRefuel(f, true)
			return
		case p.Owner == none:
			t.selectFleet(f.ID)
			t.waypoint(0).SetTask(engine.TaskColonize)
			t.storeSelected()
			return
		case p.Owner != t.me && !p.HasStarbase() && p.PopulationEstimate&engine.PopulationEstimateMask < fewPeople:
			return
		}
	}
	t.findPlace(f)
}

func (t *plan5) lookAtFleet5(f *engine.Fleet, lists *fleetLists) {
	const minesFrom = 40
	switch {
	case f.Ships(mineLayer5) > 0 && t.turn() > minesFrom:
		if !t.orderMineLayers5(f) {
			return
		}
	case (f.Ships(robotMiner) > 0 || f.Ships(robotMinerLast) > 0) && !isUnderWay(f):
		if !t.orderMiners5(f) {
			return
		}
	case t.hasWarship(f):
		lists.own = prepend(lists.own, f)
		t.lookAtWarfleet5(f)
	case t.hasFreighter(f):
		t.lookAtFreighter0(f)
	}
	t.orderColonizer5(f)
}

// orderWarfleet5: when there are many warfleets a small one may join another; else it gets its own orders.
func (t *plan5) orderWarfleet5(f *engine.Fleet) {
	const near, far = 100, 200
	if t.warfleets > 100 || t.warfleets > 90 && t.below(3) == 0 {
		ships := 0
		for slot := warship5; slot <= bomberLast5; slot++ {
			ships += int(f.Ships(slot))
		}
		if (t.below(100) > ships-10 || t.below(20) == 0) && t.followNearest(f, warship5, bomberLast5, near, far) {
			return
		}
	}
	strength, bombers := t.strength5(f)
	t.orderWarfleet(f, strength, bombers)
}

// orderRaiders5: raiders gather while there are many fleets of them, else they attack.
func (t *plan5) orderRaiders5(f *engine.Fleet, lists *fleetLists) {
	const near, far, bigFleet, lateTurns = 36, 72, 20, 120
	many, tooMany := 60, 70
	if t.turn() > lateTurns {
		many, tooMany = 40, 50
	}
	if t.raiderFleets > tooMany || t.raiderFleets > many && t.below(3) == 0 {
		ships := int16(f.Y) // QUIRK: without a design it takes the word in front of the numbers of ships
		if t.raider != noDesign {
			ships = f.Ships(t.raider)
		}
		if (ships < bigFleet || t.below(20) == 0) && t.followNearest(f, raider5, raiderLast5, near, far) {
			return
		}
	}
	t.orderAttack(f, lists.own, lists.enemies, t.sparesComputers())
	t.weakStrength = -1
}

// playKind5 is the turn of kind 5. It lives on warfleets with bombers, mines planets with robots and throws minerals
// from planet to planet.
func (c *commander) playKind5() {
	const researchPercent, spareUntil, warshipsAtStart, mapObjectLimit = 15, 40, 6, 200 * 200
	const devicesFrom, planetsPerDevice, mostDevices, manyShips = 120, 20, 10, 1000
	t := &plan5{commander: c}
	c.chooseResearch(c.goals(kind5Lists), researchPercent)
	if c.turn() < spareUntil || c.spareIsColonyShip() {
		t.hasSpare = true
		if c.canBuild(engine.PartsEngines, galaxyScoop) && c.hasNoShips(spareColonyShip) {
			c.dropDesign(spareColonyShip)
			t.hasSpare = false
		}
	}
	t.lastBattleship = battleshipLast5
	if t.hasSpare {
		t.lastBattleship--
	}
	c.mergeFleets(slots(warship5, t.lastBattleship, bomber5, bomberLast5))
	c.mergeFleets(slots(mineLayer5, mineLayer5))
	c.mergeFleets(slots(robotMiner, robotMinerLast))
	c.mergeFleets(slots(raider5, raiderLast5))
	c.limits = c.limitsFrom(warshipsAtStart)
	t.renewDesigns()
	t.countFleets()
	for n := range c.info {
		c.info[n].taken = false
	}
	for _, p := range c.own {
		c.info[p.ID].taken = true
	}
	// QUIRK: it asks for the engine with the number that the genesis device has in a production queue.
	if c.turn() > devicesFrom && c.canBuild(engine.PartsEngines, engine.ProdGenesisDevice) {
		t.genesisDevices = min(int(c.player().PlanetCount)/planetsPerDevice, mostDevices)
	}
	c.ratePlanets0()
	for _, p := range c.own {
		t.lookAtPlanet5(p)
	}

	var lists fleetLists
	for _, f := range c.Fleets {
		// QUIRK: a fleet of any player that goes to a map object far away is stopped.
		if headsFor(f, engine.WaypointMapObject) && squareBetween(fleetPlace(f), waypointPlace(&f.Waypoints[1])) > mapObjectLimit {
			c.dropWaypoints(f)
		}
		if f.Owner == c.me {
			t.lookAtFleet5(f, &lists)
		} else {
			lists.enemies = prepend(lists.enemies, f)
		}
	}
	for _, f := range c.Fleets {
		if f.Owner == c.me && !isUnderWay(f) && c.hasFreighter(f) {
			c.setFreighterPlan(f)
			c.orderFreighter5(f)
		}
	}
	t.weakStrength = manyShips
	for _, f := range c.Fleets {
		if f.Owner != c.me {
			continue
		}
		if onlyOutdated(f, &t.outdated) && c.retireFleet(f) {
			if f.Waypoints[0].Task() == engine.TaskScrap {
				t.weakStrength = manyShips
			}
			continue
		}
		warships := slots(warship5, bomberLast5)
		warships[spareColonyShip] = !t.hasSpare
		if hasOneOf(f, warships) {
			t.orderWarfleet5(f)
		} else if c.hasWarship(f) && !headsFor(f, engine.WaypointFleet) {
			t.orderRaiders5(f, &lists)
		}
	}
	c.finishTurn(0)
}
