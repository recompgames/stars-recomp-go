package ui

import (
	"image"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestScores(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	c := a.Game
	// one player is out and one has won; the own one meets a condition
	c.Game.Players[3].StatusFlags |= engine.PlayerStatusInFile
	c.Game.Players[3].TurnFlags |= engine.PlayerTurnOut
	for n := range c.Game.Scores {
		s := &c.Game.Scores[n]
		s.IDFlags |= engine.ScoreMetPlanets | engine.ScoreValid
		if n == 0 {
			s.IDFlags |= engine.ScoreWinner
		}
	}
	a.Command(CmdScore)
	expect(t, a, a.Text(1193), c.ScoreCaption(0), c.PlayerName(1, client.NameForm{Start: true, Plural: true, Article: true}))
	score := engine.FormatShort(c.SheetNumber(int(c.Player), client.ScoreScore))
	expect(t, a, score)

	push(t, a, "Switch")
	expect(t, a, a.Text(1194))
	pieces, _ := c.ConditionLine(0)
	expect(t, a, pieces[0].Text)

	push(t, a, "Switch")
	expect(t, a, a.Text(1195), c.ChartTitle(client.ScoreScore))
	d := top(t, a)
	title := d.Body().Min.Add(image.Pt(d.Body().Dx()/2, 10))
	in.press(t, a, widget.Event{Pos: title})
	choose(t, a, c.ChartTitle(client.ScorePlanets))
	expect(t, a, c.ChartTitle(client.ScorePlanets))
	in.press(t, a, widget.Event{Pos: title.Add(image.Pt(0, 100))}) // no menu
	if a.Stack.Top() != widget.Widget(d) {
		t.Error("the field opens", a.Stack.Top())
	}
	push(t, a, "Switch")
	expect(t, a, a.Text(1193))
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	onlyWindow(t, a)

	a.Command(CmdScore) // the number stays
	push(t, a, "Switch")
	push(t, a, "Switch")
	expect(t, a, c.ChartTitle(client.ScorePlanets))
}

func TestChartOfFirstYears(t *testing.T) {
	a, _ := openGame(t, "ai_all/year_1", 1)
	a.Command(CmdScore)
	push(t, a, "Switch")
	push(t, a, "Switch")
	c := a.Game
	c.Extras.ScoreHistory[2] = []engine.ScoreRecord{{Rank: 1, Score: 900}} // Rank is the year; one of them is a point
	c.Extras.ScoreHistory[3] = []engine.ScoreRecord{{Rank: 0, Score: 100}, {Rank: 1, Score: 600}}
	for _, player := range []uint16{2, 3} {
		expect(t, a, c.PlayerName(player, client.NameForm{Start: true, Plural: true}))
	}
	a.Game.Game.Scores = nil
	a.Game.Game.Header.Turn = 0
	written(a) // neither years nor curves
}
