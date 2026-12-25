package ai

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func planetItem(item, quantity uint16) engine.ProdItem {
	return engine.PackProdItem(item, quantity, engine.ProdClassPlanet)
}
func shipItem(item, quantity uint16) engine.ProdItem {
	return engine.PackProdItem(item, quantity, engine.ProdClassShip)
}

func TestGoalByte(t *testing.T) {
	c := rich(t, 0)
	c.player().TechLevels = [engine.TechFields]int8{}
	n := slices.IndexFunc(c.goals("kind_1"), func(goal gamedataGoal) bool { return goal.Field == engine.TechPropulsion && goal.Level == 2 })
	if n < 0 { // the byte 0x42
		t.Fatal("no goal of level 2 in propulsion")
	}
	if got := c.chooseResearch(c.goals("kind_1")[n:n+1], 20); got != 0 || c.player().ResearchNow() != engine.TechPropulsion || c.player().ResearchPercent != 20 {
		t.Errorf("goal %d, field %d, %d percent", got, c.player().ResearchNow(), c.player().ResearchPercent)
	}
}

func TestChooseResearch(t *testing.T) {
	c := world(0)
	p := c.player()
	goals := []gamedataGoal{{Field: 1, Level: 3}, {Field: 4, Level: 5}}
	p.TechLevels = [engine.TechFields]int8{9, 2, 9, 9, 1, 9}
	if n := c.chooseResearch(goals, 10); n != 0 || p.ResearchFields != 4<<4|1 {
		t.Errorf("one level before a goal: goal %d, fields %#x", n, p.ResearchFields)
	}
	p.TechLevels[1] = 3
	if n := c.chooseResearch(goals, 10); n != 1 || p.ResearchFields != 4<<4|4 {
		t.Errorf("second goal: goal %d, fields %#x", n, p.ResearchFields)
	}
	p.TechLevels[4] = 5
	if n := c.chooseResearch(goals, 10); n != noGoal || p.ResearchNow() != 1 {
		t.Errorf("no goal: goal %d, field %d, want the lowest", n, p.ResearchNow())
	}
	p.TechLevels = [engine.TechFields]int8{24, 24, 24, 24, 24, 24}
	if c.chooseResearch(goals, 10); p.ResearchPercent != 0 || len(c.orders) != 5 { // the last time two
		t.Errorf("%d percent, %d orders", p.ResearchPercent, len(c.orders))
	}
	if !c.hasTech(24, 0, -128, 24, 0, 0) || c.hasTech(0, 25, 0, 0, 0, 0) {
		t.Error("hasTech")
	}
}

func TestQueueProduction(t *testing.T) {
	c := rich(t, 2)
	p := &c.Planets[0]
	p.Queue = []engine.ProdItem{planetItem(engine.ProdFactory, 1000), planetItem(engine.ProdScannerBest, 1), shipItem(3, 5)}
	c.selectPlanet(0)
	c.openQueue()
	room := uint16(c.FullFactories(p, 0)) - p.Factories()
	if c.queue[0].Quantity() != room || c.howMany(engine.ProdFactory) != 0 {
		t.Errorf("%d factories queued, %d left, want %d and 0", c.queue[0].Quantity(), c.howMany(engine.ProdFactory), room)
	}
	if c.queue[2] != planetItem(engine.ProdAlchemy, 0) {
		t.Errorf("ships without a design became %#x", c.queue[2])
	}
	c.closeQueue(false)
	if len(c.orders) != 0 {
		t.Error("a dropped edit gave an order")
	}
	c.queueOnPlanet(engine.ProdMine, 5, queueFront)
	c.queueOnPlanet(engine.ProdDefense, 2000, queueEnd)
	defenses := uint16(c.FullDefenses(p, 0))
	if n := len(p.Queue); n != 5 || p.Queue[0] != planetItem(engine.ProdMine, 5) || p.Queue[4] != planetItem(engine.ProdDefense, defenses) {
		t.Errorf("queue %x", p.Queue)
	}
	if len(c.orders) != 1 {
		t.Errorf("%d orders for one queue, want 1", len(c.orders))
	}
	c.queueOnPlanet(engine.ProdMine, 7, queueAlone)
	if !slices.Equal(p.Queue, []engine.ProdItem{planetItem(engine.ProdMine, 7)}) {
		t.Errorf("queue %x, want only 7 mines", p.Queue)
	}
	c.queueShips(9, 1) // there is no such design
	if len(p.Queue) != 1 {
		t.Errorf("queue %x", p.Queue)
	}
	p.Queue = slices.Repeat(p.Queue, 201)
	c.selectedKind = 0
	c.selectPlanet(0)
	if c.queueOnPlanet(engine.ProdMine, 1, queueFront); len(p.Queue) != 201 {
		t.Error("a full queue took one more")
	}
}

func TestDefensesToQueue(t *testing.T) {
	c := world(0)
	for _, test := range []struct {
		have              budget
		room              int16
		defenses, alchemy int16
	}{
		{budget{1000, 1000, 1000, 100}, 50, 4, 0},
		{budget{1000, 1000, 1000, 300}, 50, 10, 0}, // a sixth less
		{budget{1000, 1000, 1000, 300}, 3, 3, 0},   // no more than there is room for
		{budget{10, 1000, 1000, 1000}, 100, 6, 20}, // minerals for 2; 700 resources pay for 4 more
		{budget{25, 1000, 1000, 300}, 100, 5, 0},   // nothing is left for alchemy
	} {
		if defenses, alchemy := c.defensesToQueue(test.have, test.room); defenses != test.defenses || alchemy != test.alchemy {
			t.Errorf("%v: %d defenses, %d alchemy, want %d, %d", test.have, defenses, alchemy, test.defenses, test.alchemy)
		}
	}
	c.player().TraitBits = 1 << engine.LesserMineralAlchemy
	if defenses, alchemy := c.defensesToQueue(budget{10, 1000, 1000, 1000}, 100); defenses != 7 || alchemy != 25 {
		t.Errorf("with cheap alchemy %d defenses, %d alchemy, want 7, 25", defenses, alchemy)
	}
}

func TestMinesFirst(t *testing.T) {
	c := rich(t, 2)
	p := &c.Planets[0]
	p.SurfaceCargo = [4]uint32{0, 0, 0, 5000}
	p.MineralConcentration = [engine.Minerals]uint8{50, 50, 50}
	p.SetMines(1)
	p.Queue = []engine.ProdItem{planetItem(engine.ProdDefense, 1)}
	c.buildMinesFirst()
	if len(p.Queue) < 2 || p.Queue[1].Item() != engine.ProdDefense {
		t.Fatalf("queue %x", p.Queue)
	}
	if first := p.Queue[0]; first.Item() != engine.ProdMine || first.Quantity() < 2 {
		t.Errorf("in front is %#x, want mines", first)
	}
	orders := len(c.orders)
	c.buildMinesFirst() // mines in front: nothing more to do
	if len(p.Queue) != 2 || len(c.orders) != orders {
		t.Errorf("queue %x", p.Queue)
	}
	p.SetMines(4000)
	p.SurfaceCargo = [4]uint32{0, 0, 0, 5000}
	p.MineralConcentration = [engine.Minerals]uint8{1, 1, 1}
	c.player().Attrs[engine.RaceAttrMinesOperated] = 1
	p.Queue = p.Queue[1:]
	c.selectedKind = 0
	c.buildMinesFirst()
	if p.Queue[0] != planetItem(engine.ProdAutoAlchemy, 1) {
		t.Errorf("without room for mines there is %#x in front", p.Queue[0])
	}
}

func TestFirstStarbases(t *testing.T) {
	c := rich(t, 2)
	c.Planets[0].Flags &^= engine.PlanetHasStarbase
	c.queueFirstStarbases(2)
	if len(c.orders) != 0 {
		t.Error("a planet that is no hub gets a starbase")
	}
	c.hubs.add(0)
	c.queueFirstStarbases(2)
	c.queueFirstStarbases(2) // it is queued already
	if q := c.Planets[0].Queue; !slices.Equal(q, []engine.ProdItem{shipItem(engine.StarbaseDesignBase+2, 1)}) {
		t.Errorf("queue %x", q)
	}
	for _, concentration := range []uint8{16, 15} {
		c := rich(t, 4)
		c.Planets[0].Flags &^= engine.PlanetHasStarbase
		c.Planets[0].MineralConcentration = [engine.Minerals]uint8{50, concentration, 50}
		want := noDesign
		if want = c.newestFort(); concentration == 16 {
			want = c.newestStation()
		}
		if got := c.starbaseForPlanet(&c.Planets[0]); got != want {
			t.Errorf("concentration %d: design %d, want %d", concentration, got, want)
		}
	}
}

func TestStarbaseUpgrade(t *testing.T) {
	c := rich(t, 2)
	p := &c.Planets[0]
	upgrades := 0
	for range 1000 {
		switch next := c.nextByFamily(p, 0); next {
		case noDesign:
		case 4:
			upgrades++
		default:
			t.Fatalf("design 2 goes on to %d", next)
		}
	}
	if upgrades < 30 || upgrades > 90 { // 6 percent
		t.Errorf("%d upgrades in 1000 tries", upgrades)
	}
	p.StarbaseLow = 4
	if c.nextByFamily(p, 0) != noDesign {
		t.Error("the best one of the family is replaced")
	}
	for range 1000 {
		if next := c.nextByFamily(p, 5); next != noDesign && next != 9 {
			t.Fatalf("the same level of the other family is %d", next)
		}
	}
	c.starbaseStates = [16]uint8{1: designOutdated, 2: designOld, 3: designReady, 5: designOutdated, 8: designOutdated}
	for design, want := range map[uint16]int{1: 3, 5: 8, 8: 5} {
		if p.StarbaseLow = design; c.nextByState(p) != want {
			t.Errorf("design %d is not followed by %d", design, want)
		}
	}
}

func TestMineralPacket(t *testing.T) {
	c := rich(t, 2)
	p := &c.Planets[0]
	c.starbase(2).Slots[0] = engine.DesignSlot{Category: engine.PartsOrbital, Item: 11, Count: 1}
	warp, _ := c.MassDriverWarp(p)
	if warp < 10 {
		t.Fatalf("mass driver of warp %d", warp)
	}
	have := budget{4000, 5000, 4000, 100}
	c.Positions[5] = engine.Point{X: 1000, Y: 1060}
	c.selectPlanet(0)
	c.openQueue()
	if c.queueMineralPacket(p, budget{1000, 1000, 1000}) {
		t.Error("a poor planet throws packets")
	}
	tries := 1
	for ; !c.queueMineralPacket(p, have); tries++ {
		if tries > 100 {
			t.Fatal("no packet")
		}
	}
	if p.DriverTarget&engine.TargetPlanetMask != 6 || p.DriverTarget&engine.TargetWarpMask>>engine.TargetWarpShift != 13-4 {
		t.Errorf("target %#x, want planet 5 at warp 13", p.DriverTarget)
	}
	if !slices.Equal(c.queue, []engine.ProdItem{planetItem(engine.ProdPacketMixed, 30)}) {
		t.Errorf("queue %x", c.queue)
	}
	if c.queueMineralPacket(p, have) {
		t.Error("more packets while some are queued")
	}
	c.queue = nil
	c.queueSpareMinerals(budget{1250, 2700, 9000})
	if !slices.Equal(c.queue, []engine.ProdItem{planetItem(engine.ProdPacketBoranium, 1), planetItem(engine.ProdPacketGermanium, 25)}) {
		t.Errorf("spare minerals: queue %x", c.queue)
	}
	c.queue = nil
	c.queueSpareMinerals(budget{2000, 3000, 2000})
	if !slices.Equal(c.queue, []engine.ProdItem{planetItem(engine.ProdPacketMixed, 15)}) {
		t.Errorf("spare minerals: queue %x", c.queue)
	}
}

func TestPlanProduction(t *testing.T) {
	c := rich(t, 2)
	c.Header.UniverseSize = 0
	c.info[0].bombersAbove = true
	c.info[0].ownWorth = 1 // so that only terraforming is looked at
	c.planProduction(0)
	if q := c.Planets[0].Queue; len(q) != 1 || q[0].Item() != engine.ProdDefense {
		t.Errorf("under bombers: queue %x", q)
	}
	c = rich(t, 2)
	c.Header.Turn = 5
	c.info[0].bombersAbove = true
	c.Planets[0].SurfaceCargo[engine.CargoColonists] = 1000
	if c.planProduction(0); queueHas(c.Planets[0].Queue, engine.ProdClassPlanet, engine.ProdDefense, engine.ProdDefense) {
		t.Error("defenses in turn 5")
	}
	// A crowded planet gets 4 defenses, one with another environment terraforming.
	c = rich(t, 2)
	c.selectPlanet(0)
	c.openQueue()
	if !c.queueDefensesWhenCrowded(&c.Planets[0]) || c.queueDefensesWhenCrowded(&c.Planets[0]) || c.queue[0] != planetItem(engine.ProdDefense, 4) {
		t.Errorf("crowded: queue %x", c.queue)
	}
	c.closeQueue(false)
	race := c.player()
	race.EnvCenter, race.EnvLow, race.EnvHigh = [3]int8{50, 50, 50}, [3]int8{20, 20, 20}, [3]int8{80, 80, 80}
	c.Planets[0].EnvCurrent, c.Planets[0].EnvOriginal = [3]uint8{40, 50, 50}, [3]uint8{40, 50, 50}
	c.selectedKind = 0
	c.selectPlanet(0)
	steps := uint16(c.TerraformStepsLeft(&c.Planets[0], 0))
	c.openQueue()
	if steps == 0 || !c.queueTerraforming(&c.Planets[0]) || c.queue[0] != planetItem(engine.ProdTerraform, min(steps, 4)) {
		t.Errorf("%d steps: queue %x", steps, c.queue)
	}
}

func TestInstallations(t *testing.T) {
	c := rich(t, 4)
	p := &c.Planets[0]
	p.SetMines(10)
	p.SetFactories(10)
	have, factory, mine := c.budgetLeft(p), c.ItemCost(p, planetItem(engine.ProdFactory, 1), 0), c.ItemCost(p, planetItem(engine.ProdMine, 1), 0)
	factories := min(int32(c.factoriesMissing(p, 0)), have[2]/factory[2], have[resources]/factory[resources])
	mines := min(int32(c.minesMissing(p, 0)), (have[resources]-factories*factory[resources])/mine[resources])
	c.queueMinesAndFactories()
	var want []engine.ProdItem
	if mines > 0 {
		want = append(want, planetItem(engine.ProdMine, uint16(mines)))
	}
	if want = append(want, planetItem(engine.ProdFactory, uint16(factories))); factories == 0 || !slices.Equal(p.Queue, want) {
		t.Errorf("queue %x, want %x", p.Queue, want)
	}
	// Without germanium only mines are built, and with alchemy in front nothing.
	c = rich(t, 4)
	p = &c.Planets[0]
	p.SurfaceCargo[2] = 0
	p.SetMines(0)
	c.queueMinesAndFactories()
	if len(p.Queue) != 1 || p.Queue[0].Item() != engine.ProdMine {
		t.Errorf("without germanium: queue %x", p.Queue)
	}
	p.Queue = []engine.ProdItem{planetItem(engine.ProdAlchemy, 1)}
	c.selectedKind = 0
	if c.queueMinesAndFactories(); len(p.Queue) != 1 {
		t.Errorf("behind alchemy: queue %x", p.Queue)
	}
	// With all technology the rest becomes alchemy after turn 100.
	c = rich(t, 4)
	p = &c.Planets[0]
	c.player().TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	c.Header.Turn = 101
	c.selectPlanet(0)
	c.openQueue()
	if !c.queueInstallations(p) || c.queue[len(c.queue)-1].Item() != engine.ProdAlchemy {
		t.Errorf("with all technology: queue %x", c.queue)
	}
}

func TestSmallStarbasesGrow(t *testing.T) {
	c := rich(t, 5)
	p := &c.Planets[0]
	c.starbaseStates = [16]uint8{2: designMissing}
	p.StarbaseLow = 1
	p.SurfaceCargo[engine.CargoColonists] = 1000000 // far more than fit: always
	if got := c.nextByState(p); got != 3 {
		t.Errorf("design 1 grows to %d, want 3", got)
	}
	p.SurfaceCargo[engine.CargoColonists] = 1
	if got := c.nextByState(p); got != noDesign {
		t.Errorf("on an empty planet design 1 grows to %d", got)
	}
	grown := 0
	for p.StarbaseLow = 4; grown < 5; {
		if next := c.nextByState(p); next == 5 {
			grown++
		} else if next != noDesign {
			t.Fatalf("design 4 grows to %d", next)
		}
	}
	p.StarbaseLow = 6
	for range 100 {
		if c.nextByState(p) != noDesign {
			t.Fatal("the last one of a group grows")
		}
	}
	c.selectPlanet(0)
	c.openQueue()
	c.starbaseStates[6] = designOutdated
	if !c.queueStarbaseUpgrade(p, 0) || c.queueStarbaseUpgrade(p, 0) || !slices.Equal(c.queue, []engine.ProdItem{shipItem(engine.StarbaseDesignBase+9, 1)}) {
		t.Errorf("queue %x", c.queue)
	}
}

func TestResourcesForQueue(t *testing.T) {
	c := rich(t, 2)
	p := &c.Planets[0]
	all := int32(c.PlanetResources(p, 0))
	if got := c.resourcesForQueue(p); got != all-all*15/100 {
		t.Errorf("%d of %d", got, all)
	}
	c.cursor.Installations2 |= engine.PlanetLeftoverResearchOnly
	if got := c.resourcesForQueue(p); got != all {
		t.Errorf("only leftovers to research: %d of %d", got, all)
	}
}
