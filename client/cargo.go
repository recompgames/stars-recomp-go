package client

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const mostShips = 32766 // of a design in a fleet

// Side is one of the two things that exchange cargo or ships: a copy of a fleet, a planet, or a packet or salvage. Open space is a
// planet with the ID None that holds what the fleet threw away this year.
type Side struct {
	Fleet  *engine.Fleet
	Planet *engine.Planet
	Object *engine.MapObject
}

// Transfer moves cargo or ships between two things at one place (open_cargo_dialog).
type Transfer struct {
	c     *Client
	Sides [2]Side
	Ships bool
	split bool
}

// OpenTransfer begins to move cargo between two things; the kinds are engine.ObjectFleet... The answer is nil when
// there is no such thing.
func (c *Client) OpenTransfer(kind, id, otherKind, other uint16) *Transfer {
	t := &Transfer{c: c}
	if !t.load(0, kind, id) || !t.load(1, otherKind, other) {
		return nil
	}
	if otherKind == engine.ObjectSpace {
		t.Sides[1].Planet = &engine.Planet{ID: None}
		for kind, amount := range c.dumped(id) {
			t.Sides[1].Planet.SurfaceCargo[kind] = uint32(amount)
		}
	}
	return t
}

func (t *Transfer) load(side int, kind, id uint16) bool {
	s := &t.Sides[side]
	switch kind {
	case engine.ObjectFleet:
		s.Fleet = t.c.CopyFleet(id)
	case engine.ObjectPlanet:
		s.Planet = t.c.CopyPlanet(id)
	case engine.ObjectMapObject:
		if o := t.c.Game.MapObjectByID(id); o != nil {
			after := *o
			s.Object = &after
		}
	default:
		return true
	}
	return s.Fleet != nil || s.Planet != nil || s.Object != nil
}

// dumped is what the orders so far threw out of a fleet into space.
// QUIRK: amounts beyond 32767 in the log are not counted.
func (c *Client) dumped(fleet uint16) (total [engine.Minerals + 1]int32) {
	for _, order := range c.log {
		if order.Kind != files.OrderCargoBytes && order.Kind != files.OrderCargoWords {
			continue
		}
		command, err := order.Decode(c.tables)
		if o, ok := command.(files.CargoOrder); err == nil && ok && o.From == fleet && o.FromKind == engine.ObjectFleet && o.ToKind == engine.ObjectSpace {
			for kind := range total {
				total[kind] -= o.Amounts[kind]
			}
		}
	}
	return total
}

// OpenShips begins to move ships between two fleets of the player.
func (c *Client) OpenShips(fleet, other uint16) *Transfer {
	t := c.OpenTransfer(engine.ObjectFleet, fleet, engine.ObjectFleet, other)
	if t != nil {
		t.Ships = true
	}
	return t
}

// OpenSplit begins to move ships into a new fleet. That is made and logged now; Cancel takes both back.
func (c *Client) OpenSplit(fleet uint16) *Transfer {
	f := c.Game.FleetByID(fleet)
	if f == nil {
		return nil
	}
	t := c.OpenShips(fleet, c.split(f).ID)
	t.split = true
	return t
}

func (c *Client) split(f *engine.Fleet) (created *engine.Fleet) {
	c.whileFleetsChange(func() { created = c.Game.DuplicateFleet(f) })
	c.record(files.SplitFleetOrder{Fleet: f.ID}.Encode())
	return created
}

// Designs lists the slots that either fleet has ships of.
func (t *Transfer) Designs() (slots []int) {
	for slot := range engine.ShipDesignsPerPlayer {
		if t.Sides[0].Fleet.ShipCount[slot] != 0 || t.Sides[1].Fleet.ShipCount[slot] != 0 {
			slots = append(slots, slot)
		}
	}
	return slots
}

// Amount is how much of a kind of cargo a side has.
func (t *Transfer) Amount(side, kind int) int32 { return t.change(side, kind, 0) }

func (t *Transfer) change(side, kind int, change int32) int32 {
	switch s := t.Sides[side]; {
	case s.Fleet != nil:
		if change == 0 {
			if kind == engine.CargoFuel {
				return int32(s.Fleet.Fuel)
			}
			return int32(s.Fleet.Cargo[kind])
		}
		return t.c.Game.ChangeCargo(s.Fleet, kind, change)
	case s.Planet != nil:
		if change == 0 && kind != engine.CargoFuel {
			return int32(s.Planet.SurfaceCargo[kind])
		}
		return s.Planet.ChangeCargo(kind, change)
	default:
		if change == 0 && kind < engine.Minerals {
			return int32(s.Object.Mineral(kind))
		}
		return s.Object.ChangeCargo(kind, change)
	}
}

// Move moves cargo to a side, as much as there is and as fits, and answers how much that was. A negative amount goes to the other
// side (move_between_sides).
func (t *Transfer) Move(to, kind int, amount int32) int32 {
	if amount < 0 {
		return -t.Move(1-to, kind, -amount)
	}
	amount = min(amount, t.Amount(1-to, kind))
	if amount == 0 {
		return 0
	}
	moved := t.change(to, kind, amount)
	if moved != 0 {
		t.change(1-to, kind, -moved)
	}
	return moved
}

// MoveShips moves ships of a design to a side. The step is 1 ship when a fleet would get too many.
func (t *Transfer) MoveShips(to, slot int, amount int16) {
	mine, others := &t.Sides[to].Fleet.ShipCount[slot], &t.Sides[1-to].Fleet.ShipCount[slot]
	amount = min(amount, int16(*others))
	if amount == 0 {
		return
	}
	if int16(*mine) >= mostShips-amount {
		amount = 1
	}
	*mine += uint16(amount)
	*others -= uint16(amount)
}

// CanReceive tells whether the button that moves a kind of cargo, or a design, to a side does anything.
func (t *Transfer) CanReceive(side, what int) bool {
	taker := t.Sides[side]
	if t.Ships {
		return taker.Fleet.ShipCount[what] != mostShips && t.Sides[1-side].Fleet.ShipCount[what] != 0
	}
	switch {
	case t.Amount(1-side, what) == 0:
		return false
	case taker.Planet != nil:
		return what != engine.CargoFuel
	case taker.Fleet != nil:
		return t.capacity(side, what)-t.held(side, what) != 0
	}
	return true
}

// capacity is how much a side holds of what counts together: fuel, or all cargo.
func (t *Transfer) capacity(side, kind int) int32 {
	if o := t.Sides[side].Object; o != nil {
		const unit = 10 // kT
		return int32(*o.PacketSize()&engine.PacketSizeMask) * unit
	}
	if kind == engine.CargoFuel {
		return t.c.Game.FleetFuelCapacity(t.Sides[side].Fleet)
	}
	return t.c.Game.FleetCargoCapacity(t.Sides[side].Fleet)
}

func (t *Transfer) held(side, kind int) (sum int32) {
	if kind == engine.CargoFuel {
		return t.Amount(side, kind)
	}
	for n := range engine.CargoFuel {
		sum += t.Amount(side, n)
	}
	return sum
}

// Capacity is the right end of the gauge of a kind of cargo; ok is false for a side without gauges.
func (t *Transfer) Capacity(side, kind int) (capacity int32, ok bool) {
	if t.Sides[side].Planet != nil {
		return 0, false
	}
	return t.capacity(side, kind), true
}

// CanDrag tells whether the gauge of a kind of cargo follows the mouse. That of a packet does, and then that of the
// fleet beside it, for minerals; else a fleet must be the player's.
func (t *Transfer) CanDrag(side, kind int) bool {
	if t.Ships || t.Sides[side].Planet != nil {
		return false
	}
	if t.Sides[1].Object != nil {
		return kind < engine.Minerals
	}
	f := t.Sides[side].Fleet
	return f != nil && f.Owner == t.c.Player
}

// Accept carries the transfer out. A split without ships for the new fleet is taken back.
func (t *Transfer) Accept() error {
	if t.Ships {
		return t.acceptShips()
	}
	for _, s := range t.Sides {
		switch {
		case s.Fleet != nil:
			t.c.SetFleet(s.Fleet)
		case s.Object != nil:
			t.c.SetMapObject(s.Object)
		case s.Planet.ID == None:
			t.c.ToSpace()
		default:
			t.c.SetPlanet(s.Planet)
		}
	}
	return nil
}

func (t *Transfer) acceptShips() error {
	first, second := t.Sides[0].Fleet, t.Sides[1].Fleet
	if t.split && second.ShipCount == ([engine.ShipDesignsPerPlayer]uint16{}) {
		t.Cancel()
		return nil
	}
	defer t.c.reselect(first.ID, second.ID)
	return t.c.moveShips(t.c.Game.FleetByID(first.ID), first.ShipCount, second.ID)
}

// moveShips gives a fleet other numbers of ships; the difference is that of the other fleet, and damage, cargo and fuel go with
// the ships. A fleet without ships is gone. That is what the host does with the order.
func (c *Client) moveShips(f *engine.Fleet, ships [engine.ShipDesignsPerPlayer]uint16, other uint16) (err error) {
	order := files.MoveShipsOrder{From: f.ID, To: other, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet}
	for slot := range ships {
		order.Counts[slot] = int16(ships[slot] - f.ShipCount[slot])
	}
	if order.Counts != [engine.ShipDesignsPerPlayer]int16{} {
		c.whileFleetsChange(func() { err = c.Do(order) })
	}
	return err
}

// Cancel drops the transfer. The new fleet of a split goes away again, and its order.
func (t *Transfer) Cancel() {
	if !t.split {
		return
	}
	c := t.c
	c.whileFleetsChange(func() { c.Game.DeleteFleet(c.Game.FleetByID(t.Sides[1].Fleet.ID), c.Player) })
	c.takeBack()
}

// whileFleetsChange keeps the shown fleet of the selected place, which is an index, over a change of the list.
func (c *Client) whileFleetsChange(change func()) {
	shown := None
	if int(c.Place.Fleet) < len(c.Game.Fleets) {
		shown = c.Game.Fleets[c.Place.Fleet].ID
	}
	change()
	if shown == None {
		return
	}
	n := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.ID == shown })
	if n >= 0 {
		c.Place.Fleet = uint16(n)
		return
	}
	hit := c.Nearest(c.Place.At, NearAll|NearExact)
	hit.Waypoint = c.Place.Waypoint
	c.Place = hit
}

// reselect takes fresh copies of what is commanded after its record changed; the first of the fleets that is still there takes the
// place of a commanded one that is gone.
func (c *Client) reselect(fleets ...uint16) {
	if c.HasFleet() && c.Game.FleetByID(c.ID) == nil {
		for _, id := range fleets {
			if c.Game.FleetByID(id) != nil {
				c.Show(engine.ObjectFleet, id)
				return
			}
		}
	}
	waypoint := c.Waypoint
	if c.Command(c.Kind, c.ID) && c.HasFleet() && int(waypoint) < len(c.Fleet.Waypoints) {
		c.Waypoint = waypoint
	}
}
