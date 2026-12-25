package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The things of the player in the first turn of the tutorial.
const (
	homePlanet = 13
	colonyShip = 2
	teamster   = 3
)

// inWindow lists the widgets of a type in the topmost window.
func inWindow[T widget.Widget](a *App) (found []T) {
	widget.Walk(a.Stack.Top(), func(w widget.Widget) {
		if v, ok := w.(T); ok && !w.Common().Hidden {
			found = append(found, v)
		}
	})
	return found
}

func middle(r image.Rectangle) image.Point { return r.Min.Add(r.Max).Div(2) }

// buttonOf finds a button by its text.
func buttonOf(t *testing.T, a *App, text string) *widget.Button {
	t.Helper()
	for _, b := range inWindow[*widget.Button](a) {
		if strings.ReplaceAll(b.Text, "&", "") == text {
			return b
		}
	}
	t.Fatalf("no button %q", text)
	return nil
}

func (e *events) button(t *testing.T, a *App, text string) {
	t.Helper()
	e.press(t, a, widget.Event{Pos: middle(buttonOf(t, a, text).Rect)})
}

// pull presses the mouse, moves it and lets it go.
func (e *events) pull(t *testing.T, a *App, from, to image.Point) {
	t.Helper()
	*e = append(*e, widget.Event{Kind: widget.PointerDown, Pos: from, Clicks: 1}, widget.Event{Kind: widget.PointerMove, Pos: to})
	update(t, a)
	written(a)
	*e = append(*e, widget.Event{Kind: widget.PointerUp, Pos: to})
	update(t, a)
}

func tileOf(t *testing.T, a *App, letter rune) *tile {
	t.Helper()
	for _, tile := range a.commandPane.(*commandPane).tiles() {
		if tile.letter == letter {
			return tile
		}
	}
	t.Fatalf("no tile %c", letter)
	return nil
}

// asked collects what the pop-up is asked for.
func asked(a *App) *[]subject {
	var got []subject
	a.explain = func(s subject, _ image.Point) { got = append(got, s) }
	return &got
}

func show(a *App, kind, id uint16) { a.main().show(kind, id) }

func TestPlanetTiles(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectPlanet, homePlanet)
	expect(t, a, "Stove Top", "Minerals On Hand", "427kT", "484kT", "631kT", "10 of 115", "115,000", "106 of 125", "Scoper 150", "150 l.y.", "10 of 46", "SDI", "9.56%",
		"Fleets in Orbit", "Santa Maria #3", "200 of 200mg", "Unlimited", "500dp", "800dp", "      --- Queue is Empty ---")
	got := asked(a)
	pane := a.commandPane.(*commandPane)
	press := func(letter rune, y int) (cursor string) {
		at := tileOf(t, a, letter).inside().Min.Add(image.Pt(30, y))
		in.press(t, a, widget.Event{Pos: at})
		return pane.cursor(at)
	}
	want := []struct {
		letter rune
		y      int
		kind   int
		index  int
	}{
		{'B', 1, subjectMineral, 0}, {'B', 2*line + 1, subjectMineral, 2}, {'B', 3*line + 3, subjectInstallations, 0}, {'B', 4*line + 3, subjectInstallations, 1},
		{'E', 1, subjectColonists, 0}, {'E', line + 1, subjectResources, 0}, {'E', 2*line + 2, subjectPart, 0}, {'E', 5 * line, subjectPart, 0},
		{'H', 5, subjectDesign, 0},
	}
	for n, w := range want {
		cursor := press(w.letter, w.y)
		if len(*got) != n+1 || (*got)[n].Kind != w.kind || (*got)[n].Index != w.index || cursor != "264" {
			t.Fatalf("%c at %d: %+v, pointer %q", w.letter, w.y, *got, cursor)
		}
	}
	if s := (*got)[6].Part; c.PartName(s.Category, s.Item) != "Scoper 150" {
		t.Error("the scanner is explained as", s)
	}
	// nothing to explain: right button, a line without a value, no scanner, no defenses, no starbase
	in.press(t, a, widget.Event{Pos: tileOf(t, a, 'E').inside().Min, Right: true})
	press('B', 5*line+3)
	press('E', 7*line+4)
	press('H', 4*line+3)
	press('A', 3)
	press('G', 6*line)
	c.Planet.SetScanner(engine.PlanetNoScanner)
	c.Planet.SetDefenses(0)
	press('E', 2*line+2)
	press('E', 5*line)
	expect(t, a, "0 of 46")
	c.Planet.StarbaseLow |= 1000 << engine.StarbaseDamageShift
	expect(t, a, "200%")
	base := &c.Game.StarbaseDesigns[c.Player][c.Planet.StarbaseSlot()]
	hold := &c.Game.Hull(base.Hull).Hold
	defer func(v uint16) { *hold = v }(*hold)
	*hold = 200
	base.Strength = 0
	expect(t, a, "200kT")
	*hold = 0
	expect(t, a, "None")
	c.Planet.Flags = 0
	press('H', 1)
	expect(t, a, "< no starbase >")
	if len(*got) != len(want) {
		t.Errorf("%+v is explained", (*got)[len(want):])
	}

	// a race that lives on starbases
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	expect(t, a, "Organic", "n/a")
	press('E', 2*line+2)
	if last := (*got)[len(*got)-1]; last.Kind != subjectText || last.Text != a.Text(1247) {
		t.Errorf("the scanner is explained by %+v", last)
	}
	// without a planet
	selectNothing(c)
	c.Me().TurnFlags |= engine.PlayerTurnOut
	if look := styles(a, "Deceased"); len(look) != 1 || look[0].Turn <= 0 {
		t.Errorf("Deceased is not written across the pane: %+v", look)
	}
	if pane.cursor(image.Pt(50, 100)) != "" || pane.Handle(a.Stack, widget.Event{Kind: widget.PointerDown, Pos: image.Pt(50, 100)}) {
		t.Error("an empty pane uses the mouse")
	}
}

func TestScannerRangeTexts(t *testing.T) {
	a, _ := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	seen := map[string]bool{}
	for n := range c.Game.Planets {
		p := &c.Game.Planets[n]
		if p.Owner != c.Player {
			continue
		}
		show(a, engine.ObjectPlanet, p.ID)
		normal, inside := c.Game.PlanetScannerRange(p)
		if p.Scanner() == engine.PlanetNoScanner {
			continue
		}
		text := a.Text(793, normal)
		if inside > 0 {
			text = a.Text(791, inside, normal)
		} else if normal < 100 {
			text = a.Text(792, normal)
		}
		if !seen[text] {
			expect(t, a, text)
		}
		seen[text] = true
	}
	if len(seen) == 0 {
		t.Fatal("no scanner")
	}
}

func TestTilesMove(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	pane := a.commandPane.(*commandPane)
	show(a, engine.ObjectPlanet, homePlanet)
	title := func(letter rune) image.Point { return tileOf(t, a, letter).rect.Min.Add(image.Pt(60, 6)) }
	arrow := func(letter rune) image.Point {
		r := tileOf(t, a, letter).rect
		return image.Pt(r.Max.X-5, r.Min.Y+6)
	}
	order := func(want string) {
		t.Helper()
		if got := a.Settings.PlanetTiles; got != want {
			t.Errorf("the tiles are %q, not %q", got, want)
		}
		if s, err := LoadSettings(a.Dir); err != nil || s.PlanetTiles != want {
			t.Errorf("%q is stored, %v", s.PlanetTiles, err)
		}
	}
	in.press(t, a, widget.Event{Pos: arrow('B')})
	order("AbE*FGH")
	if r := tileOf(t, a, 'B').rect; r.Dy() != line+3 {
		t.Error("a closed tile has the height", r.Dy())
	}
	if slices.Contains(written(a), "427kT") {
		t.Error("a closed tile shows its values")
	}
	in.pull(t, a, arrow('B'), image.Pt(500, 500)) // let go elsewhere: nothing happens
	in.press(t, a, widget.Event{Pos: arrow('B')})
	order("ABE*FGH")
	in.press(t, a, widget.Event{Pos: title('E')}) // a click on the title changes nothing
	order("ABE*FGH")
	in.pull(t, a, title('E'), title('A').Add(image.Pt(0, -30))) // above the first
	order("EAB*FGH")
	in.pull(t, a, title('E'), title('H').Add(image.Pt(0, 80))) // to the end of the other column
	order("AB*FGHE")
	in.pull(t, a, title('F'), title('B').Add(image.Pt(0, 400)))
	order("ABF*GHE")
	if !pane.frame.Empty() {
		t.Error("the outline stays")
	}

	// what the settings say; unknown letters do nothing, missing tiles follow
	a.Settings.PlanetTiles = "hZA*g"
	pane.layout(pane.Rect)
	pane.tilesChanged()
	order("hA*gBFE")
	a.Settings.Layout = 2
	pane.layout(pane.Rect)
	if got, want := tileOf(t, a, 'A').rect.Dy(), line+75; got != want {
		t.Errorf("the small picture tile is %d high, not %d", got, want)
	}
	expect(t, a, "Stove Top")
	a.Settings.Layout = 1
	a.Settings.PlanetTiles = "ABEFGH"
	pane.layout(pane.Rect)
	if tileOf(t, a, 'H').second != false {
		t.Error("without a star there is a second column")
	}
}

func TestProductionTile(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectPlanet, homePlanet)
	p := c.EditProduction(homePlanet)
	factory := slices.IndexFunc(p.Available(), func(e engine.ProdItem) bool {
		return e.Item() == engine.ProdFactory && e.Class() == engine.ProdClassPlanet
	})
	p.Add(p.Available()[factory], 10)
	p.Accept()
	a.Refresh()
	expect(t, a, "Factory", "10", c.ReadyText(&c.Planet, 0))

	in.button(t, a, "Clear")
	in.button(t, a, "No")
	if len(c.Planet.Queue) != 1 {
		t.Fatal("the queue is cleared without consent")
	}
	in.button(t, a, "Clear")
	in.button(t, a, "Yes")
	if c.Planet.Queue != nil {
		t.Error("the queue still is", c.Planet.Queue)
	}

	s := a.main().scanner
	in.button(t, a, "Route")
	written(a)
	if s.aim != aimRoute || !buttonOf(t, a, "Route").Down {
		t.Error("the route is not aimed")
	}
	in.button(t, a, "Route")
	if s.aim != aimNothing {
		t.Error("the button does not come up")
	}
	c.Aim(20, true)
	expect(t, a, c.PlanetName(20))

	in.button(t, a, "Change")
	if _, ok := a.Stack.Top().(*widget.Dialog); !ok {
		t.Error("no dialog")
	}
}

func TestStarbaseDriver(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectPlanet, homePlanet)
	base := &c.Game.StarbaseDesigns[c.Player][c.Planet.StarbaseSlot()]
	base.Slots[0] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 9, Count: 1} // warp 7
	expect(t, a, "Warp: 7", "Warp 5")
	base.Slots[1] = base.Slots[0]
	expect(t, a, "Warp: 7+")
	in.button(t, a, "Set Dest")
	written(a)
	if a.main().scanner.aim != aimDriver || !buttonOf(t, a, "Set Dest").Down {
		t.Error("the driver is not aimed")
	}
	got := asked(a)
	r := tileOf(t, a, 'H').inside()
	in.press(t, a, widget.Event{Pos: r.Min.Add(image.Pt(20, 4*line+3))})
	if len(*got) != 1 || (*got)[0].Part != (engine.DesignSlot{Category: engine.PartsOrbital, Item: 9}) {
		t.Errorf("explained: %+v", *got)
	}
	gauge := image.Pt(r.Max.X-3, buttonOf(t, a, "Set Dest").Rect.Min.Y+8)
	if a.commandPane.(*commandPane).cursor(gauge) != "265" {
		t.Error("the gauge has no pointer of its own")
	}
	in.press(t, a, widget.Event{Pos: gauge})
	if warp := c.Game.PlanetByID(homePlanet).DriverTarget & engine.TargetWarpMask >> engine.TargetWarpShift; warp != 6 {
		t.Error("the driver throws with warp 4 +", warp)
	}
	expect(t, a, "Warp 10")
	in.pull(t, a, gauge, gauge.Sub(image.Pt(300, 0)))
	expect(t, a, "Warp 5")
}

func TestFleetTiles(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectPlanet, homePlanet)
	in.button(t, a, "Goto")
	if !c.HasFleet() || c.ID != colonyShip {
		t.Fatal("the fleet in orbit is not shown but", c.ID)
	}
	expect(t, a, "Santa Maria #3", "Fuel & Cargo", "0 of 25kT", "Fleet Composition", "1", "625 l.y.", "Default", "Fleet Waypoints", "Next Way Pt    ", "(no task here)", "Other Fleets Here")
	in.button(t, a, "Next")
	if c.ID == colonyShip || !c.HasFleet() {
		t.Error("the next fleet is", c.ID)
	}
	in.button(t, a, "Prev")
	if c.ID != colonyShip {
		t.Error("the way back leads to", c.ID)
	}
	got := asked(a)
	in.press(t, a, widget.Event{Pos: tileOf(t, a, 'J').inside().Min.Add(image.Pt(20, 10))})
	if len(*got) != 1 || (*got)[0].Kind != subjectDesign || client.Text((*got)[0].Design.Name[:]) != "Santa Maria" {
		t.Errorf("explained: %+v", *got)
	}
	c.Game.FleetByID(colonyShip).Damage[slices.IndexFunc(c.Fleet.ShipCount[:], func(n uint16) bool { return n > 0 })] = 100
	expect(t, a, "Santa Maria")
	in.button(t, a, "Goto") // that of the planet comes first
	if !c.HasPlanet() || a.commandPane.(*commandPane).other != (client.Thing{Kind: client.NearFleets, ID: colonyShip}) {
		t.Error("the planet does not show the fleet it was left for")
	}

	// the lists
	show(a, engine.ObjectFleet, colonyShip)
	lists := inWindow[*widget.DropDown](a)
	plans := lists[slices.IndexFunc(lists, func(d *widget.DropDown) bool { return len(d.Rows) > 0 && d.Rows[0] == a.Text(883) })]
	plans.Choose(2)
	if c.Game.FleetByID(colonyShip).BattlePlan != 1 {
		t.Error("the battle plan is", c.Game.FleetByID(colonyShip).BattlePlan)
	}
	opened := false
	a.handle(CmdBattlePlans, handler{run: func() { opened = true }})
	plans.Choose(0)
	if !opened || plans.Index != 2 {
		t.Error("the battle plans are not opened, or the plan of the fleet changed to", plans.Index)
	}

	// the other fleets, those of others in red
	others := lists[slices.IndexFunc(lists, func(d *widget.DropDown) bool { return slices.Contains(d.Rows, "Teamster #4") })]
	others.Choose(1)
	if other := a.commandPane.(*commandPane).other; other.ID != 5 {
		t.Error("chosen is", other)
	}
	c.Game.FleetByID(5).Owner = 1
	if others.RowStyle(0).Color != nil {
		t.Error("an own fleet has a colour")
	}
	c.Game.FleetByID(5).ID |= 1 << 9
	a.Refresh()
	if others.RowStyle(1).Color != red {
		t.Error("the fleet of another player is not red")
	}
	expect(t, a, "Teamster #4")
}

func TestWaypointTile(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, teamster)
	const target = 20
	c.AddWaypoint(c.Game.Positions[target])
	a.Refresh()
	way := func() *engine.Waypoint { return &c.Game.FleetByID(teamster).Waypoints[1] }
	name := c.PlanetName(target)
	expect(t, a, "Coming From ", name, "Distance", "Warp Factor", "Travel Time", "Est Fuel Usage")
	r := tileOf(t, a, 'D').inside()
	gauge := image.Pt(r.Max.X-3, r.Min.Y+4+4*(line+2)+2+2+2*line+4)
	if a.commandPane.(*commandPane).cursor(gauge) != "265" {
		t.Fatal("the gauge is not there")
	}
	in.press(t, a, widget.Event{Pos: gauge})
	if way().Warp() != engine.WarpStargate {
		t.Error("the warp is", way().Warp())
	}
	expect(t, a, "Use Stargate")
	in.pull(t, a, gauge, gauge.Sub(image.Pt(300, 0)))
	if way().Warp() != 0 {
		t.Error("the warp is", way().Warp())
	}
	expect(t, a, "Stopped!")
	c.SetWarp(10) // yellow or red, and much fuel
	c.Fleet.Fuel = 1
	expect(t, a, "Warp 10")

	list := inWindow[*widget.List](a)
	list[slices.IndexFunc(list, func(l *widget.List) bool { return len(l.Rows) == 2 })].Select(0)
	if c.Waypoint != 0 {
		t.Error("the waypoint is", c.Waypoint)
	}
	expect(t, a, "Next Way Pt    ", "Warp 10")
	way().SetWarp(engine.WarpStargate)
	c.Fleet = *c.CopyFleet(teamster)
	expect(t, a, "Use Stargate")
	repeat := inWindow[*widget.CheckBox](a)[0]
	in.press(t, a, widget.Event{Pos: repeat.Rect.Min.Add(image.Pt(5, 5))})
	if c.Game.FleetByID(teamster).Flags&engine.FleetRepeatsOrders == 0 {
		t.Error("the orders are not repeated")
	}

	// the blue mark: help, and the menu of the targets
	mark := image.Pt(r.Max.X-6, repeat.Rect.Min.Y+6)
	got := asked(a)
	in.press(t, a, widget.Event{Pos: mark})
	if len(*got) != 1 || (*got)[0].Text != a.Text(393) {
		t.Errorf("explained: %+v", *got)
	}
	in.press(t, a, widget.Event{Pos: mark, Right: true})
	menu := a.Stack.Top().(*widget.Menu)
	if !menu.Items[0].Checked || menu.Items[0].Text != "Stove Top" {
		t.Errorf("the targets are %+v", menu.Items)
	}
	choose(t, a, c.FleetName(colonyShip))
	if w := c.Game.FleetByID(teamster).Waypoints[0]; w.TargetKind() != engine.WaypointFleet || w.TargetID != colonyShip {
		t.Errorf("the target is %+v", w)
	}
	in.press(t, a, widget.Event{Pos: mark, Right: true})
	menu = a.Stack.Top().(*widget.Menu)
	if n := slices.IndexFunc(menu.Items, func(m widget.MenuItem) bool { return m.Checked }); menu.Items[n].Text != c.FleetName(colonyShip) {
		t.Error("checked is", menu.Items[n].Text)
	}
}

// TestSaveOrders does what the acceptance of the task asks for by hand: the orders are read back by the host's side.
func TestSaveOrders(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectPlanet, homePlanet)
	a.Command(CmdProduction)
	available := inWindow[*widget.List](a)[0]
	available.Select(6) // Factory
	for range 10 {
		in.button(t, a, "Add ->")
	}
	expect(t, a, "10")
	in.button(t, a, "OK")
	if q := c.Game.PlanetByID(homePlanet).Queue; len(q) != 1 || q[0].Quantity() != 10 || q[0].Item() != engine.ProdFactory {
		t.Fatal("the queue is", q)
	}
	show(a, engine.ObjectFleet, colonyShip)
	in.button(t, a, "Xfer")
	colonists := inWindow[*giveButton](a)
	for range 25 {
		in.press(t, a, widget.Event{Pos: middle(colonists[slices.IndexFunc(colonists, func(b *giveButton) bool { return b.side == 0 && b.what == engine.CargoColonists })].Rect)})
	}
	in.button(t, a, "OK")
	if got := c.Game.FleetByID(colonyShip).Cargo[engine.CargoColonists]; got != 25 {
		t.Fatal("colonists on board:", got)
	}
	task := inWindow[*widget.DropDown](a)
	task[slices.IndexFunc(task, func(d *widget.DropDown) bool { return slices.Contains(d.Rows, "Colonize") })].Choose(engine.TaskColonize)
	expect(t, a, "Colonize")
	kinds := map[uint8]int{}
	for _, order := range c.Log() {
		kinds[order.Kind]++
	}
	if len(kinds) < 3 {
		t.Errorf("the log has %v", kinds)
	}
}

// TestFleetPicture: the frame of the picture and the place of the pop-up about a design.
func TestFleetPicture(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	show(a, engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
	at := tileOf(t, a, 'A').inside().Min.Add(image.Pt(12-tileMargin, 6))
	var shadows, lights []image.Rectangle
	a.commandPane.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnFill: func(r image.Rectangle, col color.Color) {
		if r.Empty() || !r.In(image.Rectangle{Min: at, Max: at.Add(image.Pt(70, 70))}) {
			return
		}
		switch r = r.Sub(at); col {
		case widget.Shadow:
			shadows = append(shadows, r)
		case widget.Light:
			lights = append(lights, r)
		}
	}})
	if !slices.Equal(shadows, []image.Rectangle{image.Rect(0, 0, 68, 2), image.Rect(0, 0, 2, 68)}) ||
		!slices.Equal(lights, []image.Rectangle{image.Rect(2, 66, 68, 67), image.Rect(66, 2, 67, 66), image.Rect(67, 1, 68, 66)}) {
		t.Errorf("the frame has the dark lines %v and the light ones %v", shadows, lights)
	}

	var place image.Point
	a.explain = func(s subject, at image.Point) { place = at }
	list := tileOf(t, a, 'J').kids[0].(*widget.List)
	in.press(t, a, widget.Event{Pos: list.Rect.Min.Add(image.Pt(40, 5))})
	if want := list.Rect.Min.Add(image.Pt(10, 10)); place != want {
		t.Errorf("the pop-up is at %v, not at %v", place, want)
	}
}
