package client

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/turn"
)

func wizard(t *testing.T) (*RaceWizard, *files.Tables) {
	t.Helper()
	tables := gameTables(t)
	return NewRaceWizard(newgame.StandardRace(0, tables.Data), tables.Data), tables
}

func ranges(w *RaceWizard, axis int) [3]int8 {
	return [3]int8{w.Race.EnvLow[axis], w.Race.EnvCenter[axis], w.Race.EnvHigh[axis]}
}

func TestRacePage4Text(t *testing.T) {
	w, tables := wizard(t)
	w.setRange(0, 40, 60)
	w.ChangeRange(0, 0, -1)
	same(t, "40 to 60 made narrower", ranges(w, 0), [3]int8{40, 50, 60})
	for axis := range 3 {
		w.setRange(axis, 0, 100)
	}
	odds := func(want int, oneIn int) {
		t.Helper()
		text, n := w.PlanetOdds()
		same(t, "text", text, want)
		same(t, "one in", n, oneIn)
		if s, ok := tables.Data.Text(text); !ok || s == "" {
			t.Errorf("no text %d", text)
		}
	}
	odds(388, 1)
	if s, _ := tables.Data.Text(388); s[:11] != "All planets" {
		t.Error(s)
	}
	w.setRange(2, 0, 99)
	odds(389, 1)
	w.setRange(2, 0, 50)
	odds(387, 2)
	for axis := range 3 {
		w.SetImmune(axis, true)
	}
	odds(388, 1)
	// By hand: the 21 values 40 to 60 count 210/9 = 23, on two axes 210*23/9 = 536, times 20 for radiation.
	for axis := range 3 {
		w.SetImmune(axis, false)
		same(t, "a fresh range", ranges(w, axis), [3]int8{20, 50, 80})
		w.setRange(axis, 40, 60)
	}
	odds(387, (536*20/2+1000000)/(536*20))
	w.setRange(0, 0, 0) // cannot be made with the buttons
	odds(387, 1000000)
}

func TestChangeRange(t *testing.T) {
	w, _ := wizard(t)
	for _, c := range []struct {
		low, high, move, widen int
		want                   [3]int8
	}{
		{20, 80, 1, 0, [3]int8{21, 51, 81}},
		{20, 80, -10, 0, [3]int8{10, 40, 70}},
		{45, 95, 10, 0, [3]int8{50, 75, 100}},
		{5, 65, -10, 0, [3]int8{0, 30, 60}},
		{20, 80, 0, 10, [3]int8{10, 50, 90}},
		{5, 65, 0, 10, [3]int8{0, 40, 80}},
		{35, 95, 0, 10, [3]int8{20, 60, 100}},
		{5, 96, 0, 10, [3]int8{0, 50, 100}},
		{40, 65, 0, -10, [3]int8{43, 52, 62}}, // 5 wide: 15 are missing, of which only 14 come back
	} {
		w.setRange(1, c.low, c.high)
		w.ChangeRange(1, c.move, c.widen)
		same(t, "range", ranges(w, 1), c.want)
	}
	for _, c := range []struct{ center, low, high int8 }{{50, 20, 80}, {0, 0, 60}, {100, 40, 100}, {61, 31, 91}} {
		w.setRange(1, 21, 81)
		w.DragRange(1, int(c.center))
		same(t, "dragged", ranges(w, 1), [3]int8{c.low, c.low + 30, c.high})
	}
	w.SetImmune(1, true)
	w.ChangeRange(1, 1, 1)
	w.DragRange(1, 50)
	same(t, "immune", ranges(w, 1), [3]int8{-1, -1, -1})
	for _, c := range [][3]int{{15, 10, 20}, {5, -10, 1}, {7, 1, 8}} {
		w.Race.GrowthRate = int8(c[0])
		w.ChangeGrowth(c[1])
		same(t, "growth", int(w.Race.GrowthRate), c[2])
	}
}

func TestWizardLimits(t *testing.T) {
	w, tables := wizard(t)
	rules := &tables.Data.Rules
	for n := range engine.RaceAttrs {
		low, high := int(rules.RaceAttributeLowest[n]), int(rules.RaceAttributeHighest[n])
		w.Set(n, high+1)
		same(t, "above the limit", w.Attribute(n), high)
		same(t, "changed", w.Set(n, high+3), false)
		w.Set(n, low-1)
		same(t, "below the limit", w.Attribute(n), low)
		if low < high {
			same(t, "changed", w.Set(n, low+1), true)
		}
	}
	same(t, "colonists per resource", [2]int8{rules.RaceAttributeLowest[0], rules.RaceAttributeHighest[0]}, [2]int8{7, 25})
}

func TestNegativePointsRefused(t *testing.T) {
	w, _ := wizard(t)
	// Look for a race with exactly -1 points and for one with 0.
	found := map[int]bool{}
	for growth := 15; growth <= highestGrowth && len(found) < 2; growth++ {
		for output := 5; output <= 15 && len(found) < 2; output++ {
			for cost := 2; cost <= 15 && len(found) < 2; cost++ {
				for mines := 5; mines <= 25; mines++ {
					w.Race.GrowthRate = int8(growth)
					w.Set(engine.RaceAttrMineOutput, mines)
					w.Set(engine.RaceAttrFactoryOutput, output)
					w.Set(engine.RaceAttrMineCost, cost)
					if p := w.Points(); p == 0 || p == -1 {
						found[p] = true
						same(t, "can be saved", w.CanSave(), p == 0)
					}
				}
			}
		}
	}
	if len(found) < 2 {
		t.Fatalf("only races with %v points", found)
	}
}

func TestPrimaryTrait(t *testing.T) {
	w, _ := wizard(t)
	for n := range 7 {
		w.Set(n, 13)
	}
	w.Race.SetTrait(engine.LesserLightFactories, true)
	w.SetPrimaryTrait(engine.TraitWarMonger)
	same(t, "war mongers keep it", w.Attribute(engine.RaceAttrMineCost), 13)
	w.SetPrimaryTrait(engine.TraitAlternateReality)
	same(t, "numbers", [7]int8(w.Race.Attrs[:7]), [7]int8{13, 10, 10, 10, 10, 5, 10})
	same(t, "light factories", w.Race.HasTrait(engine.LesserLightFactories), false)
}

func TestWizardRaces(t *testing.T) {
	w, tables := wizard(t)
	for n := range StandardRaces {
		w.SetNames("Own", "Owners")
		w.SetPicture(9)
		w.Take(n)
		same(t, "race", w.Standard(), n)
		same(t, "name", Text(w.Race.Name[:]), "Own")
		same(t, "picture", w.Picture(), 9)
		race, points := w.Of(n)
		same(t, "points", points, w.Points())
		same(t, "a predefined name", w.IsStandardName(Text(race.Name[:])), true)
	}
	w.Set(engine.RaceAttrMineCost, w.Attribute(engine.RaceAttrMineCost)+1)
	was := w.Race
	w.Take(CustomRace)
	same(t, "the own race", w.Race, was)
	same(t, "standard", w.Standard(), CustomRace)
	race, points := w.Of(CustomRace)
	same(t, "race", race, was)
	same(t, "points", points, w.Points())
	same(t, "own name", w.IsStandardName("Own"), false)
	for _, c := range [][2]int{{32, 0}, {-1, 31}, {5, 5}} {
		w.SetPicture(c[0])
		same(t, "picture", w.Picture(), c[1])
	}
	w.SetNames("Çelebi – and many more", "")
	same(t, "a name in the original's characters", string(w.Race.Name[:16]), "\xc7elebi ? and ma\x00")

	w.Password = "secret"
	w.TakePassword()
	same(t, "password", w.Race.Password, engine.PasswordHash([]byte("secret")))
	got, _, err := OpenRace(w.File(tables, 77), tables)
	if err != nil {
		t.Fatal(err)
	}
	got.RecordFlags |= w.Race.RecordFlags
	want := w.Race
	want.RecordFlags = got.RecordFlags
	same(t, "the race out of the file", got, want)
	w.Race.Attrs[engine.RaceAttrResearchCosts] = 5
	if _, message, err := OpenRace(w.File(tables, 77), tables); err == nil || message != files.MsgDamaged {
		t.Error("a race that cannot be counted", message, err)
	}
	w.Race = want
	w.Race.EnvLow, w.Race.EnvCenter, w.Race.EnvHigh = [3]int8{}, [3]int8{}, [3]int8{}
	if _, message, err := OpenRace(w.File(tables, 77), tables); err == nil || message != files.MsgDamaged {
		t.Error("a race for which the original divides by zero", message, err)
	}
	if _, _, err := OpenRace(nil, tables); err == nil {
		t.Error("an empty race file")
	}
}

func TestVictoryDefaults(t *testing.T) {
	for size := range uint16(5) {
		h := engine.GameHeader{UniverseSize: size, VictoryConditions: newgame.DefaultConditions(size)}
		value := func(n int) int { return int(turn.ConditionValue(&h, n)) }
		same(t, "percent of the planets", value(0), 60)
		same(t, "level", value(1), 22)
		same(t, "fields", value(2), 4)
		same(t, "percent over the second", value(4), 100)
		same(t, "conditions needed", value(8), 1)
		same(t, "years", value(9), 30+20*int(size))
		for n, counts := range []bool{true, true, true, false, true, false, false, false} {
			same(t, "counts", h.VictoryConditions[n]&128 != 0, counts)
		}
	}
}

func TestHistory(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	tables := gameTables(t)
	data := c.History(3)
	h, _, ok := files.CheckFile(data, tables.Seeds, files.Want{Kind: files.KindHistory, Player: 0, GameID: c.Game.Header.GameID})
	if !ok || h.Kind() != files.KindHistory || h.Turn != c.Game.Header.Turn {
		t.Fatalf("header %+v", h)
	}
	if c.Extras.Header.Kind() != files.KindTurn {
		t.Error("the header of the turn has changed")
	}
	g, _, err := files.ReadHistory(data, c.Game, 0, tables)
	if err != nil || len(g.Planets) != len(c.Game.Planets) {
		t.Errorf("%d planets, %v", len(g.Planets), err)
	}
}
