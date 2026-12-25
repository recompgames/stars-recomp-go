package turn

import (
	"errors"
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// Rejected is an order that could not be carried out.
type Rejected struct {
	Player uint16
	Number int // in the log, from 0
	Err    error
}

func (r Rejected) Error() string {
	return fmt.Sprintf("turn: order %d of player %d: %v", r.Number, r.Player, r.Err)
}
func (r Rejected) Unwrap() error { return r.Err }

var (
	errNoFleet    = errors.New("no such fleet")
	errNoPlanet   = errors.New("no such planet")
	errNoObject   = errors.New("no such map object")
	errNoWaypoint = errors.New("no such waypoint")
	errNoTarget   = errors.New("a target that does not exist")
	errNotOwn     = errors.New("it belongs to another player")
	errOwners     = errors.New("the fleets have different owners")
	errSame       = errors.New("both sides are the same thing")
	errAlone      = errors.New("no other fleet to merge")
	errFull       = errors.New("no room for one more")
	errDesign     = errors.New("not a design that the player can store")
	errPlan       = errors.New("not a battle plan that the player can have")
	errResearch   = errors.New("no such division of research")
	errRelations  = errors.New("too few relations")
	errLivedIn    = errors.New("people live in starbases of this design")
	errNotThere   = errors.New("more than there is")
	errItem       = errors.New("a production item that does not exist")
)

const (
	msgPacketGaveLess    = 219
	msgPacketGaveNothing = 220
	msgNotAllMoved       = 221

	mostLandings  = 1000
	mostWaypoints = 255 // the files count them in a byte
)

// orders carries out the orders of a player.
type orders struct {
	*engine.Game
	tables *files.Tables
	player uint16
	host   bool // the turn is made; else it is the player's own view of the game
	strict bool // Options.StrictOrders
	send   messageSink
}

// applyOrders carries out the orders that a player gave, in their order (replay_orders), and answers with those
// that could not be carried out. The ones behind such an order are carried out too.
func (y *year) applyOrders(player uint16, log []files.Order) (rejected []Rejected) {
	o := orders{y.Game, y.tables, player, true, y.opt.StrictOrders, y.send}
	for n, order := range log {
		if err := o.carryOut(order); err != nil {
			rejected = append(rejected, Rejected{player, n, err})
		}
	}
	if o.strict {
		rejected = append(rejected, o.dropUnfinished(log)...)
	}
	return rejected
}

// ApplyOrder carries out one order in a player's own view of the game, as it does when the orders that were
// saved are loaded again. send takes the messages about cargo that did not move as ordered.
func ApplyOrder(g *engine.Game, t *files.Tables, player uint16, order files.Order, send func(player, id, subject uint16, values ...uint16)) error {
	o := orders{Game: g, tables: t, player: player, send: send}
	return o.carryOut(order)
}

// carryOut is carry_out_order. Beyond the checks of the original it refuses what would leave the original with
// numbers that point behind its tables; no client writes such orders.
func (o *orders) carryOut(order files.Order) error {
	command, err := order.Decode(o.tables)
	if err != nil {
		return err
	}
	if o.strict {
		if err := o.checkOwner(command); err != nil {
			return err
		}
	}
	p := &o.Players[o.player]
	switch c := command.(type) {
	case files.CargoOrder:
		return o.moveCargo(c)
	case files.DeleteWaypointOrder:
		return o.deleteWaypoint(c)
	case files.WaypointOrder:
		return o.setWaypoint(c)
	case files.RepeatOrder:
		return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
			f.Flags &^= engine.FleetRepeatsOrders
			if c.Value&1 != 0 {
				f.Flags |= engine.FleetRepeatsOrders
			}
			return nil
		})
	case files.WaypointTaskOrder:
		return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
			if int(c.Waypoint) >= len(f.Waypoints) || int16(c.Task) > lastTask {
				return errNoWaypoint
			}
			f.Waypoints[c.Waypoint].SetTask(c.Task)
			return nil
		})
	case files.MoveShipsOrder:
		return o.moveShips(c)
	case files.SplitFleetOrder:
		return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
			if o.Players[f.Owner].FleetCount() >= engine.MaxFleetsPerPlayer {
				return errFull
			}
			o.DuplicateFleet(f)
			if o.host {
				f.LastMove |= engine.LastMoveSplit
			}
			return nil
		})
	case files.DesignOrder:
		return o.changeDesign(c)
	case files.ProductionOrder:
		return o.changeProduction(c)
	case files.BattlePlanOrder:
		return o.changeBattlePlan(c.Plan)
	case files.ResearchOrder:
		if int8(c.Percent) < 0 || c.Percent > 100 {
			return errResearch
		}
		p.ResearchPercent = int8(c.Percent) // QUIRK: it stays when the fields are refused
		if c.Fields&15 >= engine.TechFields || c.Fields>>4 > engine.TechFields+1 {
			return errResearch
		}
		p.ResearchFields = c.Fields
	case files.PlanetSettingsOrder:
		return o.changePlanet(c)
	case files.PasswordOrder:
		if o.host {
			p.Password = c.Hash
		}
	case files.MergeFleetsOrder:
		return o.mergeFleets(c.Fleets)
	case files.RelationsOrder:
		if len(c.Relations) < int(o.Header.PlayerCount) {
			return errRelations
		}
		copy(p.Relations[:o.Header.PlayerCount], c.Relations)
	case files.FleetPlanOrder:
		return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
			if int(c.Plan) >= len(o.BattlePlans[f.Owner]) {
				return errPlan
			}
			f.BattlePlan = uint8(c.Plan)
			return nil
		})
	case files.DetonateOrder:
		m := o.MapObjectByID(c.Object)
		if m == nil || m.Kind() != engine.KindMinefield {
			return errNoObject
		}
		m.SetDetonating(uint8(c.Value))
	case files.FleetNameOrder:
		return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
			f.Name = c.Name
			return nil
		})
	case files.ZipProductionOrder:
		const mostItems = (len(p.ZipProduction) - 2) / 2
		if len(c.Data) > 1 && int(c.Data[1]) > mostItems {
			return errItem
		}
		if o.host {
			copy(p.ZipProduction[:], c.Data)
		}
	}
	return nil
}

const lastTask = 9 // the highest that an order may give

func (o *orders) withFleet(id uint16, do func(f *engine.Fleet) error) error {
	f := o.FleetByID(id)
	if f == nil {
		return errNoFleet
	}
	return do(f)
}

// checkOwner refuses what an honest client never writes and the original does not look for: orders for things
// of others, more cargo or ships than there are, and the rest of what strict.go lists.
func (o *orders) checkOwner(command files.Command) error {
	own := func(ids ...uint16) error {
		for _, id := range ids {
			if f := o.FleetByID(id); f != nil && f.Owner != o.player {
				return errNotOwn
			}
		}
		return nil
	}
	switch c := command.(type) {
	case files.CargoOrder:
		return o.checkCargo(c)
	case files.DeleteWaypointOrder:
		if err := own(c.Fleet); err != nil {
			return err
		}
		return o.checkDeletedWaypoint(c)
	case files.WaypointOrder:
		if err := own(c.Fleet); err != nil {
			return err
		}
		return o.checkWaypoint(c)
	case files.RepeatOrder:
		return own(c.Fleet)
	case files.WaypointTaskOrder:
		return own(c.Fleet)
	case files.SplitFleetOrder:
		return own(c.Fleet)
	case files.FleetPlanOrder:
		return own(c.Fleet)
	case files.FleetNameOrder:
		return own(c.Fleet)
	case files.MergeFleetsOrder:
		if err := own(c.Fleets...); err != nil {
			return err
		}
		return o.checkSamePlace(c.Fleets...)
	case files.MoveShipsOrder:
		from, to := o.FleetByID(c.From), o.FleetByID(c.To)
		if from == nil || to == nil {
			return errNoFleet
		}
		if from == to {
			return errSame
		}
		for slot, count := range c.Counts {
			if int32(from.Ships(slot))+int32(count) < 0 || int32(to.Ships(slot))-int32(count) < 0 {
				return errNotThere
			}
		}
		if err := own(c.From, c.To); err != nil {
			return err
		}
		return o.checkSamePlace(c.From, c.To)
	case files.DesignOrder:
		if uint16(c.Player) == o.player {
			return o.checkDesign(c)
		}
	case files.ProductionOrder:
		return o.checkProduction(c)
	case files.DetonateOrder:
		m := o.MapObjectByID(c.Object)
		if m == nil || m.Kind() != engine.KindMinefield {
			return errNoObject
		}
		if m.Owner() != o.player {
			return errNotOwn
		}
		if m.MineType() != engine.MineStandard || o.Players[o.player].PrimaryTrait() != engine.TraitSpaceDemolition {
			return errRace
		}
	}
	return nil
}

// thing is what cargo goes to or comes from: a copy that is written back when the order is carried out.
type thing struct {
	kind   uint8
	id     uint16
	owner  uint16
	fleet  engine.Fleet
	planet engine.Planet
	object engine.MapObject
}

func (o *orders) thing(kind uint8, id uint16) (t *thing, ok bool) {
	t = &thing{kind: kind, id: id, owner: engine.None}
	switch kind {
	case engine.ObjectFleet:
		f := o.FleetByID(id)
		if f == nil {
			return nil, false
		}
		t.fleet, t.owner, t.id = *f, f.Owner, f.ID
	case engine.ObjectPlanet:
		p := o.PlanetByID(id)
		if p == nil {
			return nil, false
		}
		t.planet, t.owner = *p, p.Owner
	case engine.ObjectMapObject:
		m := o.MapObjectByID(id)
		if m == nil {
			return nil, false
		}
		t.object = *m
	}
	return t, true
}

func (o *orders) change(t *thing, cargo int, amount int32) int32 {
	switch t.kind {
	case engine.ObjectFleet:
		return o.ChangeCargo(&t.fleet, cargo, amount)
	case engine.ObjectPlanet:
		return t.planet.ChangeCargo(cargo, amount)
	}
	return t.object.ChangeCargo(cargo, amount)
}

func (o *orders) save(t *thing) {
	switch t.kind {
	case engine.ObjectFleet:
		*o.FleetByID(t.id) = t.fleet
	case engine.ObjectPlanet:
		*o.PlanetByID(t.id) = t.planet
	case engine.ObjectMapObject:
		*o.MapObjectByID(t.id) = t.object
	}
}

// checkCargo: only what is the player's or nobody's can give cargo, and only as much as it has. What the
// player gave to another one this year can be taken back.
func (o *orders) checkCargo(c files.CargoOrder) error {
	from, ok := o.thing(c.FromKind, c.From)
	to, okTo := o.thing(c.ToKind, c.To)
	if !ok || !okTo {
		return nil // moveCargo sees to it
	}
	if from.owner != o.player {
		return errNotOwn
	}
	if c.FromKind == c.ToKind && c.From == c.To {
		return errSame
	}
	for cargo, amount := range c.Amounts {
		if amount <= 0 {
			continue
		}
		switch {
		case c.ToKind == engine.ObjectSpace:
			return errNotThere
		case to.owner == o.player, to.owner == engine.None && cargo != engine.CargoColonists:
		case cargo == engine.CargoColonists && c.ToKind == engine.ObjectPlanet:
			for _, l := range o.Landings {
				if l.Planet == c.To && l.Owner == o.player {
					amount -= l.Colonists
				}
			}
			if amount > 0 {
				return errNotOwn
			}
		default:
			for _, gift := range o.ForeignTransfers {
				if o.isGift(c, &gift) {
					amount -= gift.Amounts[cargo]
				}
			}
			if amount > 0 {
				return errNotOwn
			}
		}
	}
	if c.ToKind == engine.ObjectMapObject && to.object.Kind() != engine.KindPacket {
		return errNoObject
	}
	if at := o.place(from, engine.Point{}); o.place(to, at) != at {
		return errElsewhere
	}
	return nil
}

// moveCargo is carry_cargo. First the cargo is taken from the thing that loses it, then it is given to the other.
// QUIRK: what the other has no room for is lost.
func (o *orders) moveCargo(c files.CargoOrder) error {
	if c.FromKind != engine.ObjectFleet && c.FromKind != engine.ObjectPlanet {
		return errNoObject
	}
	from, ok := o.thing(c.FromKind, c.From)
	if !ok {
		return errNoFleet
	}
	to, ok := o.thing(c.ToKind, c.To)
	if !ok {
		if c.ToKind == engine.ObjectFleet && c.To>>9 != o.player {
			return nil // it is gone by now
		}
		return errNoFleet
	}
	for _, loses := range [...]bool{true, false} {
		for cargo := range c.Amounts {
			switch amount := &c.Amounts[cargo]; {
			case *amount == 0:
			case *amount < 0 == loses:
				if got := o.change(from, cargo, *amount); got != *amount {
					o.reportShortage(from, cargo, *amount, got)
					*amount = got
				}
			case c.ToKind != engine.ObjectSpace:
				if err := o.changeSecond(c, from, to, cargo, amount); err != nil {
					return err
				}
			}
		}
	}
	o.save(from)
	o.save(to)
	return nil
}

func (o *orders) reportShortage(from *thing, cargo int, wanted, got int32) {
	subject := from.id
	if from.kind == engine.ObjectFleet {
		subject |= aboutTheFleet
	}
	o.send(from.owner, msgNotAllMoved, subject, subject, uint16(wanted-got), uint16(cargo), uint16(wanted))
}

func (o *orders) changeSecond(c files.CargoOrder, from, to *thing, cargo int, amount *int32) error {
	wanted := *amount
	if o.host && from.owner != to.owner {
		if cargo == engine.CargoColonists && c.ToKind == engine.ObjectPlanet && c.FromKind == engine.ObjectFleet {
			return o.changeLanding(&from.fleet, &to.planet, wanted)
		}
		if c.ToKind != engine.ObjectMapObject && wanted > 0 {
			if wanted = o.takeBackGifts(c, cargo, wanted); wanted <= 0 {
				return nil
			}
		}
	}
	got := o.change(to, cargo, -wanted)
	if got == -wanted {
		return nil
	}
	*amount = -got
	if c.ToKind != engine.ObjectMapObject {
		o.reportShortage(from, cargo, -wanted, got)
		return nil
	}
	message := uint16(msgPacketGaveLess)
	if got == 0 {
		message = msgPacketGaveNothing
	}
	o.send(from.owner, message, from.id|aboutTheFleet, from.id, uint16(cargo), uint16(-got), uint16(cargo))
	return nil
}

// changeLanding: colonists that a fleet puts on a planet of another player land there as an army when the turn
// is made. With a number above 0 so many go back on board.
func (o *orders) changeLanding(f *engine.Fleet, p *engine.Planet, back int32) error {
	if back > 0 {
		for n := range o.Landings {
			if l := &o.Landings[n]; l.Planet == p.ID && l.Owner == f.Owner {
				part := min(l.Colonists, back)
				back -= part
				l.Colonists -= part
			}
		}
		return nil
	}
	n := slices.IndexFunc(o.Landings, func(l engine.Landing) bool { return l.Fleet == f.ID && l.Planet == p.ID })
	if n < 0 {
		if len(o.Landings) >= mostLandings {
			return errFull
		}
		l := engine.Landing{Fleet: f.ID, Owner: f.Owner, Planet: p.ID}
		if p.Owner != engine.None {
			l.Flags = engine.LandingMaySettle
		}
		n, o.Landings = len(o.Landings), append(o.Landings, l)
	}
	o.Landings[n].Colonists -= back
	return nil
}

// isGift: a fleet of the same player gave it to the thing that the order takes from.
func (o *orders) isGift(c files.CargoOrder, gift *engine.ForeignTransfer) bool {
	const ownerBits = 0xfe00
	return gift.Kinds>>4 == c.ToKind && gift.To == c.To && gift.Kinds&15 == engine.ObjectFleet && (gift.From^c.From)&ownerBits == 0
}

// takeBackGifts: cargo taken from a thing of another player first comes out of what this player's fleets gave
// to it before. The answer is what is still to be taken.
func (o *orders) takeBackGifts(c files.CargoOrder, cargo int, wanted int32) int32 {
	for n := range o.ForeignTransfers {
		if gift := &o.ForeignTransfers[n]; wanted > 0 && o.isGift(c, gift) {
			part := min(gift.Amounts[cargo], wanted)
			wanted -= part
			gift.Amounts[cargo] -= part
		}
	}
	return wanted
}

func (o *orders) deleteWaypoint(c files.DeleteWaypointOrder) error {
	return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
		first, end := int(c.Number), int(c.Number)+1
		if c.Two {
			end++
		}
		if end > len(f.Waypoints) || end-first == len(f.Waypoints) {
			return errNoWaypoint
		}
		f.Waypoints = slices.Delete(f.Waypoints, first, end)
		return nil
	})
}

func (o *orders) setWaypoint(c files.WaypointOrder) error {
	return o.withFleet(c.Fleet, func(f *engine.Fleet) error {
		w := c.Waypoint
		w.Flags &^= engine.WaypointKeepsPlace
		if w.TargetKind() == engine.WaypointPlanet && w.TargetID >= o.Header.PlanetCount {
			return errNoTarget
		}
		n := int(c.Number)
		if !c.Add {
			if n >= len(f.Waypoints) {
				return errNoWaypoint
			}
			f.Waypoints[n] = w
			return nil
		}
		if n > len(f.Waypoints) {
			return errNoWaypoint
		}
		if len(f.Waypoints) >= mostWaypoints {
			return errFull
		}
		f.Waypoints = slices.Insert(f.Waypoints, n, w)
		return nil
	})
}

// changeShips changes a number of ships so that it stays between 0 and 32765, and answers with the change.
// Only from 32766 on it counts as too many.
func changeShips(ships *uint16, change int32) {
	const most = 32765
	switch have := int16(*ships); {
	case int32(have)+change < 0:
		*ships = 0
	case int32(int16(most+1-uint16(have))) > change:
		*ships += uint16(change)
	default:
		*ships = most
	}
}

// moveShips is move_ships.
// QUIRK: each side is cut by itself, so ordering away more ships than there are makes new ones.
func (o *orders) moveShips(c files.MoveShipsOrder) error {
	from, to := o.FleetByID(c.From), o.FleetByID(c.To)
	if c.FromKind != engine.ObjectFleet || c.ToKind != engine.ObjectFleet || from == nil || to == nil {
		return errNoFleet
	}
	if from.Owner != to.Owner {
		return errOwners
	}
	first, second := *from, *to
	for slot, count := range c.Counts {
		if count != 0 {
			changeShips(&first.ShipCount[slot], int32(count))
			changeShips(&second.ShipCount[slot], -int32(count))
		}
	}
	o.ShareOutDamageAndCargo(&first, &second)
	for _, changed := range [...]*engine.Fleet{&first, &second} {
		f := o.FleetByID(changed.ID)
		if f == nil { // both are the same one, and it is gone
			break
		}
		waypoints := f.Waypoints // deleting the other fleet may have changed them
		*f = *changed
		f.Waypoints = waypoints
		f.LastMove |= engine.LastMoveSplit
		if f.ShipCount == ([engine.ShipDesignsPerPlayer]uint16{}) {
			o.DeleteFleet(f, o.player)
		}
	}
	return nil
}

func (o *orders) mergeFleets(ids []uint16) error {
	self := o.FleetByID(ids[0])
	if self == nil {
		return errNoFleet
	}
	var fleets []uint16
	for _, f := range o.Fleets {
		if len(ids) == 1 && f.Owner == o.player && f.Flags&engine.FleetEmpty == 0 && f.X == self.X && f.Y == self.Y {
			fleets = append(fleets, f.ID)
		}
	}
	if len(ids) > 1 {
		fleets = ids
	}
	if !slices.Contains(fleets, self.ID) {
		return errAlone
	}
	for _, id := range fleets {
		if f := o.FleetByID(id); f != nil {
			f.LastMove |= engine.LastMoveSplit
		}
	}
	if !o.MergeFleets(self, fleets, o.player) {
		return errAlone
	}
	return nil
}

// changeDesign stores or deletes a design. One of which ships exist cannot be replaced.
func (o *orders) changeDesign(c files.DesignOrder) error {
	if uint16(c.Player) != o.player {
		return errNotOwn
	}
	p, table, slot := &o.Players[o.player], o.ShipDesigns[o.player][:], int(c.Number)
	starbase := slot >= engine.StarbaseDesignBase
	if starbase {
		table = o.StarbaseDesigns[o.player][:]
		slot -= engine.StarbaseDesignBase
	}
	if c.Delete {
		o.removeDesign(uint16(c.Number))
		return nil
	}
	d := &table[slot]
	if !d.IsFree() && d.TotalRemaining != 0 || !o.validDesign(&c.Design, starbase) {
		return errDesign
	}
	if d.IsFree() && starbase {
		p.AddStarbaseDesigns(1)
	} else if d.IsFree() {
		p.DesignCount++
	}
	*d = c.Design
	o.RecomputeDesignStats(d, o.player)
	return nil
}

func (o *orders) removeDesign(number uint16) {
	p := &o.Players[o.player]
	if number < engine.StarbaseDesignBase {
		if d := &o.ShipDesigns[o.player][number]; !d.IsFree() {
			o.RemoveDesign(number, o.player)
			d.Flags |= engine.DesignFree
			p.DesignCount--
		}
	} else if d := &o.StarbaseDesigns[o.player][number-engine.StarbaseDesignBase]; !d.IsFree() {
		o.RemoveDesign(number, o.player)
		d.Flags |= engine.DesignFree
		p.AddStarbaseDesigns(-1)
	}
}

// validDesign: a new design has no ships yet, a hull of its kind and parts that exist.
func (o *orders) validDesign(d *engine.ShipDesign, starbase bool) bool {
	if d.IsFree() || d.TotalRemaining != 0 || starbase != (d.Hull >= engine.FirstStarbaseHull) {
		return false
	}
	for _, s := range d.Slots[:d.SlotCount] {
		if s.Count != 0 && s.Category != 0 && o.Part(s.Category, s.Item) == nil {
			return false
		}
	}
	return true
}

// changeProduction: what is already done of an item stays with it as long as the item is in the queue; an item
// that was not there starts at nothing (keep_progress).
func (o *orders) changeProduction(c files.ProductionOrder) error {
	p := o.PlanetByID(c.Planet)
	if p == nil {
		return errNoPlanet
	}
	if p.Owner != o.player {
		return errNotOwn
	}
	for _, item := range c.Queue {
		if item.Class() == engine.ProdClassShip && item.Item() >= engine.StarbaseDesignBase+engine.StarbaseDesignsPerPlayer {
			return errItem
		}
	}
	if len(c.Queue) == 0 {
		p.Queue = nil
		return nil
	}
	if o.strict {
		honestProgress(p.Queue, c.Queue)
	}
	for n, item := range c.Queue {
		if item.Percent() == 0 {
			continue
		}
		old := slices.IndexFunc(p.Queue, func(had engine.ProdItem) bool {
			return had.Percent() != 0 && had.Item() == item.Item() && had.Class() == item.Class()
		})
		if old >= 0 {
			p.Queue[old] = p.Queue[old].WithPercent(0)
		} else {
			c.Queue[n] = item.WithPercent(0)
		}
	}
	p.Queue = c.Queue
	return nil
}

func (o *orders) changeBattlePlan(plan engine.BattlePlan) error {
	const lastTactic, lastTarget = 6, 8
	number, plans := int(plan.OwnerAndNumber>>4), &o.BattlePlans[o.player]
	deleted := plan.Flags&engine.BattlePlanDeleted != 0
	if uint16(plan.OwnerAndNumber&15) != o.player || number > len(*plans) {
		if deleted {
			return nil
		}
		return errPlan
	}
	if deleted {
		if number == 0 || number == len(*plans) {
			return errPlan
		}
		o.DeleteBattlePlan(number, o.player)
		return nil
	}
	if plan.Tactic() > lastTactic || plan.PrimaryTarget() > lastTarget || plan.SecondaryTarget() > lastTarget {
		return errPlan
	}
	if number == len(*plans) {
		*plans = append(*plans, plan)
	}
	(*plans)[number] = plan
	return nil
}

// changePlanet sets where the leftovers of a planet, its packets and its new ships go.
func (o *orders) changePlanet(c files.PlanetSettingsOrder) error {
	const driverMask = engine.TargetPlanetMask | engine.TargetWarpMask
	p := o.PlanetByID(c.Planet)
	if p == nil {
		return errNoPlanet
	}
	if p.Owner != o.player {
		return errNotOwn
	}
	driver, route := uint16(c.Settings>>1)&driverMask, uint16(c.Settings>>15)&engine.TargetPlanetMask
	if driver&engine.TargetPlanetMask > o.Header.PlanetCount || route > o.Header.PlanetCount {
		return errNoTarget
	}
	p.Installations2 &^= engine.PlanetLeftoverResearchOnly
	if c.Settings&1 != 0 {
		p.Installations2 |= engine.PlanetLeftoverResearchOnly
	}
	p.DriverTarget = p.DriverTarget&^driverMask | driver
	p.RouteTarget = p.RouteTarget&^engine.TargetPlanetMask | route
	return nil
}
