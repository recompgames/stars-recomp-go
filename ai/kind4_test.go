package ai

import (
	"reflect"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// taskOf is what a fleet does where it is, goalOf the kind and the id of where it goes.
func taskOf(f *engine.Fleet) uint16 { return f.Waypoints[0].Task() }
func goalOf(f *engine.Fleet) [2]uint16 {
	if len(f.Waypoints) == 1 {
		return [2]uint16{none, none}
	}
	return [2]uint16{f.Waypoints[1].TargetKind(), f.Waypoints[1].TargetID}
}

func toPlanet(id uint16) [2]uint16 { return [2]uint16{engine.WaypointPlanet, id} }
func toFleet(id uint16) [2]uint16  { return [2]uint16{engine.WaypointFleet, id} }

var stays = [2]uint16{none, none}

// tryUntil runs something that depends on chance with new worlds until the answer is wanted.
func tryUntil(t *testing.T, what string, try func(seed int32) bool) {
	t.Helper()
	for seed := range int32(2000) {
		if try(seed*7919 + 1) {
			return
		}
	}
	t.Errorf("%s does not happen", what)
}

func setLevel(c *commander, level uint8) {
	p := c.player()
	p.StatusFlags = p.StatusFlags&^(7<<engine.PlayerAILevelShift) | level<<engine.PlayerAILevelShift
}

func TestGuardKind4(t *testing.T) {
	for turn, want := range map[int]int16{50: 1, 60: 2, 100: 6, 150: 16, 400: 156} {
		if got := guardSize(turn); got != want {
			t.Errorf("turn %d: guard size %d, want %d", turn, got, want)
		}
	}
	if !guardIsEnough(16, 32) || guardIsEnough(16, 31) {
		t.Error("a guard of size 16 is enough with 32 ships")
	}

	c := world(4)
	c.Header.Turn = 150
	c.addDesign(0, slot4Guard, hullDestroyer, engine.PartsBeams, 1).TurnDesigned = 140
	c.addDesign(0, slot4Last, hullDestroyer, engine.PartsBeams, 1).TurnDesigned = 1
	tt := &turn4{commander: c, guardSize: 16, designAge: 70, fleetNeeds: c.needsTable()}
	f := c.addFleet(0, 0, 0)
	flags, _ := c.needs(0)
	for _, test := range []struct {
		young, old uint16
		want       uint8
	}{{0, 90, 0}, {31, 90, needsHasGuard | needsGuard}, {32, 0, needsHasGuard}} {
		f.ShipCount[slot4Guard], f.ShipCount[slot4Last] = test.young, test.old
		if tt.noteGuard(f); *flags != test.want {
			t.Errorf("%v: flags %d", test, *flags)
		}
	}
}

func TestGuardToBuild(t *testing.T) {
	c := world(4)
	tt := &turn4{commander: c, guard: slot4Guard}
	flags, _ := c.needs(0)
	*flags = needsGuard | needsHasGuard
	if got := tt.guardToBuild(&c.Planets[0]); got != slot4Guard {
		t.Errorf("weak guard: %d", got)
	}
	*flags = needsHasGuard
	if got := tt.guardToBuild(&c.Planets[0]); got != noDesign {
		t.Errorf("strong guard: %d", got)
	}
	*flags, tt.guardFleets = 0, 40
	if got := tt.guardToBuild(&c.Planets[0]); got != noDesign {
		t.Errorf("many guards: %d", got)
	}
}

func TestPacketKind4(t *testing.T) {
	// 225 * 4 + 100 = 1000 damage; 13 * 13 * 95 = 16055 of energy; 1000 / (16055 / 16000) = 996.57
	for _, stored := range []bool{false, true} {
		if got := deadlyLoad(225, 13, 0, stored); got != 996 {
			t.Errorf("stored %v: %d kT, want 996", stored, got)
		}
	}
	if got := deadlyLoad(900, 13, 0, false); got != 996 {
		t.Errorf("more people: %d kT", got)
	}
	if got := deadlyLoad(225|2<<engine.DefenseEstimateShift, 13, 5, false); got != 1000*16000/(144*93) {
		t.Errorf("defenses and a mass driver: %d kT", got)
	}
}

// TestCanKill: a planet whose mass driver is as fast as the packet is no target.
func TestCanKill(t *testing.T) {
	c := rich(t, 4)
	target := &c.Planets[5]
	target.PopulationEstimate = 1
	if !c.canKill(&c.Planets[0], target, 100000) {
		t.Fatal("the planet cannot be hit")
	}
	target.Flags |= engine.PlanetHasStarbase
	if c.canKill(&c.Planets[0], target, 100000) {
		t.Error("the starbase design is not known, but the planet is a target")
	}
	c.StarbaseDesigns[1][0] = *c.starbase(2)
	c.StarbaseDesigns[1][0].Version = engine.CurrentRecordVersion
	speed, _ := c.MassDriverWarp(&c.Planets[0])
	for n := range c.StarbaseDesigns[1][0].Slots {
		if s := &c.StarbaseDesigns[1][0].Slots[n]; s.Category == engine.PartsOrbital && s.Item >= 7 {
			for item := s.Item; item < 16; item++ {
				if s.Item = item; c.driverWarp(target) == speed+packetOverspeed {
					break
				}
			}
		}
	}
	if c.driverWarp(target) != speed+packetOverspeed {
		t.Skipf("no mass driver of warp %d", speed+packetOverspeed)
	}
	if c.canKill(&c.Planets[0], target, 100000) {
		t.Error("the packet would be caught, but the planet is a target")
	}
}

func TestEdgeOfTheMap(t *testing.T) {
	const size = 400
	for direction, want := range [][2]int16{{400, 50}, {150, 0}, {100, 0}, {50, 0}, {0, 50}, {0, 150}, {100, 400}, {400, 350}} {
		if x, y := edgePoint(uint8(direction), size, 100, 50); [2]int16{x, y} != want {
			t.Errorf("direction %d: %d %d, want %v", direction, x, y, want)
		}
	}
	for _, test := range [][5]int16{{200, 0, 50, 250, 0}, {380, 0, 50, 400, 30}, {380, 400, 50, 400, 370}, {20, 0, -50, 0, 30}, {20, 400, -50, 0, 370}} {
		if along, across := slideAlongEdge(test[0], test[1], test[2], size); along != test[3] || across != test[4] {
			t.Errorf("%v: %d %d", test, along, across)
		}
	}
}

func TestWarshipGroupKind4(t *testing.T) {
	hulls := func(level int8) (all [warshipGroup]uint16) {
		c := rich(t, 4)
		c.player().TechLevels = [engine.TechFields]int8{level, level, level, level, level, level}
		c.makeWarshipGroup(slot4Warship)
		for n := range all {
			if d := c.design(slot4Warship + n); !d.IsFree() {
				all[n] = d.Hull
			}
		}
		return all
	}
	if got, want := hulls(26), [warshipGroup]uint16{hullBattleship, hullBattleship, hullNubian, hullB52}; got != want {
		t.Errorf("all technology: hulls %v, want %v", got, want)
	}
	if got, want := hulls(12), [warshipGroup]uint16{hullCruiser, hullCruiser, hullCruiser, 0}; got[0] != want[0] || got[2] != want[2] {
		t.Errorf("little technology: hulls %v, want %v", got, want)
	}
}

func TestEscortAtTheRightTurn(t *testing.T) {
	for _, turn := range []uint16{40, 90} {
		c := rich(t, 4)
		c.Header.Turn = turn
		if c.createDesigns4(); c.isFree(slot4Escort) || c.design(slot4Escort).Hull != hullDestroyer {
			t.Errorf("turn %d: no escort", turn)
		}
	}
	c := rich(t, 4) // without technology even the later lists cannot be made
	c.player().TechLevels = [engine.TechFields]int8{}
	c.Header.Turn = 40
	if c.createDesigns4(); !c.isFree(slot4Escort) {
		t.Error("an escort without technology")
	}
}

func TestRetireWarshipsKind4(t *testing.T) {
	c := world(4)
	c.Header.Turn = 200
	c.addDesign(0, slot4Warship, hullCruiser, engine.PartsBeams, 1).TurnDesigned = 100
	c.addDesign(0, slot4Warship+1, hullCruiser, engine.PartsBeams, 1).TotalRemaining = 3
	c.addDesign(0, slot4Warship+3, hullB52, engine.PartsBombs, 1)
	second := slot4Warship + warshipGroup
	c.addDesign(0, second, hullCruiser, engine.PartsBeams, 1).TurnDesigned = 180
	tt := &turn4{commander: c, designAge: 70, loopRest: 12}
	tt.retireWarships()
	if c.isFree(slot4Warship) || c.isFree(slot4Warship+1) || !c.isFree(slot4Warship+3) {
		t.Error("the unused bomber goes, the first slot stays with the second")
	}
	if want := *slots(slot4Warship, slot4Warship+1); tt.stale != want || tt.loopRest != slot4Warship-1 || tt.generation != 1 {
		t.Errorf("stale %v, rest %d, generation %d", tt.stale, tt.loopRest, tt.generation)
	}
	c.design(slot4Warship + 1).TotalRemaining = 0
	if tt.retireWarships(); !c.isFree(slot4Warship) {
		t.Error("a generation without ships stays")
	}
}

func TestDecideWarfleet(t *testing.T) {
	const own, unowned, foreign = 0, 1, 5
	for _, test := range []struct {
		name              string
		planet            int
		level             uint8
		fighters, bombers int16
		want              []int // what can happen
	}{
		{"own, enough", own, 1, 10, 6, []int{warfleetAttacks}},
		{"own, easy", own, 1, 500, 0, []int{warfleetStays}},
		{"own, weak", own, 3, 20, 0, []int{warfleetStays}},
		{"own, some", own, 3, 25, 0, []int{warfleetStays, warfleetAttacks}},
		{"own, more", own, 3, 70, 0, []int{warfleetStays, warfleetAttacks}},
		{"unowned, enough", unowned, 1, 5, 2, []int{warfleetAttacks}},
		{"foreign, enough", foreign, 1, 5, 2, []int{warfleetStays}},
		{"foreign, easy", foreign, 1, 500, 0, []int{warfleetRetreats}},
		{"foreign, weak", foreign, 3, 4, 0, []int{warfleetRetreats}},
		{"foreign, strong", foreign, 3, 25, 0, []int{warfleetAttacks, warfleetRetreats}},
	} {
		c := world(4)
		setLevel(c, test.level)
		c.limits = fleetLimits{10, 5, 6, 2}
		f := c.addFleet(0, 0, uint16(test.planet))
		seen := map[int]bool{}
		for range 200 {
			seen[c.decide(f, &c.Planets[test.planet], test.fighters, test.bombers)] = true
		}
		if len(seen) != len(test.want) || !seen[test.want[0]] || !seen[test.want[len(test.want)-1]] {
			t.Errorf("%s: %v, want %v", test.name, seen, test.want)
		}
	}
}

func TestFreightersKind4(t *testing.T) {
	c := rich(t, 4)
	c.addDesign(0, slot4Freighter, hullPrivateer, engine.PartsEngines, 0)
	tt := &turn4{commander: c, fleetNeeds: c.needsTable()}
	f := c.addFleet(0, 0, 0)
	f.PlanetID, f.X = none, f.X+70
	if tt.orderFreighter4(f); goalOf(f) != toPlanet(1) {
		t.Errorf("in deep space: %v", goalOf(f))
	}

	c = rich(t, 4) // at a foreign planet
	tt = &turn4{commander: c, fleetNeeds: c.needsTable()}
	f = c.addFleet(0, 0, 5, 0, 0, 1)
	f.Cargo[engine.CargoColonists] = 40
	if tt.orderFreighter4(f); taskOf(f) != engine.TaskTransport || f.Waypoints[0].Orders[engine.CargoColonists] != engine.OrderUnloadAll<<engine.OrderActionShift || goalOf(f) != toPlanet(0) {
		t.Errorf("invasion: %+v", f.Waypoints)
	}

	var counter uint8
	for range 5 {
		countUp(&counter, needsFreight, needsFreightOne)
	}
	if counter != needsFreight {
		t.Errorf("counter %d", counter)
	}
}

func TestJoinMinelayersKind4(t *testing.T) {
	c := rich(t, 4)
	c.addDesign(0, slot4Minelayer, hullFrigate, engine.PartsMineLayers, 0)
	c.addFleet(0, 0, 0, 1)
	f := c.addFleet(0, 1, 1, 1)
	tt := &turn4{commander: c, minelayerFleets: 56}
	if tt.orderMinelayer(f); goalOf(f) != toFleet(engine.FleetID(0, 0)) {
		t.Errorf("joins %v", goalOf(f))
	}
	tt.minelayerFleets = 2
	other := c.addFleet(0, 2, 2, 1)
	if tt.orderMinelayer(other); taskOf(other) != engine.TaskLayMines || goalOf(other) != stays {
		t.Errorf("lays mines: %+v", other.Waypoints)
	}
}

// TestWarfleetJoinsItsGeneration: the ships of the second generation gather with each other.
func TestWarfleetJoinsItsGeneration(t *testing.T) {
	second := slot4Warship + warshipGroup
	tryUntil(t, "joining", func(seed int32) bool {
		c := rich(t, 4)
		c.Random.A = seed
		c.Planets[1].Owner = 0
		c.limits = fleetLimits{100, 50, 6, 2}
		for _, slot := range []int{slot4Warship, second} {
			c.addDesign(0, slot, hullCruiser, engine.PartsBeams, 1)
		}
		c.addFleet(0, 0, 0).ShipCount[second] = 1
		c.addFleet(0, 1, 1).ShipCount[slot4Warship] = 1 // nearer, but of the first one
		f := c.addFleet(0, 2, 1)
		f.ShipCount[second] = 1
		(&turn4{commander: c}).orderWarships(f)
		if goal := goalOf(f); goal != stays && goal != toFleet(engine.FleetID(0, 0)) {
			t.Fatalf("goes to %v", goal)
		}
		return goalOf(f) != stays
	})
}

// TestTooManyWarfleets: a planet builds no more escorts and warships when there are very many fleets of them.
func TestTooManyWarfleets(t *testing.T) {
	c := rich(t, 4)
	c.selectPlanet(0)
	c.openQueue()
	tt := &turn4{commander: c, escort: slot4Escort, generation: 0, guard: noDesign, freighter: noDesign, smallWarfleets: 121, warfleets: 251}
	tt.buildAt(&c.Planets[0])
	if tt.escort != noDesign || tt.generation != noDesign {
		t.Errorf("escort %d, generation %d", tt.escort, tt.generation)
	}
}

// TestLateTurnsKind4 plays a turn after the game that the original was recorded for: mixed fleets are split.
func TestLateTurnsKind4(t *testing.T) {
	for _, turn := range []uint16{90, 450} {
		c := rich(t, 4)
		c.Header.Turn = turn
		c.addDesign(0, slot4Freighter, hullPrivateer, engine.PartsEngines, 0).TurnDesigned = turn - 5
		c.addDesign(0, slot4Minelayer, hullFrigate, engine.PartsMineLayers, 0).TurnDesigned = turn - 5
		for _, slot := range []int{slot4Freighter, slot4Minelayer} {
			c.design(slot).TotalRemaining = 1
		}
		c.addFleet(0, 0, 0, 1, 0, 1)
		le.PutUint16(c.memory, emptyMemory)
		c.playKind4()
		n := slices.IndexFunc(c.Fleets, func(f *engine.Fleet) bool { return f.Ships(slot4Minelayer) > 0 })
		if len(c.Fleets) != 2 || n < 0 || c.Fleets[n].ShipCount[slot4Freighter] != 0 {
			t.Errorf("turn %d: %d fleets", turn, len(c.Fleets))
		}
		if !c.colonizeStatesNote || le.Uint16(c.memory) != uint16(c.needsTable()) {
			t.Errorf("turn %d: the notes are not begun", turn)
		}
	}
}

// TestKeepOldDesigns: a free slot keeps what the player before had there, a used one does not.
func TestKeepOldDesigns(t *testing.T) {
	s := new(Session)
	s.designs[3] = engine.ShipDesign{Hull: hullCruiser, TurnDesigned: 9, SeenByPlayers: 5}
	s.designs[4] = s.designs[3]
	var table [shipDesigns]engine.ShipDesign
	table[3].Flags = engine.DesignFree
	table[4] = engine.ShipDesign{Hull: hullFrigate}
	s.keepOldDesigns(&table)
	if want := (engine.ShipDesign{Hull: hullCruiser, TurnDesigned: 9, Flags: engine.DesignFree}); !reflect.DeepEqual(table[3], want) || table[4].Hull != hullFrigate {
		t.Errorf("%+v", table[3:5])
	}
}
