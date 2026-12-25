package files

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func put(at int, v ...byte) func([]byte) []byte {
	return func(b []byte) []byte { return append(append(b[:at:at], v...), b[at+len(v):]...) }
}

// TestDamagedBlocks changes one block of a good file and looks for the error that names the fault.
func TestDamagedBlocks(t *testing.T) {
	readers := map[string]reader{}
	for _, r := range testReaders(t) {
		readers[r.name] = r
	}
	all := func(v ...byte) func([]byte) []byte { return func([]byte) []byte { return v } }
	for _, c := range []struct {
		name, file string
		kind       uint8
		number     int // among the blocks of that kind
		change     func([]byte) []byte
		want       string
	}{
		{"player", "host", blkPlayer, 2, put(0, 3), "player 3 of 3"},
		{"relations", "host", blkPlayer, 0, put(112, 17), "17 relations"},
		{"name", "host", blkPlayer, 0, func(b []byte) []byte { return b[:113] }, "damaged text"},
		{"planet number", "host", blkPlanetFull, 0, put(0, 6, 0), "planet 6 of 6"},
		{"planet without record", "host", blkPlanetFull, 0, all(1, 2, 3), "record of a planet is too short"},
		{"planet order", "host", blkPlanetFull, 1, put(0, 0), "planet 0 behind planet 0"},
		{"planet owner", "host", blkPlanetFull, 0, put(1, 3<<3), "has owner 3"},
		{"mineral", "host", blkPlanetFull, 0, put(4, 2), "mineral of more than a byte"},
		{"environment", "host", blkPlanetFull, 0, put(8, 101), "environment above 100"},
		{"starbase", "host", blkPlanetFull, 0, func(b []byte) []byte { return put(len(b)-6, 10)(b) }, "starbase design 10"},
		{"hull", "host", blkDesign, 0, put(2, 37), "hull 37"},
		{"slots", "host", blkDesign, 0, put(6, 17), "17 slots"},
		{"design number", "host", blkDesign, 0, put(1, 20<<2), "design number 20"},
		{"fleet owner", "host", blkFleetFull, 0, put(2, 1), "fleet 0 of player 1"},
		{"fleet order", "host", blkFleetFull, 1, put(0, 0, 0, 0, 0), "fleet 0 behind fleet 0"},
		{"fleet version", "host", blkFleetFull, 0, put(4, 4), "for a fleet of version 4"},
		{"fleet at no planet", "host", blkFleetFull, 0, put(6, 6, 0), "is at planet 6"},
		{"fleet elsewhere", "host", blkFleetFull, 0, put(6, 5, 0), "is not at its planet 5"},
		{"objects", "host", blkMapObject, 0, put(0, 1, 16), "4097 map objects"},
		{"object order", "host", blkMapObject, 2, put(0, 0, 0), "map object 0 behind"},
		{"plan", "host", blkBattlePlan, 0, put(0, 3), "battle plan 0 of player 3"},
		{"old form", "turn", blkBattle, 0, put(6, 1), "a battle of"},
		{"stacks", "turn", blkBattle, 0, put(3, 200), "a battle of"},
		{"step", "turn", blkBattle, 0, put(battleHeadSize+2*battleTokenSize+2, 99), "a battle is cut off"},
		{"message", "turn", blkMessage, 0, put(0, 0x90, 1), "message 400"},
		{"comment from", "turn", blkComment, 0, put(4, 16), "a comment from 16 to 2"},
		{"comment to", "turn", blkComment, 0, put(6, 17), "a comment from 0 to 17"},
		{"score", "turn", blkScore, 0, put(0, 3), "score of player 3"},
		{"filter", "history", blkFilter, 0, func(b []byte) []byte { return append(b[:len(b):len(b)], 1) }, "filter of 50 bytes"},
		{"wrong start", "orders", blkOrdersInfo, 0, put(0, 1, 0), "wrong length"},
		{"order", "orders", OrderDeleteWaypoint, 0, put(1, 0x20), "about fleet"},
		{"comment", "orders", blkComment, 0, put(4, 1), "a comment of player 1 among the orders of 2"},
		{"comment size", "orders", blkComment, 0, put(10, 0), "a comment of a wrong length"},
		{"end", "orders", blkEnd, 0, nil, "has no end"},
	} {
		r := readers[c.file]
		blocks, h, err := ReadAll(r.data, testSeeds())
		if err != nil {
			t.Fatal(err)
		}
		left := c.number
		for n := range blocks {
			if blocks[n].Type != c.kind {
				continue
			}
			if left--; left < 0 {
				if c.change == nil {
					blocks[n].Type = 50
				} else {
					blocks[n].Data = c.change(blocks[n].Data)
				}
				break
			}
		}
		wantError(t, c.name, r.read(writeAll(t, h, blocks, testSeeds())), c.want)
	}

	// Blocks that are too many or in the wrong place.
	insert := func(name, file string, at int, add []Block, want string) {
		t.Helper()
		r := readers[file]
		blocks, h, err := ReadAll(r.data, testSeeds())
		if err != nil {
			t.Fatal(err)
		}
		blocks = append(append(append([]Block{}, blocks[:at]...), add...), blocks[at:]...)
		wantError(t, name, r.read(writeAll(t, h, blocks, testSeeds())), want)
	}
	insert("rest of a battle", "turn", 0, []Block{{blkBattleMore, []byte{1}}}, "without its beginning")
	insert("header among the orders", "orders", 1, []Block{{blkFileHeader, NewHeader(KindOrders, 99, 5, 2, 7, 3, 0).bytes()}}, "header among the orders")
	short := le.AppendUint16(nil, blkFileHeader<<10|2)
	wantError(t, "short header", readers["turn"].read(append(short, 1, 2)), "16 bytes")
	_, err := WriteAll(Header{}, []Block{{blkFileHeader, []byte{1, 2}}}, testSeeds())
	wantError(t, "short header", err, "16 bytes")
	blocks, _, _ := ReadAll(readers["history"].data, testSeeds())
	notes := 0
	for blocks[notes].Type != blkNotes {
		notes++
	}
	var more []Block
	for range 8 {
		more = append(more, Block{blkNotes, make([]byte, maxBlock)})
	}
	insert("notes", "history", notes, more, "more than 8096 bytes")
	insert("objects in the history", "history", len(blocks)-1, []Block{{blkMapObject, []byte{1}}}, "number of map objects")
}

// TestWrongHeaders: files that are whole, but not what was asked for.
func TestWrongHeaders(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	g, x := testWorld(Nobody)
	write := func(h Header) []byte {
		x.Header = h
		return WriteHost(g, x, tables)
	}
	old := NewHeader(KindHost, 99, 5, Nobody, 7, 3, 0)
	old.Version = 3 << 12
	for _, c := range []struct {
		name string
		h    Header
		want string
	}{
		{"kind", NewHeader(KindTurn, 99, 5, Nobody, 7, 3, 0), "a file of kind 3, not 2"},
		{"game", NewHeader(KindHost, 98, 5, Nobody, 7, 3, 0), "another game"},
		{"player", NewHeader(KindHost, 99, 5, 1, 7, 3, 0), "of player 1, not -1"},
		{"version", old, "message 698"},
	} {
		_, _, err := ReadHost(write(c.h), universe, tables)
		wantError(t, c.name, err, c.want)
	}
	host := write(NewHeader(KindTurn, 99, 5, Nobody, 7, 3, 0))
	_, _, err := ReadTurn(host, universe, nil, tables)
	wantError(t, "turn of nobody", err, "no player")
	_, _, err = ReadTurnYears(host, universe, tables)
	wantError(t, "years of nobody", err, "no player")
	other := write(NewHeader(KindTurn, 98, 5, 1, 7, 3, 0))
	_, _, err = ReadTurn(other, universe, nil, tables)
	wantError(t, "turn of another game", err, "another game")
	_, _, err = ReadTurnYears(other, universe, tables)
	wantError(t, "years of another game", err, "another game")
	blocks, _, _ := ReadAll(host, tables.Seeds)
	stranger := writeAll(t, NewHeader(KindTurn, 99, 5, 3, 7, 3, 0), blocks, tables.Seeds)
	_, _, err = ReadTurn(stranger, universe, nil, tables)
	wantError(t, "turn of a stranger", err, "player 3 of 3")
	_, _, err = ReadTurnYears(stranger, universe, tables)
	wantError(t, "years of a stranger", err, "player 3 of 3")
	_, _, err = ReadHistory(stranger, universe, 3, tables)
	wantError(t, "history of a stranger", err, "player 3 of 3")
	_, _, err = ReadHost(host, new(engine.Game), tables)
	wantError(t, "no universe", err, "player -1 of 0")
	noHeader := append(le.AppendUint16(nil, blkEnd<<10|2), 5, 0)
	_, _, err = ReadHost(noHeader, universe, tables)
	wantError(t, "no header", err, "does not begin with a header")
	_, _, err = ReadAll(noHeader, tables.Seeds)
	wantError(t, "no header", err, "does not begin with a header")
	_, _, err = ReadAll(WriteUniverse(universe, &FileExtras{Header: NewHeader(KindUniverse, 99, 0, Nobody, 7, 0, 0)}, tables), tables.Seeds)
	wantError(t, "blocks of a universe", err, "not made of blocks only")

	race := engine.Player{}
	_, message, err := ReadRace(WriteRace(old, race, tables.Seeds), tables.Seeds)
	wantError(t, "race version", err, "wrong version")
	if message != MsgNotAGame {
		t.Errorf("race version: message %d", message)
	}
	if o, message, err := ReadOrders(host, testWant, tables); o != nil || err == nil || message != MsgNotAGame {
		t.Errorf("host file as orders: message %d, %v", message, err)
	}
}

// TestShortSeeds: without the table of start values nothing can be read.
func TestShortSeeds(t *testing.T) {
	tables, universe := &Tables{}, testUniverse()
	const want = "start values is too short"
	_, _, err := ReadHost(nil, universe, tables)
	wantError(t, "host", err, want)
	_, _, err = ReadTurn(nil, universe, nil, tables)
	wantError(t, "turn", err, want)
	_, _, err = ReadTurnYears(nil, universe, tables)
	wantError(t, "years", err, want)
	_, _, err = ReadRace(nil, nil)
	wantError(t, "race", err, want)
	_, _, err = ReadAll(nil, nil)
	wantError(t, "blocks", err, want)
	_, err = WriteAll(Header{}, nil, nil)
	wantError(t, "write", err, want)
	if _, message, err := ReadOrders(nil, testWant, tables); err == nil || message != MsgBadOrders {
		t.Errorf("orders: message %d, %v", message, err)
	}
	if _, message, ok := CheckFile(nil, nil, Want{}); ok || message != MsgDamaged {
		t.Errorf("check: message %d, %v", message, ok)
	}
	_, err = WriteAll(Header{}, []Block{{64, nil}}, testSeeds())
	wantError(t, "kind", err, "block of type 64")
	defer func() {
		if recover() == nil {
			t.Error("a block of 1024 bytes was written")
		}
	}()
	NewWriter(Header{}, testSeeds()).Block(1, make([]byte, 1024))
}

// TestSharewareCipher: the shareware version drops one more number of the generator.
func TestSharewareCipher(t *testing.T) {
	h := NewHeader(KindTurn, 1, 5, 2, 7, 0, 0)
	full := startCipher(h, testSeeds())
	h.Flags |= FlagShareware
	short := startCipher(h, testSeeds())
	full.next()
	if a, b := full.next(), short.next(); a != b {
		t.Errorf("%#x, want %#x", b, a)
	}
}

func TestDamagedUniverse(t *testing.T) {
	tables := testTables()
	x := &FileExtras{Header: NewHeader(KindUniverse, 99, 0, Nobody, 7, 0, 0)}
	try := func(name, want string, change func(g *engine.Game)) {
		t.Helper()
		g := testUniverse()
		change(g)
		_, _, err := ReadUniverse(WriteUniverse(g, x, tables), tables)
		wantError(t, name, err, want)
	}
	try("place", "planet at", func(g *engine.Game) { g.Positions[5].Y = 1000 + 2*engine.UniverseSizeUnit })
	try("name", "with name 1000", func(g *engine.Game) { g.PlanetNames[0] = 1000 })
	try("players", "with 0 players", func(g *engine.Game) { g.Header.PlayerCount = 0 })

	w := NewWriter(x.Header, tables.Seeds)
	w.Block(blkGameHeader, []byte{1, 2, 3})
	_, _, err := ReadUniverse(w.Bytes(), tables)
	wantError(t, "settings", err, "settings has 3 bytes")
	good := WriteUniverse(testUniverse(), x, tables)
	bad := append(good[:len(good)-4:len(good)-4], 0, 0)
	_, _, err = ReadUniverse(bad, tables)
	wantError(t, "end", err, "where the file should end")
}

// TestOldVersions: a file from before 2.80 has another form of battle steps, one from before 2.55 no plural names.
func TestOldVersions(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	g, x := testWorld(1)
	want := testBattle(3, 2)
	old := append(Battle{}, want...)
	for at := battleHeadSize + 3*battleTokenSize; at < len(old); {
		size := want.stepSize(at)
		old[at+2], old[at+3], old[at+5] = want[at+5], want[at+2], 0xee // the number of hits was the second of two bytes
		at += size
	}
	x.Battles, x.Header.Version = []Battle{old}, 2<<12|2240
	_, gx, err := ReadTurn(WriteTurn(g, x, tables), universe, nil, tables)
	if err != nil {
		t.Fatal(err)
	}
	wantSame(t, "battle", gx.Battles, []Battle{want})
	for _, cut := range []int{1, len(old) - battleHeadSize - 3*battleTokenSize - 2} {
		x.Battles = []Battle{old[:len(old)-cut]}
		_, _, err := ReadTurn(WriteTurn(g, x, tables), universe, nil, tables)
		wantError(t, "battle", err, "battle")
	}

	for name, plural := range map[string]string{"Human ": "Humans", "Nemesis": "Nemesis", "Goose": "Goose", "": ""} {
		p := engine.Player{RecordFlags: engine.PlayerRecordLongMask}
		p.Name.Set(name)
		rec := appendPlayer(nil, &p)
		got, err := readPlayer(rec[:len(rec)-2], 2<<12|1568)
		if err != nil || got.PluralName.String() != plural {
			t.Errorf("%q: %q, %v, want %q", name, got.PluralName.String(), err, plural)
		}
	}
}

// TestReadersRepairs: what the readers of the original put right without a word.
func TestReadersRepairs(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	g, x := testWorld(Nobody)
	x.Header.Turn = 0
	x.Header = NewHeader(KindHost, 99, 0, Nobody, 7, 3, 0)
	g.Fleets[0].PlanetID, g.Fleets[0].Damage = 4, [16]uint16{} // in the first year a fleet is put where its planet is
	g.Fleets[1].Damage[1] = 511<<engine.FleetDamageShift | 100 // a ship keeps a 500th of its armor
	g.Fleets[2].ShipCount, g.Fleets[2].Damage = [16]uint16{}, [16]uint16{}
	g.Planets[2].InfoLevel, g.Planets[2].Flags = 2, goesIntoFile // level 2 is written as level 3
	got, _, err := ReadHost(WriteHost(g, x, tables), universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	if f := got.Fleets[0]; f.X != 1090 || f.Y != 1104 {
		t.Errorf("fleet at %d, %d", f.X, f.Y)
	}
	if d := got.Fleets[1].Damage[1]; d != 499<<engine.FleetDamageShift|100 {
		t.Errorf("damage %#x", d)
	}
	if got.Fleets[2].Flags&engine.FleetEmpty == 0 {
		t.Error("a fleet without ships is not marked as empty")
	}
	if got.Planets[2].InfoLevel != wellKnown {
		t.Errorf("level %d", got.Planets[2].InfoLevel)
	}

	// A player who is out of the game has no designs in the view of others; the score of another shows that the game is over.
	g, x = testWorld(1)
	g.Players[2].TurnFlags = engine.PlayerTurnOut
	g.Scores[0] = engine.ScoreRecord{Rank: 1, Score: 5}
	x.GameOver = true
	x.Messages = []Message{{ID: messageDeleted}, {ID: 0, Subject: 9}}
	blocks, h, err := ReadAll(WriteTurn(g, x, tables), tables.Seeds)
	if err != nil {
		t.Fatal(err)
	}
	for n, b := range blocks { // the original jumps over a block of type 22 behind the map objects
		if b.Type == blkBattlePlan {
			blocks = append(append(append([]Block{}, blocks[:n]...), Block{blkIgnored, []byte{1}}), blocks[n:]...)
			break
		}
	}
	got, gx, err := ReadTurn(writeAll(t, h, blocks, tables.Seeds), universe, nil, tables)
	if err != nil {
		t.Fatal(err)
	}
	if got.Players[2].DesignCount != 0 || !got.ShipDesigns[2][2].IsFree() || got.Players[0].DesignCount != 1 {
		t.Errorf("designs of the player who is out: %d", got.Players[2].DesignCount)
	}
	if !gx.GameOver || len(gx.Messages) != 1 || gx.Messages[0].Subject != 9 || len(got.BattlePlans[1]) != 2 {
		t.Errorf("game over %v, messages %v, %d plans", gx.GameOver, gx.Messages, len(got.BattlePlans[1]))
	}
}

func TestKeepScore(t *testing.T) {
	var h []engine.ScoreRecord
	add := func(year, score int) { KeepScore(&h, engine.ScoreRecord{Score: uint32(score)}, uint16(year)) }
	add(7, 1)
	add(3, 2)
	add(5, 3)
	add(5, 4)
	if len(h) != 3 || h[0].Rank != 3 || h[1].Rank != 5 || h[1].Score != 4 || h[2].Rank != 7 {
		t.Fatalf("%+v", h)
	}
	for year := 8; year < 108; year++ {
		add(year, year)
	}
	if len(h) != 101 || h[0].Rank != 7 || h[1].Rank != 8 || h[100].Rank != 107 {
		t.Errorf("%d years from %d to %d", len(h), h[0].Rank, h[len(h)-1].Rank)
	}
}

func TestDamagedOrders(t *testing.T) {
	tables := testTables()
	design := testDesign(5, engine.InfoLevelEverything, "Scout")
	record := func(head ...byte) []byte { return appendDesign(head, &design, tables) }
	for _, c := range []struct {
		name  string
		order Order
		want  string
	}{
		{"fleet", Order{OrderRepeat, words(0x2000, 1)}, "fleet 8192"},
		{"planet", Order{OrderPlanetSettings, words(2048, 1, 0)}, "planet 2048"},
		{"cargo kind", Order{OrderCargoBytes, append(words(1, 2), 0x21, 0x20)}, "kind of cargo"},
		{"thing", Order{OrderCargoBytes, append(words(1, 2), 0x20, 0)}, "thing 1 of kind 0"},
		{"other thing", Order{OrderCargoBytes, append(words(1, 2048), 0x12, 0)}, "thing 2048 of kind 1"},
		{"waypoint", Order{OrderAddWaypoint, make([]byte, 23)}, "too long a waypoint"},
		{"what", Order{OrderDesign, []byte{2, 5}}, "order 2 about design 5"},
		{"design", Order{OrderDesign, []byte{1, 5, 7, 20, 99, 0}}, "hull 99"},
		{"other design", Order{OrderDesign, record(1, 6)}, "design 6 with design 5"},
		{"queue", Order{OrderProduction, []byte{1, 0, 5}}, "queue with 1 bytes"},
		{"relations", Order{OrderRelations, make([]byte, 17)}, "17 relations"},
		{"plan", Order{OrderFleetPlan, words(1, 16)}, "battle plan 16"},
		{"name", Order{OrderFleetName, words(1, 2)}, "damaged text"},
		{"production", Order{OrderZipProduction, make([]byte, 27)}, "27 bytes"},
		{"left over", Order{OrderPassword, make([]byte, 5)}, "1 bytes left over"},
		{"too short", Order{OrderPassword, make([]byte, 3)}, "too short"},
	} {
		_, err := c.order.Decode(tables)
		wantError(t, c.name, err, c.want)
	}
	strange := Order{50, []byte{1, 2}}
	if c, err := strange.Decode(tables); err != nil || !reflect.DeepEqual(c.Encode(), strange) {
		t.Errorf("unknown kind: %v, %v", c, err)
	}
	least := CargoOrder{From: 1, To: 2, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet, Amounts: [5]int32{-1 << 31}}
	if o := least.Encode(); o.Kind != OrderCargoLongs {
		t.Errorf("the least amount in kind %d", o.Kind)
	}
	deleted := BattlePlanOrder{engine.BattlePlan{OwnerAndNumber: 0x21, Flags: engine.BattlePlanDeleted}}
	o := deleted.Encode()
	if c, err := o.Decode(tables); err != nil || !reflect.DeepEqual(c, deleted) || len(o.Data) != 2 {
		t.Errorf("deleted plan: %v, %v", c, err)
	}
}

func TestCheckFileYears(t *testing.T) {
	seeds, want := testSeeds(), Want{Kind: KindTurn, Player: 1, GameID: 99, Turn: 6, LastYear: true}
	h := NewHeader(KindTurn, 99, 5, 1, 7, 3, FlagHasYears)
	file := func(end ...byte) []byte { return append(NewWriter(h, seeds).Bytes(), end...) }
	for _, c := range []struct {
		name    string
		data    []byte
		message int
		ok      bool
	}{
		{"good", file(2, 0, 6, 0), NoMessage, true},
		{"other turn", file(2, 0, 7, 0), MsgOtherTurn, false},
		{"no end", file(1), MsgDamaged, false},
		{"end cut off", file(9, 0, 6, 0), MsgDamaged, false},
		{"end without turn", file(9, 9, 0, 0), MsgDamaged, false},
		{"other block", file(1, 5<<2, 6, 0), NoMessage, false},
		{"empty end", file(0, 0, 6, 0), MsgDamaged, false},
		{"header cut off", file()[:9], MsgDamaged, false},
		{"another file", []byte{2, 0, 1, 1}, MsgNotAGame, false},
	} {
		if _, message, ok := CheckFile(c.data, seeds, want); message != c.message || ok != c.ok {
			t.Errorf("%s: message %d, %v, want %d, %v", c.name, message, ok, c.message, c.ok)
		}
	}
}

func TestDamagedNames(t *testing.T) {
	for name, b := range map[string][]byte{
		"empty": {}, "no end": {0, 'a'}, "too long": append(append([]byte{0}, bytes.Repeat([]byte{'a'}, 33)...), 0),
		"cut off": {3, 1, 2}, "zero in the text": append([]byte{byte(len(PackText("a\x00")))}, PackText("a\x00")...),
	} {
		if s, _, err := takeName(b); err == nil {
			t.Errorf("%s: %q", name, s)
		}
	}
	if s := (Comment{Comment: engine.Comment{Length: 1, Text: []byte{0xfd}}}).String(); s != "" {
		t.Errorf("comment that cannot be unpacked: %q", s)
	}
	if s := (Comment{Comment: engine.Comment{Length: -2, Text: []byte("Hi")}}).String(); s != "Hi" {
		t.Errorf("plain comment without an end: %q", s)
	}
	defer func() {
		if recover() == nil {
			t.Error("a record without a fixed size was written")
		}
	}()
	appendStruct(nil, struct{ s string }{})
}

// The original drops the designs of a player who is out when it loads the host file, before it makes the turn. The
// games tiny45 and mixfar of docs/GOLDEN_GAMES.md showed it.
func TestHostForgetsDesignsOfPlayerOut(t *testing.T) {
	tables, universe := testTables(), testUniverse()
	counts := func(g *engine.Game) (have [4]int) {
		p := &g.Players[2]
		for n := range g.ShipDesigns[2] {
			if !g.ShipDesigns[2][n].IsFree() {
				have[0]++
			}
		}
		for n := range g.StarbaseDesigns[2] {
			if !g.StarbaseDesigns[2][n].IsFree() {
				have[1]++
			}
		}
		have[2], have[3] = int(p.DesignCount), int(p.StarbaseDesignCount())
		return have
	}
	for _, c := range []struct {
		reader int
		out    uint16
		want   [4]int
	}{{Nobody, engine.PlayerTurnOut, [4]int{}}, {Nobody, 0, [4]int{3, 2, 3, 2}}, {2, engine.PlayerTurnOut, [4]int{3, 2, 3, 2}}} {
		g, x := testWorld(c.reader)
		g.Players[2].TurnFlags = c.out
		g.ShipDesigns[2][4], g.ShipDesigns[2][5] = testDesign(4, engine.InfoLevelEverything, "A"), testDesign(5, engine.InfoLevelEverything, "B")
		g.StarbaseDesigns[2][3] = testDesign(engine.StarbaseDesignBase+3, engine.InfoLevelEverything, "C")
		var err error
		if c.reader == Nobody {
			g, _, err = ReadHost(WriteHost(g, x, tables), universe, tables)
		} else {
			g, _, err = ReadTurn(WriteTurn(g, x, tables), universe, nil, tables)
		}
		if err != nil {
			t.Fatal(err)
		}
		if have := counts(g); have != c.want {
			t.Errorf("reader %d, flags %d: %v, want %v", c.reader, c.out, have, c.want)
		}
	}
}
