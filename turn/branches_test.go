package turn

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// The branches that the vectors and the golden games do not reach. Each value comes from the function of the
// decompilation that is named with it.

func expectSent(t *testing.T, y *year, want ...sentMessage) {
	t.Helper()
	if got := sent(y); !slices.Equal(got, want) {
		t.Errorf("messages %v, want %v", got, want)
	}
	y.messages = nil
}

// deliver_starbase, deliver_scanner, deliver_installations, deliver_terraforming
func TestDeliveries(t *testing.T) {
	y := smallYear(2)
	y.Data.Hulls.Ships[0].Hold = 77
	p := &y.Planets[0]
	y.StarbaseDesigns[0][0].DockCapacity = engine.DockAny
	y.StarbaseDesigns[0][0].Version = engine.CurrentRecordVersion
	if !y.deliver(p, engine.ProdClassShip, engine.StarbaseDesignBase, 1) || !p.HasStarbase() {
		t.Error("no starbase")
	}
	expectSent(t, y, sentMessage{ID: 207, Values: [7]uint16{0, 16, 77}})

	p.SetScanner(engine.PlanetNoScanner)
	if !y.deliver(p, engine.ProdClassPlanet, engine.ProdScannerFirst+3, 1) || p.Scanner() != 3 {
		t.Errorf("scanner %d, want 3", p.Scanner())
	}
	expectSent(t, y, sentMessage{ID: 124, Values: [7]uint16{0, engine.PartsPlanetary, 3}})

	p.SetMines(4000)
	if y.deliver(p, engine.ProdClassPlanet, engine.ProdMine, 5) || p.Mines() != 4000 {
		t.Errorf("%d mines", p.Mines())
	}
	if !y.deliver(p, engine.ProdClassPlanet, engine.ProdTerraform, 2) || p.EnvCurrent != p.EnvOriginal {
		t.Error("terraforming for a race that lives everywhere")
	}
	expectSent(t, y)

	y, _ = oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	p = &y.Planets[0]
	p.Owner = 0
	p.SetScanner(engine.PlanetNoScanner)
	y.deliver(p, engine.ProdClassPlanet, engine.ProdScannerBest, 1)
	if p.Scanner() != 0 { // the first one is all that a race without technology knows
		t.Errorf("best scanner %d", p.Scanner())
	}
}

// rebuild_planet
func TestGenesisDevice(t *testing.T) {
	for _, trait := range []int8{engine.TraitJackOfAllTrades, engine.TraitAlternateReality} {
		y := smallYear(2)
		p := &y.Planets[1]
		y.Players[1].Attrs[engine.RaceAttrPrimaryTrait] = trait
		p.SetMines(10)
		p.SetFactories(20)
		p.SetDefenses(30)
		p.SetScanner(2)
		p.SurfaceCargo = [4]uint32{1, 2, 3, 400}
		r := y.Random
		var environment, minerals [3]uint8
		for k := range 3 {
			environment[k] = uint8(r.Below(50)) + uint8(r.Below(50)) + 1
			minerals[k] = uint8(r.Below(40)) + uint8(r.Below(40)) + 25
		}
		if !y.deliver(p, engine.ProdClassPlanet, engine.ProdGenesisDevice, 1) {
			t.Error("nothing came of it")
		}
		if p.EnvOriginal != environment || p.EnvCurrent != environment || p.MineralConcentration != minerals || p.SurfaceCargo != [4]uint32{0, 0, 0, 400} || y.Random != r {
			t.Errorf("%+v, want environment %v and minerals %v", p, environment, minerals)
		}
		want := [4]uint16{0, 0, 0, engine.PlanetNoScanner}
		if trait == engine.TraitAlternateReality {
			want = [4]uint16{10, 20, 30, 2}
		}
		if got := [4]uint16{p.Mines(), p.Factories(), p.Defenses(), uint16(p.Scanner())}; got != want {
			t.Errorf("trait %d: installations %v, want %v", trait, got, want)
		}
		expectSent(t, y, sentMessage{Player: 0, ID: 283, Subject: 1, Values: [7]uint16{1}}, sentMessage{Player: 1, ID: 283, Subject: 1, Values: [7]uint16{1}})
	}
}

// find_fleet_with_room, join_fleet
func TestNoRoomForFleets(t *testing.T) {
	y := smallYear(2)
	p := &y.Planets[0]
	p.Flags |= engine.PlanetHasStarbase
	y.Players[0].AddFleets(engine.MaxFleetsPerPlayer)
	full := addFleet(y.Game, 0, 0, 0x7ffc)
	away := addFleet(y.Game, 0, 1, 1)
	other := addFleet(y.Game, 1, 0, 1)
	for _, f := range y.Fleets {
		f.X, f.Y = 1100, 1100
		f.Waypoints = []engine.Waypoint{{X: 1100, Y: 1100}}
	}
	away.Waypoints[0].X = 1200
	if y.deliver(p, engine.ProdClassShip, 0, 3) || other.ShipCount[0] != 1 || full.ShipCount[0] != 0x7ffc {
		t.Error("3 ships have found a fleet")
	}
	expectSent(t, y, sentMessage{ID: 186, Values: [7]uint16{0, 3, 0}})
	if !y.deliver(p, engine.ProdClassShip, 0, 1) || full.ShipCount[0] != 0x7ffd || y.ShipDesigns[0][0].TotalBuilt != 1 || y.ShipDesigns[0][0].TotalRemaining != 1 {
		t.Errorf("%d ships in the fleet", full.ShipCount[0])
	}
	expectSent(t, y, sentMessage{ID: 313, Subject: full.ID | aboutTheFleet, Values: [7]uint16{0, 1, 0, full.ID}})
	// without the full fleet the search ends at the fleets of the next player
	full.ShipCount[0] = 0x7ffe
	if f := y.fleetWithRoom(p, 0, 1); f != nil {
		t.Errorf("fleet %d has room", f.ID)
	}
	y.Fleets = nil
	if f := y.fleetWithRoom(p, 0, 1); f != nil {
		t.Errorf("fleet %d has room", f.ID)
	}
}

// spread_damage; the damage of design 0 is a word of 1/500 << 7 | percent of the ships
func TestDamageOfJoinedFleets(t *testing.T) {
	for _, c := range []struct {
		ships, before uint16
		joining       int16
		want          uint16
	}{
		{10, 100<<7 | 50, 10, 100<<7 | 25},
		{1, 100<<7 | 100, 2, 100<<7 | 33},
		{1, 1<<7 | 1, 200, 1},
		{0, 100<<7 | 50, 10, 0},
		{10, 50, 10, 0},
		{3, 167<<7 | 100, 1, 142<<7 | 75}, // of a strength of 7: 1169/10*3/50*5/3*100/7
	} {
		y := smallYear(2)
		if c.ships == 3 {
			y.ShipDesigns[0][0].Strength = 7
		}
		f := addFleet(y.Game, 0, 0, c.ships)
		f.Damage[0] = c.before
		if y.spreadDamage(f, 0, c.joining); f.Damage[0] != c.want {
			t.Errorf("%d ships and %d: %#x, want %#x", c.ships, c.joining, f.Damage[0], c.want)
		}
	}
}

// deliver_ships: a fleet that is routed but has an engine that takes it nowhere
func TestRouteWithoutFuel(t *testing.T) {
	y, _ := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	y.Planets = append(y.Planets, engine.Planet{ID: 1, Owner: engine.None})
	y.Positions = append(y.Positions, engine.Point{X: 3000, Y: 3000})
	y.Header.PlanetCount = 2
	y.Fleets = nil
	p := &y.Planets[0]
	p.Owner, p.Flags, p.RouteTarget = 0, engine.PlanetHasStarbase, 2
	y.ShipDesigns[0][0].Version = engine.CurrentRecordVersion
	y.ShipDesigns[0][0].Slots[0].Count = 0 // no engine
	for _, count := range []int16{1, 2} {
		if !y.deliver(p, engine.ProdClassShip, 0, count) {
			t.Fatal("no ships")
		}
	}
	first, second := y.Fleets[0].ID, y.Fleets[1].ID
	expectSent(t, y, sentMessage{ID: 51, Subject: first | aboutTheFleet, Values: [7]uint16{0, 0, 1}},
		sentMessage{ID: 52, Subject: second | aboutTheFleet, Values: [7]uint16{0, 2, 0, 1}})
}

// deliver_packet
func TestPacketsFromPlanets(t *testing.T) {
	y := smallYear(2)
	p := &y.Planets[0]
	if y.deliver(p, engine.ProdClassPlanet, engine.ProdPacketMixed, 1) {
		t.Error("a packet without a driver")
	}
	expectSent(t, y, sentMessage{ID: 209})

	for _, c := range []struct {
		trait   int8
		warp    uint16 // that was ordered; the driver is made for 7
		item    uint16
		mineral int16
		wantTo  int16
		over    uint16
	}{
		{engine.TraitPacketPhysics, 7, engine.ProdPacketMixed, 50, 7, 0},
		{engine.TraitJackOfAllTrades, 10, engine.ProdAutoPackets, 80, 10, 3},
		{engine.TraitJackOfAllTrades, 11, engine.ProdPacketMixed, 80, 7, 0},
		{engine.TraitInterstellarTraveler, 8, engine.ProdPacketMixed, 80, 8, 2},
		{engine.TraitInterstellarTraveler, 10, engine.ProdPacketMixed, 80, 10, 3},
	} {
		y := smallYear(2)
		p := &y.Planets[0]
		giveDriver(y, p, 7)
		y.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = c.trait
		p.DriverTarget = 2 | (c.warp-engine.TargetWarpBase)<<engine.TargetWarpShift
		if !y.deliver(p, engine.ProdClassPlanet, c.item, 2) || len(y.MapObjects) != 1 {
			t.Fatalf("%+v: no packet", c)
		}
		m := y.MapObjects[0]
		if over := *m.PacketSize() >> engine.PacketOverWarpShift; m.Mineral(0) != c.mineral || packetWarp(m) != c.wantTo || over != c.over {
			t.Errorf("%+v: %d kT at warp %d, %d over", c, m.Mineral(0), packetWarp(m), over)
		}
		expectSent(t, y, sentMessage{ID: 211, Values: [7]uint16{0, 1}})
		m.SetMineral(1, 32760) // too much for a word with the next ones
		y.deliver(p, engine.ProdClassPlanet, c.item, 2)
		if m.Mineral(0) != 2*c.mineral || m.Mineral(1) != 0x7ff8 {
			t.Errorf("%+v: combined to %d and %d kT", c, m.Mineral(0), m.Mineral(1))
		}
		expectSent(t, y, sentMessage{ID: 212, Values: [7]uint16{0, 1}})
	}

	giveDriver(y, p, 7)
	p.DriverTarget = 2
	y.MapObjects = make([]*engine.MapObject, engine.MaxMapObjects)
	for n := range y.MapObjects {
		y.MapObjects[n] = &engine.MapObject{IDKind: 0xffff}
	}
	if !y.deliver(p, engine.ProdClassPlanet, engine.ProdPacketMixed, 1) || len(y.MapObjects) != engine.MaxMapObjects {
		t.Error("a packet too many")
	}
	expectSent(t, y, sentMessage{ID: 297})
}

// check_entry, automatic_limit, produce_on_planet
func TestQueueEntries(t *testing.T) {
	y := smallYear(2)
	p := &y.Planets[0]
	check := func(item, quantity uint16, ok bool, left uint16, messages ...uint16) {
		t.Helper()
		p.Queue = []engine.ProdItem{engine.PackProdItem(item, quantity, engine.ProdClassPlanet)}
		if got := y.checkEntry(p, 0); got != ok || p.Queue[0].Quantity() != left {
			t.Errorf("item %d: %t with %d left, want %t with %d", item, got, p.Queue[0].Quantity(), ok, left)
		}
		var want []sentMessage
		for _, id := range messages {
			want = append(want, sentMessage{ID: id})
		}
		expectSent(t, y, want...)
	}
	p.SetScanner(engine.PlanetNoScanner)
	check(engine.ProdScannerFirst, 1, true, 1)
	p.SetScanner(3)
	check(engine.ProdScannerFirst, 1, false, 1, 185)
	check(engine.ProdTerraform, 1, false, 1, 303)
	p.SetFactories(4000)
	check(engine.ProdFactory, 1, false, 1, 298)
	y.Players[0].Attrs[engine.RaceAttrMinesOperated] = 10
	room := uint16(max(y.MaxMines(p, 0, true), y.FullMines(p, 0)))
	if room == 0 || room > 1000 {
		t.Fatalf("room for %d mines", room)
	}
	check(engine.ProdMine, room+1, true, room, 298)

	if builds, limit := y.automaticLimit(p, engine.ProdAutoPackets); builds != engine.ProdPacketMixed || limit != 0 {
		t.Errorf("packets without a driver: %d of %d", limit, builds)
	}
	giveDriver(y, p, 7)
	p.DriverTarget = 2
	if builds, limit := y.automaticLimit(p, engine.ProdAutoPackets); builds != engine.ProdPacketMixed || limit != 1000 {
		t.Errorf("packets: %d of %d", limit, builds)
	}

	p.SurfaceCargo = [4]uint32{7, 8, 9, 0} // nobody to work: not even the queue is looked at
	p.SetScanner(3)
	p.Queue = []engine.ProdItem{engine.PackProdItem(engine.ProdScannerFirst, 1, engine.ProdClassPlanet)}
	y.produce(p)
	if len(p.Queue) != 1 || p.SurfaceCargo != [4]uint32{7, 8, 9, 0} || y.Players[0].ResearchLastYear != 0 {
		t.Errorf("a planet without resources: %+v", p)
	}
	expectSent(t, y)
}

// automatic_limit: the least terraforming is for planets where the race cannot live
func TestLeastTerraforming(t *testing.T) {
	y, _ := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	race, p := &y.Players[0], &y.Planets[0]
	race.EnvCenter, race.EnvLow, race.EnvHigh = [3]int8{50, 50, 50}, [3]int8{20, 20, 20}, [3]int8{80, 80, 80}
	race.GrowthRate, race.Attrs[engine.RaceAttrColonistsPerResource] = 15, 10
	race.TechLevels = [engine.TechFields]int8{10, 10, 10, 10, 10, 10}
	p.Owner = 0
	p.SurfaceCargo[engine.CargoColonists] = 100
	p.EnvOriginal, p.EnvCurrent = [3]uint8{45, 50, 50}, [3]uint8{45, 50, 50}
	if _, limit := y.automaticLimit(p, engine.ProdAutoMaxTerraform); limit != 5 {
		t.Errorf("%d steps, want all 5", limit)
	}
	if _, limit := y.automaticLimit(p, engine.ProdAutoMinTerraform); limit != 0 {
		t.Errorf("%d steps for a planet that is good enough", limit)
	}
	p.EnvOriginal, p.EnvCurrent = [3]uint8{15, 50, 50}, [3]uint8{15, 50, 50}
	if _, limit := y.automaticLimit(p, engine.ProdAutoMinTerraform); limit == 0 {
		t.Error("no steps for a planet that kills")
	}
}

// work_on_production_entry, and work_on_queue of the forecast
func TestAutomaticEntries(t *testing.T) {
	y := smallYear(2)
	race, p := &y.Players[0], &y.Planets[0]
	race.Attrs[engine.RaceAttrFactoryCost], race.Attrs[engine.RaceAttrFactoriesOperated] = 5, 10
	entry := engine.PackProdItem(engine.ProdAutoFactories, 2, engine.ProdClassPlanet)
	stock := payment{costResources: 100}
	if y.MaxFactories(p, 0, true) < 2 {
		t.Fatal("no room for factories")
	}
	if work := y.payForEntry(p, entry, &stock, false, new(engine.ProdItem)); work.result != autoNoMinerals || work.built != 0 || work.entry != entry || stock[costResources] != 100 {
		t.Errorf("factories without germanium: %+v, stock %v", work, stock)
	}

	p.SetFactories(4000)
	p.Queue = []engine.ProdItem{entry}
	for _, c := range [][2]int16{{0, 0}, {3, 6}} { // the first year, and the last then
		first, last := c[0], int16(0)
		if !y.forecastYear(p, 0, 7, &stock, new(engine.ProdItem), &first, &last) || first != c[0] || last != c[1] {
			t.Errorf("from year %d to %d, want %v", first, last, c)
		}
	}
}

// choose_battle_sides, count_ships, create_tokens: fleets that are gone do not count
func TestEmptyFleetsDoNotFight(t *testing.T) {
	g := smallGame()
	addFleet(g, 0, 0, 5)
	addFleet(g, 0, 1, 7, 9).Flags |= engine.FleetEmpty
	addFleet(g, 1, 0, 3).Flags |= engine.FleetEmpty
	b := &battles{g: g}
	s := b.chooseSides(g.Fleets)
	if s.present != 1 || g.Fleets[1].Flags&engine.FleetFights != 0 || g.Fleets[0].Flags&engine.FleetFights == 0 {
		t.Errorf("players %b are there", s.present)
	}
	g.Fleets[1].Flags |= engine.FleetFights
	f := &fight{battles: b, battleSides: s}
	if ships, designs := f.countShips(); ships != 5 || designs != 1 {
		t.Errorf("%d ships of %d designs, want 5 of 1", ships, designs)
	}
	s.count = 1
	if f.createTokens(); len(f.tokens) != 1 || f.tokens[0].ShipCount != 5 {
		t.Errorf("tokens %+v", f.tokens)
	}
}

// limit_tokens: who does not fight takes no place, and a full battle takes no more fleets
func TestFullBattle(t *testing.T) {
	g := smallGame()
	addFleet(g, 1, 100, 1)
	for n := range uint16(256) {
		addFleet(g, 0, n, 1).Flags |= engine.FleetFights
	}
	(&battles{g: g}).limitTokens(&battleSides{ring: g.Fleets, present: 1, fighting: 1, count: 1})
	if f := g.Fleets[0]; f.Flags != 0 || f.LastMove != 0 {
		t.Errorf("the onlooker has flags %#x", f.Flags)
	}
	for n, f := range g.Fleets[1:] {
		if fights := f.Flags&engine.FleetFights != 0; fights != (n < 255) || fights == (f.LastMove&stateLeftOut != 0) {
			t.Errorf("fleet %d: fights %t", n, fights)
		}
	}
}

// hit_ships, torpedo_effort, rate_exchange, battle_speed, ships_left
func TestBattleNumbers(t *testing.T) {
	var losses uint16
	b := blow{damage: -1, torpedoes: noLimit} // rounds to nothing, which counts as 1/500
	if left, part, percent := b.throughShips(1, 0, 1000, &losses); left != 1 || part != 1 || percent != 100 || losses != 0 {
		t.Errorf("%d ships left, %d/500 of %d percent", left, part, percent)
	}

	torpedo := &battery{t: &engine.BattleToken{}, weapon: &gamedata.Part{Kind: 40}}
	if effort := torpedo.torpedoEffort(&engine.BattleToken{Jamming: 100}, 0, 100); effort != 0 {
		t.Errorf("a target that is never hit takes %d", effort)
	}
	if effort := torpedo.torpedoEffort(&engine.BattleToken{Jamming: 50}, 0, 100); effort != 500 { // 20 percent hit
		t.Errorf("a target that is hit by 20 percent takes %d", effort)
	}

	for tactic, want := range []int32{20, -10, 20, -47, -47, -10, 0} {
		if got := rateExchange(10, 20, uint8(tactic)); got != want {
			t.Errorf("tactic %d: %d, want %d", tactic, got, want)
		}
	}

	f := stack(1)
	f.g.ShipDesigns[0][0].Slots[0].Count = 0
	random := f.g.Random
	if speed := f.battleSpeed(&f.tokens[0], f.g.Fleets[0], false); speed != 0 || f.tokens[0].Mass != 0 || f.g.Random != random {
		t.Errorf("speed %d without an engine", speed)
	}

	fleet := &engine.Fleet{Owner: 0}
	fleet.ShipCount[3] = 12
	if n := shipsLeft(fleet, lossEntry(0, 3)); n != 12 {
		t.Errorf("%d ships left, want 12", n)
	}
	if n := shipsLeft(fleet, lossEntry(15, 3)); n != 0 { // memory that nobody can know
		t.Errorf("%d ships of player 15 left", n)
	}
}

// damage_fleet, hit_minefield, lay_mines_order
func TestMinefieldLimits(t *testing.T) {
	y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	y.ShipDesigns[0][0].Slots[0].Count = 0 // no damage at all still marks the ships
	b := blast{fleet: f}
	if !y.damageByMines(&b) || b.damage != 0 || f.Damage[0] != 1<<engine.FleetDamageShift|100 {
		t.Errorf("damage %d, of the ships %#x", b.damage, f.Damage[0])
	}

	field := addField(y, 1, 0, 11, 1000)
	if y.shrinkMinefield(field, 0); field.MineCount() != 1 || *field.SeenByMask()&1 == 0 {
		t.Errorf("%d mines left, want 1", field.MineCount())
	}
	if y.shrinkMinefield(field, 0); len(y.MapObjects) != 0 {
		t.Error("the last mine is still there")
	}

	y.ShipDesigns[0][0].Slots[1] = engine.DesignSlot{Category: engine.PartsMineLayers, Count: 1}
	y.ShipDesigns[0][0].SlotCount = 2
	if y.MinesLaid(f, engine.AllMines) == 0 {
		t.Fatal("no mine layer")
	}
	f.Flags |= engine.FleetStayed
	f.Waypoints[0].SetTask(engine.TaskLayMines)
	y.MapObjects = make([]*engine.MapObject, engine.MaxMapObjects)
	for n := range y.MapObjects {
		y.MapObjects[n] = &engine.MapObject{IDKind: 0xffff}
	}
	y.messages = nil
	if y.layMines(f) || len(y.MapObjects) != engine.MaxMapObjects {
		t.Error("a field too many")
	}
	expectSent(t, y, sentMessage{ID: msgTooManyObjects, Subject: f.ID | aboutTheFleet, Values: [7]uint16{f.ID}})
}

// resolve_followers: a waypoint that has another target by now
func TestFollowerWithOtherTarget(t *testing.T) {
	y, f := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	f.Flags |= fleetFollows
	if y.resolveFollowers(); f.Flags&fleetFollows != 0 || len(f.Waypoints) != 1 {
		t.Errorf("still a follower: %+v", f)
	}
	expectSent(t, y)
}

// take_income with the option of slow progress
func TestSlowGeneralResearch(t *testing.T) {
	for _, c := range []struct {
		flags uint8
		want  uint32
	}{{0, 150}, {engine.GameSlowTech, 75}} {
		y := smallYear(2)
		y.Header.Flags80 = c.flags
		p := &y.Players[0]
		p.ResearchLastYear = 1000
		var spent [engine.TechFields]int32
		r := &research{year: y, p: p, now: 2, general: true, spent: &spent}
		if half := r.takeIncome(); half != 500 || spent != [engine.TechFields]int32{150, 150, 500, 150, 150, 150} || p.TechProgress[0] != c.want || p.TechProgress[2] != 0 {
			t.Errorf("options %d: %d for the field, spent %v, progress %v", c.flags, half, spent, p.TechProgress)
		}
	}
}

// apply_stargate_losses
func TestStargateLosses(t *testing.T) {
	jump := func(distance int16, ships ...uint16) (*year, *engine.Fleet, bool) {
		y := smallYear(2)
		y.Data.Parts[gamedata.PartOrbital] = []gamedata.Part{{Power: 100, Value: 100}}
		f := addFleet(y.Game, 0, 0, ships...)
		for n := range 3 {
			y.ShipDesigns[0][n].Mass = 500 // five times the limit: lost for certain
		}
		return y, f, y.jump(f, 0, 0, distance, 1)
	}
	about := func(f *engine.Fleet, id uint16, values ...uint16) sentMessage {
		m := sentMessage{ID: id, Subject: f.ID | aboutTheFleet, Values: [7]uint16{f.ID, engine.None, 1}}
		copy(m.Values[3:], values)
		return m
	}
	y, f, arrives := jump(501, 0, 0, 0, 1)
	if arrives || f.Flags&engine.FleetEmpty != 0 {
		t.Error("the fleet did not stay")
	}
	expectSent(t, y, about(f, msgGateTooFar))

	y, f, arrives = jump(50, 1)
	if arrives || f.Flags&engine.FleetEmpty == 0 {
		t.Error("the fleet is not lost")
	}
	expectSent(t, y, about(f, msgNeverArrived))

	y, f, arrives = jump(50, 1, 0, 0, 10) // the design that is lost counts twice
	if arrives || f.Flags&engine.FleetEmpty == 0 {
		t.Error("the fleet with one other design is not lost")
	}
	expectSent(t, y, about(f, msgNeverArrived))

	y, f, arrives = jump(50, 1, 0, 0, 10, 10)
	if !arrives || f.ShipCount[0] != 0 || f.ShipCount[3] != 10 || f.ShipCount[4] != 10 {
		t.Errorf("arrives %t with ships %v", arrives, f.ShipCount)
	}
	expectSent(t, y, about(f, msgGateFewLost, 1, 0))

	y, f, arrives = jump(50, 30000, 30000, 30000, 1, 1, 1, 1)
	if !arrives {
		t.Error("the four small designs are lost, too")
	}
	expectSent(t, y, about(f, msgGateUnbelievableLoss, 90000&0xffff, 1))
}

// teach_technology: a race that knows everything
func TestNothingToTeach(t *testing.T) {
	y := smallYear(2)
	f := addFleet(y.Game, 0, 0, 1)
	for field := range y.Players[0].TechLevels {
		y.Players[0].TechLevels[field] = engine.TechLevelMax
	}
	y.teachTechnology(f, traderPrice)
	if p := y.Players[0]; p.TechProgress != [engine.TechFields]uint32{} {
		t.Errorf("progress %v", p.TechProgress)
	}
	expectSent(t, y, sentMessage{ID: 265, Subject: aboutNothing, Values: [7]uint16{y.FleetNameCode(f), 1}})
}

func TestTooManyOrders(t *testing.T) {
	y := smallYear(2)
	if r, err := Generate(y.Game, y.tables, make([]*files.Orders, 3), Options{}); r != nil || err != errPlayers {
		t.Errorf("orders of 3 players in a game of 2: %v", err)
	}
}

// show_objects, show_what_minefields_see, check_object_target
func TestTraderAndMinesInSight(t *testing.T) {
	y := smallYear(2)
	trader := y.CreateMapObject(0, engine.KindTrader)
	trader.X, trader.Y = 1150, 1100
	v := &viewer{year: y, player: 0, bit: 1}
	f := addFleet(y.Game, 0, 0, 1)
	w := engine.Waypoint{Flags: engine.WaypointMapObject, TargetID: trader.IDKind}
	for _, c := range []struct {
		reach    int16
		messages []sentMessage
		target   uint16
	}{
		{49, []sentMessage{{ID: 272, Subject: f.ID | aboutTheFleet, Values: [7]uint16{f.ID}}}, engine.WaypointSpace},
		{50, nil, engine.WaypointMapObject},
	} {
		v.newSight(engine.Point{X: 1100, Y: 1100}, c.reach, 0).showObjects()
		if seen := *trader.TraderMotion()&engine.TraderSeen != 0; seen != (c.messages == nil) {
			t.Errorf("reach %d: seen %t", c.reach, seen)
		}
		to := w
		y.checkObjectTarget(0, f, &to, 1)
		if to.TargetKind() != c.target {
			t.Errorf("reach %d: waypoint %+v", c.reach, to)
		}
		expectSent(t, y, c.messages...)
	}

	y.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitSpaceDemolition
	field := y.CreateMapObject(0, engine.KindMinefield)
	field.X, field.Y = 1200, 1200
	field.SetMineCount(100)
	inside, outside := addFleet(y.Game, 1, 0, 1), addFleet(y.Game, 1, 1, 1)
	inside.X, outside.X = 1210, 1211
	v.markWhatTraitShows()
	if inside.Flags&goesIntoFile == 0 || outside.Flags&goesIntoFile != 0 {
		t.Errorf("seen: %#x, %#x", inside.Flags, outside.Flags)
	}
}

// mark_comment_authors, write_player_messages
func TestCommentsInTurnFiles(t *testing.T) {
	folder, _, tables := golden(t)
	start, err := readYear(filepath.Join(folder, "turn_1"), tables)
	if err != nil {
		t.Fatal(err)
	}
	g, x, err := files.ReadHost(start.host, start.universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	x.Forget()
	toAll, toFirst, toSecond := files.NewComment(0, 0, 0, "to all"), files.NewComment(1, 1, 0, "to one"), files.NewComment(0, 2, 0, "to two")
	r, err := Generate(g, tables, []*files.Orders{{Comments: []files.Comment{toAll, toSecond}}, {Comments: []files.Comment{toFirst}}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for player, want := range [][]files.Comment{{toFirst}, {toAll, toSecond}} {
		got, x, err := files.ReadTurn(r.Turns[player], g, nil, tables)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.EqualFunc(x.Comments, want, func(a, b files.Comment) bool { return a.From == b.From && a.To == b.To && slices.Equal(a.Text, b.Text) }) {
			t.Errorf("player %d reads %v, want %v", player, x.Comments, want)
		}
		if name := got.Players[1-player].PluralName; name != g.Players[1-player].PluralName {
			t.Errorf("player %d knows the author as %q", player, name)
		}
	}
}
