package files

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

const worldTurn = 5

func testUniverse() *engine.Game {
	g := &engine.Game{Header: engine.GameHeader{GameID: 99, PlayerCount: 3, PlanetCount: 6, UniverseSize: 1}}
	g.Header.GameName.Set("Synthetic")
	for n := range 6 {
		g.Positions = append(g.Positions, engine.Point{X: uint16(1010 + 20*n), Y: uint16(1100 + n)})
		g.PlanetNames = append(g.PlanetNames, uint16(900+n))
	}
	return g
}

func testDesign(number int, version uint8, name string) engine.ShipDesign {
	d := engine.ShipDesign{Hull: uint16(number), Picture: uint16(4*number + 1), Version: version, Flags: goesIntoFile | uint8(number)<<engine.DesignNumberShift}
	if version != engine.InfoLevelEverything {
		d.Mass = 321
		d.Name.Set("Hull")
		return d
	}
	d.Strength, d.TurnDesigned, d.TotalBuilt, d.TotalRemaining, d.SlotCount = 77, 3, 70001, 301, 1
	d.Slots[0] = engine.DesignSlot{Category: 1, Item: 4, Count: 2}
	d.Name.Set(name)
	return d
}

// testWorld is a game with something of all that is in the files. For the host it is all known; for player 1 the
// other players' things are known in part.
func testWorld(player int) (*engine.Game, *FileExtras) {
	g, x, host := testUniverse(), &FileExtras{}, player == Nobody
	g.Header.Turn = worldTurn
	for n := range 3 {
		p := &g.Players[n]
		p.PlayerID, p.StatusFlags = uint8(n), engine.PlayerStatusInFile
		p.Name.Set(fmt.Sprint("Race", n))
		p.PluralName.Set(fmt.Sprint("Races", n))
		if host || n == player {
			p.RecordFlags, p.Relations = engine.PlayerRecordLongMask, [16]uint8{1, 0, 2}
			p.TechLevels[2], p.Password = 9, 0x12345678
		}
		version := uint8(engine.InfoLevelEverything)
		if !host && n != player {
			version = wellKnown
		}
		freeDesigns(g.ShipDesigns[n][:])
		freeDesigns(g.StarbaseDesigns[n][:])
		g.ShipDesigns[n][n] = testDesign(n, version, "Scout")
		g.StarbaseDesigns[n][2] = testDesign(engine.StarbaseDesignBase+2, version, "Fort")
		if host || n == player {
			for k := range 2 {
				plan := engine.BattlePlan{OwnerAndNumber: uint8(n | k<<4), Flags: 3, Targets: 0x21, AttackWho: 1}
				plan.Name.Set("Plan")
				g.BattlePlans[n] = append(g.BattlePlans[n], plan)
			}
		}
	}
	level := func(owner uint16) uint8 {
		if host || int(owner) == player {
			return engine.InfoLevelEverything
		}
		return wellKnown + 1
	}
	for n, owner := range []uint16{0, 1, engine.None, 2} {
		p := engine.Planet{ID: uint16(n), Owner: owner, InfoLevel: level(owner), Flags: goesIntoFile, Turn: worldTurn,
			MineralConcentration: [3]uint8{10, 20, 30}, EnvCurrent: [3]uint8{50, 51, 52}, EnvOriginal: [3]uint8{50, 51, 52}}
		if host && owner == engine.None {
			p.Installations2 = noScanner | engine.PlanetHasArtifact
		}
		if owner != engine.None {
			p.PopulationEstimate, p.EnvOriginal[1] = 40, 49
			if p.InfoLevel == engine.InfoLevelEverything {
				p.SurfaceCargo = [4]uint32{5, 700, 90000, 1000}
				p.SetMines(10)
				p.Flags |= engine.PlanetHasStarbase
				p.StarbaseLow, p.DriverTarget, p.RouteTarget = 2, 0x1003, 3
				p.Queue = []engine.ProdItem{0x12345, 0x23456}
			}
		}
		g.Planets = append(g.Planets, p)
	}
	for n := range 3 {
		owner := uint16(n)
		f := &engine.Fleet{ID: engine.FleetID(owner, 0), Owner: owner, Version: level(owner), Flags: goesIntoFile, PlanetID: engine.None, X: 1500, Y: 1400}
		f.ShipCount[n] = 301
		if f.Version < engine.InfoLevelEverything {
			f.Cargo[1], f.Heading, f.LastMove = 70000, [2]uint8{130, 120}, 6
		} else {
			f.Cargo, f.Fuel, f.Damage[n], f.BattlePlan, f.Name = [4]uint32{1, 300, 70000, 4}, 500, 100<<engine.FleetDamageShift|50, 1, "Vanguard"
			f.Waypoints = []engine.Waypoint{{X: 1500, Y: 1400, TargetID: engine.None, Flags: 0x40}, {X: 1010, Y: 1100, Flags: 0x151, Orders: [5]uint16{1, 2, 3, 4, 5}}}
			g.Players[n].AddFleets(1)
		}
		g.Fleets = append(g.Fleets, f)
	}
	for n, kind := range []uint16{engine.KindMinefield, engine.KindPacket, engine.KindWormhole, engine.KindTrader} {
		m := &engine.MapObject{IDKind: engine.MapObjectID(kind, 1, uint16(n)), X: 1200, Y: 1300}
		switch kind {
		case engine.KindPacket:
			*m.PacketTarget() = engine.PacketSeen
		case engine.KindWormhole:
			*m.WormholeState() = engine.WormholeSeen
		case engine.KindTrader:
			*m.TraderMotion() = engine.TraderSeen
		}
		g.MapObjects = append(g.MapObjects, m)
	}
	slicesSortObjects(g.MapObjects)
	if host {
		x.Header, x.Password = NewHeader(KindHost, 99, worldTurn, Nobody, 7, 3, 0), 0xabcdef01
		return g, x
	}
	x.Header = NewHeader(KindTurn, 99, worldTurn, player, 7, 3, 0)
	g.Scores = []engine.ScoreRecord{{}, {IDFlags: 1, Rank: 2, Score: 333}, {}}
	x.Battles = []Battle{testBattle(2, 1), testBattle(80, 200), testBattle(1, 0)}
	for n := range 200 {
		m := Message{ID: uint16(n), Subject: uint16(3 * n)}
		for v := range n % 8 {
			m.Values = append(m.Values, uint16(v*100))
		}
		x.Messages = append(x.Messages, m)
	}
	x.Comments = []Comment{NewComment(0, 2, 5, "Greetings"), {Comment: engine.Comment{From: 2, Length: -4, Text: []byte{'H', 'i', 0, 9}}}}
	return g, x
}

func slicesSortObjects(list []*engine.MapObject) {
	for i := range list {
		for j := i; j > 0 && list[j].IDKind < list[j-1].IDKind; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func testBattle(tokens, hits int) Battle {
	steps := []BattleSteps{{BattleStep: engine.BattleStep{Stack: 1, Square: 0x23, RoundAndMoves: 4, Target: 1}, Hits: make([]engine.BattleHit, hits)}}
	for n := range steps[0].Hits {
		steps[0].Hits[n].Stack = uint8(n)
	}
	for n := range hits {
		steps = append(steps, BattleSteps{BattleStep: engine.BattleStep{Stack: uint8(n)}, Hits: make([]engine.BattleHit, 1)})
	}
	return NewBattle(engine.BattleRecord{ID: 0x501, SideCount: 2, Players: 3, PlanetID: 4, X: 1090, Y: 1104}, make([]engine.BattleToken, tokens), steps)
}

// wantSame compares what was written with what was read.
func wantSame(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n got %+v\nwant %+v", what, got, want)
	}
}

func TestWorldHost(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	g, x := testWorld(Nobody)
	data := WriteHost(g, x, tables)
	got, gx, err := ReadHost(data, universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	wantSame(t, "planets", got.Planets, g.Planets)
	wantSame(t, "designs", got.ShipDesigns[:3], g.ShipDesigns[:3])
	wantSame(t, "starbases", got.StarbaseDesigns[:3], g.StarbaseDesigns[:3])
	wantSame(t, "plans", got.BattlePlans, g.BattlePlans)
	for n, f := range g.Fleets {
		wantSame(t, "fleet", *got.Fleets[n], *f)
	}
	for n, m := range g.MapObjects {
		want := *m
		want.Turn = worldTurn
		wantSame(t, "map object", *got.MapObjects[n], want)
	}
	if gx.Password != x.Password || got.Header.Turn != worldTurn || got.Header.Flags81 != 3<<1 || got.Players[2].DesignCount != 1 || got.Players[2].FleetAndSBCounts != 1<<engine.PlayerStarbaseCountShift|1 {
		t.Errorf("password %x, header %+v, player %+v", gx.Password, got.Header, got.Players[2])
	}
	if !bytes.Equal(WriteHost(got, gx, tables), data) {
		t.Error("another file when written again")
	}
}

func TestWorldTurn(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	g, x := testWorld(1)
	data := WriteTurn(g, x, tables)
	got, gx, err := ReadTurn(data, universe, nil, tables)
	if err != nil {
		t.Fatal(err)
	}
	wantSame(t, "messages", gx.Messages[1:], x.Messages[1:])
	wantSame(t, "battles", gx.Battles, x.Battles)
	wantSame(t, "comments", gx.Comments, x.Comments)
	wantSame(t, "score", got.Scores[1], g.Scores[1])
	wantSame(t, "own fleet", *got.Fleets[1], *g.Fleets[1])
	var found []uint16
	for _, p := range gx.NewPlanets {
		found = append(found, p.Planet.ID)
	}
	wantSame(t, "new planets", found, []uint16{0, 2, 3})
	wantSame(t, "years", gx.Years, 1)
	if gx.Comments[0].String() != "Greetings" || gx.Comments[1].String() != "Hi" {
		t.Errorf("comments %q, %q", gx.Comments[0], gx.Comments[1])
	}
	// The other fleet has the mass of its ships and its cargo.
	if f := got.Fleets[0]; uint32(f.Damage[0])|uint32(f.Damage[1])<<16 != 301*321+70000 || f.Cargo[1] != 70000 {
		t.Errorf("fleet of another player: %+v", *f)
	}
	if !bytes.Equal(WriteTurn(got, gx, tables), data) {
		t.Error("another file when written again")
	}
	games, _, err := ReadTurnYears(data, universe, tables)
	if err != nil || len(games) != 1 {
		t.Errorf("%d years, %v", len(games), err)
	}

	hx := &FileExtras{Header: NewHeader(KindHistory, 99, 200, 1, 7, 0, 0), Notes: bytes.Repeat([]byte{1, 2, 3}, 700), Filter: bytes.Repeat([]byte{5}, filterSize)}
	for _, year := range []uint16{50, 100, 199} {
		KeepScore(&hx.ScoreHistory[2], engine.ScoreRecord{IDFlags: 2, Score: uint32(year)}, year)
	}
	got.Players[0].RecordFlags |= engine.PlayerRecordLongMask
	got.Players[2].RecordFlags |= engine.PlayerRecordLongMask
	history := WriteHistory(got, hx, tables)
	known, kx, err := ReadHistory(history, universe, 1, tables)
	if err != nil {
		t.Fatal(err)
	}
	wantSame(t, "notes", kx.Notes, hx.Notes)
	wantSame(t, "filter", kx.Filter, hx.Filter)
	wantSame(t, "scores", kx.ScoreHistory[2], hx.ScoreHistory[2][1:]) // of the last 100 years
	if len(known.Planets) != 4 || known.Planets[1].Owner != engine.None || known.Planets[3].Owner != 2 || known.ShipDesigns[0][0].Mass != 321 {
		t.Errorf("history: %+v", known.Planets)
	}
	merged, _, err := ReadTurn(data, universe, history, tables)
	if err != nil || len(merged.Planets) != 4 || merged.Players[1].PlanetCount != 1 {
		t.Errorf("with history: %v, %+v", err, merged)
	}
	// A history that is cut off is refused, one with wrong content is no error.
	if _, _, err := ReadTurn(data, universe, history[:40], tables); !errors.Is(err, ErrHistoryCut) {
		t.Errorf("with a cut history: %v", err)
	}
	wrong := bytes.Clone(history)
	wrong[19] ^= 1 << 2 // another type for the first block behind the header
	alone, x, err := ReadTurn(data, universe, wrong, tables)
	if err != nil || !x.BadHistory {
		t.Fatalf("with a bad history: %v", err)
	}
	if err != nil || !reflect.DeepEqual(alone.Planets, got.Planets) {
		t.Errorf("with a bad history: %v", err)
	}
	// A history made without a filter gets an empty one.
	hx.Filter, hx.Notes = nil, nil
	if _, kx, err = ReadHistory(WriteHistory(got, hx, tables), universe, 1, tables); err != nil || !bytes.Equal(kx.Filter, make([]byte, filterSize)) || kx.Notes != nil {
		t.Errorf("history without filter and notes: %v", err)
	}
}

// TestTurnYears: the turn is that of the last year, the tag that of the first, as in the original.
func TestTurnYears(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	g, x := testWorld(1)
	x.Header = NewHeader(KindTurn, 99, worldTurn, 1, 7, 3, FlagHasYears)
	first := WriteTurn(g, x, tables)
	x.Header = NewHeader(KindTurn, 99, worldTurn+1, 1, 8, 6, 0)
	g.Planets[1].SetMines(11)
	data := append(first[:len(first):len(first)], WriteTurn(g, x, tables)...)
	got, gx, err := ReadTurn(data, universe, nil, tables)
	if err != nil {
		t.Fatal(err)
	}
	if got.Header.Turn != worldTurn+1 || got.Header.Flags81>>1&7 != 3 || gx.Header.Tag() != 6 {
		t.Errorf("turn %d, tag %d, tag of the last year %d, want 6, 3, 6", got.Header.Turn, got.Header.Flags81>>1&7, gx.Header.Tag())
	}
	if got.Planets[1].Mines() != 11 || len(gx.Messages) != 2*len(x.Messages) || len(gx.Battles) != 2*len(x.Battles) {
		t.Errorf("%d mines, %d messages, %d battles", got.Planets[1].Mines(), len(gx.Messages), len(gx.Battles))
	}
	games, years, err := ReadTurnYears(data, universe, tables)
	if err != nil || len(games) != 2 {
		t.Fatalf("%d years, %v", len(games), err)
	}
	if again := append(WriteTurn(games[0], years[0], tables), WriteTurn(games[1], years[1], tables)...); !bytes.Equal(again, data) {
		t.Error("another file when the years are written again")
	}
	for name, h := range map[string]Header{
		"another game":   NewHeader(KindTurn, 98, worldTurn+1, 1, 8, 6, 0),
		"another player": NewHeader(KindTurn, 99, worldTurn+1, 2, 8, 6, 0),
	} {
		x.Header = h
		bad := append(first[:len(first):len(first)], WriteTurn(g, x, tables)...)
		_, _, err := ReadTurn(bad, universe, nil, tables)
		wantError(t, name, err, "belongs to another game")
	}
	first[len(first)-3] = 1
	_, _, err = ReadTurn(first, universe, nil, tables)
	wantError(t, "end", err, "no end")
}

// TestFirstTurnTag: in the first turn the tag of the universe file stays.
func TestFirstTurnTag(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	universe.Header.Flags81 = 5 << 1
	g, x := testWorld(Nobody)
	for turn, tag := range []uint8{5, 3} {
		x.Header = NewHeader(KindHost, 99, uint16(turn), Nobody, 7, 3, 0)
		got, _, err := ReadHost(WriteHost(g, x, tables), universe, tables)
		if err != nil || got.Header.Flags81>>1&7 != tag {
			t.Errorf("turn %d: %v, tag %d, want %d", turn, err, got.Header.Flags81>>1&7, tag)
		}
	}
}

func wantError(t *testing.T, name string, err error, text string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Errorf("%s: error %v, want %q", name, err, text)
	}
}

// reader reads one kind of file and only answers with the error.
type reader struct {
	name string
	data []byte
	read func([]byte) error
}

func testReaders(t testing.TB) []reader {
	tables, universe := testTables(), testUniverse()
	host, hostX := testWorld(Nobody)
	turn, turnX := testWorld(1)
	turnFile := WriteTurn(turn, turnX, tables)
	got, _, err := ReadTurn(turnFile, universe, nil, tables)
	if err != nil {
		t.Fatal(err)
	}
	got.Players[0].RecordFlags |= engine.PlayerRecordLongMask
	got.Players[2].RecordFlags |= engine.PlayerRecordLongMask
	hx := &FileExtras{Header: NewHeader(KindHistory, 99, worldTurn, 1, 7, 0, 0), Notes: make([]byte, 1100)}
	KeepScore(&hx.ScoreHistory[2], engine.ScoreRecord{IDFlags: 2}, 4)
	race := WriteRace(NewHeader(KindRace, 0, 0, Nobody, 9, 0, 0), host.Players[1], tables.Seeds)
	return []reader{
		{"host", WriteHost(host, hostX, tables), func(b []byte) error { _, _, err := ReadHost(b, universe, tables); return err }},
		{"turn", turnFile, func(b []byte) error { _, _, err := ReadTurn(b, universe, nil, tables); return err }},
		{"years", turnFile, func(b []byte) error { _, _, err := ReadTurnYears(b, universe, tables); return err }},
		{"history", WriteHistory(got, hx, tables), func(b []byte) error { _, _, err := ReadHistory(b, universe, 1, tables); return err }},
		{"universe", WriteUniverse(universe, &FileExtras{Header: NewHeader(KindUniverse, 99, 0, Nobody, 7, 0, 0)}, tables), func(b []byte) error { _, _, err := ReadUniverse(b, tables); return err }},
		{"race", race, func(b []byte) error { _, _, err := ReadRace(b, tables.Seeds); return err }},
		{"orders", testOrders(5, 3), func(b []byte) error { _, _, err := ReadOrders(b, testWant, tables); return err }},
	}
}

// TestCutFiles: no file that is cut off anywhere is accepted.
func TestCutFiles(t *testing.T) {
	for _, r := range testReaders(t) {
		if err := r.read(r.data); err != nil {
			t.Errorf("%s: %v", r.name, err)
		}
		for n := range r.data {
			if r.read(r.data[:n:n]) == nil {
				t.Errorf("%s: accepted with %d of %d bytes", r.name, n, len(r.data))
				break
			}
		}
	}
}

// TestWrongBlockSizes: a block with a byte more or less, or one that is not there, is refused.
func TestWrongBlockSizes(t *testing.T) {
	seeds := testSeeds()
	// Blocks of which the size or the number says nothing; and those that may hold any number of bytes.
	free := map[uint8]bool{blkFilter: true, blkNotes: true}
	optional := map[uint8]bool{blkFilter: true, blkNotes: true, blkBattle: true, blkComment: true, blkMessage: true, blkPassword: true, blkFleetName: true, blkQueue: true, blkBattlePlan: true, blkScore: true}
	for _, r := range testReaders(t) {
		if r.name == "universe" {
			continue
		}
		blocks, h, err := ReadAll(r.data, seeds)
		if err != nil {
			t.Fatal(err)
		}
		try := func(what string, n int, changed []Block) {
			t.Helper()
			if r.read(writeAll(t, h, changed, seeds)) == nil {
				t.Errorf("%s: block %d of type %d %s and accepted", r.name, n, blocks[n].Type, what)
			}
		}
		for n, b := range blocks {
			changed := append([]Block{}, blocks...)
			if !free[b.Type] && !(r.name == "orders" && b.Type != blkOrdersInfo) {
				changed[n].Data = append(b.Data[:len(b.Data):len(b.Data)], 0)
				if len(b.Data) < maxBlock && (b.Type != blkEnd || r.name != "race") {
					try("with a byte more", n, changed)
				}
				if len(b.Data) > 0 {
					changed[n].Data = b.Data[:len(b.Data)-1]
					try("with a byte less", n, changed)
				}
			}
			if !optional[b.Type] && r.name != "orders" {
				try("left out", n, append(append([]Block{}, blocks[:n]...), blocks[n+1:]...))
			}
		}
	}
}

func writeAll(t testing.TB, h Header, blocks []Block, seeds Seeds) []byte {
	t.Helper()
	b, err := WriteAll(h, blocks, seeds)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestNewComment: a text is packed unless that makes it longer.
func TestNewComment(t *testing.T) {
	packed, plain := NewComment(1, 2, 3, "Greetings"), NewComment(1, 0, 0, "ÀÁÂ")
	if packed.Length != int16(len(packed.Text)) || len(packed.Text) >= len("Greetings") || packed.String() != "Greetings" || packed.From != 1 || packed.To != 2 || packed.About != 3 {
		t.Errorf("%+v", packed)
	}
	if plain.Length != ^int16(len("ÀÁÂ")) || plain.String() != "ÀÁÂ" {
		t.Errorf("%+v", plain)
	}
}
