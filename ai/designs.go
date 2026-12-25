package ai

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const (
	hullMediumFreighter = 1
	hullLargeFreighter  = 2
	hullSuperFreighter  = 3
	hullScout           = 4
	hullFrigate         = 5
	hullDestroyer       = 6
	hullBattleship      = 9
	hullDreadnought     = 10
	hullPrivateer       = 11
	hullRogue           = 12
	hullGalleon         = 13
	hullMiniColony      = 14
	hullColony          = 15
	hullMiniBomber      = 16
	hullB17             = 17
	hullStealthBomber   = 18
	hullB52             = 19
	hullMiner           = 22
	hullNubian          = 29
	hullMetaMorph       = 31
)

// bestPart is the best part that the player can build for a kind of design slot.
func (c *commander) bestPart(slotKind int) (part engine.DesignSlot, ok bool) {
	for _, candidate := range c.Data.AI.SlotKinds[slotKind] {
		for n := range candidate.Tries {
			item := candidate.BestItem - n
			if c.ItemUsable(candidate.Category, item, c.me) == engine.UsableNow {
				return engine.DesignSlot{Category: candidate.Category, Item: item}, true
			}
		}
	}
	return part, false
}

func setNumber(d *engine.ShipDesign, number int) {
	d.Flags = d.Flags&^engine.DesignNumberMask | uint8(number)<<engine.DesignNumberShift&engine.DesignNumberMask
}

// draftDesign fills a hull with the best parts of the slot kinds. There is no design when a slot has none.
func (c *commander) draftDesign(hull uint16, slotKinds []int) (d engine.ShipDesign, ok bool) {
	category, item := uint16(engine.PartsShipHulls), hull
	if hull >= engine.FirstStarbaseHull {
		category, item = engine.PartsStarbaseHulls, hull-engine.FirstStarbaseHull
	}
	if c.ItemUsable(category, uint8(item), c.me) != engine.UsableNow {
		return d, false
	}
	base := c.Hull(hull)
	d.Hull, d.Picture, d.SlotCount = hull, base.Picture, uint8(len(base.Slots))
	for n, slot := range base.Slots {
		if d.Slots[n], ok = c.bestPart(slotKinds[n]); !ok {
			return d, false
		}
		d.Slots[n].Count = slot.Max
	}
	return d, true
}

// nameLists are the first text and the number of names for sets of ship hulls.
var nameLists = []struct {
	firstHull, lastHull uint16
	first, count        int
}{
	{7, hullDreadnought, 0x3cd, 16}, {hullDestroyer, hullDestroyer, 0x411, 16}, {hullScout, hullFrigate, 0x3c3, 10}, {hullMiniBomber, hullB52, 0x3dd, 12},
	{0, hullSuperFreighter, 0x3f9, 8}, {20, 24, 0x3e9, 8}, {hullPrivateer, hullGalleon, 0x401, 8}, {hullMiniColony, hullColony, 0x3f1, 8},
}

// createDesign builds a design from a hull and a list of slot kinds and puts it in a ship design slot.
func (c *commander) createDesign(slot int, hull uint16, slotKinds []int) bool {
	d, ok := c.draftDesign(hull, slotKinds)
	if !ok {
		return false
	}
	setNumber(&d, slot)
	first, count := 0x409, 8
	for _, list := range nameLists {
		if hull >= list.firstHull && hull <= list.lastHull {
			first, count = list.first, list.count
		}
	}
	c.nameDesign(&d, first, count)
	c.commitDesign(d, slot)
	return true
}

// createFromList is createDesign with list number n of a kind ("kind_0" and so on).
func (c *commander) createFromList(slot int, hull uint16, kind string, n int) bool {
	return c.createDesign(slot, hull, c.Data.AI.DesignLists[kind][n].SlotKinds)
}

// designsLike are the player's designs that are of the same sort as d: ships or starbases.
func (c *commander) designsLike(d *engine.ShipDesign) (all []engine.ShipDesign, starbase bool) {
	if d.Hull >= engine.FirstStarbaseHull {
		return c.StarbaseDesigns[c.me][:], true
	}
	return c.ShipDesigns[c.me][:], false
}

// nameDesign gives a new design one of the four pictures of its hull and a name from a list, both unlike those of
// the other designs. When all pictures are in use any will do. After 20 names that are taken it adds a number.
func (c *commander) nameDesign(d *engine.ShipDesign, first, count int) {
	const pictures, tries, numbers = 4, 20, 100
	others, starbase := c.designsLike(d)
	var used [pictures]bool
	for n := range others {
		if o := &others[n]; !o.IsFree() && o.Hull == d.Hull && o.Picture-d.Picture < pictures {
			used[o.Picture-d.Picture] = true
		}
	}
	picture := 0
	for picture < pictures && used[picture] {
		picture++
	}
	if picture == pictures {
		picture = c.below(pictures)
	}
	d.Picture += uint16(picture)

	isTaken := func() bool { // a starbase may share its name with one of another hull
		for n := range others {
			if o := &others[n]; !o.IsFree() && (!starbase || o.Hull == d.Hull) && o.Name.String() == d.Name.String() {
				return true
			}
		}
		return false
	}
	name := func() string {
		text, _ := c.Data.Text(first + c.below(count))
		return text
	}
	for range tries {
		d.Name.Set(name())
		if !isTaken() {
			return
		}
	}
	number := c.below(numbers)
	d.Name.Set(fmt.Sprintf("%s %d", name(), number))
}

// commitDesign puts a design in a slot (from engine.StarbaseDesignBase on of a starbase), as new this turn and with
// no ships built. A design marked as free empties the slot. A design that is replaced is logged as deleted first.
func (c *commander) commitDesign(d engine.ShipDesign, slot int) {
	setNumber(&d, slot)
	d.TurnDesigned, d.TotalRemaining, d.TotalBuilt = c.Header.Turn, 0, 0
	c.RecomputeDesignStats(&d, c.me)
	count := func(by int) { c.player().DesignCount += uint8(by) }
	var old *engine.ShipDesign
	if slot >= engine.StarbaseDesignBase {
		old = c.starbase(slot - engine.StarbaseDesignBase)
		count = func(by int) { c.player().AddStarbaseDesigns(int16(by)) }
	} else {
		old = c.design(slot)
	}
	change := files.DesignOrder{Player: uint8(c.me), Number: uint8(slot)}
	switch {
	case d.IsFree() && !old.IsFree():
		count(-1)
	case !d.IsFree() && old.IsFree():
		count(1)
	case !old.IsFree():
		change.Delete = true
		c.add(change)
	}
	*old = d
	change.Delete, change.Design = d.IsFree(), d
	c.add(change)
}

// dropDesign gives up a ship design of which no ship is left.
func (c *commander) dropDesign(slot int) {
	d := *c.design(slot)
	d.Flags |= engine.DesignFree
	c.commitDesign(d, slot)
}

const noDesign = -1

// retireDesigns counts the ships of the designs in the slots from first to last, at most 32000, and finds the
// newest design, noDesign when all slots are free. A design older than age turns is deleted when no ship of it is
// left; otherwise it is marked in outdated. QUIRK: a deleted design is as new as this turn, so it can stay the newest.
func (c *commander) retireDesigns(first, last int, age uint16, outdated *[shipDesigns]bool) (ships, newest int) {
	const mostShips = 32000
	total := uint32(0)
	newest = noDesign
	for slot := first; slot <= last; slot++ {
		d := c.design(slot)
		if d.IsFree() {
			continue
		}
		total += d.TotalRemaining
		if newest == noDesign || c.design(newest).TurnDesigned < d.TurnDesigned {
			newest = slot
		}
		switch {
		case c.Header.Turn-d.TurnDesigned <= age:
		case d.TotalRemaining == 0:
			c.dropDesign(slot)
		default:
			outdated[slot] = true
		}
	}
	return int(min(total, mostShips)), newest
}

// wantsColonyShip tells whether to build one more colony ship, and how many fleets have some already; that is 0
// where the original does not count.
func (c *commander) wantsColonyShip() (wanted bool, colonizers int) {
	const earlyTurns, lostShips, fewColonizers = 30, 25, 4
	if c.level() == 0 && c.turn()&1 != 0 {
		return false, 0
	}
	if c.turn() < earlyTurns {
		return true, 0
	}
	var isColony [shipDesigns]bool
	anyDesign, built := false, uint32(0)
	for slot := range isColony {
		if d := c.design(slot); !d.IsFree() && (d.Hull == hullMiniColony || d.Hull == hullColony) {
			isColony[slot], anyDesign = true, true
			built += d.TotalBuilt
		}
	}
	if !anyDesign {
		return false, 0
	}
	for _, f := range c.Fleets {
		if f.Owner == c.me && hasOneOf(f, &isColony) {
			colonizers++
		}
	}
	if int(c.Header.UniverseSize)*20+10 < colonizers {
		return false, colonizers
	}
	taken := colonizers
	for n := range c.Header.PlayerCount {
		if p := &c.Players[n]; p.StatusFlags&engine.PlayerStatusInFile != 0 {
			taken += int(p.PlanetCount)
		}
	}
	if int(c.Header.PlanetCount)*4/5 < taken {
		return false, colonizers
	}
	return built-uint32(taken) <= lostShips || colonizers <= fewColonizers && c.below(2) == 0, colonizers
}

// hasOneOf: the fleet has ships of one of the designs.
func hasOneOf(f *engine.Fleet, designs *[shipDesigns]bool) bool {
	for slot, chosen := range designs {
		if chosen && f.Ships(slot) > 0 {
			return true
		}
	}
	return false
}

// The starbase designs of a computer player: forts in slots 1, 3, 6 and 8, stations in 0, 2, 4, 5, 7 and 9, as two
// families from slot 0 and slot 5, so that a family can be made anew while starbases of the other are in use.
const (
	secondFamily = 5
	fortOfFamily = 1

	baseLow = 1 // how well a starbase is armed
	baseMid = 2
	baseTop = 3

	partsByDefault = -1
	stationParts   = 0
	fortParts      = 12
	fortHull       = 0
	stationHull    = 2
)

func isFort(slot int) bool { return slot == 1 || slot == 3 || slot == 6 || slot == 8 }

func (c *commander) starbaseInUse(slot int) bool {
	return !c.starbase(slot).IsFree() && c.starbase(slot).TotalRemaining != 0
}

// makeStarbase designs a starbase and puts it in a slot from 0 to 9. parts is the offset of the list of slot
// kinds; with partsByDefault the slot decides between a fort and a station. Below the top level the slots with 4 or
// more of a part keep half or a quarter; at the lowest level all players but kind 4 take one part out of the
// smaller ones too, a lone one only of an orbital slot.
func (c *commander) makeStarbase(slot, level, parts, hull int) bool {
	const fullSlot = 4
	if parts == partsByDefault {
		parts, hull = stationParts, stationHull
		if isFort(slot) {
			parts, hull = fortParts, fortHull
			if level == baseMid {
				level = baseTop
			}
		}
	}
	var kinds []int
	for _, list := range c.Data.AI.StarbaseLists {
		if list.Offset == parts && list.Hull == hull {
			kinds = list.SlotKinds
		}
	}
	d, ok := c.draftDesign(uint16(engine.FirstStarbaseHull+hull), kinds)
	if !ok {
		return false
	}
	for n := range d.Slots[:d.SlotCount] {
		switch part := &d.Slots[n]; {
		case level >= baseTop:
		case part.Count >= fullSlot:
			part.Count >>= baseTop - level
		case level <= baseLow && c.kind() != 4 && (part.Category == engine.PartsOrbital || part.Count > 1):
			part.Count--
		}
	}
	const firstName, names = 0x421, 13
	setNumber(&d, engine.StarbaseDesignBase+slot)
	c.nameDesign(&d, firstName, names)
	c.commitDesign(d, engine.StarbaseDesignBase+slot)
	return true
}

// oldNewest is the newest of the forts or of the stations when it is at least 40 turns old.
func (c *commander) oldNewest(forts bool) (newest int, ok bool) {
	const oldTurns = 40
	turn := uint16(0)
	newest = noDesign
	for n := range engine.StarbaseDesignsPerPlayer {
		if d := c.starbase(n); isFort(n) == forts && !d.IsFree() && d.TurnDesigned >= turn {
			newest, turn = n, d.TurnDesigned
		}
	}
	return newest, newest != noDesign && turn+oldTurns <= c.Header.Turn
}

// updateStarbaseDesigns makes the starbase designs that are missing. From turn 50 on, when the newest fort or
// station is old, the family that it does not belong to is made anew unless starbases of that are in use.
func (c *commander) updateStarbaseDesigns() {
	const renewFrom = 50
	if c.starbase(2).IsFree() {
		c.makeStarbase(2, baseMid, partsByDefault, 0)
		c.makeStarbase(4, baseTop, partsByDefault, 0)
	}
	if c.starbase(1).IsFree() {
		c.makeStarbase(1, baseLow, partsByDefault, 0)
	}
	if c.starbase(3).IsFree() {
		c.makeStarbase(3, baseMid, partsByDefault, 0)
	}
	if c.turn() < renewFrom {
		return
	}
	for _, forts := range []bool{false, true} {
		newest, old := c.oldNewest(forts)
		if !old {
			continue
		}
		base, levels := 0, 3
		if newest < secondFamily {
			base = secondFamily
		}
		if forts {
			base, levels = base+fortOfFamily, 2
		}
		inUse := false
		for n := range levels {
			inUse = inUse || c.starbaseInUse(base+2*n)
		}
		for n := 0; n < levels && !inUse; n++ {
			c.makeStarbase(base+2*n, baseLow+n, partsByDefault, 0)
		}
	}
}

func (c *commander) newestOf(first, second int) int {
	if !c.starbase(second).IsFree() && c.starbase(second).TurnDesigned > c.starbase(first).TurnDesigned {
		return second
	}
	return first
}

// newestStation and newestFort are the first slots of the family that was designed last.
func (c *commander) newestStation() int { return c.newestOf(0, secondFamily) }
func (c *commander) newestFort() int    { return c.newestOf(fortOfFamily, secondFamily+fortOfFamily) }

// The state of a starbase design of kind 5.
const (
	designReady = iota
	designMissing
	designOld
	designOutdated
)

// renewSmall is the state of design 1, 2 or 3 of kind 5; a slot without starbases gets a new design.
func (c *commander) renewSmall(n int) uint8 {
	const oldAge, outdatedAge, smallFortTurn, fortSlots = 35, 50, 25, 8
	d := c.starbase(n)
	if !c.starbaseInUse(n) {
		level := baseLow
		if n == 3 {
			level = baseMid
		}
		if c.makeStarbase(n, level, int(c.Data.AI.Kind4SmallStarbaseLists[n]), n) {
			return designReady
		}
		return designMissing
	}
	switch age := int16(c.Header.Turn - d.TurnDesigned); {
	case age >= outdatedAge, age < oldAge && c.turn() > smallFortTurn && n == 1 && d.SlotCount != fortSlots:
		return designOutdated
	case age >= oldAge:
		return designOld
	}
	return designReady
}

// renewGroup makes three designs anew when none of them is in use, each with the biggest hull that works.
func (c *commander) renewGroup(first int) {
	const bigHull, smallHull = 4, 2
	if c.starbaseInUse(first) || c.starbaseInUse(first+1) || c.starbaseInUse(first+2) {
		return
	}
	for k := range 3 {
		for hull := bigHull; hull >= smallHull; hull-- {
			if c.makeStarbase(first+k, k+1, int(c.Data.AI.Kind4LargeStarbaseLists[hull]), hull) {
				break
			}
		}
	}
}

// noteStarbaseStates renews the starbase designs of kind 5 and notes in starbaseStates which are due for
// replacement. Designs 1 to 3 are small; of the old ones only the most urgent keeps its state. Designs 4 to 6 and 7
// to 9 are two groups, of which the older one is old. While the newer one has small hulls, 3 and 2 count as old.
func (c *commander) noteStarbaseStates() {
	const smallLast, groupA, groupB, outdatedAge = 3, 4, 7, 30
	states := &c.starbaseStates
	states[0] = designReady
	for n := 1; n <= smallLast; n++ {
		states[n] = c.renewSmall(n)
	}
	urgent := 0
	for n := 1; n <= smallLast; n++ {
		if states[n] >= designOld && (urgent == 0 || states[urgent] < states[n] ||
			states[urgent] == states[n] && c.starbase(urgent).TurnDesigned > c.starbase(n).TurnDesigned) {
			urgent = n
		}
	}
	for n := 1; n <= smallLast; n++ {
		if states[n] >= designOld && n != urgent {
			states[n] = designReady
		}
	}
	c.renewGroup(groupA)
	c.renewGroup(groupB)
	for n := groupA; n < engine.StarbaseDesignsPerPlayer; n++ {
		states[n] = designReady
		if c.starbase(n).IsFree() {
			states[n] = designMissing
		}
	}
	newer, older := groupA, groupB
	if c.starbase(groupA).TurnDesigned < c.starbase(groupB).TurnDesigned {
		newer, older = groupB, groupA
	}
	state := uint8(designOld)
	if c.Header.Turn-c.starbase(older).TurnDesigned >= outdatedAge {
		state = designOutdated
	}
	states[older], states[older+1], states[older+2] = state, state, state
	hull := int16(c.starbase(newer).Hull - engine.FirstStarbaseHull)
	if hull < 4 {
		states[3] = designOld
	}
	if hull < 3 {
		states[2] = designOld
	}
}
