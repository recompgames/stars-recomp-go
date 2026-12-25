package turn

import (
	"fmt"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func TestBombing(t *testing.T) {
	r := raid{leaks: engine.DefenseLeaks(10, 0.001, 100), smartLeaks: engine.DefenseLeaks(10, 0.0005, 100), bombs: engine.Bombs{Normal: 1000, Installations: 400}}
	if got := fmt.Sprintf("%.5f", r.leaks); got != "0.36603" {
		t.Errorf("leaks %s", got)
	}
	if got := fmt.Sprintf("%.5f", engine.TroopLeaks(r.leaks)); got != "0.52452" {
		t.Errorf("troops: %s", got)
	}
	r.passDefenses()
	if r.bombs != (engine.Bombs{Normal: 366, Installations: 273}) {
		t.Errorf("%+v", r.bombs)
	}

	g := smallGame()
	g.Data.Parts[gamedata.PartBombs] = []gamedata.Part{{Power: 13}} // smart: no initiative
	g.ShipDesigns[0][0].Slots[0] = engine.DesignSlot{Category: engine.PartsBombs, Count: 10}
	f := addFleet(g, 0, 0, 1)
	if got := g.FleetsBombs([]*engine.Fleet{f}); got != (engine.Bombs{Smart: 123}) {
		t.Errorf("ten smart bombs: %+v", got)
	}
}
