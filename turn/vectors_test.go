package turn

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// gameData reads the tables of the player's own copy of the game, or skips the test.
func gameData(t *testing.T) *gamedata.Data {
	t.Helper()
	program := os.Getenv("STARS_EXE")
	if program == "" {
		t.Skip("STARS_EXE is not set")
	}
	exe, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// vector reads a case of the files that tests/vectors/emit_battle.c of the decomp writes; the format is there.
type vector struct{ b []byte }

func (v *vector) take(n int) []byte {
	b := v.b[:n]
	v.b = v.b[n:]
	return b
}
func (v *vector) read(to any) {
	if _, err := binary.Decode(v.take(binary.Size(to)), binary.LittleEndian, to); err != nil {
		panic(err)
	}
}
func (v *vector) word() uint16  { return binary.LittleEndian.Uint16(v.take(2)) }
func (v *vector) long() uint32  { return binary.LittleEndian.Uint32(v.take(4)) }
func (v *vector) block() []byte { return v.take(int(v.long())) }

func (v *vector) random() engine.Random {
	return engine.Random{A: int32(v.long()), B: int32(v.long())}
}

func (v *vector) tokens(count uint16) []engine.BattleToken {
	tokens := make([]engine.BattleToken, count)
	v.read(tokens)
	return tokens
}

// eachBattleVector runs check on every case of a file.
func eachBattleVector(t *testing.T, name string, atLeast int, check func(v *vector, data *gamedata.Data) (compared int, same bool)) {
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	data := gameData(t)
	b, err := os.ReadFile(filepath.Join(root, "build", "vectors", name+".bin"))
	if os.IsNotExist(err) {
		t.Skipf("%s.bin is missing in STARS_DECOMP: run make battle-vectors and move-vectors there", name)
	}
	if err != nil {
		t.Fatal(err)
	}
	cases, bad, total := 0, 0, 0
	for file := (vector{b}); len(file.b) >= 4; cases++ {
		size := int(file.long())
		if size > len(file.b) {
			t.Errorf("%s.bin is cut off after %d cases", name, cases)
			break
		}
		compared, same := check(&vector{file.take(size)}, data)
		total += compared
		if !same {
			if bad++; bad <= 3 {
				t.Errorf("%s: case %d differs", name, cases)
			}
			if bad == 3 {
				break
			}
		}
	}
	t.Logf("%s: %d cases, %d comparisons, %d differ", name, cases, total, bad)
	if total < atLeast {
		t.Errorf("%s: only %d comparisons", name, total)
	}
}

type fleetRecord struct {
	ID, Owner            uint16
	Version, Flags       uint8
	PlanetID, X, Y       uint16
	ShipCount, Damage    [16]uint16
	Cargo                [4]uint32
	Fuel                 uint32
	BattlePlan, Unk61    uint8
	WaypointCount        uint16
	Waypoints, Next      uint32
	ChaseLeft, ChaseDone uint16
	ChaseFuel            uint32
	Heading              [2]uint8
	LastMove, Unk77      uint8
	Name                 uint32
}

// state reads a game. The second result is the number of the next battle, the third the stale word.
func (v *vector) state(data *gamedata.Data) (*engine.Game, uint16, uint16) {
	players, planets, fleets, objects, flags := v.word(), v.word(), v.word(), v.word(), v.word()
	next, stale := v.word(), v.word()
	g := &engine.Game{Data: data, Random: v.random()}
	g.Header.PlayerCount, g.Header.PlanetCount = players, planets
	g.Header.Flags80, g.Header.Flags81 = uint8(flags), uint8(flags>>8)
	for p := range players {
		v.read(&g.Players[p])
		v.read(&g.ShipDesigns[p])
		v.read(&g.StarbaseDesigns[p])
		g.BattlePlans[p] = make([]engine.BattlePlan, 5)
		v.read(g.BattlePlans[p])
	}
	for range planets {
		var p engine.Planet
		position := v.long()
		g.Positions = append(g.Positions, engine.Point{X: uint16(position), Y: uint16(position >> 16)})
		record := reflect.ValueOf(&p).Elem()
		for n := range record.NumField() - 1 {
			v.read(record.Field(n).Addr().Interface())
		}
		v.long()
		if count := v.word(); count != engine.None {
			p.Queue = make([]engine.ProdItem, count)
			v.read(p.Queue)
		}
		g.Planets = append(g.Planets, p)
	}
	for range fleets {
		var r fleetRecord
		v.read(&r)
		g.Fleets = append(g.Fleets, &engine.Fleet{ID: r.ID, Owner: r.Owner, Version: r.Version, Flags: r.Flags, PlanetID: r.PlanetID, X: r.X, Y: r.Y,
			ShipCount: r.ShipCount, Damage: r.Damage, Cargo: r.Cargo, Fuel: r.Fuel, BattlePlan: r.BattlePlan, Unknown61: r.Unk61,
			Waypoints: make([]engine.Waypoint, r.WaypointCount), ChaseLeft: r.ChaseLeft, ChaseDone: r.ChaseDone, ChaseFuel: r.ChaseFuel,
			Heading: r.Heading, LastMove: r.LastMove, Unknown77: r.Unk77})
	}
	for range objects {
		var m engine.MapObject
		v.read(&m)
		g.MapObjects = append(g.MapObjects, &m)
	}
	return g, next, stale
}

type sentMessage struct {
	Player, ID, Subject uint16
	Values              [7]uint16
}

// collector is a sink that keeps the messages.
func collector(data *gamedata.Data, to *[]sentMessage) messageSink {
	return func(player, id, subject uint16, values ...uint16) {
		m := sentMessage{Player: player, ID: id, Subject: subject}
		copy(m.Values[:data.MessageValueCount(int(id))], values)
		*to = append(*to, m)
	}
}

// messages reads the message buffer of the original.
func (v *vector) messages() (list []sentMessage) {
	b := vector{v.block()}
	for len(b.b) > 0 {
		head, id := b.take(1)[0], b.word()
		m := sentMessage{Player: uint16(head & 15), ID: id & 0x1ff, Subject: b.word()}
		values := vector{b.take(int(head >> 4))}
		for n := 0; len(values.b) > 0; n++ {
			if id>>(9+n)&1 != 0 {
				m.Values[n] = values.word()
			} else {
				m.Values[n] = uint16(values.take(1)[0])
			}
		}
		list = append(list, m)
	}
	return list
}

func (v *vector) battles() (list []files.Battle) {
	for b := (vector{v.block()}); len(b.b) > 0; {
		list = append(list, b.take(int(binary.LittleEndian.Uint16(b.b[6:]))))
	}
	return list
}

// sameGame compares what a phase left with what the original left.
func sameGame(t *testing.T, got, want *engine.Game) bool {
	same := true
	differ := func(what string, n int, a, b any) {
		if !reflect.DeepEqual(a, b) {
			if same {
				t.Logf("%s %d:\n got %+v\nwant %+v", what, n, a, b)
			}
			same = false
		}
	}
	for n := range got.Header.PlayerCount {
		differ("player", int(n), got.Players[n], want.Players[n])
		for slot, d := range got.ShipDesigns[n] {
			differ(fmt.Sprintf("player %d design", n), slot, d, want.ShipDesigns[n][slot])
		}
	}
	for n := range got.Planets {
		differ("planet", n, got.Planets[n], want.Planets[n])
	}
	for n := range got.Fleets {
		f := *got.Fleets[n]
		f.Next = nil
		differ("fleet", n, f, *want.Fleets[n])
	}
	if len(got.MapObjects)+len(want.MapObjects) != 0 {
		differ("map objects", len(got.MapObjects), got.MapObjects, want.MapObjects)
	}
	differ("generator", 0, got.Random, want.Random)
	return same
}

func sameMessages(t *testing.T, got, want []sentMessage) bool {
	for n := range min(len(got), len(want)) {
		if got[n] != want[n] {
			t.Logf("message %d:\n got %v\nwant %v", n, got[n], want[n])
			return false
		}
	}
	if len(got) != len(want) {
		t.Logf("%d messages, want %d", len(got), len(want))
		return false
	}
	return true
}

func TestVectorsBattles(t *testing.T) {
	eachBattleVector(t, "battles", 900, func(v *vector, data *gamedata.Data) (int, bool) {
		g, next, stale := v.state(data)
		want, wantNext, _ := v.state(data)
		var sent []sentMessage
		b := &battles{g: g, send: collector(data, &sent), nextID: next, staleWord: stale}
		b.fightAll()
		bombPlanets(g, b.send)
		same := true
		messages, recordings := v.messages(), v.battles()
		for n := range min(len(recordings), len(b.recordings)) {
			if !bytes.Equal(b.recordings[n], recordings[n]) {
				t.Logf("battle %d of %d: %s", n, len(recordings), firstDifference(b.recordings[n], recordings[n]))
				sameMessages(t, sent, messages)
				return len(recordings), false
			}
		}
		if len(recordings) != len(b.recordings) || b.nextID != wantNext {
			t.Logf("%d battles, want %d", len(b.recordings), len(recordings))
			same = false
		}
		same = sameMessages(t, sent, messages) && same
		return len(recordings), sameGame(t, g, want) && same
	})
}

func firstDifference(got, want files.Battle) string {
	head, tokens, steps, _ := got.Decode()
	head2, tokens2, steps2, _ := want.Decode()
	text := func(what string, n int, a, b any) string {
		return fmt.Sprintf("%s %d of %d and %d\n got %+v\nwant %+v", what, n, len(steps), len(steps2), a, b)
	}
	for n := range min(len(tokens), len(tokens2)) {
		if tokens[n] != tokens2[n] {
			return text("token", n, tokens[n], tokens2[n])
		}
	}
	for n := range min(len(steps), len(steps2)) {
		if !reflect.DeepEqual(steps[n], steps2[n]) {
			return text("step", n, steps[n], steps2[n])
		}
	}
	return text("head", 0, head, head2)
}

func TestVectorsBombs(t *testing.T) {
	eachBattleVector(t, "bombs", 1000, func(v *vector, data *gamedata.Data) (int, bool) {
		g, _, _ := v.state(data)
		want, _, _ := v.state(data)
		var sent []sentMessage
		linkFleetsAtSamePlace(g)
		bombPlanets(g, collector(data, &sent))
		messages := v.messages()
		same := sameMessages(t, sent, messages)
		return len(messages) / 2, sameGame(t, g, want) && same
	})
}

func TestVectorsBattleTokens(t *testing.T) {
	eachBattleVector(t, "battle_tokens", 2000, func(v *vector, data *gamedata.Data) (int, bool) {
		g, _, _ := v.state(data)
		first, sides, players := g.Fleets[v.word()], v.word(), v.word()
		count, lowest, highest := v.word(), v.word(), v.word()
		tokens, random := v.tokens(count), v.random()
		linkFleetsAtSamePlace(g)
		f := &fight{battles: &battles{g: g}, battleSides: &battleSides{ring: fleetRing(first), present: players, count: int(sides)}}
		f.createTokens()
		same := slices.Equal(f.tokens, tokens) && uint16(f.lowest) == lowest&0xff && uint16(f.highest) == highest&0xff && g.Random == random
		if !same {
			t.Logf("%d tokens, want %d; initiatives %d %d, want %d %d; generator %v, want %v", len(f.tokens), count, f.lowest, f.highest, lowest, highest, g.Random, random)
			for n := range min(len(f.tokens), len(tokens)) {
				if f.tokens[n] != tokens[n] {
					t.Logf("token %d\n got %+v\nwant %+v", n, f.tokens[n], tokens[n])
					break
				}
			}
		}
		return len(tokens), same
	})
}

func TestVectorsSquareRating(t *testing.T) {
	eachBattleVector(t, "square_ratings", 2000, func(v *vector, data *gamedata.Data) (int, bool) {
		g, _, _ := v.state(data)
		f := &fight{battles: &battles{g: g}, tokens: v.tokens(v.word())}
		ratings, same := int(v.word()), true
		for n := range ratings {
			token, square, mainTarget, enemies := v.word(), uint8(v.word()), v.word() != 0, v.word()
			g.Random = v.random()
			rating, after := int32(v.long()), v.random()
			got := f.rateSquare(&f.tokens[token], square, mainTarget, enemies)
			if got != rating || g.Random != after {
				t.Logf("rating %d of square %#x: %d, want %d", n, square, got, rating)
				same = false
			}
		}
		return ratings, same
	})
}
