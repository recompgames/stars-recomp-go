package client

import (
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// Battle is a recording that is played (play_battle_to). It calculates no battle, it only shows what happened.
type Battle struct {
	Head   engine.BattleRecord
	Stacks []engine.BattleToken // as they are in the shown phase
	Armor  []int32              // of all ships of each stack
	// Phase is the shown step, -1 before the first one, LastPhase the number of the last step.
	Phase, LastPhase int
	Round, LastRound int
	Selected         int   // the selected stack, or -1
	Square           uint8 // the selected one

	c     *Client
	start []engine.BattleToken
	steps []files.BattleSteps
	at    int // the step of the phase

	beyond int
}

// What a hit looks like (BattleHit.Effects).
const (
	HitBeam          = 1
	HitBlueBeam      = 2
	HitTorpedo       = 4
	HitAllDeflected  = 64
	HitSomeDeflected = 128
)

const (
	StackStarbase    = 1
	stackRegenerates = 8
	stackRoundBit    = 16
	stackMovesMask   = 992
	stackMovesShift  = 5
	damagePercent    = 127 // of a damage word
	damageShift      = 7
)

// Battle opens the recording with this id; nil when there is none.
func (c *Client) Battle(id uint16) *Battle {
	for n, recording := range c.Extras.Battles {
		head, stacks, steps, _ := recording.Decode() // it was checked when the file was read
		if head.ID != id {
			continue
		}
		b := &Battle{Head: head, c: c, start: stacks, steps: steps}
		if n+1 < len(c.Extras.Battles) {
			following, _, _, _ := c.Extras.Battles[n+1].Decode()
			b.beyond = int(following.Players & 15)
		}
		b.rewind()
		b.Play(len(steps))
		b.LastPhase, b.LastRound = b.Phase-1, b.Round
		b.Play(-1)
		return b
	}
	return nil
}

func (b *Battle) rewind() {
	b.Stacks = slices.Clone(b.start)
	b.Armor = make([]int32, len(b.Stacks))
	for n := range b.Stacks {
		b.Armor[n] = b.armor(n, int32(b.Stacks[n].ShipCount), b.Stacks[n].Damage)
	}
	b.Phase, b.Round, b.at = -1, 0, 0
	b.Selected, b.Square = 0, b.Stacks[0].Square
}

// Play goes to a phase; the state is that after the move of its step and before its shots. To go back it starts
// again from the beginning.
func (b *Battle) Play(phase int) {
	if b.Phase == phase && phase != -1 {
		return
	}
	if b.Phase > phase || b.Phase == -1 {
		b.rewind()
	}
	for phase > b.Phase && b.at < len(b.steps) {
		if b.Phase >= 0 {
			b.finishStep()
		}
		if b.at < len(b.steps) {
			b.moveStack()
		}
		b.Phase++
	}
}

// Step is what happens in the shown phase, nil before the first one.
func (b *Battle) Step() *files.BattleSteps {
	if b.Phase < 0 || b.at >= len(b.steps) {
		return nil
	}
	return &b.steps[b.at]
}

func (b *Battle) moveStack() {
	const movesLeft, tactic, startsToDisengage = 240, 15, 4
	step := &b.steps[b.at]
	mover := &b.Stacks[step.Stack]
	mover.Square = step.Square
	b.Selected, b.Square = int(step.Stack), mover.Square
	mover.Flags = mover.Flags&^stackMovesMask | uint16(step.RoundAndMoves&movesLeft)<<1
	if mover.Flags&stackMovesMask == startsToDisengage<<stackMovesShift {
		mover.TacticAndRole &^= tactic
	}
}

// finishStep lets the shots of the step hit, and goes to the next one.
func (b *Battle) finishStep() {
	for _, hit := range b.steps[b.at].Hits {
		b.apply(hit)
	}
	b.at++
	// QUIRK: behind the last step the original takes a byte of the next recording for the round, so the number of
	// rounds that it shows can be too high.
	round := b.beyond
	if b.at < len(b.steps) {
		round = int(b.steps[b.at].RoundAndMoves & 15)
	}
	if round > b.Round {
		b.Round = round
		for n := range b.Stacks {
			if b.Stacks[n].Flags&stackRegenerates != 0 {
				b.restoreShields(&b.Stacks[n])
			}
			b.Stacks[n].Flags &^= stackRoundBit
		}
	}
}

func (b *Battle) apply(hit engine.BattleHit) {
	victim := &b.Stacks[hit.Stack]
	victim.ShipCount -= hit.Killed
	victim.Damage = hit.Damage
	b.Armor[hit.Stack] = b.armor(int(hit.Stack), int32(victim.ShipCount), hit.Damage)
	if victim.Shields == 0 || hit.ShieldDamage == 0 {
		return
	}
	taken := int32(engine.UnpackScoreCount(hit.ShieldDamage))
	if taken >= int32(uint32(victim.Shields)*uint32(victim.ShipCount)) {
		victim.Shields = 0
	} else {
		victim.Shields -= uint16(taken / int32(victim.ShipCount))
	}
}

// restoreShields is the regeneration at the start of a round (restore_token_shields).
func (b *Battle) restoreShields(t *engine.BattleToken) {
	if t.Shields != 0 {
		full := int32(b.c.Game.DesignShieldStrength(b.Design(t), uint16(t.Owner)))
		t.Shields = uint16(min(full, full/10+int32(t.Shields)))
	}
}

// Design is the design of the ships of a stack.
func (b *Battle) Design(t *engine.BattleToken) *engine.ShipDesign {
	return b.c.DesignOf(uint16(t.Owner), uint16(t.DesignSlot))
}

// damagedShips is the part of the ships that a damage word names, at least one.
func damagedShips(ships int32, damage uint16) int32 {
	return max(1, int32(int16(ships*int32(damage&damagePercent)/100)))
}

func (b *Battle) armor(stack int, ships int32, damage uint16) int32 {
	strength := b.Design(&b.Stacks[stack]).Strength
	armor := ships * int32(strength)
	if damage == 0 {
		return armor
	}
	lost := int32(uint32(damage>>damageShift)*uint32(strength)) / -10
	return armor + lost*damagedShips(ships, damage)/50
}

// StackState is what a stack has left.
type StackState struct {
	Armor   int32
	Damage  uint16 // as Fleet.Damage
	Shields uint32 // the damage to them
	Ships   int
}

// After is what a stack has left after the shots of the step (stack_after_step).
func (b *Battle) After(stack int) StackState {
	const notHit, level, mostLevel = 0xffff, 65408, 63872
	t := &b.Stacks[stack]
	out := StackState{Armor: b.Armor[stack], Damage: notHit}
	killed := uint16(0)
	if b.at < len(b.steps) { // before the first phase, too
		for _, hit := range b.steps[b.at].Hits {
			if int(hit.Stack) == stack {
				killed += hit.Killed
				out.Shields += engine.UnpackScoreCount(hit.ShieldDamage)
				out.Damage = hit.Damage
			}
		}
	}
	ships := int16(t.ShipCount - killed)
	if out.Damage != notHit {
		out.Armor = b.armor(stack, int32(ships), out.Damage)
	} else if out.Damage = t.Damage; out.Damage&level > mostLevel {
		out.Damage = out.Damage&damagePercent | mostLevel
	}
	if ships < 1 {
		ships, out.Armor = 0, 0
		out.Shields = uint32(t.Shields) * uint32(t.ShipCount)
	}
	out.Ships = int(ships)
	return out
}

// SelectNext selects the first stack of a square, or the next one when the square is selected already.
func (b *Battle) SelectNext(square uint8) {
	if square != b.Square || b.Selected < 0 {
		b.Square = square
		b.Selected = len(b.Stacks) - 1
	}
	for by := range b.Stacks {
		n := (b.Selected + 1 + by) % len(b.Stacks)
		if t := &b.Stacks[n]; t.Square == square && t.ShipCount != 0 {
			b.Selected = n
			return
		}
	}
	b.Selected = -1
}

// StacksAt lists the stacks on a square and what the menu calls them.
func (b *Battle) StacksAt(square uint8) (stacks []int, names []string) {
	const mostLines, mostText = 40, 1535
	step, length := b.Step(), 0
	for n := range b.Stacks {
		t := &b.Stacks[n]
		if t.Square != square || t.ShipCount == 0 {
			continue
		}
		name := fmt.Sprintf("%s %s * %d", b.c.PlayerName(uint16(t.Owner), NameForm{}), Text(b.Design(t).Name[:]), int16(t.ShipCount))
		if step != nil && b.Stacks[step.Target].Square == square {
			lost := uint16(0)
			for _, hit := range step.Hits {
				if int(hit.Stack) == n {
					lost += hit.Killed
				}
			}
			if int16(lost) > 0 {
				name += fmt.Sprintf(" (-%d)", lost)
			}
		}
		if length += len([]rune(name)) + 1; length >= mostText || len(stacks) >= mostLines {
			break
		}
		stacks, names = append(stacks, n), append(names, name)
	}
	return stacks, names
}

// StepResult is what all shots of a step did together.
type StepResult struct {
	Armor, Shields int32
	Killed         int16
	Deflected      uint8 // HitAllDeflected or HitSomeDeflected
}

// Result adds up the shots of the step.
func (b *Battle) Result() (all StepResult) {
	step := b.Step()
	var seen [256]bool
	for _, hit := range slices.Backward(step.Hits) {
		if hit.Stack == step.Target && all.Deflected == 0 {
			all.Deflected = hit.Effects & (HitAllDeflected | HitSomeDeflected)
		}
		all.Killed += int16(hit.Killed)
		if !seen[hit.Stack] {
			seen[hit.Stack] = true
			after := b.After(int(hit.Stack))
			all.Armor += b.Armor[hit.Stack] - after.Armor
			all.Shields += int32(after.Shields)
		}
	}
	return all
}

// StepLine is a line of the text about a step; Color says how it is written.
type StepLine struct {
	Text  string
	Color LineColor
}

type LineColor int

const (
	PlainLine LineColor = iota
	SelectedLine
	DamageLine
)

// StepText tells who moves or fires in the step and what comes of it.
func (b *Battle) StepText() (lines []StepLine) {
	const (
		destroying, shieldDamage, armorDamage, at, allDeflected, didNothing, someDeflected = 1168, 1169, 1170, 1187, 1293, 1294, 1215
	)
	step := b.Step()
	if step == nil {
		return nil
	}
	put := func(color LineColor, s string) { lines = append(lines, StepLine{s, color}) }
	c := b.c
	color := PlainLine
	if int(step.Stack) == b.Selected {
		color = SelectedLine
	}
	put(PlainLine, b.OwnerName(int(step.Stack), true))
	put(color, b.shipsText(&b.Stacks[step.Stack], int16(b.Stacks[step.Stack].ShipCount) > 1))
	if len(step.Hits) == 0 {
		return lines
	}
	target := &b.Stacks[step.Target]
	put(PlainLine, "attacks "+b.OwnerName(int(step.Target), false))
	color = PlainLine
	if step.Hits[0].Damage != 0 {
		color = DamageLine
	}
	put(color, b.shipsText(target, int16(target.ShipCount) > 1))
	all := b.Result()
	put(PlainLine, c.text(at, target.Square&15, target.Square>>4))
	if all.Shields != 0 {
		joined := "."
		if all.Armor > 0 {
			joined = " and"
		} else if all.Killed > 0 {
			joined = ","
		}
		put(PlainLine, c.text(shieldDamage, all.Shields, joined))
	}
	if all.Armor != 0 {
		end := '.'
		if all.Killed > 0 {
			end = ','
		}
		put(PlainLine, c.text(armorDamage, all.Armor, end))
	}
	everything := all.Deflected&HitAllDeflected != 0
	if everything && all.Shields == 0 && all.Armor == 0 {
		put(PlainLine, c.text(didNothing))
	}
	if all.Killed == 1 {
		put(PlainLine, c.text(destroying, 1)+".")
	} else if all.Killed > 0 {
		put(PlainLine, c.text(destroying, all.Killed)+"s.")
	}
	if everything && all.Armor == 0 {
		put(DamageLine, c.text(allDeflected))
	} else if all.Deflected != 0 {
		put(DamageLine, c.text(someDeflected))
	}
	return lines
}

// OwnerName is the name of the owner of a stack.
func (b *Battle) OwnerName(stack int, start bool) string {
	return b.c.PlayerName(uint16(b.Stacks[stack].Owner), NameForm{Start: start, Plural: true, Article: true})
}

func (b *Battle) shipsText(t *engine.BattleToken, counted bool) string {
	const ships = 853
	name := Text(b.Design(t).Name[:])
	if !counted {
		return name
	}
	return b.c.text(ships, name, int16(t.ShipCount))
}

// SelectedText describes the selected stack after the shots of the step: its ships, and while it lives its values,
// in two columns, and its orders.
type SelectedText struct {
	Owner, Ships string
	Dead         string // instead of the rest
	Left, Right  []string
	Damaged      bool     // the second line on the right is about damage
	Orders       []string // below the columns
}

func (b *Battle) SelectedText() (out SelectedText) {
	const (
		dead, initiative, movement, armor, shieldsLeft, noShields, jamming                = 1192, 1274, 1178, 1177, 1172, 1173, 1216
		noDamage, damageText, starbaseDamage, tacticLine, tacticMoves, primary, secondary = 1176, 1174, 1175, 1269, 1270, 1271, 1272
		firstTarget, disengage, noTactic                                                  = 396, 404, 410
		noInitiative, speedMask                                                           = 255, 15
	)
	c, t := b.c, &b.Stacks[b.Selected]
	after := b.After(b.Selected)
	lost := int16(t.ShipCount) - int16(after.Ships)
	out.Owner = b.OwnerName(b.Selected, true)
	out.Ships = b.shipsText(t, int16(t.ShipCount) > 1 || lost != 0)
	if lost != 0 {
		out.Ships += fmt.Sprintf(" (-%d)", lost)
	}
	if after.Ships <= 0 {
		out.Dead = c.text(dead)
		return out
	}
	starbase := t.Kind == StackStarbase
	first, speed := t.FirstInitiative, uint8(0)
	if first == noInitiative {
		first = 0
	}
	if !starbase {
		speed = t.Speed&speedMask + 1
	}
	out.Left = append(out.Left, c.text(initiative, first), c.text(armor, after.Armor))
	out.Right = append(out.Right, c.text(movement, speedText(speed)))
	if out.Damaged = after.Damage != 0; !out.Damaged {
		out.Right = append(out.Right, c.text(noDamage))
	} else {
		percent := max(1, after.Damage/5>>damageShift)
		if starbase {
			out.Right = append(out.Right, c.text(starbaseDamage, percent))
		} else {
			out.Right = append(out.Right, c.text(damageText, damagedShips(int32(after.Ships), after.Damage), percent))
		}
	}
	if shields := int32(t.Shields*uint16(after.Ships)) - int32(after.Shields); shields > 0 {
		out.Orders = append(out.Orders, c.text(shieldsLeft, shields))
	} else {
		out.Orders = append(out.Orders, c.text(noShields))
	}
	if t.Jamming != 0 {
		out.Orders = append(out.Orders, c.text(jamming, t.Jamming))
	}
	if !starbase {
		switch tactic := disengage + int(t.TacticAndRole&15); tactic {
		case disengage:
			out.Orders = append(out.Orders, c.text(tacticMoves, c.text(disengage), t.Flags&stackMovesMask>>stackMovesShift))
		case noTactic:
			out.Orders = append(out.Orders, c.text(tacticLine, c.text(tactic)))
			return out
		default:
			out.Orders = append(out.Orders, c.text(tacticLine, c.text(tactic)))
		}
	}
	out.Orders = append(out.Orders, c.text(primary, c.text(firstTarget+int(t.Targets&15))), c.text(secondary, c.text(firstTarget+int(t.Targets>>4))))
	return out
}

// speedText writes the squares a round of a stack, by its number of quarters; 0 is a starbase.
func speedText(quarters uint8) string {
	return [...]string{"--", "½", "¾", "1", "1¼", "1½", "1¾", "2", "2¼", "2½"}[quarters]
}

// SquareStacks is what is seen on a square of the board: the stacks there, drawn as one fleet.
type SquareStacks struct {
	Design *engine.ShipDesign // of the selected stack or else the first one; nil on an empty square
	Owner  uint16
	Stacks int
	Ships  int32
}

func (b *Battle) At(square uint8) (all SquareStacks) {
	for n := range b.Stacks {
		t := &b.Stacks[n]
		if t.Square != square || t.ShipCount == 0 {
			continue
		}
		all.Stacks++
		all.Ships += int32(t.ShipCount)
		if all.Design == nil || b.Selected == n {
			all.Design, all.Owner = b.Design(t), uint16(t.Owner)
		}
	}
	return all
}
