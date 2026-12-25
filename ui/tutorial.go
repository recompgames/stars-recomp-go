package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// tutorial is the window that leads the player through the first 36 years of a small game.
type tutorial struct {
	app        *App
	run        *client.Tutorial
	window     *widget.Dialog
	seen       tutorialView
	firstClose bool
	again      bool // the year begins again and is done for the player, or not

	// the settings of the player, which come back at the end
	view     uint16
	zoom     int
	toolbar  bool
	template []ProductionPreset
	sort     Sort
}

// tutorialView is all that the steps look at. When it changes, the player did something.
type tutorialView struct {
	screen    client.TutorialScreen
	client    *client.Client
	place     client.Hit
	kind, id  uint16
	waypoint  uint16
	message   int
	filtered  bool
	filter    string
	orders    int
	lastOrder string
	template  string
	set       string
}

const (
	tutorialPlace    = "tutorial_place" // in Settings.Extra
	tutorialTemplate = "tutorial_template"
	fleetReportSort  = "fleets"
)

// isOpen tells whether a dialog of the original is on the screen.
func (a *App) isOpen(template string) bool {
	return slices.ContainsFunc(a.Stack.Windows(), func(w widget.Widget) bool {
		d, ok := w.(*widget.Dialog)
		return ok && d.Template == template
	})
}

// startTutorial begins the tutorial, or shows its window again.
func (a *App) startTutorial() {
	if a.tutorial != nil && a.tutorial.run.Client != nil {
		a.tutorial.window.Hidden = false
		return
	}
	begin := func() {
		if a.tutorial == nil { // there is one when its game could not be made the last time
			a.newTutorial()
		}
		if a.Game != nil {
			a.tutorial.begin()
			return
		}
		a.openTutorialGame()
	}
	if a.Game != nil && a.Game.Game.Header.Options()&engine.GameTutorial == 0 {
		a.closeTurn(func() {
			a.closeGame()
			begin()
		})
		return
	}
	begin()
}

// newTutorial keeps the settings of the player and sets what the tutorial expects.
func (a *App) newTutorial() {
	const firstView = 1248
	s := &a.Settings
	t := &tutorial{app: a, firstClose: true, view: s.ScanMode, zoom: s.ScanZoom, toolbar: s.Toolbar, template: s.Productions, sort: s.ReportSorts[fleetReportSort]}
	t.run = &client.Tutorial{Warn: func(text int) { a.Say(text) }, Template: t.queue, SetTemplate: t.setQueue, Orders: t.orders, SetOrders: t.setOrders}
	a.tutorial = t
	s.ScanMode, s.Toolbar = firstView, true
	s.ScanZoom = client.Zoom100
	for _, width := range [...]int{800, 1024, 1280} { // the larger the screen, the larger the map
		if a.Stack.Size.X >= width {
			s.ScanZoom++
		}
	}
	if s.ReportSorts == nil {
		s.ReportSorts = map[string]Sort{}
	}
	s.ReportSorts[fleetReportSort] = Sort{Column: client.FleetColID}
	var queue gamedata.Queue
	json.Unmarshal([]byte(s.Extra[tutorialTemplate]), &queue) // without one the queue is empty
	t.setQueue(queue)
	t.makeWindow()
}

// queue is the default production template.
func (t *tutorial) queue() (q gamedata.Queue, ok bool) {
	set := t.app.Settings.Productions
	if len(set) == 0 {
		return q, false
	}
	q.Kind, q.Count = set[0].Kind, uint8(copy(q.Items[:], set[0].Items))
	return q, true
}

func (t *tutorial) setQueue(q gamedata.Queue) {
	s := &t.app.Settings
	s.Productions = slices.Clone(s.Productions)
	if len(s.Productions) == 0 {
		s.Productions = make([]ProductionPreset, presets)
	}
	s.Productions[0].Kind, s.Productions[0].Items = q.Kind, slices.Clone(q.Items[:min(int(q.Count), len(q.Items))])
}

// orders is the first set of cargo orders of the player.
func (t *tutorial) orders() (name string, orders [5]uint16, ok bool) {
	if set := t.app.Settings.Transports; len(set) > 0 {
		return set[0].Name, set[0].Orders, set[0].Name != ""
	}
	return "", orders, false
}

func (t *tutorial) setOrders(name string, orders [5]uint16) {
	s := &t.app.Settings
	if len(s.Transports) == 0 {
		s.Transports = make([]TransportPreset, presets)
	}
	s.Transports[0] = TransportPreset{Name: name, Orders: orders}
}

// openTutorialGame goes on with the saved game of the tutorial or makes a new one.
func (a *App) openTutorialGame() {
	const fileName, startAnew = 482, 484
	folder, name := a.folder(), a.Text(fileName)
	anew := func() {
		s, races := client.NewTutorialGame(a.Assets.Data, &a.files.random)
		a.createGame(folder, s, races, func() {})
		a.tutorial.setQueue(gamedata.Queue{})
	}
	if findFile(folder, name, "xy") == "" {
		anew()
		return
	}
	d := widget.Message(a.Stack, "Stars!", a.Text(startAnew), []string{"Yes", "No"}, func(n int) {
		if n == 0 {
			anew()
			return
		}
		a.openTurn(folder, name, 0, nil)
		if a.Game == nil && !a.isOpen("140") {
			anew()
		}
	})
	d.Default = d.Cancel
}

// tutorialLoaded is called when a turn has been opened.
func (a *App) tutorialLoaded() {
	isTutorial := a.Game != nil && a.Game.Game.Header.Options()&engine.GameTutorial != 0 && a.Game.Player == 0
	switch t := a.tutorial; {
	case t == nil && isTutorial:
		a.newTutorial()
		a.applyTutorialView()
		a.tutorial.begin()
	case t == nil || a.Game == nil:
	case !isTutorial:
		a.endTutorial(true)
	case t.run.Client == nil:
		t.begin()
	default:
		t.open()
		t.look()
		t.run.Again(t.again)
		t.again = false
		t.show()
	}
}

// applyTutorialView shows an open turn with the settings of the tutorial.
func (a *App) applyTutorialView() {
	a.Game.Zoom = a.Settings.ScanZoom
	m := a.main()
	m.resize(a.Stack.Size)
	m.scanner.setRange()
	m.scanner.center(a.Game.At)
	a.Refresh()
}

func (t *tutorial) open() {
	t.run.Client = t.app.Game
	t.app.Game.Game.TutorialRuns = true
}

// begin looks for the step that the year has got to and shows the window.
func (t *tutorial) begin() {
	t.open()
	t.app.applyTutorialView()
	t.look()
	t.run.Start()
	if t.run.Over {
		t.app.endTutorial(false)
		return
	}
	t.app.Stack.Floats = append(t.app.Stack.Floats, &tutorialWatch{t: t}, t.window)
	t.show()
}

// show brings the window back with the present step.
func (t *tutorial) show() {
	const title = 1213
	if t.run.Over {
		t.app.endTutorial(false)
		return
	}
	t.window.Title = t.app.Text(title, t.run.Step/client.TutorialParagraphs+1)
	t.window.Hidden = false
}

// tutorialWatch sees that the player did something, also while the window is hidden.
type tutorialWatch struct {
	widget.Base
	t *tutorial
}

func (w *tutorialWatch) Draw(*widget.Canvas) {}
func (w *tutorialWatch) Tick(*widget.Stack) {
	if a := w.t.app; w.t.run.Client == a.Game && a.Game != nil && w.t.look() {
		a.tutorialStep()
	}
}

// look notes what the player sees, and tells whether that is something new.
func (t *tutorial) look() bool {
	a, c := t.app, t.run.Client
	s := client.TutorialScreen{
		View: a.Settings.ScanMode, Production: a.isOpen("93"), Research: a.isOpen("127"), Browser: a.isOpen("128"), Battle: a.isOpen("160"),
		Merge: a.isOpen("82"), Cargo: a.isOpen("91"), UnloadsExact: t.unloadsExact(),
	}
	s.Templates, s.OrderSets = a.isOpen("89") && s.Production, a.isOpen("89") && !s.Production
	const shipsTitle = 854
	s.Split = s.Cargo && slices.ContainsFunc(a.Stack.Layers(), func(w widget.Widget) bool {
		d, ok := w.(*widget.Dialog)
		return ok && d.Title == a.Text(shipsTitle)
	})
	if r := a.reports.shown(); r != nil {
		s.Report, s.ReportColumn, s.ReportCargo, s.ReportUpwards = true, r.Column, r.Cargo, r.Ascending
	}
	if a.designing != nil {
		s.Designer = a.designing()
	}
	t.run.Screen = s
	v := tutorialView{screen: s, client: c, place: c.Place, kind: c.Kind, id: c.ID, waypoint: c.Waypoint, message: c.Message, filtered: c.ShowFiltered,
		filter: string(c.Extras.Filter), orders: len(c.Log())}
	if v.orders > 0 {
		v.lastOrder = string(c.Log()[v.orders-1].Data)
	}
	queue, _ := t.queue()
	name, orders, _ := t.orders()
	v.template, v.set = fmt.Sprint(queue), fmt.Sprint(name, orders)
	changed := v != t.seen
	t.seen = v
	return changed
}

// unloadsExact: the tile for the task of a waypoint shows the action to unload an exact amount.
func (t *tutorial) unloadsExact() (found bool) {
	c := t.app.Game
	if c == nil || !c.HasFleet() {
		return false
	}
	widget.Walk(t.app.commandPane, func(w widget.Widget) {
		d, ok := w.(*widget.DropDown)
		for kind := range cargoNames {
			found = found || ok && d.Index == engine.OrderUnloadExact && slices.Equal(d.Rows, c.ActionNames(kind))
		}
	})
	return found
}

// tutorialStep looks how far the step is now.
func (a *App) tutorialStep() {
	t := a.tutorial
	if t == nil || t.run.Client == nil || t.run.Client != a.Game {
		return
	}
	t.look()
	if t.run.Next() || t.run.Over {
		t.show()
	}
}

// tutorialLooked is for windows that the tutorial wants the player to look at.
func (a *App) tutorialLooked() {
	if a.tutorial != nil {
		a.tutorial.run.Looked = true
		a.tutorialStep()
	}
}

// tutorialAllows tells whether the player may use a button of the ship designer (client.DesignDelete to
// client.DesignCancelEdit), and says why not.
func (a *App) tutorialAllows(action int) bool {
	if a.tutorial == nil {
		return true
	}
	a.tutorial.look()
	return a.tutorial.run.Allows(action)
}

// tutorialAllowsMerge is the same for the choice in the dialog that merges fleets.
func (a *App) tutorialAllowsMerge(chosen []bool) bool {
	return a.tutorial == nil || a.tutorial.run.AllowsMerge(chosen)
}

// leaveTutorial asks whether to end the tutorial, if it runs, and goes on with then.
func (a *App) leaveTutorial(then func()) {
	const lastYears, reallyLeave = 30, 485
	leave := func() {
		a.endTutorial(true)
		then()
	}
	switch {
	case a.tutorial == nil:
		then()
	case a.Game != nil && a.Game.Game.Header.Turn >= lastYears:
		leave()
	default:
		d := widget.Message(a.Stack, "Stars!", a.Text(reallyLeave), []string{"Yes", "No"}, func(n int) {
			if n == 0 {
				leave()
			}
		})
		d.Default = d.Cancel
	}
}

// endTutorial takes the window away. The game becomes an ordinary one.
func (a *App) endTutorial(restore bool) {
	t, s := a.tutorial, &a.Settings
	if t == nil {
		return
	}
	a.tutorial, a.Stack.Floats = nil, nil
	a.keepPlace(tutorialPlace, t.window.Rect)
	if a.Game != nil {
		a.Game.Game.TutorialRuns = false
		a.Game.Game.Header.Flags80 &^= engine.GameTutorial
	}
	if restore {
		queue, _ := t.queue()
		text, _ := json.Marshal(queue)
		a.setExtra(tutorialTemplate, string(text))
		s.ScanMode, s.ScanZoom, s.Toolbar, s.Productions = t.view, t.zoom, t.toolbar, t.template
		if t.sort.Column != s.ReportSorts[fleetReportSort].Column {
			s.ReportSorts[fleetReportSort] = t.sort
		}
		if a.Game != nil {
			a.applyTutorialView()
		}
	}
	a.files.random.SeedFromTime(uint32(time.Now().UnixMilli()), a.Assets.Data.Rules.RandomSeedValues)
	a.SaveSettings()
}

// ---- the window

func (t *tutorial) makeWindow() {
	const hide, hint, panicButton, howToReopen = 2, 118, 2503, 1291
	a := t.app
	d := a.dialog("2502")
	t.window = d
	button(d, hide).OnClick = func() {
		d.Hidden = true
		if t.firstClose {
			t.firstClose = false
			a.Say(howToReopen)
		}
	}
	button(d, hint).Hidden = true // it opens the help file of the original, which is not a part of the program
	button(d, panicButton).OnClick = t.panic
	page := &area{draw: t.draw}
	page.Rect = image.Rect(d.Rect.Min.X+line, d.Body().Min.Y+line/2, d.Rect.Max.X-line, button(d, hide).Rect.Min.Y-line)
	// the longest step decides how high the window is, because the letters are not as wide as those of the original
	short := 0
	for step := 0; step < client.EndOfTutorial; step += client.TutorialParagraphs {
		_, height := t.pieces(step, page.Rect.Inset(line/2))
		short = max(short, height+line-page.Rect.Dy())
	}
	d.Rect.Max.Y += short
	page.Rect.Max.Y += short
	for _, id := range [...]int{hide, panicButton} {
		b := button(d, id)
		b.Rect = b.Rect.Add(image.Pt(0, short))
	}
	behind(d, page)
	place := a.placeOf(tutorialPlace, d.Rect.Add(a.Stack.Size.Sub(d.Rect.Max)))
	widget.Move(d, place.Min.Sub(d.Rect.Min))
}

// tutorialPiece is a part of a paragraph that is in one line.
type tutorialPiece struct {
	span
	paragraph int
}

// pieces places the paragraphs of a step in r, and tells how high they are. One that starts with a capital starts a
// new line; a paragraph of one letter ends the step.
func (t *tutorial) pieces(step int, r image.Rectangle) (out []tutorialPiece, height int) {
	f := flow{left: r.Min.X, at: r.Min}
	for n := step; n < step+client.TutorialParagraphs; n++ {
		text := t.app.Assets.Data.TutorialText(n)
		if len(text) <= 1 {
			break
		}
		if n > step && unicode.IsUpper(rune(text[0])) {
			f.at = image.Pt(r.Min.X, f.at.Y+line+line/2)
		}
		f.out = nil
		f.wrap(client.Span{Text: text}, r.Max.X)
		for _, s := range f.out {
			out = append(out, tutorialPiece{s, n})
		}
	}
	return out, f.at.Y + line - r.Min.Y
}

// draw writes the step. The paragraph that is next has the colours of text and background exchanged.
func (t *tutorial) draw(c *widget.Canvas, r image.Rectangle) {
	c.Frame(r, widget.Shadow, widget.Light)
	pieces, _ := t.pieces(t.run.Step, r.Inset(line/2))
	for _, s := range pieces {
		style := widget.Style{}
		if s.paragraph == t.run.Paragraph {
			box(c, s.at.X, s.at.Y, style.Width(s.Text), line, widget.Black)
			style.Color = widget.Face
		}
		c.Text(s.at, s.Text, style)
	}
}

// panic lets the player begin the year again or have it done.
func (t *tutorial) panic() {
	const redo, complete = 2505, 2506
	d := t.app.dialog("2504")
	const helpText = 2 // explains a button that is left out
	labels := 0
	d.Kids = slices.DeleteFunc(d.Kids, func(w widget.Widget) bool {
		if _, ok := w.(*widget.Label); !ok {
			return false
		}
		labels++
		return labels == helpText+1
	})
	for id, play := range map[int]bool{redo: false, complete: true} {
		button(d, id).OnClick = func() {
			t.app.Stack.Close(d)
			t.restartYear(play)
		}
	}
	d.Show(t.app.Stack)
}

// restartYear opens the turn without the orders of the player, or with those that the program has for it.
func (t *tutorial) restartYear(play bool) {
	a := t.app
	f := client.Files{FromProgram: play}
	for _, part := range []struct {
		data *[]byte
		ext  string
	}{{&f.Universe, "xy"}, {&f.Turn, "m1"}, {&f.History, "h1"}} {
		data, err := a.files.optional(part.ext)
		if err != nil {
			a.sayError(err)
			return
		}
		*part.data = data
	}
	if play {
		f.Orders = client.TutorialPlay(a.Assets.Data, a.Game.Game.Header.Turn)
	}
	c, message, err := client.Open(f, a.tables())
	if err != nil {
		a.sayFile(message, a.files.about(message, 0))
		return
	}
	if play {
		c.StepMessage(true, true)
	}
	t.window.Hidden, t.again = true, play
	t.run.Step, t.run.Paragraph = 0, 0
	a.ShowGame(c, a.GameName)
}

// tutorialGenerate makes the next year of the tutorial. Its turns are not made but come with the program; then the
// game goes on as any other.
func (a *App) tutorialGenerate(ordinary func()) {
	const tasksLeft, lastTurn, hostFile = 486, 35, 37
	if a.tutorial == nil {
		ordinary()
		return
	}
	a.tutorialStep()
	t := a.tutorial
	if t == nil { // that was the last step
		ordinary()
		return
	}
	if !t.run.YearDone {
		a.Say(tasksLeft)
		return
	}
	t.window.Hidden = true
	turn := a.Game.Game.Header.Turn
	if turn > lastTurn {
		h, err := a.openHost()
		if err != nil {
			a.sayHost(err)
			return
		}
		h.TutorialRuns = true
		ordinary()
		return
	}
	a.files.random.Seed(newgame.TutorialSeed, a.Assets.Data.Rules.RandomSeedValues)
	type file struct {
		ext  string
		data []byte
	}
	next, _ := client.TutorialTurn(a.Assets.Data, turn+1)
	all := []file{{"h1", a.Game.History(salt())}, {"m1", next}}
	if turn == lastTurn {
		host, _ := client.TutorialTurn(a.Assets.Data, hostFile)
		all = append(all, file{"hst", host})
	}
	all = append(all, file{"x1", nil})
	f := a.files
	a.work("", func(*atomic.Bool) error {
		for _, file := range all {
			path := f.path(file.ext)
			if file.data == nil {
				if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			} else if err := writeFile(f.folder, filepath.Base(path), file.data); err != nil {
				return err
			}
		}
		time.Sleep(time.Second / 2) // as long as the original moves its bar
		return nil
	}, func(err error) {
		if err != nil {
			a.sayError(err)
			return
		}
		a.reopen(nil)
	})
}
