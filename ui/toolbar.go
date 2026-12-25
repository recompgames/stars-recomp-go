package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// tool is a button of the toolbar. The first six pick a view.
type tool int

const (
	toolLastView    tool = 5
	toolAdd         tool = 6
	toolRanges      tool = 7
	toolMinefields  tool = 8 // a menu
	toolPaths       tool = 9
	toolIdle        tool = 10
	toolNames       tool = 11
	toolDesigns     tool = 12
	toolDesignMenu  tool = 13
	toolClasses     tool = 14
	toolClassMenu   tool = 15
	toolZoom        tool = 16 // a menu
	toolShipCounts  tool = 17
	toolGap         tool = -1
	toolNarrowGap   tool = -2
	toolPercent     tool = -3 // the box for the range of the scanners
	toolNone        tool = -4
	toolbarMargin        = 4
	toolButtonHigh       = 28
	firstToolText        = 358
	percentToolText      = 376
)

var toolbarOrder = [...]tool{0, 1, 2, 3, 4, toolLastView, toolGap, toolAdd, toolGap, toolRanges, toolNarrowGap, toolPercent, toolGap,
	toolMinefields, toolGap, toolPaths, toolGap, toolNames, toolShipCounts, toolGap, toolIdle, toolGap,
	toolDesigns, toolDesignMenu, toolGap, toolClasses, toolClassMenu, toolGap, toolZoom}

func (t tool) width() int {
	switch t {
	case toolDesignMenu, toolClassMenu:
		return 11
	case toolGap:
		return 6
	case toolNarrowGap:
		return 2
	case toolPercent:
		return 60
	}
	return 29
}

// bit is what the tool switches in Settings.ScanMode.
func (t tool) bit() uint16 {
	return map[tool]uint16{toolAdd: viewAdding, toolRanges: viewRanges, toolPaths: viewPaths, toolIdle: viewIdle, toolNames: viewNames,
		toolDesigns: viewDesigns, toolClasses: viewClasses, toolShipCounts: viewShipCounts}[t]
}

// toolbar is the row of buttons that say what the map shows.
type toolbar struct {
	widget.Base
	app     *App
	percent *widget.TextField
	list    *widget.Button // the arrow of the box

	held   tool // the button under the pressed mouse
	inside bool
	tip    tool // the button the mouse is on
	rested int  // ticks since it came there
	noTip  int  // ticks since a tip was visible
	mouse  image.Point
}

func newToolbar(a *App) *toolbar {
	t := &toolbar{app: a, held: toolNone, tip: toolNone, noTip: nextTipAtOnce + 1}
	t.percent = widget.NewTextField(image.Rectangle{}, "", 4)
	t.list = widget.NewButton(image.Rectangle{}, "", func() {
		var items []widget.MenuItem
		for n := 100; n > 0; n -= 10 {
			items = append(items, widget.MenuItem{Text: strconv.Itoa(n) + "%", Checked: n == a.Settings.ScanRadar, Action: func() { t.setPercent(n) }})
		}
		widget.OpenMenu(a.Stack, image.Pt(t.percent.Rect.Min.X, t.percent.Rect.Max.Y), items)
	})
	return t
}

func (t *toolbar) Children() []widget.Widget { return []widget.Widget{t.percent, t.list} }

func (t *toolbar) layout(r image.Rectangle) {
	t.Rect = r
	in := t.place(toolPercent)
	t.percent.Rect = image.Rect(in.Min.X, in.Min.Y+4, in.Max.X-16, in.Min.Y+24)
	t.list.Rect = image.Rect(in.Max.X-16, in.Min.Y+4, in.Max.X, in.Min.Y+24)
	t.refresh()
}

func (t *toolbar) refresh() {
	if !t.percent.Focused() {
		t.percent.SetText(strconv.Itoa(t.app.Settings.ScanRadar) + "%")
	}
}

// place is where a button is.
func (t *toolbar) place(which tool) image.Rectangle {
	x := t.Rect.Min.X + toolbarMargin
	for _, item := range toolbarOrder {
		if item == which {
			break
		}
		x += item.width()
	}
	return image.Rect(x, t.Rect.Min.Y+toolbarMargin, x+which.width(), t.Rect.Min.Y+toolbarMargin+toolButtonHigh)
}

func (t *toolbar) at(p image.Point) tool {
	for _, item := range toolbarOrder {
		if (item >= 0 || item == toolPercent) && p.In(t.place(item)) {
			return item
		}
	}
	return toolNone
}

func (t *toolbar) isOn(which tool) bool {
	s := &t.app.Settings
	switch {
	case which <= toolLastView:
		return tool(s.ScanMode&viewMask) == which
	case which == toolMinefields:
		return s.ScanMode&viewMinefields != 0 && s.ScanMines == 15
	}
	return s.ScanMode&which.bit() != 0
}

func (t *toolbar) Draw(c *widget.Canvas) {
	c.Fill(t.Rect, widget.Face)
	r := t.Rect
	box(c, r.Min.X, r.Min.Y, r.Dx(), 1, widget.Black)
	box(c, r.Min.X, r.Max.Y-1, r.Dx(), 1, widget.Black)
	if t.app.Settings.Layout == 0 {
		box(c, r.Min.X, r.Min.Y, 1, r.Dy(), widget.Black)
	}
	for _, item := range toolbarOrder {
		if item < 0 {
			continue
		}
		pressed := 0
		if t.isOn(item) {
			pressed++
		}
		if t.held == item && t.inside {
			pressed++
		}
		t.drawButton(c, t.place(item), item, pressed)
	}
	t.percent.Draw(c)
	t.list.Draw(c)
	c.Arrow(t.list.Rect, false, 1, widget.Black)
}

// drawButton draws a button with rounded corners; pressed moves its picture by that many pixels.
func (t *toolbar) drawButton(c *widget.Canvas, r image.Rectangle, item tool, pressed int) {
	const pictureWidth, pictureHeight, narrow = 24, 23, 7
	upper, lower := widget.Light, widget.Shadow
	if pressed > 0 {
		upper, lower = lower, upper
	}
	width, height := r.Dx(), r.Dy()
	at := func(x, y, w, h int, col color.Color) { box(c, r.Min.X+x, r.Min.Y+y, w, h, col) }
	at(2, 0, width-4, 1, upper)
	at(0, 2, 1, height-4, upper)
	at(1, 1, 1, 1, upper)
	at(1, height-2, 1, 1, upper)
	at(2, height-1, width-4, 1, lower)
	at(width-1, 2, 1, height-4, lower)
	at(width-2, 1, 1, 1, lower)
	at(width-2, height-2, 1, 1, lower)
	from := image.Rect(0, 0, pictureWidth, pictureHeight)
	if width < pictureWidth {
		from.Max.X = narrow
	}
	t.app.Assets.part(c, "178", from.Add(image.Pt(int(item)*pictureWidth, 0)), r.Min.Add(image.Pt(2+pressed, 2+pressed)))
}

// In ticks: a tip comes after 0.7 seconds and goes after ten more. It comes at once when another one was visible less
// than 0.4 seconds ago.
const (
	tipAfter      = 42
	tipUntil      = tipAfter + 600
	nextTipAtOnce = 24
)

func (t *toolbar) tipIsVisible() bool {
	return !t.Hidden && t.tip != toolNone && t.rested >= tipAfter && t.rested <= tipUntil
}

// drawTip shows what the button under the mouse is for. It lies above the panes.
func (t *toolbar) drawTip(c *widget.Canvas) {
	if !t.tipIsVisible() {
		return
	}
	n := percentToolText
	if t.tip >= 0 {
		n = firstToolText + int(t.tip)
	}
	text := t.app.Text(n)
	width := widget.Style{}.Width(text) + 6
	x, y := min(t.mouse.X, t.app.Stack.Size.X-width-5), t.mouse.Y+widget.LineHeight*3/2
	r := image.Rect(x, y, x+width, y+widget.LineHeight+6)
	c.Fill(r, paleYellow)
	c.Frame(r, widget.Black, widget.Black)
	c.Text(r.Min.Add(image.Pt(3, 3)), text, widget.Style{})
}

func (t *toolbar) Tick(*widget.Stack) {
	t.noTip++
	if t.tipIsVisible() {
		t.noTip = 0
	}
	t.rested++
}

// hover notes where the mouse is, wherever it is in the main window. After a click there is no tip until it moves.
func (t *toolbar) hover(p image.Point) {
	if p == t.mouse {
		return
	}
	if at := t.at(p); at != t.tip {
		t.tip, t.rested = at, 0
		if t.noTip <= nextTipAtOnce {
			t.rested = tipAfter
		}
	}
	t.mouse = p
}

func (t *toolbar) Handle(s *widget.Stack, e widget.Event) bool {
	switch e.Kind {
	case widget.PointerDown:
		s.SetFocus(nil)
		t.tip = toolNone
		at := t.at(e.Pos)
		switch {
		case e.Right || at < 0:
		case at == toolMinefields || at == toolDesignMenu || at == toolClassMenu || at == toolZoom:
			t.pressAt(at, e.Pos)
		case at > toolLastView || !t.isOn(at):
			t.held, t.inside = at, true
		}
		return true
	case widget.PointerMove:
		if t.held != toolNone {
			t.inside = e.Pos.In(t.place(t.held))
			return true
		}
	case widget.PointerUp:
		if held := t.held; held != toolNone {
			t.held = toolNone
			if e.Pos.In(t.place(held)) {
				t.press(held)
			}
		}
		return true
	case widget.KeyDown:
		if e.Key == widget.KeyEnter && t.percent.Focused() {
			n, err := strconv.Atoi(strings.TrimSuffix(t.percent.Text(), "%"))
			if err != nil {
				n = 0
			}
			s.SetFocus(nil)
			t.setPercent(n)
			return true
		}
	}
	return false
}

// setPercent changes the range of the scanners that is shown, and shows it.
func (t *toolbar) setPercent(n int) {
	if n = max(3, min(n, 100)); n != t.app.Settings.ScanRadar {
		t.app.Settings.ScanRadar = n
		t.app.Settings.ScanMode |= viewRanges
	}
	t.changed()
}

func (t *toolbar) changed() {
	t.app.SaveSettings()
	t.app.Refresh()
}

// switchOn chooses a view.
func (t *toolbar) switchOn(view tool) {
	t.app.Settings.ScanMode = t.app.Settings.ScanMode&^viewMask | uint16(view)
	t.changed()
}

func (t *toolbar) toggle(which tool) {
	t.app.Settings.ScanMode ^= which.bit()
	t.changed()
}

// press does what a button is for. A menu opens below it.
func (t *toolbar) press(which tool) {
	r := t.place(which)
	t.pressAt(which, image.Pt(r.Min.X, r.Max.Y))
}

// pressAt is the same with the place for the menu.
func (t *toolbar) pressAt(which tool, at image.Point) {
	var items []widget.MenuItem
	switch {
	case which <= toolLastView:
		t.switchOn(which)
		return
	case which == toolMinefields:
		items = t.minefieldMenu()
	case which == toolDesignMenu:
		items = t.designMenu()
	case which == toolClassMenu:
		items = t.classMenu()
	case which == toolZoom:
		items = t.zoomMenu()
	default:
		t.toggle(which)
		return
	}
	widget.OpenMenu(t.app.Stack, at, items)
}

func (t *toolbar) minefieldMenu() []widget.MenuItem {
	const all, none, firstSet = 1263, 1264, 1265
	s := &t.app.Settings
	mines := s.ScanMines
	if s.ScanMode&viewMinefields == 0 {
		mines = 0
	}
	item := func(text int, set uint8, checked bool) widget.MenuItem {
		return widget.MenuItem{Text: t.app.Text(text), Checked: checked, Action: func() {
			s.ScanMines = set
			s.ScanMode &^= viewMinefields
			if set != 0 {
				s.ScanMode |= viewMinefields
			}
			t.changed()
		}}
	}
	items := []widget.MenuItem{item(all, 15, mines == 15), item(none, 0, mines == 0), {}}
	for n := range 4 {
		items = append(items, item(firstSet+n, mines^1<<n, mines>>n&1 != 0))
	}
	return items
}

// filterMenu has All, Invert, None and the bits of a filter. A choice that
// lets something through switches the filter on.
func (t *toolbar) filterMenu(filter *uint32, every uint32, on uint16, names map[int]string) []widget.MenuItem {
	const firstText = 1260
	item := func(text string, changed uint32, value func() uint32, checked bool) widget.MenuItem {
		return widget.MenuItem{Text: noMnemonic(text), Checked: checked, Action: func() {
			if *filter = value(); *filter&changed != 0 {
				t.app.Settings.ScanMode |= on
			}
			t.changed()
		}}
	}
	items := []widget.MenuItem{
		item(t.app.Text(firstText), every, func() uint32 { return every }, false),
		item(t.app.Text(firstText+1), every, func() uint32 { return *filter ^ every }, false),
		item(t.app.Text(firstText+2), every, func() uint32 { return 0 }, false),
		{},
	}
	for n := range 32 {
		if name, ok := names[n]; ok {
			items = append(items, item(name, 1<<n, func() uint32 { return *filter ^ 1<<n }, *filter>>n&1 != 0))
		}
	}
	return items
}

func (t *toolbar) designMenu() []widget.MenuItem {
	names := map[int]string{}
	if c := t.app.Game; c != nil {
		for n := range c.Game.ShipDesigns[c.Player] {
			if d := &c.Game.ShipDesigns[c.Player][n]; d.Flags&engine.DesignFree == 0 {
				names[n] = client.Text(d.Name[:])
			}
		}
	}
	return t.filterMenu(&t.app.Settings.ScanFilter, 0xffff, viewDesigns, names)
}

func (t *toolbar) classMenu() []widget.MenuItem {
	const firstClass, classes = 377, 8
	names := map[int]string{}
	for n := range classes {
		names[n] = t.app.Text(firstClass + n)
	}
	return t.filterMenu(&t.app.Settings.ScanEnemyFilter, 1<<classes-1, viewClasses, names)
}

func (t *toolbar) zoomMenu() []widget.MenuItem {
	var items []widget.MenuItem
	for n, percent := range [...]int{25, 38, 50, 75, 100, 125, 150, 200, 400} {
		item := t.app.menuItem(CmdZoom25 + Command(n))
		item.Text = strconv.Itoa(percent) + "%"
		items = append(items, item)
	}
	return items
}

// noMnemonic writes a text for a menu when an "&" in it is an "&".
func noMnemonic(s string) string { return strings.ReplaceAll(s, "&", "&&") }
