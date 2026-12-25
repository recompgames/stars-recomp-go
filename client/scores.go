package client

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/turn"
)

// The rows of the score sheet, and the numbers that the chart can show (all but the rank).
const (
	ScorePlanets = iota
	ScoreStarbases
	ScoreUnarmed
	ScoreEscorts
	ScoreCapitalShips
	ScoreTech
	ScoreResources
	ScoreScore
	ScoreRank
	ScoreRows
	ScoreNumbers = ScoreRank
)

const (
	scoreCaptions = 431
	FirstYear     = 2400
	ConditionRows = 7 // of ConditionLine; two more tell how many are needed, and when
	chartYears    = 100
)

// ScoreCaption is the caption of a row of the score sheet.
func (c *Client) ScoreCaption(row int) string { return c.text(scoreCaptions + row) }

// ChartTitle is the title of the chart about one of the numbers.
func (c *Client) ChartTitle(number int) string {
	const historyOf = 949
	caption := c.ScoreCaption(number)
	return c.text(historyOf) + caption[:len(caption)-1] // without the colon
}

// ScoreNumber is a number of a score record (score_number).
func ScoreNumber(s *engine.ScoreRecord, row int) int32 {
	switch row {
	case ScorePlanets:
		return int32(int16(s.Planets))
	case ScoreStarbases:
		return int32(int16(s.Starbases))
	case ScoreTech:
		return int32(int16(s.Tech))
	case ScoreResources:
		return int32(s.Resources)
	case ScoreScore:
		return int32(s.Score)
	case ScoreRank:
		return int32(int16(s.Rank))
	}
	return int32(engine.UnpackScoreCount(s.Ships[row-ScoreUnarmed]))
}

// score is the record of a player; without scores there is an empty one.
func (c *Client) score(player int) *engine.ScoreRecord {
	if player < len(c.Game.Scores) {
		return &c.Game.Scores[player]
	}
	return &engine.ScoreRecord{}
}

// SheetNumber is what the score sheet says about a player, -1 = nothing is known.
func (c *Client) SheetNumber(player, row int) int32 {
	if s := c.score(player); s.IDFlags&engine.ScoreValid != 0 {
		return ScoreNumber(s, row)
	}
	return -1
}

// BestScore is the best number of a row.
func (c *Client) BestScore(row int) (best int32) {
	if row == ScoreRank {
		return 1
	}
	for player := range int(c.Game.Header.PlayerCount) {
		best = max(best, c.SheetNumber(player, row))
	}
	return best
}

// IsWinner tells whether a player won the game, IsOut whether the player is known to be out of it.
func (c *Client) IsWinner(player int) bool { return c.score(player).IDFlags&engine.ScoreWinner != 0 }
func (c *Client) IsOut(player int) bool {
	p := &c.Game.Players[player]
	return p.StatusFlags&engine.PlayerStatusInFile != 0 && p.IsOut()
}

// Meets tells whether a player meets the condition of a row, and whether that condition counts in this game.
func (c *Client) Meets(player, row int) (met, counts bool) {
	return c.score(player).IDFlags&(engine.ScoreMetPlanets<<row) != 0, c.conditionCounts(conditionOf(row))
}

// conditionOf is the condition of a row; the row about the technology has two.
func conditionOf(row int) int {
	if row > 1 {
		return row + 1
	}
	return row
}

func (c *Client) conditionCounts(condition int) bool {
	return c.Game.Header.VictoryConditions[condition]&engine.ConditionCounts != 0
}

// TextPiece is a part of a sentence. Gap asks for a little room before it.
type TextPiece struct {
	Text string
	Gap  bool
}

// ConditionLine is the sentence about a condition of victory, and whether it is one of those that do not count.
func (c *Client) ConditionLine(row int) (pieces []TextPiece, off bool) {
	const firstText, textsOfRow, ofPlanets, whole = 921, 3, 948, 100
	condition, text := conditionOf(row), firstText+textsOfRow*row
	pieces = []TextPiece{{Text: c.text(text)}}
	add := func(condition, text int) {
		value := turn.ConditionValue(&c.Game.Header, condition)
		if row == 0 {
			value = int16(int32(value) * int32(int16(len(c.Game.Positions))) / whole)
		}
		number := fmt.Sprint(value)
		if row == 3 {
			number += "%"
		}
		pieces = append(pieces, TextPiece{Text: number}, TextPiece{Text: c.text(text), Gap: row != 2 && row != 3})
	}
	switch row {
	case 0:
		add(condition, ofPlanets)
	case 1:
		add(condition, text+1)
		add(condition+1, text+2)
	default:
		add(condition, text+1)
	}
	return pieces, row < ConditionRows && !c.conditionCounts(condition)
}

// ScoreChart is what the chart about a number shows of the last hundred years.
type ScoreChart struct {
	FirstTurn, Years int
	Step             int   // between the years that are written
	Most             int32 // what the height stands for, below 0 when nothing is known
	MostStep         int32
	Curves           map[int][]ScorePoint // by player
}

// ScorePoint is a number of a turn, counted from the first one of the chart.
type ScorePoint struct {
	Turn  int
	Value int32
}

// Chart puts the chart about a number together (draw_score_chart).
func (c *Client) Chart(number int) (chart ScoreChart) {
	const shortChart, least, mostLines, round = 50, 5, 12, 500
	now := int(c.Game.Header.Turn)
	chart.FirstTurn = max(now-chartYears, 0)
	chart.Years = (now + 4) / 5 * 5
	if chart.Years > chartYears {
		chart.Years = chartYears
	} else if chart.Years > shortChart {
		chart.Years = (chart.Years + 5) / 10 * 10
	}
	chart.Step = 10
	if chart.Years <= shortChart {
		chart.Step = 5
	}
	chart.Most, chart.Curves = -1, map[int][]ScorePoint{}
	for player := range int(c.Game.Header.PlayerCount) {
		for n := range c.Extras.ScoreHistory[player] {
			s := &c.Extras.ScoreHistory[player][n]
			value, turn := ScoreNumber(s, number), int(s.Rank)-chart.FirstTurn
			chart.Most = max(chart.Most, value) // of the years before the first one of the chart too
			points := chart.Curves[player]
			if turn >= 0 && turn <= chart.Years {
				points = append(points, ScorePoint{turn, value})
			}
			chart.Curves[player] = points
		}
	}
	if chart.Most >= 0 && chart.Most < least {
		chart.Most = least
	}
	chart.MostStep = chart.Most / mostLines / round * round
	for _, s := range [][2]int32{{12000, 1000}, {6000, 500}, {1200, 100}, {600, 50}, {300, 25}, {120, 10}, {60, 5}, {25, 2}, {12, 1}} {
		if chart.Most <= s[0] {
			chart.MostStep = s[1]
		}
	}
	return chart
}
