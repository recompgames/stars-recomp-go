package client

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const (
	mostBattlePlans = 15
	attackEveryone  = 3
	attackOne       = 4 // the first player; the current one is left out of the list
)

// Plans is the dialog of the battle plans. Changes of a plan are kept in it and logged when another plan is shown
// or the dialog is closed.
type Plans struct {
	engine.BattlePlan
	Shown   int
	c       *Client
	changed bool
}

// OpenPlans starts with the plan of the commanded fleet, or with the first one.
func (c *Client) OpenPlans() *Plans {
	p := &Plans{c: c}
	if c.HasFleet() {
		p.Shown = int(c.Fleet.BattlePlan)
	}
	p.load()
	return p
}

func (p *Plans) all() []engine.BattlePlan { return p.c.Game.BattlePlans[p.c.Player] }

func (p *Plans) load()  { p.BattlePlan = p.all()[p.Shown] }
func (p *Plans) store() { p.all()[p.Shown] = p.BattlePlan }

// Names lists the plans.
func (p *Plans) Names() (names []string) {
	for _, plan := range p.all() {
		names = append(names, Text(plan.Name[:]))
	}
	return names
}

// Keep logs the plan that is shown when it was changed. Call it when the dialog is closed.
func (p *Plans) Keep() {
	if p.changed {
		p.store()
		p.c.record(files.BattlePlanOrder{Plan: p.BattlePlan}.Encode())
		p.changed = false
	}
}

// Show goes to another plan.
func (p *Plans) Show(n int) {
	if n == p.Shown {
		return
	}
	p.Keep()
	p.Shown = n
	p.load()
}

func setLow(to *uint8, line int)  { *to = *to&0xf0 | uint8(line)&15 }
func setHigh(to *uint8, line int) { *to = *to&15 | uint8(line)<<4 }

// SetTactic, SetPrimary and SetSecondary take a line of their lists.
func (p *Plans) SetTactic(line int)    { setLow(&p.Flags, line); p.changed = true }
func (p *Plans) SetPrimary(line int)   { setLow(&p.Targets, line); p.changed = true }
func (p *Plans) SetSecondary(line int) { setHigh(&p.Targets, line); p.changed = true }

// Dumps tells whether the cargo is thrown away.
func (p *Plans) Dumps() bool { return p.Flags&engine.BattlePlanDumpCargo != 0 }

// SetDump chooses whether the cargo is thrown away.
func (p *Plans) SetDump(on bool) {
	p.Flags &^= engine.BattlePlanDumpCargo
	if on {
		p.Flags |= engine.BattlePlanDumpCargo
	}
	p.changed = true
}

// Who is the line of whom to attack: nobody, enemies, neutrals and enemies, everyone, then the other players.
func (p *Plans) Who() int {
	who := int(p.AttackWho & engine.BattlePlanWhoMask)
	if who >= int(p.c.Player)+attackOne {
		who--
	}
	return who
}

// SetWho takes such a line.
func (p *Plans) SetWho(line int) {
	if line >= int(p.c.Player)+attackOne {
		line++
	}
	p.AttackWho = p.AttackWho&^engine.BattlePlanWhoMask | uint8(line)&engine.BattlePlanWhoMask
	p.changed = true
}

// CanCopy tells whether there is room for one more plan.
func (p *Plans) CanCopy() bool { return len(p.all()) != mostBattlePlans }

// Copy makes a new plan from the one that is shown, and shows it.
func (p *Plans) Copy() {
	p.Keep()
	p.Shown = len(p.all())
	SetText(&p.Name, NameOfCopy(Text(p.Name[:])))
	setHigh(&p.OwnerAndNumber, p.Shown)
	p.c.Game.BattlePlans[p.c.Player] = append(p.all(), p.BattlePlan)
	p.changed = true
}

// Rename gives the plan that is shown another name.
func (p *Plans) Rename(name string) {
	SetText(&p.Name, name)
	p.changed = true
	p.store()
}

// InUse tells whether a fleet of the player has the plan that is shown.
func (p *Plans) InUse() bool {
	return slices.ContainsFunc(p.c.Game.Fleets, func(f *engine.Fleet) bool {
		return f.Owner == p.c.Player && int(f.BattlePlan) == p.Shown
	})
}

// Delete takes the plan that is shown away; its fleets get the one before it. The first plan always stays.
func (p *Plans) Delete() error {
	p.Keep()
	p.Flags |= engine.BattlePlanDeleted
	setHigh(&p.OwnerAndNumber, p.Shown)
	if err := p.c.Do(files.BattlePlanOrder{Plan: p.BattlePlan}); err != nil {
		return err
	}
	p.c.reselect()
	p.Shown--
	p.load()
	return nil
}

// Relations is the dialog of the relations to the other players.
type Relations struct {
	c       *Client
	changed bool
}

// OpenRelations starts with the relations that are in force.
func (c *Client) OpenRelations() *Relations { return &Relations{c: c} }

// OtherPlayers lists the players without the current one.
func (c *Client) OtherPlayers() (players []uint16) {
	for player := range c.Game.Header.PlayerCount {
		if uint16(player) != c.Player {
			players = append(players, uint16(player))
		}
	}
	return players
}

// With is the relation to a player: 0 neutral, 1 friend, 2 enemy.
func (r *Relations) With(player uint16) int { return int(r.c.Me().Relations[player]) }

// Set changes it.
func (r *Relations) Set(player uint16, relation int) {
	r.c.Me().Relations[player] = uint8(relation)
	r.changed = true
}

// Keep logs the relations when one was chosen. Call it when the dialog is closed.
func (r *Relations) Keep() {
	if !r.changed {
		return
	}
	r.c.replaceLast(func(last files.Order) bool { return last.Kind == files.OrderRelations })
	relations := r.c.Me().Relations[:r.c.Game.Header.PlayerCount]
	r.c.record(files.RelationsOrder{Relations: relations}.Encode())
}
