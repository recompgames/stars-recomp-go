package ui

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The branches that the tests of the windows do not come to: mostly what is said when something fails.

// readOnly takes away the right to write into a folder.
func readOnly(t *testing.T, folder string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a folder cannot be locked here")
	}
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o700) })
}

func writable(t *testing.T, folder string) {
	t.Helper()
	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
}

// unreadable makes a file that nobody can read.
func unreadable(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a file cannot be locked here")
	}
	if err := os.WriteFile(path, nil, 0); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// complains expects a message above the windows that are there, and closes it.
func complains(t *testing.T, a *App, what string, do func()) {
	t.Helper()
	before := len(a.Stack.Layers())
	do()
	until(t, a, "the answer to "+what, idle(a))
	d, ok := a.Stack.Top().(*widget.Dialog)
	if !ok || d.Title != "Stars!" || d.Default == nil || strings.ReplaceAll(d.Default.Text, "&", "") != "OK" {
		t.Fatalf("%s: no message but %q (%d windows before)", what, written(a), before)
	}
	push(t, a, "OK")
}

func TestStart(t *testing.T) {
	if dir, err := DefaultDir(); err == nil && filepath.Base(dir) != "stars-recomp-go" {
		t.Error("the data folder is", dir)
	}
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("AppData", "")
	if dir, err := DefaultDir(); err == nil {
		t.Error("without a home the data folder is", dir)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := NewApp(dir, nil)
	says(t, a, "The settings cannot be read", "OK")
	if w, h := a.Layout(3, 4); w != 3 || h != 4 {
		t.Error("size", w, h)
	}
	a.Settings.Scale = math.NaN() // no number of a JSON file
	a.SaveSettings()
	says(t, a, "The settings cannot be stored", "OK")
	a.Settings.Scale = 1
	readOnly(t, dir)
	a.SaveSettings()
	says(t, a, "The settings cannot be stored", "OK")

	bad := Settings{Scale: 9}
	if bad.fix(); bad.Scale != 1 {
		t.Error("scale", bad.Scale)
	}
}

func TestImportFails(t *testing.T) {
	exe := readExe(t)
	a, _ := newTestApp(t)
	s := a.screen.(*importScreen)
	shows := func(text string) {
		t.Helper()
		if !strings.Contains(s.status.Text, text) {
			t.Errorf("%q and not %q", s.status.Text, text)
		}
	}
	s.path.SetText(" ")
	s.importPath()
	shows("where the file is")
	s.importFile(fstest.MapFS{"a/b": {}}, "a")
	shows("is not a file")
	s.importFile(fstest.MapFS{"a": {Data: make([]byte, maxProgram+1)}}, "a")
	shows("is too long")
	if err := s.dropped(brokenFolder{}); err == nil {
		t.Error("a folder that cannot be read")
	}
	if err := s.dropped(nil); err != nil {
		t.Error("nothing was dropped:", err)
	}
	locked := t.TempDir()
	readOnly(t, locked)
	a.Dir = locked
	if err := a.ImportProgram(exe); err == nil || !strings.Contains(err.Error(), "cannot be stored") {
		t.Error("stored in a locked folder:", err)
	}
}

type brokenFolder struct{ fstest.MapFS }

func (brokenFolder) ReadDir(string) ([]os.DirEntry, error) { return nil, os.ErrInvalid }

func TestPinched(t *testing.T) {
	for _, c := range []struct {
		from, to float64
		want     int
	}{{100, 129, 0}, {100, 130, 1}, {130, 100, -1}, {129, 100, 0}} {
		if got := pinched(c.from, c.to); got != c.want {
			t.Errorf("%v to %v: %d", c.from, c.to, got)
		}
	}
}

func TestHostWindowTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	complains(t, a, "no folder", func() { a.openAsHost(filepath.Join(folder, "none"), "Three", nil) })
	twoPeople(t, a, folder)
	hst, orders := filepath.Join(folder, "Three.hst"), filepath.Join(folder, "Three.x1")
	a.openPath(hst)
	d := top(t, a)
	m := &hostMode{a: a, game: mustOpenHost(t, a, folder, "Three"), dialog: d}
	m.all = mustStatus(t, a, folder)

	m.all[0].Race.Name[0] = 0 // a race without a name goes by its number
	m.all[0].Name = "Player 1"
	if got, want := m.stateText(0), a.Text(748, "Player 1", a.Text(701)); got != want {
		t.Errorf("%q and not %q", got, want)
	}

	// the password cannot be written
	readOnly(t, folder)
	button(d, idHostPassword).OnClick()
	complains(t, a, "new password", top(t, a).Default.OnClick)
	writable(t, folder)

	// orders that cannot be read
	unreadable(t, orders)
	complains(t, a, "orders", button(d, idHostGenerate).OnClick)
	complains(t, a, "the clock", m.lookAndSay)
	complains(t, a, "the turn", func() { m.turns(1, func() {}) })
	complains(t, a, "the list", m.show)
	remove(t, orders)

	remove(t, hst)
	complains(t, a, "no host file for a password", button(d, idHostPassword).OnClick)
	complains(t, a, "no host file at the end", d.Cancel.OnClick)
	before := len(a.Stack.Layers())
	m.show() // neither the name nor the players
	if got := len(a.Stack.Layers()) - before; got != 2 {
		t.Errorf("%d messages: %q", got, written(a))
	}
	push(t, a, "OK")
	push(t, a, "OK")
	onlyWindow(t, a)
}

func TestCommandLineTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	none := filepath.Join(folder, "none", "x")
	if _, err := openHostFile(none, a.tables()); err == nil {
		t.Error("a game is there")
	}
	twoPeople(t, a, folder)
	game := filepath.Join(folder, "Three.hst")
	unreadable(t, filepath.Join(folder, "Three.x1"))
	complains(t, a, "orders that cannot be read", func() { a.CommandLine([]string{"-g", game}); update(t, a) })
	ends(t, a)
	remove(t, filepath.Join(folder, "Three.x1"))

	// Escape ends the turns
	a, _ = newProgram(t)
	a.CommandLine([]string{"-g1000", game})
	update(t, a)
	top(t, a).OnEscape()
	ends(t, a)
	if got := yearOf(t, folder, "Three"); got > 2410 {
		t.Error("it goes on to", got)
	}

	// g with w opens the turn of a player as it is while somebody is missing
	a, _ = newProgram(t)
	before := yearOf(t, folder, "Three")
	a.CommandLine([]string{"-gw", filepath.Join(folder, "Three.m1")})
	until(t, a, "the turn", func() bool { return a.Game != nil })
	if year(a) != before || a.leaving {
		t.Error("year", year(a), "after", before)
	}
	onlyWindow(t, a)
}

func TestNewGameTrouble(t *testing.T) {
	a, _ := newProgram(t)
	n := &newGame{wizard: wizard{a: a}}
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	race := newgame.StandardRace(0, a.Assets.Data)
	race.Attrs[engine.RaceAttrPrimaryTrait] = 99
	n.players, n.own = []newgame.Choice{{Plays: newgame.PlaysOwnRace}}, []ownRace{{race: race}}
	n.askName(nil)
	complains(t, a, "a race that is none", func() { push(t, a, "Save") })

	for number, want := range map[int]int{newgame.RandomRace: 517, newgame.ExpansionPlayer: 519} {
		if got := n.choiceText(newgame.Choice{Plays: newgame.PlaysStandardRace, Number: number}); got != a.Text(want) {
			t.Errorf("%d: %q", number, got)
		}
	}
	complains(t, a, "a race file that is missing", func() {
		if _, ok := a.readRace(filepath.Join(folder, "none.r1")); ok {
			t.Error("there is a race")
		}
	})

	// the mark of a player with the focus has a frame
	mark := newPlayerMark(nil, nil)
	mark.Rect = image.Rect(5, 5, 19, 19)
	frames := func() (count int) {
		mark.Draw(&widget.Canvas{Image: ebiten.NewImage(40, 40), Scale: 1, OnFill: func(r image.Rectangle, _ color.Color) {
			if r.Min.X == 4 {
				count++
			}
		}})
		return count
	}
	p := &widget.Panel{Kids: []widget.Widget{mark}}
	s := &widget.Stack{}
	s.Push(p)
	if got := frames(); got != 0 {
		t.Error("a frame without the focus")
	}
	if s.SetFocus(mark); frames() == 0 {
		t.Error("no frame")
	}

	settings, races := func() (newgame.Settings, []engine.Player) {
		random := a.files.random
		s, _ := newgame.SimpleSettings(0, 0, a.Assets.Data, &random)
		s.Name, s.FileName = "Old", "Old"
		r, err := newgame.MakePlayers([]newgame.Choice{{Plays: newgame.PlaysStandardRace}}, nil, a.Assets.Data, &random)
		if err != nil {
			t.Fatal(err)
		}
		return s, r
	}()
	complains(t, a, "no folder", func() { a.createGame(filepath.Join(folder, "none"), settings, races, func() {}) })
	old := filepath.Join(folder, "Old.hst")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	readOnly(t, folder)
	complains(t, a, "a game that cannot be replaced", func() { a.createGame(folder, settings, races, func() {}) })
	writable(t, folder)
	if _, err := os.Stat(old); err != nil {
		t.Error("the old game is gone")
	}
}

func TestTurnTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	path := func(ext string) string { return filepath.Join(folder, "Tiny."+ext) }
	c := a.Game

	// what the player knows cannot be read
	if err := os.RemoveAll(path("h1")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path("h1"), 0o700); err != nil {
		t.Fatal(err)
	}
	complains(t, a, "history", func() { a.reopen(nil) })
	if a.Game != c {
		t.Error("the turn is closed")
	}
	complains(t, a, "a new turn while the history cannot be written", a.takeNewTurn)
	complains(t, a, "saving before the turn", func() { a.Command(CmdGenerate) })
	complains(t, a, "waiting", a.waitForTurn)
	remove(t, path("h1"))

	// a message of the file is told after it was opened
	readOnly(t, folder)
	h, err := a.openHost()
	if err != nil {
		t.Fatal(err)
	}
	complains(t, a, "a turn that cannot be written", func() { a.makeTurns(h, 1, func(err error) { a.sayHost(err) }) })
	writable(t, folder)
	a.files.host, a.files.folder = nil, filepath.Join(folder, "none")
	if _, err := a.openHost(); err == nil {
		t.Error("a host without a folder")
	}
	a.files.folder = folder
	if h, err = a.openHost(); err != nil {
		t.Fatal(err)
	}
	remove(t, path("hst"))
	complains(t, a, "no host file", func() { a.Command(CmdGenerate) })
}

func TestWaiting(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	host := mustOpenHost(t, a, folder, "Three")
	next := func() {
		t.Helper()
		if err := host.Generate(time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	a.openPath(filepath.Join(folder, "Three.m1"))

	// the next turn comes while the player is asked whether to take back the orders
	a.Command(CmdWait)
	push(t, a, "Stop Waiting")
	next()
	push(t, a, "Yes")
	says(t, a, a.Text(395), "OK")
	if onlyWindow(t, a); year(a) != 2401 {
		t.Error("year", year(a))
	}

	// or before: then the button does nothing, and the clock takes the turn
	a.Command(CmdWait)
	d := top(t, a)
	next()
	push(t, a, "Stop Waiting")
	if a.Stack.Top() != widget.Widget(d) {
		t.Fatalf("a question: %q", written(a))
	}
	hurry(t, a)
	says(t, a, a.Text(694), "OK")
	if year(a) != 2402 {
		t.Error("year", year(a))
	}

	// the orders cannot be taken back
	a.Command(CmdWait)
	push(t, a, "Stop Waiting")
	readOnly(t, folder)
	complains(t, a, "taking back", func() { push(t, a, "Yes") })
	writable(t, folder)
}

func TestSmallDrawing(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	(&emptyPane{}).layout(image.Rect(0, 0, 1, 1))
	c := a.Game
	c.Show(engine.ObjectFleet, 3)
	empty := *c.Game.FleetByID(3)
	empty.ShipCount = [engine.ShipDesignsPerPlayer]uint16{}
	drawn := 0
	canvas := &widget.Canvas{Image: ebiten.NewImage(100, 100), Scale: 1, OnFill: func(image.Rectangle, color.Color) { drawn++ }}
	if a.drawFleet(canvas, image.Pt(5, 5), &empty, false); drawn != 0 {
		t.Error("a fleet without ships is drawn")
	}
	if a.main().scanner.drawCount(canvas, engine.Point{X: 1, Y: 1}, image.Pt(5, 5)); drawn != 0 {
		t.Error("a number where no fleet is")
	}
	a.ShowGame(nil, "")
	var texts []string
	quiet := &widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnText: func(_ image.Point, s string) { texts = append(texts, s) }}
	a.main().info.Draw(quiet)
	if a.messagePane.Draw(quiet); len(texts) != 0 {
		t.Errorf("without a game the panes say %q", texts)
	}
}

// afterWork lets the work in the background end, does something, and only then shows the result.
func afterWork(t *testing.T, a *App, do func()) {
	t.Helper()
	ready := func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.todo) > 0
	}
	for end := time.Now().Add(60 * time.Second); !ready(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the work does not end")
		}
	}
	do()
}

func TestAutoGenerateTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	hst := filepath.Join(folder, "Three.hst")
	good, err := os.ReadFile(hst)
	if err != nil {
		t.Fatal(err)
	}
	a.openPath(hst)
	button(top(t, a), idHostAuto).OnClick()
	if err := os.WriteFile(hst, good[:20], 0o600); err != nil {
		t.Fatal(err)
	}
	waiting := top(t, a)
	a.Say(4) // nothing is looked at behind another window
	for _, w := range waiting.Kids {
		if c, ok := w.(*clock); ok {
			c.run()
		}
	}
	if n := len(a.Stack.Layers()); n != 3 {
		t.Fatalf("%d windows: %q", n, written(a))
	}
	push(t, a, "OK")
	complains(t, a, "a damaged host file", func() { hurry(t, a) })
	onlyWindow(t, a)
	if err := os.WriteFile(hst, good, 0o600); err != nil {
		t.Fatal(err)
	}

	// the mark cannot be taken away after the turn of the command line
	submitAll(t, folder)
	a.openPath(hst)
	a.line.generate = true
	button(top(t, a), idHostAuto).OnClick()
	hurry(t, a)
	afterWork(t, a, func() { readOnly(t, folder) })
	complains(t, a, "a mark that stays", func() { update(t, a) })
	writable(t, folder)
	if !a.leaving {
		t.Error("the command line does not end")
	}
	a.line.generate, a.leaving = false, false

	// a host that another program has open is opened after a question
	h := mustOpenHost(t, a, folder, "Three")
	if err := h.MarkInUse(true); err != nil {
		t.Fatal(err)
	}
	opened := false
	a.openAsHost(folder, "Three", func(*host.Game) { opened = true })
	push(t, a, "No")
	if opened {
		t.Error("No opens it")
	}
	a.openAsHost(folder, "Three", func(*host.Game) { opened = true })
	push(t, a, "Yes")
	if !opened {
		t.Error("Yes does not open it")
	}
}

func TestGenerateTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	settings, races := func() (newgame.Settings, []engine.Player) {
		random := a.files.random
		s, _ := newgame.SimpleSettings(0, 0, a.Assets.Data, &random)
		s.Name, s.FileName = "Tiny", "Tiny"
		r, err := newgame.MakePlayers([]newgame.Choice{{Plays: newgame.PlaysStandardRace}, {Plays: newgame.PlaysComputer}}, nil, a.Assets.Data, &random)
		if err != nil {
			t.Fatal(err)
		}
		return s, r
	}()
	path := func(ext string) string { return filepath.Join(folder, "Tiny."+ext) }

	// the new game cannot be read
	a.createGame(folder, settings, races, func() {})
	afterWork(t, a, func() { unreadable(t, path("x1")) })
	complains(t, a, "orders that cannot be read", func() { update(t, a) })
	if a.Game != nil {
		t.Error("a game is open")
	}
	remove(t, path("x1"))

	// the new turn cannot be written: the program says so, and that the turn cannot be opened
	a.openPath(path("m1"))
	if a.Game == nil {
		t.Fatalf("no game: %q", written(a))
	}
	remove(t, path("m1"))
	if err := os.MkdirAll(filepath.Join(path("m1"), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.Command(CmdGenerate)
	until(t, a, "the end", idle(a))
	if n := len(a.Stack.Layers()); n != 3 {
		t.Fatalf("%d windows: %q", n, written(a))
	}
	push(t, a, "OK")
	push(t, a, "OK")
	if year(a) != 2400 {
		t.Error("year", year(a))
	}
}

func TestOrdersOfTheFuture(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	turn := filepath.Join(folder, "Three.m1")
	old, err := os.ReadFile(turn)
	if err != nil {
		t.Fatal(err)
	}
	if err := mustOpenHost(t, a, folder, "Three").Generate(time.Now()); err != nil {
		t.Fatal(err)
	}
	a.openPath(turn)
	if err := a.saveTurn(true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(turn, old, 0o600); err != nil {
		t.Fatal(err)
	}
	a.reopen(nil)
	if a.Game == nil || year(a) != 2400 || len(a.Stack.Layers()) != 2 {
		t.Fatalf("no message: %q", written(a))
	}
	says(t, a, a.fileText(files.MsgFromTheFuture, "Three.x1"), "OK")
}

func TestOpenOwnRace(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdNew)
	button(top(t, a), idCustomize).OnClick()
	field(top(t, a), idRaceName).SetText("Mine")
	field(top(t, a), idPluralName).SetText("Mines")
	page(t, a, pageFinish)
	write(t, a, "mine")
	push(t, a, "Save")
	button(top(t, a), idAdvanced).OnClick()
	page(t, a, pageNext)
	var fresh, open *widget.MenuItem
	var search func(items []widget.MenuItem)
	search = func(items []widget.MenuItem) {
		for n := range items {
			if items[n].Text == a.Text(766) {
				open = &items[n]
			}
			if items[n].Text == a.Text(765) {
				fresh = &items[n]
			}
			search(items[n].Items)
		}
	}
	search(menuOf(t, a, 1))
	if open == nil || fresh == nil {
		t.Fatal("the menu cannot open or make a race")
	}
	race, err := os.ReadFile(filepath.Join(folder, "mine.r1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "other.r1"), race, 0o600); err != nil {
		t.Fatal(err)
	}
	open.Action()
	write(t, a, "other.r1")
	push(t, a, "Open")
	if got := strings.Join(written(a), "|"); !strings.Contains(got, "other.r1") {
		t.Errorf("the race is not in the list: %q", got)
	}

	fresh.Action()
	field(top(t, a), idRaceName).SetText("Third")
	field(top(t, a), idPluralName).SetText("Thirds")
	page(t, a, pageFinish)
	write(t, a, "third")
	push(t, a, "Save")
	if got := strings.Join(written(a), "|"); !strings.Contains(got, "third.r1") {
		t.Errorf("the new race is not in the list: %q", got)
	}

	// a game without a title is called as its file
	n := &newGame{wizard: wizard{a: a}, players: []newgame.Choice{{Plays: newgame.PlaysStandardRace}}}
	random := a.files.random
	n.settings, _ = newgame.SimpleSettings(0, 0, a.Assets.Data, &random)
	n.settings.Name = ""
	n.askName(nil)
	write(t, a, "Plain")
	push(t, a, "Save")
	until(t, a, "the game", idle(a))
	if a.Game == nil || client.Text(a.Game.Game.Header.GameName[:]) != "Plain" {
		t.Errorf("the name of the game: %q", written(a))
	}
	own := &newGame{wizard: wizard{a: a}, own: []ownRace{{race: newgame.StandardRace(2, a.Assets.Data)}}}
	if got := own.choiceText(newgame.Choice{Plays: newgame.PlaysOwnRace}); got != a.Text(767, "Insectoids") {
		t.Errorf("an own race without a file: %q", got)
	}
}

func TestSmallThings(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	c := a.Game
	info := a.main().info
	info.title = strings.Repeat("Long ", 40)
	short := ""
	a.main().info.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnText: func(_ image.Point, s string) {
		if strings.HasPrefix(s, "Long") {
			short = s
		}
	}})
	if short == "" || bold.Width(short) > info.Rect.Dx()-8-24 || !strings.HasPrefix(info.title, short) {
		t.Errorf("the long title is %q", short)
	}

	// the value after terraforming, when that is poor
	home := *c.Game.PlanetByID(c.Me().HomePlanetID)
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitJackOfAllTrades
	c.Me().EnvLow, c.Me().EnvCenter, c.Me().EnvHigh = [3]int8{20, 20, 20}, [3]int8{40, 40, 40}, [3]int8{60, 60, 60}
	poor := false
	for n := range 27000 {
		env := [3]uint8{uint8(50 + n%30), uint8(50 + n/30%30), uint8(50 + n/900)}
		home.EnvCurrent, home.EnvOriginal = env, env
		best := c.Game.PlanetValueFor(&home, c.Player)
		if best <= 0 || best > 10 || best <= engine.PlanetValue(&home, c.Me()) {
			continue
		}
		if poor {
			break
		}
		want := client.Format(" (%d%%)", best)
		b := &bars{app: a, planet: &home}
		b.Canvas = &widget.Canvas{Image: ebiten.NewImage(300, 100), Scale: 1, OnStyle: func(s string, st widget.Style) { poor = poor || s == want && st.Color == olive }}
		b.drawValue(10)
	}
	if !poor {
		t.Error("no poor value is olive")
	}

	// the arrow over an open report
	a.Command(CmdPlanets)
	r := a.reports.open.Rect
	if got := a.main().cursor(middle(r)); got != "" {
		t.Error("the pointer over a report is", got)
	}
	a.reports.open.close()

	// keys go nowhere without the message pane
	a.messagePane = newEmptyPane()
	if a.main().Shortcut(a.Stack, widget.Event{Kind: widget.KeyDown, Key: widget.KeySpace}) {
		t.Error("the space bar is used")
	}

	// a button of the toolbar is down while the mouse holds it
	bar := a.main().toolbar
	at := middle(bar.place(toolIdle))
	light := func() (all []image.Rectangle) {
		bar.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnFill: func(r image.Rectangle, col color.Color) {
			if col == widget.Light {
				all = append(all, r)
			}
		}})
		return all
	}
	before := light()
	*in = events{{Kind: widget.PointerDown, Pos: at}}
	update(t, a)
	if held := light(); bar.held != toolIdle || slices.Equal(held, before) {
		t.Error("the button does not go down")
	}
	*in = events{{Kind: widget.PointerUp, Pos: image.Pt(5, 300)}}
	update(t, a)
}

func TestReportColumns(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	c := a.Game
	a.Command(CmdPlanets)
	w := a.reports.open
	all := w.across.Max
	w.Hidden = 1 << client.PlanetColValue
	if w.arrange(); w.across.Max >= all {
		t.Errorf("a hidden column needs room: %d and %d", w.across.Max, all)
	}
	w.Hidden = 0
	w.Rect = image.Rect(0, 0, 2000, 700)
	w.arrange()
	p := w.Planet(0)
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitJackOfAllTrades
	c.Me().EnvLow, c.Me().EnvCenter, c.Me().EnvHigh = [3]int8{20, 20, 20}, [3]int8{40, 40, 40}, [3]int8{60, 60, 60}
	p.EnvCurrent, p.EnvOriginal = [3]uint8{60, 60, 60}, [3]uint8{60, 60, 60}
	value := client.Format("%d%%", engine.PlanetValue(p, c.Me()))
	yellow := false
	w.drawCell(&widget.Canvas{Image: ebiten.NewImage(300, 40), Scale: 1, OnStyle: func(s string, st widget.Style) {
		yellow = yellow || s == value && st.Color == darkYellow
	}}, image.Rect(0, 0, 200, 20), 0, client.PlanetColValue)
	if !yellow {
		t.Error("a poor value is not yellow:", value)
	}

	got := asked(a)
	p.SetDefenses(0)
	if p.Defenses() != 0 {
		t.Fatal("there are defences")
	}
	w.click(widget.Event{Kind: widget.PointerDown, Pos: cellAt(t, a, 0, client.PlanetColDefenses)})
	if len(*got) != 0 {
		t.Error("no defences show", *got)
	}
}

func TestScoreMarks(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	c := a.Game
	for n := range c.Game.Scores {
		c.Game.Scores[n].IDFlags |= engine.ScoreValid | engine.ScoreWinner
		for row := range client.ConditionRows {
			c.Game.Scores[n].IDFlags |= engine.ScoreMetPlanets << row
		}
	}
	for n := range c.Game.Header.VictoryConditions {
		c.Game.Header.VictoryConditions[n] |= 0x80
	}
	a.Command(CmdScore)
	push(t, a, "Switch")
	blues := 0
	a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnFill: func(_ image.Rectangle, col color.Color) {
		if col == blue {
			blues++
		}
	}})
	if blues == 0 {
		t.Error("the winner has no blue marks")
	}

	// the numbers beside a chart end below its title; without any there is none
	push(t, a, "Switch")
	c.Extras.ScoreHistory = [len(c.Extras.ScoreHistory)][]engine.ScoreRecord{}
	c.Extras.ScoreHistory[0] = []engine.ScoreRecord{{Rank: 0, Score: 100}, {Rank: 1, Score: 1001}}
	if got := written(a); !slices.Contains(got, "900") {
		t.Errorf("no numbers in %q", got)
	}
	c.Extras.ScoreHistory[0] = nil
	a.Stack.Top().Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnText: func(_ image.Point, s string) {
		if s == "900" {
			t.Error("a number without a curve:", s)
		}
	}})
	if len(c.Chart(client.ScoreScore).Curves[0]) != 0 {
		t.Error("there is a curve")
	}
}

func TestRaceWizardViews(t *testing.T) {
	a, _ := newProgram(t)
	race := newgame.StandardRace(0, a.Assets.Data)
	race.Name, race.Attrs[engine.RaceAttrPrimaryTrait] = [len(race.Name)]byte{}, engine.TraitAlternateReality
	race.EnvLow[0], race.EnvCenter[0], race.EnvHigh[0] = -1, -1, -1
	w := client.NewRaceWizard(race, a.Assets.Data)
	seen := &raceWizard{wizard: wizard{a: a}, RaceWizard: w, viewOnly: true}
	if seen.rangeBar(1).Handle(nil, widget.Event{Kind: widget.PointerDown}) {
		t.Error("the range of a race that is only looked at can be moved")
	}
	a.runRaceWizard(w, false, "", nil)
	if name := field(top(t, a), idRaceName).Text(); name != "Humanoid" {
		t.Errorf("a race without a name is called %q", name)
	}
	for range 3 {
		page(t, a, pageNext)
	}
	if !w.IsImmune(0) || w.IsImmune(1) {
		t.Fatal("the race is not immune")
	}
	coloured := map[color.Color]int{}
	a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnFill: func(_ image.Rectangle, col color.Color) { coloured[col]++ }})
	if coloured[environmentBars[0][0]] != 0 || coloured[environmentBars[1][0]] == 0 {
		t.Error("the bar of the immune axis is painted, or the other is not")
	}
	page(t, a, pageNext)
	expect(t, a, a.Text(256)) // what a starbase makes, in place of the people
	grey := 0
	a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnStyle: func(s string, st widget.Style) {
		if st.Color == widget.Shadow {
			grey++
		}
	}})
	if grey == 0 {
		t.Error("the factories of a race in starbases are not grey")
	}
}

func TestTutorialBranches(t *testing.T) {
	a, in, _ := newTutor(t)
	file := a.files.path("m1")
	if a.Command(CmdPlanets); !a.tutorial.look() || !a.tutorial.run.Screen.Report {
		t.Error("the tutorial does not see the report")
	}
	a.reports.open.close()
	c := a.Game
	if n := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.Owner == c.Player }); n < 0 {
		t.Fatal("no fleet")
	} else {
		c.Show(engine.ObjectFleet, c.Game.Fleets[n].ID)
		a.Refresh()
	}
	in.button(t, a, "Cargo")
	if a.tutorial.look(); !a.tutorial.run.Screen.Cargo || a.tutorial.run.Screen.Split {
		t.Errorf("the tutorial does not see that cargo is moved: %+v", a.tutorial.run.Screen)
	}
	a.Stack.Close(a.Stack.Top())
	a.Command(CmdShipDesign)
	if a.tutorial.look(); a.tutorial.run.Screen.Designer == (client.DesignerScreen{}) {
		t.Error("the tutorial does not see the designer")
	}
	a.Stack.Close(a.Stack.Top())

	// the last step ends it, and an ordinary turn follows
	a.Game.Game.Header.Turn = 36
	a.tutorial.run.Step, a.tutorial.run.YearDone = client.EndOfTutorial, true
	ordinary := false
	a.tutorialGenerate(func() { ordinary = true })
	if !ordinary || a.tutorial != nil || len(a.Stack.Floats) != 0 {
		t.Error("the tutorial goes on after its last step")
	}
	a.endTutorial(true) // nothing is left to end

	// its game is open without it: the command brings the window
	a, _ = newProgram(t)
	a.openPath(file)
	a.tutorial, a.Stack.Floats = nil, nil
	if a.Game == nil {
		t.Fatalf("the game is not open: %q", written(a))
	}
	a.Command(CmdTutorial)
	if a.tutorial == nil || a.tutorial.window.Hidden || a.tutorial.run.Client != a.Game {
		t.Fatal("the tutorial does not start")
	}

	// the browser stays when it ends, and the last years do not ask
	a.Command(CmdBrowser)
	a.Game.Game.Header.Turn = 30
	left := false
	a.leaveTutorial(func() { left = true })
	if !left || a.tutorial != nil || len(a.Stack.Floats) != 0 || !a.isOpen("128") {
		t.Error("the tutorial is not left, or the browser is gone:", len(a.Stack.Floats))
	}

	// after its last year there is nothing to begin
	a.newTutorial()
	a.Game.Game.Header.Turn = 60
	if a.tutorial.begin(); a.tutorial != nil {
		t.Error("the tutorial begins after its end")
	}
}

func TestTutorialKeepsOldOrders(t *testing.T) {
	a, in, _ := newTutor(t)
	playYear(t, a, in)
	if err := os.MkdirAll(filepath.Join(a.files.path("x1"), "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.Command(CmdGenerate)
	until(t, a, "the end of the work", idle(a))
	if n := len(a.Stack.Layers()); n < 2 {
		t.Errorf("no message: %q", written(a))
	}
}

func TestMergeRefused(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	fleet := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool {
		c.Show(engine.ObjectFleet, f.ID)
		return f.Owner == c.Player && c.ID == f.ID && len(c.MergeChoice()) > 2
	})
	if fleet < 0 {
		t.Fatal("no fleet to merge")
	}
	fleets := len(c.Game.Fleets)
	a.newTutorial()
	a.tutorial.run.Client = c
	a.mergeFleets()
	in.button(t, a, "Unselect All")
	in.button(t, a, "OK")
	says(t, a, a.Text(512), "OK") // not in this year
	a.tutorial = nil
	in.button(t, a, "Select All") // QUIRK: these fleets do not come back
	in.button(t, a, "OK")
	if len(c.Game.Fleets) != fleets {
		t.Error("fleets are merged that had been taken off")
	}
	onlyWindow(t, a)
}

// submitAll turns in for both people of a game.
func submitAll(t *testing.T, folder string) {
	t.Helper()
	for _, player := range []string{"m1", "m2"} {
		b, _ := newProgram(t)
		b.openPath(filepath.Join(folder, "Three."+player))
		if err := b.saveTurn(true); err != nil {
			t.Fatal(err)
		}
	}
}
