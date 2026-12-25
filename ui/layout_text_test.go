package ui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// cutTexts tells what draw writes beyond the right or the lower end of a place.
func cutTexts(t *testing.T, place image.Rectangle, draw func(c *widget.Canvas)) (cut []string) {
	t.Helper()
	texts := 0
	var at image.Point
	draw(&widget.Canvas{Image: ebiten.NewImage(2000, 2000), Scale: 1,
		OnText: func(p image.Point, _ string) { at = p },
		OnStyle: func(s string, st widget.Style) {
			texts++
			if st.Turn == 0 && (at.X+st.Width(s) > place.Max.X || at.Y+st.Line() > place.Max.Y) {
				cut = append(cut, s)
			}
		}})
	if texts == 0 {
		t.Error("nothing is written")
	}
	return cut
}

// The pages of a phone and a television scroll as far as the window goes: a text that is longer cannot be read.
func TestTextsInsidePages(t *testing.T) {
	try := func(name string, a *App) {
		c := a.Game
		see := func(page string, open func()) {
			atMain(a)
			open()
			d, ok := a.Stack.Top().(interface {
				widget.Widget
				Body() image.Rectangle
			})
			if !ok {
				t.Errorf("%s: %s is a %T", name, page, a.Stack.Top())
				return
			}
			if cut := cutTexts(t, d.Common().Rect, d.Draw); len(cut) > 0 {
				t.Errorf("%s: %s cuts %q", name, page, cut)
			}
		}
		m := a.main().compact
		c.Show(engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
		see("orders of a fleet", m.commands)
		c.Show(engine.ObjectPlanet, c.Me().HomePlanetID)
		see("orders of a planet", m.commands)
		see("summary", m.summary)
		see("messages", m.messages)
		for page, command := range map[string]Command{"production": CmdProduction, "research": CmdResearch, "designer": CmdShipDesign,
			"battle plans": CmdBattlePlans, "relations": CmdRelations, "password": CmdPassword, "find": CmdFind, "race": CmdRace,
			"parameters": CmdParameters} {
			see(page, func() { a.Command(command) })
		}
	}
	a, _ := compactApp(t, "ai_all/year_65", layoutTV)
	try("television", a)
	for _, size := range phones {
		a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
		a.arrange(size[0], size[1])
		try("phone", a)
	}
}

// The longest text ends above the row of the check box.
func TestProductionTextFits(t *testing.T) {
	try := func(name string, a *App) {
		a.Game.Show(engine.ObjectPlanet, a.Game.Me().HomePlanetID)
		a.Command(CmdProduction)
		d := top(t, a)
		x := &productionDialog{app: a, queue: widget.Find[*widget.List](d, 1047), leftovers: widget.Find[*widget.CheckBox](d, 139)}
		y := x.queue.Rect.Max.Y + 4 + line*(engine.Minerals+1) + line*3/2 // below the costs, as in drawPanel
		text := a.Text(815, 99) + a.Text(799, 99, 99)
		place := image.Rect(0, 0, d.Body().Max.X, x.leftovers.Rect.Min.Y)
		if cut := cutTexts(t, place, func(c *widget.Canvas) { x.drawDone(c, y, text) }); len(cut) > 0 {
			t.Errorf("%s: cut %q", name, cut)
		}
	}
	a, _ := compactApp(t, "ai_all/year_65", layoutTV)
	try("television", a)
	for _, size := range phones {
		a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
		a.arrange(size[0], size[1])
		try("phone", a)
	}
}
