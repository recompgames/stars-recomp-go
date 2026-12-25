package ui

import (
	"fmt"
	"image"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// What the ship designer and the pop-up about a design draw: the hull with its slots, and the numbers.

const (
	slotSize  = 64
	costNames = "Germanium" // the widest name of a cost
	indent    = 8
)

// nothingSelected stands beside the slots and client.FromList.
const nothingSelected = client.FromList - 1

// tokenStrength are the numbers of a stack in a battle, which are shown instead of those of a new ship.
type tokenStrength struct {
	Mass           uint16
	Armor, Shields uint32
}

// designPicture is a design that is drawn.
type designPicture struct {
	app      *App
	design   *engine.ShipDesign
	view     int // as in the designer
	picture  image.Point
	origin   image.Point // of the slots
	selected int
	about    *subject // of the pop-up, nil in the designer
}

func (p *designPicture) hull() *gamedata.Hull { return p.app.Game.Game.Hull(p.design.Hull) }
func (p *designPicture) starbase() bool       { return p.design.Hull >= engine.FirstStarbaseHull }

// corner is a place in the layout of a hull: x in the low half of the byte, y in the high half, in steps of half a slot.
func (p *designPicture) corner(packed uint8) image.Point {
	return p.origin.Add(image.Pt(int(packed&15), int(packed>>4)).Mul(slotSize / 2))
}

func (p *designPicture) slot(n int) image.Rectangle {
	return square(slotSize, 0, 0).Add(p.corner(p.hull().Slots[n].Place))
}

// slotAt is the slot at a place, or nothingSelected.
func (p *designPicture) slotAt(at image.Point) int {
	for n := range p.hull().Slots {
		if at.In(p.slot(n)) {
			return n
		}
	}
	return nothingSelected
}

// highDisplay tells whether there is room for all numbers of a design.
func (a *App) highDisplay() bool { return a.Stack.Size.Y >= 600 }

// drawPart draws the picture of a part, a hull excepted.
func (a *Assets) drawPart(c *widget.Canvas, p image.Point, picture uint16) {
	sheet, from := partPicture(int(picture))
	a.part(c, sheet, from, p)
}

// partPicture is where a picture is: 32 on a sheet, eight in a row, the first at the upper left.
func partPicture(n int) (sheet string, at image.Rectangle) {
	return fmt.Sprint(500 + n>>5), square(slotSize, n&7, n>>3&3)
}

// drawHullFrame draws the picture of a hull in its frame.
func (a *Assets) drawHullFrame(c *widget.Canvas, p image.Point, picture uint16) {
	const edge, inner = 68, 66
	box(c, p.X, p.Y, edge, 2, widget.Shadow)
	box(c, p.X, p.Y, 2, edge, widget.Shadow)
	box(c, p.X+2, p.Y+inner, inner, 1, widget.Light)
	box(c, p.X+3, p.Y+inner, inner-1, 1, widget.Light)
	box(c, p.X+inner, p.Y+2, 1, inner-2, widget.Light)
	box(c, p.X+inner+1, p.Y+1, 1, inner-1, widget.Light)
	a.drawShip(c, p.Add(image.Pt(2, 2)), picture, false)
}

// drawHull draws the hull and what is in it.
func (p *designPicture) drawHull(c *widget.Canvas) {
	p.app.Assets.drawHullFrame(c, p.picture, p.design.Picture)
	hull := p.hull()
	if hull.Hold != 0 {
		p.drawHold(c, hull)
	}
	for n := range hull.Slots {
		p.drawSlot(c, n)
	}
	if (p.about == nil || p.about.Player == p.app.Game.Player) && p.view == client.DesignerExisting {
		p.drawBuiltCount(c)
	}
}

// drawHold draws the cargo hold of a ship or the dock of a starbase, which is round for two of them.
func (p *designPicture) drawHold(c *widget.Canvas, hull *gamedata.Hull) {
	const spaceDock, deathStar, margin = 33, 36, 12
	const cargo, dock, most, unlimited, space, anySize = 728, 730, 731, 732, 816, 65535
	pattern, r := "CARGOBMP", image.Rectangle{Min: p.corner(hull.HoldStart), Max: p.corner(hull.HoldEnd)}
	if p.starbase() {
		pattern = "DOCKBMP"
	}
	if p.design.Hull == spaceDock || p.design.Hull == deathStar {
		p.app.Assets.patternDisc(c, r.Inset(-margin), pattern)
	} else {
		c.Fill(r, widget.Black)
		p.app.Assets.pattern(c, r.Inset(1), pattern)
	}
	room := fmt.Sprintf("%dkT", hull.Hold)
	lines := [3]string{room, p.app.Text(space), p.app.Text(dock)}
	switch {
	case !p.starbase():
		lines = [3]string{p.app.Text(cargo), fmt.Sprintf("%dkT", p.app.Game.Game.DesignCargo(p.design)), p.app.Text(most)}
	case hull.Hold == anySize:
		lines[0] = p.app.Text(unlimited)
	}
	middle, st := r.Min.Y+r.Dy()/2, widget.Style{Bold: true, Align: 1}
	c.TextIn(image.Rect(r.Min.X, r.Min.Y, r.Max.X, middle), lines[0], st)
	c.TextIn(r, lines[1], st)
	c.TextIn(image.Rect(r.Min.X, middle, r.Max.X, r.Max.Y), lines[2], st)
}

// pattern fills a rectangle with a small bitmap.
func (a *Assets) pattern(c *widget.Canvas, r image.Rectangle, bitmap string) {
	const size = 8
	for y := r.Min.Y; y < r.Max.Y; y += size - y&(size-1) {
		for x := r.Min.X; x < r.Max.X; x += size - x&(size-1) {
			from := image.Rect(x&(size-1), y&(size-1), min(size, x&(size-1)+r.Max.X-x), min(size, y&(size-1)+r.Max.Y-y))
			a.part(c, bitmap, from, image.Pt(x, y))
		}
	}
}

// dotted draws a frame of black and white dots, one pixel wide.
func (a *Assets) dotted(c *widget.Canvas, r image.Rectangle) {
	const dots = "SCREEN50BMP"
	a.pattern(c, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), dots)
	a.pattern(c, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), dots)
	a.pattern(c, image.Rect(r.Min.X, r.Min.Y+1, r.Min.X+1, r.Max.Y-1), dots)
	a.pattern(c, image.Rect(r.Max.X-1, r.Min.Y+1, r.Max.X, r.Max.Y-1), dots)
}

// patternDisc fills a circle with it.
func (a *Assets) patternDisc(c *widget.Canvas, r image.Rectangle, bitmap string) {
	radius, middle := r.Dx()/2, r.Min.Add(r.Size().Div(2))
	for y := -radius; y < radius; y++ {
		half := 0
		for (half+1)*(half+1)+y*y <= radius*radius {
			half++
		}
		a.pattern(c, image.Rect(middle.X-half, middle.Y+y, middle.X+half, middle.Y+y+1), bitmap)
	}
	c.Circle(middle, float64(radius), 1, widget.Black)
}

func (p *designPicture) drawSlot(c *widget.Canvas, n int) {
	const needs, upTo, ofRoom, textHeight = 738, 739, 733, 14
	part, room, r := p.design.Slots[n], p.hull().Slots[n], p.slot(n)
	c.Fill(r, widget.Black)
	var text string
	if part.Count != 0 {
		p.app.Assets.drawPart(c, r.Min, p.app.Game.Record(part.Category, part.Item).Picture)
		if p.view != client.DesignerEdits {
			for _, at := range [...]image.Point{{3, 57}, {3, 3}, {57, 57}, {57, 3}} { // the slot looks fixed
				p.app.Assets.part(c, "SCANNERBMP", image.Rect(22, 33, 26, 37), r.Min.Add(at))
			}
		}
		if part.Count != 1 || room.Max != 1 || part.Category != engine.PartsOrbital {
			text = p.app.Text(ofRoom, part.Count, room.Max)
		}
	} else {
		picture := 0
		for k, categories := range p.app.Assets.Data.EmptySlotCategories() {
			if categories == room.Categories {
				picture = k
			}
		}
		p.app.Assets.part(c, "119", square(slotSize, picture&7, picture>>3), r.Min)
		if text = p.app.Text(upTo, room.Max); room.Categories&engine.PartsEngines != 0 {
			text = p.app.Text(needs, room.Max)
		}
	}
	c.Text(image.Pt(r.Min.X+(slotSize-bold.Width(text))/2, r.Max.Y-textHeight), text, bold)
	if n == p.selected {
		p.app.Assets.dotted(c, r)
		p.app.Assets.dotted(c, r.Inset(1))
	}
}

// drawBuiltCount tells how many ships of the design are left and how many were built, in the largest letters that fit.
func (p *designPicture) drawBuiltCount(c *widget.Canvas) {
	const leftOfBuilt, widest = 734, 50
	r := image.Rect(258, 273, 318, 303).Add(p.origin)
	p.app.Assets.part(c, "1079", image.Rect(0, 0, 60, 30), r.Min)
	text, st := p.app.Text(leftOfBuilt, p.design.TotalRemaining, p.design.TotalBuilt), widget.Style{Bold: true, Align: 1}
	if st.Width(text) > widest {
		if st = (widget.Style{Size: 9.6, Align: 1}); st.Width(text) > widest {
			st.Size = 8.25
		}
	}
	c.TextIn(r, text, st)
}

// drawCosts writes what something costs, from the line y on; right is where the numbers end.
func drawCosts(c *widget.Canvas, left, right, y int, amounts [engine.Minerals + 1]uint32) {
	for n, amount := range amounts {
		name, st := "Resources", widget.Style{Bold: true}
		if n < engine.Minerals {
			name, st.Color = cargoNames[n], cargoColors[n]
			c.Text(image.Pt(right, y), "kT", widget.Style{})
		}
		c.Text(image.Pt(left, y), name, st)
		textRight(c, right, y, fmt.Sprint(amount), widget.Style{})
		y += line
	}
}

// drawNumbers writes what the design costs and what it can do.
func (p *designPicture) drawNumbers(c *widget.Canvas, r image.Rectangle) {
	const hullWord, costOfOne, cost, massText = 752, 753, 817, 623
	a, g, d := p.app, p.app.Game, p.design
	var token *tokenStrength
	if p.about != nil {
		token = p.about.Token
	}
	mass, armor, shields := d.Mass, uint32(d.Strength), g.Game.DesignShieldStrength(d, g.Player)
	if token != nil {
		mass, armor, shields = token.Mass, token.Armor, token.Shields
	}
	inHulls := p.view == client.DesignerHulls
	suffix := ""
	if inHulls {
		suffix = a.Text(hullWord)
	}
	title := a.Text(costOfOne, client.Text(d.Name[:]), suffix)
	if p.about != nil && p.starbase() {
		r.Min.Y += line
		title = a.Text(cost)
	}
	c.Text(r.Min, title, bold)
	names := bold.Width(costNames) + 6
	var costs [engine.Minerals + 1]uint32
	for n, amount := range g.ShownCost(d) {
		costs[n] = uint32(amount)
	}
	drawCosts(c, r.Min.X+indent, r.Min.X+indent+names-widget.Style{}.Width("kT")+eightChars, r.Min.Y+line, costs)
	if !p.starbase() {
		c.Text(r.Min.Add(image.Pt(0, 5*line)), a.Text(massText, mass), bold)
	}

	const none, fuel, armorCaption, shieldsCaption, rating, armorFormat = 536, 754, 755, 756, 757, 823
	left, right, y := r.Min.X+names+eightChars+24, r.Max.X-2*indent, r.Min.Y+line
	put := func(caption int, value string, st widget.Style) {
		c.Text(image.Pt(left, y), a.Text(caption), st)
		textRight(c, right, y, value, st)
		y += line
	}
	if !p.starbase() && token == nil {
		put(fuel, fmt.Sprintf("%dmg", g.Game.DesignFuel(d)), bold)
	}
	put(armorCaption, a.Text(armorFormat, armor), bold)
	if inHulls {
		return
	}
	value := a.Text(none)
	if shields != 0 {
		value = fmt.Sprintf("%ddp", shields)
	}
	put(shieldsCaption, value, bold)
	if v := g.Game.BattleRating(d); v != 0 {
		put(rating, fmt.Sprint(v), bold)
	}
	if a.highDisplay() {
		p.drawAbilities(put)
	}
	p.drawDamage(put)
}

// drawAbilities writes what only a high display has room for.
func (p *designPicture) drawAbilities(put func(caption int, value string, st widget.Style)) {
	const cloakAndJam, cloakCaption, initiativeAndMoves, initiativeCaption = 898, 1181, 1186, 1179
	const scannerCaption, twoRanges, threeNumbers, populationCaption, all = 1182, 1184, 1185, 1256, 100
	a, g, d := p.app, p.app.Game, p.design
	owner := g.Player
	if p.view == client.DesignerEnemy {
		owner = engine.None
	}
	cloak, _ := g.Game.DesignCloakPercent(d, owner)
	put(cloakCaption, a.Text(cloakAndJam, cloak, g.Game.DesignJamPercent(d)), bold)
	initiative, _ := g.Game.DesignInitiative(d)
	put(initiativeCaption, a.Text(initiativeAndMoves, initiative, g.BattleMoves(d)), bold)
	if p.starbase() {
		if g.Me().PrimaryTrait() == engine.TraitAlternateReality {
			people := a.Assets.Data.Rules.ColonistsByStarbaseHull[d.Hull-engine.FirstStarbaseHull]
			put(populationCaption, client.Commas(int64(people)*all), bold)
		}
		return
	}
	if s := g.Game.DesignScannerRanges(d, owner); s.Normal > 0 {
		value := a.Text(twoRanges, s.Normal, s.Penetrating)
		if s.CloakLeft < all {
			value = a.Text(threeNumbers, s.Normal, s.Penetrating, s.CloakLeft)
		}
		put(scannerCaption, value, bold)
	}
}

// drawDamage writes the damage of the ships that the pop-up is about.
func (p *designPicture) drawDamage(put func(caption int, value string, st widget.Style)) {
	const caption, shipsAndPercent, perPercent = 758, 1167, 5
	if p.about == nil || p.about.Damage == 0 {
		return
	}
	damage := int(p.about.Damage)
	percent := max(1, damage/perPercent>>engine.FleetDamageShift)
	value := fmt.Sprintf("%d%%", percent)
	if !p.starbase() {
		value = p.app.Text(shipsAndPercent, max(1, p.about.Ships*(damage&engine.FleetDamagePercentMask)/100), percent)
	}
	put(caption, value, widget.Style{Bold: true, Color: darkRed})
}

// starbaseDamage is the damage of the starbase of a planet, as Fleet.Damage.
func starbaseDamage(p *engine.Planet) uint16 {
	const amount, whole = 65408, 100
	if damage := p.StarbaseLow << 3 & amount; damage != 0 {
		return damage | whole
	}
	return 0
}

// showDesign is App.explainDesign: the pop-up about a design, or about a hull.
func (a *App) showDesign(s subject, at image.Point) {
	const width, lines, abilityLines, otherHeight, numbersTop, pictureWidth, slotsMargin = 340, 7, 3, 314, 306, 76, 12
	size := image.Pt(width, lines*line+otherHeight)
	p := &designPicture{app: a, design: s.Design, view: client.DesignerHulls, selected: nothingSelected, about: &s}
	if !s.Hull {
		p.view = client.DesignerExisting
		if a.highDisplay() {
			size.Y += abilityLines * line
		}
	}
	a.openPopup(at, size, true, func(c *widget.Canvas, r image.Rectangle) {
		p.picture, p.origin = r.Min.Add(image.Pt(4, 6)), r.Min.Add(image.Pt(slotsMargin, line+slotsMargin))
		p.drawHull(c)
		name := image.Rect(r.Min.X+pictureWidth, r.Min.Y+6, r.Max.X, r.Min.Y+6+line)
		c.TextIn(name, client.Text(s.Design.Name[:]), widget.Style{Bold: true, Align: 1})
		if s.Token == nil || s.Ships != 0 {
			p.drawNumbers(c, image.Rect(r.Min.X+6, r.Min.Y+line+numbersTop, r.Max.X, r.Max.Y))
		}
	})
}
