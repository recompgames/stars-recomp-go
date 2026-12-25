package agent

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const delta = 24 // the home planet of player 1 in the golden game "empty"

func build(pairs ...any) (queue []args) {
	queue = []args{}
	for n := 0; n < len(pairs); n += 2 {
		queue = append(queue, args{"item": pairs[n], "quantity": pairs[n+1]})
	}
	return queue
}

func ofClass(class, item, quantity uint16) engine.ProdItem {
	return engine.PackProdItem(item, quantity, class)
}

func TestProductionEqualsClient(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	other, _ := turnOf(t, "empty", 5, 1)
	have := ask[planet](t, c, "set_production", args{"planet_id": delta, "queue": build("factory", 10, "ship:1", 2, "auto_mines", 50), "only_leftovers_to_research": true})
	p := other.client.EditProduction(delta)
	p.Add(ofClass(engine.ProdClassPlanet, engine.ProdFactory, 0), 10)
	p.Add(ofClass(engine.ProdClassShip, 1, 0), 2)
	p.Add(ofClass(engine.ProdClassPlanet, engine.ProdAutoMines, 0), 50)
	p.SetLeftovers(true)
	p.Accept()
	if state(s.client) != state(other.client) || len(s.client.Log()) == 0 {
		t.Error(s.client.Log(), "instead of", other.client.Log())
	}
	if q := have.Own.Queue; len(q) != 3 || q[0].Item != "factory" || q[1].Item != "ship:1" || q[1].Quantity != 2 || q[2].Item != "auto_mines" || !have.Own.LeftoversOnly {
		t.Errorf("%+v", q)
	}
	replays(t, s, hostFile(t, "empty", 5))
	if have = ask[planet](t, c, "set_production", args{"planet_id": delta, "queue": build()}); len(have.Own.Queue) != 0 || !have.Own.LeftoversOnly {
		t.Errorf("%+v", have.Own.Queue)
	}
}

// What was paid stays with its item, wherever that goes.
func TestProductionKeepsProgress(t *testing.T) {
	s, _ := turnOf(t, "empty", 5, 1)
	factory := ofClass(engine.ProdClassPlanet, engine.ProdFactory, 10).WithPercent(40)
	mine := ofClass(engine.ProdClassPlanet, engine.ProdMine, 5).WithPercent(20)
	defense := ofClass(engine.ProdClassPlanet, engine.ProdDefense, 60)
	scout := ofClass(engine.ProdClassShip, 1, 3).WithPercent(70)
	for _, x := range []struct{ old, wanted, want []engine.ProdItem }{
		{[]engine.ProdItem{factory, mine, scout}, []engine.ProdItem{scout.WithPercent(0), factory.WithQuantity(12).WithPercent(0)}, []engine.ProdItem{scout, factory.WithQuantity(12)}},
		{[]engine.ProdItem{factory, mine}, []engine.ProdItem{mine.WithQuantity(1).WithPercent(0), defense, factory.WithPercent(0)}, []engine.ProdItem{mine.WithQuantity(1), defense, factory}},
		// What can no longer be built goes.
		{[]engine.ProdItem{ofClass(engine.ProdClassPlanet, engine.ProdGenesisDevice, 1), mine}, []engine.ProdItem{mine.WithPercent(0)}, []engine.ProdItem{mine}},
		// 90 defenses is all there can be: what one line gives up another one can have.
		{[]engine.ProdItem{defense.WithQuantity(20), mine, defense}, []engine.ProdItem{defense, mine, defense.WithQuantity(30)}, []engine.ProdItem{defense, mine, defense.WithQuantity(30)}},
	} {
		s.client.Game.PlanetByID(delta).Queue = slices.Clone(x.old)
		p := s.client.EditProduction(delta)
		if err := fillQueue(p, x.wanted); err != nil || !slices.Equal(p.Planet.Queue, x.want) {
			t.Errorf("%v instead of %v: %v", p.Planet.Queue, x.want, err)
		}
	}
}

func TestTooManyItems(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	ask[planet](t, c, "set_production", args{"planet_id": delta, "queue": build("mine", 3)})
	var lines []any
	for n := range client.MostQueued + 1 {
		lines = append(lines, []string{"mine", "alchemy"}[n%2], 1)
	}
	refuse(t, s, c, "set_production", args{"planet_id": delta, "queue": build(lines...)}, "at most 40 lines")
	if q := s.client.Game.PlanetByID(delta).Queue; len(q) != 1 || q[0].Quantity() != 3 {
		t.Error(q)
	}
	if have := ask[planet](t, c, "set_production", args{"planet_id": delta, "queue": build(lines[2:]...)}); len(have.Own.Queue) != client.MostQueued {
		t.Error(len(have.Own.Queue))
	}
	for phrase, queue := range map[string][]args{
		`"castle" is no item`: build("castle", 1), "can build at most 90 of defense": build("defense", 91), "cannot build genesis_device": build("genesis_device", 1),
		"cannot build ship:15": build("ship:15", 1), "goes from 0 to 15": build("ship:16", 1), "goes from 16 to 25": build("starbase:x", 1),
		"goes from 1 to 1020": build("mine", 1021), "of factory goes from 1": build("factory", 0), "two lines that follow": build("mine", 1, "mine", 2),
		"cannot build scanner": build("scanner", 1),
	} {
		refuse(t, s, c, "set_production", args{"planet_id": delta, "queue": queue}, phrase)
	}
}

func TestForeignPlanetRefused(t *testing.T) {
	s, c := turnOf(t, "people", 1, 1)
	foreign := ask[list[planetLine]](t, c, "list_planets", args{"filter": "foreign"})
	if foreign.Total == 0 {
		t.Fatal("no foreign planet")
	}
	id := foreign.Items[0].ID
	for tool, a := range map[string]args{"set_production": {"queue": build("mine", 1)}, "set_packet_target": {"target_planet_id": 3}, "set_ship_route": {"target_planet_id": 3}} {
		a["planet_id"] = id
		refuse(t, s, c, tool, a, "does not belong to the player")
		a["planet_id"] = 999
		refuse(t, s, c, tool, a, "no planet with the id 999")
	}
}

func TestPacketsAndRoutes(t *testing.T) {
	const orbital, driver = 0, 9 // the first slot of the starbase gets a mass driver for warp 7
	with, without := -1, -1
	s, c, host := changedGame(t, func(g *engine.Game) {
		first := true
		for n := range g.Planets {
			p := &g.Planets[n]
			if p.Owner != 0 || !p.HasStarbase() {
				continue
			}
			if first {
				g.StarbaseDesigns[0][p.StarbaseSlot()].Slots[orbital] = engine.DesignSlot{Category: engine.PartsOrbital, Item: driver, Count: 1}
			} else {
				p.Flags &^= engine.PlanetHasStarbase
			}
			first = false
		}
	})
	for _, line := range ask[list[planetLine]](t, c, "list_planets", args{"filter": "own"}).Items {
		if ask[planet](t, c, "get_planet", args{"planet_id": line.ID}).Own.DriverWarp > 0 {
			with = line.ID
		} else {
			without = line.ID
		}
	}
	if with < 0 || without < 0 {
		t.Fatal("no planet to try it", with, without)
	}
	target := (with + 1) % int(s.client.Game.Header.PlanetCount)
	have := ask[planet](t, c, "set_packet_target", args{"planet_id": with, "target_planet_id": target}).Own
	best := have.DriverWarp
	if *have.PacketTarget != target || have.PacketWarp != best {
		t.Errorf("%+v", have)
	}
	if have = ask[planet](t, c, "set_packet_target", args{"planet_id": with, "target_planet_id": target, "warp": best + 3}).Own; have.PacketWarp != best+3 {
		t.Errorf("%+v", have)
	}
	for phrase, a := range map[string]args{
		"the warp of packets goes from 5 to": {"planet_id": with, "target_planet_id": target, "warp": best + 4}, "the warp of packets": {"planet_id": with, "warp": 4},
		"no planet with the id 999": {"planet_id": with, "target_planet_id": 999}, "the planet itself": {"planet_id": with, "target_planet_id": with},
		"has no mass driver": {"planet_id": without, "target_planet_id": target},
	} {
		refuse(t, s, c, "set_packet_target", a, phrase)
	}
	if have = ask[planet](t, c, "set_ship_route", args{"planet_id": without, "target_planet_id": target}).Own; *have.ShipRoute != target {
		t.Errorf("%+v", have)
	}
	refuse(t, s, c, "set_ship_route", args{"planet_id": without, "target_planet_id": -1}, "no planet with the id -1")
	replays(t, s, host)
	if have = ask[planet](t, c, "set_ship_route", args{"planet_id": without}).Own; have.ShipRoute != nil {
		t.Errorf("%+v", have)
	}
	if have = ask[planet](t, c, "set_packet_target", args{"planet_id": with}).Own; have.PacketTarget != nil {
		t.Errorf("%+v", have)
	}
}

func TestResearchPercent(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	refuse(t, s, c, "set_research", args{"percent": 101}, "not to 101")
	refuse(t, s, c, "set_research", args{"percent": -1}, "not to -1")
	refuse(t, s, c, "set_research", args{"field": "lowest"}, "is no field")
	refuse(t, s, c, "set_research", args{"next_field": "magic"}, "is no field")
	have := ask[research](t, c, "set_research", args{"field": "weapons", "next_field": "lowest", "percent": 100})
	if have.Field != "weapons" || have.Next != "lowest" || have.Percent != 100 || have.Budget != have.Income {
		t.Errorf("%+v", have)
	}
	if have = ask[research](t, c, "set_research", args{"percent": 0}); have.Field != "weapons" || have.Next != "lowest" || have.Percent != 0 {
		t.Errorf("%+v", have)
	}
	replays(t, s, hostFile(t, "empty", 5))
}

const scoutHull, smallFreighter = 4, 0

func design4(name string, slots ...args) args {
	return args{"hull": scoutHull, "name": name, "slots": slots}
}

func TestDesignReason(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	engineIn := args{"slot": 0, "part": "engines:1"}
	for phrase, a := range map[string]args{
		"slot 1: engines:1 does not fit: it takes scanners": design4("A", engineIn, args{"slot": 1, "part": "engines:1"}),
		"does not have any engines":                         design4("A"),
		"slot 0: it is named twice":                         design4("A", engineIn, engineIn),
		"slot 3: the slots of this hull go from 0 to 2":     design4("A", args{"slot": 3, "part": "engines:1"}),
		"cannot build the part \"scanners:99\"":             design4("A", args{"slot": 1, "part": "scanners:99"}),
		"the count goes from 1 to 1":                        design4("A", args{"slot": 0, "part": "engines:1", "count": 2}),
		"1 to 31 letters":                                   design4("", engineIn),
		"cannot build the hull 99":                          {"hull": 99, "name": "A", "slots": []args{}},
		"cannot build the hull -1":                          {"hull": -1, "name": "A", "slots": []args{}},
	} {
		refuse(t, s, c, "create_design", a, phrase)
	}
	s.client.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitHyperExpansion
	if _, err := createDesign(s.client, decode[newDesign](design4("A", args{"slot": 0, "part": "engines:0"}))); err == nil || !strings.Contains(err.Error(), "Settler's Delight") {
		t.Error(err)
	}
	s, c = turnOf(t, "empty", 5, 1)
	if err := refusal(s.client, errDisk); !errors.Is(err, errDisk) {
		t.Error(err)
	}
	have := ask[design](t, c, "create_design", design4("Größe", engineIn, args{"slot": 1, "part": "scanners:0", "count": 1}))
	if have.Name != "Größe" || have.Mass == 0 || have.Costs.Resources == 0 || have.Slots[0].Part != "engines:1" || have.Slots[1].Count != 1 || have.Slots[2].Count != 0 {
		t.Errorf("%+v", have)
	}
	base := ask[design](t, c, "create_design", args{"hull": engine.FirstStarbaseHull, "name": "Fort", "slots": []args{}})
	if !base.Starbase || base.Design < 16 {
		t.Errorf("%+v", base)
	}
	replays(t, s, hostFile(t, "empty", 5))
	for {
		if text, refused := raw(t, c, "create_design", design4("More", engineIn)); refused {
			if !strings.Contains(text, "no free design") || len(s.client.OwnDesigns(false)) != engine.ShipDesignsPerPlayer {
				t.Error(text)
			}
			break
		}
	}
}

func TestDeleteDesignNeedsConfirm(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	ask[planet](t, c, "set_production", args{"planet_id": delta, "queue": build("ship:1", 2)})
	before := state(s.client)
	have := ask[deleted](t, c, "delete_design", args{"design": 1})
	if have.Deleted || have.Lost != 1 || have.Queued != 2 || len(have.Designs) == 0 || state(s.client) != before {
		t.Errorf("%+v", have)
	}
	count := len(have.Designs)
	have = ask[deleted](t, c, "delete_design", args{"design": 1, "confirm": true})
	if !have.Deleted || have.Lost != 1 || len(have.Designs) != count-1 || s.client.Game.FleetByID(1) != nil {
		t.Errorf("%+v", have)
	}
	refuse(t, s, c, "delete_design", args{"design": 1, "confirm": true}, "no design 1")
	replays(t, s, hostFile(t, "empty", 5))

	s.client.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	if _, err := deleteDesign(s.client, deleteArgument{Design: 16, Confirm: true}); err == nil || !strings.Contains(err.Error(), "the race lives in") {
		t.Error(err)
	}
}

func TestBattlePlans(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	was := ask[battlePlans](t, c, "get_battle_plans", nil).Plans
	have := ask[battlePlans](t, c, "set_battle_plan", args{
		"name": "Hunt", "primary_target": "freighters", "secondary_target": "any", "tactic": "maximize_damage", "attack": "one_player", "attack_player": 2, "dump_cargo": true,
	}).Plans
	last := battlePlan{Plan: len(was), Name: "Hunt", Primary: "freighters", Secondary: "any", Tactic: "maximize_damage", Attack: "one_player", AttackPlayer: 2, DumpCargo: true}
	if len(have) != len(was)+1 || have[len(was)] != last {
		t.Errorf("%+v", have)
	}
	have = ask[battlePlans](t, c, "set_battle_plan", args{"plan": 0, "attack": "enemies"}).Plans
	want := was[0]
	want.Attack = "enemies"
	if have[0] != want || have[len(was)] != last {
		t.Errorf("%+v instead of %+v", have[0], want)
	}
	for phrase, a := range map[string]args{
		"no battle plan 9": {"plan": 9}, "no battle plan -1": {"plan": -1}, "the name of plan 0": {"plan": 0, "name": "X"}, "1 to 31 letters": {"plan": 1, "name": strings.Repeat("x", 32)},
		"is no target": {"plan": 1, "primary_target": "planets"}, "is no tactic": {"plan": 1, "tactic": "run"}, "is no choice of whom": {"plan": 1, "attack": "me"},
		"1 is not the number of another player": {"plan": 1, "attack": "one_player", "attack_player": 1}, "goes with attack": {"plan": 1, "attack": "everyone", "attack_player": 2},
	} {
		refuse(t, s, c, "set_battle_plan", a, phrase)
	}
	replays(t, s, hostFile(t, "empty", 5))
	ask[fleet](t, c, "set_fleet_battle_plan", args{"fleet_id": 0, "battle_plan": 1})
	have = ask[battlePlans](t, c, "delete_battle_plan", args{"plan": 1}).Plans
	if len(have) != len(was) || have[1].Name != was[2].Name || s.client.Game.FleetByID(0).BattlePlan != 0 {
		t.Errorf("%+v", have)
	}
	refuse(t, s, c, "delete_battle_plan", args{"plan": 0}, "no battle plan 0 that can be deleted")
	refuse(t, s, c, "delete_battle_plan", args{"plan": 15}, "no battle plan 15 that can be deleted")
	replays(t, s, hostFile(t, "empty", 5))
	for n := len(have); n < 15; n++ {
		ask[battlePlans](t, c, "set_battle_plan", args{})
	}
	refuse(t, s, c, "set_battle_plan", args{}, "as many battle plans")
	if _, err := (battlePlanArgument{Attack: "nobody"}).whom(onePerson(s)); err == nil {
		t.Error("a choice for one person")
	}
}

func onePerson(s *Session) *client.Client {
	s.client.Game.Header.Flags80 |= engine.GameOnePerson
	return s.client
}

func TestRelations(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	if have := ask[players](t, c, "set_relation", args{"player": 2, "relation": "friend"}); have.Players[1].Relation != "friend" {
		t.Errorf("%+v", have)
	}
	replays(t, s, hostFile(t, "empty", 5))
	count := len(s.client.Log())
	if ask[players](t, c, "set_relation", args{"player": 2, "relation": "friend"}); len(s.client.Log()) != count {
		t.Error("an order for nothing")
	}
	refuse(t, s, c, "set_relation", args{"player": 1, "relation": "enemy"}, "1 is not the number of another player")
	refuse(t, s, c, "set_relation", args{"player": 2, "relation": "love"}, "is no relation")
}

func TestMessageStored(t *testing.T) {
	s, c := turnOf(t, "empty", 5, 1)
	if m := ask[message](t, c, "send_message", args{"to_player": 2, "text": "Grüße"}); m.Kind != "sent" || *m.To != 2 || m.Text != "Grüße" {
		t.Errorf("%+v", m)
	}
	ask[message](t, c, "send_message", args{"to_player": 0, "text": "To all"})
	refuse(t, s, c, "send_message", args{"to_player": 1, "text": "me"}, "1 is not the number of another player")
	refuse(t, s, c, "send_message", args{"to_player": 0, "text": ""}, "1 to 968 letters")
	refuse(t, s, c, "send_message", args{"to_player": 0, "text": strings.Repeat("x", 969)}, "1 to 968 letters")
	refuse(t, s, c, "send_message", args{"to_player": 0, "text": "a\nb"}, "cannot be written")
	if err := s.Save(false); err != nil {
		t.Fatal(err)
	}
	f := s.files
	f.Orders = s.store.(*memory).files["gold.x1"]
	again, message, err := client.Open(f, s.tables)
	if err != nil || message != files.NoMessage || len(again.Comments) != 2 {
		t.Fatal(message, err)
	}
	for n, want := range []struct {
		text string
		to   uint16
	}{{"Grüße", 2}, {"To all", 0}} {
		if text, to := again.CommentText(n); text != want.text || to != want.to {
			t.Error(text, to)
		}
	}
}

// A client that knows only the tools plays three years, and a host that trusts nobody drops none of its orders.
func TestWholeYearByTools(t *testing.T) {
	tables := gameTables(t)
	store, game := newGame(t, tables, 0)
	game.StrictOrders = true
	s, err := Open(store, "gold", 1, "", tables)
	if err != nil {
		t.Fatal(err)
	}
	c := connect(t, s)
	used := map[string]bool{}
	do := func(tool string, a args) {
		t.Helper()
		used[tool] = true
		if text, refused := raw(t, c, tool, a); refused {
			t.Error(tool, a, text)
		}
	}
	for year := range 3 {
		home := ask[list[planetLine]](t, c, "list_planets", args{"filter": "own"}).Items[0]
		var near []int
		for _, p := range ask[list[planetLine]](t, c, "list_planets", args{"limit": mostListed}).Items {
			if p.ID != home.ID {
				near = append(near, p.ID)
			}
		}
		own := ask[list[fleetLine]](t, c, "list_fleets", args{"filter": "own"}).Items
		if year == 0 {
			do("create_design", design4("Eye", args{"slot": 0, "part": "engines:1"}, args{"slot": 1, "part": "scanners:0"}))
			do("set_battle_plan", args{"name": "Careful", "tactic": "disengage"})
			do("set_fleet_battle_plan", args{"fleet_id": own[0].ID, "battle_plan": 1})
			do("set_ship_route", args{"planet_id": home.ID, "target_planet_id": near[0]})
			for n, f := range own {
				if ask[fleet](t, c, "get_fleet", args{"fleet_id": f.ID}).Own.CargoCapacity == 0 {
					do("set_route", args{"fleet_id": f.ID, "waypoints": []args{{"planet_id": near[n]}, {"planet_id": near[n+7], "warp": 5}}})
				} else {
					do("transfer_cargo", args{"from": at("planet_id", home.ID), "to": at("fleet_id", f.ID), "amount": args{"colonists_kt": 10, "ironium_kt": 1}})
				}
			}
			do("rename_fleet", args{"fleet_id": own[0].ID, "name": "First"})
		}
		have := ask[planet](t, c, "get_planet", args{"planet_id": home.ID})
		queue := build("factory", 5+year, "mine", 5)
		for _, b := range have.Own.CanBuild {
			if b.Name == "Eye" {
				queue = append(build(b.Item, 2), queue...)
			}
		}
		do("set_production", args{"planet_id": home.ID, "queue": queue, "only_leftovers_to_research": year == 1})
		do("set_research", args{"field": techFields[year], "percent": 10 * year})
		do("set_relation", args{"player": 2, "relation": relationNames[year]})
		do("send_message", args{"to_player": 2 * (year % 2), "text": "Hello"})
		if year > 0 {
			for _, f := range own {
				if f.Ships > 1 {
					do("split_all", args{"fleet_id": f.ID})
				}
			}
			do("set_repeat_orders", args{"fleet_id": own[0].ID, "repeat": true})
		}
		if year == 2 {
			do("delete_battle_plan", args{"plan": 1})
			do("delete_design", args{"design": 0, "confirm": true})
		}
		do("submit_turn", nil)
		if err := game.Generate(time.UnixMilli(int64(year) + 2)); err != nil || len(game.Warnings) != 0 {
			t.Fatal(year, game.Warnings, err)
		}
		do("reload_turn", nil)
		if status := ask[Status](t, c, "game_status", nil); status.Year != 2401+year || status.UnsavedChanges {
			t.Errorf("%+v", status)
		}
	}
	if len(used) < 17 {
		t.Error("used only", used)
	}
	if have := ask[research](t, c, "get_research", nil); have.Field != "propulsion" || have.Percent != 20 {
		t.Errorf("%+v", have)
	}
	if d := ask[list[designLine]](t, c, "list_designs", args{"filter": "own"}); !slices.ContainsFunc(d.Items, func(d designLine) bool { return d.Name == "Eye" && *d.Remaining > 0 }) {
		t.Errorf("no ship of the new design was built: %+v", d)
	}
}
