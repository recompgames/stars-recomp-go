package engine

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

// changesGame has a planet at the place of its fleets: two of player 0, one of player 1, and one elsewhere.
func changesGame() *Game {
	g := &Game{Data: &gamedata.Data{}, Positions: []Point{{X: 1000, Y: 1000}, {X: 1100, Y: 1100}}}
	g.Data.Hulls.Ships = []gamedata.Hull{{Hold: 100, Fuel: 300}}
	g.Header.PlayerCount, g.Header.PlanetCount = 2, 2
	g.Planets = []Planet{{ID: 0, Owner: 0}, {ID: 1, Owner: 1}}
	for _, at := range [][2]uint16{{0, 0}, {0, 0}, {0, 1}, {1, 0}} {
		f := g.CreateFleet(at[0], at[1])
		f.ShipCount[0], f.Cargo, f.Fuel = 10, [4]uint32{100, 100, 100, 100}, 1000
	}
	return g
}

func TestChangeCargo(t *testing.T) {
	g := changesGame()
	f := g.Fleets[0]
	for _, c := range []struct {
		kind         int
		change, want int32
	}{{0, 50, 50}, {0, -500, -150}, {1, 900, 700}, {CargoColonists, 1, 0}, {CargoFuel, 5000, 2000}, {CargoFuel, -3001, -3000}} {
		if got := g.ChangeCargo(f, c.kind, c.change); got != c.want {
			t.Errorf("fleet, cargo %d by %d: %d, want %d", c.kind, c.change, got, c.want)
		}
	}
	if f.Cargo != [4]uint32{0, 800, 100, 100} || f.Fuel != 0 {
		t.Errorf("cargo %v, fuel %d", f.Cargo, f.Fuel)
	}
	f.Version = 3 // a fleet of another player as the client knows it
	if a, b := g.ChangeCargo(f, CargoColonists, -5), g.ChangeCargo(f, 0, 9000); a != 0 || b != 9000 {
		t.Errorf("fleet that is known in part: %d colonists, %d ironium", a, b)
	}
	p := &g.Planets[0]
	p.SurfaceCargo[2] = 7
	if a, b, c := p.ChangeCargo(2, -9), p.ChangeCargo(CargoFuel, 9), p.ChangeCargo(3, 50000); a != -7 || b != 0 || c != 50000 || p.SurfaceCargo != [4]uint32{3: 50000} {
		t.Errorf("planet: %d, %d, %d, %v", a, b, c, p.SurfaceCargo)
	}
	m := &MapObject{IDKind: MapObjectID(KindPacket, 0, 0), Data: [5]uint16{0, 50, 60, 70, 20}}
	if a, b, c := m.ChangeCargo(0, 30), m.ChangeCargo(1, -90), m.ChangeCargo(CargoColonists, 1); a != 20 || b != -60 || c != 0 || m.Data != [5]uint16{0, 70, 0, 70, 20} {
		t.Errorf("packet: %d, %d, %d, %v", a, b, c, m.Data)
	}
}

func TestDuplicateFleet(t *testing.T) {
	g := changesGame()
	from := g.Fleets[2]
	from.PlanetID, from.X, from.Y, from.Flags, from.BattlePlan = None, 1500, 1600, FleetRepeatsOrders, 2
	f := g.DuplicateFleet(from)
	if f.ID != 3 || f.X != 1500 || f.Y != 1600 || f.Flags != FleetRepeatsOrders || f.BattlePlan != 2 || f.ShipCount[0] != 0 || !slices.Equal(f.Waypoints, from.Waypoints) {
		t.Errorf("%+v", f)
	}
	if f.Waypoints[0].X = 1; from.Waypoints[0].X == 1 {
		t.Error("both fleets share their waypoints")
	}
}

func TestDeleteFleet(t *testing.T) {
	follow := func(g *Game) *Waypoint {
		w := &g.Fleets[2].Waypoints[0]
		w.Flags, w.TargetID = WaypointFleet|5<<WaypointWarpShift, 0
		return w
	}
	check := func(name string, g *Game, w *Waypoint, kind, target uint16) {
		t.Helper()
		if w.Flags != kind|5<<WaypointWarpShift || w.TargetID != target || g.FleetByID(0) != nil || g.Players[0].FleetCount() != 2 {
			t.Errorf("%s: waypoint %+v, %d fleets", name, *w, g.Players[0].FleetCount())
		}
	}
	g := changesGame()
	w := follow(g)
	g.DeleteFleet(g.Fleets[0], 1)
	check("to a fleet of player 1", g, w, WaypointFleet, FleetID(1, 0))

	g = changesGame()
	w = follow(g)
	g.DeleteFleet(g.Fleets[0], 0)
	check("to a fleet of player 0", g, w, WaypointFleet, 1)
	g.DeleteFleet(&Fleet{}, 0)
	if len(g.Fleets) != 3 {
		t.Error("a fleet that is not in the game was deleted")
	}

	g = changesGame()
	w = follow(g)
	g.Fleets[1].X, g.Fleets[3].X = 1, 1
	g.DeleteFleet(g.Fleets[0], 0)
	check("to the planet", g, w, WaypointPlanet, 0)

	g = changesGame()
	w = follow(g)
	g.Fleets[0].X = 5
	g.DeleteFleet(g.Fleets[0], 0)
	check("to the place", g, w, WaypointSpace, 0) // the number of the waypoint
}

func TestMergeFleets(t *testing.T) {
	g := changesGame()
	a, b := g.Fleets[0], g.Fleets[1]
	a.Damage[0] = 100<<FleetDamageShift | 50 // 5 of 10 ships
	b.Damage[0] = 40<<FleetDamageShift | 1   // at least 1 ship
	b.ShipCount[1], b.Damage[1] = 32000, 0
	a.ShipCount[1] = 1000
	if !g.MergeFleets(a, []uint16{0, 1, 9}, 0) || g.FleetByID(1) != nil {
		t.Fatal("not merged")
	}
	// 6 of 20 ships with (5*100+40)/6 each
	if a.ShipCount[0] != 20 || a.Damage[0] != 90<<FleetDamageShift|30 || a.ShipCount[1] != 32766 || a.Cargo[2] != 200 || a.Fuel != 2000 {
		t.Errorf("%+v", a)
	}
	if g.MergeFleets(a, []uint16{0}, 0) {
		t.Error("merged with itself")
	}
	g = changesGame()
	a, b = g.Fleets[0], g.Fleets[1]
	a.ShipCount[0], b.ShipCount[0], a.Damage[0] = 1, 2, 100<<FleetDamageShift|100
	if g.MergeFleets(a, []uint16{0, 1}, 0); a.Damage[0] != 100<<FleetDamageShift|34 { // (1*100 + 3-1) / 3
		t.Errorf("one of three ships is damaged: %#x", a.Damage[0])
	}
}

func TestRemoveDesign(t *testing.T) {
	const start = StarbaseDesignBase
	g := changesGame()
	g.Fleets[1].ShipCount[1] = 10
	entry := func(item uint16) ProdItem { return PackProdItem(item, 1, ProdClassShip).WithPercent(20) }
	mixed := PackProdItem(ProdPacketMixed, 1, ProdClassPlanet)
	mine := PackProdItem(ProdMine, 1, ProdClassPlanet)
	g.Planets[0].Queue = []ProdItem{entry(0)}
	g.Planets[1].Queue = []ProdItem{entry(0)}
	g.RemoveDesign(0, 0)
	// The fleet with other ships keeps their half of the cargo.
	if f := g.FleetByID(1); g.FleetByID(0) != nil || f == nil || f.ShipCount != [ShipDesignsPerPlayer]uint16{1: 10} || f.Cargo != [4]uint32{50, 50, 50, 50} || f.Fuel != 500 {
		t.Errorf("fleets %+v", f)
	}
	if g.Planets[0].Queue != nil || len(g.Planets[1].Queue) != 1 || g.FleetByID(FleetID(1, 0)) == nil {
		t.Errorf("queues %v, %v", g.Planets[0].Queue, g.Planets[1].Queue)
	}

	p := &g.Planets[0]
	p.Flags, p.StarbaseLow, p.Queue = PlanetHasStarbase, 2, []ProdItem{entry(3), entry(start + 1), mixed, mine, entry(start + 2)}
	g.RemoveDesign(start+1, 0) // not the one that is there
	if want := []ProdItem{entry(3), mixed, mine, entry(start + 2)}; !p.HasStarbase() || !slices.Equal(p.Queue, want) {
		t.Errorf("another starbase: %x", p.Queue)
	}
	p.Queue = append(p.Queue, entry(start+3))
	g.RemoveDesign(start+2, 0)
	if want := []ProdItem{mine, entry(start + 3).WithPercent(0)}; p.HasStarbase() || !slices.Equal(p.Queue, want) {
		t.Errorf("starbase: %v, %x, want %x", p.HasStarbase(), p.Queue, want)
	}
}

func TestDeleteBattlePlan(t *testing.T) {
	g := changesGame()
	for n := range uint8(4) {
		g.BattlePlans[0] = append(g.BattlePlans[0], BattlePlan{OwnerAndNumber: n << 4, AttackWho: n})
	}
	g.Fleets[0].BattlePlan, g.Fleets[1].BattlePlan, g.Fleets[2].BattlePlan, g.Fleets[3].BattlePlan = 1, 2, 3, 3
	g.DeleteBattlePlan(2, 0)
	if want := []BattlePlan{{}, {OwnerAndNumber: 1 << 4, AttackWho: 1}, {OwnerAndNumber: 2 << 4, AttackWho: 3}}; !slices.Equal(g.BattlePlans[0], want) {
		t.Errorf("%v", g.BattlePlans[0])
	}
	if have := [4]uint8{g.Fleets[0].BattlePlan, g.Fleets[1].BattlePlan, g.Fleets[2].BattlePlan, g.Fleets[3].BattlePlan}; have != [4]uint8{1, 1, 2, 3} {
		t.Errorf("the fleets have %v", have)
	}
}
