package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// cellAt is a point in a cell of the open report, or in a heading when the row is -1.
func cellAt(t *testing.T, a *App, row, column int) image.Point {
	t.Helper()
	w, at := a.reports.open, image.Point{}
	w.columns(func(c, x, width int) bool {
		if c == column {
			at = image.Pt(x+width/6, w.Body().Min.Y+reportHeading+(row-w.top)*reportRow+4)
		}
		return true
	})
	if at == (image.Point{}) {
		t.Fatalf("column %d is not shown", column)
	}
	return at
}

func rowOf(t *testing.T, n int, is func(row int) bool) int {
	t.Helper()
	for row := range n {
		if is(row) {
			return row
		}
	}
	t.Fatal("no such row")
	return 0
}

func TestReportWindow(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	c := a.Game
	for kind, command := range reportMenu { // F3 goes through them
		in.key(t, a, widget.Event{Key: widget.KeyF1 + 2})
		w := a.reports.open
		if w == nil || w.kind != kind || !a.commands[command].checked() || a.reports.shown() != w.Report {
			t.Fatal("F3 does not open report", kind)
		}
		expect(t, a, w.Report.Title(), w.Caption(0))
	}
	if in.key(t, a, widget.Event{Key: widget.KeyF1 + 2}); a.reports.open != nil || a.reports.shown() != nil {
		t.Error("the last report is not closed")
	}
	a.Command(CmdPlanets)
	w := a.reports.open
	for _, b := range []struct {
		row int
		is  bool
	}{{0, true}} {
		if name := c.PlanetName(w.Planet(b.row).ID); slices.Contains(written(a), name) != b.is {
			t.Errorf("%q is not written", name)
		}
	}

	// the corner makes the window as small as it gets: then it has both scroll bars
	corner := w.Rect.Max.Sub(image.Pt(3, 3))
	in.pull(t, a, corner, corner.Sub(image.Pt(2000, 2000)))
	if w.Rect.Size() != image.Pt(300, 220) || w.sizing || w.across.Hidden {
		t.Fatalf("the window is %v", w.Rect)
	}
	w.across.Set(1)
	if w.first != 2 || w.visible(1) || !w.visible(0) || !w.visible(2) {
		t.Error("the first column is", w.first)
	}
	w.scrollColumns(100)
	if w.first != w.Columns() {
		t.Error("the first column is", w.first)
	}
	w.arrange()
	w.across.Set(0)

	// a heading sorts and hides
	head := cellAt(t, a, -1, client.PlanetColStarbase)
	in.press(t, a, widget.Event{Pos: head})
	menu := a.Stack.Top().(*widget.Menu)
	hide := menu.Items[len(menu.Items)-1]
	a.Stack.Close(menu)
	hide.Action()
	if w.Shows(client.PlanetColStarbase) || a.Settings.Extra["report_hidden_planets"] != "2" {
		t.Error("the column is not hidden:", a.Settings.Extra)
	}
	written(a)
	in.press(t, a, widget.Event{Pos: cellAt(t, a, -1, client.PlanetColName)})
	menu = a.Stack.Top().(*widget.Menu)
	a.Stack.Close(menu)
	menu.Items[1].Action()
	if want := (Sort{Descending: true}); a.Settings.ReportSorts["planets"] != want || w.Ascending {
		t.Error("sorted by", a.Settings.ReportSorts)
	}

	// it is as before in the next session
	size := w.Rect
	w.x.Click()
	if a.reports.open != nil {
		t.Fatal("not closed")
	}
	a.reports = a.newReports()
	a.Command(CmdPlanets)
	if w = a.reports.open; w.Rect != size || w.Shows(client.PlanetColStarbase) || w.Ascending || w.Column != 0 {
		t.Errorf("the report is at %v, %+v", w.Rect, w.ReportSort)
	}
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	if a.reports.open != nil {
		t.Error("Escape does not close the report")
	}

	a.Command(CmdBattles)
	a.Command(CmdBattles)
	if a.reports.open != nil {
		t.Error("the command does not close the battles")
	}
	a.closeGame()
	if a.reports != nil {
		t.Error("reports without a game")
	}
}

func TestReportScrolls(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	a.Command(CmdEnemyFleets)
	w := a.reports.open
	w.Rect.Max.Y = w.Rect.Min.Y + 220
	w.arrange()
	if w.down.Hidden || w.rows >= w.Len() {
		t.Fatal(w.Len(), "rows fit")
	}
	at := middle(w.Rect)
	w.Handle(a.Stack, widget.Event{Kind: widget.Wheel, Pos: at, Notches: -1})
	if w.top != 3 {
		t.Error("the wheel leads to", w.top)
	}
	written(a)
	w.down.Set(w.down.Max)
	if w.top+w.rows != w.Len() {
		t.Error("the last row is not at the end")
	}
	before := w.Rect
	w.Handle(a.Stack, widget.Event{Kind: widget.PointerDown, Pos: w.Rect.Min.Add(image.Pt(60, 8))})
	w.Handle(a.Stack, widget.Event{Kind: widget.PointerMove, Pos: w.Rect.Min.Add(image.Pt(70, 28))})
	w.Handle(a.Stack, widget.Event{Kind: widget.PointerUp, Pos: w.Rect.Min.Add(image.Pt(60, 8))})
	if w.Rect == before {
		t.Error("the title does not move the window")
	}
	for _, p := range []image.Point{{1, 1}, {5000, 40}, {20, 1000}} { // beside the cells
		w.click(widget.Event{Pos: w.Body().Min.Add(p)})
	}
}

func TestPlanetReportClicks(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	c, got := a.Game, asked(a)
	a.Command(CmdPlanets)
	w := a.reports.open
	w.Rect = image.Rect(0, 0, 2000, 700) // all columns
	w.arrange()
	home := c.Me().HomePlanetID
	row := rowOf(t, w.Len(), func(n int) bool { return w.Planet(n).ID == home })
	p := w.Planet(row)
	if !p.HasStarbase() || p.Defenses() == 0 {
		t.Fatal("the home world has no starbase or no defences")
	}
	click := func(row, column int, by image.Point) {
		*got = nil
		w.click(widget.Event{Kind: widget.PointerDown, Pos: cellAt(t, a, row, column).Add(by)})
	}
	last := func() (s subject) {
		if len(*got) > 0 {
			s = (*got)[0]
		}
		return s
	}
	click(row, client.PlanetColName, image.Point{})
	if !c.HasPlanet() || c.ID != home || len(*got) != 0 {
		t.Error("the planet is not shown")
	}
	click(row, client.PlanetColName, image.Pt(w.widths[0]*5/6-3, 0)) // the mark of the starbase
	if s := last(); s.Kind != subjectDesign || !s.Starbase {
		t.Errorf("the mark of the starbase shows %+v", s)
	}
	for column, want := range map[int]subject{
		client.PlanetColStarbase:      {Kind: subjectDesign},
		client.PlanetColPopulation:    {Kind: subjectColonists},
		client.PlanetColValue:         {Kind: subjectColonists},
		client.PlanetColMines:         {Kind: subjectInstallations},
		client.PlanetColFactories:     {Kind: subjectInstallations, Index: 1},
		client.PlanetColDefenses:      {Kind: subjectPart},
		client.PlanetColMinerals:      {Kind: subjectMineral},
		client.PlanetColMiningRate:    {Kind: subjectMineral},
		client.PlanetColConcentration: {Kind: subjectMineral},
		client.PlanetColResources:     {Kind: subjectResources},
	} {
		if click(row, column, image.Point{}); last().Kind != want.Kind || last().Index != want.Index {
			t.Errorf("column %d shows %+v", column, last())
		}
	}
	click(row, client.PlanetColMinerals, image.Pt(w.widths[client.PlanetColMinerals]*2/3, 0))
	if last().Index != 2 {
		t.Error("the third mineral is", last().Index)
	}
	click(row, client.PlanetColDriver, image.Point{})
	if len(*got) != 0 {
		t.Error("the driver shows", *got)
	}
	p.Installations = p.Installations&^(uint32(0)) // the same planet without defences
	bare := rowOf(t, w.Len(), func(n int) bool { return w.Planet(n).Defenses() == 0 && !w.Planet(n).HasStarbase() })
	click(bare, client.PlanetColDefenses, image.Point{})
	click(bare, client.PlanetColStarbase, image.Point{})
	if len(*got) != 0 {
		t.Error("a planet without defences shows", *got)
	}
	click(row, client.PlanetColProduction, image.Point{})
	if !a.isOpen("93") {
		t.Error("no production dialog")
	}
	_ = in
}

func TestFleetReportClicks(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	c, got := a.Game, asked(a)
	a.Command(CmdFleets)
	w := a.reports.open
	w.Rect = image.Rect(0, 0, 2000, 700)
	w.arrange()
	written(a)
	click := func(row, column int) { w.clickFleet(image.Point{}, w.Fleet(row), column) }
	moving := rowOf(t, w.Len(), func(n int) bool { return w.Leaves(w.Fleet(n)) })
	f := w.Fleet(moving)
	w.click(widget.Event{Pos: cellAt(t, a, moving, client.FleetColName)})
	if !c.HasFleet() || c.ID != f.ID || c.Waypoint != 0 {
		t.Error("the fleet is not shown")
	}
	if click(moving, client.FleetColETA); c.Waypoint != 1 {
		t.Error("the waypoint is", c.Waypoint)
	}
	click(moving, client.FleetColComposition)
	if len(*got) != 1 || (*got)[0].Kind != subjectFleet || (*got)[0].Fleet != f {
		t.Errorf("the composition shows %+v", *got)
	}
	for _, here := range []bool{true, false} {
		row := rowOf(t, w.Len(), func(n int) bool { return (w.Fleet(n).PlanetID != client.None) == here })
		click(row, client.FleetColCargo)
		if here && !a.isOpen("91") {
			t.Error("no transfer at a planet")
		}
		for len(a.Stack.Layers()) > 1 {
			a.Stack.Close(a.Stack.Top())
		}
	}
	// a set of orders has its name
	a.Settings.Transports = []TransportPreset{{Name: "Fetch", Orders: [5]uint16{1, 2}}}
	if name, none := a.reports.OrderSet([5]uint16{1, 2}), a.reports.OrderSet([5]uint16{}); name != "Fetch" || none != "" {
		t.Error(name, none)
	}
	a.Refresh()
	ids := a.reportOrder(engine.ObjectFleet)
	if len(ids) != w.Len() || ids[0] != w.Fleet(0).ID {
		t.Error("the order of the fleets is", ids)
	}
	if ids = a.reportOrder(engine.ObjectPlanet); len(ids) != a.reports.List[client.ReportPlanets].Len() || len(ids) == 0 {
		t.Error("the order of the planets is", ids)
	}
}

func TestOtherReports(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	c := a.Game
	if a.reportKey(']') {
		t.Error("] is used without the report")
	}
	a.Command(CmdEnemyFleets)
	w := a.reports.open
	w.click(widget.Event{Pos: cellAt(t, a, 1, client.FleetColName)})
	at := func(row int) engine.Point { return engine.Point{X: w.Fleet(row).X, Y: w.Fleet(row).Y} }
	if c.Place.At != at(1) {
		t.Error("the fleet is at", at(1), "and not", c.Place.At)
	}
	in.typed(t, a, "]")
	if c.Place.At != at(2) {
		t.Error("] leads to", c.Place.At)
	}
	in.typed(t, a, "[")
	if c.Place.At != at(1) || a.reportKey('x') {
		t.Error("[ leads to", c.Place.At)
	}

	a.Command(CmdBattles)
	w = a.reports.open
	battle := w.Battle(0)
	place := engine.Point{X: battle.Head.X, Y: battle.Head.Y}
	if c.Place.At == place {
		t.Fatal("the place is selected already")
	}
	w.click(widget.Event{Pos: cellAt(t, a, 0, 0)})
	if c.Place.At != place || a.isOpen("160") {
		t.Error("the place of the battle is not shown but", c.Place.At)
	}
	if w.click(widget.Event{Pos: cellAt(t, a, 0, 0)}); !a.isOpen("160") {
		t.Error("no battle")
	}
}

func TestTextFiles(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	folder := t.TempDir()
	a.files.folder, a.files.base = folder, "GOLD"
	for _, test := range []struct {
		command  Command
		detailed bool
		file     string
	}{
		{CmdDumpUniverse, false, "GOLD.map"}, {CmdDumpPlanets, false, "GOLD.pla"}, {CmdDumpFleets, false, "GOLD.fle"},
		{CmdDumpPlanets, true, "GOLD.p1"}, {CmdDumpFleets, true, "GOLD.f1"},
	} {
		a.Settings.NewReports = test.detailed
		a.Command(test.command)
		if data, err := os.ReadFile(filepath.Join(folder, test.file)); err != nil || len(data) < 100 {
			t.Error(test.file, len(data), err)
		}
		if !hasText(a, test.file) {
			t.Errorf("%s is not named in %q", test.file, written(a))
		}
		push(t, a, "OK")
	}
	a.files.folder = filepath.Join(folder, "none")
	a.Command(CmdDumpUniverse)
	says(t, a, a.Text(1224, "GOLD.map"), "OK")
}

func TestPlaceOf(t *testing.T) {
	a, _ := newTestApp(t) // 800 by 600
	r := image.Rect(10, 20, 110, 120)
	if got := a.placeOf("p", r); got != r {
		t.Error("the first place is", got)
	}
	a.keepPlace("p", image.Rect(5000, 5000, 5100, 5100))
	if got := a.placeOf("p", r); got != image.Rect(760, 560, 860, 660) {
		t.Error("a window beyond the screen is at", got)
	}
	a.keepPlace("p", image.Rect(-500, -500, -400, -400))
	if got := a.placeOf("p", r); got != image.Rect(-60, 0, 40, 100) {
		t.Error("a window before the screen is at", got)
	}
}
