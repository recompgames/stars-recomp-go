package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

const fleetBlownUp = 0x10 // Fleet.Flags: a field has gone off below the fleet in this year

const (
	msgNoMineLayers     = 191
	msgFieldSwept       = 190
	msgFleetSwept       = 194
	msgMinesLaid        = 195
	msgMinesAdded       = 196
	msgMinesStopped     = 197 // these to the owner of the fleet
	msgMinesDamaged     = 198
	msgMinesKilled      = 199
	msgMinesDestroyed   = 200 // and there is salvage
	msgFieldStopped     = 201 // these to that of the field
	msgFieldDamaged     = 202
	msgFieldKilled      = 203
	msgFieldDestroyed   = 204
	msgStarbaseSwept    = 244
	msgMinesNothingLeft = 351
	msgBlastHurt        = 352 // the field was set off
	msgBlastLost        = 353
	msgOwnBlast         = 354
	msgFieldBlastHurt   = 355
	msgFieldBlastLost   = 356
	msgTooManyObjects   = 382
)

// hideMinefields: nobody sees a minefield any more until somebody finds it (step 3, hide_minefields).
func (y *year) hideMinefields() {
	for _, m := range y.MapObjects {
		if m.Kind() == engine.KindMinefield {
			*m.SeenByMask() = 0
		}
	}
}

// crossing is a part of a course inside minefields, in light years from the start.
type crossing struct{ from, to int16 }

// crossings are the parts inside the fields of one type, in order.
type crossings []crossing

// add puts a part in. Parts that overlap or touch, also with a gap of one, become one; a ninth part is dropped.
func (c *crossings) add(from, to int16) {
	const most = 8
	list := *c
	at := 0
	for at < len(list) && from > list[at].to {
		at++
	}
	if at == len(list) || list[at].from-1 > to {
		if len(list) < most {
			*c = slices.Insert(list, at, crossing{from, to})
		}
		return
	}
	here := &list[at]
	here.from = min(here.from, from)
	if here.to >= to {
		return
	}
	here.to = to
	next := at + 1
	for next < len(list) && to >= list[next].from {
		next++
	}
	here.to = max(to, list[next-1].to)
	*c = slices.Delete(list, at+1, next)
}

// mineBonus is how many warps faster than others a race may go through minefields.
func mineBonus(race *engine.Player) int16 {
	switch race.PrimaryTrait() {
	case engine.TraitSpaceDemolition:
		return 2
	case engine.TraitSuperStealth:
		return 1
	}
	return 0
}

// hostileMinefields calls each with the minefields that a player has to fear.
func (y *year) hostileMinefields(player uint16, each func(*engine.MapObject)) {
	for _, m := range y.MapObjects {
		if m.Kind() == engine.KindMinefield && m.Owner() != player && !y.isFriend(m.Owner(), player) {
			each(m)
		}
	}
}

// firstHit finds where a fleet that goes too fast hits a mine: each light year inside the fields is rolled for,
// in order, each type for itself.
func (y *year) firstHit(fields *[3]crossings, warp, bonus int16) (at int16, mineType uint8, hit bool) {
	var used [3]int
	for {
		start, next := int16(10000), -1
		for t, list := range fields {
			if used[t] < len(list) && list[used[t]].from < start {
				start, next = list[used[t]].from, t
			}
		}
		if next < 0 {
			return 0, 0, false
		}
		rule := &y.Data.Rules.Minefields[next]
		tooFast := warp - rule.SafeWarp - bonus
		for i := int16(0); tooFast > 0 && i < fields[next][used[next]].to-start; i++ {
			if int16(y.Random.Below(1000)) < tooFast*rule.HitChance {
				return start + i, uint8(next), true
			}
		}
		used[next]++
	}
}

// hitsMinefield: a fleet goes a distance on its way to the next waypoint. When it hits mines, at is the way up
// to there (fleet_hits_minefield).
func (y *year) hitsMinefield(f *engine.Fleet, distance int16) (at int16, hit bool) {
	const slowest, fastest = 3, 10
	goal, bonus := f.Waypoints[1], mineBonus(&y.Players[f.Owner])
	warp := int16(slowest) // that of the way it really goes this year
	for warp < fastest && int32(warp)*int32(warp) < int32(distance-1) {
		warp++
	}
	if slowest+bonus >= warp || goal.X == f.X && goal.Y == f.Y {
		return 0, false
	}
	var fields [3]crossings
	y.hostileMinefields(f.Owner, func(m *engine.MapObject) {
		if from, to, inside := engine.RouteInCircle(f.X, f.Y, goal.X, goal.Y, m.X, m.Y, m.MineCount(), distance); inside {
			fields[m.MineType()].add(from, to)
		}
	})
	at, mineType, hit := y.firstHit(&fields, warp, bonus)
	if !hit {
		return 0, false
	}
	b := blast{fleet: f, mineType: mineType}
	y.damageByMines(&b)
	dx, dy := int16(goal.X-f.X), int16(goal.Y-f.Y)
	square := engine.F80FromInt32(engine.DistanceSquared(f.X, f.Y, goal.X, goal.Y))
	length := int16(square.Sqrt().Add(engine.F80FromFloat64(0.5)).Ftol())
	b.x, b.y = f.X+uint16(engine.MulDiv(dx, at, length)), f.Y+uint16(engine.MulDiv(dy, at, length))
	if b.killed != 0 {
		y.leaveMineSalvage(&b)
	}
	nearest := int32(100000000)
	y.hostileMinefields(f.Owner, func(m *engine.MapObject) {
		if edge := engine.DistanceSquared(m.X, m.Y, b.x, b.y) - m.MineCount(); m.MineType() == mineType && edge < nearest {
			nearest, b.field = edge, m
		}
	})
	y.reportBlast(&b)
	y.shrinkMinefield(b.field, f.Owner)
	f.Flags |= engine.FleetHurt
	return at, true
}

// blowUp: the owner of a minefield sets it off below a fleet.
func (y *year) blowUp(f *engine.Fleet, field *engine.MapObject) {
	b := blast{fleet: f, field: field, setOff: true, mineType: field.MineType(), x: field.X, y: field.Y}
	if y.damageByMines(&b) {
		y.reportBlast(&b)
		f.Flags |= engine.FleetHurt
	}
}

// blast is what mines do to a fleet.
type blast struct {
	fleet    *engine.Fleet
	field    *engine.MapObject
	setOff   bool // by its owner, not hit
	mineType uint8
	x, y     uint16

	ships   int32 // of the fleet before
	victims []int // the design slots that were hit
	killed  uint16
	damage  int32
	lost    [engine.ShipDesignsPerPlayer]uint16
	salvage *engine.MapObject
}

// damageByMines damages or destroys the ships of a fleet, design by design. It is false when nothing happened,
// only for a field that is set off.
func (y *year) damageByMines(b *blast) bool {
	const smallFleet, unit, allShips = 5, 500, 100
	f, scoops := b.fleet, 0
	for slot := range f.ShipCount {
		if ships := f.Ships(slot); ships > 0 {
			b.ships += int32(ships)
			if y.HasRamScoop(&y.ShipDesigns[f.Owner][slot]) {
				scoops = 1
			}
		}
	}
	rule := &y.Data.Rules.Minefields[b.mineType]
	forEngine := rule.EngineDamage[scoops]
	if forEngine == 0 {
		return true
	}
	extra := rule.FleetDamage[scoops] - forEngine*int16(b.ships) // only for the first design
	if b.ships >= smallFleet || extra < 0 {
		extra = 0
	}
	left := *f
	for slot := range f.ShipCount {
		ships, d := int32(f.Ships(slot)), &y.ShipDesigns[f.Owner][slot]
		if ships <= 0 || b.setOff && b.field.Owner() == f.Owner && engine.IsMineLayer(d.Hull) {
			continue
		}
		b.victims = append(b.victims, slot)
		strength := int32(d.Strength)
		shields := int32(y.DesignShieldStrength(d, f.Owner)) * ships
		damage := (ships*int32(forEngine) + int32(extra)) * int32(d.Slots[0].Count)
		b.damage += damage
		hurt := int32(f.Damage[slot]&engine.FleetDamagePercentMask) * ships / 100
		before := hurt * strength * int32(f.Damage[slot]>>engine.FleetDamageShift) / unit
		each := (before - min(damage>>1, shields) + damage) / ships // shields take at most half of it
		extra = 0
		if strength < each {
			b.killed += uint16(ships)
			b.lost[slot] = uint16(ships)
			left.ShipCount[slot] = 0
		} else {
			level := uint16(each*unit/strength) << engine.FleetDamageShift
			if level == 0 {
				level = 1 << engine.FleetDamageShift
			}
			left.Damage[slot] = level | allShips
		}
	}
	if b.setOff && b.damage == 0 {
		return false
	}
	if int32(int16(b.killed)) == b.ships {
		*f = left
		f.Flags |= engine.FleetEmpty
	} else {
		y.loseShips(f, &left, b.lost)
	}
	return true
}

// leaveMineSalvage: the minerals of a fleet become salvage, added to what is at the place already.
// QUIRK: they are what the fleet still has after the losses, so the survivors lose all their minerals.
func (y *year) leaveMineSalvage(b *blast) {
	for _, m := range y.MapObjects {
		if m.X == b.x && m.Y == b.y && m.Kind() == engine.KindPacket && *m.PacketTarget()&engine.TargetWarpMask == 0 {
			b.salvage = m
			break
		}
	}
	var minerals [engine.Minerals]int32
	for kind := range minerals {
		minerals[kind] = int32(b.fleet.Cargo[kind])
	}
	useUpAsSalvage(y.Game, &b.salvage, &minerals, b.fleet.Owner, b.x, b.y)
	for kind, amount := range minerals {
		b.fleet.Cargo[kind] = uint32(amount)
	}
}

// reportBlast tells both owners. A space demolition race also learns the designs that hit its mines.
func (y *year) reportBlast(b *blast) {
	const mostShown = 32760
	f, field, owner := b.fleet, b.field, b.field.Owner()
	if y.Players[owner].PrimaryTrait() == engine.TraitSpaceDemolition {
		for slot := range f.ShipCount {
			if slices.Contains(b.victims, slot) || len(b.victims) == 0 && f.Ships(slot) > 0 {
				y.ShipDesigns[f.Owner][slot].SeenByPlayers |= playerBit(owner)
			}
		}
	}
	about, mines, damage := f.ID|aboutTheFleet, uint16(b.mineType), uint16(min(b.damage, mostShown))
	// The messages for a field that was hit, and for one that was set off.
	tell := func(message, blastMessage, fieldMessage, fieldBlastMessage uint16, values ...uint16) {
		if b.setOff {
			message, fieldMessage = blastMessage, fieldBlastMessage
		}
		if owner != f.Owner {
			y.send(f.Owner, message, about, append([]uint16{about, owner, mines, b.x, b.y}, values...)...)
		}
		y.send(owner, fieldMessage, about, append([]uint16{about, mines, b.x, b.y}, values...)...)
	}
	switch {
	case damage == 0:
		tell(msgMinesStopped, msgMinesStopped, msgFieldStopped, msgFieldStopped)
	case b.killed == 0:
		tell(msgMinesDamaged, msgBlastHurt, msgFieldDamaged, msgFieldBlastHurt, damage)
	case int32(int16(b.killed)) < b.ships:
		tell(msgMinesKilled, msgBlastLost, msgFieldKilled, msgFieldBlastLost, damage, b.killed)
	default:
		name := y.FleetNameCode(&engine.Fleet{ID: f.ID, Owner: f.Owner, ShipCount: b.lost})
		thing := field.IDKind
		if b.salvage != nil {
			thing = b.salvage.IDKind
		}
		switch {
		case owner == f.Owner:
		case b.salvage != nil:
			y.send(f.Owner, msgMinesDestroyed, aboutTheMapObject, thing, name, owner, mines, b.x, b.y)
		default:
			y.send(f.Owner, msgMinesNothingLeft, aboutNothing, name, owner, mines, b.x, b.y)
		}
		if b.salvage == nil && owner == f.Owner {
			y.send(owner, msgOwnBlast, aboutNothing, name, mines, b.x, b.y)
		} else {
			y.send(owner, msgFieldDestroyed, aboutTheMapObject, thing, f.ID, mines, b.x, b.y)
		}
	}
}

// shrinkMinefield: the mines that a fleet hit are gone: a twentieth of the field, at least 10, but of a big
// field a hundredth.
func (y *year) shrinkMinefield(field *engine.MapObject, player uint16) {
	mines := field.MineCount()
	loss := max(mines/20, 10)
	if loss > 50 {
		loss = max(mines/100, 50)
	}
	if mines <= loss {
		y.RemoveMapObject(field)
		return
	}
	field.SetMineCount(mines - loss)
	*field.SeenByMask() |= playerBit(player)
	*field.KnownToMask() |= playerBit(player)
}

// wearDownMinefields: minefields decay and detonate (step 7, the minefields of wear_down_map_objects).
func (y *year) wearDownMinefields() {
	for _, f := range y.Fleets {
		f.Flags &^= fleetBlownUp
	}
	for n := 0; n < len(y.MapObjects); n++ {
		if m := y.MapObjects[n]; m.Kind() == engine.KindMinefield && y.wearDownMinefield(m) {
			y.RemoveMapObject(m)
			n--
		}
	}
}

// wearDownMinefield: a field loses 2 percent, 4 more for each planet in it, or 1 for the race of space
// demolition, and 25 more when it goes off. It tells whether the field is gone.
func (y *year) wearDownMinefield(m *engine.MapObject) bool {
	const least, most = 10, 50
	if m.Detonating() != 0 {
		for _, f := range y.Fleets {
			if f.Flags&(engine.FleetEmpty|fleetBlownUp) == 0 && engine.DistanceSquared(f.X, f.Y, m.X, m.Y) <= m.MineCount() {
				y.blowUp(f, m)
				f.Flags |= fleetBlownUp
			}
		}
	}
	perPlanet := int16(4)
	if y.Players[m.Owner()].PrimaryTrait() == engine.TraitSpaceDemolition {
		perPlanet = 1
	}
	percent := min(int32(y.PlanetsWithin(m.X, m.Y, m.MineCount())*perPlanet+2), most)
	if m.Detonating() != 0 {
		percent += 25
	}
	loss := max(m.MineCount()*percent/100, percent)
	if m.MineType() != engine.MineSpeedTrap {
		loss = max(loss, least)
	}
	if m.MineCount() <= loss {
		return true
	}
	m.SetMineCount(m.MineCount() - loss)
	return false
}

// sweeper is a fleet or a starbase whose beams sweep mines.
type sweeper struct {
	rating          int32
	owner, x, y     uint16
	message, id     uint16 // the report to the owner
	subject, knower uint16 // knower gets to know a field that remains
	attacks         func(player uint16) bool
}

// sweepMines: beams sweep the minefields of others, first those of the fleets, then those of the starbases
// (step 13, sweep_mines).
// QUIRK: a field that a starbase sweeps becomes known to the owner of the last fleet of the table. Without any
// fleet the original reads memory that it never set; here no starbase sweeps then.
func (y *year) sweepMines() {
	if len(y.Fleets) == 0 {
		return
	}
	for _, f := range y.Fleets {
		if f.Flags&engine.FleetEmpty == 0 {
			y.sweepAround(&sweeper{y.FleetBeamRating(f), f.Owner, f.X, f.Y, msgFleetSwept, f.ID, f.ID | aboutTheFleet, f.Owner,
				func(player uint16) bool { return planAttacksPlayer(y.Game, f, player) }})
		}
	}
	last := y.Fleets[len(y.Fleets)-1].Owner
	for n := range y.Planets {
		if p := &y.Planets[n]; p.HasStarbase() && p.Owner != engine.None {
			rating, place := y.DesignBeamRating(&y.StarbaseDesigns[p.Owner][p.StarbaseSlot()]), y.Positions[p.ID]
			y.sweepAround(&sweeper{rating, p.Owner, place.X, place.Y, msgStarbaseSwept, p.ID, p.ID, last,
				func(player uint16) bool { return !y.isFriend(p.Owner, player) }})
		}
	}
}

// sweepAround sweeps all fields that the sweeper is in, each with the full rating. A field does not shrink
// further than to the sweeper, who is then just outside.
func (y *year) sweepAround(s *sweeper) {
	if s.rating <= 0 {
		return
	}
	for n := 0; n < len(y.MapObjects); n++ {
		m := y.MapObjects[n]
		if m.Kind() != engine.KindMinefield || m.Owner() == s.owner || !s.attacks(m.Owner()) {
			continue
		}
		distance, mines := engine.DistanceSquared(s.x, s.y, m.X, m.Y), m.MineCount()
		if distance > mines {
			continue
		}
		swept := s.rating
		if m.MineType() == engine.MineSpeedTrap {
			swept /= 3
		}
		swept = max(swept, 2)
		if mines-swept < distance-1 {
			swept = mines - distance + 1
		}
		swept = min(swept, mines)
		low, high := uint16(swept), uint16(swept>>16)
		y.send(s.owner, s.message, s.subject, s.id, low, high, m.Owner(), uint16(m.MineType()), m.X, m.Y)
		y.send(m.Owner(), msgFieldSwept, aboutTheMapObject, m.IDKind, low, high, uint16(m.MineType()), m.X, m.Y)
		if mines > swept {
			m.SetMineCount(mines - swept)
			*m.KnownToMask() |= playerBit(s.knower)
		} else {
			y.RemoveMapObject(m)
			n--
		}
	}
}

// layMines carries out the order to lay mines, after the move (phase 3). A space demolition race also lays them
// on its way to a waypoint with this order, and half as many when the fleet has moved. noLayers: the fleet
// has nothing to lay, which the owner was told, and the caller has to end the order (lay_mines_order).
func (y *year) layMines(f *engine.Fleet) (noLayers bool) {
	const forever, fullField = 5, 1000000
	here, demolition := &f.Waypoints[0], y.Players[f.Owner].PrimaryTrait() == engine.TraitSpaceDemolition
	ordered, stayed := here.Task() == engine.TaskLayMines, f.Flags&engine.FleetStayed != 0
	if !ordered && (!demolition || len(f.Waypoints) <= 1 || f.Waypoints[1].Task() != engine.TaskLayMines) {
		return false
	}
	if !stayed && !demolition {
		return false
	}
	if y.MinesLaid(f, engine.AllMines) == 0 {
		y.tellFleetOwner(f, msgNoMineLayers, f.ID)
		return true
	}
	if ordered {
		switch years := here.Orders[0]; years {
		case 0:
			here.SetTask(engine.TaskNone)
		case forever:
		default:
			here.Orders[0] = years - 1
		}
	}
	message := uint16(msgMinesLaid) // QUIRK: once a field was added to, it says so for the later types too
	for mineType := range uint8(3) {
		laid := y.MinesLaid(f, int(mineType))
		if laid == 0 {
			continue
		}
		if !stayed {
			laid /= 2
		}
		if m := y.ownMinefieldAround(f, mineType); m != nil && m.MineCount() < fullField {
			old := m.MineCount()
			middle := func(field, fleet uint16) uint16 { // it moves to the new mines
				return uint16(engine.Idiv32(int32(int16(field))*old+int32(int16(fleet))*laid, old+laid))
			}
			m.X, m.Y = middle(m.X, f.X), middle(m.Y, f.Y)
			m.SetMineCount(old + laid)
			message = msgMinesAdded
		} else if m = y.CreateMapObject(f.Owner, engine.KindMinefield); m != nil {
			m.X, m.Y = f.X, f.Y
			m.SetMineCount(laid)
			m.SetMineType(mineType)
		} else {
			y.tellFleetOwner(f, msgTooManyObjects, f.ID)
			continue
		}
		y.tellFleetOwner(f, message, f.ID, uint16(laid), uint16(laid>>16))
	}
	return false
}

// ownMinefieldAround is the nearest field of a type of its owner that a fleet is in, or nil.
func (y *year) ownMinefieldAround(f *engine.Fleet, mineType uint8) (found *engine.MapObject) {
	nearest := int32(10000000)
	for _, m := range y.MapObjects {
		if m.Owner() != f.Owner || m.Kind() != engine.KindMinefield || m.MineType() != mineType {
			continue
		}
		if distance := engine.DistanceSquared(f.X, f.Y, m.X, m.Y); distance <= m.MineCount() && distance < nearest {
			nearest, found = distance, m
		}
	}
	return found
}
