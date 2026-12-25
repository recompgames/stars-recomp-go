package turn

import "github.com/recompgames/stars-recomp-go/engine"

// repairRate is the repair of a fleet in a year without its own repair ships, in units of 0.2 percent.
func (y *year) repairRate(f *engine.Fleet) uint16 {
	const moving, inSpace, atPlanet, atOwnPlanet, atStarbase, atDock = 5, 10, 15, 25, 40, 100
	if f.Flags&engine.FleetStayed == 0 {
		return moving
	}
	if f.PlanetID == engine.None {
		return inSpace
	}
	p := y.PlanetByID(f.PlanetID)
	switch {
	case p.Owner != f.Owner:
		return atPlanet
	case !p.HasStarbase() || p.DriverTarget&engine.DriverNoRepair != 0:
		return atOwnPlanet
	case y.Hull(y.StarbaseDesigns[p.Owner][p.StarbaseSlot()].Hull).Hold != 0:
		return atDock
	}
	return atStarbase
}

// repairShipBonus is what the best fuel transport of a fleet adds.
func (y *year) repairShipBonus(f *engine.Fleet) (bonus uint16) {
	const fuelTransport, superFuelTransport = 25, 26
	for slot, ships := range f.ShipCount {
		if ships == 0 {
			continue
		}
		switch y.ShipDesigns[f.Owner][slot].Hull {
		case superFuelTransport:
			return 50
		case fuelTransport:
			bonus = 25
		}
	}
	return bonus
}

// repairShipsAndStarbases: the damage that is repaired in a year (step 14, repair_ships_and_starbases). A fleet
// that was hurt by a minefield or a stargate in this year is not repaired.
func (y *year) repairShipsAndStarbases() {
	const damageShift = 4 // of Planet.StarbaseLow
	for _, f := range y.Fleets {
		if f.Flags&(engine.FleetEmpty|engine.FleetHurt) != 0 || f.Damage == [engine.ShipDesignsPerPlayer]uint16{} {
			continue
		}
		rate := y.repairRate(f)
		if y.Players[f.Owner].PrimaryTrait() == engine.TraitInnerStrength {
			rate *= 2
		}
		rate += y.repairShipBonus(f)
		for slot, damage := range f.Damage {
			if damage>>engine.FleetDamageShift <= rate {
				f.Damage[slot] = 0
			} else {
				f.Damage[slot] = damage - rate<<engine.FleetDamageShift
			}
		}
	}
	for n := range y.Planets {
		p := &y.Planets[n]
		if !p.HasStarbase() || p.DriverTarget&engine.DriverNoRepair != 0 {
			continue
		}
		rate := uint16(50)
		if y.Players[p.Owner].PrimaryTrait() == engine.TraitInnerStrength {
			rate = 75
		}
		damage := p.StarbaseLow >> damageShift
		p.StarbaseLow = (damage-min(damage, rate))<<damageShift | p.StarbaseSlot()
	}
}
