package ui

import (
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestLayoutChoice(t *testing.T) {
	for _, c := range []struct {
		width, height float64
		touch, mouse  bool
		want          layout
	}{
		{360, 800, true, false, layoutPhone},
		{1280, 800, false, true, layoutDesktop},
		{1920, 1080, false, false, layoutTV},
		{1280, 800, true, true, layoutDesktop}, // a tablet with a mouse
		{360, 800, true, true, layoutPhone},
		{800, 1280, true, false, layoutPhone},
	} {
		if got := chooseLayout(c.width, c.height, c.touch, c.mouse); got != c.want {
			t.Errorf("%v gives %v", c, got)
		}
	}
}

// compactApp is a game on a phone of 360 by 800 or a television of 960 by 540 device-independent pixels.
func compactApp(t *testing.T, folder string, l layout) (*App, *events) {
	t.Helper()
	a, in := openGame(t, folder, 1)
	compact(t, a, l)
	return a, in
}

func compact(t *testing.T, a *App, l layout) {
	t.Helper()
	width, height := 360.0, 800.0
	if l == layoutTV {
		width, height = 960, 540
	}
	a.SetDevice(l == layoutPhone, false)
	update(t, a)
	a.arrange(width, height)
	if a.layout != l {
		t.Fatal("the layout is", a.layout)
	}
}

func screenOf(a *App) image.Rectangle { return image.Rectangle{Max: a.Stack.Size} }

type target struct {
	w    widget.Widget
	room image.Rectangle
}

func targets(a *App) (out []target) {
	a.Stack.Targets(func(w widget.Widget, room image.Rectangle) { out = append(out, target{w, room}) })
	return out
}

func nameOf(w widget.Widget) string {
	switch b := w.(type) {
	case *widget.Button:
		return fmt.Sprintf("%T %q", w, b.Text)
	case *widget.CheckBox:
		return fmt.Sprintf("%T %q", w, b.Text)
	case *widget.Radio:
		return fmt.Sprintf("%T %q", w, b.Text)
	}
	return fmt.Sprintf("%T %d", w, w.Common().ID)
}

// atMain closes all windows but the map.
func atMain(a *App) {
	if a.reports != nil && a.reports.open != nil {
		a.reports.open.close()
	}
	a.main().compact.open = nil
	for _, l := range slices.Backward(a.Stack.Layers()[1:]) {
		a.Stack.Close(l)
	}
	a.Stack.Floats = nil
	a.Stack.SetFocus(nil)
}

// everyScreen shows all windows that the commands and the panes open, and the ones that these open.
func everyScreen(t *testing.T, l layout, see func(name string, a *App)) {
	a, _ := compactApp(t, "ai_all/year_65", l)
	a.Settings.Extra = map[string]string{folderSetting: t.TempDir()}
	c := a.Game
	visit := func(name string, open func()) {
		atMain(a)
		before := a.Stack.Top()
		open()
		a.Stack.Tick()
		if a.Stack.Top() == before && len(a.Stack.Floats) == 0 {
			return
		}
		written(a)
		see(name, a)
		kids := len(targets(a))
		for n := range kids { // what the controls open
			atMain(a)
			open()
			a.Stack.Tick()
			all := targets(a)
			if n >= len(all) {
				break
			}
			was := a.Stack.Top()
			w := all[n].w
			switch b := w.(type) {
			case *widget.Button:
				if b.Disabled || b.OnClick == nil {
					continue
				}
				b.OnClick()
			case *widget.DropDown:
				a.Stack.SetFocus(w)
				w.Handle(a.Stack, widget.Event{Kind: widget.PointerDown, Pos: w.Common().Rect.Min, Clicks: 1})
			default:
				continue
			}
			until(t, a, name, idle(a))
			if a.Game != c { // another game
				a.ShowGame(c, "")
				continue
			}
			a.Stack.Tick()
			if top := a.Stack.Top(); top != was && top != widget.Widget(a.main()) {
				written(a)
				see(name+", "+nameOf(w), a)
			}
		}
	}
	see("the map", a)
	planet := c.Me().HomePlanetID
	visit("a planet", func() { c.Show(engine.ObjectPlanet, planet); a.main().compact.commands() })
	visit("a fleet", func() {
		c.Show(engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
		c.AddWaypoint(engine.Point{X: c.At.X + 60, Y: c.At.Y})
		a.main().compact.commands()
	})
	visit("the summary", func() { a.main().compact.summary() })
	visit("the messages", func() { a.main().compact.messages() })
	visit("the menu", func() { widget.OpenMenu(a.Stack, image.Point{}, a.compactMenu()) })
	for n, item := range a.compactMenu() {
		visit("the menu "+item.Text, func() { widget.OpenMenu(a.Stack, image.Point{}, a.compactMenu()[n].Items) })
	}
	for _, cmd := range slices.Sorted(maps.Keys(a.commands)) {
		switch cmd {
		case CmdExit, CmdClose, CmdGenerate, CmdGenerateKey, CmdGenerate10, CmdGenerate100, CmdGenerate1000, CmdWait, CmdSave, CmdSubmit, CmdTutorial:
			continue // no window of their own
		}
		visit(fmt.Sprint("command ", cmd), func() {
			c.Show(engine.ObjectPlanet, planet)
			if cmd == CmdRename {
				c.Show(engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
			}
			a.Command(cmd)
		})
	}
}

func TestPhoneTargetsSize(t *testing.T) {
	seen := 0
	check := func(name string, a *App) {
		seen++
		least := targetSize(a.zoom())
		for _, x := range targets(a) {
			if x.room.Dx() < least || x.room.Dy() < least {
				t.Errorf("%s: %s has only %v", name, nameOf(x.w), x.room.Size())
			}
		}
	}
	everyScreen(t, layoutPhone, check)
	if seen < 40 {
		t.Error("only", seen, "screens")
	}

	a, _ := newTestApp(t)
	a.PickProgram = func() {}
	a.show(newImportScreen(a))
	compact(t, a, layoutPhone)
	check("the first screen", a)
	if len(targets(a)) == 0 {
		t.Error("nothing to press on the first screen")
	}
}

// offered runs everything in a menu and lists the commands that this asks for.
func offered(menu []widget.MenuItem, asked map[Command]bool) {
	for _, item := range menu {
		offered(item.Items, asked)
		if item.Action != nil {
			item.Action()
		}
	}
}

func TestPhoneCommandsReachable(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	a.Settings.RecentFiles = []string{"a.m1", "b.m1"}
	a.PickProgram = nil
	asked := map[Command]bool{}
	for cmd := range a.commands {
		a.commands[cmd] = handler{run: func() { asked[cmd] = true }}
	}
	collect := func(f func()) map[Command]bool {
		clear(asked)
		f()
		return maps.Clone(asked)
	}
	desktop := collect(func() {
		offered(a.menus(), asked)
		for _, item := range toolbarOrder {
			if item >= 0 {
				a.main().toolbar.press(item)
			}
		}
		for _, e := range []widget.Event{{Key: widget.KeyF1 + 2}, {Key: widget.KeyF1 + 11}, {Key: widget.KeyF1 + 11, Ctrl: true}, {Key: widget.KeyF1 + 11, Shift: true}} {
			in.key(t, a, e)
		}
		in.typed(t, a, "qr")
	})
	if len(desktop) < 40 {
		t.Fatal("only", len(desktop), "commands")
	}
	compact(t, a, layoutPhone)
	phone := collect(func() {
		offered(a.compactMenu(), asked)
		for _, b := range a.main().compact.bar[1:] {
			b.OnClick()
		}
	})
	for _, cmd := range slices.Sorted(maps.Keys(desktop)) {
		if !phone[cmd] {
			t.Errorf("command %d cannot be reached on a phone", cmd)
		}
	}
}

// tap is a short touch.
func (e *events) tap(t *testing.T, a *App, at image.Point) {
	t.Helper()
	*e = events{{Kind: widget.PointerDown, Pos: at, Clicks: 1, Touch: true}, {Kind: widget.PointerUp, Pos: at, Touch: true}}
	update(t, a)
}

// touch taps what the function names.
func (e *events) touch(t *testing.T, a *App, what string, is func(w widget.Widget) bool) {
	t.Helper()
	for _, x := range targets(a) {
		if is(x.w) {
			e.tap(t, a, x.room.Min.Add(x.room.Max).Div(2))
			return
		}
	}
	t.Fatalf("nothing to press for %s: %q", what, written(a))
}

// press taps a button of the page.
func press(t *testing.T, a *App, text string) {
	t.Helper()
	a.Input.(*events).touch(t, a, text, called(text))
}

func called(text string) func(w widget.Widget) bool {
	return func(w widget.Widget) bool {
		b, ok := w.(*widget.Button)
		return ok && strings.ReplaceAll(b.Text, "&", "") == text
	}
}

func remote(t *testing.T, a *App, in *events, held bool, keys ...widget.Key) {
	t.Helper()
	for _, k := range keys {
		switch k {
		case widget.KeyEnter:
			a.Select(true)
			update(t, a)
			a.Select(false)
		case widget.KeyEscape:
			a.Back()
		default:
			*in = events{{Kind: widget.KeyDown, Key: k, Held: held}}
		}
		update(t, a)
	}
}

func TestPhoneByTouch(t *testing.T) {
	a, in := compactApp(t, "turn_1", layoutPhone)
	in.touch(t, a, "the menu", called("Menu"))
	if _, ok := a.Stack.Top().(*widget.Menu); !ok {
		t.Fatalf("no menu but %T", a.Stack.Top())
	}
	a.Back()
	update(t, a)
	onlyWindow(t, a)
	for _, name := range []string{"Orders", "Summary", "Messages"} {
		in.touch(t, a, name, called(name))
		if d := top(t, a); d.Title != name {
			t.Error("the sheet is", d.Title)
		}
		if name == "Orders" { // another sheet takes the place of the first
			a.main().compact.summary()
			if n := len(a.Stack.Layers()); n != 2 {
				t.Error(n, "windows")
			}
		}
		in.tap(t, a, image.Pt(5, 5)) // the arrow in the title
		onlyWindow(t, a)
	}

	// a finger moves the map, two change its zoom
	s := a.main().scanner
	a.Settings.ScanZoom, a.Game.Zoom = client.Zoom200, client.Zoom200
	s.setRange()
	s.center(engine.Point{X: mapOrigin + uint16(s.size()/2), Y: mapOrigin + uint16(s.size()/2)})
	x, y := s.across.Value, s.down.Value
	mid := screenOf(a).Max.Div(2)
	*in = events{{Kind: widget.PointerDown, Pos: mid, Touch: true}, {Kind: widget.PointerMove, Pos: mid.Sub(image.Pt(40, 24)), Touch: true},
		{Kind: widget.PointerMove, Pos: mid.Sub(image.Pt(80, 48)), Touch: true}, {Kind: widget.PointerUp, Pos: mid.Sub(image.Pt(80, 48)), Touch: true}}
	update(t, a)
	if s.across.Value <= x || s.down.Value <= y {
		t.Errorf("the map went from %d,%d to %d,%d", x, y, s.across.Value, s.down.Value)
	}
	if x := s.across.Value; !s.Pan(image.Point{}) || s.across.Value != x {
		t.Error("the map moves without a finger")
	}
	compact(t, a, layoutPhone) // the same once more
	*in = events{{Kind: widget.Pinch, Pos: mid, Notches: 1, Touch: true}}
	update(t, a)
	if a.Settings.ScanZoom != client.Zoom200+1 {
		t.Error("zoom", a.Settings.ScanZoom)
	}

	// a tap on the home planet selects it, and another one commands it
	home := a.Game.Game.PlanetByID(a.Game.Me().HomePlanetID)
	selectNothing(a.Game)
	place := a.Game.Game.Positions[home.ID]
	s.center(place)
	in.tap(t, a, s.toWindow(place))
	if a.Game.Place.Planet != home.ID {
		t.Error("the tap selected", a.Game.Place)
	}
	in.tap(t, a, s.toWindow(place))
	if !a.Game.HasPlanet() || a.Game.ID != home.ID {
		t.Error("the tap chose", a.Game.Kind, a.Game.ID)
	}

	// a report is a page
	a.Command(CmdPlanets)
	update(t, a)
	if _, ok := a.Stack.Top().(*reportWindow); !ok {
		t.Fatalf("no report but %T", a.Stack.Top())
	}
	a.Refresh()
	a.Command(CmdFleets)
	update(t, a)
	update(t, a)
	if w, ok := a.Stack.Top().(*reportWindow); !ok || w != a.reports.open || len(a.Stack.Layers()) != 2 {
		t.Errorf("not the other report but %T", a.Stack.Top())
	}
	a.Back()
	update(t, a)
	onlyWindow(t, a)
}

func TestShellFiles(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	folder := filepath.Join(a.Dir, "games")
	a.Settings.Extra = map[string]string{folderSetting: folder}
	var shared []string
	picked, shown := 0, []bool{}
	a.SetShell(Shell{PickGameFile: func() { picked++ }, ShareFile: func(name string) { shared = append(shared, name) }, ShowKeyboard: func(on bool) { shown = append(shown, on) }})
	update(t, a)
	compact(t, a, layoutPhone)
	files := a.compactMenu()[0].Items
	find := func(text string) widget.MenuItem {
		for _, item := range files {
			if strings.ReplaceAll(item.Text, "&", "") == text {
				return item
			}
		}
		t.Fatal("no entry", text)
		return widget.MenuItem{}
	}
	find("Import a File...").Action()
	if picked != 1 {
		t.Error("no picker")
	}

	for _, wrong := range []string{"game.exe", "../.m1", "m1"} {
		if err := a.ImportGameFile(wrong, nil); err == nil {
			t.Error(wrong, "is taken")
		}
	}
	bring := func(name, data string) {
		t.Helper()
		if err := a.ImportGameFile(name, []byte(data)); err != nil {
			t.Fatal(err)
		}
		update(t, a)
	}
	stored := func(name string) string {
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return err.Error()
		}
		return string(data)
	}
	bring("up/a.x1", "one")
	if got := stored("a.x1"); got != "one" {
		t.Error("stored", got)
	}
	press(t, a, "OK")
	bring("a.x1", "two")
	press(t, a, "No")
	if got := stored("a.x1"); got != "one" {
		t.Error("replaced without a yes by", got)
	}
	bring("a.x1", "two")
	press(t, a, "Yes")
	if got := stored("a.x1"); got != "two" {
		t.Error("not replaced but", got)
	}
	atMain(a)
	bring("bad.m1", "no turn") // is opened, which tells what is wrong
	until(t, a, "the message", func() bool { return len(a.Stack.Layers()) > 1 })
	atMain(a)

	// sharing gives the path inside of the folder of the app
	find("Share a File...").Action()
	d := top(t, a)
	for _, w := range d.Kids {
		if l, ok := w.(*widget.List); ok {
			for n, row := range l.Rows {
				if row == "a.x1" {
					l.Select(n)
				}
			}
		}
	}
	d.Default.Click()
	if want := []string{filepath.Join("games", "a.x1")}; !slices.Equal(shared, want) {
		t.Errorf("shared %q, windows say %q", shared, written(a))
	}
	atMain(a)
	a.Settings.Extra[folderSetting] = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.folder(), "b.x1"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.shareFile()
	d = top(t, a)
	for _, w := range d.Kids {
		if l, ok := w.(*widget.List); ok {
			l.Select(slices.Index(l.Rows, "b.x1"))
		}
	}
	d.Default.Click()
	if len(shared) != 1 || a.Stack.Top() == widget.Widget(d) {
		t.Errorf("a file from elsewhere is shared: %q", shared)
	}

	// a file that cannot be written
	atMain(a)
	if err := os.Mkdir(filepath.Join(a.folder(), "c.x1"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.storeGameFile("c.x1", nil)
	if len(a.Stack.Layers()) != 2 {
		t.Error("no message about the file")
	}

	// the keyboard comes for a field and goes with enter
	a.ShowGame(c, "")
	atMain(a)
	shown = nil
	a.Command(CmdFind)
	in.touch(t, a, "the field", func(w widget.Widget) bool { _, ok := w.(*widget.TextField); return ok })
	a.TypeText("Hi")
	a.TypeKey(true)
	a.TypeKey(false)
	update(t, a)
	if !slices.Equal(shown, []bool{true, false}) {
		t.Error("the keyboard was asked for", shown)
	}
	var field *widget.TextField
	widget.Walk(a.Stack.Top(), func(w widget.Widget) {
		if f, ok := w.(*widget.TextField); ok {
			field = f
		}
	})
	if field == nil || field.Text() != "H" {
		t.Error("the text did not get into the field")
	}
}

func TestTVEveryWidgetFocusable(t *testing.T) {
	dirs := []widget.Key{widget.KeyUp, widget.KeyDownArrow, widget.KeyLeft, widget.KeyRight}
	seen := 0
	everyScreen(t, layoutTV, func(name string, a *App) {
		if name == "the map" {
			return
		}
		seen++
		t.Log(name)
		// what can be used with a mouse
		var want []widget.Widget
		for _, x := range targets(a) {
			want = append(want, x.w)
		}
		widget.Walk(a.Stack.Top(), func(w widget.Widget) {
			if l, ok := w.(*widget.List); ok && !l.Hidden && !l.Disabled && !slices.Contains(want, w) && visible(a.Stack.Top(), w) {
				t.Errorf("%s: a list %d cannot have the focus", name, l.ID)
			}
		})
		if len(want) == 0 {
			return
		}
		// from the first one, all directions
		a.Stack.Aim(want[0])
		reached := map[widget.Widget]bool{want[0]: true}
		for queue := want[:1:1]; len(queue) > 0 && len(reached) < len(want); queue = queue[1:] {
			for _, k := range dirs {
				a.Stack.Aim(queue[0])
				w := queue[0]
				for n := 0; n < 100 && w == queue[0]; n++ { // a list goes through its rows first
					a.Stack.Dispatch(widget.Event{Kind: widget.KeyDown, Key: k})
					w = a.Stack.Aimed()
				}
				if slices.Contains(want, w) && !reached[w] {
					reached[w] = true
					queue = append(queue, w)
				}
			}
		}
		for _, w := range want {
			if !reached[w] {
				t.Errorf("%s: %s is not reached", name, nameOf(w))
			}
		}
	})
	if seen < 40 {
		t.Error("only", seen, "screens")
	}
}

// visible tells whether nothing above a widget is hidden.
func visible(root, w widget.Widget) bool {
	if root.Common().Hidden {
		return false
	}
	if root == w {
		return true
	}
	c, ok := root.(widget.Container)
	return ok && slices.ContainsFunc(c.Children(), func(k widget.Widget) bool { return visible(k, w) })
}

func TestTVBackClosesTop(t *testing.T) {
	a, in := compactApp(t, "turn_1", layoutTV)
	quit := false
	a.handle(CmdExit, handler{run: func() { quit = true }})
	a.Game.Show(engine.ObjectPlanet, a.Game.Me().HomePlanetID)
	a.main().compact.commands()
	a.Command(CmdProduction)
	if n := len(a.Stack.Layers()); n != 3 {
		t.Fatal(n, "windows")
	}
	remote(t, a, in, false, widget.KeyEscape)
	if d := top(t, a); d.Title != "Orders" {
		t.Error("the dialog is not closed but", d.Title)
	}
	remote(t, a, in, false, widget.KeyEscape)
	onlyWindow(t, a)
	remote(t, a, in, false, widget.KeyEscape)
	expect(t, a, "Do you want to leave the game?")
	remote(t, a, in, false, widget.KeyRight, widget.KeyEnter) // from Yes to No
	onlyWindow(t, a)
	if quit {
		t.Error("left with a no")
	}
	remote(t, a, in, false, widget.KeyEscape)
	press(t, a, "Yes")
	if !quit {
		t.Error("not left")
	}

	// the window of the tutorial, which stays above the map, gets the arrows with back and is closed with another one
	d := widget.NewDialog("Step", image.Pt(200, 60))
	d.Cancel = widget.NewButton(image.Rect(10, 30, 80, 50), "Hide", func() { d.Hidden = true })
	d.Add(d.Cancel)
	a.Stack.Floats = []widget.Widget{d}
	remote(t, a, in, false, widget.KeyEscape)
	if d.Hidden || a.Stack.Aimed() != widget.Widget(d.Cancel) {
		t.Error("back does not lead to the window above the map")
	}
	remote(t, a, in, false, widget.KeyEscape)
	if !d.Hidden {
		t.Error("back does not close the window above the map")
	}
	onlyWindow(t, a)

	// without the program there is only the first screen
	b, _ := newTestApp(t)
	compact(t, b, layoutTV)
	b.Back()
	update(t, b)
	b.Stack.Top().(*widget.Dialog).Kids[len(b.Stack.Top().(*widget.Dialog).Kids)-2].(*widget.Button).OnClick()
	if !b.quit {
		t.Error("the first screen is not left")
	}
}

func TestTVNumberEntry(t *testing.T) {
	a, in := compactApp(t, "turn_1", layoutTV)
	d := widget.NewDialog("Number", image.Pt(200, 60))
	f := widget.NewTextField(image.Rect(10, 30, 80, 50), "5", 5)
	f.Accept = func(r rune) bool { return r >= '0' && r <= '9' }
	d.Add(f)
	d.Show(a.Stack)
	remote(t, a, in, false, widget.KeyRight, widget.KeyRight, widget.KeyRight)
	if f.Text() != "8" {
		t.Error("three steps from 5 lead to", f.Text())
	}
	remote(t, a, in, true, widget.KeyRight)
	if f.Text() != "18" {
		t.Error("a held step from 8 leads to", f.Text())
	}
	remote(t, a, in, false, widget.KeyLeft)
	if f.Text() != "17" {
		t.Error("a step back from 18 leads to", f.Text())
	}
}

// TestTVNoPointerNeeded looks for painted things that react to a click and that the remote control does not get to.
func TestTVNoPointerNeeded(t *testing.T) {
	everyScreen(t, layoutTV, func(name string, a *App) {
		if name == "the map" {
			return
		}
		can := map[widget.Widget]bool{}
		for _, x := range targets(a) {
			can[x.w] = true
		}
		widget.Walk(a.Stack.Top(), func(w widget.Widget) {
			if p, ok := w.(*area); ok && p.handle != nil && visible(a.Stack.Top(), w) && !can[w] && !p.Rect.Empty() {
				t.Errorf("%s: the area at %v needs a mouse", name, p.Rect)
			}
		})
	})
}

func TestTVScannerSnap(t *testing.T) {
	a, in := compactApp(t, "turn_1", layoutTV)
	c, s := a.Game, a.main().scanner
	c.Game.Fleets = nil
	mid := uint16(mapOrigin + s.size()/2)
	at := []engine.Point{{X: mid, Y: mid}, {X: mid + 50, Y: mid + 10}, {X: mid + 100, Y: mid}}
	all := c.Game.Positions
	c.Game.Positions = at
	selectNothing(c)
	c.At, c.Place.At = at[0], at[0]
	s.center(at[0])
	if got := s.toMap(s.Start()); s.toWindow(got) != s.toWindow(at[0]) {
		t.Fatal("the cross starts at", got)
	}
	from := s.toWindow(at[0])
	to := s.Snap(from, image.Pt(1, 0), false)
	if to != s.toWindow(at[1]) {
		t.Errorf("right goes to %v, not to %v", s.toMap(to), at[1])
	}
	to = s.Snap(to, image.Pt(1, 0), false)
	if to != s.toWindow(at[2]) {
		t.Errorf("right again goes to %v", s.toMap(to))
	}
	// where nothing is, it moves a step
	was := s.toMap(to)
	to = s.Snap(to, image.Pt(1, 0), false)
	if now := s.toMap(to); now.X <= was.X || now.X > was.X+60 {
		t.Errorf("from %v to %v", was, now)
	}
	// fleets count too
	c.Game.Fleets = []*engine.Fleet{{X: mid, Y: mid + 60}}
	s.center(at[0])
	if to := s.Snap(s.toWindow(at[0]), image.Pt(0, -1), false); s.toMap(to).Y < mid+50 {
		t.Errorf("up goes to %v", s.toMap(to))
	}
	// the start is in the middle when the place cannot be seen
	c.Place.At = engine.Point{X: mapOrigin, Y: mapOrigin}
	s.center(engine.Point{X: mid + 400, Y: mid + 400})
	v := s.view()
	if s.toWindow(c.Place.At).In(v) {
		t.Fatal("the place can be seen")
	}
	if s.Start() != v.Min.Add(v.Max).Div(2) {
		t.Error("the cross starts at", s.Start())
	}

	c.Game.Positions = all
	if to := s.Snap(image.Pt(v.Min.X+5, s.Rect.Max.Y-2), image.Pt(1, 0), false); !to.In(v) {
		t.Error("the cross stays below the map at", to)
	}
	// a long select opens the menu, and everything is in it
	a.Select(true)
	for range longPress + 1 {
		update(t, a)
	}
	a.Select(false)
	update(t, a)
	menu, ok := a.Stack.Top().(*widget.Menu)
	if !ok {
		t.Fatalf("no menu but %T", a.Stack.Top())
	}
	if last := menu.Items[len(menu.Items)-1]; last.Text != "Menu" || len(last.Items) < 6 {
		t.Error("the last entry is", last.Text)
	}
	remote(t, a, in, false, widget.KeyEscape)
	onlyWindow(t, a)
	for _, entry := range []struct {
		text string
		done func() bool
	}{
		{"Zoom In", func() bool { return a.Settings.ScanZoom == client.Zoom100+1 }},
		{"Zoom Out", func() bool { return a.Settings.ScanZoom == client.Zoom100 }},
		{"Summary", func() bool { return top(t, a).Title == "Summary" }},
	} {
		if entry.text == "Zoom In" {
			a.Settings.ScanZoom, c.Zoom = client.Zoom100, client.Zoom100
		}
		s.context(s.Start())
		choose(t, a, entry.text)
		if !entry.done() {
			t.Error(entry.text, "does nothing")
		}
	}
}

func TestCompactWithoutGame(t *testing.T) {
	a, in := newProgram(t)
	compact(t, a, layoutTV)
	s := a.main().scanner
	v := s.view()
	if mid := v.Min.Add(v.Max).Div(2); s.Start() != mid || s.Snap(mid, image.Pt(1, 0), false) != mid {
		t.Error("the cross moves without a map")
	}
	if s.Pan(image.Pt(50, 50)) {
		t.Error("an empty map moves")
	}
	s.context(s.Start())
	if m, ok := a.Stack.Top().(*widget.Menu); !ok || len(m.Items) != len(a.compactMenu()) {
		t.Errorf("no menu but %T", a.Stack.Top())
	}
	remote(t, a, in, false, widget.KeyDownArrow, widget.KeyDownArrow, widget.KeyRight)
	if n := len(a.Stack.Layers()); n != 3 {
		t.Error("the arrows open no menu:", n, "windows")
	}
	remote(t, a, in, false, widget.KeyEscape, widget.KeyEscape)
	onlyWindow(t, a)
	c := &commandPane{app: a}
	if c.Shape().Empty() {
		t.Error("a pane without tiles has no room")
	}
	written(a) // with the margin of a television
	if m := a.margin(image.Pt(1000, 500)); m != image.Pt(50, 25) {
		t.Error("margin", m)
	}
	compact(t, a, layoutPhone)
	if m := a.margin(image.Pt(1000, 500)); m != (image.Point{}) {
		t.Error("margin on a phone", m)
	}
	// back to the windows of the original
	a.SetDevice(false, true)
	update(t, a)
	a.arrange(1000, 720)
	if a.Stack.Compact != nil || a.main().Whole() {
		t.Error("still a phone")
	}
}

func TestShellOnFirstScreen(t *testing.T) {
	a, in := newTestApp(t)
	old := a.screen
	picked := false
	a.SetShell(Shell{PickProgram: func() { picked = true }})
	a.SetDevice(true, false)
	update(t, a)
	a.arrange(360, 800)
	if a.screen == old {
		t.Fatal("the first screen has no button")
	}
	in.touch(t, a, "the picker", called("Choose the file…"))
	if !picked {
		t.Error("no picker")
	}
	pear := netplay.NewPear("", "")
	a.NewPear = func() *netplay.Pear { return pear }
	if a.newPear() != pear {
		t.Error("another transport")
	}
	a.keyboard(true) // without one nothing happens
}

func TestMoreOfTheMenus(t *testing.T) {
	a, _ := compactApp(t, "turn_1", layoutTV)
	c := a.Game
	home := c.Me().HomePlanetID
	entry := func(menu []widget.MenuItem, text string) widget.MenuItem {
		t.Helper()
		for _, item := range menu {
			if item.Text == text {
				return item
			}
		}
		t.Fatal("no entry", text)
		return widget.MenuItem{}
	}
	c.Show(engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
	from := c.At
	s := a.main().scanner
	to := engine.Point{X: c.At.X + 100, Y: c.At.Y}
	s.center(from)
	s.context(s.toWindow(to))
	choose(t, a, "Add a Waypoint Here")
	if n := len(c.Fleet.Waypoints); n != 2 {
		t.Fatal(n, "waypoints")
	}
	more := func(text string) {
		t.Helper()
		entry(entry(a.compactMenu(), "More").Items, text).Action()
	}
	more("Delete Waypoint")
	if n := len(c.Fleet.Waypoints); n != 1 {
		t.Error(n, "waypoints are left")
	}
	fleet := c.ID
	more("Next Planet or Fleet")
	next := c.ID
	more("Previous Planet or Fleet")
	if next == fleet || c.ID != fleet {
		t.Error("from fleet", fleet, "to", next, "and", c.ID)
	}
	years := 0
	a.handle(CmdGenerate, handler{run: func() { years++ }})
	s.context(s.toWindow(from))
	choose(t, a, fmt.Sprint("Generate the Year ", year(a)+1))
	if years != 1 {
		t.Error("no new year")
	}
	s.context(s.toWindow(s.app.Game.Game.Positions[home]))
	things := entry(a.Stack.Top().(*widget.Menu).Items, "Things Here").Items
	a.Stack.ClosePopups()
	if len(things) == 0 {
		t.Fatal("nothing at home")
	}
	selectNothing(c)
	things[0].Action()
	if c.Kind == 0 && c.Place.Planet != home {
		t.Error("the entry does not choose", things[0].Text)
	}
}

// TestDesignerWithoutDragging designs a ship on a phone, where nothing can be carried.
func TestDesignerWithoutDragging(t *testing.T) {
	a, in, d := designing(t)
	d.view("Available Hull Types")
	d.line("Destroyer")
	in.button(t, a, "Copy Selected Design")
	compact(t, a, layoutPhone)
	engine0 := d.slot(0)
	menu := func() *widget.Menu {
		t.Helper()
		m, ok := a.Stack.Top().(*widget.Menu)
		if !ok {
			t.Fatalf("no menu but %T", a.Stack.Top())
		}
		return m
	}
	spot := func(at image.Point) image.Point { // on the screen
		t.Helper()
		for _, x := range targets(a) {
			if b, ok := x.w.(*area); ok && b.handle != nil {
				zoom := float64(x.room.Dx()) / float64(b.Rect.Dx())
				return x.room.Min.Add(image.Pt(int(float64(at.X-b.Rect.Min.X)*zoom), int(float64(at.Y-b.Rect.Min.Y)*zoom)))
			}
		}
		t.Fatal("no hull")
		return image.Point{}
	}
	tapSlot := func(at image.Point) {
		t.Helper()
		for _, by := range []image.Point{{X: 150 - spot(at).X}, {Y: 300 - spot(at).Y}} { // so that it can be seen
			from := image.Pt(200, 600)
			*in = events{{Kind: widget.PointerDown, Pos: from, Touch: true}, {Kind: widget.PointerMove, Pos: from.Add(by), Touch: true}, {Kind: widget.PointerUp, Pos: from.Add(by), Touch: true}}
			update(t, a)
		}
		in.tap(t, a, spot(at))
	}
	choosePart := func(name string) {
		t.Helper()
		l := d.list()
		for n := range l.Rows {
			if d.name(n) == name {
				l.Select(n)
				return
			}
		}
		t.Fatal("no part", name)
	}
	d.list().Select(-1)
	tapSlot(engine0)
	if _, ok := a.Stack.Top().(*widget.Dialog); !ok {
		t.Errorf("a menu without anything to do: %T", a.Stack.Top())
	}
	choosePart("Quick Jump 5")
	tapSlot(engine0)
	choose(t, a, "Put 1 Quick Jump 5")
	d.slotIs(0, engine.DesignSlot{Category: engine.PartsEngines, Item: 1, Count: 1})
	tapSlot(engine0)
	if m := menu(); !m.Items[0].Disabled {
		t.Error("a full slot takes more")
	}
	choose(t, a, "Explain")
	if _, ok := a.Stack.Top().(*popup); !ok {
		t.Errorf("no explanation but %T", a.Stack.Top())
	}
	a.Stack.ClosePopups()
	tapSlot(engine0)
	choose(t, a, "Take out 1 Quick Jump 5")
	if n := d.screen().Design.Slots[0].Count; n != 0 {
		t.Error(n, "engines are left")
	}

	// the picture of a part in the list does not start to move
	x := d.list()
	x.press(a.Stack, widget.Event{Pos: x.Rect.Min.Add(image.Pt(5, 5))})
	for _, w := range a.Stack.Top().(*widget.Dialog).Kids {
		if b, ok := w.(*area); ok && b.handle == nil && !b.Hidden && b.Rect == a.Stack.Top().(*widget.Dialog).Rect {
			t.Error("a part is carried")
		}
	}
}

// TestPartOfAnotherHull selects an engine that is for one hull only.
func TestPartOfAnotherHull(t *testing.T) {
	a, in := openGame(t, "people/year_10", 1)
	a.Game.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitHyperExpansion
	a.Command(CmdShipDesign)
	d := &designerTest{t: t, a: a, in: in}
	d.view("Available Hull Types")
	d.line("Destroyer")
	button(a.Stack.Top().(*widget.Dialog), idCopy).OnClick()
	compact(t, a, layoutTV)
	for n := range d.list().Rows {
		d.list().Select(n)
		for _, w := range a.Stack.Top().(*widget.Dialog).Kids {
			if b, ok := w.(*area); ok && b.handle != nil {
				b.handle(a.Stack, widget.Event{Kind: widget.PointerDown, Pos: d.slot(0)})
			}
		}
		menu := a.Stack.Top().(*widget.Menu)
		if strings.HasPrefix(menu.Items[0].Text, "Why not ") {
			choose(t, a, menu.Items[0].Text)
			if _, ok := a.Stack.Top().(*popup); !ok {
				t.Errorf("no reason but %T", a.Stack.Top())
			}
			return
		}
		a.Stack.Close(menu)
	}
	t.Error("every part can be used")
}

func TestBrowserLists(t *testing.T) {
	a, in := compactApp(t, "turn_1", layoutPhone)
	a.Command(CmdBrowser)
	a.Stack.Floats = []widget.Widget{widget.NewDialog("Step", image.Pt(200, 80))} // as in the tutorial
	in.touch(t, a, "the kinds", func(w widget.Widget) bool { _, ok := w.(*widget.DropDown); return ok })
	list := a.Stack.Top()
	in.touch(t, a, "a row", func(w widget.Widget) bool { return w == list || len(targets(a)) == 1 })
	if a.Stack.Top() == list {
		t.Error("the list stays open")
	}
	press(t, a, "Close")
	if a.browser != nil {
		t.Error("the browser stays open")
	}
}

// upright and on its side, in device-independent pixels
var phones = [][2]float64{{360, 800}, {411, 860}, {800, 360}}

func TestPhoneSheetsFit(t *testing.T) {
	for _, size := range phones {
		a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
		a.arrange(size[0], size[1])
		c, m := a.Game, a.main().compact
		see := func(name string, open func()) {
			atMain(a)
			open()
			if content, room := a.Stack.PageSize(); content.X > room.X {
				t.Errorf("%v: %s is %d wide on a page of %d", size, name, content.X, room.X)
			}
		}
		see("a planet", func() { c.Show(engine.ObjectPlanet, c.Me().HomePlanetID); m.commands() })
		see("a fleet", func() {
			c.Show(engine.ObjectFleet, a.order(engine.ObjectFleet)[0])
			c.AddWaypoint(engine.Point{X: c.At.X + 60, Y: c.At.Y})
			m.commands()
		})
		see("the messages", m.messages)
		see("the summary", m.summary)

		atMain(a)
		a.Command(CmdResearch) // its arrows are 9 pixels high
		if content, _ := a.Stack.PageSize(); content.X > 1300 {
			t.Errorf("%v: the page of the research is %d wide", size, content.X)
		}
	}
}

func TestProductionButtonsApart(t *testing.T) {
	check := func(name string, a *App) *widget.Dialog {
		c := a.Game
		c.Show(engine.ObjectPlanet, c.Me().HomePlanetID)
		a.Command(CmdProduction)
		x := top(t, a)
		leftovers := widget.Find[*widget.CheckBox](x, 139)
		var all []*widget.Button
		for _, w := range x.Kids {
			b, ok := w.(*widget.Button)
			if !ok || b.Hidden {
				continue
			}
			for _, o := range all {
				if b.Rect.Overlaps(o.Rect) {
					t.Errorf("%s: %q %v lies on %q %v", name, b.Text, b.Rect, o.Text, o.Rect)
				}
			}
			all = append(all, b)
			if a.layout != layoutDesktop && b.Rect.Dx() < 8+(widget.Style{}).Width(strings.ReplaceAll(b.Text, "&", "")) {
				t.Errorf("%s: %q is cut to %d pixels", name, b.Text, b.Rect.Dx())
			}
			if b.Rect.Overlaps(leftovers.Rect) {
				t.Errorf("%s: %q lies on the check box", name, b.Text)
			}
		}
		if len(all) != 9 {
			t.Errorf("%s: %d buttons", name, len(all))
		}
		return x
	}
	a, _ := compactApp(t, "ai_all/year_65", layoutTV)
	check("television", a)
	for _, size := range phones {
		a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
		a.arrange(size[0], size[1])
		x := check(fmt.Sprint(size), a)
		if size[0] < size[1] {
			continue
		}
		for _, k := range targets(a) {
			seen := k.room.Intersect(screenOf(a))
			if b, ok := k.w.(*widget.Button); ok && b.Text == "&Add" && !k.room.In(screenOf(a)) {
				t.Errorf("Add is at %v", k.room)
			}
			if k.w == widget.Widget(widget.Find[*widget.List](x, 1046)) && seen.Dy() < 5*a.Stack.Compact.Target {
				t.Errorf("the list has only %v", seen)
			}
		}
	}
	a, _ = openGame(t, "ai_all/year_65", 1)
	x := check("desktop", a)
	if got := x.Rect.Size(); got != image.Pt(760, 580) {
		t.Errorf("the dialog of the desktop is %v", got)
	}
}

// Turning the phone moves the sheet that is open, and everything in it.
func TestSheetAfterTurn(t *testing.T) {
	a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
	a.arrange(411, 860)
	m := a.main().compact
	for name, open := range map[string]func(){"orders": m.commands, "summary": m.summary, "messages": m.messages} {
		a.arrange(411, 860)
		open()
		a.arrange(800, 360)
		if pane := m.pane.Common().Rect; pane != m.open.Body() {
			t.Errorf("%s: the pane is at %v, its page at %v", name, pane, m.open.Body())
		}
		if p, ok := m.pane.(*messagePane); ok && !(p.text.In(p.Rect) && p.title.In(p.Rect)) {
			t.Errorf("the text %v and the title %v are not in %v", p.text, p.title, p.Rect)
		}
		m.close()
	}
}

// The page of a phone gives lists rows for a finger while it draws: a tile must not take its places from them.
func TestTileListsKeepTheirPlace(t *testing.T) {
	a, _ := compactApp(t, "ai_all/year_65", layoutPhone)
	for _, object := range []uint16{engine.ObjectPlanet, engine.ObjectFleet} {
		atMain(a)
		a.Game.Show(object, a.order(object)[0])
		a.main().compact.commands()
		written(a)
		lists := 0
		for _, tile := range a.commandPane.(*commandPane).tiles() {
			for _, w := range tile.kids {
				list, ok := w.(*widget.List)
				if !ok || !tile.open {
					continue
				}
				lists++
				for _, o := range tile.kids {
					if o != w && !o.Common().Hidden && o.Common().Rect.Overlaps(list.Rect) {
						t.Errorf("%v: the list %v covers %T %v", object, list.Rect, o, o.Common().Rect)
					}
				}
				if !list.Rect.In(tile.rect) {
					t.Errorf("%v: the list %v is not in its tile %v", object, list.Rect, tile.rect)
				}
			}
		}
		if lists == 0 {
			t.Error("no list")
		}
	}
}
