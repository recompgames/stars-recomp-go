package engine

import "testing"

func TestFleetID(t *testing.T) {
	if got := FleetID(1, 4); got != 516 {
		t.Errorf("fleet id %d", got)
	}
}

func TestMapObjectID(t *testing.T) {
	if got := MapObjectID(KindPacket, 3, 2); got != 9730 {
		t.Errorf("packet id %d", got)
	}
	if got := MapObjectID(KindWormhole, 0, 0); got != 16384 {
		t.Errorf("wormhole id %d", got)
	}
}

func TestProdItem(t *testing.T) {
	item := PackProdItem(ProdFactory, 10, ProdClassPlanet)
	if item != 138250 || item.Quantity() != 10 || item.Item() != ProdFactory || item.Class() != ProdClassPlanet {
		t.Errorf("ten factories are %d", item)
	}
	if paid := item.WithPercent(99).WithQuantity(3); paid.Percent() != 99 || paid.Quantity() != 3 || paid.Item() != ProdFactory || paid.Class() != ProdClassPlanet {
		t.Errorf("changed entry %#x", uint32(paid))
	}
	if got := PackDriverTarget(41, 9); got != 5162 {
		t.Errorf("driver target %d", got)
	}
}

func TestScoreCount(t *testing.T) {
	if packed := PackScoreCount(100001); packed != 22634 || UnpackScoreCount(packed) != 100000 {
		t.Errorf("packed %d, read back %d", packed, UnpackScoreCount(packed))
	}
	if got := PackScoreCount(8191); got != 8191 {
		t.Errorf("8191 is packed as %d", got)
	}
}

func fleets(ids ...uint16) []*Fleet {
	var list []*Fleet
	for _, id := range ids {
		list = append(list, &Fleet{ID: id, Owner: id >> 9})
	}
	return list
}

func TestCreateFleetTakesLowestFreeNumber(t *testing.T) {
	g := Game{Positions: []Point{{}, {1010, 1020}}}
	g.Fleets = fleets(FleetID(0, 0), FleetID(1, 0), FleetID(1, 1), FleetID(1, 3), FleetID(2, 0))
	g.Players[0].FleetAndSBCounts = 1
	g.Players[1].FleetAndSBCounts = 3 | 2<<12
	g.Players[2].FleetAndSBCounts = 1
	f := g.CreateFleet(1, 1)
	if f.Number() != 2 || g.Fleets[3] != f || len(g.Fleets) != 6 {
		t.Errorf("number %d, table %v", f.Number(), g.Fleets)
	}
	if g.Players[1].FleetCount() != 4 || g.Players[1].StarbaseDesignCount() != 2 {
		t.Errorf("counts %#x", g.Players[1].FleetAndSBCounts)
	}
	if f.X != 1010 || f.Y != 1020 || f.Version != 7 || len(f.Waypoints) != 1 || f.Waypoints[0] != (Waypoint{X: 1010, Y: 1020, TargetID: 1, Flags: 0x1100}) {
		t.Errorf("fleet %+v", f)
	}
	if last := g.CreateFleet(3, None); g.Fleets[6] != last || last.Waypoints[0].Flags != 0x1400 || last.Waypoints[0].TargetID != None {
		t.Errorf("fleet in space %+v", last)
	}
	if err := g.CheckInvariants(); err != nil {
		t.Error(err)
	}
	if g.FleetByID(f.ID|0xe000) != f || g.FleetByID(FleetID(1, 9)) != nil {
		t.Error("FleetByID is wrong")
	}
}

func TestCreateMapObjectLimit(t *testing.T) {
	var g Game
	for range MaxMapObjects {
		g.MapObjects = append(g.MapObjects, &MapObject{})
	}
	if g.CreateMapObject(0, KindTrader) != nil {
		t.Error("an object beyond 4050")
	}

	g = Game{}
	trader := g.CreateMapObject(0, KindTrader)
	for n := range uint16(511) {
		if m := g.CreateMapObject(2, KindPacket); m == nil || m.Serial() != n || m.Owner() != 2 || m.Kind() != KindPacket {
			t.Fatalf("packet %d is %+v", n, m)
		}
	}
	if m := g.CreateMapObject(2, KindPacket); m != nil {
		t.Errorf("a packet with number %d", m.Serial())
	}
	if g.MapObjects[511] != trader || g.MapObjectByID(trader.IDKind) != trader || g.MapObjectByID(1) != nil {
		t.Error("the trader is not at the end")
	}
	// QUIRK: at the end of the table number 511 is given once
	for range 511 {
		g.CreateMapObject(3, KindTrader)
	}
	if m := g.CreateMapObject(3, KindTrader); m == nil || m.Serial() != 511 {
		t.Errorf("at the end of the table: %+v", m)
	}
	if m := g.CreateMapObject(3, KindTrader); m != nil {
		t.Errorf("after number 511: %+v", m)
	}
	if err := g.CheckInvariants(); err != nil {
		t.Error(err)
	}
}

func TestPlanetByID(t *testing.T) {
	g := Game{Header: GameHeader{PlanetCount: 9}}
	for _, id := range []uint16{1, 4, 5, 8} {
		g.Planets = append(g.Planets, Planet{ID: id})
	}
	for id := range uint16(12) {
		known := id == 1 || id == 4 || id == 5 || id == 8
		if p := g.PlanetByID(id); (p != nil) != known || p != nil && p.ID != id {
			t.Errorf("planet %d: %v", id, p)
		}
	}
	if g.PlanetByID(None) != nil {
		t.Error("planet none exists")
	}
}
