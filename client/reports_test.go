package client

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// TestReportSort: the first row is the planet with the most people.
func TestReportSort(t *testing.T) {
	c := openGolden(t, richYear, 1)
	r := c.OpenReports()
	planets := &r.List[ReportPlanets]
	planets.SortBy(ReportSort{Column: PlanetColPopulation})
	most := uint32(0)
	own := 0
	for n := range c.Game.Planets {
		if p := &c.Game.Planets[n]; p.Owner == c.Player {
			own++
			most = max(most, p.SurfaceCargo[engine.CargoColonists])
		}
	}
	if planets.Len() != own || own < 10 {
		t.Fatal(planets.Len(), "rows for", own, "planets")
	}
	if got := planets.Planet(0).SurfaceCargo[engine.CargoColonists]; got != most {
		t.Errorf("the first planet has %d colonists, the largest %d", got, most)
	}
	planets.SortBy(ReportSort{Column: PlanetColPopulation, Ascending: true})
	if got := planets.Planet(own - 1).SurfaceCargo[engine.CargoColonists]; got != most {
		t.Errorf("the last planet has %d colonists, the largest %d", got, most)
	}
	if !strings.Contains(planets.Title(), fmt.Sprint(own)) {
		t.Error(planets.Title())
	}
}

// TestReportColumns sorts every report by every column in both ways; no row may belong before the one above it, and
// each cell has a text.
func TestReportColumns(t *testing.T) {
	for player := 1; player <= 6; player++ {
		c := openGolden(t, richYear, player)
		r := c.OpenReports()
		for kind := range r.List {
			report := &r.List[kind]
			for column := range report.Columns() {
				if report.Caption(column) == "" {
					t.Error("no caption", kind, column)
				}
				for way := range 2 * (everyCargo + 1) {
					by := ReportSort{column, way / 2, way&1 == 0}
					report.SortBy(by)
					for row := range report.Len() {
						// the original's rule for the composition is no order when the fleets belong to several players
						if kind == ReportOtherFleets && column == OtherColComposition {
							break
						}
						if row > 0 && report.compare(report.rows[row-1], report.rows[row]) > 0 {
							t.Errorf("report %d by %v: row %d", kind, by, row)
						}
					}
				}
				for row := range report.Len() {
					if cell := report.Cell(row, column); len(cell) == 0 || cell[0].Text == "" {
						t.Error("no text in", kind, column, row)
					}
				}
			}
		}
	}
}

// TestReportSecondOrder: equal rows stand in the order that was chosen before.
func TestReportSecondOrder(t *testing.T) {
	c := openGolden(t, richYear, 1)
	r := c.OpenReports()
	fleets := &r.List[ReportFleets]
	fleets.SortBy(ReportSort{Column: FleetColMass})
	fleets.SortBy(ReportSort{Column: FleetColPlan, Ascending: true})
	equal := 0
	for row := 1; row < fleets.Len(); row++ {
		a, b := fleets.Fleet(row-1), fleets.Fleet(row)
		if a.BattlePlan > b.BattlePlan || a.BattlePlan == b.BattlePlan && c.Game.FleetMass(a) < c.Game.FleetMass(b) {
			t.Error("row", row)
		}
		if a.BattlePlan == b.BattlePlan {
			equal++
		}
	}
	if equal == 0 {
		t.Error("no equal rows")
	}
}

func textsOf(cell []CellText) (all []string) {
	for _, c := range cell {
		all = append(all, c.Text)
	}
	return all
}

func expectCell(t *testing.T, r *Report, row, column int, ink Ink, texts ...string) {
	t.Helper()
	cell := r.Cell(row, column)
	if !slices.Equal(textsOf(cell), texts) || cell[0].Ink != ink {
		t.Errorf("row %d, column %d: %q in %d, want %q in %d", row, column, textsOf(cell), cell[0].Ink, texts, ink)
	}
}

func TestPlanetCells(t *testing.T) {
	c := openGolden(t, richYear, 1)
	r := &c.OpenReports().List[ReportPlanets]
	r.Sort()
	home := c.Me().HomePlanetID
	row := slices.IndexFunc(r.rows, func(n int) bool { return c.Game.Planets[n].ID == home })
	p := r.Planet(row)
	if p.ID != home || !p.HasStarbase() {
		t.Fatal("no home world")
	}
	c.Command(engine.ObjectPlanet, home)
	expectCell(t, r, row, PlanetColName, InkDarkRed, c.PlanetName(home))
	c.Command(engine.ObjectFleet, c.Game.Fleets[0].ID)
	expectCell(t, r, row, PlanetColName, InkBlack, c.PlanetName(home))
	expectCell(t, r, row, PlanetColStarbase, InkBlack, Text(c.Game.StarbaseDesigns[0][p.StarbaseSlot()].Name[:]))

	p.SurfaceCargo = [4]uint32{1311, 1082, 315, 3559}
	p.MineralConcentration = [3]uint8{74, 60, 31}
	expectCell(t, r, row, PlanetColPopulation, InkBlack, "355,900")
	expectCell(t, r, row, PlanetColMinerals, InkCargo, "1311", "1082", "315")
	expectCell(t, r, row, PlanetColConcentration, InkCargo, "74", "60", "31")
	p.SurfaceCargo[engine.CargoColonists] = 12000
	expectCell(t, r, row, PlanetColPopulation, InkRed, "1,200,000")
	expectCell(t, r, row, PlanetColCapacity, InkBlack, fmt.Sprintf("%d%%", c.Game.PlanetCapacityPercent(p, 0)))
	kept, all := c.KeptResources(p)
	expectCell(t, r, row, PlanetColResources, InkBlack, c.text(1115, kept), fmt.Sprint(all))

	p.Queue = nil
	expectCell(t, r, row, PlanetColProduction, InkBlack, c.text(811)[6:])
	p.DriverTarget, p.RouteTarget = 5, 0
	expectCell(t, r, row, PlanetColDriver, InkBlack, c.PlanetName(4))
	expectCell(t, r, row, PlanetColRoute, InkBlack, noValue)
	if starbase, _, _, _ := r.StarbaseMarks(row); !starbase {
		t.Error("no mark for the starbase")
	}
	p.Flags &^= engine.PlanetHasStarbase
	expectCell(t, r, row, PlanetColStarbase, InkBlack, noValue)
	if starbase, dock, driver, gate := r.StarbaseMarks(row); starbase || dock || driver || gate {
		t.Error("marks without a starbase")
	}

	// a world that is worth nothing now, and another one that can be improved
	for value, ink := range map[int16]Ink{-20: InkRed, 5: InkDarkYellow, 50: InkBlack} {
		for n := range c.Game.Planets {
			q := &c.Game.Planets[n]
			now, later := engine.PlanetValue(q, c.Me()), c.Game.PlanetValueFor(q, c.Player)
			if q.InfoLevel == allKnown && now <= max(value, 0) == (value < 50) && now < 0 == (value < 0) && now > 0 == (value > 0) {
				cell := r.planetCell(q, PlanetColValue)
				if cell[0].Ink != ink || cell[0].Text != fmt.Sprintf("%d%%", now) || (len(cell) == 2) != (later > now) {
					t.Errorf("a planet of %d%% (%d%%): %v", now, later, cell)
				}
			}
		}
	}
	for _, test := range []struct {
		count, most int16
		ink         Ink
	}{{3, 5, InkBlack}, {1500, 1500, InkDarkGreen}, {6, 5, InkRed}} {
		if got := installations(test.count, test.most, "")[0]; got.Ink != test.ink || got.Text != Commas(int64(test.count)) {
			t.Errorf("%d of %d: %v", test.count, test.most, got)
		}
	}
	for part, want := range map[float32]string{0: "0.0%", 0.5: "50.0%", 0.0305: "3.5%", 0.5719: "57.19%"} {
		if got := defenseText(part); got != want {
			t.Errorf("a coverage of %v is %s, want %s", part, got, want)
		}
	}
	if amountText(-1) != noValue {
		t.Error("an unknown amount")
	}
}

// TestFleetTasks gives a fleet each task and looks at its row.
func TestFleetTasks(t *testing.T) {
	c := openGolden(t, richYear, 1)
	all := c.OpenReports()
	r := &all.List[ReportFleets]
	r.Sort()
	f := r.Fleet(0)
	home := c.Me().HomePlanetID
	at := c.Game.Positions[home]
	f.X, f.Y, f.PlanetID = at.X, at.Y, home
	next := c.Game.Positions[home+1]
	here := engine.Waypoint{X: at.X, Y: at.Y, TargetID: home, Flags: engine.WaypointPlanet}
	there := engine.Waypoint{X: next.X, Y: next.Y, TargetID: home + 1, Flags: engine.WaypointPlanet | 5<<engine.WaypointWarpShift}
	order := func(action, amount uint16) uint16 { return action<<engine.OrderActionShift | amount }
	delay := c.text(1164)
	goes := c.PlanetName(home + 1)
	task := func(n int) string { return c.text(99 + n) }
	trim := func(action int) string { return strings.TrimSuffix(c.text(109+action), "...") }
	for n, test := range []struct {
		task        uint16
		orders      [5]uint16
		done, only  bool // the task is done; there is no other waypoint
		destination string
		text        string
		ink         Ink
	}{
		{task: engine.TaskNone, done: true, destination: goes, text: noValue},
		{task: engine.TaskNone, done: true, only: true, destination: noValue, text: noValue},
		{task: engine.TaskColonize, destination: noValue, text: task(engine.TaskColonize)},
		{task: engine.TaskMerge, destination: noValue, text: task(engine.TaskMerge)},
		{task: engine.TaskScrap, destination: noValue, text: task(engine.TaskScrap)},
		{task: engine.TaskLayMines, orders: [5]uint16{2}, destination: delay, text: task(engine.TaskLayMines) + "  3y"},
		{task: engine.TaskLayMines, orders: [5]uint16{5}, destination: delay, text: task(engine.TaskLayMines)},
		{task: engine.TaskTransport, orders: [5]uint16{order(engine.OrderWaitForPercent, 50)}, destination: delay, text: trim(engine.OrderWaitForPercent) + " 50%", ink: InkCargo},
		{task: engine.TaskTransport, only: true, destination: noValue, text: task(engine.TaskTransport)},
		{task: engine.TaskTransport, only: true, orders: [5]uint16{0, order(engine.OrderLoadAll, 0)}, destination: noValue, text: c.text(109 + engine.OrderLoadAll), ink: InkCargo + 1},
		{task: engine.TaskTransport, only: true, orders: [5]uint16{0, 0, order(engine.OrderLoadExact, 7)}, destination: noValue, text: noValue, ink: InkCargo + 2},
		{task: engine.TaskTransport, only: true, orders: [5]uint16{0, 0, 0, order(engine.OrderSetAmount, 70)}, destination: noValue, text: trim(engine.OrderSetAmount) + " 70kT", ink: InkCargo + 3},
		{task: engine.TaskTransport, only: true, orders: [5]uint16{4: order(engine.OrderSetAmount, 70)}, destination: noValue, text: trim(engine.OrderSetAmount) + " 70mg", ink: InkCargo + 4},
		{task: engine.TaskTransport, only: true, orders: [5]uint16{4: order(engine.OrderLoadDunnage, 0)}, destination: noValue, text: c.text(119), ink: InkCargo + 4},
		{task: engine.TaskTransport, only: true, orders: [5]uint16{order(engine.OrderLoadDunnage, 0)}, destination: noValue, text: c.text(109 + engine.OrderLoadDunnage), ink: InkCargo},
		{task: engine.TaskPatrol, only: true, orders: [5]uint16{0, 2}, destination: noValue, text: task(engine.TaskPatrol) + "  150ly"},
		{task: engine.TaskPatrol, only: true, orders: [5]uint16{0, 11}, destination: noValue, text: task(engine.TaskPatrol)},
	} {
		here.SetTask(test.task)
		here.Orders = test.orders
		here.Flags |= engine.WaypointNotDone
		if test.done {
			here.Flags &^= engine.WaypointNotDone
		}
		f.Waypoints = []engine.Waypoint{here, there}
		if test.only {
			f.Waypoints = f.Waypoints[:1]
		}
		expectCell(t, r, 0, FleetColDestination, map[bool]Ink{true: InkDarkRed}[test.destination == delay], test.destination)
		expectCell(t, r, 0, FleetColTask, test.ink, test.text)
		if r.Leaves(f) != (test.destination == goes) {
			t.Error("whether the fleet leaves, task", n)
		}
	}

	dunnage, load, unload, wait := order(engine.OrderLoadDunnage, 0), order(engine.OrderLoadAll, 0), order(engine.OrderUnloadAll, 0), order(engine.OrderWaitForPercent, 100)
	names := FixedOrderNames()
	for _, test := range []struct {
		orders [5]uint16
		want   string
	}{
		{[5]uint16{load, load, load, 0, dunnage}, names[0]}, {[5]uint16{unload, unload, unload, unload, dunnage}, names[fixedUnload]},
		{[5]uint16{wait, wait, wait, 0, dunnage}, names[fixedWait]}, {[5]uint16{load, load, load, unload, dunnage}, ""},
		{[5]uint16{dunnage, dunnage, dunnage, 0, dunnage}, ""}, {[5]uint16{load, load, unload, 0, dunnage}, ""},
	} {
		if got := r.orderSet(test.orders); got != test.want {
			t.Errorf("the set %v is %q, want %q", test.orders, got, test.want)
		}
	}
	all.OrderSet = func(orders [5]uint16) string {
		if orders[0] == 1 {
			return "mine"
		}
		return ""
	}
	here.SetTask(engine.TaskTransport)
	here.Flags |= engine.WaypointNotDone
	here.Orders = [5]uint16{1}
	f.Waypoints = []engine.Waypoint{here}
	expectCell(t, r, 0, FleetColTask, InkBlack, "mine")

	// the way
	f.Waypoints = []engine.Waypoint{{X: at.X, Y: at.Y, TargetID: home, Flags: engine.WaypointPlanet}, there}
	f.Fuel = 5000
	if _, trouble, years := r.arrival(f); trouble != NoTrouble || years < 1 || years > 200 {
		t.Error("the arrival is in", years, "years, trouble", trouble)
	}
	f.Fuel = 0
	f.Waypoints[1].SetWarp(9)
	if cell := r.Cell(0, FleetColETA); cell[0].Ink != InkRed {
		t.Error("without fuel", cell)
	}
	if cell := r.Cell(0, FleetColFuel); cell[0].Ink != InkCargo || cell[0].Text != "0" {
		t.Error("no fuel", cell)
	}
	f.Waypoints[1].SetWarp(0)
	if _, trouble, years := r.arrival(f); trouble == NoTrouble || years != 32000 {
		t.Error("without a speed", trouble, years)
	}

	f.PlanetID, f.X, f.Y = None, 1200, 1300
	expectCell(t, r, 0, FleetColLocation, InkBlack, c.text(850, 1200, 1300))
	f.Cargo = [4]uint32{1, 2, 3, 4}
	expectCell(t, r, 0, FleetColCargo, InkCargo, "1", "2", "3", "4")
	expectCell(t, r, 0, FleetColID, InkBlack, fmt.Sprint(f.ID+1))
	f.ShipCount, f.Damage = [16]uint16{0: 3}, [16]uint16{0: 9}
	design := Text(c.Game.ShipDesigns[0][0].Name[:])
	expectCell(t, r, 0, FleetColComposition, InkRed, design, "3")
	f.ShipCount[1] = 1
	if cell := r.Cell(0, FleetColComposition); len(cell) != 3 || cell[2].Text != "+" {
		t.Error("two designs", cell)
	}
	c.Command(engine.ObjectFleet, f.ID)
	expectCell(t, r, 0, FleetColName, InkDarkRed, c.FleetName(f.ID))
}

func TestOtherFleetsAndBattles(t *testing.T) {
	c := openGolden(t, richYear, 1)
	all := c.OpenReports()
	others, battles := &all.List[ReportOtherFleets], &all.List[ReportBattles]
	all.StepOther(true) // nothing is sorted yet
	if c.Place.First == NearFleets {
		t.Error("a fleet was selected")
	}
	others.Sort()
	battles.Sort()
	last := others.Len() - 1
	if last < 1 {
		t.Fatal("too few fleets of others")
	}
	for _, step := range []struct {
		forward bool
		row     int
	}{{false, last}, {true, 0}, {true, 1}, {false, 0}} {
		all.StepOther(step.forward)
		f := others.Fleet(step.row)
		if c.Place.At != (engine.Point{X: f.X, Y: f.Y}) || c.Game.Fleets[c.Place.Fleet] != f {
			t.Error("not at row", step.row)
		}
	}
	inSpace := slices.IndexFunc(others.rows, func(n int) bool { return c.Game.Fleets[n].PlanetID == None })
	expectCell(t, others, inSpace, FleetColName, InkBlack, c.FleetName(others.Fleet(inSpace).ID))
	all.ShowOther(inSpace)
	expectCell(t, others, inSpace, FleetColName, InkDarkRed, c.FleetName(others.Fleet(inSpace).ID))
	f := others.Fleet(0)
	f.Damage = [16]uint16{0: 500, 1: 1}
	expectCell(t, others, 0, OtherColMass, InkBlack, engine.FormatShort(65536+500))
	f.Damage[1] = 0xffff
	expectCell(t, others, 0, OtherColMass, InkBlack, noValue)
	f.ShipCount = [16]uint16{0: 5}
	expectCell(t, others, 0, OtherColShips, InkBlack, "5")

	if battles.Len() != 3 || battles.Title() == others.Title() {
		t.Fatal(battles.Len(), "battles")
	}
	for row := range 3 {
		b := battles.Battle(row)
		number := func(column int) (n int) {
			fmt.Sscan(battles.Cell(row, column)[0].Text, &n)
			return n
		}
		if number(BattleColOurs)+number(BattleColTheirs) != number(BattleColUnits) ||
			number(BattleColOurs)-number(BattleColOurDead) != number(BattleColOursLeft) ||
			number(BattleColTheirs)-number(BattleColTheirDead) != number(BattleColTheirsLeft) {
			t.Error("the numbers of battle", row)
		}
		b.Play(b.LastPhase)
		left := 0
		for n := range b.Stacks {
			left += b.After(n).Ships
		}
		if got := number(BattleColOursLeft) + number(BattleColTheirsLeft); got != left {
			t.Errorf("battle %d leaves %d ships, the viewer has %d", row, got, left)
		}
		if view := all.ShowBattle(row); view != nil && c.Place.At != (engine.Point{X: b.Head.X, Y: b.Head.Y}) {
			t.Error("the viewer opens before the place is selected")
		}
		if battles.Cell(row, BattleColLocation)[0].Ink != InkDarkRed {
			t.Error("the place of battle", row, "is not selected")
		}
		if view := all.ShowBattle(row); view == nil || view.Head != b.Head {
			t.Error("the viewer does not open")
		}
	}
}

func TestColumnMenu(t *testing.T) {
	c := openGolden(t, richYear, 1)
	r := c.OpenReports()
	planets, fleets := &r.List[ReportPlanets], &r.List[ReportFleets]
	lines := planets.Menu(PlanetColName)
	if len(lines) != 2 {
		t.Fatal("the menu of the names has", len(lines), "lines")
	}
	battles := &r.List[ReportBattles]
	battles.Sort()
	battles.rows = battles.rows[:1]
	if battles.Title() != c.text(1163, 1, ' ') {
		t.Error(battles.Title())
	}
	lines[1].Choose()
	if planets.Column != PlanetColName || planets.Ascending || planets.Len() == 0 {
		t.Error("not sorted in reverse")
	}
	lines = planets.Menu(PlanetColValue)
	lines[3].Choose()
	if planets.Shows(PlanetColValue) {
		t.Error("the column is not hidden")
	}
	lines = planets.Menu(PlanetColName)
	if len(lines) != 4 {
		t.Fatal("the menu has", len(lines), "lines")
	}
	lines[3].Choose()
	if !planets.Shows(PlanetColValue) {
		t.Error("the column is still hidden")
	}
	kinds := planets.Menu(PlanetColMinerals)[0].Lines
	kinds[4].Choose()
	if want := (ReportSort{PlanetColMinerals, everyMineral, true}); planets.ReportSort != want {
		t.Error(planets.ReportSort)
	}
	kinds = fleets.Menu(FleetColCargo)[0].Lines
	kinds[5].Choose()
	if want := (ReportSort{FleetColCargo, everyCargo, false}); fleets.ReportSort != want { // a quirk
		t.Error(fleets.ReportSort)
	}
	kinds[1].Choose()
	if want := (ReportSort{FleetColCargo, 1, true}); fleets.ReportSort != want {
		t.Error(fleets.ReportSort)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, fmt.Errorf("full") }

func TestExports(t *testing.T) {
	for player := 1; player <= 6; player++ {
		c := openGolden(t, richYear, player)
		r := c.OpenReports()
		lines := func(write func(w *bytes.Buffer) error) [][]string {
			var b bytes.Buffer
			if err := write(&b); err != nil {
				t.Fatal(err)
			}
			text, ok := strings.CutSuffix(b.String(), "\r\n")
			if !ok {
				t.Error("no end of the last line")
			}
			var all [][]string
			for _, line := range strings.Split(text, "\r\n") {
				all = append(all, strings.Split(line, "\t"))
			}
			return all
		}
		stars := lines(func(w *bytes.Buffer) error { return c.WriteMap(w) })
		at := c.Game.Positions[7]
		if want := []string{"8", fmt.Sprint(at.X), fmt.Sprint(at.Y), c.PlanetName(7)}; len(stars) != len(c.Game.Positions)+1 || !slices.Equal(stars[8], want) {
			t.Error(stars[8], want)
		}
		if player == 1 { // things that the computers do not do
			p := c.Game.PlanetByID(c.Me().HomePlanetID)
			p.RouteTarget = 5
			c.Game.StarbaseDesigns[0][p.StarbaseSlot()].Slots[0] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 2, Count: 1}
			var b bytes.Buffer
			r.WritePlanets(&b, true)
			gate := c.Game.Part(engine.PartsOrbital, 2)
			if want := fmt.Sprintf("\t%s\t%d\t%d\t", c.PlanetName(4), gate.Power, gate.Value); c.Game.PlanetStargate(p) != 2 || !strings.Contains(string(b.Bytes()), string(Bytes(want))) {
				t.Errorf("no %q", want)
			}
		}
		for _, detailed := range []bool{false, true} {
			planets := lines(func(w *bytes.Buffer) error { return r.WritePlanets(w, detailed) })
			if len(planets) != len(c.Game.Planets)+1 {
				t.Error(len(planets), "lines")
			}
			columns := len(planets[0])
			if detailed {
				columns += 3 // the environment before terraforming has no captions
			}
			for n := range c.Game.Planets {
				p, line := &c.Game.Planets[n], planets[n+1]
				if line[0] != c.PlanetName(p.ID) || p.InfoLevel == allKnown && len(line) != columns {
					t.Errorf("%d columns, want %d: %q", len(line), columns, line)
				}
				if p.InfoLevel == allKnown && line[4] != fmt.Sprint(p.SurfaceCargo[engine.CargoColonists]*100) {
					t.Error("population", line[4])
				}
			}
			fleets := lines(func(w *bytes.Buffer) error { return r.WriteFleets(w, detailed) })
			if len(fleets) != len(c.Game.Fleets)+1 {
				t.Error(len(fleets), "lines")
			}
			for n, f := range c.Game.Fleets {
				line, want := fleets[n+1], len(fleets[0])
				if detailed {
					want += 5
				}
				if len(line) != want || line[1] != fmt.Sprint(f.X) || line[2] != fmt.Sprint(f.Y) {
					t.Errorf("%d columns, want %d: %v", len(line), want, line)
				}
			}
		}
	}
	if (&Client{Game: &engine.Game{}}).WriteMap(brokenWriter{}) == nil {
		t.Error("an error of the writer is lost")
	}
}

// TestRawProduction: the marks in the column with the number of an item.
func TestRawProduction(t *testing.T) {
	c := openGolden(t, richYear, 1)
	r := &c.OpenReports().List[ReportPlanets]
	p := c.Game.PlanetByID(c.Me().HomePlanetID)
	raw := func(item engine.ProdItem) string {
		p.Queue = []engine.ProdItem{item}
		return r.rawProduction(p)
	}
	made := func(item uint16, count uint16) engine.ProdItem {
		return engine.PackProdItem(item, count, engine.ProdClassPlanet)
	}
	p.SurfaceCargo = [4]uint32{5000, 5000, 5000, 3000}
	p.SetFactories(0)
	factory, auto, alchemy := raw(made(engine.ProdFactory, 3)), raw(made(engine.ProdAutoFactories, 3)), raw(made(engine.ProdAutoAlchemy, 1))
	if !strings.HasPrefix(factory, "*    3") || auto[1] != ' '+2 || alchemy[5] != '*' {
		t.Errorf("%q %q %q", factory, auto, alchemy)
	}
	p.Queue = nil
	if got := r.rawProduction(p); got != c.text(811) {
		t.Errorf("%q", got)
	}
}
