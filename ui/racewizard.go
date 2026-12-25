package ui

import (
	"fmt"
	"image"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The pages of the race wizard.
const (
	pageNames = 1 + iota
	pagePrimary
	pageLesser
	pageEnvironment
	pageProduction
	pageResearch
)

const raceFilter = "r" // race files are named *.r1 and so on

// raceWizard shows the pages of the race wizard of the original (src/ui/race_wizard.c). The rules are in
// client.RaceWizard.
type raceWizard struct {
	wizard
	*client.RaceWizard
	viewOnly bool
	fileName string // proposed when the race is saved
	number   int    // of the page
	chosen   int    // on the first page: a predefined race or client.CustomRace
	dragging bool   // a range by its bar
	points   func() int
	done     func(saved bool)
}

// runRaceWizard lets the player change a race and save it in a file, or only look at it. done may be nil.
func (a *App) runRaceWizard(w *client.RaceWizard, viewOnly bool, fileName string, done func(saved bool)) *raceWizard {
	if done == nil {
		done = func(bool) {}
	}
	r := &raceWizard{wizard: wizard{a: a, place: racePlace}, RaceWizard: w, viewOnly: viewOnly, fileName: fileName, done: done}
	r.turnTo(pageNames)
	return r
}

func (r *raceWizard) turnTo(page int) {
	pages := [...]struct {
		id   string
		fill func(*widget.Dialog)
	}{
		pageNames: {"146", r.names}, pagePrimary: {"149", r.primary}, pageLesser: {"150", r.lesser},
		pageEnvironment: {"147", r.environment}, pageProduction: {"148", r.production}, pageResearch: {"151", r.research},
	}
	const title = 266
	text := title
	if r.viewOnly {
		text++
	}
	r.number, r.points = page, r.Points
	d := r.open(pages[page].id, r.a.Text(text, page), r.leave)
	pages[page].fill(d)
	behind(d, r.corner(d))
	r.show(d)
}

func (r *raceWizard) leave(by int) {
	if by != pageCancel && r.number == pageNames && !r.viewOnly {
		r.takeNames()
	}
	switch {
	case by == pageCancel:
		r.finish(false)
	case by == pageBack && r.number != pageNames:
		r.turnTo(r.number - 1)
	case by != pageFinish && r.number != pageResearch:
		r.turnTo(r.number + 1)
	case r.viewOnly:
		r.finish(false)
	case !r.CanSave():
		const tooManyPoints = 1286
		r.a.Say(tooManyPoints, -r.Points())
	default:
		r.save()
	}
}

func (r *raceWizard) finish(saved bool) {
	r.close()
	r.done(saved)
}

// save asks for the password again and writes the race file.
func (r *raceWizard) save() {
	again := func() { r.turnTo(pageNames) }
	r.a.askPassword(r.Race.Password, false, func(string) {
		r.a.chooseFile(fileChoice{title: "Save Race", name: r.fileName, save: true, extension: "r1", filter: raceFilter, chosen: func(path string) {
			data := r.File(files.NewTables(r.a.Assets.Data), uint16(rand.UintN(2000)))
			if err := os.WriteFile(path, data, 0o600); err != nil {
				const cannotCreate = 263
				again()
				r.a.Say(cannotCreate)
				return
			}
			r.fileName = filepath.Base(path)
			r.finish(true)
		}, cancelled: again})
	}, again)
}

// corner shows the points that are left in the upper right corner of a page.
func (r *raceWizard) corner(d *widget.Dialog) *area {
	const (
		width, height = 76, 32
		captionWidth  = 78
		thick, thin   = 4, 1
	)
	body := d.Body()
	w := &area{draw: func(c *widget.Canvas, box image.Rectangle) {
		points := r.points()
		col := widget.Black
		if points < 0 {
			col = darkRed
		}
		number := box
		number.Min.X = box.Max.X - width
		c.Text(image.Pt(number.Min.X+4, number.Min.Y+2), strconv.Itoa(points), widget.Style{Size: 22, Bold: true, Color: col})
		caption := widget.Style{Bold: true, Align: 2}
		c.TextIn(image.Rect(box.Min.X+thick, box.Min.Y+2, number.Min.X, box.Min.Y+2+widget.LineHeight), "Advantage", caption)
		c.TextIn(image.Rect(box.Min.X+thick, box.Min.Y+2+widget.LineHeight, number.Min.X, box.Min.Y+2+2*widget.LineHeight), "Points Left", caption)
		// a thick line inside a thin one, at the left and below
		c.Fill(image.Rect(box.Min.X, box.Min.Y, box.Min.X+2, box.Max.Y), widget.Black)
		c.Fill(image.Rect(box.Min.X+3, box.Min.Y, box.Min.X+3+thin, box.Max.Y-3), widget.Black)
		c.Fill(image.Rect(box.Min.X, box.Max.Y-2, box.Max.X, box.Max.Y), widget.Black)
		c.Fill(image.Rect(box.Min.X+3, box.Max.Y-4, box.Max.X, box.Max.Y-3), widget.Black)
	}}
	w.Rect = image.Rect(body.Max.X-width-captionWidth, body.Min.Y, body.Max.X, body.Min.Y+height+thick)
	return w
}

// Controls of the first page.
const (
	idRaceName   = 268
	idPassword   = 269
	idFirstRace  = 271
	idCustomRace = 278
	idSpare      = 2074
	idPluralName = 2075
)

func (r *raceWizard) names(d *widget.Dialog) {
	const (
		firstUse, uses  = 258, 5
		longest         = 15
		longestPassword = 15 // the field takes 16, of which the original reads 15
	)
	name, plural, password := field(d, idRaceName), field(d, idPluralName), field(d, idPassword)
	name.Limit, plural.Limit, password.Limit = longest, longest, longestPassword
	races, spare := radios(d, idFirstRace), widget.Find[*widget.DropDown](d, idSpare)
	if r.Race.Name[0] == 0 {
		human, _ := r.Of(0)
		r.SetNames(client.Text(human.Name[:]), client.Text(r.Race.PluralName[:]))
	}
	name.SetText(client.Text(r.Race.Name[:]))
	plural.SetText(client.Text(r.Race.PluralName[:]))
	password.SetText(r.Password)
	for n := range uses {
		spare.Rows = append(spare.Rows, r.a.Text(firstUse+n))
	}
	spare.Index = r.Attribute(engine.RaceAttrSparePoints)
	r.chosen = r.Standard()
	races.Choose(r.chosen)
	races.OnChange = func(n int) {
		r.chosen = n
		race, _ := r.Of(n)
		if n != client.CustomRace && r.IsStandardName(name.Text()) {
			name.SetText(client.Text(race.Name[:]))
			plural.SetText(client.RaceName(&race, client.NameForm{Plural: true}))
		}
		spare.Index = int(race.Attrs[engine.RaceAttrSparePoints])
		button(d, pageButtons[pageNext]).Disabled = n == client.RandomRace
		r.SetPicture(int(race.Picture()))
	}
	r.points = func() int {
		_, points := r.Of(r.chosen)
		return points
	}
	behind(d, around(d, "Predefined Races", idFirstRace, idCustomRace))

	picture := &area{draw: func(c *widget.Canvas, box image.Rectangle) { r.a.Assets.drawEmblem(c, box.Min, r.Picture()) }}
	corner := spare.Rect.Max.Add(image.Pt(32, -32))
	picture.Rect = image.Rectangle{Min: corner, Max: corner.Add(image.Pt(32, 32))}
	d.Add(picture)
	if r.viewOnly {
		disable(name, plural, password, spare)
		for _, b := range races.Buttons {
			disable(b)
		}
		return
	}
	left := image.Rect(corner.X+2, corner.Y+35, corner.X+16, corner.Y+49)
	d.Add(newArrow(left, true, -1, func() { r.SetPicture(r.Picture() - 1) }),
		newArrow(left.Add(image.Pt(14, 0)), true, 1, func() { r.SetPicture(r.Picture() + 1) }))
}

// takeNames is done when the first page is left: the chosen race, the names, the use of the spare points and the
// password.
func (r *raceWizard) takeNames() {
	r.Take(r.chosen)
	r.SetNames(field(r.page, idRaceName).Text(), field(r.page, idPluralName).Text())
	r.Set(engine.RaceAttrSparePoints, widget.Find[*widget.DropDown](r.page, idSpare).Index)
	r.Password = field(r.page, idPassword).Text()
	r.TakePassword()
}

// description is the frame with the text about a trait between a control and the buttons of a page, gap above them.
func (r *raceWizard) description(d *widget.Dialog, above, gap, title int, text func() string) (*widget.GroupBox, *area) {
	const indent = 12
	top, bottom := above+indent, button(d, pageButtons[pageCancel]).Rect.Min.Y-gap
	body := d.Body()
	frame := &widget.GroupBox{Text: r.a.Text(title)}
	frame.Rect = image.Rect(body.Min.X+indent, top, body.Max.X-indent, bottom)
	words := &area{draw: func(c *widget.Canvas, box image.Rectangle) { c.TextBox(box, text(), bold) }}
	words.Rect = image.Rect(frame.Rect.Min.X+14, top+widget.LineHeight+4, frame.Rect.Max.X-8, bottom-4)
	return frame, words
}

func (r *raceWizard) primary(d *widget.Dialog) {
	const (
		firstTrait, lastTrait = 271, 280
		title, aboutTitle     = 270, 271
		about, parts          = 272, 3
	)
	traits := radios(d, firstTrait)
	traits.Choose(r.Attribute(engine.RaceAttrPrimaryTrait))
	traits.OnChange = r.SetPrimaryTrait
	if r.viewOnly {
		for _, b := range traits.Buttons {
			disable(b)
		}
	}
	box := around(d, r.a.Text(title), firstTrait, lastTrait)
	box.Rect.Min.Y -= 4
	frame, words := r.description(d, box.Rect.Max.Y, 6, aboutTitle, func() (s string) {
		for n := range parts {
			s += r.a.Text(about + parts*r.Attribute(engine.RaceAttrPrimaryTrait) + n)
		}
		return s
	})
	behind(d, box, frame, words)
}

func (r *raceWizard) lesser(d *widget.Dialog) {
	const (
		firstBox, lastBox = 291, 304
		names, about      = 302, 316
	)
	shown := 0
	frame, words := r.description(d, check(d, lastBox).Rect.Max.Y, 12, names, func() string { return r.a.Text(about + shown) })
	for n := range lastBox - firstBox + 1 {
		b := check(d, firstBox+n)
		b.Text, b.Checked, b.Disabled = r.a.Text(names+n), r.Race.HasTrait(uint(n)), r.viewOnly
		b.OnChange = func(on bool) {
			r.Race.SetTrait(uint(n), on)
			shown = n
			frame.Text = r.a.Text(names + n)
		}
	}
	behind(d, frame, words)
}

// faster makes a step larger while Shift is held.
func (r *raceWizard) faster(step, times int) int {
	if r.a.mouse.Shift {
		return step * times
	}
	return step
}

func (r *raceWizard) environment(d *widget.Dialog) {
	const (
		firstImmune = 291
		growthText  = 241
		height      = 3 * widget.LineHeight / 2
		wide        = 3 * height       // of the buttons below the bar, and the distance of the axes
		indent      = 3 * (height + 2) // of the check box between them
		firstRow    = 3 * widget.LineHeight
		axes        = 3
		fast        = 10
	)
	left, right := bold.Width(axisNames[1]+":")+10, bold.Width("100mR")+10 // for the longest name and value (init_environment)
	body := d.Body()
	in := func(x, y, w, h int) image.Rectangle { return image.Rect(x, y, x+w, y+h).Add(body.Min) }
	width := body.Dx() - left - right
	var hot [axes][]widget.Widget // besides the arrows
	for axis := range axes {
		y := firstRow + axis*wide
		var buttons []*arrowButton
		arrow := func(x, direction int) {
			b := newArrow(in(x, y, height, height), true, direction, func() { r.ChangeRange(axis, r.faster(direction, fast), 0) })
			b.shaft = true
			buttons = append(buttons, b)
		}
		arrow(left, -1)
		arrow(left+width-height, 1)
		wider := widget.NewButton(in(left, y+height+4, wide, height), "<<     >>", func() { r.ChangeRange(axis, 0, r.faster(1, fast)) })
		narrower := widget.NewButton(in(left+width-wide, y+height+4, wide, height), ">>     <<", func() { r.ChangeRange(axis, 0, r.faster(-1, fast)) })
		wider.Repeat, narrower.Repeat = true, true
		immune := check(d, firstImmune+axis)
		immune.Rect = in(left+indent, y+height+4, width-2*indent, height)
		immune.Checked = r.IsImmune(axis)
		enable := func() {
			off := r.viewOnly || r.IsImmune(axis)
			for _, b := range []*widget.Button{buttons[0].Button, buttons[1].Button, wider, narrower} {
				b.Disabled = off
			}
		}
		immune.OnChange = func(on bool) {
			r.SetImmune(axis, on)
			enable()
		}
		enable()
		immune.Disabled = r.viewOnly
		bar := r.rangeBar(axis)
		bar.Rect = in(left+height+6, y, width-2*height-12, height)
		words := &area{draw: func(c *widget.Canvas, box image.Rectangle) { r.drawRange(c, box, axis) }}
		words.Rect = in(left+width, y, right, 3*widget.LineHeight+4)
		name := &widget.Label{Text: axisNames[axis], Style: widget.Style{Bold: true, Align: 2}}
		name.Rect = in(0, y+3, left-4, widget.LineHeight+1)
		d.Add(name, bar, words, buttons[0], buttons[1], wider, narrower)
		hot[axis] = []widget.Widget{bar, wider, narrower}
	}
	caption := r.a.Text(growthText)
	textWidth := bold.Width(caption)
	y := firstRow + axes*wide
	growth := &area{draw: func(c *widget.Canvas, box image.Rectangle) {
		c.TextIn(box, caption, bold)
		c.TextIn(box, fmt.Sprintf("%d%%", r.Race.GrowthRate), widget.Style{Bold: true, Align: 2})
	}}
	growth.Rect = in(left, y, textWidth+bold.Width("15%"), widget.LineHeight+2)
	arrows := upDown(image.Pt(growth.Rect.Max.X+4, growth.Rect.Min.Y-3), func(by int) { r.ChangeGrowth(r.faster(by, fast)) })
	arrows[0].Disabled, arrows[1].Disabled = r.viewOnly, r.viewOnly
	odds := &area{draw: func(c *widget.Canvas, box image.Rectangle) {
		text, oneIn := r.PlanetOdds()
		if oneIn == 1 {
			c.TextBox(box, r.a.Text(text), bold)
			return
		}
		c.TextBox(box, r.a.Text(text, oneIn), bold)
	}}
	odds.Rect = image.Rect(growth.Rect.Min.X, arrows[0].Rect.Min.Y+widget.LineHeight+8, arrows[0].Rect.Max.X+20, arrows[0].Rect.Min.Y+4*widget.LineHeight+8)
	marks := overMarks(d)
	d.Add(growth, arrows[0], arrows[1], odds, &pointers{at: func(p image.Point) string {
		if r.dragging {
			return pointerGrab
		}
		for axis, places := range hot {
			for _, w := range places {
				if !r.viewOnly && !r.IsImmune(axis) && p.In(w.Common().Rect) {
					return pointerHot
				}
			}
		}
		return marks.at(p)
	}})
}

// rangeBar is the black bar of an axis with the range of the race, which can be dragged.
func (r *raceWizard) rangeBar(axis int) *area {
	b := &area{draw: func(c *widget.Canvas, box image.Rectangle) {
		c.Fill(box, widget.Black)
		if r.IsImmune(axis) {
			return
		}
		in := box.Inset(1)
		low, high := int(r.Race.EnvLow[axis]), int(r.Race.EnvHigh[axis])
		x := in.Min.X + low*in.Dx()/100
		c.Fill(image.Rect(x, in.Min.Y, x+(high-low)*in.Dx()/100, in.Max.Y), environmentBars[axis][0])
	}}
	b.handle = func(_ *widget.Stack, e widget.Event) bool {
		switch {
		case r.viewOnly:
			return false
		case e.Kind == widget.PointerDown:
			r.dragging = true
		case e.Kind == widget.PointerUp:
			r.dragging = false
			return true
		case e.Kind != widget.PointerMove || !r.dragging:
			return false
		}
		x := max(0, min(e.Pos.X-b.Rect.Min.X, b.Rect.Dx()))
		r.DragRange(axis, (x*100+b.Rect.Dx()/2)/b.Rect.Dx())
		return true
	}
	return b
}

func (r *raceWizard) drawRange(c *widget.Canvas, box image.Rectangle, axis int) {
	line := func(n int, s string) {
		c.TextIn(image.Rect(box.Min.X, box.Min.Y+1+n*widget.LineHeight, box.Max.X, box.Min.Y+1+(n+1)*widget.LineHeight), s, widget.Style{Bold: true, Align: 1})
	}
	if r.IsImmune(axis) {
		line(1, "N/A")
		return
	}
	line(0, client.EnvironmentText(axis, int16(r.Race.EnvLow[axis])))
	line(1, "to")
	line(2, client.EnvironmentText(axis, int16(r.Race.EnvHigh[axis])))
}

func (r *raceWizard) production(d *widget.Dialog) {
	const (
		lightBox         = 291
		firstText        = 242
		starbasesText    = 256
		lines, boxBefore = 7, 4
		left, step       = 6, 3 * widget.LineHeight / 2
		fast             = 3
	)
	d.Add(overMarks(d))
	body := d.Body()
	starbases := r.Race.LivesInStarbases()
	light := check(d, lightBox)
	light.Checked, light.Disabled = r.Race.HasTrait(engine.LesserLightFactories), r.viewOnly || starbases
	light.OnChange = func(on bool) { r.Race.SetTrait(engine.LesserLightFactories, on) }
	y := body.Min.Y + 3*(widget.LineHeight+2)
	for n := range lines {
		if n == boxBefore {
			light.Rect = image.Rect(body.Min.X+left, y, body.Max.X-left, y+step)
			y += 5 * widget.LineHeight / 2
		}
		text, unit := firstText+2*n, ""
		off := starbases && n > 0
		switch {
		case n == 0 && starbases:
			text = starbasesText
		case n == 0:
			unit = "00"
		case n == engine.RaceAttrMineOutput:
			unit = "kT"
		}
		before, behindIt := r.a.Text(text), r.a.Text(text+1)
		x := body.Min.X + left
		toNumber := bold.Width(before) + bold.Width("88"+unit)
		style := bold
		if off {
			style.Color = widget.Shadow
		}
		line := &area{draw: func(c *widget.Canvas, box image.Rectangle) {
			c.TextIn(box, before, style)
			number := style
			number.Align = 2
			numberEnd := box.Min.X + toNumber // the page moves to the place of the one before
			c.TextIn(image.Rect(box.Min.X, box.Min.Y, numberEnd, box.Max.Y), strconv.Itoa(r.Attribute(n))+unit, number)
			c.TextIn(image.Rect(numberEnd+23, box.Min.Y, box.Max.X, box.Max.Y), behindIt, style)
		}}
		line.Rect = image.Rect(x, y, body.Max.X, y+widget.LineHeight+1)
		arrows := upDown(image.Pt(x+toNumber+4, y-3), func(by int) { r.Set(n, r.Attribute(n)+r.faster(by, fast)) })
		arrows[0].Disabled, arrows[1].Disabled = off || r.viewOnly, off || r.viewOnly
		d.Add(line, arrows[0], arrows[1])
		y += step
		if n == 0 {
			y += 2*widget.LineHeight - step // the first line has more room below it
		}
	}
}

func (r *raceWizard) research(d *widget.Dialog) {
	const (
		firstCost, costs = 271, 3
		headStart        = 291
		headStartText    = 1222
		fieldNames       = 84
		usual, allTrades = 3, 4 // the level at which expensive fields start
	)
	var frames []widget.Widget
	for n := range engine.TechFields {
		first := firstCost + costs*n
		group := radios(d, first)
		group.Choose(r.Attribute(engine.RaceAttrResearchCosts + n))
		group.OnChange = func(cost int) { r.Set(engine.RaceAttrResearchCosts+n, cost) }
		if r.viewOnly {
			for _, b := range group.Buttons {
				disable(b)
			}
		}
		frames = append(frames, around(d, r.a.Text(fieldNames+n)+" Research", first, first+costs-1))
	}
	behind(d, frames...)
	level := usual
	if r.Attribute(engine.RaceAttrPrimaryTrait) == engine.TraitJackOfAllTrades {
		level = allTrades
	}
	b := check(d, headStart)
	b.Text, b.Checked, b.Disabled = r.a.Text(headStartText, level), r.Race.HasTrait(engine.LesserHeadStart), r.viewOnly
	b.OnChange = func(on bool) { r.Race.SetTrait(engine.LesserHeadStart, on) }
}
