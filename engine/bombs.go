package engine

const (
	bombLastNormal = 4
	bombRetro      = 9

	mechanicalOrbital = 1

	planetFirstDefense = 9
	planetDefenses     = 5
)

// BestDefense is the best planetary defense that a player can build, a part of PartsPlanetary.
func (g *Game) BestDefense(player uint16) (item uint8, ok bool) {
	usable := uint8(0)
	for usable < planetDefenses && g.ItemUsable(PartsPlanetary, planetFirstDefense+usable, player) == UsableNow {
		usable++
	}
	if usable == 0 {
		return planetFirstDefense, false
	}
	return planetFirstDefense + usable - 1, true
}

// DefenseLeaks is what gets through defenses that each stop so many thousandths of share, 0.001 for all or
// 0.0005 for half of them.
func DefenseLeaks(strength int16, share float64, defenses int32) float32 {
	one := F80FromInt32(1).Sub(F80FromInt32(int32(strength)).Mul(F80FromFloat64(share)))
	return Pow(one, F80FromInt32(defenses)).Float32()
}

// PlanetDefenseLeaks is the part of the bombs, and of the smart bombs, that gets through the defenses of a planet.
func (g *Game) PlanetDefenseLeaks(p *Planet) (leaks, smart float32) {
	if p.Owner == None || p.Defenses() == 0 {
		return 1, 1
	}
	item, ok := g.BestDefense(p.Owner)
	if !ok {
		return 1, 1
	}
	strength := g.Part(PartsPlanetary, item).Value
	defenses := min(int32(p.Defenses()), int32(g.MaxDefenses(p, p.Owner, false)))
	return DefenseLeaks(strength, 0.001, defenses), DefenseLeaks(strength, 0.0005, defenses)
}

// TroopLeaks is the part of invading troops that gets past defenses that let through a part of the bombs: a
// quarter of what is stopped is not.
func TroopLeaks(leaks float32) float32 {
	through := F80FromFloat32(leaks)
	return F80FromInt32(1).Sub(through).Mul(F80FromFloat32(0.25)).Add(through).Float32()
}

// Bombs is what the bombs of one or more fleets do.
type Bombs struct {
	Normal        int32 // tenths of a percent of the colonists
	Smart         int32 // the same, 1000 at most
	Least         int32 // hundreds of colonists that die at least
	Installations int32 // mines, factories and defenses
	Retro         int32 // bombs that undo terraforming
}

// add adds the bombs of one slot; spared is the part of the colonists that survives the smart bombs.
func (b *Bombs) add(g *Game, slot DesignSlot, ships int16, spared *float64) {
	bombs := int32(ships) * int32(slot.Count)
	switch {
	case slot.Category == PartsBombs && slot.Item == bombRetro:
		b.Retro += bombs
	case slot.Category == PartsBombs && slot.Count != 0:
		bomb := g.Part(slot.Category, slot.Item)
		if bomb.Initiative == 0 { // a smart bomb
			spares := F80FromInt32(int32(bomb.Power)).Mul(F80FromFloat64(-0.001)).Add(F80FromInt32(1))
			product := F80FromFloat64(*spared)
			for left := bombs; left != 0; left-- {
				product = spares.Mul(product)
			}
			*spared = product.Float64()
			return
		}
		b.Normal += int32(bomb.Power) * bombs
		b.Installations += int32(bomb.Initiative) * bombs
		if slot.Item <= bombLastNormal {
			b.Least += 3 * bombs
		}
	case slot.Category == PartsBeams && slot.Item == beamMunition:
		b.Normal += 20 * bombs
		b.Installations += 5 * bombs
		b.Least += 3 * bombs
	case slot.Category == PartsMechanical && slot.Item == mechanicalOrbital:
		b.Least += 20 * bombs
	}
}

// FleetsBombs adds up the bombs of fleets.
func (g *Game) FleetsBombs(fleets []*Fleet) (b Bombs) {
	spared := 1.0
	for _, f := range fleets {
		for n := range f.ShipCount {
			if f.Ships(n) <= 0 {
				continue
			}
			design := &g.ShipDesigns[f.Owner][n]
			for _, slot := range design.Slots[:design.SlotCount] {
				b.add(g, slot, f.Ships(n), &spared)
			}
		}
	}
	killed := F80FromFloat64(spared).Mul(F80FromInt32(-1000)).Add(F80FromInt32(1000)).Add(F80FromFloat64(0.5)).Ftol()
	b.Smart = min(killed, 1000)
	return b
}
