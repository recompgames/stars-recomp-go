package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// The rules here are easily "repaired" by mistake. The expected values follow from the C of the decompilation.

// resolve_followers makes eight passes; each one serves the last of a chain, as the leaders stand behind.
func TestLongChainOfFollowers(t *testing.T) {
	y, leader := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	leader.Waypoints = append(leader.Waypoints, to(1030, 1000, 6))
	const chain = 9
	for n := uint16(1); n <= chain; n++ {
		f := y.CreateFleet(0, engine.None)
		f.ShipCount[0] = 1
		f.Waypoints[0] = engine.Waypoint{X: 1000, Y: 1000, TargetID: (n + 1) % (chain + 1), Flags: engine.WaypointFleet}
	}
	y.markFollowers()
	y.resolveFollowers()
	if len(y.Fleets[2].Waypoints) != 2 || len(y.Fleets[1].Waypoints) != 1 {
		t.Errorf("%d waypoints for the eighth, %d for the ninth", len(y.Fleets[2].Waypoints), len(y.Fleets[1].Waypoints))
	}
}

func TestPreyTooFarAwayIsChased(t *testing.T) {
	y, f := patrolYear(t, 600)
	y.patrol(0, f)
	if y.Fleets[1].Flags&fleetIsChased == 0 || len(f.Waypoints) != 1 {
		t.Errorf("flags %#x, waypoints %+v", y.Fleets[1].Flags, f.Waypoints)
	}
}

// A cloak of 75 percent: a draw of 75 finds the fleet, one of 74 does not.
func TestCloakInMinefield(t *testing.T) {
	const cloak = 75
	for draw, seen := range map[uint16]bool{cloak: true, cloak - 1: false} {
		y := smallYear(2)
		y.Players[0].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitSpaceDemolition
		y.Players[1].Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitSuperStealth
		y.ShipDesigns[1][0].Mass = 10
		addField(y, 0, engine.MineStandard, 100, 1200)
		f := addFleet(y.Game, 1, 0, 1)
		if got := y.FleetCloakPercent(f); got != cloak {
			t.Fatalf("cloak %d", got)
		}
		for try := y.Random; try.Below(100) != draw; try = y.Random {
			y.Random.A++
		}
		(&viewer{year: y, player: 0, bit: 1}).markWhatTraitShows()
		if f.Flags&goesIntoFile != 0 != seen {
			t.Errorf("draw %d: seen %t", draw, !seen)
		}
	}
}

func TestFleetLooksIntoPlanet(t *testing.T) {
	thief := engine.Scanners{CloakLeft: 100, StealsFromPlanets: true}
	for _, c := range []struct {
		name    string
		unrated bool
		rating  engine.Scanners
		orbit   uint16
		looks   bool
	}{
		{"first year", true, engine.Scanners{}, 1, true},
		{"no thief", false, engine.Scanners{CloakLeft: 100}, 1, false},
		{"thief", false, thief, 1, true},
		{"thief in space", false, thief, engine.None, false},
	} {
		y := smallYear(2)
		y.unrated = c.unrated
		y.ShipDesigns[0][0].Rating = c.rating.Pack()
		f := addFleet(y.Game, 0, 0, 1)
		f.PlanetID = c.orbit
		(&viewer{year: y, player: 0, bit: 1}).markWhatFleetsSee()
		if looks := y.Planets[1].InfoLevel == levelWithCargo; looks != c.looks {
			t.Errorf("%s: looks into the planet: %t", c.name, looks)
		}
	}
}

// move_tokens begins at 30000: what is heavier never has its turn. A token that disengages shows its turn by leaving.
func TestHeavyTokensDoNotMove(t *testing.T) {
	const evenLuck = 7
	for mass, moves := range map[uint16]bool{0: false, 1: true, 29999: true, 30000: true, 30001: false, 65535: false} {
		f := &fight{tokens: []engine.BattleToken{{Mass: mass, Speed: 8, TacticAndRole: tacticDisengage,
			Flags: tokenAlive | evenLuck<<tokenLuckShift | 3<<tokenStepsShift}}}
		if f.moveTokens(); isAlive(&f.tokens[0]) == moves {
			t.Errorf("mass %d: moves %t", mass, !moves)
		}
	}
}

func TestEmptyQueueGivesNoResearch(t *testing.T) {
	for _, c := range []struct {
		queue    []engine.ProdItem
		research bool
	}{{nil, true}, {[]engine.ProdItem{}, false}} {
		y := smallYear(2)
		y.Header.Flags80 = engine.GameNoRandomEvents
		y.Players[0].ResearchPercent = 100
		y.Planets[0].Queue = c.queue
		y.runPlanetProduction()
		if got := y.Players[0].ResearchLastYear; got != 0 != c.research {
			t.Errorf("queue %#v: %d for research", c.queue, got)
		}
	}
}

// The empty colony of player 1 "died" when the one before it in the table got smaller, else its people "left".
func TestEmptyColonyAfterAnother(t *testing.T) {
	for _, c := range []struct {
		environment uint8
		message     uint16
	}{{1, msgColonistsDied}, {50, msgColonistsLeft}} {
		y := smallYear(2)
		p := &y.Players[0]
		p.EnvCenter, p.EnvLow, p.EnvHigh, p.GrowthRate = [3]int8{50, 50, 50}, [3]int8{40, 40, 40}, [3]int8{60, 60, 60}, 15
		y.Planets[0].EnvCurrent = [3]uint8{c.environment, c.environment, c.environment}
		y.Planets[0].SurfaceCargo[engine.CargoColonists] = 100
		y.Planets[1].SurfaceCargo[engine.CargoColonists] = 0
		y.changePopulations()
		if n := len(y.messages); n == 0 || y.messages[n-1].Player != 1 || y.messages[n-1].ID != c.message {
			t.Errorf("environment %d: %+v, want message %d", c.environment, y.messages, c.message)
		}
	}
}

// Behind a trader that has turned back only one that changes its course moves.
func TestTraderBehindOneThatTurnedBack(t *testing.T) {
	for _, changes := range []bool{false, true} {
		y := smallYear(20)
		m := y.CreateMapObject(0, engine.KindTrader)
		m.X, m.Y = 1500, 1500
		*m.TraderTargetX(), *m.TraderTargetY(), *m.TraderMotion() = 1100, 1500, 7
		for try := y.Random; try.Below(25) == 0 != changes; try = y.Random {
			y.Random.A++
		}
		w := &objectMoves{year: y, turnedBack: true}
		if gone := w.moveTrader(m); gone || (m.X != 1500 || m.Y != 1500) != changes {
			t.Errorf("course changes %t: at (%d, %d)", changes, m.X, m.Y)
		}
	}
}

// The try that uses the last draw up fails, whatever it finds.
func TestLastTryForTraderPart(t *testing.T) {
	for tries, want := range map[int]bool{0: false, 1: false, 2: true} {
		y := smallYear(2)
		p := &y.Players[0]
		p.SpecialParts = 1
		for try := y.Random; try.Below(engine.LootShips+1) == 0; try = y.Random {
			y.Random.A++
		}
		if part, found := y.unknownTraderPart(p, 1, tries); found != want || part&1 != 0 != (tries == 0) {
			t.Errorf("%d tries: part %#x, found %t", tries, part, found)
		}
	}
}

func TestBestScannerOfDeveloped(t *testing.T) {
	y, _ := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	p := &y.Planets[0]
	p.Owner = 0
	y.Players[0].TechLevels = [engine.TechFields]int8{26, 26, 26, 26, 26, 26}
	best := y.BestPlanetScanner(0)
	if y.deliver(p, engine.ProdClassPlanet, engine.ProdScannerBest, 1); best == 0 || p.Scanner() != best {
		t.Errorf("scanner %d, want %d", p.Scanner(), best)
	}
}

// A colony that neither grows nor shrinks needs no terraforming.
func TestLeastTerraformingOfStableColony(t *testing.T) {
	y, _ := oneFleet(t, 1, 1, engine.TraitJackOfAllTrades)
	race, p := &y.Players[0], &y.Planets[0]
	race.EnvCenter, race.EnvLow, race.EnvHigh = [3]int8{50, 50, 50}, [3]int8{20, 20, 20}, [3]int8{80, 80, 80}
	race.TechLevels = [engine.TechFields]int8{10, 10, 10, 10, 10, 10} // and a growth rate of 0
	p.Owner = 0
	p.SurfaceCargo[engine.CargoColonists] = 100
	p.EnvOriginal, p.EnvCurrent = [3]uint8{45, 50, 50}, [3]uint8{45, 50, 50}
	if change := y.PopulationChange(p); change != 0 {
		t.Fatalf("the colony changes by %d", change)
	}
	if _, limit := y.automaticLimit(p, engine.ProdAutoMinTerraform); limit != 0 {
		t.Errorf("%d steps", limit)
	}
}

func TestResearchPercentStays(t *testing.T) {
	g, tables := orderGame()
	_, r := play(g, tables, false, files.ResearchOrder{Percent: 37, Fields: engine.TechFields})
	if len(r) != 1 || g.Players[0].ResearchPercent != 37 || g.Players[0].ResearchFields != 0 {
		t.Errorf("%v: %d percent, fields %#x", r, g.Players[0].ResearchPercent, g.Players[0].ResearchFields)
	}
}
