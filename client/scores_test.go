package client

import (
	"fmt"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestScoreSheet(t *testing.T) {
	c := openGolden(t, richYear, 1)
	c.Game.Scores[0] = engine.ScoreRecord{IDFlags: engine.ScoreValid | engine.ScoreWinner, Rank: 2, Planets: 7, Starbases: 3, Tech: 40, Resources: 70000, Score: 500, Ships: [3]uint16{1, 2, engine.PackScoreCount(40000)}}
	c.Game.Scores[1] = engine.ScoreRecord{IDFlags: engine.ScoreValid, Rank: 1, Planets: 9, Score: 400}
	c.Game.Scores[2] = engine.ScoreRecord{Planets: 100}
	for row, want := range []int32{7, 3, 1, 2, 40000, 40, 70000, 500, 2} {
		if got := c.SheetNumber(0, row); got != want {
			t.Errorf("row %d is %d, want %d", row, got, want)
		}
		if c.ScoreCaption(row) == "" {
			t.Error("no caption", row)
		}
	}
	if c.SheetNumber(2, ScorePlanets) != -1 {
		t.Error("an unknown player has a number")
	}
	if c.BestScore(ScorePlanets) != 9 || c.BestScore(ScoreScore) != 500 || c.BestScore(ScoreRank) != 1 {
		t.Error("the best numbers")
	}
	if !c.IsWinner(0) || c.IsWinner(1) || c.IsOut(1) {
		t.Error("the winner")
	}
	c.Game.Players[1].StatusFlags |= engine.PlayerStatusInFile
	if c.IsOut(1) != c.Game.Players[1].IsOut() {
		t.Error("who is out")
	}
	if title, caption := c.ChartTitle(ScoreScore), c.ScoreCaption(ScoreScore); !strings.HasSuffix(title, strings.TrimSuffix(caption, ":")) || strings.HasSuffix(title, ":") {
		t.Error(title)
	}
	c.Game.Scores = nil
	if c.SheetNumber(0, 0) != -1 || c.IsWinner(0) {
		t.Error("without scores")
	}
}

func TestVictoryConditions(t *testing.T) {
	c := openGolden(t, richYear, 1)
	text := func(row int) (s string, off bool) {
		pieces, off := c.ConditionLine(row)
		for _, p := range pieces {
			s += p.Text
			if p.Gap {
				s += "_"
			}
		}
		return s, off
	}
	conditions := &c.Game.Header.VictoryConditions
	for n := range conditions {
		conditions[n] = 0 // the least value of each, and none counts
	}
	for row := range ConditionRows + 2 {
		s, off := text(row)
		if off != (row < ConditionRows) || !strings.ContainsAny(s, "0123456789") || strings.Contains(s, "%") != (row == 3) {
			t.Errorf("row %d: %q, off %v", row, s, off)
		}
	}
	conditions[0], conditions[3] = engine.ConditionCounts, engine.ConditionCounts // rows 0 and 2
	for row := range ConditionRows {
		if _, off := text(row); off != (row != 0 && row != 2) {
			t.Error("whether row", row, "counts")
		}
	}
	if s, _ := text(0); !strings.Contains(s, fmt.Sprint(20*len(c.Game.Positions)/100)) { // 20% of the planets
		t.Error(s)
	}
	c.Game.Scores[0].IDFlags = engine.ScoreMetPlanets<<2 | engine.ScoreMetPlanets<<1
	for row, want := range [][2]bool{{false, true}, {true, false}, {true, true}, {false, false}} {
		if met, counts := c.Meets(0, row); met != want[0] || counts != want[1] {
			t.Errorf("row %d is met: %v, counts: %v", row, met, counts)
		}
	}
}

func TestScoreChart(t *testing.T) {
	c := openGolden(t, richYear, 1)
	history := func(turn uint16, planets ...uint16) {
		c.Game.Header.Turn = turn
		c.Extras.ScoreHistory[0] = nil
		for n, p := range planets {
			c.Extras.ScoreHistory[0] = append(c.Extras.ScoreHistory[0], engine.ScoreRecord{Rank: uint16(int(turn) - len(planets) + 1 + n), Planets: p})
		}
	}
	for player := range c.Extras.ScoreHistory {
		c.Extras.ScoreHistory[player] = nil
	}
	for _, test := range []struct {
		turn, planets      uint16
		first, years, step int
		most, mostStep     int32
	}{
		{3, 2, 0, 5, 5, 5, 1}, {47, 12, 0, 50, 5, 12, 1}, {52, 13, 0, 60, 10, 13, 2}, {147, 700, 47, 100, 10, 700, 100},
		{100, 20000, 0, 100, 10, 20000, 1500},
	} {
		history(test.turn, 1, test.planets)
		chart := c.Chart(ScorePlanets)
		if chart.FirstTurn != test.first || chart.Years != test.years || chart.Step != test.step || chart.Most != test.most || chart.MostStep != test.mostStep {
			t.Errorf("turn %d: %+v", test.turn, chart)
		}
		curve := chart.Curves[0]
		if last := curve[len(curve)-1]; last != (ScorePoint{int(test.turn) - test.first, int32(test.planets)}) {
			t.Errorf("turn %d: the curve ends at %v", test.turn, last)
		}
	}
	history(147)
	c.Extras.ScoreHistory[0] = []engine.ScoreRecord{{Rank: 10, Planets: 30}}
	if chart := c.Chart(ScorePlanets); chart.Most != 30 || len(chart.Curves[0]) != 0 {
		t.Error("a year before the first one", chart)
	}
	c.Extras.ScoreHistory[0] = nil
	if chart := c.Chart(ScorePlanets); chart.Most != -1 || len(chart.Curves) != 0 {
		t.Error("without scores", chart)
	}
}
