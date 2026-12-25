package client

import (
	"bytes"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// A window works on a copy of a record. SetFleet, SetPlanet and SetMapObject write it back, find what is different
// and log that.

// cargoChange and shipsChange are one half of an exchange. A transfer changes two things: the first half waits, the
// second one makes the order.
type cargoChange struct {
	id      uint16
	kind    uint8
	amounts [5]int32
}
type shipsChange struct {
	id     uint16
	counts [engine.ShipDesignsPerPlayer]int16
}

func (c *Client) halfOfTransfer(change cargoChange) {
	from := c.waitingCargo
	if from == nil {
		c.waitingCargo = &change
		return
	}
	c.waitingCargo = nil
	if from.amounts == [5]int32{} {
		return
	}
	order := files.CargoOrder{From: from.id, To: change.id, FromKind: from.kind, ToKind: change.kind, Amounts: from.amounts}.Encode()
	if order.Kind == files.OrderCargoLongs && !slices.Contains(from.amounts[:], 0) {
		// QUIRK: the record of the original has room for four long amounts; the upper half of the fifth is written over the kind.
		order.Kind = uint8(uint32(from.amounts[4])>>16) & 63
	}
	c.record(order)
}

func (c *Client) halfOfShipMove(change shipsChange) {
	from := c.waitingShips
	if from == nil {
		c.waitingShips = &change
		return
	}
	c.waitingShips = nil
	c.record(files.MoveShipsOrder{From: from.id, To: change.id, FromKind: engine.ObjectFleet, ToKind: engine.ObjectFleet, Counts: from.counts}.Encode())
}

// CopyFleet gives a copy of a fleet to work on, or nil.
func (c *Client) CopyFleet(id uint16) *engine.Fleet {
	f := c.Game.FleetByID(id)
	if f == nil {
		return nil
	}
	after := *f
	after.Waypoints = slices.Clone(f.Waypoints)
	return &after
}

// SetFleet writes a changed copy of a fleet back. Ships and cargo that moved are half of an exchange with another
// thing, and then nothing else is logged.
func (c *Client) SetFleet(after *engine.Fleet) {
	before := c.Game.FleetByID(after.ID)
	c.logFleet(before, after)
	name, next, waypoints := before.Name, before.Next, slices.Clone(after.Waypoints)
	*before = *after
	before.Name, before.Next, before.Waypoints = name, next, waypoints
	if c.Fleet.ID == after.ID && after != &c.Fleet {
		c.Fleet = *c.CopyFleet(after.ID)
	}
}

func (c *Client) logFleet(before, after *engine.Fleet) {
	ships := shipsChange{id: before.ID}
	for slot := range ships.counts {
		ships.counts[slot] = int16(after.ShipCount[slot] - before.ShipCount[slot])
	}
	if ships.counts != [engine.ShipDesignsPerPlayer]int16{} {
		c.halfOfShipMove(ships)
		return
	}
	cargo := cargoChange{id: before.ID, kind: engine.ObjectFleet}
	for kind := range before.Cargo {
		cargo.amounts[kind] = int32(after.Cargo[kind] - before.Cargo[kind])
	}
	cargo.amounts[engine.CargoFuel] = int32(after.Fuel - before.Fuel)
	if cargo.amounts != [5]int32{} {
		c.halfOfTransfer(cargo)
		return
	}
	if before.BattlePlan != after.BattlePlan {
		c.record(files.FleetPlanOrder{Fleet: after.ID, Plan: uint16(after.BattlePlan)}.Encode())
	}
	if (before.Flags^after.Flags)&engine.FleetRepeatsOrders != 0 {
		value := uint16(after.Flags & engine.FleetRepeatsOrders / engine.FleetRepeatsOrders)
		c.record(files.RepeatOrder{Fleet: after.ID, Value: value}.Encode())
	}
	c.logWaypoints(before, after)
}

func (c *Client) logWaypoints(before, after *engine.Fleet) {
	first, had, has := 0, len(before.Waypoints), len(after.Waypoints)
	for first < had && first < has && before.Waypoints[first] == after.Waypoints[first] {
		first++
	}
	switch {
	case first == had && has == had:
		return
	case has < had:
		c.record(files.DeleteWaypointOrder{Fleet: after.ID, Number: uint16(first), Two: has == had-2}.Encode())
		return
	}
	order := files.WaypointOrder{Add: has > had, Fleet: after.ID, Number: uint16(first), Waypoint: after.Waypoints[first]}.Encode()
	if has == had {
		c.replaceLast(func(last files.Order) bool {
			return last.Kind == files.OrderChangeWaypoint && bytes.Equal(last.Data[:4], order.Data[:4])
		})
	}
	c.record(order)
}

// CopyPlanet gives a copy of a planet to work on, or nil when the player knows nothing of it.
func (c *Client) CopyPlanet(id uint16) *engine.Planet {
	p := c.Game.PlanetByID(id)
	if p == nil {
		return nil
	}
	after := *p
	after.Queue = slices.Clone(p.Queue)
	return &after
}

// ToSpace completes a transfer whose cargo left a fleet for no other thing.
func (c *Client) ToSpace() {
	if c.waitingCargo == nil {
		return
	}
	change := cargoChange{id: engine.None, kind: engine.ObjectSpace}
	c.halfOfTransfer(change)
}

// SetPlanet writes a changed copy of a planet back.
func (c *Client) SetPlanet(after *engine.Planet) {
	before := c.Game.PlanetByID(after.ID)
	cargo := cargoChange{id: before.ID, kind: engine.ObjectPlanet}
	for kind := range before.SurfaceCargo {
		cargo.amounts[kind] = int32(after.SurfaceCargo[kind] - before.SurfaceCargo[kind])
	}
	if cargo.amounts != [5]int32{} {
		c.halfOfTransfer(cargo)
	}
	c.logProduction(before, after)
	if settings := planetSettings(after); settings != planetSettings(before) {
		c.record(files.PlanetSettingsOrder{Planet: after.ID, Settings: settings}.Encode())
	}
	queue := slices.Clone(after.Queue)
	*before = *after
	before.Queue = queue
	if c.Planet.ID == after.ID && after != &c.Planet {
		c.Planet = *c.CopyPlanet(after.ID)
	}
}

func (c *Client) logProduction(before, after *engine.Planet) {
	switch {
	case after.Queue == nil && before.Queue == nil:
		return
	case after.Queue != nil && before.Queue != nil && slices.Equal(before.Queue, after.Queue):
		return
	}
	order := files.ProductionOrder{Planet: after.ID, Queue: after.Queue}.Encode()
	if after.Queue != nil {
		c.replaceLast(func(last files.Order) bool {
			return last.Kind == files.OrderProduction && bytes.Equal(last.Data[:2], order.Data[:2])
		})
	}
	c.record(order)
}

// planetSettings: bit 0 all goes to research, from bit 1 on target and warp of the mass driver, from bit 15 on the
// planet to which new fleets are routed.
func planetSettings(p *engine.Planet) uint32 {
	settings := uint32(p.DriverTarget&0x3fff)<<1 | uint32(p.RouteTarget&engine.TargetPlanetMask)<<15
	if p.Installations2&engine.PlanetLeftoverResearchOnly != 0 {
		settings |= 1
	}
	return settings
}

// SetMapObject writes a changed copy of a packet or salvage back.
func (c *Client) SetMapObject(after *engine.MapObject) {
	before := c.Game.MapObjectByID(after.IDKind)
	cargo := cargoChange{id: after.IDKind, kind: engine.ObjectMapObject}
	for n := range engine.Minerals {
		cargo.amounts[n] = int32(after.Mineral(n) - before.Mineral(n))
	}
	if cargo.amounts != [5]int32{} {
		c.halfOfTransfer(cargo)
	}
	*before = *after
}
