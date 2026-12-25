package ui

import (
	"image"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestPlanetPanel(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	c := a.Game
	home := c.Game.PlanetByID(c.Me().HomePlanetID)
	people := client.Commas(int64(home.SurfaceCargo[3]) * 100)
	expect(t, a, c.PlanetName(home.ID)+" Summary", "100%", a.Text(541)+people, a.Text(549), "Temperature", "5000", "kT")
	// as the Windows version writes it for this planet
	expect(t, a, client.EnvironmentText(0, int16(home.EnvCurrent[0])))

	home.Turn -= 3
	expect(t, a, a.Text(546, 3)+"s old")
	home.Turn -= 5
	expect(t, a, a.Text(546, 8)+"s old")
	home.SurfaceCargo[0] = 90000
	expect(t, a, "+")

	// a planet of somebody else
	home.Owner, home.InfoLevel, home.PopulationEstimate = 1, 3, 100
	a.Refresh()
	expect(t, a, a.Text(541)+a.Text(539, '±', 400), c.PlayerName(1, client.NameForm{Plural: true}))
	home.PopulationEstimate = 0
	expect(t, a, a.Text(541)+a.Text(1249))
	// a Claim Adjuster sees that of a friend with the friend's eyes
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitClaimAdjuster
	c.Me().Relations[1] = engine.RelationFriend
	mine := *c.Me()
	c.Game.Players[1].EnvLow, c.Game.Players[1].EnvHigh = [3]int8{0, 0, 0}, [3]int8{1, 1, 1}
	undo := raceThatSees(c, home)
	if c.Me().EnvHigh != c.Game.Players[1].EnvHigh {
		t.Error("the race of the friend is not used")
	}
	if undo(); *c.Me() != mine {
		t.Error("the race stays changed")
	}
	c.Me().Relations[1] = engine.RelationNeutral
	if raceThatSees(c, home); *c.Me() == mine || c.Me().EnvHigh != mine.EnvHigh {
		t.Error("a planet of a stranger is seen with other eyes")
	}

	// nobody lives there, and it is far from what the race likes
	home.Owner = client.None
	expect(t, a, a.Text(544))
	home.InfoLevel = engine.InfoLevelEverything
	expect(t, a, people)
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitJackOfAllTrades
	c.Me().EnvLow, c.Me().EnvCenter, c.Me().EnvHigh = [3]int8{20, 20, 20}, [3]int8{40, 40, 40}, [3]int8{60, 60, 60}
	values := map[string]bool{}
	for value := range uint8(100) {
		home.EnvCurrent, home.EnvOriginal = [3]uint8{value, 40, 40}, [3]uint8{value, 40, 40}
		for _, s := range written(a) {
			values[s] = true
		}
	}
	for _, want := range []string{"100%", "-15%", " (-12%)"} {
		if !values[want] {
			t.Errorf("no value %q", want)
		}
	}

	// little room: the short texts
	a.Settings.Dividers[0][0] = leastLeft
	a.Command(CmdLayoutLarge)
	expect(t, a, "Temp", "Iron")

	// nothing is known
	c.Game.Planets = nil
	c.Place.First = client.NearPlanets
	a.Refresh()
	expect(t, a, c.PlanetName(home.ID)+" Summary")
	if z := a.main().info.zone(a.main().info.Rect.Min.Add(image.Pt(60, 60))); z != zoneNone {
		t.Error("something can be clicked:", z)
	}
}

func TestFleetPanel(t *testing.T) {
	a, _, at := crowded(t)
	c := a.Game
	own, moving, seen := c.Game.Fleets[1], c.Game.Fleets[2], c.Game.Fleets[4]
	a.Settings.Layout = 0
	show := func(f *engine.Fleet) {
		place(c, engine.Point{X: f.X, Y: f.Y}, client.NearFleets)
		a.Refresh()
	}
	show(own)
	mass := c.Game.FleetMass(own)
	expect(t, a, c.FleetName(own.ID)+" Summary", a.Text(538, 1), a.Text(537), a.Text(535, mass), a.Text(532, a.Text(536)), a.Text(531, a.Text(99)), a.Text(534))
	show(moving)
	expect(t, a, a.Text(533, 5))
	moving.Waypoints[1].SetWarp(11)
	moving.Waypoints[1].SetTask(engine.TaskScrap)
	expect(t, a, a.Text(899), a.Text(531, a.Text(99+engine.TaskScrap)))
	// what an enemy shows: the mass that was seen and where it flies
	seen.Damage[0], seen.Damage[1] = 123, 1
	show(seen)
	expect(t, a, a.Text(535, 65536+123), a.Text(533, 6))
	seen.LastMove = 16
	expect(t, a, a.Text(534))
	// weapons that sweep mines
	c.Game.ShipDesigns[0][0].Slots[0] = engine.DesignSlot{Category: engine.PartsBeams, Item: 0, Count: 1}
	show(own)
	if n := c.Game.FleetBeamRating(own); n <= 0 {
		t.Error("the fleet has no beams")
	} else {
		expect(t, a, a.Text(228, n))
	}
	_ = at
}

func TestObjectPanel(t *testing.T) {
	a, in, _ := crowded(t)
	c := a.Game
	show := func(n int) *engine.MapObject {
		o := c.Game.MapObjects[n]
		place(c, engine.Point{X: o.X, Y: o.Y}, client.NearMapObjects)
		a.Refresh()
		return o
	}
	o := show(0)
	expect(t, a, c.ObjectName(o.IDKind)+" Summary", a.Text(891, client.PacketWarp(o)), a.Text(893)+c.PlanetName(*o.PacketTarget()&1023), "10kT", "20kT", "30kT")
	show(2)
	expect(t, a, "10kT")
	field := show(3)
	expect(t, a, a.Text(706, field.X, field.Y), a.Text(708, 30, 900), a.Text(1311, 1, 1))
	show(4)
	expect(t, a, a.Text(707, client.MineTypeName(engine.MineHeavy)))
	hole := show(5)
	end := c.Game.MapObjects[6]
	expect(t, a, a.Text(957), a.Text(960, hole.X, hole.Y), a.Text(960, end.X, end.Y), a.Text(950+int(hole.WormholeInstability())))
	show(6)
	expect(t, a, a.Text(590))
	trader := show(7)
	line := bold.Wrap(a.Text(961), 1000-8-(404+6+80))[0]
	expect(t, a, line, a.Text(962, 7))
	*trader.TraderMetMask() = 1
	for _, s := range written(a) {
		if s == line {
			t.Error("the trader makes the offer again")
		}
	}

	// the check box for the field, for a race that may
	p := a.main().info
	show(3)
	if !p.detonate.Hidden {
		t.Error("the field can be detonated")
	}
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitSpaceDemolition
	show(3)
	if p.detonate.Hidden || p.detonate.Checked {
		t.Fatal("no check box")
	}
	expect(t, a, a.Text(1196))
	in.press(t, a, widget.Event{Pos: p.detonate.Rect.Min.Add(image.Pt(5, 5))})
	if field.Detonating() != 1 || !p.detonate.Checked || len(c.Log()) != 1 {
		t.Error("the order is not given")
	}
}

func TestInfoPanelMouse(t *testing.T) {
	a, in, at := crowded(t)
	c, p := a.Game, a.main().info
	home := c.Game.PlanetByID(c.Me().HomePlanetID)
	var about subject
	a.explain = func(s subject, _ image.Point) { about = s }
	click := func(x, y int, right bool) subject {
		t.Helper()
		about = subject{}
		in.press(t, a, widget.Event{Pos: p.Rect.Min.Add(image.Pt(x, y)), Right: right})
		return about
	}
	width := p.Rect.Dx()
	const populationLine, namesLine = 30, 42
	bars := infoTitle + 2*widget.LineHeight
	bar := barHeight(infoTitle, p.Rect.Dy())

	c.Show(engine.ObjectPlanet, home.ID)
	if got := click(200, populationLine, false); got.Kind != subjectColonists || got.Planet != home.ID {
		t.Errorf("population: %+v", got)
	}
	if got := click(200, populationLine, true); got.Kind != 0 {
		t.Errorf("the right button: %+v", got)
	}
	if got := click(width-10, populationLine, false); got.Kind != subjectDesign || !got.Starbase || got.Design != &c.Game.StarbaseDesigns[0][home.StarbaseSlot()] {
		t.Errorf("starbase: %+v", got)
	}
	for n := range 3 {
		if got := click(200, bars+n*bar+3, false); got.Kind != subjectEnvironment || got.Index != n {
			t.Errorf("axis %d: %+v", n, got)
		}
		if got := click(200, bars+(3+n)*bar+widget.LineHeight/2+4, false); got.Kind != subjectMineral || got.Index != n {
			t.Errorf("mineral %d: %+v", n, got)
		}
	}
	if got := click(200, 18, false); got.Kind != 0 {
		t.Errorf("title: %+v", got)
	}
	click(200, p.Rect.Dy()-4, false)
	choose(t, a, "1000kT")
	if a.Settings.MineralScale != 1000 {
		t.Error("scale", a.Settings.MineralScale)
	}
	if got := p.cursor(p.Rect.Min.Add(image.Pt(200, populationLine))); got != "264" {
		t.Error("pointer", got)
	}
	if got := a.main().cursor(p.Rect.Min.Add(image.Pt(200, 1))); got != "" {
		t.Error("pointer", got)
	}

	// the button for the next thing at the place
	button := image.Pt(width-12, 12)
	if got := p.cursor(p.Rect.Min.Add(button)); got != "265" {
		t.Error("pointer", got)
	}
	click(button.X, button.Y, false)
	if c.Place.First != client.NearFleets {
		t.Error("the button does not lead to the fleets")
	}
	click(button.X, button.Y, true)
	choose(t, a, c.PlanetName(home.ID))
	if c.Place.First != client.NearPlanets {
		t.Error("the menu does not lead to the planet")
	}
	home.Owner = 1
	if got := click(width-60, namesLine, false); got.Kind != subjectPlayer || got.Player != 1 {
		t.Errorf("owner: %+v", got)
	}
	home.StarbaseLow, home.Flags = 0, 0
	if got := click(width-10, populationLine, false); got.Kind != 0 {
		t.Errorf("no starbase: %+v", got)
	}

	fleet := c.Game.Fleets[1]
	place(c, engine.Point{X: at.X + 40, Y: at.Y}, client.NearFleets)
	for _, spot := range []image.Point{{40, 50}, {200, 35}} {
		if got := click(spot.X, spot.Y, false); got.Kind != subjectFleet || got.Fleet != fleet {
			t.Errorf("fleet at %v: %+v", spot, got)
		}
	}
	if got := click(40, 110, false); got.Kind != subjectPlayer || got.Player != 0 {
		t.Errorf("emblem: %+v", got)
	}
	if got := click(300, 150, false); got.Kind != 0 {
		t.Errorf("beside: %+v", got)
	}
	if got := click(40, 50, true); got.Kind != subjectDesign || got.Starbase {
		t.Errorf("design: %+v", got)
	}
	fleet.ShipCount[1] = 1
	if got := click(40, 50, true); got.Kind != 0 {
		t.Errorf("several designs: %+v", got)
	}
	choose(t, a, client.Text(c.Game.ShipDesigns[0][1].Name[:]))
	if about.Design != &c.Game.ShipDesigns[0][1] {
		t.Errorf("the second design: %+v", about)
	}

	place(c, engine.Point{X: at.X + 60, Y: at.Y - 60}, client.NearMapObjects)
	if got := click(40, 50, false); got.Kind != subjectPart || got.Part.Category != engine.PartsMineLayers || got.Part.Item != 4 {
		t.Errorf("mine layer: %+v", got)
	}
	if got := click(40, 110, false); got.Kind != subjectPlayer || got.Player != 1 {
		t.Errorf("owner of the field: %+v", got)
	}
	if got := click(300, 50, false); got.Kind != 0 {
		t.Errorf("text: %+v", got)
	}
	a.ShowGame(nil, "")
	if p := a.main().info; p.Handle(a.Stack, widget.Event{}) || p.zone(p.Rect.Min) != zoneNone {
		t.Error("the empty panel can be clicked")
	}
	written(a)
}
