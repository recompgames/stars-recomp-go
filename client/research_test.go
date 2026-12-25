package client

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func TestResearchYears(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	r := c.OpenResearch()
	me := c.Me()
	me.TechLevels, me.TechProgress = gamedata.TechLevels{}, [engine.TechFields]uint32{}
	r.Field = engine.TechEnergy
	costs := c.Game.Data.Rules.ResearchLevelCosts
	base := costs[1]
	costs[1] = 100
	defer func() { costs[1] = base }()
	me.Attrs[engine.RaceAttrResearchCosts+engine.TechEnergy] = 0 // expensive
	r.Budget = 100
	if cost, ok := r.Needed(); cost != 175 || !ok {
		t.Errorf("an expensive field costs %d", cost)
	}
	if text := r.TimeLeft(); !strings.HasPrefix(text, "2 year") || !strings.Contains(text, "s") {
		t.Errorf("175 with 100 a year takes %q", text)
	}
	me.TechProgress[engine.TechEnergy] = 100
	if text := r.TimeLeft(); !strings.HasPrefix(text, "1 year") || strings.Contains(text, "s") {
		t.Errorf("75 with 100 a year takes %q", text)
	}
	c.Game.Header.Flags80 |= engine.GameSlowTech
	if cost, _ := r.Needed(); cost != 150 {
		t.Errorf("with slow advances %d are needed", cost)
	}
	me.TechProgress[engine.TechEnergy] = 1000
	if cost, _ := r.Needed(); cost != 0 {
		t.Errorf("more is spent than needed, and %d are needed", cost)
	}
	me.TechProgress[engine.TechEnergy], r.Budget = 0, 0
	same(t, "without a budget", r.TimeLeft(), c.text(826))
	me.TechLevels[engine.TechEnergy] = 26
	same(t, "at the highest level", r.TimeLeft(), c.text(825))

	for _, k := range []struct {
		budget, cost uint32
		general      bool
		want         int32
	}{{100, 175, false, 2}, {100, 175, true, 4}, {101, 50, true, 1}, {0, 5, true, 0}, {0, 0, false, 1}, {100, 200, false, 2}, {1, 5, true, 5}} {
		if got := ResearchYears(k.budget, k.cost, k.general); got != k.want {
			t.Errorf("%d with %d a year: %d years, not %d", k.cost, k.budget, got, k.want)
		}
	}
}

func TestResearchOrder(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	r := c.OpenResearch()
	check(t, r.Accept())
	if len(c.Log()) != 0 {
		t.Error("nothing was changed, but there is an order")
	}
	r.SetPercent(110)
	same(t, "percent", r.Percent, 100)
	if r.Budget != r.Income || r.Income == 0 {
		t.Errorf("all resources are %d, research gets %d", r.Income, r.Budget)
	}
	home := c.Game.PlanetByID(c.Me().HomePlanetID)
	home.Queue = []engine.ProdItem{planetItem(engine.ProdFactory, 5)} // of which some can be paid
	r.SetPercent(-4)
	same(t, "percent", r.Percent, 0)
	if least := r.Budget; least >= r.Income {
		t.Errorf("without a share research gets %d of %d", least, r.Income)
	}
	home.Queue = nil
	r.SetPercent(20)
	r.Field, r.Next = engine.TechBiotechnology, NextLowestField
	check(t, r.Accept())
	if o := newest(c); o.Kind != files.OrderResearch || !slices.Equal(o.Data, []byte{20, NextLowestField<<4 | engine.TechBiotechnology}) {
		t.Errorf("logged %v", o)
	}
	again := reopened(t, c, "turn_1").OpenResearch()
	if again.Percent != 20 || again.Field != r.Field || again.Next != r.Next || again.Budget != r.Budget {
		t.Errorf("the turn opens with %+v", again)
	}
	r.Field = 9
	if r.Accept() == nil {
		t.Error("there is no field 9")
	}
}

// What the dialog foretells is what the original spent, as the turn of the next year says.
func TestBudgetIsSpent(t *testing.T) {
	folder := filepath.Join(decomp(t), "tests", "golden", "people")
	right := 0
	for year := range 20 {
		for player := 1; player <= 2; player++ {
			c := openGolden(t, fmt.Sprintf("people/year_%d", year), player)
			orders, _, err := files.ReadOrders(read(t, filepath.Join(folder, fmt.Sprintf("year_%d/GOLD.X%d", year, player))),
				files.Want{Kind: files.KindOrders, Player: int(c.Player), GameID: c.Game.Header.GameID, Turn: c.Game.Header.Turn, Tag: c.tag()}, c.tables)
			check(t, err)
			for _, o := range orders.Log {
				_ = c.carryOut(o) // some are for things that only the host knows
			}
			budget := c.OpenResearch().Budget
			spent := openGolden(t, fmt.Sprintf("people/year_%d", year+1), player).Me().ResearchLastYear
			if budget == spent {
				right++
			}
		}
	}
	if right < 20 { // in the other years ships were scrapped, or a planet had an event
		t.Errorf("only %d of 40 budgets are right", right)
	}
}

func TestComingItems(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	r, me := c.OpenResearch(), c.Me()
	me.TechLevels = gamedata.TechLevels{3, 3, 3, 3, 3, 3}
	r.Field = engine.TechPropulsion
	now := me.ResearchFields
	items := r.Coming(1000)
	for n, i := range items {
		missing := int(c.Record(i.Category, i.Item).Tech[r.Field]) - 3
		if i.Levels != min(missing, 9) || n > 0 && i.Levels < items[n-1].Levels {
			t.Errorf("item %d is %+v, %d levels away", n, i, missing)
		}
	}
	if got := r.Coming(2); !slices.Equal(got, items[:2]) || me.ResearchFields != now {
		t.Errorf("the first two are %v", got)
	}
	axis := func(i ComingItem) bool { return i.Category == engine.PartsTerraforming && i.Item >= 8 }
	me.TraitBits &^= 1 << engine.LesserTotalTerraforming
	one := slices.ContainsFunc(r.Coming(1000), axis)
	me.TraitBits |= 1 << engine.LesserTotalTerraforming
	if total := slices.ContainsFunc(r.Coming(1000), axis); !one || total {
		t.Errorf("terraforming of one axis: %v, with total terraforming %v", one, total)
	}
}

func TestCostToReach(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	me := c.Me()
	me.TechLevels, me.TechProgress = gamedata.TechLevels{1, 2, 3, 4, 5, 6}, [engine.TechFields]uint32{0, 7}
	levels := me.TechLevels
	if cost, ok := c.CostToReach(gamedata.TechLevels{1, 1}); cost != 0 || !ok {
		t.Error("what the player has costs", cost)
	}
	first := c.Game.ResearchLevelCost(1, 3, c.Player)
	me.TechLevels[1]++
	second := c.Game.ResearchLevelCost(1, 4, c.Player)
	me.TechLevels = levels
	if cost, ok := c.CostToReach(gamedata.TechLevels{0, 4}); cost != first+second-7 || !ok || me.TechLevels != levels {
		t.Errorf("two levels cost %d, not %d", cost, first+second-7)
	}
	me.TechProgress[1] = first + second + 1
	if cost, _ := c.CostToReach(gamedata.TechLevels{0, 4}); cost != 0 {
		t.Errorf("paid already, but it costs %d", cost)
	}
	if _, ok := c.CostToReach(gamedata.TechLevels{27}); ok {
		t.Error("there is no level 27")
	}
}

func TestBrowser(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	b := c.OpenBrowser()
	type item struct {
		category uint16
		item     uint8
	}
	now := func() item { return item{b.Category, b.Item} }
	same(t, "first", now(), item{engine.PartsArmor, 0})

	// forwards through everything and back again
	seen := []item{now()}
	for b.Step(true); now() != seen[0] && len(seen) < 1000; b.Step(true) {
		if b.Empty || b.notFound() || slices.Contains(seen, now()) {
			t.Fatalf("after %d items: %v, empty %v", len(seen), now(), b.Empty)
		}
		seen = append(seen, now())
	}
	count := 0
	for category, parts := range c.Game.Data.Parts {
		_ = category
		count += len(parts)
	}
	count += len(c.Game.Data.Hulls.Ships) + len(c.Game.Data.Hulls.Starbases)
	missing := 0
	for bit := range 12 {
		missing += int(^c.Me().SpecialParts >> bit & 1)
	}
	same(t, "items", len(seen), count-missing)
	for n := len(seen) - 1; n >= 0; n-- {
		if b.Step(false); now() != seen[n] {
			t.Fatalf("back at %v, not %v", now(), seen[n])
		}
	}

	// one kind
	b.ChooseKind(3)
	kind := c.Game.Data.Rules.BrowserCategories[2]
	same(t, "first of the kind", now(), item{kind, 0})
	b.Step(true)
	same(t, "second of the kind", now(), item{kind, 1})
	b.Step(false)
	b.Step(false)
	if b.Category != kind || b.Item == 0 || b.Empty {
		t.Errorf("before the first of the kind: %v", now())
	}
	b.Step(true)
	same(t, "round the end", now(), item{kind, 0})

	// what the player can use
	b.OnlyUsable = true
	c.Me().TechLevels = gamedata.TechLevels{}
	b.ChooseKind(0)
	for range 50 {
		if b.Step(true); b.Empty || b.usable() != engine.UsableNow {
			t.Fatal("not usable:", now())
		}
	}
	c.Me().TraitBits = 0
	line := slices.Index(c.Game.Data.Rules.BrowserCategories, engine.PartsRobots) + 1
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitClaimAdjuster
	for _, p := range c.PartsFor(engine.PartsRobots, false) {
		t.Fatal("a robot without technology:", p)
	}
	b.ChooseKind(line)
	if !b.Empty {
		t.Error("no robot is usable, but there is", now())
	}
	for _, forward := range []bool{true, false} {
		b.Item, b.Empty = 0, false
		if b.Step(forward); !b.Empty {
			t.Error("no robot is usable, but there is", now())
		}
	}
	for n := range c.Game.Data.Parts {
		c.Game.Data.Parts[n] = nil
	}
	c.Game.Data.Hulls = gamedata.Hulls{}
	for kind := range 2 {
		b.Kind, b.Item, b.Empty = kind, 0, false
		if b.Step(true); !b.Empty {
			t.Error("nothing exists, but there is", now())
		}
	}

	other := openGolden(t, "turn_1", 1)
	b.Continue(other)
	b.OnlyUsable = false
	if b.ChooseKind(1); b.Empty {
		t.Error("nothing in the other game")
	}
}
