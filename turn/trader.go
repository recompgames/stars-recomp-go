package turn

import (
	"math/bits"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// What a trader offers is a bit for each special part, and one behind them for ships.
const (
	giftOfShips = 1 << engine.LootShips
	traderPrice = 5000 // kT of minerals
	specialMask = giftOfShips<<1 - 1
)

func (y *year) randomTraderPart() uint16 { return 1 << y.Random.Below(engine.LootShips+1) }

// moveTrader: a trader now and then goes faster, and perhaps to another place. At its target it leaves, which
// the result tells, or it turns back a bit slower.
// QUIRK: when a trader has turned back, those behind it in the table do not move, unless they change course.
func (w *objectMoves) moveTrader(m *engine.MapObject) bool {
	const fastest, slowest, changedCourse, turnsBack = 13, 6, 304, 192
	w.any = true
	message := uint16(changedCourse)
	warp := *m.TraderMotion() & engine.TraderWarpMask
	newTarget, changes := false, warp < fastest && w.Random.Below(25) == 0
	if changes {
		w.turnedBack = false
		newTarget = w.Random.Below(3) == 0
	}
	for {
		if newTarget {
			w.pickTraderTarget(m)
		}
		if changes {
			*m.TraderMotion() = *m.TraderMotion()&^engine.TraderWarpMask | (warp+1)&engine.TraderWarpMask
			for player := range w.Header.PlayerCount {
				w.send(player, message, aboutTheMapObject, m.IDKind, 0)
			}
		}
		if w.turnedBack {
			return false
		}
		warp = *m.TraderMotion() & engine.TraderWarpMask
		target := engine.Point{X: *m.TraderTargetX(), Y: *m.TraderTargetY()}
		if _, arrives := flyTo(m, target, int16(warp*warp)); !arrives {
			return false
		}
		another := func(o *engine.MapObject) bool { return o != m && o.Kind() == engine.KindTrader }
		if slices.ContainsFunc(w.MapObjects, another) || w.Random.Below(2) == 0 {
			return true
		}
		m.X, m.Y = target.X, target.Y
		warp = uint16(max(int16(warp)-2, slowest))
		message, w.turnedBack, newTarget, changes = turnsBack, true, true, true
	}
}

// pickTraderTarget: near the border of the map, at one coordinate, and anywhere along it.
func (y *year) pickTraderTarget(m *engine.MapObject) {
	const margin = 20
	edge := mapStart + y.mapWidth() - margin
	if y.Random.Below(2) != 0 {
		edge = mapStart + margin
	}
	along := y.Random.Below(int16(y.mapWidth()-2*margin+1)) + mapStart + margin
	if y.Random.Below(2) != 0 {
		edge, along = along, edge
	}
	*m.TraderTargetX(), *m.TraderTargetY() = edge, along
}

func sumOfLevels(p *engine.Player) (sum int) {
	for _, level := range p.TechLevels {
		sum += int(level)
	}
	return sum
}

func threeMinerals(cargo []uint32) int32 { return int32(cargo[0] + cargo[1] + cargo[2]) }

// meetMysteryTraders: every trader trades with the fleets at its place and with the computer players nearby
// (step 12, meet_mystery_traders).
func (y *year) meetMysteryTraders() {
	for _, m := range y.MapObjects {
		if m.Kind() == engine.KindTrader {
			y.tradeWithFleets(m)
			y.tradeWithComputerPlayers(m)
		}
	}
}

func (y *year) tradeWithFleets(m *engine.MapObject) {
	const refused = 264
	for n := 0; n < len(y.Fleets); n++ {
		f := y.Fleets[n]
		if f.Flags&engine.FleetEmpty != 0 || f.X != m.X || f.Y != m.Y {
			continue
		}
		if minerals := threeMinerals(f.Cargo[:]); minerals < traderPrice {
			if f.Flags&engine.FleetStayed == 0 { // it came this year
				y.send(f.Owner, refused, f.ID|aboutTheFleet, f.ID)
			}
		} else if given := y.trade(m, f, minerals); given != nil && int16(given.ID) < int16(f.ID) {
			n++ // the new fleet has moved the table
		}
	}
}

// trade: the trader takes a fleet and gives what it offers if the player does not have it, else another part,
// or ships, or technology. given is the fleet with the ships.
func (y *year) trade(m *engine.MapObject, f *engine.Fleet, minerals int32) (given *engine.Fleet) {
	const metBefore, nothingNew, ordersDone = 280, 270, 78
	p, subject, bit := &y.Players[f.Owner], f.ID|aboutTheFleet, uint16(1)<<f.Owner
	if *m.TraderMetMask()&bit != 0 {
		y.send(f.Owner, metBefore, subject, f.ID)
		return nil
	}
	*m.TraderMetMask() |= bit
	y.takeBack(f.Owner, ordersDone, subject)
	f.Flags |= engine.FleetEmpty
	part := *m.TraderOffer()
	if part == 0 || part&p.SpecialParts != 0 {
		if p.TechLevels[lowestField(p)] < engine.TechLevelMax {
			y.teachTechnology(f, minerals)
			return nil
		}
		if y.Random.Below(5) == 0 {
			y.send(f.Owner, nothingNew, aboutNothing, y.FleetNameCode(f))
			return nil
		}
	}
	if part == 0 {
		part = y.randomTraderPart()
	}
	part, found := y.unknownTraderPart(p, part, 25)
	if !found || part == giftOfShips {
		return y.giveShips(f)
	}
	message, name := learnSpecialPart(p, bits.TrailingZeros16(part))
	y.send(f.Owner, message, name, y.FleetNameCode(f))
	return nil
}

// unknownTraderPart draws until the player does not have the part, so many times at most.
// QUIRK: when the last try finds one it does not count.
func (y *year) unknownTraderPart(p *engine.Player, part uint16, tries int) (uint16, bool) {
	for p.SpecialParts&part != 0 && tries > 0 {
		tries--
		part = y.randomTraderPart()
	}
	return part, tries > 0
}

// teachTechnology: the trader pays with six advances and one more for each 1200 kT above the price, but fewer
// for a player who knows much. An advance is what the next level costs, on top of twice what was spent on it.
func (y *year) teachTechnology(f *engine.Fleet, minerals int32) {
	const taught, taughtAndMoreToGet = 266, 265
	p := &y.Players[f.Owner]
	advances := min((minerals-traderPrice)/1200+6, 10)
	switch known := sumOfLevels(p) / engine.TechFields; {
	case known >= 18:
		advances = 1
	case known >= 16:
		advances = 2
	case known >= 10:
		advances -= int32(known-10)/2 + 1
	}
	message := uint16(taughtAndMoreToGet)
	if p.SpecialParts&specialMask == specialMask {
		message = taught
	}
	y.send(f.Owner, message, aboutNothing, y.FleetNameCode(f), uint16(advances))
	for ; advances != 0; advances-- {
		var field uint8
		if y.Random.Below(4) < 3 {
			field = uint8(y.Random.Below(engine.TechFields))
		} else {
			field = lowestField(p)
		}
		if p.TechLevels[field] >= engine.TechLevelMax {
			field = lowestField(p)
		}
		if p.TechLevels[field] >= engine.TechLevelMax {
			return
		}
		spent := p.TechProgress[field]
		if y.slowTech() {
			spent *= 2
		}
		cost := y.ResearchLevelCost(int(field), int(p.TechLevels[field])+1, f.Owner) - spent
		p.TechProgress[field] = p.TechProgress[field]*2 + uint32(max(int32(cost), 0))
		y.doResearch(false)
	}
}

// giftSlot is the slot for the design of a gift: one that has it already, or a free one, or none.
func (y *year) giftSlot(player uint16, gift *engine.ShipDesign) (slot int, ok bool) {
	same := func(d engine.ShipDesign) bool {
		if d.Flags&(engine.DesignFree|oldTechnology) != oldTechnology || d.Hull != gift.Hull || d.SlotCount != gift.SlotCount {
			return false
		}
		return slices.EqualFunc(d.Slots[:d.SlotCount], gift.Slots[:d.SlotCount], func(a, b engine.DesignSlot) bool {
			return a == b || a.Count == 0 && b.Count == 0
		})
	}
	designs := y.ShipDesigns[player][:]
	if slot = slices.IndexFunc(designs, same); slot < 0 {
		slot = slices.IndexFunc(designs, func(d engine.ShipDesign) bool { return d.IsFree() })
	}
	return slot, slot >= 0
}

// sizeOfGift: more ships in later years, and more of the small ones.
func (y *year) sizeOfGift(small, late bool) uint16 {
	ships := uint16(1)
	if y.Random.Below(3) == 0 {
		ships = 2
	}
	if late && y.Header.Options()&engine.GameOnePerson == 0 {
		ships += y.Random.Below(int16(y.Header.Turn/100 + 1))
	}
	ships = min(ships, 5)
	if small {
		ships += y.Random.Below(int16(ships + 1))
	}
	return ships
}

// giveShips: the trader gives some of its own ships for a fleet: lifeboats, scouts or probes.
func (y *year) giveShips(met *engine.Fleet) *engine.Fleet {
	const gotShips, noRoom, firstGift = 335, 336, 19
	player := met.Owner
	p := &y.Players[player]
	if p.IsComputer() {
		return nil
	}
	late, kind := y.Header.Turn > 100, uint16(0)
	if late {
		kind = y.Random.Below(3)
	} else {
		kind = y.Random.Below(4)
	}
	if kind > 0 {
		kind = y.Random.Below(2) + 1
	}
	gift := engine.DesignFromTemplate(&y.Data.Hulls.ShipTemplates[firstGift+kind])
	slot, ok := y.giftSlot(player, &gift)
	if !ok || p.FleetCount() >= engine.MaxFleetsPerPlayer {
		y.send(player, noRoom, aboutNothing, y.FleetNameCode(met))
		return nil
	}
	ships := y.sizeOfGift(kind > 0, late)
	f := y.CreateFleet(player, met.PlanetID)
	y.send(player, gotShips, f.ID|aboutTheFleet, y.FleetNameCode(met), ships)
	f.X, f.Y = met.X, met.Y
	f.Waypoints[0].X, f.Waypoints[0].Y = f.X, f.Y
	f.Flags |= engine.FleetStayed
	if d := &y.ShipDesigns[player][slot]; d.IsFree() {
		*d = gift
		d.Flags = d.Flags&^engine.DesignNumberMask | uint8(slot)<<engine.DesignNumberShift | oldTechnology
		p.DesignCount++
		y.RecomputeDesignStats(d, player)
	}
	y.addNewShips(f, slot, int16(ships))
	f.Fuel = uint32(y.FleetFuelCapacity(f))
	return f
}

// tradeWithComputerPlayers: those of the better levels need no fleet. They trade from a planet with a starbase
// within 100 light years and pay with its minerals: all of them for a part, the price for technology.
// QUIRK: the original asks whether the owner of the last fleet, not this player, plays the shareware version.
func (y *year) tradeWithComputerPlayers(m *engine.MapObject) {
	const reach, tries, levels = 100, 50, 6
	for n := range y.Planets {
		p := &y.Planets[n]
		if p.Owner == engine.None || !p.HasStarbase() {
			continue
		}
		owner, bit := &y.Players[p.Owner], uint16(1)<<p.Owner
		level := owner.StatusFlags & engine.PlayerAILevelMask
		if !owner.IsComputer() || level < 2<<engine.PlayerAILevelShift || *m.TraderMetMask()&bit != 0 {
			continue
		}
		at := y.Positions[p.ID]
		if int16(at.X-m.X) > reach {
			break // the planets are in the order of x
		}
		price := int32(traderPrice)
		if level == 2<<engine.PlayerAILevelShift {
			price = 3500
		}
		minerals := threeMinerals(p.SurfaceCargo[:])
		if engine.DistanceSquared(at.X, at.Y, m.X, m.Y) > reach*reach || minerals < price {
			continue
		}
		part, found := *m.TraderOffer(), false
		if part != 0 {
			part, found = y.unknownTraderPart(owner, part, tries)
		}
		if found {
			owner.SpecialParts |= part
		} else {
			if sumOfLevels(owner) >= (engine.TechLevelMax-1)*engine.TechFields {
				continue
			}
			for range levels {
				owner.TechLevels[lowestField(owner)]++
			}
			minerals = price
		}
		*m.TraderMetMask() |= bit
		for kind := engine.Minerals - 1; kind >= 0; kind-- {
			taken := min(p.SurfaceCargo[kind], uint32(minerals))
			p.SurfaceCargo[kind] -= taken
			minerals -= int32(taken)
		}
	}
}
