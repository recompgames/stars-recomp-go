package turn

import (
	"math/bits"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// What a player wants to research next, if it is no field.
const (
	fieldSame   = 6 // go on in the field
	fieldLowest = 7 // change to the field with the lowest level
)

// research is the research of one player.
type research struct {
	*year
	player     uint16
	p          *engine.Player
	now, next  uint8
	general    bool // generalized research
	shared     bool // and the income is shared out already
	incomeLeft bool // the income of the year goes to the field that is researched now
	again      bool // another round over the fields is needed
	spent      *[engine.TechFields]int32
}

// doResearch: every player spends the research points, reaches new levels and hears what can be built with
// them; without income only the points that the fields have already. With income the Super Stealth races steal
// research at the end, and then all fields are looked at again. When a field is closed the points of the year
// that went into it are lost.
func (y *year) doResearch(withIncome bool) {
	var spent [engine.TechFields]int32 // what each field got from all players in this year
	left := int32(0)
	for player := range y.Header.PlayerCount {
		p := &y.Players[player]
		r := &research{
			year: y, player: player, p: p, now: p.ResearchNow(), next: p.ResearchNext(),
			general: p.HasTrait(engine.LesserGeneralizedResearch), incomeLeft: withIncome, spent: &spent,
		}
		if !p.IsOut() {
			left++
		}
		for r.again = true; r.again; {
			r.again = false
			for field := range uint8(engine.TechFields) {
				r.researchField(field)
			}
		}
	}
	if withIncome && left > 1 && y.stealResearch(&spent, left) {
		y.doResearch(false)
	}
}

// slowTech: everything costs twice as much. The points are counted twice and halved again to keep them.
func (y *year) slowTech() bool { return y.Header.Options()&engine.GameSlowTech != 0 }

func (y *year) toKeep(points int32) uint32 {
	if y.slowTech() {
		points = (points + 1) >> 1
	}
	return uint32(points)
}

func lowestField(p *engine.Player) uint8 {
	lowest := 0
	for field, level := range p.TechLevels {
		if level < p.TechLevels[lowest] {
			lowest = field
		}
	}
	return uint8(lowest)
}

// takeIncome gives the income of the year for the field that is researched now. Generalized research gives half
// of it to the field and 15 percent to each of the others.
func (r *research) takeIncome() int32 {
	income := int32(r.p.ResearchLastYear)
	if !r.general {
		r.spent[r.now] += income
		return income
	}
	r.again, r.shared = true, true
	half := (income + 1) / 2
	r.spent[r.now] += half
	for field := range r.spent {
		if field == int(r.now) {
			continue
		}
		part := (income*3 + 19) / 20
		if r.slowTech() {
			r.p.TechProgress[field] += uint32(part / 2)
		} else {
			r.p.TechProgress[field] += uint32(part)
		}
		r.spent[field] += part
	}
	return half
}

// researchField spends the points of a field on its next levels.
func (r *research) researchField(field uint8) {
	points := int32(r.p.TechProgress[field])
	if r.slowTech() {
		points += points
	}
	if field == r.now && r.incomeLeft && !r.shared {
		points += r.takeIncome()
	}
	changes := false
	for r.p.TechLevels[field] < engine.TechLevelMax {
		cost := int32(r.ResearchLevelCost(int(field), int(r.p.TechLevels[field])+1, r.player))
		if cost > points {
			r.p.TechProgress[field] = r.toKeep(points)
			return
		}
		points -= cost
		if r.reachLevel(field) {
			changes = true
		}
		if (r.incomeLeft || changes || r.next == fieldLowest) && r.next != fieldSame && r.now == field {
			r.changeField(field, points)
			return
		}
	}
}

// reachLevel tells whether the level was reached in the field that is researched now and another one is wanted.
func (r *research) reachLevel(field uint8) bool {
	r.p.TechLevels[field]++
	level, shown := r.p.TechLevels[field], r.now
	if level == engine.TechLevelMax && r.next == fieldSame {
		r.next = fieldLowest
	}
	changes := r.now == field && r.next != fieldSame
	if changes {
		if shown = r.next; shown == fieldLowest {
			shown = lowestField(r.p)
		}
	}
	message := uint16(80)
	if r.general {
		message = 310
	}
	r.send(r.player, message, aboutTheTech, uint16(level), uint16(field), uint16(shown))
	r.reportNewItems(field)
	return changes
}

// changeField: the player goes on in another field and takes the points that are left there.
func (r *research) changeField(old uint8, points int32) {
	if r.next == fieldLowest {
		r.now = lowestField(r.p)
		r.p.ResearchFields = r.p.ResearchFields&^15 | r.now
	} else {
		r.now, r.next = r.next, fieldSame
		r.p.ResearchFields = fieldSame<<4 | r.now
	}
	r.p.TechProgress[old] = 0
	r.p.TechProgress[r.now] += r.toKeep(points)
	r.incomeLeft, r.again = false, true
}

// reportNewItems tells of the items that need exactly the new level of this field and can be used now.
func (r *research) reportNewItems(field uint8) {
	for number := range 16 {
		category := uint16(1) << number
		for item := uint8(0); ; item++ {
			usable := r.ItemUsable(category, item, r.player)
			if usable == engine.UsableNoPart {
				break
			}
			if usable == engine.UsableNow && r.techNeeded(category, item)[field] == r.p.TechLevels[field] {
				r.reportItem(field, category, uint16(item))
			}
		}
	}
}

func (y *year) techNeeded(category uint16, item uint8) gamedata.TechLevels {
	switch category {
	case engine.PartsShipHulls:
		return y.Hull(uint16(item)).Tech
	case engine.PartsStarbaseHulls:
		return y.Hull(uint16(item) + engine.FirstStarbaseHull).Tech
	}
	return y.Part(category, item).Tech
}

func (r *research) reportItem(field uint8, category, item uint16) {
	const newItem, newShipHull, newStarbaseHull, newDefense, newScanner = 95, 120, 208, 325, 343
	message := uint16(newItem)
	subject := aboutPart | uint16(bits.TrailingZeros16(category))<<8 | item
	switch {
	case category == engine.PartsShipHulls:
		message, subject = newShipHull, aboutTheDesigns
	case category == engine.PartsStarbaseHulls:
		message, subject = newStarbaseHull, aboutTheDesigns
	case category == engine.PartsTerraforming && r.p.HasTrait(engine.LesserTotalTerraforming):
		// the first step of each axis is no news for a race that can change all of them together
		if item == 8 || item == 12 || item == 16 {
			return
		}
	case category == engine.PartsPlanetary && item >= 9 && item <= 13:
		message = newDefense
	case category == engine.PartsPlanetary && item <= 8:
		message = newScanner
	}
	r.send(r.player, message, subject, uint16(field), category, item)
}

// stealResearch: the Super Stealth races get in each field half of what a player spent on the average. The
// result tells whether anybody got something.
func (y *year) stealResearch(spent *[engine.TechFields]int32, playersLeft int32) (any bool) {
	const stolenMessage = 345
	for player := range y.Header.PlayerCount {
		p := &y.Players[player]
		if p.PrimaryTrait() != engine.TraitSuperStealth {
			continue
		}
		for field, points := range spent {
			stolen := points / playersLeft / 2
			if stolen <= 1 {
				continue
			}
			any = true
			y.send(player, stolenMessage, aboutTheTech, uint16(field), uint16(stolen))
			p.TechProgress[field] += y.toKeep(stolen)
		}
	}
	return any
}
