package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// scrapFleet: a colony ship founds a colony, or a fleet is scrapped (phase 1). A part of what the ships are
// worth goes to the planet, or into space as salvage (colonize_or_scrap_order).
func (o *placeOrders) scrapFleet(f *engine.Fleet, colonizes bool) {
	const noPlanet, populated, noColonists, noModule = 81, 82, 83, 84
	inSpace := f.PlanetID == engine.None
	if inSpace {
		if colonizes {
			o.refuse(f, noPlanet)
			return
		}
		o.here.ID, o.here.Owner = engine.None, engine.None
		o.here.Flags &^= engine.PlanetHasStarbase
	} else {
		o.here = o.Planets[f.PlanetID]
	}
	here := &o.here
	if colonizes {
		if here.Owner != engine.None {
			o.refuse(f, populated, here.ID, here.ID)
			return
		}
		if f.Cargo[engine.CargoColonists] == 0 {
			o.refuse(f, noColonists, here.ID)
			return
		}
	}
	var loot lootTally
	canSettle := false
	for n := range f.ShipCount {
		if f.Ships(n) <= 0 {
			continue
		}
		d := &o.ShipDesigns[f.Owner][n]
		loot.addDesign(o.Game, d)
		canSettle = canSettle || slices.ContainsFunc(d.Slots[:d.SlotCount], func(s engine.DesignSlot) bool {
			return s.Category == engine.PartsMechanical && s.Item <= 1
		})
	}
	if colonizes && !canSettle {
		o.refuse(f, noModule, here.ID, f.ID)
		return
	}

	recycles := !colonizes && here.Owner != engine.None && o.Players[here.Owner].HasTrait(engine.LesserUltimateRecycling)
	worth := o.fleetWorth(f)
	var minerals [engine.Minerals]int32
	total := int32(0)
	for m := range minerals {
		value := worth[m]
		switch {
		case colonizes:
			value = value * 3 / 4
		case inSpace:
			value /= 3
		case here.HasStarbase() && recycles:
			value = value * 9 / 10
		case here.HasStarbase():
			value = value * 4 / 5
		case recycles:
			value = value * 9 / 20
		default:
			value /= 3
		}
		minerals[m] = value + int32(f.Cargo[m])
		total += minerals[m]
		if !inSpace {
			o.Planets[here.ID].SurfaceCargo[m] += uint32(minerals[m])
		}
	}
	if inSpace {
		o.scrapInSpace(f, minerals)
	} else {
		o.reportScrap(f, &loot, total, worth[engine.Minerals], recycles)
	}

	o.takeBackOrdersDone(f)
	f.Flags |= engine.FleetEmpty
	if colonizes {
		o.addLanding(f, here.ID, int32(f.Cargo[engine.CargoColonists]))
	} else if !inSpace && here.Owner == f.Owner {
		o.Planets[here.ID].SurfaceCargo[engine.CargoColonists] += f.Cargo[engine.CargoColonists]
	}
	o.finishOrder(f)
}

// fleetWorth is what the ships of a fleet cost: minerals, and behind them resources. Those of designs that came
// from others count a quarter. For a race with bleeding edge technology the costs are worked out anew.
func (y *year) fleetWorth(f *engine.Fleet) (worth [engine.Minerals + 1]int32) {
	bleedingEdge := y.Players[f.Owner].HasTrait(engine.LesserBleedingEdge)
	for n := range f.ShipCount {
		ships := int32(f.Ships(n))
		if ships <= 0 {
			continue
		}
		d := y.ShipDesigns[f.Owner][n]
		if bleedingEdge {
			y.PlainDesignStats(&d, f.Owner)
		}
		for m, cost := range [...]uint16{d.Minerals[0], d.Minerals[1], d.Minerals[2], d.Resources} {
			amount := ships * int32(cost)
			if d.Flags&oldTechnology != 0 {
				amount /= 4
			}
			worth[m] += amount
		}
	}
	return worth
}

func (o *placeOrders) scrapInSpace(f *engine.Fleet, minerals [engine.Minerals]int32) {
	const scrappedInSpace = 91
	var heap *engine.MapObject
	addSalvage(o.Game, &heap, minerals, f.Owner, f.Waypoints[0].X, f.Waypoints[0].Y)
	id := uint16(0) // there is no room for more objects; the original reads what is at address 0
	if heap != nil {
		id = heap.IDKind
	}
	o.send(f.Owner, scrappedInSpace, aboutTheMapObject, id, o.FleetNameCode(f))
}

// reportScrap tells the owners of the fleet and of the planet what came of a scrapped fleet. At a starbase the
// owner of the planet may learn from the ships. With ultimate recycling that player also gets resources.
func (o *placeOrders) reportScrap(f *engine.Fleet, loot *lootTally, total, resources int32, recycles bool) {
	const ( // the first four have a form for a planet with a starbase behind them
		scrapped, scrappedWithResources     = 89, 92
		forOwner, forOwnerWithResources     = 320, 322
		learnedPart, learnedLevel           = 316, 317
		learnedPartWithRes, learnedLevelRes = 318, 319
		noDetail                            = 3
	)
	here, starbase := &o.here, uint16(0)
	if here.HasStarbase() {
		starbase = 1
	}
	toFleet, toPlanet, part, level := uint16(scrapped), uint16(forOwner), uint16(learnedPart), uint16(learnedLevel)
	var tail []uint16
	if recycles {
		toFleet, toPlanet, part, level = scrappedWithResources, forOwnerWithResources, learnedPartWithRes, learnedLevelRes
		resources = min(resources, 0xffff)
		o.scrap[here.ID] += uint16(resources)
		if resources > 0 { // shown is what they will add to the production
			share := int32(o.PlanetResources(here, here.Owner))
			resources = engine.Idiv32(resources*share, resources+share)
		}
		tail = []uint16{uint16(resources), uint16(uint32(resources) >> 16)}
	}
	low, high := uint16(total), uint16(uint32(total)>>16)
	o.send(f.Owner, toFleet+starbase, here.ID, append([]uint16{o.FleetNameCode(f), low, high, here.ID}, tail...)...)
	message, subject, detail := toPlanet+starbase, here.ID, uint16(noDetail)
	if starbase != 0 {
		learned, name := loot.learnFromWreckage(o.Game, here.Owner, 0, 0, noMessage, o.send)
		switch {
		case learned < 0:
			message, subject, detail = part, name, uint16(-1-learned)
		case learned > 0:
			message, subject, detail = level, name, uint16(learned-1)
		default:
			detail = 0
		}
	}
	o.send(here.Owner, message, subject, append([]uint16{f.ID, low, high, here.ID}, append(tail, detail)...)...)
}
