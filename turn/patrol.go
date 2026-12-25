package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

const fleetIsChased = engine.FleetOrdered // while the files are written: a patrol of the player is after it

// patrol: a fleet on patrol gets a waypoint at an enemy fleet that is near enough; its owner's file has just
// been marked (patrol, add_chase and find_prey in save_game.c).
func (y *year) patrol(player uint16, f *engine.Fleet) {
	const unit, everywhere = 50, 10000
	here, from := f.Waypoints[0], engine.Point{X: f.X, Y: f.Y}
	if here.Task() != engine.TaskPatrol {
		return
	}
	if len(f.Waypoints) > 1 {
		next := &f.Waypoints[1]
		if next.TargetKind() == engine.WaypointFleet {
			return // it is after one
		}
		if f.PlanetID == engine.None && f.Flags&engine.FleetRepeatsOrders != 0 {
			from = engine.Point{X: next.X, Y: next.Y}
		}
	}
	prey, distance, free := y.findPrey(player, f, from)
	if prey == nil {
		return
	}
	if free {
		prey.Flags |= fleetIsChased // QUIRK: also when it is too far away
	}
	reach := (here.PatrolRange() + 1) * unit
	if here.PatrolRange() == engine.PatrolRangeEverywhere {
		reach = everywhere
	}
	if squared := int32(int16(reach)) * int32(int16(reach)); distance != 0 && squared >= distance {
		y.chase(player, f, prey)
	}
}

// findPrey finds the nearest fleet to attack that no other patrol is after, or only if there is none the
// nearest of all. The distance is squared.
func (y *year) findPrey(player uint16, f *engine.Fleet, from engine.Point) (prey *engine.Fleet, best int32, free bool) {
	best = 100000000
	target := y.BattlePlans[f.Owner][f.BattlePlan].Targets & 15
	for _, other := range y.Fleets {
		if other.Flags&goesIntoFile == 0 || other.Owner == player {
			continue
		}
		distance, isFree := engine.DistanceSquared(other.X, other.Y, from.X, from.Y), other.Flags&fleetIsChased == 0
		if (free || !isFree) && best <= distance || free && !isFree ||
			!y.FleetIsTarget(other, target, false) || !planAttacksPlayer(y.Game, f, other.Owner) {
			continue
		}
		prey, best, free = other, distance, free || isFree
	}
	return prey, best, free
}

// chase puts the prey before the next waypoint. A fleet that has nothing else to do goes on with its patrol there;
// when it repeats its orders it comes back.
func (y *year) chase(player uint16, f, prey *engine.Fleet) {
	const onTheHunt = 255
	here, alone := f.Waypoints[0], len(f.Waypoints) == 1
	var second engine.Waypoint
	if alone {
		second.Flags = engine.WaypointNotDone | engine.TaskPatrol
		second.SetPatrolWarp(here.PatrolWarp())
		second.SetPatrolRange(here.PatrolRange())
	} else {
		second = f.Waypoints[1] // QUIRK: the task and the orders of the next waypoint, also as the warp
	}
	warp := second.PatrolWarp()
	if warp == 0 {
		warp = uint16(y.BestWarp(f, false))
	}
	second.SetWarp(warp)
	second.X, second.Y = prey.X, prey.Y
	setTarget(&second, engine.WaypointFleet, prey.ID)
	f.Waypoints = slices.Insert(f.Waypoints, 1, second)
	if alone && f.Flags&engine.FleetRepeatsOrders != 0 {
		here.SetWarp(uint16(y.BestWarp(f, false)))
		f.Waypoints = append(f.Waypoints, here)
	}
	y.send(player, onTheHunt, f.ID|aboutTheFleet, f.ID, prey.ID)
}
