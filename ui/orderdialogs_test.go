package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// dropDown finds a list by one of its rows.
func dropDown(t *testing.T, a *App, row string) *widget.DropDown {
	t.Helper()
	for _, d := range inWindow[*widget.DropDown](a) {
		if slices.Contains(d.Rows, row) {
			return d
		}
	}
	t.Fatalf("no list with %q", row)
	return nil
}

func TestTaskTile(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, teamster)
	way := func() *engine.Waypoint { return &c.Game.FleetByID(teamster).Waypoints[0] }
	task := dropDown(t, a, "Colonize")
	pane := a.commandPane.(*commandPane)
	r := tileOf(t, a, 'E').inside()

	task.Choose(engine.TaskTransport)
	kinds, amount := dropDown(t, a, "Germanium"), inWindow[*widget.TextField](a)[1] // after that of the zoom
	actions := dropDown(t, a, "Load Optimal")
	if !amount.Disabled || kinds.Index != 0 {
		t.Error("the first line is not that of the fuel without an amount")
	}
	kinds.Choose(3) // Germanium
	actions.Choose(engine.OrderLoadExact)
	expect(t, a, "kT")
	in.press(t, a, widget.Event{Pos: middle(amount.Rect)})
	in.typed(t, a, "120")
	if got := way().Orders[2]; got != engine.OrderLoadExact<<engine.OrderActionShift|120 {
		t.Errorf("the order is %x", got)
	}
	actions.Choose(engine.OrderFillToPercent)
	in.button(t, a, "OK") // message 31
	expect(t, a, "%", "100")
	amount.SetText("")
	in.typed(t, a, "101")
	if amount.Text() != "100" {
		t.Error("the amount is", amount.Text())
	}
	in.button(t, a, "OK") // message 31
	kinds.Choose(0)
	actions.Choose(engine.OrderLoadExact)
	expect(t, a, "mg")

	mark := image.Pt(r.Max.X-8, kinds.Rect.Min.Y+10)
	got := asked(a)
	in.press(t, a, widget.Event{Pos: mark})
	if len(*got) != 1 || (*got)[0].Kind != subjectFixedOrders {
		t.Errorf("explained: %+v", *got)
	}
	in.press(t, a, widget.Event{Pos: mark, Right: true})
	choose(t, a, "WaitLoad")
	if way().Orders[0]>>engine.OrderActionShift != engine.OrderWaitForPercent {
		t.Error("the orders are", way().Orders)
	}

	task.Choose(engine.TaskPatrol)
	expect(t, a, "Intercept", "Automatic")
	dropDown(t, a, " within 100 l.y.").Choose(1)
	if way().PatrolRange() != 1 {
		t.Error("the range is", way().PatrolRange())
	}
	gauge := image.Pt(r.Max.X-3, r.Min.Y+4+2*comboHeight+3+4+5)
	if pane.cursor(gauge) != "265" {
		t.Fatal("no gauge for the warp of a patrol")
	}
	in.press(t, a, widget.Event{Pos: gauge})
	if way().PatrolWarp() != 10 {
		t.Error("the warp of the patrol is", way().PatrolWarp())
	}
	expect(t, a, "Warp 10")
	task.Choose(engine.TaskTransfer)
	expect(t, a, "To: ")
	task.Choose(engine.TaskScrap)
	expect(t, a, "Waypoint Task")
	if slices.Contains(written(a), "To: ") {
		t.Error("the label stays")
	}
	task.Choose(engine.TaskLayMines)
	dropDown(t, a, a.Text(884, 2, 's')).Choose(0)
	if way().Orders[0] != 0 {
		t.Error("the mines are laid for", way().Orders[0])
	}
	if pane.cursor(r.Min) != "" {
		t.Error("the corner has a pointer")
	}

	// the first kind with an order is shown when a transport comes up again
	show(a, engine.ObjectFleet, 5) // Cotton Picker: robots
	dropDown(t, a, "Colonize").Choose(engine.TaskRemoteMining)
	c.Planet.InfoLevel = 7
	home := c.Game.PlanetByID(homePlanet)
	home.Owner = client.None
	expect(t, a, "Mining Rate per Year:", "kT  ")
}

func TestTransportSets(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, teamster)
	dropDown(t, a, "Colonize").Choose(engine.TaskTransport)
	c.SetOrders([5]uint16{engine.OrderLoadExact<<engine.OrderActionShift | 7, 0, 0, 0, engine.OrderLoadDunnage << engine.OrderActionShift})
	mark := tileOf(t, a, 'E').inside()
	menu := func(text string) {
		t.Helper()
		in.press(t, a, widget.Event{Pos: image.Pt(mark.Max.X-8, mark.Min.Y+4+comboHeight+3+10), Right: true})
		choose(t, a, text)
	}
	menu("<Customize>")
	expect(t, a, "Customize Zip Orders", "Empty Custom Slot", "<Unused 1>")
	d := a.Stack.Top().(*widget.Dialog)
	if !button(d, 2071).Disabled || !button(d, 1051).Disabled {
		t.Error("an unused set can be deleted or renamed")
	}
	widget.Find[*widget.Radio](d, 1074).Group.Choose(1)
	in.button(t, a, "Import")
	expect(t, a, "Rename Zip Order", "Custom #1")
	in.typed(t, a, "A & B and much more")
	in.button(t, a, "OK")
	expect(t, a, "A & B and mu", "Load Exactly 7kT")
	in.button(t, a, "Rename")
	in.key(t, a, widget.Event{Key: widget.KeyDelete})
	in.button(t, a, "OK")
	expect(t, a, "Custom #1")
	in.button(t, a, "OK")
	if s, _ := LoadSettings(a.Dir); len(s.Transports) != presets || s.Transports[1].Name != "Custom #1" || s.Transports[1].Orders[0]&engine.OrderAmountMask != 7 {
		t.Errorf("stored: %+v", s.Transports)
	}

	menu("Clear")
	menu("Custom #1")
	if got := c.Game.FleetByID(teamster).Waypoints[0].Orders[0] & engine.OrderAmountMask; got != 7 {
		t.Error("the set loads", got)
	}
	// a set that is deleted comes back with Cancel
	for _, end := range []string{"Cancel", "OK"} {
		menu("<Customize>")
		d = a.Stack.Top().(*widget.Dialog)
		widget.Find[*widget.Radio](d, 1074).Group.Choose(1)
		in.button(t, a, "Delete")
		expect(t, a, "<Unused 2>")
		in.button(t, a, end)
		if gone := a.Settings.Transports[1].Name == ""; gone != (end == "OK") {
			t.Errorf("%s: %+v", end, a.Settings.Transports)
		}
	}
}

func TestProductionDialog(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	a.Command(CmdProduction)
	first := c.ID
	d := a.Stack.Top().(*widget.Dialog)
	available, queue := widget.Find[*widget.List](d, 1046), widget.Find[*widget.List](d, 1047)
	row := func(text string) int {
		t.Helper()
		e := c.EditProduction(c.ID)
		n := slices.IndexFunc(e.Available(), func(i engine.ProdItem) bool { return c.OfferedName(e.Planet, i) == text })
		if n < 0 {
			t.Fatalf("%q is not offered", text)
		}
		return n
	}
	in.button(t, a, "Clear")
	expect(t, a, "      --- Queue is Empty ---")
	in.press(t, a, widget.Event{Pos: middle(buttonOf(t, a, "<- Remove").Rect)})
	available.Select(row("Mines (Auto Build)"))
	add := middle(buttonOf(t, a, "Add ->").Rect)
	in.press(t, a, widget.Event{Pos: add, Shift: true})
	in.press(t, a, widget.Event{Pos: add, Ctrl: true})
	in.press(t, a, widget.Event{Pos: add})
	expect(t, a, "      --- Top of the Queue ---", "Required Minerals:")
	if len(queue.Rows) != 2 || queue.Index != 1 {
		t.Fatal("the queue has", len(queue.Rows), "lines, selected is", queue.Index)
	}
	available.Select(row("Alchemy (Auto Build)"))
	available.OnOpen(available.Index)
	in.button(t, a, "Item Up")
	if queue.Index != 1 {
		t.Error("selected is", queue.Index)
	}
	in.button(t, a, "Item Down")
	queue.OnOpen(2)
	if len(queue.Rows) != 2 {
		t.Error("the queue has", len(queue.Rows), "lines")
	}
	widget.Find[*widget.CheckBox](d, 139).OnChange(true)
	in.button(t, a, "OK")
	p := c.Game.PlanetByID(first)
	if len(p.Queue) != 1 || p.Queue[0].Quantity() != 111 || p.Installations2&engine.PlanetLeftoverResearchOnly == 0 {
		t.Errorf("the queue is %+v: %d of %d", p.Queue, p.Queue[0].Quantity(), p.Queue[0].Item())
	}

	// the neighbour keeps the changes, Cancel does not
	a.Command(CmdProduction)
	in.button(t, a, "Clear")
	in.button(t, a, "Next")
	if c.ID == first || len(p.Queue) != 0 {
		t.Errorf("planet %d after %d, whose queue is %v", c.ID, first, p.Queue)
	}
	in.button(t, a, "Prev")
	if c.ID != first {
		t.Error("the way back leads to", c.ID)
	}
	available = widget.Find[*widget.List](a.Stack.Top(), 1046)
	available.Select(row("Factories (Auto Build)"))
	in.button(t, a, "Add ->")
	in.button(t, a, "Cancel")
	if len(p.Queue) != 0 {
		t.Error("Cancel keeps", p.Queue)
	}

	// the small layout
	a.Settings.Layout = 2
	a.Command(CmdProduction)
	if size := a.Stack.Top().Common().Rect.Size(); size != image.Pt(610, 336) {
		t.Error("the small dialog is", size)
	}
}

func TestProductionTemplates(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	c.Me().ZipProduction = [26]uint8{1, 1, 1, 5 * 64 >> 8 & 0xff} // no more than a start
	five := uint16(5<<6 | 1)
	c.Me().ZipProduction[2], c.Me().ZipProduction[3] = uint8(five), uint8(five>>8)
	a.Command(CmdProduction)
	mark := func() image.Point {
		r := a.Stack.Top().(*widget.Dialog).Body()
		return image.Pt(r.Min.X+12, r.Max.Y-38)
	}
	menu := func(text string) {
		t.Helper()
		in.press(t, a, widget.Event{Pos: mark(), Right: true})
		choose(t, a, text)
	}
	got := asked(a)
	in.press(t, a, widget.Event{Pos: mark()})
	if len(*got) != 1 || (*got)[0].Text != a.Text(207) {
		t.Errorf("explained: %+v", *got)
	}
	in.press(t, a, widget.Event{Pos: mark().Add(image.Pt(0, -30))})
	if len(*got) != 1 {
		t.Error("the whole panel explains")
	}
	in.button(t, a, "Clear")
	menu("<Default>")
	queue := widget.Find[*widget.List](a.Stack.Top(), 1047)
	if len(queue.Rows) != 2 || !widget.Find[*widget.CheckBox](a.Stack.Top(), 139).Checked {
		t.Errorf("the template gives %d lines", len(queue.Rows))
	}
	line := c.TemplateLine(five)

	menu("<Customize>")
	expect(t, a, "Customize Production Templates", "<Default>", line, a.Text(1206))
	radios := widget.Find[*widget.Radio](a.Stack.Top(), 1073).Group
	radios.Choose(2)
	expect(t, a, "<No Auto Build Orders>")
	in.button(t, a, "Import")
	expect(t, a, "Rename Production Template")
	in.typed(t, a, "mine")
	in.button(t, a, "OK")
	expect(t, a, "mine", line)
	radios.Choose(0)
	in.button(t, a, "Import") // the first one is not renamed
	expect(t, a, "Customize Production Templates")
	in.button(t, a, "OK")
	if s, _ := LoadSettings(a.Dir); len(s.Productions) != presets || s.Productions[2].Name != "mine" || !slices.Equal(s.Productions[2].Items, []uint16{five}) {
		t.Errorf("stored: %+v", s.Productions)
	}
	menu("<Customize>")
	widget.Find[*widget.Radio](a.Stack.Top(), 1073).Group.Choose(2)
	in.button(t, a, "Delete")
	in.button(t, a, "Cancel")
	menu("mine")
	if a.Settings.Productions[2].Name != "mine" {
		t.Error("Cancel does not bring the template back")
	}
}

func TestTransferDialog(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, teamster)
	ship := func() *engine.Fleet { return c.Game.FleetByID(teamster) }
	give := func(side, what int, e widget.Event) {
		t.Helper()
		for _, b := range inWindow[*giveButton](a) {
			if b.side == side && b.what == what {
				e.Pos = middle(b.Rect)
				in.press(t, a, e)
				return
			}
		}
		t.Fatal("no such button")
	}
	hold := tileOf(t, a, 'B').inside()
	at := hold.Min.Add(image.Pt(80, 1+line+4+3))
	if a.commandPane.(*commandPane).cursor(at) != "265" {
		t.Error("the cargo gauge has no pointer")
	}
	in.press(t, a, widget.Event{Pos: at})
	expect(t, a, "Cargo Transfer", "Cargo Hold", "427kT", "1150kT")
	give(0, 0, widget.Event{Shift: true})
	give(0, 0, widget.Event{})
	give(1, 0, widget.Event{})
	give(0, 1, widget.Event{Ctrl: true})
	expect(t, a, "10kT", "100kT", "417kT", "110 of 210kT")
	give(0, 2, widget.Event{Shift: true, Ctrl: true}) // what there is room for
	expect(t, a, "210 of 210kT")

	x := inWindow[*area](a)[0].Rect // the panel of the dialog
	mark := image.Pt(x.Min.X+x.Dx()/2-10-line, 0)
	gauge := image.Pt(x.Min.X+6+sideMargin+valuesStart, x.Min.Y+4+19+3*rowHeight-rowHeight+3)
	in.pull(t, a, image.Pt(mark.X-6, gauge.Y), gauge) // the ironium back
	expect(t, a, "0kT")
	in.press(t, a, widget.Event{Pos: x.Max.Sub(image.Pt(5, 60))}) // nothing there
	in.button(t, a, "OK")
	if got := ship().Cargo; got[0] != 0 || got[1] != 100 || got[2] == 0 {
		t.Error("the cargo is", got)
	}
	in.button(t, a, "Xfer")
	give(1, 1, widget.Event{Ctrl: true})
	in.button(t, a, "Cancel")
	if ship().Cargo[1] != 100 {
		t.Error("Cancel moves cargo")
	}

	// in space
	c.Game.FleetByID(teamster).PlanetID = client.None
	c.Game.FleetByID(teamster).X += 3
	show(a, engine.ObjectFleet, teamster)
	expect(t, a, "In Deep Space")
	in.button(t, a, "Jettison")
	expect(t, a, "Deep Space")
	give(1, 1, widget.Event{Shift: true})
	in.button(t, a, "OK")
	if ship().Cargo[1] != 90 {
		t.Error("the cargo is", ship().Cargo)
	}

	// a packet has the minerals only, and stands in the list of the fleets
	c.Game.MapObjects = append(c.Game.MapObjects, &engine.MapObject{IDKind: engine.KindPacket<<13 | 1, X: c.Fleet.X, Y: c.Fleet.Y})
	packet := c.Game.MapObjects[len(c.Game.MapObjects)-1]
	if packet.Kind() != engine.KindPacket {
		t.Fatal("not a packet")
	}
	*packet.PacketSize() = 10
	a.Refresh()
	if !buttonOf(t, a, "Jettison").Disabled || a.commandPane.(*commandPane).cursor(at) != "" {
		t.Error("cargo can be thrown away at a packet")
	}
	expect(t, a, "0 of 100kT")
	in.button(t, a, "Cargo")
	expect(t, a, "Packet Shell")
	if n := len(inWindow[*giveButton](a)); n != 6 {
		t.Error(n, "buttons for a packet")
	}
	give(1, 1, widget.Event{Shift: true})
	in.button(t, a, "OK")
	if packet.Mineral(1) != 10 {
		t.Error("the packet has", packet.Mineral(1))
	}
}

func TestForeignFleet(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	other := c.Game.FleetByID(5)
	other.Owner, other.Cargo = 1, [4]uint32{33, 0, 0, 0}
	show(a, engine.ObjectFleet, teamster)
	dropDown(t, a, c.FleetName(5)).Choose(1)
	if !buttonOf(t, a, "Cargo").Disabled {
		in.button(t, a, "Cargo")
	}
	expect(t, a, "Cargo Transfer", "33kT", a.Text(876, other.Fuel))
	in.button(t, a, "Cancel")
	other.Version = 1
	expect(t, a, "Other Fleets Here")
}

func TestFuelGauge(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, colonyShip)
	c.Fleet.Fuel = 50
	c.SetFleet(&c.Fleet)
	a.Refresh()
	r := tileOf(t, a, 'I').inside() // the Teamster: 450 of 450mg
	y := r.Min.Y + 2 + comboHeight + 3 + 5
	in.pull(t, a, image.Pt(r.Max.X-3, y), image.Pt(r.Min.X+60, y))
	if here, there := c.Game.FleetByID(colonyShip).Fuel, c.Game.FleetByID(teamster).Fuel; here != 200 || there != 300 {
		t.Error("the fuel is", here, "and", there)
	}
	in.press(t, a, widget.Event{Pos: image.Pt(r.Max.X-20, y+line+4)}) // the cargo gauge
	expect(t, a, "Cargo Transfer")
	in.button(t, a, "Cancel")
	in.press(t, a, widget.Event{Pos: image.Pt(r.Max.X-20, y), Right: true})
	in.press(t, a, widget.Event{Pos: r.Min.Add(image.Pt(3, 0))})
	if a.commandPane.(*commandPane).pulled != nil {
		t.Error("the fuel still moves")
	}
}

func TestShipDialogs(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	fleet := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool {
		c.Show(engine.ObjectFleet, f.ID)
		return f.Owner == c.Player && c.ID == f.ID && c.CanSplit() && len(c.MergeChoice()) > 2
	})
	id := c.Game.Fleets[fleet].ID
	show(a, engine.ObjectFleet, id)
	fleets, ships := len(c.Game.Fleets), c.Fleet.ShipCount

	in.button(t, a, "Split")
	expect(t, a, "Ship Transfer")
	in.button(t, a, "Cancel")
	if len(c.Game.Fleets) != fleets {
		t.Fatal("Cancel leaves a fleet")
	}
	in.button(t, a, "Split")
	for _, b := range inWindow[*giveButton](a) {
		if b.side == 1 && !b.Disabled {
			in.press(t, a, widget.Event{Pos: middle(b.Rect)})
			break
		}
	}
	in.button(t, a, "OK")
	if len(c.Game.Fleets) != fleets+1 || c.Fleet.ShipCount == ships {
		t.Fatal("nothing is split off")
	}

	// merge it again
	show(a, engine.ObjectFleet, id)
	buttonOf(t, a, "Merge") // that of the composition comes first or second
	a.mergeFleets()
	expect(t, a, "Merge Fleets", c.FleetName(id))
	list := widget.Find[*widget.List](a.Stack.Top(), 81)
	in.button(t, a, "Select All")
	in.button(t, a, "Unselect All")
	choice := c.MergeChoice()
	for n, f := range choice {
		if f == id || f == c.Game.Fleets[slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return !slices.Contains(choice, f.ID) || f.ID != id })].ID {
			list.Select(n)
		}
	}
	list.Select(-1)
	in.button(t, a, "Cancel")
	a.mergeFleets()
	in.button(t, a, "Select All")
	in.button(t, a, "OK")
	if got := len(c.MergeChoice()); got >= len(choice) {
		t.Error(got, "fleets are left of", len(choice))
	}

	// split all
	show(a, engine.ObjectFleet, id)
	if !buttonOf(t, a, "Split All").Disabled {
		before := len(c.Game.Fleets)
		in.button(t, a, "Split All")
		if len(c.Game.Fleets) <= before {
			t.Error("the fleet is not split")
		}
	}
}

func TestRenameFleet(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, teamster)
	in.button(t, a, "Rename")
	expect(t, a, "Rename Fleet", "Teamster #4")
	in.typed(t, a, "Größe☺")
	in.button(t, a, "OK")
	if got := c.Game.FleetByID(teamster).Name; got != "Gr\xf6\xdfe" || c.FleetName(teamster) != "Größe" {
		t.Errorf("the name is %q, shown as %q", got, c.FleetName(teamster))
	}
	a.Command(CmdRename)
	in.typed(t, a, "WWWWWWWWWWWWWWWWWWWWWWWWWWWWWWW")
	in.button(t, a, "OK")
	if w := (widget.Style{}).Width(c.FleetName(teamster)); w > 160 || w < 140 {
		t.Error("the name is", w, "pixels wide")
	}
	a.Command(CmdRename)
	in.typed(t, a, "x")
	in.button(t, a, "Cancel")
	if c.FleetName(teamster) == "x" {
		t.Error("Cancel renames")
	}
	a.transfer(nil) // nothing happens
	a.done(errTest)
	expect(t, a, errTest.Error())
}

const errTest = testError("went wrong")

type testError string

func (e testError) Error() string { return string(e) }

func TestFleetTileMarks(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	// a damaged ship with a cloak, more fleets here, one of them on its way
	for _, f := range c.Game.Fleets {
		if f.Owner != c.Player || f.PlanetID == client.None {
			continue
		}
		c.Show(engine.ObjectFleet, f.ID)
		if len(c.MergeChoice()) > 2 {
			break
		}
	}
	id := c.ID
	slot := slices.IndexFunc(c.Fleet.ShipCount[:], func(n uint16) bool { return n > 0 })
	c.Fleet.Damage[slot] = 100<<7 | 100
	c.SetFleet(&c.Fleet)
	show(a, engine.ObjectFleet, id)
	written(a)
	a.Game.AddWaypoint(a.Game.Game.Positions[20])
	a.mergeFleets()
	if rows := widget.Find[*widget.List](a.Stack.Top(), 81).Rows; !slices.Contains(rows, c.FleetName(id)+" *") {
		t.Error("no fleet has a star:", rows)
	}
	in.button(t, a, "Cancel")

	others := inWindow[*widget.Button](a)
	merges := slices.DeleteFunc(others, func(b *widget.Button) bool { return b.Text != buttonOf(t, a, "Merge").Text || b.Disabled })
	if len(merges) == 0 {
		t.Fatal("no Merge button")
	}
	in.press(t, a, widget.Event{Pos: middle(merges[len(merges)-1].Rect)})
	expect(t, a, "Cancel")
	in.button(t, a, "Cancel")
}

func TestQueueDoubleClick(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	list := tileOf(t, a, 'G').kids[0].(*widget.List)
	if len(list.Rows) == 0 {
		t.Fatal("the queue is empty")
	}
	*in = events{{Kind: widget.PointerDown, Pos: list.Rect.Min.Add(image.Pt(20, 5)), Clicks: 2}, {Kind: widget.PointerUp, Pos: list.Rect.Min.Add(image.Pt(20, 5))}}
	update(t, a)
	onlyWindow(t, a) // nothing opens
	in.button(t, a, "Change")
	expect(t, a, "Add ->")
}

func TestCloakOfAll(t *testing.T) {
	a, _ := openGame(t, "trait_ss/year_0", 1) // whose ships are all cloaked
	for _, f := range a.Game.Game.Fleets {
		if f.Owner == a.Game.Player {
			show(a, engine.ObjectFleet, f.ID)
			expect(t, a, "Percent Cloaked", fmt.Sprint(a.Game.Game.FleetCloakPercent(f), "%"))
			return
		}
	}
	t.Fatal("no fleet")
}

func TestSmallLayout(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	a.Settings.Layout = 2
	pane := a.commandPane.(*commandPane)
	pane.layout(pane.Rect)
	show(a, engine.ObjectFleet, teamster)
	a.Game.AddWaypoint(a.Game.Game.Positions[20])
	expect(t, a, "Teamster #4", "Est. Range", "Warp Factor")
	if texts := written(a); slices.Contains(texts, "Percent Cloaked") {
		t.Error("the small tile shows too much")
	}
	show(a, engine.ObjectPlanet, homePlanet)
	expect(t, a, "Stove Top", "Unlimited")
}

func TestEnterInAmountStays(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	pane := a.messagePane.(*messagePane)
	for n := range c.Messages { // one that leads somewhere else
		c.Message = n
		a.Refresh()
		written(a)
		if kind, _ := c.Goto(); kind == client.GotoPlanet && !pane.goOn.Disabled {
			break
		}
	}
	if pane.goOn.Disabled {
		t.Fatal("no message with a target")
	}
	show(a, engine.ObjectFleet, teamster)
	dropDown(t, a, "Colonize").Choose(engine.TaskTransport)
	kinds, amount := dropDown(t, a, "Germanium"), inWindow[*widget.TextField](a)[1]
	actions := dropDown(t, a, "Load Optimal")
	kinds.Choose(3)
	actions.Choose(engine.OrderSetAmount)
	written(a)
	in.press(t, a, widget.Event{Pos: middle(amount.Rect)})
	amount.SetText("")
	in.typed(t, a, "50")
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	if got := c.Game.FleetByID(teamster).Waypoints[0].Orders[2]; got != engine.OrderSetAmount<<engine.OrderActionShift|50 {
		t.Errorf("the order is %x", got)
	}
	if c.Kind != engine.ObjectFleet || c.ID != teamster {
		t.Error("Enter in the field goes to the target of the message:", c.Kind, c.ID)
	}
	a.Stack.SetFocus(nil)
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	if c.Kind == engine.ObjectFleet && c.ID == teamster && len(a.Stack.Layers()) == 1 {
		t.Error("Enter does not go to the target")
	}
}

func TestMergeByKeys(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	fleet := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool {
		c.Show(engine.ObjectFleet, f.ID)
		return f.Owner == c.Player && c.ID == f.ID && len(c.MergeChoice()) >= 4
	})
	if fleet < 0 {
		t.Fatal("no four fleets")
	}
	choice := slices.Clone(c.MergeChoice())
	show(a, engine.ObjectFleet, choice[0])
	orders := len(c.Log())
	a.mergeFleets()
	list := widget.Find[*widget.List](a.Stack.Top(), 81)
	a.Stack.SetFocus(list)
	written(a) // with the mark
	press := func(k widget.Key) { in.key(t, a, widget.Event{Key: k}) }
	press(widget.KeyDownArrow)
	press(widget.KeySpace)
	press(widget.KeySpace) // off again, and the mark stays
	press(widget.KeyDownArrow)
	press(widget.KeySpace)
	press(widget.KeyEnter)
	left := c.MergeChoice()
	if len(a.Stack.Layers()) != 1 || len(c.Log()) == orders || len(left) != len(choice)-1 || slices.Contains(left, choice[2]) || !slices.Contains(left, choice[1]) {
		t.Errorf("of %v there are %v", choice, left)
	}
}

func TestEnterInCargoDialog(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	show(a, engine.ObjectFleet, teamster)
	in.press(t, a, widget.Event{Pos: tileOf(t, a, 'B').inside().Min.Add(image.Pt(80, 1+line+4+3))})
	for _, b := range inWindow[*giveButton](a) {
		if b.side == 0 && b.what == 0 {
			in.press(t, a, widget.Event{Pos: middle(b.Rect)})
		}
	}
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	if got := c.Game.FleetByID(teamster).Cargo[0]; got != 1 || len(a.Stack.Layers()) != 1 {
		t.Errorf("%d kT, %d windows", got, len(a.Stack.Layers()))
	}
}
