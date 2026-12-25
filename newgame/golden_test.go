package newgame

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/turn"
)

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

func decomp(t *testing.T) string {
	t.Helper()
	folder := os.Getenv("STARS_DECOMP")
	if folder == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	return folder
}

func read(t *testing.T, path ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func check[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

// changePlayers does what tests/scenarios/test_golden_games.c does to the players before the game is made.
func changePlayers(t *testing.T, list []byte, races []engine.Player, data *gamedata.Data) {
	for line := range strings.Lines(string(list)) {
		var player, kind, level int
		var race string
		if _, err := fmt.Sscan(line, &player, &kind, &level, &race); err != nil {
			t.Fatal(err)
		}
		p := &races[player]
		if race == "table" {
			table := ComputerRace(kind, level, data)
			table.PlayerID, table.DesignCount, table.PlanetCount, table.FleetAndSBCounts = p.PlayerID, p.DesignCount, p.PlanetCount, p.FleetAndSBCounts
			table.RecordFlags, table.HomePlanetID, table.Rank, table.Password = p.RecordFlags, p.HomePlanetID, p.Rank, p.Password
			table.SpecialParts, table.TurnFlags, table.ZipProduction, table.Relations = p.SpecialParts, p.TurnFlags, p.ZipProduction, p.Relations
			table.Name, table.PluralName = p.Name, p.PluralName
			*p = table
		} else {
			p.StatusFlags = p.StatusFlags&engine.PlayerStatusInFile | engine.PlayerStatusComputer | uint8(level<<engine.PlayerAILevelShift|kind<<engine.PlayerAIKindShift)
		}
	}
}

// compareFiles compares the headers without the salt, which comes from the clock too, and the records.
func compareFiles(t *testing.T, name string, want, have []byte, tables *files.Tables) {
	t.Helper()
	if bytes.Equal(want, have) {
		return
	}
	a, ha, errA := files.ReadAll(want, tables.Seeds)
	b, hb, errB := files.ReadAll(have, tables.Seeds)
	if errA != nil || errB != nil {
		t.Errorf("%s: %v, %v", name, errA, errB)
		return
	}
	ha.PlayerSalt, hb.PlayerSalt = uint16(ha.Player()), uint16(hb.Player())
	check(t, name+": header", hb, ha)
	check(t, name+": number of records", len(b), len(a))
	shown := 0
	for n := range min(len(a), len(b)) {
		if a[n].Type != 8 && (a[n].Type != b[n].Type || !bytes.Equal(a[n].Data, b[n].Data)) {
			if shown++; shown > 3 {
				return
			}
			t.Errorf("%s: record %d of type %d\n% x, want type %d\n% x", name, n, b[n].Type, b[n].Data, a[n].Type, a[n].Data)
		}
	}
}

// compareUniverse compares two universe files: their places are no records.
func compareUniverse(t *testing.T, want, have []byte, tables *files.Tables) {
	t.Helper()
	a, ha, errA := files.ReadUniverse(want, tables)
	b, hb, errB := files.ReadUniverse(have, tables)
	if errA != nil || errB != nil {
		t.Errorf("universe: %v, %v", errA, errB)
		return
	}
	check(t, "universe: settings", b.Header, a.Header)
	check(t, "universe: places", fmt.Sprint(b.Positions), fmt.Sprint(a.Positions))
	check(t, "universe: names", fmt.Sprint(b.PlanetNames), fmt.Sprint(a.PlanetNames))
	ha.Header.PlayerSalt, hb.Header.PlayerSalt = 0, 0
	check(t, "universe: header", hb.Header, ha.Header)
}

func parseRandom(t *testing.T, a, b string) engine.Random {
	t.Helper()
	x, errA := strconv.ParseInt(a, 10, 32)
	y, errB := strconv.ParseInt(b, 10, 32)
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	return engine.Random{A: int32(x), B: int32(y)}
}

func TestCreationEqualsGolden(t *testing.T) {
	defs := filepath.Join(decomp(t), "tests", "golden_defs")
	data := gameData(t)
	tables := files.NewTables(data)
	found, err := filepath.Glob(filepath.Join(defs, "*.def"))
	if err != nil || len(found) == 0 {
		t.Fatal("no definition files", err)
	}
	for _, def := range found {
		name := strings.TrimSuffix(filepath.Base(def), ".def")
		folder := filepath.Join(decomp(t), "tests", "golden", name)
		if _, err := os.Stat(folder); err != nil {
			t.Skip("no golden games: run make golden-games in the decomp")
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := os.Stat(filepath.Join(folder, "orders")); err == nil {
				t.Skip("its year 0 was changed by turn/people_test.go")
			}
			year := filepath.Join(folder, "year_0")
			var rnd engine.Random
			s, races, seed, err := ParseDefinition(read(t, def), func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(year, name)) }, data, &rnd)
			if err != nil {
				t.Fatal(err)
			}
			check(t, "file name", s.FileName, "GOLD")
			if seed>>16 != 20260101>>16 && seed>>16 != 20260150>>16 && seed != 777004 {
				t.Errorf("seed %d", seed)
			}
			changes, err := os.ReadFile(filepath.Join(defs, name+".players"))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			changePlayers(t, changes, races, data)
			xy := read(t, year, "GOLD.XY")
			golden, _, err := files.ReadUniverse(xy, tables)
			if err != nil {
				t.Fatal(err)
			}
			clock := golden.Header.GameID
			g, err := Create(s, races, data, &rnd, clock)
			if err != nil {
				t.Fatal(err)
			}
			if err := g.CheckInvariants(); err != nil {
				t.Error(err)
			}
			states := map[string]engine.Random{}
			for line := range strings.Lines(string(read(t, folder, "stages.tsv"))) {
				if f := strings.Fields(line); len(f) == 6 && f[0] == "0" && f[1] == "create" {
					states[f[2]] = parseRandom(t, f[4], f[5])
				}
			}
			check(t, "generator after create_game", g.Random, states["create_game"])
			r := turn.FirstFiles(g, tables, turn.Options{Tick: clock})
			check(t, "generator after the files", g.Random, states["write_file_header"])
			compareUniverse(t, xy, r.Universe, tables)
			compareFiles(t, "GOLD.HST", read(t, year, "GOLD.HST"), r.Host, tables)
			check(t, "turn files", len(r.Turns), len(races))
			for n, file := range r.Turns {
				m := fmt.Sprintf("GOLD.M%d", n+1)
				compareFiles(t, m, read(t, year, m), file, tables)
			}
		})
	}
}

func TestTutorialGameEqualsGolden(t *testing.T) {
	folder := filepath.Join(decomp(t), "tests", "golden", "turn_1")
	data := gameData(t)
	tables := files.NewTables(data)
	var rnd engine.Random
	rnd.Seed(TutorialSeed, data.Rules.RandomSeedValues)
	check(t, "seeded", rnd, engine.Random{A: 71, B: 41})
	count := rnd
	s, races := TutorialGame(data)
	g, err := Create(s, races, data, &rnd, 0)
	if err != nil {
		t.Fatal(err)
	}
	const tick = 0
	first := turn.FirstFiles(g, tables, turn.Options{Tick: tick})
	check(t, "before the turn", g.Random, engine.Random{A: 773447157, B: 85199943})
	draws := 0
	for ; count != g.Random && draws < 1000; draws++ {
		count.Below(1)
	}
	check(t, "draws", draws, 447)

	universe, _, err := files.ReadUniverse(first.Universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := files.ReadHost(first.Host, universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	host.Random = g.Random
	file, ok := files.TutorialOrders(data.Image.Raw(10000, "10001"), 0)
	if !ok {
		t.Fatal("no orders of the tutorial")
	}
	orders, message, err := files.ReadOrders(file, files.Want{GameID: host.Header.GameID, Tutorial: true, FromProgram: true}, tables)
	if err != nil || orders == nil {
		t.Fatal(message, err)
	}
	r, err := turn.Generate(host, tables, []*files.Orders{orders}, turn.Options{OldTurns: first.Turns})
	if err != nil {
		t.Fatal(err)
	}
	compareUniverse(t, read(t, folder, "GOLD.XY"), first.Universe, tables)
	compareFiles(t, "GOLD.HST", read(t, folder, "GOLD.HST"), r.Host, tables)
	for n, file := range r.Turns {
		m := fmt.Sprintf("GOLD.M%d", n+1)
		compareFiles(t, m, read(t, folder, m), file, tables)
	}
}
