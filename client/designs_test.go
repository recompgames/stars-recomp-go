package client

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

const scout = 4 // a hull: engine, scanner, general purpose

func asIs(s string) string { return s }

// reopened saves the orders and opens the turn again with them.
func reopened(t *testing.T, c *Client, folder string) *Client {
	t.Helper()
	path := func(kind string) string {
		return filepath.Join(decomp(t), "tests", "golden", folder, fmt.Sprintf("GOLD.%s%d", kind, c.Player+1))
	}
	f := Files{Universe: read(t, filepath.Join(filepath.Dir(path("M")), "GOLD.XY")), Turn: read(t, path("M")), Orders: c.Save(c.Me().ZipProduction, false, 0)}
	again, message, err := Open(f, c.tables)
	if err != nil || message != files.NoMessage {
		t.Fatal(message, err)
	}
	return again
}

func newest(c *Client) files.Order { return c.Log()[len(c.Log())-1] }

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func engineFor(c *Client) engine.DesignSlot { return c.PartsFor(engine.PartsEngines, false)[0] }

func TestDesignNeedsEngine(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	ship, err := c.CopyHull(scout)
	check(t, err)
	if err := ship.Accept("Empty"); err != Refusal(240) {
		t.Errorf("a ship without an engine: %v", err)
	}
	base, err := c.CopyHull(engine.FirstStarbaseHull)
	check(t, err)
	if err := base.Accept("Fort"); err != nil {
		t.Errorf("a starbase without an engine: %v", err)
	}
	ship.Put(engineFor(c), FromList, 0)
	check(t, ship.Accept("Runner"))
	if d := c.Design(ship.Place); Text(d.Name[:]) != "Runner" || d.Slots[0].Count != 1 {
		t.Errorf("stored as %q with %d engines", Text(d.Name[:]), d.Slots[0].Count)
	}
	if s := Refusal(240).Error(); !strings.Contains(s, "240") {
		t.Error(s)
	}
}

func TestDesignLimit(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	for _, k := range []struct {
		starbases bool
		hull      uint16
		most      int
	}{{false, scout, 16}, {true, engine.FirstStarbaseHull, 10}} {
		for len(c.OwnDesigns(k.starbases)) < k.most {
			if !c.HasFreeDesign(k.starbases) {
				t.Fatal("no room for", len(c.OwnDesigns(k.starbases))+1)
			}
			_, err := c.CopyHull(k.hull)
			check(t, err)
		}
		if _, err := c.CopyHull(k.hull); err != errNoRoom || c.HasFreeDesign(k.starbases) {
			t.Errorf("design %d: %v", k.most+1, err)
		}
	}
	if c.Me().DesignCount != 16 {
		t.Errorf("the player has %d designs", c.Me().DesignCount)
	}
}

func TestDesignOrder(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	before := c.OwnDesigns(false)
	d, err := c.CopyHull(scout)
	check(t, err)
	slot := d.Place.Slot
	if o := newest(c); len(c.Log()) != 1 || o.Kind != files.OrderDesign || o.Data[0] != 1|byte(c.Player)<<4 || int(o.Data[1]) != slot {
		t.Fatalf("a new design logs %v", c.Log())
	}
	check(t, d.Cancel())
	if o := newest(c); len(c.Log()) != 2 || !slices.Equal(o.Data, []byte{byte(c.Player) << 4, byte(slot)}) {
		t.Errorf("a cancelled one logs %v", o)
	}
	if !reflect.DeepEqual(c.OwnDesigns(false), before) {
		t.Error("the slot is not free again")
	}

	d, err = c.CopyHull(scout)
	check(t, err)
	d.Put(engineFor(c), FromList, 0)
	check(t, d.Accept("Runner"))
	d = c.EditDesign(d.Place)
	d.NextPicture(-1)
	check(t, d.Cancel()) // nothing happens to one that is not new
	if len(c.Log()) != 4 {
		t.Errorf("%d orders", len(c.Log()))
	}
	d.NextPicture(1)
	d.NextPicture(-1)
	check(t, d.Accept("Runner"))
	if first := c.Game.Hull(scout).Picture; d.Picture != first+3 {
		t.Errorf("picture %d of the hull with %d", d.Picture, first)
	}
	if again := reopened(t, c, "turn_1"); !reflect.DeepEqual(again.Game.ShipDesigns[c.Player], c.Game.ShipDesigns[c.Player]) ||
		again.Me().DesignCount != c.Me().DesignCount {
		t.Error("the orders make other designs")
	}
}

func TestCopyDesign(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	from := c.OwnDesigns(false)[0]
	c.Design(from).TotalBuilt, c.Design(from).TotalRemaining = 5, 5
	d, err := c.CopyDesign(from, asIs)
	check(t, err)
	old := *c.Design(from)
	if d.TotalBuilt != 0 || d.TotalRemaining != 0 || d.TurnDesigned != c.Game.Header.Turn || Text(d.Name[:]) != Text(old.Name[:])+" (2)" || d.Slots != old.Slots {
		t.Errorf("the copy is %+v", d.ShipDesign)
	}

	// a design of another race: parts that the player cannot build stay behind
	other := DesignPlace{(c.Player + 1) % uint16(c.Game.Header.PlayerCount), false, 3}
	foreign := old
	foreign.Slots[1] = engine.DesignSlot{Category: engine.PartsArmor, Item: 11, Count: 1}
	*c.Design(other) = foreign
	if got := c.ForeignDesigns(false); !slices.Contains(got, other) {
		t.Errorf("foreign designs %v", got)
	}
	d, err = c.CopyDesign(other, asIs)
	check(t, err)
	if d.Slots[1].Count != 0 || d.Slots[0] != old.Slots[0] || d.Name != old.Name {
		t.Errorf("the copy of a foreign one is %+v", d.ShipDesign)
	}
	c.Design(other).Hull = 13 // a nubian or so, for which the levels are missing
	c.Me().TechLevels = gamedata.TechLevels{}
	if _, err := c.CopyDesign(other, asIs); err != Refusal(1283) {
		t.Errorf("a hull that cannot be built: %v", err)
	}
	// one of the player's that came from another race
	c.Design(from).Flags |= foreignHull
	d, err = c.CopyDesign(from, asIs)
	check(t, err)
	if d.Flags&foreignHull != 0 || d.Name != old.Name {
		t.Errorf("flags %#x, name %q", d.Flags, Text(d.Name[:]))
	}

	c.Design(other).Hull = 200
	if _, err := c.newDesign(engine.ShipDesign{Hull: engine.FirstStarbaseHull}, false); err == nil {
		t.Error("a starbase among the ships")
	}
}

func TestNameOfCopy(t *testing.T) {
	for name, want := range map[string]string{
		"Scout": "Scout (2)", "Scout (2)": "Scout (3)", "Scout (9)": "Scout (0)", "Scout (x)": "Scout (x) (2)", ")": ") (2)", "": " (2)",
		strings.Repeat("a", 27): strings.Repeat("a", 27) + " (2)", strings.Repeat("a", 28): strings.Repeat("a", 28),
	} {
		same(t, name, NameOfCopy(name), want)
	}
}

func TestDeleteDesign(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	home := c.ID
	var used DesignPlace
	for _, p := range c.OwnDesigns(false) {
		if c.Design(p).TotalRemaining != 0 {
			used = p
		}
	}
	var fleet *engine.Fleet
	for _, f := range c.Game.Fleets {
		if f.Owner == c.Player && f.ShipCount[used.Slot] != 0 {
			fleet = f
		}
	}
	d := c.Design(used)
	setName(&d.Name, "Ark")
	same(t, "number", used.Number(), uint16(used.Slot))
	d.TotalRemaining = 2
	question := func(want ...string) {
		t.Helper()
		got := c.DeleteQuestion(used)
		for _, s := range want {
			if !strings.Contains(got, s) {
				t.Errorf("%q does not contain %q", got, s)
			}
		}
	}
	question("have 2 Arks. If")
	entry := engine.PackProdItem(used.Number(), 1, engine.ProdClassShip)
	c.Game.PlanetByID(home).Queue = []engine.ProdItem{entry, planetItem(engine.ProdMine, 1)}
	question("have 2 Arks and 1 in production. If")
	if c.CanEditDesign(used) {
		t.Error("a design with ships can be edited")
	}
	d.TotalRemaining = 0
	c.Game.Planets = append(c.Game.Planets, engine.Planet{ID: 900, Owner: engine.None, Queue: []engine.ProdItem{entry}})
	question("have 1 Ark in production queues. If")
	if !c.CanEditDesign(used) || !c.CanDeleteDesign(used) {
		t.Error("nothing was built of the design, but it cannot be edited")
	}
	c.Game.PlanetByID(home).Queue[0] = entry.WithPercent(5)
	question("queues with some work done. If")
	if c.CanEditDesign(used) {
		t.Error("a design on which work has begun can be edited")
	}
	c.Game.PlanetByID(home).Queue = nil
	same(t, "nothing to ask", c.DeleteQuestion(used), "")

	// the commanded fleet consists of these ships
	fleet.ShipCount = [engine.ShipDesignsPerPlayer]uint16{}
	fleet.ShipCount[used.Slot] = 2
	d.TotalRemaining, d.TotalBuilt = 2, 2
	c.Command(engine.ObjectFleet, fleet.ID)
	fleet.PlanetID, c.Fleet.PlanetID = home, home
	check(t, c.DeleteDesign(used))
	if !c.HasPlanet() || c.ID != home || c.Game.FleetByID(fleet.ID) != nil || !d.IsFree() || d.TotalBuilt+d.TotalRemaining != 0 {
		t.Errorf("after the end of the fleet: kind %d, id %d, design %+v", c.Kind, c.ID, d)
	}
	if o := newest(c); !slices.Equal(o.Data, []byte{byte(c.Player) << 4, byte(used.Slot)}) {
		t.Errorf("logged %v", o)
	}
}

// A fleet in space is gone with its design: the home world is shown. Another one stays commanded.
func TestDeleteDesignInSpace(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	var own []*engine.Fleet
	for _, f := range c.Game.Fleets {
		if f.Owner == c.Player {
			f.PlanetID = engine.None
			own = append(own, f)
		}
	}
	last := own[len(own)-1]
	place := func(f *engine.Fleet) DesignPlace {
		return DesignPlace{c.Player, false, slices.IndexFunc(f.ShipCount[:], func(n uint16) bool { return n != 0 })}
	}
	c.Command(engine.ObjectFleet, last.ID)
	if place(own[0]) == place(last) {
		t.Fatal("both fleets have the same design")
	}
	check(t, c.DeleteDesign(place(own[0])))
	if !c.HasFleet() || c.ID != last.ID {
		t.Errorf("kind %d, id %d", c.Kind, c.ID)
	}
	check(t, c.DeleteDesign(place(last)))
	if !c.HasPlanet() || c.ID != c.Me().HomePlanetID {
		t.Errorf("kind %d, id %d", c.Kind, c.ID)
	}
}

func TestStarbaseDesigns(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	first := c.OwnDesigns(true)[0]
	same(t, "number", first.Number(), uint16(engine.StarbaseDesignBase+first.Slot))
	c.Design(first).TotalRemaining = 1
	if q := c.DeleteQuestion(first); !strings.Contains(q, "starbases will be destroyed") {
		t.Error(q)
	}
	d, err := c.CopyHull(engine.FirstStarbaseHull)
	check(t, err)
	check(t, d.Accept("Fort"))
	if o := newest(c); int(o.Data[1]) != engine.StarbaseDesignBase+d.Place.Slot {
		t.Errorf("logged number %d", o.Data[1])
	}
	if !c.CanDeleteDesign(first) || !c.CanDeleteDesign(d.Place) {
		t.Error("starbases cannot be deleted")
	}
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	c.Design(first).TotalRemaining = 0
	if c.CanDeleteDesign(first) || c.CanEditDesign(first) || !c.CanDeleteDesign(d.Place) || !c.CanEditDesign(d.Place) {
		t.Error("only the first starbase of alternate reality is fixed")
	}
	c.Design(d.Place).TotalRemaining = 1
	if c.CanDeleteDesign(d.Place) {
		t.Error("a starbase with people in it can be deleted")
	}
	cost, full := c.ShownCost(&d.ShipDesign), d.Cost()
	for n := range cost {
		if less := full[n] - full[n]/5; cost[n] != less-less>>1 {
			t.Errorf("cost %d: %d of %d", n, cost[n], full[n])
		}
	}
	same(t, "moves", c.BattleMoves(&d.ShipDesign), "--")
}

func TestPartsAndHulls(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.Me().TechLevels = gamedata.TechLevels{26, 26, 26, 26, 26, 26}
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitJackOfAllTrades
	c.Me().TraitBits = 0
	electrical := func(starbases bool) (items []uint8) {
		for _, p := range c.PartsFor(engine.PartsElectrical, starbases) {
			items = append(items, p.Item)
		}
		return items
	}
	if ships, bases := electrical(false), electrical(true); slices.Contains(bases, 16) || slices.Contains(bases, 15) || len(ships) < len(bases) || len(bases) == 0 {
		t.Errorf("electrical parts of ships %v, of starbases %v", ships, bases)
	}
	if hulls := c.UsableHulls(false); !slices.Contains(hulls, scout) || slices.Contains(hulls, 14) {
		t.Errorf("hulls %v", hulls) // 14 is for hyper-expansion only
	}
	if hulls := c.UsableHulls(true); hulls[0] != engine.FirstStarbaseHull || slices.Contains(hulls, engine.FirstStarbaseHull+4) {
		t.Errorf("starbases %v", hulls)
	}
	same(t, "a hull", c.Record(engine.PartsShipHulls, scout).Name, c.Game.Hull(scout).Name)
	same(t, "a starbase", c.Record(engine.PartsStarbaseHulls, 1).Name, c.Game.Hull(33).Name)
	same(t, "a part", c.Record(engine.PartsArmor, 0).Name, c.Game.Part(engine.PartsArmor, 0).Name)
}

func TestDropParts(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	const battleCruiser = 8
	d := &Designer{ShipDesign: c.BareHull(battleCruiser), c: c}
	same(t, "one", d.DropCount(FromList, false, false), 1)
	same(t, "four", d.DropCount(FromList, true, false), 4)
	same(t, "all", d.DropCount(FromList, true, true), 100)

	hull := c.Game.Hull(battleCruiser)
	slot := func(category uint16, not int) int {
		for n, s := range hull.Slots {
			if s.Categories&category != 0 && n != not {
				return n
			}
		}
		t.Fatal("no slot takes", category)
		return 0
	}
	weapon := engine.DesignSlot{Category: engine.PartsBeams, Item: 0, Count: 1}
	from := slot(engine.PartsBeams, -1)
	to := slot(engine.PartsBeams, from)
	if d.Fits(weapon, 0) || !d.Fits(weapon, from) {
		t.Error("a weapon fits only into a slot for weapons")
	}
	d.Put(weapon, FromList, from)
	same(t, "moves without an engine", c.BattleMoves(&d.ShipDesign), "--")
	d.Put(engineFor(c), FromList, 0)
	same(t, "engines", d.Slots[0].Count, hull.Slots[0].Max)
	if m := c.BattleMoves(&d.ShipDesign); m == "--" {
		t.Error("no moves with an engine")
	}
	many := d.Slots[from]
	many.Count = 100
	if d.Fits(engine.DesignSlot{Category: weapon.Category, Item: 1}, from) || !d.Fits(weapon, from) {
		t.Error("a slot takes only more of the same")
	}
	d.Put(many, FromList, from)
	same(t, "cost", c.ShownCost(&d.ShipDesign), d.Cost())
	same(t, "a full slot", d.Slots[from].Count, hull.Slots[from].Max)
	if d.Fits(weapon, from) {
		t.Error("a full slot takes more")
	}
	d.Slots[from].Count, d.Slots[to] = 1, engine.DesignSlot{}
	same(t, "all of a slot", d.DropCount(from, false, true), 1)
	same(t, "four of a slot", d.DropCount(from, true, false), 1)
	d.Put(weapon, from, to)
	if d.Slots[from].Count != 0 || d.Slots[to] != weapon {
		t.Errorf("moved: %v, %v", d.Slots[from], d.Slots[to])
	}
	mass := d.Mass
	d.TakeOut(to, 100)
	d.TakeOut(0, 1)
	if d.Slots[0].Count != 0 || d.Slots[to].Count != 0 || d.Mass >= mass {
		t.Errorf("taken out: %v, %v, mass %d", d.Slots[0], d.Slots[to], d.Mass)
	}
}

func TestPartsWithRules(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	const destroyer, miniColonizer, colonizer = 6, 14, 15
	for _, k := range []struct {
		hull, category uint16
		item           uint8
		want           int
	}{
		{scout, engine.PartsEngines, 0, 264}, {miniColonizer, engine.PartsEngines, 0, 0}, {scout, engine.PartsEngines, 1, 0},
		{scout, engine.PartsMechanical, 1, 265}, {colonizer, engine.PartsMechanical, 1, 0},
		{destroyer, engine.PartsElectrical, 0, 386}, {0, engine.PartsElectrical, 0, 0},
	} {
		d := &Designer{ShipDesign: c.BareHull(k.hull), c: c}
		if got := d.WhyNot(engine.DesignSlot{Category: k.category, Item: k.item, Count: 1}); got != k.want {
			t.Errorf("part %d of %d on hull %d: %d, not %d", k.item, k.category, k.hull, got, k.want)
		}
	}
}

func TestSlotNeeds(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	for _, k := range []struct {
		categories uint16
		most       uint8
		want       string
	}{
		{engine.PartsEngines, 1, "Requires exactly one Engine"},
		{engine.PartsEngines, 2, "Requires exactly 2 Engines"},
		{engine.PartsTorpedoes, 1, "Can hold up to one Torpedo"},
		{engine.PartsShields | engine.PartsArmor, 2, "Can hold up to 2 Armor or Shields"},
		{engine.PartsScanners | engine.PartsArmor | engine.PartsShields, 2, "Can hold up to 2 Armor, Scanners or Shields"},
	} {
		got := c.SlotNeeds(gamedata.HullSlot{Categories: k.categories, Max: k.most})
		same(t, fmt.Sprint(k.categories), strings.ToLower(got), strings.ToLower(k.want))
	}
}

// Two jammers of 20 percent let 80 percent of 80 percent of the torpedoes through.
func TestJamShown(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	d := c.BareHull(scout)
	jammer := engine.DesignSlot{Category: engine.PartsElectrical, Item: 9, Count: 1}
	if p := c.Game.Part(jammer.Category, jammer.Item); p.Value != 20 {
		t.Fatalf("%s jams %d percent", p.Name, p.Value)
	}
	d.Slots[1], d.Slots[2] = jammer, jammer
	same(t, "jam", c.Game.DesignJamPercent(&d), 36)
}

func TestDesignErrors(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	// a design that has got ships in the meantime cannot be stored again
	p := c.OwnDesigns(false)[0]
	c.Design(p).TotalRemaining = 1
	d := c.EditDesign(p)
	if err := d.Accept("Late"); err == nil || errors.Is(err, errNoRoom) {
		t.Error("stored over a design with ships:", err)
	}
}
