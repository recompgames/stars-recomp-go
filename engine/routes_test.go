package engine

import (
	"os"
	"testing"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

// routeGame has the tables of the original, or skips the test: a fleet of one ship at planet 0, and three more
// planets of player 0 in a row 50 light years apart. All planets are at their best for everybody.
func routeGame(t *testing.T) (*Game, *Fleet) {
	t.Helper()
	program := os.Getenv("STARS_EXE")
	if program == "" {
		t.Skip("STARS_EXE is not set")
	}
	exe, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	g := &Game{Data: data}
	g.Header.PlayerCount, g.Header.PlanetCount = 2, 4
	for n := range uint16(4) {
		g.Planets = append(g.Planets, Planet{ID: n, Owner: 0})
		g.Positions = append(g.Positions, Point{1000 + 50*n, 1000})
	}
	immune := [3]int8{-1, -1, -1}
	for n := range 2 {
		g.Players[n].EnvCenter, g.Players[n].EnvLow, g.Players[n].EnvHigh = immune, immune, immune
		for slot := range g.StarbaseDesigns[n] {
			g.StarbaseDesigns[n][slot] = ShipDesign{Hull: FirstStarbaseHull + 2, SlotCount: 1, Flags: DesignFree}
		}
	}
	d := &g.ShipDesigns[0][0]
	*d = ShipDesign{Hull: 4, SlotCount: 1, Version: CurrentRecordVersion}
	d.Slots[0] = DesignSlot{PartsEngines, 5, 1}
	g.RecomputeDesignStats(d, 0)
	f := &Fleet{ID: 0, PlanetID: 0, X: 1000, Y: 1000}
	f.ShipCount[0] = 1
	f.Waypoints = []Waypoint{{X: 1000, Y: 1000, Flags: WaypointPlanet}}
	g.Fleets = []*Fleet{f}
	return g, f
}

func toPlanet(g *Game, id, warp uint16) Waypoint {
	return Waypoint{X: g.Positions[id].X, Y: g.Positions[id].Y, TargetID: id, Flags: WaypointPlanet | warp<<WaypointWarpShift}
}

func TestWormholeInstability(t *testing.T) {
	for state, want := range map[uint16]int16{0: 0, 3: 1, 3 | 15<<2: 4, 60 << 2: 6} {
		m := &MapObject{}
		*m.WormholeState() = state
		if got := m.WormholeInstability(); got != want {
			t.Errorf("state %#x: %d, want %d", state, got, want)
		}
	}
}

func TestPlanetPercentAndValue(t *testing.T) {
	g, _ := routeGame(t)
	p := &g.Planets[1]
	if got := g.PlanetValueFor(p, 0); got != 100 {
		t.Errorf("value %d for a race that lives anywhere", got)
	}
	capacity := uint32(g.PlanetCapacity(1, 0))
	p.SurfaceCargo[CargoColonists] = capacity / 4
	if got := g.PlanetCapacityPercent(p, 0); got != 25 {
		t.Errorf("%d percent, want 25", got)
	}
	p.SurfaceCargo[CargoColonists] = capacity * 20
	if got := g.PlanetCapacityPercent(p, 0); got != 999 {
		t.Errorf("%d percent, want 999", got)
	}
	// Terraforming makes a planet better, never worse.
	race := &g.Players[0]
	race.EnvCenter, race.EnvLow, race.EnvHigh = [3]int8{50, 50, 50}, [3]int8{30, 30, 30}, [3]int8{70, 70, 70}
	race.TechLevels = [TechFields]int8{26, 26, 26, 26, 26, 26}
	p.EnvCurrent, p.EnvOriginal = [3]uint8{40, 60, 50}, [3]uint8{40, 60, 50}
	now, then := PlanetValue(p, race), g.PlanetValueFor(p, 0)
	if then <= now || p.EnvCurrent != [3]uint8{40, 60, 50} {
		t.Errorf("value %d now, %d terraformed, environment %v", now, then, p.EnvCurrent)
	}
}

func TestRouteFuel(t *testing.T) {
	g, f := routeGame(t)
	f.Waypoints = append(f.Waypoints, toPlanet(g, 1, 8), toPlanet(g, 2, 8))
	one, _ := g.FuelNeeded(f, 0, 8, DistanceOfLeg)
	if got := g.RouteFuel(f, 1, 0); got != one || one <= 0 { // 50 light years are one year at warp 8
		t.Errorf("one leg takes %d, want %d", got, one)
	}
	if got := g.RouteFuel(f, 2, 0); got != 2*one {
		t.Errorf("two legs take %d, want %d", got, 2*one)
	}
	g.Planets[1].Flags |= PlanetHasStarbase
	if got := g.RouteFuel(f, 2, 0); got != one {
		t.Errorf("with a dock on the way %d, want %d", got, one)
	}
	f.Waypoints[1].SetWarp(6) // two years
	if got, whole := g.RouteFuel(f, 1, 0), func() int32 { n, _ := g.FuelNeeded(f, 0, 6, DistanceOfLeg); return n }(); got < whole {
		t.Errorf("two years take %d, less than the whole way, %d", got, whole)
	}
	f.Waypoints[1].SetWarp(0)
	if got := g.RouteFuel(f, 1, 0); got != 0 {
		t.Errorf("a leg without warp takes %d", got)
	}
}

func TestOptimalWarp(t *testing.T) {
	g, f := routeGame(t)
	f.Waypoints = append(f.Waypoints, toPlanet(g, 3, 4)) // 150 light years
	f.Fuel = 1000000
	if got := g.OptimalWarp(f, 1, f, 0, false); got != 9 && got != g.BestWarp(f, false) {
		t.Errorf("with fuel for everything warp %d", got)
	}
	fast := g.OptimalWarp(f, 1, f, 0, true)
	if best := g.BestWarp(f, true); fast < best-1 {
		t.Errorf("computer player: warp %d, best %d", fast, best)
	}
	if f.Waypoints[1].Warp() != 4 {
		t.Error("the warp of the waypoint changed")
	}
	// A short way: no faster than it needs for one year.
	f.Waypoints[1] = toPlanet(g, 1, 4)
	f.Waypoints[1].X = 1010
	if got := g.OptimalWarp(f, 1, f, 0, true); got != 4 {
		t.Errorf("10 light years: warp %d, want 4", got)
	}
	f.Waypoints[1].X = 1002
	if got := g.OptimalWarp(f, 1, f, 0, true); got != 2 {
		t.Errorf("2 light years: warp %d, want 2", got)
	}
	if got := g.OptimalWarp(f, 0, f, 0, true); got != g.BestWarp(f, false) {
		t.Errorf("waypoint 0: warp %d", got)
	}
	// Without fuel into foreign space no faster than the engines like.
	f.Waypoints[1] = toPlanet(g, 3, 4)
	g.Planets[3].Owner, f.Fuel = 1, 0
	if got := g.OptimalWarp(f, 1, f, 0, false); got > g.BestWarp(f, false) {
		t.Errorf("without fuel warp %d", got)
	}
}

func TestCheckJump(t *testing.T) {
	g, f := routeGame(t)
	d := &g.StarbaseDesigns[0][0]
	d.Flags, d.Slots[0] = 0, DesignSlot{PartsOrbital, 0, 1} // a stargate for 100 kT and 250 light years
	for _, n := range []int{0, 1} {
		g.Planets[n].Flags |= PlanetHasStarbase
	}
	from, to := g.Positions[0], g.Positions[1]
	check := func(name string, from, to Point, want Jump) {
		t.Helper()
		if got := g.CheckJump(f, from, to); got != want {
			t.Errorf("%s: %d, want %d", name, got, want)
		}
	}
	check("between two gates", from, to, JumpPossible)
	f.Cargo[0] = 1
	check("with cargo", from, to, JumpPossible|JumpUnload)
	f.Cargo[0] = 0
	check("no gate there", from, g.Positions[2], JumpNever)
	check("no gate here", g.Positions[2], to, JumpNever)
	check("into space", from, Point{1500, 1500}, JumpNever)
	g.ShipDesigns[0][0].Mass = 200
	check("too heavy", from, to, JumpPossible|JumpDanger)
	g.ShipDesigns[0][0].Mass = 30000
	check("much too heavy", from, to, JumpNever)
	g.ShipDesigns[0][0].Mass = 10
	g.Planets[3].Owner = 1
	check("to somebody else", from, g.Positions[3], JumpUnknown)
	check("from somebody else", g.Positions[3], to, JumpUnknown)
	g.Planets[2].Flags |= PlanetHasStarbase
	f.Waypoints = append(f.Waypoints, toPlanet(g, 2, 4)) // 100 light years are more than a year at any warp
	if got := g.OptimalWarp(f, 1, f, 0, true); got != WarpStargate {
		t.Errorf("warp %d, want a jump", got)
	}
}
