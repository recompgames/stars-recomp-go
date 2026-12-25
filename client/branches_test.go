package client

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// TestTutorialParagraphs: states between two actions of the player that TestTutorialEveryStep does not make. The
// paragraphs are those of the functions of tutorial.c in the decomp.
func TestTutorialParagraphs(t *testing.T) {
	game := newTutorialGame(t)
	open := func(year uint16) *tutor { return newTutor(game.open(t, year, false)) }
	expect := func(what string, r *tutor, done, want bool, paragraph int) {
		t.Helper()
		if done != want || !want && r.Paragraph != paragraph {
			t.Errorf("%s: done %v at paragraph %d, want %v at %d", what, done, r.Paragraph, want, paragraph)
		}
	}
	builds := func(r *tutor, planet uint16, leftover bool, items ...engine.ProdItem) {
		p := r.Client.Game.PlanetByID(planet)
		if p.Queue, p.Installations2 = items, p.Installations2|engine.PlanetLeftoverResearchOnly; !leftover {
			p.Installations2 &^= engine.PlanetLeftoverResearchOnly
		}
	}
	item := func(what, count uint16) engine.ProdItem {
		return engine.PackProdItem(what, count, engine.ProdClassPlanet)
	}

	r := open(10) // check_year_10
	r.Step = 248
	r.Client.SetFilter(89, true)
	builds(r, shaggyDog, true, item(engine.ProdAutoFactories, 3), item(engine.ProdAutoMines, 3))
	expect("the production dialog is closed", r, r.year10(), false, 254)
	r.Screen.Production = true
	expect("the templates are closed", r, r.year10(), false, 255)
	r.Screen.Templates = true
	expect("the templates are open", r, r.year10(), true, 0)

	r = open(13)
	ship := engine.PackProdItem(miniMiner, 1, engine.ProdClassShip)
	builds(r, stoveTop, false, item(engine.ProdFactory, 1), ship, item(engine.ProdFactory, 1))
	expect("the mines are missing", r, r.miniMinerIsOrdered(), false, 341)
	r.Screen.Production = true
	expect("the mines are missing in the open dialog", r, r.miniMinerIsOrdered(), false, 342)
	builds(r, stoveTop, false, item(engine.ProdMine, 100), item(engine.ProdFactory, 1), ship, item(engine.ProdFactory, 1))
	expect("the mines come first", r, r.miniMinerIsOrdered(), true, 0)

	r = open(21)
	r.Step = 424
	f, orders := r.fleet(fleet1), r.Tutorial.orders()
	f.Cargo = [4]uint32{3: 210}
	to := func(planet, task uint16, orders [5]uint16) engine.Waypoint {
		w := engine.Waypoint{TargetID: planet, Flags: engine.WaypointPlanet | 5<<engine.WaypointWarpShift, Orders: orders}
		w.SetTask(task)
		return w
	}
	f.Waypoints = append(f.Waypoints[:1:1], to(wallaby, engine.TaskTransport, orders.UnloadColonists))
	r.orderName, _ = r.Client.Game.Data.Text(515)
	r.Tutorial.SetOrders(r.orderName, orders.UnloadColonists)
	expect("the fleet does not come back", r, r.year21(), false, 430)
	f.Waypoints = append(f.Waypoints, to(stoveTop, engine.TaskTransport, orders.LoadColonists))
	expect("the orders are not repeated", r, r.year21(), false, 431)
	f.Flags |= engine.FleetRepeatsOrders
	expect("the orders are repeated", r, r.year21(), true, 0)

	r = open(23)
	r.Client.StepMessage(true, true)
	r.Client.Command(engine.ObjectFleet, fleet9)
	r.Looked = true
	r.fleet(fleet5).Waypoints[0].Flags = engine.WaypointFleet
	f = r.fleet(fleet9)
	f.Waypoints = append(f.Waypoints[:1:1], to(wallaby, engine.TaskNone, [5]uint16{}), to(wallaby, engine.TaskNone, [5]uint16{}))
	expect("the probe flies elsewhere", r, r.enemyIsFollowed(), false, 487)
	f.Waypoints[2].TargetID = lever
	expect("the probe flies to Lever", r, r.enemyIsFollowed() && r.YearDone, true, 0)

	r = open(31)
	r.Step = 592
	r.Client.Command(engine.ObjectPlanet, wallaby)
	r.Client.Message = 6
	builds(r, wallaby, true, item(engine.ProdMine, 100), item(engine.ProdMine, 1), item(engine.ProdMine, 1), item(engine.ProdMine, 1))
	expect("there are more messages", r, r.year31(), false, 596)
	r.Client.StepMessage(true, true)
	expect("all is read", r, r.year31() && r.YearDone, true, 0)

	r = open(lastTutorialYear)
	r.Step, r.lastWarning = EndOfTutorial, noWarning
	r.YearDone = true
	if r.Next(); !r.Over || len(r.warnings) != 1 || r.warnings[0] != 516 {
		t.Errorf("the end: over %v, warnings %v", r.Over, r.warnings)
	}
}

func TestRaceName(t *testing.T) {
	race := &engine.Player{}
	race.Name.Set("Hare")
	race.PluralName.Set("Hares")
	for want, form := range map[string]NameForm{"Hare": {}, "Hares": {Plural: true}, "The Hares": {Start: true, Plural: true, Article: true}} {
		if got := RaceName(race, form); got != want {
			t.Errorf("%+v: %q, want %q", form, got, want)
		}
	}
}

func TestDumps(t *testing.T) {
	p := &Plans{}
	for _, on := range []bool{true, false} {
		if p.SetDump(on); p.Dumps() != on || p.Flags&engine.BattlePlanDumpCargo != 0 != on {
			t.Errorf("SetDump(%v): %v, flags %#x", on, p.Dumps(), p.Flags)
		}
	}
}
