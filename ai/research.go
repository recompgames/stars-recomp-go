package ai

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func (c *commander) logResearch() {
	c.add(files.ResearchOrder{Percent: uint8(c.player().ResearchPercent), Fields: c.player().ResearchFields})
}

// noGoal is the answer of chooseResearch when all goals are reached.
const noGoal = 926

// goals is the research list of a kind.
func (c *commander) goals(kind string) []gamedata.ResearchGoal { return c.Data.AI.ResearchGoals[kind] }

// renewStarbases makes the starbase designs that are due and shares out the freighters. It answers with the
// first slot of the newest family of stations. The original does it at the start of choose_research when that gets
// a place for the answer.
func (c *commander) renewStarbases() (stations int) {
	c.updateStarbaseDesigns()
	stations = c.newestStation()
	c.assignFreighters()
	return stations
}

// chooseResearch sets what the research points go to: the first goal that is not reached. When that is one level
// away, the field of the goal behind it comes next. Without a goal the lowest field gets the points, and with
// all fields at level 24 research stops.
func (c *commander) chooseResearch(goals []gamedata.ResearchGoal, percent int8) (goal int) {
	const topLevel = 24
	p := c.player()
	p.ResearchPercent = percent
	done, lowest := true, 0
	for field, level := range p.TechLevels {
		done = done && level >= topLevel
		if level < p.TechLevels[lowest] {
			lowest = field
		}
	}
	if done {
		p.ResearchPercent = 0
		c.logResearch()
	}
	for n, goal := range goals {
		level, wanted := p.TechLevels[goal.Field], int8(goal.Level)
		if level >= wanted {
			continue
		}
		p.ResearchFields = p.ResearchFields&0xf0 | goal.Field
		if n < len(goals)-1 && wanted-level == 1 {
			p.ResearchFields = goals[n+1].Field<<4 | goal.Field
		}
		c.logResearch()
		return n
	}
	if p.ResearchNow() != uint8(lowest) {
		p.ResearchFields = p.ResearchFields&0xf0 | uint8(lowest)
		c.logResearch()
	}
	return noGoal
}

// hasTech tells whether the player has these levels; below 0 any will do.
func (c *commander) hasTech(energy, weapons, propulsion, construction, electronics, biotechnology int8) bool {
	have := &c.player().TechLevels
	for field, needed := range [engine.TechFields]int8{energy, weapons, propulsion, construction, electronics, biotechnology} {
		if have[field] < needed {
			return false
		}
	}
	return true
}
