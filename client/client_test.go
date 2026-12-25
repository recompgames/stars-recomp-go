package client

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func decomp(t *testing.T) string {
	t.Helper()
	root := os.Getenv("STARS_DECOMP")
	if root == "" || os.Getenv("STARS_EXE") == "" {
		t.Skip("STARS_DECOMP or STARS_EXE is not set")
	}
	return root
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func gameTables(t *testing.T) *files.Tables {
	t.Helper()
	if os.Getenv("STARS_EXE") == "" {
		t.Skip("STARS_EXE is not set: it names the player's copy of the program")
	}
	data, err := gamedata.Load(read(t, os.Getenv("STARS_EXE")))
	if err != nil {
		t.Fatal(err)
	}
	return files.NewTables(data)
}

// openGolden opens the turn of a player from a folder of the golden games.
func openGolden(t *testing.T, folder string, player int) *Client {
	t.Helper()
	folder = filepath.Join(decomp(t), "tests", "golden", folder)
	history, _ := os.ReadFile(filepath.Join(folder, fmt.Sprintf("GOLD.H%d", player)))
	c, message, err := Open(Files{
		Universe: read(t, filepath.Join(folder, "GOLD.XY")),
		Turn:     read(t, filepath.Join(folder, fmt.Sprintf("GOLD.M%d", player))),
		History:  history,
	}, gameTables(t))
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	return c
}

func logBytes(c *Client) []byte {
	var b []byte
	for _, o := range c.Log() {
		b = append(b, byte(len(o.Data)), byte(o.Kind<<2|uint8(len(o.Data)>>8)))
		b = append(b, o.Data...)
	}
	return b
}

// play gives the commands of a vector file and compares the log after each one with that of the original.
func play(t *testing.T, c *Client, name string) {
	t.Helper()
	for n, line := range strings.Split(strings.TrimSpace(string(read(t, name+".txt"))), "\n") {
		command, want, _ := strings.Cut(line, " = ")
		what, rest, _ := strings.Cut(command, " ")
		var v [7]int
		fmt.Sscan(rest, &v[0], &v[1], &v[2], &v[3], &v[4], &v[5], &v[6])
		answer := 0
		is := func(ok bool) {
			if ok {
				answer = 1
			}
		}
		switch what {
		case "fleet":
			c.Command(engine.ObjectFleet, uint16(v[0]))
		case "add":
			is(c.AddWaypoint(engine.Point{X: uint16(v[0]), Y: uint16(v[1])}))
		case "waypoint":
			c.SelectWaypoint(uint16(v[0]))
			answer = int(c.Waypoint)
		case "delete":
			c.DeleteWaypoint(v[0] != 0)
			answer = int(c.Waypoint)
		case "task":
			w := &c.Fleet.Waypoints[v[0]]
			w.SetTask(uint16(v[1]))
			for k := range w.Orders {
				w.Orders[k] = uint16(v[2+k])
			}
			c.SetFleet(&c.Fleet)
		case "repeat":
			c.Fleet.Flags = c.Fleet.Flags&^engine.FleetRepeatsOrders | uint8(v[0])*engine.FleetRepeatsOrders
			c.SetFleet(&c.Fleet)
		case "plan":
			c.Fleet.BattlePlan = uint8(v[0])
			c.SetFleet(&c.Fleet)
		case "settings":
			p := c.CopyPlanet(uint16(v[0]))
			p.DriverTarget, p.RouteTarget = uint16(v[1]), uint16(v[2])
			p.Installations2 = p.Installations2&^engine.PlanetLeftoverResearchOnly | uint32(v[3])*engine.PlanetLeftoverResearchOnly
			c.SetPlanet(p)
		case "drag":
			c.Zoom = Zoom100 + v[1]
			extent := (c.Game.Header.UniverseSize+1)*engine.UniverseSizeUnit + engine.UniverseOrigin
			x := PixelsToMap(c.Zoom, int16(v[2])) + int16(v[4])
			y := int16(extent+engine.UniverseOrigin) - PixelsToMap(c.Zoom, int16(v[3])) - int16(v[5])
			before, at := c.waypointAt(v[0]), engine.Point{X: uint16(min(x, int16(extent))), Y: uint16(max(y, engine.UniverseOrigin))}
			c.Grab()
			hit := Hit{At: before}
			if !c.CanDrag(at) { // else it has not left its place
				hit = c.Drop(at, false)
			}
			if hit.At != before {
				if b, a := c.OnNeighbour(hit); a || b {
					is(true) // the question is not answered
				} else {
					c.MoveWaypoint(hit)
					is(true)
				}
			}
			c.Zoom = ZoomDefault
		default:
			t.Fatalf("command %q", line)
		}
		log := logBytes(c)
		got := fmt.Sprintf("%d %d %s", answer, len(log), hex.EncodeToString(log[max(0, len(log)-48):]))
		if got != want {
			t.Fatalf("line %d: %s\n got %s\nwant %s", n+1, command, got, want)
		}
	}
	file := read(t, name+".x")
	h, _, _ := files.CheckFile(file, c.tables.Seeds, files.Want{Kind: files.KindOrders, Player: int(c.Player)})
	if h.Tag() != c.tag() && c.Extras.Years == 1 { // with several years the original writes the tag of the first one
		t.Errorf("the tag is %d, not %d", c.tag(), h.Tag())
	}
	orders, message, err := files.ReadOrders(file, files.Want{
		GameID: c.Game.Header.GameID, Turn: c.Game.Header.Turn, Player: int(c.Player), Tag: h.Tag(),
	}, c.tables)
	if err != nil || orders == nil {
		t.Fatal(message, err)
	}
	if fmt.Sprint(orders.Log) != fmt.Sprint(c.Log()) {
		t.Fatalf("%s: the orders file of the original has another log", name)
	}
}

func TestWaypointOrdersEqualOriginal(t *testing.T) {
	root := decomp(t)
	vectors := filepath.Join(root, "build", "vectors", "client")
	names, _ := filepath.Glob(filepath.Join(vectors, "*.x"))
	if len(names) == 0 {
		t.Skip("there is no output of tests/scripts/client_orders.c of the decomp")
	}
	for _, name := range names {
		name = strings.TrimSuffix(name, ".x")
		base := filepath.Base(name)
		t.Run(base, func(t *testing.T) {
			t.Parallel()
			folder, player := "turn_1", 1
			if parts := strings.Split(base, "."); len(parts) == 3 {
				folder = filepath.Join(parts[0], "year_"+parts[1])
				fmt.Sscan(parts[2], &player)
			}
			play(t, openGolden(t, folder, player), name)
		})
	}
}

// ownZip is the default production template that the player's record has.
func ownZip(c *Client) [26]uint8 { return c.Me().ZipProduction }

func TestSaveWithoutChange(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	for _, f := range c.Game.Fleets { // what windows do that are closed without a change
		if f.Owner == c.Player {
			c.SetFleet(c.CopyFleet(f.ID))
		}
	}
	for n := range c.Game.Planets {
		c.SetPlanet(c.CopyPlanet(c.Game.Planets[n].ID))
	}
	if c.Changed {
		t.Error("there is something to save")
	}
	saved := func(zip [26]uint8) *files.Orders {
		o, message, err := files.ReadOrders(c.Save(zip, true, 123), files.Want{GameID: c.Game.Header.GameID, Turn: c.Game.Header.Turn, Tag: c.tag()}, c.tables)
		if err != nil || o == nil {
			t.Fatal(message, err)
		}
		return o
	}
	o := saved(ownZip(c))
	if len(o.Log) != 0 || o.Header.Flags&files.FlagTurnedIn == 0 || o.Header.Salt() != 123 {
		t.Errorf("the log has %v, the header is %v", o.Log, o.Header)
	}
	zip := [26]uint8{1, 1, 0x47, 0} // the second template with one item
	if o = saved(zip); len(o.Log) != 1 || o.Log[0].Kind != files.OrderZipProduction || string(o.Log[0].Data) != string(zip[:4]) {
		t.Errorf("with another template the log has %v", o.Log)
	}
}

func TestReplay(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	folder := filepath.Join(decomp(t), "tests", "golden", "turn_1")
	open := func(orders []byte) (*Client, int, error) {
		return Open(Files{Universe: read(t, filepath.Join(folder, "GOLD.XY")), Turn: read(t, filepath.Join(folder, "GOLD.M1")), Orders: orders}, c.tables)
	}
	if !c.Command(engine.ObjectFleet, c.Game.Fleets[0].ID) {
		t.Fatal("no fleet")
	}
	c.AddWaypoint(engine.Point{X: c.At.X + 40, Y: c.At.Y})
	want := slices.Clone(c.Game.Fleets[0].Waypoints)
	again, message, err := open(c.Save(ownZip(c), false, 0))
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	if got := again.Game.Fleets[0].Waypoints; !slices.Equal(got, want) || len(again.Log()) != 1 || again.Changed {
		t.Errorf("after loading the waypoints are %v, not %v", got, want)
	}
	// The first change after loading does not replace an order of the earlier sitting.
	again.Command(engine.ObjectFleet, c.Game.Fleets[0].ID)
	again.ChangeWarp(-1)
	again.ChangeWarp(-1)
	if len(again.Log()) != 2 {
		t.Errorf("the log has %d orders", len(again.Log()))
	}
	c.log = append(c.log, files.DeleteWaypointOrder{Fleet: 400, Number: 1}.Encode())
	if _, message, err = open(c.Save(ownZip(c), false, 0)); message != files.MsgBadOrders || err == nil {
		t.Errorf("an order that cannot be carried out: %d %v", message, err)
	}
	if _, message, err = open([]byte("nothing")); message != files.MsgBadOrders || err == nil {
		t.Errorf("bad orders: %d %v", message, err)
	}
	if _, message, _ = Open(Files{}, c.tables); message != files.MsgBadUniverse {
		t.Errorf("no universe: %d", message)
	}
	if _, message, _ = Open(Files{Universe: read(t, filepath.Join(folder, "GOLD.XY"))}, c.tables); message != files.MsgDamaged {
		t.Errorf("no turn: %d", message)
	}
}

func TestExchanges(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	fleet, home := c.Game.Fleets[0], c.Me().HomePlanetID
	c.Command(engine.ObjectFleet, fleet.ID)
	expect := func(what string, want ...files.Order) {
		t.Helper()
		if fmt.Sprint(c.Log()) != fmt.Sprint(want) {
			t.Errorf("%s: the log has %v, not %v", what, c.Log(), want)
		}
		c.log = nil
	}
	f, p := c.CopyFleet(fleet.ID), c.CopyPlanet(home)
	f.Cargo[0] += 5
	f.Fuel -= 300
	c.SetFleet(f)
	expect("half of a transfer")
	p.SurfaceCargo[0] -= 5
	c.SetPlanet(p)
	expect("cargo", files.CargoOrder{From: fleet.ID, To: home, FromKind: engine.ObjectFleet, ToKind: engine.ObjectPlanet, Amounts: [5]int32{5, 0, 0, 0, -300}}.Encode())
	if c.Fleet.Cargo[0] != f.Cargo[0] {
		t.Error("the copy of the commanded fleet is old")
	}
	c.ToSpace() // nothing waits
	f.Cargo[0] -= 5
	c.SetFleet(f)
	c.ToSpace()
	expect("cargo into space", files.CargoOrder{From: fleet.ID, To: None, FromKind: engine.ObjectFleet, ToKind: engine.ObjectSpace, Amounts: [5]int32{-5}}.Encode())

	c.Game.MapObjects = append(c.Game.MapObjects, &engine.MapObject{IDKind: engine.MapObjectID(engine.KindPacket, 0, 1)})
	m := *c.Game.MapObjects[len(c.Game.MapObjects)-1]
	c.SetMapObject(&m)
	expect("a packet as it was")
	m.SetMineral(1, 7)
	c.SetMapObject(&m)
	for n := range f.Cargo {
		f.Cargo[n] += 0x20000
	}
	f.Fuel += 0x28000
	c.SetFleet(f)
	expect("a packet", files.CargoOrder{From: m.IDKind, To: fleet.ID, FromKind: engine.ObjectMapObject, ToKind: engine.ObjectFleet, Amounts: [5]int32{0, 7}}.Encode())
	for n := range f.Cargo {
		f.Cargo[n] -= 0x20000
	}
	f.Fuel -= 0x28000
	c.SetFleet(f)
	c.SetFleet(f) // without a change: the first half still waits
	c.ToSpace()
	broken := files.CargoOrder{From: fleet.ID, To: None, FromKind: engine.ObjectFleet, ToKind: engine.ObjectSpace, Amounts: [5]int32{-0x20000, -0x20000, -0x20000, -0x20000, -0x28000}}.Encode()
	broken.Kind = 0xfffd & 63 // QUIRK: the upper half of the fuel
	expect("five long amounts", broken)

	other := c.Game.CreateFleet(c.Player, home)
	a, b := c.CopyFleet(fleet.ID), c.CopyFleet(other.ID)
	slot := 0
	for a.ShipCount[slot] == 0 {
		slot++
	}
	a.ShipCount[slot]--
	b.ShipCount[slot]++
	c.SetFleet(a)
	c.SetFleet(b)
	counts := [16]int16{}
	counts[slot] = -1
	expect("ships", files.MoveShipsOrder{From: fleet.ID, To: other.ID, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet, Counts: counts}.Encode())
}

func TestProductionLog(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	home := c.Me().HomePlanetID
	c.Command(engine.ObjectPlanet, home)
	c.Game.PlanetByID(home).Queue = nil
	set := func(queue []engine.ProdItem) {
		p := c.CopyPlanet(home)
		p.Queue = queue
		c.SetPlanet(p)
	}
	first, second := []engine.ProdItem{engine.PackProdItem(engine.ProdMine, 3, engine.ProdClassPlanet)}, []engine.ProdItem{engine.PackProdItem(engine.ProdFactory, 1, engine.ProdClassPlanet)}
	set(nil)
	set(first)
	set(first)
	set(second) // says the same again with a newer value
	if len(c.Log()) != 1 || c.Planet.Queue[0] != second[0] {
		t.Errorf("the log has %v", c.Log())
	}
	set(nil)
	if len(c.Log()) != 2 || len(c.Log()[1].Data) != 2 {
		t.Errorf("without a queue the log has %v", c.Log())
	}
}

func TestLogOrders(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	field := &engine.MapObject{IDKind: engine.MapObjectID(engine.KindMinefield, c.Player, 1)}
	c.Game.MapObjects = append([]*engine.MapObject{field}, c.Game.MapObjects...)
	if err := c.Detonate(field.IDKind, true); err != nil || field.Detonating() != 1 {
		t.Error(err, field.Detonating())
	}
	if err := c.Detonate(field.IDKind, false); err != nil || field.Detonating() != 0 || len(c.Log()) != 2 {
		t.Error(err, field.Detonating(), len(c.Log()))
	}
	if c.takeBack(); len(c.Log()) != 1 {
		t.Error("the last order is still there")
	}
	if err := c.Do(files.DeleteWaypointOrder{Fleet: 400, Number: 1}); err == nil || len(c.Log()) != 1 {
		t.Error("an order for a fleet that does not exist was logged")
	}
	shown := 0
	c.Notify = func(text int, _ ...int) { shown = text }
	full := files.Order{Kind: 1, Data: make([]byte, 1000)}
	for range 32 {
		c.record(full)
	}
	if shown != files.MsgLogFull || len(c.Log()) != 33 {
		t.Errorf("message %d, %d orders", shown, len(c.Log()))
	}
}

func TestNewLegWarp(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.Command(engine.ObjectFleet, c.Game.Fleets[0].ID)
	c.Fleet.Fuel = 1000000 // enough for warp 9
	d := &c.Game.ShipDesigns[c.Player][0]
	engines := slices.IndexFunc(d.Slots[:], func(s engine.DesignSlot) bool { return s.Category == engine.PartsEngines })
	for item := uint8(0); c.Game.BestWarp(&c.Fleet, false) != 9; item++ {
		d.Slots[engines].Item = item
	}
	c.Fleet.Waypoints = c.Fleet.Waypoints[:1]
	for _, n := range []struct{ distance, warp, years uint16 }{{81, 9, 1}, {82, 7, 2}} {
		w := c.Fleet.Waypoints[0]
		w.X += n.distance
		setTarget(&w, place(&w), NearWaypoints, 1)
		c.Fleet.Waypoints = append(c.Fleet.Waypoints[:1], w)
		warp := c.legWarp(1)
		if years := (n.distance + warp*warp - 1) / (warp * warp); warp != n.warp || years != n.years {
			t.Errorf("a leg of %d ly gets warp %d, %d years", n.distance, warp, years)
		}
	}
}

// load_game goes on without a history file whose content is wrong, and says so. One
// with a header that does not fit the game is passed over in silence, and with one that is cut off no game is opened.
func TestDamagedHistory(t *testing.T) {
	folder := filepath.Join(decomp(t), "tests", "golden", richYear)
	f := Files{Universe: read(t, filepath.Join(folder, "GOLD.XY")), Turn: read(t, filepath.Join(folder, "GOLD.M1"))}
	history := read(t, filepath.Join(folder, "GOLD.H1"))
	wrong := bytes.Clone(history)
	wrong[19] ^= 1 << 2 // another type for the first block behind the header
	known := map[string]int{}
	for _, test := range []struct {
		name    string
		history []byte
		bad     bool
	}{{"none", nil, false}, {"good", history, false}, {"wrong", wrong, true}, {"cut in the header", history[:10], false}, {"empty", []byte{}, false}, {"no history", f.Turn, false}} {
		f.History = test.history
		c, message, err := Open(f, gameTables(t))
		if err != nil || message != files.NoMessage || c.Extras.BadHistory != test.bad {
			t.Fatalf("%s: message %d, %v", test.name, message, err)
		}
		for n := range c.Game.Planets {
			if c.Game.Planets[n].InfoLevel != 0 {
				known[test.name]++
			}
		}
	}
	if known["wrong"] != known["none"] || known["wrong"] >= known["good"] {
		t.Errorf("planets known: %v", known)
	}
	for _, size := range []int{18, 40, len(history) - 1} { // between two blocks, and inside of one
		f.History = history[:size]
		if c, message, err := Open(f, gameTables(t)); c != nil || message != files.MsgCannotOpen || !errors.Is(err, files.ErrHistoryCut) {
			t.Errorf("cut after %d bytes: message %d, %v", size, message, err)
		}
	}
}
