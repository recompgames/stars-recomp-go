package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// BattleToken.Kind, .Flags and the high nibble of .TacticAndRole.
const (
	tokenStarbase = 1
	tokenShips    = 2

	tokenAlive        = 1
	tokenHasTachyon   = 2
	tokenHasTorpedoes = 4
	tokenRegenerates  = 8
	tokenRoundBit     = 16
	tokenMovesMask    = 0x3e0 // moves left until it has disengaged
	tokenMovesShift   = 5
	tokenEscapeIn7    = 7 << tokenMovesShift
	tokenLuckMask     = 0x3c00
	tokenLuckShift    = 10
	tokenStepsShift   = 14 // steps left in this round
	tokenLuck         = 15 // the luck is below this

	roleArmed         = 3
	roleBomber        = 4
	roleUnarmed       = 5
	roleFuelTransport = 6
	roleFreighter     = 7

	tacticDisengage             = 0
	tacticDisengageIfChallenged = 1
	tacticLeastDamageToSelf     = 2
	tacticNetDamage             = 3
	tacticDamageRatio           = 4
	tacticMostDamage            = 5

	noWeapon       = 0xff // BattleToken.FirstInitiative
	mostInitiative = 63
)

// Items that matter in a battle or to bombs.
const (
	itemEnigmaPulsar      = 8 // engine
	itemLangstonShell     = 6 // shield
	itemMegaPolyShell     = 9 // armor
	itemMunition          = 18 // beam
	itemAntiMatterTorpedo = 7
	itemHushABoom         = 8 // bomb
	itemAlienMiner        = 6 // robot
	itemOrbitalModule     = 1 // mechanical, and the following
	itemMultiCargoPod     = 4
	itemManeuveringJet    = 7
	itemOverthruster      = 8
	itemJumpGate          = 9
	itemBeamDeflector     = 10
	itemMultiFunctionPod  = 4 // electrical, and the following
	itemFirstComputer     = 5
	itemLastComputer      = 7
	itemFirstJammer       = 8
	itemLastJammer        = 11
	itemFirstCapacitor    = 12
	itemLastCapacitor     = 13
	itemEnergyDampener    = 14
	itemTachyonDetector   = 15
	itemMiniMorph         = 30 // ship hull
	itemGenesisDevice     = 14 // planetary
)

func isAlive(t *engine.BattleToken) bool     { return t.Flags&tokenAlive != 0 }
func tacticOf(t *engine.BattleToken) uint8   { return t.TacticAndRole & 15 }
func stepsLeft(t *engine.BattleToken) uint16 { return t.Flags >> tokenStepsShift }

// percentOf is a part of an amount in percent.
func percentOf(amount, percent int32) int32 { return amount * percent / 100 }

func (f *fight) design(t *engine.BattleToken) *engine.ShipDesign {
	if t.DesignSlot < engine.StarbaseDesignBase {
		return &f.g.ShipDesigns[t.Owner][t.DesignSlot]
	}
	return &f.g.StarbaseDesigns[t.Owner][t.DesignSlot-engine.StarbaseDesignBase]
}

func designHasBombs(d *engine.ShipDesign) bool {
	return slices.ContainsFunc(d.Slots[:d.SlotCount], func(s engine.DesignSlot) bool {
		return s.Count != 0 && (s.Category == engine.PartsBombs || s.Category == engine.PartsBeams && s.Item == itemMunition ||
			s.Category == engine.PartsMechanical && s.Item == itemOrbitalModule)
	})
}

// setBehavior: what the ships are to their enemies, and what the battle plan tells them to do. Ships without
// weapons always disengage.
func (f *fight) setBehavior(t *engine.BattleToken, fleet *engine.Fleet) {
	const fuelTransport, superFuelTransport = 25, 26
	d := f.design(t)
	role := uint8(roleUnarmed)
	switch {
	case designHasWeapons(d):
		role = roleArmed
	case designHasBombs(d):
		role = roleBomber
	case d.Hull == fuelTransport || d.Hull == superFuelTransport:
		role = roleFuelTransport
	case engine.DesignCargo(d, f.data) != 0:
		role = roleFreighter
	}
	plan, tactic := f.plan(fleet), uint8(0)
	if role == roleArmed {
		tactic = plan.Tactic()
	}
	t.Targets = plan.Targets
	t.TacticAndRole = role<<4 | tactic
	if tactic == tacticDisengage {
		t.Flags = t.Flags&^tokenMovesMask | tokenEscapeIn7
	}
}

// battleWarp is the fastest warp at which an engine needs at most 120 percent of the fuel; some are made for warp 10.
func battleWarp(item uint8, data *gamedata.Data) int16 {
	switch item {
	case 7, 8, 9, 14, 15:
		return 10
	}
	warp := int16(9)
	for warp > 0 && data.Parts[gamedata.PartEngines][item].FuelUse[warp] > 120 {
		warp--
	}
	return warp
}

// battleSpeed is the speed of the ships from 0 to 8, in quarters of a square above a half. The token gets the
// mass of a ship and its luck; without an engine neither.
func (f *fight) battleSpeed(t *engine.BattleToken, fleet *engine.Fleet, dumped bool) uint8 {
	d := f.design(t)
	bonus, halves := int16(0), int16(0)
	engineItem, engines := uint8(0), false
	for _, slot := range d.Slots[:d.SlotCount] {
		count := int16(slot.Count)
		if count == 0 {
			continue
		}
		switch slot.Category {
		case engine.PartsEngines:
			engineItem, engines = slot.Item, true
			if slot.Item == itemEnigmaPulsar {
				halves += count
			}
		case engine.PartsRobots:
			if slot.Item == itemAlienMiner {
				halves += count
			}
		case engine.PartsElectrical:
			if slot.Item == itemMultiFunctionPod {
				bonus += count
			}
		case engine.PartsMechanical:
			if slot.Item == itemManeuveringJet {
				bonus += count
			} else if slot.Item == itemOverthruster {
				bonus += 2 * count
			}
		}
	}
	if !engines {
		return 0
	}
	speed := battleWarp(engineItem, f.data) + bonus + (halves+1)/2 - 4
	if f.g.Players[fleet.Owner].PrimaryTrait() == engine.TraitWarMonger {
		speed += 2
	}
	mass := d.Mass
	if capacity := engine.DesignCargo(d, f.data); capacity != 0 {
		cargo := uint32(0)
		for _, amount := range fleet.Cargo {
			cargo += amount
		}
		mass += uint16(engine.Idiv32(int32(cargo)*int32(capacity), f.g.FleetCargoCapacity(fleet, f.data)))
		if dumped {
			speed--
		}
	}
	t.Flags = t.Flags&^tokenLuckMask | f.g.Random.Below(tokenLuck)<<tokenLuckShift
	t.Mass = mass
	speed -= engine.Idiv16(int32(mass/70), int16(d.Slots[0].Count))
	return uint8(max(0, min(speed, 8)))
}

func betterAccuracy(accuracy, percent int16, count uint8) int16 {
	for ; count > 0; count-- {
		accuracy += (100 - accuracy) * percent / 100
	}
	return accuracy
}

// designInitiative is the initiative of the hull and the battle computers, and by how much percent the
// computers better the aim of torpedoes.
func designInitiative(d *engine.ShipDesign, data *gamedata.Data) (initiative uint8, accuracy int16) {
	sum := int16(engine.HullRecord(data, d.Hull).Traits & 63)
	for _, slot := range d.Slots[:d.SlotCount] {
		switch {
		case slot.Count == 0:
		case slot.Category == engine.PartsElectrical && slot.Item >= itemFirstComputer && slot.Item <= itemLastComputer:
			sum += int16(slot.Item-itemFirstComputer+1) * int16(slot.Count)
			accuracy = betterAccuracy(accuracy, engine.PartRecord(data, slot.Category, slot.Item).Value, slot.Count)
		case slot.Category == engine.PartsBeams && slot.Item == itemMunition:
			accuracy = betterAccuracy(accuracy, 10, slot.Count)
		}
	}
	return uint8(min(sum, mostInitiative)), accuracy
}

func repeatedPercent(amount, percent int32, count uint8) int32 {
	for ; count > 0; count-- {
		amount = amount * percent / 100
	}
	return amount
}

// torpedoesPast is the percent of the torpedoes that get past one part.
func torpedoesPast(slot engine.DesignSlot, data *gamedata.Data) int32 {
	switch {
	case slot.Category == engine.PartsShields && slot.Item == itemLangstonShell:
		return 95
	case slot.Category == engine.PartsArmor && slot.Item == itemMegaPolyShell:
		return 80
	case slot.Category == engine.PartsRobots && slot.Item == itemAlienMiner:
		return 70
	case slot.Category == engine.PartsElectrical && slot.Item == itemMultiFunctionPod:
		return 90
	case slot.Category == engine.PartsElectrical && slot.Item >= itemFirstJammer && slot.Item <= itemLastJammer:
		return 100 - int32(engine.PartRecord(data, slot.Category, slot.Item).Value)
	}
	return 100
}

func isWeapon(slot engine.DesignSlot) bool {
	return slot.Count != 0 && slot.Category&(engine.PartsBeams|engine.PartsTorpedoes) != 0
}

func weaponInitiative(t *engine.BattleToken, weapon *gamedata.Part) int16 {
	return min(weapon.Initiative+int16(t.Initiative), mostInitiative)
}

// weaponRange: a starbase shoots one square farther.
func weaponRange(t *engine.BattleToken, weapon *gamedata.Part) int16 {
	if t.Kind == tokenStarbase {
		return weapon.Value + 1
	}
	return weapon.Value
}

// setWeapons puts the weapons, jammers, capacitors, deflectors and shields into a token whose initiative is
// known. The result is whether it has an energy dampener.
func (f *fight) setWeapons(t *engine.BattleToken) (dampener bool) {
	d := f.design(t)
	past, power, taken := int32(10000), int32(1000), int32(1000)
	shortest, longest, first, last := int16(-1), int16(-1), int16(-1), int16(-1)
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Count == 0 {
			continue
		}
		if isWeapon(slot) {
			weapon := engine.PartRecord(f.data, slot.Category, slot.Item)
			initiative, reach := weaponInitiative(t, weapon), weaponRange(t, weapon)
			if slot.Category == engine.PartsTorpedoes {
				t.Flags |= tokenHasTorpedoes
			}
			if shortest < 0 || shortest > reach {
				shortest = reach
			}
			longest = max(longest, reach)
			f.initiatives[initiative] = true
			if first < 0 || first > initiative {
				first = initiative
			}
			last = max(last, initiative)
		}
		switch slot.Category {
		case engine.PartsMechanical:
			if slot.Item == itemBeamDeflector {
				taken = repeatedPercent(taken, 100-int32(engine.PartRecord(f.data, slot.Category, slot.Item).Value), slot.Count)
			}
		case engine.PartsElectrical:
			switch slot.Item {
			case itemFirstCapacitor, itemLastCapacitor:
				power = repeatedPercent(power, 100+int32(engine.PartRecord(f.data, slot.Category, slot.Item).Value), slot.Count)
			case itemEnergyDampener:
				dampener = true
			case itemTachyonDetector:
				t.Flags |= tokenHasTachyon
			}
		}
		past = repeatedPercent(past, torpedoesPast(slot, f.data), slot.Count)
	}
	t.Jamming = 0
	if past != 10000 {
		t.Jamming = min(uint8(100+(-50-past)/100), 95)
	}
	if t.Kind == tokenStarbase {
		t.Jamming -= t.Jamming >> 2
	}
	if power != 1000 {
		t.BeamPower = uint8(min(power, 2550) / 10)
	}
	t.BeamDamageTaken = uint8(taken / 10)
	t.WeaponRanges = uint8(shortest<<4 | longest&15)
	t.FirstInitiative, t.LastInitiative = uint8(first), uint8(last)
	t.Shields = uint16(min(f.g.DesignShieldStrength(d, uint16(t.Owner), f.data), 0xffff))
	return dampener
}

// startSquare is where the tokens of a player begin.
// QUIRK: a starbase whose owner neither attacks nor is attacked takes part without being one of the sides, so
// the place of a player can be behind the row of squares for so many sides: then the next row is read.
func (f *fight) startSquare(player uint16) uint8 {
	place := 0
	for other := range player {
		if f.present&playerBit(other) != 0 {
			place++
		}
	}
	sides := f.count
	if place >= sides {
		place -= sides
		sides++
	}
	square := f.data.Rules.BattleStartSquares[sides][place]
	return square.Y<<4 | square.X
}

// createTokens makes the tokens of the starbase and the fleets that fight, and puts them in a random order.
func (f *fight) createTokens() {
	dampener := false
	if f.planetID() != engine.None {
		planet := f.g.PlanetByID(f.planetID())
		if planet.Owner != engine.None && planet.HasStarbase() && f.present&playerBit(planet.Owner) != 0 {
			t := f.starbaseToken(planet)
			dampener = f.setWeapons(&t)
			f.tokens = append(f.tokens, t)
		}
	}
	for _, fleet := range f.ring {
		if fleet.Flags&engine.FleetEmpty != 0 {
			continue
		}
		if fleet.LastMove&stateLeftOut != 0 {
			f.leftOut |= playerBit(fleet.Owner)
			continue
		}
		if fleet.Flags&engine.FleetFights == 0 {
			continue
		}
		fleet.Flags |= engine.FleetHurt
		dumped := f.dumpCargo(fleet)
		for slot, ships := range fleet.ShipCount {
			if ships == 0 {
				continue
			}
			t := engine.BattleToken{Kind: tokenShips, Square: f.startSquare(fleet.Owner), ObjectID: fleet.ID, Owner: uint8(fleet.Owner),
				DesignSlot: uint8(slot), ShipCount: ships, Damage: fleet.Damage[slot]}
			f.setInitiative(&t)
			dampener = f.setWeapons(&t) || dampener
			f.setBehavior(&t, fleet)
			t.Speed = f.battleSpeed(&t, fleet, dumped)
			f.tokens = append(f.tokens, t)
		}
	}
	f.shuffleTokens()
	f.lowest, f.highest = noWeapon, noWeapon
	for n := range f.tokens {
		t := &f.tokens[n]
		f.finishToken(t, dampener)
		if t.FirstInitiative != noWeapon {
			f.lowest = min(f.lowest, t.FirstInitiative)
			if f.highest == noWeapon || t.LastInitiative > f.highest {
				f.highest = t.LastInitiative
			}
		}
	}
}

func (f *fight) setInitiative(t *engine.BattleToken) {
	initiative, accuracy := designInitiative(f.design(t), f.data)
	t.Initiative, t.ComputerAccuracy = initiative, uint8(accuracy)
}

// starbaseToken: a starbase shoots at everything and stays where it is. It counts as armed even without weapons.
func (f *fight) starbaseToken(planet *engine.Planet) engine.BattleToken {
	planet.DriverTarget |= engine.DriverNoRepair
	t := engine.BattleToken{Kind: tokenStarbase, Square: f.startSquare(planet.Owner), ObjectID: planet.ID, Owner: uint8(planet.Owner),
		ShipCount: 1, DesignSlot: uint8(planet.StarbaseSlot()) + engine.StarbaseDesignBase, TacticAndRole: roleArmed<<4 | tacticMostDamage,
		Targets: 0x11, Mass: 0xffff}
	if damage := planet.StarbaseLow >> engine.StarbaseDamageShift; damage&(1<<(16-engine.FleetDamageShift)-1) != 0 {
		t.Damage = damage<<engine.FleetDamageShift | 100
	}
	f.setInitiative(&t)
	return t
}

func (f *fight) shuffleTokens() {
	count := len(f.tokens)
	for n := range f.tokens {
		other := int(f.g.Random.Below(int16(count-n))) + n
		f.tokens[n], f.tokens[other] = f.tokens[other], f.tokens[n]
	}
}

func (f *fight) finishToken(t *engine.BattleToken, dampener bool) {
	t.Flags = t.Flags&^tokenRegenerates | tokenAlive | tokenRoundBit
	if t.FirstInitiative == noWeapon {
		t.Targets &= 0xf0
	}
	if t.Shields != 0 && f.g.Players[t.Owner].HasTrait(engine.LesserRegeneratingShields) {
		t.Flags |= tokenRegenerates
	}
	if dampener && t.Kind != tokenStarbase {
		t.Speed = max(t.Speed, 4) - 4
	}
}

// dumpCargo: a fleet whose plan says so throws its minerals away, onto the planet or as salvage.
func (f *fight) dumpCargo(fleet *engine.Fleet) bool {
	if fleet.Cargo[0]|fleet.Cargo[1]|fleet.Cargo[2] == 0 || f.plan(fleet).Flags&engine.BattlePlanDumpCargo == 0 {
		return false
	}
	if fleet.PlanetID != engine.None {
		planet := f.g.PlanetByID(fleet.PlanetID)
		for kind := range engine.Minerals {
			planet.SurfaceCargo[kind] += fleet.Cargo[kind]
		}
	} else {
		minerals := [engine.Minerals]int32{int32(fleet.Cargo[0]), int32(fleet.Cargo[1]), int32(fleet.Cargo[2])}
		addSalvage(f.g, &f.salvage, minerals, fleet.Owner, fleet.X, fleet.Y)
	}
	clear(fleet.Cargo[:engine.Minerals])
	return true
}
