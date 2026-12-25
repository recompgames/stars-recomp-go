package client

import (
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/turn"
)

// tutorialYear opens a year of the tutorial's game, with the orders of the program for it if played is set.
func tutorialYear(t *testing.T, tables *files.Tables, universe []byte, year uint16, played bool) *Client {
	t.Helper()
	f := Files{Universe: universe}
	var ok bool
	if f.Turn, ok = TutorialTurn(tables.Data, year); !ok {
		t.Fatal("no turn", year)
	}
	if played {
		f.Orders = TutorialPlay(tables.Data, year)
		f.FromProgram = true
	}
	c, message, err := Open(f, tables)
	if err != nil {
		t.Fatal(year, message, err)
	}
	if played {
		t.Log(message, len(c.log), len(f.Orders))
	}
	return c
}

func newTutorial(c *Client) (t *Tutorial, warnings *[]int) {
	warnings = new([]int)
	t = &Tutorial{Client: c, Warn: func(text int) { *warnings = append(*warnings, text) }}
	t.Template = func() (gamedata.Queue, bool) { return gamedata.Queue{}, true }
	t.SetTemplate = func(gamedata.Queue) {}
	t.Orders = func() (name string, orders [5]uint16, ok bool) { return }
	t.SetOrders = func(string, [5]uint16) {}
	return t, warnings
}

func TestTutorialPlays(t *testing.T) {
	decomp(t)
	tables := gameTables(t)
	var random engine.Random
	s, races := NewTutorialGame(tables.Data, &random)
	g, err := newgame.Create(s, races, tables.Data, &random, uint32(time.Now().UnixMilli()))
	if err != nil {
		t.Fatal(err)
	}
	first := turn.FirstFiles(g, tables, turn.Options{})
	for year := uint16(1); year <= 36; year++ {
		c := tutorialYear(t, tables, first.Universe, year, true)
		c.StepMessage(true, true)
		run, warnings := newTutorial(c)
		run.Again(true)
		t.Log(year, run.Step, run.Paragraph, run.YearDone, *warnings)
	}
}
