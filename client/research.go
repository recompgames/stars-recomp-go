package client

import (
	"math"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/turn"
)

// The fields that can be researched next, besides the six fields.
const (
	NextSameField   = 6
	NextLowestField = 7
)

const mostTechLevel = 26

// Research is the research dialog: what the player has chosen there so far.
type Research struct {
	c       *Client
	Field   uint8 // that is researched now
	Next    uint8
	Percent int
	Income  uint32 // resources of all planets in a year
	Budget  uint32 // what research gets of them
}

// OpenResearch starts with the choices that are in force.
func (c *Client) OpenResearch() *Research {
	me := c.Me()
	r := &Research{c: c, Field: me.ResearchNow(), Next: me.ResearchNext()}
	c.ownPlanets(func(p *engine.Planet) { r.Income += uint32(int32(c.Game.PlanetResources(p, c.Player))) })
	r.SetPercent(int(me.ResearchPercent))
	return r
}

func (c *Client) ownPlanets(do func(*engine.Planet)) {
	for n := range c.Game.Planets {
		if p := &c.Game.Planets[n]; p.Owner == c.Player {
			do(p)
		}
	}
}

// SetPercent chooses the share of the resources, and works out what research gets then. On a planet with a
// production queue that is also what the queue leaves.
func (r *Research) SetPercent(percent int) {
	me := r.c.Me()
	r.Percent, r.Budget = min(max(percent, 0), 100), 0
	old := me.ResearchPercent
	me.ResearchPercent = int8(r.Percent)
	r.c.ownPlanets(func(p *engine.Planet) { r.Budget += uint32(int32(turn.YearlyResearch(r.c.Game, p))) })
	me.ResearchPercent = old
}

// Accept logs the choices when they are new.
func (r *Research) Accept() error {
	me, fields := r.c.Me(), r.Next<<4|r.Field
	if me.ResearchFields == fields && int(me.ResearchPercent) == r.Percent {
		return nil
	}
	return r.c.Do(files.ResearchOrder{Percent: uint8(r.Percent), Fields: fields})
}

// spent is what went into the next level of a field already, in the prices of this game.
func (c *Client) spent(field int) uint32 {
	progress := c.Me().TechProgress[field]
	if c.Game.Header.Options()&engine.GameSlowTech != 0 {
		progress *= 2
	}
	return progress
}

// Needed is what the next level of the chosen field still costs; ok is false when there is none.
func (r *Research) Needed() (cost uint32, ok bool) {
	level := int(r.c.Me().TechLevels[r.Field])
	if level >= mostTechLevel {
		return 0, false
	}
	cost = r.c.Game.ResearchLevelCost(int(r.Field), level+1, r.c.Player) - r.c.spent(int(r.Field))
	return uint32(max(int32(cost), 0)), true
}

// ResearchYears is how long it takes to spend a cost; 0 is never. With generalized research half of the budget goes
// to the other fields.
func ResearchYears(budget, cost uint32, generalized bool) int32 {
	switch {
	case cost == 0:
		return 1
	case budget == 0:
		return 0
	}
	yearly := int32(budget)
	if generalized {
		yearly -= yearly >> 1
	}
	return int32(uint32(yearly)+cost-1) / yearly
}

// TimeLeft tells when the next level of the chosen field is reached.
func (r *Research) TimeLeft() string {
	const maxedOut, never, years = 825, 826, 827
	cost, ok := r.Needed()
	if !ok {
		return r.c.text(maxedOut)
	}
	n := ResearchYears(r.Budget, cost, r.c.Me().HasTrait(engine.LesserGeneralizedResearch))
	switch n {
	case 0:
		return r.c.text(never)
	case 1:
		return r.c.text(years, n, ' ')
	}
	return r.c.text(years, n, 's')
}

// ComingItem is a part or a hull that the player gets with so many more levels in the chosen field.
type ComingItem struct {
	Category uint16
	Item     uint8
	Levels   int
}

// Coming lists what research in the chosen field brings, the nearest first, up to a number of items.
func (r *Research) Coming(room int) (items []ComingItem) {
	const farAway = 9
	me := r.c.Me()
	old := me.ResearchFields
	me.ResearchFields = old&0xf0 | r.Field
	defer func() { me.ResearchFields = old }()
	for levels := 1; levels <= farAway; levels++ {
		most := levels
		if levels == farAway {
			most = mostTechLevel
		}
		for category := uint16(engine.PartsEngines); category != 0; category <<= 1 {
			for item := uint8(0); ; item++ {
				usable := r.c.Game.ItemUsable(category, item, r.c.Player)
				if usable == engine.UsableNoPart || category == engine.PartsTerraforming && firstOfAxis(item) && me.HasTrait(engine.LesserTotalTerraforming) {
					break
				}
				if needs := usable - 1; needs < levels || needs > most {
					continue
				}
				if len(items) == room {
					return items
				}
				items = append(items, ComingItem{category, item, levels})
			}
		}
	}
	return items
}

// firstOfAxis: with total terraforming nobody needs the terraforming for one axis, which begins with these items.
func firstOfAxis(item uint8) bool { return item == 8 || item == 12 || item == 16 }

// CostToReach is what the player still has to spend to reach six technology levels; ok is false when a level is
// above the highest.
func (c *Client) CostToReach(target gamedata.TechLevels) (total uint32, ok bool) {
	me := c.Me()
	old := me.TechLevels
	defer func() { me.TechLevels = old }()
	for _, level := range target {
		if level > mostTechLevel {
			return math.MaxUint32, false
		}
	}
	for field, level := range target {
		if level <= me.TechLevels[field] {
			continue
		}
		cost := -c.spent(field)
		for ; me.TechLevels[field] < level; me.TechLevels[field]++ { // each level makes the next ones dearer
			cost += c.Game.ResearchLevelCost(field, int(me.TechLevels[field])+1, c.Player)
		}
		if int32(cost) > 0 {
			total += cost
		}
	}
	return total, true
}

// Browser is the technology browser: it goes through all parts and hulls.
type Browser struct {
	c          *Client
	Category   uint16
	Item       uint8
	Empty      bool // there is nothing of this kind to show
	Kind       int  // the line of the list of kinds; 0 is all
	OnlyUsable bool
}

// OpenBrowser starts with the first armor.
func (c *Client) OpenBrowser() *Browser { return &Browser{c: c, Category: engine.PartsArmor} }

// Continue goes on with another turn of a game.
func (b *Browser) Continue(c *Client) { b.c = c }

func (b *Browser) usable() int { return b.c.Game.ItemUsable(b.Category, b.Item, b.c.Player) }

func (b *Browser) kinds() []uint16 { return b.c.Game.Data.Rules.BrowserCategories }

// ChooseKind shows the first item of a kind, or the first that the player can use.
func (b *Browser) ChooseKind(line int) {
	b.Kind, b.Category, b.Item = line, b.kinds()[max(line, 1)-1], 0
	for {
		usable := b.usable()
		b.Empty = usable == engine.UsableNoPart
		if b.Empty || usable == engine.UsableNow || !b.OnlyUsable {
			return
		}
		b.Item++
	}
}

// notFound tells whether the item is one of the mystery trader's that the player does not have.
func (b *Browser) notFound() bool {
	const traderParts = 12
	for bit := range traderParts {
		if p := engine.LootPart(bit); p.Category == b.Category && p.Item == b.Item {
			return b.c.Me().SpecialParts>>bit&1 == 0
		}
	}
	return false
}

// Step goes to the next or the previous item that may be shown, of one kind or of all.
func (b *Browser) Step(forward bool) {
	const mostTries, farBack = 350, 100 // an item above that: it went back over the first one
	kinds, firstItem, all := b.kinds(), b.Item, b.Kind == 0
	firstKind := slices.Index(kinds, b.Category)
	kind, usable, step := firstKind, engine.UsableNoPart, true
	for tries := 0; ; tries++ {
		if step {
			if forward {
				b.Item++
			} else {
				b.Item--
			}
			if b.Item == firstItem && !all {
				break
			}
		}
		if tries > mostTries {
			b.Empty = true
			return
		}
		usable, step = b.usable(), true
		if usable != engine.UsableNoPart {
			b.Empty = false
			if usable == engine.UsableNow || !b.OnlyUsable && (usable != engine.UsableNever || !b.notFound()) {
				break
			}
			continue
		}
		switch {
		case !all && b.Item == 0:
			b.Empty = true
			return
		case forward:
			if all {
				kind = (kind + 1) % len(kinds)
				b.Category = kinds[kind]
			}
			b.Item, step = 0, false
		case all && b.Item > farBack:
			kind = (kind + len(kinds) - 1) % len(kinds)
			b.Category = kinds[kind]
			b.Item, step = farBack, false
		}
	}
	if b.Item == firstItem && kind == firstKind && b.OnlyUsable && b.usable() != engine.UsableNow {
		b.Empty = true
	}
}
