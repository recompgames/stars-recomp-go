package turn

import "github.com/recompgames/stars-recomp-go/engine"

// routeFleetFromPlanet sends a fleet from a planet to the one that the planet routes its fleets to
// (route_fleet_from_planet; also for new ships of the production). It goes through stargates when that is
// safe, else with a warp that its fuel lasts for; where it can refuel it goes as fast as its range allows.
// Warp 0 means that it has not enough fuel.
func (y *year) routeFleetFromPlanet(f *engine.Fleet, p *engine.Planet) {
	const fastest = 9
	target := p.RouteTarget&engine.TargetPlanetMask - 1
	to, at := &y.Planets[target], y.Positions[target]
	f.Waypoints = append(f.Waypoints[:1], engine.Waypoint{X: at.X, Y: at.Y, TargetID: target, Flags: engine.TaskRoute | engine.WaypointPlanet | engine.WaypointNotDone})
	warp := y.BestWarp(f, false)
	distance := int32(engine.WholeDistance(engine.DistanceBetween(f.X, f.Y, at.X, at.Y)))
	if p.Owner == to.Owner && p.HasStarbase() && to.HasStarbase() {
		if y.gatesAreSafe(f, p, to, distance) {
			warp = engine.WarpStargate
		}
		if warp < fastest && y.Hull(y.StarbaseDesigns[f.Owner][to.StarbaseSlot()].Hull).Hold != 0 {
			for warp = fastest; warp > 0; warp-- {
				if reach, _ := y.FleetRange(f, 0, warp); reach >= distance {
					break
				}
			}
		}
	}
	if warp != 0 && warp < engine.WarpStargate {
		warp = y.savingWarp(f, warp, distance)
	}
	f.Waypoints[1].SetWarp(uint16(warp))
}

// gatesAreSafe: the fleet can jump between the stargates of two planets without damage (can_use_gates).
func (y *year) gatesAreSafe(f *engine.Fleet, from, to *engine.Planet, distance int32) bool {
	first, second := y.PlanetStargate(from), y.PlanetStargate(to)
	if f.Cargo != [4]uint32{} || first == engine.NoStargate || second == engine.NoStargate {
		return false
	}
	heaviest := int16(0)
	for n, ships := range f.ShipCount {
		if ships != 0 {
			heaviest = max(heaviest, int16(y.ShipDesigns[f.Owner][n].Mass))
		}
	}
	loss, result := y.StargateLoss(first, second, int16(distance), heaviest)
	return result == engine.GateArrives && loss == 0
}

// savingWarp is the lowest warp that takes as many years as the given one, or a lower one when the fuel does not
// last.
func (y *year) savingWarp(f *engine.Fleet, warp int, distance int32) int {
	years := func(warp int) int32 { return distance / int32(warp) / int32(warp) }
	for most := years(warp); warp > 2 && years(warp-1) <= most; {
		warp--
	}
	for ; warp > 0; warp-- {
		if fuel, _ := y.FuelNeeded(f, 0, warp, distance); int32(f.Fuel) >= fuel {
			break
		}
	}
	return warp
}
