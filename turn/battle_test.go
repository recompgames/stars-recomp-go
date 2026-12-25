package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func TestBattleSteps(t *testing.T) {
	for speed, want := range []uint16{8, 12, 16, 20, 24, 28, 32, 36, 40} {
		sum := uint16(0)
		for round := range uint16(16) {
			sum += stepsInRound(uint16(speed), round)
		}
		if sum != want {
			t.Errorf("speed %d: %d steps, want %d", speed, sum, want)
		}
	}
}

func TestPackedNumbers(t *testing.T) {
	for value, want := range map[uint32]uint16{8191: 0x1fff, 8192: 0x2800, 100000: 0x586a} {
		if got := engine.PackScoreCount(value); got != want {
			t.Errorf("%d: %#x, want %#x", value, got, want)
		}
	}
	for luck, want := range map[uint16]uint16{0: 172, 7: 200, 14: 228} {
		if got := luckyMass(&engine.BattleToken{Mass: 200, Flags: luck << tokenLuckShift}); got != want {
			t.Errorf("luck %d: mass %d, want %d", luck, got, want)
		}
	}
}

// smallGame has made-up tables: one hull, and an engine that needs no fuel.
func smallGame() *engine.Game {
	data := &gamedata.Data{}
	data.Hulls.Ships = make([]gamedata.Hull, 1)
	data.Parts[gamedata.PartEngines] = make([]gamedata.Part, 1)
	data.Rules.BattleStartSquares = map[int][]gamedata.Square{1: {{}}, 2: {{}, {X: 9}}}
	g := &engine.Game{Data: data, Random: engine.Random{A: 12345, B: 67890}}
	g.Header.PlayerCount = 2
	for p := range g.Header.PlayerCount {
		g.BattlePlans[p] = make([]engine.BattlePlan, 1)
		for n := range g.ShipDesigns[p] {
			d := &g.ShipDesigns[p][n]
			d.Version, d.SlotCount, d.Strength = engine.CurrentRecordVersion, 1, 100
			d.Slots[0] = engine.DesignSlot{Category: engine.PartsEngines, Count: 1}
		}
	}
	return g
}

func addFleet(g *engine.Game, player, number uint16, ships ...uint16) *engine.Fleet {
	f := &engine.Fleet{ID: engine.FleetID(player, number), Owner: player, Version: engine.CurrentRecordVersion, PlanetID: engine.None, X: 1200, Y: 1200}
	copy(f.ShipCount[:], ships)
	g.Fleets = append(g.Fleets, f)
	return f
}

func TestTokenLimit(t *testing.T) {
	g := smallGame()
	for n := range uint16(25) { // 150 tokens for each player, in fleets of 12
		ships := make([]uint16, 12)
		for slot := range ships {
			ships[slot] = 1
		}
		addFleet(g, n&1, n/2, ships...)
	}
	b := &battles{g: g}
	linkFleetsAtSamePlace(g)
	s := &battleSides{ring: fleetRing(g.Fleets[0]), present: 3, fighting: 3, count: 2}
	for _, f := range s.ring {
		f.Flags |= engine.FleetFights
	}
	if tokens := b.dismissOnlookers(s); tokens != 300 {
		t.Fatalf("%d tokens", tokens)
	}
	b.limitTokens(s)
	// Each player gets 127: ten fleets of 12. The 15 tokens left are room for one more fleet, the first of the
	// ring that was left out.
	fights, extra := [2]int{}, (*engine.Fleet)(nil)
	for _, f := range s.ring {
		if f.Flags&engine.FleetFights != 0 {
			if fights[f.Owner]++; fights[f.Owner] == 11 {
				extra = f
			}
		} else if f.Flags&fleetLeftOut == 0 || f.LastMove&stateLeftOut == 0 {
			t.Errorf("fleet %d is out and not marked", f.ID)
		}
	}
	if fights[0]+fights[1] != 21 || extra == nil {
		t.Errorf("%v fleets fight, want 21", fights)
	}

	// Fleets of one token fill the battle to the last place.
	g = smallGame()
	for n := range uint16(300) {
		addFleet(g, n&1, n/2, 1).Flags |= engine.FleetFights
	}
	linkFleetsAtSamePlace(g)
	s = &battleSides{ring: fleetRing(g.Fleets[0]), present: 3, fighting: 3, count: 2}
	(&battles{g: g}).limitTokens(s)
	f := &fight{battles: &battles{g: g}, battleSides: s}
	f.createTokens()
	if len(f.tokens) != 255 || f.leftOut != 3 {
		t.Errorf("%d tokens, players %b left out", len(f.tokens), f.leftOut)
	}
}

func TestShuffleDraws(t *testing.T) {
	g := smallGame()
	g.ShipDesigns[0][3].Mass = 5000 // too heavy to move
	for n := range uint16(5) {
		ships := make([]uint16, 5)
		ships[n] = 1
		addFleet(g, 0, n, ships...).Flags |= engine.FleetFights
	}
	linkFleetsAtSamePlace(g)
	want := g.Random
	f := &fight{battles: &battles{g: g}, battleSides: &battleSides{ring: fleetRing(g.Fleets[0]), present: 1, count: 1}}
	f.createTokens()

	luck := map[uint16]uint16{}
	for _, fleet := range f.ring {
		luck[fleet.ID] = want.Below(15)
	}
	order := make([]uint16, 0, 5)
	for _, fleet := range f.ring {
		order = append(order, fleet.ID)
	}
	for n := range order {
		other := n + int(want.Below(int16(5-n)))
		order[n], order[other] = order[other], order[n]
	}
	if g.Random != want {
		t.Errorf("the generator is at %v, want %v", g.Random, want)
	}
	still := false
	for n, token := range f.tokens {
		still = still || token.Speed == 0
		if token.ObjectID != order[n] || token.Flags&tokenLuckMask>>tokenLuckShift != luck[token.ObjectID] {
			t.Errorf("token %d: fleet %d with flags %#x, want fleet %d with luck %d", n, token.ObjectID, token.Flags, order[n], luck[order[n]])
		}
	}
	if !still {
		t.Error("no token of speed 0")
	}
}

// stack is a battle with one token of ships of armor 100.
func stack(ships uint16) *fight {
	g := smallGame()
	addFleet(g, 0, 0, ships)
	return &fight{battles: &battles{g: g}, battleSides: &battleSides{ring: g.Fleets},
		tokens: []engine.BattleToken{{Kind: tokenShips, Flags: tokenAlive, ShipCount: ships}}}
}

func (f *fight) expect(t *testing.T, hit *files.BattleSteps, killed, left, damage uint16) {
	t.Helper()
	h, token, fleet := hit.Hits[len(hit.Hits)-1], f.tokens[0], f.g.Fleets[0]
	if h.Killed != killed || token.ShipCount != left || token.Damage != damage || h.Damage != damage || fleet.ShipCount[0] != left || fleet.Damage[0] != damage {
		t.Errorf("%d killed, %d left (fleet: %d), damage %d (hit: %d, fleet: %d); want %d, %d, %d", h.Killed, token.ShipCount, fleet.ShipCount[0],
			token.Damage, h.Damage, fleet.Damage[0], killed, left, damage)
	}
}

const noLimit = 1<<31 - 1

func TestStackDamage(t *testing.T) {
	f, step := stack(10), &files.BattleSteps{}
	f.hitToken(step, 0, blow{damage: 250, torpedoes: noLimit})
	f.expect(t, step, 2, 8, 30<<7|100)
	f.hitToken(step, 0, blow{damage: 100, torpedoes: noLimit})
	f.expect(t, step, 1, 7, 35<<7|100)
}

func TestTorpedoVolley(t *testing.T) {
	f, step := stack(10), &files.BattleSteps{}
	f.hitToken(step, 0, blow{damage: 500, hullDamage: 500, effects: hitTorpedo, torpedoes: 3})
	f.expect(t, step, 3, 7, 0)
}

func TestBeamOverflow(t *testing.T) {
	f, step := stack(2), &files.BattleSteps{}
	if left := f.hitToken(step, 0, blow{damage: 250, torpedoes: noLimit}); left != 50 {
		t.Errorf("%d left, want 50", left)
	}
	if token := f.tokens[0]; token.ShipCount != 0 || isAlive(&token) || f.g.Fleets[0].Flags&engine.FleetEmpty == 0 {
		t.Errorf("%+v is still there", token)
	}
}

func TestAccuracy(t *testing.T) {
	for _, c := range [][4]int32{{35, 0, 20, 48}, {75, 36, 0, 48}, {75, 36, 20, 63}, {75, 20, 49, 83}} {
		if got := hitChance(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%d against jamming %d with computer %d: %d, want %d", c[0], c[1], c[2], got, c[3])
		}
	}
}

func TestBeamDamage(t *testing.T) {
	from, to := &engine.BattleToken{BeamPower: 133}, &engine.BattleToken{BeamDamageTaken: 81}
	for distance, want := range map[int16]int32{1: 542, 3: 503} {
		if got := beamDamage(from, to, 10*2*26, distance, 3); got != want {
			t.Errorf("distance %d: %d, want %d", distance, got, want)
		}
	}
}
