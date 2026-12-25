package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// waypoints reads what emit_moves.c of the decomp writes behind a state.
func (v *vector) waypoints(g *engine.Game) {
	for _, f := range g.Fleets {
		f.Waypoints = make([]engine.Waypoint, v.word())
		v.read(f.Waypoints)
	}
}

// stepVectors compares a step of the year with the original: the game, the generator and the messages.
func stepVectors(t *testing.T, name string, step func(y *year)) {
	eachBattleVector(t, name, 1000, func(v *vector, data *gamedata.Data) (int, bool) {
		g, _, _ := v.state(data)
		v.waypoints(g)
		want, _, _ := v.state(data)
		v.waypoints(want)
		y := newYear(g, files.NewTables(data), Options{})
		step(y)
		var sent []sentMessage
		for _, m := range y.messages {
			s := sentMessage{Player: m.Player, ID: m.ID, Subject: m.Subject}
			copy(s.Values[:], m.Values)
			sent = append(sent, s)
		}
		same := sameMessages(t, sent, v.messages())
		return len(g.Fleets), sameGame(t, g, want) && same
	})
}

func TestVectorsMoveFleets(t *testing.T) { stepVectors(t, "move_fleets", (*year).moveFleets) }
func TestVectorsRetarget(t *testing.T) {
	stepVectors(t, "retarget_waypoints", (*year).retargetAllWaypoints)
}
func TestVectorsFleetFuel(t *testing.T) { stepVectors(t, "fleet_fuel", (*year).regenerateFleetFuel) }
func TestVectorsWearMinefields(t *testing.T) {
	stepVectors(t, "wear_minefields", (*year).wearDownMapObjects)
}
func TestVectorsSweepMines(t *testing.T) { stepVectors(t, "sweep_mines", (*year).sweepMines) }

// TestVectorsLayMines: every fleet has mine layers, so no order ends early.
func TestVectorsLayMines(t *testing.T) {
	stepVectors(t, "lay_mines", func(y *year) {
		for _, f := range y.Fleets {
			if task := f.Waypoints[0].Task(); f.Flags&engine.FleetEmpty == 0 && f.LastMove&engine.LastMoveOrderDone == 0 && (task == engine.TaskNone || task == engine.TaskLayMines) {
				if y.layMines(f) {
					t.Error("a fleet without mine layers")
				}
			}
		}
	})
}

// oneFleet is a year with two players, who are neutral, and one fleet of player 0 at (1000, 1000): ships of
// 100 kT and much armor, with a number of engines that are no ram scoops and need nothing at the start.
func oneFleet(t *testing.T, ships uint16, engines uint8, trait int8) (*year, *engine.Fleet) {
	data := gameData(t)
	g := &engine.Game{Data: data, Random: engine.Random{A: 12345, B: 67890}, Positions: []engine.Point{{X: 1390, Y: 1390}}}
	g.Header.PlayerCount, g.Header.PlanetCount = 2, 1
	g.Planets = []engine.Planet{{Owner: engine.None}}
	for p := range 2 {
		g.Players[p].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitJackOfAllTrades
	}
	g.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = trait
	d := &g.ShipDesigns[0][0]
	d.Mass, d.Strength, d.SlotCount = 100, 30000, 1
	for item, part := range data.Parts[0] {
		if part.FuelUse[4] != 0 {
			d.Slots[0] = engine.DesignSlot{Category: engine.PartsEngines, Item: uint8(item), Count: engines}
		}
	}
	f := g.CreateFleet(0, engine.None)
	f.X, f.Y = 1000, 1000
	f.Waypoints[0].X, f.Waypoints[0].Y = f.X, f.Y
	f.ShipCount[0], f.Fuel = ships, 1000000
	return newYear(g, files.NewTables(data), Options{}), f
}

func to(x, y, warp uint16) engine.Waypoint {
	return engine.Waypoint{X: x, Y: y, Flags: engine.WaypointSpace | warp<<engine.WaypointWarpShift}
}

func TestArrival(t *testing.T) {
	for _, c := range []struct {
		x, y    uint16
		arrives bool
	}{{1081, 1000, true}, {1082, 1000, false}, {1081, 1009, true}} { // 81, 82 and 81.4985 light years
		y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
		f.Waypoints = append(f.Waypoints, to(c.x, c.y, 9))
		y.moveFleets()
		if arrives := f.X == c.x && f.Y == c.y; arrives != c.arrives || (len(f.Waypoints) == 1) != c.arrives {
			t.Errorf("to (%d, %d): is at (%d, %d) with %d waypoints", c.x, c.y, f.X, f.Y, len(f.Waypoints))
		}
	}
}

func TestFollowers(t *testing.T) {
	y, leader := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	leader.Waypoints = append(leader.Waypoints, to(1030, 1000, 6))
	follow := func(id uint16) *engine.Fleet {
		f := y.CreateFleet(0, engine.None)
		f.X, f.Y, f.ShipCount[0], f.Fuel = 1000, 1000, 1, 1000000
		f.Waypoints[0] = engine.Waypoint{X: 1000, Y: 1000, TargetID: id, Flags: engine.WaypointFleet, Orders: [5]uint16{7}}
		return f
	}
	first, second, lost := follow(2), follow(0), follow(99) // the first follows a follower
	if !y.markFollowers() {
		t.Fatal("no followers")
	}
	y.resolveFollowers()
	if len(first.Waypoints) != 2 || first.Waypoints[1].X != 1030 || first.Waypoints[1].Orders != first.Waypoints[0].Orders {
		t.Errorf("the route of a follower is %+v", first.Waypoints)
	}
	if lost.Flags&fleetFollows != 0 || len(y.messages) != 1 || y.messages[0].ID != msgLeaderStays {
		t.Errorf("a fleet without a leader: flags %#x, messages %+v", lost.Flags, y.messages)
	}
	y.moveFleets()
	for _, f := range []*engine.Fleet{leader, first, second} {
		if f.X != 1030 || len(f.Waypoints) != 1 {
			t.Errorf("fleet %d is at %d with %d waypoints", f.ID, f.X, len(f.Waypoints))
		}
	}
	if lost.X != 1000 {
		t.Error("a fleet without a leader has moved")
	}
}
