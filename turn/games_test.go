package turn

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// savedState is a line of state.tsv: the generator before the turn of a year.
type savedState struct {
	year   int
	random engine.Random
}

// stageState is a line of stages.tsv: the generator after a step of the turn.
type stageState struct {
	stage  string
	random engine.Random
}

func readTable(path string) ([][]string, error) {
	data, err := os.ReadFile(path)
	var rows [][]string
	for line := range strings.Lines(string(data)) {
		rows = append(rows, strings.Split(strings.TrimRight(line, "\r\n"), "\t"))
	}
	return rows, err
}

func parseRandom(a, b string) (engine.Random, error) {
	x, err := strconv.ParseInt(a, 10, 32)
	if err != nil {
		return engine.Random{}, err
	}
	y, err := strconv.ParseInt(b, 10, 32)
	return engine.Random{A: int32(x), B: int32(y)}, err
}

func readStates(folder string) ([]savedState, error) {
	rows, err := readTable(filepath.Join(folder, "state.tsv"))
	if err != nil {
		return nil, err
	}
	var states []savedState
	for _, row := range rows[min(1, len(rows)):] {
		if len(row) < 4 {
			return nil, fmt.Errorf("line %q", row)
		}
		year, err := strconv.Atoi(row[0])
		if err != nil {
			return nil, err
		}
		random, err := parseRandom(row[2], row[3])
		if err != nil {
			return nil, err
		}
		states = append(states, savedState{year, random})
	}
	return states, nil
}

// readStages gives the steps of the turns that drew numbers, by year.
func readStages(folder string) (map[int][]stageState, error) {
	rows, err := readTable(filepath.Join(folder, "stages.tsv"))
	stages := map[int][]stageState{}
	for _, row := range rows {
		if len(row) != 6 || row[1] != "turn" {
			continue
		}
		year, err := strconv.Atoi(row[0])
		if err != nil {
			return nil, err
		}
		random, err := parseRandom(row[4], row[5])
		if err != nil {
			return nil, err
		}
		stages[year] = append(stages[year], stageState{row[2], random})
	}
	return stages, err
}

// goldenGames gives the folders of the games with a saved state for each year.
func goldenGames(t *testing.T) (folders []string, tables *files.Tables) {
	t.Helper()
	root, _, tables := golden(t)
	found, err := filepath.Glob(filepath.Join(root, "*", "state.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range found {
		folders = append(folders, filepath.Dir(path))
	}
	if len(folders) == 0 {
		t.Skip("no golden games: run make golden-games in the decomp")
	}
	return folders, tables
}

func yearFolder(game string, year int) string {
	return filepath.Join(game, fmt.Sprintf("year_%d", year))
}

// compareStages tells the first step after which the generator is not where it should be.
func compareStages(want, have []stageState) string {
	for n := range max(len(want), len(have)) {
		switch {
		case n >= len(have):
			return fmt.Sprintf("no draws in %s", want[n].stage)
		case n >= len(want):
			return fmt.Sprintf("too many draws, in %s", have[n].stage)
		case want[n] != have[n]:
			return fmt.Sprintf("generator %v after %s, want %v after %s", have[n].random, have[n].stage, want[n].random, want[n].stage)
		}
	}
	return ""
}

// withoutRemains takes out of the blocks what the original leaves in waypoints by chance (GOLDEN_GAMES.md): high
// bits of the flags at a planet, and the orders of a task that has none. They are what the memory held before.
func withoutRemains(blocks []files.Block) []files.Block {
	const withOrders, short, shortSize, unused = 19, 20, 8, engine.WaypointKeepsPlace | 0xc000
	blocks = slices.Clone(blocks)
	for n := range blocks {
		b := &blocks[n]
		if b.Type != withOrders && b.Type != short || len(b.Data) < shortSize {
			continue
		}
		b.Data = slices.Clone(b.Data)
		w := engine.Waypoint{Flags: binary.LittleEndian.Uint16(b.Data[6:])}
		if w.TargetKind() == engine.WaypointPlanet {
			binary.LittleEndian.PutUint16(b.Data[6:], w.Flags&^unused)
		}
		switch w.Task() {
		case engine.TaskTransport, engine.TaskLayMines, engine.TaskPatrol, engine.TaskTransfer:
		default:
			b.Type, b.Data = short, b.Data[:shortSize]
		}
	}
	return blocks
}

// compareTurnFiles is compareFiles without the differences that are only such remains.
func compareTurnFiles(name string, want, have []byte, universe *engine.Game, tables *files.Tables) []string {
	diffs := compareFiles(name, want, have, universe, tables)
	if len(diffs) == 0 {
		return nil
	}
	a, ha, errA := files.ReadAll(want, tables.Seeds)
	b, hb, errB := files.ReadAll(have, tables.Seeds)
	if errA != nil || errB != nil || ha.Turn != hb.Turn || ha.Player() != hb.Player() {
		return diffs
	}
	same := func(a, b files.Block) bool { return a.Type == b.Type && (a.Type == 8 || bytes.Equal(a.Data, b.Data)) }
	if slices.EqualFunc(withoutRemains(a), withoutRemains(b), same) {
		return nil
	}
	return diffs
}

// playYear makes the turn of a saved year and tells what differs from the next one.
func playYear(game string, state savedState, stages []stageState, tables *files.Tables) (stage string, diffs []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the turn panics: %v", r)
		}
	}()
	now, err := readYear(yearFolder(game, state.year), tables)
	if err != nil {
		return "", nil, err
	}
	next, err := readYear(yearFolder(game, state.year+1), tables)
	if err != nil {
		return "", nil, err
	}
	g, x, err := files.ReadHost(now.host, now.universe, tables)
	if err != nil {
		return "", nil, err
	}
	orders, err := now.readOrders(g, tables)
	if err != nil {
		return "", nil, err
	}
	g.Random = state.random
	last := state.random
	var have []stageState
	r, err := Generate(g, tables, orders, Options{OldTurns: now.turns, HostPassword: x.Password, Marks: x.Header.Flags & (files.FlagTurnedIn | files.FlagInUse), Trace: func(stage string, a, b int32) {
		random := engine.Random{A: a, B: b}
		if random == last {
			return
		}
		last = random
		if n := len(have); n > 0 && have[n-1].stage == stage {
			have[n-1].random = random
		} else {
			have = append(have, stageState{stage, random})
		}
	}})
	if err != nil {
		return "", nil, err
	}
	made, _, err := files.ReadHost(r.Host, next.universe, tables) // without the empty fleets
	if err == nil {
		err = made.CheckInvariants()
	}
	if err != nil {
		return "", nil, err
	}
	stage = compareStages(stages, have)
	for n := range next.turns {
		name := fmt.Sprintf("GOLD.M%d", n+1)
		diffs = append(diffs, compareTurnFiles(name, next.turns[n], r.Turns[n], next.universe, tables)...)
	}
	d := compareTurnFiles("GOLD.HST", next.host, r.Host, next.universe, tables)
	return stage, append(d, diffs...), nil
}

// TestGoldenGames makes every turn of the games of docs/GOLDEN_GAMES.md, each from the saved files of its year.
func TestGoldenGames(t *testing.T) {
	if os.Getenv("STARS_GOLDEN_GAMES") == "" {
		t.Skip("STARS_GOLDEN_GAMES is not set; set it to 1 to make the turns of all golden games")
	}
	folders, tables := goldenGames(t)
	table := []string{fmt.Sprintf("%-10s %5s %7s", "game", "years", "matched")}
	for _, folder := range folders {
		name := filepath.Base(folder)
		t.Run(name, func(t *testing.T) {
			states, err := readStates(folder)
			if err != nil {
				t.Fatal(err)
			}
			stages, err := readStages(folder)
			if err != nil {
				t.Fatal(err)
			}
			matched, reported := 0, false
			for _, s := range states[:len(states)-1] {
				stage, diffs, err := playYear(folder, s, stages[s.year], tables)
				if err == nil && stage == "" && len(diffs) == 0 {
					matched++
					continue
				}
				if reported {
					continue
				}
				reported = true
				t.Errorf("first difference: year %d to %d: %v; %s; %d fields", s.year, s.year+1, err, stage, len(diffs))
				for _, d := range diffs[:min(len(diffs), 12)] {
					t.Log(d)
				}
			}
			table = append(table, fmt.Sprintf("%-10s %5d %7d", name, len(states)-1, matched))
		})
	}
	t.Log("\n" + strings.Join(table, "\n"))
}

func TestStateFileComplete(t *testing.T) {
	folders, _ := goldenGames(t)
	for _, folder := range folders {
		name := filepath.Base(folder)
		states, err := readStates(folder)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		years, err := filepath.Glob(filepath.Join(folder, "year_*"))
		if err != nil || len(years) != len(states) {
			t.Errorf("%s: %d states for %d years, %v", name, len(states), len(years), err)
		}
		for n, s := range states {
			if s.year != n || s.random.A < 1 || s.random.A > 2147483562 || s.random.B < 1 || s.random.B > 2147483398 {
				t.Errorf("%s: line %d has year %d, state %v", name, n, s.year, s.random)
			}
		}
	}
}

func TestGoldenGamesReportFormat(t *testing.T) {
	root, _, tables := golden(t)
	year, err := readYear(filepath.Join(root, "turn_2"), tables)
	if err != nil {
		t.Fatal(err)
	}
	g, x, err := files.ReadHost(year.host, year.universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	p := g.PlanetByID(13)
	before := p.SurfaceCargo[engine.Minerals]
	p.SurfaceCargo[engine.Minerals]++
	want := []string{fmt.Sprintf("GOLD.HST: planet 13 SurfaceCargo[3] = %d, want %d", before+1, before)}
	if got := compareFiles("GOLD.HST", year.host, files.WriteHost(g, x, tables), year.universe, tables); !slices.Equal(got, want) {
		t.Errorf("report %q, want %q", got, want)
	}
}
