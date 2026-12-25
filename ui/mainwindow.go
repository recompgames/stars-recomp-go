package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	menuHeight    = 20
	toolbarHeight = 36
	divider       = 8
	leastLeft     = 198
	mostLeft      = 396
)

// pane is a part of the main window.
type pane interface {
	widget.Widget
	// layout gives the pane its place.
	layout(r image.Rectangle)
	// refresh is called when the game, the selection or a setting has changed.
	refresh()
}

// keyTaker is a pane that takes keys that no widget has used.
type keyTaker interface {
	key(e widget.Event) bool
}

// emptyPane stands where nothing is to be shown.
type emptyPane struct{ widget.Panel }

func newEmptyPane() *emptyPane { return &emptyPane{widget.Panel{Color: widget.Face}} }

func (p *emptyPane) layout(r image.Rectangle) { p.Rect = r }
func (p *emptyPane) refresh()                 {}

// mainScreen is the main window: the menu, the toolbar, the map, the pane for
// the commanded thing, the messages and the summary of the selected thing.
type mainScreen struct {
	widget.Base
	app     *App
	menu    *widget.MenuBar
	toolbar *toolbar
	scanner *scanner
	info    *infoPanel

	title   *title
	compact *compactMain // on a phone or a television, else not used

	places places
	drag   struct{ x, upper, lower bool }
	from   image.Point // where the drag began
	begin  places
}

func newMainScreen(a *App) *mainScreen {
	m := &mainScreen{app: a, menu: &widget.MenuBar{Menus: a.menus}}
	m.toolbar, m.scanner, m.info = newToolbar(a), newScanner(a), newInfoPanel(a)
	m.title, m.compact = newTitle(a), newCompactMain(a)
	return m
}

func (m *mainScreen) panes() []pane {
	return []pane{m.toolbar, m.scanner, m.app.commandPane, m.app.messagePane, m.info}
}

func (m *mainScreen) Children() []widget.Widget {
	if m.Whole() {
		out := []widget.Widget{m.scanner}
		for _, b := range m.compact.bar {
			out = append(out, b)
		}
		return out
	}
	if m.titled() {
		return m.title.children()
	}
	out := []widget.Widget{m.menu}
	for _, p := range m.panes() {
		out = append(out, p)
	}
	if r := m.app.reports; r != nil && r.open != nil {
		out = append(out, r.open)
	}
	return out
}

// overReport tells whether a point is on the window of a report, which lies above the panes.
func (m *mainScreen) overReport(at image.Point) bool {
	r := m.app.reports
	return r != nil && r.open != nil && at.In(r.open.Rect)
}

// captionName is the name of a game file as the caption has it: at most 8 characters in small letters, and the
// number of the player (print_short_file_name).
func captionName(file string, player uint16) string {
	const longest = 8
	name := []rune(strings.TrimSuffix(file, filepath.Ext(file)))
	return fmt.Sprintf("%s.m%d", strings.ToLower(string(name[:min(longest, len(name))])), player+1)
}

// ShowGame shows an open turn in the main window, or an empty window for nil. name is that of
// the file, for the title.
func (a *App) ShowGame(c *client.Client, name string) {
	a.Game, a.GameName = c, name
	a.reports = a.newReports()
	if a.browser != nil {
		a.browser.follow(c)
	}
	if c != nil {
		c.Zoom = a.Settings.ScanZoom
		c.Notify = func(text int, values ...int) { a.Say(text, values...) }
	}
	a.showTitle()
	m := newMainScreen(a)
	a.show(m)
	a.Stack.SetFocus(nil) // the keys are for the map
	if c == nil {
		return
	}
	if !a.restoreSelection() {
		c.ShowHome()
	}
	m.scanner.center(c.At)
	a.Refresh()
	a.loaded()
}

func (a *App) showTitle() { ebiten.SetWindowTitle(a.caption()) }

// caption is the title of the window. It says so when AI agents can use the turn.
func (a *App) caption() string {
	title := "Stars!"
	if c := a.Game; c != nil {
		title = fmt.Sprintf("Stars! -- %s -- %s -- %s", client.Text(c.Game.Header.GameName[:]), c.PlayerName(c.Player, client.NameForm{Plural: true}), captionName(a.GameName, c.Player))
	}
	if a.agent.on() {
		title += " -- AI agent on"
	}
	return title
}

// Refresh tells all panes that the game, the selection or a setting has
// changed. Call it after each use of a method of the client.
func (a *App) Refresh() {
	if m, ok := a.screen.(*mainScreen); ok {
		for _, p := range m.panes() {
			p.refresh()
		}
		m.compact.refresh()
		if a.reports != nil && a.reports.open != nil {
			if m.Whole() {
				a.reports.open.enlarge()
			}
			a.reports.open.refresh()
		}
	}
}

// main is the main window; it is there once the player has given the program.
func (a *App) main() *mainScreen { return a.screen.(*mainScreen) }

// Say shows a message of the program with an OK button.
func (a *App) Say(text int, values ...int) {
	v := make([]any, len(values))
	for n := range values {
		v[n] = values[n]
	}
	widget.Message(a.Stack, "Stars!", a.Text(text, v...), []string{"OK"}, nil)
}

// Ask shows a question and calls yes when that is the answer.
func (a *App) Ask(text int, yes func()) {
	widget.Message(a.Stack, "Stars!", a.Text(text), []string{"Yes", "No"}, func(n int) {
		if n == 0 {
			yes()
		}
	})
}

// restoreSelection commands what was commanded when the player last left this
// game, if it is still there. Settings.Selection has the kind (P or S), the
// letter of the player and the id.
func (a *App) restoreSelection() bool {
	var kind, letter rune
	var id uint16
	c := a.Game
	if a.Settings.GameID != c.Game.Header.GameID {
		return false
	}
	if n, _ := fmt.Sscanf(a.Settings.Selection, "%c%c%d", &kind, &letter, &id); n != 3 || letter != 'B'+rune(c.Player) {
		return false
	}
	switch kind {
	case 'P':
		if p := c.Game.PlanetByID(id); p != nil && p.Owner == c.Player {
			return c.Show(engine.ObjectPlanet, id)
		}
	case 'S':
		if f := c.Game.FleetByID(id); f != nil && f.Owner == c.Player {
			return c.Show(engine.ObjectFleet, id)
		}
	}
	return false
}

// rememberSelection is the reverse, for when a game is closed.
func (a *App) rememberSelection() {
	c := a.Game
	kind := map[uint16]string{engine.ObjectPlanet: "P", engine.ObjectFleet: "S"}[c.Kind]
	a.Settings.GameID, a.Settings.Selection, a.Settings.Message = c.Game.Header.GameID, "", c.Message
	a.setExtra(messageTurn, fmt.Sprint(c.Player, c.Game.Header.Turn))
	if kind != "" {
		a.Settings.Selection = kind + string('B'+rune(c.Player)) + strconv.Itoa(int(c.ID))
	}
	a.SaveSettings()
}

// ---- the places of the panes

// places is where the lines between the panes are, and what they divide.
type places struct {
	size                                     image.Point
	x, y1, y2                                int
	toolbar, scanner, command, message, info image.Rectangle
}

// arrange lays the panes out (layout_panels). d has the width of the left side
// and the heights of the messages and of the summary, which are raised to the least ones. What is cut because the
// window is low is not kept.
func arrange(size image.Point, large, bar bool, d *[3]int) places {
	const leastMap, leastMessages, leastInfo, leastPart = 200, 13*widget.LineHeight/2 + 10, 13*widget.LineHeight - 36, 50
	p := places{size: size}
	w, h := size.X, size.Y
	least := leastMap
	if large {
		least /= 2
	}
	p.x = max(leastLeft, min(d[0], w-least))
	messages, info := max(leastMessages, d[1]), max(leastInfo, d[2])
	d[1], d[2] = messages, info
	top := menuHeight
	h -= top
	below := 0
	if bar {
		below = toolbarHeight
	}
	at := func(x0, y0, x1, y1 int) image.Rectangle { return image.Rect(x0, y0+top, max(x0, x1), max(y0, y1)+top) }
	if large {
		if h-info-messages-2*divider < leastPart {
			together, room := info+messages, h-2*divider-leastPart
			messages = int(engine.MulDiv(int16(room), int16(messages), int16(together)))
			info = int(engine.MulDiv(int16(room), int16(info), int16(together)))
			if messages < leastMessages {
				messages, info = leastMessages, info+messages-leastMessages
			} else if info < leastInfo {
				messages, info = messages+info-leastInfo, leastInfo
			}
		}
		p.y1 = h - info - messages - 2*divider
		p.y2 = p.y1 + messages + divider
		p.toolbar = at(p.x+divider, 0, w, below)
		p.scanner = at(p.x+divider, below, w, h)
		p.command = at(0, 0, p.x, p.y1)
		p.message = at(0, p.y1+divider, p.x, p.y1+divider+messages)
		p.info = at(0, p.y2+divider, p.x, h)
	} else {
		if h-messages-divider < 2*leastPart {
			messages = h - divider - 2*leastPart
		}
		if h-info-divider < 2*leastPart {
			info = h - divider - 2*leastPart
		}
		p.y1, p.y2 = h-messages-divider, h-info-divider
		p.toolbar = at(0, 0, w, below)
		p.scanner = at(p.x+divider, below, w, p.y2)
		p.command = at(0, below, p.x, p.y1)
		p.message = at(0, p.y1+divider, p.x, h)
		p.info = at(p.x+divider, p.y2+divider, w, h)
	}
	return p
}

func (a *App) dividers() *[3]int { return &a.Settings.Dividers[min(1, a.Settings.Layout)] }

func (m *mainScreen) large() bool { return m.app.Settings.Layout == 0 }

func (m *mainScreen) resize(size image.Point) {
	m.Rect = image.Rectangle{Max: size}
	if m.Whole() {
		m.scanner.layout(m.compact.layout(size))
		return
	}
	m.title.layout(size)
	m.menu.Rect = image.Rect(0, 0, size.X, menuHeight)
	d := m.app.dividers()
	p := arrange(size, m.large(), m.app.Settings.Toolbar, d)
	m.places = p
	m.toolbar.Hidden = !m.app.Settings.Toolbar
	for n, r := range [...]image.Rectangle{p.toolbar, p.scanner, p.command, p.message, p.info} {
		m.panes()[n].layout(r)
	}
}

func (m *mainScreen) Draw(c *widget.Canvas) {
	if m.titled() {
		m.title.draw(c, m.Rect)
		return
	}
	c.Fill(m.Rect, widget.Face)
	if m.Whole() {
		for _, w := range m.Children() {
			if !w.Common().Hidden {
				w.Draw(c)
			}
		}
		return
	}
	p := m.places
	top := menuHeight
	if m.app.Settings.Toolbar && !m.large() {
		top += toolbarHeight
	}
	across := func(y, from, to int) {
		box(c, from, y+menuHeight+1, to-from, 1, widget.Light)
		box(c, from, y+menuHeight+5, to-from, 2, widget.Shadow)
	}
	across(p.y1, 0, p.x)
	if m.large() {
		across(p.y2, 0, p.x)
	} else {
		across(p.y2, p.x+divider, p.size.X)
	}
	box(c, p.x+1, top, 1, p.size.Y-top, widget.Light)
	box(c, p.x+5, top, 2, p.size.Y-top, widget.Shadow)
	for _, w := range m.Children() {
		if !w.Common().Hidden {
			w.Draw(c)
		}
	}
}

// grips tells which lines between the panes are at a point.
func (m *mainScreen) grips(at image.Point) (x, upper, lower bool) {
	p := m.places
	y := at.Y - menuHeight
	on := func(v, line int) bool { return v >= line && v < line+divider }
	left := at.X < p.x+divider
	return on(at.X, p.x), left && on(y, p.y1), on(y, p.y2) && (left || !m.large()) && (m.large() || at.X >= p.x)
}

func (m *mainScreen) Handle(s *widget.Stack, e widget.Event) bool {
	switch e.Kind {
	case widget.Char:
		return m.app.Game != nil && m.typed(e.Rune)
	case widget.PointerDown:
		if m.Whole() || m.titled() {
			return false
		}
		if e.Pos.Y < menuHeight {
			return false
		}
		m.drag.x, m.drag.upper, m.drag.lower = m.grips(e.Pos)
		m.from, m.begin = e.Pos, m.places
		return m.drag.x || m.drag.upper || m.drag.lower
	case widget.PointerMove, widget.PointerUp:
		if !m.drag.x && !m.drag.upper && !m.drag.lower {
			return false
		}
		m.dragTo(e.Pos)
		if e.Kind == widget.PointerUp {
			m.drag.x, m.drag.upper, m.drag.lower = false, false, false
			m.app.SaveSettings()
		}
		return true
	}
	return false
}

// cursor names the mouse pointer for a point; "" is the arrow.
func (m *mainScreen) cursor(at image.Point) string {
	if m.titled() {
		return ""
	}
	x, upper, lower := m.drag.x, m.drag.upper, m.drag.lower
	if m.overReport(at) && !x && !upper && !lower && m.scanner.drag == dragNothing {
		return ""
	}
	if !x && !upper && !lower && at.Y >= menuHeight {
		x, upper, lower = m.grips(at)
	}
	switch {
	case m.scanner.drag != dragNothing || at.In(m.scanner.Rect):
		return m.scanner.cursor()
	case x && (upper || lower):
		return "263"
	case x:
		return "258"
	case upper || lower:
		return "260"
	case at.In(m.info.Rect):
		return m.info.cursor(at)
	}
	return ""
}

// Tick follows the mouse for the pointer and for the tips of the toolbar.
func (m *mainScreen) Tick(s *widget.Stack) {
	if m.Whole() {
		m.compact.tick()
		return
	}
	at := m.app.mouse
	if s.Top() != widget.Widget(m) || at.Touch || m.overReport(at.Pos) || m.titled() {
		at.Pos = image.Pt(-1, -1)
	}
	m.scanner.mouse = at
	m.toolbar.hover(at.Pos)
}

// dragTo moves the lines that are held; arrange keeps them within their limits.
func (m *mainScreen) dragTo(at image.Point) {
	const leastMessages, leastInfo = 13*widget.LineHeight/2 + 10, 13*widget.LineHeight - 36
	d, by, p := m.app.dividers(), at.Sub(m.from), m.begin
	if m.drag.x {
		d[0] = max(leastLeft, min(p.x+by.X, mostLeft))
	}
	h := p.size.Y - menuHeight
	y1, y2 := p.y1, p.y2
	switch {
	case !m.large():
		if m.drag.upper {
			d[1] = max(leastMessages, h-y1-by.Y-divider)
		}
		if m.drag.lower {
			d[2] = max(leastInfo, h-y2-by.Y-divider)
		}
	default:
		if m.drag.upper {
			y1 = max(50, min(y1+by.Y, y2-divider-leastMessages))
		}
		if m.drag.lower {
			y2 = max(y1+divider+leastMessages, min(y2+by.Y, h-divider-leastInfo))
		}
		if m.drag.upper || m.drag.lower {
			d[1] = y2 - y1 - divider
		}
		if m.drag.lower {
			d[2] = h - y2 - divider
		}
	}
	m.resize(p.size)
}

// ---- keys

// Shortcut gets the keys that no widget has used.
func (m *mainScreen) Shortcut(s *widget.Stack, e widget.Event) bool {
	a := m.app
	if e.Alt || a.Game == nil {
		return false
	}
	if e.Key >= widget.KeyF1 && e.Key < widget.KeyF1+12 {
		return m.functionKey(e)
	}
	if e.Ctrl {
		return false
	}
	switch e.Key {
	case widget.KeyEscape:
		if a.browser != nil {
			a.browser.close()
			return true
		}
		if a.reports.open != nil {
			a.reports.open.close()
			return true
		}
	case widget.KeyPlus:
		return m.stepZoom(1)
	case widget.KeyMinus:
		return m.stepZoom(-1)
	case widget.KeyBackspace, widget.KeyDelete:
		if a.Game.DeleteWaypoint(true) {
			a.Refresh()
		}
		return true
	case widget.KeyRune:
		return false // the character follows
	case widget.KeyEnter:
		if _, ok := s.Focused().(*widget.TextField); ok {
			return false // it ends the typing of a number
		}
	}
	if k, ok := a.messagePane.(keyTaker); ok {
		return k.key(e)
	}
	return false
}

func (m *mainScreen) functionKey(e widget.Event) bool {
	var c Command
	switch {
	case e.Key == widget.KeyF1+2:
		c = CmdNextReport
	case e.Key == widget.KeyF1+8 && !e.Ctrl && !e.Shift:
		c = CmdGenerateKey
	case e.Key == widget.KeyF1+11 && e.Ctrl:
		c = CmdGenerate100
	case e.Key == widget.KeyF1+11 && e.Shift:
		c = CmdGenerate1000
	case e.Key == widget.KeyF1+11:
		c = CmdGenerate10
	default:
		return false
	}
	m.app.Command(c)
	return true
}

func (m *mainScreen) stepZoom(by int) bool {
	m.setZoom(max(client.Zoom25, min(m.app.Settings.ScanZoom+by, client.Zoom400)))
	return true
}

// setZoom keeps the selected place in the middle of the map, or else what was there.
func (m *mainScreen) setZoom(zoom int) {
	const noGame = 15
	a := m.app
	if a.Game == nil {
		a.Say(noGame)
		return
	}
	if zoom == a.Game.Zoom {
		return
	}
	middle := m.scanner.middle()
	if a.Game.Place.First != 0 {
		middle = a.Game.Place.At
	}
	a.Settings.ScanZoom, a.Game.Zoom = zoom, zoom
	m.scanner.setRange()
	m.scanner.center(middle)
	a.Refresh()
}

// typed handles a character that no widget has used.
func (m *mainScreen) typed(r rune) bool {
	a := m.app
	c := a.Game
	if a.reportKey(r) {
		return true
	}
	switch r {
	case 'v', 'V':
		m.scanner.flash()
	case 'n', 'p', 'N', 'P':
		m.neighbour(r == 'n' || r == 'N', r < 'a')
	case 'q', 'Q':
		a.Command(CmdProduction)
	case 'r', 'R':
		a.Command(CmdRename)
	case 'f', 'F':
		m.firstOwn()
	case '1', '2', '3', '4', '5', '6':
		m.toolbar.switchOn(tool(r - '1'))
	case '7':
		m.toolbar.toggle(toolRanges)
	case '8':
		m.toolbar.press(toolMinefields)
	case '9':
		m.toolbar.toggle(toolPaths)
	case '0':
		m.toolbar.toggle(toolNames)
	case ')':
		m.toolbar.toggle(toolShipCounts)
	case ',', '.':
		if c.ChangeWarp(map[rune]int{',': -1, '.': 1}[r]) {
			a.Refresh()
		}
	default:
		if k, ok := a.messagePane.(charTaker); ok {
			return k.typed(r)
		}
		return false
	}
	return true
}

// charTaker is a pane that takes characters that the main window does not use,
// such as the brackets for the report.
type charTaker interface {
	typed(r rune) bool
}

// firstOwn shows the first planet of the player; when that is commanded already or there is none, the first fleet.
func (m *mainScreen) firstOwn() {
	for _, kind := range [...]uint16{engine.ObjectPlanet, engine.ObjectFleet} {
		c := m.app.Game
		if ids := m.app.byNumber(kind); len(ids) > 0 && (c.Kind != kind || c.ID != ids[0]) {
			m.show(kind, ids[0])
			return
		}
	}
}

// neighbour shows the next or the previous thing of the commanded kind, in the
// order of the report, or only planets with a dock.
func (m *mainScreen) neighbour(next, docks bool) {
	c, kind := m.app.Game, m.app.Game.Kind
	if docks && c.HasPlanet() {
		// the original takes planet 0 for none
		if id := c.PlanetWithDock(next); id != 0 && id != client.None {
			m.show(kind, id)
		}
		return
	}
	ids := m.app.order(kind)
	if len(ids) == 0 {
		return
	}
	at := slices.Index(ids, c.ID)
	if next {
		at++
	} else {
		at += len(ids) - 1
	}
	m.show(kind, ids[at%len(ids)])
}

// byNumber lists the player's planets or fleets by their ids. It is
// App.order until the reports know a better one.
func (a *App) byNumber(kind uint16) (ids []uint16) {
	c := a.Game
	switch kind {
	case engine.ObjectPlanet:
		for n := range c.Game.Planets {
			if p := &c.Game.Planets[n]; p.Owner == c.Player {
				ids = append(ids, p.ID)
			}
		}
	case engine.ObjectFleet:
		for _, f := range c.Game.Fleets {
			if f.Owner == c.Player {
				ids = append(ids, f.ID)
			}
		}
	}
	return ids
}

// show commands a thing and scrolls to it.
func (m *mainScreen) show(kind, id uint16) {
	m.app.Game.Show(kind, id)
	m.scanner.center(m.app.Game.At)
	m.app.Refresh()
}
