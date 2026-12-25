package turn

import (
	"bytes"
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

// golden finds the games that the original made, or skips the test.
func golden(t *testing.T) (folder string, data *gamedata.Data, tables *files.Tables) {
	t.Helper()
	decomp := os.Getenv("STARS_DECOMP")
	if decomp == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	data = gameData(t)
	return filepath.Join(decomp, "tests", "golden"), data, files.NewTables(data)
}

// savedYear is what a folder holds of one year.
type savedYear struct {
	universe *engine.Game
	host     []byte
	turns    [][]byte // the .M files by player
	orders   [][]byte // the .X files by player, nil for none
}

func readYear(folder string, tables *files.Tables) (*savedYear, error) {
	s := new(savedYear)
	var err error
	if s.host, err = os.ReadFile(filepath.Join(folder, "GOLD.HST")); err != nil {
		return nil, err
	}
	xy, err := os.ReadFile(filepath.Join(folder, "GOLD.XY"))
	if err != nil {
		return nil, err
	}
	if s.universe, _, err = files.ReadUniverse(xy, tables); err != nil {
		return nil, err
	}
	for player := range s.universe.Header.PlayerCount {
		m, err := os.ReadFile(filepath.Join(folder, fmt.Sprintf("GOLD.M%d", player+1)))
		if err != nil {
			return nil, err
		}
		x, err := os.ReadFile(filepath.Join(folder, fmt.Sprintf("GOLD.X%d", player+1)))
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		s.turns, s.orders = append(s.turns, m), append(s.orders, x)
	}
	return s, nil
}

// readOrders reads the orders files as the host does.
func (s *savedYear) readOrders(g *engine.Game, tables *files.Tables) ([]*files.Orders, error) {
	all := make([]*files.Orders, len(s.orders))
	for player, data := range s.orders {
		if data == nil {
			continue
		}
		want := files.Want{Player: player, GameID: g.Header.GameID, Turn: g.Header.Turn, Tag: g.Header.Flags81 >> 1 & 7}
		o, message, err := files.ReadOrders(data, want, tables)
		if err != nil || o == nil {
			return nil, fmt.Errorf("orders of player %d: message %d, %v", player, message, err)
		}
		all[player] = o
	}
	return all, nil
}

// compareFiles compares the records of two files after decryption and tells the first differences. The salts in
// the headers come from the clock too, so they are left out.
func compareFiles(name string, want, have []byte, universe *engine.Game, tables *files.Tables) []string {
	if bytes.Equal(want, have) {
		return nil
	}
	a, ha, err := files.ReadAll(want, tables.Seeds)
	if err != nil {
		return []string{fmt.Sprintf("%s: golden file: %v", name, err)}
	}
	b, hb, err := files.ReadAll(have, tables.Seeds)
	if err != nil {
		return []string{fmt.Sprintf("%s: new file: %v", name, err)}
	}
	var diffs []string
	if ha.GameID != hb.GameID || ha.Turn != hb.Turn || ha.Version != hb.Version || ha.Player() != hb.Player() || ha.Tag() != hb.Tag() || ha.Kind() != hb.Kind() || ha.Flags != hb.Flags {
		diffs = append(diffs, fmt.Sprintf("%s: header %+v, want %+v", name, hb, ha))
	}
	same := len(a) == len(b)
	for n := 0; same && n < len(a); n++ {
		same = a[n].Type == b[n].Type && (a[n].Type == 8 || bytes.Equal(a[n].Data, b[n].Data))
	}
	if same {
		return diffs
	}
	read := func(data []byte) ([]*engine.Game, []*files.FileExtras, error) {
		if ha.Kind() == files.KindHost {
			g, x, err := files.ReadHost(data, universe, tables)
			return []*engine.Game{g}, []*files.FileExtras{x}, err
		}
		return files.ReadTurnYears(data, universe, tables)
	}
	ga, xa, errA := read(want)
	gb, xb, errB := read(have)
	if errA != nil || errB != nil {
		return append(diffs, fmt.Sprintf("%s: %v, %v", name, errA, errB))
	}
	before := len(diffs)
	if len(ga) != len(gb) {
		return append(diffs, fmt.Sprintf("%s: %d years, want %d", name, len(gb), len(ga)))
	}
	for n := range ga {
		diffs = append(diffs, compareGames(name, ga[n], gb[n])...)
		for field, pair := range map[string][2]any{"messages": {xa[n].Messages, xb[n].Messages}, "comments": {xa[n].Comments, xb[n].Comments}, "battles": {xa[n].Battles, xb[n].Battles}} {
			compareValues(name+": "+field, reflect.ValueOf(pair[0]), reflect.ValueOf(pair[1]), &diffs)
		}
	}
	if len(diffs) == before { // a difference in what the readers drop
		for n := range max(len(a), len(b)) {
			if n >= len(a) || n >= len(b) || a[n].Type != b[n].Type || !bytes.Equal(a[n].Data, b[n].Data) && a[n].Type != 8 {
				at := func(all []files.Block) string {
					if n >= len(all) {
						return "nothing"
					}
					return fmt.Sprintf("type %d: % x", all[n].Type, all[n].Data)
				}
				return append(diffs, fmt.Sprintf("%s: block %d is %s, want %s", name, n, at(b), at(a)))
			}
		}
	}
	return diffs
}

// compareGames tells the fields that differ, by the ids of the records.
func compareGames(name string, want, have *engine.Game) (diffs []string) {
	a, b := reflect.ValueOf(want).Elem(), reflect.ValueOf(have).Elem()
	for n := range a.NumField() {
		switch field := a.Type().Field(n).Name; field {
		case "Data", "Positions", "PlanetNames", "Random":
		case "Planets":
			compareByID(name+": planet", want.Planets, have.Planets, func(p engine.Planet) uint16 { return p.ID }, &diffs)
		case "Fleets":
			compareByID(name+": fleet", want.Fleets, have.Fleets, func(f *engine.Fleet) uint16 { return f.ID }, &diffs)
		default:
			compareValues(name+": "+field, a.Field(n), b.Field(n), &diffs)
		}
	}
	return diffs
}

func compareByID[T any](name string, want, have []T, id func(T) uint16, diffs *[]string) {
	for _, w := range want {
		n := slices.IndexFunc(have, func(h T) bool { return id(h) == id(w) })
		if n < 0 {
			*diffs = append(*diffs, fmt.Sprintf("%s %d is missing", name, id(w)))
			continue
		}
		compareValues(fmt.Sprintf("%s %d", name, id(w)), reflect.ValueOf(w), reflect.ValueOf(have[n]), diffs)
	}
	for _, h := range have {
		if !slices.ContainsFunc(want, func(w T) bool { return id(h) == id(w) }) {
			*diffs = append(*diffs, fmt.Sprintf("%s %d should not be there", name, id(h)))
		}
	}
}

func compareValues(name string, want, have reflect.Value, diffs *[]string) {
	switch want.Kind() {
	case reflect.Pointer:
		if !want.IsNil() && !have.IsNil() {
			compareValues(name, want.Elem(), have.Elem(), diffs)
			return
		}
	case reflect.Struct:
		for n := range want.NumField() {
			compareValues(name+" "+want.Type().Field(n).Name, want.Field(n), have.Field(n), diffs)
		}
		return
	case reflect.Slice, reflect.Array:
		if want.Len() != have.Len() {
			*diffs = append(*diffs, fmt.Sprintf("%s has %d entries, want %d: %v, want %v", name, have.Len(), want.Len(), have, want))
			return
		}
		for n := range want.Len() {
			compareValues(fmt.Sprintf("%s[%d]", name, n), want.Index(n), have.Index(n), diffs)
		}
		return
	}
	if w, h := fmt.Sprint(want), fmt.Sprint(have); w != h {
		*diffs = append(*diffs, fmt.Sprintf("%s = %s, want %s", name, h, w))
	}
}

// goldenTurn makes the turn from turn_1 to turn_2 of the tutorial's game. g is what the new host file says.
func goldenTurn(t *testing.T, trace func(stage string, a, b int32)) (g, want *engine.Game, r *Result, end *savedYear, tables *files.Tables) {
	folder, data, tables := golden(t)
	start, err := readYear(filepath.Join(folder, "turn_1"), tables)
	if err != nil {
		t.Fatal(err)
	}
	if end, err = readYear(filepath.Join(folder, "turn_2"), tables); err != nil {
		t.Fatal(err)
	}
	g, x, err := files.ReadHost(start.host, start.universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	x.Forget()
	if want, _, err = files.ReadHost(end.host, end.universe, tables); err != nil {
		t.Fatal(err)
	}
	// The orders of the person come from the program.
	file, ok := files.TutorialOrders(data.Image.Raw(10000, "10001"), g.Header.Turn)
	if !ok {
		t.Fatal("no orders of the tutorial")
	}
	h, _, err := files.ReadOrders(file, files.Want{Turn: g.Header.Turn, GameID: orderGameID(t, file, tables), FromProgram: true}, tables)
	if err != nil || h == nil {
		t.Fatalf("orders of the tutorial: %v", err)
	}
	for _, order := range h.Log { // TODO(P6.1): applyOrders does this
		if c, _ := order.Decode(tables); c != nil {
			q := c.(files.ProductionOrder)
			g.PlanetByID(q.Planet).Queue = slices.Clone(q.Queue)
		}
	}
	g.Random = tutorialRandom
	r, err = Generate(g, tables, []*files.Orders{h}, Options{OldTurns: start.turns, Trace: trace})
	if err != nil {
		t.Fatal(err)
	}
	state := g.Random
	if g, _, err = files.ReadHost(r.Host, end.universe, tables); err != nil {
		t.Fatal(err)
	}
	g.Random = state
	return g, want, r, end, tables
}

// tutorialRandom is the state of the generator before that turn (REIMPLEMENTATION.md of the decomp, section 7).
var tutorialRandom = engine.Random{A: 2056034750, B: 656429877}

func orderGameID(t *testing.T, file []byte, tables *files.Tables) uint32 {
	_, h, err := files.ReadAll(file, tables.Seeds)
	if err != nil {
		t.Fatal(err)
	}
	return h.GameID
}

func TestGoldenTurn2Population(t *testing.T) {
	g, _, _, _, _ := goldenTurn(t, nil)
	for id, want := range map[uint16][2]int{10: {1234, 62}, 13: {1322, 50}} {
		p := g.PlanetByID(id)
		if got := [2]int{int(p.SurfaceCargo[3]), int(p.ColonistHundredths())}; got != want {
			t.Errorf("planet %d: %v colonists, want %v", id, got, want)
		}
	}
}

func TestGoldenTurn2Fleets(t *testing.T) {
	g, want, _, _, _ := goldenTurn(t, nil)
	var diffs []string
	compareByID("fleet", want.Fleets, g.Fleets, func(f *engine.Fleet) uint16 { return f.ID }, &diffs)
	for id, fuel := range map[uint16]uint32{0: 44, 1: 292, 4: 465} {
		if f := g.FleetByID(id); f.Fuel != fuel {
			t.Errorf("fleet %d has fuel %d, want %d", id, f.Fuel, fuel)
		}
	}
	for _, d := range diffs {
		t.Error(d)
	}
}

func TestGoldenTurn2Production(t *testing.T) {
	g, want, _, _, _ := goldenTurn(t, nil)
	p := g.PlanetByID(13)
	if n := want.PlanetByID(13).Factories(); p.Factories() != n {
		t.Errorf("%d factories, want %d", p.Factories(), n)
	}
	if len(p.Queue) != 1 || p.Queue[0]&1023 != 10 || p.Queue[0]>>engine.ProdPercentShift != 79 {
		t.Errorf("queue %x, want one entry with 10 pieces, 79 percent", p.Queue)
	}
}

func TestGoldenTurn2Research(t *testing.T) {
	g, _, _, _, _ := goldenTurn(t, nil)
	for player, want := range []uint32{18, 117} {
		if got := g.Players[player].ResearchLastYear; got != want {
			t.Errorf("player %d: %d resources, want %d", player, got, want)
		}
	}
}

func TestGoldenTurn2RandomState(t *testing.T) {
	var stages []string
	last := tutorialRandom
	g, _, _, _, _ := goldenTurn(t, func(stage string, a, b int32) {
		if now := (engine.Random{A: a, B: b}); now != last {
			for ; last != now && len(stages) < 100; last.Below(1) {
				stages = append(stages, stage)
			}
		}
	})
	if want := (engine.Random{A: 1156706332, B: 390280274}); g.Random != want {
		t.Errorf("state %v, want %v", g.Random, want)
	}
	// The limits show in the results: TestGoldenTurn2AllRecords and TestGoldenTurn2Salts.
	const production, estimates, file = "run_planet_production", "update_estimates", "write_game_file"
	want := []string{production, production, production, production, estimates, estimates, "random_below", file, file, file}
	if !slices.Equal(stages, want) {
		t.Errorf("draws of %v, want %v", stages, want)
	}
}

// lastHeader is that of the last year in the file.
func lastHeader(t *testing.T, data []byte, universe *engine.Game, tables *files.Tables) files.Header {
	_, h, err := files.ReadAll(data, tables.Seeds)
	if err == nil && h.Kind() == files.KindTurn {
		var years []*files.FileExtras
		if _, years, err = files.ReadTurnYears(data, universe, tables); err == nil {
			h = years[len(years)-1].Header
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestGoldenTurn2Salts(t *testing.T) {
	_, _, r, end, tables := goldenTurn(t, nil)
	random := tutorialRandom
	var tag uint8
	for _, limit := range []int16{100, 100, 100, 100, 308, 330, 8} {
		tag = uint8(random.Below(limit))
	}
	var ticks []uint16
	for n, have := range append(slices.Clone(r.Turns), r.Host) {
		want := append(slices.Clone(end.turns), end.host)[n]
		h, w := lastHeader(t, have, end.universe, tables), lastHeader(t, want, end.universe, tables)
		if salt := random.Below(2000); h.Tag() != tag || h.Salt()&2047 != salt {
			t.Errorf("file %d: tag %d, salt %d, want %d and %d", n, h.Tag(), h.Salt()&2047, tag, salt)
		} else {
			ticks = append(ticks, (w.Salt()-salt)&2047)
		}
	}
	if len(ticks) != 3 || ticks[0] != ticks[1] || ticks[0] != ticks[2] {
		t.Errorf("the salts differ from the golden ones by %v, not by one clock", ticks)
	}
}

func TestGoldenTurn2Scores(t *testing.T) {
	_, _, r, end, tables := goldenTurn(t, nil)
	for player, want := range []uint32{30, 18} {
		years, _, err := files.ReadTurnYears(r.Turns[player], end.universe, tables)
		if err != nil {
			t.Fatal(err)
		}
		if got := years[len(years)-1].Scores[player].Score; got != want {
			t.Errorf("player %d has score %d, want %d", player, got, want)
		}
	}
}

func TestGoldenTurn2AllRecords(t *testing.T) {
	_, _, r, end, tables := goldenTurn(t, nil)
	diffs := compareFiles("GOLD.HST", end.host, r.Host, end.universe, tables)
	for n := range r.Turns {
		diffs = append(diffs, compareFiles(fmt.Sprintf("GOLD.M%d", n+1), end.turns[n], r.Turns[n], end.universe, tables)...)
	}
	for _, d := range diffs[:min(len(diffs), 40)] {
		t.Error(d)
	}
}

func TestEmptyTurnDraws(t *testing.T) {
	g := smallGame()
	rules := &g.Data.Rules
	rules.ResearchLevelCosts = make([]uint32, 27)
	rules.RaceAttributeLowest, rules.RaceAttributeHighest = make([]int8, engine.RaceAttrs), make([]int8, engine.RaceAttrs)
	rules.RacePointsLesserTraits, rules.RacePointsPrimaryTraits = make([]int16, 14), make([]int16, 10)
	g.Header.PlayerCount = 3
	g.BattlePlans[2] = make([]engine.BattlePlan, 1)
	g.Header.PlanetCount = 3
	for n := range uint16(3) {
		g.Planets = append(g.Planets, engine.Planet{ID: n, Owner: engine.None})
		g.Positions = append(g.Positions, engine.Point{X: 1100 + 50*n, Y: 1100})
		p := &g.Players[n]
		p.PlayerID, p.HomePlanetID = uint8(n), n
		p.EnvCenter, p.EnvLow, p.EnvHigh = [3]int8{-1, -1, -1}, [3]int8{-1, -1, -1}, [3]int8{-1, -1, -1}
	}
	want := g.Random
	for _, limit := range []int16{8, 2000, 2000, 2000, 2000} {
		want.Below(limit)
	}
	tables := &files.Tables{Data: g.Data, Seeds: make([]int16, 128), MessageValues: make([]int, 385)}
	if _, err := Generate(g, tables, nil, Options{}); err != nil {
		t.Fatal(err)
	}
	if g.Random != want {
		t.Errorf("state %v, want %v after players + 2 draws", g.Random, want)
	}
}

func TestTechPointsOfScore(t *testing.T) {
	for level, want := range map[int32]int32{3: 3, 4: 5, 7: 12, 10: 22, 26: 86} {
		if got := techPoints(level); got != want {
			t.Errorf("level %d: %d points, want %d", level, got, want)
		}
	}
}
