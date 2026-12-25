package engine

import (
	"reflect"
	"testing"
)

// width is the size of a field in the original; links (lists, texts, the next fleet) are far pointers of 4 bytes.
func width(t reflect.Type) int {
	switch t.Kind() {
	case reflect.Struct:
		sum := 0
		for i := range t.NumField() {
			sum += width(t.Field(i).Type)
		}
		return sum
	case reflect.Array:
		return t.Len() * width(t.Elem())
	case reflect.Slice, reflect.Pointer, reflect.String:
		return 4
	}
	return int(t.Size())
}

func TestRecordSizes(t *testing.T) {
	for _, c := range []struct {
		record any
		size   int
	}{
		{GameHeader{}, 64}, {Player{}, 192}, {Planet{}, 56}, {ProdItem(0), 4}, {Fleet{}, 124 - 2 /* waypoint_count is len(Waypoints) */},
		{Waypoint{}, 18}, {ShipDesign{}, 141}, {MapObject{}, 18}, {BattlePlan{}, 36}, {ScoreRecord{}, 24},
		{ZipPreset{}, 40}, {DesignSlot{}, 4}, {Landing{}, 12}, {ForeignTransfer{}, 25}, {FreightHub{}, 20},
		{BattleRecord{}, 14}, {BattleToken{}, 29}, {BattleStep{}, 6}, {BattleHit{}, 8}, {Comment{}, 12},
	} {
		if got := width(reflect.TypeOf(c.record)); got != c.size {
			t.Errorf("%T has %d bytes, want %d", c.record, got, c.size)
		}
	}
}

func TestPackedFields(t *testing.T) {
	p := Planet{Installations: 0xffffffff, Installations2: 0xffffffff}
	p.SetColonistHundredths(99)
	p.SetMines(1000)
	p.SetFactories(2000)
	p.SetDefenses(100)
	p.SetScanner(5)
	if p.ColonistHundredths() != 99 || p.Mines() != 1000 || p.Factories() != 2000 || p.Defenses() != 100 || p.Scanner() != 5 {
		t.Errorf("planet %+v", p)
	}
	if p.Installations != 99|1000<<8|2000<<20 || p.Installations2 != 0xfffe0000|5<<12|100 {
		t.Errorf("installations %#x %#x", p.Installations, p.Installations2)
	}
	w := Waypoint{Flags: 0xffff}
	w.SetTask(TaskPatrol)
	w.SetWarp(9)
	if w.Task() != TaskPatrol || w.Warp() != 9 || w.Flags != 0xff97 {
		t.Errorf("waypoint flags %#x", w.Flags)
	}
	var m MapObject
	m.SetMineCount(-70000)
	m.SetMineType(MineSpeedTrap)
	m.SetDetonating(1)
	if m.MineCount() != -70000 || m.MineType() != MineSpeedTrap || m.Detonating() != 1 || m.Data[3] != 0x102 {
		t.Errorf("minefield %+v", m)
	}
	m.SetMineral(CargoGermanium, -3)
	if m.Mineral(CargoGermanium) != -3 || m.Data[3] != 0xfffd {
		t.Errorf("packet %+v", m)
	}
	pl := Player{FleetAndSBCounts: 0x3000, StatusFlags: 0xb2 | 0x0c, RecordFlags: 0x2f}
	pl.AddFleets(-1)
	pl.AddStarbaseDesigns(-1)
	if pl.FleetCount() != 0xfff || pl.StarbaseDesignCount() != 2 {
		t.Errorf("counts %#x", pl.FleetAndSBCounts)
	}
	if !pl.IsComputer() || pl.AIKind() != 5 || pl.AILevel() != 7 || pl.Picture() != 5 {
		t.Errorf("status of the player: kind %d, level %d, picture %d", pl.AIKind(), pl.AILevel(), pl.Picture())
	}
}

func TestInvariantsCatchUnsortedFleets(t *testing.T) {
	valid := func() *Game {
		g := &Game{Fleets: fleets(0, 1), MapObjects: []*MapObject{{IDKind: 1}, {IDKind: 2}}, Planets: []Planet{{ID: 1}, {ID: 2}}}
		g.Fleets[1].ShipCount[3] = 5
		g.ShipDesigns[0][3].TotalRemaining = 5
		g.Players[0].FleetAndSBCounts = 2
		return g
	}
	if err := valid().CheckInvariants(); err != nil {
		t.Fatal(err)
	}
	for name, damage := range map[string]func(*Game){
		"unsorted fleets":  func(g *Game) { g.Fleets[0], g.Fleets[1] = g.Fleets[1], g.Fleets[0] },
		"equal fleets":     func(g *Game) { g.Fleets[1].ID = 0 },
		"wrong owner":      func(g *Game) { g.Fleets[1].Owner = 1 },
		"fleet count":      func(g *Game) { g.Players[0].AddFleets(1) },
		"ships":            func(g *Game) { g.Fleets[0].ShipCount[3]++ },
		"cargo":            func(g *Game) { g.Fleets[0].Cargo[1] = 0xffffffff },
		"fuel":             func(g *Game) { g.Fleets[0].Fuel = 0xffffffff },
		"surface":          func(g *Game) { g.Planets[0].SurfaceCargo[3] = 0xffffffff },
		"unsorted planets": func(g *Game) { g.Planets[0].ID = 2 },
		"unsorted objects": func(g *Game) { g.MapObjects[0].IDKind = 2 },
	} {
		g := valid()
		damage(g)
		if g.CheckInvariants() == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
