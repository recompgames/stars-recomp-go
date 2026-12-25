package engine

import "github.com/recompgames/stars-recomp-go/gamedata"

// SetAttr stores a race attribute, kept inside its limits.
func (p *Player) SetAttr(attr int, value int16, data *gamedata.Data) {
	value = max(value, int16(data.Rules.RaceAttributeLowest[attr]))
	p.Attrs[attr] = int8(min(value, int16(data.Rules.RaceAttributeHighest[attr])))
}

// SetTrait gives a race a lesser trait, or takes it away.
func (p *Player) SetTrait(n uint, on bool) {
	p.TraitBits &^= 1 << n
	if on {
		p.TraitBits |= 1 << n
	}
}

// LivesInStarbases says whether the race is one of alternate reality.
func (p *Player) LivesInStarbases() bool { return p.PrimaryTrait() == TraitAlternateReality }

// GrowthPercent is the growth of the population in percent per year.
func (p *Player) GrowthPercent() int16 {
	if p.PrimaryTrait() == TraitHyperExpansion {
		return 2 * int16(p.GrowthRate)
	}
	return int16(p.GrowthRate)
}

// RaceValid says whether the race has no negative advantage points.
func RaceValid(p *Player, data *gamedata.Data) bool { return RacePoints(p, data) >= 0 }

// RepairRace brings a race back inside the rules. It returns true when the race of a person had negative
// points and was made worse; the player is then told so (message 279).
func RepairRace(p *Player, data *gamedata.Data) bool {
	const (
		normalResearch  = 15
		highestGrowth   = 20
		fewestResources = 25
	)
	for n, value := range p.Attrs {
		p.SetAttr(n, int16(value), data)
	}
	if p.ResearchPercent < 0 || p.ResearchPercent > 100 {
		p.ResearchPercent = normalResearch
	}
	if p.GrowthRate < 0 { // 0 stays
		p.GrowthRate = 1
	}
	p.GrowthRate = min(p.GrowthRate, highestGrowth)
	if RaceValid(p, data) || p.IsComputer() {
		return false
	}
	for p.GrowthRate > 1 {
		p.GrowthRate--
		if RaceValid(p, data) {
			return true
		}
	}
	for field := range TechFields {
		p.Attrs[RaceAttrResearchCosts+field] = 0
		if RaceValid(p, data) {
			return true
		}
	}
	for p.Attrs[RaceAttrColonistsPerResource] < fewestResources {
		p.Attrs[RaceAttrColonistsPerResource]++
		if RaceValid(p, data) {
			return true
		}
	}
	return true
}
