package ui

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestProbe(t *testing.T) {
	for _, size := range [][2]float64{{360, 800}, {411, 860}, {800, 360}} {
		a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
		a.arrange(size[0], size[1])
		c := a.Game
		show := func(name string, f func()) {
			atMain(a)
			f()
			got, room := a.Stack.PageSize()
			t.Log(size, a.Stack.Size, name, got, room)
		}
		m := a.main().compact
		show("planet", func() { c.Show(engine.ObjectPlanet, c.Me().HomePlanetID); m.commands() })
		for _, k := range []struct {
			n string
			c Command
		}{{"production", CmdProduction}, {"research", CmdResearch}, {"designs", CmdShipDesign}, {"plans", CmdBattlePlans}, {"scores", CmdScore}} {
			show(k.n, func() { a.Command(k.c) })
		}
		show("messages", m.messages)
		show("summary", m.summary)
		show("fleet", func() {
			c.Show(engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
			c.AddWaypoint(engine.Point{X: c.At.X + 60, Y: c.At.Y})
			m.commands()
		})
		if size[0] == 360 {
			for _, w := range a.commandPane.(*commandPane).Children() {
				if w.Focusable() && !w.Common().Hidden {
					t.Log(nameOf(w), w.Common().Rect)
				}
			}
		}
	}
}
