package agent

import (
	"context"
	"encoding/json"
	"fmt"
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
)

// turnOf opens a turn of a golden game to look at, also that of a computer player.
func turnOf(t *testing.T, game string, year, player int) (*Session, *mcp.ClientSession) {
	t.Helper()
	tables := gameTables(t)
	read := func(ext string) []byte {
		b, err := os.ReadFile(filepath.Join(os.Getenv("STARS_DECOMP"), "tests", "golden", game, fmt.Sprint("year_", year), "GOLD."+ext))
		if err != nil && ext[0] != 'H' {
			t.Fatal(err)
		}
		return b
	}
	from := client.Files{Universe: read("XY"), Turn: read(fmt.Sprint("M", player)), History: read(fmt.Sprint("H", player))}
	c, message, err := client.Open(from, tables)
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	s := &Session{client: c, store: &memory{files: map[string][]byte{"gold.xy": from.Universe}}, files: from, base: "gold", tables: tables, player: player}
	return s, connect(t, s)
}

// raw uses a tool and gives the JSON of its answer, or the refusal.
func raw(t *testing.T, c *mcp.ClientSession, tool string, arguments map[string]any) (text string, refused bool) {
	t.Helper()
	r, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatal(tool, err)
	}
	return r.Content[0].(*mcp.TextContent).Text, r.IsError
}

func ask[T any](t *testing.T, c *mcp.ClientSession, tool string, arguments map[string]any) (out T) {
	t.Helper()
	text, refused := raw(t, c, tool, arguments)
	if refused {
		t.Fatal(tool, arguments, text)
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(tool, text, err)
	}
	return out
}

type args = map[string]any

// readAll uses every reading tool on everything there is and gives all answers.
func readAll(t *testing.T, c *mcp.ClientSession) (all string) {
	t.Helper()
	get := func(tool string, a args) {
		text, refused := raw(t, c, tool, a)
		if refused {
			t.Error(tool, a, text)
		}
		all += text + "\n"
	}
	for _, tool := range []string{"game_status", "get_research", "get_battle_plans", "get_players"} {
		get(tool, nil)
	}
	const most = mostListed
	for _, tool := range []string{"list_map_objects", "list_messages", "list_parts"} {
		get(tool, args{"limit": most})
	}
	get("list_parts", args{"limit": most, "for_starbase": true})
	for _, p := range ask[list[planetLine]](t, c, "list_planets", args{"limit": most}).Items {
		get("get_planet", args{"planet_id": p.ID})
	}
	for _, f := range ask[list[fleetLine]](t, c, "list_fleets", args{"limit": most}).Items {
		get("get_fleet", args{"fleet_id": f.ID})
	}
	for _, d := range ask[list[designLine]](t, c, "list_designs", args{"limit": most}).Items {
		get("get_design", args{"player": d.Player, "design": d.Design})
	}
	for _, b := range ask[list[battleLine]](t, c, "list_battles", args{"limit": most}).Items {
		get("get_battle", args{"battle_id": b.ID, "limit": most})
	}
	return all
}

var readTurns = []struct {
	game         string
	year, player int
}{{"ai_all", 0, 5}, {"ai_all", 22, 1}, {"ai_all", 35, 2}, {"ai_all", 50, 1}, {"ai_all", 61, 2}, {"away", 14, 2}, {"away", 51, 1}, {"crowded", 39, 14}, {"people", 1, 1}, {"empty", 5, 1}}

func TestReadToolsChangeNothing(t *testing.T) {
	for _, turn := range readTurns {
		s, c := turnOf(t, turn.game, turn.year, turn.player)
		before := *s.client
		log, history, game := slices.Clone(before.Log()), before.History(0), fmt.Sprintf("%+v", before.Game.Planets)
		text := readAll(t, c)
		after := s.client
		if !reflect.DeepEqual(after.Selection, before.Selection) || !reflect.DeepEqual(after.Inbox, before.Inbox) || after.Changed != before.Changed {
			t.Error(turn, "the selection or the mark of changes is another one")
		}
		if !reflect.DeepEqual(after.Log(), log) || !slices.Equal(after.History(0), history) || fmt.Sprintf("%+v", after.Game.Planets) != game {
			t.Error(turn, "something was changed")
		}
		for _, secret := range []string{"password_hash", "random", "serial", "game_id", "\"unknown\""} {
			if strings.Contains(text, secret) {
				t.Error(turn, "there is", secret)
			}
		}
	}
}

func TestPlanetEqualsClient(t *testing.T) {
	queues, drivers, routes := 0, 0, 0
	for _, turn := range readTurns {
		s, c := turnOf(t, turn.game, turn.year, turn.player)
		g := s.client.Game
		own := ask[list[planetLine]](t, c, "list_planets", args{"filter": "own", "limit": mostListed})
		if own.Total == 0 {
			t.Error(turn, "no planet")
		}
		for _, line := range own.Items {
			have, p := ask[planet](t, c, "get_planet", args{"planet_id": line.ID}), g.PlanetByID(uint16(line.ID))
			if !reflect.DeepEqual(have.planetLine, line) || p.Owner != s.client.Player {
				t.Error(turn, line, have.planetLine)
			}
			if *have.Minerals != (minerals{int(p.SurfaceCargo[0]), int(p.SurfaceCargo[1]), int(p.SurfaceCargo[2])}) || *have.Population != int(p.SurfaceCargo[3])*100 {
				t.Error(turn, line, have.Minerals, *have.Population)
			}
			if have.ReportYear != 2400+int(g.Header.Turn) || have.Own.Mines != int(p.Mines()) || have.Own.Factories != int(p.Factories()) || len(have.Own.Queue) != len(p.Queue) {
				t.Error(turn, have)
			}
			for n, e := range p.Queue {
				queues++
				if q := have.Own.Queue[n]; q.Quantity != int(e.Quantity()) || q.Item != itemID(e) || q.PercentPaid != int(e.Percent()) || q.Name == "" || q.Ready == "" {
					t.Error(turn, q, e)
				}
			}
			for _, b := range have.Own.CanBuild {
				if b.Name == "" || b.Costs == (cost{}) && b.Item != "auto_alchemy" {
					t.Error(turn, line.Name, b)
				}
			}
			if have.Own.PacketTarget != nil {
				drivers++
				if have.Own.PacketWarp < engine.TargetWarpBase || *have.Own.PacketTarget != int(p.DriverTarget&engine.TargetPlanetMask)-1 {
					t.Error(turn, line.Name, have.Own.PacketWarp)
				}
			}
			if have.Own.ShipRoute != nil {
				routes++
			}
		}
	}
	if queues == 0 || drivers == 0 || routes == 0 {
		t.Error("not tried:", queues, drivers, routes)
	}
}

func TestUnknownIsNotZero(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	unknown := 0
	for _, line := range ask[list[planetLine]](t, c, "list_planets", args{"limit": mostListed}).Items {
		p := s.client.Game.PlanetByID(uint16(line.ID))
		if line.Known != (p != nil) {
			t.Error(line)
		}
		if line.Known {
			continue
		}
		unknown++
		text, _ := raw(t, c, "get_planet", args{"planet_id": line.ID})
		var fields map[string]any
		if err := json.Unmarshal([]byte(text), &fields); err != nil || len(fields) != 5 { // id, name, place, known
			t.Error(text)
		}
	}
	if unknown == 0 {
		t.Error("every planet is known")
	}
}

func TestNoForeignSecrets(t *testing.T) {
	planets, fleets, hulls := 0, 0, 0
	for _, turn := range readTurns {
		s, c := turnOf(t, turn.game, turn.year, turn.player)
		g := s.client.Game
		for _, line := range ask[list[planetLine]](t, c, "list_planets", args{"filter": "foreign", "limit": mostListed}).Items {
			planets++
			text, _ := raw(t, c, "get_planet", args{"planet_id": line.ID})
			for _, field := range []string{"own", "production_queue", "mines", "factories", "resources_per_year"} {
				if strings.Contains(text, `"`+field+`"`) {
					t.Error(turn, line.Name, "tells", field)
				}
			}
			p := g.PlanetByID(uint16(line.ID))
			if strings.Contains(text, "minerals_kt") != (p.InfoLevel >= 4) || strings.Contains(text, "gravity") != (p.InfoLevel >= 3) {
				t.Error(turn, p.InfoLevel, text)
			}
			if estimate := int(p.PopulationEstimate&4095) * 400; line.Population != nil && *line.Population != estimate {
				t.Error(turn, *line.Population, estimate)
			}
		}
		for _, line := range ask[list[fleetLine]](t, c, "list_fleets", args{"filter": "foreign", "limit": mostListed}).Items {
			fleets++
			text, _ := raw(t, c, "get_fleet", args{"fleet_id": line.ID})
			if strings.Contains(text, "waypoints") || strings.Contains(text, `"cargo"`) != (g.FleetByID(uint16(line.ID)).Version >= 4) || line.Mass == 0 || line.Ships == 0 {
				t.Error(turn, text)
			}
		}
		for _, line := range ask[list[designLine]](t, c, "list_designs", args{"filter": "foreign", "limit": mostListed}).Items {
			if text, _ := raw(t, c, "get_design", args{"player": line.Player, "design": line.Design}); !line.Known {
				hulls++
				if strings.Contains(text, "slots") || strings.Contains(text, "cost") || strings.Contains(text, "built_and_not_lost") {
					t.Error(turn, text)
				}
			}
		}
	}
	if planets == 0 || fleets == 0 || hulls == 0 {
		t.Error("not tried:", planets, fleets, hulls)
	}
}

func TestPaging(t *testing.T) {
	s, c := turnOf(t, "crowded", 39, 14)
	count := int(s.client.Game.Header.PlanetCount)
	all := ask[list[planetLine]](t, c, "list_planets", args{"limit": 100000})
	if all.Total != count || len(all.Items) != min(count, 200) {
		t.Error(all.Total, len(all.Items), count)
	}
	two := ask[list[planetLine]](t, c, "list_planets", args{"limit": 2, "offset": 1})
	if two.Total != count || !reflect.DeepEqual(two.Items, all.Items[1:3]) {
		t.Error(two)
	}
	if usual := ask[list[planetLine]](t, c, "list_planets", args{"offset": -3}); !reflect.DeepEqual(usual.Items, all.Items[:min(count, 50)]) {
		t.Error(len(usual.Items))
	}
	if text, _ := raw(t, c, "list_planets", args{"offset": count}); !strings.Contains(text, `"items":[]`) {
		t.Error(text)
	}
	numbers := make([]int, 300)
	if have := cut(numbers, page{Limit: 100000}, func(n int) int { return n }); len(have.Items) != 200 || have.Total != 300 {
		t.Error(len(have.Items), have.Total)
	}
}

func TestBadID(t *testing.T) {
	_, c := turnOf(t, "empty", 5, 1)
	for _, bad := range []struct {
		tool   string
		a      args
		phrase string
	}{
		{"get_planet", args{"planet_id": -1}, "no planet with the id -1"},
		{"get_planet", args{"planet_id": 70000}, "no planet with the id 70000"},
		{"get_fleet", args{"fleet_id": -1}, "no fleet with the id -1"},
		{"get_fleet", args{"fleet_id": 511}, "no fleet with the id 511"},
		{"get_fleet", args{"fleet_id": 65536}, "no fleet with the id 65536"},
		{"get_design", args{"design": -1}, "no design -1"},
		{"get_design", args{"design": 15}, "no design 15"},
		{"get_design", args{"design": 26}, "no design 26"},
		{"get_design", args{"design": 0, "player": 99}, "no design 0"},
		{"get_design", args{"design": 0, "player": -1}, "no design 0"},
		{"get_battle", args{"battle_id": -1}, "no battle with the id -1"},
		{"get_battle", args{"battle_id": 3}, "no battle with the id 3"},
		{"list_planets", args{"filter": "mine"}, `"mine" is no filter: use one of all, own, foreign, unowned`},
		{"list_fleets", args{"filter": "unowned"}, "use one of all, own, foreign"},
		{"list_designs", args{"filter": "x"}, "is no filter"},
		{"list_parts", args{"kind": "wheels"}, `"wheels" is no kind of part`},
	} {
		if text, refused := raw(t, c, bad.tool, bad.a); !refused || !strings.Contains(text, bad.phrase) {
			t.Error(bad.tool, bad.a, text)
		}
	}
}

// Every argument of every tool is described.
func TestToolsAreDescribed(t *testing.T) {
	store, tables := newTurn(t)
	for tool, err := range connect(t, open(t, store, tables)).Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if tool.Description == "" {
			t.Error(tool.Name, "has no description")
		}
		if open := tool.Annotations.OpenWorldHint; open == nil || *open != (tool.Name == "send_message") {
			t.Error(tool.Name, "has a wrong openWorldHint")
		}
		undescribed(t, tool.Name, tool.InputSchema.(map[string]any))
	}
}

func undescribed(t *testing.T, where string, schema map[string]any) {
	for _, inner := range []string{"items", "additionalProperties"} {
		if of, ok := schema[inner].(map[string]any); ok {
			undescribed(t, where, of)
		}
	}
	properties, _ := schema["properties"].(map[string]any)
	for name, p := range properties {
		p := p.(map[string]any)
		if p["description"] == nil {
			t.Error(where, name, "has no description")
		}
		undescribed(t, where+" "+name, p)
	}
}

func TestFleetEqualsClient(t *testing.T) {
	tasks := map[string]bool{}
	for _, turn := range readTurns {
		s, c := turnOf(t, turn.game, turn.year, turn.player)
		for _, line := range ask[list[fleetLine]](t, c, "list_fleets", args{"filter": "own", "limit": mostListed}).Items {
			have, f := ask[fleet](t, c, "get_fleet", args{"fleet_id": line.ID}), s.client.Game.FleetByID(uint16(line.ID))
			if have.Cargo.Fuel != int(f.Fuel) || have.Cargo.Colonists != int(f.Cargo[3]) || have.Mass != int(s.client.Game.FleetMass(f)) || len(have.Own.Waypoints) != len(f.Waypoints) {
				t.Error(turn, have)
			}
			ships := 0
			for _, d := range have.Designs {
				ships += d.Count
			}
			if ships != have.Ships || ships == 0 {
				t.Error(turn, ships, have.Ships)
			}
			for n, w := range f.Waypoints {
				p := have.Own.Waypoints[n]
				tasks[p.Task] = true
				if *p.X != int(w.X) || *p.Y != int(w.Y) || p.Task != taskNames[w.Task()] || n > 0 && (p.Warp != int(w.Warp()) || p.Fuel == nil || p.Travel == "") {
					t.Error(turn, line.Name, p, w)
				}
				if (w.TargetKind() == engine.WaypointPlanet) != (p.Planet != nil) {
					t.Error(turn, line.Name, p, w)
				}
			}
		}
	}
	for _, task := range []string{"none", "transport", "colonize", "remote_mining", "merge", "scrap", "lay_mines", "patrol", "route", "transfer"} {
		if !tasks[task] {
			t.Error("no fleet has the task", task)
		}
	}
}

func TestTaskOptions(t *testing.T) {
	s, _ := turnOf(t, "empty", 5, 1)
	at := func(task uint16, orders ...uint16) *engine.Waypoint {
		w := &engine.Waypoint{Flags: engine.WaypointSpace}
		w.SetTask(task)
		copy(w.Orders[:], orders)
		return w
	}
	for _, x := range []struct {
		w    *engine.Waypoint
		want task
	}{
		{at(engine.TaskLayMines, 1), task{Task: "lay_mines", MineYears: 2}},
		{at(engine.TaskLayMines, 5), task{Task: "lay_mines"}},
		{at(engine.TaskPatrol, 6, 1), task{Task: "patrol", PatrolRange: 100, PatrolWarp: 6}},
		{at(engine.TaskPatrol, 0, 11), task{Task: "patrol"}},
		{at(engine.TaskTransfer, 0), task{Task: "transfer", NewOwner: 2}},
		{at(engine.TaskTransfer, 9), task{Task: "transfer"}},
		{at(engine.TaskTransport, engine.OrderLoadAll<<12, 0, engine.OrderLoadExact<<12|70), task{Task: "transport", Cargo: map[string]cargoOrder{
			"ironium": {Action: "load_all"}, "germanium": {Action: "load_exactly", Amount: 70}}}},
	} {
		if have := taskOf(s.client, x.w); !reflect.DeepEqual(have, x.want) {
			t.Errorf("%+v instead of %+v", have, x.want)
		}
	}
}

func TestMapObjects(t *testing.T) {
	kinds, exits, detonating := map[string]int{}, 0, 0
	for _, turn := range readTurns {
		s, c := turnOf(t, turn.game, turn.year, turn.player)
		for _, o := range ask[list[mapObject]](t, c, "list_map_objects", args{"limit": mostListed}).Items {
			kinds[o.Kind]++
			if o.Name == "" || (o.Kind == "minefield") != (o.Radius != 0) || (o.Kind == "packet" || o.Kind == "salvage") != (o.Minerals != nil) || (o.Kind == "packet") != (o.Target != nil) {
				t.Error(turn, o)
			}
			if o.ExitX != 0 {
				exits++
			}
			if o.CanDetonate {
				detonating++
			}
			_ = s
		}
	}
	if len(kinds) != 5 || exits == 0 {
		t.Error("not tried:", kinds, exits, detonating)
	}
}

func TestMessagesAndBattles(t *testing.T) {
	s, c := turnOf(t, "away", 14, 2)
	s.client.Extras.Comments = append(s.client.Extras.Comments, files.NewComment(0, 2, 0, string(client.Bytes("Send all your ironium. Größe"))))
	s.client.StoreComment(0, 1, "No.")
	of := len(s.client.Messages)
	all := ask[list[message]](t, c, "list_messages", args{"limit": mostListed})
	if all.Total != of+2 || of == 0 {
		t.Fatal(all.Total, of)
	}
	if m := all.Items[0]; m.Kind != "game" || m.Text != s.client.TextOf(s.client.Messages[0]) || m.ForeignText != "" {
		t.Error(m)
	}
	name := s.client.PlayerName(0, client.NameForm{Plural: true})
	if m := all.Items[of]; !reflect.DeepEqual(m, message{Kind: "from_other_player", From: 1, FromName: name, To: ptr(2), ForeignText: "Send all your ironium. Größe"}) {
		t.Errorf("%+v", m)
	}
	if m := all.Items[of+1]; !reflect.DeepEqual(m, message{Kind: "sent", To: ptr(1), Text: "No."}) {
		t.Errorf("%+v", m)
	}
	told := slices.IndexFunc(all.Items, func(m message) bool { return m.Battle != nil })
	if told < 0 {
		t.Fatal("no message of a battle")
	}
	battles := ask[list[battleLine]](t, c, "list_battles", nil)
	if !slices.ContainsFunc(battles.Items, func(b battleLine) bool { return b.ID == *all.Items[told].Battle }) {
		t.Error(battles, *all.Items[told].Battle)
	}
	for _, line := range battles.Items {
		b := ask[battle](t, c, "get_battle", args{"battle_id": line.ID, "limit": 2})
		if len(b.Stacks) != line.Count || len(line.Players) < 2 || len(b.Steps.Items) != 2 || b.Steps.Total < 3 || b.Steps.Items[0].Text == "" || b.Steps.Items[0].Column > 9 || b.Steps.Items[0].Row > 9 {
			t.Error(b)
		}
		more := ask[battle](t, c, "get_battle", args{"battle_id": line.ID, "limit": 1, "offset": 1})
		if more.Steps.Items[0] != b.Steps.Items[1] {
			t.Error(more.Steps, b.Steps)
		}
		lost := false
		for _, stack := range b.Stacks {
			lost = lost || stack.Left < stack.Ships
			if stack.Ships == 0 || stack.Left > stack.Ships || stack.Design == "" {
				t.Error(stack)
			}
		}
		if !lost {
			t.Error("nobody lost a ship")
		}
	}
}

func TestPartsAndDesigns(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	kinds := map[string]bool{}
	for _, starbase := range []bool{false, true} {
		for _, p := range ask[list[partLine]](t, c, "list_parts", args{"for_starbase": starbase, "limit": mostListed}).Items {
			kinds[p.Kind] = true
			if p.Name == "" || p.Costs == (cost{}) || (p.Hull == nil) != (p.Part != "") || (p.Hull != nil) != (len(p.Slots) != 0) {
				t.Error(p)
			}
		}
	}
	for _, kind := range []string{"ship_hulls", "starbase_hulls", "engines", "scanners", "shields", "armor", "beams", "torpedoes"} {
		if !kinds[kind] {
			t.Error("no", kind)
		}
	}
	for kind, want := range map[string]string{"ship_hulls": "ship_hulls", "starbase_hulls": "starbase_hulls", "engines": "engines"} {
		some := ask[list[partLine]](t, c, "list_parts", args{"kind": kind})
		if len(some.Items) == 0 || slices.ContainsFunc(some.Items, func(p partLine) bool { return p.Kind != want }) {
			t.Error(kind, some)
		}
	}
	if none := ask[list[partLine]](t, c, "list_parts", args{"kind": "ship_hulls", "for_starbase": true}); none.Total != 0 {
		t.Error(none)
	}
	for _, line := range ask[list[designLine]](t, c, "list_designs", args{"filter": "own"}).Items {
		have := ask[design](t, c, "get_design", args{"design": line.Design})
		d := s.client.Design(client.DesignPlace{Player: 0, Starbases: line.Starbase, Slot: line.Design % 16})
		if have.Mass != int(d.Mass) || have.Armor != int(d.Strength) || have.Name != client.Text(d.Name[:]) || *have.Remaining != int(d.TotalRemaining) || have.Costs.Resources == 0 {
			t.Error(have)
		}
		for n, slot := range have.Slots {
			if slot.Count != int(d.Slots[n].Count) || (slot.Part == "") != (slot.Count == 0) || len(slot.Takes) == 0 {
				t.Error(have.Name, slot, d.Slots[n])
			}
		}
	}
}

func TestResearchPlansPlayers(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	me := s.client.Me()
	r := ask[research](t, c, "get_research", nil)
	if r.Percent != int(me.ResearchPercent) || r.Levels["biotechnology"] != int(me.TechLevels[5]) || r.Needed == nil || r.Budget > r.Income || len(r.NextLevels) == 0 || r.TimeLeft == "" {
		t.Errorf("%+v", r)
	}
	for n := range me.TechLevels {
		me.TechLevels[n] = engine.TechLevelMax
	}
	if r := ask[research](t, c, "get_research", nil); r.Needed != nil || len(r.NextLevels) != 0 {
		t.Errorf("%+v", r)
	}
	plans := &s.client.Game.BattlePlans[0]
	(*plans)[0].AttackWho = (*plans)[0].AttackWho&^engine.BattlePlanWhoMask | 5
	have := ask[battlePlans](t, c, "get_battle_plans", nil).Plans
	if len(have) != len(*plans) || have[0].Attack != "one_player" || have[0].AttackPlayer != 2 || have[0].Name != client.Text((*plans)[0].Name[:]) || have[0].Fleets == 0 {
		t.Errorf("%+v", have)
	}
	p := ask[players](t, c, "get_players", nil)
	if len(p.Players) != 2 || !p.Players[0].Me || p.Players[1].Relation == "" || p.Players[0].Scores["planets"] == 0 || p.Me.Growth != int(me.GrowthPercent()) || len(p.Me.Habitable) != 3 {
		t.Errorf("%+v", p)
	}
}

func TestWords(t *testing.T) {
	if word(99, taskNames) != "unknown" || word(4, taskNames) != "merge" {
		t.Error("another word")
	}
	if _, err := number("item", "", planetItems); err == nil || strings.Contains(err.Error(), ", ,") {
		t.Error(err)
	}
}

// decode gives arguments the type that a tool takes them as.
func decode[T any](a args) (out T) {
	b, err := json.Marshal(a)
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	if err != nil {
		panic(err)
	}
	return out
}
