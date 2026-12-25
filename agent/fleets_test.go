package agent

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/turn"
)

// state is what orders can change.
func state(c *client.Client) string {
	var b strings.Builder
	fmt.Fprintln(&b, c.Changed, c.Log(), c.Comments)
	g := c.Game
	for _, f := range g.Fleets {
		fmt.Fprintf(&b, "%+v %q\n", *f, c.FleetName(f.ID))
	}
	for _, o := range g.MapObjects {
		fmt.Fprintf(&b, "%+v\n", *o)
	}
	for player := range g.Header.PlayerCount {
		for _, d := range slices.Concat(g.ShipDesigns[player][:], g.StarbaseDesigns[player][:]) {
			if !d.IsFree() { // the counts of a deleted one are set to 0 at once, but not when the orders are read again
				fmt.Fprintf(&b, "%+v\n", d)
			}
		}
	}
	fmt.Fprintf(&b, "%+v\n%+v\n%+v\n", g.Planets, g.Players, g.BattlePlans)
	return b.String()
}

// refuse checks that a tool refuses with a phrase, and that everything is as before.
func refuse(t *testing.T, s *Session, c *mcp.ClientSession, tool string, a args, phrase string) {
	t.Helper()
	before := state(s.client)
	if text, refused := raw(t, c, tool, a); !refused || !strings.Contains(text, phrase) {
		t.Errorf("%s %v: %q instead of %q", tool, a, text, phrase)
	}
	if state(s.client) != before {
		t.Error(tool, a, "changed something")
	}
}

// replays saves the orders and opens them again, and lets a host that trusts nobody make the turn with them.
func replays(t *testing.T, s *Session, host []byte) {
	t.Helper()
	if err := s.Save(false); err != nil {
		t.Fatal(err)
	}
	f := s.files
	f.Orders = s.store.(*memory).files["gold.x1"]
	again, message, err := client.Open(f, s.tables)
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	have, want := strings.Split(state(again), "\n"), strings.Split(state(s.client), "\n")
	for n := range want {
		if n >= len(have) || have[n] != want[n] {
			t.Errorf("opened again:\n%.600s\ninstead of\n%.600s", have[min(n, len(have)-1)], want[n])
			break
		}
	}
	g := hosted(t, s, host)
	given, _ := orders(t, f.Orders, s.tables)
	r, err := turn.Generate(g, s.tables, []*files.Orders{given}, turn.Options{StrictOrders: true})
	if err != nil || len(r.Rejected) != 0 || len(given.Log) == 0 {
		t.Error(r.Rejected, err)
	}
}

func hostFile(t *testing.T, game string, year int) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(os.Getenv("STARS_DECOMP"), "tests", "golden", game, fmt.Sprint("year_", year), "GOLD.HST"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// hosted is the game of a host file for the universe of a session.
func hosted(t *testing.T, s *Session, host []byte) *engine.Game {
	t.Helper()
	universe, _, err := files.ReadUniverse(s.files.Universe, s.tables)
	if err != nil {
		t.Fatal(err)
	}
	g, _, err := files.ReadHost(host, universe, s.tables)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// changedGame changes a golden game, makes the next year and opens the turn of player 1.
func changedGame(t *testing.T, change func(*engine.Game)) (s *Session, c *mcp.ClientSession, host []byte) {
	t.Helper()
	s, _ = turnOf(t, "people", 1, 1)
	g := hosted(t, s, hostFile(t, "people", 1))
	change(g)
	r, err := turn.Generate(g, s.tables, nil, turn.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s.files.Turn = r.Turns[0]
	if s.client, _, err = client.Open(s.files, s.tables); err != nil {
		t.Fatal(err)
	}
	return s, connect(t, s), r.Host
}

// at is an id that several fields of arguments want.
func at(field string, id int) args { return args{field: id} }

func TestRouteEqualsClient(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	other, _ := turnOf(t, "people", 1, 1)
	const fleetID, first, second = 24, 24, 28
	f := ask[fleet](t, c, "set_route", args{"fleet_id": fleetID, "waypoints": []args{
		{"planet_id": first, "task": "transport", "cargo_orders": args{"ironium": args{"action": "load_all"}, "fuel": args{"action": "load_dunnage"}}},
		{"planet_id": second, "warp": 7},
	}})
	d := other.client
	d.Command(engine.ObjectFleet, fleetID)
	d.SelectWaypoint(0)
	d.AddWaypoint(d.Game.Positions[first])
	d.SetTask(engine.TaskTransport)
	d.SetOrders([5]uint16{engine.OrderLoadAll << 12, 0, 0, 0, engine.OrderLoadDunnage << 12})
	d.AddWaypoint(d.Game.Positions[second])
	d.SetTask(engine.TaskNone)
	d.SetWarp(7)
	if state(s.client) != state(d) || len(d.Log()) == 0 {
		t.Error(s.client.Log(), "instead of", d.Log())
	}
	if len(f.Own.Waypoints) != 3 || *f.Own.Waypoints[2].Planet != second || f.Own.Waypoints[2].Warp != 7 || f.Own.Waypoints[2].Travel == "" || f.Own.Waypoints[2].Fuel == nil {
		t.Errorf("%+v", f.Own.Waypoints)
	}
	if first := f.Own.Waypoints[1]; first.Warp == 0 || first.Cargo["ironium"].Action != "load_all" || first.Cargo["fuel"].Action != "load_dunnage" {
		t.Errorf("%+v", first)
	}
	// A new route replaces it, and none is one, too.
	f = ask[fleet](t, c, "set_route", args{"fleet_id": fleetID, "waypoints": []args{{"x": 1100, "y": 1200}}})
	if len(f.Own.Waypoints) != 2 || *f.Own.Waypoints[1].X != 1100 || f.Own.Waypoints[1].Planet != nil || f.Own.Waypoints[1].Task != "none" {
		t.Errorf("%+v", f.Own.Waypoints)
	}
	if f = ask[fleet](t, c, "set_route", args{"fleet_id": fleetID, "waypoints": []args{}}); len(f.Own.Waypoints) != 1 {
		t.Errorf("%+v", f.Own.Waypoints)
	}
}

func foreignFleet(t *testing.T, c *mcp.ClientSession) int {
	t.Helper()
	all := ask[list[fleetLine]](t, c, "list_fleets", args{"filter": "foreign"})
	if all.Total == 0 {
		t.Fatal("no foreign fleet")
	}
	return all.Items[0].ID
}

func TestForeignFleetRefused(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	id := foreignFleet(t, c)
	const phrase = "belongs to another player"
	for tool, a := range map[string]args{
		"set_route": {"waypoints": []args{{"planet_id": 3}}}, "set_waypoint_zero_task": {"task": "scrap"}, "set_repeat_orders": {"repeat": true},
		"merge_fleets": {"other_fleet_ids": []int{1}}, "split_fleet": {"ships": []args{{"design": 0, "count": 1}}}, "split_all": {},
		"rename_fleet": {"name": "Mine"}, "set_fleet_battle_plan": {"battle_plan": 1},
	} {
		a["fleet_id"] = id
		refuse(t, s, c, tool, a, phrase)
		a["fleet_id"] = 511
		refuse(t, s, c, tool, a, "no fleet with the id 511")
	}
	refuse(t, s, c, "transfer_cargo", args{"from": at("fleet_id", id), "to": at("fleet_id", id), "amount": args{"ironium_kt": 1}}, "neither of the two")
}

func TestRouteIsAllOrNothing(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	const id = 24
	good := args{"planet_id": 3}
	for phrase, bad := range map[string]args{
		"waypoint 2: \"dance\" is no task":              {"planet_id": 7, "task": "dance"},
		"waypoint 2: it is where the one before":        good,
		"warp 12 is not":                                {"planet_id": 7, "warp": 12},
		"name one target":                               {"planet_id": 7, "fleet_id": 3},
		"name one target: planet_id":                    {"x": 1100},
		"no planet with the id 999":                     {"planet_id": 999},
		"no fleet with the id 511":                      {"fleet_id": 511},
		"cannot follow itself":                          {"fleet_id": id},
		"no map object with the id 60000":               {"map_object_id": 60000},
		"no map object with the id -1":                  {"map_object_id": -1},
		"x and y go from 1000 to 1400":                  {"x": 1100, "y": 1401},
		"needs cargo_orders":                            {"planet_id": 7, "task": "transport"},
		"\"gold\" is no kind of cargo":                  {"planet_id": 7, "task": "transport", "cargo_orders": args{"gold": args{"action": "load_all"}}},
		"\"steal\" is no cargo action":                  {"planet_id": 7, "task": "transport", "cargo_orders": args{"ironium": args{"action": "steal"}}},
		"fill_to_percent of ironium goes from 0 to 100": {"planet_id": 7, "task": "transport", "cargo_orders": args{"ironium": args{"action": "fill_to_percent", "amount": 101}}},
		"load_all of ironium goes from 0 to 0":          {"planet_id": 7, "task": "transport", "cargo_orders": args{"ironium": args{"action": "load_all", "amount": 5}}},
		"load_exactly of fuel goes from 0 to 4000":      {"planet_id": 7, "task": "transport", "cargo_orders": args{"fuel": args{"action": "load_exactly", "amount": 4001}}},
		"mine_years goes from 1 to 5":                   {"planet_id": 7, "task": "lay_mines", "mine_years": 6},
		"patrol_range_light_years is 50, 100":           {"planet_id": 7, "task": "patrol", "patrol_range_light_years": 75},
		"patrol_warp goes from 1 to 10":                 {"planet_id": 7, "task": "patrol", "patrol_warp": 11},
		"new_owner: 1 is not the number":                {"planet_id": 7, "task": "transfer", "new_owner": 1},
		"must lead to another fleet of the player":      {"x": 1100, "y": 1200, "task": "merge"},
		"the task colonize does not take all of these":  {"planet_id": 7, "task": "colonize", "mine_years": 2},
	} {
		refuse(t, s, c, "set_route", args{"fleet_id": id, "waypoints": []args{good, bad}}, phrase)
	}
	refuse(t, s, c, "set_route", args{"fleet_id": id, "waypoints": []args{{"planet_id": 7, "task": "lay_mines"}, good}}, "waypoint 1: a fleet that is to go on needs mine_years")
	refuse(t, s, c, "set_route", args{"fleet_id": id, "waypoints": slices.Repeat([]args{good}, client.MostWaypoints)}, "at most")

	// What was changed before stays, with its mark.
	ask[fleet](t, c, "set_repeat_orders", args{"fleet_id": id, "repeat": true})
	refuse(t, s, c, "set_route", args{"fleet_id": id, "waypoints": []args{good, {"planet_id": 7, "task": "dance"}}}, "is no task")
	ask[fleet](t, c, "set_repeat_orders", args{"fleet_id": id, "repeat": true}) // that is no change, and the mark of the first one stays
	if !s.client.Changed || len(s.client.Log()) != 1 {
		t.Error(s.client.Changed, s.client.Log())
	}
}

func TestTasksOfRoute(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	const id = 24
	foreign := foreignFleet(t, c)
	wormhole := 0
	for _, o := range ask[list[mapObject]](t, c, "list_map_objects", nil).Items {
		if o.Kind == "wormhole" {
			wormhole = o.ID
		}
	}
	way := []args{
		{"planet_id": 3, "task": "lay_mines", "mine_years": 2},
		{"fleet_id": 26, "task": "merge"},
		{"map_object_id": wormhole, "warp": 6},
		{"x": 1100, "y": 1200, "task": "patrol", "patrol_range_light_years": 150, "patrol_warp": 5},
		{"planet_id": 7, "task": "patrol"},
		{"fleet_id": foreign},
		{"x": int(s.client.Game.Positions[24].X), "y": int(s.client.Game.Positions[24].Y), "task": "transfer", "new_owner": 3},
		{"planet_id": 28, "warp": 11, "task": "remote_mining"},
		{"planet_id": 31, "task": "lay_mines"},
	}
	have := ask[fleet](t, c, "set_route", args{"fleet_id": id, "waypoints": way}).Own.Waypoints
	if len(have) != len(way)+1 {
		t.Fatal(have)
	}
	for n, want := range map[int]task{
		1: {Task: "lay_mines", MineYears: 2}, 2: {Task: "merge"}, 3: {Task: "none"}, 4: {Task: "patrol", PatrolRange: 150, PatrolWarp: 5}, 5: {Task: "patrol"},
		6: {Task: "none"}, 7: {Task: "transfer", NewOwner: 3}, 8: {Task: "remote_mining"}, 9: {Task: "lay_mines"},
	} {
		if !reflect.DeepEqual(have[n].task, want) {
			t.Errorf("%d: %+v instead of %+v", n, have[n].task, want)
		}
	}
	if *have[2].target.Fleet != 26 || *have[3].MapObject != wormhole || have[3].Warp != 6 || *have[6].target.Fleet != foreign || *have[7].Planet != 24 || have[8].Warp != 11 || have[9].Note == "" {
		t.Errorf("%+v", have)
	}
	replays(t, s, hostFile(t, "people", 1))
	// To merge at a planet the game chooses a fleet there, also behind another waypoint to merge at.
	have = ask[fleet](t, c, "set_route", args{"fleet_id": id, "waypoints": []args{{"planet_id": 3, "task": "merge"}, {"planet_id": 24, "task": "merge"}}}).Own.Waypoints
	if have[2].Task != "merge" || have[2].target.Fleet == nil {
		t.Errorf("%+v", have)
	}
	here := ask[fleet](t, c, "set_waypoint_zero_task", args{"fleet_id": 2, "task": "scrap"})
	if here.Own.Waypoints[0].Task != "scrap" || here.Own.Waypoints[0].Note == "" {
		t.Errorf("%+v", here.Own.Waypoints)
	}
	refuse(t, s, c, "set_waypoint_zero_task", args{"fleet_id": id, "task": "lay_mines"}, "needs mine_years")
}

func TestTransferIsCut(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	// Two empty fleets at an own planet with more than 20000 kT of each mineral. They hold 3300 and 9900 kT.
	const small, big, here = 22, 36, 24
	move := func(from, to, amount args) transferred {
		t.Helper()
		return ask[transferred](t, c, "transfer_cargo", args{"from": from, "to": to, "amount": amount})
	}
	before := s.client.Game.PlanetByID(here).SurfaceCargo
	r := move(at("planet_id", here), at("fleet_id", small), args{"boranium_kt": 1 << 30})
	if r.Moved != (cargo{Boranium: 3300}) || r.Complete || r.Fleets[0].Cargo.Boranium != 3300 {
		t.Errorf("%+v", r)
	}
	if now := s.client.Game.PlanetByID(here).SurfaceCargo; now[1] != before[1]-3300 {
		t.Error(now, before)
	}
	r = move(at("fleet_id", small), at("planet_id", here), args{"boranium_kt": 60})
	if r.Moved != (cargo{Boranium: 60}) || !r.Complete || r.Fleets[0].Cargo.Boranium != 3240 {
		t.Errorf("%+v", r)
	}
	r = move(at("planet_id", here), at("fleet_id", small), args{"colonists_kt": 10})
	if r.Moved != (cargo{Colonists: 10}) {
		t.Errorf("%+v", r)
	}
	r = move(at("fleet_id", small), at("fleet_id", big), args{"colonists_kt": 10, "boranium_kt": 7})
	if r.Moved != (cargo{Boranium: 7, Colonists: 10}) || len(r.Fleets) != 2 || r.Fleets[1].Cargo.Colonists != 10 {
		t.Errorf("%+v", r)
	}
	amount := args{"ironium_kt": 1}
	for _, bad := range []struct {
		from, to, amount args
		phrase           string
	}{
		{at("fleet_id", small), at("fleet_id", big), args{"fuel_mg": 5}, "nothing can be moved"},
		{at("fleet_id", small), at("fleet_id", big), args{}, "must be above 0"},
		{at("fleet_id", small), at("fleet_id", big), args{"ironium_kt": -1}, "must be above 0"},
		{at("fleet_id", small), at("fleet_id", small), amount, "are the same"},
		{at("fleet_id", small), at("planet_id", 3), amount, "not at the same place"},
		{at("fleet_id", small), args{"space": true}, amount, "only be thrown away in deep space"},
		{at("planet_id", here), args{"space": true}, amount, "only a fleet can throw"},
		{args{"space": true}, at("fleet_id", small), amount, "nothing comes back"},
		{args{}, at("fleet_id", small), amount, "from: name one thing"},
		{at("fleet_id", small), args{"planet_id": 1, "space": true}, amount, "to: name one thing"},
		{at("planet_id", 999), at("fleet_id", small), amount, "no planet with the id 999"},
		{at("fleet_id", 511), at("fleet_id", small), amount, "no fleet with the id 511"},
		{at("map_object_id", 60000), at("fleet_id", small), amount, "no map object"},
		{at("map_object_id", 0), at("fleet_id", small), amount, "holds no minerals"},
	} {
		refuse(t, s, c, "transfer_cargo", args{"from": bad.from, "to": bad.to, "amount": bad.amount}, bad.phrase)
	}
	replays(t, s, hostFile(t, "people", 1))
}

func TestTransferWithOthers(t *testing.T) {
	s, _ := turnOf(t, "people", 1, 1)
	// The fleet is made to stand at several places, one after the other.
	const id = 24
	g := s.client.Game
	f := g.FleetByID(id)
	place := func(at engine.Point, planet uint16) {
		f.X, f.Y, f.PlanetID = at.X, at.Y, planet
		f.Waypoints = []engine.Waypoint{{X: at.X, Y: at.Y, TargetID: engine.None, Flags: engine.WaypointSpace}}
	}
	order := func(from, to, amount args) args { return args{"from": from, "to": to, "amount": amount} }
	mine := at("fleet_id", id)
	unowned := uint16(engine.None)
	for n := range g.Planets {
		if p := &g.Planets[n]; p.Owner == engine.None && p.InfoLevel >= mineralsKnown || p.Owner == engine.None && unowned == engine.None {
			unowned = p.ID
		}
	}
	if unowned == engine.None {
		t.Fatal("no planet without an owner")
	}
	g.PlanetByID(unowned).SurfaceCargo = [4]uint32{100, 0, 0, 0}
	place(g.Positions[unowned], unowned)
	there := at("planet_id", int(unowned))
	if r, _, err := transferTest(s, order(there, mine, args{"ironium_kt": 30})); err != nil || r.Moved.Ironium != 30 || r.Fleets[0].Cargo.Ironium != 30 {
		t.Error(r, err)
	}
	refuseDirect := func(a args, phrase string) {
		t.Helper()
		if r, _, err := transferTest(s, a); err == nil || !strings.Contains(err.Error(), phrase) {
			t.Errorf("%+v %v instead of %q", r, err, phrase)
		}
	}
	refuseDirect(order(there, mine, args{"colonists_kt": 1}), "no colonists to be taken")
	g.PlanetByID(unowned).Owner = 1
	refuseDirect(order(there, mine, args{"ironium_kt": 1}), "taken from another player")
	if r, _, err := transferTest(s, order(mine, there, args{"ironium_kt": 1})); err != nil || !r.Complete {
		t.Error(r, err)
	}
	place(engine.Point{X: 1111, Y: 1112}, engine.None)
	if r, _, err := transferTest(s, order(mine, args{"space": true}, args{"colonists_kt": 7})); err != nil || r.Fleets[0].Cargo.Colonists != 5000-7 {
		t.Error(r, err)
	}
}

func TestTransferToUnknownPlanet(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	for _, p := range ask[list[planetLine]](t, c, "list_planets", nil).Items {
		if !p.Known {
			refuse(t, s, c, "transfer_cargo", args{"from": at("fleet_id", 0), "to": at("planet_id", p.ID), "amount": args{"ironium_kt": 1}}, "nothing is known of the planet")
			return
		}
	}
	t.Error("every planet is known")
}

func TestPackets(t *testing.T) {
	const thrower, taker = 24, 25 // the second one holds 1200 kT
	s, c, host := changedGame(t, func(g *engine.Game) {
		for n, id := range []uint16{thrower, taker} {
			f := g.FleetByID(id)
			f.X, f.Y, f.PlanetID = 1111, 1112+uint16(n)*50, engine.None
			f.Waypoints = []engine.Waypoint{{X: f.X, Y: f.Y, TargetID: engine.None, Flags: engine.WaypointSpace}}
			f.Cargo = [4]uint32{500, 0, 300, 0}
		}
		const noTarget, size = 1023, 100
		salvage := g.CreateMapObject(0, engine.KindPacket)
		salvage.X, salvage.Y = 1111, 1162
		*salvage.PacketTarget(), *salvage.PacketSize() = noTarget, size
		salvage.SetMineral(0, 400)
		salvage.SetMineral(1, 200)
	})
	fleet, space := at("fleet_id", thrower), args{"space": true}
	r := ask[transferred](t, c, "transfer_cargo", args{"from": fleet, "to": space, "amount": args{"ironium_kt": 200}})
	if r.Moved != (cargo{Ironium: 200}) || r.Fleets[0].Cargo.Ironium != 300 {
		t.Errorf("%+v", r)
	}
	var there mapObject
	for _, o := range ask[list[mapObject]](t, c, "list_map_objects", nil).Items {
		if o.Kind == "salvage" {
			there = o
		}
	}
	if there.Minerals == nil || there.Minerals.Ironium == 0 {
		t.Fatalf("%+v", there)
	}
	salvage := at("map_object_id", there.ID)
	fleet = at("fleet_id", taker)
	r = ask[transferred](t, c, "transfer_cargo", args{"from": salvage, "to": fleet, "amount": args{"ironium_kt": 1000}})
	if r.Moved.Ironium != there.Minerals.Ironium || r.Complete || r.Fleets[0].Cargo.Ironium != 500+there.Minerals.Ironium {
		t.Errorf("%+v", r)
	}
	refuse(t, s, c, "transfer_cargo", args{"from": fleet, "to": salvage, "amount": args{"fuel_mg": 1}}, "minerals only")
	refuse(t, s, c, "transfer_cargo", args{"from": fleet, "to": space, "amount": args{"ironium_kt": 1}}, "name the planet or the packet")
	replays(t, s, host)
}

// transferTest does transfer_cargo without what takes changes back, because the turn is a changed one.
func transferTest(s *Session, a args) (out transferred, in transferArgument, err error) {
	in = decode[transferArgument](a)
	out, err = transferCargo(s.client, in)
	return out, in, err
}

func TestSplitCancelled(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	const id = 25 // four ships each of the designs 8 and 11
	split := func(ships ...args) args { return args{"fleet_id": id, "ships": ships} }
	refuse(t, s, c, "split_fleet", split(args{"design": 8, "count": 2}, args{"design": 11, "count": 5}), "no 5 ships of design 11")
	refuse(t, s, c, "split_fleet", split(args{"design": 9, "count": 1}), "no 1 ships of design 9")
	refuse(t, s, c, "split_fleet", split(args{"design": 8, "count": 0}), "no 0 ships")
	refuse(t, s, c, "split_fleet", split(args{"design": 8, "count": 4}, args{"design": 11, "count": 4}), "a ship must stay")
	refuse(t, s, c, "split_fleet", split(), "ships is empty")
	refuse(t, s, c, "split_fleet", args{"fleet_id": 0, "ships": []args{{"design": 0, "count": 1}}}, "a single ship")
	refuse(t, s, c, "split_all", args{"fleet_id": 0}, "a single ship")
	if len(s.client.Log()) != 0 || s.client.Changed {
		t.Error(s.client.Log())
	}
}

func TestShipsMove(t *testing.T) {
	s, c, host := changedGame(t, func(*engine.Game) {})
	const id = 25
	two := ask[fleets](t, c, "split_fleet", args{"fleet_id": id, "ships": []args{{"design": 8, "count": 1}, {"design": 11, "count": 3}}}).Fleets
	if len(two) != 2 || two[0].ID != id || two[0].Ships != 4 || two[1].Ships != 4 || two[1].Designs[0].Count != 1 || two[1].Designs[1].Count != 3 {
		t.Fatalf("%+v", two)
	}
	refuse(t, s, c, "merge_fleets", args{"fleet_id": id, "other_fleet_ids": []int{0}}, "0 is no own fleet at the place")
	refuse(t, s, c, "merge_fleets", args{"fleet_id": id, "other_fleet_ids": []int{70000}}, "is no own fleet at the place")
	refuse(t, s, c, "merge_fleets", args{"fleet_id": id, "other_fleet_ids": []int{}}, "is empty")
	refuse(t, s, c, "merge_fleets", args{"fleet_id": id, "other_fleet_ids": []int{two[1].ID, two[1].ID}}, "named twice")
	refuse(t, s, c, "merge_fleets", args{"fleet_id": id, "other_fleet_ids": []int{id}}, "named twice")
	if one := ask[fleet](t, c, "merge_fleets", args{"fleet_id": id, "other_fleet_ids": []int{two[1].ID}}); one.ID != id || one.Ships != 8 {
		t.Errorf("%+v", one)
	}
	if text, refused := raw(t, c, "get_fleet", args{"fleet_id": two[1].ID}); !refused {
		t.Error(text)
	}
	each := ask[list[fleetLine]](t, c, "split_all", args{"fleet_id": id}).Items
	if len(each) != 8 || each[0].ID != id || slices.ContainsFunc(each, func(f fleetLine) bool { return f.Ships != 1 }) {
		t.Errorf("%+v", each)
	}
	replays(t, s, host)

	s.client.Game.FleetByID(id).ShipCount[8] = math.MaxInt16 - 1
	in := mergeArgument{Others: []int{each[1].ID}}
	in.ID = id
	if _, err := mergeFleets(s.client, in); err == nil || !strings.Contains(err.Error(), "too many ships") {
		t.Error(err)
	}
}

func TestNamesPlansAndMines(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	const id = 24
	if f := ask[fleet](t, c, "rename_fleet", args{"fleet_id": id, "name": "Größe"}); f.Name != "Größe" {
		t.Error(f.Name)
	}
	refuse(t, s, c, "rename_fleet", args{"fleet_id": id, "name": ""}, "1 to 31 letters")
	refuse(t, s, c, "rename_fleet", args{"fleet_id": id, "name": strings.Repeat("é", 32)}, "1 to 31 letters")
	refuse(t, s, c, "rename_fleet", args{"fleet_id": id, "name": "舰队"}, "cannot be written")
	if f := ask[fleet](t, c, "set_fleet_battle_plan", args{"fleet_id": id, "battle_plan": 2}); f.Own.BattlePlan != 2 {
		t.Error(f.Own)
	}
	refuse(t, s, c, "set_fleet_battle_plan", args{"fleet_id": id, "battle_plan": 5}, "no battle plan 5")
	refuse(t, s, c, "set_fleet_battle_plan", args{"fleet_id": id, "battle_plan": -1}, "no battle plan -1")
	if f := ask[fleet](t, c, "set_repeat_orders", args{"fleet_id": id, "repeat": true}); !f.Own.Repeats {
		t.Error(f.Own)
	}
	refuse(t, s, c, "set_minefield_detonation", args{"map_object_id": 0, "detonate": true}, "cannot detonate the map object 0") // a heavy one
	refuse(t, s, c, "set_minefield_detonation", args{"map_object_id": 60000, "detonate": true}, "no map object")
	replays(t, s, hostFile(t, "people", 1))
}

func TestDetonation(t *testing.T) {
	s, c, host := changedGame(t, func(g *engine.Game) { g.MapObjectByID(0).SetMineType(engine.MineStandard) })
	set := args{"map_object_id": 0, "detonate": true}
	if have := ask[mapObject](t, c, "set_minefield_detonation", set); !have.Detonates || !have.CanDetonate {
		t.Error(have)
	}
	replays(t, s, host)
	set["detonate"] = false
	if have := ask[mapObject](t, c, "set_minefield_detonation", set); have.Detonates {
		t.Error(have)
	}
}

func TestPanicIsTakenBack(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	ours, theirs := mcp.NewInMemoryTransports()
	server := NewServer(s, "test")
	broken := func(name string, do func(*client.Client) error) {
		addOrder(server, s, name, "", false, func(c *client.Client, _ nothing) (nothing, error) { return nothing{}, do(c) })
	}
	broken("breaks", func(c *client.Client) error {
		if err := c.Do(files.PasswordOrder{Hash: 7}); err != nil {
			return err
		}
		panic("x")
	})
	addTool(server, s, &mcp.Tool{Name: "breaks_saving", Annotations: &mcp.ToolAnnotations{}}, func(nothing) (nothing, error) {
		s.client.Changed = false
		panic("y")
	})
	running, err := server.Connect(context.Background(), ours, nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), theirs, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); running.Wait() })

	give(t, s, "abc") // an order that is not saved
	before := state(s.client)
	for tool, value := range map[string]string{"breaks": "x", "breaks_saving": "y"} {
		if _, refusal := call(t, c, tool, nil); refusal != ErrPanic.Error()+": "+value {
			t.Errorf("%s: %q", tool, refusal)
		}
		if state(s.client) != before || len(s.client.Log()) != 1 || !s.client.Changed {
			t.Error(tool, s.client.Log(), s.client.Changed)
		}
	}
	if have, refusal := call(t, c, "save_orders", nil); refusal != "" || have.UnsavedChanges {
		t.Error(have, refusal)
	}
}

func TestChangeTakenBack(t *testing.T) {
	s, _ := turnOf(t, "people", 1, 1)
	if err := s.Change(func(c *client.Client) error {
		c.Notify(files.MsgLogFull)
		c.Changed = true
		return nil
	}); !errors.Is(err, ErrFull) || s.client.Changed {
		t.Error(err, s.client.Changed)
	}
	s.files.Turn = nil
	if err := s.Change(func(*client.Client) error { return errDisk }); !errors.Is(err, errDisk) || !strings.Contains(err.Error(), "could not be taken back") {
		t.Error(err)
	}
}
