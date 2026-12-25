package agent

import (
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
)

// addOrder registers a tool that gives orders. destroys marks one that can lose something of the player.
func addOrder[In, Out any](server *mcp.Server, s Place, name, description string, destroys bool, do func(*client.Client, In) (Out, error)) {
	// The answers are any, because clients may show all schemas to the model at the start, and the ones of these
	// answers would be half of that. The same answers are described at the reading tools.
	addTool(server, s, &mcp.Tool{Name: name, Description: description, Annotations: &mcp.ToolAnnotations{DestructiveHint: &destroys}}, func(in In) (out any, err error) {
		err = s.Change(func(c *client.Client) error {
			out, err = do(c, in)
			return err
		})
		return out, err
	})
}

func addFleetTools(server *mcp.Server, s Place) {
	const answer = " It answers with the fleet as it is then."
	addOrder(server, s, "set_route", "Gives an own fleet a new route: it replaces all waypoints behind number 0, which is where the fleet is. Without waypoints the fleet stays there. Look at travel_time, fuel_needed_mg and note in the answer. The tasks scrap and transfer give the fleet away for good."+answer, true, setRoute)
	addOrder(server, s, "set_waypoint_zero_task", "Sets what an own fleet does where it is now, before it leaves. The tasks scrap and transfer give the fleet away for good."+answer, true, setTaskHere)
	addOrder(server, s, "set_repeat_orders", "Sets whether an own fleet goes through its waypoints again and again."+answer, false, setRepeat)
	addOrder(server, s, "transfer_cargo", "Moves cargo at once between two things at the same place, at least one of them the player's: fleets, planets, mineral packets or salvage. What is given to others is a gift, colonists that go to a planet of another player attack it, and with space: true minerals and colonists are thrown away. It moves as much as is there and fits and tells how much that was.", true, transferCargo)
	addOrder(server, s, "merge_fleets", "Puts own fleets that are at the same place into one, which keeps its orders."+answer, false, mergeFleets)
	addOrder(server, s, "split_fleet", "Moves ships of an own fleet into a new fleet with the same orders. Cargo, fuel and damage go with the ships. It answers with both fleets.", false, splitFleet)
	addOrder(server, s, "split_all", "Makes an own fleet of every ship of a fleet. It answers with all of them, or the first 50 when there are more; list_fleets gives the rest.", false, splitAll)
	addOrder(server, s, "rename_fleet", "Gives an own fleet another name."+answer, false, renameFleet)
	addOrder(server, s, "set_fleet_battle_plan", "Sets the battle plan of an own fleet."+answer, false, setFleetPlan)
	addOrder(server, s, "set_minefield_detonation", "Sets whether an own standard minefield goes off every year, which hurts all fleets in it, also own ones, and uses up mines. Only the race trait space_demolition can do so.", true, setDetonation)
}

// commandFleet commands a fleet of the player and answers with it.
func commandFleet(c *client.Client, id int) (*engine.Fleet, error) {
	f, err := fleetByID(c, id)
	if err != nil {
		return nil, err
	}
	if f.Owner != c.Player {
		return nil, fmt.Errorf("the fleet %d belongs to another player", id)
	}
	c.Command(engine.ObjectFleet, f.ID)
	return f, nil
}

// commanded answers with the commanded fleet as it is now. err is that of the last order.
func commanded(c *client.Client, err error) (fleet, error) {
	return fleetOf(c, c.Game.FleetByID(c.ID)), err
}

type routeArgument struct {
	fleetArgument
	Waypoints []wayTo `json:"waypoints" jsonschema:"where the fleet goes, in this order"`
}

type wayTo struct {
	target
	Warp int `json:"warp,omitempty" jsonschema:"1 to 10, or 11 for a jump by stargate; chosen by the game when it is left out"`
	task
}

func setRoute(c *client.Client, in routeArgument) (out fleet, err error) {
	f, err := commandFleet(c, in.ID)
	if err != nil {
		return out, err
	}
	if len(in.Waypoints) >= client.MostWaypoints {
		return out, fmt.Errorf("a fleet can have at most %d waypoints behind number 0", client.MostWaypoints-1)
	}
	for n := len(f.Waypoints) - 1; n > 0; n = len(f.Waypoints) - 1 {
		c.Waypoint = uint16(n)
		c.DeleteWaypoint(true)
	}
	for n, w := range in.Waypoints {
		if err := addWaypoint(c, w, n == len(in.Waypoints)-1); err != nil {
			return out, fmt.Errorf("waypoint %d: %w", n+1, err)
		}
	}
	return commanded(c, nil)
}

// addWaypoint puts a waypoint behind the last one of the commanded fleet.
func addWaypoint(c *client.Client, w wayTo, last bool) error {
	at, thing, err := w.find(c)
	if err != nil {
		return err
	}
	c.Waypoint = uint16(len(c.Fleet.Waypoints) - 1)
	if !c.AddWaypointTo(at, thing) {
		return errors.New("it is where the one before it is")
	}
	c.Waypoint = uint16(len(c.Fleet.Waypoints) - 1)
	c.SetTask(engine.TaskNone) // it begins with that of the one before it
	if err := setTask(c, w.task, last); err != nil {
		return err
	}
	switch {
	case w.Warp < 0 || w.Warp > engine.WarpStargate:
		return fmt.Errorf("warp %d is not from 1 to %d", w.Warp, engine.WarpStargate)
	case w.Warp != 0:
		c.SetWarp(uint16(w.Warp))
	}
	return nil
}

var errOneTarget = errors.New("name one target: planet_id, fleet_id, map_object_id, or x and y")

// find gives the place of a target of the commanded fleet and the thing there.
func (t target) find(c *client.Client) (at engine.Point, thing client.Thing, err error) {
	var ids []int
	for _, id := range []*int{t.Planet, t.Fleet, t.MapObject, t.X} {
		if id != nil {
			ids = append(ids, *id)
		}
	}
	if len(ids) != 1 || (t.X == nil) != (t.Y == nil) {
		return at, thing, errOneTarget
	}
	switch {
	case t.Planet != nil:
		id, err := planetID(c, *t.Planet)
		if err != nil {
			return at, thing, err
		}
		return c.Game.Positions[id], client.Thing{Kind: client.NearPlanets, ID: id}, nil
	case t.Fleet != nil:
		f, err := fleetByID(c, *t.Fleet)
		if err != nil {
			return at, thing, err
		}
		if f.ID == c.Fleet.ID {
			return at, thing, errors.New("a fleet cannot follow itself")
		}
		return engine.Point{X: f.X, Y: f.Y}, client.Thing{Kind: client.NearFleets, ID: f.ID}, nil
	case t.MapObject != nil:
		o, err := objectByID(c, *t.MapObject)
		if err != nil {
			return at, thing, err
		}
		return engine.Point{X: o.X, Y: o.Y}, client.Thing{Kind: client.NearMapObjects, ID: o.IDKind}, nil
	}
	const first = engine.UniverseOrigin
	last := first + (int(c.Game.Header.UniverseSize)+1)*engine.UniverseSizeUnit
	if x, y := *t.X, *t.Y; min(x, y) < first || max(x, y) > last {
		return at, thing, fmt.Errorf("x and y go from %d to %d", first, last)
	}
	at = engine.Point{X: uint16(*t.X), Y: uint16(*t.Y)}
	if id := c.Game.PlanetAt(at.X, at.Y); id != engine.None {
		return at, client.Thing{Kind: client.NearPlanets, ID: id}, nil
	}
	return at, client.Thing{ID: engine.None}, nil
}

func objectByID(c *client.Client, id int) (*engine.MapObject, error) {
	if id >= 0 && id < int(engine.None) {
		if o := c.Game.MapObjectByID(uint16(id)); o != nil {
			return o, nil
		}
	}
	return nil, fmt.Errorf("no map object with the id %d is known", id)
}

// setTask gives the selected waypoint, which has none, a task. last tells whether the route ends there.
func setTask(c *client.Client, t task, last bool) error {
	if t.Task == "" {
		t.Task = taskNames[engine.TaskNone]
	}
	n, err := number("task", t.Task, taskNames)
	if err != nil {
		return err
	}
	c.SetTask(uint16(n))
	rest := t // what does not belong to the task stays in it
	rest.Task = ""
	switch n {
	case engine.TaskTransport:
		orders, err := cargoOrders(t.Cargo)
		if err != nil {
			return err
		}
		c.SetOrders(orders)
		rest.Cargo = nil
	case engine.TaskLayMines:
		if t.MineYears < 0 || t.MineYears > mineYearsForever {
			return fmt.Errorf("mine_years goes from 1 to %d", mineYearsForever)
		}
		if t.MineYears == 0 && !last {
			return errors.New("a fleet that is to go on needs mine_years")
		}
		c.SetTaskOption(uint16((t.MineYears + mineYearsForever) % (mineYearsForever + 1)))
		rest.MineYears = 0
	case engine.TaskPatrol:
		line := t.PatrolRange/patrolStep - 1
		if t.PatrolRange == 0 {
			line = patrolLines + 1
		} else if line < 0 || line >= patrolLines || t.PatrolRange%patrolStep != 0 {
			return fmt.Errorf("patrol_range_light_years is %d, %d and so on to %d", patrolStep, 2*patrolStep, patrolLines*patrolStep)
		}
		if t.PatrolWarp < 0 || t.PatrolWarp >= engine.WarpStargate {
			return errors.New("patrol_warp goes from 1 to 10")
		}
		c.SetTaskOption(uint16(line))
		c.SetPatrolWarp(uint16(t.PatrolWarp))
		rest.PatrolRange, rest.PatrolWarp = 0, 0
	case engine.TaskTransfer:
		line, err := otherPlayer(c, t.NewOwner)
		if err != nil {
			return fmt.Errorf("new_owner: %w", err)
		}
		c.SetTaskOption(uint16(line))
		rest.NewOwner = 0
	case engine.TaskMerge:
		w := &c.Fleet.Waypoints[c.Waypoint]
		if other := c.Game.FleetByID(w.TargetID); w.TargetKind() != engine.WaypointFleet || other == nil || other.Owner != c.Player {
			return errors.New("to merge the waypoint must lead to another fleet of the player")
		}
	}
	if !reflect.DeepEqual(rest, task{}) {
		return fmt.Errorf("the task %s does not take all of these options", t.Task)
	}
	return nil
}

func cargoOrders(wanted map[string]cargoOrder) (orders [5]uint16, err error) {
	const mostPercent = 100
	if len(wanted) == 0 {
		return orders, errors.New("the task transport needs cargo_orders")
	}
	for name, order := range wanted {
		kind, err := number("kind of cargo", name, cargoKinds)
		if err != nil {
			return orders, err
		}
		action, err := number("cargo action", order.Action, cargoActions)
		if err != nil {
			return orders, err
		}
		most := 0
		if amount, percent := client.NeedsAmount(uint16(action)); percent {
			most = mostPercent
		} else if amount {
			most = client.MostAmount
		}
		if order.Amount < 0 || order.Amount > most {
			return orders, fmt.Errorf("the amount for %s of %s goes from 0 to %d", order.Action, name, most)
		}
		orders[kind] = uint16(action<<engine.OrderActionShift | order.Amount)
	}
	return orders, nil
}

type taskArgument struct {
	fleetArgument
	task
}

func setTaskHere(c *client.Client, in taskArgument) (out fleet, err error) {
	if _, err = commandFleet(c, in.ID); err != nil {
		return out, err
	}
	c.Waypoint = 0
	c.SetTask(engine.TaskNone)
	if err := setTask(c, in.task, len(c.Fleet.Waypoints) == 1); err != nil {
		return out, err
	}
	return commanded(c, nil)
}

type repeatArgument struct {
	fleetArgument
	Repeat bool `json:"repeat" jsonschema:"whether the orders are repeated"`
}

func setRepeat(c *client.Client, in repeatArgument) (out fleet, err error) {
	if _, err = commandFleet(c, in.ID); err != nil {
		return out, err
	}
	c.SetRepeat(in.Repeat)
	return commanded(c, nil)
}

type planArgument struct {
	fleetArgument
	Plan int `json:"battle_plan" jsonschema:"the number of the plan as get_battle_plans gives it"`
}

func setFleetPlan(c *client.Client, in planArgument) (out fleet, err error) {
	if _, err = commandFleet(c, in.ID); err != nil {
		return out, err
	}
	if in.Plan < 0 || in.Plan >= len(c.Game.BattlePlans[c.Player]) {
		return out, fmt.Errorf("there is no battle plan %d", in.Plan)
	}
	c.SetBattlePlan(uint8(in.Plan))
	return commanded(c, nil)
}

type nameArgument struct {
	fleetArgument
	Name string `json:"name" jsonschema:"at most 31 letters, digits or signs of the Latin-1 set"`
}

const mostNameLetters = 31

// checkName tells whether the game can keep a name.
func checkName(name string) error {
	if n := len([]rune(name)); n == 0 || n > mostNameLetters {
		return fmt.Errorf("a name has 1 to %d letters", mostNameLetters)
	}
	return checkLetters(name)
}

func checkLetters(text string) error {
	for _, r := range text {
		if r < ' ' || r > 'ÿ' {
			return fmt.Errorf("%q cannot be written in this game: only the Latin-1 set can", r)
		}
	}
	return nil
}

func renameFleet(c *client.Client, in nameArgument) (out fleet, err error) {
	if _, err = commandFleet(c, in.ID); err != nil {
		return out, err
	}
	if err = checkName(in.Name); err != nil {
		return out, err
	}
	return commanded(c, c.Rename(in.Name))
}

type mergeArgument struct {
	fleetArgument
	Others []int `json:"other_fleet_ids" jsonschema:"the fleets that go into it and are gone then"`
}

func mergeFleets(c *client.Client, in mergeArgument) (out fleet, err error) {
	f, err := commandFleet(c, in.ID)
	if err != nil {
		return out, err
	}
	chosen, here := []uint16{f.ID}, c.MergeChoice()
	for _, id := range in.Others {
		if id < 0 || id >= int(engine.None) || !slices.Contains(here, uint16(id)) {
			return out, fmt.Errorf("%d is no own fleet at the place of fleet %d", id, in.ID)
		}
		if slices.Contains(chosen, uint16(id)) {
			return out, fmt.Errorf("the fleet %d is named twice", id)
		}
		chosen = append(chosen, uint16(id))
	}
	if len(chosen) == 1 {
		return out, errors.New("other_fleet_ids is empty")
	}
	if !c.CanMerge() {
		return out, errors.New("there are too many ships here for one fleet")
	}
	return commanded(c, c.Merge(chosen))
}

type fleets struct {
	Fleets []fleet `json:"fleets"`
}

// ownFleets are the ids of the player's fleets.
func ownFleets(c *client.Client) (ids []uint16) {
	for _, f := range c.Game.Fleets {
		if f.Owner == c.Player {
			ids = append(ids, f.ID)
		}
	}
	return ids
}

// withNew answers with the commanded fleet and those that were not there before.
func withNew(c *client.Client, before []uint16, err error) (fleets, error) {
	out := fleets{[]fleet{fleetOf(c, c.Game.FleetByID(c.ID))}}
	for _, id := range ownFleets(c) {
		if !slices.Contains(before, id) {
			out.Fleets = append(out.Fleets, fleetOf(c, c.Game.FleetByID(id)))
		}
	}
	return out, err
}

type splitArgument struct {
	fleetArgument
	Ships []shipsToMove `json:"ships" jsonschema:"what goes into the new fleet"`
}

type shipsToMove struct {
	Design int `json:"design" jsonschema:"the number of the design as get_fleet gives it"`
	Count  int `json:"count" jsonschema:"how many ships of it"`
}

func splitFleet(c *client.Client, in splitArgument) (out fleets, err error) {
	f, err := commandFleet(c, in.ID)
	if err != nil {
		return out, err
	}
	if !c.CanSplit() {
		return out, errors.New("the fleet has a single ship, or the player has all the fleets that there can be")
	}
	if len(in.Ships) == 0 {
		return out, errors.New("ships is empty")
	}
	before := ownFleets(c)
	t := c.OpenSplit(f.ID)
	for _, ships := range in.Ships {
		if !slices.Contains(t.Designs(), ships.Design) || ships.Count < 1 || ships.Count > int(t.Sides[0].Fleet.ShipCount[ships.Design]) {
			return out, fmt.Errorf("the fleet has no %d ships of design %d to give", ships.Count, ships.Design)
		}
		t.MoveShips(1, ships.Design, int16(ships.Count))
	}
	if t.Sides[0].Fleet.ShipCount == [engine.ShipDesignsPerPlayer]uint16{} {
		return out, errors.New("a ship must stay in the fleet")
	}
	return withNew(c, before, t.Accept())
}

// splitAll answers in short, because there can be hundreds of new fleets.
func splitAll(c *client.Client, in fleetArgument) (out list[fleetLine], err error) {
	if _, err = commandFleet(c, in.ID); err != nil {
		return out, err
	}
	if !c.CanSplitAll() {
		return out, errors.New("the fleet has a single ship, or there would be more fleets than a player can have")
	}
	before := ownFleets(c)
	err = c.SplitAll()
	each := slices.DeleteFunc(ownFleets(c), func(id uint16) bool { return id != c.ID && slices.Contains(before, id) })
	return cut(each, page{}, func(id uint16) fleetLine { return fleetLineOf(c, c.Game.FleetByID(id)) }), err
}

type detonateArgument struct {
	ID       int  `json:"map_object_id" jsonschema:"the minefield as list_map_objects gives it"`
	Detonate bool `json:"detonate" jsonschema:"whether it goes off every year"`
}

func setDetonation(c *client.Client, in detonateArgument) (out mapObject, err error) {
	o, err := objectByID(c, in.ID)
	if err != nil {
		return out, err
	}
	if !c.CanDetonate(o) {
		return out, fmt.Errorf("the player cannot detonate the map object %d", in.ID)
	}
	err = c.Detonate(o.IDKind, in.Detonate)
	return mapObjectOf(c, o), err
}

type transferArgument struct {
	From   store `json:"from" jsonschema:"what gives the cargo"`
	To     store `json:"to" jsonschema:"what gets it"`
	Amount cargo `json:"amount" jsonschema:"how much of each kind is to be moved"`
}

// store is what can hold cargo.
type store struct {
	Planet *int `json:"planet_id,omitempty" jsonschema:"a planet"`
	Fleet  *int `json:"fleet_id,omitempty" jsonschema:"a fleet"`
	Packet *int `json:"map_object_id,omitempty" jsonschema:"a mineral packet or salvage; it holds minerals only"`
	Space  bool `json:"space,omitempty" jsonschema:"only for to: throws the cargo of a fleet in deep space away"`
}

type transferred struct {
	Moved    cargo   `json:"moved" jsonschema:"what was really moved"`
	Complete bool    `json:"all_moved" jsonschema:"false when less was there, or less did fit, than was asked for"`
	Fleets   []fleet `json:"fleets" jsonschema:"the own fleets that took part, as they are now"`
}

// held is a thing that a store names.
type held struct {
	kind, id uint16
	at       engine.Point
	owner    uint16
	open     bool // everybody may take minerals from it
}

func (s store) find(c *client.Client) (h held, err error) {
	named := 0
	for _, there := range []bool{s.Planet != nil, s.Fleet != nil, s.Packet != nil, s.Space} {
		if there {
			named++
		}
	}
	switch {
	case named != 1:
		return h, errors.New("name one thing: planet_id, fleet_id, map_object_id or space")
	case s.Planet != nil:
		id, err := planetID(c, *s.Planet)
		if err != nil {
			return h, err
		}
		p := c.Game.PlanetByID(id)
		if p == nil {
			return h, fmt.Errorf("nothing is known of the planet %d", id)
		}
		return held{engine.ObjectPlanet, id, c.Game.Positions[id], p.Owner, p.Owner == engine.None}, nil
	case s.Fleet != nil:
		f, err := fleetByID(c, *s.Fleet)
		if err != nil {
			return h, err
		}
		return held{engine.ObjectFleet, f.ID, engine.Point{X: f.X, Y: f.Y}, f.Owner, false}, nil
	case s.Packet != nil:
		o, err := objectByID(c, *s.Packet)
		if err != nil {
			return h, err
		}
		if o.Kind() != engine.KindPacket {
			return h, fmt.Errorf("the map object %d holds no minerals", o.IDKind)
		}
		return held{engine.ObjectMapObject, o.IDKind, engine.Point{X: o.X, Y: o.Y}, engine.None, true}, nil
	}
	return held{kind: engine.ObjectSpace, id: engine.None, owner: engine.None}, nil
}

func transferCargo(c *client.Client, in transferArgument) (out transferred, err error) {
	from, err := in.From.find(c)
	if err != nil {
		return out, fmt.Errorf("from: %w", err)
	}
	to, err := in.To.find(c)
	if err != nil {
		return out, fmt.Errorf("to: %w", err)
	}
	amounts := [5]int{in.Amount.Ironium, in.Amount.Boranium, in.Amount.Germanium, in.Amount.Colonists, in.Amount.Fuel}
	const most = 1 << 30
	switch {
	case slices.Min(amounts[:]) < 0 || slices.Max(amounts[:]) > most || amounts == [5]int{}:
		return out, errors.New("the amounts must be above 0")
	case to.kind == engine.ObjectSpace && from.kind != engine.ObjectFleet, from.kind == engine.ObjectSpace:
		return out, errors.New("only a fleet can throw cargo away, and nothing comes back")
	case from.owner != c.Player && to.owner != c.Player:
		return out, errors.New("neither of the two belongs to the player")
	case from.owner != c.Player && !from.open:
		return out, errors.New("nothing can be taken from another player")
	case from.owner != c.Player && amounts[engine.CargoColonists] != 0:
		return out, errors.New("there are no colonists to be taken")
	case from.kind == to.kind && from.id == to.id:
		return out, errors.New("from and to are the same")
	case to.kind != engine.ObjectSpace && from.at != to.at:
		return out, errors.New("the two are not at the same place")
	case (from.kind == engine.ObjectMapObject || to.kind == engine.ObjectMapObject) && amounts[engine.CargoColonists]+amounts[engine.CargoFuel] != 0:
		return out, errors.New("a packet or salvage holds minerals only")
	}
	// The thing that gives the order stands first.
	first, second, taker := from, to, 1
	if from.owner != c.Player {
		first, second, taker = to, from, 0
	}
	c.Command(first.kind, first.id)
	if to.kind == engine.ObjectSpace && (c.Fleet.PlanetID != engine.None || !c.CanJettison()) {
		return out, errors.New("cargo can only be thrown away in deep space where no packet or salvage is: name the planet or the packet")
	}
	t := c.OpenTransfer(first.kind, first.id, second.kind, second.id)
	moved := [5]int{}
	for kind, amount := range amounts {
		moved[kind] = int(t.Move(taker, kind, int32(amount)))
	}
	if moved == [5]int{} {
		return out, errors.New("nothing can be moved: there is none of it, or no room")
	}
	err = t.Accept()
	out = transferred{Moved: cargo{moved[0], moved[1], moved[2], moved[3], moved[4]}, Complete: moved == amounts, Fleets: []fleet{}}
	for _, h := range []held{from, to} {
		if h.kind == engine.ObjectFleet && h.owner == c.Player {
			out.Fleets = append(out.Fleets, fleetOf(c, c.Game.FleetByID(h.id)))
		}
	}
	return out, err
}
