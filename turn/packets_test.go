package turn

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// smallYear has made-up tables and planets 100 light years apart. Players 0 and 1 have people on the first two.
func smallYear(planets int) *year {
	g := smallGame()
	g.Header.PlanetCount = uint16(planets)
	g.Data.Rules.ResearchLevelCosts = make([]uint32, 27)
	for n := range uint16(planets) {
		g.Planets = append(g.Planets, engine.Planet{ID: n, Owner: engine.None})
		g.Positions = append(g.Positions, engine.Point{X: 1100 + 100*n, Y: 1100})
	}
	immune := [3]int8{-1, -1, -1}
	for n := range uint16(3) {
		p := &g.Players[n]
		p.EnvCenter, p.EnvLow, p.EnvHigh = immune, immune, immune
		p.Attrs[engine.RaceAttrColonistsPerResource] = 10
	}
	for n := range uint16(2) {
		g.Planets[n].Owner = n
		g.Planets[n].SurfaceCargo[engine.CargoColonists] = 50000
	}
	return newYear(g, &files.Tables{Data: g.Data, Seeds: make([]int16, 128), MessageValues: slices.Repeat([]int{7}, 400)}, Options{})
}

// giveDriver gives a planet a starbase with a mass driver.
func giveDriver(y *year, p *engine.Planet, warp uint8) {
	p.Flags |= engine.PlanetHasStarbase
	d := &y.StarbaseDesigns[p.Owner][0]
	d.SlotCount, d.Slots[0] = 1, engine.DesignSlot{Category: engine.PartsOrbital, Item: warp + 2, Count: 1}
}

func TestPacketArrival(t *testing.T) {
	const partlyCaught, caught, hurt = 214, 213, 216
	for _, c := range []struct {
		driver             uint8
		landed, dead       uint32
		message, wantCount uint16
	}{
		{0, 111, 50000 * 625 / 1000, hurt, 1},
		{7, 546, 50000 * 318 / 1000, partlyCaught, 1},
		{10, 1000, 0, caught, 1},
	} {
		y := smallYear(2)
		p := &y.Planets[0]
		if c.driver != 0 {
			giveDriver(y, p, c.driver)
		}
		m := y.CreateMapObject(1, engine.KindPacket)
		m.X, m.Y = 1150, 1100
		*m.PacketTarget() = (10 - engine.TargetWarpBase) << engine.TargetWarpShift
		m.SetMineral(0, 1000)
		y.moveMapObjects(false)
		if dead := 50000 - p.SurfaceCargo[engine.CargoColonists]; p.SurfaceCargo[0] != c.landed || dead != c.dead {
			t.Errorf("driver %d: %d kT land, %d die, want %d and %d", c.driver, p.SurfaceCargo[0], dead, c.landed, c.dead)
		}
		if len(y.MapObjects) != 0 || len(y.messages) != 1 || y.messages[0].ID != c.message {
			t.Errorf("driver %d: %d objects, messages %v, want %d", c.driver, len(y.MapObjects), y.messages, c.message)
		}
	}
}

func TestPacketTargetIsPlainID(t *testing.T) {
	const noTarget = 210
	y := smallYear(2)
	from, to := &y.Planets[1], &y.Planets[0]
	giveDriver(y, from, 10)
	if y.deliverPacket(from, engine.ProdPacketIronium, 1) || y.messages[0].ID != noTarget {
		t.Errorf("a packet without a target: %v", y.messages)
	}
	from.DriverTarget = engine.PackDriverTarget(to.ID, 10)
	if !y.deliverPacket(from, engine.ProdPacketIronium, 1) {
		t.Fatal("no packet")
	}
	if target := *y.MapObjects[0].PacketTarget() & engine.TargetPlanetMask; target != 0 {
		t.Errorf("target %d", target)
	}
	y.moveMapObjects(true)
	if x := y.MapObjects[0].X; x != 1150 {
		t.Errorf("the packet is at %d after half a year, want 1150", x)
	}
	y.moveMapObjects(false)
	if len(y.MapObjects) != 0 || to.SurfaceCargo[0] != 11 || from.SurfaceCargo[0] != 0 {
		t.Errorf("%d kT landed, %d back home, want 11 and 0", to.SurfaceCargo[0], from.SurfaceCargo[0])
	}
}

func TestWormholeOnFleet(t *testing.T) {
	y := smallYear(2)
	m := y.CreateMapObject(0, engine.KindWormhole)
	m.X, m.Y = 1200, 1200
	if got := y.placeCrowding(m); got != 0 {
		t.Errorf("free place: %d", got)
	}
	addFleet(y.Game, 0, 0, 1) // also at 1200, 1200
	if got := y.placeCrowding(m); got != 15 {
		t.Errorf("on a fleet: %d, want 15", got)
	}
}

func TestEventsOffDrawNothing(t *testing.T) {
	y := smallYear(2)
	for n := range y.Planets {
		y.Planets[n].Owner = engine.None
	}
	y.Header.Flags80 = engine.GameNoRandomEvents
	before := y.Random
	y.runPlanetProduction()
	if y.Random != before {
		t.Error("draws without random events")
	}
	y.Header.Flags80 = 0
	y.runPlanetProduction()
	if y.Random == before {
		t.Error("no draws with random events")
	}
}

// TestNoRoomForTrader: a trader that finds no room in the table does not come, and nobody hears of it.
func TestNoRoomForTrader(t *testing.T) {
	y := smallYear(2)
	y.Header.Turn = 71
	for len(y.MapObjects) < engine.MaxMapObjects {
		y.MapObjects = append(y.MapObjects, &engine.MapObject{})
	}
	for range 10 { // one in two would come
		y.sendMysteryTrader()
	}
	if len(y.MapObjects) != engine.MaxMapObjects || len(y.messages) != 0 {
		t.Errorf("%d objects, messages %v", len(y.MapObjects), y.messages)
	}
}

// TestSalvageWithoutRoom: a heap holds 30000 kT; when the table has no room for another one the rest is lost.
func TestSalvageWithoutRoom(t *testing.T) {
	y := smallYear(2)
	for len(y.MapObjects) < engine.MaxMapObjects-1 {
		y.MapObjects = append(y.MapObjects, &engine.MapObject{})
	}
	var heap *engine.MapObject
	addSalvage(y.Game, &heap, [engine.Minerals]int32{40000, 0, 0}, 0, 1234, 1234)
	if last := y.MapObjects[len(y.MapObjects)-1]; len(y.MapObjects) != engine.MaxMapObjects || last.Kind() != engine.KindPacket || last.Mineral(0) != 30000 {
		t.Errorf("%d objects, the last %+v", len(y.MapObjects), last)
	}
}

func TestTorpedoesThatCannotHit(t *testing.T) {
	f := &fight{battles: &battles{g: smallGame()}}
	before := f.g.Random
	if hits := f.torpedoHits(0, nil, 50, 0) + f.torpedoHits(5, nil, 0, 0); hits != 0 || f.g.Random != before {
		t.Errorf("%d hits", hits)
	}
}
