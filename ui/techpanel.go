package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The panel about a part or a hull, in the technology browser and as a pop-up (paint_tech_item_panel).

const (
	panelTitle    = 16 // the height of its letters of 10 points
	panelWidth    = 344
	panelHeight   = 12*line + panelTitle + 78
	partPictureX  = 5
	partPictureY  = panelTitle + 5
	belowPicture  = panelTitle + 71
	shortFields   = 91 // "Ener:", and the texts of the other fields
	originUnknown = 913
	unlimitedText = 732
	anyAmount     = 0xffff // in a record
	halfLine      = line / 2
)

var (
	plain    = widget.Style{}
	smallish = widget.Style{Size: 9.6} // 7 points
	gray     = color.RGBA{128, 128, 128, 255}
)

// techPanel draws a part.
type techPanel struct {
	a      *App
	part   engine.DesignSlot
	yellow *ebiten.Image // the pattern of the speeds that harm an engine
}

func isHull(category uint16) bool {
	return category == engine.PartsShipHulls || category == engine.PartsStarbaseHulls
}

// showPart is App.explainPart.
func (a *App) showPart(part engine.DesignSlot, at image.Point) {
	p := &techPanel{a: a, part: part}
	a.openPopup(at, image.Pt(panelWidth, panelHeight), true, p.draw)
}

// diagonal writes a text as large as fits from the lower left to the upper right corner (draw_text_diagonal).
func diagonal(c *widget.Canvas, r image.Rectangle, text string, col color.Color) {
	const margin, percent = 8, 111
	width, height := float64(r.Dx()), float64(r.Dy())
	for size := math.Min(width, height); size > 5; size -= 2 {
		letters := size * percent / 100
		if letters > height {
			continue
		}
		angle := math.Atan2(height-letters, width)
		st := widget.Style{Size: size, Bold: true, Color: col, Turn: angle}
		w, h, sin, cos := float64(st.Width(text)), float64(st.Line()), math.Sin(angle), math.Cos(angle)
		wide, high := sin*h+cos*w, cos*h+sin*w
		if wide+margin <= width && high+margin <= height {
			c.Text(image.Pt(r.Min.X+int((width-wide)/2), r.Max.Y-int((height-high)/2+cos*h)), text, st)
			return
		}
	}
}

// panelFrame draws the edge and the line above the remark, and answers where the remark begins.
func panelFrame(c *widget.Canvas, r image.Rectangle) (remarkTop int) {
	c.Frame(r, widget.Light, widget.Shadow)
	remarkTop = r.Max.Y - 2*line
	box(c, r.Min.X+4, remarkTop-2, r.Dx()-8, 1, widget.Light)
	return remarkTop
}

func (p *techPanel) draw(c *widget.Canvas, r image.Rectangle) {
	const bleedingEdge = "Bleeding Edge"
	a, g := p.a, p.a.Game
	remarkTop := panelFrame(c, r)
	record := g.Record(p.part.Category, p.part.Item)
	c.TextIn(image.Rect(r.Min.X, r.Min.Y+3, r.Max.X, r.Min.Y+3+panelTitle), record.Name, widget.Style{Size: 13.75, Bold: true, Align: 1})
	if at := r.Min.Add(image.Pt(partPictureX, partPictureY)); isHull(p.part.Category) {
		a.Assets.drawShip(c, at, record.Picture, false)
	} else {
		a.Assets.drawPart(c, at, record.Picture)
	}
	techRight, y := p.drawTech(c, r.Min, record.Tech)

	cost, canHave := uint32(0), g.Game.ItemUsable(p.part.Category, p.part.Item, g.Player) > 0
	if canHave {
		cost, canHave = g.CostToReach(record.Tech)
	}
	p.drawResearchCost(c, image.Pt(r.Min.X, y+line+4), cost, canHave)
	doubled := p.drawBuildCost(c, r.Min, record)

	in := image.Rect(r.Min.X+max(73, techRight+4), r.Min.Y+belowPicture, r.Max.X-5, remarkTop-9)
	c.Frame(in, widget.Shadow, widget.Light)
	in = in.Inset(3)
	if doubled && canHave && cost == 0 {
		diagonal(c, in, bleedingEdge, widget.Light)
	}
	if remark := p.drawSpecial(c, in); remark != 0 {
		st := smallish
		if !canHave {
			st.Color = darkRed
		}
		c.TextBox(image.Rect(r.Min.X+4, remarkTop, r.Max.X-4, r.Max.Y), a.Text(remark), st)
	}
}

// drawTech writes the levels that the item needs, red when the player is below, and tells where they end.
func (p *techPanel) drawTech(c *widget.Canvas, corner image.Point, needs gamedata.TechLevels) (right, y int) {
	const title, none = 829, 830
	labels := 0
	for field := range needs {
		labels = max(labels, bold.Width(p.a.Text(shortFields+field)))
	}
	labels += 5
	right, y = labels+bold.Width("99"), corner.Y+belowPicture
	c.Text(image.Pt(corner.X+5, y), p.a.Text(title), bold)
	first := y
	for field, level := range needs {
		if level <= 0 {
			continue
		}
		y += line
		st := bold
		if level > p.a.Game.Me().TechLevels[field] {
			st.Color = darkRed
		}
		textRight(c, corner.X+labels, y, p.a.Text(shortFields+field), st)
		textRight(c, corner.X+right, y, fmt.Sprint(level), bold)
	}
	if y == first {
		y += line
		underPicture(c, corner.X, y, p.a.Text(none), bold)
	}
	return right, y
}

func underPicture(c *widget.Canvas, left, y int, s string, st widget.Style) {
	const middle = 37
	c.Text(image.Pt(left+middle-st.Width(s)/2, y), s, st)
}

// drawResearchCost writes what the player still has to research for the item.
func (p *techPanel) drawResearchCost(c *widget.Canvas, at image.Point, cost uint32, canHave bool) {
	const inThousands, costText, unavailable, available, big = 831, 832, 833, 834, 99999
	switch {
	case !canHave:
		underPicture(c, at.X, at.Y, p.a.Text(unavailable), widget.Style{Bold: true, Color: darkRed})
	case int32(cost) <= 0:
		underPicture(c, at.X, at.Y, p.a.Text(available), bold)
	case cost > big:
		c.Text(at.Add(image.Pt(5, 0)), p.a.Text(inThousands, (cost+500)/1000), bold)
	default:
		c.Text(at.Add(image.Pt(5, 0)), p.a.Text(costText, cost), bold)
	}
}

// drawBuildCost writes what the item costs to build, and its mass; it tells whether the price is doubled.
func (p *techPanel) drawBuildCost(c *widget.Canvas, corner image.Point, record *gamedata.Common) (doubled bool) {
	const left, massText = 77, 835
	names := append(append([]string{}, cargoNames[:]...), "Resources")
	right := 0
	for _, name := range names {
		right = max(right, bold.Width(name))
	}
	right += corner.X + left
	top := corner.Y + partPictureY + (16-line)*4/2
	cost, doubled := p.a.Game.Game.PartCost(p.part.Category, p.part.Item, p.a.Game.Player, false)
	for n, amount := range cost {
		name, st, y := names[len(names)-1], bold, top+n*line
		if n < engine.Minerals {
			name, st.Color = names[n], cargoColors[n]
			c.Text(image.Pt(right+eightChars, y), "kT", plain)
		}
		if p.part.Category == engine.PartsStarbaseHulls || p.part.Category == engine.PartsOrbital {
			amount -= amount / 2
		}
		textRight(c, right, y, name, st)
		textRight(c, right+eightChars, y, fmt.Sprint(amount), plain)
	}
	if record.Mass != 0 {
		c.Text(image.Pt(right+eightChars+32, top), p.a.Text(massText, record.Mass), bold)
	}
	return doubled
}

// ---- what is special about each kind of part

// drawSpecial draws in the box at the right, and gives the text about who can use the part, or 0.
func (p *techPanel) drawSpecial(c *widget.Canvas, r image.Rectangle) int {
	switch p.part.Category {
	case engine.PartsShipHulls:
		return p.drawShipHull(c, r.Inset(4), &p.a.Assets.Data.Hulls.Ships[p.part.Item])
	case engine.PartsStarbaseHulls:
		return p.drawStarbaseHull(c, r.Inset(4), &p.a.Assets.Data.Hulls.Starbases[p.part.Item])
	}
	part := p.a.Game.Game.Part(p.part.Category, p.part.Item)
	switch p.part.Category {
	case engine.PartsEngines:
		return p.drawEngine(c, r, part)
	case engine.PartsScanners:
		return p.drawScanner(c, r.Inset(4), part)
	case engine.PartsShields, engine.PartsArmor:
		return p.drawProtection(c, r.Inset(4), part)
	case engine.PartsBeams:
		return p.drawBeam(c, r.Inset(4), part)
	case engine.PartsTorpedoes:
		return p.drawTorpedo(c, r.Inset(4), part)
	case engine.PartsBombs:
		return p.drawBomb(c, r.Inset(4), part)
	case engine.PartsMineLayers:
		return p.drawMineLayer(c, r.Inset(4), part)
	case engine.PartsOrbital:
		return p.drawOrbital(c, r.Inset(4), part)
	case engine.PartsPlanetary:
		return p.drawPlanetary(c, r, part)
	}
	text, remark := p.words(part)
	c.TextBox(r.Inset(4), text, plain)
	return remark
}

// figure writes a label that ends at x and a value after it.
func (p *techPanel) figure(c *widget.Canvas, x, y, label int, value string) {
	textRight(c, x, y, p.a.Text(label), bold)
	c.Text(image.Pt(x, y), value, plain)
}

// paragraph writes a text from the top of r on, and gives what is left of r.
func paragraph(c *widget.Canvas, r image.Rectangle, text string, st widget.Style) image.Rectangle {
	c.TextBox(r, text, st)
	r.Min.Y += len(st.Wrap(text, r.Dx())) * st.Line()
	return r
}

// chart is the zero point of two axes and the size of a step.
type chart struct {
	zero, step image.Point
	labels     int // where the captions at the left end
}

// beginChart draws the title and the axes, with captions of a width at the left.
func (p *techPanel) beginChart(c *widget.Canvas, r *image.Rectangle, title string, labels, columns, rows, margin int) chart {
	r.Max.X -= 2
	c.Text(image.Pt(r.Min.X+(r.Dx()-bold.Width(title))/2, r.Min.Y), title, bold)
	r.Min.Y += line
	height := r.Dy() - line
	h := chart{image.Pt(r.Min.X+labels+6, r.Max.Y-line-4), image.Pt((r.Dx()-labels-margin)/columns, (height-8)/rows), r.Min.X + labels}
	box(c, h.zero.X, r.Min.Y, 1, height-4, widget.Black)
	box(c, h.zero.X, h.zero.Y, r.Dx()-labels-6, 1, widget.Black)
	return h
}

func (h chart) percent(c *widget.Canvas, y, value int, col color.Color) {
	textRight(c, h.labels, y-halfLine, fmt.Sprintf("%d%%", value), widget.Style{Bold: true, Color: col})
	box(c, h.labels+4, y, 5, 1, widget.Black)
}

// curve joins points with a line.
func curve(c *widget.Canvas, points []image.Point, col color.Color) {
	for n := range points[1:] {
		c.Line(points[n], points[n+1], 1, col)
	}
}

// drawEngine draws the fuel use at each warp. The scale doubles from line to line.
func (p *techPanel) drawEngine(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const (
		title, warpLabel                                  = 39, 836
		highest, full, lowest, rows, warps, good          = 800, 100, 25, 6, 10, 120
		interspace10, enigmaPulsar, transStar10           = 7, 8, 9
		mizerScoop, galaxyScoop                           = 14, 15
		firstWithoutScoops, lastWithoutScoops, notWithout = 11, 14, 392
	)
	warpText := p.a.Text(warpLabel)[:4]
	h := p.beginChart(c, &r, p.a.Text(title), bold.Width(warpText), warps, rows, 8)
	labelY := r.Max.Y - line
	y := h.zero.Y - rows*h.step.Y
	col := darkRed
	for percent := highest; percent >= lowest; percent /= 2 {
		if percent == full {
			col = widget.Black
			box(c, h.labels+4, y, r.Max.X-h.labels-4, 1, gray)
		}
		h.percent(c, y, percent, col)
		y += h.step.Y
	}
	textRight(c, h.labels, labelY, warpText, bold)
	item, fuel := p.part.Item, part.FuelUse
	safeAt10 := item == interspace10 || item == enigmaPulsar || item == transStar10 || item == mizerScoop || item == galaxyScoop
	halfDigit := bold.Width("0") / 2
	points := make([]image.Point, 0, warps+1)
	for warp := 0; warp <= warps; warp++ {
		x := h.zero.X + warp*h.step.X
		if warp == warps && !safeAt10 {
			p.fillYellow(c, image.Rect(x-h.step.X+1, r.Min.Y, x+1, h.zero.Y))
		}
		// blue: the last warp that is good for the fuel
		st := bold
		if fuel[warp] <= good && (warp == warps && safeAt10 || fuel[warp+1] > good || warp == warps-1 && !safeAt10) {
			st.Color = darkBlue
		}
		digits := fmt.Sprint(warp)
		c.Text(image.Pt(x-len(digits)*halfDigit, labelY), digits, st)
		if warp > 0 {
			box(c, x, labelY-6, 1, 5, widget.Black)
		}
		points = append(points, image.Pt(x, h.zero.Y-fuelHeight(int(fuel[warp]), h.step.Y)))
	}
	curve(c, points, darkBlue)
	remarks := [...]int{41, 42, 43, 44, 45, 916}
	switch kind := int(part.Kind) - 1; {
	case kind >= 0 && kind < len(remarks):
		return remarks[kind]
	case item >= firstWithoutScoops && item <= lastWithoutScoops:
		return notWithout
	}
	return 0
}

// fuelHeight is how high a fuel use stands in the chart of an engine.
func fuelHeight(fuel, row int) int {
	const lowest = 25
	scale, height := lowest, 0
	for ; scale <= fuel; scale *= 2 {
		height += row
	}
	switch half := scale / 2; {
	case scale > lowest:
		return height + (200*(fuel-half)+half)/(2*half)*row/100 // MulDiv rounds
	case fuel == 0:
		return 1
	}
	return max(1, fuel*row*4/100)
}

func (p *techPanel) fillYellow(c *widget.Canvas, r image.Rectangle) {
	if p.yellow == nil {
		pattern, err := p.a.Assets.Data.Image.Bitmap("460")
		if err != nil {
			panic(err) // NewAssets has read it
		}
		img := image.NewRGBA(pattern.Bounds())
		for n := range 64 {
			if x, y := n%8, n/8; isBlack(pattern.At(x, y)) {
				img.Set(x, y, yellow)
			}
		}
		p.yellow = ebiten.NewImageFromImage(img)
	}
	clip := c.Clip(r)
	for y := r.Min.Y; y < r.Max.Y; y += 8 {
		for x := r.Min.X; x < r.Max.X; x += 8 {
			clip.Picture(p.yellow, image.Rect(x, y, x+8, y+8))
		}
	}
}

// Remarks that several kinds of parts have.
const (
	rangeText         = 49
	penetratingText   = 52
	notWithoutScanner = 352
)

func (p *techPanel) drawScanner(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const (
		noRange, noPlanets, stealsAll, stealsFleets, stealsBoth = 50, 51, 53, 54, 55
		stealing, pickPocket, robberBaron, superStealthOnly     = 4, 5, 14, 56
	)
	text := p.a.Text(rangeText, part.Value)
	if part.Value == 0 {
		text = p.a.Text(noRange)
	}
	r = paragraph(c, r, text, plain)
	r.Min.Y += halfLine
	switch part.Power {
	case 0:
		c.TextBox(r, p.a.Text(noPlanets), plain)
		return 0
	case stealing:
		steals := map[uint8]int{pickPocket: stealsFleets, robberBaron: stealsBoth}[p.part.Item]
		if steals == 0 {
			steals = stealsAll
		}
		c.TextBox(r, p.a.Text(steals), plain)
		return superStealthOnly
	}
	c.TextBox(r, p.a.Text(penetratingText, [...]int{50, 100, 200}[min(part.Power, 3)-1]), plain)
	return notWithoutScanner
}

func (p *techPanel) drawProtection(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const shields, armor = 837, 838
	label := armor
	if p.part.Category == engine.PartsShields {
		label = shields
	}
	name := p.a.Text(label)
	c.Text(r.Min, name, bold)
	c.Text(r.Min.Add(image.Pt(bold.Width(name), 0)), fmt.Sprint(part.Value), plain)
	extras := [...]struct {
		category     uint16
		item         uint8
		text, remark int
	}{
		{engine.PartsShields, 3, 63, 59}, {engine.PartsShields, 4, 60, 58}, {engine.PartsShields, 6, 64, originUnknown},
		{engine.PartsArmor, 6, 62, 1221}, {engine.PartsArmor, 7, 61, 58}, {engine.PartsArmor, 9, 917, originUnknown},
	}
	for _, e := range extras {
		if e.category == p.part.Category && e.item == p.part.Item {
			r.Min.Y += line + 4
			c.TextBox(r, p.a.Text(e.text), plain)
			return e.remark
		}
	}
	return 0
}

const initiativeLabel = 75

// drawWeapon writes the power, the range and the initiative.
func (p *techPanel) drawWeapon(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) (x, y int) {
	const power, distance = 839, 840
	x = r.Min.X + r.Dx()/4
	p.figure(c, x, r.Min.Y, power, fmt.Sprint(part.Power))
	p.figure(c, x, r.Min.Y+line, distance, fmt.Sprint(part.Value))
	p.figure(c, x, r.Min.Y+2*line, initiativeLabel, fmt.Sprint(part.Initiative))
	return x, r.Min.Y + 3*line
}

func (p *techPanel) drawBeam(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const (
		sapper, gatling                                    = 1, 2 // bits of Part.Kind
		onlyShields, hitsAll, sweeps                       = 1253, 1254, 1255
		munitionItem, munitionText, munitionText2          = 18, 918, 919
		miniGun, blunderbuss, bigCannon, one, warriorsOnly = 2, 14, 16, 337, 338
	)
	_, r.Min.Y = p.drawWeapon(c, r, part)
	r.Min.Y += halfLine
	switch {
	case part.Kind != 0:
		if part.Kind&sapper != 0 {
			r = paragraph(c, r, p.a.Text(onlyShields), smallish)
		}
		if part.Kind&gatling != 0 {
			r = paragraph(c, r, p.a.Text(hitsAll), smallish)
			c.TextBox(r, p.a.Text(sweeps, part.Power*16), smallish)
		}
	case p.part.Item == munitionItem:
		c.TextBox(paragraph(c, r, p.a.Text(munitionText), smallish), p.a.Text(munitionText2), smallish)
		return originUnknown
	}
	switch p.part.Item {
	case miniGun:
		return one
	case blunderbuss, bigCannon:
		return warriorsOnly
	}
	return 0
}

func (p *techPanel) drawTorpedo(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const accuracy, antiMatter, firstCapital, lastCapital, doubleDamage = 841, 7, 8, 11, 1306
	x, y := p.drawWeapon(c, r, part)
	p.figure(c, x, y, accuracy, fmt.Sprint(part.Kind))
	switch item := p.part.Item; {
	case item == antiMatter:
		return originUnknown
	case item >= firstCapital && item <= lastCapital:
		return doubleDamage
	}
	return 0
}

func (p *techPanel) drawBomb(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const (
		lastNormal, hushABoom, retroBomb, firstSmart                              = 4, 8, 9, 10
		retroText, noKills, kills, atLeast, smartText                             = 349, 443, 444, 445, 1284
		noInstallations, installations, leastKilled, retroRemark, smartBombRemark = 446, 447, 300, 347, 65
	)
	item := p.part.Item
	smart := item >= firstSmart
	if item == retroBomb {
		c.TextBox(r, p.a.Text(retroText), plain)
		return retroRemark
	}
	text := p.a.Text(noKills)
	if part.Power != 0 {
		text = p.a.Text(kills, part.Power/10, part.Power%10)
		if smart {
			text += p.a.Text(smartText)
		} else if item <= lastNormal {
			text += p.a.Text(atLeast, leastKilled)
		}
	}
	r = paragraph(c, r, text, plain)
	r.Min.Y += halfLine
	text = p.a.Text(noInstallations)
	if part.Initiative != 0 {
		text = p.a.Text(installations, part.Initiative)
	}
	c.TextBox(r, text, plain)
	switch {
	case smart:
		return smartBombRemark
	case item == hushABoom:
		return originUnknown
	}
	return 0
}

// drawMineLayer writes how many mines are laid, and what they do; in parentheses to fleets with ram scoops.
func (p *techPanel) drawMineLayer(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const (
		firstLabel, labels, scoops, warp, tenths, fleetDamage, shipDamage = 710, 5, 715, 857, 895, 896, 897
		dispenser50, speedTrap20, itemsOfType, minesPerUnit               = 1, 7, 3, 10
		notForWarMonger, onlyWithTrait, onlySpaceDemolition               = 1285, 333, 334
	)
	kind := (max(1, int(p.part.Item)) - 1) / itemsOfType
	mines := [...]struct{ warp, chance, ship, shipWithScoop, fleet, fleetWithScoops int }{
		{4, 3, 100, 125, 500, 600}, {6, 10, 500, 600, 2000, 2500}, {5, 35, 0, 0, 0, 0}}[kind] // standard, heavy, speed trap
	values := [labels]string{
		fmt.Sprint(int(part.Value) * minesPerUnit), p.a.Text(warp, mines.warp), p.a.Text(tenths, mines.chance/10, mines.chance%10),
		p.a.Text(shipDamage, mines.ship, mines.shipWithScoop), p.a.Text(fleetDamage, mines.fleet, mines.fleetWithScoops),
	}
	x := r.Min.X + bold.Width(p.a.Text(firstLabel+labels-1)) // the longest
	for n, value := range values {
		textRight(c, x, r.Min.Y, p.a.Text(firstLabel+n), bold)
		c.Text(image.Pt(x+4, r.Min.Y), value, plain)
		r.Min.Y += line
	}
	c.TextBox(r, p.a.Text(scoops), smallish)
	switch p.part.Item {
	case dispenser50:
		return notForWarMonger
	case speedTrap20:
		return onlySpaceDemolition
	}
	return onlyWithTrait
}

// drawOrbital is for stargates and mass drivers.
func (p *techPanel) drawOrbital(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const (
		stargateText, driverText, driverWarning, fastDriverWarning = 720, 721, 1094, 1095
		lastStargate, firstFastDriver, warpLabel                   = 6, 8, 836
	)
	remarks := [...]int{66, 46, 66, 66, 46, 46, 46, 47, 47, 0, 47, 47, 0, 47, 47, 47}
	item := p.part.Item
	put := func(label int, value string) {
		name := p.a.Text(label)
		c.Text(r.Min, name, bold)
		c.Text(r.Min.Add(image.Pt(bold.Width(name), 0)), value, plain)
		r.Min.Y += line
	}
	var warning string
	if item <= lastStargate {
		r = paragraph(c, r, p.a.Text(stargateText), plain)
		r.Min.Y += halfLine
		warning = p.stargateLimits(part, put)
	} else {
		r = paragraph(c, r, p.a.Text(driverText), plain)
		r.Min.Y += halfLine
		put(warpLabel, fmt.Sprint(part.Value))
		if warning = p.a.Text(driverWarning); item >= firstFastDriver {
			warning = p.a.Text(fastDriverWarning)
		}
		r.Min.Y += line
	}
	r.Min.Y += 4
	c.TextBox(r, warning, widget.Style{Size: smallish.Size, Color: darkRed})
	return remarks[item]
}

// stargateLimits writes the greatest mass and distance that are safe, and gives the warning about more than that.
func (p *techPanel) stargateLimits(part *gamedata.Part, put func(label int, value string)) string {
	const massLabel, distanceLabel, lightYears, bothLimits, distanceLimit, massLimit, atMost = 1089, 1090, 792, 1091, 1092, 1093, 5
	mass, distance := uint16(part.Value), uint16(part.Power)
	massText, distanceText := fmt.Sprintf("%dkT", mass), p.a.Text(lightYears, distance)
	warning := p.a.Text(bothLimits, mass*atMost, distance*atMost)
	if distance == anyAmount {
		distanceText, warning = p.a.Text(unlimitedText), p.a.Text(massLimit, mass*atMost)
	}
	if mass == anyAmount {
		massText, warning = p.a.Text(unlimitedText), p.a.Text(distanceLimit, distance*atMost)
		if distance == anyAmount {
			warning = ""
		}
	}
	put(massLabel, massText)
	put(distanceLabel, distanceText)
	return warning
}

const armorLabel = 74

func (p *techPanel) drawStarbaseHull(c *widget.Canvas, r image.Rectangle, hull *gamedata.Hull) int {
	const (
		hasDock, noDock, dockLabel        = 718, 719, 1250
		spaceDock, ultraStation, death    = 1, 3, 4
		withLesserTrait, onlyAlternateRea = 717, 342
	)
	text := noDock
	x, y, row := r.Min.X+r.Dx()/2, r.Min.Y+3*line, line+halfLine
	if hull.Hold != 0 {
		text = hasDock
		room := fmt.Sprintf("%dkT", hull.Hold)
		if hull.Hold == anyAmount {
			room = p.a.Text(unlimitedText)
		}
		p.figure(c, x, y, dockLabel, room)
	}
	c.TextBox(r, p.a.Text(text), plain)
	p.figure(c, x, y+row, armorLabel, fmt.Sprint(hull.Armor))
	p.figure(c, x, y+2*row, initiativeLabel, fmt.Sprint(hull.Initiative))
	switch p.part.Item {
	case spaceDock, ultraStation:
		return withLesserTrait
	case death:
		return onlyAlternateRea
	}
	return 0
}

func (p *techPanel) drawShipHull(c *widget.Canvas, r image.Rectangle, hull *gamedata.Hull) int {
	const fuelLabel, cargoLabel, makesFuel, laysDouble = 72, 73, 1190, 1191
	const fuelTransport, superFuelTransport, miniMineLayer, superMineLayer = 25, 26, 27, 28
	x, row := r.Min.X+r.Dx()/2, line+halfLine
	p.figure(c, x, r.Min.Y, fuelLabel, fmt.Sprintf("%dmg", hull.Fuel))
	p.figure(c, x, r.Min.Y+row, cargoLabel, fmt.Sprintf("%dkT", hull.Hold))
	p.figure(c, x, r.Min.Y+2*row, armorLabel, fmt.Sprint(hull.Armor))
	p.figure(c, x, r.Min.Y+3*row, initiativeLabel, fmt.Sprint(hull.Initiative))
	r.Min.Y += 4 * row
	switch p.part.Item {
	case fuelTransport:
		c.TextBox(r, p.a.Text(makesFuel, 5), plain)
	case superFuelTransport:
		c.TextBox(r, p.a.Text(makesFuel, 10), plain)
	case miniMineLayer, superMineLayer:
		c.TextBox(r, p.a.Text(laysDouble), plain)
	}
	return map[uint8]int{3: 341, 4: 48, 5: 48, 6: 48, 8: 339, 10: 339, 12: 340, 14: 335, 18: 340, 20: 331, 22: 331, 23: 336, 24: 331, 25: 341,
		27: 353, 28: 353, 30: 914, 31: 335}[p.part.Item]
}

// drawPlanetary is for planetary scanners, defenses and the genesis device. A negative range sees through planets for half of it.
func (p *techPanel) drawPlanetary(c *widget.Canvas, r image.Rectangle, part *gamedata.Part) int {
	const lastScanner, lastFreeDefense, genesisDevice = 8, 10, 14
	const notAlternateReality, notWithTrait, genesisText, processUnknown = 1248, 343, 920, 915
	in := r.Inset(4)
	switch item := p.part.Item; {
	case item == genesisDevice:
		c.TextBox(in, p.a.Text(genesisText), plain)
		return processUnknown
	case item > lastScanner:
		p.drawDefenses(c, in, int(part.Value))
		if item > lastFreeDefense {
			return notWithTrait
		}
		return notAlternateReality
	case part.Value >= 0:
		c.TextBox(in, p.a.Text(rangeText, part.Value), plain)
		return notAlternateReality
	}
	in = paragraph(c, in, p.a.Text(rangeText, -part.Value), plain)
	in.Min.Y += halfLine
	c.TextBox(in, p.a.Text(penetratingText, -part.Value>>1), plain)
	return notWithoutScanner
}

// drawDefenses draws how much a number of defenses covers, against normal bombs and, half as good, against smart bombs.
func (p *techPanel) drawDefenses(c *widget.Canvas, r image.Rectangle, value int) {
	const title, steps, step, all, allSquared = 40, 5, 20, 1000, 1000000
	h := p.beginChart(c, &r, p.a.Text(title), bold.Width("Num"), steps, steps, 10)
	labelY := r.Max.Y - line
	textRight(c, r.Max.X, r.Max.Y-3*(line+1), "Standard", widget.Style{Bold: true, Color: darkBlue})
	textRight(c, r.Max.X, r.Max.Y-2*(line+2), "Smart", widget.Style{Bold: true, Color: darkRed})
	textRight(c, h.labels, labelY, "Num", bold)
	for n := range steps + 1 {
		if n > 0 {
			h.percent(c, h.zero.Y-n*h.step.Y, n*step, widget.Black)
			box(c, h.zero.X+n*h.step.X, labelY-6, 1, 5, widget.Black)
		}
		number := fmt.Sprint(n * step)
		c.Text(image.Pt(h.zero.X+n*h.step.X-bold.Width(number)/2, labelY), number, bold)
	}
	for n, col := range [...]color.Color{darkBlue, darkRed} {
		leaks, through := all-value/(n+1), allSquared
		points := make([]image.Point, 0, steps*step+1)
		for number := range steps*step + 1 {
			points = append(points, image.Pt(h.zero.X+(number*h.step.X+step/2)/step, h.zero.Y+(through-allSquared)*h.step.Y/(allSquared/steps)))
			through = leaks * through / all
		}
		curve(c, points, col)
	}
}

// words gives the text about a robot, an electrical or mechanical part or a terraforming, and the remark.
func (p *techPanel) words(part *gamedata.Part) (string, int) {
	type entry struct{ text, value, remark int } // value -1 is that of the part, 0 none
	const ofPart = -1
	item := int(p.part.Item)
	var e entry
	switch p.part.Category {
	case engine.PartsTerraforming:
		const lastTotal, total, oneAxis, itemsOfAxis, totalRemark = 7, 350, 351, 4, 344
		if item > lastTotal {
			return p.a.Text(oneAxis, axisNames[(item-lastTotal-1)/itemsOfAxis], part.Value), 0
		}
		return p.a.Text(total, part.Value), totalRemark
	case engine.PartsRobots:
		const midgetMiner, miniMiner, ultraMiner, alienMiner, adjuster = 0, 1, 5, 6, 7
		const adjusterText, adjusterRemark, mines, ofEach, alsoCloaks, withTrait, notWithTrait = 348, 347, 219, 220, 221, 330, 332
		text := p.a.Text(mines) + fmt.Sprint(part.Value) + p.a.Text(ofEach)
		switch item {
		case adjuster:
			return p.a.Text(adjusterText), adjusterRemark
		case alienMiner:
			return text + p.a.Text(alsoCloaks), originUnknown
		case midgetMiner, ultraMiner:
			return text, withTrait
		case miniMiner:
			return text, 0
		}
		return text, notWithTrait
	case engine.PartsElectrical:
		const cloak, jammer, capacitor, computers, firstComputer = 216, 911, 909, 912, 5
		e = [...]entry{
			{215, 0, 57}, {cloak, 35, 0}, {cloak, 55, 0}, {cloak, 85, 57}, {217, 0, originUnknown}, {computers, 0, 0}, {computers, 0, 0}, {computers, 0, 0},
			{jammer, ofPart, 910}, {jammer, ofPart, 0}, {jammer, ofPart, 0}, {jammer, ofPart, 910}, {capacitor, 10, 0}, {capacitor, 20, 905},
			{906, 0, 903}, {907, 0, 902}, {908, 0, 904}}[item]
		if e.text == computers {
			return p.a.Text(computers, part.Value, item-firstComputer+1), 0
		}
	default: // mechanical
		const cargoPod, fuelTank, thruster = 209, 208, 390
		e = [...]entry{{211, 0, 345}, {212, 0, 346}, {cargoPod, 50, 0}, {cargoPod, 100, 0}, {210, 0, originUnknown}, {fuelTank, 250, 0}, {fuelTank, 500, 0},
			{thruster, 4, 0}, {thruster, 2, 0}, {213, 0, originUnknown}, {214, 0, 0}}[item]
	}
	switch e.value {
	case 0:
		return p.a.Text(e.text), e.remark
	case ofPart:
		return p.a.Text(e.text, part.Value), e.remark
	}
	return p.a.Text(e.text, e.value), e.remark
}
