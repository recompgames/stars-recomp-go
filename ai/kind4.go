package ai

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// What kind 4 remembers of the planets is in commander.memory: a word with the bytes in use, a word of marks for
// each planet of the universe, which stays from year to year, and behind that a word of needs for each planet, the
// second byte of which has a bit for each mineral that an own starbase is short of.
const (
	markDirection      = 7   // own: where its last exploring packet went, one of eight directions
	markColonizerBuilt = 8   // own: it built the last colony ship
	markExplored       = 16  // own: its last packet was an exploring one: skip a turn
	markPacketTurn     = 32  // a packet is on its way: counts down from 3
	markPacketComing   = 96  // the mask of that
	markAimed          = 128 // own: the last packet at an enemy needs more than a year: do not turn the mass driver yet

	needsNoColonizer  = 1 // a colony ship is there and knows no planet to go to
	needsWaitingOne   = 2 // the freighters that wait there for work, 3 at most
	needsWaiting      = 6
	needsFreightShift = 3 // the freighters that bring colonists, 3 at most
	needsFreightOne   = 1 << needsFreightShift
	needsFreight      = 3 << needsFreightShift
	needsGuard        = 32 // its guard is weaker than it should be
	needsHasGuard     = 64
)

// The ship designs of kind 4. The warships come in two generations; the older one is replaced when it has aged.
const (
	slot4Minelayer = 0
	slot4Colonizer = 1
	slot4Freighter = 2 // and 3
	slot4Escort    = 4 // and 5
	slot4Warship   = 6 // two groups of four
	slot4Guard     = 14
	slot4Last      = 15
	warshipGroup   = 4
	groupBig       = 2 // in a group: two fighters, a bigger one and a bomber
	groupBomber    = 3
)

const (
	kind4           = "kind_4"
	hullCruiser     = 7
	freighterPlan   = 4
	packetOverspeed = 3 // packets at enemies and exploring ones go three warps faster than the driver is made for
	spareMinerals   = 700
	packetsAtOnce   = 7
	packetResources = 5
	packetMinerals  = 70
	terraformPrice  = 70
)

// marks are the marks of a planet. The offset wraps, which QUIRK explorePacket needs.
func (c *commander) marks(planet uint16) *uint8 { return &c.memory[2+2*planet] }

func (c *commander) needsTable() int { return 2 * (int(c.Header.PlanetCount) + 1) }

// needs are the needs of a planet, and the minerals it is short of.
func (c *commander) needs(planet uint16) (flags, minerals *uint8) {
	at := c.needsTable() + 2*int(planet)
	return &c.memory[at], &c.memory[at+1]
}

// countUp adds one to a counter in some bits of a byte, unless it is at its maximum.
func countUp(b *uint8, mask, one uint8) {
	if *b&mask < mask {
		*b += one
	}
}

func (c *commander) apart(from, to *engine.Planet) int32 {
	return squareBetween(c.near(from), c.near(to))
}

func (c *commander) distance(from, to *engine.Planet) engine.F80 {
	a, b := c.near(from), c.near(to)
	return engine.F80FromFloat64(engine.DistanceBetween(a.X, a.Y, b.X, b.Y))
}

// driverWarp is the warp of a planet's mass drivers, one more when there are two.
func (c *commander) driverWarp(p *engine.Planet) int16 {
	warp, two := c.MassDriverWarp(p)
	return warp + two
}

func largestMineral(amounts *budget) int {
	largest := engine.CargoIronium
	if amounts[engine.CargoIronium] < amounts[engine.CargoBoranium] {
		largest = engine.CargoBoranium
	}
	if amounts[largest] < amounts[engine.CargoGermanium] {
		largest = engine.CargoGermanium
	}
	return largest
}

// mineralsNeeded: a starbase that has less of a mineral is short of it. The stations build the ships.
func mineralsNeeded(p *engine.Planet) int32 {
	if isFort(int(p.StarbaseSlot())) {
		return 10
	}
	return 1000
}

// The questions of nearestPlanetThat.

func (c *commander) sparesColonists(_, p *engine.Planet) bool {
	const many = 2200
	return p.Owner == c.me && colonists(p) > many && p.HasStarbase()
}

const freightRangeSquared = 400 * 400

func (c *commander) needsColonists(from, p *engine.Planet) bool {
	const few = 200
	flags, _ := c.needs(p.ID)
	return *flags&needsFreight == 0 && p.Owner == c.me && colonists(p) < few && c.apart(from, p) <= freightRangeSquared
}

// takesColonists: an own planet that will not have many colonists even with those on the way to it.
func (c *commander) takesColonists(from, p *engine.Planet) bool {
	const enough, perFreighter = 1000, 210
	flags, _ := c.needs(p.ID)
	coming := *flags & needsFreight
	return coming != needsFreight && p.Owner == c.me && colonists(p)+int32(coming>>needsFreightShift)*perFreighter < enough &&
		c.apart(from, p) <= freightRangeSquared
}

// baseNeedsMinerals: an own starbase, short of a mineral that from can spare, that a packet reaches within 3.5
// years. It flies at the warp of the slower of the two mass drivers, so that it can be caught.
func (c *commander) baseNeedsMinerals(from, p *engine.Planet) bool {
	const years = 3.5
	if !c.isOwnBase(nil, p) || *c.marks(p.ID)&markPacketComing != 0 {
		return false
	}
	_, wanted := c.needs(p.ID)
	helps := false
	for kind := range engine.Minerals {
		helps = helps || int32(from.SurfaceCargo[kind]) > spareMinerals && *wanted>>kind&1 != 0
	}
	if !helps {
		return false
	}
	slower := engine.F80FromInt32(int32(min(c.driverWarp(from), c.driverWarp(p))))
	reach := slower.Mul(slower).Mul(engine.F80FromFloat64(years))
	return !reach.Mul(reach).Less(engine.F80FromInt32(c.apart(from, p)))
}

// deadlyLoad is how many kT must arrive to kill the colonists of a planet, by the estimate the player has. stored:
// the damage of one kT goes through a double, which rounds it.
func deadlyLoad(estimate uint16, speed, catchSpeed int16, stored bool) int32 {
	const mostDamage, extraDamage, fullDefense, damagePerKT = 1000, 100, 95, 1.0 / 16000
	damage := min(int32(estimate&engine.PopulationEstimateMask)*4+extraDamage, mostDamage)
	energy := uint16(speed*speed-catchSpeed*catchSpeed) * (fullDefense - estimate>>engine.DefenseEstimateShift)
	perKT := engine.F80FromInt32(int32(energy)).Mul(engine.F80FromFloat64(damagePerKT))
	if stored {
		perKT = engine.F80FromFloat64(perKT.Float64())
	}
	return engine.F80FromInt32(damage).Div(perKT).Ftol()
}

// afterFlight is what an amount becomes when it changes by a factor for each year of a flight.
func afterFlight(factor float64, distance, aYear engine.F80, amount int32) int32 {
	return engine.Pow(engine.F80FromFloat64(factor), distance.Div(aYear)).Mul(engine.F80FromInt32(amount)).Ftol()
}

// canKill: a foreign planet whose colonists a packet of load kT from another planet kills within 2.5 years. Not one
// with a packet on the way, one of an alternate reality race, or one whose starbase is not known well enough to say
// what its mass driver catches.
func (c *commander) canKill(from, p *engine.Planet, load int32) bool {
	const years = 2.5
	if !c.isForeign(nil, p) || *c.marks(p.ID)&markPacketComing != 0 || c.Players[p.Owner].LivesInStarbases() {
		return false
	}
	catchSpeed := int16(0)
	if p.HasStarbase() {
		if c.StarbaseDesigns[p.Owner][p.StarbaseSlot()].Version != engine.CurrentRecordVersion {
			return false
		}
		catchSpeed = c.driverWarp(p)
	}
	speed, two := c.MassDriverWarp(from)
	if speed += packetOverspeed; speed == catchSpeed {
		return false
	}
	distance := c.distance(from, p)
	aYear := engine.F80FromInt32(int32(speed)).Mul(engine.F80FromInt32(int32(speed)))
	if aYear.Mul(engine.F80FromFloat64(years)).Less(distance) {
		return false
	}
	rest := 0.75
	if two != 0 {
		rest = 0.875
	}
	arrives := afterFlight(rest, distance, aYear, load)
	return p.PopulationEstimate&engine.PopulationEstimateMask != 0 && deadlyLoad(p.PopulationEstimate, speed, catchSpeed, false) <= arrives
}

// edgePoint is where one meets the edge of the map from a place in one of eight directions: 0 is right, 1 is right
// and up, and so on. x and y count from the corner of the map, size is the length of its sides.
func edgePoint(direction uint8, size, x, y int16) (int16, int16) {
	toRight := size - x
	above, below := toRight > y, y < x // of the diagonals of the map
	switch direction {
	case 0:
		return size, y
	case 1:
		if above {
			return x + y, 0
		}
		return size, y - toRight
	case 2:
		return x, 0
	case 3:
		if below {
			return x - y, 0
		}
		return 0, y - x
	case 4:
		return 0, y
	case 5:
		if above {
			return 0, y + x
		}
		return x - (size - y), size
	case 6:
		return x, size
	}
	if below {
		return size, y + toRight
	}
	return x + (size - y), size
}

// slideAlongEdge moves a point along the edge of the map; what goes over the corner goes on along the next edge.
func slideAlongEdge(along, across, by, size int16) (int16, int16) {
	over := int16(0)
	if along += by; along > size {
		over, along = along-size, size
	} else if along < 0 {
		over, along = -along, 0
	}
	if across == 0 {
		return along, over
	}
	return along, across - over
}

// planetToExplore is a planet near the edge of the map in a direction, for an exploring packet to fly to. The point
// at the edge is moved at random along the edge by 15 percent of its length and inwards by up to what a packet flies
// in a year. An own planet or one nearer than a year of flight is not taken; the answer is then none.
func (c *commander) planetToExplore(from *engine.Planet, direction uint8) uint16 {
	const mapStart, sizeUnit, spread, halfSpread = 1000, 400, 0.3, 0.15
	place, size := c.near(from), int16((c.Header.UniverseSize+1)*sizeUnit)
	speed, _ := c.MassDriverWarp(from)
	speed += packetOverspeed
	aYear := speed * speed
	part := func(of float64) int {
		return int(engine.F80FromInt32(int32(size)).Mul(engine.F80FromFloat64(of)).Ftol())
	}

	x, y := edgePoint(direction, size, int16(place.X-mapStart), int16(place.Y-mapStart))
	slide := int16(c.below(part(spread)) - part(halfSpread))
	if x == 0 || x == size {
		y, x = slideAlongEdge(y, x, slide, size)
	} else {
		x, y = slideAlongEdge(x, y, slide, size)
	}
	inwards := int16(c.below(int(aYear)))
	switch {
	case y == 0:
		y = inwards
	case y == size:
		y -= inwards
	case x == 0:
		x = inwards
	case x == size:
		x -= inwards
	}
	found := c.nearestPlanet(engine.Point{X: uint16(x + mapStart), Y: uint16(y + mapStart)})
	if known := c.PlanetByID(found); known != nil && known.Owner == c.me || squareBetween(c.Positions[found], place) < int32(aYear*aYear) {
		return none
	}
	return found
}

// aim sets where the packets of the selected planet go and how fast.
func (c *commander) aim(target uint16, speed int16) {
	c.cursor.DriverTarget = c.cursor.DriverTarget&^(engine.TargetPlanetMask|engine.TargetWarpMask) | engine.PackDriverTarget(target, uint16(speed))
	c.storePlanet(&c.cursor)
}

func (c *commander) queuePackets(mineral int, count int16) {
	c.queueOnPlanet(uint16(engine.ProdPacketIronium+mineral), count, queueFront)
}

// throwToOwnBase queues packets with what one own planet has too much of and the other needs. It tells whether
// there are any.
func (c *commander) throwToOwnBase(from, to *engine.Planet, packets int16) (queued bool) {
	_, wanted := c.needs(to.ID)
	for kind := range engine.Minerals {
		if int32(to.SurfaceCargo[kind]) >= mineralsNeeded(to) || int32(from.SurfaceCargo[kind]) <= spareMinerals {
			continue
		}
		count := min(packets, packetsAtOnce)
		c.queuePackets(kind, count)
		packets -= count
		*wanted &^= 1 << kind
		queued = true
	}
	if queued {
		c.aim(to.ID, min(c.driverWarp(from), c.driverWarp(to)))
	}
	return queued
}

// enemyToHit works out how much a planet can throw at an enemy and chooses the target, nil for none. The minerals
// that the production queue needs are taken off the budget. spare are the kT that are left.
func (c *commander) enemyToHit(from *engine.Planet, have *budget, cost budget) (target *engine.Planet, spare int32) {
	const mineralsKept, resourcesKept, leastLoad = 210, 5, 150
	spare = -mineralsKept
	for kind := range engine.Minerals {
		have[kind] -= cost[kind]
		spare += have[kind]
	}
	load := min(int32((int16(have[resources]/2)-resourcesKept)/packetResources)*packetMinerals, spare)
	if spare <= leastLoad {
		return nil, spare
	}
	return c.nearestPlanetThat(from, func(from, p *engine.Planet) bool { return c.canKill(from, p, load) }), spare
}

// throwAtEnemy queues as many packets as it takes to kill the colonists of a foreign planet, of the minerals there
// are most of.
func (c *commander) throwAtEnemy(from, to *engine.Planet, have budget, spare int32) {
	speed, two := c.MassDriverWarp(from)
	speed += packetOverspeed
	aYear, distance := engine.F80FromInt32(int32(speed*speed)), c.distance(from, to)
	loss := 1 / 0.75 // a packet that is too fast for the driver loses a part every year
	if two != 0 {
		loss = 1 / 0.875
	}
	load := min(deadlyLoad(to.PopulationEstimate, speed, c.driverWarp(to), true), spare)
	var packets [engine.Minerals]int16
	for load = afterFlight(loss, distance, aYear, load); load > 0; load -= packetMinerals {
		kind := largestMineral(&have)
		packets[kind]++
		have[kind] -= packetMinerals
	}
	for kind, count := range packets {
		if count > 0 {
			c.queuePackets(kind, count)
		}
	}
	c.aim(to.ID, speed)
	*c.marks(to.ID) |= markPacketComing
	marks := c.marks(from.ID)
	if aYear.Less(distance) {
		*marks |= markAimed
	}
	*marks &^= markExplored
}

// queueExploringPacket queues a packet of the mineral a planet has most of, if there is enough to spare.
func (c *commander) queueExploringPacket(p *engine.Planet) bool {
	const enough = 170
	left := c.budgetLeft(p)
	kind := largestMineral(&left)
	if left[kind] < enough {
		return false
	}
	c.queuePackets(kind, 1)
	return true
}

// exploreByPacket: now and then a planet throws a packet into the unknown, to see what it flies over. It tells
// whether one was queued. next is the planet behind the one that was found last.
// QUIRK: a planet that is aimed already uses what an earlier planet found, and the marks that are looked at and set
// are those of the planet behind the one found; when none was found these are the first byte of the memory.
// GOLDEN_GAMES.md tells about the value that next starts with.
func (c *commander) exploreByPacket(from *engine.Planet, next *uint16) (queued bool) {
	const directions = 7
	marks := c.marks(from.ID)
	aimed := *marks&markAimed != 0
	if *marks&markExplored != 0 && !aimed {
		*marks &^= markExplored
		return false
	}
	if !aimed {
		direction := uint8(c.below(directions))
		if *marks&markDirection == direction { // not the same way twice
			direction++
		}
		*marks = *marks&^markDirection | direction
		found := c.planetToExplore(from, direction)
		if found == none {
			*next = none
			return false
		}
		*next = found + 1
	}
	targetMarks := c.marks(*next)
	if *targetMarks&markPacketComing == 0 && c.queueExploringPacket(from) {
		*targetMarks |= markPacketComing
		*marks &^= markExplored
		if *marks&markAimed == 0 {
			*marks |= markExplored
		}
		queued = true
	} else {
		*marks &^= markExplored
	}
	target := c.cursor.DriverTarget&engine.TargetPlanetMask - 1
	if *marks&markAimed == 0 {
		target = *next - 1
	}
	*marks &^= markAimed
	speed, _ := c.MassDriverWarp(from)
	c.aim(target, speed+packetOverspeed)
	return queued
}

// throwPackets lets every own planet with a starbase build and aim mineral packets. A fort with minerals to spare
// supplies a starbase that is short of them; else the packet goes at an enemy planet that it can wipe out, or it
// explores.
func (c *commander) throwPackets() {
	next := uint16(280) // QUIRK: never set; most often the original has this
	for _, p := range c.own {
		if !p.HasStarbase() {
			continue
		}
		queued, aimed := false, *c.marks(p.ID)&markAimed != 0
		c.selectPlanet(p.ID)
		c.openQueue()
		have, cost := c.budgetOf(p), c.queueCost(p)
		var target *engine.Planet
		if !aimed && isFort(int(p.StarbaseSlot())) && slices.ContainsFunc(p.SurfaceCargo[:engine.Minerals], func(amount uint32) bool { return int32(amount) > spareMinerals }) {
			if packets := int16(have[resources]/2) / packetResources; packets >= packetsAtOnce {
				target = c.nearestPlanetThat(p, c.baseNeedsMinerals)
				if target != nil {
					queued = c.throwToOwnBase(p, target, packets)
				}
			}
		}
		if target == nil {
			spare := int32(0)
			if !aimed && (c.level() > 1 || c.level() == 1 && c.below(3) == 0) {
				target, spare = c.enemyToHit(p, &have, cost)
			}
			if target != nil {
				c.throwAtEnemy(p, target, have, spare)
				queued = true
			} else {
				queued = c.exploreByPacket(p, &next)
			}
		}
		c.closeQueue(queued)
	}
}

// The lists of parts of kind 4 by hull.
const (
	list4Destroyer        = 0 // 10
	list4DestroyerB       = 5
	list4Privateer        = 10
	list4PrivateerB       = 11
	list4Frigate          = 12
	list4B52              = 13
	list4B52Newer         = 14
	list4BattleshipBomber = 15
	list4NubianBomber     = 16
	list4Cruiser          = 17 // 9
	list4Battleship       = 26 // 7
	list4BattleshipBig    = 29
	list4Nubian           = 33
)

// make4 tries lists drawn from count ones until a design can be made.
// QUIRK: every failure leaves out the last one of them, not the one that failed.
func (c *commander) make4(slot int, hull uint16, first, count int) bool {
	for ; count > 0; count-- {
		if c.createFromList(slot, hull, kind4, first+c.below(count)) {
			return true
		}
	}
	return false
}

// olderThan: the design in this slot is in use and more than turns turns old.
func (c *commander) olderThan(slot int, turns uint16) bool {
	return !c.isFree(slot) && c.isOlder(slot, turns)
}

// makeWarshipGroup makes the four designs of a generation of warships: from the bigger fighter down, Nubians and
// battleships as far as they can be made, else cruisers.
func (c *commander) makeWarshipGroup(first int) {
	const cruisersPerSlot = 3
	slot := first + groupBig
	if c.make4(slot, hullNubian, list4Nubian, 3) {
		slot--
	}
	if c.make4(slot, hullBattleship, list4BattleshipBig, 4) {
		slot--
	}
	if c.make4(slot, hullBattleship, list4Battleship, 3) {
		slot--
	}
	choices := (first - slot + cruisersPerSlot) * cruisersPerSlot // the first cruiser may be any that a later slot could have
	cruiser := list4Cruiser + 9 - choices
	for ; slot >= first; slot-- {
		c.make4(slot, hullCruiser, cruiser, choices)
		choices, cruiser = cruisersPerSlot, list4Cruiser+cruisersPerSlot
		if slot-1 == first {
			cruiser = list4Cruiser
		}
	}
	bomber := first + groupBomber
	_ = c.createFromList(bomber, hullNubian, kind4, list4NubianBomber) || c.createFromList(bomber, hullBattleship, kind4, list4BattleshipBomber) ||
		c.createFromList(bomber, hullB52, kind4, list4B52Newer) || c.createFromList(bomber, hullB52, kind4, list4B52)
}

// createDesigns4 fills the free ship design slots as the game goes on and technology allows. The first design of the
// game gives way to a frigate that lays mines.
func (c *commander) createDesigns4() {
	const minelayerTurn, freighterTurn, escortTurn, earlyEscortUntil, warshipTurn, guardTurn = 5, 20, 30, 75, 40, 30
	const secondAfter, secondWarshipsAfter = 20, 30
	turn := c.turn()
	second := func(first int) bool { return c.isFree(first+1) && c.olderThan(first, secondAfter) }
	escort := func(slot, first int) {
		if turn > earlyEscortUntil || !c.createFromList(slot, hullDestroyer, kind4, first) {
			c.make4(slot, hullDestroyer, first, 5)
		}
	}
	if d := c.design(slot4Minelayer); !d.IsFree() && d.Hull != hullFrigate && c.level() > 1 && d.TotalRemaining == 0 && turn > minelayerTurn {
		c.dropDesign(slot4Minelayer)
	}
	if c.isFree(slot4Minelayer) {
		c.createFromList(slot4Minelayer, hullFrigate, kind4, list4Frigate)
	}
	if c.isFree(slot4Escort) && turn > escortTurn {
		escort(slot4Escort, list4Destroyer)
	}
	if second(slot4Escort) {
		escort(slot4Escort+1, list4DestroyerB)
	}
	if c.isFree(slot4Freighter) && turn > freighterTurn {
		c.createFromList(slot4Freighter, hullPrivateer, kind4, list4Privateer)
	}
	if second(slot4Freighter) {
		c.createFromList(slot4Freighter+1, hullPrivateer, kind4, list4PrivateerB)
	}
	for first := slot4Warship; first < slot4Guard; first += warshipGroup {
		if c.isFree(first) && (first == slot4Warship && turn > warshipTurn || c.olderThan(slot4Warship, secondWarshipsAfter)) {
			c.makeWarshipGroup(first)
		}
	}
	for slot := slot4Guard; slot <= slot4Last; slot++ {
		if c.isFree(slot) && (slot == slot4Guard && turn > guardTurn || c.olderThan(slot4Guard, secondAfter)) {
			_ = c.make4(slot, hullBattleship, list4Battleship, 7) || c.make4(slot, hullCruiser, list4Cruiser, 9) || c.make4(slot, hullDestroyer, list4Destroyer, 10)
		}
	}
}

// turn4 is what the parts of the turn of kind 4 hand on to each other.
type turn4 struct {
	*commander
	guardSize  int16 // half the ships that a guard or escort should have: grows with the game
	designAge  uint16
	stale      [shipDesigns]bool
	loopRest   int // see noteOwnWarfleet
	escort     int // the newest designs, and the newer generation of warships; noDesign for none
	guard      int
	freighter  int
	generation int

	freighters, minelayers, minelayerFleets, guardFleets, warfleets, smallWarfleets int

	ownFleets, enemyFleets []*engine.Fleet
	fleetNeeds             int // where the needs of planet 0 are for the walk through the fleets
}

func guardSize(turn int) int16 {
	size := 1
	if turn > 50 {
		size = (turn-50)/10 + 1
	}
	if turn > 100 {
		size += (turn - 100) / 10 * (turn / 100)
	}
	return int16(size)
}

// retirePairs gives up designs that have aged and have no ships, and marks the others as stale. The newest of each
// kind stays, but QUIRK for the guards the escort is taken off the list a second time.
func (t *turn4) retirePairs() {
	fresh := func(slot int) {
		if slot != noDesign {
			t.stale[slot] = false
		}
	}
	_, t.escort = t.retireDesigns(slot4Escort, slot4Escort+1, t.designAge, &t.stale)
	fresh(t.escort)
	_, t.guard = t.retireDesigns(slot4Guard, slot4Last, t.designAge, &t.stale)
	t.freighters, t.freighter = t.retireDesigns(slot4Freighter, slot4Freighter+1, t.designAge, &t.stale)
	fresh(t.freighter)
}

// retireWarships does the same for the two generations of warships. The first slot of a generation tells its age,
// so it stays as long as another one does.
func (t *turn4) retireWarships() {
	t.generation = noDesign
	for group := range 2 {
		first := slot4Warship + group*warshipGroup
		if !t.isFree(first) && t.Header.Turn-t.design(first).TurnDesigned > t.designAge {
			allDropped := true
			for slot := first + warshipGroup - 1; slot >= first; slot-- {
				switch {
				case t.isFree(slot):
				case t.design(slot).TotalRemaining == 0 && (allDropped || slot != first):
					t.dropDesign(slot)
				default:
					t.stale[slot], allDropped = true, false
				}
			}
			t.loopRest = first - 1
		}
		if !t.isFree(first) && (t.generation == noDesign || t.design(slot4Warship).TurnDesigned < t.design(first).TurnDesigned) {
			t.generation = group
		}
	}
}

// notePlanets works out what the planets need, and counts down the packets on their way.
// QUIRK: the walk through the fleets takes the needs of the last planet for the table, so what the fleets note lands
// too far on.
func (t *turn4) notePlanets() {
	t.fleetNeeds = t.needsTable()
	clear(t.memory[t.fleetNeeds:][:2*int(t.Header.PlanetCount)])
	for n := range t.Planets {
		p := &t.Planets[n]
		t.fleetNeeds = t.needsTable() + 2*int(p.ID)
		if marks := t.marks(p.ID); *marks&markPacketComing != 0 {
			*marks -= markPacketTurn
		}
		if t.isOwnBase(nil, p) {
			_, minerals := t.needs(p.ID)
			for kind := range engine.Minerals {
				if int32(p.SurfaceCargo[kind]) < mineralsNeeded(p) {
					*minerals |= 1 << kind
				}
			}
		}
	}
	t.ratePlanets0()
}

// needsFlags are the flags of the needs of a planet as the walk through the fleets sees them.
func (t *turn4) needsFlags(planet uint16) *uint8 { return &t.memory[t.fleetNeeds+2*int(planet)] }

func isGuard4(f *engine.Fleet) bool     { return hasOneOf(f, slots(slot4Guard, slot4Last)) }
func isFreighter4(f *engine.Fleet) bool { return hasOneOf(f, slots(slot4Freighter, slot4Freighter+1)) }

// firstWarship4 is the slot of the first escort or warship in a fleet, slot4Guard when it has none.
func firstWarship4(f *engine.Fleet) int {
	slot := slot4Escort
	for slot < slot4Guard && f.Ships(slot) <= 0 {
		slot++
	}
	return slot
}

// noteOwnWarfleet: QUIRK to tell warfleets from escorts it does not look at the ships, but at a variable left over
// from other loops: the slot where retireWarships stopped, or the limit for the bombers.
func (t *turn4) noteOwnWarfleet(f *engine.Fleet) {
	t.ownFleets = append(t.ownFleets, f)
	planet := f.PlanetID
	if headsFor(f, engine.WaypointPlanet) {
		planet = f.Waypoints[1].TargetID
	}
	if t.loopRest <= slot4Escort+1 || planet == none {
		t.smallWarfleets++
		return
	}
	if info := &t.info[planet]; info.attackWorth != 0 {
		info.attackWorth |= worthTaken
	}
	t.warfleets++
}

// noteFleets counts the fleets, lists them with the last one first, and notes the planets they are bound for.
func (t *turn4) noteFleets() {
	for _, f := range t.Fleets {
		if !t.colonizeStatesNote {
			t.nearestToColonize(f, false)
		}
		if f.Owner != t.me {
			t.enemyFleets = append(t.enemyFleets, f)
			continue
		}
		if isGuard4(f) {
			t.guardFleets++
			continue
		}
		if ships := f.Ships(slot4Minelayer); ships > 0 {
			t.minelayerFleets++
			t.minelayers += int(ships)
		}
		if firstWarship4(f) < slot4Guard {
			t.noteOwnWarfleet(f)
		} else if isFreighter4(f) && headsFor(f, engine.WaypointPlanet) && int32(f.Cargo[engine.CargoColonists]) > 0 {
			countUp(t.needsFlags(f.Waypoints[1].TargetID), needsFreight, needsFreightOne)
		}
	}
	slices.Reverse(t.ownFleets)
	slices.Reverse(t.enemyFleets)
}

// retireFleet4 leaves a fleet in deep space alone that is under way, wherever it goes.
func (t *turn4) retireFleet4(f *engine.Fleet) bool {
	return f.PlanetID == none && isUnderWay(f) || t.retireFleet(f)
}

// noteGuard notes that a planet has a guard, and whether it is strong enough; designs soon to be given up do not
// count.
func (t *turn4) noteGuard(f *engine.Fleet) {
	const soon = 10
	ships := int16(0)
	for slot := slot4Guard; slot <= slot4Last; slot++ {
		if t.Header.Turn-t.design(slot).TurnDesigned < t.designAge-soon {
			ships += f.Ships(slot)
		}
	}
	if ships <= 0 {
		return
	}
	flags := t.needsFlags(f.PlanetID)
	*flags = *flags&^needsGuard | needsHasGuard
	if !guardIsEnough(t.guardSize, ships) {
		*flags |= needsGuard
	}
}

func guardIsEnough(size, ships int16) bool { return size*2 <= ships }

// invade: a freighter at a foreign planet without a starbase beams its colonists down, then goes home.
func (c *commander) invade(f *engine.Fleet, p *engine.Planet) {
	c.readFleet(f.ID)
	c.selectFleet(f.ID)
	n := 1 // behind the last one, where it is of no use
	if here := c.waypoint(0); here.TargetID == p.ID && here.TargetKind() == engine.WaypointPlanet {
		n = 0
	}
	*c.waypoint(n) = c.invasionWaypoint(p.ID, 0)
	c.storeSelected()
	c.sendToRefuel(f, false)
	c.readFleet(f.ID)
}

// nextForFreighter is the planet where a freighter goes next, nil when it stays.
func (t *turn4) nextForFreighter(f *engine.Fleet, at *engine.Planet) *engine.Planet {
	const many, load = 2000, 1000
	loaded := false
	switch {
	case at.Owner == t.me:
		amount := int16(-load)
		if loaded = colonists(at) > many; loaded {
			amount = load
		}
		t.moveColonists(f, amount)
	case at.Owner == none || t.Players[at.Owner].LivesInStarbases() || at.HasStarbase():
		loaded = int32(f.Cargo[engine.CargoColonists]) > 0
	default:
		t.invade(f, at)
	}
	if !loaded {
		return t.nearestPlanetThat(at, t.sparesColonists)
	}
	target := t.nearestPlanetThat(at, t.needsColonists)
	if target == nil {
		target = t.nearestPlanetThat(at, t.takesColonists)
	}
	if target != nil {
		countUp(t.needsFlags(target.ID), needsFreight, needsFreightOne)
	} else if at.Owner == t.me {
		t.moveColonists(f, -load)
		countUp(t.needsFlags(at.ID), needsWaiting, needsWaitingOne)
	}
	return target
}

// orderFreighter4 loads or unloads a freighter with colonists and sends it on. From an own planet with many
// colonists it takes some to a planet with room for them; an empty one goes to a planet that has many. One in deep
// space goes to the nearest planet.
func (t *turn4) orderFreighter4(f *engine.Fleet) {
	var target *engine.Planet
	if at := t.PlanetByID(f.PlanetID); at != nil {
		target = t.nextForFreighter(f, at)
	} else {
		target = t.PlanetByID(t.nearestPlanet(fleetPlace(f)))
	}
	if target != nil {
		t.sendAtBestWarp(f, t.waypointAtPlanet(target.ID))
	}
}

// keepsTarget: a warfleet under way has a target that it should keep.
func (c *commander) keepsTarget(f *engine.Fleet) bool {
	const nearSquared = 250 * 250
	if len(f.Waypoints) <= 1 {
		return false
	}
	next := &f.Waypoints[1]
	switch next.TargetKind() {
	case engine.WaypointFleet:
		return squareBetween(fleetPlace(f), waypointPlace(next)) <= nearSquared
	case engine.WaypointPlanet:
		p := c.PlanetByID(next.TargetID)
		return p == nil || p.Owner != none && (p.Owner != c.me || p.HasStarbase()) || p.Turn != c.Header.Turn
	}
	return false
}

// What a warfleet at a planet does next.
const (
	warfleetStays = iota
	warfleetAttacks
	warfleetRetreats
)

// decide: the harder kinds of computer player attack with some luck before the fleet has the size it should have. In
// fighters the bigger ones count twice.
// QUIRK: for kind 4 the limits are those that a player of kind 0, 1, 2 or 5 set last, not its own. When none has
// played since the program started they are 0 here; what the original starts with is not known.
func (c *commander) decide(f *engine.Fleet, p *engine.Planet, fighters, bombers int16) int {
	const manyFighters, someFighters = 120, 60
	warships, pressOn := int16(c.limits.attackWarships), int16(c.limits.pressOnWarships)
	own, hard := p.Owner == c.me, c.level() > 1
	otherwise, times := warfleetRetreats, int16(4)
	if own {
		otherwise, times = warfleetStays, 3
		if warships <= fighters && int16(c.limits.attackBombers) <= bombers {
			return warfleetAttacks
		}
		if !hard || warships*2 >= fighters && fighters < someFighters {
			return otherwise
		}
		if c.below(10) < 5 {
			return warfleetAttacks
		}
	} else {
		if pressOn <= fighters && int16(c.limits.pressOnBombers) <= bombers {
			if p.Owner == none {
				return warfleetAttacks
			}
			return warfleetStays
		}
		c.clearTask(f)
		if !hard {
			return otherwise
		}
		if warships*2 < fighters && c.below(10) < 5 {
			return warfleetAttacks
		}
	}
	if warships*times < fighters && c.below(10) < 7 || fighters > manyFighters && c.below(10) < 7 {
		return warfleetAttacks
	}
	return otherwise
}

// sendWarfleet sends a warfleet to a planet, or after the nearest foreign fleet when there is none.
func (c *commander) sendWarfleet(f *engine.Fleet, target *engine.Planet) {
	if target != nil {
		c.info[target.ID].attackWorth |= worthTaken
		c.setDestination(f, c.waypointAtPlanet(target.ID), false)
	} else if enemy := c.nearestFleet(f, func(other *engine.Fleet) bool { return other.Owner != c.me }); enemy != nil {
		c.setDestination(f, waypointAt(engine.WaypointFleet, enemy.ID, fleetPlace(enemy)), false)
	}
}

const enemyRange = 450 // in which a warfleet in deep space looks for a planet

// orderWarfleet sends a fleet of warships and bombers of kind 4 or 5 to a planet to attack, or back to a starbase to
// gather more ships.
func (c *commander) orderWarfleet(f *engine.Fleet, fighters, bombers int16) {
	if c.keepsTarget(f) {
		return
	}
	f.Flags |= engine.FleetOrdered
	c.selectFleet(f.ID)
	if f.PlanetID == none {
		c.sendToEnemyPlanet(f, enemyRange)
		return
	}
	at := c.PlanetByID(f.PlanetID)
	switch c.decide(f, at, fighters, bombers) {
	case warfleetAttacks:
		c.sendWarfleet(f, c.planetToAttack(at))
	case warfleetRetreats:
		c.sendWarfleet(f, c.nearestPlanetThat(at, c.isOwnBase))
	}
}

func strength4(f *engine.Fleet) (fighters, bombers int16) {
	for first := slot4Warship; first < slot4Guard; first += warshipGroup {
		fighters += f.Ships(first) + f.Ships(first+1) + 2*f.Ships(first+groupBig)
		bombers += f.Ships(first + groupBomber)
	}
	return fighters, bombers
}

func (t *turn4) orderWarships(f *engine.Fleet) {
	const joinPercent, joinNear, joinFar = 75, 100, 200
	first, last := slot4Escort, slot4Escort+1
	if escorts := f.Ships(slot4Escort); escorts <= 0 {
		slot := firstWarship4(f)
		fighters, bombers := strength4(f)
		t.orderWarfleet(f, fighters, bombers)
		if first = slot4Warship; slot >= slot4Warship+warshipGroup {
			first += warshipGroup
		}
		last = first + warshipGroup - 1
	} else if escorts*2 >= t.guardSize || len(f.Waypoints) > 1 {
		t.orderAttack(f, t.ownFleets, t.enemyFleets, t.sparesComputers())
	}
	if len(f.Waypoints) == 1 && t.below(100) < joinPercent {
		t.followNearest(f, first, last, joinNear, joinFar)
	}
}

func (t *turn4) orderColonizer4(f *engine.Fleet) {
	const colonistsAdded = 250
	planet, _ := t.nearestToColonize(f, false)
	if planet == none {
		if here := &f.Waypoints[0]; here.TargetKind() == engine.WaypointPlanet {
			*t.needsFlags(here.TargetID) |= needsNoColonizer
		}
		return
	}
	t.selectFleet(f.ID)
	if f.PlanetID != none {
		t.readPlanet(f.PlanetID)
		if t.cursor.Owner == t.me {
			t.moveColonists(f, colonistsAdded)
		}
	}
	if t.sendColonizer(f, planet) && len(f.Waypoints) > 1 {
		t.info[f.Waypoints[1].TargetID].colonizeState = colonizeBound
	}
}

// movesMinelayers: a big fleet of minelayers now and then goes to another planet to lay mines there.
func (c *commander) movesMinelayers(f *engine.Fleet, layers int) bool {
	const bigFleet, reach = 7, 105
	if f.Ships(layers) < bigFleet || c.below(5) != 0 {
		return false
	}
	planet := c.randomPlanetWithin(fleetPlace(f), reach, true)
	if planet == none || planet == f.PlanetID {
		return false
	}
	c.clearTask(f)
	w := c.waypointAtPlanet(planet)
	w.SetTask(engine.TaskLayMines)
	c.setDestination(f, w, false)
	return true
}

// joinsOthers: a fleet joins others with ships in the slots first to last when there are many such fleets: always
// above most, two times in three above many.
func (c *commander) joinsOthers(f *engine.Fleet, fleets, most, many, first, last int) bool {
	const near, far = 72, 108
	return (fleets > most || fleets > many && c.below(3) != 0) && c.followNearest(f, first, last, near, far)
}

const layYears = 5

// orderMinelayer: a minelayer that has nothing to do joins others, goes elsewhere or lays mines where it is.
func (t *turn4) orderMinelayer(f *engine.Fleet) {
	if t.joinsOthers(f, t.minelayerFleets, 55, 40, slot4Minelayer, slot4Minelayer) || t.movesMinelayers(f, slot4Minelayer) {
		return
	}
	if f.Waypoints[0].Task() != engine.TaskLayMines {
		t.layMinesHere(f, layYears)
	}
}

// setFreighterPlan gives a freighter the battle plan for freighters.
func (c *commander) setFreighterPlan(f *engine.Fleet) {
	if f.BattlePlan != freighterPlan {
		c.selectFleet(f.ID)
		c.fleet.BattlePlan = freighterPlan
		c.storeSelected()
	}
}

func (t *turn4) orderFleet(f *engine.Fleet) {
	const firstTurns, minesFrom = 5, 40
	switch {
	case onlyOutdated(f, &t.stale) && t.retireFleet4(f):
	case isGuard4(f) && f.PlanetID != none:
		t.noteGuard(f)
	case firstWarship4(f) < slot4Guard:
		t.orderWarships(f)
	case len(f.Waypoints) > 1:
	case t.turn() <= firstTurns && f.Ships(slot4Minelayer) > 0:
		t.scrap(f) // the scout of the start
	case f.Ships(slot4Colonizer) > 0:
		t.orderColonizer4(f)
	case isFreighter4(f):
		t.setFreighterPlan(f)
		t.orderFreighter4(f)
	case f.Ships(slot4Minelayer) > 0 && t.turn() > minesFrom:
		t.orderMinelayer(f)
	}
}

// guardToBuild is the guard design to build at a planet, or noDesign. A planet that has no guard gets it more likely
// when there is a foreign planet within 300 light years.
func (t *turn4) guardToBuild(p *engine.Planet) int {
	const mostGuards, nearSquared, percentNear, percentFar = 40, 300 * 300, 50, 10
	flags, _ := t.needs(p.ID)
	if *flags&needsGuard != 0 && t.guard != noDesign {
		return t.guard
	}
	if *flags&needsHasGuard != 0 || t.guardFleets >= mostGuards {
		return noDesign
	}
	percent := percentFar
	if foreign := t.nearestPlanetThat(p, t.isForeign); foreign != nil && t.apart(p, foreign) <= nearSquared {
		percent = percentNear
	}
	if t.below(100) < percent {
		return t.guard
	}
	return noDesign
}

// queueWarships queues warships at a starbase, in one turn of ten, and in four of ten when it lacks 100 mines and
// 100 factories.
func (t *turn4) queueWarships(p *engine.Planet, guard int) bool {
	const manyMissing = 100
	choice, skip := t.below(100), 90
	if t.minesMissing(p, 0) >= manyMissing && t.factoriesMissing(p, 0) >= manyMissing {
		skip = 60
	}
	if t.below(100) < skip {
		return false
	}
	switch {
	case t.generation != noDesign && choice > 50:
		first := slot4Warship + t.generation*warshipGroup
		if !t.isFree(first) {
			t.queueShips(first, 2)
		}
		if !t.isFree(first + 1) {
			t.queueShips(first+1, 2)
		}
		if !t.isFree(first+groupBig) && t.below(100) < 75 {
			t.queueShips(first+groupBig, 1)
		}
		if !t.isFree(first+groupBomber) && t.below(100) < 50 {
			t.queueShips(first+groupBomber, 1)
		}
		t.warfleets++
	case guard != noDesign && choice > 25:
		t.queueShips(guard, 1)
		t.guardFleets++
	case t.escort != noDesign:
		t.queueShips(t.escort, 1)
		t.smallWarfleets++
	default:
		return false
	}
	return true
}

// buildAt queues terraforming and ships at an own planet whose queue is paid for. It tells whether something was
// queued.
func (t *turn4) buildAt(p *engine.Planet) (queued bool) {
	const leastValue, growthAgain, bigGrowth, mostColonizers, earlyTurns = 10, 5500, 15000, 40, 100
	const manyColonists, mostFreighters, mostMinelayers, minelayersBuilt, mostEscorts, mostWarfleets = 2000, 50, 10000, 4, 120, 250
	left := t.budgetLeft(p)
	if slices.Min(left[:]) < 0 {
		return false
	}
	value := engine.PlanetValue(p, t.player())
	if value < leastValue {
		t.queueOnPlanet(engine.ProdTerraform, int16(left[resources]/terraformPrice+1), queueEnd)
		return true
	}
	if t.PlanetValueFor(p, t.me) > value && left[resources] > terraformPrice {
		t.queueOnPlanet(engine.ProdTerraform, 1, queueEnd)
		queued = true
	}
	if !p.HasStarbase() || isFort(int(p.StarbaseSlot())) {
		return queued
	}

	marks := t.marks(p.ID)
	needs, _ := t.needs(p.ID)
	growth := colonists(p) * int32(t.player().GrowthPercent()) // people a year
	if (*marks&markColonizerBuilt == 0 || growth > growthAgain) && *needs&needsNoColonizer == 0 &&
		int32(t.design(slot4Colonizer).TotalRemaining) < mostColonizers && t.freePlanetInReach(p) {
		t.queueShips(slot4Colonizer, 1)
		*marks |= markColonizerBuilt
		queued = true
		if growth > bigGrowth && t.turn() < earlyTurns {
			t.queueShips(slot4Colonizer, 1)
		}
	} else {
		*marks &^= markColonizerBuilt
	}
	if colonists(p) > manyColonists && !t.isFree(slot4Freighter) && t.freighters < mostFreighters &&
		*needs&needsWaiting < needsWaitingOne && t.nearestPlanetThat(p, t.takesColonists) != nil {
		t.queueShips(t.freighter, 1)
		queued = true
	}
	if t.design(slot4Minelayer).Hull == hullFrigate && t.below(4) == 0 && t.minelayers < mostMinelayers &&
		t.queueMineLayers(p.ID, slot4Minelayer, minelayersBuilt, 10) {
		queued = true
	}
	guard := t.guardToBuild(p)
	if t.smallWarfleets > mostEscorts {
		t.escort = noDesign
	}
	if t.warfleets > mostWarfleets {
		t.generation = noDesign
	}
	return t.queueWarships(p, guard) || queued
}

// playKind4 is the turn of kind 4. It settles its planets with freighters full of colonists and lives by its mass
// drivers: mineral packets go to its own starbases, to foreign planets as weapons, and into the unknown to explore.
func (c *commander) playKind4() {
	const researchPercent, splitFrom, veryLate, lifeWhenLate = 17, 80, 400, 300
	if le.Uint16(c.memory) == emptyMemory {
		clear(c.memory)
		le.PutUint16(c.memory, uint16(c.needsTable()))
	}
	c.colonizeStatesNote = false
	c.renewStarbases()
	c.chooseResearch(c.goals(kind4), researchPercent)
	c.createDesigns4()
	pairs := [][2]int{{slot4Minelayer, slot4Minelayer}, {slot4Escort, slot4Escort + 1}, {slot4Guard, slot4Last},
		{slot4Warship, slot4Warship + warshipGroup - 1}, {slot4Warship + warshipGroup, slot4Guard - 1}}
	for _, pair := range pairs {
		c.mergeFleets(slots(pair[0], pair[1]))
	}

	t := &turn4{commander: c, guardSize: guardSize(c.turn()), designAge: c.designLife(), loopRest: int(c.limitsOfTurn().attackBombers)}
	if c.turn() >= veryLate {
		t.designAge = lifeWhenLate
	}
	t.retirePairs()
	t.retireWarships()
	if c.turn() > splitFrom {
		c.splitFleets(&t.stale)
		for _, pair := range [][2]int{{slot4Minelayer, slot4Minelayer}, {slot4Colonizer, slot4Colonizer}, {slot4Freighter, slot4Freighter + 1}} {
			c.splitFleets(slots(pair[0], pair[1]))
		}
	}
	t.notePlanets()
	t.noteFleets()
	for n := 0; n < len(c.Fleets); n++ {
		if f := c.Fleets[n]; f.Owner == c.me {
			t.orderFleet(f)
		}
	}
	for _, p := range c.own {
		c.selectPlanet(p.ID)
		c.openQueue()
		c.closeQueue(t.buildAt(p))
	}
	c.planProduction(c.newestStation())
	c.throwPackets()
	c.queueMinesAndFactories()
}
