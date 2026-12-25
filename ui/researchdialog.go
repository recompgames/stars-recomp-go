package ui

import (
	"fmt"
	"image"
	"image/color"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// researchDialog is the dialog about research (RESEARCHDLG in src/ui/research_dialog.c).
type researchDialog struct {
	*client.Research
	app    *App
	page   *area
	middle int // where the right half begins
	right  int // how wide it is
	labels int // the widest label there
}

const (
	currentText   = 440
	firstField    = 84 // "Energy"; the text before it is "<Same field>"
	researchPlace = "research_place"
	researchRow   = line + halfLine
	boxMargin     = 8
)

// Labels of the right half.
const (
	neededLabel = 76 + iota
	timeLabel
	incomeLabel
	lastYearLabel
	percentLabel
	budgetLabel
	nextFieldLabel
)

func (a *App) openResearch() {
	const fieldButtons, nextField, budgetSample = 1073, 1083, 894
	const buttonMark, middleMargin, rightMargin, rightLines, doneLeft, doneWidth = 64, 40, 48, 10, 152, 70
	x := &researchDialog{Research: a.Game.OpenResearch(), app: a}
	d := a.dialog("127")
	fields := 0
	for n := range engine.TechFields {
		fields = max(fields, bold.Width(a.Text(firstField+n)))
	}
	fields += buttonMark
	for label := neededLabel; label <= budgetLabel; label++ {
		x.labels = max(x.labels, bold.Width(a.Text(label)))
	}
	x.middle = bold.Width(a.Text(currentText)) + fields + middleMargin
	x.right = x.labels + bold.Width(a.Text(budgetSample)) + rightMargin
	y := 4*line - halfLine + 1
	height := y + engine.TechFields*researchRow + rightLines*line
	d.Rect = widget.NewDialog(d.Title, image.Pt(x.middle+x.right, height)).Rect
	corner := d.Body().Min

	group := radios(d, fieldButtons)
	for n := range engine.TechFields { // the controls of the template are not in the order of the fields
		b := widget.Find[*widget.Radio](d, fieldButtons+n)
		b.Text = a.Text(firstField + n)
		b.Rect = image.Rect(16, y+n*researchRow, 16+fields, y+(n+1)*researchRow).Add(corner)
		if n == int(x.Field) {
			group.Choose(b.Index())
		}
	}
	group.OnChange = func(index int) { x.Field = uint8(group.Buttons[index].ID - fieldButtons) }

	next := widget.Find[*widget.DropDown](d, nextField)
	for n := range engine.TechFields + 2 {
		next.Rows = append(next.Rows, a.Text(firstField-1+n))
	}
	// the first line is the same field, and the one with the lowest level the last
	switch {
	case x.Next < client.NextSameField:
		next.Index = int(x.Next) + 1
	case x.Next > client.NextSameField:
		next.Index = int(x.Next)
	}
	next.OnChange = func(n int) {
		switch {
		case n == 0:
			x.Next = client.NextSameField
		case n <= client.NextSameField:
			x.Next = uint8(n - 1)
		default:
			x.Next = uint8(n)
		}
	}
	x.page = &area{draw: x.draw, handle: x.press}
	x.page.Rect = d.Body()
	behind(d, x.page, over(pointerInfo, func(p image.Point) bool { return x.spot(p) != nil }))
	current := x.currentBox()
	valueX, comboY := x.valueX(), current.Min.Y+line+3*researchRow
	next.Rect = image.Rect(valueX-60, comboY-researchRow+line+2, current.Max.X-10, comboY-researchRow+line+2+next.Rect.Dy())
	for _, b := range upDown(image.Pt(x.numbersX()+bold.Width("%")+4, x.allocationBox().Min.Y+line+2*researchRow-3), func(by int) {
		if a.mouse.Shift {
			by *= 10
		}
		x.SetPercent(x.Percent + by)
	}) {
		d.Add(b)
	}
	done := d.Cancel
	done.Rect = image.Rect(0, 0, doneWidth, researchRow).Add(corner).Add(image.Pt(x.middle+x.right-doneLeft, height-researchRow-boxMargin))
	done.OnClick = func() {
		a.Stack.Close(d)
		a.done(x.Accept())
		a.tutorialStep()
	}
	a.showAt(d, researchPlace)
	a.tutorialStep()
}

// ---- the boxes

func (x *researchDialog) statusBox() image.Rectangle {
	return image.Rect(boxMargin, line, x.middle-boxMargin, 13*line).Add(x.page.Rect.Min)
}

func (x *researchDialog) comingBox() image.Rectangle {
	r := x.page.Rect
	return image.Rect(r.Min.X+boxMargin, x.statusBox().Max.Y+researchRow, r.Min.X+x.middle-boxMargin, r.Max.Y-boxMargin)
}

func (x *researchDialog) currentBox() image.Rectangle {
	return image.Rect(x.middle+boxMargin, line, x.middle+x.right-boxMargin, 8*line).Add(x.page.Rect.Min)
}

func (x *researchDialog) allocationBox() image.Rectangle {
	r := x.currentBox()
	r.Min.Y = r.Max.Y + researchRow
	r.Max.Y = r.Min.Y + 8*line
	return r
}

// valueX is where the values begin, and numbersX where the numbers of the lower box end.
func (x *researchDialog) valueX() int   { return x.currentBox().Min.X + x.labels + boxMargin }
func (x *researchDialog) numbersX() int { return x.valueX() + bold.Width("999999") }

func titledBox(c *widget.Canvas, r image.Rectangle, title string) {
	r.Min.Y -= halfLine
	g := widget.GroupBox{Text: title}
	g.Rect = r
	g.Draw(c)
}

func (x *researchDialog) draw(c *widget.Canvas, _ image.Rectangle) {
	x.drawStatus(c, x.statusBox())
	x.drawComing(c, x.comingBox())
	x.drawCurrent(c, x.currentBox())
	x.drawAllocation(c, x.allocationBox())
	for n, note := range x.notes() {
		c.Text(x.notePlace(n), note.text, bold)
	}
}

func (x *researchDialog) drawStatus(c *widget.Canvas, r image.Rectangle) {
	const title, fieldOfStudy = 68, 441
	a := x.app
	titledBox(c, r, a.Text(title))
	current := bold.Width(a.Text(currentText))
	c.Text(image.Pt(r.Max.X-current-boxMargin, r.Min.Y+halfLine), a.Text(currentText), bold)
	y := r.Min.Y + halfLine + line
	c.Text(image.Pt(r.Min.X+26, y), a.Text(fieldOfStudy), bold)
	centred := func(s string) { c.Text(image.Pt(r.Max.X-current/2-boxMargin-bold.Width(s)/2, y), s, bold) }
	centred("Level")
	box(c, r.Min.X+boxMargin, y+line, r.Dx()-2*boxMargin, 1, widget.Black)
	y += line/4 + line + 2
	for _, level := range a.Game.Me().TechLevels {
		centred(fmt.Sprint(level))
		y += researchRow
	}
}

// coming lists the parts that there is room for.
func (x *researchDialog) coming() []client.ComingItem { return x.Coming(x.comingBox().Dy()/line - 1) }

func (x *researchDialog) drawComing(c *widget.Canvas, r image.Rectangle) {
	const title = 69
	titledBox(c, r, x.app.Text(title))
	for n, item := range x.coming() {
		var col color.Color = widget.Black
		switch {
		case item.Levels == 1:
			col = darkGreen
		case item.Levels <= 4:
			col = darkBlue
		}
		name := x.app.Game.Record(item.Category, item.Item).Name
		c.Text(image.Pt(r.Min.X+boxMargin, r.Min.Y+(n+1)*line), name, widget.Style{Bold: true, Color: col})
	}
}

func (x *researchDialog) drawCurrent(c *widget.Canvas, r image.Rectangle) {
	const title, maxedOut = 70, 825
	a, valueX := x.app, x.valueX()
	titledBox(c, r, a.Text(title))
	level := a.Game.Me().TechLevels[x.Field] + 1
	y := r.Min.Y + line
	textRight(c, valueX, y, fmt.Sprintf("%s, Tech Level %d", a.Text(firstField+int(x.Field)), level), bold)
	y += researchRow
	needed := a.Text(maxedOut)
	if cost, ok := x.Needed(); ok {
		needed = fmt.Sprint(cost)
	}
	textRight(c, valueX, y, a.Text(neededLabel), bold)
	c.Text(image.Pt(valueX, y), needed, bold)
	y += researchRow
	textRight(c, valueX, y, a.Text(timeLabel), bold)
	c.Text(image.Pt(valueX, y), x.TimeLeft(), bold)
	textRight(c, valueX-60, y+line+5, a.Text(nextFieldLabel), bold)
}

func (x *researchDialog) drawAllocation(c *widget.Canvas, r image.Rectangle) {
	const title = 71
	a := x.app
	titledBox(c, r, a.Text(title))
	values := [...]uint32{x.Income, a.Game.Me().ResearchLastYear, uint32(x.Percent), x.Budget}
	for n, value := range values {
		y := r.Min.Y + line + n*researchRow
		textRight(c, x.valueX(), y, a.Text(incomeLabel+n), bold)
		textRight(c, x.numbersX(), y, fmt.Sprint(value), bold)
		if incomeLabel+n == percentLabel {
			c.Text(image.Pt(x.numbersX(), y), "%", bold)
		}
	}
}

// note is a line about a trait of the race that matters for research.
type note struct {
	text string
	help int
}

func (x *researchDialog) notes() (all []note) {
	const yourRaceHas = 1275
	for _, n := range [...]struct {
		trait      uint
		text, help int
	}{{engine.LesserGeneralizedResearch, 306, 320}, {engine.LesserBleedingEdge, 314, 328}} {
		if x.app.Game.Me().HasTrait(n.trait) {
			all = append(all, note{x.app.Text(yourRaceHas) + x.app.Text(n.text), n.help})
		}
	}
	return all
}

func (x *researchDialog) notePlace(n int) image.Point {
	r := x.allocationBox()
	return image.Pt(r.Min.X, r.Min.Y+line+3*researchRow+3*line+n*(line+2))
}

// spot is what explains the thing at a place: a part that will come, or a trait. It is nil elsewhere.
func (x *researchDialog) spot(at image.Point) func() {
	const mostParts, noteLines = 8, 3
	r := x.comingBox()
	r.Min.Y += line
	r.Min.X = x.page.Rect.Min.X + boxMargin
	if items := x.coming(); at.In(r) && (at.Y-r.Min.Y)/line < min(len(items), mostParts) {
		item := items[(at.Y-r.Min.Y)/line]
		return func() { x.app.showPart(engine.DesignSlot{Category: item.Category, Item: item.Item, Count: 1}, at) }
	}
	notes := x.notes()
	if len(notes) == 0 {
		return nil
	}
	top := x.notePlace(0)
	if y := at.Y - top.Y; y < 0 || y >= noteLines*line || at.X <= x.page.Rect.Min.X+x.middle {
		return nil
	}
	chosen := notes[0]
	if at.Y >= top.Y+researchRow {
		chosen = notes[len(notes)-1]
	}
	return func() { x.app.explainText(chosen.help, x.right, at) }
}

func (x *researchDialog) press(_ *widget.Stack, e widget.Event) bool {
	if e.Kind != widget.PointerDown {
		return false
	}
	explain := x.spot(e.Pos)
	if explain == nil {
		return false
	}
	explain()
	return true
}
