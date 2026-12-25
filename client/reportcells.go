package client

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Ink is the colour of a text of a report.
type Ink int

const (
	InkBlack Ink = iota
	InkRed
	InkDarkRed
	InkDarkYellow
	InkDarkGreen
	InkDarkBlue
	InkGray
	InkCargo // and the kind of cargo
)

// Align says where a text of a cell stands.
type Align int

const (
	AlignLeft   Align = iota // cut off Digits digits before the right side of the cell
	AlignRight               // ends Pixels pixels and the width of Beside before the right side
	AlignAt                  // ends Digits digits and the width of Beside after the left side
	AlignCenter              //
)

// CellText is one of the texts of a cell.
type CellText struct {
	Text           string
	Ink            Ink
	Align          Align
	Digits, Pixels int
	Beside         string
	Italic         bool
}

// Leaves tells whether a fleet goes to its next waypoint this year.
func (r *Report) Leaves(f *engine.Fleet) bool { return r.leaves(f) == leaves }

func amountText(v int32) string {
	if v < 0 {
		return noValue
	}
	return engine.FormatShort(v)
}

func countCell(v int32) []CellText {
	return []CellText{{Text: amountText(v), Align: AlignRight, Pixels: 2}}
}

func left(text string, ink Ink) []CellText { return []CellText{{Text: text, Ink: ink}} }

func right(text string, ink Ink, pixels int) []CellText {
	return []CellText{{Text: text, Ink: ink, Align: AlignRight, Pixels: pixels}}
}

// Cell is what a report says in a cell (draw_cell).
func (r *Report) Cell(row, column int) []CellText {
	switch r.kind {
	case ReportPlanets:
		return r.planetCell(r.Planet(row), column)
	case ReportFleets:
		return r.fleetCell(r.Fleet(row), column)
	case ReportOtherFleets:
		return r.otherCell(r.Fleet(row), column)
	}
	return r.battleCell(r.rows[row], column)
}

func (r *Report) planetCell(p *engine.Planet, column int) []CellText {
	const fullValue, resourcesPlace, resourcesLeft, poor, people = 1112, 1114, 1115, 10, 100
	c := r.all.c
	g := c.Game
	switch column {
	case PlanetColName:
		ink := InkBlack
		if c.HasPlanet() && c.ID == p.ID {
			ink = InkDarkRed
		}
		return left(c.PlanetName(p.ID), ink)
	case PlanetColStarbase:
		if p.HasStarbase() {
			return left(r.starbase(p), InkBlack)
		}
		return left(noValue, InkBlack)
	case PlanetColPopulation:
		ink, colonists := InkBlack, int32(p.SurfaceCargo[engine.CargoColonists])
		if colonists > g.PlanetCapacity(p.ID, p.Owner) {
			ink = InkRed
		}
		return right(Commas(int64(colonists*people)), ink, 0)
	case PlanetColCapacity:
		return right(fmt.Sprintf("%d%%", g.PlanetCapacityPercent(p, p.Owner)), InkBlack, 0)
	case PlanetColValue:
		value, possible, ink := engine.PlanetValue(p, c.Me()), g.PlanetValueFor(p, c.Player), InkBlack
		if value <= poor {
			ink = InkDarkYellow
			if value < 0 {
				ink = InkRed
			}
		}
		texts := []CellText{{Text: fmt.Sprintf("%d%%", value), Ink: ink, Align: AlignAt, Beside: c.text(fullValue)}}
		if possible > value {
			if possible > poor {
				ink = InkBlack
			} else if possible > 0 {
				ink = InkDarkYellow
			}
			texts = append(texts, right(fmt.Sprintf("(%d%%)", possible), ink, 0)...)
		}
		return texts
	case PlanetColProduction:
		n, line := r.firstProduced(p)
		if n < 0 {
			return left(line.Name, InkBlack)
		}
		ink := map[When]Ink{Someday: InkBlack, NextYear: InkDarkGreen, BegunNext: InkDarkBlue, Later: InkRed}[line.When]
		return []CellText{{Text: line.Name, Ink: ink, Italic: line.Automatic}, {Text: line.Number, Ink: ink, Align: AlignRight}}
	case PlanetColMines:
		return installations(int16(p.Mines()), g.MaxMines(p, c.Player, false), "")
	case PlanetColFactories:
		return installations(int16(p.Factories()), g.MaxFactories(p, c.Player, false), "")
	case PlanetColDefenses:
		text := "---"
		if p.Defenses() > 0 {
			text = defenseText(r.coverage(p))
		}
		return installations(int16(p.Defenses()), g.MaxDefenses(p, c.Player, false), text)
	case PlanetColMinerals, PlanetColMiningRate, PlanetColConcentration:
		start, step := 3, 4
		if column == PlanetColMinerals {
			start, step = 4, 5
		}
		return cargoCell(r.mineral(p, column), start, step)
	case PlanetColResources:
		kept, all := c.KeptResources(p)
		return []CellText{{Text: c.text(resourcesLeft, kept), Align: AlignAt, Beside: c.text(resourcesPlace)},
			{Text: fmt.Sprint(all), Align: AlignRight}}
	case PlanetColDriver:
		return left(r.target(p.DriverTarget), InkBlack)
	}
	return left(r.target(p.RouteTarget), InkBlack)
}

// installations is green when there are as many as the planet can use, red when there are more.
func installations(count, most int16, text string) []CellText {
	ink := InkBlack
	if most == count {
		ink = InkDarkGreen
	} else if most < count {
		ink = InkRed
	}
	if text == "" {
		text = Commas(int64(count))
	}
	return right(text, ink, 0)
}

func cargoCell(amounts [engine.Minerals]int32, start, step int) (texts []CellText) {
	for kind, amount := range amounts {
		texts = append(texts, CellText{Text: amountText(amount), Ink: InkCargo + Ink(kind), Align: AlignAt, Digits: start + kind*step})
	}
	return texts
}

// StarbaseMarks tells which marks stand behind the name of a planet: one for its starbase, which may have a dock,
// one for a mass driver and one for a stargate.
func (r *Report) StarbaseMarks(row int) (starbase, dock, driver, gate bool) {
	p, g := r.Planet(row), r.all.c.Game
	if !p.HasStarbase() {
		return
	}
	warp, _ := g.MassDriverWarp(p)
	hull := g.Hull(g.StarbaseDesigns[r.all.c.Player][p.StarbaseSlot()].Hull)
	return true, hull.Hold != 0, warp > 0, g.PlanetStargate(p) != engine.NoStargate
}

func (r *Report) fleetCell(f *engine.Fleet, column int) []CellText {
	c := r.all.c
	switch column {
	case FleetColName:
		ink := InkBlack
		if c.HasFleet() && c.ID == f.ID {
			ink = InkDarkRed
		}
		return left(c.FleetName(f.ID), ink)
	case FleetColID:
		return right(fmt.Sprint(f.Number()+1), InkBlack, 2)
	case FleetColLocation:
		return left(r.place(f.PlanetID, f.X, f.Y), InkBlack)
	case FleetColDestination:
		text, when := r.destination(f)
		if when == delayed {
			return left(text, InkDarkRed)
		}
		return left(text, InkBlack)
	case FleetColETA:
		text, trouble, _ := r.arrival(f)
		ink := map[Trouble]Ink{NoTrouble: InkBlack, NeverThere: InkRed, MaybeTrouble: InkDarkYellow}[trouble]
		if r.leaves(f) == leaves && !r.hasFuel(f) {
			ink = InkRed
		}
		return right(text, ink, 0)
	case FleetColTask:
		text, kind := r.task(f)
		if kind == noKind {
			return left(text, InkBlack)
		}
		return left(text, InkCargo+Ink(kind))
	case FleetColFuel:
		ink := InkBlack
		if len(f.Waypoints) > 1 && !r.hasFuel(f) {
			ink = InkCargo
		}
		return []CellText{{Text: amountText(int32(f.Fuel)), Ink: ink, Align: AlignAt, Digits: 4}}
	case FleetColCargo:
		var minerals [engine.Minerals]int32
		for n := range minerals {
			minerals[n] = int32(f.Cargo[n])
		}
		return append(cargoCell(minerals, 4, 5), CellText{Text: amountText(int32(f.Cargo[engine.CargoColonists])),
			Ink: InkCargo + engine.CargoColonists, Align: AlignAt, Digits: 4 + engine.CargoColonists*5})
	case FleetColComposition:
		return r.compositionCell(f, true)
	case FleetColCloak:
		if percent := c.Game.FleetCloakPercent(f); percent != 0 {
			return right(fmt.Sprintf("%d%%", percent), InkBlack, 5)
		}
		return right(noValue, InkBlack, 5)
	case FleetColPlan:
		return left(Text(c.Game.BattlePlans[f.Owner][f.BattlePlan].Name[:]), InkBlack)
	}
	return countCell(c.Game.FleetMass(f))
}

// compositionCell has the most important design of a fleet and the number of its ships, with a plus sign when there
// are other designs too.
func (r *Report) compositionCell(f *engine.Fleet, own bool) []CellText {
	name, ships, slot, kinds := r.composition(f)
	ink := InkBlack
	if own && f.Damage[slot] != 0 {
		ink = InkRed
	}
	texts := []CellText{{Text: name, Ink: ink, Digits: 6}, {Text: fmt.Sprint(int16(ships)), Ink: ink, Align: AlignRight, Beside: "+"}}
	if kinds > 1 {
		texts = append(texts, CellText{Text: "+", Ink: ink, Align: AlignRight})
	}
	return texts
}

func (r *Report) otherCell(f *engine.Fleet, column int) []CellText {
	switch column {
	case FleetColName:
		ink := InkBlack
		if (r.all.c.PlaceThing() == Thing{NearFleets, f.ID}) {
			ink = InkDarkRed
		}
		return left(r.all.c.FleetName(f.ID), ink)
	case FleetColID, FleetColLocation:
		return r.fleetCell(f, column)
	case OtherColWarp:
		if warp := seenWarp(f); warp > 0 {
			return right(fmt.Sprint(warp), InkBlack, 2)
		}
		return right("--", InkBlack, 2)
	case OtherColMass:
		return countCell(seenMass(f))
	case OtherColComposition:
		return r.compositionCell(f, false)
	}
	return countCell(r.shipsOfKind(f, column))
}

func (r *Report) battleCell(n, column int) []CellText {
	battle := r.battle(n)
	head, stacks, _, _ := battle.Decode()
	switch column {
	case BattleColLocation:
		ink := InkBlack
		if (r.all.c.Place.At == engine.Point{X: head.X, Y: head.Y}) {
			ink = InkDarkRed
		}
		return left(r.place(head.PlanetID, head.X, head.Y), ink)
	case BattleColStarbase:
		whose := " "
		if r.count(stacks, ownStarbases) != 0 {
			whose = "O"
		} else if r.count(stacks, othersStarbases) != 0 {
			whose = "T"
		}
		return []CellText{{Text: whose, Align: AlignCenter}}
	}
	return countCell(r.battleNumber(battle, column))
}

// ShowOther selects the fleet of a row of the report about the fleets of others.
func (r *Reports) ShowOther(row int) {
	list := &r.List[ReportOtherFleets]
	f := list.Fleet(row)
	hit := r.c.Nearest(engine.Point{X: f.X, Y: f.Y}, NearFleets)
	hit.Fleet = uint16(list.rows[row])
	r.c.SelectPlace(hit, true)
	r.other = row
}

// StepOther selects the fleet after or before the one that was shown last; behind the last one comes the first.
func (r *Reports) StepOther(forward bool) {
	rows := r.List[ReportOtherFleets].Len()
	if rows == 0 {
		return
	}
	step := -1
	if forward {
		step = 1
	}
	row := r.other + step
	if row >= rows {
		row = 0
	} else if row < 0 {
		row = rows - 1
	}
	r.ShowOther(row)
}

// ShowBattle selects the place of the battle of a row; when it is selected already, the viewer is to be opened.
func (r *Reports) ShowBattle(row int) (view *Battle) {
	b := r.List[ReportBattles].Battle(row)
	at := engine.Point{X: b.Head.X, Y: b.Head.Y}
	if at != r.c.Place.At {
		r.c.SelectPlace(r.c.Nearest(at, NearAll|NearExact), false)
		if at == r.c.Place.At {
			return nil
		}
	}
	return b
}
