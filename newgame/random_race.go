package newgame

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

const (
	randomNames  = 24
	fewestPoints = 0
	mostPoints   = 50
	lesserTraits = 14 // the usual ones; two more are at the end of the bits
)

// raceMaker makes up a race.
type raceMaker struct {
	*engine.Player
	data *gamedata.Data
	rnd  *engine.Random
}

func (m *raceMaker) roll(below int16) int16 { return int16(m.rnd.Below(below)) }

func (m *raceMaker) setAxis(axis int, low, center, high int16) {
	m.EnvLow[axis], m.EnvCenter[axis], m.EnvHigh[axis] = int8(low), int8(center), int8(high)
}
func (m *raceMaker) makeImmune(axis int)    { m.setAxis(axis, -1, -1, -1) }
func (m *raceMaker) takeAllValues(axis int) { m.setAxis(axis, 0, 50, 100) }

// randomizeRace makes up a race for a player who takes a random one: it rolls everything, then changes it step by
// step until 0 to 50 points are left. A race named Random gets a name. When 251 steps are not enough it becomes the
// first standard race with the chosen name.
func randomizeRace(p *engine.Player, data *gamedata.Data, rnd *engine.Random) {
	const mostSteps = 251
	m := &raceMaker{p, data, rnd}
	m.chooseEnvironment()
	m.chooseTraits()
	m.chooseAttributes()
	if random := &data.Races.Standard[len(data.Races.Standard)-1]; p.Name.String() == random.Name {
		p.Name.Set(data.Races.RandomNames[m.roll(randomNames)])
	}
	for step := 0; ; step++ {
		points := engine.RacePoints(p, data)
		if points >= fewestPoints && points <= mostPoints {
			return
		}
		if step == mostSteps {
			break
		}
		m.improve(pointsExcess(points))
	}
	name := p.Name
	*p = StandardRace(0, data)
	p.Name = name
}

func (m *raceMaker) chooseEnvironment() {
	kind := m.roll(25)
	slowest, rates := int16(2), int16(4)
	switch {
	case kind < 4:
		for axis := range m.EnvLow {
			m.makeImmune(axis)
		}
	case kind < 7:
		for axis := range m.EnvLow {
			m.takeAllValues(axis)
		}
		slowest = 3
	case kind < 9:
		m.widenSomeAxes()
		rates = 5
	default:
		m.chooseRanges(kind)
		slowest, rates = 7, 9
	}
	m.GrowthRate = int8(m.roll(rates) + slowest)
}

// widenSomeAxes: some axes take all values; the others keep the range that the race had before.
// QUIRK: for a kept axis a growth is drawn that nobody uses, and radiation goes by the gravity when that has the
// same center as the temperature.
func (m *raceMaker) widenSomeAxes() {
	for axis := range m.EnvLow {
		keep := m.roll(2) != 0
		if axis == 2 && m.EnvCenter[0] == m.EnvCenter[1] {
			keep = m.EnvCenter[0] != 0
		}
		if keep {
			m.roll(4)
		} else {
			m.takeAllValues(axis)
		}
	}
}

// chooseRanges draws ranges of a random width at a random place; sometimes one axis is special.
func (m *raceMaker) chooseRanges(kind int16) {
	for axis := range m.EnvLow {
		half := m.roll(40) + 10
		low := m.roll(101 - 2*half)
		m.setAxis(axis, low, low+half, low+2*half)
	}
	if kind >= 17 {
		return
	}
	switch axis := int(m.roll(3)); {
	case kind < 12:
		m.makeImmune(axis)
	case kind < 14:
		m.takeAllValues(axis)
	default:
		low := m.roll(81)
		m.setAxis(axis, low, low+10, low+20)
	}
}

func (m *raceMaker) chooseTraits() {
	mixed := m.roll(3) != 0
	for field := range engine.TechFields {
		cost := int8(1)
		if mixed {
			cost = int8(m.roll(3))
		}
		m.Attrs[engine.RaceAttrResearchCosts+field] = cost
	}
	m.Attrs[engine.RaceAttrPrimaryTrait] = int8(m.roll(10))
	some := m.roll(4) != 0
	for trait := range uint(lesserTraits) {
		m.SetTrait(trait, some && m.roll(2) != 0)
	}
	m.SetTrait(engine.LesserHeadStart, m.roll(2) != 0)
	m.SetTrait(engine.LesserLightFactories, m.roll(2) != 0)
}

func (m *raceMaker) chooseAttributes() {
	if m.roll(3) == 0 {
		human := StandardRace(0, m.data)
		copy(m.Attrs[:engine.RaceAttrSparePoints], human.Attrs[:])
		m.Attrs[engine.RaceAttrSparePoints] = int8(m.roll(5))
		return
	}
	for n := range engine.RaceAttrSparePoints + 1 {
		lowest, highest := int16(m.data.Rules.RaceAttributeLowest[n]), int16(m.data.Rules.RaceAttributeHighest[n])
		m.Attrs[n] = int8(lowest + m.roll(highest-lowest+1))
	}
}

// pointsExcess is how far the points are from the allowed ones, as a number that shall go down.
func pointsExcess(points int16) int16 { return max(points-mostPoints, -points) }

// improve makes one random step towards the allowed points.
func (m *raceMaker) improve(excess int16) {
	switch step := m.roll(10); {
	case step < 3:
		n := engine.RaceAttrResearchCosts + int(m.roll(engine.TechFields))
		cost := m.Attrs[n]
		m.try(excess, cost > 0, func() { m.Attrs[n] = cost - 1 }, cost < 2, func() { m.Attrs[n] = cost + 1 })
	case step < 6:
		trait := uint(m.roll(lesserTraits))
		m.try(excess, true, func() { m.SetTrait(trait, false) }, true, func() { m.SetTrait(trait, true) })
	case step < 9:
		n := int(m.roll(engine.RaceAttrSparePoints))
		value := int16(m.Attrs[n])
		m.try(excess, true, func() { m.SetAttr(n, value-1, m.data) }, true, func() { m.SetAttr(n, value+1, m.data) })
	case m.roll(2) != 0:
		growth := m.GrowthRate
		m.try(excess, growth > 1, func() { m.GrowthRate = growth - 1 }, growth < 15, func() { m.GrowthRate = growth + 1 })
	default: // an immunity becomes a range, a range becomes an immunity
		axis := int(m.roll(3))
		change := func() { m.makeImmune(axis) }
		if m.EnvCenter[axis] < 0 {
			low := m.roll(31)
			change = func() { m.setAxis(axis, low, low+35, low+70) }
		}
		m.try(excess, true, change, false, nil)
	}
}

// try makes the first of two changes that helps, of those that are possible, or none.
func (m *raceMaker) try(excess int16, firstPossible bool, first func(), secondPossible bool, second func()) {
	before := *m.Player
	helps := func(change func()) bool {
		change()
		if pointsExcess(engine.RacePoints(m.Player, m.data)) < excess {
			return true
		}
		*m.Player = before
		return false
	}
	_ = firstPossible && helps(first) || secondPossible && helps(second)
}
