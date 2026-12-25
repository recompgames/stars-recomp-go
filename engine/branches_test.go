package engine

import (
	"math"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

// Cases that neither the vectors nor the golden games reach. The wanted values follow from the C function that each test names.

// The x87 rounds to the nearest number and halves to the even one; what is too large is infinite.
func TestF80Limits(t *testing.T) {
	one, two := F80FromInt32(1), F80FromInt32(2)
	inf, below2 := f80Inf(false), F80{Sig: math.MaxUint64} // below2: the number before 2
	largest, smallest := F80{Sig: math.MaxUint64, Exp: f80Max}, F80{Sig: topBit, Exp: f80Min}
	for name, c := range map[string][2]F80{
		"halfway between below2 and 2":    {below2.Add(F80{Sig: topBit, Exp: -64}), two},
		"2 - below2":                      {two.Sub(below2), {Sig: topBit, Exp: -63}},
		"largest * 2":                     {largest.Mul(two), inf},
		"-largest * 2":                    {largest.Neg().Mul(two), f80Inf(true)},
		"smallest / 4":                    {smallest.Neg().Div(F80FromInt32(4)), {Sign: true}},
		"infinity + 1":                    {inf.Add(one), inf},
		"1 - infinity":                    {one.Sub(inf), f80Inf(true)},
		"infinity * -2":                   {inf.Mul(two.Neg()), f80Inf(true)},
		"1 - (infinity - infinity)":       {one.Sub(inf.Sub(inf)), f80NaN},
		"infinity * 0 stays not a number": {inf.Mul(F80{}), f80NaN},
	} {
		if c[0] != c[1] {
			t.Errorf("%s = %+v, want %+v", name, c[0], c[1])
		}
	}
}

// The original stops with a run-time error there (crt_pow_34_0d84).
func TestPowOutsideItsDomain(t *testing.T) {
	panics := func(base, y F80) (did bool) {
		defer func() { did = recover() != nil }()
		Pow(base, y)
		return false
	}
	two := F80FromInt32(2)
	for _, c := range []struct {
		base, y F80
		want    bool
	}{{F80{}, two, true}, {two.Neg(), two, true}, {two, f80Inf(false), true}, {two, F80FromInt32(20000), true}, {two, two, false}} {
		if got := panics(c.base, c.y); got != c.want {
			t.Errorf("%+v to the power of %+v panics: %v, want %v", c.base, c.y, got, c.want)
		}
	}
}

// part_cost and apply_race_prices: a claim adjuster pays half the resources for terraforming, not less minerals.
func TestTerraformingPrice(t *testing.T) {
	g := &Game{Data: gameData(t)}
	g.Players[0].Attrs[RaceAttrPrimaryTrait] = TraitClaimAdjuster
	g.Players[1].Attrs[RaceAttrPrimaryTrait] = TraitWarMonger
	plain, _ := g.PartCost(PartsTerraforming, 0, None, false)
	if plain[CostResources] == 0 {
		t.Fatal("terraforming has no price")
	}
	want := plain
	want[CostResources] /= 2
	if got, _ := g.PartCost(PartsTerraforming, 0, 0, false); got != want {
		t.Errorf("claim adjuster pays %v, want %v", got, want)
	}
	if got, _ := g.PartCost(PartsTerraforming, 0, 1, false); got != plain {
		t.Errorf("war monger pays %v, want %v", got, plain)
	}
	if got, _ := g.PartCost(PartsTerraforming, 255, 0, false); got != (Cost{}) {
		t.Errorf("a part that does not exist costs %v", got)
	}
}

// design_scanner_ranges with the scanners that steal, and one that no table has.
func TestScannersOfThieves(t *testing.T) {
	g := &Game{Data: gameData(t)}
	baron := g.DesignScannerRanges(design(g, 9, DesignSlot{PartsScanners, scannerRobberBaron, 1}), None)
	if !baron.StealsFromFleets || !baron.StealsFromPlanets || baron.Penetrating != 120 {
		t.Errorf("robber baron: %+v", baron)
	}
	if got := UnpackScanners(baron.Pack()); got != baron {
		t.Errorf("packed and unpacked: %+v, want %+v", got, baron)
	}
	unknown := &ShipDesign{Hull: 9, SlotCount: 1, Slots: [DesignSlots]DesignSlot{{PartsScanners, 200, 1}}}
	if got := g.DesignScannerRanges(unknown, None); got.Normal != -1 || got.Penetrating != 0 {
		t.Errorf("unknown scanner: %+v", got)
	}
}

// stargate_jump_loss: a gate lets 5 - load / limit quarters through, and nothing at five times its limit.
func TestStargateLimits(t *testing.T) {
	data := &gamedata.Data{}
	data.Parts[gamedata.PartOrbital] = []gamedata.Part{{Value: 100, Power: 250}, {Value: -1, Power: -1}}
	g := &Game{Data: data}
	for _, c := range []struct {
		from, to       uint16
		distance, mass int16
		loss           int16
		want           GateResult
	}{
		{0, 1, 250, 100, 0, GateArrives},
		{0, 1, 500, 100, 25, GateArrives}, // (1250 - 500) / 4 / 250 = 3/4 arrive
		{0, 1, 500, 200, 43, GateArrives}, // 3/4 of 3/4 arrive
		{0, 1, 1250, 100, 100, GateAllLost},
		{0, 1, 1251, 100, 0, GateTooFar},
		{1, 0, 1000, 500, 100, GateAllLost},
		{1, 0, 1000, 501, 0, GateTooHeavy},
		{1, 1, 8000, 30000, 0, GateArrives}, // "any" distance is 8000
		{1, 1, 30000, 100, 68, GateArrives},
	} {
		if loss, got := g.StargateLoss(c.from, c.to, c.distance, c.mass); loss != c.loss || got != c.want {
			t.Errorf("%+v: loss %d, result %d", c, loss, got)
		}
	}
}

func TestTooManyMines(t *testing.T) {
	g := &Game{Data: gameData(t)}
	f := &Fleet{}
	g.ShipDesigns[0][0] = ShipDesign{Hull: 9, SlotCount: 1, Slots: [DesignSlots]DesignSlot{{PartsMineLayers, 0, 1}}}
	rate := int32(g.Part(PartsMineLayers, 0).Value)
	f.ShipCount[0] = 3
	if got := g.MinesLaid(f, MineStandard); got != 30*rate || rate <= 0 {
		t.Errorf("three layers of %d lay %d mines", rate, got)
	}
	f.ShipCount[0], g.ShipDesigns[0][0].Slots[0].Count = 32767, 255
	if got := g.MinesLaid(f, MineStandard); got != 100000000 {
		t.Errorf("too many layers lay %d mines, want 100000000", got)
	}
}

func TestWorksWithoutOwner(t *testing.T) {
	g := &Game{}
	p := &Planet{Owner: None}
	p.SetMines(50)
	if got := g.OperatedMines(p); got != 0 {
		t.Errorf("%d mines work on a planet without an owner", got)
	}
	if got := g.BestTerraformAxis(p, true); got != 0 { // best_terraform_axis
		t.Errorf("axis %d on a planet without an owner", got)
	}
}

// The last part of a point: concentration 2 counts as 10, a point is 1250 and 1/256 of it is 4.
func TestLastPartOfAPoint(t *testing.T) {
	for _, c := range [][5]int32{{2, 1, 1, 1, 0}, {2, 2, 1, 2, 1}, {2, 1, 4, 1, 0}} {
		if concentration, fraction := UseUpMineral(uint8(c[0]), uint8(c[1]), c[2]); int32(concentration) != c[3] || int32(fraction) != c[4] {
			t.Errorf("%v: %d and %d/256", c, concentration, fraction)
		}
	}
}

// repair_player_race makes a race that is too good worse, one step after the other, until it is legal.
func TestRepairRaceSteps(t *testing.T) {
	data := gameData(t)
	good := func() *Player {
		p := plainRace()
		p.EnvCenter, p.EnvLow, p.EnvHigh = [3]int8{-1, -1, -1}, [3]int8{-1, -1, -1}, [3]int8{-1, -1, -1}
		p.GrowthRate = 20
		for field := range TechFields {
			p.Attrs[RaceAttrResearchCosts+field] = 2
		}
		return p
	}
	p := plainRace()
	p.GrowthRate, p.ResearchPercent = -3, 101
	if RepairRace(p, data) || p.GrowthRate != 1 || p.ResearchPercent != 15 {
		t.Errorf("growth %d, research %d percent, want 1 and 15", p.GrowthRate, p.ResearchPercent)
	}

	computer := good()
	computer.StatusFlags |= PlayerStatusComputer
	if RepairRace(computer, data) || computer.GrowthRate != 20 {
		t.Errorf("the race of a computer player was changed: growth %d", computer.GrowthRate)
	}

	// Legal numbers alone never cost so much that a growth of 1 percent is not enough (the points are then
	// 2580 or more), so the price of the primary trait goes up here.
	rules := *data
	rules.Rules.RacePointsPrimaryTraits = slices.Clone(data.Rules.RacePointsPrimaryTraits)
	data = &rules
	stops := map[string]bool{}
	for price := int16(0); price <= 32000; price += 100 {
		rules.Rules.RacePointsPrimaryTraits[TraitInnerStrength] = price
		p := good()
		if RaceValid(p, data) {
			continue
		}
		if !RepairRace(p, data) {
			t.Fatalf("price %d: the player is not told", price)
		}
		costs := p.Attrs[RaceAttrResearchCosts : RaceAttrResearchCosts+TechFields]
		zeros := 0
		for zeros < TechFields && costs[zeros] == 0 {
			zeros++
		}
		if slices.ContainsFunc(costs[zeros:], func(c int8) bool { return c != 2 }) {
			t.Fatalf("price %d: research costs %v", price, costs)
		}
		added := p.Attrs[RaceAttrColonistsPerResource] - good().Attrs[RaceAttrColonistsPerResource]
		// Without the last step the race is not legal; the steps before it are all taken.
		complete, undone := false, *p
		stop := "growth"
		switch {
		case added > 0:
			stop, complete = "resources", p.GrowthRate == 1 && zeros == TechFields
			undone.Attrs[RaceAttrColonistsPerResource]--
		case zeros > 0:
			stop, complete = "research", p.GrowthRate == 1
			undone.Attrs[RaceAttrResearchCosts+zeros-1] = 2
		default:
			complete = true
			undone.GrowthRate++
		}
		if !RaceValid(p, data) {
			stop, complete = "end", p.Attrs[RaceAttrColonistsPerResource] == 25
		}
		stops[stop] = true
		if !complete || RaceValid(&undone, data) {
			t.Errorf("price %d: growth %d, research %v, resources +%d", price, p.GrowthRate, costs, added)
		}
	}
	for _, stop := range []string{"growth", "research", "resources", "end"} {
		if !stops[stop] {
			t.Errorf("no race was repaired up to the step %q", stop)
		}
	}
}

// planet_capacity_percent: a race of alternate reality has no room where it has no starbase.
func TestNoCapacity(t *testing.T) {
	g, _ := routeGame(t)
	g.Players[0].Attrs[RaceAttrPrimaryTrait] = TraitAlternateReality
	g.Planets[1].SurfaceCargo[CargoColonists] = 1000
	if got := g.PlanetCapacityPercent(&g.Planets[1], 0); got != 0 {
		t.Errorf("%d percent, want 0", got)
	}
}

// leg_fuel_use and fuel_made_per_year: a transport makes 200 mg a year, and what a year needs beyond that counts for each year.
func TestFuelMadeOnTheWay(t *testing.T) {
	g, f := routeGame(t)
	g.Positions[1] = Point{1299, 1000}
	f.Waypoints = append(f.Waypoints, toPlanet(g, 1, 10)) // three years
	g.ShipDesigns[0][0].Hull, g.ShipDesigns[0][0].Mass = hullFuelTanker, 2000
	f.ShipCount[0] = 1
	whole, _ := g.FuelNeeded(f, 0, 10, DistanceOfLeg)
	year, _ := g.FuelNeeded(f, 0, 10, 100)
	if year <= 200 {
		t.Fatalf("a year takes %d mg, the test needs more than 200", year)
	}
	rest, _ := g.FuelNeeded(f, 0, 10, 99)
	want := min(max(whole, 2*year+rest), year+(year-200)*2)
	if got := g.RouteFuel(f, 1, 0); got != want || want == whole {
		t.Errorf("%d mg, want %d; %d without what the transport makes", got, want, whole)
	}
	if got := g.RouteFuel(f, 1, 1); got < whole { // QUIRK: player 1 has no transport in this slot
		t.Errorf("%d mg for player 1, want %d or more", got, whole)
	}
}

// check_jump: ships with jump gates start as if there were a stargate like the one at the end.
func TestJumpGates(t *testing.T) {
	g, f := routeGame(t)
	g.Planets[1].Flags |= PlanetHasStarbase
	g.StarbaseDesigns[0][0].Slots[0] = DesignSlot{PartsOrbital, 6, 1}
	from, to := g.Positions[0], g.Positions[1]
	if got := g.CheckJump(f, from, to); got != JumpNever {
		t.Errorf("without a gate at the start: %d, want %d", got, JumpNever)
	}
	d := &g.ShipDesigns[0][0]
	d.SlotCount, d.Slots[1] = 2, DesignSlot{PartsMechanical, itemJumpGate, 1}
	if got := g.CheckJump(f, from, to); got != JumpPossible {
		t.Errorf("with jump gates: %d, want %d", got, JumpPossible)
	}
}

// planet_scanner_range: the root of ten times the colonists; half of it inside planets from an ultra station on.
func TestScannerOfAlternateReality(t *testing.T) {
	g := &Game{}
	g.Players[0].Attrs[RaceAttrPrimaryTrait] = TraitAlternateReality
	p := &Planet{Flags: PlanetHasStarbase, SurfaceCargo: [4]uint32{CargoColonists: 1000}}
	for hull, want := range map[uint16][2]int16{34: {100, 0}, 35: {100, 50}, 36: {100, 50}} {
		g.StarbaseDesigns[0][0].Hull = hull
		if normal, penetrating := g.PlanetScannerRange(p); [2]int16{normal, penetrating} != want {
			t.Errorf("hull %d: %d, %d, want %v", hull, normal, penetrating, want)
		}
	}
}

// fleet_cloak_percent: 70 units for each kT of the first design, spread over everything; from 500000 kT on in floating point.
func TestCloakOfLargeFleets(t *testing.T) {
	g := &Game{}
	g.ShipDesigns[0][0] = ShipDesign{Mass: 100, SlotCount: 1, Slots: [DesignSlots]DesignSlot{{PartsShields, shieldShadow, 1}}}
	g.ShipDesigns[0][1] = ShipDesign{Mass: 100}
	for _, c := range []struct {
		cloaked, plain uint16
		cargo          uint32
		want           uint16
	}{
		{10, 0, 0, 35}, {10, 10, 0, 17}, {10, 0, 1000, 17},
		{30000, 0, 0, 35}, {30000, 30000, 0, 17}, {30000, 0, 3000000, 17},
		{0, 10, 0, 0},
		{1, 0, math.MaxUint32 - 199, 0}, // -200 kT of cargo: below nothing
	} {
		f := &Fleet{Cargo: [4]uint32{c.cargo}}
		f.ShipCount[0], f.ShipCount[1] = c.cloaked, c.plain
		if got := g.FleetCloakPercent(f); got != c.want {
			t.Errorf("%+v: %d percent", c, got)
		}
	}
}

func TestInvariantOfPackets(t *testing.T) {
	g := &Game{MapObjects: []*MapObject{{IDKind: MapObjectID(KindPacket, 0, 0), Data: [5]uint16{0, 1, 2, 3}}}}
	if err := g.CheckInvariants(); err != nil {
		t.Error(err)
	}
	g.MapObjects[0].Data[2] = 0xffff
	if g.CheckInvariants() == nil {
		t.Error("a packet with -1 of a mineral passes")
	}
}

func TestTextsWithEndMark(t *testing.T) {
	if got, want := PasswordHash([]byte("abc\x00xyz")), PasswordHash([]byte("abc")); got != want {
		t.Errorf("%d, want %d: the text ends at the 0", got, want)
	}
	var text Text32
	for n := range text {
		text[n] = 'x'
	}
	if got := text.String(); len(got) != 32 {
		t.Errorf("a text without end mark has %d bytes, want 32", len(got))
	}
}
