package client

import (
	"fmt"
	"io"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
)

const lineEnd = "\r\n"

// writeLines writes a text in the original's character set.
func writeLines(w io.Writer, text string) error {
	_, err := w.Write(Bytes(text))
	return err
}

// WriteMap writes the number, the place and the name of every planet (write_map_file).
func (c *Client) WriteMap(w io.Writer) error {
	var out strings.Builder
	out.WriteString("#\tX\tY\tName" + lineEnd)
	for n, at := range c.Game.Positions {
		fmt.Fprintf(&out, "%d\t%d\t%d\t%s"+lineEnd, n+1, at.X, at.Y, c.PlanetName(uint16(n)))
	}
	return writeLines(w, out.String())
}

// captions is the first line of a file, from texts in which a star stands for a tab.
func (c *Client) captions(first int, detailed bool) string {
	parts := c.texts(first, 3)
	if !detailed {
		parts = parts[:2]
	}
	return strings.ReplaceAll(strings.Join(parts, ""), "*", "\t") + lineEnd
}

// row collects the columns of a line.
type row []string

func (r *row) text(s string) { *r = append(*r, s) }
func (r *row) empty(n int)   { *r = append(*r, make([]string, n)...) }
func (r *row) number(n int32) {
	*r = append(*r, fmt.Sprint(n))
}

// WritePlanets writes what the player knows about the planets with tabs between the columns (write_planet_file).
func (r *Reports) WritePlanets(w io.Writer, detailed bool) error {
	const captions = 1229
	var out strings.Builder
	out.WriteString(r.c.captions(captions, detailed))
	for n := range r.c.Game.Planets {
		out.WriteString(strings.Join(r.planetRow(&r.c.Game.Planets[n], detailed), "\t") + lineEnd)
	}
	return writeLines(w, out.String())
}

func (r *Reports) planetRow(p *engine.Planet, detailed bool) (line row) {
	const (
		peopleKnown, mineralsKnown = 3, 4 // Planet.InfoLevel
		people                     = 100  // of a colonist unit
		guessPeople, guessMask     = 400, 4095
		guessShift, guessStep      = 12, 6
	)
	c, planets := r.c, &r.List[ReportPlanets]
	owned, known := p.Owner != None, p.InfoLevel == allKnown
	line.text(c.PlanetName(p.ID))
	if owned {
		line.text(c.PlayerName(p.Owner, NameForm{Plural: true}))
	} else {
		line.empty(1)
	}
	if owned && p.HasStarbase() {
		line.text(Text(c.Game.StarbaseDesigns[p.Owner][p.StarbaseSlot()].Name[:]))
	} else {
		line.empty(1)
	}
	line.number(int32(int16(c.Game.Header.Turn - p.Turn)))
	switch {
	case known:
		line.number(int32(p.SurfaceCargo[engine.CargoColonists] * people))
	case owned && p.InfoLevel >= peopleKnown:
		line.number(int32(p.PopulationEstimate&guessMask) * guessPeople)
	default:
		line.empty(1)
	}
	if p.InfoLevel >= peopleKnown {
		line.text(fmt.Sprintf("%d%%", engine.PlanetValue(p, c.Me())))
	} else {
		line.empty(1)
	}
	if known {
		line.text(planets.rawProduction(p))
		line.number(int32(p.Mines()))
		line.number(int32(p.Factories()))
		line.text(defenseText(planets.coverage(p)))
	} else {
		line.empty(3)
		guess := p.PopulationEstimate >> guessShift
		if detailed && guess != 0 {
			line.text(fmt.Sprintf("%d%%", guess*guessStep+guessStep/2))
		} else {
			line.empty(1)
		}
	}
	for _, column := range []int{PlanetColMinerals, PlanetColMiningRate, PlanetColConcentration} {
		needed := uint8(mineralsKnown)
		if column == PlanetColConcentration {
			needed = peopleKnown
		}
		if p.InfoLevel < needed {
			line.empty(engine.Minerals)
			continue
		}
		for _, amount := range planets.mineral(p, column) {
			line.number(amount)
		}
	}
	if known {
		line.number(int32(c.Game.PlanetResources(p, c.Player)))
	} else {
		line.empty(1)
	}
	if !detailed {
		return line
	}
	if p.InfoLevel < peopleKnown {
		line.empty(7)
	} else {
		for _, environment := range [][3]uint8{p.EnvCurrent, p.EnvOriginal} {
			for axis, value := range environment {
				line.text(EnvironmentText(axis, int16(int8(value))))
			}
		}
		line.text(fmt.Sprintf("%d%%", c.Game.PlanetValueFor(p, c.Player)))
	}
	if known {
		r.starbaseColumns(p, &line)
	}
	return line
}

func (r *Reports) starbaseColumns(p *engine.Planet, line *row) {
	const damageShift = 4
	g, warp, damage := r.c.Game, uint16(0), uint16(0)
	target := func(word uint16) {
		if word &= engine.TargetPlanetMask; word == 0 {
			line.empty(1)
		} else {
			line.text(r.c.PlanetName(word - 1))
		}
	}
	line.number(int32(g.PlanetCapacityPercent(p, p.Owner)))
	normal, penetrating := g.PlanetScannerRange(p)
	line.number(int32(normal))
	line.number(int32(penetrating))
	if p.DriverTarget&engine.TargetPlanetMask != 0 {
		warp = p.DriverTarget&engine.TargetWarpMask>>engine.TargetWarpShift + engine.TargetWarpBase
	}
	target(p.DriverTarget)
	line.number(int32(warp))
	target(p.RouteTarget)
	reach, mass := int32(0), int32(0)
	if p.HasStarbase() {
		damage = p.StarbaseLow >> damageShift
		if gate := g.PlanetStargate(p); gate != engine.NoStargate {
			part := g.Part(engine.PartsOrbital, uint8(gate))
			reach, mass = int32(part.Power), int32(part.Value)
		}
	}
	line.number(reach)
	line.number(mass)
	line.number(int32(damage))
}

// rawProduction is the first line of the queue as the list box of the original keeps it: a mark that tells when the
// item is ready, the number in five columns, whose first one has two flags, and the name.
func (r *Report) rawProduction(p *engine.Planet) string {
	const queueEmpty, percentFlag, automaticFlag, flagsAt, lastDigitAt = 811, 1, 2, 1, 5
	n, line := r.firstProduced(p)
	if n < 0 {
		return r.all.c.text(queueEmpty)
	}
	item := p.Queue[n]
	mark := map[When]rune{Someday: ' ', NextYear: '*', BegunNext: '#', Later: '!'}[line.When]
	raw := []rune(fmt.Sprintf("%c%5d%s", mark, item.Quantity(), line.Name))
	if line.Automatic {
		raw[flagsAt] += automaticFlag
	}
	if autoAlchemy(item) {
		raw[lastDigitAt] = '*'
	}
	if strings.HasSuffix(line.Number, "%") {
		raw[flagsAt] += percentFlag
	}
	return string(raw)
}

// WriteFleets writes what the player knows about the fleets (write_fleet_file). The last five columns of the
// detailed file, the ships of each kind, have no caption.
func (r *Reports) WriteFleets(w io.Writer, detailed bool) error {
	const captions = 1232
	var out strings.Builder
	out.WriteString(r.c.captions(captions, detailed))
	for _, f := range r.c.Game.Fleets {
		out.WriteString(strings.Join(r.fleetRow(f, detailed), "\t") + lineEnd)
	}
	return writeLines(w, out.String())
}

func (r *Reports) fleetRow(f *engine.Fleet, detailed bool) (line row) {
	c, g, fleets, others := r.c, r.c.Game, &r.List[ReportFleets], &r.List[ReportOtherFleets]
	own, warp := f.Version == allKnown, seenWarp(f)
	nobody := *c // so that the name of the owner is always a part of the text
	nobody.Player = None
	line.text(nobody.FleetName(f.ID))
	line.number(int32(f.X))
	line.number(int32(f.Y))
	if f.PlanetID == None {
		line.empty(1)
	} else {
		line.text(c.PlanetName(f.PlanetID))
	}
	switch {
	case own:
		where, _ := fleets.destination(f)
		line.text(where)
	case detailed && warp >= 0: // the direction that a scanner saw
		line.text(fmt.Sprintf("%d.%d", f.Heading[0], f.Heading[1]))
	default:
		line.empty(1)
	}
	if plans := g.BattlePlans[f.Owner]; int(f.BattlePlan) < len(plans) {
		line.text(Text(plans[f.BattlePlan].Name[:]))
	} else {
		line.empty(1)
	}
	line.number(others.shipsOfKind(f, OtherColShips))
	for _, amount := range f.Cargo {
		line.number(int32(amount))
	}
	line.number(int32(f.Fuel))
	if !detailed {
		return line
	}
	line.number(int32(f.Owner) + 1)
	if len(f.Waypoints) > 1 {
		eta, _, _ := fleets.arrival(f)
		line.text(eta)
		warp = int32(f.Waypoints[1].Warp())
	} else {
		line.number(0)
		if own {
			warp = 0
		}
	}
	line.number(max(warp, 0))
	line.number(g.FleetMass(f))
	line.number(int32(g.FleetCloakPercent(f)))
	scanners := g.FleetScanners(f)
	line.number(max(int32(scanners.Normal), 0))
	line.number(int32(scanners.Penetrating))
	if own {
		task, _ := fleets.task(f)
		line.text(task)
	} else {
		line.empty(1)
	}
	line.number(g.FleetMiningRate(f))
	line.number(g.FleetBeamRating(f))
	line.number(g.MinesLaid(f, engine.AllMines))
	line.number(g.OrbitalAdjusters(f))
	for _, column := range []int{OtherColUnarmed, OtherColScouts, OtherColWarships, OtherColUtility, OtherColBombers} {
		line.number(others.shipsOfKind(f, column))
	}
	return line
}
