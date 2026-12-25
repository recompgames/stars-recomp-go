package engine

import "slices"

// ChangeCargo changes the amount of a cargo of a fleet as far as the fleet can give or take, and answers with
// the change that was made.
func (g *Game) ChangeCargo(f *Fleet, kind int, change int32) int32 {
	amount := f.amount(kind)
	change = noMoreThanThere(*amount, change)
	if kind == CargoColonists && f.Version != CurrentRecordVersion {
		change = 0 // they do not go to fleets of others
	}
	room := g.FleetFuelCapacity(f) - int32(f.Fuel)
	if kind != CargoFuel {
		room = g.FleetCargoCapacity(f) - int32(f.Cargo[0]+f.Cargo[1]+f.Cargo[2]+f.Cargo[3])
	}
	change = min(change, room)
	*amount += uint32(change)
	return change
}

func noMoreThanThere(amount uint32, change int32) int32 {
	if int32(amount)+change < 0 {
		return -int32(amount)
	}
	return change
}

// ChangeCargo is that for a planet, which has room for everything but fuel.
func (p *Planet) ChangeCargo(kind int, change int32) int32 {
	if kind == CargoFuel {
		return 0
	}
	change = noMoreThanThere(p.SurfaceCargo[kind], change)
	p.SurfaceCargo[kind] += uint32(change)
	return change
}

// ChangeCargo is that for a packet or salvage, which has minerals only.
func (m *MapObject) ChangeCargo(kind int, change int32) int32 {
	const unit = 100 // kT, of the size
	if kind >= Minerals {
		return 0
	}
	change = noMoreThanThere(uint32(int32(m.Mineral(kind))), change)
	room := int32(*m.PacketSize()&PacketSizeMask) * unit
	for n := range Minerals {
		room -= int32(m.Mineral(n))
	}
	change = min(change, room)
	m.Data[1+kind] += uint16(change)
	return change
}

// DuplicateFleet makes an empty fleet with the place, the battle plan and the waypoints of another one.
func (g *Game) DuplicateFleet(from *Fleet) *Fleet {
	f := g.CreateFleet(from.Owner, from.PlanetID)
	if from.PlanetID == None {
		f.X, f.Y = from.X, from.Y
	}
	f.Flags |= from.Flags & FleetRepeatsOrders
	f.Version, f.BattlePlan, f.Waypoints = from.Version, from.BattlePlan, slices.Clone(from.Waypoints)
	return f
}

// DeleteFleet takes a fleet out of the game. Waypoints that lead to it lead to another thing at the place;
// fleets of player are chosen before those of others.
func (g *Game) DeleteFleet(gone *Fleet, player uint16) {
	n := slices.Index(g.Fleets, gone)
	if n < 0 {
		return
	}
	gone.Flags |= FleetEmpty
	g.retargetWaypoints(gone, player)
	g.Fleets = slices.Delete(g.Fleets, n, n+1)
	g.Players[gone.Owner].AddFleets(-1)
}

func (g *Game) retargetWaypoints(gone *Fleet, player uint16) {
	kind, target := uint16(WaypointSpace), uint16(None)
	if at := g.PlanetAt(gone.X, gone.Y); at != None {
		kind, target = WaypointPlanet, at
	}
	var found *Fleet
	for _, f := range g.Fleets {
		if f != gone && f.X == gone.X && f.Y == gone.Y && (found == nil || f.Owner == player && found.Owner != player) {
			found = f
		}
	}
	if found != nil {
		kind, target = WaypointFleet, found.ID
	}
	for _, f := range g.Fleets {
		for n := range f.Waypoints {
			w := &f.Waypoints[n]
			if w.TargetKind() != WaypointFleet || w.TargetID != gone.ID {
				continue
			}
			w.Flags, w.TargetID = w.Flags&^WaypointTargetMask|kind, target
			if kind == WaypointSpace {
				w.TargetID = uint16(n)
			}
		}
	}
}

// MergeFleets puts the fleets with the ids into self, whose own id must be among them, and tells whether there
// was another one. The damage of a design is spread evenly over its damaged ships.
func (g *Game) MergeFleets(self *Fleet, ids []uint16, player uint16) (merged bool) {
	const mostShips = 32766
	var hurt [ShipDesignsPerPlayer]uint16 // ships
	var damage [ShipDesignsPerPlayer]uint32
	for _, id := range ids {
		other := g.FleetByID(id)
		if other == nil {
			continue
		}
		for slot := range other.ShipCount {
			if other.ShipCount[slot] == 0 {
				continue
			}
			if d := other.Damage[slot]; d != 0 {
				ships := max(uint16(int32(d&FleetDamagePercentMask)*int32(other.Ships(slot))/100), 1)
				hurt[slot] += ships
				damage[slot] += uint32(int32(d>>FleetDamageShift) * int32(int16(ships)))
			}
			if other == self {
				continue
			}
			self.ShipCount[slot] += other.ShipCount[slot]
			if self.Ships(slot) < 0 {
				self.ShipCount[slot] = mostShips
			}
			other.ShipCount[slot] = 0
		}
		if other == self {
			continue
		}
		for kind := range other.Cargo {
			self.Cargo[kind] += other.Cargo[kind]
		}
		self.Fuel += other.Fuel
		g.DeleteFleet(other, player)
		merged = true
	}
	for slot := range self.ShipCount {
		self.Damage[slot] = 0
		ships, hurt := int32(self.Ships(slot)), int32(int16(hurt[slot]))
		if hurt == 0 || ships == 0 {
			continue
		}
		percent := uint16((hurt*100 + int32(int16(ships-1))) / ships)
		each := uint16(int32(damage[slot]) / hurt)
		self.Damage[slot] = each<<FleetDamageShift | percent&FleetDamagePercentMask
	}
	return merged
}

// RemoveDesign takes the ships or, from StarbaseDesignBase on, the starbases of a design out of the game, and
// the design out of the production queues.
func (g *Game) RemoveDesign(number, player uint16) {
	if number >= StarbaseDesignBase {
		for n := range g.Planets {
			if p := &g.Planets[n]; p.Owner == player && p.HasStarbase() && p.StarbaseSlot() == number-StarbaseDesignBase {
				p.Flags &^= PlanetHasStarbase
				p.DropQueuedShips()
				p.DropQueuedPackets()
			}
		}
	} else {
		for _, f := range slices.Clone(g.Fleets) {
			if f.Owner == player && f.Ships(int(number)) > 0 {
				g.dropShips(f, int(number), player)
			}
		}
	}
	for n := range g.Planets {
		if p := &g.Planets[n]; p.Owner == player {
			p.DropQueued(func(i ProdItem) bool { return i.Class() == ProdClassShip && i.Item() == number })
		}
	}
}

// dropShips takes the ships of a design from a fleet, with their part of the fuel and the cargo.
func (g *Game) dropShips(f *Fleet, slot int, player uint16) {
	dropped, kept := Fleet{ID: FleetID(player, 0), Flags: FleetEmpty}, *f
	dropped.ShipCount[slot], kept.ShipCount[slot] = f.ShipCount[slot], 0
	if kept.ShipCount == ([ShipDesignsPerPlayer]uint16{}) {
		f.ShipCount[slot] = 0
		g.DeleteFleet(f, player)
		return
	}
	g.ShareOutDamageAndCargo(&kept, &dropped)
	*f = kept
}

// DropQueued takes entries out of the production queue; a queue without entries goes away.
func (p *Planet) DropQueued(drop func(ProdItem) bool) {
	if len(p.Queue) == 0 {
		return
	}
	if p.Queue = slices.DeleteFunc(p.Queue, drop); len(p.Queue) == 0 {
		p.Queue = nil
	}
}

// DropQueuedPackets: the planet lost its mass driver, so no packets are built any more.
func (p *Planet) DropQueuedPackets() {
	p.DropQueued(func(i ProdItem) bool {
		return i.Class() == ProdClassPlanet && i.Item() >= ProdPacketIronium && i.Item() <= ProdPacketMixed
	})
}

// DropQueuedShips: the planet lost its dock, so no ships are built any more, and starbases are begun anew.
func (p *Planet) DropQueuedShips() {
	p.DropQueued(func(i ProdItem) bool { return i.Class() == ProdClassShip && i.Item() < StarbaseDesignBase })
	for n, i := range p.Queue {
		if i.Class() == ProdClassShip {
			p.Queue[n] = i.WithPercent(0)
		}
	}
}

// DeleteBattlePlan takes a plan away from a player; the fleets that have it get the one before it, and the
// plans behind it move up. The first plan cannot be deleted.
func (g *Game) DeleteBattlePlan(number int, player uint16) {
	for _, f := range g.Fleets {
		if f.Owner == player && int(f.BattlePlan) >= number {
			f.BattlePlan--
		}
	}
	plans := slices.Delete(g.BattlePlans[player], number, number+1)
	for n := number; n < len(plans); n++ {
		plans[n].OwnerAndNumber = plans[n].OwnerAndNumber&15 | uint8(n)<<4
	}
	g.BattlePlans[player] = plans
}
