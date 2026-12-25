package ui

import (
	"image"
	"os"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// newTutor starts the tutorial with a new game.
func newTutor(t *testing.T) (*App, *events, string) {
	t.Helper()
	a, in := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdTutorial)
	until(t, a, "the game of the tutorial", func() bool { return a.Game != nil && !a.files.busy })
	update(t, a)
	return a, in, folder
}

// tutorPress clicks a button of the tutorial's window.
func tutorPress(t *testing.T, a *App, in *events, id int) {
	t.Helper()
	in.press(t, a, widget.Event{Pos: middle(button(a.tutorial.window, id).Rect)})
}

const (
	tutorHide, tutorPanic = 2, 2503
	never, redo, complete = 2, 2505, 2506
)

// playYear lets the program do the present year.
func playYear(t *testing.T, a *App, in *events) {
	t.Helper()
	tutorPress(t, a, in, tutorPanic)
	button(top(t, a), complete).OnClick()
	update(t, a)
	if !a.tutorial.run.YearDone {
		t.Fatalf("year %d is not done: step %d", year(a), a.tutorial.run.Step)
	}
}

// TestTutorialWindow plays the first steps as a player does.
func TestTutorialWindow(t *testing.T) {
	a, in, _ := newTutor(t)
	tut := a.tutorial
	if tut == nil || tut.window.Hidden || year(a) != 2400 || a.Settings.ScanZoom != client.Zoom100+1 || !a.Game.Game.TutorialRuns {
		t.Fatal("the tutorial does not run")
	}
	expect(t, a, a.Text(1213, 1))
	at := func(what string, step, paragraph int) {
		t.Helper()
		update(t, a)
		if tut.run.Step != step || tut.run.Paragraph != paragraph {
			t.Errorf("%s: step %d, paragraph %d; want %d, %d", what, tut.run.Step, tut.run.Paragraph, step, paragraph)
		}
	}
	c := a.Game
	pane := a.messagePane.(*messagePane)
	in.press(t, a, widget.Event{Pos: middle(pane.next.Rect), Shift: true})
	at("the messages are read", 8, 11)
	expect(t, a, a.Text(1213, 2))

	send := func(fleet uint16, planet int) {
		t.Helper()
		show(a, engine.ObjectFleet, fleet)
		if !c.AddWaypoint(c.Game.Positions[planet]) {
			t.Fatal("no waypoint")
		}
		a.done(nil)
	}
	const first, second, third, fourth, fifth = 0, 1, 2, 3, 4
	const prune, alexander, planet90210 = 12, 15, 16
	show(a, engine.ObjectFleet, first)
	at("the first fleet is shown", 8, 15)
	send(first, prune)
	at("the first fleet is sent", 16, 18)
	send(second, planet90210)
	at("the second fleet is sent", 24, 25)
	for n, fleet := range []uint16{third, fourth, fifth} {
		show(a, engine.ObjectFleet, fleet)
		at("a fleet is shown", 24, 27+2*n)
	}
	send(fifth, alexander)
	at("the fifth fleet is sent", 32, 32)
	a.showInfo(subject{Kind: subjectFleet, Fleet: &c.Fleet}, image.Pt(300, 300))
	in.press(t, a, widget.Event{Pos: image.Pt(300, 300)})
	at("the ship is looked at", 32, 37)
	a.Command(CmdResearch)
	at("the research is shown", 32, 38)
	in.key(t, a, widget.Event{Key: widget.KeyEscape})

	// a turn that is not finished is not generated
	a.Command(CmdGenerate)
	says(t, a, a.Text(486), "OK")
	if a.tutorialAllows(client.DesignDelete) {
		t.Error("a design may be deleted")
	}
	says(t, a, a.Text(493), "OK")
	if a.tutorialAllowsMerge(nil) {
		t.Error("fleets may be merged")
	}
	says(t, a, a.Text(512), "OK")

	// the window can be hidden
	tutorPress(t, a, in, tutorHide)
	says(t, a, a.Text(1291), "OK")
	if !tut.window.Hidden {
		t.Error("the window is still there")
	}
	a.Command(CmdTutorial)
	if tut.window.Hidden {
		t.Error("the command does not show it again")
	}
	tutorPress(t, a, in, tutorHide)
	onlyWindow(t, a) // it says so only once
	a.Command(CmdTutorial)

	tutorPress(t, a, in, tutorPanic)
	buttons := ofType[*widget.Button](t, a)
	for _, l := range ofType[*widget.Label](t, a) { // each explains the button beside it
		if !slices.ContainsFunc(buttons, func(b *widget.Button) bool { return b.Rect.Min.Y < l.Rect.Max.Y && l.Rect.Min.Y < b.Rect.Max.Y }) {
			t.Errorf("no button for %q", l.Text)
		}
	}
	button(top(t, a), never).OnClick()
	onlyWindow(t, a)
	tutorPress(t, a, in, tutorPanic)
	button(top(t, a), redo).OnClick()
	update(t, a)
	if c = a.Game; tut.run.Step != 0 || len(c.Log()) != 0 || len(c.Game.FleetByID(first).Waypoints) != 1 || tut.window.Hidden {
		t.Error("the year does not begin again:", tut.run.Step, len(c.Log()))
	}
}

// TestTutorialYears: the turns come with the program, and the game goes on when it is opened again.
func TestTutorialYears(t *testing.T) {
	a, in, folder := newTutor(t)
	a.Settings.Productions = nil
	for want := 2401; want <= 2403; want++ {
		playYear(t, a, in)
		a.Command(CmdGenerate)
		until(t, a, "the next year", idle(a))
		update(t, a)
		if year(a) != want || a.tutorial == nil || a.tutorial.window.Hidden || a.tutorial.run.YearDone {
			t.Fatalf("year %d and not %d: %q", year(a), want, written(a))
		}
	}
	step := a.tutorial.run.Step

	// leaving asks
	a.Command(CmdClose)
	says(t, a, a.Text(485), "No")
	if a.Game == nil || a.tutorial == nil {
		t.Fatal("closed after No")
	}
	a.Command(CmdClose)
	says(t, a, a.Text(485), "Yes")
	until(t, a, "the end", func() bool { return a.Game == nil })
	if a.tutorial != nil || len(a.Stack.Floats) != 0 {
		t.Error("the tutorial still runs")
	}

	// it goes on where it was
	a.Command(CmdTutorial)
	says(t, a, a.Text(484), "No")
	update(t, a)
	if a.Game == nil || year(a) != 2403 || a.tutorial == nil || a.tutorial.run.Step != step {
		t.Fatalf("the game does not go on: %q", written(a))
	}
	a.leaveTutorial(func() {})
	says(t, a, a.Text(485), "Yes")
	if a.tutorial != nil || a.Game.Game.Header.Options()&engine.GameTutorial != 0 {
		t.Error("the game is still that of the tutorial")
	}

	// from the open ordinary game to a new one
	a.Command(CmdTutorial)
	says(t, a, a.Text(484), "Yes")
	until(t, a, "the new game", func() bool { return a.Game != nil && !a.files.busy })
	update(t, a)
	if year(a) != 2400 || a.tutorial == nil {
		t.Error("the tutorial does not begin again")
	}
	if names, err := os.ReadDir(folder); err != nil || len(names) < 3 {
		t.Error(names, err)
	}

	// a turn of the tutorial starts it by itself
	c, name := a.Game, a.GameName
	a.endTutorial(true)
	c.Game.Header.Flags80 |= engine.GameTutorial
	a.ShowGame(c, name)
	if a.tutorial == nil || a.tutorial.run.Client != c {
		t.Error("the tutorial does not start with its turn")
	}
	// and another game ends it
	c.Game.Header.Flags80 &^= engine.GameTutorial
	if a.ShowGame(c, name); a.tutorial != nil {
		t.Error("the tutorial runs in another game")
	}
}

// TestTutorialEnd goes to the last years, from where the game is an ordinary one.
func TestTutorialEnd(t *testing.T) {
	a, in, _ := newTutor(t)
	late, ok := client.TutorialTurn(a.Assets.Data, 34)
	if !ok {
		t.Fatal("no turn")
	}
	if err := os.WriteFile(a.files.path("m1"), late, 0o600); err != nil {
		t.Fatal(err)
	}
	a.reopen(nil)
	update(t, a)
	for a.Game.Game.Header.Turn < 36 {
		playYear(t, a, in)
		before := year(a)
		a.Command(CmdGenerate)
		until(t, a, "the next year", idle(a))
		update(t, a)
		if year(a) != before+1 || a.tutorial == nil {
			t.Fatalf("year %d follows %d: %q", year(a), before, written(a))
		}
	}
	playYear(t, a, in)
	a.Command(CmdGenerate)
	until(t, a, "the year that the host makes", idle(a))
	update(t, a)
	if year(a) != 2437 {
		t.Fatalf("year %d: %q", year(a), written(a))
	}
	left := false
	a.leaveTutorial(func() { left = true }) // the last years do not ask
	if !left || a.tutorial != nil {
		t.Error("the tutorial is not left")
	}
}

func TestTutorialSettings(t *testing.T) {
	a, _ := newProgram(t)
	mine := []ProductionPreset{{Kind: 7}, {}, {}, {}}
	a.Settings.ScanMode, a.Settings.ScanZoom, a.Settings.Toolbar, a.Settings.Productions = 1249, client.Zoom100, false, mine
	a.Settings.ReportSorts = map[string]Sort{fleetReportSort: {Column: 3}}
	a.newTutorial()
	s := &a.Settings
	if s.ScanMode != 1248 || !s.Toolbar || s.ReportSorts[fleetReportSort].Column != client.FleetColID || s.Productions[0].Kind != 0 || mine[0].Kind != 7 {
		t.Errorf("the settings of the tutorial are %+v", s)
	}
	run := a.tutorial.run
	run.SetTemplate(gamedata.Queue{Kind: 2, Count: 1})
	if q, ok := run.Template(); !ok || q.Kind != 2 || q.Count != 1 {
		t.Error("the template is", q)
	}
	s.Transports = nil
	if _, _, ok := run.Orders(); ok {
		t.Error("there are orders")
	}
	run.SetOrders("Haul", [5]uint16{1, 2, 3})
	if name, orders, ok := run.Orders(); !ok || name != "Haul" || orders != [5]uint16{1, 2, 3} {
		t.Error("the orders are", name, orders)
	}
	run.Warn(486)
	says(t, a, a.Text(486), "OK")
	a.endTutorial(true)
	if s.ScanMode != 1249 || s.Toolbar || !slices.EqualFunc(s.Productions, mine, func(x, y ProductionPreset) bool { return x.Kind == y.Kind }) || s.ReportSorts[fleetReportSort].Column != 3 {
		t.Errorf("the settings do not come back: %+v", s)
	}
	a.newTutorial()
	if q, _ := a.tutorial.queue(); q.Kind != 2 || q.Count != 1 {
		t.Error("the template of the tutorial is forgotten:", q)
	}
	s.Productions = nil
	if _, ok := a.tutorial.queue(); ok {
		t.Error("a template of nothing")
	}
}

// TestTutorialTrouble: files that are missing, damaged or cannot be written.
func TestTutorialTrouble(t *testing.T) {
	a, in, folder := newTutor(t)
	turnFile := a.files.path("m1")
	good, err := os.ReadFile(turnFile)
	if err != nil {
		t.Fatal(err)
	}
	put := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	again := func() { // Redo Turn, which ends with a message
		t.Helper()
		game := a.Game
		tutorPress(t, a, in, tutorPanic)
		button(top(t, a), redo).OnClick()
		if a.Game != game || len(a.Stack.Layers()) != 2 {
			t.Fatalf("no message: %q", written(a))
		}
		push(t, a, "OK")
	}
	put(turnFile, good[:20])
	again()
	if err := os.Remove(turnFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(turnFile, 0o700); err != nil { // a file that cannot be read, nor written
		t.Fatal(err)
	}
	again()
	playedYear := func() {
		a.tutorial.run.YearDone = true
		a.tutorialGenerate(func() { t.Error("an ordinary turn is made") })
		until(t, a, "the end of the work", idle(a))
	}
	playedYear()
	if year(a) != 2400 || len(a.Stack.Layers()) != 2 {
		t.Fatalf("no message: %q", written(a))
	}
	push(t, a, "OK")
	if err := os.Remove(turnFile); err != nil {
		t.Fatal(err)
	}

	// without its host file the game does not go on as an ordinary one
	a.Game.Game.Header.Turn = 36
	a.tutorial.run.YearDone = true
	a.tutorial.run.Client = nil // no step is looked at
	a.files.host = nil          // it is opened again
	if err := os.Remove(a.files.path("hst")); err != nil {
		t.Fatal(err)
	}
	a.tutorialGenerate(func() { t.Error("an ordinary turn is made") })
	if len(a.Stack.Layers()) != 2 {
		t.Fatalf("no message: %q", written(a))
	}
	push(t, a, "OK")

	// a damaged game is made anew
	a.endTutorial(true)
	a.closeGame()
	put(turnFile, good[:20])
	a.Command(CmdTutorial)
	says(t, a, a.Text(484), "No")
	until(t, a, "the new game", func() bool {
		if d, ok := a.Stack.Top().(*widget.Dialog); ok && d.Title == "Stars!" {
			push(t, a, "OK") // what is wrong with the file
		}
		return a.Game != nil && !a.files.busy
	})
	if data, err := os.ReadFile(turnFile); err != nil || len(data) < len(good)/2 || year(a) != 2400 {
		t.Error("the game is not made anew in", folder, len(data), err)
	}
}
