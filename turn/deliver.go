package turn

import (
	"github.com/recompgames/stars-recomp-go/engine"
)

// designInText is a design as messages name it. Starbases have numbers from StarbaseDesignBase on.
func designInText(player, number uint16) uint16 { return player<<5 | number }

func (y *year) canBuild(player uint16, d *engine.ShipDesign) bool {
	return !d.IsFree() && y.DesignUsable(d, player)
}

// deliver gives a planet what its production has finished. The result is false when nothing came of it.
func (y *year) deliver(p *engine.Planet, class, item uint16, count int16) bool {
	switch class {
	case engine.ProdClassShip:
		if item >= engine.StarbaseDesignBase {
			return y.deliverStarbase(p, item-engine.StarbaseDesignBase)
		}
		return y.deliverShips(p, int(item), count)
	case engine.ProdClassPlanet:
		switch item {
		case engine.ProdAutoMines, engine.ProdMine, engine.ProdAutoFactories, engine.ProdFactory, engine.ProdAutoDefenses, engine.ProdDefense:
			return y.deliverInstallations(p, item, count)
		case engine.ProdAutoPackets, engine.ProdPacketIronium, engine.ProdPacketBoranium, engine.ProdPacketGermanium, engine.ProdPacketMixed:
			return y.deliverPacket(p, item, count)
		case engine.ProdAutoMinTerraform, engine.ProdAutoMaxTerraform, engine.ProdTerraform:
			y.deliverTerraforming(p, count)
			return true
		case engine.ProdGenesisDevice:
			y.rebuildPlanet(p)
			return true
		}
		if item >= engine.ProdScannerFirst && item <= engine.ProdScannerBest {
			y.deliverScanner(p, item)
		}
		return item <= engine.ProdScannerBest // alchemy is in the stock already
	}
	return false
}

func (y *year) deliverStarbase(p *engine.Planet, n uint16) bool {
	const newStarbase, newStarbaseDock, newStarbaseAnyShip = 205, 206, 207
	owner := p.Owner
	designs := &y.StarbaseDesigns[owner]
	d := &designs[n]
	if !y.canBuild(owner, d) {
		return false
	}
	message := uint16(newStarbaseDock)
	switch d.DockCapacity {
	case 0:
		message = newStarbase
	case engine.DockAny:
		message = newStarbaseAnyShip
	}
	y.send(owner, message, p.ID, p.ID, designInText(owner, n+engine.StarbaseDesignBase), y.Hull(d.Hull).Hold)

	if p.HasStarbase() {
		old := &designs[p.StarbaseSlot()]
		if int16(old.Hull) > int16(d.Hull) {
			p.DropQueuedShips()
		}
		old.TotalRemaining--
	} else {
		p.Flags |= engine.PlanetHasStarbase
	}
	p.StarbaseLow = p.StarbaseLow&^engine.StarbaseDesignMask | n
	if warp, two := y.MassDriverWarp(p); warp > 0 {
		p.DriverTarget = p.DriverTarget&^engine.TargetWarpMask | uint16(two+warp-engine.TargetWarpBase)<<engine.TargetWarpShift&engine.TargetWarpMask
	} else {
		p.DriverTarget &^= engine.TargetWarpMask | engine.TargetPlanetMask
		p.DropQueuedPackets()
	}
	d.TotalBuilt++
	d.TotalRemaining++
	return true
}

// addNewShips puts new ships of a design into a fleet and counts them for the design.
func (y *year) addNewShips(f *engine.Fleet, slot int, count int16) {
	f.ShipCount[slot] += uint16(count)
	d := &y.ShipDesigns[f.Owner][slot]
	d.TotalRemaining += uint32(int32(count))
	d.TotalBuilt += uint32(int32(count))
}

// fleetWithRoom is the first fleet of the owner at the planet that can take more ships of a design.
func (y *year) fleetWithRoom(p *engine.Planet, slot int, count int16) *engine.Fleet {
	const mostShips = 0x7ffe
	for _, f := range y.Fleets {
		if int16(f.Owner) > int16(p.Owner) {
			break
		}
		here := engine.Point{X: f.Waypoints[0].X, Y: f.Waypoints[0].Y}
		if f.Owner == p.Owner && here == y.Positions[p.ID] && f.Ships(slot) < mostShips-count {
			return f
		}
	}
	return nil
}

// spreadDamage spreads the damage of the ships of a design over those that will join them.
func (y *year) spreadDamage(f *engine.Fleet, slot int, joining int16) {
	word, ships := f.Damage[slot], int32(f.Ships(slot))
	f.Damage[slot] = 0
	level := int32(word >> engine.FleetDamageShift)
	if ships == 0 || level == 0 {
		return
	}
	strength, total := int32(y.ShipDesigns[f.Owner][slot].Strength), int32(int16(ships)+joining)
	damaged := int32(int16(int32(word&engine.FleetDamagePercentMask) * ships / 100))
	if damaged == 0 {
		damaged = 1
	}
	hurt := level * strength / 10 * damaged / 50
	percent := engine.Idiv32(damaged*100, total) & engine.FleetDamagePercentMask
	if percent == 0 {
		percent = 1
	}
	damaged = int32(int16(percent * total / 100))
	if damaged == 0 {
		damaged = 1
	}
	level = engine.Idiv32(engine.Idiv32(hurt*5, damaged)*100, strength)
	f.Damage[slot] = uint16(level)<<engine.FleetDamageShift | uint16(percent)
}

// joinFleet: the player has as many fleets as possible, so the new ships join one that is there.
func (y *year) joinFleet(p *engine.Planet, slot int, count int16) bool {
	const shipsLost, shipsJoined = 186, 313
	inText := designInText(p.Owner, uint16(slot))
	f := y.fleetWithRoom(p, slot, count)
	if f == nil {
		y.send(p.Owner, shipsLost, p.ID, p.ID, uint16(count), inText)
		return false
	}
	y.spreadDamage(f, slot, count)
	y.addNewShips(f, slot, count)
	y.send(p.Owner, shipsJoined, f.ID|aboutTheFleet, p.ID, uint16(count), inText, f.ID)
	return true
}

func (y *year) deliverShips(p *engine.Planet, slot int, count int16) bool {
	const ( // each message has a form for one ship and behind it one for more
		plansLost       = 79
		shipBuilt       = 47
		shipBuiltRouted = 49
		shipBuiltNoFuel = 51
	)
	owner := p.Owner
	if !p.HasStarbase() {
		return false
	}
	if !y.canBuild(owner, &y.ShipDesigns[owner][slot]) {
		y.send(owner, plansLost, p.ID, uint16(slot+1))
		return false
	}
	if y.Players[owner].FleetCount() == engine.MaxFleetsPerPlayer {
		return y.joinFleet(p, slot, count)
	}
	f := y.CreateFleet(owner, p.ID)
	y.addNewShips(f, slot, count)
	f.Fuel = uint32(y.FleetFuelCapacity(f))
	message, subject, inText := uint16(shipBuilt), f.ID|aboutTheFleet, designInText(owner, uint16(slot))
	route, target := p.RouteTarget&engine.TargetPlanetMask, uint16(0)
	if route != 0 {
		target = route - 1
		y.routeFleetFromPlanet(f, p)
		message = shipBuiltRouted
		if f.Waypoints[1].Warp() == 0 {
			message = shipBuiltNoFuel
		}
	} else {
		y.setMiningTask(f, p)
	}
	if count != 1 {
		y.send(owner, message+1, subject, p.ID, uint16(count), inText, target)
	} else {
		y.send(owner, message, subject, p.ID, inText, target)
	}
	return true
}

// deliverInstallations: mines, factories or defenses, no more than the planet can run. One message stands for
// all that were built in the year.
func (y *year) deliverInstallations(p *engine.Planet, item uint16, count int16) bool {
	const factoryBuilt, mineBuilt, defenseBuilt = 53, 55, 57 // and behind each its form for more than one
	var message uint16
	switch item {
	case engine.ProdMine, engine.ProdAutoMines:
		if count = min(count, y.FullMines(p, p.Owner)-int16(p.Mines())); count > 0 {
			p.SetMines(p.Mines() + uint16(count))
		}
		message = mineBuilt
	case engine.ProdFactory, engine.ProdAutoFactories:
		if count = min(count, y.FullFactories(p, p.Owner)-int16(p.Factories())); count > 0 {
			p.SetFactories(p.Factories() + uint16(count))
		}
		message = factoryBuilt
	default:
		if count = min(count, y.FullDefenses(p, p.Owner)-int16(p.Defenses())); count > 0 {
			p.SetDefenses(p.Defenses() + uint16(count))
		}
		message = defenseBuilt
	}
	if count <= 0 {
		return false
	}
	if count += y.takeBack(p.Owner, message, p.ID); count > 1 {
		y.send(p.Owner, message+1, p.ID, uint16(count), p.ID)
	} else {
		y.tellOwner(p, message, 0)
	}
	return true
}

// packetToJoin is the packet of the owner that starts here this year with the same target and speed and can
// take more.
func (y *year) packetToJoin(p *engine.Planet, warpCode, overSpeed uint16) *engine.MapObject {
	const fullSize = 1630
	for _, m := range y.MapObjects {
		if m.Owner() == p.Owner && m.Kind() == engine.KindPacket && (engine.Point{X: m.X, Y: m.Y}) == y.Positions[p.ID] &&
			*m.PacketTarget()&engine.TargetWarpMask>>engine.TargetWarpShift == warpCode &&
			int(p.DriverTarget&engine.TargetPlanetMask)-int(*m.PacketTarget()&engine.TargetPlanetMask) == 1 &&
			*m.PacketSize()>>engine.PacketOverWarpShift == overSpeed && *m.PacketSize()&engine.PacketSizeMask < fullSize {
			return m
		}
	}
	return nil
}

func (y *year) deliverPacket(p *engine.Planet, item uint16, count int16) bool {
	const (
		noDriver, noTarget, packetSent, packetCombined, noRoom = 209, 210, 211, 212, 297

		mostMinerals = 0x7ff8
		slowest      = 5
		mostOver     = 3
	)
	trait := y.Players[p.Owner].PrimaryTrait()
	driver, two := y.MassDriverWarp(p)
	route := p.DriverTarget & engine.TargetPlanetMask
	if driver == 0 {
		y.tellOwner(p, noDriver, 0)
		return false
	}
	if route == 0 {
		y.tellOwner(p, noTarget, 0)
		return false
	}
	mixed := item == engine.ProdPacketMixed || item == engine.ProdAutoPackets
	each := int32(100)
	switch physics := trait == engine.TraitPacketPhysics; {
	case mixed && physics:
		each = 25
	case mixed:
		each = 40
	case physics:
		each = 70
	}
	var amount [engine.Minerals]int16
	for k := range amount {
		if mixed || int(item)-k == engine.ProdPacketIronium {
			amount[k] = int16(min(each*int32(count), mostMinerals))
		}
	}

	safe := two + driver
	warp := int16(p.DriverTarget&engine.TargetWarpMask>>engine.TargetWarpShift) + engine.TargetWarpBase
	if warp < slowest || driver+mostOver < warp {
		warp = safe
	}
	over := max(warp-safe, 0)
	if trait == engine.TraitInterstellarTraveler && over < mostOver {
		over++
	}
	warpCode := uint16(warp - engine.TargetWarpBase)

	packet := y.packetToJoin(p, warpCode, uint16(over))
	combined := packet != nil
	if !combined {
		if packet = y.CreateMapObject(p.Owner, engine.KindPacket); packet == nil {
			y.tellOwner(p, noRoom, 0)
			return true
		}
	} else {
		*packet.PacketSize() &^= engine.PacketSizeMask
	}
	size := *packet.PacketSize()
	for k, minerals := range amount {
		if combined {
			if minerals += packet.Mineral(k); minerals < 0 {
				minerals = mostMinerals
			}
		}
		packet.SetMineral(k, minerals)
		size += uint16((minerals + 9) / 10)
	}
	if combined {
		*packet.PacketSize() = *packet.PacketSize()&^engine.PacketSizeMask | size&engine.PacketSizeMask
		y.tellOwner(p, packetCombined, route-1)
		return true
	}
	*packet.PacketSize() = uint16(over)<<engine.PacketOverWarpShift | size&engine.PacketSizeMask
	*packet.PacketTarget() = warpCode<<engine.TargetWarpShift&engine.TargetWarpMask | (route-1)&engine.TargetPlanetMask
	packet.X, packet.Y = y.Positions[p.ID].X, y.Positions[p.ID].Y
	y.tellOwner(p, packetSent, route-1)
	return true
}

// rebuildPlanet: the Genesis Device makes a new world with a new environment and new minerals; what was built
// on it is gone.
func (y *year) rebuildPlanet(p *engine.Planet) {
	const reborn = 283
	for player := range y.Header.PlayerCount {
		y.send(player, reborn, p.ID, p.ID)
	}
	if !y.Players[p.Owner].LivesInStarbases() {
		p.SetMines(0)
		p.SetFactories(0)
		p.SetScanner(engine.PlanetNoScanner)
		p.SetDefenses(0)
	}
	for k := range engine.Minerals {
		p.SurfaceCargo[k] = 0
		value := y.Random.Below(50)
		value += y.Random.Below(50) + 1
		p.EnvOriginal[k], p.EnvCurrent[k] = uint8(value), uint8(value)
		minerals := y.Random.Below(40)
		minerals += y.Random.Below(40) + 25
		p.MineralConcentration[k] = uint8(minerals)
	}
}

func (y *year) deliverScanner(p *engine.Planet, item uint16) {
	const scannerBuilt = 124
	scanner := uint8(item - engine.ProdScannerFirst)
	if item == engine.ProdScannerBest {
		scanner = y.BestPlanetScanner(p.Owner)
	}
	y.send(p.Owner, scannerBuilt, p.ID, p.ID, engine.PartsPlanetary, uint16(scanner))
	p.SetScanner(scanner)
}

func (y *year) deliverTerraforming(p *engine.Planet, count int16) {
	const terraformed = 123
	for ; count != 0; count-- {
		axis := y.BestTerraformAxis(p, true)
		if axis == 0 {
			continue
		}
		k, step, rises := uint16(engine.Abs16(axis)-1), int16(-1), uint16(0)
		if axis > 0 {
			step, rises = 1, 1
		}
		value := shiftEnvironment(&p.EnvCurrent[k], step)
		y.send(p.Owner, terraformed, p.ID, p.ID, rises, k, k<<8+uint16(value))
	}
}

// shiftEnvironment changes one value of an environment, which stays from 1 to 99.
func shiftEnvironment(value *uint8, step int16) int16 {
	moved := max(min(int16(int8(*value))+step, 99), 1)
	*value = uint8(moved)
	return moved
}

// setMiningTask: a new fleet with mining robots gets to work: it joins a fleet of its owner that can mine
// there, or mines itself (set_mining_waypoint_task).
func (y *year) setMiningTask(f *engine.Fleet, p *engine.Planet) {
	const mostMining = 4000
	f.BattlePlan = 0
	unowned := p.Owner == engine.None
	if !unowned && (!y.Players[f.Owner].LivesInStarbases() || p.Owner != f.Owner) || y.FleetMiningRate(f) == 0 {
		return
	}
	here := &f.Waypoints[0]
	for _, other := range y.Fleets {
		if !unowned || int16(other.Owner) > int16(f.Owner) {
			break
		}
		if other.Owner != f.Owner || other.Flags&engine.FleetEmpty != 0 || other == f || other.X != f.X || other.Y != f.Y {
			continue
		}
		if rate := y.FleetMiningRate(other); rate > 0 && rate < mostMining {
			here.SetTask(engine.TaskMerge)
			here.Flags = here.Flags&^engine.WaypointTargetMask | engine.WaypointFleet
			here.TargetID = other.ID
			return
		}
	}
	here.SetTask(engine.TaskRemoteMining)
}
