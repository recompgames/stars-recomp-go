package client

import (
	"fmt"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func flat(e Explanation) string {
	var b strings.Builder
	for _, lines := range [][][]Span{e.Lines, e.Flow} {
		for _, line := range lines {
			for _, s := range line {
				b.WriteString(s.Text)
			}
			b.WriteString("|")
		}
	}
	return b.String()
}

func expectText(t *testing.T, e Explanation, parts ...string) {
	t.Helper()
	text := flat(e)
	for _, part := range parts {
		without, not := strings.CutPrefix(part, "-")
		if strings.Contains(text, without) == not {
			t.Errorf("%q: %q", part, text)
		}
	}
}

func TestExplainMineral(t *testing.T) {
	c := openGolden(t, richYear, 1)
	home := c.Me().HomePlanetID
	p := c.Game.PlanetByID(home)
	p.MineralConcentration[1], p.SurfaceCargo[1] = 12, 345
	mined := c.Game.MineralOutput(p, engine.NoRobots, nil, false)[1]
	if got := c.ExplainMineral(home, 1); got.Concentration != 12 || got.OnSurface != 345 || got.Mined <= 0 || got.Mined < mined || !got.HomeWorld {
		t.Error(got)
	}
	p.InfoLevel = seesEnvironment
	if got, want := c.ExplainMineral(home, 1), (MineralInfo{-1, 12, -1, true}); got != want {
		t.Error(got)
	}
	p.InfoLevel = 1
	unknown := MineralInfo{-1, -1, -1, false}
	if got := c.ExplainMineral(home, 1); got != unknown {
		t.Error(got)
	}
	for _, test := range []struct {
		info MineralInfo
		want string
	}{
		{unknown, c.text(590)}, {MineralInfo{Concentration: 45}, "45"}, {MineralInfo{Concentration: 45, HomeWorld: true}, "45" + c.text(1295)},
		{MineralInfo{Concentration: 12, HomeWorld: true}, "12" + c.text(1296)},
	} {
		if got := c.ConcentrationText(test.info); got != test.want {
			t.Errorf("%v is %q, want %q", test.info, got, test.want)
		}
	}
}

func TestExplainEnvironment(t *testing.T) {
	c := openGolden(t, richYear, 1)
	me, home := c.Me(), c.Me().HomePlanetID
	p := c.Game.PlanetByID(home)
	immune := "are immune to"
	expectText(t, c.ExplainEnvironment(home, 0), "Gravity currently is "+EnvironmentText(0, int16(int8(p.EnvCurrent[0]))), immune) // this race
	me.EnvLow[0], me.EnvCenter[0], me.EnvHigh[0] = 40, 50, 60
	p.EnvOriginal[0] = 30
	for value, parts := range map[uint8][]string{
		30: {"-" + immune, "is between " + EnvironmentText(0, 40) + " and " + EnvironmentText(0, 60)},
		50: {"-Terraform"},
		45: {},
		70: {},
	} {
		p.EnvCurrent[0] = value
		p.EnvOriginal[0] = value
		e := c.ExplainEnvironment(home, 0)
		expectText(t, e, parts...)
		if (e.Flow == nil) != (value == 50) {
			t.Error("a value of", value, "has", e.Flow)
		}
		want := map[uint8]int{30: 10, 70: 10, 45: 5}[value]
		if want == 0 {
			continue
		}
		id := 356
		if value == 45 {
			id = 357
		}
		expectText(t, e, c.text(id, want))
		low, high, ok := c.Game.TerraformLimits(p, 0, true)
		if !ok || low[0] == high[0] {
			t.Fatal("the player has no terraforming")
		}
		for _, limit := range []*int16{&low[0], &high[0]} {
			if *limit == -1 {
				*limit = int16(value)
			}
		}
		expectText(t, e, "to|modify the Gravity on "+c.PlanetName(home), EnvironmentText(0, low[0])+" to "+EnvironmentText(0, high[0]), c.text(355))
	}
	p.EnvCurrent[0], p.EnvOriginal[0] = 45, 45
	expectText(t, c.ExplainEnvironment(home, 1), "-"+c.text(596)) // only gravity can be changed
	p.InfoLevel = 1
	expectText(t, c.ExplainEnvironment(home, 0), "Gravity currently is Unknown.")
	expectText(t, c.ExplainEnvironment(None, 1), "Temperature currently is Unknown.")

	for _, test := range [][5]int16{
		{10, 50, -1, -1, -1}, {40, 50, 20, 40, -1}, {40, 50, 30, 45, 45}, {40, 50, 30, 60, 50}, {60, 50, 60, 70, -1}, {60, 50, 55, 70, 55}, {60, 50, 45, 70, 50},
	} {
		if got := bestReachable(test[0], test[1], test[2], test[3]); got != test[4] {
			t.Errorf("%v: %d", test, got)
		}
	}
}

func TestExplainColonists(t *testing.T) {
	c := openGolden(t, richYear, 1)
	me, home := c.Me(), c.Me().HomePlanetID
	p, name := c.Game.PlanetByID(home), c.PlanetName(home)
	explain := func(parts ...string) {
		t.Helper()
		expectText(t, c.ExplainColonists(home), parts...)
	}
	p.SurfaceCargo[engine.CargoColonists] = 100
	growth := c.Game.PopulationChange(p)
	explain("Your population on "+name+" is 10000.", c.text(525, growth, growth+100))
	p.SurfaceCargo[engine.CargoColonists] = 0
	explain("is 0.", c.text(526))
	p.SurfaceCargo[engine.CargoColonists] = uint32(c.Game.PlanetCapacity(home, 0))
	explain("-" + c.text(526))
	for axis := range 3 {
		me.EnvLow[axis], me.EnvCenter[axis], me.EnvHigh[axis] = 40, 50, 60
		p.EnvCurrent[axis] = 10
	}
	value := engine.PlanetValue(p, me)
	explain(name+c.text(579)+fmt.Sprintf("%d.%d%%", -value/10, -value%10), c.text(580))
	p.Owner = None
	explain(name+c.text(578), c.text(581), "-"+c.text(580))
	p.Owner, p.PopulationEstimate = 1, 25|2<<12
	explain(c.text(575)+name+c.text(576)+"10000.", c.text(480, 15))
	p.PopulationEstimate = 25
	for axis := range 3 {
		p.EnvCurrent[axis] = 50
	}
	explain(c.text(479), c.text(573)+name+c.text(572), c.text(571)+fmt.Sprint(c.Game.PlanetCapacity(home, 0))+"00")
	p.InfoLevel = 1
	explain(c.text(577), "-"+c.text(479))
	for id := range c.Game.Positions {
		if c.Game.PlanetByID(uint16(id)) == nil {
			expectText(t, c.ExplainColonists(uint16(id)), c.PlanetName(uint16(id))+c.text(578))
			break
		}
	}
}

func TestExplainWork(t *testing.T) {
	c := openGolden(t, richYear, 1)
	me, home := c.Me(), c.Me().HomePlanetID
	p := c.Game.PlanetByID(home)
	mines := c.ExplainInstallations(home, false)
	expectText(t, mines, fmt.Sprintf("%d Mines", p.Mines()), c.PlanetName(home), fmt.Sprintf("%d Mines", c.Game.FullMines(p, 0)))
	expectText(t, c.ExplainInstallations(home, true), fmt.Sprintf("%d Factories", p.Factories()))
	p.SetMines(1)
	expectText(t, c.ExplainInstallations(home, false), "1 Mine")
	if mines.Title != "Mine Info" {
		t.Error(mines.Title)
	}
	p.Installations2 &^= engine.PlanetLeftoverResearchOnly
	me.ResearchPercent = 25
	kept, all := c.KeptResources(p)
	if kept >= all {
		t.Fatal(kept, all)
	}
	expectText(t, c.ExplainResources(home), c.PlanetName(home)+c.text(233)+fmt.Sprint(all), fmt.Sprint(all-kept)+c.text(235), c.text(236)+fmt.Sprint(kept), "-"+c.text(238))
	me.Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	expectText(t, c.ExplainResources(home), c.text(238))
	expectText(t, c.ExplainInstallations(home, true), c.text(1244))
	expectText(t, c.ExplainInstallations(home, false), c.text(1245))
	me.ResearchPercent = 0
	expectText(t, c.ExplainResources(home), c.text(noneText)+c.text(235), "-"+c.text(236))

	if e := ExplainText("a\r\nb"); flat(e) != "a|b|" || e.Width == 0 {
		t.Error(e)
	}
	e := c.ExplainFixedOrders()
	if len(e.Lines) != 12 || e.Title != c.text(609) || !e.Lines[5][0].Bold || e.Lines[5][1].Text != c.text(563) {
		t.Error(e)
	}
}

func TestDesignName(t *testing.T) {
	c := openGolden(t, richYear, 1)
	name := func(player uint16, slot int, name string) {
		d := &c.Game.ShipDesigns[player][slot]
		*d = engine.ShipDesign{}
		copy(d.Name[:], name)
		if name == "" {
			d.Flags = engine.DesignFree
		}
	}
	for player := range uint16(2) {
		for slot := range 16 {
			name(player, slot, "Rock")
		}
		name(player, 0, "Gull")
		name(player, 1, "")
	}
	for _, test := range []struct {
		player uint16
		slot   int
		want   string
	}{{0, 2, "Rock"}, {1, 0, "Gull"}, {1, 1, ""}, {1, 2, "Rock (I)"}, {1, 5, "Rock (IV)"}, {1, 11, "Rock (X)"}, {1, 15, "Rock (XIV)"}} {
		if got := c.DesignName(test.player, test.slot); got != test.want {
			t.Errorf("design %d of %d is %q, want %q", test.slot, test.player, got, test.want)
		}
	}
	f := &engine.Fleet{}
	f.ShipCount[2], f.Damage[2] = 10, 50|100<<engine.FleetDamageShift
	if got := DamageText(f, 2); got != "5@20%" {
		t.Error(got)
	}
	f.Damage[2] = 1 | 1<<engine.FleetDamageShift
	if got := DamageText(f, 2); got != "1@1%" {
		t.Error(got)
	}
}
