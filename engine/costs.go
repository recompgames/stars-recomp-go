package engine

import "github.com/recompgames/stars-recomp-go/gamedata"

// Cost is the three minerals in kT, then resources.
type Cost [Minerals + 1]uint16

// CostResources is the index of the resources in a cost.
const CostResources = Minerals

const (
	lastFixedPlanetary = 13 // these planetary items never get cheaper
	lastStargate       = 6
	planetDefense      = 9
	planetGenesis      = 14
)

// MiniaturizedCost is what a cost becomes for a player who is so many levels above what the part needs.
func MiniaturizedCost(cost uint16, levels int16, bleedingEdge bool) uint16 {
	if levels < 1 || cost == 0 {
		return cost
	}
	levels = min(levels, 19)
	percent := min(levels*4, 75)
	if bleedingEdge {
		percent = min(levels*5, 80)
	}
	return max(cost-uint16(MulDiv(int16(cost), percent, 100)), 1)
}

// levelsAbove is by how many levels a player is above what a part needs, in the field where it is the least.
func levelsAbove(tech *gamedata.TechLevels, p *Player) int16 {
	const most = 100
	least := int16(most)
	for f, needed := range tech {
		if needed > 0 {
			least = min(least, int16(p.TechLevels[f])-int16(needed))
		}
	}
	if least == most {
		for _, level := range p.TechLevels {
			least = min(least, int16(level))
		}
	}
	return least
}

// PartCost is what a part or a hull of the tables costs a player, and whether that is doubled because
// bleeding edge technology is new to the player. None pays the price of the record. With plain set nothing
// is doubled: so lost and scrapped ships are valued.
func (g *Game) PartCost(category uint16, item uint8, player uint16, plain bool) (Cost, bool) {
	record := g.partRecord(category, item)
	if record == nil {
		return Cost{}, false
	}
	return g.recordCost(record, category, item, player, plain)
}

func (g *Game) recordCost(record *gamedata.Common, category uint16, item uint8, player uint16, plain bool) (Cost, bool) {
	cost := Cost{record.Minerals[0], record.Minerals[1], record.Minerals[2], record.Resources}
	if player == None {
		return cost, false
	}
	p := &g.Players[player]
	bleedingEdge := p.HasTrait(LesserBleedingEdge)
	// Whether an item of fixed price is doubled the original reads from a local that it has not set: here never.
	doubled := false
	if category != PartsTerraforming && (category != PartsPlanetary || item > lastFixedPlanetary) {
		levels := levelsAbove(&record.Tech, p)
		for n := range cost {
			cost[n] = MiniaturizedCost(cost[n], levels, bleedingEdge)
		}
		doubled = levels < 1 && bleedingEdge && !plain && record.Tech != gamedata.TechLevels{}
	}
	trait := p.PrimaryTrait()
	switch category {
	case PartsBeams, PartsTorpedoes, PartsBombs:
		for n := range cost {
			switch trait {
			case TraitWarMonger:
				cost[n] -= cost[n] >> 2
			case TraitInnerStrength:
				cost[n] += cost[n] >> 2
			}
		}
	case PartsOrbital:
		if item <= lastStargate && trait == TraitInterstellarTraveler {
			for n := range cost {
				cost[n] -= cost[n] >> 2
			}
		}
	case PartsTerraforming:
		if trait == TraitClaimAdjuster {
			cost[CostResources] >>= 1
		}
	case PartsEngines:
		if p.HasTrait(LesserCheapEngines) {
			for n := range cost {
				cost[n] -= cost[n] >> 1
			}
		}
	}
	if doubled {
		for n := range cost {
			cost[n] <<= 1
		}
	}
	return cost, doubled
}

// Cost is the stored cost of the design, see RecomputeDesignStats.
func (d *ShipDesign) Cost() Cost {
	return Cost{d.Minerals[0], d.Minerals[1], d.Minerals[2], d.Resources}
}

// StarbaseCost is what a starbase costs a player at a planet that has the starbase old, or none (nil).
func (g *Game) StarbaseCost(design, old *ShipDesign, player uint16) Cost {
	cost := design.Cost()
	if old != nil {
		g.takeOffOld(&cost, design, old, player)
	}
	p := &g.Players[player]
	cheaper := p.HasTrait(LesserImprovedStarbases) || p.PrimaryTrait() == TraitAlternateReality
	for n := range cost {
		if cheaper {
			cost[n] -= cost[n] / 5
		}
		cost[n] = (cost[n] + 1) >> 1
	}
	return cost
}

func (g *Game) takeOffOld(cost *Cost, design, old *ShipDesign, player uint16) {
	if design.Hull != old.Hull {
		for n, back := range old.Cost() {
			cost[n] = uint16(max(int16(cost[n]-uint16(int16(back)/2)), int16(cost[n]>>1)))
		}
		return
	}
	hull, _ := g.recordCost(&g.Hull(old.Hull).Common, 0, 0, player, false)
	for n := range cost {
		cost[n] -= hull[n]
	}
	for n := range old.Slots[:old.SlotCount] {
		before, after := old.Slots[n], design.Slots[n]
		if before.Count == 0 || after.Count == 0 {
			continue
		}
		oldPart, _ := g.PartCost(before.Category, before.Item, player, false)
		newPart, _ := g.PartCost(after.Category, after.Item, player, false)
		for k := range cost {
			was, now := uint16(before.Count)*oldPart[k], uint16(after.Count)*newPart[k]
			var pay uint16
			if before.Category == after.Category && before.Item == after.Item {
				pay = uint16(max(int16(now-was), 0))
			} else {
				pay = exchangePrice(was, now, before.Category == after.Category)
			}
			cost[k] -= min(now-pay, cost[k])
		}
	}
}

// exchangePrice is the price of the parts of a slot that replace others.
func exchangePrice(was, now uint16, sameCategory bool) uint16 {
	back := uint16(7) // tenths
	if sameCategory {
		back = 8
	}
	reduced := int16(int32(int16(was*back))/-10 + int32(now))
	return uint16(max(reduced, int16(now*(10-back))/10))
}

// ItemCost is what one unit of an entry of a production queue costs a player; for the whole entry
// multiply by its quantity. A design that is gone costs nothing.
func (g *Game) ItemCost(planet *Planet, entry ProdItem, player uint16) [Minerals + 1]int32 {
	item, p := entry.Item(), &g.Players[player]
	if entry.Class() == ProdClassShip {
		if item < StarbaseDesignBase {
			if d := &g.ShipDesigns[player][item]; !d.IsFree() {
				return d.Cost().wide()
			}
			return [4]int32{}
		}
		d := &g.StarbaseDesigns[player][item-StarbaseDesignBase]
		if d.IsFree() {
			return [4]int32{}
		}
		var old *ShipDesign
		if planet.HasStarbase() {
			old = &g.StarbaseDesigns[player][planet.StarbaseSlot()]
		}
		return g.StarbaseCost(d, old, player).wide()
	}

	owner := g.Players[planet.Owner].PrimaryTrait()
	mixed, single, packet := int32(44), int32(110), int32(10)
	switch owner {
	case TraitPacketPhysics:
		mixed, single, packet = 25, 70, 5
	case TraitInterstellarTraveler:
		mixed, single = 48, 120
	}
	switch item {
	case ProdAutoMines, ProdMine:
		return [4]int32{3: int32(p.Attrs[RaceAttrMineCost])}
	case ProdAutoFactories, ProdFactory:
		var light int32
		if p.HasTrait(LesserLightFactories) {
			light = 1
		}
		resources := int32(p.Attrs[RaceAttrFactoryCost])
		if g.Header.Options()&GameTutorial != 0 {
			return [4]int32{2 - light, 2 - light, 2 - light, resources}
		}
		return [4]int32{2: 4 - light, 3: resources}
	case ProdAutoDefenses, ProdDefense:
		cost, _ := g.PartCost(PartsPlanetary, planetDefense, None, false)
		wide := cost.wide()
		if p.PrimaryTrait() == TraitInnerStrength {
			for n := range wide {
				wide[n] = wide[n] * 3 / 5
			}
		}
		return wide
	case ProdAutoAlchemy, ProdAlchemy:
		if p.HasTrait(LesserMineralAlchemy) {
			return [4]int32{3: 25}
		}
		return [4]int32{3: 100}
	case ProdAutoMinTerraform, ProdAutoMaxTerraform, ProdTerraform:
		cost := [4]int32{3: 100}
		if p.HasTrait(LesserTotalTerraforming) {
			cost[3] = 70
		}
		if owner == TraitClaimAdjuster {
			cost[3] /= 2
		}
		return cost
	case ProdAutoPackets, ProdPacketMixed:
		return [4]int32{mixed, mixed, mixed, packet}
	case ProdPacketIronium, ProdPacketBoranium, ProdPacketGermanium:
		cost := [4]int32{3: packet}
		cost[item-ProdPacketIronium] = single
		return cost
	case ProdGenesisDevice:
		cost, _ := g.PartCost(PartsPlanetary, planetGenesis, player, false)
		return cost.wide()
	}
	if item >= ProdScannerFirst && item <= ProdScannerBest {
		var scanner uint8 // the best scanner has the price of the first
		if item != ProdScannerBest {
			scanner = uint8(item - ProdScannerFirst)
		}
		cost, _ := g.PartCost(PartsPlanetary, scanner, player, false)
		return cost.wide()
	}
	return [4]int32{}
}

func (c Cost) wide() (w [Minerals + 1]int32) {
	for n, x := range c {
		w[n] = int32(x)
	}
	return w
}

// PercentPaid is the percentage of a cost that is paid: the most whose price, rounded down, is still covered.
func PercentPaid(have, cost int32) int32 {
	return max(Idiv32((have+1)*100, cost)-1, Idiv32(have*100, cost))
}

// ResearchLevelCost is what a technology level costs a player.
func (g *Game) ResearchLevelCost(field, level int, player uint16) uint32 {
	p := &g.Players[player]
	var levels int16
	for _, l := range p.TechLevels {
		levels += int16(l)
	}
	cost := g.Data.Rules.ResearchLevelCosts[level] + uint32(int32(levels*10))
	if price := p.Attrs[RaceAttrResearchCosts+field]; price <= 0 {
		cost = cost*2 - uint32(int32(cost)>>2)
	} else if price > 1 {
		cost = uint32(int32(cost) / 2)
	}
	if g.Header.Options()&GameSlowTech != 0 {
		cost *= 2
	}
	return cost
}
