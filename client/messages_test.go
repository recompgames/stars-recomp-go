package client

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

const richYear = "ai_all/year_47" // six computer players with fleets, battles and packets

// TestMessageText writes three messages with the values of a planet, a fleet and numbers.
func TestMessageText(t *testing.T) {
	c := openGolden(t, richYear, 1)
	fleet := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.Owner == c.Player })
	f := c.Game.Fleets[fleet]
	home := c.Me().HomePlanetID
	const factoriesBuilt, dismantled, foundOwned = 54, 89, 170
	for _, test := range []struct {
		m    files.Message
		want []string
	}{
		{files.Message{ID: factoriesBuilt, Subject: home, Values: []uint16{1234, home}}, []string{c.PlanetName(home), "1234"}},
		{files.Message{ID: dismantled, Subject: home, Values: []uint16{c.Game.FleetNameCode(f), 0, 1, home}}, []string{c.OwnFleetName(c.Game.FleetNameCode(f)), "65536kT", c.PlanetName(home)}},
		{files.Message{ID: foundOwned, Subject: home, Values: []uint16{home, 1 | 48}}, []string{c.PlanetName(home), c.PlayerName(1, NameForm{Plural: true, Article: true})}},
	} {
		text := c.TextOf(test.m)
		for _, want := range test.want {
			if want == "" || !strings.Contains(text, want) || strings.Contains(text, `\`) {
				t.Errorf("message %d: %q does not have %q", test.m.ID, text, want)
			}
		}
	}
}

// TestExpand writes a value with each of the letters.
func TestExpand(t *testing.T) {
	c := openGolden(t, richYear, 1)
	names := func(p uint16) string { return c.PlayerName(p, NameForm{Plural: true, Article: true}) }
	planet, f := c.Me().HomePlanetID, c.Game.Fleets[0]
	var free uint16
	for free = 0; !c.Game.ShipDesigns[0][free].IsFree(); free++ {
	}
	design := Text(c.Game.ShipDesigns[0][0].Name[:])
	for _, test := range []struct {
		format string
		values []uint16
		want   string
	}{
		{`\u of \i\`, []uint16{65535, 65535}, `65535 of -1\`},
		{`a\qb`, nil, `aqb`},
		{`\u`, nil, "0"},
		{`\E`, []uint16{1<<8 | 50}, EnvironmentText(1, 50)},
		{`\I \I`, []uint16{1, 0}, "increased decreased"},
		{`\L/\l`, []uint16{1, 1 | 16 | 32}, c.PlayerName(1, NameForm{Start: true}) + "/" + names(1)},
		{`\O`, []uint16{2 << 9}, c.PlayerName(2, NameForm{})},
		{`\P \P \P`, []uint16{1234, 205, 999}, "12% 2.05% 9.99%"},
		{`x\S`, []uint16{0}, "x"},
		{`x\S`, []uint16{2}, "x of " + c.PlayerName(2, NameForm{}) + " origin"},
		{`\X\u`, []uint16{5, 6}, "6"},
		{`\Z`, []uint16{0}, ""},
		{`\Z`, []uint16{1}, names(0)},
		{`\Z`, []uint16{1 | 4 | 8}, names(0) + ", " + names(2) + " and " + names(3)},
		{`\e \e \e`, []uint16{0, 1, 2}, "Gravity Temperature Radiation"},
		{`\m \U`, []uint16{3, 5, 0}, "Colonists 500"},
		{`\m \U`, []uint16{4, 5, 0}, "Fuel 5mg"},
		{`\V of \m`, []uint16{5, 1, 1}, "65541kT of Boranium"},
		{`\v`, []uint16{5, 1}, "65541"},
		{`\U`, []uint16{0xffff, 0xffff}, "-1"},
		{`\p`, []uint16{planet}, c.PlanetName(planet)},
		{`\o \o`, []uint16{planet, f.ID | subjectFleet}, c.PlanetName(planet) + " " + c.FleetName(f.ID)},
		{`\s`, []uint16{f.ID}, c.FleetName(f.ID)},
		{`\n`, []uint16{0xffff, planet}, c.PlanetName(planet)},
		{`\n`, []uint16{0xfffe, c.Game.MapObjects[0].IDKind}, c.ObjectName(c.Game.MapObjects[0].IDKind)},
		{`\n`, []uint16{1200, 1300}, c.TargetName(&engine.Waypoint{X: 1200, Y: 1300, TargetID: None})},
		{`\g`, []uint16{c.Game.MapObjects[0].IDKind}, c.ObjectName(c.Game.MapObjects[0].IDKind)},
		{`\F`, []uint16{4}, design + " #5"},
		{`\F`, []uint16{4 | 0x2000}, design + "+ #5"},
		{`\F`, []uint16{free << 9}, c.text(1241) + " #1"},
		{`\z`, []uint16{0}, design},
		{`\z`, []uint16{1 << 5}, c.PlayerName(1, NameForm{Article: true}) + " " + Text(c.Game.ShipDesigns[1][0].Name[:])},
		{`\z`, []uint16{16}, Text(c.Game.StarbaseDesigns[0][0].Name[:])},
		{`\k`, []uint16{engine.PartsShipHulls, 2}, c.Game.Data.Hulls.Ships[2].Name},
		{`\k`, []uint16{engine.PartsStarbaseHulls, 1}, c.Game.Data.Hulls.Starbases[1].Name},
		{`\k`, []uint16{engine.PartsEngines, 1}, c.Game.Part(engine.PartsEngines, 1).Name},
		{`\M`, []uint16{1}, MineTypeName(1)},
		{`\G`, []uint16{0}, c.text(1235)},
		{`\j`, []uint16{2}, c.text(86)},
	} {
		if got := c.Expand(test.format, test.values...); got != test.want {
			t.Errorf("%s with %v is %q, want %q", test.format, test.values, got, test.want)
		}
	}
}

// inbox gives the player these messages, and as many comments.
func inbox(c *Client, comments int, ids ...uint16) {
	c.Messages, c.Extras.Comments = nil, nil
	for _, id := range ids {
		c.Messages = append(c.Messages, files.Message{ID: id, Subject: subjectNone})
	}
	for n := range comments {
		c.Extras.Comments = append(c.Extras.Comments, files.NewComment(uint16(n+1), 0, 0, fmt.Sprint("comment ", n)))
	}
	clear(c.Extras.Filter)
	c.ShowFiltered, c.Changed = false, false
	c.StartAt(-1)
}

func TestMessageFilter(t *testing.T) {
	c := openGolden(t, richYear, 1)
	inbox(c, 1, 60, 53, 54, 62)
	shown := func() (all []int) {
		c.StartAt(-1)
		for n := c.Message; n >= 0; n = c.NextMessage(0) {
			c.Message = n
			all = append(all, n)
		}
		return all
	}
	expect := func(what string, got, want any) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	expect("all", shown(), []int{0, 1, 2, 3, 4})
	c.ToggleFilter() // a comment cannot be hidden
	expect("after a comment", c.Changed, false)
	if c.Filters() || !c.ShowsComment() || c.ShownIsFiltered() {
		t.Error("nothing is hidden yet")
	}
	c.Message = 1
	c.ToggleFilter() // 54 goes with 53
	expect("changed", c.Changed, true)
	expect("without a kind", shown(), []int{0, 3, 4})
	if !c.Filters() {
		t.Error("something is hidden")
	}
	c.Message = 1
	if target, _ := c.Goto(); !c.ShownIsFiltered() || target != GotoNothing || c.MessageText() != c.text(33) {
		t.Error("a hidden message shows its text")
	}
	c.ToggleShowFiltered()
	expect("the hidden one", c.Message, 1)
	expect("with the hidden ones", shown(), []int{0, 1, 2, 3, 4})
	c.Message = 1
	expect("its text", c.MessageText(), c.TextOf(c.Messages[1]))
	c.ToggleShowFiltered()
	expect("back to the others", c.Message, 3)
	c.Message = 4
	expect("before a comment", c.PreviousMessage(0), 3)
	c.Message = 3
	expect("before the hidden ones", c.PreviousMessage(0), 0)
	expect("the hidden one before", c.PreviousMessage(1), 2)
	c.ShowFiltered = true
	expect("before, when all are shown", c.PreviousMessage(0), 2)
	c.ShowFiltered = false

	c.SetFilter(60, true)
	c.SetFilter(62, true)
	c.Extras.Comments = nil
	c.StartAt(-1)
	expect("none", c.Message, -1)
	expect("text about none", c.MessageText(), c.text(34))
	c.ToggleFilter()
	c.ToggleShowFiltered()
	expect("the first hidden one", c.Message, 0)
	c.StartAt(9)
	expect("behind all", c.Message, 0)
	inbox(c, 0, 60, 61)
	c.SetFilter(60, true)
	c.Message = 1
	c.ToggleShowFiltered()
	expect("the hidden one before the shown one", c.Message, 0)
	inbox(c, 0)
	expect("no message", c.MessageText(), "")
	expect("no message at all", c.StepMessage(true, false), false)
}

func TestStepMessage(t *testing.T) {
	c := openGolden(t, richYear, 1)
	inbox(c, 2, 60, 61)
	for n, step := range []struct {
		forward, far, moves bool
		at                  int
	}{
		{false, false, false, 0}, {true, false, true, 1}, {true, true, true, 3}, {true, false, false, 3},
		{false, false, true, 2}, {false, true, true, 0},
	} {
		if got := c.StepMessage(step.forward, step.far); got != step.moves || c.Message != step.at {
			t.Errorf("step %d: %v to %d, want %v to %d", n, got, c.Message, step.moves, step.at)
		}
	}
	c.Message = c.AllMessages() // while the player writes a new one
	if c.MessageText() != "" || !c.StepMessage(false, false) || c.Message != 3 {
		t.Error("the way back from a new comment goes to", c.Message)
	}
	inbox(c, 0, 60)
	c.SetFilter(60, true)
	c.Message = 1
	if !c.StepMessage(false, false) || c.Message != 0 {
		t.Error("the way back to a hidden message goes to", c.Message)
	}
}

func TestMessageTitle(t *testing.T) {
	c := openGolden(t, richYear, 1)
	inbox(c, 1, 60)
	if got := c.MessageTitle(); !strings.Contains(got, "2447") || !strings.Contains(got, "1") || strings.Contains(got, "*") {
		t.Error(got)
	}
	c.Changed = true
	if got := c.MessageTitle(); !strings.Contains(got, "2447*") {
		t.Error(got)
	}
	inbox(c, 0)
	if got := c.MessageTitle(); got != c.text(553, 2447, ' ') {
		t.Error(got)
	}
}

func TestComments(t *testing.T) {
	c := openGolden(t, richYear, 1)
	inbox(c, 1, 60)
	c.Message = 1
	from := c.PlayerName(1, NameForm{Start: true, Plural: true, Article: true})
	if got := c.MessageText(); got != "From:  "+from+"\r\nTo:  Everybody\r\ncomment 0" {
		t.Errorf("%q", got)
	}
	c.Extras.Comments[0].To = 1
	if got := c.MessageText(); !strings.Contains(got, "To:  "+c.PlayerName(0, NameForm{Start: true, Plural: true, Article: true})) {
		t.Errorf("%q", got)
	}
	n, to := c.Answer()
	if n != 0 || to != 2 {
		t.Error("the answer is", n, "to", to)
	}
	c.StoreComment(n, to, "Thank you → all") // an arrow is not in the character set
	if text, to := c.CommentText(0); text != "Thank you ? all" || to != 2 || !c.Changed || c.Comments[0].About != 1 {
		t.Error(text, to, c.Comments[0].About)
	}
	c.Changed = false
	c.StoreComment(0, to, "Thank you ? all")
	if c.Changed {
		t.Error("the same text is a change")
	}
	c.StoreComment(0, to, "ÀÁÂ") // is stored as it is
	c.Changed = false
	c.StoreComment(0, to, "ÀÁÂ")
	if !c.Changed {
		t.Error("the quirk about short texts")
	}
	if n, _ = c.Answer(); n != 0 {
		t.Error("the answer is already there, not", n)
	}
	c.Message = c.AllMessages()
	if n, to = c.Answer(); n != 1 || to != 0 {
		t.Error("a new comment is", n, "to", to)
	}
	c.Changed = false
	c.StoreComment(1, 0, "")
	if c.Changed || len(c.Comments) != 1 {
		t.Error("an empty new comment was kept")
	}
	c.StoreComment(0, 0, "")
	if !c.Changed || len(c.Comments) != 0 {
		t.Error("the comment is not deleted")
	}
}

func TestGoto(t *testing.T) {
	c := openGolden(t, richYear, 1)
	fleet := c.Game.Fleets[0].ID
	c.Messages = []files.Message{{ID: 60}}
	c.Extras.Comments = nil
	c.StartAt(-1)
	for _, test := range []struct {
		subject, value uint16
		target         Target
		id             uint16
	}{
		{subjectNone, 0, GotoNothing, 0}, {subjectSerial, 0, GotoNothing, 0}, {subjectResearch, 0, GotoResearch, 0},
		{subjectShipDesign, 0, GotoShipDesign, 0}, {subjectScore, 0, GotoScore, 0}, {subjectMapObject, 77, GotoMapObject, 77},
		{subjectBattleList, 0, GotoBattleList, 0}, {subjectRelations, 0, GotoRelations, 0}, {subjectPart | 0x203, 0, GotoPart, 0x203},
		{subjectBattle | 5, 0, GotoBattle, 5}, {12, 0, GotoPlanet, 12}, {subjectFleet | fleet, 0, GotoFleet, fleet}, {subjectFleet | 511, 0, GotoNothing, 0},
	} {
		c.Messages[0].Subject, c.Messages[0].Values = test.subject, []uint16{test.value}
		if target, id := c.Goto(); target != test.target || id != test.id {
			t.Errorf("%x leads to %d, %d; want %d, %d", test.subject, target, id, test.target, test.id)
		}
	}
	for id, want := range map[uint16]bool{61: false, 62: true, 63: true, 64: false, 174: false, 175: true, 180: true, 181: false} {
		c.Messages[0].ID = id
		if c.GotoIsProduction() != want {
			t.Error("message", id, "opens production:", !want)
		}
	}
}

// TestSelectAt puts things at a place in deep space, the least important one first.
func TestSelectAt(t *testing.T) {
	c := openGolden(t, richYear, 1)
	g := c.Game
	const x, y = 3000, 3000
	var own, other *engine.Fleet
	for _, f := range g.Fleets {
		if f.Owner != c.Player {
			other = f
		} else {
			own = f
		}
	}
	shows := func(f *engine.Fleet) bool { return c.Place.First == NearFleets && g.Fleets[c.Place.Fleet] == f }
	put := func(f *engine.Fleet) { f.X, f.Y, f.PlanetID = x, y, engine.None }
	put(other)
	c.SelectAt(x, y)
	if !shows(other) {
		t.Error("the fleet of another is not selected")
	}
	put(own)
	c.SelectAt(x, y)
	if !shows(own) {
		t.Error("the own fleet is not selected")
	}
	home := c.Me().HomePlanetID
	c.SelectAt(0xffff, home)
	if c.Place.At != g.Positions[home] {
		t.Error("the planet is not selected")
	}
	at := g.Positions[home+1]
	for n, position := range g.Positions {
		if !slices.ContainsFunc(g.Fleets, func(f *engine.Fleet) bool { return f.X == position.X && f.Y == position.Y }) {
			home, at = uint16(n), position
		}
	}
	c.SelectAt(at.X, at.Y)
	if c.Place.At != at || c.Place.Planet != home {
		t.Error("the planet at this place is not selected")
	}
	c.SelectAt(0xffff, own.ID|0x8000)
	if !shows(own) {
		t.Error("the fleet with this number is not selected")
	}
	own.X = 10
	salvage := &engine.MapObject{IDKind: engine.KindPacket << 13, X: x, Y: y}
	g.MapObjects = append(g.MapObjects, salvage)
	c.SelectAt(x, y)
	if c.Place.First != NearMapObjects {
		t.Error("the salvage is not selected")
	}
}

// TestInboxOfTheProgram: what the program itself tells when a turn is opened (load_game).
func TestInboxOfTheProgram(t *testing.T) {
	const tooFast, runsEmpty, battles = 337, 338, 340
	c := openGolden(t, richYear, 1)
	g, me := c.Game, c.Me()
	home := g.PlanetByID(me.HomePlanetID)
	count := func(id uint16) (n int) {
		c.openInbox()
		for _, m := range c.Messages {
			if m.ID == id {
				n++
			}
		}
		return n
	}
	if count(battles) != 0 {
		t.Error("a computer player is told about battles")
	}
	me.StatusFlags &^= engine.PlayerStatusComputer
	g.Header.Flags80 &^= engine.GameTutorial
	if count(battles) != 1 || c.Messages[0].ID != battles || c.Messages[0].Values[0] != 3 {
		t.Error("the battles are not the first message")
	}
	c.Extras.Battles = c.Extras.Battles[:1]
	if count(battles-1) != 1 {
		t.Error("one battle has another text")
	}

	packet := &engine.MapObject{IDKind: engine.KindPacket << 13, X: 1100, Y: 1100}
	g.MapObjects = append(g.MapObjects, packet)
	warp, _ := g.MassDriverWarp(home)
	before := count(tooFast)
	*packet.PacketTarget() = home.ID | 15<<10 // warp 19
	if warp > 9 || count(tooFast) != before+1 {
		t.Error("the packet is not too fast for a driver of warp", warp)
	}
	*packet.PacketTarget() = home.ID // salvage
	if count(tooFast) != before {
		t.Error("salvage is no packet")
	}

	for n := range g.Planets {
		g.Planets[n].Queue = nil
	}
	if count(runsEmpty) != 0 {
		t.Error("empty queues do not run empty")
	}
	home.SurfaceCargo = [4]uint32{5000, 5000, 5000, 3000}
	mine := engine.PackProdItem(engine.ProdMine, 1, engine.ProdClassPlanet)
	home.Queue = []engine.ProdItem{mine}
	if count(runsEmpty) != 1 {
		t.Error("the queue runs empty")
	}
	home.Queue = []engine.ProdItem{mine, engine.PackProdItem(engine.ProdFactory, 1000, engine.ProdClassPlanet)}
	if count(runsEmpty) != 0 {
		t.Error("the queue is long")
	}
	home.Queue = []engine.ProdItem{mine}
	g.Header.Flags80 |= engine.GameTutorial
	if count(runsEmpty) != 0 {
		t.Error("the tutorial does not tell it")
	}
}

func TestFoundPlanet(t *testing.T) {
	c := openGolden(t, richYear, 1)
	home := *c.Game.PlanetByID(c.Me().HomePlanetID)
	found := func(change func(n *files.NewPlanet)) files.Message {
		n := files.NewPlanet{Planet: home, Race: *c.Me()}
		n.Planet.Owner = None
		change(&n)
		return c.foundPlanet(&n)
	}
	limits := func(n *files.NewPlanet, value uint8) {
		for axis := range 3 {
			n.Race.EnvLow[axis], n.Race.EnvCenter[axis], n.Race.EnvHigh[axis] = 40, 50, 60
			n.Planet.EnvCurrent[axis], n.Planet.EnvOriginal[axis] = value, value
		}
	}
	for n, test := range []struct {
		change func(n *files.NewPlanet)
		id     uint16
		values int
	}{
		{func(n *files.NewPlanet) { n.Planet.Owner = 2 }, 170, 2},
		{func(n *files.NewPlanet) { n.Planet.InfoLevel = 1 }, 173, 1},
		{func(n *files.NewPlanet) { n.Race.Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitClaimAdjuster }, 349, 2},
		{func(n *files.NewPlanet) { limits(n, 50) }, 172, 2},
		{func(n *files.NewPlanet) { limits(n, 5) }, 171, 2},
		{func(n *files.NewPlanet) { limits(n, 63) }, 174, 2},
	} {
		m := found(test.change)
		if m.ID != test.id || len(m.Values) != test.values || m.Subject != home.ID {
			t.Errorf("case %d: %+v, want %d", n, m, test.id)
		}
		if text := c.TextOf(m); !strings.Contains(text, c.PlanetName(home.ID)) {
			t.Error(text)
		}
	}
	if m := found(func(n *files.NewPlanet) { limits(n, 50) }); m.Values[0] != uint16(100*c.Me().GrowthPercent()) {
		t.Error("the growth on the best planet", m.Values)
	}
}
