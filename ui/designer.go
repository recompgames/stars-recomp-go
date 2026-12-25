package ui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Controls of the ship designer (src/ui/ship_designer.c).
const (
	idPartList  = 2060
	idShips     = 2064
	idStarbases = 2065
	idFirstView = 2066
	idLastView  = 2069
	idCopy      = 2070
	idDelete    = 2071
	idEdit      = 2072
	idDesigns   = 2074
	idName      = 2075
)

const (
	designerWidth    = 610
	designerHeight   = 450
	designDetailsTop = 340
	partRowHeight    = 66
	designerPlace    = "designer_place"
)

// designer is the open ship designer.
type designer struct {
	app        *App
	d          *widget.Dialog
	body       *area
	carried    *area // the part that follows the mouse
	list       *partList
	lines      *widget.DropDown
	name       *widget.TextField
	kind, view *widget.RadioGroup
	choosing   []widget.Widget // hidden while a design is edited
	arrows     [2]*arrowButton

	designs []client.DesignPlace // in lines, in the views of designs
	hulls   []uint16             // the same for hulls
	parts   []engine.DesignSlot  // in list
	shown   *engine.ShipDesign   // nil = none
	edited  *client.Designer     // nil unless a design is edited
	picture designPicture
	from    int // the slot from which the carried part comes, or client.FromList
	part    engine.DesignSlot
	grip    image.Point // where the mouse holds the part
}

// partList lets the player drag parts out of the list, and explains them.
type partList struct {
	*widget.List
	press func(s *widget.Stack, e widget.Event)
	drag  func(e widget.Event) bool
}

func (l *partList) Handle(s *widget.Stack, e widget.Event) bool {
	if e.Kind == widget.PointerMove || e.Kind == widget.PointerUp {
		if l.drag(e) {
			return true
		}
	}
	used := l.List.Handle(s, e)
	if used && e.Kind == widget.PointerDown && l.RowAt(e.Pos) >= 0 {
		l.press(s, e)
	}
	return used
}

func (a *App) openDesigner() {
	x := &designer{app: a, from: nothingSelected}
	d := a.dialog("92")
	x.d = d
	size := image.Pt(designerWidth, designerHeight)
	if a.highDisplay() {
		size.Y += 3 * line
	}
	d.Rect = widget.NewDialog(d.Title, size).Rect
	x.lines, x.name = widget.Find[*widget.DropDown](d, idDesigns), field(d, idName)
	x.kind, x.view = radios(d, idShips), radios(d, idFirstView)
	list := widget.Find[*widget.List](d, idPartList)
	list.RowHeight = partRowHeight
	x.list = &partList{List: list, press: x.pressList, drag: x.pull}
	list.DrawRow = x.drawPart
	list.OnSelect = func(int) { x.picture.selected = client.FromList }
	for n, w := range d.Kids {
		if w == widget.Widget(list) {
			d.Kids[n] = x.list
		}
	}
	x.body = &area{draw: x.draw, handle: x.handle}
	x.carried = &area{draw: func(c *widget.Canvas, r image.Rectangle) {
		a.Assets.drawPart(c, a.mouse.Pos.Sub(x.grip), a.Game.Record(x.part.Category, x.part.Item).Picture)
	}}
	x.body.Rect, x.carried.Rect, x.carried.Hidden = d.Body(), d.Body(), true
	const designTitle, viewTitle = 724, 725
	frames := [2]*widget.GroupBox{around(d, a.Text(designTitle), idShips, idStarbases), around(d, a.Text(viewTitle), idFirstView, idLastView)}
	behind(d, x.body, frames[0], frames[1], &pointers{at: x.pointer})
	x.choosing = []widget.Widget{frames[0], frames[1]}
	for _, id := range [...]int{idCopy, idEdit, idDelete} {
		x.choosing = append(x.choosing, button(d, id))
	}
	for _, g := range [...]*widget.RadioGroup{x.kind, x.view} {
		for _, b := range g.Buttons {
			x.choosing = append(x.choosing, b)
		}
	}
	const arrowsLeft, arrowsTop, arrowSize, pictureFromRight = 21, 75, 14, 338
	for n, by := range [...]int{-1, 1} {
		at := d.Body().Min.Add(image.Pt(designerWidth-pictureFromRight+arrowsLeft+n*arrowSize, arrowsTop))
		x.arrows[n] = newArrow(square(arrowSize, 0, 0).Add(at), true, by, func() { x.edited.NextPicture(by) })
		d.Add(x.arrows[n])
	}
	d.Add(x.carried)

	x.kind.Choose(0)
	x.view.Choose(client.DesignerExisting)
	x.kind.OnChange = func(int) {
		x.fillParts(0)
		x.fill(0)
	}
	x.view.OnChange = func(int) { x.fill(0) }
	x.lines.OnChange = func(int) { x.choose() }
	x.name.OnChange = x.rename
	button(d, idCopy).OnClick = x.copy
	button(d, idDelete).OnClick = x.delete
	button(d, idEdit).OnClick = func() {
		if a.tutorialAllows(client.DesignEdit) {
			x.edit(a.Game.EditDesign(x.designs[x.lines.Index]))
		}
	}
	button(d, widget.IDOK).OnClick = x.accept
	d.Cancel.OnClick = x.cancel
	a.designing = x.screen
	a.showAt(d, designerPlace)
	x.arrange()
	x.fillParts(0)
	x.fill(0)
}

func (x *designer) starbases() bool { return x.kind.Index == 1 }

// mode is one of the four views, or client.DesignerEdits.
func (x *designer) mode() int {
	if x.edited != nil {
		return client.DesignerEdits
	}
	return x.view.Index
}

// screen is App.designing.
func (x *designer) screen() client.DesignerScreen {
	s := client.DesignerScreen{Open: true, Starbases: x.starbases(), View: x.mode(), Choice: x.lines.Index}
	if x.shown != nil {
		s.Design = *x.shown
	}
	return s
}

// put places a control in the dialog.
func (x *designer) put(w widget.Widget, left, top, width, height int) {
	w.Common().Rect = image.Rect(left, top, left+width, top+height).Add(x.d.Body().Min)
}

// arrange shows the controls that the view needs, at their places.
func (x *designer) arrange() {
	const done, cancel, comboHeight = 722, 723, 21
	const width, listHeight, nameHeight, buttonWidth, buttonHeight, margin = 240, 266, 3 * line / 2, 60, 3 * line / 2, 6
	editing := x.edited != nil
	for _, w := range x.choosing {
		w.Common().Hidden = editing
	}
	for _, b := range x.arrows {
		b.Hidden = !editing
	}
	ok, bottom := button(x.d, widget.IDOK), x.d.Body().Dy()-buttonHeight-margin
	ok.Hidden, x.name.Hidden = !editing, !editing
	x.d.Default = ok
	x.d.Cancel.Text = x.app.Text(cancel)
	if !editing {
		x.d.Cancel.Text = x.app.Text(done)
		x.d.Default = x.d.Cancel
	}
	x.put(ok, designerWidth-198, bottom, buttonWidth, buttonHeight)
	x.put(x.d.Cancel, designerWidth-132, bottom, buttonWidth, buttonHeight)
	x.put(x.name, designerWidth-264, 8, width, nameHeight)
	x.list.Hidden = x.mode() < client.DesignerParts
	switch x.mode() {
	case client.DesignerEdits:
		x.put(x.list, 16, 32, width, listHeight)
		x.put(x.lines, 16, 8, width, comboHeight)
	case client.DesignerParts:
		x.put(x.list, designerWidth-256, 32, width, listHeight)
		x.put(x.lines, designerWidth-256, 8, width, comboHeight)
	default:
		x.put(x.lines, designerWidth-264, 8, width, comboHeight)
	}
}

// fill lists what the view shows and chooses a line.
func (x *designer) fill(index int) {
	g := x.app.Game
	x.shown, x.lines.Rows, x.designs, x.hulls = nil, nil, nil, nil
	add := func(name string) { x.lines.Rows = append(x.lines.Rows, name) }
	switch x.mode() {
	case client.DesignerExisting:
		x.designs = g.OwnDesigns(x.starbases())
		for _, p := range x.designs {
			add(client.Text(g.Design(p).Name[:]))
		}
	case client.DesignerHulls:
		x.hulls = g.UsableHulls(x.starbases())
		for _, hull := range x.hulls {
			add(g.Game.Hull(hull).Name)
		}
	case client.DesignerEnemy:
		x.designs = g.ForeignDesigns(x.starbases())
		for _, p := range x.designs {
			add(g.PlayerName(p.Player, client.NameForm{Start: true}) + " " + client.Text(g.Design(p).Name[:]))
		}
	default:
		texts, _ := x.categories()
		for _, n := range texts {
			add(x.app.Text(int(n)))
		}
	}
	x.lines.Index = min(index, len(x.lines.Rows)-1)
	x.arrange()
	x.choose()
}

// categories are the names of the lines of the part list and what they stand for.
func (x *designer) categories() (texts, categories []uint16) {
	l := &x.app.Assets.Data.Rules.DesignerLines
	if x.starbases() {
		return l.StarbaseTexts, l.StarbaseCategories
	}
	return l.ShipTexts, l.ShipCategories
}

func (x *designer) fillParts(index int) {
	_, categories := x.categories()
	x.parts = x.app.Game.PartsFor(categories[index], x.starbases())
	x.list.Rows, x.list.Index = make([]string, len(x.parts)), -1
	x.list.ScrollTo(0)
}

// choose shows what the line of the drop-down list stands for.
func (x *designer) choose() {
	g, n := x.app.Game, x.lines.Index
	remove, edit := button(x.d, idDelete), button(x.d, idEdit)
	remove.Disabled, edit.Disabled = true, true
	x.picture.selected = nothingSelected
	switch {
	case x.mode() >= client.DesignerParts:
		x.fillParts(n)
	case n < 0:
		x.shown = nil
	case x.mode() == client.DesignerHulls:
		x.showHull(x.hulls[n])
	default:
		if x.shown = g.Design(x.designs[n]); x.mode() == client.DesignerExisting {
			edit.Disabled, remove.Disabled = !g.CanEditDesign(x.designs[n]), !g.CanDeleteDesign(x.designs[n])
		} else if x.shown.Version != engine.InfoLevelEverything {
			x.showHull(x.shown.Hull)
		}
	}
	button(x.d, idCopy).Disabled = x.mode() > client.DesignerEnemy || x.shown == nil || !g.HasFreeDesign(x.starbases())
	x.app.tutorialStep()
}

func (x *designer) showHull(number uint16) {
	d := x.app.Game.BareHull(number)
	x.shown = &d
}

// shorten cuts a name to what the lists have room for.
func shorten(name string) string {
	const widest = 160
	letters := []rune(name)
	for (widget.Style{}).Width(string(letters)) > widest {
		letters = letters[:len(letters)-1]
	}
	return string(letters)
}

func (x *designer) rename(name string) {
	if short := shorten(name); short != name {
		x.name.Cut(len([]rune(short)))
		name = short
	}
	client.SetText(&x.edited.Name, name)
	x.app.tutorialStep()
}

// edit takes a design into the hull, so that its parts can be moved.
func (x *designer) edit(d *client.Designer) {
	const longestName = 31
	x.edited = d
	x.name.Limit = longestName
	x.name.SetText(client.Text(d.Name[:]))
	x.fill(0)
	x.shown = &d.ShipDesign
	x.app.tutorialStep()
}

func (x *designer) copy() {
	g, n := x.app.Game, x.lines.Index
	if !x.app.tutorialAllows(client.DesignCopy) {
		return
	}
	var d *client.Designer
	var err error
	if x.mode() == client.DesignerHulls {
		d, err = g.CopyHull(x.hulls[n])
	} else {
		d, err = g.CopyDesign(x.designs[n], shorten)
	}
	if x.said(err) {
		return
	}
	x.view.Index = client.DesignerExisting
	x.edit(d)
}

// said tells the player what went wrong, if anything.
func (x *designer) said(err error) bool {
	var text client.Refusal
	switch {
	case errors.As(err, &text):
		x.app.Say(int(text))
	case err != nil:
		x.app.sayError(err)
	}
	return err != nil
}

func (x *designer) delete() {
	const title = 726
	g, p := x.app.Game, x.designs[x.lines.Index]
	if !x.app.tutorialAllows(client.DesignDelete) {
		return
	}
	remove := func() {
		x.said(g.DeleteDesign(p))
		x.fill(0)
		x.app.Refresh()
	}
	question := g.DeleteQuestion(p)
	if question == "" {
		remove()
		return
	}
	ask := widget.Message(x.app.Stack, x.app.Text(title), question, []string{"Yes", "No"}, func(n int) {
		if n == 0 {
			remove()
		}
	})
	x.app.Stack.SetFocus(ask.Cancel) // so that Enter is a no
}

// accept is the OK button, which is there while a design is edited.
func (x *designer) accept() {
	if x.carrying() {
		return
	}
	missing := !x.starbases() && x.edited.Slots[0].Count == 0 // that is said before the tutorial warns
	if !missing && !x.app.tutorialAllows(client.DesignAccept) {
		return
	}
	if x.said(x.edited.Accept(x.name.Text())) {
		return
	}
	place := x.edited.Place
	index := 0
	for n, p := range x.app.Game.OwnDesigns(x.starbases()) {
		if p == place {
			index = n
		}
	}
	x.back(index)
}

// back returns from the edited design to the existing ones.
func (x *designer) back(index int) {
	x.edited = nil
	x.view.Index = client.DesignerExisting
	x.fillParts(0)
	x.fill(index)
}

// cancel forgets the edited design, or closes the designer.
func (x *designer) cancel() {
	if x.carrying() {
		return
	}
	a := x.app
	if x.edited == nil {
		a.designing = nil
		a.Stack.Close(x.d)
		a.Refresh()
		a.tutorialStep()
		return
	}
	if a.tutorialAllows(client.DesignCancelEdit) {
		x.said(x.edited.Cancel())
		x.back(0)
	}
}

// ---- the mouse

// pressList is called when a line of the part list is selected already.
func (x *designer) pressList(s *widget.Stack, e widget.Event) {
	const textWidth = 180
	x.picture.selected = client.FromList
	n := x.list.Index
	if e.Pos.X-x.list.Rect.Min.X >= slotSize {
		return
	}
	part := x.parts[n]
	if e.Right {
		x.app.showPart(part, e.Pos)
		return
	}
	if x.edited == nil {
		return
	}
	if reason := x.edited.WhyNot(part); reason != 0 {
		x.app.explainText(reason, textWidth, e.Pos)
		return
	}
	if x.app.layout != layoutDesktop { // slotMenu puts it into a slot
		return
	}
	top := x.list.Rect.Min.Y + 1 + (n-x.list.Top())*partRowHeight
	x.carry(client.FromList, part, e.Pos.Sub(image.Pt(x.list.Rect.Min.X+2, top+1)))
}

func (x *designer) carry(from int, part engine.DesignSlot, grip image.Point) {
	x.from, x.part, x.grip, x.carried.Hidden = from, part, grip, false
	x.carried.Rect = x.d.Rect
}

// carrying tells whether the mouse holds a part; the keys do nothing as long as it does.
func (x *designer) carrying() bool { return !x.carried.Hidden }

func (x *designer) handle(s *widget.Stack, e widget.Event) bool {
	if e.Kind != widget.PointerDown {
		return x.pull(e)
	}
	if x.shown == nil {
		return false
	}
	n := x.place().slotAt(e.Pos)
	if n == nothingSelected {
		return false
	}
	x.picture.selected = n
	if x.app.layout != layoutDesktop && x.edited != nil && !e.Right {
		x.slotMenu(n, e.Pos)
		return true
	}
	switch part := x.shown.Slots[n]; {
	case part.Count == 0:
	case e.Right:
		x.app.showPart(part, e.Pos)
	case x.edited != nil && x.app.layout == layoutDesktop:
		x.carry(n, part, e.Pos.Sub(x.picture.slot(n).Min))
	}
	return true
}

// slotMenu does on a phone or a television what a mouse does by carrying parts: it puts the part that is selected in
// the list into a slot, or takes out what is there.
func (x *designer) slotMenu(slot int, at image.Point) {
	const textWidth = 180
	d := x.edited
	var menu []widget.MenuItem
	add := func(text string, from int, part engine.DesignSlot, able bool, do func(count uint8)) {
		var last uint8
		for _, keys := range [...]struct{ shift, ctrl bool }{{}, {true, false}, {false, true}} {
			count := d.DropCount(from, keys.shift, keys.ctrl)
			words := strconv.Itoa(int(count))
			if keys.ctrl {
				words = "all"
			}
			if count == last {
				continue
			}
			last = count
			menu = append(menu, widget.MenuItem{Text: text + words + " " + x.app.Game.Record(part.Category, part.Item).Name, Disabled: !able, Action: func() {
				do(count)
				x.app.tutorialStep()
			}})
		}
	}
	if n := x.list.Index; n >= 0 {
		part := x.parts[n]
		if reason := d.WhyNot(part); reason != 0 {
			menu = append(menu, widget.MenuItem{Text: "Why not " + x.app.Game.Record(part.Category, part.Item).Name + "?",
				Action: func() { x.app.explainText(reason, textWidth, at) }})
		} else {
			add("Put ", client.FromList, part, d.Fits(part, slot), func(count uint8) {
				part.Count = count
				d.Put(part, client.FromList, slot)
			})
		}
	}
	if part := x.shown.Slots[slot]; part.Count != 0 {
		if len(menu) > 0 {
			menu = append(menu, widget.MenuItem{})
		}
		add("Take out ", slot, part, true, func(count uint8) { d.TakeOut(slot, count) })
		menu = append(menu, widget.MenuItem{Text: "Explain", Action: func() { x.app.showPart(part, at) }})
	}
	if len(menu) > 0 {
		widget.OpenMenu(x.app.Stack, at, menu)
	}
}

// pull is for the moves of the mouse while it carries a part, and drops it when the button is released.
func (x *designer) pull(e widget.Event) bool {
	if !x.carrying() {
		return false
	}
	if e.Kind != widget.PointerUp {
		return true
	}
	x.carried.Hidden = true
	part, d := x.part, x.edited
	part.Count = d.DropCount(x.from, e.Shift, e.Ctrl)
	switch slot := x.place().slotAt(e.Pos); {
	case slot == x.from:
	case slot != nothingSelected:
		if d.Fits(part, slot) {
			d.Put(part, x.from, slot)
			x.picture.selected = slot
		}
	case x.from >= 0 && x.leftHalf(e.Pos):
		d.TakeOut(x.from, part.Count)
	}
	x.app.tutorialStep()
	return true
}

// pointer is set_arrow_cursor, the cursor of FAKELISTPROC and, for a carried part, set_drag_cursor.
func (x *designer) pointer(at image.Point) string {
	if x.carrying() {
		part := x.part
		part.Count = x.edited.DropCount(x.from, x.app.mouse.Shift, x.app.mouse.Ctrl)
		switch slot := x.place().slotAt(at); {
		case slot != nothingSelected && (slot == x.from || x.edited.Fits(part, slot)):
			return ""
		case slot == nothingSelected && x.from >= 0 && x.leftHalf(at):
			return pointerRemove
		}
		return pointerCarry
	}
	arrow := func(b *arrowButton) bool { return !b.Hidden && at.In(b.Rect) }
	if arrow(x.arrows[0]) || arrow(x.arrows[1]) || !x.list.Hidden && at.In(x.list.Rect) && at.X-x.list.Rect.Min.X < slotSize {
		return pointerHot
	}
	return ""
}

func (x *designer) leftHalf(at image.Point) bool { return at.X < x.body.Rect.Min.X+designerWidth/2 }

// ---- drawing

// place tells the picture of the hull where it is.
func (x *designer) place() *designPicture {
	at := x.d.Body().Min
	p := &x.picture
	p.app, p.design, p.view = x.app, x.shown, x.mode()
	p.picture, p.origin = at.Add(image.Pt(designerWidth-338, 6)), at.Add(image.Pt(designerWidth-330, 32))
	return p
}

func (x *designer) draw(c *widget.Canvas, r image.Rectangle) {
	const widthOfNumbers, rightMargin, bottomMargin = 320, 4, 32
	top := r.Min.Y + designDetailsTop
	if x.starbases() {
		top += line
	}
	p := x.place()
	if x.shown != nil {
		p.drawHull(c)
		right := r.Max.X - rightMargin
		p.drawNumbers(c, image.Rect(right-widthOfNumbers, top, right, r.Max.Y-bottomMargin))
	}
	const detailsLeft, detailsRight = 8, 264
	details := image.Rect(r.Min.X+detailsLeft, top, r.Min.X+detailsRight, r.Max.Y-detailsLeft)
	switch {
	case p.selected == client.FromList && x.list.Index >= 0:
		x.drawDetails(c, details, x.parts[x.list.Index])
	case p.selected >= 0 && x.shown.Slots[p.selected].Count != 0:
		x.drawDetails(c, details, x.shown.Slots[p.selected])
	case p.selected >= 0:
		c.TextBox(details, x.app.Game.SlotNeeds(p.hull().Slots[p.selected]), bold)
	}
}

// drawDetails writes what parts cost and weigh.
func (x *designer) drawDetails(c *widget.Canvas, r image.Rectangle, part engine.DesignSlot) {
	const one, costOf, massText, unitRoom = 746, 751, 623, 64
	record := x.app.Game.Record(part.Category, part.Item)
	what := x.app.Text(one) + record.Name
	if part.Count != 1 {
		what = fmt.Sprintf("%d %ss", part.Count, record.Name)
	}
	c.Text(r.Min, x.app.Text(costOf, what), bold)
	cost, _ := x.app.Game.Game.PartCost(part.Category, part.Item, x.app.Game.Player, false)
	var costs [engine.Minerals + 1]uint32
	for n := range costs {
		costs[n] = uint32(cost[n]) * uint32(part.Count)
	}
	drawCosts(c, r.Min.X+indent, r.Max.X-indent-widget.Style{}.Width("kT")-unitRoom, r.Min.Y+line, costs)
	if !x.starbases() {
		c.Text(image.Pt(r.Min.X, r.Min.Y+5*line), x.app.Text(massText, int(record.Mass)*int(part.Count)), bold)
	}
}

func (x *designer) drawPart(c *widget.Canvas, n int, r image.Rectangle, selected bool) {
	back, front := x.partLineColors(selected)
	c.Fill(r, back)
	record := x.app.Game.Record(x.parts[n].Category, x.parts[n].Item)
	at := r.Min.Add(image.Pt(2, 1))
	x.app.Assets.drawPart(c, at, record.Picture)
	c.Text(at.Add(image.Pt(partRowHeight, slotSize/2-line/2)), record.Name, widget.Style{Color: front})
}

// partLineColors: the selected line is black only while the list has the focus.
func (x *designer) partLineColors(selected bool) (back, front color.Color) {
	if selected && x.list.Focused() {
		return widget.Black, widget.White
	}
	return widget.White, widget.Black
}
