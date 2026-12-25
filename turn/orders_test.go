package turn

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// The fleets of orderGame. All are at planet 1, but far is at planet 0.
const (
	first, second, far, foreign = 0, 1, 2, 1 << 9
	ownField                    = engine.KindMinefield << 13
	foreignField                = ownField | 1<<9
	packet                      = engine.KindPacket << 13
	theHull, theFort            = 0, engine.FirstStarbaseHull
)

// orderGame is a game of two players with something for every order to change.
func orderGame() (*engine.Game, *files.Tables) {
	data := &gamedata.Data{}
	data.Hulls.Ships = make([]gamedata.Hull, 32)
	data.Hulls.Starbases = make([]gamedata.Hull, 5)
	for n := range data.Hulls.Ships {
		data.Hulls.Ships[n].Hold, data.Hulls.Ships[n].Fuel, data.Hulls.Ships[n].Armor = 100, 300, 25
		data.Hulls.Ships[n].Slots = []gamedata.HullSlot{{Categories: engine.PartsEngines, Max: 1}, {Categories: engine.PartsArmor | engine.PartsMechanical | engine.PartsElectrical, Max: 2}}
	}
	for n := range data.Hulls.Starbases {
		data.Hulls.Starbases[n].Slots = []gamedata.HullSlot{{Categories: engine.PartsEngines | engine.PartsElectrical, Max: 1}}
	}
	data.Parts[gamedata.PartArmor] = make([]gamedata.Part, 1)
	data.Parts[gamedata.PartMechanical] = make([]gamedata.Part, 2)
	data.Parts[gamedata.PartElectrical] = make([]gamedata.Part, 17)
	data.Parts[gamedata.PartEngines] = make([]gamedata.Part, 2)
	g := &engine.Game{Data: data, Random: engine.Random{A: 12345, B: 67890}}
	g.Header.PlayerCount, g.Header.PlanetCount = 2, 3
	g.Positions = []engine.Point{{X: 1000, Y: 1000}, {X: 1200, Y: 1200}, {X: 1300, Y: 1300}}
	for player := range uint16(2) {
		for n := range g.ShipDesigns[player] {
			g.ShipDesigns[player][n] = theDesign(n, theHull)
			g.ShipDesigns[player][n].Flags |= engine.DesignFree
		}
		for n := range g.StarbaseDesigns[player] {
			g.StarbaseDesigns[player][n] = theDesign(engine.StarbaseDesignBase+n, theFort)
			g.StarbaseDesigns[player][n].Flags |= engine.DesignFree
		}
		for n := range 2 {
			g.ShipDesigns[player][n].Flags &^= engine.DesignFree
			g.StarbaseDesigns[player][n].Flags &^= engine.DesignFree
			g.BattlePlans[player] = append(g.BattlePlans[player], engine.BattlePlan{OwnerAndNumber: uint8(int(player) | n<<4)})
		}
		p := &g.Players[player]
		p.StatusFlags = engine.PlayerStatusComputer // hears of nothing, as there are no message tables
		p.DesignCount = 2
		p.AddStarbaseDesigns(2)
	}
	for n, owner := range []uint16{0, 1, engine.None} {
		g.Planets = append(g.Planets, engine.Planet{ID: uint16(n), Owner: owner, SurfaceCargo: [4]uint32{100, 200, 300, 50}})
	}
	for _, at := range []struct{ id, planet uint16 }{{first, 1}, {second, 1}, {far, 0}, {foreign, 1}} {
		f := g.CreateFleet(at.id>>9, at.planet)
		f.ShipCount[0], f.Cargo, f.Fuel, f.BattlePlan = 10, [4]uint32{100, 100, 100, 100}, 1000, 1
		g.ShipDesigns[f.Owner][0].TotalRemaining += 10
	}
	for _, id := range []uint16{ownField, foreignField, packet} {
		g.MapObjects = append(g.MapObjects, &engine.MapObject{IDKind: id, X: 1200, Y: 1200, Data: [5]uint16{0, 50, 50, 50, 20}})
	}
	tables := &files.Tables{Data: data}
	for range 37 {
		tables.Hulls = append(tables.Hulls, files.Hull{Name: "Hull"})
	}
	return g, tables
}

func theDesign(number int, hull uint16) engine.ShipDesign {
	d := engine.ShipDesign{Hull: hull, Version: engine.InfoLevelEverything, Flags: uint8(number) << engine.DesignNumberShift, SlotCount: 1}
	d.Slots[0] = engine.DesignSlot{Category: engine.PartsEngines, Item: 1, Count: 1}
	return d
}

func cargo(fromKind uint8, from uint16, toKind uint8, to uint16, amounts ...int32) files.CargoOrder {
	c := files.CargoOrder{From: from, To: to, FromKind: fromKind, ToKind: toKind}
	copy(c.Amounts[:], amounts)
	return c
}

func shipMove(from, to uint16, counts ...int16) files.MoveShipsOrder {
	c := files.MoveShipsOrder{From: from, To: to, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet}
	copy(c.Counts[:], counts)
	return c
}

func newWaypoint(kind, target uint16) engine.Waypoint {
	return engine.Waypoint{X: 1300, Y: 1300, TargetID: target, Flags: kind | 5<<engine.WaypointWarpShift | engine.WaypointKeepsPlace}
}

func ship(quantity, item, percent uint16) engine.ProdItem {
	return engine.PackProdItem(item, quantity, engine.ProdClassShip).WithPercent(percent)
}

// play carries out orders of player 0 as the host does.
func play(g *engine.Game, t *files.Tables, strict bool, commands ...files.Command) (*year, []Rejected) {
	y := newYear(g, t, Options{StrictOrders: strict})
	var log []files.Order
	for _, c := range commands {
		log = append(log, c.Encode())
	}
	return y, y.applyOrders(0, log)
}

const (
	fleet, planet, space, object = engine.ObjectFleet, engine.ObjectPlanet, engine.ObjectSpace, engine.ObjectMapObject
)

func TestOrderEachKind(t *testing.T) {
	name := engine.BattlePlan{OwnerAndNumber: 1 << 4, Flags: 6, Targets: 0x88, AttackWho: 3}
	design := theDesign(3, 4)
	base := theDesign(engine.StarbaseDesignBase+4, theFort+1)
	seen := map[uint8]bool{}
	for _, c := range []struct {
		name  string
		order files.Command
		have  func(g *engine.Game) any
		want  any
	}{
		{"cargo in bytes", cargo(fleet, first, planet, 2, -10, 0, 20), func(g *engine.Game) any {
			return [2][4]uint32{g.FleetByID(first).Cargo, g.Planets[2].SurfaceCargo}
		}, [2][4]uint32{{90, 100, 120, 100}, {110, 200, 280, 50}}},
		{"cargo in words", cargo(fleet, first, planet, 2, 0, 200), func(g *engine.Game) any {
			return [2]uint32{g.FleetByID(first).Cargo[1], g.Planets[2].SurfaceCargo[1]}
		}, [2]uint32{300, 0}},
		{"cargo in longs, more than there is", cargo(fleet, first, space, 0, -40000), func(g *engine.Game) any { return g.FleetByID(first).Cargo }, [4]uint32{0, 100, 100, 100}},
		{"cargo from the planet", cargo(planet, 0, fleet, far, -60), func(g *engine.Game) any {
			return [2]uint32{g.Planets[0].SurfaceCargo[0], g.FleetByID(far).Cargo[0]}
		}, [2]uint32{40, 160}},
		{"cargo of a packet", cargo(fleet, first, object, packet, 30), func(g *engine.Game) any {
			return [2]int32{int32(g.FleetByID(first).Cargo[0]), int32(g.MapObjectByID(packet).Mineral(0))}
		}, [2]int32{130, 20}},
		{"fuel", cargo(fleet, first, fleet, second, 0, 0, 0, 0, -70), func(g *engine.Game) any {
			return [2]uint32{g.FleetByID(first).Fuel, g.FleetByID(second).Fuel}
		}, [2]uint32{930, 1070}},
		{"add waypoint", files.WaypointOrder{Add: true, Fleet: first, Number: 1, Waypoint: newWaypoint(engine.WaypointPlanet, 2)}, func(g *engine.Game) any {
			return g.FleetByID(first).Waypoints[1:]
		}, []engine.Waypoint{{X: 1300, Y: 1300, TargetID: 2, Flags: engine.WaypointPlanet | 5<<engine.WaypointWarpShift}}},
		{"change waypoint", files.WaypointOrder{Fleet: first, Waypoint: engine.Waypoint{X: 1, Y: 2, Flags: engine.WaypointSpace}}, func(g *engine.Game) any {
			return g.FleetByID(first).Waypoints
		}, []engine.Waypoint{{X: 1, Y: 2, Flags: engine.WaypointSpace}}},
		{"repeat", files.RepeatOrder{Fleet: first, Value: 1}, func(g *engine.Game) any { return g.FleetByID(first).Flags }, uint8(engine.FleetRepeatsOrders)},
		{"task", files.WaypointTaskOrder{Fleet: first, Task: 9}, func(g *engine.Game) any { return g.FleetByID(first).Waypoints[0].Flags }, uint16(engine.WaypointPlanet | engine.WaypointNotDone | 9)},
		{"move ships", shipMove(first, second, -4), func(g *engine.Game) any {
			a, b := g.FleetByID(first), g.FleetByID(second)
			return [4]uint32{uint32(a.ShipCount[0]), a.Fuel, uint32(b.ShipCount[0]), b.Cargo[0]}
		}, [4]uint32{6, 600, 14, 140}},
		{"split", files.SplitFleetOrder{Fleet: far}, func(g *engine.Game) any {
			f := g.FleetByID(3)
			return []any{f.PlanetID, f.BattlePlan, f.Waypoints, f.ShipCount[0], g.Players[0].FleetCount(), g.FleetByID(far).LastMove & engine.LastMoveSplit}
		}, []any{uint16(0), uint8(1), []engine.Waypoint{{X: 1000, Y: 1000, Flags: engine.WaypointPlanet | engine.WaypointNotDone}}, uint16(0), uint16(4), uint8(engine.LastMoveSplit)}},
		{"new design", files.DesignOrder{Number: 3, Design: design}, func(g *engine.Game) any {
			d := &g.ShipDesigns[0][3]
			return [5]uint16{d.Hull, d.Strength, uint16(g.Players[0].DesignCount), g.Players[0].StarbaseDesignCount(), uint16(d.Flags & engine.DesignFree)}
		}, [5]uint16{4, 25, 3, 2, 0}},
		{"new starbase", files.DesignOrder{Number: engine.StarbaseDesignBase + 4, Design: base}, func(g *engine.Game) any {
			return [3]uint16{g.StarbaseDesigns[0][4].Hull, uint16(g.Players[0].DesignCount), g.Players[0].StarbaseDesignCount()}
		}, [3]uint16{theFort + 1, 2, 3}},
		{"delete design", files.DesignOrder{Number: 0, Delete: true}, func(g *engine.Game) any {
			return []any{len(g.Fleets), g.Players[0].FleetCount(), g.Players[0].DesignCount, g.ShipDesigns[0][0].IsFree()}
		}, []any{1, uint16(0), uint8(1), true}},
		{"production", files.ProductionOrder{Planet: 0, Queue: []engine.ProdItem{ship(3, 1, 0)}}, func(g *engine.Game) any { return g.Planets[0].Queue }, []engine.ProdItem{ship(3, 1, 0)}},
		{"battle plan", files.BattlePlanOrder{Plan: name}, func(g *engine.Game) any { return g.BattlePlans[0][1] }, name},
		{"research", files.ResearchOrder{Percent: 100, Fields: 0x75}, func(g *engine.Game) any {
			return [2]uint8{uint8(g.Players[0].ResearchPercent), g.Players[0].ResearchFields}
		}, [2]uint8{100, 0x75}},
		{"planet settings", files.PlanetSettingsOrder{Planet: 0, Settings: 1 | 0x1402<<1 | 3<<15}, func(g *engine.Game) any {
			p := &g.Planets[0]
			return [3]uint32{p.Installations2 & engine.PlanetLeftoverResearchOnly, uint32(p.DriverTarget), uint32(p.RouteTarget)}
		}, [3]uint32{engine.PlanetLeftoverResearchOnly, 0x1402 & (engine.TargetPlanetMask | engine.TargetWarpMask), 3}},
		{"password", files.PasswordOrder{Hash: 77}, func(g *engine.Game) any { return g.Players[0].Password }, uint32(77)},
		{"merge", files.MergeFleetsOrder{Fleets: []uint16{first}}, func(g *engine.Game) any {
			f := g.FleetByID(first)
			return []any{f.ShipCount[0], f.Cargo, f.Fuel, g.FleetByID(second) == nil, len(g.Fleets)}
		}, []any{uint16(20), [4]uint32{200, 200, 200, 200}, uint32(2000), true, 3}},
		{"relations", files.RelationsOrder{Relations: []uint8{1, 2}}, func(g *engine.Game) any { return g.Players[0].Relations[:3] }, []uint8{1, 2, 0}},
		{"fleet plan", files.FleetPlanOrder{Fleet: first, Plan: 0}, func(g *engine.Game) any { return g.FleetByID(first).BattlePlan }, uint8(0)},
		{"detonate", files.DetonateOrder{Object: ownField, Value: 1}, func(g *engine.Game) any { return g.MapObjectByID(ownField).Detonating() }, uint8(1)},
		{"name", files.FleetNameOrder{Fleet: first, Kind: engine.ObjectFleet, Name: "Vanguard"}, func(g *engine.Game) any { return g.FleetByID(first).Name }, "Vanguard"},
		{"default production", files.ZipProductionOrder{Data: []byte{5, 6}}, func(g *engine.Game) any { return g.Players[0].ZipProduction[:3] }, []uint8{5, 6, 0}},
	} {
		g, tables := orderGame()
		_, rejected := play(g, tables, false, c.order)
		if len(rejected) != 0 {
			t.Errorf("%s: %v", c.name, rejected[0])
			continue
		}
		if have := c.have(g); !reflect.DeepEqual(have, c.want) {
			t.Errorf("%s: %v, want %v", c.name, have, c.want)
		}
		seen[c.order.Encode().Kind] = true
	}

	g, tables := orderGame()
	at := engine.Waypoint{X: 7, Flags: engine.WaypointSpace}
	add := files.WaypointOrder{Add: true, Fleet: first, Number: 1, Waypoint: at}
	_, rejected := play(g, tables, false, add, add, add, files.DeleteWaypointOrder{Fleet: first, Number: 0, Two: true}, files.DeleteWaypointOrder{Fleet: first, Number: 1})
	if len(rejected) != 0 || !slices.Equal(g.FleetByID(first).Waypoints, []engine.Waypoint{at}) {
		t.Errorf("delete waypoints: %v, %v", rejected, g.FleetByID(first).Waypoints)
	}
	seen[files.OrderDeleteWaypoint] = true

	for _, kind := range []uint8{1, 2, 3, 4, 5, 10, 11, 23, 24, 25, 27, 29, 30, 34, 35, 36, 37, 38, 42, 43, 44, 46} {
		if !seen[kind] {
			t.Errorf("no test of order %d", kind)
		}
	}
}

// unchanged tells whether g is still what orderGame gave.
func unchanged(g *engine.Game) bool {
	fresh, _ := orderGame()
	return reflect.DeepEqual(g, fresh)
}

// Orders that the original refuses too, and those that would lead it behind its tables.
func TestOrderRefused(t *testing.T) {
	plan := func(b engine.BattlePlan) files.Command { return files.BattlePlanOrder{Plan: b} }
	broken := func(change func(d *engine.ShipDesign)) files.Command {
		d := theDesign(3, theHull)
		change(&d)
		return files.DesignOrder{Number: 3, Design: d}
	}
	for _, c := range []struct {
		order files.Command
		want  error
	}{
		{cargo(fleet, 9, planet, 1, 1), errNoFleet},
		{cargo(planet, 9, fleet, first, 1), errNoFleet},
		{cargo(fleet, first, fleet, 9, 1), errNoFleet},
		{cargo(fleet, first, object, 511, 1), errNoFleet},
		{cargo(object, packet, fleet, first, 1), errNoObject},
		{files.DeleteWaypointOrder{Fleet: 9}, errNoFleet},
		{files.DeleteWaypointOrder{Fleet: first}, errNoWaypoint},
		{files.DeleteWaypointOrder{Fleet: first, Number: 1}, errNoWaypoint},
		{files.WaypointOrder{Fleet: 9}, errNoFleet},
		{files.WaypointOrder{Fleet: first, Number: 1}, errNoWaypoint},
		{files.WaypointOrder{Add: true, Fleet: first, Number: 2}, errNoWaypoint},
		{files.WaypointOrder{Fleet: first, Waypoint: newWaypoint(engine.WaypointPlanet, 3)}, errNoTarget},
		{files.RepeatOrder{Fleet: 9}, errNoFleet},
		{files.WaypointTaskOrder{Fleet: first, Waypoint: 1}, errNoWaypoint},
		{files.WaypointTaskOrder{Fleet: first, Task: 10}, errNoWaypoint},
		{shipMove(first, 9, -1), errNoFleet},
		{shipMove(first, foreign, -1), errOwners},
		{files.MoveShipsOrder{FromKind: planet, ToKind: fleet, To: first}, errNoFleet},
		{files.SplitFleetOrder{Fleet: 9}, errNoFleet},
		{files.DesignOrder{Player: 1, Number: 3, Delete: true}, errNotOwn},
		{files.DesignOrder{Number: 0, Design: theDesign(0, theHull)}, errDesign}, // it has ships
		{broken(func(d *engine.ShipDesign) { d.Hull = theFort }), errDesign},
		{broken(func(d *engine.ShipDesign) { d.TotalRemaining = 1 }), errDesign},
		{broken(func(d *engine.ShipDesign) { d.Flags |= engine.DesignFree }), errDesign},
		{broken(func(d *engine.ShipDesign) { d.Slots[0].Item = 2 }), errDesign},
		{files.ProductionOrder{Planet: 9}, errNoPlanet},
		{files.ProductionOrder{Planet: 1}, errNotOwn},
		{files.ProductionOrder{Planet: 0, Queue: []engine.ProdItem{ship(1, 26, 0)}}, errItem},
		{plan(engine.BattlePlan{OwnerAndNumber: 1}), errPlan},
		{plan(engine.BattlePlan{OwnerAndNumber: 3 << 4}), errPlan},
		{plan(engine.BattlePlan{Flags: 7}), errPlan},
		{plan(engine.BattlePlan{Targets: 9}), errPlan},
		{plan(engine.BattlePlan{Targets: 9 << 4}), errPlan},
		{plan(engine.BattlePlan{Flags: engine.BattlePlanDeleted}), errPlan},
		{plan(engine.BattlePlan{Flags: engine.BattlePlanDeleted, OwnerAndNumber: 2 << 4}), errPlan},
		{files.ResearchOrder{Percent: 101}, errResearch},
		{files.ResearchOrder{Percent: 128}, errResearch},
		{files.ResearchOrder{Fields: 6}, errResearch},
		{files.ResearchOrder{Fields: 8 << 4}, errResearch},
		{files.PlanetSettingsOrder{Planet: 9}, errNoPlanet},
		{files.PlanetSettingsOrder{Planet: 1}, errNotOwn},
		{files.PlanetSettingsOrder{Settings: 4 << 1}, errNoTarget},
		{files.PlanetSettingsOrder{Settings: 4 << 15}, errNoTarget},
		{files.MergeFleetsOrder{Fleets: []uint16{9}}, errNoFleet},
		{files.MergeFleetsOrder{Fleets: []uint16{foreign}}, errAlone},
		{files.RelationsOrder{Relations: []uint8{1}}, errRelations},
		{files.FleetPlanOrder{Fleet: first, Plan: 2}, errPlan},
		{files.DetonateOrder{Object: packet}, errNoObject},
		{files.DetonateOrder{Object: 511}, errNoObject},
		{files.FleetNameOrder{Fleet: 9, Name: "x"}, errNoFleet},
	} {
		g, tables := orderGame()
		_, rejected := play(g, tables, false, c.order)
		if len(rejected) != 1 || !errors.Is(rejected[0], c.want) {
			t.Errorf("%T %+v: %v, want %v", c.order, c.order, rejected, c.want)
		}
		if !unchanged(g) {
			t.Errorf("%T %+v: the game changed", c.order, c.order)
		}
	}
	g, tables := orderGame()
	y := newYear(g, tables, Options{})
	if r := y.applyOrders(0, []files.Order{{Kind: 99}, {Kind: files.OrderRepeat, Data: []byte{1}}}); len(r) != 1 || r[0].Number != 1 || !unchanged(g) {
		t.Errorf("an unknown and a short order: %v", r)
	} else if text := r[0].Error(); !strings.HasPrefix(text, "turn: order 1 of player 0: ") {
		t.Error(text)
	}
	// Nothing to do is no error.
	if _, r := play(g, tables, false, cargo(fleet, first, fleet, foreign|5, 1), files.DesignOrder{Number: 9, Delete: true},
		plan(engine.BattlePlan{OwnerAndNumber: 1, Flags: engine.BattlePlanDeleted})); len(r) != 0 || !unchanged(g) {
		t.Errorf("orders without effect: %v", r)
	}
	// Two ids of which only the first exists.
	g, tables = orderGame()
	if _, r := play(g, tables, false, files.MergeFleetsOrder{Fleets: []uint16{first, 9}}); len(r) != 1 || !errors.Is(r[0], errAlone) {
		t.Errorf("merging one fleet: %v", r)
	}
}

func TestOrderLimits(t *testing.T) {
	g, tables := orderGame()
	f := g.FleetByID(first)
	f.Waypoints = make([]engine.Waypoint, mostWaypoints)
	if _, r := play(g, tables, false, files.WaypointOrder{Add: true, Fleet: first}); len(r) != 1 || !errors.Is(r[0], errFull) || len(f.Waypoints) != mostWaypoints {
		t.Errorf("one waypoint more: %v", r)
	}
	split := make([]files.Command, engine.MaxFleetsPerPlayer-3+1)
	for n := range split {
		split[n] = files.SplitFleetOrder{Fleet: far}
	}
	if _, r := play(g, tables, false, split...); len(r) != 1 || r[0].Number != len(split)-1 || !errors.Is(r[0], errFull) || g.Players[0].FleetCount() != engine.MaxFleetsPerPlayer {
		t.Errorf("one fleet more: %v", r)
	}
	g, tables = orderGame()
	y := newYear(g, tables, Options{})
	g.Landings = make([]engine.Landing, 1000)
	g.Landings[0].Fleet = far
	r := y.applyOrders(0, []files.Order{cargo(fleet, first, planet, 1, 0, 0, 0, -5).Encode()})
	if len(r) != 1 || !errors.Is(r[0], errFull) || len(g.Landings) != 1000 {
		t.Errorf("one landing more: %v", r)
	}
	g.Landings = g.Landings[:999]
	r = y.applyOrders(0, []files.Order{cargo(fleet, first, planet, 1, 0, 0, 0, -5).Encode()})
	if len(r) != 0 || len(g.Landings) != 1000 {
		t.Errorf("the last landing: %v", r)
	}
}

// change_production in order_log.c copies the entries as they are and checks neither their number nor their
// quantities; only keep_progress changes them.
func TestOrderQueueLimits(t *testing.T) {
	g, tables := orderGame()
	queue := make([]engine.ProdItem, 41)
	for n := range queue {
		queue[n] = ship(1023, uint16(n%16), 0)
	}
	if _, r := play(g, tables, false, files.ProductionOrder{Planet: 0, Queue: slices.Clone(queue)}); len(r) != 0 || !slices.Equal(g.Planets[0].Queue, queue) {
		t.Errorf("%v, queue %v", r, g.Planets[0].Queue)
	}
	if _, r := play(g, tables, true, files.ProductionOrder{Planet: 0}); len(r) != 0 || g.Planets[0].Queue != nil {
		t.Errorf("no queue: %v, %v", r, g.Planets[0].Queue)
	}
}

func TestOrderKeepsProgress(t *testing.T) {
	old := []engine.ProdItem{ship(1, 0, 40), ship(1, 1, 0), ship(2, 0, 30)}
	order := []engine.ProdItem{ship(1, 1, 99), ship(5, 0, 40), ship(1, 0, 40), ship(1, 0, 7)}
	for _, c := range []struct {
		strict      bool
		order, want []engine.ProdItem
	}{
		{false, order, []engine.ProdItem{ship(1, 1, 0), ship(5, 0, 40), ship(1, 0, 40), ship(1, 0, 0)}},
		// a percentage that was not there is a lie
		{true, order, []engine.ProdItem{ship(1, 1, 0), ship(5, 0, 40), ship(1, 0, 30), ship(1, 0, 0)}},
		{true, []engine.ProdItem{ship(1, 0, 99)}, []engine.ProdItem{ship(1, 0, 40)}},
		{false, []engine.ProdItem{ship(1, 0, 99)}, []engine.ProdItem{ship(1, 0, 99)}},
		{true, []engine.ProdItem{ship(2, 0, 30), ship(1, 0, 40)}, []engine.ProdItem{ship(2, 0, 30), ship(1, 0, 40)}},
	} {
		g, tables := orderGame()
		g.Planets[0].Queue = slices.Clone(old)
		if _, r := play(g, tables, c.strict, files.ProductionOrder{Planet: 0, Queue: c.order}); len(r) != 0 || !slices.Equal(g.Planets[0].Queue, c.want) {
			t.Errorf("strict %v: %v, queue %x, want %x", c.strict, r, g.Planets[0].Queue, c.want)
		}
	}
}

// QUIRK: the original does not look whose fleet it is. With StrictOrders such an order is dropped.
func TestOrderForeignFleet(t *testing.T) {
	w := files.WaypointOrder{Add: true, Fleet: foreign, Number: 1, Waypoint: newWaypoint(engine.WaypointPlanet, 2)}
	g, tables := orderGame()
	if _, r := play(g, tables, false, w); len(r) != 0 || len(g.FleetByID(foreign).Waypoints) != 2 {
		t.Errorf("as the original: %v, %v", r, g.FleetByID(foreign).Waypoints)
	}
	for _, order := range []files.Command{
		w,
		files.WaypointOrder{Fleet: foreign},
		files.DeleteWaypointOrder{Fleet: foreign},
		files.RepeatOrder{Fleet: foreign, Value: 1},
		files.WaypointTaskOrder{Fleet: foreign, Task: 1},
		files.SplitFleetOrder{Fleet: foreign},
		files.FleetPlanOrder{Fleet: foreign},
		files.FleetNameOrder{Fleet: foreign, Name: "mine"},
		files.MergeFleetsOrder{Fleets: []uint16{first, foreign}},
		files.DetonateOrder{Object: foreignField, Value: 1},
		shipMove(foreign, first, -5),
	} {
		g, tables := orderGame()
		if _, r := play(g, tables, true, order); len(r) != 1 || !errors.Is(r[0], errNotOwn) || !unchanged(g) {
			t.Errorf("%T: %v, unchanged %v", order, r, unchanged(g))
		}
	}
}

func TestOrderCargoCannotRob(t *testing.T) {
	for _, c := range []struct {
		order files.Command
		want  error
	}{
		{cargo(fleet, first, fleet, foreign, 50), errNotOwn},
		{cargo(fleet, foreign, fleet, first, -50), errNotOwn},
		{cargo(planet, 1, fleet, first, -50), errNotOwn},
		{cargo(fleet, first, planet, 1, 50), errNotOwn},
		{cargo(fleet, first, planet, 1, 0, 0, 0, 5), errNotOwn},
		{cargo(fleet, first, planet, 2, 0, 0, 0, 5), errNotOwn},
		{cargo(fleet, first, space, 0, 5), errNotThere},
		{cargo(fleet, first, fleet, first, -5), errSame},
		{shipMove(first, first, -5), errSame},
		{shipMove(first, second, -11), errNotThere},
		{shipMove(first, second, 11), errNotThere},
		{shipMove(first, 9, 1), errNoFleet},
		{cargo(fleet, 9, planet, 1, 1), errNoFleet},
	} {
		g, tables := orderGame()
		if _, r := play(g, tables, true, c.order); len(r) != 1 || !errors.Is(r[0], c.want) || !unchanged(g) {
			t.Errorf("%+v: %v, want %v; unchanged %v", c.order, r, c.want, unchanged(g))
		}
	}
	// QUIRK: the original does it.
	g, tables := orderGame()
	if _, r := play(g, tables, false, cargo(fleet, first, fleet, foreign, 50)); len(r) != 0 || g.FleetByID(first).Cargo[0] != 150 || g.FleetByID(foreign).Cargo[0] != 50 {
		t.Errorf("as the original: %v", r)
	}
}

// What an honest client never writes and what would end the program of the host, or leave a game that no one can open.
func TestOrdersThatWouldBreakTheGame(t *testing.T) {
	lived := func(g *engine.Game) {
		g.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
		g.Planets[0].Flags |= engine.PlanetHasStarbase
		g.Planets[0].StarbaseLow = g.Planets[0].StarbaseLow&^engine.StarbaseDesignMask | 1
	}
	nothing := func(*engine.Game) {}
	at := func(x uint16) files.Command {
		return files.WaypointOrder{Fleet: first, Waypoint: engine.Waypoint{X: x, Y: 1200, TargetID: 1, Flags: engine.WaypointPlanet}}
	}
	remove := func(slot uint8) files.Command {
		return files.DesignOrder{Number: engine.StarbaseDesignBase + slot, Delete: true}
	}
	for n, c := range []struct {
		prepare      func(*engine.Game)
		order        files.Command
		want, strict error
	}{
		{nothing, at(1200), nil, nil},
		{nothing, at(1201), nil, errElsewhere},
		{lived, remove(1), nil, errLivedIn},
		{lived, remove(0), nil, nil},
		{nothing, remove(1), nil, nil},
		{nothing, files.ZipProductionOrder{Data: []byte{1, 12}}, nil, nil},
		{nothing, files.ZipProductionOrder{Data: []byte{1, 13}}, errItem, errItem},
	} {
		for strict, want := range map[bool]error{false: c.want, true: c.strict} {
			g, tables := orderGame()
			c.prepare(g)
			_, r := play(g, tables, strict, c.order)
			if want == nil && len(r) != 0 || want != nil && (len(r) != 1 || !errors.Is(r[0], want)) {
				t.Errorf("order %d, strict %v: %v, want %v", n, strict, r, want)
			}
		}
	}
}

// Colonists for a planet of another player land when the turn is made; until then they can go back on board.
func TestOrderLandings(t *testing.T) {
	land := func(n int32) files.Command { return cargo(fleet, first, planet, 1, 0, 0, 0, n) }
	g, tables := orderGame()
	g.Positions[2] = g.Positions[1]
	_, r := play(g, tables, true, land(-30), land(-20), land(10), cargo(fleet, first, planet, 2, 0, 0, 0, -5), land(41))
	want := []engine.Landing{{Fleet: first, Owner: 0, Planet: 1, Flags: engine.LandingMaySettle, Colonists: 40}, {Fleet: first, Owner: 0, Planet: 2, Colonists: 5}}
	if len(r) != 1 || r[0].Number != 4 || !reflect.DeepEqual(g.Landings, want) || g.FleetByID(first).Cargo[engine.CargoColonists] != 55 || g.Planets[1].SurfaceCargo[engine.CargoColonists] != 50 {
		t.Errorf("%v, landings %+v, fleet %v", r, g.Landings, g.FleetByID(first).Cargo)
	}
}

// What was given to another player this year can be taken back, from the list of gifts and not from the cargo.
func TestOrderGifts(t *testing.T) {
	for _, strict := range []bool{false, true} {
		g, tables := orderGame()
		y := newYear(g, tables, Options{StrictOrders: strict})
		g.ForeignTransfers = []engine.ForeignTransfer{
			{From: first, To: 2, Kinds: planet<<4 | fleet, Amounts: [5]int32{500}},
			{From: second, To: foreign, Kinds: fleet<<4 | fleet, Amounts: [5]int32{30}},
			{From: far, To: foreign, Kinds: fleet<<4 | fleet, Amounts: [5]int32{25}},
		}
		r := y.applyOrders(0, []files.Order{cargo(fleet, first, fleet, foreign, 40).Encode(), cargo(fleet, first, fleet, foreign, 20).Encode()})
		gifts := [3]int32{g.ForeignTransfers[0].Amounts[0], g.ForeignTransfers[1].Amounts[0], g.ForeignTransfers[2].Amounts[0]}
		want, wantGifts, rejected := [2]uint32{160, 95}, [3]int32{500, 0, 0}, 0
		if strict {
			want, wantGifts, rejected = [2]uint32{140, 100}, [3]int32{500, 0, 15}, 1
		}
		if have := [2]uint32{g.FleetByID(first).Cargo[0], g.FleetByID(foreign).Cargo[0]}; len(r) != rejected || gifts != wantGifts || have != want {
			t.Errorf("strict %v: %v, gifts %v, cargo %v", strict, r, gifts, have)
		}
	}
}

// QUIRK: what the other thing has no room for is lost.
func TestOrderShortages(t *testing.T) {
	const f = aboutTheFleet
	for _, c := range []struct {
		name        string
		order       files.CargoOrder
		message     Message
		left, given uint32 // ironium of the fleet and of the other thing
	}{
		{"less than ordered on board", cargo(fleet, first, planet, 1, -150), about(msgNotAllMoved, f, f, 0xffce, 0, 0xff6a), 0, 200},
		{"no room in the other fleet", cargo(fleet, second, fleet, first, -80), about(msgNotAllMoved, f|second, f|second, 20, 0, 80), 20, 160},
		{"part of a packet", cargo(fleet, first, object, packet, 60), about(msgPacketGaveLess, f, first, 0, 50, 0), 150, 0},
		{"a full packet", cargo(fleet, first, object, packet, -60), about(msgPacketGaveLess, f, first, 0, 0xffce, 0), 40, 100},
		{"a packet has no colonists", cargo(fleet, first, object, packet, 0, 0, 0, -6), about(msgPacketGaveNothing, f, first, 3, 0, 3), 100, 50},
	} {
		g, tables := orderGame()
		g.FleetByID(first).Cargo[1] = 640
		var got []Message
		if err := ApplyOrder(g, tables, 0, c.order.Encode(), func(player, id, subject uint16, values ...uint16) {
			got = append(got, Message{player, files.Message{ID: id, Subject: subject, Values: values}})
		}); err != nil {
			t.Error(err)
		}
		other := uint32(0)
		switch c.order.ToKind {
		case planet:
			other = g.Planets[1].SurfaceCargo[0]
		case fleet:
			other = g.FleetByID(c.order.To).Cargo[0]
		case object:
			other = uint32(g.MapObjectByID(packet).Mineral(0))
		}
		if have := g.FleetByID(c.order.From).Cargo[0]; have != c.left || other != c.given || !reflect.DeepEqual(got, []Message{c.message}) {
			t.Errorf("%s: %d and %d, messages %+v, want %+v", c.name, have, other, got, c.message)
		}
	}
}

func about(id, subject uint16, values ...uint16) Message {
	return Message{0, files.Message{ID: id, Subject: subject, Values: values}}
}

func TestOrderShipCuts(t *testing.T) {
	for _, c := range []struct {
		ships uint16
		by    int32
		want  uint16
	}{{5, -6, 0}, {5, -5, 0}, {5, 6, 11}, {32760, 5, 32765}, {32760, 6, 32765}, {32760, 7, 32765}, {32760, 32767, 32765}} {
		if changeShips(&c.ships, c.by); c.ships != c.want {
			t.Errorf("by %d: %d, want %d", c.by, c.ships, c.want)
		}
	}
	// All ships go: the fleet too, and waypoints that lead to it lead to the other one.
	g, tables := orderGame()
	g.FleetByID(far).Waypoints[0] = newWaypoint(engine.WaypointFleet, first)
	if _, r := play(g, tables, true, shipMove(first, second, -10)); len(r) != 0 || g.FleetByID(first) != nil || g.FleetByID(second).ShipCount[0] != 20 || g.FleetByID(far).Waypoints[0].TargetID != second {
		t.Errorf("%v, %+v", r, g.FleetByID(far).Waypoints)
	}
	// QUIRK: more ships than there are makes new ones; a fleet with itself loses them.
	g, tables = orderGame()
	if _, r := play(g, tables, false, shipMove(first, second, -15)); len(r) != 0 || g.FleetByID(second).ShipCount[0] != 25 {
		t.Errorf("%v", r)
	}
	g, tables = orderGame()
	if _, r := play(g, tables, false, shipMove(first, first, -10)); len(r) != 0 || g.FleetByID(first) != nil {
		t.Errorf("%v", r)
	}
}

func TestOrderMergeByIDs(t *testing.T) {
	g, tables := orderGame()
	if _, r := play(g, tables, false, files.MergeFleetsOrder{Fleets: []uint16{far, second, 9}}); len(r) != 0 || g.FleetByID(second) != nil || g.FleetByID(far).ShipCount[0] != 20 || g.FleetByID(far).PlanetID != 0 {
		t.Errorf("%v", r)
	}
}

func TestOrderPlans(t *testing.T) {
	g, tables := orderGame()
	third, fourth := engine.BattlePlan{OwnerAndNumber: 2 << 4, AttackWho: 2}, engine.BattlePlan{OwnerAndNumber: 3 << 4, AttackWho: 3}
	if _, r := play(g, tables, true, files.BattlePlanOrder{Plan: third}, files.BattlePlanOrder{Plan: fourth}, files.FleetPlanOrder{Fleet: second, Plan: 3},
		files.BattlePlanOrder{Plan: engine.BattlePlan{OwnerAndNumber: 1 << 4, Flags: engine.BattlePlanDeleted}}); len(r) != 0 {
		t.Fatal(r)
	}
	third.OwnerAndNumber, fourth.OwnerAndNumber = 1<<4, 2<<4
	if want := []engine.BattlePlan{{}, third, fourth}; !slices.Equal(g.BattlePlans[0], want) || g.FleetByID(first).BattlePlan != 0 || g.FleetByID(second).BattlePlan != 2 || g.FleetByID(foreign).BattlePlan != 1 {
		t.Errorf("plans %v; fleets have %d, %d", g.BattlePlans[0], g.FleetByID(first).BattlePlan, g.FleetByID(second).BattlePlan)
	}
}

// Without the host nothing lands and nothing is given: the player sees the cargo there at once.
func TestApplyOrderOfClient(t *testing.T) {
	g, tables := orderGame()
	for _, c := range []files.Command{cargo(fleet, first, planet, 1, -10, 0, 0, -20), files.PasswordOrder{Hash: 5}, files.ZipProductionOrder{Data: []byte{1}}, files.SplitFleetOrder{Fleet: first}} {
		if err := ApplyOrder(g, tables, 0, c.Encode(), nil); err != nil {
			t.Error(err)
		}
	}
	p := &g.Players[0]
	if g.Planets[1].SurfaceCargo != [4]uint32{110, 200, 300, 70} || g.Landings != nil || p.Password != 0 || p.ZipProduction[0] != 0 || g.FleetByID(first).LastMove != 0 || len(g.Fleets) != 5 {
		t.Errorf("planet %v, landings %v, player %+v", g.Planets[1].SurfaceCargo, g.Landings, p)
	}
	if err := ApplyOrder(g, tables, 0, files.RepeatOrder{Fleet: 99}.Encode(), nil); err != errNoFleet {
		t.Error(err)
	}
}

// The original gives up the turn at an order that it cannot carry out.
func TestGenerateRejects(t *testing.T) {
	root, _, tables := golden(t)
	for _, strict := range []bool{false, true} {
		year, err := readYear(filepath.Join(root, "turn_2"), tables)
		if err != nil {
			t.Fatal(err)
		}
		g, _, err := files.ReadHost(year.host, year.universe, tables)
		if err != nil {
			t.Fatal(err)
		}
		log := []files.Order{files.RepeatOrder{Fleet: 511}.Encode(), files.ResearchOrder{Percent: 33}.Encode()}
		r, err := Generate(g, tables, []*files.Orders{{Log: log}}, Options{StrictOrders: strict, OldTurns: year.turns})
		if !strict {
			if !errors.Is(err, errNoFleet) || r != nil {
				t.Errorf("%v", err)
			}
			continue
		}
		if err != nil || len(r.Rejected) != 1 || r.Rejected[0].Number != 0 || g.Players[0].ResearchPercent != 33 {
			t.Errorf("%v, %+v, %d %%", err, r.Rejected, g.Players[0].ResearchPercent)
		}
	}
}

// No order that a player or a computer player of the original gave is refused, not even with StrictOrders, and each
// has the same effect. The random people of the game "people" also let minefields explode that no client offers it for.
func TestGoldenOrdersAccepted(t *testing.T) {
	folders, tables := goldenGames(t)
	for _, folder := range folders {
		t.Run(filepath.Base(folder), func(t *testing.T) {
			t.Parallel()
			count := 0
			for n := 0; ; n++ {
				if _, err := os.Stat(yearFolder(folder, n)); err != nil {
					break
				}
				year, err := readYear(yearFolder(folder, n), tables)
				if err != nil {
					t.Fatal(err)
				}
				g, _, err := files.ReadHost(year.host, year.universe, tables)
				if err != nil {
					t.Fatal(err)
				}
				orders, err := year.readOrders(g, tables)
				if err != nil {
					t.Fatal(err)
				}
				before := g.CheckInvariants() // the original's file can break them (CheckInvariants)
				y := newYear(g, tables, Options{StrictOrders: true})
				for player, o := range orders {
					if o == nil {
						continue
					}
					count += len(o.Log)
					for _, r := range y.applyOrders(uint16(player), o.Log) {
						c, _ := o.Log[r.Number].Decode(tables)
						if d, ok := c.(files.DetonateOrder); ok && r.Err == errRace && g.MapObjectByID(d.Object).MineType() != engine.MineStandard {
							g.MapObjectByID(d.Object).SetDetonating(uint8(d.Value))
							continue
						}
						t.Errorf("year %d: %v: %T %+v", n, r, c, c)
					}
				}
				if err := g.CheckInvariants(); err != nil && before == nil {
					t.Errorf("year %d: %v", n, err)
				}
				plain, _, err := files.ReadHost(year.host, year.universe, tables)
				if err != nil {
					t.Fatal(err)
				}
				y = newYear(plain, tables, Options{})
				for player, o := range orders {
					if o != nil {
						y.applyOrders(uint16(player), o.Log)
					}
				}
				if diffs := compareGames("strict", plain, g); len(diffs) != 0 {
					t.Errorf("year %d: %d differences, %s", n, len(diffs), diffs[0])
				}
			}
			t.Logf("%d orders", count)
		})
	}
}

// FuzzApplyOrders: whatever is in a log, with StrictOrders the game stays whole, and without it nothing panics.
// The input is a list of records: the kind, the length and the bytes.
func FuzzApplyOrders(f *testing.F) {
	for _, c := range []files.Command{cargo(fleet, first, planet, 1, -10, 0, 20, -5, 7), cargo(fleet, first, fleet, foreign, 40000), cargo(planet, 0, fleet, far, -300), shipMove(first, second, -4),
		files.SplitFleetOrder{Fleet: far}, files.DesignOrder{Number: 3, Design: theDesign(3, 4)}, files.DesignOrder{Delete: true}, files.DesignOrder{Number: 17, Delete: true},
		files.ProductionOrder{Queue: []engine.ProdItem{ship(3, 1, 5)}}, files.BattlePlanOrder{Plan: engine.BattlePlan{OwnerAndNumber: 32}}, files.ResearchOrder{Percent: 100},
		files.PlanetSettingsOrder{Settings: 9}, files.MergeFleetsOrder{Fleets: []uint16{first}}, files.RelationsOrder{Relations: []uint8{1, 2}}, files.FleetPlanOrder{Fleet: first},
		files.DetonateOrder{Object: ownField, Value: 1}, files.FleetNameOrder{Fleet: first, Name: "x"}, files.DeleteWaypointOrder{Fleet: first},
		files.WaypointOrder{Add: true, Fleet: first, Number: 1, Waypoint: newWaypoint(engine.WaypointFleet, second)}, files.WaypointTaskOrder{Fleet: first, Task: 3}, files.RepeatOrder{Fleet: first, Value: 1}} {
		o := c.Encode()
		split := files.SplitFleetOrder{Fleet: first}.Encode()
		f.Add(slices.Concat([]byte{o.Kind, byte(len(o.Data))}, o.Data, []byte{split.Kind, byte(len(split.Data))}, split.Data))
	}
	f.Fuzz(func(t *testing.T, records []byte) {
		var log []files.Order
		for len(records) >= 2 {
			n := min(int(records[1]), len(records)-2)
			log = append(log, files.Order{Kind: records[0], Data: records[2 : 2+n]})
			records = records[2+n:]
		}
		for _, strict := range []bool{true, false} {
			g, tables := orderGame()
			y := newYear(g, tables, Options{StrictOrders: strict})
			rejected := y.applyOrders(0, log)
			if err := g.CheckInvariants(); strict && err != nil {
				t.Fatal(fmt.Errorf("%w; rejected %v", err, rejected))
			}
			for _, o := range log {
				_ = ApplyOrder(g, tables, 1, o, func(uint16, uint16, uint16, ...uint16) {})
			}
		}
	})
}

// The tricks of a changed client that the final review tried, and their neighbours. Without StrictOrders the original
// carries them out.
func TestStrictOrdersPlacesAndDesigns(t *testing.T) {
	const armor, mechanical, electrical = engine.PartsArmor, engine.PartsMechanical, engine.PartsElectrical
	design := func(hull uint16, change func(d *engine.ShipDesign)) files.Command {
		number := 3
		if hull >= theFort {
			number = engine.StarbaseDesignBase + 3
		}
		d := theDesign(number, hull)
		if change != nil {
			change(&d)
		}
		return files.DesignOrder{Number: uint8(number), Design: d}
	}
	part := func(hull uint16, category uint16, item, count uint8) files.Command {
		return design(hull, func(d *engine.ShipDesign) {
			slot := 1
			if hull >= theFort {
				slot = 0
			}
			d.SlotCount, d.Slots[slot] = uint8(slot+1), engine.DesignSlot{Category: category, Item: item, Count: count}
		})
	}
	here := func(kind, target uint16) engine.Waypoint {
		return engine.Waypoint{X: 1200, Y: 1200, TargetID: target, Flags: kind}
	}
	first0 := func(w engine.Waypoint) files.Command { return files.WaypointOrder{Fleet: first, Waypoint: w} }
	queue := func(items ...engine.ProdItem) files.Command { return files.ProductionOrder{Planet: 0, Queue: items} }
	item := func(n uint16) engine.ProdItem { return engine.PackProdItem(n, 1, engine.ProdClassPlanet) }
	dock := func(hold, mass uint16) func(g *engine.Game) {
		return func(g *engine.Game) {
			g.Planets[0].Flags |= engine.PlanetHasStarbase
			g.Data.Hulls.Starbases[0].Hold, g.ShipDesigns[0][0].Mass = hold, mass
		}
	}
	person := func(g *engine.Game) { g.Players[0].StatusFlags = 0 }
	trait := func(n int8) func(g *engine.Game) {
		return func(g *engine.Game) { g.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = n }
	}
	route := func(points ...uint16) func(g *engine.Game) {
		return func(g *engine.Game) {
			for _, x := range points {
				f := g.FleetByID(first)
				f.Waypoints = append(f.Waypoints, engine.Waypoint{X: x, Y: 1200, Flags: engine.WaypointSpace})
			}
		}
	}
	for n, c := range []struct {
		prepare func(g *engine.Game)
		order   files.Command
		want    error
	}{
		{nil, files.MergeFleetsOrder{Fleets: []uint16{first, far}}, errElsewhere},
		{nil, files.MergeFleetsOrder{Fleets: []uint16{first, second}}, nil},
		{nil, shipMove(first, far, -4), errElsewhere},
		{nil, shipMove(first, second, -4), nil},
		{nil, cargo(fleet, first, planet, 2, 0, 0, 0, -5), errElsewhere},
		{nil, cargo(fleet, first, planet, 1, 0, 0, 0, -5), nil},
		{nil, cargo(fleet, first, planet, 0, 5), errElsewhere},
		{nil, cargo(fleet, far, object, packet, 5), errElsewhere},
		{nil, cargo(fleet, first, object, packet, 5), nil},
		{nil, cargo(fleet, first, object, ownField, 5), errNoObject},
		{nil, cargo(fleet, first, space, 0, -5), nil},

		{nil, first0(here(engine.WaypointFleet, far)), errElsewhere},
		{nil, first0(here(engine.WaypointFleet, 99)), errElsewhere},
		{nil, first0(here(engine.WaypointFleet, second)), nil},
		{nil, first0(here(engine.WaypointFleet, foreign)), nil},
		{nil, first0(here(engine.WaypointMapObject, packet)), nil},
		{nil, first0(here(engine.WaypointMapObject, 99)), errElsewhere},
		{nil, first0(here(engine.WaypointSpace, 0)), nil},
		{func(g *engine.Game) { g.FleetByID(first).Waypoints[0] = here(engine.WaypointFleet, far) }, first0(here(engine.WaypointFleet|engine.TaskMerge, far)), nil}, // it went on last year
		{nil, first0(engine.Waypoint{X: 1300, Y: 1300, TargetID: 2, Flags: engine.WaypointPlanet}), errElsewhere},
		{nil, files.WaypointOrder{Add: true, Fleet: first, Waypoint: newWaypoint(engine.WaypointPlanet, 2)}, errElsewhere},
		{nil, files.WaypointOrder{Add: true, Fleet: first, Number: 1, Waypoint: newWaypoint(engine.WaypointPlanet, 2)}, nil},
		{route(1201), files.DeleteWaypointOrder{Fleet: first}, errElsewhere},
		{route(1200), files.DeleteWaypointOrder{Fleet: first}, nil},
		{route(1200, 1201), files.DeleteWaypointOrder{Fleet: first, Two: true}, errElsewhere},
		{route(1201), files.DeleteWaypointOrder{Fleet: first, Number: 1}, nil},

		{nil, part(theHull, armor, 0, 2), nil},
		{nil, part(theHull, armor, 0, 3), errParts},
		{nil, part(theHull, engine.PartsEngines, 1, 1), errParts}, // the slot is not for engines
		{nil, design(theHull, func(d *engine.ShipDesign) { d.SlotCount, d.Slots[2] = 3, engine.DesignSlot{Category: armor, Count: 1} }), errParts},
		{func(g *engine.Game) { g.Data.Parts[gamedata.PartArmor][0].Tech[0] = 1 }, part(theHull, armor, 0, 1), errParts},
		{func(g *engine.Game) { g.Data.Hulls.Ships[0].Tech[0] = 1 }, design(theHull, nil), errParts},
		{func(g *engine.Game) { g.Data.Hulls.Ships[0].Slots[0].Max = 2 }, design(theHull, nil), errNoEngines},
		{nil, design(theHull, func(d *engine.ShipDesign) { d.Slots[0].Count = 0 }), errNoEngines},
		{trait(engine.TraitHyperExpansion), design(theHull, func(d *engine.ShipDesign) { d.Slots[0].Item = 0 }), errParts}, // Settler's Delight
		{trait(engine.TraitHyperExpansion), design(14, func(d *engine.ShipDesign) { d.Slots[0].Item = 0 }), nil},
		{nil, part(theHull, mechanical, 1, 1), errParts}, // Orbital Construction Module
		{trait(engine.TraitAlternateReality), part(15, mechanical, 1, 1), nil},
		{func(g *engine.Game) { trait(engine.TraitSuperStealth)(g); g.Data.Hulls.Ships[0].Traits = 64 }, part(theHull, electrical, 0, 1), errParts}, // Transport Cloaking
		{trait(engine.TraitSuperStealth), part(theHull, electrical, 0, 1), nil},
		{trait(engine.TraitInnerStrength), part(theFort, electrical, 15, 1), errParts}, // Tachyon Detector
		{func(g *engine.Game) { g.Planets[0].Queue = []engine.ProdItem{ship(1, 3, 50)} }, design(theHull, nil), errBegun},
		{func(g *engine.Game) { g.Planets[0].Queue = []engine.ProdItem{ship(1, 3, 0)} }, design(theHull, nil), nil},

		{trait(engine.TraitSpaceDemolition), files.DetonateOrder{Object: ownField, Value: 1}, errRace}, // a heavy field
		{func(g *engine.Game) { g.MapObjectByID(ownField).SetMineType(engine.MineStandard) }, files.DetonateOrder{Object: ownField, Value: 1}, errRace},
		{func(g *engine.Game) {
			trait(engine.TraitSpaceDemolition)(g)
			g.MapObjectByID(ownField).SetMineType(engine.MineStandard)
		}, files.DetonateOrder{Object: ownField, Value: 1}, nil},

		{nil, first0(here(engine.WaypointPlanet|engine.TaskMerge, 1)), nil},
		{person, queue(ship(1, 0, 0)), errCannot}, // there is no dock
		{dock(0, 0), queue(ship(1, 0, 0)), errCannot},
		{dock(100, 101), queue(ship(1, 0, 0)), errCannot},
		{dock(100, 100), queue(ship(1, 0, 0)), nil},
		{func(g *engine.Game) { g.Planets[0].Queue = []engine.ProdItem{ship(1, 0, 0)} }, queue(ship(2, 0, 0)), nil}, // it was in the queue
		{nil, queue(ship(1, engine.StarbaseDesignBase, 0), item(engine.ProdMine)), nil},
		{nil, queue(item(engine.ProdGenesisDevice)), errCannot},
		{func(g *engine.Game) { g.Players[0].SpecialParts = 1 << engine.LootGenesisDevice }, queue(item(engine.ProdGenesisDevice)), nil},
		{func(g *engine.Game) { g.Data.Parts[gamedata.PartPlanetary][1].Tech[0] = 1 }, queue(item(engine.ProdScannerFirst + 1)), errCannot},
		{nil, queue(item(engine.ProdScannerFirst + 1)), nil},
	} {
		start := func() (*engine.Game, *files.Tables) {
			g, tables := orderGame()
			g.Data.Parts[gamedata.PartPlanetary] = make([]gamedata.Part, 15)
			person(g)
			g.MapObjectByID(ownField).SetMineType(1)
			if c.prepare != nil {
				c.prepare(g)
			}
			return g, tables
		}
		for _, strict := range []bool{true, false} {
			g, tables := start()
			o := orders{Game: g, tables: tables, player: 0, host: true, strict: strict, send: func(uint16, uint16, uint16, ...uint16) {}}
			log := []files.Order{c.order.Encode()}
			err := o.carryOut(log[0])
			if strict && err == nil {
				if r := o.dropUnfinished(log); len(r) == 1 {
					err = r[0].Err
				}
			}
			if strict && !errors.Is(err, c.want) || !strict && err != nil {
				t.Errorf("order %d (%T), strict %v: %v, want %v", n, c.order, strict, err, c.want)
			}
			if fresh, _ := start(); strict && c.want != nil && !(g.ShipDesigns[0][3].IsFree() && reflect.DeepEqual(fresh.Fleets, g.Fleets) &&
				reflect.DeepEqual(fresh.Planets, g.Planets) && reflect.DeepEqual(fresh.MapObjects, g.MapObjects)) {
				t.Errorf("order %d (%T): the game changed", n, c.order)
			}
		}
	}
}

// A new design is stored before it has engines. When that is all, it goes; otherwise it stays.
func TestStrictOrdersUnfinishedDesign(t *testing.T) {
	bare, full := theDesign(3, theHull), theDesign(3, theHull)
	bare.Slots[0] = engine.DesignSlot{}
	g, tables := orderGame()
	_, r := play(g, tables, true, files.DesignOrder{Number: 3, Design: bare}, files.PasswordOrder{Hash: 1})
	if len(r) != 1 || r[0].Number != 0 || !errors.Is(r[0], errNoEngines) || !g.ShipDesigns[0][3].IsFree() || g.Players[0].DesignCount != 2 {
		t.Errorf("bare: %v, %d designs", r, g.Players[0].DesignCount)
	}
	g, tables = orderGame()
	g.ShipDesigns[0][1].Slots[0] = engine.DesignSlot{} // not of this log
	if _, r = play(g, tables, true, files.DesignOrder{Number: 3, Design: bare}, files.DesignOrder{Number: 3, Design: full}); len(r) != 0 || g.ShipDesigns[0][3].IsFree() || g.Players[0].DesignCount != 3 {
		t.Errorf("finished: %v, %d designs", r, g.Players[0].DesignCount)
	}
}

func TestStrictOrdersDetonateNothing(t *testing.T) {
	g, tables := orderGame()
	if _, r := play(g, tables, true, files.DetonateOrder{Object: packet, Value: 1}); len(r) != 1 || !errors.Is(r[0], errNoObject) || !unchanged(g) {
		t.Errorf("%v", r)
	}
}
