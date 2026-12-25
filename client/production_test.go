package client

import (
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/turn"
)

func planetItem(item, quantity uint16) engine.ProdItem {
	return engine.PackProdItem(item, quantity, engine.ProdClassPlanet)
}

// homeQueue opens the queue of the home world of the tutorial with some entries in it.
func homeQueue(t *testing.T, entries ...engine.ProdItem) (*Client, *Production) {
	t.Helper()
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	c.Game.PlanetByID(c.ID).Queue = entries
	return c, c.EditProduction(c.ID)
}

// queue writes what is in the edited queue as item, quantity.
func (p *Production) queue() (list [][2]uint16) {
	for _, e := range p.Planet.Queue {
		list = append(list, [2]uint16{e.Item(), e.Quantity()})
	}
	return list
}

func sameQueue(t *testing.T, what string, p *Production, line int, want ...[2]uint16) {
	t.Helper()
	if got := p.queue(); !slices.Equal(got, want) || p.Line != line {
		t.Errorf("%s: %v with line %d, not %v with line %d", what, got, p.Line, want, line)
	}
}

func (p *Production) left(item uint16) uint16 {
	if n := p.find(planetItem(item, 0)); n >= 0 {
		return p.offered[n].Quantity()
	}
	return 0
}

func TestResourcesTile(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	p := c.CopyPlanet(c.ID)
	c.Me().ResearchPercent = 15
	for people := uint32(1); c.Game.PlanetResources(p, c.Player) != 1000; people++ {
		if p.SurfaceCargo[engine.CargoColonists] = people; people > 100000 {
			t.Fatal("no population gives 1000 resources")
		}
	}
	check := func(want int16) {
		t.Helper()
		if kept, all := c.KeptResources(p); kept != want || all != 1000 {
			t.Errorf("%d of %d, not %d of 1000", kept, all, want)
		}
	}
	check(850)
	p.Installations2 |= engine.PlanetLeftoverResearchOnly
	check(1000)
}

func TestProductionAddToSelected(t *testing.T) {
	_, p := homeQueue(t, planetItem(engine.ProdAlchemy, 1000))
	alchemy := planetItem(engine.ProdAlchemy, 0)
	p.Add(alchemy, 100)
	sameQueue(t, "added to the selected entry", p, 1, [2]uint16{engine.ProdAlchemy, 1020})
	p.Line = 0
	p.Planet.Queue[0] = p.Planet.Queue[0].WithQuantity(5)
	p.Add(alchemy, 10)
	sameQueue(t, "added to the next entry", p, 1, [2]uint16{engine.ProdAlchemy, 15})
}

func TestQueueLimit(t *testing.T) {
	var full []engine.ProdItem
	for n := range uint16(MostQueued) {
		full = append(full, planetItem(engine.ProdFactory+n%2, 1))
	}
	_, p := homeQueue(t, full...)
	before := p.left(engine.ProdDefense)
	if p.Add(planetItem(engine.ProdDefense, 0), 1) || len(p.Planet.Queue) != MostQueued || p.left(engine.ProdDefense) != before {
		t.Error("the queue took a 41st entry, or the item is lost")
	}
	if !p.Add(planetItem(full[MostQueued-1].Item(), 0), 1) {
		t.Error("an entry of a full queue does not grow")
	}
}

func TestQueueEditing(t *testing.T) {
	const factory, mine, defense = engine.ProdFactory, engine.ProdMine, engine.ProdDefense
	c, p := homeQueue(t)
	if p.Line != 0 {
		t.Error("line", p.Line)
	}
	limit := p.left(defense)
	p.Add(planetItem(factory, 0), 1)
	p.Add(planetItem(mine, 0), 10)
	p.Line = 1
	p.Add(planetItem(defense, 0), 1000) // no more than can be built
	sameQueue(t, "added", p, 2, [2]uint16{factory, 1}, [2]uint16{defense, limit}, [2]uint16{mine, 10})
	if slices.ContainsFunc(p.Available(), func(e engine.ProdItem) bool { return e.Item() == defense }) {
		t.Error("what is used up can still be added")
	}
	p.Move(-1)
	sameQueue(t, "moved up", p, 1, [2]uint16{defense, limit}, [2]uint16{factory, 1}, [2]uint16{mine, 10})
	p.Move(-1)
	p.Move(1)
	p.Move(1)
	p.Move(1)
	sameQueue(t, "moved down", p, 3, [2]uint16{factory, 1}, [2]uint16{mine, 10}, [2]uint16{defense, limit})
	p.Remove(10)
	if p.left(defense) != 10 {
		t.Error("not given back:", p.left(defense))
	}
	p.Remove(1000)
	sameQueue(t, "removed the last one", p, 2, [2]uint16{factory, 1}, [2]uint16{mine, 10})
	p.Line = 1
	p.Remove(1)
	sameQueue(t, "removed the first one", p, 1, [2]uint16{mine, 10})
	p.Line = 0
	p.Remove(1)
	p.Line = -1 // nothing is selected: at the end
	p.Add(planetItem(factory, 0), 1)
	sameQueue(t, "added at the end", p, 2, [2]uint16{mine, 10}, [2]uint16{factory, 1})
	if p.Add(planetItem(engine.ProdGenesisDevice, 0), 1) {
		t.Error("added what is not offered")
	}

	p.Clear()
	sameQueue(t, "cleared", p, 0)
	if p.left(defense) != limit {
		t.Error("clearing does not give back")
	}
	p.Add(planetItem(engine.ProdAutoAlchemy, 0), 1)
	p.Add(planetItem(engine.ProdAutoAlchemy, 0), 10)
	sameQueue(t, "automatic alchemy", p, 1, [2]uint16{engine.ProdAutoAlchemy, 1})
	p.Planet.Queue[0] = p.Planet.Queue[0].WithQuantity(7)
	p.Remove(1)
	sameQueue(t, "automatic alchemy goes at once", p, 0)

	// nothing was given to the planet so far
	if len(c.Log()) != 0 || c.Game.PlanetByID(c.ID).Queue != nil {
		t.Error("the planet changed before the dialog was accepted")
	}
	p.Add(planetItem(factory, 0), 10)
	p.SetLeftovers(true)
	p.Accept()
	if got := c.Planet.Queue; len(got) != 1 || got[0] != planetItem(factory, 10) || !leftoversOnly(&c.Planet) {
		t.Error("the planet has", got)
	}
	if log := c.Log(); len(log) != 2 || log[0].Kind != files.OrderProduction || log[1].Kind != files.OrderPlanetSettings {
		t.Error("log", log)
	}
	p = c.EditProduction(c.ID)
	p.Clear()
	p.Accept()
	if c.Game.PlanetByID(c.ID).Queue != nil {
		t.Error("an empty queue is kept")
	}
	c.Game.PlanetByID(c.ID).Queue = []engine.ProdItem{planetItem(factory, 1)}
	c.Command(c.Kind, c.ID)
	c.ClearQueue()
	if c.Game.PlanetByID(c.ID).Queue != nil {
		t.Error("the queue was not cleared")
	}
}

func TestOffered(t *testing.T) {
	c, _ := homeQueue(t)
	names := func() (list []string) {
		p := c.EditProduction(c.ID)
		for _, e := range p.Available() {
			list = append(list, c.OfferedName(p.Planet, e))
		}
		return list
	}
	has := func(list []string, name string, want bool) {
		t.Helper()
		if slices.Contains(list, name) != want {
			t.Errorf("%q in %q: not %v", name, list, want)
		}
	}
	me, home := c.Me(), c.Game.PlanetByID(c.ID)
	list := names()
	has(list, "Teamster", true)
	has(list, "Mines (Auto Build)", true)
	has(list, "Planetary Scanner", false)
	has(list, "Genesis Device", false)

	home.Installations2 |= engine.PlanetNoScanner << 12
	me.SpecialParts = 0xffff
	for field := range me.TechLevels {
		me.TechLevels[field] = 26
	}
	base := &c.Game.StarbaseDesigns[c.Player][3]
	*base = c.Game.StarbaseDesigns[c.Player][home.StarbaseSlot()]
	copy(base.Name[:], "Fort\x00")
	base.Hull = engine.FirstStarbaseHull
	list = names()
	has(list, "Planetary Scanner", true)
	has(list, "Genesis Device", true)
	has(list, "Fort (downgrade)", true)
	base.Hull = engine.FirstStarbaseHull + 4
	base.Slots[0], base.SlotCount = engine.DesignSlot{Category: engine.PartsOrbital, Item: 7, Count: 1}, 1
	has(names(), "Fort (upgrade)", true)
	home.StarbaseLow = home.StarbaseLow&^engine.StarbaseDesignMask | 3
	list = names()
	has(list, "Fort (upgrade)", false)
	has(list, "Mixed Mineral Packet", true)

	me.Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	list = names()
	has(list, "Planetary Scanner", false)
	has(list, "Mines (Auto Build)", false)
	has(list, "Min Terraform (Auto Build)", true)
	me.Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitClaimAdjuster
	list = names()
	has(list, "Mines (Auto Build)", true)
	has(list, "Max Terraform (Auto Build)", false)

	home.Flags &^= engine.PlanetHasStarbase
	has(names(), "Teamster", false)
	has(names(), "Fort", true)
	same(t, "a scanner", c.ItemName(home, planetItem(engine.ProdScannerFirst, 1)), c.Game.Data.Parts[15][0].Name)
}

func TestTakenOffAvailable(t *testing.T) {
	_, p := homeQueue(t, planetItem(engine.ProdFactory, 20), planetItem(engine.ProdGenesisDevice, 1).WithPercent(30), planetItem(engine.ProdAutoMines, 5))
	sameQueue(t, "opened", p, 2, [2]uint16{engine.ProdFactory, 20}, [2]uint16{engine.ProdAlchemy, 0}, [2]uint16{engine.ProdAutoMines, 5})
	if p.Planet.Queue[1].Percent() != 30 {
		t.Error("what is paid is lost")
	}
	if left := p.left(engine.ProdFactory); left == 0 || p.offered[p.find(planetItem(engine.ProdFactory, 0))].Quantity() != left {
		t.Error("left", left)
	}
}

func TestTemplates(t *testing.T) {
	c, p := homeQueue(t, planetItem(engine.ProdFactory, 3), planetItem(engine.ProdAutoMines, 5), planetItem(engine.ProdAutoAlchemy, 1))
	p.SetLeftovers(true)
	kind, items := p.Template()
	if kind != 1 || !slices.Equal(items, []uint16{5 << 6, 1<<6 | 3}) {
		t.Fatal("template", kind, items)
	}
	same(t, "a line", c.TemplateLine(items[0]), "Mines (5)")
	same(t, "alchemy", c.TemplateLine(4<<6|3), "Alchemy")
	same(t, "a single one", c.TemplateLine(1<<6|1), "Factories")
	p.Load(0, []uint16{7<<6 | 1})
	sameQueue(t, "loaded", p, 0, [2]uint16{engine.ProdFactory, 3}, [2]uint16{engine.ProdAutoFactories, 7})
	if kind, _ := p.Template(); kind != 0 {
		t.Error("the leftovers stay as they were")
	}
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	p.Load(0, []uint16{7<<6 | 1, 2<<6 | 4})
	sameQueue(t, "without what the race cannot use", p, 0, [2]uint16{engine.ProdFactory, 3}, [2]uint16{engine.ProdAutoMinTerraform, 2})
}

func TestForecastTexts(t *testing.T) {
	c := openGolden(t, "turn_1", 1)
	c.ShowHome()
	seen := map[string]QueueLine{}
	try := func(queue ...engine.ProdItem) {
		p := c.CopyPlanet(c.ID)
		p.Queue = queue
		for n := range queue {
			first, last := turn.Forecast(c.Game, p, n)
			line, ready := c.QueueLine(p, n), c.ReadyText(p, n)
			seen[ready] = line
			switch {
			case first == 1 && last == 1:
				same(t, "next year", line.When, NextYear)
				same(t, "next year", ready, "1 year")
			case first == 1 && last > 1:
				same(t, "begun next year", line.When, BegunNext)
			case first == 0 && last == 0, first == -1:
				same(t, "not needed", line.When, NotNeeded)
			}
		}
	}
	try(planetItem(engine.ProdFactory, 1), planetItem(engine.ProdFactory, 200), planetItem(engine.ProdAlchemy, 1), planetItem(engine.ProdAlchemy, 1020), planetItem(engine.ProdFactory, 1))
	try(planetItem(engine.ProdAutoAlchemy, 1), planetItem(engine.ProdAutoMinTerraform, 3), planetItem(engine.ProdAutoFactories, 2))
	try(planetItem(engine.ProdAlchemy, 0))
	try(planetItem(engine.ProdAlchemy, 1020), planetItem(engine.ProdAutoMines, 2), planetItem(engine.ProdAlchemy, 1020), planetItem(engine.ProdFactory, 1), planetItem(engine.ProdAutoMines, 2))
	for _, want := range []string{"1 year", "As Needed", "Skipped", "Never", "Unknown"} {
		if _, ok := seen[want]; !ok {
			t.Errorf("no %q in %v", want, seen)
		}
	}
	same(t, "automatic alchemy", seen["As Needed"].Number, "As Needed")
}
