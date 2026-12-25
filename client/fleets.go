package client

import (
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const (
	MostAmount        = 4000 // of a transport order, in kT or mg
	mostPercent       = 100
	defaultMineYears  = 4 + 1 // the line "indefinitely"
	firstTaskText     = 99
	firstActionText   = 109
	optimalFuelText   = 119
	noneText          = 605
	patrolStep        = 50 // light years
	patrolRanges      = 11
	mineYears         = 5
	fromFuelToCargo   = 1 // the lines of the list of cargo: fuel, then the kinds in their order
	tasks             = engine.TaskTransfer + 1
	transportActions  = engine.OrderSetWaypoint + 1
	fixedUnload       = 1 // of FixedOrderNames
	fixedWait         = 2
	fixedClear        = 3
	mostFleetsOfShips = 32767
)

func (c *Client) waypoint() *engine.Waypoint { return &c.Fleet.Waypoints[c.Waypoint] }

// TaskNames lists what a fleet can do at a waypoint, by the number of the task.
func (c *Client) TaskNames() []string { return c.texts(firstTaskText, tasks) }

func (c *Client) texts(first, count int) (lines []string) {
	for n := range count {
		lines = append(lines, c.text(first+n))
	}
	return lines
}

// SetTask gives the selected waypoint a task with its first parameters (pick_waypoint_task). A merge aims at a fleet at the place
// when it does not yet.
func (c *Client) SetTask(task uint16) {
	w := c.waypoint()
	if w.Task() == task {
		return
	}
	w.SetTask(task)
	w.Orders = [5]uint16{}
	switch task {
	case engine.TaskLayMines:
		w.Orders[0] = defaultMineYears
	case engine.TaskMerge:
		if w.TargetKind() == engine.WaypointFleet {
			break
		}
		if other := c.fleetToMergeWith(place(w)); other != nil {
			setTarget(w, place(w), NearFleets, other.ID)
		}
	}
	c.writeFleet()
}

// fleetToMergeWith is a fleet of the player at a place: the first one that waits and has the design that the commanded fleet has most
// of, else the last that has that design or takes the place of one with further orders because it waits itself.
func (c *Client) fleetToMergeWith(at engine.Point) (best *engine.Fleet) {
	slot := 0
	for n := range c.Fleet.ShipCount {
		if c.Fleet.Ships(slot) < c.Fleet.Ships(n) {
			slot = n
		}
	}
	for _, f := range c.Game.Fleets {
		if f.X != at.X || f.Y != at.Y || f.Owner != c.Player || f.Flags&engine.FleetEmpty != 0 || f.ID == c.Fleet.ID {
			continue
		}
		waits := len(f.Waypoints) == 1
		if f.Ships(slot) > 0 {
			best = f
			if waits {
				break
			}
		} else if best == nil || len(best.Waypoints) > 1 && waits {
			best = f
		}
	}
	return best
}

// TaskOptions lists what can be chosen for a patrol, a transfer or the laying of mines, and which line is chosen.
func (c *Client) TaskOptions() (lines []string, chosen int) {
	const within, anyEnemy, forYears, forever = 1188, 1189, 884, 885
	w := c.waypoint()
	switch w.Task() {
	case engine.TaskPatrol:
		for n := range patrolRanges {
			lines = append(lines, c.text(within, (n+1)*patrolStep))
		}
		// QUIRK: for the host the eleventh line, "within 550 l.y.", means any enemy too (engine.PatrolRangeEverywhere).
		return append(lines, c.text(anyEnemy)), int(w.PatrolRange())
	case engine.TaskTransfer:
		for player := range uint16(c.Game.Header.PlayerCount) {
			if player != c.Player {
				lines = append(lines, c.PlayerName(player, NameForm{Start: true, Plural: true, Article: true}))
			}
		}
	case engine.TaskLayMines:
		for n := range mineYears {
			s := 's'
			if n == 0 {
				s = ' '
			}
			lines = append(lines, c.text(forYears, n+1, s))
		}
		lines = append(lines, c.text(forever))
	default:
		return nil, 0
	}
	return lines, int(w.Orders[0])
}

// SetTaskOption chooses a line of TaskOptions.
func (c *Client) SetTaskOption(line uint16) {
	w := c.waypoint()
	switch w.Task() {
	case engine.TaskPatrol:
		w.SetPatrolRange(line)
	case engine.TaskTransfer:
		w.Orders[0] = line
	case engine.TaskLayMines:
		w.Orders[0], w.Orders[1] = line, line
	}
	c.writeFleet()
}

// CargoLines is how many kinds of cargo the list for a transport has: fuel, and the others when the fleet can carry
// them. CargoOfLine is the kind of a line.
func (c *Client) CargoLines() int {
	if c.Game.FleetCargoCapacity(&c.Fleet) != 0 {
		return engine.CargoFuel + fromFuelToCargo
	}
	return fromFuelToCargo
}

func CargoOfLine(line int) int {
	if line == 0 {
		return engine.CargoFuel
	}
	return line - fromFuelToCargo
}

// FirstOrdered is the line of the first kind of cargo with an order, fuel when there is none.
func (c *Client) FirstOrdered() int {
	for line := range c.CargoLines() {
		if action, _ := c.CargoOrder(CargoOfLine(line)); action != engine.OrderNone {
			return line
		}
	}
	return 0
}

// CargoOrder is what the selected waypoint says for a kind of cargo.
func (c *Client) CargoOrder(kind int) (action, amount uint16) {
	order := c.waypoint().Orders[kind]
	return order >> engine.OrderActionShift, order & engine.OrderAmountMask
}

// ActionNames lists what can be done with a kind of cargo.
func (c *Client) ActionNames(kind int) []string {
	lines := c.texts(firstActionText, transportActions)
	if kind == engine.CargoFuel {
		lines[engine.OrderLoadDunnage] = c.text(optimalFuelText)
	}
	return lines
}

// NeedsAmount tells whether an action has an amount, and whether that is a percentage.
func NeedsAmount(action uint16) (amount, percent bool) {
	percent = action == engine.OrderFillToPercent || action == engine.OrderWaitForPercent
	return action > engine.OrderUnloadAll && action != engine.OrderLoadDunnage, percent
}

// SetCargoAction changes the action for a kind of cargo; the amount stays.
func (c *Client) SetCargoAction(kind int, action uint16) {
	setAction(&c.waypoint().Orders[kind], action)
	c.writeFleet()
}

func setAction(order *uint16, action uint16) {
	*order = *order&engine.OrderAmountMask | action<<engine.OrderActionShift
}

// SetCargoAmount changes the amount for a kind of cargo. It answers what was stored: at most 100 percent or MostAmount.
func (c *Client) SetCargoAmount(kind, typed int) int {
	action, _ := c.CargoOrder(kind)
	most := MostAmount
	if _, percent := NeedsAmount(action); percent {
		most = mostPercent
	}
	value := min(max(typed, 0), most)
	order := &c.waypoint().Orders[kind]
	*order = *order&^engine.OrderAmountMask | uint16(value)
	c.writeFleet()
	return value
}

// FixedOrderNames are the ready-made transport orders of the program.
func FixedOrderNames() []string { return []string{"QuikLoad", "QuikDrop", "WaitLoad", "Clear"} }

// SetFixedOrders gives the selected waypoint one of the ready-made transport orders.
func (c *Client) SetFixedOrders(n int) {
	orders := &c.waypoint().Orders
	if n == fixedClear {
		*orders = [5]uint16{}
		c.writeFleet()
		return
	}
	minerals, colonists := uint16(engine.OrderLoadAll), uint16(engine.OrderNone)
	if n == fixedUnload {
		minerals, colonists = engine.OrderUnloadAll, engine.OrderUnloadAll
	}
	for kind := range engine.Minerals {
		if n == fixedWait {
			orders[kind] = engine.OrderWaitForPercent<<engine.OrderActionShift | mostPercent
		} else {
			setAction(&orders[kind], minerals)
		}
	}
	setAction(&orders[engine.CargoColonists], colonists)
	setAction(&orders[engine.CargoFuel], engine.OrderLoadDunnage)
	c.writeFleet()
}

// SetOrders gives the selected waypoint a set of transport orders of the player.
func (c *Client) SetOrders(orders [5]uint16) {
	c.waypoint().Orders = orders
	c.writeFleet()
}

// SetWarp sets the warp of the selected waypoint, SetPatrolWarp that of a patrol there.
func (c *Client) SetWarp(warp uint16) {
	c.waypoint().SetWarp(warp)
	c.writeFleet()
}

func (c *Client) SetPatrolWarp(warp uint16) {
	c.waypoint().SetPatrolWarp(warp)
	c.writeFleet()
}

// SetRepeat sets whether the commanded fleet repeats its orders.
func (c *Client) SetRepeat(on bool) {
	c.Fleet.Flags &^= engine.FleetRepeatsOrders
	if on {
		c.Fleet.Flags |= engine.FleetRepeatsOrders
	}
	c.writeFleet()
}

// SetBattlePlan sets the plan of the commanded fleet.
func (c *Client) SetBattlePlan(plan uint8) {
	c.Fleet.BattlePlan = plan
	c.writeFleet()
}

// Targets lists what the selected waypoint can lead to: the planet, or the place in space with Kind 0, then the other fleets and the
// map objects there. checked is the line of the present one, or -1.
func (c *Client) Targets() (things []Thing, checked int) {
	const most = 98 // the menu has 100 lines with those between the kinds
	w := c.waypoint()
	at := place(w)
	things, checked = append(things, Thing{0, None}), -1
	if id := c.Game.PlanetAt(at.X, at.Y); id != None {
		things[0] = Thing{NearPlanets, id}
	}
	if kind := w.TargetKind(); kind == engine.WaypointPlanet || kind == engine.WaypointSpace {
		checked = 0
	}
	for _, f := range c.Game.Fleets {
		if f.X == at.X && f.Y == at.Y && f.ID != c.Fleet.ID && len(things) < most {
			if w.TargetKind() == engine.WaypointFleet && w.TargetID == f.ID {
				checked = len(things)
			}
			things = append(things, Thing{NearFleets, f.ID})
		}
	}
	for _, o := range c.Game.MapObjects {
		if o.X == at.X && o.Y == at.Y && len(things) < most {
			things = append(things, Thing{NearMapObjects, o.IDKind})
		}
	}
	return things, checked
}

// SetTarget lets the selected waypoint lead to one of Targets.
func (c *Client) SetTarget(t Thing) {
	kind := t.Kind
	if kind == 0 {
		kind = NearWaypoints // as flag of a waypoint that is empty space
	}
	setTarget(c.waypoint(), place(c.waypoint()), kind, t.ID)
	c.writeFleet()
}

// Rename gives the commanded fleet another name.
func (c *Client) Rename(name string) error {
	if name == c.FleetName(c.Fleet.ID) {
		return nil
	}
	defer c.reselect()
	return c.Do(files.FleetNameOrder{Fleet: c.Fleet.ID, Kind: engine.ObjectFleet, Name: string(Bytes(name))})
}

// shipCount counts the ships of a fleet.
func shipCount(f *engine.Fleet) (ships int32) {
	for slot := range f.ShipCount {
		ships += int32(max(f.Ships(slot), 0))
	}
	return ships
}

// CanSplit tells whether ships of the commanded fleet can become a new one, CanSplitAll whether each can.
func (c *Client) CanSplit() bool {
	return c.Me().FleetCount() != engine.MaxFleetsPerPlayer && shipCount(&c.Fleet) > 1
}

func (c *Client) CanSplitAll() bool {
	ships := shipCount(&c.Fleet)
	return ships > 1 && int32(c.Me().FleetCount())+ships-1 <= engine.MaxFleetsPerPlayer
}

// SplitAll makes a fleet of each ship of the commanded fleet but the first (split_fleet).
func (c *Client) SplitAll() error {
	defer c.reselect()
	f, first := c.Game.FleetByID(c.Fleet.ID), true
	for slot := range f.ShipCount {
		for left := f.Ships(slot); left > 0; left-- {
			if first {
				first = false
				continue
			}
			fewer, created := f.ShipCount, c.split(f)
			fewer[slot]--
			if err := c.moveShips(f, fewer, created.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// MergeChoice lists the fleets of the player at the place of the commanded one.
func (c *Client) MergeChoice() (fleets []uint16) {
	for _, f := range c.Game.Fleets {
		if f.Owner == c.Player && f.Flags&engine.FleetEmpty == 0 && f.X == c.Fleet.X && f.Y == c.Fleet.Y {
			fleets = append(fleets, f.ID)
		}
	}
	return fleets
}

// CanMerge tells whether there is another fleet here and all ships fit into one.
func (c *Client) CanMerge() bool {
	fleets, ships := c.MergeChoice(), int32(0)
	for _, id := range fleets {
		ships += shipCount(c.Game.FleetByID(id))
	}
	return len(fleets) != 1 && ships <= mostFleetsOfShips-int32(len(fleets))
}

// Merge puts fleets of MergeChoice together, into the commanded one or, when it is not chosen, the first.
func (c *Client) Merge(chosen []uint16) error {
	if len(chosen) < 2 {
		return nil
	}
	self := chosen[0]
	if slices.Contains(chosen, c.Fleet.ID) {
		self = c.Fleet.ID
	}
	if self != c.Fleet.ID {
		c.Show(engine.ObjectFleet, self)
	}
	order := files.MergeFleetsOrder{Fleets: []uint16{self}}
	for _, id := range chosen {
		if id != self {
			order.Fleets = append(order.Fleets, id)
		}
	}
	defer c.reselect()
	var err error
	c.whileFleetsChange(func() { err = c.Do(order) })
	return err
}

// ThingsHere lists the other fleets, then the packets and salvage where the commanded thing is (nth_object_at_place).
func (c *Client) ThingsHere() (things []Thing) {
	for _, f := range c.Game.Fleets {
		if c.HasPlanet() && f.PlanetID == c.ID || c.HasFleet() && f.ID != c.ID && f.PlanetID == c.Fleet.PlanetID && f.X == c.At.X && f.Y == c.At.Y {
			things = append(things, Thing{NearFleets, f.ID})
		}
	}
	for _, o := range c.Game.MapObjects {
		if o.Kind() == engine.KindPacket && o.X == c.At.X && o.Y == c.At.Y {
			things = append(things, Thing{NearMapObjects, o.IDKind})
		}
	}
	return things
}

// OpenTransferWith begins to move cargo between the commanded thing and one of ThingsHere.
func (c *Client) OpenTransferWith(t Thing) *Transfer {
	kind := uint16(engine.ObjectFleet)
	if t.Kind == NearMapObjects {
		kind = engine.ObjectMapObject
	}
	return c.OpenTransfer(c.Kind, c.ID, kind, t.ID)
}

// OpenJettison begins to move cargo between the commanded fleet and the planet or the space where it is; nil when a packet is there.
func (c *Client) OpenJettison() *Transfer {
	if c.Fleet.PlanetID != None {
		return c.OpenTransfer(engine.ObjectFleet, c.ID, engine.ObjectPlanet, c.Fleet.PlanetID)
	}
	if !c.CanJettison() {
		return nil
	}
	return c.OpenTransfer(engine.ObjectFleet, c.ID, engine.ObjectSpace, None)
}

// CanJettison: a fleet at a packet cannot throw anything away.
func (c *Client) CanJettison() bool {
	return c.Fleet.PlanetID != None || !slices.ContainsFunc(c.Game.MapObjects, func(o *engine.MapObject) bool {
		return o.Kind() == engine.KindPacket && o.X == c.Fleet.X && o.Y == c.Fleet.Y
	})
}

// DamagePercent is how much of the armor of a design in a fleet is gone.
func DamagePercent(f *engine.Fleet, slot int) int {
	const perPercent = 500
	d := int(f.Damage[slot])
	return ((d>>engine.FleetDamageShift)*(d&engine.FleetDamagePercentMask) + perPercent/2) / perPercent
}

// DistanceText writes how far two places are from each other.
func (c *Client) DistanceText(from, to engine.Point) string {
	const lightYears, pointAt = 847, 100
	hundredths := int(engine.DistanceBetween(from.X, from.Y, to.X, to.Y)*pointAt + 0.5)
	number := fmt.Sprintf("%d.%02d", hundredths/pointAt, hundredths%pointAt)
	return number + c.text(lightYears)[len("%03ld "):]
}

// Trouble is what is wrong with a route.
type Trouble int

const (
	NoTrouble Trouble = iota
	NeverThere
	MaybeTrouble
)

// TravelTime tells how many years the first legs of the route of the commanded fleet take, or why it does not get there
// (route_time_text).
func (c *Client) TravelTime(legs int) (string, Trouble) {
	const inYears, never, danger, unload, uncertain, gateSpeed = 800, 801, 804, 805, 806, 8000
	years := 0
	for leg := range legs {
		from, to := place(&c.Fleet.Waypoints[leg]), place(&c.Fleet.Waypoints[leg+1])
		warp := int(c.Fleet.Waypoints[leg+1].Warp())
		speed := warp * warp
		if warp == 0 {
			return c.text(never), NeverThere
		}
		if warp >= engine.WarpStargate {
			speed = gateSpeed
			switch jump := c.Game.CheckJump(&c.Fleet, from, to); {
			case jump == engine.JumpUnknown:
				return c.text(uncertain), MaybeTrouble
			case jump == engine.JumpNever:
				return c.text(never), NeverThere
			case jump&engine.JumpDanger != 0:
				return c.text(danger), MaybeTrouble
			case jump&engine.JumpUnload != 0:
				return c.text(unload), MaybeTrouble
			}
		}
		distance := int(engine.DistanceBetween(from.X, from.Y, to.X, to.Y))
		years += max(1, (distance+speed-1)/speed)
	}
	return plural(c.text(inYears, years), years), NoTrouble
}

// TaskNote is what the program remarks on the task of the selected waypoint. warning tells whether it may go wrong.
func (c *Client) TaskNote() (note string, warning bool) {
	const (
		cannotColonize, dismantled, scrapped, rememberColonists = 35, 36, 37, 218
		noRobots, notMineable, noPods, minesPerYear, unknown    = 222, 225, 226, 229, 239
		noFleet                                                 = 1218
	)
	w := c.waypoint()
	switch w.Task() {
	case engine.TaskScrap:
		return c.text(scrapped), true
	case engine.TaskMerge:
		if w.TargetKind() != engine.WaypointFleet {
			return c.text(noFleet), true
		}
	case engine.TaskLayMines:
		if mines := c.Game.MinesLaid(&c.Fleet, engine.AllMines); mines > 0 {
			return c.text(minesPerYear, mines), true
		}
		return c.text(noPods), true
	case engine.TaskColonize:
		switch {
		case !c.canColonize():
			return c.text(cannotColonize), true
		case c.Fleet.Cargo[engine.CargoColonists] == 0:
			return c.text(rememberColonists), true
		}
		return c.text(dismantled), false
	case engine.TaskRemoteMining:
		p := c.minedPlanet()
		switch {
		case c.Game.FleetMiningRate(&c.Fleet) <= 0:
			return c.text(noRobots), true
		case p == nil || p.Owner != None && !(p.Owner == c.Fleet.Owner && c.Me().PrimaryTrait() == engine.TraitAlternateReality):
			return c.text(notMineable), false
		case p.InfoLevel <= 1:
			return c.text(unknown), true
		}
	}
	return "", false
}

func (c *Client) minedPlanet() *engine.Planet {
	if w := c.waypoint(); w.TargetKind() == engine.WaypointPlanet {
		return c.Game.PlanetByID(w.TargetID)
	}
	return nil
}

// RemoteOutput is what the commanded fleet will mine at the selected waypoint in a year; ok is false when TaskNote tells why not.
func (c *Client) RemoteOutput() (mined [engine.Minerals]int32, ok bool) {
	if note, _ := c.TaskNote(); c.waypoint().Task() != engine.TaskRemoteMining || note != "" {
		return mined, false
	}
	return c.Game.MineralOutput(c.minedPlanet(), c.Game.FleetMiningRate(&c.Fleet), nil, false), true
}

func (c *Client) canColonize() bool {
	const colonizer, orbitalConstruction = 0, 1
	for slot := range c.Fleet.ShipCount {
		if c.Fleet.Ships(slot) <= 0 {
			continue
		}
		d := &c.Game.ShipDesigns[c.Fleet.Owner][slot]
		for _, part := range d.Slots[:d.SlotCount] {
			if part.Category == engine.PartsMechanical && (part.Item == colonizer || part.Item == orbitalConstruction) {
				return true
			}
		}
	}
	return false
}
