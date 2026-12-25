package engine

// Items that hold cargo or fuel.
const (
	itemCargoPod            = 2 // mechanical, up to itemSuperFuelTank
	itemSuperCargoPod       = 3
	itemMultiCargoPod       = 4
	itemFuelTank            = 5
	itemSuperFuelTank       = 6
	itemAntimatterGenerator = 16 // electrical
)

func mechanicalSum(d *ShipDesign, total uint16, holds map[uint8]uint16) uint16 {
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Category == PartsMechanical {
			total += holds[slot.Item] * uint16(slot.Count)
		}
	}
	return total
}

// DesignCargo is the cargo in kT that one ship of the design holds.
func (g *Game) DesignCargo(d *ShipDesign) uint16 {
	return mechanicalSum(d, g.Hull(d.Hull).Hold, map[uint8]uint16{itemCargoPod: 50, itemSuperCargoPod: 100, itemMultiCargoPod: 250})
}

// DesignFuel is the fuel in mg that one ship of the design holds.
func (g *Game) DesignFuel(d *ShipDesign) uint16 {
	total := mechanicalSum(d, g.Hull(d.Hull).Fuel, map[uint8]uint16{itemFuelTank: 250, itemSuperFuelTank: 500})
	for _, slot := range d.Slots[:d.SlotCount] {
		if slot.Category == PartsElectrical && slot.Item == itemAntimatterGenerator {
			total += 200 * uint16(slot.Count)
		}
	}
	return total
}

func (g *Game) fleetHolds(f *Fleet, each func(*ShipDesign) uint16) int32 {
	if f.Version != CurrentRecordVersion {
		return 32000
	}
	total := int32(0)
	for slot := range f.ShipCount {
		if f.ShipCount[slot] != 0 {
			total += int32(int16(each(&g.ShipDesigns[f.Owner][slot]))) * int32(f.Ships(slot))
		}
	}
	return total
}

// FleetCargoCapacity and FleetFuelCapacity are what all ships of a fleet hold, 32000 for a fleet that is not
// fully known.
func (g *Game) FleetCargoCapacity(f *Fleet) int32 {
	return g.fleetHolds(f, g.DesignCargo)
}
func (g *Game) FleetFuelCapacity(f *Fleet) int32 {
	return g.fleetHolds(f, g.DesignFuel)
}

func damagedShips(f *Fleet, slot int) int32 {
	if f.Ships(slot) <= 0 {
		return 0
	}
	return int32(f.Damage[slot]&FleetDamagePercentMask) * int32(f.Ships(slot)) / 100
}

func setDamagedShips(f *Fleet, slot int, damaged int32) {
	ships := int32(f.Ships(slot))
	percent := Idiv32(damaged*100+ships-1, ships)
	f.Damage[slot] = f.Damage[slot]&^FleetDamagePercentMask | uint16(percent)&FleetDamagePercentMask
}

// moveDamage: damaged ships go first, and those of the fleet that gets them have the average damage.
func moveDamage(oldFrom, oldTo, from, to *Fleet, slot int, moved int16) {
	damagedFrom, damagedTo := damagedShips(oldFrom, slot), damagedShips(oldTo, slot)
	if damagedFrom == 0 && damagedTo == 0 {
		return
	}
	damagedMoved := min(int32(moved), damagedFrom)
	if damagedFrom != 0 {
		damage := from.Damage[slot] &^ FleetDamagePercentMask
		if damagedTo != 0 {
			ships := int32(to.Ships(slot))
			sum := int32(oldTo.Damage[slot]>>FleetDamageShift)*damagedTo + int32(oldFrom.Damage[slot]>>FleetDamageShift)*damagedMoved
			damage = uint16(Idiv32(sum+ships-1, ships) << FleetDamageShift)
		}
		to.Damage[slot] = damage | to.Damage[slot]&FleetDamagePercentMask
	}
	setDamagedShips(to, slot, damagedMoved+damagedTo)
	if damagedFrom == 0 {
		return
	}
	if damagedMoved == damagedFrom {
		from.Damage[slot] = 0
	} else {
		setDamagedShips(from, slot, damagedFrom-damagedMoved)
	}
}

// shareOf is part / whole of the amount.
func shareOf(part, whole, amount int32) int32 {
	const large = 45000
	if part <= large && amount <= large {
		return Idiv32(part*amount, whole)
	}
	return F80FromInt32(part).Div(F80FromInt32(whole)).Mul(F80FromInt32(amount)).Ftol()
}

func (f *Fleet) amount(kind int) *uint32 {
	if kind == CargoFuel {
		return &f.Fuel
	}
	return &f.Cargo[kind]
}

// ShareOutDamageAndCargo gives each of two fleet records its part of the damage, the fuel and the cargo after
// ships were moved between them. The number of ships that moved comes from the fleets of the table with the
// same ids; a record marked FleetEmpty is a new fleet, which had none. No damage moves to a new fleet.
func (g *Game) ShareOutDamageAndCargo(first, second *Fleet) {
	type held struct{ before, moved int32 }
	records := [2]*Fleet{first, second}
	var old [2]Fleet
	var fuel, cargo [2]held
	var changes [2][5]int32
	owner, isNew := first.Owner, false
	for k, f := range records {
		if f.Flags&FleetEmpty != 0 {
			isNew = true
		} else if stored := g.FleetByID(f.ID); stored != nil {
			old[k] = *stored
		}
	}
	for slot := range first.ShipCount {
		if old[0].ShipCount[slot] == 0 && old[1].ShipCount[slot] == 0 {
			continue
		}
		design := &g.ShipDesigns[owner][slot]
		fuelEach, cargoEach := int32(int16(g.DesignFuel(design))), int32(int16(g.DesignCargo(design)))
		var lost [2]int16
		for k, f := range records {
			before := old[k].Ships(slot)
			lost[k] = before - f.Ships(slot)
			if before == 0 {
				continue
			}
			fuel[k].before += fuelEach * int32(before)
			cargo[k].before += cargoEach * int32(before)
			if lost[k] > 0 {
				fuel[k].moved += int32(lost[k]) * fuelEach
				cargo[k].moved += int32(lost[k]) * cargoEach
			}
		}
		if isNew || lost[0]+lost[1] != 0 || lost[0] == 0 {
			continue
		}
		from := 0
		if lost[0] < 0 {
			from = 1
		}
		moveDamage(&old[from], &old[1-from], records[from], records[1-from], slot, lost[from])
	}
	for k, f := range records {
		if fuel[k].before != 0 {
			changes[k][CargoFuel] = -shareOf(fuel[k].moved, fuel[k].before, int32(f.Fuel))
		}
		if cargo[k].before != 0 {
			f.shareCargo(cargo[k].moved, cargo[k].before, &changes[k])
		}
	}
	for k, f := range records {
		for kind, change := range changes[k] {
			*f.amount(kind) += uint32(change)
			*records[1-k].amount(kind) -= uint32(change)
		}
	}
}

// shareCargo takes a share of every kind, then what rounding left over from the first kinds.
func (f *Fleet) shareCargo(movedRoom, room int32, changes *[5]int32) {
	total := int32(0)
	for _, amount := range f.Cargo {
		total += int32(amount)
	}
	moved := shareOf(movedRoom, room, total)
	left := moved
	if moved == 0 || total == 0 {
		return
	}
	for kind, amount := range f.Cargo {
		share := shareOf(moved, total, int32(amount))
		if left <= share {
			share = left
		}
		changes[kind] -= share
		left -= share
	}
	for kind := 0; kind < len(f.Cargo) && left > 0; kind++ {
		if int32(f.Cargo[kind])+changes[kind] > 0 {
			changes[kind]--
			left--
		}
	}
}

// LootPart is the part, or the hull, that a bit of Player.SpecialParts stands for.
func LootPart(bit int) DesignSlot { return lootParts[bit] }
