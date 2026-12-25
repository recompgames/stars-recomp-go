package ui

import (
	"fmt"
	"image"
	"strings"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// On a phone the map fills the screen, with a row of buttons below it. The other
// panes of the main window are sheets that lie over the map until they are
// closed, and package widget shows the dialogs as pages (widget.Compact). A tap
// is a click, a long press the right button, two fingers change the zoom, one
// finger moves the map.

const (
	phoneZoom  = 1.25 // device-independent pixels of a logical pixel, so that the text has 14
	sheetWidth = 230
)

// compactMain is the main window on a phone or a television.
type compactMain struct {
	app  *App
	bar  []*widget.Button
	open *widget.Dialog // the sheet
	pane pane           // what it shows
}

func newCompactMain(a *App) *compactMain {
	m := &compactMain{app: a}
	add := func(text string, run func()) {
		m.bar = append(m.bar, widget.NewButton(image.Rectangle{}, text, run))
	}
	add("Menu", func() { widget.OpenMenu(a.Stack, image.Point{}, a.compactMenu()) })
	add("Orders", m.commands)
	add("Summary", m.summary)
	add("Messages", m.messages)
	add("Year +1", func() { a.Command(CmdGenerate) })
	return m
}

func (m *compactMain) refresh() {
	for _, b := range m.bar[1:] {
		b.Disabled = m.app.Game == nil
	}
	if c := m.app.Game; c != nil { // nothing else tells the year on the map
		m.bar[len(m.bar)-1].Text = fmt.Sprintf("%d +1", client.FirstYear+int(c.Game.Header.Turn))
	}
}

// layout gives the map its place, and the buttons theirs below it.
func (m *compactMain) layout(size image.Point) image.Rectangle {
	high := 0
	if m.app.layout == layoutPhone || m.app.Game == nil { // on a television the menu of the map has all this
		high = m.app.Stack.Compact.Target
	}
	for n, b := range m.bar {
		b.Hidden = high == 0
		b.Rect = image.Rect(size.X*n/len(m.bar), size.Y-high, size.X*(n+1)/len(m.bar), size.Y)
	}
	if m.open != nil { // the phone was turned: the sheet has moved, but not the places that the pane keeps
		m.pane.layout(m.open.Body())
	}
	m.refresh()
	return image.Rect(0, 0, size.X, size.Y-high)
}

// ---- sheets

// sheet shows a pane over the map. size is the room that the pane gets.
func (m *compactMain) sheet(title string, p pane, size image.Point) {
	if m.open != nil {
		m.app.Stack.Close(m.open)
	}
	d := widget.NewDialog(title, size)
	p.layout(d.Body())
	p.refresh()
	d.Add(p)
	d.OnEscape = func() { m.close() }
	m.open, m.pane = d, p
	m.app.Stack.Push(d)
}

func (m *compactMain) close() {
	d := m.open
	m.open = nil
	m.app.Stack.Close(d)
}

func (m *compactMain) commands() {
	const highest = 1200 // more than all tiles of a planet or a fleet
	m.sheet("Orders", m.app.commandPane, image.Pt(2*columnStep, highest))
}

func (m *compactMain) summary() {
	m.sheet("Summary", m.app.main().info, image.Pt(sheetWidth, 13*widget.LineHeight+10))
}

func (m *compactMain) messages() {
	m.sheet("Messages", m.app.messagePane, image.Pt(sheetWidth, 16*widget.LineHeight))
}

// tick shows the window of a report, which is a part of the main window on a desktop, above the map. It gets the
// room for all rows and columns, as the page scrolls.
func (m *compactMain) tick() {
	a := m.app
	if a.reports == nil {
		return
	}
	shown := false
	for _, l := range a.Stack.Layers() {
		w, ok := l.(*reportWindow)
		if ok && w != a.reports.open {
			a.Stack.Close(w)
			return
		}
		shown = shown || ok
	}
	if w := a.reports.open; w != nil && !shown {
		w.enlarge()
		w.OnEscape = w.close
		a.Stack.Push(w)
	}
}

// enlarge makes the window so large that nothing has to be scrolled in it.
func (w *reportWindow) enlarge() {
	const aroundRows, beside = 36, 30
	width := beside
	for column := range w.widths {
		if w.Shows(column) || column == 0 {
			width += w.widths[column]
		}
	}
	around := w.Rect.Size().Sub(w.Body().Size())
	w.Rect.Max = w.Rect.Min.Add(around).Add(image.Pt(width, aroundRows+max(1, w.Len())*reportRow))
	w.first, w.top = 1, 0
	w.arrange()
}

// Shape leaves out the title, which the page has.
func (w *reportWindow) Shape() image.Rectangle { return w.Body() }

// ---- the menu

// compactMenu has the menus of the original, and what the toolbar and the keys do.
func (a *App) compactMenu() []widget.MenuItem {
	menus := a.menus()
	command := func(text string, c Command) widget.MenuItem {
		item := a.menuItem(c)
		item.Text = text
		return item
	}
	if a.shell.PickGameFile != nil {
		menus[0].Items = append(menus[0].Items, widget.MenuItem{},
			widget.MenuItem{Text: "&Import a File...", Action: a.shell.PickGameFile},
			widget.MenuItem{Text: "S&hare a File...", Action: a.shareFile})
	}
	if a.Game != nil {
		m := a.main()
		show := widget.MenuItem{Text: "Map"}
		for _, item := range toolbarOrder {
			if item < 0 {
				continue
			}
			text, _, _ := strings.Cut(a.Text(firstToolText+int(item)), "\n")
			show.Items = append(show.Items, widget.MenuItem{Text: noMnemonic(text), Checked: m.toolbar.isOn(item), Action: func() { m.toolbar.press(item) }})
		}
		show.Items = append(show.Items, widget.MenuItem{Text: noMnemonic(a.Text(percentToolText)), Action: m.toolbar.list.Click})
		more := widget.MenuItem{Text: "More", Items: []widget.MenuItem{
			command("Change Production...", CmdProduction),
			command("Rename Fleet...", CmdRename),
			command("Next Report", CmdNextReport),
			{Text: "Next Planet or Fleet", Action: func() { m.neighbour(true, false) }},
			{Text: "Previous Planet or Fleet", Action: func() { m.neighbour(false, false) }},
			{Text: "First Planet", Action: m.firstOwn},
			{Text: "Delete Waypoint", Action: func() {
				if a.Game.DeleteWaypoint(true) {
					a.Refresh()
				}
			}},
			command("Generate 10 Years", CmdGenerate10),
			command("Generate 100 Years", CmdGenerate100),
			command("Generate 1000 Years", CmdGenerate1000),
		}}
		menus = append(menus, show, more)
	}
	return menus
}

// ---- the map

// Whole says that the main window needs no page.
func (m *mainScreen) Whole() bool { return m.app.layout != layoutDesktop }

// Plain says that the first screen is only a frame around its controls.
func (s *importScreen) Plain() bool { return true }

// Clickable says whether the mouse does anything here.
func (a *area) Clickable() bool { return a.handle != nil }

// Shape is the part of the screen that a pop-up uses.
func (p *popup) Shape() image.Rectangle { return p.box }

// Shape is what the tiles take of the pane.
func (p *commandPane) Shape() image.Rectangle {
	r := image.Rectangle{}
	p.stack()
	for _, t := range p.tiles() {
		r = r.Union(t.rect)
	}
	if r.Empty() {
		return image.Rectangle{Min: p.Rect.Min, Max: p.Rect.Min.Add(image.Pt(sheetWidth, 60))}
	}
	return r.Inset(-tileGap)
}

// Pan moves the map with a finger.
func (s *scanner) Pan(by image.Point) bool {
	if s.app.Game == nil {
		return false
	}
	// what is less than a step of four units stays for the next move
	s.panned = s.panned.Sub(by)
	move := func(bar *widget.ScrollBar, rest *int) {
		units := s.units(*rest) / 4 * 4
		if units == 0 {
			return
		}
		*rest -= s.pixels(units)
		bar.Value = max(0, min(bar.Value+units, bar.Max))
	}
	move(s.across, &s.panned.X)
	move(s.down, &s.panned.Y)
	return true
}

// pinch changes the zoom by a step and leaves the middle where it is.
func (s *scanner) pinch(by int) {
	a := s.app
	zoom := max(client.Zoom25, min(a.Settings.ScanZoom+by, client.Zoom400))
	middle := s.middle()
	a.Settings.ScanZoom, a.Game.Zoom = zoom, zoom
	s.setRange()
	s.center(middle)
	a.SaveSettings()
	a.Refresh()
}

// backInMain is the back key while nothing lies over the map. The game is never left without a question.
func (a *App) backInMain() bool {
	if len(a.Stack.Layers()) != 1 || a.busyFloat() {
		return false
	}
	if a.Stack.BackToFloat() {
		return true
	}
	widget.Message(a.Stack, "Stars!", "Do you want to leave the game?", []string{"Yes", "No"}, func(n int) {
		if n != 0 {
			return
		}
		if a.Assets == nil {
			a.Quit()
			return
		}
		a.Command(CmdExit)
	})
	return true
}

// busyFloat tells whether a cross moves in a window that stays above the others.
func (a *App) busyFloat() bool { return a.Stack.Compact.Aiming() }
