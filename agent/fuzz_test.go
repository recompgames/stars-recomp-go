package agent

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/files"
)

// dice makes arguments out of the bytes of the fuzzer.
type dice struct {
	bytes []byte
	ids   map[string][]int // things that are there, by the name of the argument
	parts []string
}

func (d *dice) next() int {
	if len(d.bytes) == 0 {
		return 0
	}
	b := d.bytes[0]
	d.bytes = d.bytes[1:]
	return int(b)
}

var (
	oddNumbers = []int{-1, -32768, 1 << 15, 1 << 16, 1<<16 + 1, 1<<16 + 2, 1<<16 + 16, math.MaxInt32, math.MinInt32, math.MaxInt64, math.MinInt64}
	oddTexts   = []string{"", " ", "Wren", "it's %d %s", "\x00", "a\nb", "ÿ\u0080", "Ω", "../GAME.hst", strings.Repeat("x", 31), strings.Repeat("ü", 32), strings.Repeat("y", 968), strings.Repeat("z", 5000)}
	allWords   = slices.Concat(cargoKinds, nextFields, relationNames, taskNames, cargoActions, tactics, battleTargets, attackWhom, partKinds, planetItems, []string{onePlayer, planetScanner})
)

// value makes one that a schema allows, sometimes with an odd number or text in it. name is that of the argument.
func (d *dice) value(name string, schema map[string]any) any {
	kind := schema["type"]
	if several, ok := kind.([]any); ok { // null and another one
		kind = several[len(several)-1]
	}
	switch kind {
	case "object":
		out := args{}
		if of, ok := schema["additionalProperties"].(map[string]any); ok {
			for range d.next() % 4 {
				out[cargoKinds[d.next()%len(cargoKinds)]] = d.value("", of)
			}
		}
		properties, _ := schema["properties"].(map[string]any)
		required, _ := schema["required"].([]any)
		for _, name := range slices.Sorted(func(yield func(string) bool) {
			for name := range properties {
				if !yield(name) {
					return
				}
			}
		}) {
			if slices.Contains(required, any(name)) || d.next()%3 == 0 {
				out[name] = d.value(name, properties[name].(map[string]any))
			}
		}
		return out
	case "array":
		out := []any{}
		for range d.next() % 5 {
			out = append(out, d.value(name, schema["items"].(map[string]any)))
		}
		return out
	case "boolean":
		return d.next()%2 == 1
	case "integer":
		how, n := d.next(), d.next()
		if known := d.ids[name]; how < 200 && len(known) > 0 {
			if how < 60 {
				n %= 2
			}
			return known[n%len(known)]
		}
		if how > 230 {
			return oddNumbers[n%len(oddNumbers)]
		}
		return n % 48
	}
	how, n := d.next(), d.next()
	switch {
	case name == "part" && how < 220:
		return d.parts[n%len(d.parts)]
	case name == "item" && how < 60:
		return []string{shipItem, starbaseItem}[n%2] + string(rune('0'+d.next()%10))
	case how < 200 && name != "name" && name != "text":
		for _, words := range [][]string{nextFields, relationNames, taskNames, cargoActions, tactics, battleTargets, attackWhom, planetItems} {
			if text, _ := schema["description"].(string); words[1] != "" && strings.Contains(text, words[1]) {
				return words[n%len(words)]
			}
		}
		return allWords[(n+how)%len(allWords)]
	}
	return oddTexts[n%len(oddTexts)]
}

// Whatever arguments the changing tools get, nothing breaks: a refusal leaves everything as it was, and what was
// done is the same when the orders are saved and opened again.
func FuzzTools(f *testing.F) {
	for tool := range byte(20) {
		for start := range byte(3) {
			seed := []byte{start}
			for n := range 60 {
				seed = append(seed, tool, byte(n)*37+tool*11, byte(n)*start)
			}
			f.Add(seed)
		}
	}
	f.Fuzz(giveOrders)
}

func giveOrders(t *testing.T, data []byte) {
	d := &dice{bytes: data}
	from := []struct {
		game         string
		year, player int
	}{{"people", 1, 1}, {"away", 51, 1}, {"ai_all", 22, 1}}[d.next()%3]
	s, c := turnOf(t, from.game, from.year, from.player)
	d.ids = map[string][]int{"other_fleet_ids": {}, "slot": {0, 1, 2, 3, 4}, "player": {1, 2, 3}, "to_player": {0, 1, 2}, "new_owner": {1, 2, 3}, "count": {0, 1, 2}}
	g, me := s.client.Game, s.client.Player
	for _, p := range g.Planets {
		if p.Owner == me {
			d.ids["planet_id"] = append(d.ids["planet_id"], int(p.ID))
		}
	}
	for _, fleet := range g.Fleets { // those that can exchange something with a planet stand first
		at := len(d.ids["fleet_id"])
		if fleet.Owner != me && at > 0 {
			continue
		}
		if home := slices.Index(d.ids["planet_id"], int(fleet.PlanetID)); fleet.Owner == me && home >= 0 {
			at = 0
			d.ids["planet_id"][0], d.ids["planet_id"][home] = d.ids["planet_id"][home], d.ids["planet_id"][0]
		}
		d.ids["fleet_id"] = slices.Insert(d.ids["fleet_id"], at, int(fleet.ID))
	}
	d.ids["other_fleet_ids"] = d.ids["fleet_id"]
	for _, starbase := range []bool{false, true} {
		for _, hull := range s.client.UsableHulls(starbase) {
			d.ids["hull"] = append(d.ids["hull"], int(hull))
		}
		for _, part := range s.client.PartsFor(designable, starbase) {
			d.parts = append(d.parts, partID(part.Category, part.Item))
		}
	}
	for _, o := range s.client.Game.MapObjects {
		d.ids["map_object_id"] = append(d.ids["map_object_id"], int(o.IDKind))
	}
	var tools []*mcp.Tool
	for tool, err := range c.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		if !tool.Annotations.ReadOnlyHint && !slices.Contains([]string{"save_orders", "submit_turn", "reload_turn"}, tool.Name) {
			tools = append(tools, tool)
		}
	}
	for range 6 {
		if len(d.bytes) == 0 {
			break
		}
		tool := tools[d.next()%len(tools)]
		a := d.value("", tool.InputSchema.(map[string]any)).(args)
		before := state(s.client)
		if text, refused := raw(t, c, tool.Name, a); refused && state(s.client) != before {
			given, _ := json.Marshal(a)
			t.Fatalf("%s %s was refused with %q, but changed something", tool.Name, given, text)
		}
	}
	if err := s.Save(false); err != nil {
		t.Fatal(err)
	}
	again := s.files
	again.Orders = s.store.(*memory).files["gold.x"+string(rune('0'+from.player))]
	opened, message, err := client.Open(again, s.tables)
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	if state(opened) != state(s.client) {
		t.Error("the saved orders give something else")
	}
}
