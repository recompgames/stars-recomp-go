package ui

import (
	"image"
	"image/color"
	"strconv"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// subject is what the pop-up of App.explain is about.
type subject struct {
	Kind     int
	Planet   uint16 // id
	Index    int    // which mineral or axis
	Player   uint16 // also the owner of the design
	Fleet    *engine.Fleet
	Design   *engine.ShipDesign
	Starbase bool           // Design is that of a starbase
	Hull     bool           // Design is only a hull
	Ships    int            // of the design, for the damage
	Damage   uint16         // of these ships, as Fleet.Damage
	Token    *tokenStrength // of a stack in a battle
	Part     engine.DesignSlot
	Text     string
}

const (
	subjectMineral       = iota + 1 // Planet, Index
	subjectPlayer                   // Player
	subjectFleet                    // Fleet
	subjectPlace                    // Planet
	subjectEnvironment              // Planet, Index
	subjectColonists                // Planet
	subjectPart                     // Part
	subjectDesign                   // Design, Player, Starbase
	subjectText                     // Text
	subjectInstallations            // Planet, Index: 0 the mines, 1 the factories
	subjectResources                // Planet
	subjectFixedOrders              // the ready-made transport orders
)

// zone is a place in the panel that can be clicked.
type zone int

const (
	zoneNone    zone = 0
	zoneMineral zone = 1        // three
	zoneScale   zone = iota + 3 // the ruler under the minerals
	zoneAxis                    // three
	_
	_
	zoneCycle
	zoneOwner
	zoneFleet
	zonePopulation
	zoneStarbase
	zoneMinefield
)

const (
	infoTitle        = (widget.LineHeight - 2) * 2 // where the title ends
	seesEnvironment  = 3                           // Planet.InfoLevel
	withCargo        = 4                           // Fleet.Version
	pictureSize      = 64
	unknown          = 590
	longestValue     = 547
	kilotons         = "%dkT"
	emblemX, emblemY = 19, 71
)

// infoPanel shows what is known of the selected planet, fleet or map object.
type infoPanel struct {
	widget.Base
	app      *App
	detonate *widget.CheckBox
	title    string
}

func newInfoPanel(a *App) *infoPanel {
	const detonateText = 1196
	p := &infoPanel{app: a, detonate: &widget.CheckBox{Text: a.Text(detonateText)}}
	p.detonate.Hidden = true
	p.detonate.OnChange = func(on bool) {
		if err := a.Game.Detonate(a.Game.Object().IDKind, on); err != nil {
			panic(err) // the field is the player's
		}
		a.Refresh()
	}
	return p
}

func (p *infoPanel) Children() []widget.Widget { return []widget.Widget{p.detonate} }

func (p *infoPanel) layout(r image.Rectangle) {
	const left = 80
	p.Rect = r
	y := r.Max.Y - 2*widget.LineHeight
	p.detonate.Rect = image.Rect(r.Min.X+left, y, r.Max.X-8, y+widget.LineHeight+4)
}

func (p *infoPanel) refresh() {
	p.title, p.detonate.Hidden = "", true
	c := p.app.Game
	if c == nil {
		return
	}
	const summary = " Summary"
	p.title = "Deep Space"
	switch c.Shown() {
	case client.NearPlanets:
		p.title = c.PlanetName(c.Place.Planet) + summary
	case client.NearFleets:
		p.title = c.FleetName(c.Game.Fleets[c.Place.Fleet].ID) + summary
	case client.NearMapObjects:
		o := c.Object()
		p.title = c.ObjectName(o.IDKind) + summary
		p.detonate.Hidden, p.detonate.Checked = !c.CanDetonate(o), o.Detonating() != 0
	}
}

// planet is the selected planet as far as it is known, or nil.
func (p *infoPanel) planet() *engine.Planet {
	return p.app.Game.Game.PlanetByID(p.app.Game.Place.Planet)
}

// ---- the mouse

// zone tells what is under a point (zone_at).
func (p *infoPanel) zone(at image.Point) zone {
	const line = widget.LineHeight
	c := p.app.Game
	if c == nil {
		return zoneNone
	}
	x, y, right, top := at.X-p.Rect.Min.X, at.Y-p.Rect.Min.Y, p.Rect.Dx(), 2*line
	within := func(v, from, length int) bool { return v >= from && v < from+length }
	if y > 4 && y < top-5 && x < right-4 && x > right-top && c.SeveralThings() {
		return zoneCycle
	}
	kind := c.Shown()
	if kind != client.NearFleets && (kind != client.NearMapObjects || c.Object().Kind() == engine.KindWormhole) {
		return p.planetZone(x, y, top-4)
	}
	if within(x, 25, 32) && within(y, top+71, 32) {
		return zoneOwner
	}
	onPicture := within(x, 9, pictureSize) && within(y, top+9, pictureSize)
	switch {
	case kind == client.NearMapObjects:
		if onPicture && c.Object().Kind() == engine.KindMinefield {
			return zoneMinefield
		}
	case onPicture || x >= 92 && within(y, top+4, line+3):
		return zoneFleet
	}
	return zoneNone
}

func (p *infoPanel) planetZone(x, y, top int) zone {
	const line, starbaseWidth = widget.LineHeight, 24
	planet := p.planet()
	if planet == nil {
		return zoneNone
	}
	bar, bars := barHeight(top, p.Rect.Dy()), top+2*line
	if y < bars {
		switch {
		case y <= top:
			return zoneNone
		case x >= p.Rect.Dx()-starbaseWidth:
			if planet.HasStarbase() {
				return zoneStarbase
			}
			return zoneNone
		case planet.Owner != p.app.Game.Player && planet.Owner != client.None && x > p.Rect.Dx()*3/5 && y >= bars-line:
			return zoneOwner
		}
		return zonePopulation
	}
	if y < bars+3*bar {
		return zoneAxis + zone((y-bars)/bar)
	}
	bars += line/2 + 3*bar + 1
	if y < bars+3*bar {
		return zoneMineral + zone((y-bars)/bar)
	}
	return zoneScale
}

func (p *infoPanel) Handle(_ *widget.Stack, e widget.Event) bool {
	if e.Kind != widget.PointerDown || p.app.Game == nil {
		return false
	}
	if about, ok := p.click(p.zone(e.Pos), e); ok {
		p.app.explain(about, e.Pos)
	}
	return true
}

// click does what a zone is for; ok tells that something is to be explained.
func (p *infoPanel) click(z zone, e widget.Event) (about subject, ok bool) {
	c := p.app.Game
	if e.Right && z != zoneCycle && z != zoneFleet {
		return about, false
	}
	about.Planet = c.Place.Planet
	switch {
	case z >= zoneMineral && z < zoneMineral+engine.Minerals:
		about.Kind, about.Index = subjectMineral, int(z-zoneMineral)
	case z >= zoneAxis && z < zoneAxis+3:
		about.Kind, about.Index = subjectEnvironment, int(z-zoneAxis)
	case z == zoneScale:
		p.chooseScale(e.Pos)
		return about, false
	case z == zoneCycle:
		if e.Right {
			widget.OpenMenu(p.app.Stack, e.Pos, p.app.thingMenu(c.ThingsAt(c.Place), c.Place.At, c.ChooseHere))
		} else {
			c.NextThing()
			p.app.Refresh()
		}
		return about, false
	case z == zoneOwner:
		about.Kind = subjectPlayer
		switch c.Place.First {
		case client.NearPlanets:
			about.Player = p.planet().Owner
		case client.NearMapObjects:
			about.Player = c.Object().Owner()
		default:
			about.Player = c.Game.Fleets[c.Place.Fleet].Owner
		}
	case z == zoneFleet:
		about.Kind, about.Fleet = subjectFleet, c.Game.Fleets[c.Place.Fleet]
		if e.Right {
			return p.chooseDesign(about.Fleet, e.Pos)
		}
	case z == zonePopulation:
		about.Kind = subjectColonists
	case z == zoneStarbase:
		planet := p.planet()
		about = subject{Kind: subjectDesign, Player: planet.Owner, Starbase: true, Design: &c.Game.StarbaseDesigns[planet.Owner][planet.StarbaseSlot()], Damage: starbaseDamage(planet)}
	case z == zoneMinefield:
		layers := [...]uint8{engine.MineStandard: 0, engine.MineHeavy: 4, engine.MineSpeedTrap: 7}
		about.Kind, about.Part = subjectPart, engine.DesignSlot{Category: engine.PartsMineLayers, Item: layers[c.Object().MineType()]}
	default:
		return about, false
	}
	return about, true
}

// chooseScale opens a menu of scales for the bars of the minerals.
func (p *infoPanel) chooseScale(at image.Point) {
	var items []widget.MenuItem
	for _, scale := range [...]int{100, 500, 1000, 2500, 5000, 7500, 10000, 20000, 30000} {
		items = append(items, widget.MenuItem{Text: client.Format(kilotons, scale), Checked: scale == p.app.Settings.MineralScale, Action: func() {
			p.app.Settings.MineralScale = scale
			p.app.SaveSettings()
		}})
	}
	widget.OpenMenu(p.app.Stack, at, items)
}

// chooseDesign is for the design of a fleet, or opens a menu when it has several.
func (p *infoPanel) chooseDesign(f *engine.Fleet, at image.Point) (about subject, ok bool) {
	var items []widget.MenuItem
	for n := range f.ShipCount {
		if f.Ships(n) <= 0 {
			continue
		}
		design := &p.app.Game.Game.ShipDesigns[f.Owner][n]
		about = subject{Kind: subjectDesign, Player: f.Owner, Design: design}
		chosen := about
		items = append(items, widget.MenuItem{Text: noMnemonic(client.Text(design.Name[:])), Action: func() { p.app.explain(chosen, at) }})
	}
	if len(items) > 1 {
		widget.OpenMenu(p.app.Stack, at, items)
	}
	return about, len(items) == 1
}

// cursor names the mouse pointer.
func (p *infoPanel) cursor(at image.Point) string {
	switch p.zone(at) {
	case zoneNone:
		return ""
	case zoneCycle:
		return "265"
	}
	return "264"
}

// ---- painting

func (p *infoPanel) Draw(c *widget.Canvas) {
	c = c.Clip(p.Rect)
	c.Fill(p.Rect, widget.Face)
	r := p.Rect
	title := image.Rect(r.Min.X+4, r.Min.Y+4, r.Max.X-4, r.Min.Y+infoTitle)
	c.Raised(title)
	if p.app.Game == nil {
		return
	}
	text := []rune(p.title)
	for len(text) > 0 && bold.Width(string(text)) > title.Dx()-24 {
		text = text[:len(text)-1]
	}
	c.TextIn(image.Rect(title.Min.X, title.Min.Y, title.Max.X-8, title.Max.Y), string(text), widget.Style{Bold: true, Align: 1})
	button := image.Rect(title.Max.X-title.Dy()+2, title.Min.Y+3, title.Max.X-4, title.Max.Y-2)
	cycle := masked(11, 12, 0, 45, 35, 57)
	if p.app.Game.SeveralThings() {
		cycle = masked(11, 12, 24, 57, 35, 57)
	}
	p.app.main().scanner.sprites.draw(c, cycle, button.Min.Add(image.Pt(button.Dx()/2-5, button.Dy()/2-5)))

	r.Min.Y += infoTitle
	switch p.app.Game.Shown() {
	case client.NearFleets:
		p.drawFleet(c, r)
	case client.NearMapObjects:
		p.drawObject(c, r)
	case client.NearPlanets:
		if planet := p.planet(); planet != nil {
			p.drawPlanet(c, r, planet)
		} else {
			at := r.Min.Add(r.Size().Sub(image.Pt(pictureSize, pictureSize)).Div(2))
			p.app.Assets.part(c, "UNKNOWNPLANETBMP", image.Rect(0, 0, pictureSize, pictureSize), at)
		}
	}
	if !p.detonate.Hidden {
		p.detonate.Draw(c)
	}
}

// drawFrame draws the frame around the picture; for a player there hangs a smaller one with the emblem at its corner.
func (p *infoPanel) drawFrame(c *widget.Canvas, x, y int, player uint16) {
	box(c, x, y, 70, 2, widget.Shadow)
	box(c, x, y+2, 2, 68, widget.Shadow)
	light := func(dx, dy, w, h int) { box(c, x+dx, y+dy, w, h, widget.Light) }
	light(68, 2, 2, 66)
	light(69, 1, 1, 1)
	box(c, x+2, y+2, 66, 66, widget.Black)
	if player == client.None {
		light(2, 68, 68, 1)
		light(1, 69, 69, 1)
		return
	}
	box(c, x+16, y+68, 2, 38, widget.Shadow)
	light(2, 68, 15, 1)
	light(1, 69, 15, 1)
	light(52, 68, 18, 2)
	light(17, 104, 37, 2)
	light(16, 105, 1, 1)
	light(52, 70, 2, 34)
	box(c, x+18, y+68, 34, 36, widget.Black)
	p.app.drawEmblem(c, image.Pt(x+emblemX, y+emblemY), player)
}

// lines writes bold texts under each other.
type lines struct {
	c    *widget.Canvas
	x, y int
}

func (l *lines) write(s string) {
	l.c.Text(image.Pt(l.x, l.y), s, bold)
	l.y += widget.LineHeight + 2
}

// label ends at right and stays in its line.
func (l *lines) label(right int, s string) { textRight(l.c, right, l.y, s, bold) }

func textRight(c *widget.Canvas, right, y int, s string, st widget.Style) {
	c.Text(image.Pt(right-st.Width(s), y), s, st)
}

// long is the text for a line where there is room, which is always.
func (p *infoPanel) long(short int, values ...any) string {
	const between = 88
	return p.app.Text(short-between, values...)
}

const (
	warpText    = 621
	stoppedText = 622
)

func (p *infoPanel) drawFleet(c *widget.Canvas, r image.Rectangle) {
	const shipCount, fuelLabel, cargoLabel, massText, nextWaypoint, noWaypoint = 538, 537, 67, 623, 620, 536
	const taskText, firstTask, useStargate, stargateWarp, sweeps = 619, 99, 899, 11, 228
	a, g := p.app, p.app.Game
	f := g.Game.Fleets[g.Place.Fleet]
	x, y := r.Min.X+6, r.Min.Y+6
	p.drawFrame(c, x, y, f.Owner)
	a.drawFleet(c, image.Pt(x+2, y+2), f, false)
	l := &lines{c, x + 80, y}
	ships := 0
	for n := range f.ShipCount {
		ships += int(f.Ships(n))
	}
	l.write(a.Text(shipCount, ships))
	mass := int32(uint32(f.Damage[0]) | uint32(f.Damage[1])<<16) // where that of an enemy is
	if f.Version == engine.InfoLevelEverything || f.Version == withCargo {
		mass = g.Game.FleetMass(f)
		gauge := image.Rect(r.Min.X+max(bold.Width(a.Text(fuelLabel)), bold.Width(a.Text(cargoLabel)))+90, l.y, r.Max.X-4, l.y+widget.LineHeight)
		if gauge.Dx() > 0 {
			l.write(a.Text(fuelLabel))
			l.write(a.Text(cargoLabel))
			a.drawFuel(c, gauge, f)
			a.drawCargo(c, gauge.Add(image.Pt(0, widget.LineHeight+4)), f)
		}
	}
	l.write(p.long(massText, mass))
	if f.Version != engine.InfoLevelEverything {
		if _, _, warp, known := client.Heading(f); known && warp != 0 {
			l.write(p.long(warpText, warp))
		} else if known {
			l.write(p.long(stoppedText))
		}
		return
	}
	w, target := &f.Waypoints[0], a.Text(noWaypoint)
	if len(f.Waypoints) > 1 {
		w = &f.Waypoints[1]
		target = g.TargetName(w)
	}
	l.write(p.long(nextWaypoint, target))
	l.write(p.long(taskText, a.Text(firstTask+int(w.Task()))))
	switch {
	case len(f.Waypoints) == 1:
		l.write(p.long(stoppedText))
	case w.Warp() == stargateWarp:
		l.write(a.Text(useStargate))
	default:
		l.write(p.long(warpText, w.Warp()))
	}
	if n := g.Game.FleetBeamRating(f); n > 0 {
		l.write(a.Text(sweeps, n))
	}
}

func (p *infoPanel) drawObject(c *widget.Canvas, r image.Rectangle) {
	const salvage, packet, wormhole, trader = 3, 4, 5, 6
	o := p.app.Game.Object()
	x, y := r.Min.X+6, r.Min.Y+6
	l := &lines{c, x + 80, y}
	owner, picture := client.None, wormhole
	var write func(*lines, image.Rectangle, *engine.MapObject)
	switch o.Kind() {
	case engine.KindPacket:
		owner, picture, write = o.Owner(), salvage, p.writePacket
		if client.PacketWarp(o) != 0 {
			picture = packet
		}
	case engine.KindMinefield:
		owner, picture, write = o.Owner(), int(o.MineType()), p.writeMinefield
	case engine.KindTrader:
		picture, write = trader, p.writeTrader
	default:
		write = p.writeWormhole
	}
	p.drawFrame(c, x, y, owner)
	p.app.Assets.part(c, "87", square(pictureSize, picture, 0), image.Pt(x+2, y+2))
	write(l, r, o)
}

// writePacket writes the warp and target of a packet that is not salvage, and what it carries.
func (p *infoPanel) writePacket(l *lines, _ image.Rectangle, o *engine.MapObject) {
	const travels, name, destination, planets = 891, 892, 893, 1023
	if warp := client.PacketWarp(o); warp != 0 {
		l.write(p.app.Text(travels, warp))
		l.c.Text(image.Pt(l.x, l.y), p.app.Text(destination)+p.app.Game.PlanetName(*o.PacketTarget()&planets), bold)
	}
	l.y += 3 * widget.LineHeight / 2
	l.x += bold.Width(cargoNames[2])
	for n := range engine.Minerals {
		l.label(l.x, p.app.Text(name, cargoNames[n]))
		l.write(client.Format(kilotons, uint16(o.Mineral(n))))
	}
}

// writeWormhole tells where it is, where it leads when the player has gone through it, and how stable it is.
func (p *infoPanel) writeWormhole(l *lines, _ image.Rectangle, o *engine.MapObject) {
	const location, destination, stability, position, rockSolid = 957, 958, 959, 960, 950
	g := p.app.Game
	l.x += bold.Width(p.app.Text(location)) + 34
	end := p.app.Text(unknown)
	if *o.TraversedMask()>>g.Player&1 != 0 {
		if other := g.Game.MapObjectByID(*o.WormholePartner()); other != nil {
			end = p.app.Text(position, other.X, other.Y)
		}
	}
	for _, line := range [...][2]string{
		{p.app.Text(location), p.app.Text(position, o.X, o.Y)},
		{p.app.Text(destination), end},
		{p.app.Text(stability), p.app.Text(rockSolid + int(o.WormholeInstability()))},
	} {
		l.label(l.x-4, line[0])
		l.c.Text(image.Pt(l.x, l.y), line[1], bold)
		l.y += 3 * widget.LineHeight / 2
	}
}

func (p *infoPanel) writeTrader(l *lines, r image.Rectangle, o *engine.MapObject) {
	const offer, travels, warpBits = 961, 962, 15
	if *o.TraderMetMask()>>p.app.Game.Player&1 == 0 {
		for _, line := range bold.Wrap(p.app.Text(offer), r.Max.X-8-l.x) {
			l.c.Text(image.Pt(l.x, l.y), line, bold)
			l.y += widget.LineHeight
		}
		l.y += 8
	}
	l.write(p.app.Text(travels, *o.TraderMotion()&warpBits))
}

func (p *infoPanel) writeMinefield(l *lines, _ image.Rectangle, o *engine.MapObject) {
	const location, kind, radius, decay, number = 706, 707, 708, 709, 1311
	g := p.app.Game
	l.write(p.app.Text(location, o.X, o.Y))
	l.write(p.app.Text(kind, client.MineTypeName(o.MineType())))
	l.write(p.app.Text(radius, client.MinefieldRadius(o), o.MineCount()))
	l.write(p.app.Text(decay, g.MinefieldDecay(o)))
	if o.Owner() == g.Player {
		n, count := g.MinefieldNumber(o.IDKind)
		l.write(p.app.Text(number, n, count))
	}
}

// ---- a planet

// bars is the part of the panel with the bars of a planet: the names are at the
// left of it, the values at the right.
type bars struct {
	*widget.Canvas
	app         *App
	narrow      bool // short texts
	left, right int
	height      int // of one bar
	planet      *engine.Planet
}

// barHeight is that of the six bars between top and bottom; it is even.
func barHeight(top, bottom int) int { return ((bottom-4*widget.LineHeight-top-2)/6 + 1) &^ 1 }

func (b *bars) known() bool { return b.planet.InfoLevel >= seesEnvironment }

// fitting is one of two texts.
func (b *bars) fitting(short, long int) int {
	if b.narrow {
		return short
	}
	return long
}

func along(value, width int) int { return int(engine.MulDiv(int16(value), int16(width), 100)) }

// raceThatSees lends the race of the player the environment of the planet's
// owner, when a Claim Adjuster looks at an own planet or at one of a friend. The
// answer undoes that.
func raceThatSees(g *client.Client, planet *engine.Planet) func() {
	me, saved := g.Me(), *g.Me()
	if me.PrimaryTrait() == engine.TraitClaimAdjuster && planet.Owner != client.None && (planet.Owner == g.Player || me.Relations[planet.Owner] == 1) {
		owner := &g.Game.Players[planet.Owner]
		me.EnvCenter, me.EnvLow, me.EnvHigh = owner.EnvCenter, owner.EnvLow, owner.EnvHigh
	}
	return func() { me.EnvCenter, me.EnvLow, me.EnvHigh = saved.EnvCenter, saved.EnvLow, saved.EnvHigh }
}

func (p *infoPanel) drawPlanet(c *widget.Canvas, r image.Rectangle, planet *engine.Planet) {
	const line = widget.LineHeight
	defer raceThatSees(p.app.Game, planet)()
	b := &bars{Canvas: c, app: p.app, height: barHeight(r.Min.Y, r.Max.Y), planet: planet}
	names := bold.Width(axisNames[1]) + 6
	if b.narrow = names*4 > r.Dx(); b.narrow {
		names = bold.Width(axisNames[1][:4]) + 6
	}
	b.left, b.right = r.Min.X+names, r.Max.X-widget.Style{}.Width(p.app.Text(longestValue))-6
	y := r.Min.Y + 2
	if planet.HasStarbase() {
		p.app.main().scanner.sprites.draw(c, sprite{size: image.Pt(13, 16), picture: image.Pt(0, 12), bitmap: "199", color: yellow}, image.Pt(r.Max.X-22, y+2))
	}
	if b.known() {
		b.drawValue(y)
	}
	b.drawPopulation(y)
	y += line - 2
	b.drawAge(y)
	y += line
	b.drawField(y, 3*b.height, true)
	b.drawEnvironment(y)
	y += 3*b.height + line/2
	b.drawField(y, 3*b.height+2, false)
	b.drawRuler(y)
	b.drawMinerals(y)
}

// drawValue writes the value of the planet for the race, and in brackets what terraforming can make of it.
func (b *bars) drawValue(y int) {
	const short, long, good = 542, 543, 10
	g := b.app.Game
	x := b.left
	write := func(s string, col color.Color) {
		st := widget.Style{Bold: true, Color: col}
		b.Text(image.Pt(x, y), s, st)
		x += st.Width(s)
	}
	write(b.app.Text(b.fitting(short, long)), widget.Black)
	value, col := engine.PlanetValue(b.planet, g.Me()), green
	if value < 0 {
		col = red
	}
	write(strconv.Itoa(int(value))+"%", col)
	best := g.Game.PlanetValueFor(b.planet, g.Player)
	if b.narrow || best <= value {
		return
	}
	switch {
	case best > good:
		col = green
	case best > 0:
		col = olive
	}
	write(client.Format(" (%d%%)", best), col)
}

// drawPopulation writes the population, or for the planet of another player an estimate and the name of the player.
func (b *bars) drawPopulation(y int) {
	const short, long, uninhabited, estimate, noEstimate, estimateMask = 540, 541, 544, 539, 1249, 4095
	label := b.app.Text(b.fitting(short, long))
	owner := b.planet.Owner
	switch {
	case b.planet.InfoLevel == engine.InfoLevelEverything:
		if owner == client.None {
			label = "" // the original writes what was left in the buffer
		}
		textRight(b.Canvas, b.right, y, label+client.Commas(int64(b.planet.SurfaceCargo[3])*100), bold)
		return
	case owner == client.None:
		textRight(b.Canvas, b.right, y, b.app.Text(uninhabited), bold)
		return
	case b.known():
		guess := b.app.Text(noEstimate)
		if hundreds := uint32(b.planet.PopulationEstimate&estimateMask) * 4; hundreds > 0 {
			guess = b.app.Text(estimate, '±', hundreds)
		}
		textRight(b.Canvas, b.right, y, label+guess, bold)
	}
	name := b.app.Game.PlayerName(owner, client.NameForm{Plural: true})
	textRight(b.Canvas, b.right, y+widget.LineHeight-2, name, widget.Style{Bold: true, Color: red})
}

func (b *bars) drawAge(y int) {
	const current, isCurrent, yearsOld, isOld, old = 440, 549, 545, 546, 5
	age := int16(b.app.Game.Game.Header.Turn - b.planet.Turn)
	text := b.app.Text(b.fitting(current, isCurrent))
	if age != 0 {
		text = b.app.Text(b.fitting(yearsOld, isOld), age)
		if !b.narrow {
			if age > 1 {
				text += "s"
			}
			text += " old"
		}
	}
	st := widget.Style{Bold: true}
	if age > old {
		st.Color = red
	}
	b.Text(image.Pt(b.left, y), text, st)
}

// drawField draws the sunken black field of the bars; for the environment with lines between them.
func (b *bars) drawField(y, height int, lines bool) {
	left, width := b.left, b.right-b.left
	box(b.Canvas, left, y, width, 1, widget.Shadow)
	box(b.Canvas, left+1, y+1, width-2, height-1, widget.Black)
	box(b.Canvas, left, y, 1, height, widget.Shadow)
	if lines {
		box(b.Canvas, left+2, y+b.height, width-4, 1, widget.Shadow)
		box(b.Canvas, left+2, y+2*b.height, width-4, 1, widget.Shadow)
	}
	box(b.Canvas, b.right-1, y+1, 1, height, widget.Light)
	box(b.Canvas, left, y+height, width, 1, widget.Light)
}

// drawEnvironment draws a bar for each axis, with the range the race can live in.
func (b *bars) drawEnvironment(y int) {
	g := b.app.Game
	me := g.Me()
	width, textY := b.right-b.left-4, (b.height-widget.LineHeight)>>1
	lowest, highest, canChange := g.Game.TerraformLimits(b.planet, g.Player, true)
	for axis, name := range axisNames {
		if b.narrow {
			name = name[:4]
		}
		textRight(b.Canvas, b.left-2, y+textY, name, bold)
		value := int(int8(b.planet.EnvCurrent[axis]))
		if b.known() {
			b.Text(image.Pt(b.right+2, y+textY), client.EnvironmentText(axis, int16(value)), widget.Style{})
		}
		low, high := int(int8(me.EnvLow[axis])), int(int8(me.EnvHigh[axis]))
		box(b.Canvas, along(low, width)+b.left+2, y+2, along(high-low, width), b.height-3, environmentBars[axis][0])
		if b.known() {
			from, to := value, value
			if canChange && lowest[axis] != -1 {
				from = min(from, int(lowest[axis]))
			}
			if canChange && highest[axis] != -1 {
				to = max(to, int(highest[axis]))
			}
			b.drawAxisValue(y, axis, width, canChange, from, to)
		}
		y += b.height
	}
}

// drawAxisValue draws the value as a diamond, a cross at the value it had at first, and a line as far as terraforming can move it.
func (b *bars) drawAxisValue(y, axis, width int, canChange bool, from, to int) {
	col, left := environmentBars[axis][1], b.left+2
	x, middle, arm := along(int(int8(b.planet.EnvOriginal[axis])), width)+left, y+b.height/2, max(2, b.height/4-1)
	box(b.Canvas, x-arm, middle, 2*arm+1, 1, col)
	box(b.Canvas, x, middle-arm, 1, 2*arm+1, col)
	top, bottom, size := y+3, y+b.height-3, 1
	for x = along(int(int8(b.planet.EnvCurrent[axis])), width) + left; ; x, bottom, size = x-1, bottom-1, size+2 {
		box(b.Canvas, x, top, 1, 1, col)
		box(b.Canvas, x+size-1, top, 1, 1, col)
		if top++; top > bottom {
			break
		}
		box(b.Canvas, x, bottom, 1, 1, col)
		box(b.Canvas, x+size-1, bottom, 1, 1, col)
	}
	if canChange {
		x = along(from, width) + left
		box(b.Canvas, x, top-1, along(to, width)+left-x+1, 1, col)
	}
}

// rulerStep is the distance of the numbers under the mineral bars: as many as
// there is room for, at round places.
func rulerStep(scale, inner, numberWidth int) int {
	least := scale / (inner / (numberWidth/2 + numberWidth))
	roundTo, step := 1000, 1000
	for _, s := range [...]struct{ below, roundTo, step int }{{500, 50, 10}, {1000, 50, 50}, {2500, 100, 100}, {7500, 250, 250}, {15000, 500, 500}} {
		if scale < s.below {
			roundTo, step = s.roundTo, s.step
			break
		}
	}
	return (least + roundTo - 1) / roundTo * step
}

func (b *bars) drawRuler(y int) {
	small := widget.Style{Size: 9}
	scale, inner := b.app.Settings.MineralScale, b.right-b.left-3
	step := rulerStep(scale, inner, small.Width(strconv.Itoa(scale)))
	textY := y + 3*b.height + 4
	for mark := 0; mark <= scale/step; mark++ {
		x, number := inner*step*mark/scale+b.left, strconv.Itoa(mark*step)
		box(b.Canvas, x, y+2, 1, 3*b.height-1, widget.Black)
		b.Text(image.Pt(x-small.Width(number)/2, textY), number, small)
	}
	textRight(b.Canvas, b.left-4, textY, "kT", small)
}

// drawMinerals draws for each mineral a bar of what is on the surface, with next year's output behind it, and a diamond at the concentration.
func (b *bars) drawMinerals(y int) {
	const mostConcentration, diamond = 100, 8
	textY, inner, scale := (b.height-widget.LineHeight)>>1+2, b.right-b.left-3, b.app.Settings.MineralScale
	mined := b.app.Game.YearlyOutput(b.planet)
	for n := range engine.Minerals {
		name := cargoNames[n]
		if b.narrow {
			name = name[:4]
		}
		textRight(b.Canvas, b.left-2, y+textY, name, widget.Style{Bold: true, Color: cargoColors[n]})
		bar := func(amount int, col color.Color) {
			box(b.Canvas, b.left+1, y+4, min(amount, scale)*inner/scale, b.height-5, col)
		}
		stock := int(b.planet.SurfaceCargo[n])
		next := stock + int(mined[n])
		bar(next, mineralBars[n][1])
		if next > scale {
			b.Text(image.Pt(b.right, y+textY), "+", bold)
		}
		bar(stock, mineralBars[n][0])
		if b.known() {
			for shade, col := range mineralBars[n] {
				top, bottom, width := y+4, y+b.height-2, 1
				for x := along(min(int(b.planet.MineralConcentration[n]), mostConcentration), inner-diamond) + b.left + shade + 1; ; x, bottom, width = x-1, bottom-1, width+2 {
					box(b.Canvas, x, top, width, 1, col)
					if top++; top > bottom {
						break
					}
					box(b.Canvas, x, bottom, width, 1, col)
				}
			}
		}
		y += b.height
	}
}
