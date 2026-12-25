package client

import (
	"fmt"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Span is a piece of a line, bold or not.
type Span struct {
	Text string
	Bold bool
}

// Explanation is what a pop-up says: a title in the middle, lines as wide as they are, and then paragraphs that are
// broken at the width of the lines or, when Width is not 0, at that one. An empty line is a gap.
type Explanation struct {
	Title string
	Lines [][]Span
	Flow  [][]Span
	Width int
}

// spans collects the pieces of a sentence.
type spans struct {
	c   *Client
	out []Span
}

func (s *spans) plain(texts ...string) {
	for _, t := range texts {
		s.out = append(s.out, Span{Text: t})
	}
}
func (s *spans) bold(t string) { s.out = append(s.out, Span{t, true}) }
func (s *spans) text(n int, values ...any) {
	s.plain(s.c.text(n, values...))
}

// say makes a line of pieces.
func (c *Client) say(write func(s *spans)) []Span {
	s := spans{c: c}
	write(&s)
	return s.out
}

// MineralInfo is what is known of a mineral of a planet; -1 stands for what is not known.
type MineralInfo struct {
	OnSurface, Concentration, Mined int32
	HomeWorld                       bool
}

// ExplainMineral tells about a mineral of a planet.
func (c *Client) ExplainMineral(planet uint16, mineral int) MineralInfo {
	info := MineralInfo{-1, -1, -1, false}
	p := c.Game.PlanetByID(planet)
	if p == nil || p.InfoLevel < seesEnvironment {
		return info
	}
	info.Concentration, info.HomeWorld = int32(p.MineralConcentration[mineral]), p.Flags&engine.PlanetHomeWorld != 0
	if p.InfoLevel == seesEnvironment {
		return info
	}
	info.OnSurface = int32(p.SurfaceCargo[mineral])
	info.Mined = c.Game.MineralOutput(p, engine.NoRobots, nil, false)[mineral]
	if mined := c.YearlyOutput(p)[mineral]; mined > 0 {
		info.Mined = mined
	}
	return info
}

const seesEnvironment = 3 // Planet.InfoLevel

// ConcentrationText writes a concentration; on a home world it counts as at least 30.
func (c *Client) ConcentrationText(m MineralInfo) string {
	const unknown, homeWorld, countsAs30, leastAtHome = 590, 1295, 1296, 30
	if m.Concentration <= 0 {
		return c.text(unknown)
	}
	text := fmt.Sprint(m.Concentration)
	if m.HomeWorld && m.Concentration >= leastAtHome {
		text += c.text(homeWorld)
	} else if m.HomeWorld {
		text += c.text(countsAs30)
	}
	return text
}

var axisNames = [3]string{"Gravity", "Temperature", "Radiation"}

// ExplainEnvironment tells what gravity, temperature or radiation of a planet mean for the race of the player, and what
// terraforming can do (layout_environment_info).
func (c *Client) ExplainEnvironment(planet uint16, axis int) (e Explanation) {
	const (
		currently, unknown, immune, effects, prefer    = 589, 590, 591, 592, 593
		between, and, possess, modify, on, within, to  = 594, 595, 596, 588, 587, 583, 586
		ifTerraformed, improves, outsideText, awayText = 354, 355, 356, 357
	)
	p, me := c.Game.PlanetByID(planet), c.Me()
	value, lowest, highest := int16(-1), int16(-1), int16(-1)
	if p != nil && p.InfoLevel >= seesEnvironment {
		value = int16(int8(p.EnvCurrent[axis]))
		if low, high, ok := c.Game.TerraformLimits(p, c.Player, true); ok {
			if lowest, highest = low[axis], high[axis]; lowest == -1 {
				lowest = value
			}
			if highest == -1 {
				highest = value
			}
			if lowest == highest {
				lowest, highest = -1, -1
			}
		}
	}
	ideal, low, high := int16(me.EnvCenter[axis]), int16(me.EnvLow[axis]), int16(me.EnvHigh[axis])
	name := axisNames[axis]
	line := func(write func(s *spans)) { e.Lines = append(e.Lines, c.say(write)) }
	line(func(s *spans) {
		s.bold(name)
		s.text(currently)
		if value >= 0 {
			s.bold(EnvironmentText(axis, value))
		} else {
			s.bold(c.text(unknown))
		}
		s.plain(".")
	})
	if low == -1 {
		line(func(s *spans) { s.text(immune) })
		line(func(s *spans) { s.text(effects); s.plain(name, ".") })
	} else {
		line(func(s *spans) { s.text(prefer) })
		line(func(s *spans) {
			s.plain(name)
			s.text(between)
			s.bold(EnvironmentText(axis, low))
			s.text(and)
			s.bold(EnvironmentText(axis, high))
			s.plain(".")
		})
	}
	if lowest >= 0 {
		line(func(s *spans) { s.text(possess) })
		line(func(s *spans) {
			s.text(modify)
			s.plain(name)
			s.text(on)
			s.bold(c.PlanetName(planet))
		})
		line(func(s *spans) {
			s.text(within)
			s.bold(EnvironmentText(axis, lowest))
			s.text(to)
			s.bold(EnvironmentText(axis, highest))
			s.plain(".")
		})
	}
	if low == -1 || value == ideal || value == -1 {
		return e
	}
	e.Flow = [][]Span{c.say(func(s *spans) {
		if best := bestReachable(value, ideal, lowest, highest); best != -1 {
			better := *p
			better.EnvCurrent[axis] = uint8(best)
			if after := engine.PlanetValue(&better, me); after > engine.PlanetValue(p, me) {
				s.text(ifTerraformed)
				s.bold(name)
				s.text(to)
				s.bold(EnvironmentText(axis, best))
				s.text(improves)
				s.bold(fmt.Sprintf("%d%%.  ", after))
			}
		}
		switch {
		case value < low:
			s.text(outsideText, low-value)
		case value > high:
			s.text(outsideText, value-high)
		default:
			s.text(awayText, engine.Abs16(value-ideal))
		}
	})}
	return e
}

// bestReachable is the reachable value that is nearest to the ideal, -1 if none is nearer than the current value.
func bestReachable(value, ideal, lowest, highest int16) int16 {
	switch {
	case lowest < 0, value < ideal && value >= highest, value >= ideal && value <= lowest:
		return -1
	case value < ideal:
		return min(highest, ideal)
	}
	return max(lowest, ideal)
}

func hundreds(n int64) string {
	if n == 0 {
		return "0"
	}
	return fmt.Sprintf("%d00", n)
}

// ExplainColonists tells who lives on a planet, how many colonists of the player it can feed or will kill, and how their number
// changes; for a planet of another player also its defenses (layout_colonist_info).
func (c *Client) ExplainColonists(planet uint16) (e Explanation) {
	const (
		noDefenses, defended, population, grows, growsNot     = 479, 480, 524, 525, 526
		ofYours, support, itWould, ifColonized                = 570, 571, 572, 573
		yours, enemies, about, unknown, nobody                = 574, 575, 576, 577, 578
		kills, yoursEachTurn, allEachTurn, supports, of, is   = 579, 580, 581, 582, 584, 585
		estimateMask, estimateUnit, defenseShift, step, least = 4095, 4, 12, 6, 3
	)
	p := c.CopyPlanet(planet)
	if p == nil { // nothing is known of it
		p = &engine.Planet{ID: planet, Owner: None}
	}
	own, name := p.Owner == c.Player, c.PlanetName(planet)
	line := func(write func(s *spans)) { e.Lines = append(e.Lines, c.say(write)) }
	line(func(s *spans) {
		switch {
		case own:
			s.text(yours)
			s.bold(name)
			s.text(is)
			s.bold(hundreds(int64(p.SurfaceCargo[engine.CargoColonists])))
			s.plain(".")
		case p.Owner == None:
			s.bold(name)
			s.text(nobody)
		default:
			s.text(enemies)
			s.bold(name)
			if p.InfoLevel >= seesEnvironment {
				s.text(about)
				s.bold(hundreds(int64(p.PopulationEstimate & estimateMask * estimateUnit)))
			} else {
				s.text(unknown)
			}
			s.plain(".")
		}
	})
	if p.InfoLevel < seesEnvironment {
		return e
	}
	capacity, value := c.Game.PlanetCapacity(planet, c.Player), engine.PlanetValue(p, c.Me())
	switch {
	case value < 0:
		line(func(s *spans) {
			s.bold(name)
			s.text(kills)
			s.bold(fmt.Sprintf("%d.%d%%", value/-10, -value%10))
			s.text(of)
		})
		if own {
			line(func(s *spans) { s.text(yoursEachTurn) })
		} else {
			line(func(s *spans) { s.text(allEachTurn) })
		}
	case capacity > 0:
		line(func(s *spans) {
			if own {
				s.bold(name)
				s.text(supports)
				return
			}
			s.text(ifColonized)
			s.bold(name)
			s.text(itWould)
		})
		line(func(s *spans) {
			if !own {
				s.text(support)
			}
			s.bold(fmt.Sprintf("%d00", capacity))
			s.text(ofYours)
		})
	}
	colonists := int32(p.SurfaceCargo[engine.CargoColonists])
	switch {
	case own && value >= 0 && capacity > colonists:
		e.Flow = [][]Span{c.say(func(s *spans) {
			s.text(population)
			s.bold(name)
			if growth := c.Game.PopulationChange(p); value != 0 && growth > 0 {
				s.text(grows, growth, growth+colonists)
			} else {
				s.text(growsNot)
			}
		})}
	case !own && p.Owner != None:
		e.Flow = [][]Span{c.say(func(s *spans) {
			s.bold(name)
			if estimate := p.PopulationEstimate >> defenseShift; estimate != 0 {
				s.text(defended, estimate*step+least)
			} else {
				s.text(noDefenses)
			}
		})}
	}
	return e
}

const explanationWidth = 192

// ExplainInstallations tells how many mines or factories the commanded planet has, may have and can run (layout_mine_factory_info).
func (c *Client) ExplainInstallations(planet uint16, factories bool) Explanation {
	const have, on, mayBuild, operate, ofThem, noFactories, noMines = 201, 202, 203, 204, 205, 1244, 1245
	g, p := c.Game, c.CopyPlanet(planet)
	built, full, most, name, plural, none := p.Mines(), g.FullMines(p, c.Player), g.MaxMines(p, c.Player, false), "Mine", "Mines", noMines
	if factories {
		built, full, most, name, plural, none = p.Factories(), g.FullFactories(p, c.Player), g.MaxFactories(p, c.Player, false), "Factory", "Factories", noFactories
	}
	count := func(n int16) string {
		if n == 1 {
			return "1 " + name
		}
		return fmt.Sprintf("%d %s", n, plural)
	}
	return Explanation{Title: name + " Info", Width: explanationWidth, Flow: [][]Span{c.say(func(s *spans) {
		if c.Me().LivesInStarbases() {
			s.text(none)
			return
		}
		s.text(have)
		s.bold(count(int16(built)))
		s.text(on)
		s.bold(c.PlanetName(planet))
		s.text(mayBuild)
		s.bold(count(full))
		s.text(operate)
		s.bold(fmt.Sprint(most))
		s.text(ofThem)
	})}}
}

// ExplainResources tells what resources a planet of the player has a year and what research takes (layout_resource_info).
func (c *Client) ExplainResources(planet uint16) Explanation {
	const title, generates, eachYear, forResearch, leavesText, forPlanet, squareRoot = 557, 233, 234, 235, 236, 237, 238
	kept, all := c.KeptResources(c.CopyPlanet(planet))
	return Explanation{Title: c.text(title), Width: explanationWidth, Flow: [][]Span{c.say(func(s *spans) {
		s.bold(c.PlanetName(planet))
		s.text(generates)
		s.bold(fmt.Sprint(all))
		s.text(eachYear)
		if all > kept {
			s.bold(fmt.Sprint(all - kept))
		} else {
			s.bold(c.text(noneText))
		}
		s.text(forResearch)
		if all == kept {
			return
		}
		s.text(leavesText)
		s.bold(fmt.Sprint(kept))
		s.text(forPlanet)
		if c.Me().LivesInStarbases() {
			s.text(squareRoot)
		}
	})}}
}

// ExplainText is any text, broken at the width that all windows use for it.
func ExplainText(text string) Explanation {
	e := Explanation{Width: 180 - 8}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		e.Flow = append(e.Flow, []Span{{Text: line}})
	}
	return e
}

// ExplainFixedOrders tells what the ready-made transport orders do (layout_zip_order_help).
func (c *Client) ExplainFixedOrders() (e Explanation) {
	const title, introduction, introductionLines = 609, 569, 4
	e.Title = c.text(title)
	for n := range introductionLines { // numbered downwards
		e.Lines = append(e.Lines, []Span{{Text: c.text(introduction - n)}})
	}
	for _, order := range []int{562, 564, 560, 558} { // with their help behind them
		e.Lines = append(e.Lines, nil, []Span{{c.text(order), true}, {Text: c.text(order + 1)}})
	}
	return e
}

// DesignName is the name of a ship design; when another player has more than one design of that name, with a Roman number
// behind it (design_display_name).
func (c *Client) DesignName(player uint16, slot int) string {
	designs := &c.Game.ShipDesigns[player]
	if designs[slot].IsFree() {
		return ""
	}
	name, same, which := Text(designs[slot].Name[:]), 0, 1
	for n := range designs {
		if player == c.Player || n == slot || designs[n].IsFree() || Text(designs[n].Name[:]) != name {
			continue
		}
		same++
		if n < slot {
			which++
		}
	}
	if same == 0 {
		return name
	}
	ones := [...]string{"", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX"}
	return fmt.Sprintf("%s (%s%s)", name, strings.Repeat("X", which/10), ones[which%10])
}

// DamageText is "ships@percent": how many ships of a design of a fleet are damaged, and how much each of them.
func DamageText(f *engine.Fleet, slot int) string {
	const whole, perPercent = 100, 5
	damage := int(f.Damage[slot])
	ships, percent := int16(int(f.Ships(slot))*(damage&engine.FleetDamagePercentMask)/whole), damage/perPercent>>engine.FleetDamageShift
	return fmt.Sprintf("%d@%d%%", max(ships, 1), max(percent, 1))
}
