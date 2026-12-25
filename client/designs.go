package client

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// Texts that the ship designer shows when it refuses something.
const (
	msgNoEngine   = 240
	msgCannotHull = 1283
)

// foreignHull is a bit of ShipDesign.Flags: a design that the player got from another race and cannot build as it is.
const foreignHull = 128

// Refusal is an error that the original tells the player with a text of its own.
type Refusal int

func (r Refusal) Error() string { return fmt.Sprintf("client: refused with text %d", int(r)) }

var errNoRoom = errors.New("client: there is no free design")

// DesignPlace names a design: the owner, and its place among the ships or the starbases of that player.
type DesignPlace struct {
	Player    uint16
	Starbases bool
	Slot      int
}

// Number is what production queues and orders call the design.
func (p DesignPlace) Number() uint16 {
	if p.Starbases {
		return uint16(engine.StarbaseDesignBase + p.Slot)
	}
	return uint16(p.Slot)
}

func (c *Client) designsOf(player uint16, starbases bool) []engine.ShipDesign {
	if starbases {
		return c.Game.StarbaseDesigns[player][:]
	}
	return c.Game.ShipDesigns[player][:]
}

// Design gives the design at a place.
func (c *Client) Design(p DesignPlace) *engine.ShipDesign {
	return &c.designsOf(p.Player, p.Starbases)[p.Slot]
}

func (c *Client) usedDesigns(player uint16, starbases bool) (places []DesignPlace) {
	designs := c.designsOf(player, starbases)
	for n := range designs {
		if !designs[n].IsFree() {
			places = append(places, DesignPlace{player, starbases, n})
		}
	}
	return places
}

// OwnDesigns lists the designs of the player.
func (c *Client) OwnDesigns(starbases bool) []DesignPlace { return c.usedDesigns(c.Player, starbases) }

// ForeignDesigns lists what is known of the designs of the others.
func (c *Client) ForeignDesigns(starbases bool) (places []DesignPlace) {
	for player := range c.Game.Header.PlayerCount {
		if uint16(player) != c.Player {
			places = append(places, c.usedDesigns(uint16(player), starbases)...)
		}
	}
	return places
}

// hullItem is the category and the item of a hull, as a part.
func hullItem(hull uint16) (category uint16, item uint8) {
	if hull >= engine.FirstStarbaseHull {
		return engine.PartsStarbaseHulls, uint8(hull - engine.FirstStarbaseHull)
	}
	return engine.PartsShipHulls, uint8(hull)
}

func (c *Client) canBuildHull(hull uint16) bool {
	category, item := hullItem(hull)
	return c.Game.ItemUsable(category, item, c.Player) == engine.UsableNow
}

// UsableHulls lists the hulls that the player can build.
func (c *Client) UsableHulls(starbases bool) (hulls []uint16) {
	first, count := uint16(0), len(c.Game.Data.Hulls.Ships)
	if starbases {
		first, count = engine.FirstStarbaseHull, len(c.Game.Data.Hulls.Starbases)
	}
	for n := range count {
		if hull := first + uint16(n); c.canBuildHull(hull) {
			hulls = append(hulls, hull)
		}
	}
	return hulls
}

// BareHull is a design of the player with nothing in its slots.
func (c *Client) BareHull(number uint16) engine.ShipDesign {
	hull := c.Game.Hull(number)
	d := engine.ShipDesign{
		Hull: number, Picture: hull.Picture, DockCapacity: hull.Hold, SlotCount: uint8(len(hull.Slots)), Version: engine.InfoLevelEverything,
	}
	copy(d.Name[:], Bytes(hull.Name))
	c.Game.RecomputeDesignStats(&d, c.Player)
	return d
}

func (c *Client) freeDesign(starbases bool) int {
	return slices.IndexFunc(c.designsOf(c.Player, starbases), func(d engine.ShipDesign) bool { return d.IsFree() })
}

// HasFreeDesign tells whether the player can have one more design.
func (c *Client) HasFreeDesign(starbases bool) bool { return c.freeDesign(starbases) >= 0 }

// QueuedShips counts the ships or starbases of an own design that are in production, and tells whether work on one of them has begun.
func (c *Client) QueuedShips(design uint16) (count uint16, begun bool) {
	for n := range c.Game.Planets {
		p := &c.Game.Planets[n]
		if p.Owner != c.Player {
			continue
		}
		for _, e := range p.Queue {
			if e.Class() == engine.ProdClassShip && e.Item() == design {
				count += e.Quantity()
				begun = begun || e.Percent() != 0
			}
		}
	}
	return count, begun
}

// fixedDesign tells whether a design is the first starbase of a race with alternate reality, which lives in it: it stays as it is.
func (c *Client) fixedDesign(p DesignPlace) bool {
	return p.Starbases && c.Me().PrimaryTrait() == engine.TraitAlternateReality && p == c.OwnDesigns(true)[0]
}

// CanEditDesign tells whether a design of the player can still be changed: nothing of it was built or begun.
func (c *Client) CanEditDesign(p DesignPlace) bool {
	_, begun := c.QueuedShips(p.Number())
	return c.Design(p).TotalRemaining == 0 && !begun && !c.fixedDesign(p)
}

// CanDeleteDesign tells whether the button to delete a design of the player can be used.
func (c *Client) CanDeleteDesign(p DesignPlace) bool {
	living := p.Starbases && c.Me().PrimaryTrait() == engine.TraitAlternateReality
	return !living || !c.fixedDesign(p) && c.Design(p).TotalRemaining == 0
}

// DeleteQuestion asks whether a design is really to be deleted although there are ships of it, or it is empty.
func (c *Client) DeleteQuestion(p DesignPlace) string {
	const aboutShips, aboutStarbases, partlyBuilt = 613, 616, 727
	d := c.Design(p)
	name, begunText := Text(d.Name[:]), ""
	queued, begun := c.QueuedShips(p.Number())
	if begun {
		begunText = c.text(partlyBuilt)
	}
	text := aboutShips
	if p.Starbases {
		text = aboutStarbases
	}
	s := func(n uint32) string { return plural("", int(n)) }
	switch left := d.TotalRemaining; {
	case left != 0 && queued != 0:
		return c.text(text, int16(left), name, s(left), int16(queued), begunText)
	case queued != 0:
		return c.text(text+1, int16(queued), name, s(uint32(queued)), begunText)
	case left != 0:
		return c.text(text+2, int16(left), name, s(left))
	}
	return ""
}

func (c *Client) dropDesign(p DesignPlace) error {
	return c.Do(files.DesignOrder{Player: uint8(c.Player), Number: uint8(p.Number()), Delete: true})
}

// DeleteDesign deletes a design of the player with all its ships.
func (c *Client) DeleteDesign(p DesignPlace) error {
	planet := c.Fleet.PlanetID
	err := c.dropDesign(p)
	d := c.Design(p)
	d.TotalBuilt, d.TotalRemaining = 0, 0
	switch {
	case !c.HasFleet() || c.Game.FleetByID(c.ID) != nil:
		c.reselect()
	case c.ownPlanet(planet):
		c.Show(engine.ObjectPlanet, planet)
	default:
		c.nothingSelected()
		c.ShowHome()
	}
	return err
}

func (c *Client) ownPlanet(id uint16) bool {
	p := c.Game.PlanetByID(id)
	return p != nil && p.Owner == c.Player
}

// Record gives what the tables have in common about a part or a hull.
func (c *Client) Record(category uint16, item uint8) *gamedata.Common {
	switch category {
	case engine.PartsShipHulls:
		return &c.Game.Data.Hulls.Ships[item].Common
	case engine.PartsStarbaseHulls:
		return &c.Game.Data.Hulls.Starbases[item].Common
	}
	return &c.Game.Part(category, item).Common
}

// PartsFor lists the parts of some categories that the player can build into a ship or a starbase.
func (c *Client) PartsFor(categories uint16, starbases bool) (parts []engine.DesignSlot) {
	const tachyonDetector, antiMatterGenerator = 15, 16 // electrical parts for ships only
	for category := uint16(1); category != 0; category <<= 1 {
		if categories&category == 0 {
			continue
		}
		for item := uint8(0); ; item++ {
			usable := c.Game.ItemUsable(category, item, c.Player)
			if usable == engine.UsableNoPart {
				break
			}
			if usable != engine.UsableNow || starbases && category == engine.PartsElectrical && (item == tachyonDetector || item == antiMatterGenerator) {
				continue
			}
			parts = append(parts, engine.DesignSlot{Category: category, Item: item, Count: 1})
		}
	}
	return parts
}

// NameOfCopy is the name of a copied design or battle plan: " (2)" is added, or the digit at the end goes up; 0 follows 9.
func NameOfCopy(name string) string {
	const longest = 27
	if n := len(Bytes(name)); n > longest {
		return name
	}
	head, isNumbered := strings.CutSuffix(name, ")")
	if n := len(head); isNumbered && n >= 2 && head[n-1] >= '0' && head[n-1] <= '9' && head[n-2] == '(' {
		digit := head[n-1] + 1
		if digit > '9' {
			digit = '0'
		}
		return head[:n-1] + string(rune(digit)) + ")"
	}
	return name + " (2)"
}

// SetText puts a text into a field of the game.
func SetText(to *engine.Text32, s string) {
	*to = engine.Text32{}
	copy(to[:len(to)-1], Bytes(s))
}

// Designer is a design of the player that is being edited.
type Designer struct {
	engine.ShipDesign
	Place DesignPlace
	c     *Client
	isNew bool
}

// EditDesign opens a design of the player for changes. Check CanEditDesign first.
func (c *Client) EditDesign(p DesignPlace) *Designer {
	return &Designer{ShipDesign: *c.Design(p), Place: p, c: c}
}

// CopyHull makes a new design from a hull.
func (c *Client) CopyHull(hull uint16) (*Designer, error) {
	return c.newDesign(c.BareHull(hull), hull >= engine.FirstStarbaseHull)
}

// CopyDesign makes a new design from one of the player or of another. short cuts a name to what the lists can show.
func (c *Client) CopyDesign(from DesignPlace, short func(string) string) (*Designer, error) {
	d := *c.Design(from)
	own := from.Player == c.Player && d.Flags&foreignHull == 0
	if own {
		SetText(&d.Name, short(NameOfCopy(Text(d.Name[:]))))
	} else {
		if !c.canBuildHull(d.Hull) {
			return nil, Refusal(msgCannotHull)
		}
		d.Flags &^= foreignHull
		for n := range d.Slots[:d.SlotCount] {
			if s := &d.Slots[n]; s.Count != 0 && c.Game.ItemUsable(s.Category, s.Item, c.Player) != engine.UsableNow {
				s.Count = 0
			}
		}
	}
	return c.newDesign(d, from.Starbases)
}

// newDesign puts a design into a free place. The original logs it at once, and again when the player accepts it.
func (c *Client) newDesign(d engine.ShipDesign, starbases bool) (*Designer, error) {
	place := DesignPlace{c.Player, starbases, c.freeDesign(starbases)}
	if place.Slot < 0 {
		return nil, errNoRoom
	}
	d.TotalBuilt, d.TotalRemaining, d.TurnDesigned = 0, 0, c.Game.Header.Turn
	d.Flags = d.Flags&^engine.DesignNumberMask | uint8(place.Number()<<engine.DesignNumberShift)
	if err := c.storeDesign(place, d); err != nil {
		return nil, err
	}
	e := c.EditDesign(place)
	e.isNew = true
	return e, nil
}

func (c *Client) storeDesign(p DesignPlace, d engine.ShipDesign) error {
	c.Game.RecomputeDesignStats(&d, c.Player)
	return c.Do(files.DesignOrder{Player: uint8(c.Player), Number: uint8(p.Number()), Design: d})
}

// Accept keeps the design under a name. A ship without engines is refused.
func (d *Designer) Accept(name string) error {
	if !d.Place.Starbases && d.Slots[0].Count == 0 {
		return Refusal(msgNoEngine)
	}
	SetText(&d.Name, name)
	d.TotalBuilt, d.TotalRemaining = 0, 0
	return d.c.storeDesign(d.Place, d.ShipDesign)
}

// Cancel forgets the changes. A new design is gone then.
func (d *Designer) Cancel() error {
	if !d.isNew {
		return nil
	}
	return d.c.dropDesign(d.Place)
}

// NextPicture shows another one of the four pictures of the hull.
func (d *Designer) NextPicture(by int) {
	const variants = 3
	d.Picture = d.Picture&^variants | uint16(int(d.Picture)+by)&variants
}

// FromList as a slot stands for the list of parts.
const FromList = -1

const wholeStack = 100 // more than any slot takes

// DropCount is how many parts are dropped at once: one, four with Shift, all with Ctrl.
func (d *Designer) DropCount(from int, shift, ctrl bool) uint8 {
	const some = 4
	switch {
	case ctrl && from == FromList:
		return wholeStack
	case ctrl:
		return d.Slots[from].Count
	case shift && from == FromList:
		return some
	case shift:
		return min(d.Slots[from].Count, some)
	}
	return 1
}

// Fits tells whether a part from the list or from another slot can be dropped into a slot: it is made for the part
// and empty, or has the same parts and room for more.
func (d *Designer) Fits(part engine.DesignSlot, slot int) bool {
	room, now := d.room(slot), d.Slots[slot]
	switch {
	case room.Max <= now.Count:
		return false
	case now.Count == 0:
		return room.Categories&part.Category != 0
	}
	return now.Category == part.Category && now.Item == part.Item
}

func (d *Designer) room(slot int) gamedata.HullSlot { return d.c.Game.Hull(d.Hull).Slots[slot] }

// Put drops parts into a slot in which they fit; as many as there is room for leave the slot they came from.
// Engines always go all together.
func (d *Designer) Put(part engine.DesignSlot, from, slot int) {
	room, before := d.room(slot), d.Slots[slot].Count
	if room.Categories&engine.PartsEngines != 0 {
		part.Count = wholeStack
	}
	part.Count = uint8(min(uint16(before)+uint16(part.Count), uint16(room.Max)))
	if from != FromList {
		d.Slots[from].Count -= part.Count - before
	}
	d.Slots[slot] = part
	d.c.Game.RecomputeDesignStats(&d.ShipDesign, d.c.Player)
}

// TakeOut removes parts from a slot.
func (d *Designer) TakeOut(slot int, count uint8) {
	s := &d.Slots[slot]
	if s.Category&engine.PartsEngines != 0 {
		count = wholeStack
	}
	s.Count -= min(s.Count, count)
	d.c.Game.RecomputeDesignStats(&d.ShipDesign, d.c.Player)
}

// WhyNot gives the text why the hull can never have a part, or 0.
func (d *Designer) WhyNot(part engine.DesignSlot) int {
	const (
		miniColonizer, colonizer                             = 14, 15
		armedHulls                                           = 960 // bits of Hull.Traits
		onlyMiniColonizer, onlyColonizer, onlyPeaceful       = 264, 265, 386
		settlersDelight, orbitalConstruction, transportCloak = 0, 1, 0
	)
	switch {
	case part.Category == engine.PartsEngines && part.Item == settlersDelight && d.Hull != miniColonizer:
		return onlyMiniColonizer
	case part.Category == engine.PartsMechanical && part.Item == orbitalConstruction && d.Hull != colonizer:
		return onlyColonizer
	case part.Category == engine.PartsElectrical && part.Item == transportCloak && d.c.Game.Hull(d.Hull).Traits&armedHulls != 0:
		return onlyPeaceful
	}
	return 0
}

// ShownCost is what one ship or starbase of a design costs the player.
func (c *Client) ShownCost(d *engine.ShipDesign) engine.Cost {
	if d.Hull >= engine.FirstStarbaseHull {
		return c.Game.StarbaseCost(d, nil, c.Player)
	}
	return d.Cost()
}

// BattleMoves is how far a design moves in a round of a battle, as the designer writes it.
func (c *Client) BattleMoves(d *engine.ShipDesign) string {
	if d.Hull >= engine.FirstStarbaseHull || d.Slots[0].Count == 0 {
		return "--"
	}
	speeds := [...]string{"½", "¾", "1", "1¼", "1½", "1¾", "2", "2¼", "2½"}
	return speeds[c.Game.BattleSpeed(d, 0, 0)]
}

// SlotNeeds describes what an empty slot takes.
func (c *Client) SlotNeeds(room gamedata.HullSlot) string {
	const needs, upTo, one, or = 744, 745, 746, 747
	text := upTo
	if room.Categories&engine.PartsEngines != 0 {
		text = needs
	}
	many, count := room.Max != 1, c.text(one)
	if many {
		count = fmt.Sprintf("%d ", room.Max)
	}
	var b strings.Builder
	b.WriteString(c.text(text) + count)
	kinds, left := c.Game.Data.Rules.DesignerLines, room.Categories
	for n, categories := range kinds.SlotKindCategories {
		if categories&left != categories {
			continue
		}
		left &^= categories
		name := c.text(int(kinds.SlotKindTexts[n]))
		if !many {
			name = singular(name)
		}
		b.WriteString(name)
		switch {
		case left&(left-1) != 0:
			b.WriteString(", ")
		case left != 0:
			b.WriteString(c.text(or))
		}
	}
	return b.String()
}

func singular(name string) string {
	if s, ok := strings.CutSuffix(name, "oes"); ok {
		return s + "o"
	}
	return strings.TrimSuffix(name, "s")
}
