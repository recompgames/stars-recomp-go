package client

import (
	"fmt"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/turn"
)

// tutorialGame has the files of the game of the tutorial.
type tutorialGame struct {
	tables *files.Tables
	first  *turn.Result
}

func newTutorialGame(t *testing.T) *tutorialGame {
	t.Helper()
	decomp(t)
	tables := gameTables(t)
	var random engine.Random
	s, races := NewTutorialGame(tables.Data, &random)
	g, err := newgame.Create(s, races, tables.Data, &random, 1)
	if err != nil {
		t.Fatal(err)
	}
	return &tutorialGame{tables, turn.FirstFiles(g, tables, turn.Options{})}
}

// open opens a year, with the orders that the program has for it if played is set.
func (g *tutorialGame) open(t *testing.T, year uint16, played bool) *Client {
	t.Helper()
	f := Files{Universe: g.first.Universe, Turn: g.first.Turns[0]}
	if year > 0 {
		var ok bool
		if f.Turn, ok = TutorialTurn(g.tables.Data, year); !ok {
			t.Fatal("no turn", year)
		}
	}
	if played {
		f.Orders, f.FromProgram = TutorialPlay(g.tables.Data, year), true
	}
	c, message, err := Open(f, g.tables)
	if err != nil {
		t.Fatal(year, message, err)
	}
	c.Game.TutorialRuns = true
	return c
}

// tutor follows a client. The settings that the player can make are kept here.
type tutor struct {
	*Tutorial
	warnings  []int
	queue     *gamedata.Queue
	orderName string
	orders    *[5]uint16
}

func newTutor(c *Client) *tutor {
	r := &tutor{}
	r.Tutorial = &Tutorial{
		Client:      c,
		Warn:        func(text int) { r.warnings = append(r.warnings, text) },
		SetTemplate: func(q gamedata.Queue) { r.queue = &q },
		SetOrders:   func(name string, orders [5]uint16) { r.orderName, r.orders = name, &orders },
	}
	r.Template = func() (q gamedata.Queue, ok bool) {
		if r.queue != nil {
			q = *r.queue
		}
		return q, r.queue != nil
	}
	r.Orders = func() (name string, orders [5]uint16, ok bool) {
		if r.orders != nil {
			orders = *r.orders
		}
		return r.orderName, orders, r.orders != nil
	}
	return r
}

// TestTutorialStarts: the game of the tutorial is made and its first text is shown.
func TestTutorialStarts(t *testing.T) {
	game := newTutorialGame(t)
	c := game.open(t, 0, false)
	if c.Game.Header.Options()&engine.GameTutorial == 0 || c.Game.Header.PlayerCount != 2 {
		t.Error("not the game of the tutorial")
	}
	r := newTutor(c)
	r.Start()
	if r.Step != 0 || r.YearDone || r.Over || len(r.warnings) != 0 {
		t.Error("the tutorial does not start at its first step:", r.Step)
	}
	if text := game.tables.Data.TutorialText(r.Step); len(text) < 20 {
		t.Errorf("the first text is %q", text)
	}
	if _, ok := TutorialTurn(game.tables.Data, 36); !ok {
		t.Error("no turn 36")
	}
	c.Game.Header.Turn = 37
	if r.Next(); !r.Over || !r.YearDone || !slices.Equal(r.warnings, []int{516}) {
		t.Error("the tutorial is not over after its last year")
	}
	r.warnings = nil
	if r.Next(); r.warnings != nil {
		t.Error("the end is told twice")
	}
}

// TestTutorialFirstSteps does what the first ten steps ask for, one thing after the other.
func TestTutorialFirstSteps(t *testing.T) {
	game := newTutorialGame(t)
	c := game.open(t, 0, false)
	r := newTutor(c)
	r.Start()
	expect := func(what string, step int, paragraphs ...int) {
		t.Helper()
		r.Next()
		if r.Step != step || len(paragraphs) > 0 && r.Paragraph != paragraphs[0] || len(r.warnings) != 0 {
			t.Errorf("%s: step %d, paragraph %d, warnings %v; want %d, %v", what, r.Step, r.Paragraph, r.warnings, step, paragraphs)
		}
	}
	send := func(fleet, planet uint16, task uint16) {
		t.Helper()
		c.Command(engine.ObjectFleet, fleet)
		at := c.Game.Positions[planet]
		w := engine.Waypoint{X: at.X, Y: at.Y, TargetID: planet, Flags: engine.WaypointPlanet | 5<<engine.WaypointWarpShift}
		w.SetTask(task)
		f := c.Game.FleetByID(fleet)
		f.Waypoints = append(f.Waypoints[:1:1], w)
	}
	expect("the messages are not read", 0, 5)
	c.StepMessage(true, true)
	expect("the messages are read", 8)
	c.Command(engine.ObjectFleet, fleet1)
	expect("the first fleet is shown", 8, 15)
	send(fleet1, prune, engine.TaskNone)
	expect("the first fleet is sent", 16, 18)
	send(fleet2, planet90210, engine.TaskNone)
	expect("the second fleet is sent", 24, 25)
	c.Command(engine.ObjectFleet, fleet3)
	expect("the third fleet is shown", 24, 27)
	c.Command(engine.ObjectFleet, fleet4)
	expect("the fourth fleet is shown", 24, 29)
	c.Command(engine.ObjectFleet, fleet5)
	expect("the fifth fleet is shown", 24, 31)
	send(fleet5, alexander, engine.TaskNone)
	expect("the fifth fleet is sent", 32, 32)
	r.Looked = true
	expect("the ship is looked at", 32, 37)
	r.Screen.Research = true
	expect("the research is shown", 32, 38)
	r.Screen.Research = false
	c.Me().ResearchPercent, c.Me().ResearchFields = 15, 1|6<<4
	expect("the research is set", 32, 39)
	if !r.YearDone {
		t.Error("the first year is not done")
	}

	c = game.open(t, 1, false)
	r.Client = c
	r.Again(false)
	if r.Step != 40 || r.YearDone || r.Paragraph != 42 {
		t.Error("the second year begins at", r.Step, r.Paragraph)
	}
	r.Screen.Production = true
	expect("the production is shown", 40, 43)
	home := c.Game.PlanetByID(stoveTop)
	home.Queue = []engine.ProdItem{engine.PackProdItem(engine.ProdFactory, 20, engine.ProdClassPlanet)}
	home.Installations2 &^= engine.PlanetLeftoverResearchOnly
	expect("the factories are ordered", 40, 47)
	if !r.YearDone {
		t.Error("the second year is not done")
	}

	c = game.open(t, 2, false)
	r.Client = c
	r.Again(false)
	expect("the third year", 48, 48)
	send(fleet1, oxygen, engine.TaskNone)
	r.Next()
	if r.Step != 48 {
		t.Error("a wrong place is right")
	}
}

// TestTutorialPlays: with the orders that come with the program each year is done, and nothing is wrong.
func TestTutorialPlays(t *testing.T) {
	game := newTutorialGame(t)
	r := newTutor(nil)
	for year := uint16(0); year <= lastTutorialYear; year++ {
		c := game.open(t, year, true)
		c.StepMessage(true, true)
		r.Client = c
		if year == 0 {
			r.Start()
		}
		r.Again(true)
		if !r.YearDone || r.Over || len(r.warnings) != 0 {
			t.Errorf("year %d: step %d, done %v, warnings %v", year, r.Step, r.YearDone, r.warnings)
		}
		again := newTutor(c)
		again.Plays = true
		again.Start()
		if !again.YearDone || again.Step != r.Step {
			t.Errorf("year %d ends at step %d, a new start at %d", year, r.Step, again.Step)
		}
	}
}

// TestTutorialByHand gives the orders of a year one after the other to a player who looks at everything in between.
// The tutorial must always point at a paragraph of its step, never go back, and get to the end of the year.
func TestTutorialByHand(t *testing.T) {
	game := newTutorialGame(t)
	for year := uint16(0); year <= lastTutorialYear; year++ {
		played := game.open(t, year, true)
		all := played.Log()
		designs := append(slices.Clone(played.Game.ShipDesigns[0][:]), played.Game.StarbaseDesigns[0][:2]...)
		c := game.open(t, year, false)
		r := newTutor(c)
		r.Start()
		look := func() {
			t.Helper()
			before := r.Step
			r.Next()
			if r.Step < before {
				t.Fatalf("year %d: back from step %d to %d", year, before, r.Step)
			}
			if !r.YearDone && (r.Paragraph < r.Step || r.Paragraph >= r.Step+TutorialParagraphs) {
				t.Fatalf("year %d: paragraph %d of step %d", year, r.Paragraph, r.Step)
			}
		}
		round := func(late bool) {
			c.StepMessage(true, false)
			look()
			toggles := []*bool{&r.Screen.Production, &r.Screen.Templates, &r.Screen.OrderSets, &r.Screen.Research, &r.Screen.Browser, &r.Screen.Battle,
				&r.Screen.Merge, &r.Screen.Cargo, &r.Screen.Split, &r.Screen.UnloadsExact, &r.Screen.Designer.Open, &r.Looked}
			views := func() {
				for id := range uint16(24) {
					c.Show(engine.ObjectPlanet, id)
					look()
				}
				for _, f := range slices.Clone(c.Game.Fleets) {
					c.Show(engine.ObjectFleet, f.ID)
					look()
				}
			}
			for _, on := range toggles {
				*on = true
				views()
				*on = false
				look()
			}
			r.Screen.Report = true
			for column := range planetColumns {
				r.Screen.ReportColumn, r.Screen.ReportCargo = column, everyMineral
				look()
				r.Looked = true
				look()
			}
			r.Screen.Report = false
			for view := range uint16(6) {
				r.Screen.View = view
				views()
			}
			r.Screen.View = 0
			r.Screen.Designer.Open = true
			for view := range 5 {
				r.Screen.Designer.View = view
				for _, r.Screen.Designer.Starbases = range []bool{true, false} {
					look()
				}
			}
			r.Screen.Designer.View = DesignerEdits
			for _, design := range designs {
				r.Screen.Designer.Design = engine.ShipDesign{}
				look()
				for n := range design.Slots {
					r.Screen.Designer.Design.Slots[n] = design.Slots[n]
					look()
				}
			}
			r.Screen.Designer = DesignerScreen{}
			if !late {
				return
			}
			for _, id := range []uint16{45, 54, 56, 89, 125} { // the tutorial asks to hide them
				c.SetFilter(id, true)
			}
			look()
			for n := range game.tables.Data.Tutorial.DefaultQueues {
				r.queue = &game.tables.Data.Tutorial.DefaultQueues[n]
				look()
			}
			for _, set := range [][5]uint16{r.Tutorial.orders().UnloadColonists, r.Tutorial.orders().UnloadAll} {
				for _, name := range []int{1, 515} { // the second one is right
					r.orders = &set
					r.orderName, _ = c.Game.Data.Text(name)
					look()
				}
			}
			c.StepMessage(true, true)
			views()
		}
		round(false)
		for _, order := range all {
			if r.YearDone && r.Step != 0 {
				break
			}
			if err := c.carryOut(order); err != nil {
				t.Fatal(year, err)
			}
			round(false)
		}
		for range 6 {
			if !r.YearDone {
				round(true)
			}
		}
		if !r.YearDone {
			t.Errorf("year %d stops at step %d, paragraph %d", year, r.Step, r.Paragraph)
		}
	}
}

// TestTutorialEveryStep asks about each step in the middle of a year, whatever was done before: when the step is not
// done, the next paragraph is one of its own.
func TestTutorialEveryStep(t *testing.T) {
	game := newTutorialGame(t)
	for year := uint16(0); year <= lastTutorialYear; year++ {
		played := game.open(t, year, true)
		designs := []engine.ShipDesign{{}}
		for _, d := range append(slices.Clone(played.Game.ShipDesigns[0][:]), played.Game.StarbaseDesigns[0][:2]...) {
			half := d
			clear(half.Slots[1:])
			designs = append(designs, half, d)
		}
		c := game.open(t, year, false)
		r := newTutor(c)
		orders := played.Log()
		for done := 0; done <= len(orders); done++ {
			if done > 0 {
				if err := c.carryOut(orders[done-1]); err != nil {
					t.Fatal(err)
				}
			}
			ask := func() {
				t.Helper()
				for step := 0; step < EndOfTutorial; step += TutorialParagraphs {
					r.Step, r.Paragraph, r.YearDone = step, step, false
					looked := r.Looked
					if !r.check() && (r.Paragraph < step || r.Paragraph >= step+TutorialParagraphs) {
						t.Errorf("year %d, step %d: paragraph %d", year, step, r.Paragraph)
					}
					r.Looked = looked
				}
			}
			for state := range 8 {
				r.Looked = state&1 != 0
				ready := state&2 != 0 // the settings are made
				for _, id := range []uint16{45, 54, 56, 89, 125} {
					c.SetFilter(id, ready)
				}
				r.queue = nil
				if ready {
					r.queue = &game.tables.Data.Tutorial.DefaultQueues[min(r.turn()/14, 1)]
				}
				if state&4 != 0 {
					c.StepMessage(true, true)
					r.Screen.View = valueView
				}
				if len(c.Game.MapObjects) > 0 {
					c.SelectPlace(Hit{First: NearMapObjects, Kinds: NearMapObjects, Planet: None, Fleet: None, Waypoint: None}, false)
					ask()
				}
				for id := range uint16(24) {
					c.Show(engine.ObjectPlanet, id)
					ask()
				}
				for _, f := range slices.Clone(c.Game.Fleets) {
					c.Show(engine.ObjectFleet, f.ID)
					for _, r.Screen.UnloadsExact = range []bool{true, false} {
						ask()
					}
				}
				r.Screen.Report = true
				for r.Screen.ReportColumn = range planetColumns {
					for r.Screen.ReportCargo = range everyMineral + 1 {
						ask()
					}
				}
				r.Screen.Report = false
				for _, on := range []*bool{&r.Screen.Production, &r.Screen.Templates, &r.Screen.OrderSets, &r.Screen.Research, &r.Screen.Browser,
					&r.Screen.Battle, &r.Screen.Merge, &r.Screen.Cargo, &r.Screen.Split, &r.Screen.UnloadsExact} {
					*on = true
					ask()
				}
				for _, on := range []*bool{&r.Screen.Production, &r.Screen.Templates, &r.Screen.OrderSets, &r.Screen.Research, &r.Screen.Browser,
					&r.Screen.Battle, &r.Screen.Merge, &r.Screen.Cargo, &r.Screen.Split, &r.Screen.UnloadsExact} {
					*on = false
					ask()
				}
				for c.StepMessage(true, false) {
					ask()
				}
				r.Screen.Designer.Open = true
				for r.Screen.Designer.View = range 5 {
					for r.Screen.Designer.Choice = range 11 {
						ask()
					}
					for _, r.Screen.Designer.Design = range designs {
						ask()
					}
				}
				r.Screen.Designer = DesignerScreen{}
				c.StepMessage(false, true)
				r.Screen.View = normalView
			}
			if done < len(orders) {
				continue
			}
			// the last things that were ordered are only half done
			c.StepMessage(true, true)
			show := func() {
				for _, f := range c.Game.Fleets {
					if f.Owner == 0 {
						c.Command(engine.ObjectFleet, f.ID)
						if len(f.Waypoints) > 1 {
							c.SelectWaypoint(1)
						}
						for _, r.Screen.UnloadsExact = range []bool{true, false} {
							ask()
						}
					}
				}
			}
			for n := range c.Game.Planets {
				for p := &c.Game.Planets[n]; len(p.Queue) > 1; {
					p.Queue = p.Queue[:len(p.Queue)-1]
					show()
				}
			}
			for _, change := range []func(w *engine.Waypoint){
				func(w *engine.Waypoint) { w.Orders = [5]uint16{} },
				func(w *engine.Waypoint) { w.SetTask(engine.TaskNone) },
			} {
				for _, f := range c.Game.Fleets {
					for n := range f.Waypoints {
						change(&f.Waypoints[n])
					}
				}
				show()
			}
		}
	}
}

func TestTutorialWarnings(t *testing.T) {
	game := newTutorialGame(t)
	c := game.open(t, 1, false)
	r := newTutor(c)
	r.lastWarning = noWarning
	expect := func(what string, right, want bool, warnings ...int) {
		t.Helper()
		if right != want || !slices.Equal(r.warnings, warnings) {
			t.Errorf("%s: %v, warnings %v, want %v, %v", what, right, r.warnings, want, warnings)
		}
		r.warnings, r.lastWarning = nil, noWarning
	}
	for range 5 { // the first one is given; the same one again only after it was held back three times
		r.warn(7)
	}
	expect("the same warning", true, true, 7, 7)
	r.quiet = true
	r.warn(7)
	r.quiet = false
	expect("a quiet warning", true, true)

	f := c.Game.FleetByID(fleet1)
	order := func(action, amount uint16) uint16 { return action<<engine.OrderActionShift | amount }
	route := func(planet, task uint16, orders ...uint16) {
		w := engine.Waypoint{TargetID: planet, Flags: engine.WaypointPlanet | 5<<engine.WaypointWarpShift}
		w.SetTask(task)
		copy(w.Orders[:], orders)
		f.Waypoints = append(f.Waypoints[:1:1], w)
	}
	route(oxygen, engine.TaskNone)
	expect("a wrong place", r.toPlanet(fleet1, 1, prune, engine.TaskNone), false, 488)
	expect("the right place", r.toPlanet(fleet1, 1, oxygen, engine.TaskNone), true)
	expect("no task yet", r.toPlanet(fleet1, 1, oxygen, engine.TaskScrap), false)
	expect("the right speed", r.goesTo(fleet1, 1, engine.WaypointPlanet, oxygen, engine.TaskNone, 5), true)
	expect("a wrong speed", r.goesTo(fleet1, 1, engine.WaypointPlanet, oxygen, engine.TaskNone, 6), false)
	expect("a fleet is no planet", r.toFleet(fleet1, 1, oxygen, engine.TaskNone), false, 488)
	expect("no such waypoint", r.toPlanet(fleet1, 2, oxygen, engine.TaskNone), false)
	expect("no such fleet", r.toPlanet(99, 1, oxygen, engine.TaskNone), false)
	route(oxygen, engine.TaskScrap)
	expect("a task too many", r.toPlanet(fleet1, 1, oxygen, engine.TaskNone), false, 489)
	expect("another task", r.toPlanet(fleet1, 1, oxygen, engine.TaskColonize), false, 490)
	if (r.waypoint(fleet1, 7) != engine.Waypoint{}) || r.planet(999).ID != 0 {
		t.Error("what is not there is not empty")
	}

	f.Cargo = [4]uint32{0, 0, 0, 25}
	expect("the right cargo", r.carries(fleet1, 25), true)
	expect("too few colonists", r.carries(fleet1, 50), false)
	f.Cargo[1] = 1
	expect("minerals", r.carries(fleet1, 25), false, 491)
	expect("the cargo of no fleet", r.carries(99, 25) || r.colonizes(99, oxygen), false)

	unload := [5]uint16{3: order(engine.OrderUnloadExact, 10)}
	route(oxygen, engine.TaskTransport, unload[:]...)
	expect("the orders", r.transports(fleet1, 1, oxygen, unload), true)
	expect("another amount", r.transports(fleet1, 1, oxygen, [5]uint16{3: order(engine.OrderUnloadExact, 11)}), false)
	expect("another action", r.transports(fleet1, 1, oxygen, [5]uint16{3: order(engine.OrderLoadAll, 0)}), false, 610)
	expect("no action yet", r.transports(fleet1, 1, oxygen, [5]uint16{order(engine.OrderLoadAll, 0)}), false)

	p := c.Game.PlanetByID(stoveTop)
	p.Queue = []engine.ProdItem{engine.PackProdItem(engine.ProdMine, 5, engine.ProdClassPlanet)}
	p.Installations2 &^= engine.PlanetLeftoverResearchOnly
	expect("the item", r.builds(stoveTop, 0, engine.ProdMine, 5, leftoverNo), true)
	expect("another item", r.builds(stoveTop, 0, engine.ProdFactory, 5, leftoverNo), false, 487)
	expect("another number", r.builds(stoveTop, 0, engine.ProdMine, 6, leftoverNo), false, 492)
	expect("the resources", r.builds(stoveTop, 0, engine.ProdMine, 5, leftoverYes), false, 1290)
	expect("no item", r.builds(stoveTop, 1, engine.ProdMine, 5, leftoverNo), false)

	name, _ := c.Game.Data.Text(515)
	expect("no set of orders", r.hasOrderSet(unload, 515), false)
	r.orders, r.orderName = &[5]uint16{order(engine.OrderLoadAll, 0)}, name
	expect("another set", r.hasOrderSet(unload, 515), false)
	r.orders, r.orderName = &unload, "x"
	expect("another name", r.hasOrderSet(unload, 515), false, 514)
	r.orderName = lowerASCII(name)
	expect("the set", r.hasOrderSet(unload, 515), true)
	r.Plays, r.orders = true, nil
	expect("the program makes the set", r.hasOrderSet(unload, 515) && r.orders[3] == order(engine.OrderUnloadExact, 0) && r.orderName == name, true)
}

// TestTutorialDesigner: which buttons of the ship designer the player may press.
func TestTutorialDesigner(t *testing.T) {
	game := newTutorialGame(t)
	r := newTutor(game.open(t, 1, false))
	g := r.Client.Game
	d := &r.Screen.Designer
	allows := func(what string, action int, warnings ...int) {
		t.Helper()
		r.lastWarning, r.warnings = noWarning, nil
		if got := r.Allows(action); got != (len(warnings) == 0) || !slices.Equal(r.warnings, warnings) {
			t.Errorf("%s: %v, warnings %v, want %v", what, got, r.warnings, warnings)
		}
	}
	allows("deleting", DesignDelete, 493)
	allows("leaving", DesignCancelEdit, 499)
	allows("a copy in another year", DesignCopy, 494)
	allows("an edit in another year", DesignEdit, 494)
	allows("a design in another year", DesignAccept, 494)

	for _, hull := range []struct {
		turn    uint16
		step    int
		designs uint8
		choice  int
	}{{13, 328, 7, 7}, {22, 448, 8, 3}, {27, 544, 9, 4}, {29, 576, 10, 8}} {
		g.Header.Turn, r.Step = hull.turn, hull.step+8
		allows("a copy in another step", DesignCopy, 494)
		r.Step = hull.step
		r.me().DesignCount = hull.designs
		allows("a second copy", DesignCopy, 495)
		r.me().DesignCount--
		*d = DesignerScreen{Open: true, View: DesignerHulls, Choice: hull.choice + 1}
		allows("another hull", DesignCopy, 506)
		d.Choice--
		allows("the hull", DesignCopy)
	}
	g.Header.Turn, r.Step = 20, 416
	*d = DesignerScreen{Open: true}
	allows("a copy of a ship", DesignCopy, 496)
	d.Starbases = true
	allows("a copy of the starbase", DesignCopy)
	for r.me().StarbaseDesignCount() < 2 {
		r.me().AddStarbaseDesigns(1)
	}
	allows("a second starbase", DesignCopy, 495)
	g.Header.Turn, r.Step = 25, 496
	allows("an edit of the starbase", DesignEdit, 507)
	*d = DesignerScreen{Open: true, Choice: santaMaria}
	allows("an edit of the colony ship", DesignEdit)

	// the designs as they are in the orders of the program
	for _, test := range []struct {
		turn     uint16
		step     int
		slot     int // of the design; starbases from 16 on
		parts    int // the warning without the parts
		name     int // the warning about another name, 0 for none
		picture  int // the same for the picture
		designed uint16
	}{
		{13, 336, miniMiner, 503, 0, 0, 13}, {20, 416, gater, 511, 508, 501, 20}, {22, 448, mineLayer, 504, 509, 0, 22}, {25, 496, santaMaria, 503, 0, 0, 25},
		{27, 544, destroyer, 502, 0, 501, 27}, {29, 576, bomber, 505, 0, 0, 29},
	} {
		played := game.open(t, test.designed, true)
		design := *played.DesignOf(0, uint16(test.slot))
		if test.slot == destroyer { // the program itself takes another picture than the one that it asks for
			design.Picture = 25
		}
		g.Header.Turn, r.Step = test.turn, test.step
		*d = DesignerScreen{Open: true, View: DesignerEdits, Design: design}
		allows(fmt.Sprint("the design of ", test.turn, " with picture ", design.Picture), DesignAccept)
		d.View = DesignerParts
		allows("the parts are shown", DesignAccept, test.parts)
		d.View = DesignerEdits
		if test.turn != 25 {
			r.Step = 8
			allows("the design in another step", DesignAccept, 500)
			r.Step = test.step
		}
		if test.name != 0 {
			clear(d.Design.Name[:])
			allows("another name", DesignAccept, test.name)
			d.Design.Name = design.Name
		}
		if test.picture != 0 {
			d.Design.Picture++
			allows("another picture", DesignAccept, test.picture)
			d.Design.Picture--
		}
		d.Design.Slots[0].Count = 9
		allows("too many parts", DesignAccept, 497, test.parts)
		d.Design.Slots[0] = design.Slots[0]
		d.Design.Slots[0].Item++
		allows("another part", DesignAccept, 498, test.parts)
	}

	merges := func(turn uint16, want bool, warnings []int, chosen ...bool) {
		t.Helper()
		g.Header.Turn = turn
		r.lastWarning, r.warnings = noWarning, nil
		if got := r.AllowsMerge(chosen); got != want || !slices.Equal(r.warnings, warnings) {
			t.Errorf("a merge of %v in year %d: %v, warnings %v", chosen, turn, got, r.warnings)
		}
	}
	merges(22, false, []int{512}, true, true)
	merges(23, true, nil, true, true)
	merges(23, false, []int{510}, true, true, true)
	merges(27, true, nil, false, false, true, true)
	merges(27, false, []int{510}, false, false, true)
}
