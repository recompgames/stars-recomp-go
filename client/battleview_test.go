package client

import (
	"reflect"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/turn"
)

// smallBattle lets the fleets of two players meet in deep space and gives the turn of the first one, and the game
// after the battle.
func smallBattle(t *testing.T, ships uint16) (*Client, *engine.Game) {
	t.Helper()
	decomp(t)
	tables := gameTables(t)
	var random engine.Random
	s, races := NewTutorialGame(tables.Data, &random)
	g, err := newgame.Create(s, races, tables.Data, &random, 1)
	if err != nil {
		t.Fatal(err)
	}
	first := turn.FirstFiles(g, tables, turn.Options{})
	universe, _, err := files.ReadUniverse(first.Universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	if g, _, err = files.ReadHost(first.Host, universe, tables); err != nil {
		t.Fatal(err)
	}
	for player := range g.Header.PlayerCount {
		for other := range g.Header.PlayerCount {
			if other != player {
				g.Players[player].Relations[other] = engine.RelationEnemy
			}
		}
	}
	g.ShipDesigns[1][0] = g.ShipDesigns[0][0] // armed
	at := engine.Point{X: 1015, Y: 1015}
	for _, f := range g.Fleets {
		f.X, f.Y, f.PlanetID = at.X, at.Y, engine.None
		f.Waypoints = []engine.Waypoint{{X: at.X, Y: at.Y, TargetID: engine.None, Flags: engine.WaypointSpace}}
		for slot := range f.ShipCount {
			if f.ShipCount[slot] != 0 {
				f.ShipCount[slot] = ships
			}
		}
	}
	r, err := turn.Generate(g, tables, nil, turn.Options{})
	if err != nil {
		t.Fatal(err)
	}
	c, message, err := Open(Files{Universe: first.Universe, Turn: r.Turns[0]}, tables)
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	return c, g
}

// TestBattleViewerSteps compares the ships that are left at the end of the recording with those of the game.
func TestBattleViewerSteps(t *testing.T) {
	c, g := smallBattle(t, 3)
	if len(c.Extras.Battles) != 1 {
		t.Fatal(len(c.Extras.Battles), "battles")
	}
	head, _, _, _ := c.Extras.Battles[0].Decode()
	b := c.Battle(head.ID)
	stacks, armor := slices.Clone(b.Stacks), slices.Clone(b.Armor)
	if b.Phase != -1 || b.Step() != nil {
		t.Fatal("the viewer does not begin before the first step")
	}
	for b.Phase < b.LastPhase {
		b.Play(b.Phase + 1)
		if b.Step() == nil {
			t.Fatal("no step in phase", b.Phase)
		}
	}
	lost := 0
	for n, stack := range b.Stacks {
		want := uint16(0)
		f, after := g.FleetByID(stack.ObjectID), b.After(n)
		if f.Flags&engine.FleetEmpty == 0 { // a destroyed fleet is not in the files any more
			want = f.ShipCount[stack.DesignSlot]
			if damage := f.Damage[stack.DesignSlot]; damage != after.Damage {
				t.Errorf("stack %d has the damage %d at the end, in the game %d", n, after.Damage, damage)
			}
		}
		if after.Ships != int(want) {
			t.Errorf("stack %d has %d ships at the end, the game has %d", n, after.Ships, want)
		}
		lost += int(stacks[n].ShipCount - want)
	}
	if lost == 0 || lost == 3*len(stacks) {
		t.Error("the battle must have survivors and losses:", lost)
	}
	b.Play(-1)
	if !reflect.DeepEqual(b.Stacks, stacks) || !reflect.DeepEqual(b.Armor, armor) || b.Round != 0 {
		t.Error("going back does not restore the start")
	}
	if c.Battle(head.ID+1) != nil {
		t.Error("a battle that does not exist")
	}
}

// madeUp gives a rich game one battle of four stacks: own ships, a starbase and two stacks of another player.
func madeUp(t *testing.T, steps ...files.BattleSteps) *Battle {
	t.Helper()
	c := openGolden(t, richYear, 1)
	for player := range 2 {
		for slot := range 2 {
			c.Game.ShipDesigns[player][slot] = c.Game.ShipDesigns[0][0]
			c.Game.ShipDesigns[player][slot].Strength = 100
		}
		c.Game.StarbaseDesigns[player][0].Strength = 500
	}
	c.Extras.Battles = []files.Battle{files.NewBattle(engine.BattleRecord{ID: 9, SideCount: 2, Players: 3, PlanetID: None}, []engine.BattleToken{
		{ObjectID: 1, Owner: 0, Kind: 2, Square: 0x81, Shields: 50, ShipCount: 10, FirstInitiative: 7, Speed: 3, Targets: 0x13, TacticAndRole: 3, Flags: 7 << stackMovesShift},
		{ObjectID: 5, Owner: 0, Kind: StackStarbase, DesignSlot: 16, Square: 0x81, ShipCount: 1, FirstInitiative: 255, Jamming: 20, Damage: 100 | 50<<damageShift},
		{ObjectID: 600, Owner: 1, Kind: 2, DesignSlot: 1, Square: 0x18, Shields: 20, ShipCount: 4, TacticAndRole: 6, Speed: 0},
		{ObjectID: 601, Owner: 1, Kind: 2, Square: 0x18, ShipCount: 1, TacticAndRole: 0, Speed: 1, Flags: 5 << stackMovesShift},
	}, steps)}
	b := c.Battle(9)
	if b == nil {
		t.Fatal("no battle")
	}
	return b
}

func lines(b *Battle) (all []string) {
	for _, line := range b.StepText() {
		all = append(all, line.Text)
	}
	return all
}

// TestBattleTexts looks at what the viewer says about a step with shots.
func TestBattleTexts(t *testing.T) {
	const ship = "Rock"
	fire := func(round uint8, hits ...engine.BattleHit) files.BattleSteps {
		return files.BattleSteps{BattleStep: engine.BattleStep{Stack: 0, Square: 0x17, HitCount: uint16(len(hits)), RoundAndMoves: round, Target: 2}, Hits: hits}
	}
	tenth := uint16(50<<damageShift | 100) // of the armor (50 of 500) of all ships
	b := madeUp(t,
		files.BattleSteps{BattleStep: engine.BattleStep{Stack: 3, Square: 0x28, RoundAndMoves: 4 << 4}},
		fire(0, engine.BattleHit{Stack: 2, ShieldDamage: 60, Effects: HitTorpedo | HitSomeDeflected}),
		fire(1, engine.BattleHit{Stack: 2, ShieldDamage: 20, Killed: 2, Damage: tenth}),
		fire(1, engine.BattleHit{Stack: 2, Killed: 1, Damage: tenth}, engine.BattleHit{Stack: 3, Killed: 1}),
		fire(1, engine.BattleHit{Stack: 2, Damage: tenth, Effects: HitTorpedo | HitAllDeflected}),
		fire(2, engine.BattleHit{Stack: 2, Killed: 1, ShieldDamage: 10}),
	)
	c := b.c
	for player := range 2 {
		for slot := range 2 {
			d := &c.Game.ShipDesigns[player][slot]
			clear(d.Name[:])
			copy(d.Name[:], ship)
		}
	}
	own, other := b.OwnerName(0, true), "attacks "+b.OwnerName(2, false)
	expect := func(phase int, want ...string) {
		t.Helper()
		b.Play(phase)
		if got := lines(b); !slices.Equal(got, want) {
			t.Errorf("phase %d says %q, want %q", phase, got, want)
		}
	}
	expect(-1)
	expect(0, b.OwnerName(3, true), ship)
	if b.Selected != 3 || b.Square != 0x28 || b.Stacks[3].TacticAndRole != 0 || b.StepText()[1].Color != SelectedLine {
		t.Error("the stack that moves is not selected")
	}
	expect(1, own, ship+" * 10", other, ship+" * 4", "at (8, 1), doing", "60 damage to shields.", "(some torpedoes deflected)")
	if b.StepText()[3].Color != PlainLine || b.StepText()[6].Color != DamageLine {
		t.Error("the colours of a shot at the shields")
	}
	// all 4 ships have 100 points of armor; 2 of them with 90 points are left, then 1
	expect(2, own, ship+" * 10", other, ship+" * 4", "at (8, 1), doing", "20 damage to shields and", "220 damage to armor,", "destroying 2 ships.")
	if b.StepText()[3].Color != DamageLine {
		t.Error("the colour of a damaged target")
	}
	expect(3, own, ship+" * 10", other, ship+" * 2", "at (8, 1), doing", "190 damage to armor,", "destroying 2 ships.")
	expect(4, own, ship+" * 10", other, ship, "at (8, 1), doing", "no damage.", "(all torpedoes deflected)")
	expect(5, own, ship+" * 10", other, ship, "at (8, 1), doing", "90 damage to armor,", "destroying 1 ship.")

	stacks, names := b.StacksAt(0x18)
	if !slices.Equal(stacks, []int{2}) || names[0] != c.PlayerName(1, NameForm{})+" "+ship+" * 1 (-1)" {
		t.Error("the menu of a square", stacks, names)
	}
	if after := b.After(2); after.Ships != 0 || after.Armor != 0 {
		t.Error("the last ship", after)
	}
	b.Selected = 2
	if text := b.SelectedText(); text.Dead != "<Dead>" || text.Ships != ship+" * 1 (-1)" || text.Left != nil {
		t.Error(text)
	}
}

// TestDestroyedWithShields: ships without armor are destroyed together with their shields.
func TestDestroyedWithShields(t *testing.T) {
	b := madeUp(t, files.BattleSteps{BattleStep: engine.BattleStep{Stack: 0, Square: 0x17, HitCount: 1, Target: 2}, Hits: []engine.BattleHit{{Stack: 2, Killed: 1, ShieldDamage: 20}}})
	b.c.Game.ShipDesigns[1][1].Strength = 0
	b.Play(-1)
	b.Play(0)
	if got := lines(b)[5:]; !slices.Equal(got, []string{"20 damage to shields,", "destroying 1 ship."}) {
		t.Errorf("%q", got)
	}
}

func TestBattleSelection(t *testing.T) {
	b := madeUp(t, files.BattleSteps{BattleStep: engine.BattleStep{Stack: 0, Square: 0x81, RoundAndMoves: 1}})
	if b.Selected != 0 || b.Square != 0x81 {
		t.Error("at first", b.Selected, b.Square)
	}
	for _, step := range []struct {
		square uint8
		want   int
	}{{0x81, 1}, {0x81, 0}, {0x18, 2}, {0x18, 3}, {0x18, 2}, {0x55, -1}, {0x55, -1}, {0x81, 0}} {
		if b.SelectNext(step.square); b.Selected != step.want || b.Square != step.square {
			t.Errorf("a click on %x selects %d, want %d", step.square, b.Selected, step.want)
		}
	}
	if at := b.At(0x81); at.Stacks != 2 || at.Ships != 11 || at.Owner != 0 || at.Design != b.Design(&b.Stacks[0]) {
		t.Error("the square of two stacks", at)
	}
	b.Selected = 1
	if at := b.At(0x81); at.Design != b.Design(&b.Stacks[1]) {
		t.Error("the selected stack is not the one that is drawn")
	}
	if at := b.At(0); at.Design != nil {
		t.Error("an empty square")
	}

	c := b.c
	check := func(stack int, left, right []string, damaged bool, orders []string) {
		t.Helper()
		b.Selected = stack
		text := b.SelectedText()
		if !slices.Equal(text.Left, left) || !slices.Equal(text.Right, right) || text.Damaged != damaged || !slices.Equal(text.Orders, orders) {
			t.Errorf("stack %d: %+v", stack, text)
		}
	}
	none, any, armed := c.text(396), "Secondary Target: "+c.text(397), "Primay Target: "+c.text(399)
	check(0, []string{"Initiative: 7", "Armor: 1000"}, []string{"Movement: 1¼", "Damage: (none)"}, false,
		[]string{"Shields: 500", "Tactic: " + c.text(407), armed, any})
	check(1, []string{"Initiative: 0", "Armor: 450"}, []string{"Movement: --", "Damage: 10%"}, true,
		[]string{"Shields: (none)", "Jamming: 20%", "Primay Target: " + none, "Secondary Target: " + none})
	check(2, []string{"Initiative: 0", "Armor: 400"}, []string{"Movement: ½", "Damage: (none)"}, false, []string{"Shields: 80", "Tactic: " + c.text(410)})
	check(3, []string{"Initiative: 0", "Armor: 100"}, []string{"Movement: ¾", "Damage: (none)"}, false,
		[]string{"Shields: (none)", "Tactic: Disengage in 5 moves.", "Primay Target: " + none, "Secondary Target: " + none})
	b.Stacks[0].Damage = 50 | 100<<damageShift
	b.Selected = 0
	if text := b.SelectedText(); text.Right[1] != "Damage: 5@20%" {
		t.Error("half of the ships are damaged:", text.Right)
	}
	b.Stacks[0].Damage = 100 | 510<<damageShift
	if after := b.After(0); after.Damage>>damageShift != 499 {
		t.Error("the damage is at most", after.Damage>>damageShift)
	}
	many := b.Stacks[3]
	many.Square = 0x55
	for range 45 {
		b.Stacks = append(b.Stacks, many)
	}
	if stacks, _ := b.StacksAt(0x55); len(stacks) != 40 {
		t.Error("the menu has", len(stacks), "stacks")
	}
}

// TestShieldsGrow: a stack that regenerates gets a tenth of its shields at the start of a round.
func TestShieldsGrow(t *testing.T) {
	step := func(round uint8, damage uint16) files.BattleSteps {
		return files.BattleSteps{BattleStep: engine.BattleStep{Stack: 0, Square: 0x81, HitCount: 1, RoundAndMoves: round, Target: 2}, Hits: []engine.BattleHit{{Stack: 2, ShieldDamage: damage}}}
	}
	b := madeUp(t, step(0, 40), step(1, 0), step(2, 0))
	full := uint16(b.c.Game.DesignShieldStrength(b.Design(&b.Stacks[2]), 1))
	if full < 20 {
		b.c.Game.ShipDesigns[1][1].Slots[0] = engine.DesignSlot{Category: engine.PartsShields, Item: 2, Count: 1}
		full = uint16(b.c.Game.DesignShieldStrength(b.Design(&b.Stacks[2]), 1))
	}
	b.start[2].Flags |= stackRegenerates | stackRoundBit
	b.start[2].Shields = full
	b.Play(-1)
	b.Play(1)
	if want := min(full, full/10+full-10); b.Round != 1 || b.Stacks[2].Shields != want || b.Stacks[2].Flags&stackRoundBit != 0 {
		t.Errorf("shields %d of %d after the first round, want %d", b.Stacks[2].Shields, full, want)
	}
	b.Play(1)
	if b.Phase != 1 {
		t.Error("the phase changed")
	}
}
