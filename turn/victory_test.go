package turn

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// victory gives the scores of a year in which player 0 has some of 100 planets and player 1 the others.
func victory(turn uint16, planets int, conditions [10]uint8) *year {
	y := smallYear(100)
	y.Header.Turn, y.Header.VictoryConditions = turn, conditions
	for n := range y.Planets {
		p := &y.Planets[n]
		p.SurfaceCargo[engine.CargoColonists] = 100
		p.Owner = 1
		if n < planets {
			p.Owner = 0
		}
	}
	y.updateScores()
	return y
}

const counts = engine.ConditionCounts

// 60 percent of the planets, level 22 in 4 fields, twice the second score; one is enough, from year 30.
var defaultConditions = [10]uint8{counts | 8, counts | 14, counts | 2, 0, counts | 8, 0, 0, 0, 1, 0}

func TestVictoryDefault(t *testing.T) {
	const youWon, othersWon = 182, 181
	for _, c := range []struct {
		turn    uint16
		planets int
		wins    bool
	}{{29, 61, false}, {30, 59, false}, {30, 61, true}} {
		y := victory(c.turn, c.planets, defaultConditions)
		if won := y.Scores[0].IDFlags&engine.ScoreWinner != 0; won != c.wins || y.gameOver != c.wins {
			t.Errorf("%d planets in year %d: won %v, game over %v", c.planets, c.turn, won, y.gameOver)
		}
		told := slices.ContainsFunc(y.messages, func(m Message) bool { return m.Player == 0 && m.ID == youWon }) &&
			slices.ContainsFunc(y.messages, func(m Message) bool { return m.Player == 1 && m.ID == othersWon })
		if told != c.wins {
			t.Errorf("%d planets in year %d: messages %v", c.planets, c.turn, y.messages)
		}
	}
}

func TestHugeUniverseYears(t *testing.T) {
	huge := defaultConditions
	huge[engine.ConditionYears] = 8
	if victory(109, 61, huge).gameOver || !victory(110, 61, huge).gameOver {
		t.Error("the game does not end in year 110")
	}
}

// TestSinglePlayer has no conditions of victory.
func TestSinglePlayer(t *testing.T) {
	y := victory(29, 100, defaultConditions)
	y.Header.PlayerCount, y.Header.Turn, y.Scores = 1, 100, nil
	y.gameOver = false // it was: the other player is out
	y.updateScores()
	if y.gameOver || len(y.Scores) != 1 || y.Scores[0].Rank != 1 || y.Scores[0].Planets != 100 {
		t.Errorf("game over %v, scores %+v", y.gameOver, y.Scores)
	}
}

func TestCapacityCondition(t *testing.T) {
	y := victory(29, 100, defaultConditions) // 1000 resources
	if y.Scores[0].IDFlags&engine.ScoreMetCapacity != 0 {
		t.Error("met with 1000 resources")
	}
	y.Players[0].Attrs[engine.RaceAttrColonistsPerResource] = 1 // 10000
	if y.updateScores(); y.Scores[0].IDFlags&engine.ScoreMetCapacity == 0 {
		t.Errorf("not met with %d resources", y.Scores[0].Resources)
	}
}
