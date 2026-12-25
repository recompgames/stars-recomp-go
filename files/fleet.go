package files

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

const mostDamage = 499

// readFleet reads a fleet with its waypoints and its name, and the block behind them.
func (l *loader) readFleet() (*engine.Fleet, error) {
	c, f := cursor{b: l.b.Data}, new(engine.Fleet)
	f.ID, f.Owner, f.Version, f.Flags, f.PlanetID = c.u16(), c.u16(), c.u8(), c.u8(), c.u16()
	f.X, f.Y = c.u16(), c.u16()
	whole := f.Version >= engine.InfoLevelEverything
	switch {
	case !c.bad && f.Owner >= l.g.Header.PlayerCount, f.ID != engine.FleetID(f.Owner, f.ID&511):
		return nil, fmt.Errorf("files: fleet %d of player %d", f.ID, f.Owner)
	case whole != (l.b.Type == blkFleetFull) || !whole && l.b.Type != blkFleet:
		return nil, fmt.Errorf("files: block of type %d for a fleet of version %d", l.b.Type, f.Version)
	}
	mask, any := c.u16(), false
	for n := range f.ShipCount {
		if mask>>n&1 == 0 {
			continue
		}
		if f.Flags&engine.FleetByteCounts != 0 {
			f.ShipCount[n] = uint16(c.u8())
		} else {
			f.ShipCount[n] = c.u16()
		}
		any = any || f.ShipCount[n] != 0
	}
	if !any {
		f.Flags |= engine.FleetEmpty
	}
	if f.Version >= 4 {
		codes := c.u16()
		for n := range f.Cargo {
			f.Cargo[n] = c.amount(codes >> (2 * n))
		}
		f.Fuel = c.amount(codes >> (2 * engine.CargoFuel))
	}
	if !whole {
		f.Heading[0], f.Heading[1], f.LastMove, f.Unknown77 = c.u8(), c.u8(), c.u8(), c.u8()
		f.Damage[0], f.Damage[1] = c.u16(), c.u16() // the mass of the fleet stands there
		if err := c.end(fmt.Sprintf("fleet %d", f.ID)); err != nil {
			return nil, err
		}
		return f, l.next()
	}
	mask = c.u16()
	hasDamage := mask != 0
	for n := range f.Damage {
		if mask>>n&1 != 0 {
			d := c.u16()
			if d>>engine.FleetDamageShift > mostDamage {
				d = d&engine.FleetDamagePercentMask | mostDamage<<engine.FleetDamageShift
			}
			f.Damage[n] = d
		}
	}
	f.BattlePlan = c.u8()
	waypoints := int(c.u8())
	if err := c.end(fmt.Sprintf("fleet %d", f.ID)); err != nil {
		return nil, err
	}
	for n := 0; n < waypoints; n++ {
		if err := l.next(); err != nil {
			return nil, err
		}
		if l.b.Type != blkWaypointAll && l.b.Type != blkWaypoint {
			return nil, fmt.Errorf("files: waypoint %d of fleet %d is missing", n, f.ID)
		}
		w, err := readWaypoint(l.b)
		if err != nil {
			return nil, err
		}
		if w.Flags&engine.WaypointKeepsPlace != 0 {
			l.kept.keepsPlace[[2]int{int(f.ID), n}] = true
			w.Flags &^= engine.WaypointKeepsPlace
		}
		f.Waypoints = append(f.Waypoints, w)
	}
	// A fleet at a planet has to be where the planet is. In the first year one without damage is moved there.
	if f.PlanetID != engine.None {
		if int(f.PlanetID) >= len(l.g.Positions) {
			return nil, fmt.Errorf("files: fleet %d is at planet %d", f.ID, f.PlanetID)
		}
		if at := l.g.Positions[f.PlanetID]; at != (engine.Point{X: f.X, Y: f.Y}) {
			if hasDamage || l.turn != 0 {
				return nil, fmt.Errorf("files: fleet %d is not at its planet %d", f.ID, f.PlanetID)
			}
			f.X, f.Y = at.X, at.Y
		}
	}
	if err := l.next(); err != nil {
		return nil, err
	}
	if l.b.Type == blkFleetName {
		name, n, err := takeName(l.b.Data)
		if err != nil {
			return nil, err
		}
		if n != len(l.b.Data) {
			return nil, fmt.Errorf("files: bytes left over behind the name of fleet %d", f.ID)
		}
		f.Name = name
		return f, l.next()
	}
	return f, nil
}

func readWaypoint(b Block) (engine.Waypoint, error) {
	var w engine.Waypoint
	full := make([]byte, 18)
	if want := 18; len(b.Data) != want && (b.Type != blkWaypoint || len(b.Data) != 8) {
		return w, fmt.Errorf("files: waypoint with %d bytes", len(b.Data))
	}
	copy(full, b.Data)
	return w, readStruct(full, &w, "a waypoint")
}

func (o *out) fleet(f *engine.Fleet) {
	whole := f.Version >= engine.InfoLevelEverything
	mask, inBytes := uint16(0), true
	for n := range f.ShipCount {
		if f.Ships(n) > 0 {
			mask |= 1 << n
		}
		if f.Ships(n) > 0xff {
			inBytes = false
		}
	}
	flags := f.Flags
	setFlag(&flags, engine.FleetByteCounts, inBytes)
	rec := le.AppendUint16(le.AppendUint16(nil, f.ID), f.Owner)
	rec = append(rec, f.Version, flags)
	for _, v := range [...]uint16{f.PlanetID, f.X, f.Y, mask} {
		rec = le.AppendUint16(rec, v)
	}
	for n := range f.ShipCount {
		if f.Ships(n) <= 0 {
			continue
		}
		if inBytes {
			rec = append(rec, byte(f.ShipCount[n]))
		} else {
			rec = le.AppendUint16(rec, f.ShipCount[n])
		}
	}
	if f.Version >= 4 {
		at, codes := len(rec), uint16(0)
		rec = append(rec, 0, 0)
		for n := range f.Cargo {
			if n < engine.CargoColonists || whole {
				rec = appendAmount(rec, f.Cargo[n], n, &codes)
			}
		}
		if whole {
			rec = appendAmount(rec, f.Fuel, engine.CargoFuel, &codes)
		}
		le.PutUint16(rec[at:], codes)
	}
	if !whole {
		rec = append(rec, f.Heading[0], f.Heading[1], f.LastMove, f.Unknown77)
		o.w.Block(blkFleet, le.AppendUint32(rec, o.fleetMass(f)))
		return
	}
	at := len(rec)
	rec, mask = append(rec, 0, 0), 0
	for n, d := range f.Damage {
		if d != 0 {
			mask |= 1 << n
			rec = le.AppendUint16(rec, d)
		}
	}
	le.PutUint16(rec[at:], mask)
	o.w.Block(blkFleetFull, append(rec, f.BattlePlan, byte(len(f.Waypoints))))
	for n, w := range f.Waypoints {
		if o.x.kept.keepsPlace[[2]int{int(f.ID), n}] {
			w.Flags |= engine.WaypointKeepsPlace
		}
		b := appendStruct(nil, w)
		if w.Task() != engine.TaskNone {
			o.w.Block(blkWaypointAll, b)
		} else {
			o.w.Block(blkWaypoint, b[:8])
		}
	}
	if f.Name != "" {
		o.w.Block(blkFleetName, appendName(nil, f.Name))
	}
}

// fleetMass is the mass with cargo. A fleet that was read has it in place of the damage.
func (o *out) fleetMass(f *engine.Fleet) uint32 {
	if o.x.kept.isRead {
		return uint32(f.Damage[0]) | uint32(f.Damage[1])<<16
	}
	var mass uint32
	for n := range f.ShipCount {
		if f.Ships(n) > 0 {
			mass += uint32(f.ShipCount[n]) * uint32(o.g.ShipDesigns[f.Owner][n].Mass)
		}
	}
	for _, c := range f.Cargo {
		mass += c
	}
	return mass
}
