package turn

import (
	"math/bits"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	msgTraderPart          = 267 // the trader gives a part, a hull, or a planetary device
	msgTraderHull          = 268
	msgTraderPlanetaryPart = 271
	msgPartFromWreckage    = 47 // more than those of the trader

	noMessage    = 0xffff
	aboutPart    = 0xc000 // a value that names a part: with the category bit's number and the item
	aboutTheTech = 0xfffe // subject of messages about research
)

// lootTally is what others can learn from ships that are lost.
type lootTally struct {
	tech  [engine.TechFields]int16
	parts [engine.LootShips + 1]uint8 // percent; the original draws also the last, which is no part
}

// addDesign adds a design: the levels that it needs, and its parts that cannot be researched, up to 25 of each.
func (l *lootTally) addDesign(g *engine.Game, d *engine.ShipDesign) {
	addTech := func(needed [engine.TechFields]int8) {
		for field, level := range needed {
			l.tech[field] = max(l.tech[field], int16(level))
		}
	}
	addTech(g.Hull(d.Hull).Tech)
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Count == 0 {
			continue
		}
		if part := g.Part(slot.Category, slot.Item); part != nil {
			addTech(part.Tech)
		}
		for n := range engine.LootShips {
			if loot := engine.LootPart(n); loot.Category == slot.Category && loot.Item == slot.Item {
				l.parts[n] = uint8(min(int(l.parts[n])+int(slot.Count), 25))
			}
		}
	}
}

// learnSpecialPart gives a player the plans of a part that cannot be researched. The results are the message
// of the trader about it and the part as a value for a message.
func learnSpecialPart(p *engine.Player, part int) (message, name uint16) {
	p.SpecialParts |= 1 << part
	message = msgTraderPart
	switch part {
	case engine.LootMiniMorph:
		message = msgTraderHull
	case engine.LootGenesisDevice:
		message = msgTraderPlanetaryPart
	}
	slot := engine.LootPart(part)
	return message, aboutPart | uint16(bits.TrailingZeros16(slot.Category))<<8 | uint16(slot.Item)
}

func (l *lootTally) unknownPart(g *engine.Game, p *engine.Player) int {
	for range l.parts {
		part := int(g.Random.Below(int16(len(l.parts))))
		if chance := l.parts[part]; chance != 0 && p.SpecialParts>>part&1 == 0 && g.Random.Below(100) < uint16(chance) {
			return part
		}
	}
	return -1
}

func (l *lootTally) betterField(g *engine.Game, p *engine.Player) int {
	for range l.tech {
		if field := g.Random.Below(engine.TechFields); int16(p.TechLevels[field]) < l.tech[field] {
			return int(field)
		}
	}
	return -1
}

// learnFromWreckage: with some luck a player learns from destroyed or scrapped ships: a special part, or a part
// of a level in a field in which they are ahead; only once in a turn. message is the one about research, or
// noMessage. The results are 0 for nothing, field + 1, or -1 - part; and the part or aboutTheTech as a value
// for a message.
func (l *lootTally) learnFromWreckage(g *engine.Game, player, x, y, message uint16, send messageSink) (result int, name uint16) {
	p := &g.Players[player]
	if p.TurnFlags&^engine.PlayerTurnKept != 0 || g.Random.Below(100) < 50 {
		return 0, 0
	}
	if part := l.unknownPart(g, p); part >= 0 {
		var trader uint16
		trader, name = learnSpecialPart(p, part)
		if message != noMessage { // QUIRK: a planetary device gets the message about scrapped ships
			send(player, trader+msgPartFromWreckage, name, x, y)
		}
		result = -1 - part
	} else if field := l.betterField(g, p); field >= 0 {
		cost := int32(g.ResearchLevelCost(field, int(p.TechLevels[field])+1, player))
		shown := cost
		if g.Header.Options()&engine.GameSlowTech != 0 {
			cost >>= 1
			shown = cost * 2
		}
		p.TechProgress[field] += uint32(cost)
		if message != noMessage {
			send(player, message, aboutTheTech, x, y, uint16(field), uint16(shown), uint16(uint32(shown)>>16))
		}
		result, name = field+1, aboutTheTech
	} else {
		return 0, 0
	}
	p.TurnFlags = p.TurnFlags&engine.PlayerTurnKept | engine.PlayerTurnLearned
	return result, name
}
