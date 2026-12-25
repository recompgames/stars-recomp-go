// Package turn makes a new year out of a game and the orders of its players.
package turn

import (
	"math/bits"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// messageSink takes a message for a player: its id, its subject and its values. Values behind the ones that
// the message has may be there; they are 0.
type messageSink func(player, id, subject uint16, values ...uint16)

const (
	mostTokens     = 255
	fleetLeftOut   = engine.FleetSeesPlanet   // Fleet.Flags: no room in the battle, or it has bombed
	stateLeftOut   = engine.LastMoveOrderDone // Fleet.LastMove: no room in the battle
	attackNobody   = 0                        // BattlePlan.AttackWho
	attackEnemies  = 1
	attackNeutrals = 2 // and enemies
	attackEveryone = 3
	attackOne      = 4 // and more: the player + 4
)

// playerSet has a bit for each player.
type playerSet = uint16

func playerBit(player uint16) playerSet { return 1 << (player & 31) }

// battles is what the battles of a year share.
type battles struct {
	g    *engine.Game
	data *gamedata.Data
	send messageSink

	nextID     uint16
	recordings []files.Battle // BattleRecord.Players says who gets which

	// staleWord is a local of the original that is read before it is set: see lookAtPlanet.
	staleWord uint16
}

// fightAllBattles fights a battle at every place where fleets or a starbase want one, then the fleets bomb
// the planets. The recordings have ids from firstID on.
func fightAllBattles(g *engine.Game, data *gamedata.Data, firstID uint16, send messageSink) []files.Battle {
	b := &battles{g: g, data: data, send: send, nextID: firstID}
	b.fightAll()
	bombPlanets(g, data, send)
	return b.recordings
}

func (b *battles) fightAll() {
	linkFleetsAtSamePlace(b.g)
	for _, f := range b.g.Fleets {
		f.Flags &^= fleetLeftOut
		if f.Flags&(engine.FleetHandled|engine.FleetEmpty) != 0 || f.Next == nil {
			continue
		}
		sides := b.chooseSides(fleetRing(f))
		if sides.count != 0 {
			b.fight(sides)
		}
	}
}

// linkFleetsAtSamePlace chains the fleets that are at one place into a ring: the first of the table, then the
// others from the last to the second. A fleet that is alone points at itself, an empty one at nothing.
func linkFleetsAtSamePlace(g *engine.Game) {
	first := map[engine.Point]*engine.Fleet{}
	for _, f := range g.Fleets {
		f.Next = nil
		f.Flags &^= engine.FleetHandled
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		place := engine.Point{X: f.X, Y: f.Y}
		if head := first[place]; head != nil {
			f.Next, head.Next = head.Next, f
		} else {
			first[place], f.Next = f, f
		}
	}
}

// fleetRing lists the fleets of a ring from f on.
func fleetRing(f *engine.Fleet) []*engine.Fleet {
	ring := []*engine.Fleet{f}
	for next := f.Next; next != f; next = next.Next {
		ring = append(ring, next)
	}
	return ring
}

// battleSides is who fights at one place.
type battleSides struct {
	ring      []*engine.Fleet
	enemies   [engine.MaxPlayers]playerSet // whom each player attacks
	present   playerSet                    // who takes part
	fighting  playerSet                    // who attacks, is attacked, or helps a friend
	onlookers playerSet
	leftOut   playerSet // who has a fleet without room
	base      *engine.Planet
	count     int // of the players in fighting; 0: no battle
}

func (s *battleSides) planetID() uint16 { return s.ring[0].PlanetID }

func (b *battles) plan(f *engine.Fleet) *engine.BattlePlan {
	return &b.g.BattlePlans[f.Owner][f.BattlePlan]
}

func countTokens(f *engine.Fleet) int {
	count := 0
	for _, ships := range f.ShipCount {
		if ships != 0 {
			count++
		}
	}
	return count
}

func designHasWeapons(d *engine.ShipDesign) bool {
	return slices.ContainsFunc(d.Slots[:d.SlotCount], func(s engine.DesignSlot) bool {
		return s.Category&(engine.PartsBeams|engine.PartsTorpedoes) != 0 && s.Count != 0
	})
}

func canFleetFight(g *engine.Game, f *engine.Fleet) bool {
	for slot, ships := range f.ShipCount {
		d := &g.ShipDesigns[f.Owner][slot]
		if ships != 0 && designHasWeapons(d) && d.Version == engine.CurrentRecordVersion {
			return true
		}
	}
	return false
}

// addEnemies notes whom a plan of player attacks. What does not depend on relations is noted for notedFor.
func (b *battles) addEnemies(s *battleSides, player, who, notedFor uint16) {
	if who == attackEnemies || who == attackNeutrals {
		for other := uint16(0); other < b.g.Header.PlayerCount; other++ {
			relation := b.g.Players[player].Relations[other]
			if other != player && (relation == engine.RelationEnemy || relation == engine.RelationNeutral && who == attackNeutrals) {
				s.enemies[player] |= playerBit(other)
			}
		}
		return
	}
	const onlookersWord = 17 // the original's table is followed by the word of those who take part, then this one
	var set *playerSet
	switch {
	case notedFor < engine.MaxPlayers:
		set = &s.enemies[notedFor]
	case notedFor == onlookersWord:
		set = &s.onlookers
	default:
		return // it writes to other words of the stack, which nobody reads as players
	}
	if who == attackEveryone {
		*set = ^playerBit(player)
	} else {
		*set |= playerBit(who - attackOne)
	}
}

// lookAtPlanet: the starbase of the planet fights by the first plan of its owner; without one the owner looks on.
// QUIRK: when that plan attacks everyone or a single player, the enemies are noted for the player whose number
// is in a local that is not set yet. It holds what the search at the place before, or the battle there, left
// (staleWord; 0 at the first place of a year).
func (b *battles) lookAtPlanet(s *battleSides) {
	planet := b.g.PlanetByID(s.planetID())
	if !planet.HasStarbase() {
		if planet.Owner != engine.None {
			s.onlookers |= playerBit(planet.Owner)
		}
		return
	}
	s.base = planet
	s.present = playerBit(planet.Owner)
	who := uint16(b.g.BattlePlans[planet.Owner][0].AttackWho & engine.BattlePlanWhoMask)
	if designHasWeapons(&b.g.StarbaseDesigns[planet.Owner][planet.StarbaseSlot()]) && who != attackNobody {
		b.addEnemies(s, planet.Owner, who, b.staleWord)
	}
}

// chooseSides finds out whether the fleets of a ring fight, and who against whom.
func (b *battles) chooseSides(ring []*engine.Fleet) *battleSides {
	s := &battleSides{ring: ring}
	if s.planetID() != engine.None {
		b.lookAtPlanet(s)
	}
	attack := false
	for _, f := range ring {
		if f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		s.present |= playerBit(f.Owner)
		plan := b.plan(f)
		who := uint16(plan.AttackWho & engine.BattlePlanWhoMask)
		if plan.PrimaryTarget() != 0 && who != attackNobody && canFleetFight(b.g, f) {
			if who == attackEnemies || who == attackNeutrals {
				b.staleWord = f.Owner
			}
			b.addEnemies(s, f.Owner, who, f.Owner)
			attack = true
		}
		f.Flags |= engine.FleetHandled | engine.FleetFights
	}
	if attack {
		b.findFightingPlayers(s)
	}
	if s.fighting == 0 {
		return s
	}
	b.findHelpers(s)
	tokens := b.dismissOnlookers(s)
	s.count = bits.OnesCount16(s.fighting)
	if tokens > mostTokens {
		b.limitTokens(s)
	}
	return s
}

// findFightingPlayers: who is attacked by a player here fights, and so does who attacks one that fights; an
// attack makes both enemies.
func (b *battles) findFightingPlayers(s *battleSides) {
	players := b.g.Header.PlayerCount
	for player := range players {
		s.fighting |= s.present & s.enemies[player]
	}
	if s.fighting == 0 {
		return
	}
	for player := range players {
		if s.enemies[player]&s.fighting != 0 {
			s.fighting |= playerBit(player)
		}
		if s.fighting&playerBit(player) == 0 {
			continue
		}
		b.staleWord = 0
		for other := range players {
			if s.enemies[other]&playerBit(player) != 0 {
				s.enemies[player] |= playerBit(other)
			}
		}
	}
}

// enemiesOfFriends is empty when a friend that fights is an enemy of another one.
func (b *battles) enemiesOfFriends(s *battleSides, player uint16) playerSet {
	enemies := playerSet(0)
	for other := range b.g.Header.PlayerCount {
		if other == player || b.g.Players[player].Relations[other] != engine.RelationFriend || s.fighting&playerBit(other) == 0 {
			continue
		}
		if enemies&playerBit(other) != 0 {
			return 0
		}
		enemies |= s.enemies[other]
	}
	return enemies
}

// findHelpers: who has a fleet here but no reason to fight helps friends or stays out.
func (b *battles) findHelpers(s *battleSides) {
	for changed := true; changed; {
		changed = false
		for _, f := range s.ring {
			bit := playerBit(f.Owner)
			if s.present&bit == 0 || s.fighting&bit != 0 {
				continue
			}
			s.enemies[f.Owner] = b.enemiesOfFriends(s, f.Owner)
			b.staleWord = f.Owner
			if s.enemies[f.Owner] != 0 {
				s.fighting |= bit
			} else {
				s.present &^= bit
			}
			changed = true
		}
	}
}

func (s *battleSides) baseTokens() int {
	if s.base != nil && s.present&playerBit(s.base.Owner) != 0 {
		return 1
	}
	return 0
}

// dismissOnlookers returns the number of tokens that the battle would have.
func (b *battles) dismissOnlookers(s *battleSides) int {
	tokens := s.baseTokens()
	for _, f := range s.ring {
		b.staleWord = f.Owner
		if s.present&playerBit(f.Owner) != 0 {
			tokens += countTokens(f)
		} else {
			s.onlookers |= playerBit(f.Owner)
			f.Flags &^= engine.FleetFights
		}
	}
	return tokens
}

// limitTokens gives each player the same share of the tokens; then the fleets without room get what is left.
func (b *battles) limitTokens(s *battleSides) {
	var used [engine.MaxPlayers]int
	share, total := mostTokens/s.count, s.baseTokens()
	for _, f := range s.ring {
		if f.Flags&engine.FleetFights == 0 {
			continue
		}
		tokens := countTokens(f)
		b.staleWord = f.Owner
		if used[f.Owner]+tokens > share {
			f.Flags = f.Flags&^engine.FleetFights | fleetLeftOut
			f.LastMove |= stateLeftOut
		} else {
			used[f.Owner] += tokens
			total += tokens
		}
	}
	if total >= mostTokens {
		return
	}
	for _, f := range s.ring {
		if f.LastMove&stateLeftOut == 0 {
			continue
		}
		tokens := countTokens(f)
		b.staleWord = f.Owner
		if total+tokens <= mostTokens {
			f.Flags = f.Flags&^fleetLeftOut | engine.FleetFights
			f.LastMove &^= stateLeftOut
			total += tokens
		}
	}
}

// planAttacksPlayer tells whether the battle plan of a fleet attacks a certain player.
func planAttacksPlayer(g *engine.Game, f *engine.Fleet, other uint16) bool {
	relation := g.Players[f.Owner].Relations[other]
	switch who := uint16(g.BattlePlans[f.Owner][f.BattlePlan].AttackWho & engine.BattlePlanWhoMask); who {
	case attackNobody:
		return false
	case attackEnemies:
		return relation == engine.RelationEnemy
	case attackNeutrals:
		return relation != engine.RelationFriend
	case attackEveryone:
		return true
	default:
		return who-other == attackOne
	}
}

func atMostOne(players playerSet) bool { return players&(players-1) == 0 }

// fight fights a whole battle, records it, and tells the players about it.
func (b *battles) fight(s *battleSides) {
	f := &fight{battles: b, battleSides: s}
	ships, designs := f.countShips()
	first := s.ring[0]
	if first.PlanetID != engine.None {
		planet := b.g.PlanetByID(first.PlanetID)
		if planet.HasStarbase() && s.present&playerBit(planet.Owner) != 0 {
			designs++
			ships++
			planet.DriverTarget |= engine.DriverNoRepair
		}
	}
	f.createTokens()
	record := engine.BattleRecord{ID: b.nextID, SideCount: uint8(s.count), Players: s.present, PlanetID: first.PlanetID, X: first.X, Y: first.Y}
	b.nextID++
	atStart := slices.Clone(f.tokens)
	f.rounds()
	newReport(f, record.ID, ships, designs).toAll()
	b.recordings = append(b.recordings, files.NewBattle(record, atStart, f.steps))
}

// fight is one battle. The players' fields of battleSides do not change any more.
type fight struct {
	*battles
	*battleSides
	tokens          []engine.BattleToken
	initiatives     [256]bool // that some weapon has
	lowest, highest uint8     // of them; 255: nobody has weapons
	round           uint16
	steps           []files.BattleSteps

	losses        [lossEntries]uint16 // by player and design: a number of ships and loss... bits
	loot          lootTally
	salvage       *engine.MapObject // the heap that the battle leaves in space
	baseDestroyed bool
	baseDamaged   bool
}

const (
	lossEntries   = engine.MaxPlayers * engine.ShipDesignsPerPlayer
	lossCountMask = 0x1fff
	lossRemains   = 0x4000 // some ships of the design are left
	lossWasHit    = 0x8000
)

func lossEntry(player uint16, slot int) int { return int(player)*engine.ShipDesignsPerPlayer + slot }

func (f *fight) countShips() (ships, designs uint16) {
	var seen [lossEntries]bool
	for _, fleet := range f.ring {
		if fleet.Flags&engine.FleetEmpty != 0 {
			continue
		}
		for slot := range fleet.ShipCount {
			if n := lossEntry(fleet.Owner, slot); fleet.Ships(slot) > 0 {
				ships += fleet.ShipCount[slot]
				if !seen[n] {
					designs++
				}
				seen[n] = true
			}
		}
	}
	return ships, designs
}

func (f *fight) playersAlive() playerSet {
	players := playerSet(0)
	for n := range f.tokens {
		if isAlive(&f.tokens[n]) {
			players |= playerBit(uint16(f.tokens[n].Owner))
		}
	}
	return players
}

// rounds fights sixteen rounds, or fewer when nobody is left to fight.
func (f *fight) rounds() {
	for f.round = 0; f.round < 16; f.round++ {
		if f.beginRound() {
			return
		}
		f.moveTokens()
		if atMostOne(f.playersWithEnemies()) || atMostOne(f.fireAll()) {
			return
		}
	}
}

// beginRound gives the tokens their steps; shields that regenerate grow. The result is whether the battle is over.
func (f *fight) beginRound() bool {
	players := playerSet(0)
	f.staleWord = uint16(len(f.tokens))
	for n := range f.tokens {
		t := &f.tokens[n]
		if !isAlive(t) {
			continue
		}
		players |= playerBit(uint16(t.Owner))
		t.Speed &= 15
		if f.round != 0 && t.Shields != 0 && f.g.Players[t.Owner].HasTrait(engine.LesserRegeneratingShields) {
			full := int32(f.g.DesignShieldStrength(f.design(t), uint16(t.Owner), f.data))
			t.Shields = uint16(min(full/10+int32(t.Shields), full))
		}
	}
	if atMostOne(players) {
		return true
	}
	for n := range f.tokens {
		t := &f.tokens[n]
		if !isAlive(t) {
			continue
		}
		steps := uint16(0)
		if t.Kind != tokenStarbase {
			steps = stepsInRound(uint16(t.Speed&15), f.round)
		}
		t.Flags = t.Flags&(1<<tokenStepsShift-1) | steps<<tokenStepsShift
	}
	return false
}

// playersWithEnemies gives every token new luck. The result is who is left and still has somebody to attack.
func (f *fight) playersWithEnemies() playerSet {
	for n := range f.tokens {
		if t := &f.tokens[n]; isAlive(t) {
			t.Flags = t.Flags&^tokenLuckMask | f.g.Random.Below(tokenLuck)<<tokenLuckShift
		}
	}
	players := f.playersAlive()
	for player := range f.g.Header.PlayerCount {
		if players&playerBit(player) != 0 && f.enemies[player]&players == 0 {
			players &^= playerBit(player)
		}
	}
	return players
}
