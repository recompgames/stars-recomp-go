package turn

import "github.com/recompgames/stars-recomp-go/engine"

// The messages about battles.
const (
	msgBattle              = 126
	msgAlternateLostMany   = 141
	msgAlternateLost       = 142
	msgAlternateDestroyed  = 324
	msgOneAgainstOne       = 145 // this and the next are the first of five, see duelWon
	msgDesignAgainstDesign = 150
	msgWon                 = 155
	msgLost                = 156
	msgWonWithLosses       = 157
	msgLostWithKills       = 158
	msgBothRemain          = 159
	msgBeatOne             = 160
	msgOneLost             = 161
	msgBeatOneWithLosses   = 162
	msgOneLostWithKills    = 163
	msgManyWon             = 164
	msgManyWonWithLosses   = 165
	msgManyLost            = 166
	msgManyLostWithKills   = 167
	msgManyRemain          = 168
	msgOneBeatAll          = 275
	msgLostToOne           = 276
	msgOneRemains          = 277
	msgRemainAgainstOne    = 278
	msgWreckage            = 239
	msgWreckageInOrbit     = 240
	msgWreckageByFleet     = 241
	msgColonySawBattle     = 249
	msgFleetSawBattle      = 250
	msgLeftOut             = 384

	duelWon        = 0
	duelLost       = 1
	duelWonDamaged = 2
	duelLostButHit = 3
	duelUndecided  = 4

	aboutTheBattle = 0x4000 // a subject, with the number of its recording
	aboutTheFleet  = 0x8000 // a subject, with the number of the fleet
	aboutRace      = 48     // a value, with the number of the player

	theStarbase = -1 // instead of an entry of fight.losses: a starbase has none
)

// report tells the players at the place how a battle ended, and lets them search the wreckage.
type report struct {
	*fight
	id             uint16
	ships, designs uint16 // that took part
	x, y           uint16 // of the place, or None and the number of the planet
	planet         *engine.Planet
	baseOwner      uint16 // or None
	baseDesign     uint16
	colonists      uint32 // that died with the starbase of an Alternate Reality race

	player uint16 // who gets the messages
	// The next three keep their values from one player to the next, as in the original.
	mine, theirs int    // the last design of the player, and of the others, that has losses, or theStarbase
	opponent     uint16 // a player, as a message names a race
}

func newReport(f *fight, id, ships, designs uint16) *report {
	first := f.ring[0]
	r := &report{fight: f, id: id, ships: ships, designs: designs, x: first.X, y: first.Y, baseOwner: engine.None, mine: theStarbase, theirs: theStarbase}
	if first.PlanetID != engine.None {
		r.x, r.y = engine.None, first.PlanetID
		r.lookAtPlanet(first.PlanetID)
	}
	return r
}

func (f *fight) isAlternate(player uint16) bool {
	return f.g.Players[player].PrimaryTrait() == engine.TraitAlternateReality
}

// lookAtPlanet: the colony of an Alternate Reality race is in its starbase and dies with it.
func (r *report) lookAtPlanet(id uint16) {
	r.planet = r.g.PlanetByID(id)
	r.opponent = r.planet.Owner
	if r.planet.Owner == engine.None {
		return
	}
	if r.planet.HasStarbase() || r.baseDestroyed {
		r.baseOwner, r.baseDesign = r.planet.Owner, r.planet.StarbaseSlot()
	}
	if r.baseDestroyed && r.isAlternate(r.planet.Owner) {
		r.colonists = r.planet.SurfaceCargo[engine.CargoColonists]
		abandonPlanet(r.g, r.planet)
	}
}

func (r *report) toAll() {
	for _, f := range r.ring {
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		for slot := range f.ShipCount {
			if f.Ships(slot) > 0 {
				r.losses[lossEntry(f.Owner, slot)] |= lossRemains
			}
		}
	}
	for r.player = 0; r.player < r.g.Header.PlayerCount; r.player++ {
		switch {
		case r.present&playerBit(r.player) == 0:
			r.toOnlooker()
			r.toLeftOut()
		case r.baseDestroyed && r.isAlternate(r.baseOwner):
			r.lostColony()
		case r.count == 2 && (r.ships == 2 || r.designs == 2):
			r.duel(r.ships == 2)
		case r.count == 2:
			r.twoSides(r.countLosses())
		default:
			r.manySides(r.countLosses())
			r.toLeftOut()
		}
	}
}

func (r *report) tell(message uint16, values ...uint16) {
	r.send(r.player, message, r.id|aboutTheBattle, append([]uint16{r.x, r.y}, values...)...)
}

func (r *report) learn(message uint16) {
	r.loot.learnFromWreckage(r.g, r.player, r.x, r.y, message, r.send)
}

// learnIfAllowed: wreckage near a planet is for its owner.
func (r *report) learnIfAllowed() {
	if r.planet == nil || r.planet.Owner == engine.None || r.planet.Owner == r.player {
		r.learn(msgWreckage)
	}
}

// designName is a design as a message names it: its slot, or 16 and more for a starbase, and its owner.
func (r *report) designName(entry int) uint16 {
	if entry == theStarbase {
		return r.baseOwner<<5 | (r.baseDesign + engine.StarbaseDesignBase)
	}
	return uint16(entry&0xf0<<1 | entry&15)
}

func (r *report) findDesigns() {
	for n, loss := range r.losses {
		switch {
		case loss == 0:
		case n/engine.ShipDesignsPerPlayer == int(r.player):
			r.mine = n
		default:
			r.theirs = n
		}
	}
}

func (r *report) destroyed(entry int, oneShip bool) bool {
	switch {
	case entry == theStarbase:
		return r.baseDestroyed
	case oneShip:
		return r.losses[entry]&(lossRemains-1) != 0
	}
	return r.losses[entry]&lossRemains == 0
}

func (r *report) damaged(entry int) bool {
	if entry == theStarbase {
		return r.baseDamaged
	}
	return r.losses[entry]&lossWasHit != 0
}

// shipsLeft is how many ships of a design a fleet still has.
// QUIRK: for a fleet of another player than that of the design the original reads some other word of the record.
func shipsLeft(f *engine.Fleet, entry int) uint16 {
	const before = 6 // words
	words := make([]uint16, 0, 50)
	words = append(words, f.ID, f.Owner, uint16(f.Version)|uint16(f.Flags)<<8, f.PlanetID, f.X, f.Y)
	words = append(words, f.ShipCount[:]...)
	words = append(words, f.Damage[:]...)
	for _, amount := range append(f.Cargo[:], f.Fuel) {
		words = append(words, uint16(amount), uint16(amount>>16))
	}
	words = append(words, uint16(f.BattlePlan)|uint16(f.Unknown61)<<8, uint16(len(f.Waypoints)))
	// ponytail: farther away are pointers and other records of the original's memory, which nobody can know
	if n := before + entry - lossEntry(f.Owner, 0); n >= 0 && n < len(words) {
		return words[n]
	}
	return 0
}

// duel is the message to a player when both sides had one ship, or one design.
func (r *report) duel(oneShip bool) {
	r.mine, r.theirs = theStarbase, theStarbase
	r.findDesigns()
	lost, outcome := r.destroyed(r.mine, oneShip), uint16(duelUndecided)
	switch {
	case lost && r.damaged(r.theirs):
		outcome = duelLostButHit
	case lost:
		outcome = duelLost
	case r.destroyed(r.theirs, oneShip) && r.damaged(r.mine):
		outcome = duelWonDamaged
	case r.destroyed(r.theirs, oneShip):
		outcome = duelWon
	}
	if oneShip {
		r.tell(msgOneAgainstOne+outcome, r.designName(r.mine), r.designName(r.theirs))
	} else {
		mine, theirs := r.lostShips(r.mine), r.lostShips(r.theirs)
		for _, f := range r.ring {
			if f.Flags&engine.FleetEmpty != 0 {
				continue
			}
			if f.Owner == r.player && r.mine != theStarbase {
				mine += shipsLeft(f, r.mine)
			} else if r.theirs != theStarbase {
				theirs += shipsLeft(f, r.theirs)
			}
		}
		r.tell(msgDesignAgainstDesign+outcome, r.designName(r.mine), mine, r.designName(r.theirs), theirs)
	}
	if !lost {
		r.learnIfAllowed()
	}
}

func (r *report) lostShips(entry int) uint16 {
	if entry == theStarbase {
		return 1
	}
	return r.losses[entry] & lossCountMask
}

// score is the ships and starbases of the player and of all others, before the battle, and those they lost.
type score struct{ mine, myLost, theirs, theirLost uint16 }

func (r *report) countLosses() (s score) {
	r.findDesigns()
	for n, loss := range r.losses {
		if owner := uint16(n / engine.ShipDesignsPerPlayer); owner == r.player {
			s.myLost += loss & lossCountMask
		} else if loss != 0 {
			s.theirLost += loss & lossCountMask
			r.opponent = owner
		}
	}
	r.opponent |= aboutRace
	s.mine, s.theirs = s.myLost, s.theirLost
	for _, f := range r.ring {
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		for _, ships := range f.ShipCount {
			if f.Owner == r.player {
				s.mine += ships
			} else {
				s.theirs += ships
			}
		}
	}
	base := uint16(0)
	if r.baseDestroyed {
		base = 1
	}
	switch r.baseOwner {
	case engine.None:
	case r.player:
		s.mine++
		s.myLost += base
	default:
		s.theirs++
		s.theirLost += base
		r.opponent = r.baseOwner | aboutRace
	}
	return s
}

// twoSides is the message to a player about a battle of two sides.
func (r *report) twoSides(s score) {
	them, myDesign, theirDesign := r.opponent, uint16(0), uint16(0)
	if s.mine == 1 {
		if r.baseOwner == r.player {
			myDesign = r.designName(theStarbase)
		} else {
			myDesign = r.designName(r.mine)
		}
	}
	if s.theirs == 1 {
		if r.baseOwner == them&15 {
			theirDesign = r.designName(theStarbase)
		} else {
			theirDesign = r.designName(r.theirs)
		}
	}
	switch {
	case s.theirs == s.theirLost:
		switch {
		case s.theirLost == 1 && s.myLost == 0:
			r.tell(msgBeatOne, them, s.mine, theirDesign)
		case s.theirLost == 1:
			r.tell(msgBeatOneWithLosses, them, s.mine, theirDesign, s.myLost)
		case s.myLost != 0:
			r.tell(msgWonWithLosses, them, s.mine, s.myLost)
		case s.mine == 1:
			r.tell(msgOneBeatAll, them, myDesign, s.theirLost)
		default:
			r.tell(msgWon, them, s.mine)
		}
	case s.myLost == s.mine:
		switch {
		case s.myLost == 1 && s.theirLost == 0:
			r.tell(msgOneLost, them, myDesign, s.theirs)
		case s.myLost == 1:
			r.tell(msgOneLostWithKills, them, myDesign, s.theirs, s.theirLost)
		case s.theirLost != 0:
			r.tell(msgLostWithKills, them, s.theirs, s.theirLost)
		case s.theirs == 1:
			r.tell(msgLostToOne, them, s.myLost, theirDesign)
		default:
			r.tell(msgLost, them, s.theirs)
		}
	case s.mine == 1:
		r.tell(msgOneRemains, them, myDesign, s.theirs, s.theirLost)
	case s.theirs == 1:
		r.tell(msgRemainAgainstOne, them, s.mine, theirDesign, s.myLost)
	default:
		r.tell(msgBothRemain, them, s.mine, s.theirs, s.myLost, s.theirLost)
	}
	if s.myLost != s.mine {
		r.learnIfAllowed()
	}
}

// manySides is the message to a player about a battle of more than two sides. Here also a player who lost
// everything can find something in the wreckage.
func (r *report) manySides(s score) {
	sides, allLost, allKilled := uint16(r.count), s.myLost == s.mine, s.theirLost == s.theirs
	switch {
	case s.myLost == 0 && allKilled:
		r.tell(msgManyWon, sides, s.mine)
	case s.myLost != 0 && s.theirLost == 0 && allLost:
		r.tell(msgManyLost, sides, s.mine, s.theirs)
	case s.myLost == 0 || s.theirLost == 0:
		r.tell(msgManyRemain, sides, s.myLost, s.mine, s.theirLost, s.theirs)
	case allKilled:
		r.tell(msgManyWonWithLosses, sides, s.myLost, s.mine)
	case allLost:
		r.tell(msgManyLostWithKills, sides, s.mine, s.theirs, s.theirLost)
	default:
		r.tell(msgBattle)
	}
	r.learnIfAllowed()
}

// toOnlooker tells a player who did not fight, but has the planet or a fleet there.
// QUIRK: the original looks for the number of the player in the bits of the onlookers, not for the bit of the
// player: some onlookers hear nothing.
func (r *report) toOnlooker() {
	if r.planet != nil && r.planet.Owner == r.player {
		r.send(r.player, msgColonySawBattle, r.planet.ID, r.planet.ID, 0)
		r.learn(msgWreckageByFleet)
		return
	}
	if r.onlookers&r.player == 0 {
		return
	}
	for _, f := range r.ring {
		if f.Owner == r.player {
			r.send(r.player, msgFleetSawBattle, f.ID|aboutTheFleet, f.ID, f.X, f.Y)
			r.learn(msgWreckageInOrbit)
			return
		}
	}
}

// toLeftOut tells a player with a fleet that had no room in the battle.
func (r *report) toLeftOut() {
	if r.leftOut&playerBit(r.player) == 0 {
		return
	}
	for _, f := range r.ring {
		if f.Owner == r.player && f.LastMove&stateLeftOut != 0 {
			r.send(r.player, msgLeftOut, f.ID|aboutTheFleet, r.x, r.y)
			return
		}
	}
}

func (r *report) lostColony() {
	message := uint16(msgAlternateDestroyed)
	if r.baseOwner == r.player {
		message = msgAlternateLost
		if int32(r.colonists) > 1000 {
			message = msgAlternateLostMany
		}
	}
	r.tell(message, r.designName(theStarbase), uint16(r.colonists), uint16(r.colonists>>16))
}
