package files

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// testTables are tables that need no copy of the original.
func testTables() *Tables {
	t := &Tables{Seeds: testSeeds()}
	for n := range 37 {
		t.Hulls = append(t.Hulls, Hull{"Hull", uint16(4 * n)})
	}
	for n := range messageCount {
		t.MessageValues = append(t.MessageValues, n%8)
	}
	return t
}

func testCommands() []Command {
	design := engine.ShipDesign{Hull: 7, Picture: 30, Strength: 1234, SlotCount: 2, Version: engine.InfoLevelEverything,
		Flags: 5<<engine.DesignNumberShift | 1, TurnDesigned: 77, TotalBuilt: 70000, TotalRemaining: 69999}
	design.Name.Set("Long Range Scout")
	design.Slots[0] = engine.DesignSlot{Category: 0x100, Item: 3, Count: 4}
	design.Slots[1] = engine.DesignSlot{Category: 2, Item: 5, Count: 6}
	plan := engine.BattlePlan{OwnerAndNumber: 0x32, Flags: 0x14, Targets: 0x56, AttackWho: 7}
	plan.Name.Set("Kill Starbase")
	return []Command{
		CargoOrder{From: 1, To: 2, FromKind: engine.ObjectPlanet, ToKind: engine.ObjectFleet, Amounts: [5]int32{-127, 0, 3, 127, 5}},
		CargoOrder{From: 3, To: 4, FromKind: engine.ObjectFleet, ToKind: engine.ObjectPlanet, Amounts: [5]int32{128, -2, 0, 32767, -300}},
		CargoOrder{From: 5, To: 6, FromKind: engine.ObjectFleet, ToKind: engine.ObjectSpace, Amounts: [5]int32{32768, -1, 2, 0, -70000}},
		DeleteWaypointOrder{Fleet: 513, Number: 2},
		DeleteWaypointOrder{Fleet: 514, Number: 3, Two: true},
		WaypointOrder{Add: true, Fleet: 515, Number: 4, Waypoint: engine.Waypoint{X: 1100, Y: 1200, TargetID: 17, Flags: 0x1163, Orders: [5]uint16{1, 2, 3, 4, 5}}},
		WaypointOrder{Fleet: 516, Number: 5, Waypoint: engine.Waypoint{X: 1101, Y: 1201, TargetID: 18, Flags: 0x51}},
		RepeatOrder{Fleet: 517, Value: 1},
		WaypointTaskOrder{Fleet: 518, Waypoint: 6, Task: 7},
		MoveShipsOrder{From: 519, To: 520, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet, Counts: [16]int16{0: -5, 3: 6, 15: 700}},
		SplitFleetOrder{Fleet: 521},
		DesignOrder{Player: 3, Number: 5, Design: design},
		DesignOrder{Player: 4, Number: engine.StarbaseDesignBase + 6, Delete: true},
		ProductionOrder{Planet: 22, Queue: []engine.ProdItem{0x12345678, 0x9abcdef0}},
		BattlePlanOrder{plan},
		ResearchOrder{Percent: 15, Fields: 0x42},
		PlanetSettingsOrder{Planet: 23, Settings: 0x89abcdef},
		PasswordOrder{Hash: 0xfedcba98},
		MergeFleetsOrder{Fleets: []uint16{524, 525, 526}},
		RelationsOrder{Relations: []uint8{0, 1, 2, 1}},
		FleetPlanOrder{Fleet: 527, Plan: 4},
		DetonateOrder{Object: 0x1234, Value: 1},
		FleetNameOrder{Fleet: 528, Kind: engine.ObjectFleet, Name: "Vanguard"},
		ZipProductionOrder{Data: []byte{1, 2, 3, 4, 5, 6}},
	}
}

func TestOrderRoundTrip(t *testing.T) {
	tables, seen := testTables(), map[uint8]bool{}
	for _, want := range testCommands() {
		o := want.Encode()
		seen[o.Kind] = true
		got, err := o.Decode(tables)
		if err != nil {
			t.Errorf("%#v: %v", want, err)
		} else if !reflect.DeepEqual(got, want) {
			t.Errorf("kind %d:\n got %#v\nwant %#v", o.Kind, got, want)
		}
	}
	if len(seen) != 22 {
		t.Errorf("%d kinds tested, want 22", len(seen))
	}
}

func TestTutorialOrdersDecode(t *testing.T) {
	tables := gameTables(t)
	exe, err := os.ReadFile(os.Getenv("STARS_EXE"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	resource := d.Image.Raw(10000, "10001")
	if len(resource) == 0 {
		t.Fatal("no resource with the orders of the tutorial")
	}
	kinds, files := map[uint8]int{}, 0
	for turn := range uint16(resource[0]) {
		data, ok := TutorialOrders(resource, turn)
		if !ok {
			t.Errorf("no orders for turn %d", turn)
			continue
		}
		files++
		blocks, h, err := ReadAll(data, tables.Seeds)
		if err != nil || len(blocks) == 0 || h.Turn != turn {
			t.Fatalf("turn %d: header of turn %d, %v", turn, h.Turn, err)
		}
		o, message, err := ReadOrders(data, Want{GameID: h.GameID, Turn: turn, FromProgram: true}, tables)
		if o == nil {
			t.Errorf("turn %d: message %d, %v", turn, message, err)
			continue
		}
		for _, order := range o.Log {
			c, err := order.Decode(tables)
			if _, unknown := c.(UnknownOrder); unknown || err != nil {
				t.Errorf("turn %d: kind %d: %v", turn, order.Kind, err)
			}
			kinds[order.Kind]++
		}
	}
	if _, ok := TutorialOrders(resource, uint16(resource[0])); ok {
		t.Error("orders for a turn after the last")
	}
	t.Log(files, "files, orders by kind:", kinds)
}

func testOrders(turn uint16, tag uint8) []byte {
	o := &Orders{Header: NewHeader(KindOrders, 99, turn, 2, 7, tag, FlagTurnedIn), Comments: []Comment{NewComment(2, 1, 0, "Hello")}}
	for _, c := range testCommands() {
		o.Add(c.Encode())
	}
	return WriteOrders(o, testSeeds())
}

var testWant = Want{GameID: 99, Turn: 5, Player: 2, Tag: 3}

func checkRefused(t *testing.T, data []byte, want int) {
	t.Helper()
	if o, message, err := ReadOrders(data, testWant, testTables()); o != nil || message != want || err != nil {
		t.Errorf("orders %v, message %d, %v, want no orders and message %d", o != nil, message, err, want)
	}
}

func TestOrdersFile(t *testing.T) {
	data := testOrders(5, 3)
	o, message, err := ReadOrders(data, testWant, testTables())
	if o == nil {
		t.Fatalf("message %d, %v", message, err)
	}
	if len(o.Log) != len(testCommands()) || len(o.Comments) != 1 || o.Comments[0].String() != "Hello" {
		t.Errorf("%d orders and comments %v", len(o.Log), o.Comments)
	}
	if !bytes.Equal(WriteOrders(o, testSeeds()), data) {
		t.Error("another file when written again")
	}
}

func TestOrdersWrongTag(t *testing.T)           { checkRefused(t, testOrders(5, 3^1), MsgOtherGame) }
func TestOrdersFromFuture(t *testing.T)         { checkRefused(t, testOrders(6, 3), MsgFromTheFuture) }
func TestOrdersEarlierTurnIgnored(t *testing.T) { checkRefused(t, testOrders(4, 3), NoMessage) }

func TestLogLimit(t *testing.T) {
	o, order := &Orders{}, Order{OrderZipProduction, make([]byte, 98)} // 100 bytes with its head
	for n := range 320 {
		if m := o.Add(order); m != NoMessage {
			t.Fatalf("order %d: message %d", n, m)
		}
	}
	if m := o.Add(Order{OrderRelations, nil}); m != 16 || len(o.Log) != 320 || o.LogLength() != 32000 {
		t.Errorf("message %d with %d orders of %d bytes", m, len(o.Log), o.LogLength())
	}
}

// fuzzBlocks are the blocks of a file without its header, in the clear; a type 8 begins another year.
func fuzzBlocks(blocks []Block) (b []byte) {
	for _, one := range blocks {
		b = append(le.AppendUint16(b, uint16(one.Type)<<10|uint16(len(one.Data))), one.Data...)
	}
	return b
}

func fuzzFile(h Header, plain []byte, seeds Seeds) []byte {
	w := NewWriter(h, seeds)
	for len(plain) >= 2 {
		head := le.Uint16(plain)
		n := min(int(head&maxBlock), len(plain)-2)
		if head>>10 == blkFileHeader {
			w.Header(h)
		} else {
			w.Block(uint8(head>>10), plain[2:2+n])
		}
		plain = plain[2+n:]
	}
	return w.Bytes()
}

func FuzzReadOrders(f *testing.F) {
	tables, h := testTables(), NewHeader(KindOrders, 99, 5, 2, 7, 3, 0)
	blocks, _, err := ReadAll(testOrders(5, 3), tables.Seeds)
	if err != nil {
		f.Fatal(err)
	}
	f.Add(fuzzBlocks(blocks))
	f.Fuzz(func(t *testing.T, plain []byte) {
		ReadOrders(plain, testWant, tables)
		if o, _, _ := ReadOrders(fuzzFile(h, plain, tables.Seeds), testWant, tables); o != nil {
			for _, order := range o.Log {
				if c, err := order.Decode(tables); err == nil {
					c.Encode()
				}
			}
			for _, c := range o.Comments {
				_ = c.String()
			}
			WriteOrders(o, tables.Seeds)
		}
		TutorialOrders(plain, 3)
	})
}
