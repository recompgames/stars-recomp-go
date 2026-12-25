package client

import (
	"fmt"
	"slices"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// The kinds of reports.
const (
	ReportPlanets = iota
	ReportFleets
	ReportOtherFleets
	ReportBattles
	reportKinds
)

// The columns of the report about the own planets.
const (
	PlanetColName = iota
	PlanetColStarbase
	PlanetColPopulation
	PlanetColCapacity
	PlanetColValue
	PlanetColProduction
	PlanetColMines
	PlanetColFactories
	PlanetColDefenses
	PlanetColMinerals
	PlanetColMiningRate
	PlanetColConcentration
	PlanetColResources
	PlanetColDriver
	PlanetColRoute
	planetColumns
)

// The columns of the report about the own fleets.
const (
	FleetColName = iota
	FleetColID
	FleetColLocation
	FleetColDestination
	FleetColETA
	FleetColTask
	FleetColFuel
	FleetColCargo
	FleetColComposition
	FleetColCloak
	FleetColPlan
	FleetColMass
	fleetColumns
)

// The columns of the report about the fleets of others: FleetColName, FleetColID, FleetColLocation, and then these.
const (
	OtherColWarp = iota + 3
	OtherColMass
	OtherColComposition
	OtherColShips
	OtherColUnarmed
	OtherColScouts
	OtherColWarships
	OtherColBombers
	OtherColUtility
	otherColumns
)

// The columns of the report about the battles.
const (
	BattleColLocation = iota
	BattleColStarbase
	BattleColSides
	BattleColUnits
	BattleColOurs
	BattleColTheirs
	BattleColUnarmed
	BattleColScouts
	BattleColWarships
	BattleColBombers
	BattleColUtility
	BattleColOurDead
	BattleColTheirDead
	BattleColOursLeft
	BattleColTheirsLeft
	battleColumns
)

const (
	noValue      = "-- "
	everyMineral = 3 // reportSort.cargo: by the sum
	everyCargo   = 4
	allKnown     = 7 // Planet.InfoLevel of an own one
)

// ReportSort is the order of a report. Cargo is a kind of mineral or cargo, or the number after the last one for their sum.
type ReportSort struct {
	Column, Cargo int
	Ascending     bool
}

// Reports are the tables about the planets, the fleets and the battles.
type Reports struct {
	List [reportKinds]Report
	// OrderSet names the ready-made transport orders of the player, "" for others. It may be nil.
	OrderSet func(orders [5]uint16) string

	c      *Client
	second *ReportSort // the order before the newest one, of whatever report: it decides between equal rows
	other  int         // the row of NextOther
}

// Report is one of them.
type Report struct {
	ReportSort
	Hidden uint32 // a bit for each column

	all  *Reports
	kind int
	rows []int // numbers in the tables of the game
}

// OpenReports makes the reports of the turn. They are empty until they are sorted.
func (c *Client) OpenReports() *Reports {
	r := &Reports{c: c}
	for kind := range r.List {
		r.List[kind].all, r.List[kind].kind = r, kind
	}
	return r
}

// Columns is the number of columns, hidden ones included.
func (r *Report) Columns() int {
	return [...]int{planetColumns, fleetColumns, otherColumns, battleColumns}[r.kind]
}

// Caption is the heading of a column.
func (r *Report) Caption(column int) string {
	return r.all.c.text([...]int{1096, 1121, 1133, 1145}[r.kind] + column)
}

// Title is that of the window.
func (r *Report) Title() string {
	const titles = 1160
	end := 's'
	if len(r.rows) == 1 {
		end = ' '
	}
	return r.all.c.text(titles+r.kind, len(r.rows), end)
}

// Shows tells whether a column is not hidden.
func (r *Report) Shows(column int) bool { return r.Hidden>>column&1 == 0 }

// Len is the number of rows.
func (r *Report) Len() int { return len(r.rows) }

// Planet, Fleet and Battle are the thing of a row.
func (r *Report) Planet(row int) *engine.Planet { return &r.all.c.Game.Planets[r.rows[row]] }
func (r *Report) Fleet(row int) *engine.Fleet   { return r.all.c.Game.Fleets[r.rows[row]] }
func (r *Report) Battle(row int) *Battle {
	head, _, _, _ := r.battle(r.rows[row]).Decode()
	return r.all.c.Battle(head.ID)
}
func (r *Report) battle(n int) files.Battle { return r.all.c.Extras.Battles[n] }

// Sort finds the rows and puts them into their order (sort_report).
func (r *Report) Sort() {
	const mostOthers = 1020
	c := r.all.c
	r.rows = nil
	switch r.kind {
	case ReportPlanets:
		for n := range c.Game.Planets {
			if p := &c.Game.Planets[n]; p.Owner == c.Player && p.InfoLevel == allKnown {
				r.rows = append(r.rows, n)
			}
		}
	case ReportBattles:
		for n := range c.Extras.Battles {
			r.rows = append(r.rows, n)
		}
	default:
		for n, f := range c.Game.Fleets {
			if (f.Owner == c.Player) == (r.kind == ReportFleets) {
				r.rows = append(r.rows, n)
			}
		}
		if r.kind == ReportOtherFleets {
			r.rows = r.rows[:min(len(r.rows), mostOthers)]
		}
	}
	engine.Qsort(r.rows, func(a, b *int) int { return int(r.compare(*a, *b)) })
}

// SortBy sorts by another column or in another way.
func (r *Report) SortBy(by ReportSort) {
	before := r.ReportSort
	r.all.second = &before
	r.ReportSort = by
	r.Sort()
}

// compare gives the order of two rows by the column of the report and, when that says nothing, by the one before
// (compare_report_rows).
func (r *Report) compare(a, b int) int16 {
	by := r.ReportSort
	for again := false; ; again = true {
		result := r.compareBy(&by, a, b)
		if !by.Ascending {
			result = -result
		}
		second := r.all.second
		if result != 0 || again || second == nil || by.Column == second.Column && by.Cargo == second.Cargo {
			return result
		}
		by = *second
	}
}

func (r *Report) compareBy(by *ReportSort, a, b int) int16 {
	g := r.all.c.Game
	switch r.kind {
	case ReportPlanets:
		return r.comparePlanets(&g.Planets[a], &g.Planets[b], by)
	case ReportFleets:
		return r.compareFleets(g.Fleets[a], g.Fleets[b], by)
	case ReportOtherFleets:
		return r.compareOthers(g.Fleets[a], g.Fleets[b], by.Column)
	}
	return r.compareBattles(r.battle(a), r.battle(b), by.Column)
}

func signOf(v int32) int16 {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func textOrder(a, b string) int16 { return int16(strings.Compare(a, b)) }

// present tells which of two things comes first when one of them is not there.
func present(a, b bool) (order int16, both bool) {
	switch {
	case a && b:
		return 0, true
	case a:
		return -1, false
	case b:
		return 1, false
	}
	return 0, false
}

func (r *Report) comparePlanets(a, b *engine.Planet, by *ReportSort) int16 {
	switch by.Column {
	case PlanetColName:
		return textOrder(r.all.c.PlanetName(a.ID), r.all.c.PlanetName(b.ID))
	case PlanetColStarbase:
		if order, both := present(a.HasStarbase(), b.HasStarbase()); !both {
			return order
		}
		return textOrder(r.starbase(a), r.starbase(b))
	case PlanetColProduction:
		_, first := r.firstProduced(a)
		_, second := r.firstProduced(b)
		return textOrder(first.Name, second.Name)
	case PlanetColDefenses:
		first, second := r.coverageRank(a), r.coverageRank(b)
		switch {
		case second > first:
			return -1
		case second < first:
			return 1
		}
		return 0
	case PlanetColDriver:
		return r.compareTargets(a.DriverTarget, b.DriverTarget)
	case PlanetColRoute:
		return r.compareTargets(a.RouteTarget, b.RouteTarget)
	case PlanetColMinerals:
		return signOf(r.minerals(a, by) - r.minerals(b, by))
	case PlanetColMiningRate, PlanetColConcentration:
		return int16(r.minerals(a, by) - r.minerals(b, by))
	}
	// QUIRK: only 16 bits, so large populations can come out in the wrong order
	return r.planetNumber(a, by.Column) - r.planetNumber(b, by.Column)
}

func (r *Report) starbase(p *engine.Planet) string {
	return Text(r.all.c.Game.StarbaseDesigns[r.all.c.Player][p.StarbaseSlot()].Name[:])
}

// firstProduced is the first line of the queue that is going to be built and its number, -1 when there is none.
func (r *Report) firstProduced(p *engine.Planet) (int, QueueLine) {
	const queueEmpty, nameAt = 811, 6
	for n := range p.Queue {
		if line := r.all.c.QueueLine(p, n); line.When != NotNeeded {
			return n, line
		}
	}
	return -1, QueueLine{Name: r.all.c.text(queueEmpty)[nameAt:]}
}

// coverage is the part of the bombs that the defenses stop.
func (r *Report) coverage(p *engine.Planet) float32 {
	leaks, _ := r.all.c.Game.PlanetDefenseLeaks(p)
	return engine.F80FromInt32(1).Sub(engine.F80FromFloat32(leaks)).Float32()
}

func (r *Report) coverageRank(p *engine.Planet) float32 {
	const none = 1000
	if p.Defenses() == 0 {
		return none
	}
	return r.coverage(p)
}

func (r *Report) compareTargets(a, b uint16) int16 {
	if order, both := present(a&engine.TargetPlanetMask != 0, b&engine.TargetPlanetMask != 0); !both {
		return order
	}
	return textOrder(r.target(a), r.target(b))
}

// target is the planet of a word with a planet number and one in its low bits.
func (r *Report) target(word uint16) string {
	if word &= engine.TargetPlanetMask; word != 0 {
		return r.all.c.PlanetName(word - 1)
	}
	return noValue
}

func (r *Report) mineral(p *engine.Planet, column int) (amounts [engine.Minerals]int32) {
	if column == PlanetColMiningRate {
		return r.all.c.Game.MineralOutput(p, engine.NoRobots, nil, false)
	}
	for n := range amounts {
		amounts[n] = int32(p.MineralConcentration[n])
		if column == PlanetColMinerals {
			amounts[n] = int32(p.SurfaceCargo[n])
		}
	}
	return amounts
}

func (r *Report) minerals(p *engine.Planet, by *ReportSort) (sum int32) {
	for n, amount := range r.mineral(p, by.Column) {
		if by.Cargo == everyMineral || by.Cargo == n {
			sum += amount
		}
	}
	return sum
}

func (r *Report) planetNumber(p *engine.Planet, column int) int16 {
	c := r.all.c
	switch column {
	case PlanetColPopulation:
		return int16(p.SurfaceCargo[engine.CargoColonists])
	case PlanetColCapacity:
		return c.Game.PlanetCapacityPercent(p, p.Owner)
	case PlanetColValue:
		return engine.PlanetValue(p, c.Me())
	case PlanetColMines:
		return int16(p.Mines())
	case PlanetColFactories:
		return int16(p.Factories())
	}
	return c.Game.PlanetResources(p, c.Player) // the resources
}

func (r *Report) compareFleets(a, b *engine.Fleet, by *ReportSort) int16 {
	c := r.all.c
	switch by.Column {
	case FleetColName:
		return textOrder(c.FleetName(a.ID), c.FleetName(b.ID))
	case FleetColID:
		return signOf(int32(int16(a.ID)) - int32(int16(b.ID)))
	case FleetColLocation:
		return r.compareFleetPlaces(a, b)
	case FleetColDestination:
		first, _ := r.destination(a)
		second, _ := r.destination(b)
		return textOrder(first, second)
	case FleetColETA:
		_, _, first := r.arrival(a)
		_, _, second := r.arrival(b)
		return first - second
	case FleetColTask:
		first, firstKind := r.task(a)
		second, secondKind := r.task(b)
		if order := textOrder(first, second); order != 0 {
			return order
		}
		return signOf(int32(firstKind - secondKind))
	case FleetColFuel:
		by.Cargo = engine.CargoFuel
		return signOf(int32(a.Fuel - b.Fuel))
	case FleetColCargo:
		return signOf(fleetCargo(a, by.Cargo) - fleetCargo(b, by.Cargo))
	case FleetColComposition:
		return r.compareCompositions(a, b)
	case FleetColCloak:
		return signOf(int32(c.Game.FleetCloakPercent(a)) - int32(c.Game.FleetCloakPercent(b)))
	case FleetColPlan:
		return int16(a.BattlePlan) - int16(b.BattlePlan)
	}
	return signOf(c.Game.FleetMass(a) - c.Game.FleetMass(b))
}

func fleetCargo(f *engine.Fleet, kind int) (sum int32) {
	for n, amount := range f.Cargo {
		if kind == everyCargo || kind == n {
			sum += int32(amount)
		}
	}
	return sum
}

func (r *Report) compareFleetPlaces(a, b *engine.Fleet) int16 {
	return textOrder(r.place(a.PlanetID, a.X, a.Y), r.place(b.PlanetID, b.X, b.Y))
}

func (r *Report) place(planet, x, y uint16) string {
	const space = 850
	if planet != None {
		return r.all.c.PlanetName(planet)
	}
	return r.all.c.text(space, x, y)
}

// composition is the most important design of a fleet, how many ships of it there are, and how many designs.
func (r *Report) composition(f *engine.Fleet) (name string, ships uint16, slot, kinds int) {
	slot, kinds = r.all.c.Game.MainDesign(f)
	return Text(r.all.c.Game.ShipDesigns[f.Owner][slot].Name[:]), f.ShipCount[slot], slot, kinds
}

func (r *Report) compareCompositions(a, b *engine.Fleet) int16 {
	name, ships, slot, kinds := r.composition(a)
	name2, ships2, slot2, kinds2 := r.composition(b)
	order := int16(0)
	if slot != slot2 {
		order = textOrder(name, name2)
	}
	for _, difference := range []int16{int16(ships - ships2), int16(slot - slot2), int16(kinds - kinds2)} {
		if order == 0 {
			order = difference
		}
	}
	return order
}

func (r *Report) compareOthers(a, b *engine.Fleet, column int) int16 {
	c := r.all.c
	switch column {
	case FleetColName:
		return textOrder(c.FleetName(a.ID), c.FleetName(b.ID))
	case FleetColID:
		return signOf(int32(a.Number()) - int32(b.Number()))
	case FleetColLocation:
		return r.compareFleetPlaces(a, b)
	case OtherColWarp:
		return signOf(seenWarp(a) - seenWarp(b))
	case OtherColMass:
		return signOf(seenMass(a) - seenMass(b))
	case OtherColComposition:
		return r.compareCompositions(a, b)
	}
	return signOf(r.shipsOfKind(a, column) - r.shipsOfKind(b, column))
}

// seenWarp is how fast a scanner saw the fleet of another player go, -1 = not known.
func seenWarp(f *engine.Fleet) int32 {
	if _, _, warp, known := Heading(f); known {
		return int32(warp)
	}
	return -1
}

// seenMass is the mass that a scanner reported; it is kept where an own fleet has the damage of its first two designs.
func seenMass(f *engine.Fleet) int32 { return int32(uint32(f.Damage[0]) | uint32(f.Damage[1])<<16) }

// The kinds of hulls (bits 10-13 of Hull.Traits); all others are unarmed.
const (
	hullUnarmed = 0
	hullScout   = 2
	hullWarship = 3
	hullUtility = 4
	hullBomber  = 5
)

func (r *Report) hullKind(d *engine.ShipDesign) uint16 {
	kind := r.all.c.Game.Hull(d.Hull).Traits >> 10 & 15
	if kind < hullScout || kind > hullBomber {
		return hullUnarmed
	}
	return kind
}

func (r *Report) shipsOfKind(f *engine.Fleet, column int) (ships int32) {
	kinds := map[int]uint16{
		OtherColUnarmed: hullUnarmed, OtherColScouts: hullScout, OtherColWarships: hullWarship, OtherColBombers: hullBomber, OtherColUtility: hullUtility,
	}
	kind, one := kinds[column]
	for slot := range f.ShipCount {
		if count := f.Ships(slot); count != 0 && (!one || r.hullKind(&r.all.c.Game.ShipDesigns[f.Owner][slot]) == kind) {
			ships += int32(count)
		}
	}
	return ships
}

func (r *Report) compareBattles(a, b files.Battle, column int) int16 {
	if column != BattleColLocation {
		return signOf(r.battleNumber(a, column) - r.battleNumber(b, column))
	}
	first, _, _, _ := a.Decode()
	second, _, _, _ := b.Decode()
	return textOrder(r.place(first.PlanetID, first.X, first.Y), r.place(second.PlanetID, second.X, second.Y))
}

// What count counts.
const (
	countOwn       = 1
	countOthers    = 2
	countStarbases = 4
	countUnarmed   = 8
	countScouts    = 16
	countWarships  = 32
	countBombers   = 64
	countUtility   = 128
	countAllKinds  = 248
)

func (r *Report) count(stacks []engine.BattleToken, what int) (ships int32) {
	for n := range stacks {
		t := &stacks[n]
		side := countOthers
		if uint16(t.Owner) == r.all.c.Player {
			side = countOwn
		}
		starbase := t.DesignSlot >= engine.StarbaseDesignBase
		if what&side == 0 || starbase && what&countStarbases == 0 {
			continue
		}
		if what&countAllKinds != countAllKinds && !starbase {
			kind := [...]int{hullUnarmed: countUnarmed, hullScout: countScouts, hullWarship: countWarships, hullUtility: countUtility,
				hullBomber: countBombers}[r.hullKind(r.all.c.DesignOf(uint16(t.Owner), uint16(t.DesignSlot)))]
			if what&kind == 0 {
				continue
			}
		}
		ships += int32(t.ShipCount)
	}
	return ships
}

// lost counts the ships that the player, or all the others, lost.
func (r *Report) lost(stacks []engine.BattleToken, steps []files.BattleSteps, own bool) (ships int32) {
	for _, s := range steps {
		for _, hit := range s.Hits {
			if hit.Killed != 0 && (uint16(stacks[hit.Stack].Owner) == r.all.c.Player) == own {
				ships += int32(hit.Killed)
			}
		}
	}
	return ships
}

const (
	ownStarbases    = countOwn | countStarbases
	othersStarbases = countOthers | countStarbases
	oursAll         = ownStarbases | countAllKinds
	theirsAll       = othersStarbases | countAllKinds
)

func (r *Report) battleNumber(b files.Battle, column int) int32 {
	head, stacks, steps, _ := b.Decode()
	const both = countOwn | countOthers
	switch column {
	case BattleColStarbase:
		if own := r.count(stacks, ownStarbases); own != 0 {
			return own
		}
		return 2 * r.count(stacks, othersStarbases)
	case BattleColSides:
		return int32(head.SideCount)
	case BattleColOurDead, BattleColTheirDead:
		return r.lost(stacks, steps, column == BattleColOurDead)
	case BattleColOursLeft:
		return r.count(stacks, oursAll) - r.lost(stacks, steps, true)
	case BattleColTheirsLeft:
		return r.count(stacks, theirsAll) - r.lost(stacks, steps, false)
	}
	return r.count(stacks, map[int]int{
		BattleColUnits: oursAll | theirsAll, BattleColOurs: oursAll, BattleColTheirs: theirsAll, BattleColUnarmed: both | countUnarmed,
		BattleColScouts: both | countScouts, BattleColWarships: both | countWarships, BattleColBombers: both | countBombers,
		BattleColUtility: both | countUtility,
	}[column])
}

type departure int

const (
	leaves departure = iota
	delayed
	stays
)

func notDone(w *engine.Waypoint) bool { return w.Flags&engine.WaypointNotDone != 0 }

func waitsForCargo(w *engine.Waypoint, kinds int) bool {
	return slices.ContainsFunc(w.Orders[:kinds], func(order uint16) bool { return order>>engine.OrderActionShift == engine.OrderWaitForPercent })
}

// leaves tells whether a fleet leaves this year. It stays for good when it has nowhere to go or its task uses it up.
func (r *Report) leaves(f *engine.Fleet) departure {
	if len(f.Waypoints) <= 1 {
		return stays
	}
	here := &f.Waypoints[0]
	if !notDone(here) {
		return leaves
	}
	switch task := here.Task(); {
	case task == engine.TaskTransport && waitsForCargo(here, engine.CargoFuel+1), task == engine.TaskLayMines:
		return delayed
	case task == engine.TaskColonize && here.TargetKind() == engine.WaypointPlanet, task == engine.TaskMerge, task == engine.TaskScrap:
		return stays
	}
	return leaves
}

// destination is the name of the next waypoint of a fleet (fleet_destination_text).
func (r *Report) destination(f *engine.Fleet) (string, departure) {
	const delayedText = 1164
	when := r.leaves(f)
	switch when {
	case delayed:
		return r.all.c.text(delayedText), when
	case leaves:
		return r.all.c.TargetName(&f.Waypoints[1]), when
	}
	return noValue, when
}

// arrival is how long a fleet travels to its next waypoint (fleet_eta_text); years is 32000 when that is not known
// and 0 when it does not leave.
func (r *Report) arrival(f *engine.Fleet) (text string, trouble Trouble, years int16) {
	const never, yearsShort = 32000, 1165
	if r.leaves(f) != leaves {
		return noValue, NoTrouble, 0
	}
	c := *r.all.c
	c.Fleet = *f
	text, trouble = c.TravelTime(1)
	if trouble != NoTrouble {
		return text, trouble, never
	}
	fmt.Sscan(text, &years) // the long form starts with the number
	return c.text(yearsShort, years), trouble, years
}

func (r *Report) hasFuel(f *engine.Fleet) bool {
	needed, _ := r.all.c.Game.FuelNeeded(f, 0, engine.WarpOfLeg, engine.DistanceOfLeg)
	return int32(f.Fuel) >= needed
}

const noKind = -1 // of cargo

// task is what a fleet does: the task at its place while it is not done, else the one at the next waypoint
// (fleet_task_text). kind is the kind of cargo that the text is about.
// QUIRK: an order to wait for fuel does not keep the task at this place.
func (r *Report) task(f *engine.Fleet) (text string, kind int) {
	const years, ranges, step, firstTask = 5, 11, 50, 99
	at := &f.Waypoints[0]
	stay := false
	if notDone(at) {
		switch at.Task() {
		case engine.TaskTransport:
			stay = waitsForCargo(at, engine.CargoColonists+1)
		case engine.TaskColonize, engine.TaskMerge, engine.TaskScrap, engine.TaskLayMines, engine.TaskRoute:
			stay = true
		}
	}
	if !stay && len(f.Waypoints) > 1 {
		at = &f.Waypoints[1]
	}
	if !notDone(at) {
		return noValue, noKind
	}
	name := r.all.c.text(firstTask + int(at.Task()))
	switch task := at.Task(); {
	case task == engine.TaskTransport:
		return r.transport(at, name)
	case task == engine.TaskLayMines && at.PatrolWarp() < years:
		name = fmt.Sprintf("%s  %dy", name, at.PatrolWarp()+1)
	case task == engine.TaskPatrol && at.PatrolRange() < ranges:
		name = fmt.Sprintf("%s  %dly", name, (at.PatrolRange()+1)*step)
	}
	return name, noKind
}

// transport names the orders of a transport task: the one with the highest number stands for all of them.
func (r *Report) transport(w *engine.Waypoint, plain string) (string, int) {
	const noOrderText, loadOptimal = 109, 119
	if name := r.orderSet(w.Orders); name != "" {
		return name, noKind
	}
	action, kind := uint16(engine.OrderNone), 0
	for n := engine.CargoFuel; n >= 0; n-- {
		if a := w.Orders[n] >> engine.OrderActionShift; a > action {
			action, kind = a, n
		}
	}
	name := r.all.c.text(noOrderText + int(action))
	unit := "kT"
	if kind == engine.CargoFuel {
		unit = "mg"
	}
	switch action {
	case engine.OrderNone:
		return plain, noKind
	case engine.OrderLoadAll, engine.OrderUnloadAll:
		return name, kind
	case engine.OrderLoadDunnage:
		if kind == engine.CargoFuel {
			name = r.all.c.text(loadOptimal)
		}
		return name, kind
	case engine.OrderFillToPercent, engine.OrderWaitForPercent:
		unit = "%"
	case engine.OrderUnloadExact, engine.OrderSetAmount, engine.OrderSetWaypoint:
	default:
		return noValue, kind // QUIRK: "Load Exactly" has no text
	}
	return fmt.Sprintf("%s %d%s", strings.TrimSuffix(name, "..."), w.Orders[kind]&engine.OrderAmountMask, unit), kind
}

func (r *Report) orderSet(orders [5]uint16) string {
	if r.all.OrderSet != nil {
		if name := r.all.OrderSet(orders); name != "" {
			return name
		}
	}
	action := func(kind int) uint16 { return orders[kind] >> engine.OrderActionShift }
	minerals, colonists := action(0), action(engine.CargoColonists)
	if action(engine.CargoFuel) != engine.OrderLoadDunnage || action(1) != minerals || action(2) != minerals ||
		colonists != engine.OrderNone && (colonists != engine.OrderUnloadAll || minerals != engine.OrderUnloadAll) {
		return ""
	}
	switch minerals {
	case engine.OrderLoadAll:
		return FixedOrderNames()[0]
	case engine.OrderUnloadAll:
		return FixedOrderNames()[fixedUnload]
	case engine.OrderWaitForPercent:
		return FixedOrderNames()[fixedWait]
	}
	return ""
}

// ColumnChoice is a line of the menu of a heading; a line without a text is a separator.
type ColumnChoice struct {
	Text   string
	Choose func()
	Lines  []ColumnChoice // for the kinds of cargo
}

// Menu has what can be done with a column: sort by it, hide it, or show a column that is hidden (column_menu).
func (r *Report) Menu(column int) (lines []ColumnChoice) {
	const sortBy, reverse, hide, columnWord, show = 1116, 1117, 1118, 1119, 1120
	c := r.all.c
	kinds := 0
	switch {
	case r.kind == ReportPlanets && column >= PlanetColMinerals && column <= PlanetColConcentration:
		kinds = everyMineral
	case r.kind == ReportFleets && column == FleetColCargo:
		kinds = everyCargo
	}
	for n, text := range []int{sortBy, reverse} {
		line := ColumnChoice{Text: c.text(text) + r.Caption(column)}
		if kinds == 0 {
			line.Choose = func() { r.SortBy(ReportSort{column, r.Cargo, n == 0}) }
		} else {
			choose := func(cargo int, ascending bool) func() {
				return func() { r.SortBy(ReportSort{column, cargo, ascending}) }
			}
			for kind := range kinds {
				line.Lines = append(line.Lines, ColumnChoice{Text: CargoName(kind), Choose: choose(kind, n == 0)})
			}
			// QUIRK: the line about the sum of the cargo of the fleets sorts in reverse too
			line.Lines = append(line.Lines, ColumnChoice{}, ColumnChoice{Text: "Weighted Average", Choose: choose(kinds, n == 0 && kinds == everyMineral)})
		}
		lines = append(lines, line)
	}
	if column != 0 { // the names always stay
		lines = append(lines, ColumnChoice{}, ColumnChoice{Text: c.text(hide) + r.Caption(column) + c.text(columnWord), Choose: func() { r.Hidden |= 1 << column }})
	}
	for n := range r.Columns() {
		if r.Shows(n) {
			continue
		}
		if r.Hidden&(1<<n-1) == 0 {
			lines = append(lines, ColumnChoice{})
		}
		lines = append(lines, ColumnChoice{Text: c.text(show) + r.Caption(n) + c.text(columnWord), Choose: func() { r.Hidden &^= 1 << n }})
	}
	return lines
}

// defenseText writes the part of the bombs that defenses stop.
// QUIRK: 3.05% is written as 3.5%.
func defenseText(coverage float32) string {
	part := engine.F80FromFloat32(coverage)
	percent := int16(engine.F80FromFloat32(100).Mul(part).Ftol())
	rest := engine.F80FromInt32(int32(percent)).Mul(engine.F80FromFloat64(-0.01)).Add(part)
	return fmt.Sprintf("%d.%d%%", percent, int16(rest.Mul(engine.F80FromFloat64(10000)).Ftol()))
}
