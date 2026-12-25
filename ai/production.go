package ai

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/turn"
)

// Where queueProduction puts an item.
const (
	queueFront = iota
	queueEnd
	queueAlone // in place of all that is there
)

const (
	noLimit    = 1023 // a quantity in the list of available items
	resources  = engine.Minerals
	budgetSize = engine.Minerals + 1
)

// budget is an amount of each mineral and of resources.
type budget [budgetSize]int32

func sameItem(a, b engine.ProdItem) bool { return a.Item() == b.Item() && a.Class() == b.Class() }

func queueHas(queue []engine.ProdItem, class, first, last uint16) bool {
	return slices.ContainsFunc(queue, func(e engine.ProdItem) bool {
		return e.Class() == class && e.Item() >= first && e.Item() <= last
	})
}

func hasStarbaseQueued(queue []engine.ProdItem) bool {
	return queueHas(queue, engine.ProdClassShip, engine.StarbaseDesignBase, 127)
}

func (c *commander) offer(item, quantity, class uint16) {
	c.available = append(c.available, engine.PackProdItem(item, quantity, class))
}

// openQueue starts an edit of the queue of the cursor planet: it lists what can be added.
func (c *commander) openQueue() {
	c.leftoversBefore = c.cursor.Installations2 & engine.PlanetLeftoverResearchOnly
	c.queue = append(make([]engine.ProdItem, 0, len(c.cursor.Queue)+1), c.cursor.Queue...)
	c.available = c.available[:0]
	c.queueOpen = true
	c.offerDesigns()
	c.offerPlanetItems()
	// What is queued is not available any more. What cannot be built any more becomes alchemy of quantity 0.
	for n, entry := range c.queue {
		at := slices.IndexFunc(c.available, func(e engine.ProdItem) bool { return sameItem(e, entry) })
		if at < 0 {
			c.queue[n] = entry>>engine.ProdPercentShift<<engine.ProdPercentShift | engine.PackProdItem(engine.ProdAlchemy, 0, engine.ProdClassPlanet)
			continue
		}
		there := c.available[at].Quantity()
		quantity := min(entry.Quantity(), there)
		c.queue[n] = entry.WithQuantity(quantity)
		if there != noLimit {
			c.available[at] = c.available[at].WithQuantity(there - quantity)
		}
	}
}

func (c *commander) offerDesigns() {
	const foreignHull = 128
	usable := func(d *engine.ShipDesign) bool { return d.Flags&(engine.DesignFree|foreignHull) == 0 }
	p := &c.cursor
	if p.HasStarbase() {
		dock := c.Hull(c.starbase(int(p.StarbaseSlot())).Hull).Hold
		for slot := range c.ShipDesigns[c.me] {
			if d := c.design(slot); dock != 0 && usable(d) && uint16(dock) >= d.Mass {
				c.offer(uint16(slot), noLimit, engine.ProdClassShip)
			}
		}
	}
	for slot := range c.StarbaseDesigns[c.me] {
		if built := p.HasStarbase() && int(p.StarbaseSlot()) == slot; usable(c.starbase(slot)) && !built {
			c.offer(uint16(engine.StarbaseDesignBase+slot), 1, engine.ProdClassShip)
		}
	}
}

func (c *commander) offerPlanetItems() {
	const genesisDevice, mostOfAnItem = 14, 1020
	p := &c.cursor
	planetItem := func(item uint16, quantity int16) {
		if quantity > 0 {
			c.offer(item, uint16(quantity), engine.ProdClassPlanet)
		}
	}
	if c.ItemUsable(engine.PartsPlanetary, genesisDevice, c.me) == engine.UsableNow {
		planetItem(engine.ProdGenesisDevice, 1)
	}
	if warp, _ := c.MassDriverWarp(p); warp > 0 {
		for item := uint16(engine.ProdPacketIronium); item <= engine.ProdPacketMixed; item++ {
			planetItem(item, noLimit)
		}
	}
	planetItem(engine.ProdFactory, min(c.FullFactories(p, c.me)-int16(p.Factories()), mostOfAnItem))
	planetItem(engine.ProdMine, min(c.FullMines(p, c.me)-int16(p.Mines()), mostOfAnItem))
	planetItem(engine.ProdDefense, c.FullDefenses(p, c.me)-int16(p.Defenses()))
	planetItem(engine.ProdAlchemy, noLimit)
	trait := c.player().PrimaryTrait()
	if p.Scanner() == engine.PlanetNoScanner && trait != engine.TraitAlternateReality {
		planetItem(engine.ProdScannerBest, 1)
	}
	planetItem(engine.ProdTerraform, c.TerraformStepsLeft(p, c.me))
	for item := uint16(engine.ProdAutoMines); item <= engine.ProdAutoPackets; item++ {
		useless := item <= engine.ProdAutoDefenses && trait == engine.TraitAlternateReality ||
			(item == engine.ProdAutoMinTerraform || item == engine.ProdAutoMaxTerraform) && trait == engine.TraitClaimAdjuster
		if !useless {
			planetItem(item, noLimit)
		}
	}
}

// closeQueue takes the edited queue over into the planet, or throws it away.
func (c *commander) closeQueue(accepted bool) {
	if accepted {
		c.cursor.Queue = c.queue
		if len(c.queue) == 0 {
			c.cursor.Queue = nil
		}
		c.storePlanet(&c.cursor)
		c.readPlanet(c.cursor.ID)
	} else {
		c.cursor.Installations2 = c.cursor.Installations2&^engine.PlanetLeftoverResearchOnly | c.leftoversBefore
	}
	c.queue, c.queueOpen = nil, false
}

// queueProduction puts an item in the queue of the selected planet. When the queue is not open it does that itself
// and queues no more than what is available.
func (c *commander) queueProduction(item, quantity, class uint16, position int) {
	const full = 200
	if len(c.cursor.Queue) > full {
		return
	}
	opened := !c.queueOpen
	if opened {
		c.openQueue()
		wanted, room := engine.PackProdItem(item, 0, class), uint16(0)
		if n := slices.IndexFunc(c.available, func(e engine.ProdItem) bool { return sameItem(e, wanted) }); n >= 0 {
			room = c.available[n].Quantity()
		}
		quantity = min(quantity, room)
	}
	if quantity != 0 {
		entry := engine.PackProdItem(item, quantity, class)
		switch position {
		case queueFront:
			c.queue = slices.Insert(c.queue, 0, entry)
		case queueEnd:
			c.queue = append(c.queue, entry)
		case queueAlone:
			c.queue = append(c.queue[:0], entry)
		}
	}
	if opened {
		c.closeQueue(quantity != 0)
	}
}

func (c *commander) queueShips(slot int, count uint16) {
	c.queueProduction(uint16(slot), count, engine.ProdClassShip, queueEnd)
}
func (c *commander) queueStarbase(slot int) { c.queueShips(engine.StarbaseDesignBase+slot, 1) }
func (c *commander) queueOnPlanet(item uint16, quantity int16, position int) {
	c.queueProduction(item, uint16(quantity), engine.ProdClassPlanet, position)
}

// howMany is how many of a planet item can still be added to the open queue.
func (c *commander) howMany(item uint16) uint16 {
	for _, e := range c.available {
		if e.Class() == engine.ProdClassPlanet && e.Item() == item {
			return e.Quantity()
		}
	}
	return 0
}

// resourcesForQueue is what a planet has for its queue. QUIRK: whether research takes its part is a setting of the
// cursor planet, whatever planet is asked about.
func (c *commander) resourcesForQueue(p *engine.Planet) int32 {
	all := int32(c.PlanetResources(p, c.me))
	if c.cursor.Installations2&engine.PlanetLeftoverResearchOnly != 0 {
		return all
	}
	return all + int32(c.player().ResearchPercent)*all/-100
}

// budgetOf is what a planet can spend this turn: its minerals, those from its mines too, and its resources.
func (c *commander) budgetOf(p *engine.Planet) (all budget) {
	for kind, mined := range c.MineralOutput(p, engine.NoRobots, nil, false) {
		all[kind] = mined + int32(p.SurfaceCargo[kind])
	}
	all[resources] = c.resourcesForQueue(p)
	return all
}

func (c *commander) queueCost(p *engine.Planet) (total budget) {
	for _, entry := range p.Queue {
		for kind, cost := range c.ItemCost(p, entry, c.me) {
			total[kind] += cost * int32(entry.Quantity())
		}
	}
	return total
}

// budgetLeft is what the queue of a planet leaves over.
func (c *commander) budgetLeft(p *engine.Planet) budget {
	left, cost := c.budgetOf(p), c.queueCost(p)
	for kind := range left {
		left[kind] -= cost[kind]
	}
	return left
}

// buildMinesFirst puts mines in front of the queue of every own planet where the first item waits for minerals and
// is not done later for it. QUIRK: what is tried out is stored at once, and only the copy in the cursor, which is
// then lost, is put right: the mines, or one unit of automatic alchemy, stay queued.
func (c *commander) buildMinesFirst() {
	for _, p := range c.own {
		c.minesFirst(p)
	}
}

func (c *commander) turnsUntilDone(n int, never int16) int16 {
	first, _ := turn.Forecast(c.Game, &c.cursor, n)
	if first == -1 {
		return never
	}
	return first
}

func (c *commander) minesFirst(p *engine.Planet) {
	const neverNow, neverLater = 600, 700
	if len(p.Queue) == 0 {
		return
	}
	entry := p.Queue[0]
	if entry.Class() == engine.ProdClassPlanet {
		switch entry.Item() {
		case engine.ProdMine, engine.ProdAutoAlchemy, engine.ProdAlchemy, engine.ProdTerraform:
			return
		}
	}
	c.selectPlanet(p.ID)
	turnsNow := c.turnsUntilDone(0, neverNow)
	if turnsNow == 1 {
		return
	}
	cost := c.ItemCost(p, entry, c.me)
	available := c.resourcesForQueue(&c.cursor)
	if int32(turnsNow-1)*available < cost[resources] {
		return // it waits for resources
	}
	mines := max(int32(c.MaxMines(&c.cursor, c.me, true))-int32(c.cursor.Mines()), 0)
	if mineCost := int32(c.player().Attrs[engine.RaceAttrMineCost]); mineCost*mines > available {
		mines = engine.Idiv32(available, mineCost)
	}
	c.openQueue()
	if mines <= 0 {
		c.queueOnPlanet(engine.ProdAutoAlchemy, 1, queueFront)
		c.closeQueue(true)
		return
	}
	c.queueOnPlanet(engine.ProdMine, int16(mines), queueFront)
	c.closeQueue(true)
	withMines := c.turnsUntilDone(1, neverLater)
	percent := c.cursor.Queue[0] >> engine.ProdPercentShift << engine.ProdPercentShift
	c.cursor.Queue[0] = percent | engine.PackProdItem(engine.ProdAutoAlchemy, 1, engine.ProdClassPlanet)
	withAlchemy := c.turnsUntilDone(1, neverLater)
	switch {
	case withAlchemy < turnsNow && withAlchemy < withMines:
	case withMines <= turnsNow:
		c.cursor.Queue[0] = percent | engine.PackProdItem(engine.ProdMine, uint16(mines), engine.ProdClassPlanet)
	default:
		c.cursor.Queue = c.cursor.Queue[1:]
	}
}

// defensesToQueue is how many defenses a planet builds under attack, and how many units of alchemy it makes for
// those that the minerals do not pay for.
func (c *commander) defensesToQueue(have budget, room int16) (defenses, alchemy int16) {
	const minerals, resourcesEach, most, many, withAlchemy, alchemyEach = 5, 25, 100, 5, 150, 5
	affordable := int16(most)
	for _, amount := range have[:engine.Minerals] {
		if amount/minerals < int32(affordable) {
			affordable = int16(amount / minerals)
		}
	}
	wanted := int16(have[resources] / resourcesEach)
	if wanted > many {
		wanted += wanted / -6
	}
	if wanted = min(wanted, room); wanted <= affordable {
		return wanted, 0
	}
	each := int16(100)
	if c.player().HasTrait(engine.LesserMineralAlchemy) {
		each = 25
	}
	left := have[resources] + have[resources]/-10 - int32(each*affordable)
	more := max(int16(left/withAlchemy), 0)
	return affordable + more, more * alchemyEach
}

// queueDefenses puts defenses, and alchemy when it needs that, at the front of the queue of a planet.
func (c *commander) queueDefenses(p *engine.Planet) {
	const leastResources = 50
	have := c.budgetOf(p)
	if queueHas(p.Queue, engine.ProdClassPlanet, engine.ProdDefense, engine.ProdDefense) || have[resources] < leastResources {
		return
	}
	c.selectPlanet(p.ID)
	c.openQueue()
	defenses, alchemy := int16(0), int16(0)
	if room := c.howMany(engine.ProdDefense); room > 0 {
		defenses, alchemy = c.defensesToQueue(have, int16(room))
	}
	if defenses > 0 {
		c.queueOnPlanet(engine.ProdDefense, defenses, queueFront)
	}
	if alchemy > 0 {
		c.queueOnPlanet(engine.ProdAlchemy, alchemy, queueFront)
	}
	c.closeQueue(defenses > 0 || alchemy > 0)
}

// isPacketTarget: a foreign planet seen in the last two turns that a mineral packet hurts.
func (c *commander) isPacketTarget(p *engine.Planet) bool {
	const strongDefenses, smallPopulation = 14, 750
	if p.Owner == none || p.Owner == c.me || p.Turn+2 < c.Header.Turn {
		return false
	}
	estimate, owner := p.PopulationEstimate, &c.Players[p.Owner]
	if estimate>>engine.DefenseEstimateShift >= strongDefenses && estimate&engine.PopulationEstimateMask >= smallPopulation || owner.LivesInStarbases() {
		return false
	}
	return !p.HasStarbase() || owner.PrimaryTrait() != engine.TraitPacketPhysics
}

// packetTarget is a random planet in range that is worth a packet, or nil. A planet with more than 12500 of a
// mineral throws farther.
func (c *commander) packetTarget(from *engine.Planet, two int16) (target *engine.Planet) {
	const manyMinerals = 12500
	reach := c.Data.AI.PacketRangeSquared[two]
	if slices.ContainsFunc(from.SurfaceCargo[:engine.Minerals], func(amount uint32) bool { return int32(amount) > manyMinerals }) {
		reach *= 3
	}
	targets := 0
	for n := range c.Planets {
		p := &c.Planets[n]
		if !c.isPacketTarget(p) || squareBetween(c.near(from), c.near(p)) > reach {
			continue
		}
		if targets++; c.below(targets) == 0 {
			target = p
		}
	}
	return target
}

// queueMineralPacket: now and then a rich planet with a mass driver of warp 10 or more throws minerals at an enemy.
// Not for kind 4 and the two lowest levels. The planet is the selected one with its queue open.
func (c *commander) queueMineralPacket(p *engine.Planet, have budget) bool {
	const leastWarp, packetWarp, rich = 10, 13, 3000
	if c.kind() == 4 || queueHas(c.queue, engine.ProdClassPlanet, engine.ProdPacketIronium, engine.ProdPacketMixed) ||
		c.level() < 2 || have[0]+have[1]+have[2] <= rich || !p.HasStarbase() {
		return false
	}
	warp, two := c.MassDriverWarp(p)
	if warp < leastWarp || c.below(4) != 0 {
		return false
	}
	target := c.packetTarget(p, two)
	if target == nil {
		return false
	}
	c.cursor.DriverTarget = c.cursor.DriverTarget&^(engine.TargetWarpMask|engine.TargetPlanetMask) | engine.PackDriverTarget(target.ID, packetWarp)
	c.storePlanet(&c.cursor)
	c.queueSpareMinerals(have)
	return true
}

// queueSpareMinerals queues mixed packets when there is enough of all minerals, else packets of what is spare.
func (c *commander) queueSpareMinerals(have budget) {
	const muchGermanium, extraPackets, packetCost, mostPackets = 20000, 80, 200, 25
	if have[engine.CargoGermanium] > muchGermanium && c.below(3) != 0 {
		c.queueOnPlanet(engine.ProdPacketGermanium, extraPackets, queueEnd)
	}
	switch {
	case have[0] > 3000 && have[1] > 4000 && have[2] > 3000:
		c.queueOnPlanet(engine.ProdPacketMixed, 30, queueEnd)
	case have[0] > 1500 && have[1] > 2250 && have[2] > 1500:
		c.queueOnPlanet(engine.ProdPacketMixed, 15, queueEnd)
	default:
		for kind, keep := range [engine.Minerals]int32{1250, 2500, 1250} {
			if spare := have[kind] - keep; spare > 0 {
				c.queueOnPlanet(engine.ProdPacketIronium+uint16(kind), int16(min(max(spare/packetCost, 1), mostPackets)), queueEnd)
			}
		}
	}
}

// starbaseForPlanet is the starbase design that a player of kind 4 builds first on a planet, or noDesign: a station
// where all minerals are rich, else a fort.
func (c *commander) starbaseForPlanet(p *engine.Planet) int {
	const leastValue, leastColonists, rich = 15, 500, 15
	if p.HasStarbase() || engine.PlanetValue(p, c.player()) < leastValue || colonists(p) < leastColonists {
		return noDesign
	}
	c.selectPlanet(p.ID)
	if min(p.MineralConcentration[0], p.MineralConcentration[1], p.MineralConcentration[2]) > rich {
		return c.newestStation()
	}
	return c.newestFort()
}

// firstStarbaseFor is the design of the starbase that a planet without one gets, or noDesign.
func (c *commander) firstStarbaseFor(p *engine.Planet, design int) int {
	const leastColonists = 80
	switch {
	case c.kind() == 4:
		return c.starbaseForPlanet(p)
	case p.HasStarbase() && p.StarbaseSlot() < engine.StarbaseDesignsPerPlayer,
		colonists(p) < leastColonists, c.info[p.ID].ownWorth != 0, c.hubs.find(p.ID) == len(c.hubs.list):
		return noDesign
	}
	return design
}

// queueFirstStarbases builds a starbase on the planets that should have one, but not for kind 5.
func (c *commander) queueFirstStarbases(design int) {
	const tutorialGame, lastTurn = 9236297, 30
	tutorial := c.TutorialRuns || c.Header.GameID == tutorialGame && c.kind() == 1
	if c.kind() == 5 || tutorial && c.turn() > lastTurn {
		return
	}
	for n := range c.Planets {
		p := &c.Planets[n]
		if p.Owner != c.me {
			continue
		}
		wanted := c.firstStarbaseFor(p, design)
		if wanted == noDesign {
			continue
		}
		c.selectPlanet(p.ID)
		c.openQueue()
		queued := hasStarbaseQueued(c.queue)
		if !queued {
			c.queueStarbase(wanted)
		}
		c.closeQueue(!queued)
	}
}

// nextByState is the starbase design that kind 5 builds next on a planet, or noDesign.
func (c *commander) nextByState(p *engine.Planet) int {
	const small, group, leastCrowded = 4, 3, 15
	design := int(p.StarbaseSlot())
	state := c.starbaseStates[design]
	if state != designOutdated && (state != designOld || c.below(100) >= 10) {
		if design >= small {
			if design != 6 && design != 9 && c.below(100) < 8 {
				return design + 1
			}
			return noDesign
		}
		if percent := int(c.PlanetCapacityPercent(p, c.me)); percent <= leastCrowded || int(int16((percent-leastCrowded)*6)) <= c.below(100) {
			return noDesign
		}
	}
	if design >= small {
		if design += group; design >= engine.StarbaseDesignsPerPlayer {
			design -= 2 * group
		}
		return design
	}
	next := design + 1
	for next < 9 && c.starbaseStates[next] != designReady {
		next++
	}
	return next
}

// nextByFamily is the starbase design that the other kinds build next on a planet with a starbase, or noDesign: the
// next level when the planet has the minerals, or the same level of the newest family.
func (c *commander) nextByFamily(p *engine.Planet, base int) int {
	const leastMinerals, newTurns, longTurns = 200, 10, 50
	design := int(p.StarbaseSlot())
	level, last, firstLevel := design%secondFamily, 4, 0
	if isFort(design) {
		base, last, firstLevel = c.newestFort(), 2, 1
	}
	if design >= base && design <= base+last {
		if level >= last || c.starbase(design+2).IsFree() || c.below(100) >= 6 {
			return noDesign
		}
		for _, amount := range p.SurfaceCargo[:engine.Minerals] {
			if int32(amount) < leastMinerals {
				return noDesign
			}
		}
		return design + 2
	}
	age := max(int(int16(c.Header.Turn-c.starbase(base).TurnDesigned-newTurns)), 0)
	if age < longTurns {
		age /= 2
	}
	if c.below(100) >= age+5 {
		return noDesign
	}
	return level + base - firstLevel
}

// queueStarbaseUpgrade puts now and then a better starbase in the open queue of a planet.
func (c *commander) queueStarbaseUpgrade(p *engine.Planet, base int) bool {
	const kind4From = 40
	next := noDesign
	switch {
	case p.HasStarbase() && hasStarbaseQueued(c.queue):
	case c.kind() == 5:
		next = c.nextByState(p)
	case p.HasStarbase() && (c.kind() != 4 || c.turn() >= kind4From):
		next = c.nextByFamily(p, base)
	}
	if next != noDesign {
		c.queueStarbase(next)
	}
	return next != noDesign
}

const mostAtOnce = 4

// queueTerraforming queues up to 4 units when the environment of a planet is not ideal.
func (c *commander) queueTerraforming(p *engine.Planet) bool {
	const leastColonists = 200
	ideal := true
	for axis, center := range c.player().EnvCenter {
		ideal = ideal && p.EnvCurrent[axis] == uint8(center)
	}
	room := c.howMany(engine.ProdTerraform)
	if c.kind() == 4 || colonists(p) < leastColonists || ideal || room == 0 ||
		queueHas(c.queue, engine.ProdClassPlanet, engine.ProdTerraform, engine.ProdTerraform) {
		return false
	}
	c.queueOnPlanet(engine.ProdTerraform, int16(min(room, mostAtOnce)), queueEnd)
	return true
}

// queueDefensesWhenCrowded queues up to 4 defenses on a big planet with fewer than one for each 8000 colonists.
func (c *commander) queueDefensesWhenCrowded(p *engine.Planet) bool {
	const leastColonists, perDefense = 1600, 80
	room := c.howMany(engine.ProdDefense)
	if colonists(p) < leastColonists || int32(p.Defenses()) >= colonists(p)/perDefense || room == 0 ||
		queueHas(c.queue, engine.ProdClassPlanet, engine.ProdDefense, engine.ProdDefense) {
		return false
	}
	c.queueOnPlanet(engine.ProdDefense, int16(min(room, mostAtOnce)), queueEnd)
	return true
}

// isPlanned: small planets are left alone; one with a worth noted counts, but not for kind 0.
func (c *commander) isPlanned(p *engine.Planet) bool {
	if c.kind() == 0 {
		return colonists(p) >= 40
	}
	return colonists(p) >= 60 || c.info[p.ID].ownWorth != 0
}

// queueOneItem adds one thing to the open queue of a planet. The original also looks for a planetary scanner after
// the packets, but the scanner that openQueue offers is not one of those that it looks for, so it finds none.
func (c *commander) queueOneItem(p *engine.Planet, base int, have budget) bool {
	kind := c.kind()
	queued := false
	if kind == 0 || c.info[p.ID].ownWorth == 0 {
		queued = c.queueStarbaseUpgrade(p, base) || c.queueMineralPacket(p, have) || c.queueDefensesWhenCrowded(p)
	} else if kind == 4 {
		queued = c.queueStarbaseUpgrade(p, base)
	}
	return queued || kind != 0 && c.queueTerraforming(p)
}

// planProduction is the production of a turn after the ships: starbases, defenses, terraforming and mines; it also
// sets the warps of all fleets. base is the first slot of the newest family of stations.
func (c *commander) planProduction(base int) {
	const turnsPerSize = 10
	c.setAllWarps()
	c.queueFirstStarbases(base)
	for _, p := range c.own {
		if !c.isPlanned(p) {
			continue
		}
		have, cost := c.budgetOf(p), c.queueCost(p)
		if c.kind() != 5 && (cost[0] > have[0] || cost[1] > have[1] || cost[2] > have[2]) {
			continue
		}
		c.selectPlanet(p.ID)
		c.openQueue()
		c.closeQueue(c.queueOneItem(p, base, have))
	}
	if c.Header.Options()&engine.GameTutorial == 0 && (c.Header.UniverseSize+2)*turnsPerSize <= c.Header.Turn {
		for _, p := range c.own {
			if c.info[p.ID].bombersAbove {
				c.queueDefenses(p)
			}
		}
	}
	c.buildMinesFirst()
}

// minesMissing and factoriesMissing are how many more the colonists could run, besides queued ones.
func (c *commander) minesMissing(p *engine.Planet, queued int16) int16 {
	return max(c.MaxMines(p, c.me, false)-c.OperatedMines(p)-queued, 0)
}
func (c *commander) factoriesMissing(p *engine.Planet, queued int16) int16 {
	return max(c.MaxFactories(p, c.me, false)-c.OperatedFactories(p)-queued, 0)
}

func affordable(wanted int16, have, price int32) int16 {
	if wanted <= 0 {
		return 0
	}
	return min(int16(engine.Idiv32(have, price)), wanted)
}

func (c *commander) allTechReached() bool {
	const topLevel = 26
	return !slices.ContainsFunc(c.player().TechLevels[:], func(level int8) bool { return level != topLevel })
}

// unitsQueued is the number of units of a planet item in the open queue.
func (c *commander) unitsQueued(item uint16) (units int16) {
	for _, e := range c.queue {
		if e.Class() == engine.ProdClassPlanet && e.Item() == item {
			units += int16(e.Quantity())
		}
	}
	return units
}

// queueInstallations spends what the queue of a planet, which is open, leaves on factories, mines, alchemy or, for
// kind 5, terraforming.
func (c *commander) queueInstallations(p *engine.Planet) bool {
	const terraformCost, alchemyFrom = 70, 100
	left := c.budgetLeft(p)
	if left[resources] < 0 {
		return false
	}
	one := func(item uint16) budget {
		return c.ItemCost(p, engine.PackProdItem(item, 1, engine.ProdClassPlanet), c.me)
	}
	offered := func(item uint16) bool {
		return slices.ContainsFunc(c.available, func(e engine.ProdItem) bool {
			return e.Class() == engine.ProdClassPlanet && e.Item() == item
		})
	}
	mines, factories, alchemy := int16(0), int16(0), int16(0)
	if offered(engine.ProdMine) {
		mines = c.minesMissing(p, c.unitsQueued(engine.ProdMine))
	}
	if offered(engine.ProdFactory) {
		factories = c.factoriesMissing(p, c.unitsQueued(engine.ProdFactory))
	}
	if c.kind() == 5 {
		if steps := affordable(int16(c.howMany(engine.ProdTerraform)), left[resources]+terraformCost-1, terraformCost); steps > 0 {
			c.queueOnPlanet(engine.ProdTerraform, steps, queueFront)
			return true
		}
	}
	mineralsLeft := left[0] > 0 && left[1] > 0 && left[2] > 0
	if mineralsLeft {
		cost := one(engine.ProdFactory)
		if factories > 0 { // only in the tutorial does a factory cost more than germanium
			kind := engine.CargoGermanium
			if c.TutorialRuns {
				kind = engine.CargoIronium
			}
			for ; kind < engine.Minerals; kind++ {
				factories = min(factories, int16(engine.Idiv32(left[kind], cost[kind])))
			}
		}
		factories = affordable(factories, left[resources], cost[resources])
		left[resources] -= int32(factories) * cost[resources]
	} else {
		if len(p.Queue) > 0 && p.Queue[0].Class() == engine.ProdClassPlanet && (p.Queue[0].Item() == engine.ProdAutoAlchemy || p.Queue[0].Item() == engine.ProdAlchemy) {
			return false
		}
		factories = 0
	}
	mineCost := one(engine.ProdMine)[resources]
	mines = affordable(mines, left[resources], mineCost)
	left[resources] -= int32(mines) * mineCost
	if c.allTechReached() {
		alchemy = max(int16(engine.Idiv32(left[resources], one(engine.ProdAlchemy)[resources])+1), 0)
	}
	if factories > 0 {
		c.queueOnPlanet(engine.ProdFactory, factories, queueEnd)
	}
	if mines > 0 {
		c.queueOnPlanet(engine.ProdMine, mines, queueFront)
	}
	if alchemy > 0 && c.turn() > alchemyFrom {
		position := queueFront
		if mineralsLeft {
			position = queueEnd
		}
		c.queueOnPlanet(engine.ProdAlchemy, alchemy, position)
	}
	return factories+alchemy+mines > 0
}

// queueMinesAndFactories lets every own planet spend what it has left on installations.
func (c *commander) queueMinesAndFactories() {
	for _, p := range c.own {
		c.selectPlanet(p.ID)
		c.openQueue()
		c.closeQueue(c.queueInstallations(p))
	}
}
