package client

import (
	"reflect"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func TestBattlePlanOrders(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	p := c.OpenPlans()
	count := len(p.Names())
	if p.Shown != 0 || !p.CanCopy() || count == 0 {
		t.Fatalf("starts with plan %d of %d", p.Shown, count)
	}
	first := p.Names()[0]
	p.Keep()
	p.Show(0)
	if len(c.Log()) != 0 {
		t.Error("nothing was changed, but there is an order")
	}
	p.SetTactic(5)
	p.SetPrimary(7)
	p.SetSecondary(2)
	p.SetWho(int(c.Player) + 3)
	same(t, "who before the player", p.Who(), int(c.Player)+3)
	p.SetWho(int(c.Player) + 4) // the player is not in the list
	p.SetDump(true)
	if p.Tactic() != 5 || p.PrimaryTarget() != 7 || p.SecondaryTarget() != 2 || p.AttackWho&31 != uint8(c.Player)+5 || p.Who() != int(c.Player)+4 ||
		p.Flags&engine.BattlePlanDumpCargo == 0 {
		t.Errorf("the plan is %+v", p.BattlePlan)
	}
	p.SetDump(false)
	p.Copy()
	if o := newest(c); len(c.Log()) != 1 || o.Kind != files.OrderBattlePlan || o.Data[0] != uint8(c.Player) || o.Data[1]&15 != 5 || o.Data[1]&0x80 != 0 {
		t.Errorf("logged %v", c.Log())
	}
	if p.Shown != count || p.Names()[count] != first+" (2)" || p.OwnerAndNumber != uint8(c.Player)|uint8(count)<<4 {
		t.Errorf("the copy is %+v", p.BattlePlan)
	}
	p.Rename("Bold")
	p.Show(0)
	if len(c.Log()) != 2 || p.Names()[count] != "Bold" || p.SecondaryTarget() != 2 {
		t.Errorf("%d orders, plans %v", len(c.Log()), p.Names())
	}
	if again := reopened(t, c, "turn_1"); !reflect.DeepEqual(again.Game.BattlePlans, c.Game.BattlePlans) {
		t.Error("the orders make other plans")
	}

	// a fleet with the plan gets the one before it
	f := c.Game.Fleets[slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.Owner == c.Player })]
	f.BattlePlan = uint8(count)
	c.Command(engine.ObjectFleet, f.ID)
	p = c.OpenPlans()
	if p.Shown != count || !p.InUse() {
		t.Errorf("plan %d of the fleet, in use: %v", p.Shown, p.InUse())
	}
	check(t, p.Delete())
	if o := newest(c); o.Data[0] != uint8(c.Player)|uint8(count)<<4 || o.Data[1]&engine.BattlePlanDeleted == 0 {
		t.Errorf("logged %v", o)
	}
	if p.Shown != count-1 || len(p.Names()) != count || int(c.Fleet.BattlePlan) != count-1 {
		t.Errorf("plan %d of %d, the fleet has %d", p.Shown, len(p.Names()), c.Fleet.BattlePlan)
	}
	p.Show(0)
	if p.Delete() == nil {
		t.Error("the first plan was deleted")
	}
	for p.Show(0); p.CanCopy(); p.Copy() {
	}
	same(t, "most plans", len(p.Names()), 15)
}

func TestRelationsOrder(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	others := c.OtherPlayers()
	if len(others) != int(c.Game.Header.PlayerCount)-1 || slices.Contains(others, c.Player) {
		t.Fatalf("the others are %v", others)
	}
	r := c.OpenRelations()
	r.Keep()
	same(t, "orders", len(c.Log()), 0)
	r.Set(others[0], 1)
	r.Keep()
	r = c.OpenRelations()
	r.Set(others[0], 2)
	same(t, "relation", r.With(others[0]), 2)
	r.Keep()
	if o := newest(c); len(c.Log()) != 1 || o.Kind != files.OrderRelations || len(o.Data) != int(c.Game.Header.PlayerCount) || o.Data[others[0]] != 2 {
		t.Errorf("logged %v", c.Log())
	}
	same(t, "after opening again", reopened(t, c, "turn_1").Me().Relations, c.Me().Relations)
}

func TestPasswordOrder(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	check(t, c.Do(files.PasswordOrder{Hash: engine.PasswordHash(Bytes("secret"))}))
	if o := newest(c); o.Kind != files.OrderPassword || len(o.Data) != 4 {
		t.Errorf("logged %v", o)
	}
}
