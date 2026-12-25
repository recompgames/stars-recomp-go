package ui

import (
	"image"
	"slices"
	"strconv"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// productionDialog changes the queue of the commanded planet (production_dialog_proc).
type productionDialog struct {
	*widget.Dialog
	app              *App
	edit             *client.Production
	available, queue *widget.List
	leftovers        *widget.CheckBox
	row              int // on a phone or television the check box has a row of its own, so high
}

// mark is the place of the blue mark that has the menu of the templates.
func (x *productionDialog) mark() image.Rectangle {
	body := x.Body()
	corner := image.Pt(body.Min.X+6, body.Max.Y-5*line/2-12-x.row)
	return image.Rectangle{Min: corner, Max: corner.Add(image.Pt(line, line|1))}
}

func (a *App) editProduction() {
	const (
		dialogID, leftoversID, availableID, queueID     = "93", 139, 1046, 1047
		addID, removeID, clearID, previousID, nextID    = 1048, 1049, 1069, 1070, 1071
		upID, downID                                    = 1081, 1082
		wide, high, narrow, linesHigh                   = 760, 580, 610, 24
		gap, mostStep, steps, top, panelMargin, linesOf = 6, 50, 5, 8, 24, 17
	)
	x := &productionDialog{Dialog: a.dialog(dialogID), app: a}
	size := image.Pt(wide, high)
	if a.Settings.Layout == 2 {
		size = image.Pt(narrow, (line+1)*linesHigh)
	}
	size = image.Pt(min(size.X, a.Stack.Size.X), min(size.Y, a.Stack.Size.Y))
	column := 0
	if c := a.Stack.Compact; c != nil { // the page scrolls, so the dialog can be as large as its buttons need
		const leastWide, middle = 380, 80
		x.row, column = tileButton+gap, middle
		list := (max(c.Target, tileButton+2)-tileButton+gap/2)*steps + line*9 + line
		around := x.Rect.Dy() - x.Body().Dy()
		size = image.Pt(max(size.X, leastWide), max(size.Y, list+line*linesOf/2+panelMargin+x.row+around))
	}
	x.Rect.Max = x.Rect.Min.Add(size)
	x.available, x.queue = widget.Find[*widget.List](x.Dialog, availableID), widget.Find[*widget.List](x.Dialog, queueID)
	x.leftovers = widget.Find[*widget.CheckBox](x.Dialog, leftoversID)
	button := func(id int, run func()) *widget.Button {
		b := widget.Find[*widget.Button](x.Dialog, id)
		b.OnClick = run
		return b
	}

	// the lists at the sides, the buttons for them between, the others below
	body := x.Body()
	inner := body.Size()
	listHeight := -(line*linesOf)/2 + inner.Y - panelMargin - x.row
	put := func(w widget.Widget, left, y, width, height int) {
		w.Common().Rect = image.Rect(left, y, left+width, y+height).Add(body.Min)
	}
	left := inner.X*11/20 + 16
	width, y := (inner.X-left)/4, inner.Y-(tileButton+gap)
	if column == 0 {
		column = width + 24
		put(x.leftovers, gap, y, left-2*gap, tileButton)
	} else {
		left, width = gap, (inner.X-gap)/4
		put(x.leftovers, gap, y-x.row, inner.X-2*gap, tileButton)
	}
	previous, next := button(previousID, func() { x.neighbour(false) }), button(nextID, func() { x.neighbour(true) })
	for n, b := range []*widget.Button{previous, next, x.Default, x.Cancel} {
		put(b, left+n*width, y, width-gap, tileButton)
	}
	left = inner.X/2 - (column-gap)/2
	step := (listHeight-line*9)/steps + tileButton - gap/2
	y = top
	if step > mostStep {
		y, step = (step-mostStep)*steps/2+top, mostStep
	}
	for n, b := range []*widget.Button{
		button(addID, x.add), button(removeID, x.remove), button(upID, func() { x.move(-1) }), button(downID, func() { x.move(1) }),
		button(clearID, func() {
			x.edit.Clear()
			x.listAgain()
		}),
	} {
		put(b, left, y+n*step, column-gap, tileButton)
	}
	const row = line + 2
	listHeight = (listHeight-2)/row*row + 2 // whole lines
	put(x.available, gap, gap, left-2*gap, listHeight)
	put(x.queue, left+column, gap, left-2*gap, listHeight)

	x.available.RowHeight, x.queue.RowHeight = row, row
	x.available.DrawRow, x.queue.DrawRow = x.drawAvailable, x.drawQueue
	x.available.OnOpen, x.queue.OnOpen = func(int) { x.add() }, func(int) { x.remove() }
	x.queue.OnSelect = func(n int) { x.edit.Line = n }
	x.leftovers.OnChange = func(on bool) { x.edit.SetLeftovers(on) }
	previous.Disabled = len(a.order(engine.ObjectPlanet)) <= 1
	next.Disabled = previous.Disabled
	x.Default.OnClick = func() {
		a.Stack.Close(x.Dialog)
		x.edit.Accept()
		a.Refresh()
	}
	panel := &area{draw: x.drawPanel, handle: x.clickPanel}
	panel.Rect = body
	x.Kids = append([]widget.Widget{panel, over(pointerInfo, func(p image.Point) bool { return p.In(x.mark()) })}, x.Kids...)
	x.open()
	a.showAt(x.Dialog, productionPlace)
}

// open begins with the queue of the commanded planet.
func (x *productionDialog) open() {
	const title = 813
	g := x.app.Game
	x.edit = g.EditProduction(g.ID)
	x.Title = x.app.Text(title, g.PlanetName(g.ID))
	x.available.Index = 0
	x.list()
}

// list shows both lists as they are now.
func (x *productionDialog) list() {
	x.available.Rows = make([]string, len(x.edit.Available()))
	x.available.ScrollTo(x.available.Top())
	x.queue.Rows = make([]string, 1+len(x.edit.Planet.Queue))
	x.queue.Select(x.edit.Line)
	x.leftovers.Checked = x.edit.Leftovers()
}

// listAgain does so from the first lines on.
func (x *productionDialog) listAgain() {
	x.edit.Line, x.available.Index = 0, 0
	x.list()
}

func (x *productionDialog) add() {
	offered := x.edit.Available()
	if n := x.available.Index; n >= 0 && n < len(offered) {
		x.edit.Add(offered[n], uint16(x.app.step(client.MostOfAnItem)))
		x.list()
	}
}

func (x *productionDialog) remove() {
	x.edit.Remove(uint16(x.app.step(client.MostOfAnItem)))
	x.list()
}

func (x *productionDialog) move(by int) {
	x.edit.Move(by)
	x.list()
}

// neighbour keeps the queue and goes on with another planet; with Shift with one that has a dock.
func (x *productionDialog) neighbour(next bool) {
	x.edit.Accept()
	x.app.main().neighbour(next, x.app.mouse.Shift)
	x.open()
}

func (x *productionDialog) drawAvailable(c *widget.Canvas, n int, r image.Rectangle, selected bool) {
	e := x.edit.Available()[n]
	col := widget.Black
	if e.Class() == engine.ProdClassShip {
		col = darkGreen
		if e.Item() >= engine.StarbaseDesignBase {
			col = darkBlue
		}
	}
	drawListLine(c, r, x.app.Game.OfferedName(x.edit.Planet, e), "", col, selected, client.Automatic(e))
}

func (x *productionDialog) drawQueue(c *widget.Canvas, n int, r image.Rectangle, selected bool) {
	const empty, topOfQueue = 811, 812
	switch {
	case n > 0:
		x.app.drawQueueLine(c, x.edit.Planet, n-1, r, selected)
	case len(x.edit.Planet.Queue) == 0:
		drawListLine(c, r, x.app.Text(empty), "", widget.Black, selected, false)
	default:
		drawListLine(c, r, x.app.Text(topOfQueue), "", widget.Black, selected, false)
	}
}

// drawPanel shows what the selected lines cost, below their lists (production_paint_cost_panel).
func (x *productionDialog) drawPanel(c *widget.Canvas, _ image.Rectangle) {
	const templateHint, done = 206, 815
	a := x.app
	mark := x.mark()
	diamond(c, mark)
	c.Text(image.Pt(mark.Max.X+4, mark.Min.Y), a.Text(templateHint), bold)
	if n, offered := x.available.Index, x.edit.Available(); n >= 0 && n < len(offered) {
		x.drawCost(c, x.available.Rect, offered[n].WithQuantity(1))
	}
	n := x.edit.Line - 1
	if n < 0 {
		return
	}
	e := x.edit.Planet.Queue[n]
	y := x.drawCost(c, x.queue.Rect, e) + line*3/2
	x.drawDone(c, y, a.Text(done, e.Percent())+a.Game.ReadyText(x.edit.Planet, n))
}

// drawDone tells when the chosen line will be done. The queue is narrow on a phone: the text gets a second line there.
func (x *productionDialog) drawDone(c *widget.Canvas, y int, text string) {
	at := image.Pt(x.queue.Rect.Min.X, y)
	if x.app.Stack.Compact == nil {
		c.Text(at, text, bold)
		return
	}
	c.TextBox(image.Rectangle{Min: at, Max: image.Pt(x.queue.Rect.Max.X, y+2*line)}, text, bold)
}

func (x *productionDialog) drawCost(c *widget.Canvas, list image.Rectangle, e engine.ProdItem) (y int) {
	const heading, indent = 814, 20
	unit := widget.Style{}.Width("kT")
	y = list.Max.Y + 4
	c.Text(image.Pt(list.Min.X, y), x.app.Text(heading), bold)
	names, colors := append(slices.Clone(cargoNames[:engine.Minerals]), "Resources"), append(slices.Clone(cargoColors[:engine.Minerals]), widget.Black)
	for n, amount := range x.app.Game.Game.ItemCost(x.edit.Planet, e, x.app.Game.Player) {
		y += line
		c.Text(image.Pt(list.Min.X+indent, y), names[n], widget.Style{Bold: true, Color: colors[n]})
		right := list.Max.X - indent - unit
		textRight(c, right-2, y, strconv.Itoa(int(amount)), widget.Style{})
		if n < engine.Minerals {
			c.Text(image.Pt(right, y), "kT", widget.Style{})
		}
	}
	return y
}

// clickPanel is for the blue mark: the templates, or help about them.
func (x *productionDialog) clickPanel(_ *widget.Stack, e widget.Event) bool {
	const help = 207
	if e.Kind != widget.PointerDown || !e.Pos.In(x.mark()) {
		return false
	}
	a := x.app
	if !e.Right {
		a.explain(subject{Kind: subjectText, Text: a.Text(help)}, e.Pos)
		return true
	}
	var items []widget.MenuItem
	for _, p := range a.templates() {
		if p.Name != "" {
			items = append(items, widget.MenuItem{Text: noMnemonic(p.Name), Action: func() {
				x.edit.Load(p.Kind, p.Items)
				x.listAgain()
			}})
		}
	}
	items = append(items, widget.MenuItem{}, widget.MenuItem{Text: noMnemonic(a.Text(customizeText)), Action: x.customize})
	widget.OpenMenu(a.Stack, e.Pos, items)
	return true
}

// templates are the four production templates of the player. The first one always is there.
func (a *App) templates() []ProductionPreset {
	sets := slices.Clone(a.Settings.Productions)
	sets = append(sets, make([]ProductionPreset, max(0, presets-len(sets)))...)
	if len(a.Settings.Productions) == 0 {
		zip := a.Game.Me().ZipProduction
		sets[0].Kind = zip[0]
		for n := range min(int(zip[1]), client.MostTemplate) {
			sets[0].Items = append(sets[0].Items, uint16(zip[2+2*n])|uint16(zip[3+2*n])<<8)
		}
	}
	sets[0].Name = a.Text(defaultTemplate)
	return sets
}

// customize changes the templates (ZIPPRODDLG).
func (x *productionDialog) customize() {
	const title, renameTitle, noItems, research = 556, 1202, 1203, 1205
	a := x.app
	before, sets := a.Settings.Productions, a.templates()
	a.Settings.Productions = sets
	a.customize(presetDialog{
		place: templatePlace,
		title: title, renameTitle: renameTitle, fixed: true,
		name:    func(n int) *string { return &sets[n].Name },
		fill:    func(n int) { sets[n].Kind, sets[n].Items = x.edit.Template() },
		clear:   func(int) {},
		restore: func() { a.Settings.Productions = before },
		note:    func(n int) string { return a.Text(research + int(sets[n].Kind&1)) },
		lines: func(n int) (lines []string) {
			if sets[n].Name != "" {
				for _, item := range sets[n].Items {
					lines = append(lines, a.Game.TemplateLine(item))
				}
			}
			if lines == nil {
				lines = []string{a.Text(noItems)}
			}
			return lines
		},
	})
}
