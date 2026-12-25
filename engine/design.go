package engine

import (
	"math/bits"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

// Items whose effect depends on more than their record.
const (
	engineInterspace10 = 7
	engineEnigmaPulsar = 8
	engineTransStar10  = 9
	engineMizerScoop   = 14
	engineGalaxyScoop  = 15

	scannerPickPocket  = 5
	scannerChameleon   = 6
	scannerRobberBaron = 14

	shieldCrobySharmor = 3
	shieldShadow       = 4
	shieldLangston     = 6

	armorKelarium           = 6
	armorDepletedNeutronium = 7
	armorMegaPolyShell      = 9

	beamMunition = 18

	robotAlienMiner = 6
	robotAdjuster   = 7

	electricalPod            = 4 // 0 to 3 are the cloaks
	electricalFirstComputer  = 5
	electricalLastComputer   = 7
	electricalFirstJammer    = 8
	electricalLastJammer     = 11
	electricalFirstCapacitor = 12
	electricalLastCapacitor  = 13
	electricalTachyon        = 15

	mechanicalCargoPod     = 4
	mechanicalJet          = 7
	mechanicalOverthruster = 8

	beamSapper = 1 // of Part.Kind
)

// Hull gives a hull by the number that designs use: the ships, then the starbases.
func (g *Game) Hull(number uint16) *gamedata.Hull {
	if number >= FirstStarbaseHull {
		return &g.Data.Hulls.Starbases[number-FirstStarbaseHull]
	}
	return &g.Data.Hulls.Ships[number]
}

// Part gives a part by the category and item of a design slot; nil when there is none. Hulls are not parts.
func (g *Game) Part(category uint16, item uint8) *gamedata.Part {
	if bits.OnesCount16(category) != 1 {
		return nil
	}
	parts := g.Data.Parts[bits.TrailingZeros16(category)]
	if int(item) >= len(parts) {
		return nil
	}
	return &parts[item]
}

func (g *Game) partRecord(category uint16, item uint8) *gamedata.Common {
	hulls := g.Data.Hulls.Ships
	switch category {
	case PartsStarbaseHulls:
		hulls = g.Data.Hulls.Starbases
	case PartsShipHulls:
	default:
		if part := g.Part(category, item); part != nil {
			return &part.Common
		}
		return nil
	}
	if int(item) >= len(hulls) {
		return nil
	}
	return &hulls[item].Common
}

// Answers of ItemUsable. Other answers above UsableNow: 1 + the levels that are missing in the field that is
// researched now, or UsableFarAway.
const (
	UsableNever   = -1 // not for this race
	UsableNoPart  = 0
	UsableNow     = 1
	UsableFarAway = 99
)

// lootParts are the parts that cannot be researched, by the bits of Player.SpecialParts.
var lootParts = [LootShips]DesignSlot{
	LootMultiCargoPod:          {Category: PartsMechanical, Item: mechanicalCargoPod},
	LootMultiFunctionPod:       {Category: PartsElectrical, Item: electricalPod},
	LootLangstonShell:          {Category: PartsShields, Item: shieldLangston},
	LootMegaPolyShell:          {Category: PartsArmor, Item: armorMegaPolyShell},
	LootAlienMiner:             {Category: PartsRobots, Item: robotAlienMiner},
	LootHushABoom:              {Category: PartsBombs, Item: 8},
	LootAntiMatterTorpedo:      {Category: PartsTorpedoes, Item: 7},
	LootMultiContainedMunition: {Category: PartsBeams, Item: beamMunition},
	LootMiniMorph:              {Category: PartsShipHulls, Item: 30},
	LootEnigmaPulsar:           {Category: PartsEngines, Item: engineEnigmaPulsar},
	LootGenesisDevice:          {Category: PartsPlanetary, Item: planetGenesis},
	LootJumpGate:               {Category: PartsMechanical, Item: 9},
}

// ItemUsable tells whether a player can build a part or hull.
func (g *Game) ItemUsable(category uint16, item uint8, player uint16) int {
	record := g.partRecord(category, item)
	if record == nil {
		return UsableNoPart
	}
	p := &g.Players[player]
	if !g.fitsRace(category, item, p) {
		return UsableNever
	}
	for n, loot := range lootParts {
		if loot.Category == category && loot.Item == item && p.SpecialParts>>n&1 == 0 {
			return UsableNever
		}
	}
	short, answer := 0, UsableFarAway
	for f, needed := range record.Tech {
		if missing := int(needed) - int(p.TechLevels[f]); missing > 0 {
			short++
			if int(p.ResearchNow()) == f {
				answer = missing + 1
			}
		}
	}
	switch short {
	case 0:
		return UsableNow
	case 1:
		return answer
	}
	return UsableFarAway
}

// fitsRace tells whether the traits of a race let it use a part.
func (g *Game) fitsRace(category uint16, item uint8, p *Player) bool {
	race, has := p.PrimaryTrait(), p.HasTrait
	switch category {
	case PartsEngines:
		switch {
		case item == 0:
			return race == TraitHyperExpansion
		case item == engineInterspace10:
			return has(LesserNoRamScoops)
		case item >= 10 && has(LesserNoRamScoops):
			return false
		case item == 2 || item == engineGalaxyScoop:
			return has(LesserFuelEfficiency)
		}
	case PartsScanners:
		switch item {
		case 7, 8, 12:
			return !has(LesserNoAdvancedScanners)
		case scannerPickPocket, scannerChameleon, scannerRobberBaron:
			return race == TraitSuperStealth
		}
	case PartsShields:
		switch item {
		case shieldShadow:
			return race == TraitSuperStealth
		case shieldCrobySharmor:
			return race == TraitInnerStrength
		}
	case PartsArmor:
		switch item {
		case armorDepletedNeutronium:
			return race == TraitSuperStealth
		case armorKelarium:
			return race == TraitInnerStrength
		}
	case PartsBeams:
		switch item {
		case 2:
			return race == TraitInnerStrength
		case 14, 16:
			return race == TraitWarMonger
		}
	case PartsBombs:
		if item == 9 {
			return race == TraitClaimAdjuster
		}
		return item < 10 || race != TraitInnerStrength
	case PartsRobots:
		switch item {
		case robotAdjuster:
			return race == TraitClaimAdjuster
		case 1, robotAlienMiner:
			return true
		case 0, 5:
			return !has(LesserOnlyBasicRemoteMining) && has(LesserAdvancedRemoteMining)
		}
		return !has(LesserOnlyBasicRemoteMining)
	case PartsMineLayers:
		if item == 1 {
			return race != TraitWarMonger
		}
		return race == TraitSpaceDemolition || item == 7 && race == TraitInnerStrength
	case PartsOrbital:
		switch {
		case item > lastStargate:
			return item == 9 || item == 12 || race == TraitPacketPhysics
		case item == 1 || item >= 4:
			return race == TraitInterstellarTraveler
		}
		return race != TraitHyperExpansion
	case PartsStarbaseHulls:
		switch item {
		case 1, 3:
			return has(LesserImprovedStarbases)
		case 4:
			return race == TraitAlternateReality
		}
	case PartsElectrical:
		switch item {
		case 0, 3:
			return race == TraitSuperStealth
		case 8, 11, electricalTachyon:
			return race == TraitInnerStrength
		case 13:
			return race == TraitHyperExpansion
		case 14:
			return race == TraitSpaceDemolition
		case 16:
			return race == TraitInterstellarTraveler
		}
	case PartsMechanical:
		switch item {
		case 0:
			return race != TraitAlternateReality
		case 1:
			return race == TraitAlternateReality
		}
	case PartsTerraforming:
		return item > 7 || has(LesserTotalTerraforming)
	case PartsShipHulls:
		switch item {
		case 14, 31:
			return race == TraitHyperExpansion
		case 3, 25:
			return race == TraitInnerStrength
		case 23:
			return !has(LesserOnlyBasicRemoteMining)
		case 20, 22, 24:
			return !has(LesserOnlyBasicRemoteMining) && has(LesserAdvancedRemoteMining)
		case 8, 10:
			return race == TraitWarMonger
		case 12, 18:
			return race == TraitSuperStealth
		case 27, 28:
			return race == TraitSpaceDemolition
		}
	case PartsPlanetary:
		if item <= 8 && g.Part(category, item).Value < 0 && has(LesserNoAdvancedScanners) {
			return false
		}
		if item <= 13 && race == TraitAlternateReality {
			return false
		}
		return item < 11 || item > 13 || race != TraitWarMonger
	}
	return true
}

// RecomputeDesignStats works out mass, cost and armor of a design from its hull and parts, for the technology
// that its owner has now. The original does it when a file is read and when a design is made or received, not
// when a level is gained. For None the parts have the prices of the tables.
func (g *Game) RecomputeDesignStats(d *ShipDesign, player uint16) { g.designStats(d, player, false) }

// PlainDesignStats is RecomputeDesignStats without the double prices of bleeding edge technology; the
// original values scrapped and lost ships of such a race with it, in a copy of the design.
func (g *Game) PlainDesignStats(d *ShipDesign, player uint16) { g.designStats(d, player, true) }

func (g *Game) designStats(d *ShipDesign, player uint16, plain bool) {
	halfArmor := d.Version == InfoLevelEverything && player != None && g.Players[player].HasTrait(LesserRegeneratingShields)
	d.Mass, d.Resources, d.Minerals = 0, 0, [Minerals]uint16{}
	add := func(record *gamedata.Common, slot DesignSlot) {
		cost, _ := g.recordCost(record, slot.Category, slot.Item, player, plain)
		count := uint16(slot.Count)
		for n := range d.Minerals {
			d.Minerals[n] += count * cost[n]
		}
		d.Resources += count * cost[CostResources]
		d.Mass += count * record.Mass
	}
	hull := g.Hull(d.Hull)
	add(&hull.Common, DesignSlot{Count: 1})
	d.Strength = hull.Armor
	for _, slot := range d.Slots[:d.SlotCount] {
		record := g.partRecord(slot.Category, slot.Item)
		if slot.Count == 0 || record == nil {
			continue
		}
		add(record, slot)
		var each uint16
		switch {
		case slot.Category == PartsArmor:
			each = uint16(g.Part(slot.Category, slot.Item).Value)
		case slot.Category == PartsShields && (slot.Item == shieldCrobySharmor || slot.Item == shieldLangston):
			each = 65
		case slot.Category == PartsMechanical && slot.Item == mechanicalCargoPod:
			each = 50
		}
		armor := int16(uint16(slot.Count) * each)
		if halfArmor && slot.Category == PartsArmor {
			armor >>= 1
		}
		d.Strength += uint16(armor)
	}
	d.Rating = 0xffffffff // unknown
}

// DesignShieldStrength is the shields of a design for a player.
func (g *Game) DesignShieldStrength(d *ShipDesign, player uint16) uint32 {
	var shields uint32
	for _, slot := range d.Slots[:d.SlotCount] {
		count := uint32(slot.Count)
		switch {
		case slot.Category == PartsShields && count != 0:
			if part := g.Part(slot.Category, slot.Item); part != nil {
				shields += uint32(uint16(int32(count) * int32(part.Value)))
			}
		case slot.Category == PartsArmor && slot.Item == armorKelarium:
			shields += count * 50
		case slot.Category == PartsArmor && slot.Item == armorMegaPolyShell:
			shields += count * 100
		}
	}
	if g.Players[player].HasTrait(LesserRegeneratingShields) {
		shields += shields * 2 / 5
	}
	return min(shields, 65535)
}

// BetterAccuracy adds battle computers to an accuracy in percent: each takes away a part of what is missing.
func BetterAccuracy(accuracy, percent int16, count uint8) int16 {
	for ; count > 0; count-- {
		accuracy += int16((100 - accuracy) * percent / 100)
	}
	return accuracy
}

// DesignInitiative is the initiative of a design, from its hull and its battle computers, and the percentage
// by which the computers better the aim of its torpedoes.
func (g *Game) DesignInitiative(d *ShipDesign) (initiative, accuracy int16) {
	initiative = int16(g.Hull(d.Hull).Traits & 63)
	for _, slot := range d.Slots[:d.SlotCount] {
		switch {
		case slot.Category == PartsElectrical && slot.Item >= electricalFirstComputer && slot.Item <= electricalLastComputer:
			initiative += int16(slot.Item-electricalFirstComputer+1) * int16(slot.Count)
			accuracy = BetterAccuracy(accuracy, g.Part(slot.Category, slot.Item).Value, slot.Count)
		case slot.Category == PartsBeams && slot.Item == beamMunition:
			accuracy = BetterAccuracy(accuracy, 10, slot.Count)
		}
	}
	return min(initiative, 63), accuracy
}

// torpedoesPassed is how many of 10000 torpedoes get past the jammers of a design.
func (g *Game) torpedoesPassed(d *ShipDesign) int32 {
	left := int32(10000)
	for _, slot := range d.Slots[:d.SlotCount] {
		passed := int32(100)
		switch {
		case slot.Category == PartsElectrical && slot.Item >= electricalFirstJammer && slot.Item <= electricalLastJammer:
			passed -= int32(g.Part(slot.Category, slot.Item).Value)
		case slot.Category == PartsElectrical && slot.Item == electricalPod:
			passed = 90
		case slot.Category == PartsArmor && slot.Item == armorMegaPolyShell:
			passed = 80
		case slot.Category == PartsRobots && slot.Item == robotAlienMiner:
			passed = 70
		case slot.Category == PartsShields && slot.Item == shieldLangston:
			passed = 95
		}
		for n := slot.Count; n > 0 && passed < 100; n-- {
			left = left * passed / 100
		}
	}
	return left
}

// BattleJamming is the percentage of the torpedoes that a design makes miss in a battle. It is not quite
// what the designer shows, DesignJamPercent.
func (g *Game) BattleJamming(d *ShipDesign) uint8 {
	jamming := min(uint8(100+(-50-g.torpedoesPassed(d))/100), 95)
	if d.Hull >= FirstStarbaseHull {
		jamming -= jamming >> 2
	}
	return jamming
}

// DesignJamPercent is the jamming that the ship designer shows.
func (g *Game) DesignJamPercent(d *ShipDesign) int16 {
	percent := int16(100 - (max(g.torpedoesPassed(d), 100)+50)/100)
	if d.Hull > FirstStarbaseHull { // QUIRK: an orbital fort loses nothing here
		percent -= percent / 4
	}
	return min(percent, 95)
}

// Scanners is what the scanners of a design can do.
type Scanners struct {
	Normal            int16 // -1: no scanner
	Penetrating       int16
	CloakLeft         int16 // percentage of a cloak that still works against them
	StealsFromFleets  bool
	StealsFromPlanets bool
}

// DesignScannerRanges gives the scanners of a design for its owner, or for None without the effects of a race.
func (g *Game) DesignScannerRanges(d *ShipDesign, owner uint16) Scanners {
	var normal, penetrating float64
	fourth := func(r int16) float64 {
		square := float64(float64(r) * float64(r))
		return float64(square * square)
	}
	add := func(count uint8, n, p int16) {
		normal += float64(float64(count) * fourth(n))
		penetrating += float64(float64(count) * fourth(p))
	}
	root := func(sum float64) int16 { return int16(F80FromFloat64(sum).Sqrt().Sqrt().Ftol()) }

	var s Scanners
	any, tachyons := false, 0
	if owner != None && g.Players[owner].PrimaryTrait() == TraitJackOfAllTrades && d.Hull >= 4 && d.Hull <= 6 {
		level := int16(g.Players[owner].TechLevels[4]) // electronics
		if g.Header.Options()&GameTutorial != 0 {
			level = 2
		}
		add(1, 20*level, 10*level)
	}
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Count == 0 {
			continue
		}
		switch {
		case slot.Category == PartsScanners:
			part := g.Part(slot.Category, slot.Item)
			if part == nil {
				continue
			}
			any = true
			var inner int16
			if part.Power > 0 {
				inner = [...]int16{50, 100, 200}[min(part.Power, 3)-1]
			}
			switch slot.Item {
			case scannerChameleon:
				inner = 45
			case scannerPickPocket:
				inner = 0
				s.StealsFromFleets = true
			case scannerRobberBaron:
				inner = 120
				s.StealsFromFleets, s.StealsFromPlanets = true, true
			}
			add(slot.Count, part.Value, inner)
		case slot.Category == PartsArmor && slot.Item == armorMegaPolyShell:
			add(slot.Count, 80, 40)
		case slot.Category == PartsBeams && slot.Item == beamMunition:
			add(slot.Count, 150, 75)
		case slot.Category == PartsShields && slot.Item == shieldLangston:
			add(slot.Count, 50, 25)
		case slot.Category == PartsElectrical && slot.Item == electricalTachyon:
			tachyons += int(slot.Count)
		}
	}
	s.Normal = -1
	if normal > 0 || any {
		s.Normal = root(normal)
		if owner != None && g.Players[owner].HasTrait(LesserNoAdvancedScanners) {
			s.Normal *= 2
		}
	}
	s.Penetrating = root(penetrating)
	left := [...]int16{100, 95, 93, 91, 90, 89, 88, 87, 86, 86, 85, 84, 84, 83, 83, 82, 82, 81}
	s.CloakLeft = left[min(tachyons, len(left)-1)]
	return s
}

// CloakPercent is how well something hides that has so many units of cloaking for each kT.
func CloakPercent(units int16) uint16 {
	if units <= 100 {
		return uint16(units / 2)
	}
	if units -= 100; units <= 200 {
		return uint16(units/8 + 50)
	}
	if units -= 200; units <= 312 {
		return uint16(units/24 + 75)
	}
	if units -= 312; units <= 512 {
		return uint16(units/64 + 88)
	}
	switch {
	case units >= 1000:
		return 98
	case units >= 768:
		return 97
	}
	return 96
}

// CloakedRange is the squared range at which a scanner with a squared range still sees something that hides
// by a percentage.
func CloakedRange(squared int32, cloak uint16) int32 {
	left := int32(100 - cloak)
	return left * squared / 100 * left / 100
}

// SlotCloakUnits is the units of cloaking that the parts in a slot give for each kT of the ship.
func (g *Game) SlotCloakUnits(slot DesignSlot) uint16 {
	var units uint16
	switch slot.Category {
	case PartsEngines:
		if slot.Item == engineEnigmaPulsar {
			units = 20
		}
	case PartsScanners:
		if slot.Item == scannerChameleon {
			units = 40
		}
	case PartsShields:
		switch slot.Item {
		case shieldShadow:
			units = 70
		case shieldLangston:
			units = 20
		}
	case PartsArmor:
		switch slot.Item {
		case armorDepletedNeutronium:
			units = 50
		case armorMegaPolyShell:
			units = 40
		}
	case PartsBeams:
		if slot.Item == beamMunition {
			units = 20
		}
	case PartsRobots:
		switch slot.Item {
		case robotAlienMiner:
			units = 60
		case robotAdjuster:
			units = 50
		}
	case PartsMechanical:
		if slot.Item == mechanicalCargoPod {
			units = 20
		}
	case PartsElectrical:
		if slot.Item <= electricalPod {
			units = uint16(g.Part(slot.Category, slot.Item).Value)
		}
	}
	return uint16(slot.Count) * units
}

// DesignCloakPercent is how well a design hides, for its owner or for None without the effects of a race.
// steals is 80 with a Robber Baron scanner, 70 with a Pick Pocket scanner, else 0.
func (g *Game) DesignCloakPercent(d *ShipDesign, player uint16) (percent, steals uint16) {
	var units int32
	if player != None {
		p := &g.Players[player]
		if d.Hull >= FirstStarbaseHull && p.HasTrait(LesserImprovedStarbases) {
			units = 40
		}
		if p.PrimaryTrait() == TraitSuperStealth {
			units += 300
		}
	}
	for _, slot := range d.Slots[:d.SlotCount] {
		units += int32(g.SlotCloakUnits(slot))
		if slot.Category != PartsScanners { // an empty slot counts here too, but its category is 0
			continue
		}
		switch slot.Item {
		case scannerPickPocket:
			steals = max(steals, 70)
		case scannerRobberBaron:
			steals = 80
		}
	}
	if units > 0 && units <= 25000 {
		percent = CloakPercent(int16(units))
	}
	return percent, steals
}

// BattleSpeed is the speed of a design in a battle, 0 to 8, in quarters of a square above a half. mass is that
// of a ship with its cargo; bonus is 2 for a ship of a war monger, and one less for a ship with a hold in a
// fleet that has thrown its cargo away.
func (g *Game) BattleSpeed(d *ShipDesign, mass uint16, bonus int16) int16 {
	engine, engines := uint8(0), uint8(0)
	halves := int16(0)
	for _, slot := range d.Slots[:d.SlotCount] {
		count := int16(slot.Count)
		if count == 0 {
			continue
		}
		switch slot.Category {
		case PartsEngines:
			engine, engines = slot.Item, slot.Count
			if engine == engineEnigmaPulsar {
				halves += count
			}
		case PartsRobots:
			if slot.Item == robotAlienMiner {
				halves += count
			}
		case PartsElectrical:
			if slot.Item == electricalPod {
				bonus += count
			}
		case PartsMechanical:
			switch slot.Item {
			case mechanicalJet:
				bonus += count
			case mechanicalOverthruster:
				bonus += 2 * count
			}
		}
	}
	if engines == 0 {
		return 0
	}
	speed := g.battleWarp(engine) + bonus + (halves+1)/2 - 4
	speed -= Idiv16(int32(mass/70), int16(d.Slots[0].Count))
	return max(min(speed, 8), 0)
}

// battleWarp is the fastest warp at which an engine needs at most 120 percent of the fuel; some are made for warp 10.
func (g *Game) battleWarp(engine uint8) int16 {
	switch engine {
	case engineInterspace10, engineEnigmaPulsar, engineTransStar10, engineMizerScoop, engineGalaxyScoop:
		return 10
	}
	warp := 9
	for part := g.Part(PartsEngines, engine); warp > 0 && part.FuelUse[warp] > 120; {
		warp--
	}
	return int16(warp)
}

// BattleRating is how strong a design is in a battle, for the computer players and the score.
func (g *Game) BattleRating(d *ShipDesign) uint32 {
	var beams, torpedoes, bombs uint32
	capacitors := int32(1000)
	for _, slot := range d.Slots[:d.SlotCount] {
		part, count := g.Part(slot.Category, slot.Item), int32(slot.Count)
		if count == 0 || part == nil {
			continue
		}
		switch slot.Category {
		case PartsBeams:
			strength := int32(part.Value+3) * int32(part.Power) * count / 4
			if part.Kind&beamSapper != 0 {
				strength /= 3
			}
			beams += uint32(strength)
		case PartsTorpedoes:
			torpedoes += uint32(int32(part.Value-2) * int32(part.Power) * count / 2)
		case PartsBombs:
			bombs += uint32(uint16(part.Power+part.Initiative) * uint16(count) * 2)
		case PartsElectrical:
			if slot.Item == electricalFirstCapacitor || slot.Item == electricalLastCapacitor {
				for ; count > 0; count-- {
					capacitors = (int32(part.Value) + 100) * capacitors / 100
				}
			}
		}
	}
	if capacitors != 1000 {
		beams = uint32(min(capacitors/10, 255) * int32(beams) / 100)
	}
	faster := int32(g.BattleSpeed(d, d.Mass, 0)) - 4
	beams += uint32(faster * int32(beams) / 10)
	return beams + torpedoes + bombs
}

// DesignFromTemplate is a ready-made ship design of the game as a record.
func DesignFromTemplate(t *gamedata.Design) ShipDesign {
	d := ShipDesign{
		Hull: t.Hull, Mass: t.Mass, Resources: t.Resources, Minerals: t.Minerals, Picture: t.Picture, DockCapacity: t.DockCapacity,
		Unknown36: t.Unknown36, Strength: t.Strength, SlotCount: uint8(len(t.Slots)), Version: CurrentRecordVersion, Flags: t.Flags, TurnDesigned: 1,
	}
	d.Name.Set(t.Name)
	for n, s := range t.Slots {
		d.Slots[n] = DesignSlot(s)
	}
	return d
}
