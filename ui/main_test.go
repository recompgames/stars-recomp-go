package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// openGame starts the program with the turn of a player from the golden games
// in a window of 1000 by 720.
func openGame(t *testing.T, folder string, player int) (*App, *events) {
	t.Helper()
	exe := readExe(t)
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	a, in := newTestApp(t)
	if err := a.ImportProgram(exe); err != nil {
		t.Fatal(err)
	}
	a.Stack.Resize(image.Pt(1000, 720))
	update(t, a)
	read := func(ending string) []byte {
		data, err := os.ReadFile(filepath.Join(root, "tests", "golden", folder, "GOLD."+ending))
		if err != nil && ending[0] != 'H' {
			t.Fatal(err)
		}
		return data
	}
	c, _, err := client.Open(client.Files{Universe: read("XY"), Turn: read(fmt.Sprint("M", player)), History: read(fmt.Sprint("H", player))}, files.NewTables(a.Assets.Data))
	if err != nil {
		t.Fatal(err)
	}
	c.Extras.Years = 1                                 // without the note about the years
	c.Game.Header.Flags80 &^= engine.GameTutorial      // and without the tutorial, which some of the games are
	a.files.folder, a.files.base = t.TempDir(), "GOLD" // for what the commands write
	a.ShowGame(c, "GOLD.M1")
	return a, in
}

// written draws the window and lists the texts in it.
func written(a *App) []string {
	var out []string
	size := a.Stack.Size
	a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(size.X, size.Y), Scale: 1, OnText: func(_ image.Point, s string) { out = append(out, s) }})
	return out
}

func expect(t *testing.T, a *App, want ...string) {
	t.Helper()
	got := written(a)
	for _, s := range want {
		if !slices.Contains(got, s) {
			t.Errorf("%q is not written in %q", s, got)
		}
	}
}

func (e *events) press(t *testing.T, a *App, down widget.Event) {
	t.Helper()
	down.Kind, down.Clicks = widget.PointerDown, 1
	*e = append(*e, widget.Event{Kind: widget.PointerMove, Pos: down.Pos, Shift: down.Shift, Ctrl: down.Ctrl}, down,
		widget.Event{Kind: widget.PointerUp, Pos: down.Pos, Right: down.Right, Shift: down.Shift, Ctrl: down.Ctrl})
	update(t, a)
}

func (e *events) typed(t *testing.T, a *App, text string) {
	t.Helper()
	for _, r := range text {
		*e = append(*e, widget.Event{Kind: widget.Char, Rune: r})
	}
	update(t, a)
}

func (e *events) key(t *testing.T, a *App, down widget.Event) {
	t.Helper()
	down.Kind = widget.KeyDown
	*e = append(*e, down)
	update(t, a)
}

// choose takes a line of the open menu.
func choose(t *testing.T, a *App, text string) {
	t.Helper()
	menu, ok := a.Stack.Top().(*widget.Menu)
	if !ok {
		t.Fatalf("no menu but %T", a.Stack.Top())
	}
	for _, item := range menu.Items {
		if strings.ReplaceAll(item.Text, "&&", "&") == text {
			a.Stack.Close(menu)
			item.Action()
			return
		}
	}
	t.Fatalf("no %q in %+v", text, menu.Items)
}

func place(c *client.Client, p engine.Point, kinds uint16) { c.SelectPlace(c.Nearest(p, kinds), false) }

func selectNothing(c *client.Client) {
	const none = client.None
	c.Selection = client.Selection{ID: none, Waypoint: none, Place: client.Hit{Planet: none, Fleet: none, Waypoint: none, Object: none}}
}

func TestArrange(t *testing.T) {
	overlap := func(p places) bool {
		all := []image.Rectangle{p.toolbar, p.scanner, p.command, p.message, p.info}
		for n, r := range all {
			for _, other := range all[n+1:] {
				if r.Overlaps(other) {
					return true
				}
			}
		}
		return false
	}
	for _, large := range []bool{false, true} {
		for _, size := range []image.Point{{520, 380}, {640, 480}, {1000, 720}, {1900, 1000}} {
			for _, start := range [][3]int{{396, 110, 192}, {10, 10, 10}, {2000, 2000, 2000}, {300, 20, 900}, {300, 900, 20}} {
				d := start
				p := arrange(size, large, true, &d)
				if overlap(p) || p.command.Dy() < 50 && size.Y > 400 || p.info.Dy() < 0 || p.x < leastLeft {
					t.Errorf("large %v, %v, %v: %+v", large, size, start, p)
				}
				again := d
				if arrange(size, large, true, &again); again != d && !large {
					t.Errorf("large %v, %v: %v is corrected again to %v", large, size, d, again)
				}
			}
		}
	}
	d := [3]int{396, 110, 192}
	if p := arrange(image.Pt(1000, 720), false, false, &d); !p.toolbar.Empty() || p.scanner.Min != image.Pt(404, 20) || p.info != image.Rect(404, 528, 1000, 720) || p.message != image.Rect(0, 610, 396, 720) {
		t.Errorf("medium: %+v", p)
	}
}

func TestDividers(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	drag := func(from, to image.Point) {
		*in = append(*in, widget.Event{Kind: widget.PointerDown, Pos: from, Clicks: 1}, widget.Event{Kind: widget.PointerMove, Pos: to}, widget.Event{Kind: widget.PointerUp, Pos: to})
		update(t, a)
	}
	m := a.main()
	p := m.places
	if m.cursor(image.Pt(p.x+3, 300)) != "258" || m.cursor(image.Pt(100, p.y1+menuHeight+3)) != "260" || m.cursor(image.Pt(p.x+3, p.y1+menuHeight+3)) != "263" {
		t.Error("the dividers have no pointers")
	}
	if m.cursor(image.Pt(100, 100)) != "" {
		t.Error("the pane of commands changes the pointer")
	}
	drag(image.Pt(p.x+3, 300), image.Pt(p.x-47, 300))
	drag(image.Pt(100, p.y1+menuHeight+3), image.Pt(100, p.y1+menuHeight-17))
	drag(image.Pt(700, p.y2+menuHeight+3), image.Pt(700, p.y2+menuHeight-27))
	if got := a.Settings.Dividers[1]; got != [3]int{346, 130, 222} {
		t.Errorf("medium: %v", got)
	}
	a.Command(CmdLayoutLarge)
	p = m.places
	drag(image.Pt(100, p.y1+menuHeight+3), image.Pt(100, p.y1+menuHeight-17))
	drag(image.Pt(100, p.y2+menuHeight+3), image.Pt(100, p.y2+menuHeight-7))
	if got := a.Settings.Dividers[0]; got != [3]int{396, 120, 202} {
		t.Errorf("large: %v", got)
	}
	// each line keeps its distance from the other
	drag(image.Pt(100, m.places.y1+menuHeight+3), image.Pt(100, 0))
	if m.places.y1 != 50 {
		t.Errorf("the upper line is at %d", m.places.y1)
	}
	drag(image.Pt(100, 200), image.Pt(100, 300))
	if m.places.y1 != 50 {
		t.Error("a line moves without being held")
	}
	stored, err := LoadSettings(a.Dir)
	if err != nil || stored.Dividers != a.Settings.Dividers || stored.Layout != 0 {
		t.Errorf("stored %+v, %v", stored, err)
	}
}

func TestMenus(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	c := a.Game
	a.Settings.RecentFiles = []string{filepath.Join("x", "A&B.m1")}
	menus := a.menus()
	if len(menus) != 6 || menus[0].Text != "&File" {
		t.Fatalf("%d menus", len(menus))
	}
	var find func(items []widget.MenuItem, text string) *widget.MenuItem
	find = func(items []widget.MenuItem, text string) *widget.MenuItem {
		for n := range items {
			if strings.HasPrefix(strings.ReplaceAll(items[n].Text, "&", ""), text) {
				return &items[n]
			}
			if found := find(items[n].Items, text); found != nil {
				return found
			}
		}
		return nil
	}
	if item := find(menus, "1 AB.m1"); item == nil || item.Text != "&1 A&&B.m1" {
		t.Error("the last file is not in the menu")
	}
	exit, toolbar := find(menus, "Exit"), find(menus, "Toolbar")
	if exit == nil || exit.Disabled || toolbar == nil || !toolbar.Checked {
		t.Fatal("exit or toolbar", exit, toolbar)
	}
	toolbar.Action()
	if a.Settings.Toolbar || !a.main().toolbar.Hidden || a.main().scanner.Rect.Min.Y != menuHeight {
		t.Error("the toolbar is still there")
	}
	a.Command(CmdPlayerColors)
	if a.Command(Command(1)); !a.Settings.PlayerColors || a.CanDo(Command(1)) {
		t.Error("an unknown command can be done")
	}
	a.Command(CmdZoom25 + 8)
	if a.Settings.ScanZoom != client.Zoom400 || c.Zoom != client.Zoom400 {
		t.Error("zoom", c.Zoom)
	}
	a.ShowGame(nil, "")
	if a.CanDo(CmdFind) || !a.CanDo(CmdExit) || a.severalPlayers() {
		t.Error("the menu without a game")
	}
	a.main().setZoom(client.Zoom100)
	if _, ok := a.Stack.Top().(*widget.Dialog); !ok {
		t.Error("no message about the missing game")
	}
	a.Command(CmdExit)
	if a.Update() != ebiten.Termination {
		t.Error("the program goes on")
	}
}

func TestSelectionIsRemembered(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	c := a.Game
	fleet := c.Game.Fleets[1].ID
	home := c.Me().HomePlanetID
	if c.Kind != engine.ObjectPlanet || c.ID != home {
		t.Fatal("the home planet is not selected first")
	}
	for _, want := range []struct{ kind, id uint16 }{{engine.ObjectFleet, fleet}, {engine.ObjectPlanet, home}} {
		c.Show(want.kind, want.id)
		a.rememberSelection()
		selectNothing(c)
		a.ShowGame(c, "x")
		if c.Kind != want.kind || c.ID != want.id {
			t.Errorf("%+v is not selected but %d %d", want, c.Kind, c.ID)
		}
	}
	for _, text := range []string{"", "PC1", "PB900", "SB900", "EB0"} {
		a.Settings.Selection = text
		if a.restoreSelection() {
			t.Errorf("%q is found", text)
		}
	}
	a.Settings.GameID++
	if a.restoreSelection() {
		t.Error("the selection of another game is used")
	}
	selectNothing(c)
	if a.rememberSelection(); a.Settings.Selection != "" {
		t.Error("space is remembered as", a.Settings.Selection)
	}
}

func TestKeys(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c, m := a.Game, a.main()
	in.typed(t, a, "3")
	if m.scanner.mode() != 2 {
		t.Error("view", m.scanner.mode())
	}
	mode := a.Settings.ScanMode
	in.typed(t, a, "790)")
	if a.Settings.ScanMode^mode != viewRanges|viewPaths|viewNames|viewShipCounts {
		t.Errorf("overlays %x", a.Settings.ScanMode^mode)
	}
	in.typed(t, a, "8")
	choose(t, a, a.Text(1264))
	if m.scanner.has(viewMinefields) {
		t.Error("the minefields are still shown")
	}
	in.typed(t, a, "v")
	if m.scanner.flashes == 0 {
		t.Error("no flash")
	}
	zoom := c.Zoom
	in.key(t, a, widget.Event{Key: widget.KeyPlus})
	in.key(t, a, widget.Event{Key: widget.KeyPlus})
	in.key(t, a, widget.Event{Key: widget.KeyMinus})
	if c.Zoom != zoom+1 {
		t.Error("zoom", c.Zoom)
	}
	selectNothing(c)
	in.typed(t, a, "f")
	if !c.HasPlanet() || c.ID != c.Me().HomePlanetID {
		t.Error("f does not lead to the first planet")
	}
	in.typed(t, a, "nN")
	if c.ID != c.Me().HomePlanetID {
		t.Error("n leaves the only planet")
	}
	own := a.order(engine.ObjectFleet)
	c.Show(engine.ObjectFleet, own[0])
	in.typed(t, a, "n")
	if c.ID != own[1] {
		t.Error("n leads to", c.ID)
	}
	in.typed(t, a, "pp")
	if c.ID != own[len(own)-1] {
		t.Error("p leads to", c.ID)
	}
	own = a.byNumber(engine.ObjectFleet)
	c.Show(engine.ObjectFleet, own[len(own)-1])
	c.AddWaypoint(engine.Point{X: c.At.X + 60, Y: c.At.Y})
	warp := c.Fleet.Waypoints[1].Warp()
	in.typed(t, a, ",")
	if got := c.Fleet.Waypoints[1].Warp(); got != warp-1 {
		t.Error("warp", got)
	}
	in.typed(t, a, ".")
	if got := c.Fleet.Waypoints[1].Warp(); got != warp {
		t.Error("warp", got)
	}
	in.key(t, a, widget.Event{Key: widget.KeyDelete})
	if len(c.Fleet.Waypoints) != 1 {
		t.Error("the waypoint is still there")
	}
	selectNothing(c)
	a.order = func(uint16) []uint16 { return nil }
	in.typed(t, a, "n")
	if c.Kind != 0 {
		t.Error("n leads from space to", c.ID)
	}

	var done []Command
	for _, cmd := range []Command{CmdNextReport, CmdGenerate10, CmdGenerate100, CmdGenerate1000, CmdResearch, CmdProduction, CmdRename} {
		a.handle(cmd, handler{run: func() { done = append(done, cmd) }})
	}
	for _, e := range []widget.Event{{Key: widget.KeyF1 + 2}, {Key: widget.KeyF1 + 11}, {Key: widget.KeyF1 + 11, Ctrl: true}, {Key: widget.KeyF1 + 11, Shift: true}, {Key: widget.KeyF1 + 4}} {
		in.key(t, a, e)
	}
	in.typed(t, a, "qr")
	if want := []Command{CmdNextReport, CmdGenerate10, CmdGenerate100, CmdGenerate1000, CmdResearch, CmdProduction, CmdRename}; !slices.Equal(done, want) {
		t.Errorf("commands %v", done)
	}

	// what is left goes to the pane of messages
	pane := &keyPane{emptyPane: newEmptyPane()}
	a.messagePane = pane
	in.key(t, a, widget.Event{Key: widget.KeyDownArrow})
	in.typed(t, a, "x")
	in.key(t, a, widget.Event{Key: widget.KeyDownArrow, Ctrl: true})
	in.key(t, a, widget.Event{Key: widget.KeyDownArrow, Alt: true})
	a.Stack.ClosePopups() // the arrows went on to the menu
	a.Stack.SetFocus(nil)
	if pane.keys != 1 || pane.runes != "x" {
		t.Errorf("the pane got %d keys and %q", pane.keys, pane.runes)
	}
	c.Game.PlanetByID(c.Me().HomePlanetID).Owner = client.None
	in.typed(t, a, "f")
	if !c.HasFleet() {
		t.Error("f does not lead to a fleet")
	}
	c.Game.Fleets = nil
	selectNothing(c)
	a.main().firstOwn()
	if c.Kind != 0 {
		t.Error("something is found in an empty game")
	}
}

type keyPane struct {
	*emptyPane
	keys  int
	runes string
}

func (p *keyPane) key(widget.Event) bool { p.keys++; return true }
func (p *keyPane) typed(r rune) bool     { p.runes += string(r); return true }

func TestFindDialog(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	fleet := c.Game.Fleets[1]
	a.Command(CmdFind)
	d := a.Stack.Top().(*widget.Dialog)
	in.typed(t, a, "nothing")
	d.Default.Click()
	message, ok := a.Stack.Top().(*widget.Dialog)
	if !ok || message == d {
		t.Fatal("no message")
	}
	message.Default.Click()
	if a.Stack.Top() != widget.Widget(d) {
		t.Fatal("the dialog is gone")
	}
	widget.Find[*widget.TextField](d, 268).SetText(c.FleetName(fleet.ID))
	d.Default.Click()
	if a.Stack.Top() != widget.Widget(a.main()) || c.Game.Fleets[c.Place.Fleet] != fleet || a.main().scanner.flashes == 0 {
		t.Error("the fleet is not found")
	}
	a.Command(CmdFind)
	a.Stack.Top().(*widget.Dialog).Cancel.Click()
	if a.Stack.Top() != widget.Widget(a.main()) {
		t.Error("the dialog is still open")
	}
}

func TestSayAndAsk(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	a.Game.Notify(520)
	expect(t, a, a.Text(520))
	a.Stack.Top().(*widget.Dialog).Default.Click()
	yes := 0
	for _, button := range []string{"Yes", "No"} {
		a.Ask(97, func() { yes++ })
		widget.Walk(a.Stack.Top(), func(w widget.Widget) {
			if b, ok := w.(*widget.Button); ok && b.Text == button {
				b.Click()
			}
		})
	}
	if yes != 1 {
		t.Errorf("%d times yes", yes)
	}
}

func TestToolbar(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	b := a.main().toolbar
	middle := func(which tool) image.Point { r := b.place(which); return r.Min.Add(r.Size().Div(2)) }
	press := func(which tool) { in.press(t, a, widget.Event{Pos: middle(which)}) }
	// the places of the original: a button is 29 wide, a gap 6
	for which, x := range map[tool]int{0: 4, 5: 149, toolAdd: 184, toolRanges: 219, toolPercent: 250, toolMinefields: 316, toolPaths: 351, toolNames: 386, toolShipCounts: 415,
		toolIdle: 450, toolDesigns: 485, toolDesignMenu: 514, toolClasses: 531, toolClassMenu: 560, toolZoom: 577} {
		if got := b.place(which).Min.X; got != x || b.at(middle(which)) != which {
			t.Errorf("tool %d is at %d, not %d", which, got, x)
		}
	}
	press(3)
	if a.main().scanner.mode() != 3 || !b.isOn(3) || b.isOn(0) {
		t.Error("the view is", a.main().scanner.mode())
	}
	press(3)
	press(toolIdle)
	if a.main().scanner.mode() != 3 || !b.isOn(toolIdle) || !b.isOn(toolMinefields) {
		t.Error("idle or minefields are not on")
	}
	in.press(t, a, widget.Event{Pos: middle(toolIdle), Right: true})
	// released beside the button
	*in = events{{Kind: widget.PointerDown, Pos: middle(toolIdle)}, {Kind: widget.PointerMove, Pos: middle(toolIdle)}, {Kind: widget.PointerMove, Pos: image.Pt(5, 300)}}
	update(t, a)
	written(a)
	*in = events{{Kind: widget.PointerUp, Pos: image.Pt(5, 300)}}
	update(t, a)
	if !b.isOn(toolIdle) {
		t.Error("the button has worked")
	}

	press(toolMinefields)
	choose(t, a, a.Text(1265))
	if a.Settings.ScanMines != 14 || b.isOn(toolMinefields) || !a.main().scanner.has(viewMinefields) {
		t.Error("minefields", a.Settings.ScanMines)
	}
	press(toolMinefields)
	choose(t, a, a.Text(1264))
	press(toolMinefields)
	choose(t, a, a.Text(1266))
	if a.Settings.ScanMines != 2 || !a.main().scanner.has(viewMinefields) {
		t.Error("minefields", a.Settings.ScanMines)
	}

	design := client.Text(a.Game.Game.ShipDesigns[a.Game.Player][0].Name[:])
	for _, step := range []struct {
		text string
		want uint32
		on   bool
	}{{a.Text(1262), 0, false}, {design, 1, true}, {a.Text(1261), 0xfffe, true}, {a.Text(1260), 0xffff, true}} {
		press(toolDesignMenu)
		choose(t, a, step.text)
		if a.Settings.ScanFilter != step.want || b.isOn(toolDesigns) != step.on {
			t.Errorf("after %q the filter is %x, %v", step.text, a.Settings.ScanFilter, b.isOn(toolDesigns))
		}
	}
	press(toolClassMenu)
	choose(t, a, a.Text(1261))
	press(toolClassMenu)
	choose(t, a, a.Text(379))
	if a.Settings.ScanEnemyFilter != 0xfb || !b.isOn(toolClasses) {
		t.Errorf("classes %x", a.Settings.ScanEnemyFilter)
	}
	press(toolZoom)
	choose(t, a, "50%")
	if a.Game.Zoom != client.Zoom50 {
		t.Error("zoom", a.Game.Zoom)
	}

	a.Settings.ScanMode &^= viewRanges
	for text, want := range map[string]int{"70%": 70, "1": 3, "x": 3, "500": 100, "40": 40} {
		a.Settings.ScanRadar = 99
		b.percent.SetText(text)
		a.Stack.SetFocus(b.percent)
		in.key(t, a, widget.Event{Key: widget.KeyEnter})
		if a.Settings.ScanRadar != want || !b.isOn(toolRanges) || a.Stack.Focused() != nil {
			t.Errorf("%q gives %d", text, a.Settings.ScanRadar)
		}
	}
	b.list.Click()
	choose(t, a, "30%")
	if a.Settings.ScanRadar != 30 || b.percent.Text() != "30%" {
		t.Error("the list gives", a.Settings.ScanRadar)
	}
}

func TestToolbarTip(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	b := a.main().toolbar
	tip := func() string {
		out := ""
		size := a.Stack.Size
		b.drawTip(&widget.Canvas{Image: ebiten.NewImage(size.X, size.Y), Scale: 1, OnText: func(_ image.Point, s string) { out += s }})
		return out
	}
	for which, want := range map[tool]int{1: 359, toolPercent: 376} {
		*in = events{{Kind: widget.PointerMove, Pos: b.place(which).Min.Add(image.Pt(2, 6))}}
		update(t, a)
		if tip() != "" {
			t.Error("the tip comes at once")
		}
		for range 50 {
			update(t, a)
		}
		if tip() != a.Text(want) {
			t.Errorf("tip %q, not %q", tip(), a.Text(want))
		}
	}
	for range 700 {
		update(t, a)
	}
	if tip() != "" {
		t.Error("the tip stays")
	}
	*in = events{{Kind: widget.PointerMove, Pos: b.place(1).Min, Touch: true}}
	update(t, a)
	if b.tip != toolNone {
		t.Error("a finger gets a tip")
	}
}
