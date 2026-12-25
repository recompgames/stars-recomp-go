package engine

import "testing"

func TestGrowth(t *testing.T) {
	for _, c := range []struct {
		colonists  int32
		hundredths uint8
		whole      int32
		rest       uint8
	}{{1000, 0, 150, 0}, {5000, 0, 333, 0}, {12000, 0, -101, 20}, {250, 60, 38, 10}} {
		if whole, rest := populationChange(c.colonists, c.hundredths, 100, 1500, 10000); whole != c.whole || rest != c.rest {
			t.Errorf("%d colonists: %d rest %d, want %d rest %d", c.colonists, whole, rest, c.whole, c.rest)
		}
	}
	if got := crowdedRate(1500, 5000, 10000); got != 666 {
		t.Errorf("rate of a half full planet %d", got)
	}
	if got := crowdedRate(1500, 12000, 10000); got != -84 {
		t.Errorf("rate of an overcrowded planet %d", got)
	}
}

func TestFullPlanetDoesNotChange(t *testing.T) {
	for n := int32(10000); n < 10010; n++ {
		if whole, rest := populationChange(n, 37, 100, 1500, 10000); whole != 0 || rest != 37 {
			t.Errorf("%d colonists: %d rest %d", n, whole, rest)
		}
	}
	for _, n := range []int32{9999, 10010} {
		if whole, rest := populationChange(n, 37, 100, 1500, 10000); whole == 0 && rest == 37 {
			t.Errorf("%d colonists do not change", n)
		}
	}
}

// colony is a game with one planet of player 0.
func colony(planet *Planet, race *Player) *Game {
	g := &Game{Header: GameHeader{PlanetCount: 1, PlayerCount: 1}, Planets: []Planet{*planet}}
	g.Players[0] = *race
	return g
}

func TestMining(t *testing.T) {
	race := plainRace()
	planet := &Planet{MineralConcentration: [3]uint8{47, 80, 80}, SurfaceCargo: [4]uint32{0, 0, 0, 10000}}
	planet.EnvCurrent = [3]uint8{50, 50, 50}
	planet.SetMines(33)
	lucky := Random{1, 1}
	for range 3 {
		lucky.Below(100) // the next number is 39
	}
	for random, want := range map[Random]int32{{1, 1}: 15 /* the first number is 84 */, lucky: 16} {
		g := colony(planet, race)
		if got := g.MineralOutput(&g.Planets[0], NoRobots, &random, false); got[0] != want {
			t.Errorf("%d kT, want %d", got[0], want)
		}
	}
	g := colony(planet, race)
	if got := g.MineralOutput(&g.Planets[0], NoRobots, nil, false); got[0] != 15 {
		t.Errorf("forecast %d", got[0])
	}

	planet.MineralConcentration[0] = 80
	planet.SetMines(100)
	race.Attrs[RaceAttrMineOutput] = 12
	g = colony(planet, race)
	random := Random{1, 1}
	if got := g.MineralOutput(&g.Planets[0], NoRobots, &random, true); got != [3]int32{96, 96, 96} {
		t.Errorf("%v kT", got)
	}
	if random != (Random{1, 1}) {
		t.Error("a rest of 0 draws a number")
	}
	if g.Planets[0].SurfaceCargo[1] != 96 || g.Planets[0].MineralConcentration == planet.MineralConcentration && g.Planets[0].MineralFraction == planet.MineralFraction {
		t.Errorf("the planet after mining: %+v", g.Planets[0])
	}
}

func TestUseUpMineral(t *testing.T) {
	for mined, want := range map[int32][2]uint8{100: {50, 153}, 250: {49, 0}, 300: {49, 205}, 0: {50, 0}} {
		if c, f := UseUpMineral(50, 0, mined); [2]uint8{c, f} != want {
			t.Errorf("%d mined: %d, %d, want %v", mined, c, f, want)
		}
	}
	if c, _ := UseUpMineral(3, 0, 1000000); c != 1 {
		t.Errorf("the least concentration is %d", c)
	}
}

func TestNewColonyMines(t *testing.T) {
	planet := &Planet{SurfaceCargo: [4]uint32{3: 25}}
	planet.SetMines(10)
	g := colony(planet, plainRace())
	if got := g.OperatedMines(&g.Planets[0]); got != 2 {
		t.Errorf("%d mines work", got)
	}
	if full := g.FullMines(&g.Planets[0], 0); full < 10 {
		t.Errorf("%d mines possible", full)
	}
}

func TestDefenses(t *testing.T) {
	g := colony(&Planet{EnvCurrent: [3]uint8{50, 50, 50}, SurfaceCargo: [4]uint32{3: 1000}}, plainRace())
	if got := g.MaxDefenses(&g.Planets[0], 0, false); got != 40 {
		t.Errorf("1000 colonists operate %d defenses", got)
	}
	// a planet of value 20
	p := &g.Planets[0]
	for p.EnvCurrent[0], p.EnvCurrent[1] = 84, 60; PlanetValue(p, &g.Players[0]) != 20; p.EnvCurrent[1]++ {
		if p.EnvCurrent[1] > 85 {
			t.Fatal("no planet of value 20 found")
		}
	}
	if got := g.FullDefenses(p, 0); got != 80 {
		t.Errorf("a planet of value 20 has at most %d defenses", got)
	}
}

func TestMiningOfAlternateReality(t *testing.T) {
	race := plainRace()
	race.Attrs[RaceAttrPrimaryTrait] = TraitAlternateReality
	g := colony(&Planet{MineralConcentration: [3]uint8{100, 100, 100}, SurfaceCargo: [4]uint32{3: 10000}}, race)
	g.Data = gameData(t)
	g.ShipDesigns[0][2] = ShipDesign{SlotCount: 2, Slots: [DesignSlots]DesignSlot{{PartsRobots, 0, 2}, {PartsRobots, 7, 2}}}
	rate := 3 * 2 * int32(g.Data.Parts[7][0].Value)
	fleet := &Fleet{Flags: FleetStayed, ShipCount: [16]uint16{2: 3}, Waypoints: []Waypoint{{Flags: TaskRemoteMining}}}
	idle := &Fleet{ID: 1, ShipCount: [16]uint16{2: 3}, Waypoints: []Waypoint{{}}}
	g.Fleets = []*Fleet{fleet, idle}
	if got := g.FleetMiningRate(fleet); got != rate {
		t.Errorf("rate %d, want %d", got, rate)
	}
	if got := g.MineralOutput(&g.Planets[0], NoRobots, nil, true); got[2] != 100+rate {
		t.Errorf("%v kT, want %d", got, 100+rate)
	}
	if fleet.Flags&FleetStayed != 0 {
		t.Error("the fleet keeps its mark")
	}
}

func vectorColony(t *testing.T, in []int64) *Game {
	g := colony(vectorPlanet(in), vectorRace(in[planetColumns:]))
	g.Data = gameData(t)
	g.StarbaseDesigns[0][0].Hull = uint16(in[15])
	return g
}

const colonyColumns = planetColumns + 27

func TestVectorsPlanetCapacity(t *testing.T) {
	eachVector(t, "planet_capacity", func(in []int64) []int64 {
		return []int64{int64(vectorColony(t, in).PlanetCapacity(0, 0))}
	})
}

func TestVectorsPlanetWorks(t *testing.T) {
	eachVector(t, "planet_works", func(in []int64) (out []int64) {
		g := vectorColony(t, in)
		g.Players[0].TechLevels[TechEnergy] = int8(in[colonyColumns])
		p := &g.Planets[0]
		for _, n := range []int16{g.FullMines(p, 0), g.MaxMines(p, 0, false), g.MaxMines(p, 0, true), g.OperatedMines(p),
			g.FullFactories(p, 0), g.MaxFactories(p, 0, false), g.MaxFactories(p, 0, true), g.OperatedFactories(p),
			g.FullDefenses(p, 0), g.MaxDefenses(p, 0, false), g.MaxDefenses(p, 0, true), g.PlanetResources(p, 0)} {
			out = append(out, int64(n))
		}
		return out
	})
}

func TestVectorsGrowth(t *testing.T) {
	eachVector(t, "planet_population_change", func(in []int64) []int64 {
		g := vectorColony(t, in)
		p := &g.Planets[0]
		if forecast, change := g.PopulationChange(p), g.GrowPopulation(p); forecast != change {
			t.Errorf("forecast %d, change %d", forecast, change)
		} else {
			return []int64{int64(change), int64(p.SurfaceCargo[CargoColonists]), int64(p.ColonistHundredths())}
		}
		return nil
	})
}

func TestVectorsMineralOutput(t *testing.T) {
	eachVector(t, "planet_mineral_output", func(in []int64) (out []int64) {
		g := vectorColony(t, in)
		p, more := &g.Planets[0], in[colonyColumns:]
		g.Random = Random{int32(more[2]), int32(more[3])}
		random := &g.Random
		if more[1] == 0 {
			random = nil
		}
		for _, amount := range g.MineralOutput(p, int32(more[0]), random, true) {
			out = append(out, int64(amount))
		}
		for _, c := range p.MineralConcentration {
			out = append(out, int64(c))
		}
		for _, f := range p.MineralFraction {
			out = append(out, int64(f))
		}
		return append(out, int64(g.Random.A), int64(g.Random.B))
	})
}
