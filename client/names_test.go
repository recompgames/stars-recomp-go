package client

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func setName(to *engine.Text32, s string) {
	*to = engine.Text32{}
	copy(to[:], s)
}

func same[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, not %v", what, got, want)
	}
}

func TestPlayerName(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	p := &c.Game.Players[1]
	for _, x := range []struct {
		name, plural string
		form         NameForm
		want         string
	}{
		{"Elf", "Elves", NameForm{}, "Elf"},
		{"Elf", "Elves", NameForm{Plural: true, Article: true, Start: true, Verb: VerbHave}, "The Elves have"},
		{"Elf", "", NameForm{Plural: true, Article: true, Verb: VerbBe}, "the Elfs are"},
		{"Boss", "", NameForm{Plural: true}, "Boss"},
		{"Horse", "", NameForm{Plural: true}, "Horse"},
		{"Elf  ", "", NameForm{}, "Elf"},
		{"  ", "", NameForm{}, "No Name"},
		{"", "", NameForm{}, "Player 2's"},
		{"", "", NameForm{Plural: true, Verb: VerbHave}, "Player 2 has"},
		{"", "", NameForm{Plural: true, Verb: VerbBe}, "Player 2 is"},
	} {
		setName(&p.Name, x.name)
		setName(&p.PluralName, x.plural)
		same(t, x.name, c.PlayerName(1, x.form), x.want)
	}
}

func TestThingNames(t *testing.T) {
	c, _ := crowd(t)
	setName(&c.Game.Players[1].Name, "Elf")
	design := &c.Game.ShipDesigns[0]
	setName(&design[0].Name, "A name of thirty-one characters")
	f := c.Game.Fleets[0]
	f.ShipCount = [16]uint16{3}
	fleet := func(id uint16, want string) {
		t.Helper()
		same(t, "fleet", c.ThingName(Thing{NearFleets, id}), want)
	}
	fleet(0, "A name of thirty-one characters #1")
	f.ShipCount[1] = 1
	fleet(0, "A name of thirty-one charact+ #1")
	f.Name = "B\xe9"
	fleet(0, "Bé")
	fleet(engine.FleetID(1, 4), "Elf "+Text(c.Game.ShipDesigns[1][0].Name[:])+" #5")
	fleet(engine.FleetID(1, 9), "Elf Fleet #10")

	own, foreign := engine.MapObjectID(engine.KindMinefield, 0, 0), engine.MapObjectID(engine.KindMinefield, 1, 0)
	packet, salvage := engine.MapObjectID(engine.KindPacket, 1, 1), engine.MapObjectID(engine.KindPacket, 0, 2)
	hole, trader, other := engine.MapObjectID(engine.KindWormhole, 0, 0), engine.MapObjectID(engine.KindTrader, 0, 0), uint16(5<<13)
	c.Game.MapObjects = nil
	for _, id := range []uint16{own, foreign, packet, salvage, hole, trader, other} {
		c.Game.MapObjects = append(c.Game.MapObjects, &engine.MapObject{IDKind: id})
	}
	*c.Game.MapObjects[2].PacketTarget() = 3<<10 | 5
	c.Game.MapObjects[1].SetMineType(2)
	for id, want := range map[uint16]string{own: "Standard Mine Field", foreign: "Elf Speed Bump Mine Field", packet: "Elf Mineral Packet",
		salvage: "Salvage ", hole: "Wormhole", trader: "Mystery Trader", other: "Mystery Object", own + 100: ""} {
		same(t, "object", c.ThingName(Thing{NearMapObjects, id}), want)
	}
	same(t, "warp of a packet", PacketWarp(c.Game.MapObjects[2]), 7)
	same(t, "planet", c.ThingName(Thing{NearPlanets, 0}), c.Game.Data.PlanetName(int(c.Game.PlanetNames[0])))

	for kind, want := range map[uint16]string{engine.ObjectPlanet: c.PlanetName(0), engine.ObjectFleet: "Bé", engine.ObjectMapObject: "Standard Mine Field", 0: "Space (1200, 1300)"} {
		same(t, "target", c.TargetName(&engine.Waypoint{X: 1200, Y: 1300, Flags: kind << 8}), want)
	}
	same(t, "no target", c.TargetName(&engine.Waypoint{X: 1, Y: 2, TargetID: None}), "Space (1, 2)")
}

func TestValueTexts(t *testing.T) {
	// the ends and the middle of the scales as the original's help gives them
	for value, want := range map[int16][3]string{0: {"0.12g", "-200ºC", "0mR"}, 50: {"1.00g", "0ºC", "50mR"}, 100: {"8.00g", "200ºC", "100mR"}, 75: {"2.00g", "100ºC", "75mR"}} {
		for axis := range want {
			same(t, "environment", EnvironmentText(axis, value), want[axis])
		}
	}
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1000: "-1,000", -100: "-100"} {
		same(t, "commas", Commas(n), want)
	}
}

func TestMinefieldInfo(t *testing.T) {
	c, _ := crowd(t)
	me := c.Me()
	field := func(owner, serial uint16) *engine.MapObject {
		return &engine.MapObject{IDKind: engine.MapObjectID(engine.KindMinefield, owner, serial), X: 1300, Y: 1300}
	}
	c.Game.MapObjects = []*engine.MapObject{field(0, 0), field(0, 3), field(1, 0)}
	o := c.Game.MapObjects[1]
	number, count := c.MinefieldNumber(o.IDKind)
	same(t, "number", number, 2)
	same(t, "count", count, 2)
	// the same cases as TestMineDecay of package turn
	for _, x := range []struct {
		mines     int32
		planets   int
		trait     int16
		detonates uint8
		kind      uint8
		want      int32
	}{{1000, 2, 9, 0, 0, 100}, {1000, 2, engine.TraitSpaceDemolition, 0, 0, 40}, {1000, 2, 9, 1, 0, 350}, {300, 0, 9, 0, 0, 10}, {300, 0, 9, 0, engine.MineSpeedTrap, 6}, {30000, 40, 9, 0, 0, 15000}} {
		c.Game.Positions = make([]engine.Point, x.planets)
		c.Game.Header.PlanetCount = uint16(x.planets)
		for n := range x.planets {
			c.Game.Positions[n] = engine.Point{X: 1300 + uint16(n), Y: 1300}
		}
		me.Attrs[engine.RaceAttrPrimaryTrait] = int8(x.trait)
		o.SetMineCount(x.mines)
		o.SetDetonating(x.detonates)
		o.SetMineType(x.kind)
		same(t, "decay", c.MinefieldDecay(o), x.want)
		same(t, "may detonate", c.CanDetonate(o), x.trait == engine.TraitSpaceDemolition)
	}
	same(t, "radius", MinefieldRadius(o), 173)
	c.Place = Hit{First: NearMapObjects, Object: 1}
	same(t, "object", c.Object(), o)
	c.Place.Object = None
	same(t, "no object", c.Object(), nil)
}

func TestShown(t *testing.T) {
	c, at := crowd(t)
	c.SelectPlace(c.Nearest(at, NearAll), true)
	same(t, "several", c.SeveralThings(), true)
	for kinds, want := range map[uint16]uint16{NearAll: NearPlanets, NearFleets | NearMapObjects: NearFleets, NearMapObjects: NearMapObjects, 0: 0} {
		c.Place.First, c.Place.Kinds = NearWaypoints, kinds
		same(t, "shown", c.Shown(), want)
	}
	c.Place.First = NearFleets
	same(t, "shown", c.Shown(), NearFleets)
}

func TestYearlyOutput(t *testing.T) {
	c, _ := crowd(t)
	home := c.Game.PlanetByID(c.Me().HomePlanetID)
	same(t, "own planet", c.YearlyOutput(home), c.Game.MineralOutput(home, engine.NoRobots, nil, false))
	p := *home
	p.Owner, p.MineralConcentration = 1, [3]uint8{100, 50, 0}
	same(t, "foreign planet", c.YearlyOutput(&p), [3]int32{})
	p.Owner, p.Flags = None, 0
	same(t, "nobody mines", c.YearlyOutput(&p), [3]int32{})
	// one design with robots
	d := &c.Game.ShipDesigns[0][0]
	d.Slots, d.SlotCount = [engine.DesignSlots]engine.DesignSlot{{Category: engine.PartsRobots, Item: 0, Count: 2}}, 1
	for _, f := range c.Game.Fleets[:2] {
		f.ShipCount = [16]uint16{10}
		f.Waypoints[0].SetTask(engine.TaskRemoteMining)
	}
	rate := c.Game.FleetMiningRate(c.Game.Fleets[0])
	if rate <= 0 {
		t.Fatal("no robots")
	}
	same(t, "two fleets mine", c.YearlyOutput(&p), [3]int32{2 * rate, 2 * (rate / 2), 0})
}
