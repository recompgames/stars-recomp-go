package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// patrolYear has a patrol of player 0 at (1000, 1000) that looks 100 light years far, and enemies at the distances.
func patrolYear(t *testing.T, distances ...uint16) (*year, *engine.Fleet) {
	y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	y.BattlePlans[0] = []engine.BattlePlan{{Targets: engine.TargetUnarmed, AttackWho: attackEveryone}}
	y.ShipDesigns[1][0] = y.ShipDesigns[0][0]
	f.Waypoints[0].SetTask(engine.TaskPatrol)
	f.Waypoints[0].SetPatrolWarp(6)
	f.Waypoints[0].SetPatrolRange(1)
	for _, distance := range distances {
		enemy := y.CreateFleet(1, engine.None)
		enemy.X, enemy.Y, enemy.ShipCount[0], enemy.Flags = 1000+distance, 1000, 1, goesIntoFile
	}
	return y, f
}

func TestPatrol(t *testing.T) {
	for _, c := range []struct {
		name      string
		distances []uint16
		change    func(y *year, f *engine.Fleet)
		prey      int // index of the distance, or -1
	}{
		{"nearest", []uint16{90, 40, 60}, nil, 1},
		{"first of two", []uint16{50, 50}, nil, 0},
		{"at the edge", []uint16{100}, nil, 0},
		{"too far", []uint16{101}, nil, -1},
		{"same place", []uint16{0}, nil, -1},
		{"everywhere", []uint16{3000}, func(y *year, f *engine.Fleet) { f.Waypoints[0].SetPatrolRange(10) }, 0},
		{"unseen", []uint16{50}, func(y *year, f *engine.Fleet) { y.Fleets[1].Flags = 0 }, -1},
		{"nobody to attack", []uint16{50}, func(y *year, f *engine.Fleet) { y.BattlePlans[0][0].AttackWho = attackNobody }, -1},
		{"any ship", []uint16{50}, func(y *year, f *engine.Fleet) { y.BattlePlans[0][0].Targets = engine.TargetArmed - 1 }, 0},
		{"chased by another", []uint16{40, 60}, func(y *year, f *engine.Fleet) { y.Fleets[1].Flags |= fleetIsChased }, 1},
		{"all are chased", []uint16{60, 40}, func(y *year, f *engine.Fleet) {
			y.Fleets[1].Flags |= fleetIsChased
			y.Fleets[2].Flags |= fleetIsChased
		}, 1},
		{"no patrol", []uint16{50}, func(y *year, f *engine.Fleet) { f.Waypoints[0].SetTask(engine.TaskNone) }, -1},
	} {
		y, f := patrolYear(t, c.distances...)
		if c.change != nil {
			c.change(y, f)
		}
		y.patrol(0, f)
		if c.prey < 0 {
			if len(f.Waypoints) != 1 || len(y.messages) != 0 {
				t.Errorf("%s: goes to %+v", c.name, f.Waypoints)
			}
			continue
		}
		prey := y.Fleets[1+c.prey]
		if len(f.Waypoints) != 2 || f.Waypoints[1].TargetID != prey.ID || f.Waypoints[1].X != prey.X || f.Waypoints[1].Warp() != 6 ||
			f.Waypoints[1].Task() != engine.TaskPatrol || len(y.messages) != 1 {
			t.Errorf("%s: goes to %+v, want fleet %d", c.name, f.Waypoints, prey.ID)
		}
	}
}

func TestPatrolRepeats(t *testing.T) {
	y, f := patrolYear(t, 50)
	f.Flags |= engine.FleetRepeatsOrders
	f.Waypoints[0].SetPatrolWarp(0)
	y.patrol(0, f)
	best := uint16(y.BestWarp(f, false))
	if len(f.Waypoints) != 3 || f.Waypoints[1].Warp() != best || f.Waypoints[2].X != 1000 || f.Waypoints[2].Warp() != best || f.Waypoints[2].Task() != engine.TaskPatrol {
		t.Errorf("a patrol that repeats its orders does not come back: %+v", f.Waypoints)
	}
	y.patrol(0, f) // it is after one already
	if len(f.Waypoints) != 3 {
		t.Error("it is after two")
	}
}

// TestPatrolOnTheWay: in space it looks around its next waypoint; that one stays behind the prey.
func TestPatrolOnTheWay(t *testing.T) {
	y, f := patrolYear(t, 40, 280)
	f.Flags |= engine.FleetRepeatsOrders
	f.Waypoints = append(f.Waypoints, to(1300, 1000, 5))
	y.patrol(0, f)
	if len(f.Waypoints) != 3 || f.Waypoints[1].TargetID != y.Fleets[2].ID || f.Waypoints[2].X != 1300 || f.Waypoints[2].Warp() != 5 {
		t.Errorf("goes to %+v", f.Waypoints)
	}
}
