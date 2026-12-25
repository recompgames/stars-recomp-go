package client

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/turn"
)

const (
	MostQueued     = 40   // entries in a production queue
	MostOfAnItem   = 1020 // in one entry
	MostTemplate   = 12   // items in a production template
	noLimit        = 1023 // the quantity of an available item that never runs out
	planetGenesis  = 14   // of the planetary parts
	automaticItems = engine.ProdFactory
)

// Production is a production queue that is being edited (the original's dialog, production_open_queue).
type Production struct {
	c      *Client
	Planet *engine.Planet // a copy, with the edited queue
	// Line is the selected line of the queue: 0 is the top of the queue, before the first entry; -1 is none.
	Line    int
	offered []engine.ProdItem
}

// Automatic tells whether an entry is one of the automatic items.
func Automatic(e engine.ProdItem) bool {
	return e.Class() == engine.ProdClassPlanet && e.Item() < automaticItems
}
func autoAlchemy(e engine.ProdItem) bool {
	return e.Class() == engine.ProdClassPlanet && e.Item() == engine.ProdAutoAlchemy
}
func sameItem(a, b engine.ProdItem) bool { return a.Class() == b.Class() && a.Item() == b.Item() }

// useless tells whether the race of the player has no use for an automatic item.
func (c *Client) useless(item uint16) bool {
	switch c.Me().PrimaryTrait() {
	case engine.TraitAlternateReality:
		return item <= engine.ProdAutoDefenses
	case engine.TraitClaimAdjuster:
		return item == engine.ProdAutoMinTerraform || item == engine.ProdAutoMaxTerraform
	}
	return false
}

// EditProduction opens the queue of a planet of the player.
func (c *Client) EditProduction(planet uint16) *Production {
	p := &Production{c: c, Planet: c.CopyPlanet(planet)}
	p.offer()
	p.takeQueue()
	for n, e := range p.Planet.Queue {
		if !Automatic(e) {
			p.Line = n + 1
		}
	}
	return p
}

// offer lists what the planet can build.
func (p *Production) offer() {
	g, me, planet := p.c.Game, p.c.Player, p.Planet
	add := func(class, item uint16, quantity int16) {
		if quantity > 0 {
			p.offered = append(p.offered, engine.PackProdItem(item, uint16(quantity), class))
		}
	}
	if planet.HasStarbase() {
		dock := g.Hull(g.StarbaseDesigns[me][planet.StarbaseSlot()].Hull).Hold
		for n := range g.ShipDesigns[me] {
			if d := &g.ShipDesigns[me][n]; dock != 0 && usableDesign(d) && dock >= d.Mass {
				add(engine.ProdClassShip, uint16(n), noLimit)
			}
		}
	}
	for n := range g.StarbaseDesigns[me] {
		if usableDesign(&g.StarbaseDesigns[me][n]) && !(planet.HasStarbase() && int(planet.StarbaseSlot()) == n) {
			add(engine.ProdClassShip, uint16(engine.StarbaseDesignBase+n), 1)
		}
	}
	const ground = engine.ProdClassPlanet
	if g.ItemUsable(engine.PartsPlanetary, planetGenesis, me) == engine.UsableNow {
		add(ground, engine.ProdGenesisDevice, 1)
	}
	if warp, _ := g.MassDriverWarp(planet); warp > 0 {
		for item := uint16(engine.ProdPacketIronium); item <= engine.ProdPacketMixed; item++ {
			add(ground, item, noLimit)
		}
	}
	add(ground, engine.ProdFactory, min(g.FullFactories(planet, me)-int16(planet.Factories()), MostOfAnItem))
	add(ground, engine.ProdMine, min(g.FullMines(planet, me)-int16(planet.Mines()), MostOfAnItem))
	add(ground, engine.ProdDefense, g.FullDefenses(planet, me)-int16(planet.Defenses()))
	add(ground, engine.ProdAlchemy, noLimit)
	if planet.Scanner() == engine.PlanetNoScanner && p.c.Me().PrimaryTrait() != engine.TraitAlternateReality {
		add(ground, engine.ProdScannerBest, 1)
	}
	add(ground, engine.ProdTerraform, g.TerraformStepsLeft(planet, me))
	for item := range uint16(automaticItems) {
		if !p.c.useless(item) {
			add(ground, item, noLimit)
		}
	}
}

func usableDesign(d *engine.ShipDesign) bool {
	const foreignHull = 128
	return d.Flags&(engine.DesignFree|foreignHull) == 0
}

func (p *Production) find(e engine.ProdItem) int {
	return slices.IndexFunc(p.offered, func(o engine.ProdItem) bool { return sameItem(o, e) })
}

// change lets more or, with a negative number, less of an offered item be added.
func (p *Production) change(n int, by int) {
	if n >= 0 && p.offered[n].Quantity() != noLimit {
		p.offered[n] = p.offered[n].WithQuantity(uint16(int(p.offered[n].Quantity()) + by))
	}
}

// takeQueue takes what is in the queue off what is offered. What cannot be built any more becomes no alchemy.
func (p *Production) takeQueue() {
	for k := range p.Planet.Queue {
		e := &p.Planet.Queue[k]
		n := p.find(*e)
		if n < 0 {
			*e = engine.PackProdItem(engine.ProdAlchemy, 0, engine.ProdClassPlanet).WithPercent(e.Percent())
			continue
		}
		*e = e.WithQuantity(min(e.Quantity(), p.offered[n].Quantity()))
		p.change(n, -int(e.Quantity()))
	}
}

// Available lists what can still be added.
func (p *Production) Available() []engine.ProdItem {
	return slices.DeleteFunc(slices.Clone(p.offered), func(e engine.ProdItem) bool { return e.Quantity() == 0 })
}

// Add puts some of an item behind the selected entry, or into that entry or the next one when it is the same item. It
// answers false when the queue is full.
func (p *Production) Add(item engine.ProdItem, amount uint16) bool {
	queue, n := p.Planet.Queue, p.find(item)
	if n < 0 {
		return false
	}
	at := p.Line - 1
	if p.Line < 0 {
		at = max(len(queue)-1, 0)
	}
	same := func() bool { return at >= 0 && at < len(queue) && sameItem(queue[at], item) }
	merges := same()
	if !merges && at < len(queue) {
		at++
		merges = same()
	}
	// The original takes the items off what is offered before it finds the queue full, and they are lost (ui.md 8).
	if !merges && len(queue) >= MostQueued {
		return false
	}
	entry := p.offered[n].WithQuantity(min(amount, p.offered[n].Quantity()))
	p.change(n, -int(entry.Quantity()))
	if merges {
		sum := min(queue[at].Quantity()+entry.Quantity(), MostOfAnItem)
		if autoAlchemy(entry) {
			sum = min(sum, 1)
		}
		queue[at] = queue[at].WithQuantity(sum)
	} else {
		p.Planet.Queue = slices.Insert(queue, at, entry)
	}
	p.Line = at + 1
	return true
}

// Remove gives some of the selected entry back.
func (p *Production) Remove(amount uint16) {
	at := p.Line - 1
	if at < 0 {
		return
	}
	e := &p.Planet.Queue[at]
	if autoAlchemy(*e) {
		amount = MostOfAnItem
	}
	amount = min(amount, e.Quantity())
	p.change(p.find(*e), int(amount))
	*e = e.WithQuantity(e.Quantity() - amount)
	if e.Quantity() == 0 {
		p.Planet.Queue = slices.Delete(p.Planet.Queue, at, at+1)
		p.Line = min(p.Line, len(p.Planet.Queue))
	}
}

// Move lets the selected entry change places with the one above (-1) or below (1).
func (p *Production) Move(by int) {
	to := p.Line + by
	if p.Line < 1 || to < 1 || to > len(p.Planet.Queue) {
		return
	}
	q := p.Planet.Queue
	q[p.Line-1], q[to-1] = q[to-1], q[p.Line-1]
	p.Line = to
}

func (p *Production) giveBack() {
	for _, e := range p.Planet.Queue {
		p.change(p.find(e), int(e.Quantity()))
	}
	p.Line = 0
}

// Clear empties the queue.
func (p *Production) Clear() {
	p.giveBack()
	p.Planet.Queue = p.Planet.Queue[:0]
}

// Leftovers tells whether only what is left over goes to research, and SetLeftovers changes it.
func (p *Production) Leftovers() bool { return leftoversOnly(p.Planet) }

func (p *Production) SetLeftovers(on bool) {
	p.Planet.Installations2 &^= engine.PlanetLeftoverResearchOnly
	if on {
		p.Planet.Installations2 |= engine.PlanetLeftoverResearchOnly
	}
}

func leftoversOnly(p *engine.Planet) bool {
	return p.Installations2&engine.PlanetLeftoverResearchOnly != 0
}

// An item of a production template: the item, and from templateShift on its quantity.
const (
	templateItem  = 63
	templateShift = 6
)

// Load replaces the automatic entries of the queue by those of a template (load_preset).
// QUIRK: the other entries stay but can be added once more, because all of the queue was given back.
func (p *Production) Load(kind uint8, items []uint16) {
	p.giveBack()
	p.Planet.Queue = slices.DeleteFunc(p.Planet.Queue, Automatic)
	for _, v := range items {
		if item := v & templateItem; !p.c.useless(item) {
			p.Planet.Queue = append(p.Planet.Queue, engine.PackProdItem(item, v>>templateShift, engine.ProdClassPlanet))
		}
	}
	p.SetLeftovers(kind&1 != 0)
}

// Template is the kind and the items of a template made of the automatic entries of the queue.
func (p *Production) Template() (kind uint8, items []uint16) {
	for _, e := range p.Planet.Queue {
		if Automatic(e) && len(items) < MostTemplate {
			items = append(items, e.Quantity()<<templateShift|e.Item())
		}
	}
	if p.Leftovers() {
		kind = 1
	}
	return kind, items
}

// TemplateLine writes an item of a template.
func (c *Client) TemplateLine(v uint16) string {
	const nameAndQuantity = 1204
	name, quantity := c.text(firstItemName+int(v&templateItem)), v>>templateShift
	if quantity == 1 || v&templateItem == engine.ProdAutoAlchemy {
		return name
	}
	return c.text(nameAndQuantity, name, quantity)
}

// Accept takes the queue over into the planet.
func (p *Production) Accept() {
	if len(p.Planet.Queue) == 0 {
		p.Planet.Queue = nil
	}
	p.c.SetPlanet(p.Planet)
}

// ClearQueue empties the queue of the commanded planet.
func (c *Client) ClearQueue() {
	c.Planet.Queue = nil
	c.SetPlanet(&c.Planet)
}

const firstItemName = 126

// ItemName is the name of an entry of a production queue (production_item_name).
func (c *Client) ItemName(planet *engine.Planet, e engine.ProdItem) string {
	const bestScanner = 1292
	item := e.Item()
	if e.Class() == engine.ProdClassShip {
		if item < engine.StarbaseDesignBase {
			return Text(c.Game.ShipDesigns[c.Player][item].Name[:])
		}
		bases := &c.Game.StarbaseDesigns[c.Player]
		d := &bases[item-engine.StarbaseDesignBase]
		name := Text(d.Name[:])
		if !d.IsFree() && planet.HasStarbase() {
			switch cmp.Compare(d.Hull, bases[planet.StarbaseSlot()].Hull) {
			case -1:
				name += " (downgrade)"
			case 1:
				name += " (upgrade)"
			}
		}
		return name
	}
	switch {
	case item == engine.ProdScannerBest:
		return c.text(bestScanner)
	case item >= engine.ProdScannerFirst:
		return c.Game.Part(engine.PartsPlanetary, uint8(item-engine.ProdScannerFirst)).Name
	}
	return c.text(firstItemName + int(item))
}

// OfferedName is the name in the list of what can be added.
func (c *Client) OfferedName(planet *engine.Planet, e engine.ProdItem) string {
	if Automatic(e) {
		return c.ItemName(planet, e) + " (Auto Build)"
	}
	return c.ItemName(planet, e)
}

// When says, for the colour of a line, when an entry of a queue is ready.
type When int

const (
	Someday   When = iota // within a hundred years, or it is automatic
	NextYear              // all of it
	BegunNext             // the first piece next year
	Later                 // not within a hundred years
	NotNeeded
)

// QueueLine is a line of a production queue.
type QueueLine struct {
	Name, Number string
	When         When
	Automatic    bool
}

// QueueLine describes an entry of the queue of a planet (fill_production_list).
func (c *Client) QueueLine(planet *engine.Planet, n int) QueueLine {
	const asNeeded, upTo = 803, 1289
	e := planet.Queue[n]
	line := QueueLine{Name: c.ItemName(planet, e), Number: fmt.Sprint(e.Quantity()), Automatic: Automatic(e)}
	first, last := turn.Forecast(c.Game, planet, n)
	switch {
	case first == last && (first == 0 || first == -1):
		line.When = NotNeeded
	case first > 1 && first < turn.ForecastNever || first == turn.ForecastNever && line.Automatic:
	case first == 1 && last == 1:
		line.When = NextYear
	case first < turn.ForecastNever:
		line.When = BegunNext
	default:
		line.When = Later
	}
	if autoAlchemy(e) {
		line.Number = c.text(asNeeded)
		return line
	}
	if line.Automatic {
		line.Number = c.text(upTo) + line.Number
	}
	if e.Class() == engine.ProdClassPlanet && (e.Item() == engine.ProdAutoMinTerraform || e.Item() == engine.ProdAutoMaxTerraform || e.Item() == engine.ProdTerraform) {
		line.Number += "%"
	}
	return line
}

// ReadyText tells when an entry of the queue of a planet is ready (production_item_finish_turns).
func (c *Client) ReadyText(planet *engine.Planet, n int) string {
	const unknown, from, between, years, never, skipped, asNeeded = 590, 798, 799, 800, 801, 802, 803
	first, last := turn.Forecast(c.Game, planet, n)
	switch {
	case first == turn.ForecastNever && Automatic(planet.Queue[n]):
		return c.text(unknown)
	case first == turn.ForecastNever:
		return c.text(never)
	case last == turn.ForecastNever:
		return c.text(from, first)
	case last != first:
		return c.text(between, first, last)
	case first == 0:
		return c.text(skipped)
	case first == -1:
		return c.text(asNeeded)
	}
	return plural(c.text(years, first), int(first))
}

func plural(s string, n int) string {
	if n != 1 {
		s += "s"
	}
	return s
}

// KeptResources is what a planet of the player has a year for its production, and all that it has.
func (c *Client) KeptResources(p *engine.Planet) (kept, all int16) {
	const hundred = 100
	all = c.Game.PlanetResources(p, c.Player)
	kept = all
	if !leftoversOnly(p) {
		kept -= engine.MulDiv(all, int16(c.Me().ResearchPercent), hundred)
	}
	return kept, all
}
