package engine

import (
	"math"
	"os"
	"sync"
	"testing"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

var loadData = sync.OnceValues(func() (*gamedata.Data, error) {
	exe, err := os.ReadFile(os.Getenv("STARS_EXE"))
	if err != nil {
		return nil, err
	}
	return gamedata.Load(exe)
})

func gameData(t testing.TB) *gamedata.Data {
	t.Helper()
	if os.Getenv("STARS_EXE") == "" {
		t.Skip("STARS_EXE is not set")
	}
	data, err := loadData()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func playerOf(r *gamedata.Race) *Player {
	return &Player{StatusFlags: r.StatusFlags, EnvCenter: r.EnvCenter, EnvLow: r.EnvLow, EnvHigh: r.EnvHigh, GrowthRate: r.GrowthRate,
		TechLevels: r.TechLevels, ResearchPercent: r.ResearchPercent, Attrs: r.Attrs, TraitBits: r.TraitBits}
}

func plainRace() *Player {
	p := &Player{EnvCenter: [3]int8{50, 50, 50}, EnvLow: [3]int8{15, 15, 15}, EnvHigh: [3]int8{85, 85, 85}, GrowthRate: 15}
	p.Attrs = [RaceAttrs]int8{10, 10, 10, 10, 10, 5, 10, 0, 1, 1, 1, 1, 1, 1, TraitInnerStrength}
	return p
}

func TestRaceConstants(t *testing.T) {
	constants := gameData(t).Rules.Constants
	for name, v := range map[string]float64{"a_third": aThird, "planet_value_round": planetValueRound, "race_points_percent": racePointsPercent,
		"race_points_immune_width": racePointsImmune, "race_points_tenth": aTenth, "race_points_half": half, "resources_tenth": aTenth, "resources_round": resourcesRound} {
		if c := constants[name]; c.Single || c.Bits != math.Float64bits(v) {
			t.Errorf("%s is %x, the original has %x", name, math.Float64bits(v), c.Bits)
		}
	}
}

func TestStandardRacePoints(t *testing.T) {
	data := gameData(t)
	for n, want := range [][3]int32{{3293786, 75, 25}, {1890954, 97, 32}, {4191058, 130, 43}, {8420542, 34, 11}, {23958000, 28, 9}, {1248321, 23, 7}} {
		race := playerOf(&data.Races.Standard[n])
		if got := [3]int32{RateEnvironment(race), racePointsBeforeDivision(race, data), int32(RacePoints(race, data))}; got != want {
			t.Errorf("%s: %v, want %v", data.Races.Standard[n].Name, got, want)
		}
	}
}

func TestComputerRacePoints(t *testing.T) {
	data := gameData(t)
	for kind, levels := range [][4]int16{{963, 79, -611, -1161}, {289, 13, -75, -1173}, {450, 96, -289, -1211}, {821, 1, -173, -971}, {832, -2, -608, -1246}, {480, -169, -824, -1287}} {
		for level, want := range levels {
			if got := RacePoints(playerOf(&data.Races.Computer[kind][level]), data); got != want {
				t.Errorf("kind %d level %d: %d, want %d", kind, level, got, want)
			}
		}
	}
}

func TestPlanetValue(t *testing.T) {
	for env, want := range map[[3]uint8]int16{{50, 50, 50}: 100, {60, 50, 30}: 70, {50, 50, 75}: 65, {10, 50, 95}: -15} {
		if got := PlanetValue(&Planet{EnvCurrent: env}, plainRace()); got != want {
			t.Errorf("value of %v is %d, want %d", env, got, want)
		}
	}
}

func TestRepairRace(t *testing.T) {
	data := gameData(t)
	good := playerOf(&data.Races.Standard[0])
	before := *good
	if RepairRace(good, data) || *good != before {
		t.Error("a valid race is changed")
	}

	bad := playerOf(&data.Races.Standard[0])
	bad.GrowthRate, bad.ResearchPercent = 100, 101
	bad.Attrs[RaceAttrMineOutput], bad.Attrs[RaceAttrFactoryCost] = 100, 1
	if !RepairRace(bad, data) || !RaceValid(bad, data) {
		t.Error("the race is not repaired")
	}
	if bad.ResearchPercent != 15 || bad.Attrs[RaceAttrMineOutput] != 25 || bad.Attrs[RaceAttrFactoryCost] != 5 || bad.GrowthRate >= 20 {
		t.Errorf("repaired race %+v", bad)
	}
	worse := *bad
	worse.GrowthRate++
	if bad.Attrs[RaceAttrResearchCosts] == 1 && RaceValid(&worse, data) {
		t.Error("the race lost more growth than needed")
	}

	computer := playerOf(&data.Races.Computer[0][3])
	computer.StatusFlags |= PlayerStatusComputer
	growth := computer.GrowthRate
	if RepairRace(computer, data) || computer.GrowthRate != growth {
		t.Error("a computer player's race is made worse")
	}
}

// vectorRace reads the columns center[3] low[3] high[3] growth attrs[16] traits.
func vectorRace(in []int64) *Player {
	p := new(Player)
	for n := range 3 {
		p.EnvCenter[n], p.EnvLow[n], p.EnvHigh[n] = int8(in[n]), int8(in[3+n]), int8(in[6+n])
	}
	p.GrowthRate = int8(in[9])
	for n := range p.Attrs {
		p.Attrs[n] = int8(in[10+n])
	}
	p.TraitBits = uint32(in[26])
	return p
}

func TestVectorsRateEnvironment(t *testing.T) {
	eachVector(t, "rate_environment", func(in []int64) []int64 { return []int64{int64(RateEnvironment(vectorRace(in)))} })
}

func TestVectorsRacePoints(t *testing.T) {
	data := gameData(t)
	eachVector(t, "race_points", func(in []int64) []int64 { return []int64{int64(RacePoints(vectorRace(in), data))} })
}

func TestVectorsPlanetValue(t *testing.T) {
	eachVector(t, "planet_value", func(in []int64) []int64 {
		return []int64{int64(PlanetValue(vectorPlanet(in), vectorRace(in[planetColumns:])))}
	})
}

const planetColumns = 16

// vectorPlanet reads the columns env[3] concentration[3] fraction[3] colonists rest mines factories defenses home_world starbase_hull.
func vectorPlanet(in []int64) *Planet {
	p := new(Planet)
	for n := range 3 {
		p.EnvCurrent[n], p.MineralConcentration[n], p.MineralFraction[n] = uint8(in[n]), uint8(in[3+n]), uint8(in[6+n])
	}
	p.EnvOriginal = p.EnvCurrent
	p.SurfaceCargo[CargoColonists] = uint32(in[9])
	p.SetColonistHundredths(uint8(in[10]))
	p.SetMines(uint16(in[11]))
	p.SetFactories(uint16(in[12]))
	p.SetDefenses(uint16(in[13]))
	if in[14] != 0 {
		p.Flags |= PlanetHomeWorld
	}
	if in[15] >= 0 {
		p.Flags |= PlanetHasStarbase
	}
	return p
}
