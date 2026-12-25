package newgame

import (
	"encoding/binary"
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/turn"
)

func seeded(data *gamedata.Data, seed uint32) (r engine.Random) {
	r.Seed(seed, data.Rules.RandomSeedValues)
	return r
}

// emptyGame is a game of a size before anything is made.
func emptyGame(data *gamedata.Data, size, players uint16, seed uint32) *game {
	return &game{&engine.Game{Data: data, Random: seeded(data, seed), Header: engine.GameHeader{UniverseSize: size, PlayerCount: players}}}
}

func TestFirstDraws(t *testing.T) {
	data := gameData(t)
	for seed, want := range map[uint32][4]uint16{1234567890: {285, 259, 356, 337}, 1: {270, 43, 143, 376}} {
		r := seeded(data, seed)
		check(t, "draws", [4]uint16{r.Below(381), r.Below(381), r.Below(381), r.Below(381)}, want)
	}
}

func TestFirstPlanets(t *testing.T) {
	places := emptyGame(gameData(t), 0, 2, TutorialSeed).randomPlaces(2)
	check(t, "first", places[0], engine.Point{X: 1295, Y: 1269})
	check(t, "second", places[1], engine.Point{X: 1366, Y: 1347})
}

func TestTinyNormal(t *testing.T) {
	data := gameData(t)
	check(t, "spacing in the program", binary.LittleEndian.Uint16(data.Image.Segment(35)[0xb4:]), 12)
	for seed := range uint32(50) {
		g := emptyGame(data, 0, 2, seed)
		g.Header.PlanetDensity = 1
		check(t, "planets drawn", g.wantedPlanets()+g.wantedPlanets()/7, 36)
		g.scatterPlanets()
		check(t, "planets wanted", g.wantedPlanets(), 32)
		if n := len(g.Positions); n > 32 || n < 20 {
			t.Errorf("seed %d: %d planets", seed, n)
		}
		for n, a := range g.Positions {
			for _, b := range g.Positions[:n] {
				if engine.DistanceSquared(a.X, a.Y, b.X, b.Y) <= 12*12 {
					t.Errorf("seed %d: %v is close to %v", seed, a, b)
				}
			}
		}
	}
}

func TestLeftoverPoints(t *testing.T) {
	data := gameData(t)
	human := StandardRace(0, data)
	points := engine.RacePoints(&human, data)
	check(t, "points", points, 25)
	for _, c := range [][2][4]uint32{
		{{300, 200, 400}, {362, 200 + 62 + 64, 462}}, {{300, 400, 500}, {300 + 62 + 64, 462, 562}},
		{{300, 400, 200}, {362, 462, 200 + 62 + 64}}, {{300, 300, 300}, {362, 362, 300 + 62 + 64}},
	} {
		home := engine.Planet{SurfaceCargo: c[0]}
		spendLeftoverPoints(&human, &home, points)
		check(t, "minerals", home.SurfaceCargo, c[1])
	}
	for points, want := range map[int16][3]uint8{0: {30, 40, 50}, 1: {32, 41, 51}, 2: {32, 41, 51}, 25: {48, 46, 56}} {
		home := engine.Planet{MineralConcentration: [3]uint8{30, 40, 50}}
		spendOnConcentrations(&home, points)
		check(t, "concentrations", home.MineralConcentration, want)
	}
}

func TestAcceleratedStart(t *testing.T) {
	data := gameData(t)
	g, human := emptyGame(data, 0, 1, 1), StandardRace(0, data)
	g.Header.Flags80 = engine.GameFastStart
	home := engine.Planet{SurfaceCargo: [4]uint32{3: 250}}
	setPopulationEstimate(&home)
	g.addColonists(&human, &home)
	check(t, "colonists", home.SurfaceCargo[engine.CargoColonists], 1000)
	check(t, "estimate", home.PopulationEstimate, 248)
}

// No home world is within 60 light years of the edge, and the first is in the middle half.
func TestHomeWorldDistance(t *testing.T) {
	data := gameData(t)
	for seed := range uint32(100) {
		g := emptyGame(data, 0, 2, seed)
		g.scatterPlanets()
		homes, err := g.chooseHomeWorlds()
		if err != nil {
			t.Fatal(err)
		}
		a, b := g.Positions[homes[0]], g.Positions[homes[1]]
		if a == b || min(b.X, b.Y) < 1060 || max(b.X, b.Y) > 1340 {
			t.Errorf("seed %d: home worlds at %v and %v", seed, a, b)
		}
		if min(a.X, a.Y) < 1100 || max(a.X, a.Y) > 1300 {
			t.Errorf("seed %d: the first home world is at %v", seed, a)
		}
	}
}

func TestNoPlaceForHomeWorlds(t *testing.T) {
	g := emptyGame(gameData(t), 0, 2, 1)
	g.Positions = []engine.Point{{X: 1010, Y: 1010}, {X: 1020, Y: 1030}, {X: 1015, Y: 1010}}
	check(t, "closest to the middle", g.placeFirstHome(), 1)
	_, err := g.chooseHomeWorlds()
	check(t, "error", err, errHomeWorlds)
}

func TestSecondPlanet(t *testing.T) {
	data := gameData(t)
	g := emptyGame(data, 1, 1, 1) // 800 wide: 120 to 184
	g.Positions = []engine.Point{{X: 1400, Y: 1400}, {X: 1400, Y: 1700}, {X: 1400, Y: 1500}, {X: 1400, Y: 1410}}
	g.Planets = make([]engine.Planet, 4)
	for n := range g.Planets {
		g.Planets[n] = engine.Planet{ID: uint16(n), Owner: engine.None}
	}
	g.Planets[0].Owner, g.Planets[3].Owner = 0, 0
	check(t, "closest", g.findSecondPlanet(&g.Planets[0]).ID, 2)
	g.Positions[1].Y = 1550
	check(t, "in the ring", g.findSecondPlanet(&g.Planets[0]).ID, 1)

	// Nothing is good for a race that stands only the lowest values, which are not drawn.
	race := engine.Player{EnvHigh: [3]int8{1, 1, 1}}
	home := engine.Planet{EnvCurrent: [3]uint8{1, 2, 3}, EnvOriginal: [3]uint8{4, 5, 6}}
	p, before := engine.Planet{EnvCurrent: [3]uint8{50, 50, 50}}, g.Random
	g.makeHabitable(&p, &race, &home)
	check(t, "environment", [2][3]uint8{p.EnvCurrent, p.EnvOriginal}, [2][3]uint8{home.EnvCurrent, home.EnvOriginal})
	for range 300 {
		before.Below(1)
	}
	check(t, "300 draws", g.Random, before)
}

// A wormhole that finds no perfect place takes the first of the best ones.
func TestWormholeInACrowd(t *testing.T) {
	g := emptyGame(gameData(t), 0, 1, 1)
	for n := range uint16(41 * 41) {
		g.Positions = append(g.Positions, engine.Point{X: 1000 + n%41*10, Y: 1000 + n/41*10})
	}
	r, least, best := g.Random, uint16(99), engine.Point{}
	hole := g.makeWormhole(nil)
	probe := *hole
	r.Below(3) // the stability
	for range 100 {
		probe.X = r.Below(400) + 1000
		probe.Y = r.Below(400) + 1000
		g.MapObjects = nil
		if c := turn.PlaceCrowding(g.Game, &probe); c < least {
			least, best = c, engine.Point{X: probe.X, Y: probe.Y}
		}
	}
	check(t, "place", engine.Point{X: hole.X, Y: hole.Y}, best)
	check(t, "draws", g.Random, r)
	if least == 0 {
		t.Error("there is a perfect place")
	}
}

func TestNamesOfTheTutorial(t *testing.T) {
	for _, tutorial := range []bool{false, true} {
		g := emptyGame(gameData(t), 0, 1, 1)
		if tutorial {
			g.Header.Flags80 = engine.GameTutorial
		}
		g.Positions = make([]engine.Point, 999)
		g.namePlanets()
		names := slices.Clone(g.PlanetNames)
		slices.Sort(names)
		check(t, "different names", len(slices.Compact(names)), 999)
		check(t, "the last name", names[998] == 999, tutorial)
	}
}

func TestTutorialRuns(t *testing.T) {
	g := emptyGame(gameData(t), 0, 1, 1)
	g.Planets = []engine.Planet{{MineralConcentration: [3]uint8{10, 27, 80}}, {}}
	g.settleHomeWorld(0, &g.Planets[1])
	check(t, "concentrations", g.Planets[1].MineralConcentration, [3]uint8{30, 30, 80})
	g.TutorialRuns = true
	g.settleHomeWorld(0, &g.Planets[1])
	check(t, "while the tutorial runs", g.Planets[1].MineralConcentration, [3]uint8{25, 27, 80})
}

func TestTutorialStargate(t *testing.T) {
	g := emptyGame(gameData(t), 0, 1, 1)
	g.Header.Flags80 = engine.GameTutorial
	g.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitInterstellarTraveler
	g.makeStarbases(0, new(engine.Planet))
	check(t, "design", g.StarbaseDesigns[0][0].Slots, engine.DesignFromTemplate(&g.Data.Hulls.StarbaseTemplates[0]).Slots)
}

func TestOnlyPerson(t *testing.T) {
	const password = 156085230
	person, computer, away := uint8(0), uint8(engine.PlayerStatusComputer), uint8(engine.PlayerStatusComputer|engine.PlayerAIKindMask)
	for _, c := range []struct {
		status    [3]uint8
		only      bool
		passwords [3]uint32
	}{
		{[3]uint8{person, computer, computer}, true, [3]uint32{0, password, password}},
		{[3]uint8{computer, away, computer}, true, [3]uint32{password, 0, password}},
		{[3]uint8{person, computer, person}, false, [3]uint32{0, password, 0}},
		{[3]uint8{person, away, computer}, false, [3]uint32{}},
		{[3]uint8{computer, computer, computer}, false, [3]uint32{password, password, password}},
	} {
		g := &game{&engine.Game{Header: engine.GameHeader{PlayerCount: 3}}}
		for n, status := range c.status {
			g.Players[n].StatusFlags = status
		}
		check(t, "only one", g.findOnlyPerson(), c.only)
		check(t, "passwords", [3]uint32{g.Players[0].Password, g.Players[1].Password, g.Players[2].Password}, c.passwords)
	}
}

func TestCreateRefuses(t *testing.T) {
	data := gameData(t)
	human := StandardRace(0, data)
	badTrait, badCost := human, human
	badTrait.Attrs[engine.RaceAttrPrimaryTrait] = 10
	badCost.Attrs[engine.RaceAttrResearchCosts+5] = 3
	for name, c := range map[string]struct {
		s     Settings
		races []engine.Player
	}{
		"players 0":  {Settings{}, nil},
		"players 17": {Settings{}, make([]engine.Player, 17)},
		"size 5":     {Settings{UniverseSize: 5}, []engine.Player{human}},
		"density 4":  {Settings{PlanetDensity: 4}, []engine.Player{human}},
		"distance 4": {Settings{StartingDistance: 4}, []engine.Player{human}},
		"trait":      {Settings{}, []engine.Player{human, badTrait}},
		"cost":       {Settings{}, []engine.Player{badCost}},
	} {
		r := seeded(data, 1)
		if g, err := Create(c.s, c.races, data, &r, 1); err == nil || g != nil {
			t.Errorf("%s: %v, %v", name, g, err)
		}
	}
}

func TestSimpleSettings(t *testing.T) {
	data := gameData(t)
	for difficulty, want := range []Settings{{StartingDistance: 1}, {StartingDistance: 1}, {StartingDistance: 2}, {StartingDistance: 2, Options: engine.GameComputersAllied}} {
		r := seeded(data, 1)
		s, choices := SimpleSettings(4, difficulty, data, &r)
		want.Name, _ = data.Text(455 + 5*difficulty + 4)
		want.UniverseSize, want.PlanetDensity = 4, 1
		want.VictoryConditions = [10]uint8{0x88, 0x8e, 0x82, 10, 0x88, 9, 9, 7, 1, 8}
		check(t, "settings", s, want)
		if len(choices) < 11 || choices[0] != (Choice{}) {
			t.Errorf("players %v", choices)
		}
	}
}

func TestMakePlayers(t *testing.T) {
	data := gameData(t)
	own := StandardRace(1, data)
	own.Name.Set("Mine")
	choices := []Choice{{PlaysOwnRace, 0, 0}, {PlaysStandardRace, 0, 0}, {PlaysStandardRace, 0, 0}, {PlaysStandardRace, RandomRace, 0},
		{PlaysComputer, 3, 2}, {PlaysComputer, RandomRace, RandomLevel}, {PlaysStandardRace, ExpansionPlayer, 0}}
	r := seeded(data, 5)
	expect := r
	players, err := MakePlayers(choices, []engine.Player{own}, data, &r)
	if err != nil {
		t.Fatal(err)
	}
	level, kind, standard := int(expect.Below(4)), int(expect.Below(6)), int(expect.Below(7))
	names, emblems := map[string]bool{}, map[uint8]bool{}
	for _, p := range players {
		names[p.Name.String()], emblems[p.Picture()] = true, true
	}
	check(t, "different names", len(names), len(players))
	check(t, "different emblems", len(emblems), len(players))
	check(t, "own race", players[0].Name.String(), "Mine")
	check(t, "first of a name", players[1].Name.String(), "Humanoid")
	check(t, "plural of the second", players[2].PluralName.String(), players[2].Name.String()+"s")
	check(t, "random race", players[3].HasTrait(traitRandomRace), true)
	check(t, "computer", players[4].StatusFlags, 2|2<<2|3<<5)
	check(t, "random computer", players[5].StatusFlags, uint8(2|level<<2|kind<<5))
	check(t, "its race", players[5].Attrs, ComputerRace(kind, level, data).Attrs)
	check(t, "place of a person", players[6].StatusFlags, 2|7<<5)
	check(t, "its password", players[6].Password, 0xffffffff)
	check(t, "its race", players[6].Attrs, StandardRace(standard, data).Attrs)

	own.Attrs[engine.RaceAttrPrimaryTrait] = -1
	if _, err := MakePlayers(choices[:1], []engine.Player{own}, data, &r); err == nil {
		t.Error("a race without a primary trait")
	}
}

// No race that passes RaceCounts makes the rules divide by zero, whatever its file holds.
func TestRaceCounts(t *testing.T) {
	data := gameData(t)
	good := StandardRace(0, data)
	zero, noColonists, atLimit, immune := good, good, good, good
	zero.EnvLow, zero.EnvCenter, zero.EnvHigh = [3]int8{}, [3]int8{}, [3]int8{}
	noColonists.Attrs[engine.RaceAttrColonistsPerResource] = 0
	atLimit.EnvCenter[2] = atLimit.EnvHigh[2]
	immune.EnvLow, immune.EnvCenter, immune.EnvHigh = [3]int8{-1, -1, -1}, [3]int8{-1, -1, -1}, [3]int8{-1, -1, -1}
	for name, c := range map[string]struct {
		race engine.Player
		want bool
	}{"standard": {good, true}, "immune": {immune, true}, "zero environment": {zero, false}, "no colonists": {noColonists, false}, "ideal at the limit": {atLimit, false}} {
		check(t, name, RaceCounts(&c.race), c.want)
		r := seeded(data, 1)
		_, err := Create(Settings{}, []engine.Player{c.race}, data, &r, 1)
		check(t, name+": a game", err == nil, c.want)
	}

	passed := 0
	random := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		p := good
		for axis := range p.EnvLow {
			p.EnvLow[axis], p.EnvCenter[axis], p.EnvHigh[axis] = int8(random.IntN(256)), int8(random.IntN(256)), int8(random.IntN(256))
			if random.IntN(2) == 0 { // near each other, so that equal values are common
				p.EnvCenter[axis], p.EnvLow[axis] = p.EnvHigh[axis]-int8(random.IntN(3)), p.EnvHigh[axis]-int8(random.IntN(30))
			}
		}
		if RaceCounts(&p) {
			passed++
			engine.RacePoints(&p, data)
			for now := range 256 {
				engine.PlanetValue(&engine.Planet{EnvCurrent: [3]uint8{uint8(now), uint8(now), uint8(now)}}, &p)
			}
		}
	}
	if passed < 500 {
		t.Error("only", passed, "races passed")
	}
}

// Every race file of the original's games is still taken, and so are 300 random races.
func TestHonestRacesCount(t *testing.T) {
	data := gameData(t)
	for seed := range uint32(300) {
		rnd := seeded(data, seed*7919)
		p := StandardRace(int(seed%7), data)
		randomizeRace(&p, data, &rnd)
		file := files.WriteRace(files.NewHeader(files.KindRace, 0, 0, files.Nobody, 0, 0, 0), p, data.Rules.RandomSeedValues)
		if race, _, err := files.ReadRace(file, data.Rules.RandomSeedValues); err != nil || !RaceCounts(&race) {
			t.Errorf("random race %d: %v", seed, err)
		}
	}
	for kind := range data.Races.Computer {
		for level := range data.Races.Computer[kind] {
			if p := ComputerRace(kind, level, data); !RaceCounts(&p) {
				t.Errorf("computer player %d, level %d", kind, level)
			}
		}
	}
	golden, count := decomp(t), 0
	err := filepath.WalkDir(filepath.Join(golden, "tests"), func(path string, d fs.DirEntry, err error) error {
		if ok, _ := filepath.Match(".[rR][0-9]*", filepath.Ext(path)); err != nil || !ok {
			return err
		}
		file, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if race, _, err := files.ReadRace(file, data.Rules.RandomSeedValues); err != nil || !RaceCounts(&race) {
			t.Errorf("%s: %v", d.Name(), err)
		}
		count++
		return nil
	})
	if err != nil || count == 0 {
		t.Error(count, "race files", err)
	}
}

func TestRacesAreChecked(t *testing.T) {
	data := gameData(t)
	cheater := StandardRace(1, data)
	cheater.GrowthRate = 20
	cheater.Attrs[engine.RaceAttrColonistsPerResource], cheater.Attrs[engine.RaceAttrFactoryOutput] = 7, 15
	computer := cheater
	computer.StatusFlags = engine.PlayerStatusComputer
	computer.Name.Set("")
	players := []engine.Player{cheater, computer}
	r := seeded(data, 9)
	expect := r
	if err := checkRaces(players, data, &r); err != nil {
		t.Fatal(err)
	}
	check(t, "a person with too good a race", players[0], StandardRace(0, data))
	check(t, "a computer player keeps it", players[1].GrowthRate, 20)
	check(t, "and gets a name", players[1].Name.String(), data.Races.RandomNames[expect.Below(24)])
}

func TestSetVictory(t *testing.T) {
	var s Settings
	s.EnableVictory(engine.ConditionScore, true)
	check(t, "too much", s.SetVictory(engine.ConditionScore, 100), 19)
	check(t, "too little", s.SetVictory(engine.ConditionScore, -1), 0)
	check(t, "still on", s.VictoryConditions[engine.ConditionScore], engine.ConditionCounts)
	s.EnableVictory(engine.ConditionPlanets, true)
	check(t, "more than are on", s.SetVictory(engine.ConditionsNeeded, 5), 2)
	s.EnableVictory(engine.ConditionPlanets, false)
	check(t, "off", s.VictoryConditions[engine.ConditionPlanets], 0)
}

const goodDefinition = `  My game
1 2 3 42
1 0 1 0 0 1 1
3
A.R1
#2 3
B.R1
1 60
1 10 3
0
1 50
1 20
1 300
0
2 120
GAME.xy`

func TestParseDefinition(t *testing.T) {
	data := gameData(t)
	header := files.NewHeader(files.KindRace, 0, 0, files.Nobody, 0, 0, 0)
	a, b := StandardRace(1, data), StandardRace(2, data)
	raceFiles := map[string][]byte{"A.R1": files.WriteRace(header, a, data.Rules.RandomSeedValues), "B.R1": files.WriteRace(header, b, data.Rules.RandomSeedValues)}
	other := header
	other.Version = 0
	raceFiles["OLD.R1"] = files.WriteRace(other, b, data.Rules.RandomSeedValues)
	raceFiles["BAD.R1"] = []byte("this is no race file")
	impossible := a
	impossible.Attrs[engine.RaceAttrPrimaryTrait] = 77
	raceFiles["ODD.R1"] = files.WriteRace(header, impossible, data.Rules.RandomSeedValues)
	zero := a
	zero.EnvLow, zero.EnvCenter, zero.EnvHigh = [3]int8{}, [3]int8{}, [3]int8{}
	raceFiles["ZERO.R1"] = files.WriteRace(header, zero, data.Rules.RandomSeedValues)
	parse := func(text string) (Settings, []engine.Player, uint32, error) {
		r := seeded(data, 1)
		return ParseDefinition([]byte(text), func(name string) ([]byte, error) {
			if file, ok := raceFiles[name]; ok {
				return file, nil
			}
			return nil, errors.New("no such file")
		}, data, &r)
	}
	for _, lineEnd := range []string{"\n", "\r", "\r\n", "\x00"} {
		s, races, seed, err := parse(strings.ReplaceAll(goodDefinition, "\n", lineEnd))
		if err != nil {
			t.Fatal(err)
		}
		check(t, "seed", seed, 42)
		check(t, "settings", s, Settings{Name: "My game", FileName: "GAME", UniverseSize: 1, PlanetDensity: 2, StartingDistance: 3,
			Options:           engine.GameMaximumMinerals | engine.GameFastStart | engine.GamePublicScores | engine.GameHighClumps,
			VictoryConditions: [10]uint8{0x80 | 8, 0x80 | 2, 0x80 | 1, 0, 0x80 | 3, 0x80 | 1, 0x80 | 29, 0, 2, 9}})
		check(t, "players", len(races), 3)
		check(t, "race 1", races[0].TraitBits, a.TraitBits)
		check(t, "race 2", races[1].StatusFlags, 2|2<<2|1<<5)
		check(t, "race 3", races[2].TraitBits, b.TraitBits)
	}

	replace := func(old, new string) string {
		if strings.Count(goodDefinition, old) != 1 {
			t.Fatalf("%q", old)
		}
		return strings.Replace(goodDefinition, old, new, 1)
	}
	// A race file of another version counts as read.
	_, races, _, err := parse(replace("B.R1", "OLD.R1"))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "race before the old file", races[2].TraitBits, a.TraitBits)
	// Level 6 of a kind is the level 2 of the next one.
	_, races, _, err = parse(replace("#2 3", "#2 6"))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "race of the next kind", races[1].Attrs, ComputerRace(2, 1, data).Attrs)
	check(t, "its status", races[1].StatusFlags, 2|5<<2|1<<5)
	s, _, seed, err := parse(strings.Replace(replace("1 2 3 42", "2"), "GAME.xy", ".xy", 1))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "short universe line", [4]uint16{s.UniverseSize, s.PlanetDensity, s.StartingDistance, uint16(seed)}, [4]uint16{2, 0, 0, 0})
	check(t, "a name that is only an extension", s.FileName, ".xy")

	cut := func(lines int) string { return strings.Join(strings.Split(goodDefinition, "\n")[:lines], "\n") }
	for name, c := range map[string]struct {
		text          string
		line, message int
	}{
		"empty":               {"", 1, msgTitle},
		"long title":          {replace("My game", strings.Repeat("x", 32)), 1, msgTitle},
		"too large":           {goodDefinition + strings.Repeat(" ", 16000), 0, msgTooLarge},
		"size 5":              {replace("1 2 3 42", "5 2 3 42"), 2, msgUniverse},
		"density 4":           {replace("1 2 3 42", "1 4 3 42"), 2, msgUniverse},
		"letter in size":      {replace("1 2 3 42", "1 x 3 42"), 2, msgUniverse},
		"option 2":            {replace("1 0 1 0 0 1 1", "2 0"), 3, msgOptions},
		"letter in options":   {replace("1 0 1 0 0 1 1", "1 -"), 3, msgOptions},
		"17 players":          {replace("\n3\n", "\n17\n"), 4, msgPlayerCount},
		"no players":          {replace("\n3\n", "\n\n"), 4, msgPlayerCount},
		"missing race":        {replace("A.R1", "C.R1"), 5, msgBadPlayer},
		"computer first":      {replace("A.R1", "#1 1"), 5, msgBadPlayer},
		"damaged race":        {replace("B.R1", "BAD.R1"), 7, msgBadPlayer},
		"old file first":      {replace("A.R1", "OLD.R1"), 5, msgBadPlayer},
		"no such trait":       {replace("A.R1", "ODD.R1"), 5, msgBadPlayer},
		"zero environment":    {replace("B.R1", "ZERO.R1"), 7, msgBadPlayer},
		"race 5":              {replace("#2 3", "#5 3"), 6, msgBadPlayer},
		"level 7":             {replace("#2 3", "#2 7"), 6, msgBadPlayer},
		"no level":            {replace("#2 3", "#2"), 6, msgBadPlayer},
		"few planets":         {replace("1 60", "1 15"), 8, msgBadCondition},
		"seven fields":        {replace("1 10 3", "1 10 7"), 9, msgBadCondition},
		"letter in condition": {replace("1 60", "1 6O"), 8, msgBadCondition},
		"8 conditions":        {replace("2 120", "8 120"), 15, msgBadCondition},
		"1 line":              {cut(1), 1, msgTooShort},
		"2 lines":             {cut(2), 2, msgTooShort},
		"4 lines":             {cut(4), 4, msgTooShort},
		"5 lines":             {cut(5), 5, msgTooShort},
		"15 lines":            {cut(15), 15, msgTooShort},
	} {
		_, races, _, err := parse(c.text)
		var wrong *DefinitionError
		if !errors.As(err, &wrong) || races != nil {
			t.Errorf("%s: %v, %v", name, races, err)
			continue
		}
		check(t, name+": line", wrong.Line, c.line)
		check(t, name+": message", wrong.Message, c.message)
	}
}

func TestParseDefinitionBadNumber(t *testing.T) {
	r := engine.Random{A: 1, B: 1}
	_, _, _, err := ParseDefinition([]byte("Game\n1 a 3\n"), nil, gameData(t), &r)
	if err == nil || !strings.Contains(err.Error(), "line 2 ") {
		t.Errorf("error %v", err)
	}
}

// The last kind with level 5 or 6 would be behind the table; a random kind can get there.
func TestComputerPlayerBehindTheTable(t *testing.T) {
	data := gameData(t)
	refused := 0
	for seed := range uint32(200) {
		r := seeded(data, seed)
		r.Below(1) // the first number after a seed is always even
		expect := r
		kind := expect.Below(6)
		_, ok := computerPlayer("0 6", data, &r)
		if ok != (kind < 5) {
			t.Errorf("seed %d: kind %d, %v", seed, kind, ok)
		}
		if !ok {
			refused++
		}
	}
	if refused == 0 {
		t.Error("no seed got there")
	}
}

func TestNumbersOfALine(t *testing.T) {
	for text, want := range map[string][]int32{"": nil, "  7  8 9 x": {7, 8, 9}, "12": {12}, "4294967297 1": {1, 1}} {
		if got, ok := parseNumbers(text, 3); !ok || !slices.Equal(got, want) {
			t.Errorf("%q: %v", text, got)
		}
	}
}
