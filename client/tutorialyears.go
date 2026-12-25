package client

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// The game of the tutorial: its planets, its fleets by the number that the player sees less 1, and its designs. The
// numbers of fleets that are gone are used again.
const (
	lever = iota
	speedBump
	oxygen
	noVacancy
	mozart
	wallaby
	laTeDa
	moholdi
	slime
	hiho
	hacker
	neil
	prune
	stoveTop // the home planet
	shaggyDog
	alexander
	planet90210
	seaSquared
	redStorm
	mobius
	castle
	dwarte
	kalamazoo
	bloop
)

const (
	fleet1 = iota
	fleet2
	fleet3
	fleet4
	fleet5
	fleet6
	fleet7
	fleet8
	fleet9
	fleet10
	fleet11
	fleet12
	fleet13
	fleet14
	fleet15

	enemyFleet1 = 512
	enemyFleet5 = 516
	enemyFleet6 = 517
)

const (
	normalView = 0 // of the map
	valueView  = 3

	armedProbe     = 0
	santaMaria     = 2
	teamsterDesign = 3
	miniMiner      = 6
	mineLayer      = 7
	destroyer      = 8
	bomber         = 9
	gater          = engine.StarbaseDesignBase + 1
)

// The categories of parts in a DesignSlot.
const (
	partEngine        = 1 << gamedata.PartEngines
	partScanner       = 1 << gamedata.PartScanners
	partArmor         = 1 << gamedata.PartArmor
	partBeam          = 1 << gamedata.PartBeams
	partBomb          = 1 << gamedata.PartBombs
	partMiningRobot   = 1 << gamedata.PartMiningRobots
	partMineDispenser = 1 << gamedata.PartMineLayers
	partOrbital       = 1 << gamedata.PartOrbital
	partElectrical    = 1 << gamedata.PartElectrical
	partMechanical    = 1 << gamedata.PartMechanical
)

// The number of a step is that of its first paragraph. A function for each year answers whether the step is done.
// When it is not, it has marked the paragraph that is to be done next. These functions keep the order of the
// original's questions, because a question can warn the player.

// check answers for the year that is open. A step that belongs to another year is done.
func (t *Tutorial) check() bool {
	years := [...]func() bool{t.year0, t.year1, t.year2, t.year3, t.year4, t.year5, t.year6, t.year7, t.year8, t.year9, t.year10, t.year11,
		t.year12, t.year13, t.year14, t.year15, t.year16, t.year17, t.year18, t.year19, t.year20, t.year21, t.year22, t.year23, t.year24,
		t.year25, t.year26, t.year27, t.year28, t.year29, t.year30, t.year31, t.year32, t.year33, t.year34, t.year35, t.year36}
	if t.turn() > lastTutorialYear {
		t.Over, t.YearDone = true, true
		return true
	}
	return years[t.turn()]()
}

func either(first bool, a, b int) int {
	if first {
		return a
	}
	return b
}

func (t *Tutorial) mark(paragraph int) { t.Paragraph = paragraph }

// next: this paragraph is to be done next, so the step is not done.
func (t *Tutorial) next(paragraph int) bool {
	t.mark(paragraph)
	return false
}

func (t *Tutorial) nextUnseen(paragraph int) bool {
	t.Looked = false
	return t.next(paragraph)
}

func (t *Tutorial) nextSeen(paragraph int) bool {
	t.Looked = true
	return t.next(paragraph)
}

func (t *Tutorial) doneUnseen() bool {
	t.Looked = false
	return true
}

func (t *Tutorial) yearDone(paragraph int) bool {
	t.mark(paragraph)
	t.YearDone = true
	return true
}

func (t *Tutorial) yearDoneUnseen(paragraph int) bool {
	t.yearDone(paragraph)
	return t.doneUnseen()
}

func (t *Tutorial) hulls() bool {
	return t.Screen.Designer.Open && t.Screen.Designer.View == DesignerHulls
}

func (t *Tutorial) repeats(fleet uint16) bool {
	return t.fleet(fleet).Flags&engine.FleetRepeatsOrders != 0
}

func (t *Tutorial) orders() gamedata.TransportOrders {
	return t.Client.Game.Data.Tutorial.TransportOrders
}

// hasCourse compares the first waypoints of a fleet, one paragraph for each; that of the first one is marked already.
func (t *Tutorial) hasCourse(fleet uint16, firstParagraph int, planets ...uint16) bool {
	for n, planet := range planets {
		if n != 0 {
			t.mark(firstParagraph + n)
		}
		if !t.toPlanet(fleet, n+1, planet, engine.TaskNone) {
			return false
		}
	}
	return true
}

func (t *Tutorial) year0() bool {
	const sameField = 6
	switch t.Step {
	case 0:
		t.mark(5)
		return t.read(allRead)
	case 8:
		t.mark(11)
		if !t.commands(engine.ObjectFleet, fleet1) {
			return false
		}
		t.mark(15)
		return t.toPlanet(fleet1, 1, prune, engine.TaskNone)
	case 16:
		t.mark(18)
		if !t.commands(engine.ObjectFleet, fleet2) {
			return false
		}
		t.mark(21)
		return t.toPlanet(fleet2, 1, planet90210, engine.TaskNone)
	case 24:
		if t.commands(engine.ObjectFleet, fleet5) {
			t.mark(31)
			return t.toPlanet(fleet5, 1, alexander, engine.TaskNone)
		}
		if t.commands(engine.ObjectFleet, fleet4) {
			return t.next(29)
		}
		return t.next(either(t.commands(engine.ObjectFleet, fleet3), 27, 25))
	case 32:
		if t.commands(engine.ObjectFleet, fleet5) && !(t.Looked || t.Plays) {
			return t.next(32)
		}
		if t.commands(engine.ObjectFleet, fleet6) && !(t.Looked || t.Plays) {
			return t.next(34)
		}
		if t.researches(1, sameField, 15) {
			return t.yearDone(39)
		}
		return t.next(either(t.Screen.Research, 38, 37))
	}
	return false
}

func (t *Tutorial) year1() bool {
	if t.Step != 40 {
		return true
	}
	if t.builds(stoveTop, 0, engine.ProdFactory, 20, leftoverNo) {
		return t.yearDone(47)
	}
	return t.next(either(t.Screen.Production, 43, 42))
}

func (t *Tutorial) scoutsAreSent() bool {
	course := []uint16{hiho, noVacancy, slime, wallaby, oxygen}
	if t.toPlanet(fleet2, 1, dwarte, engine.TaskNone) {
		return true
	}
	t.mark(either(t.commands(engine.ObjectFleet, fleet1), 50, 48))
	if !t.hasCourse(fleet1, 50, course...) {
		return false
	}
	t.mark(55)
	return t.commands(engine.ObjectFleet, fleet2)
}

func (t *Tutorial) secondScoutIsSent() bool {
	course := []uint16{dwarte, mobius, castle, moholdi}
	if t.toPlanet(fleet5, 1, shaggyDog, engine.TaskNone) {
		return true
	}
	t.mark(57)
	if !t.hasCourse(fleet2, 57, course...) {
		return false
	}
	t.mark(either(t.read(2), 63, 61))
	return t.commands(engine.ObjectFleet, fleet5)
}

func (t *Tutorial) destroyerIsSent() bool {
	course := []uint16{shaggyDog, seaSquared, redStorm, bloop, kalamazoo}
	if t.toPlanet(fleet6, 1, prune, engine.TaskRemoteMining) {
		return true
	}
	t.mark(64)
	if !t.hasCourse(fleet5, 64, course...) {
		return false
	}
	t.mark(either(t.read(4), 71, 69))
	return t.showsBelow(engine.ObjectPlanet, prune)
}

func (t *Tutorial) year2() bool {
	switch t.Step {
	case 48:
		return t.scoutsAreSent()
	case 56:
		return t.secondScoutIsSent()
	case 64:
		return t.destroyerIsSent()
	case 72:
		if t.colonizes(fleet3, planet90210) {
			return true
		}
		if t.toPlanet(fleet6, 1, prune, engine.TaskRemoteMining) {
			return t.doneUnseen()
		}
		if t.toPlanet(fleet6, 1, prune, engine.TaskNone) {
			return t.next(79)
		}
		return t.next(either(t.commands(engine.ObjectFleet, fleet6), 77, 76))
	case 80:
		if t.colonizes(fleet3, planet90210) {
			return true
		}
		if t.showsBelow(engine.ObjectPlanet, planet90210) {
			return true
		}
		if !t.showsBelow(engine.ObjectPlanet, alexander) {
			return false
		}
		if t.read(allRead) {
			return t.next(86)
		}
		return t.next(either(t.Looked, 84, 83))
	case 88:
		if !t.carries(fleet3, 25) {
			if !t.commands(engine.ObjectFleet, fleet3) {
				return t.next(89)
			}
			if !t.Screen.Cargo {
				return t.next(90)
			}
			return t.next(91)
		}
		if t.colonizes(fleet3, planet90210) {
			return t.yearDone(95)
		}
		if t.toPlanet(fleet3, 1, planet90210, engine.TaskNone) {
			return t.next(93)
		}
		return t.next(either(t.commands(engine.ObjectFleet, fleet3), 92, 89))
	}
	return true
}

func (t *Tutorial) year3() bool {
	const messageFactoriesBuilt, shorterCourse = 54, 6
	switch t.Step {
	case 96:
		if !t.hidden(messageFactoriesBuilt) {
			return t.next(97)
		}
		if t.builds(stoveTop, 0, engine.ProdAutoFactories, 30, leftoverNo) {
			return true
		}
		if !t.read(1) || !t.commands(engine.ObjectPlanet, stoveTop) {
			return t.next(98)
		}
		return t.next(either(t.Screen.Production, 102, 101))
	case 104:
		if t.builds(planet90210, 0, engine.ProdFactory, 3, leftoverYes) && t.builds(planet90210, 1, engine.ProdMine, 3, leftoverYes) {
			if t.carries(fleet4, 210) {
				return true
			}
			if !t.commands(engine.ObjectFleet, fleet4) {
				return t.next(109)
			}
			return t.next(either(!t.Screen.Cargo, 110, 111))
		}
		if !t.read(3) || !t.commands(engine.ObjectPlanet, planet90210) {
			return t.next(104)
		}
		return t.next(either(t.Screen.Production, 107, 106))
	case 112:
		if !t.transports(fleet4, 1, planet90210, t.orders().UnloadAll) {
			if t.toPlanet(fleet4, 1, planet90210, engine.TaskTransport) {
				return t.next(114)
			}
			return t.next(either(t.toPlanet(fleet4, 1, planet90210, anything), 113, 112))
		}
		if t.waypoints(fleet1) < shorterCourse || t.commands(engine.ObjectFleet, fleet1) {
			return true
		}
		return t.next(either(t.showsBelow(engine.ObjectPlanet, hiho), 118, 115))
	case 120:
		if t.waypoints(fleet1) != shorterCourse {
			return t.yearDoneUnseen(127)
		}
		return t.next(either(t.showsBelow(engine.ObjectPlanet, hiho), 123, 121))
	}
	return true
}

func (t *Tutorial) year4() bool {
	const wholeCourse = 6
	switch t.Step {
	case 128:
		if t.waypoints(fleet5) == wholeCourse {
			if t.commands(engine.ObjectFleet, fleet5) {
				return t.next(either(t.showsBelow(engine.ObjectPlanet, shaggyDog), 132, 131))
			}
			return t.next(either(t.showsBelow(engine.ObjectPlanet, shaggyDog) || t.showsBelow(engine.ObjectFleet, fleet5), 130, 128))
		}
		if t.queue(stoveTop) == 3 || t.commands(engine.ObjectPlanet, stoveTop) {
			return true
		}
		return t.next(either(t.showsBelow(engine.ObjectPlanet, dwarte), 135, 133))
	case 136:
		if t.queue(stoveTop) == 3 && t.buildsShips(1, santaMaria, 1) {
			return t.yearDone(143)
		}
		return t.next(either(t.Screen.Production, 137, 136))
	}
	return true
}

func (t *Tutorial) year5() bool {
	const shorterCourse = 5
	switch t.Step {
	case 144:
		if t.carries(fleet3, 25) {
			if t.toPlanet(fleet3, 1, shaggyDog, anything) {
				return true
			}
			return t.next(either(t.mapShows(valueView), 151, 150))
		}
		if !t.commands(engine.ObjectFleet, fleet3) {
			return t.next(144)
		}
		return t.next(either(!t.Screen.Cargo, 146, 148))
	case 152:
		if !t.colonizes(fleet3, shaggyDog) {
			return t.next(152)
		}
		if !t.toPlanet(fleet4, 1, stoveTop, anything) {
			if !t.mapShows(normalView) {
				return t.next(153)
			}
			return t.next(either(t.commands(engine.ObjectFleet, fleet4), 155, 154))
		}
		if t.waypoints(fleet1) != shorterCourse {
			return t.yearDone(159)
		}
		if t.read(allRead) {
			return t.next(158)
		}
		return t.next(either(t.commands(engine.ObjectPlanet, planet90210), 158, 156))
	}
	return true
}

func (t *Tutorial) year6() bool {
	switch t.Step {
	case 160:
		if t.transports(fleet4, 1, prune, t.orders().LoadAll) {
			t.mark(166)
			return t.toPlanet(fleet4, 2, stoveTop, anything)
		}
		if t.toPlanet(fleet4, 1, prune, engine.TaskTransport) {
			return t.next(165)
		}
		if t.toPlanet(fleet4, 1, prune, anything) {
			return t.next(164)
		}
		return t.next(either(t.commands(engine.ObjectFleet, fleet4), 163, 160))
	case 168:
		t.quiet = true
		unloads := t.transports(fleet4, 2, stoveTop, t.orders().UnloadAll)
		t.quiet = false
		if !unloads {
			return t.next(170)
		}
		t.next(171)
		if !t.repeats(fleet4) {
			return false
		}
		if t.queue(stoveTop) == 3 && t.buildsShips(1, santaMaria, 1) {
			return t.yearDone(175)
		}
		return t.next(either(t.commands(engine.ObjectPlanet, stoveTop), 174, 173))
	}
	return true
}

func (t *Tutorial) year7() bool {
	const messageMinesBuilt = 56
	switch t.Step {
	case 176:
		if !t.carries(fleet7, 25) {
			return t.next(176)
		}
		if !t.colonizes(fleet7, redStorm) {
			return t.next(either(t.mapShows(valueView), 179, 177))
		}
		if t.queue(stoveTop) < 3 || !t.buildsShips(1, santaMaria, 3) {
			return t.next(181)
		}
		return t.mapShows(normalView) || t.next(182)
	case 184:
		if !t.hidden(messageMinesBuilt) {
			return t.next(either(t.read(3), 186, 184))
		}
		if t.builds(planet90210, 0, engine.ProdAutoFactories, 10, leftoverYes) && t.builds(planet90210, 1, engine.ProdAutoMines, 10, leftoverYes) {
			t.nextUnseen(190)
			return t.read(allRead)
		}
		if !t.commands(engine.ObjectPlanet, planet90210) {
			return t.next(either(t.read(4), 188, 187))
		}
		return t.next(either(t.Screen.Production, 189, 188))
	case 192:
		if !(t.Looked || t.Plays) {
			if !t.showsBelow(engine.ObjectFleet, enemyFleet1) {
				return t.next(192)
			}
			t.Looked = true
		}
		if t.queue(stoveTop) < 4 || !t.buildsShips(2, armedProbe, 2) {
			return t.next(196)
		}
		return t.yearDone(198)
	}
	return true
}

// Two new colony ships go to Slime and Sea Squared.
func (t *Tutorial) colonyShipsAreSplit() bool {
	const fleetsBefore, fleetsAfter = 9, 11
	if t.me().FleetCount() == fleetsAfter && t.colonizes(fleet11, slime) {
		return true
	}
	if t.me().FleetCount() == fleetsBefore || t.Screen.Split {
		if !t.commands(engine.ObjectFleet, fleet8) {
			return t.next(200)
		}
		return t.next(either(t.Screen.Split, 203, 202))
	}
	return t.next(either(t.carries(fleet8, 50) && t.toPlanet(fleet8, 1, slime, engine.TaskColonize), 206, 205))
}

func (t *Tutorial) year8() bool {
	const messageUnloaded, sameField = 45, 6
	switch t.Step {
	case 200:
		return t.colonyShipsAreSplit()
	case 208:
		t.quiet = true
		done := t.colonizes(fleet8, seaSquared)
		t.quiet = false
		if !done {
			t.colonizes(fleet8, slime)
			return t.next(209)
		}
		if t.toPlanet(fleet9, 1, hiho, anything) {
			return t.doneUnseen()
		}
		return t.next(either(t.commands(engine.ObjectFleet, fleet9), 214, 212))
	case 216:
		t.quiet = false
		if !t.hidden(messageUnloaded) {
			return t.nextUnseen(216)
		}
		t.quiet = true
		if t.researches(1, sameField, 30) {
			t.quiet = false
			return true
		}
		if !t.read(allRead) {
			return t.nextUnseen(217)
		}
		if !(t.Looked || t.Plays) {
			return t.next(either(t.showsBelow(engine.ObjectPlanet, wallaby), 219, 217))
		}
		t.mark(221)
		return t.Screen.Research && t.doneUnseen()
	case 224:
		if t.Screen.Research {
			return t.next(either(t.Looked, 228, 226))
		}
		if t.researches(1, sameField, 30) {
			return t.yearDone(230)
		}
		return t.next(228)
	}
	return true
}

func (t *Tutorial) year9() bool {
	const messageLoadedByMiningRobots = 125
	switch t.Step {
	case 232:
		t.quiet = true
		if t.researches(1, 3, 30) {
			t.quiet = false
			t.mark(238)
			return t.hidden(messageLoadedByMiningRobots)
		}
		t.mark(either(t.Screen.Research, 236, 232))
		t.quiet = false
		return false
	case 240:
		if !t.colonizes(fleet10, oxygen) {
			if t.commands(engine.ObjectFleet, fleet10) {
				return t.next(either(t.carries(fleet10, 25), 243, 242))
			}
			return t.next(either(t.showsBelow(engine.ObjectPlanet, oxygen), 241, 240))
		}
		t.quiet = true
		if t.toPlanet(fleet1, 1, mozart, anything) {
			t.quiet = false
			return t.yearDone(247)
		}
		t.toPlanet(fleet1, 1, oxygen, anything)
		t.mark(245)
		t.quiet = false
		return false
	}
	return true
}

// nextShipsAreOrdered: a colony ship and a freighter are in the queue of Stove Top.
func (t *Tutorial) nextShipsAreOrdered() bool {
	if t.queue(stoveTop) >= 3 && t.buildsShips(1, santaMaria, 1) {
		if t.queue(stoveTop) >= 4 && t.buildsShips(2, teamsterDesign, 1) {
			return t.yearDone(263)
		}
		return t.next(262)
	}
	if !t.Looked && !t.commands(engine.ObjectPlanet, stoveTop) {
		if !t.showsBelow(engine.ObjectPlanet, bloop) {
			return t.next(259)
		}
		t.Looked = true
	}
	return t.next(260)
}

func (t *Tutorial) year10() bool {
	const messageShipDismantled = 89
	switch t.Step {
	case 248:
		if !t.hidden(messageShipDismantled) {
			return t.nextUnseen(248)
		}
		if t.builds(shaggyDog, 0, engine.ProdAutoFactories, 3, leftoverYes) && t.builds(shaggyDog, 1, engine.ProdAutoMines, 3, leftoverYes) {
			if t.hasTemplate(0) {
				return true
			}
			if !t.Screen.Production {
				return t.next(254)
			}
			return t.Screen.Templates || t.next(255)
		}
		if !t.commands(engine.ObjectPlanet, shaggyDog) {
			return t.next(249)
		}
		return t.next(either(t.Screen.Production, 251, 250))
	case 256:
		if !t.hasTemplate(0) {
			return t.next(256)
		}
		if !t.Looked && t.Screen.Production {
			return t.next(257)
		}
		return t.nextShipsAreOrdered()
	}
	return true
}

// The new freighter takes colonists to Wallaby. The choice of the action is looked at in the Waypoint Task tile itself.
func (t *Tutorial) wallabyGetsColonists() bool {
	if !t.colonizes(fleet3, mozart) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet3), 274, 272))
	}
	if !t.carries(fleet12, 210) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet12), 276, 275))
	}
	if !t.toPlanet(fleet12, 1, wallaby, anything) {
		return t.next(276)
	}
	if !t.toPlanet(fleet12, 1, wallaby, engine.TaskTransport) {
		return t.next(277)
	}
	if t.transports(fleet12, 1, wallaby, t.orders().UnloadColonists) {
		return t.doneUnseen()
	}
	if t.commands(engine.ObjectFleet, fleet12) && t.Client.HasFleet() &&
		t.Client.Fleet.Waypoints[t.Client.Waypoint].Task() == engine.TaskTransport && t.Screen.UnloadsExact {
		return t.next(279)
	}
	return t.next(278)
}

func (t *Tutorial) year11() bool {
	switch t.Step {
	case 264:
		if !t.toPlanet(fleet1, 1, hacker, anything) {
			return t.next(either(t.commands(engine.ObjectFleet, fleet1), 265, 264))
		}
		if !t.toPlanet(fleet2, 1, stoveTop, engine.TaskScrap) {
			return t.next(either(t.commands(engine.ObjectFleet, fleet2), 268, 266))
		}
		if !t.toPlanet(fleet5, 1, stoveTop, anything) {
			return t.next(269)
		}
		return t.toFleet(fleet9, 1, enemyFleet1, anything) || t.next(271)
	case 272:
		return t.wallabyGetsColonists()
	case 280:
		if t.queue(stoveTop) < 2 || !t.builds(stoveTop, 0, engine.ProdMine, 70, leftoverNo) {
			return t.next(280)
		}
		if !t.researches(3, 5, 30) {
			return t.next(either(t.Screen.Research, 282, 281))
		}
		if t.commands(engine.ObjectFleet, fleet9) {
			return true
		}
		if t.Looked && t.read(11) && !t.Screen.Browser {
			return t.next(either(t.read(13), 286, 285))
		}
		if !t.Screen.Browser {
			return t.next(283)
		}
		return t.nextSeen(284)
	case 288:
		if !(t.Looked || t.Plays) {
			return t.next(either(!t.Screen.Battle, 289, 290))
		}
		return t.yearDone(either(t.read(allRead), 295, 291))
	}
	return true
}

func (t *Tutorial) year12() bool {
	switch t.Step {
	case 296:
		if t.queue(slime) > 2 || t.showsBelow(engine.ObjectFleet, fleet4) {
			return true
		}
		if t.showsBelow(engine.ObjectMapObject, anything) {
			return t.next(303)
		}
		return t.next(either(t.read(1) && t.commands(engine.ObjectFleet, fleet9), 300, 297))
	case 304:
		if !t.read(5) {
			return t.next(306)
		}
		if !t.read(6) {
			return t.next(308)
		}
		t.mark(310)
		return t.commands(engine.ObjectPlanet, redStorm)
	case 312:
		if t.queue(stoveTop) >= 3 && t.buildsShips(1, teamsterDesign, 2) {
			return t.yearDone(319)
		}
		if t.queue(slime) >= 3 && t.builds(slime, 0, engine.ProdTerraform, 2, leftoverYes) {
			return t.next(318)
		}
		return t.next(either(t.commands(engine.ObjectPlanet, slime), 316, 313))
	}
	return true
}

func (t *Tutorial) miniMinerIsDesigned() bool {
	if !t.Screen.Designer.Open && t.me().DesignCount == 7 {
		return true
	}
	if !t.edits() {
		if t.designerShows(DesignerHulls, 7) {
			return t.next(330)
		}
		return t.next(either(t.hulls(), 329, 328))
	}
	if t.parts(0) == 0 || !t.slotHolds(0, partEngine, 3, 1, 1) {
		return t.next(332)
	}
	if t.parts(1) == 0 || !t.slotHolds(1, partScanner, 1, 1, 1) {
		return t.next(333)
	}
	if t.parts(2) != 0 && t.parts(3) != 0 {
		return true
	}
	return t.next(either(t.designerShows(DesignerEdits, 8), 335, 334))
}

func (t *Tutorial) miniMinerIsOrdered() bool {
	if t.Screen.Designer.Open {
		return t.next(either(t.edits(), 337, 338))
	}
	if t.queue(stoveTop) < 3 {
		return t.next(339)
	}
	if t.queue(stoveTop) == 3 && !t.buildsShips(1, miniMiner, 1) {
		return t.next(339)
	}
	if t.queue(stoveTop) >= 4 && t.builds(stoveTop, 0, engine.ProdMine, 100, leftoverNo) {
		return true
	}
	return t.nextUnseen(either(t.Screen.Production, 342, 341))
}

func (t *Tutorial) year13() bool {
	switch t.Step {
	case 320:
		if t.me().DesignCount == 7 {
			return true
		}
		if !t.transports(fleet1, 1, slime, t.orders().UnloadColonists) {
			return t.nextUnseen(either(t.carries(fleet1, 210), 321, 320))
		}
		if !t.read(3) {
			return t.next(322)
		}
		if !t.researches(5, 2, 30) {
			return t.next(324)
		}
		if !(t.Looked || t.Plays) {
			if !t.Screen.Browser {
				return t.next(325)
			}
			return t.nextSeen(327)
		}
		t.mark(327)
		return t.Screen.Designer.Open
	case 328:
		return t.miniMinerIsDesigned()
	case 336:
		return t.miniMinerIsOrdered()
	case 344:
		if !(t.Looked || t.Plays) {
			return t.next(344)
		}
		if !t.read(allRead) {
			return t.next(345)
		}
		if t.toPlanet(fleet9, 1, stoveTop, anything) {
			return t.yearDone(350)
		}
		return t.next(348)
	}
	return true
}

func (t *Tutorial) year14() bool {
	if t.Step != 352 {
		return true
	}
	if t.queue(oxygen) >= 3 && t.builds(oxygen, 0, engine.ProdAutoMinTerraform, 2, leftoverYes) && t.hasTemplate(1) {
		return t.yearDone(358)
	}
	if t.commands(engine.ObjectPlanet, oxygen) {
		return t.next(356)
	}
	return t.next(either(t.commands(engine.ObjectPlanet, seaSquared), 354, 352))
}

func (t *Tutorial) year15() bool {
	const valueColumn = 4
	switch t.Step {
	case 360:
		if !t.toPlanet(fleet9, 1, neil, anything) {
			return t.next(360)
		}
		if !t.carries(fleet7, 210) {
			return t.nextUnseen(361)
		}
		if !(t.Looked || t.Plays) {
			if !t.Screen.Report {
				return t.next(363)
			}
			return t.nextSeen(either(t.Screen.ReportColumn == valueColumn, 366, 364))
		}
		return t.transports(fleet7, 1, wallaby, t.orders().UnloadColonists) || t.next(367)
	case 368:
		if !(t.Looked || t.Plays) {
			if t.Screen.Research {
				return t.nextSeen(371)
			}
			return t.next(368)
		}
		if t.toPlanet(fleet12, 1, stoveTop, anything) {
			return t.yearDone(374)
		}
		return t.next(372)
	}
	return true
}

// year16 leaves quiet on while the new miner has no course yet.
func (t *Tutorial) year16() bool {
	if t.Step != 376 {
		return true
	}
	if !t.toPlanet(fleet5, 1, wallaby, anything) {
		return t.next(376)
	}
	t.quiet = true
	if t.waypoints(fleet8) == 1 {
		return t.next(either(t.commands(engine.ObjectFleet, fleet8), 378, 377))
	}
	onlyAtPrune := t.toPlanet(fleet8, 1, prune, anything)
	t.quiet = false
	if onlyAtPrune || !t.toFleet(fleet8, 1, fleet6, engine.TaskMerge) {
		return t.next(378)
	}
	if t.queue(stoveTop) >= 2 && t.builds(stoveTop, 0, engine.ProdAutoFactories, 60, leftoverNo) && t.builds(stoveTop, 1, engine.ProdAutoMines, 60, leftoverNo) {
		if t.researches(2, 3, 30) {
			return t.yearDone(383)
		}
		return t.next(382)
	}
	return t.next(either(t.Screen.Production, 381, 380))
}

func (t *Tutorial) year17() bool {
	if t.Step != 384 {
		return true
	}
	if t.toPlanet(fleet1, 1, stoveTop, anything) {
		return t.yearDone(387)
	}
	return t.next(either(t.read(allRead), 385, 384))
}

func (t *Tutorial) year18() bool {
	if t.Step != 392 {
		return true
	}
	if t.queue(stoveTop) < 3 || !t.buildsShips(0, teamsterDesign, 1) {
		return t.next(392)
	}
	if !t.read(5) {
		return t.nextUnseen(393)
	}
	if !(t.Looked || t.Plays) {
		if !t.commands(engine.ObjectPlanet, planet90210) {
			return t.next(393)
		}
		return t.next(either(t.Screen.Research, 396, 395))
	}
	if t.Screen.Research {
		return t.next(398)
	}
	return t.yearDone(399)
}

// The second waypoint of a freighter is Stove Top, where it loads colonists.
func (t *Tutorial) comesBackForColonists(fleet uint16) bool {
	t.quiet = true
	loads := t.transports(fleet, 2, stoveTop, t.orders().LoadColonists)
	t.quiet = false
	return loads
}

func (t *Tutorial) year19() bool {
	switch t.Step {
	case 400:
		if !t.carries(fleet12, 210) {
			return t.next(400)
		}
		if !t.transports(fleet12, 1, wallaby, t.orders().UnloadColonists) {
			return t.next(401)
		}
		if !t.comesBackForColonists(fleet12) {
			return t.next(402)
		}
		t.next(403)
		if !t.repeats(fleet12) {
			return false
		}
		return t.carries(fleet2, 210) || t.next(either(t.commands(engine.ObjectFleet, fleet2), 407, 406))
	case 408:
		if !t.transports(fleet2, 1, oxygen, t.orders().UnloadColonists) {
			return t.next(408)
		}
		if !t.comesBackForColonists(fleet2) {
			return t.next(409)
		}
		t.next(410)
		if !t.repeats(fleet2) {
			return false
		}
		if t.queue(planet90210) < 3 || !t.builds(planet90210, 2, engine.ProdAutoMaxTerraform, 1, leftoverYes) {
			return t.next(412)
		}
		if t.toPlanet(fleet7, 1, stoveTop, anything) {
			return t.yearDone(414)
		}
		return t.next(413)
	}
	return true
}

func (t *Tutorial) year20() bool {
	if t.Step != 416 {
		return true
	}
	if !t.toPlanet(fleet9, 1, laTeDa, anything) {
		return t.next(416)
	}
	if !t.researches(3, 1, 30) {
		return t.next(417)
	}
	oneDesign := t.me().StarbaseDesignCount() == 1
	if !t.Screen.Designer.Open {
		if oneDesign {
			return t.next(418)
		}
		if t.queue(stoveTop) >= 4 && t.buildsShips(1, gater, 1) {
			return t.yearDone(423)
		}
		return t.next(422)
	}
	if (!t.edits() || !t.Screen.Designer.Starbases) && oneDesign {
		return t.next(419)
	}
	return t.next(either(t.parts(0) != 0, 421, 420))
}

func (t *Tutorial) year21() bool {
	const nameDropColonists, concentrationColumn, weightedAverage = 515, 11, 3
	switch t.Step {
	case 424:
		if !t.carries(fleet1, 210) {
			return t.next(424)
		}
		if !t.transports(fleet1, 1, wallaby, t.orders().UnloadColonists) {
			return t.next(425)
		}
		if !t.hasOrderSet(t.orders().UnloadColonists, nameDropColonists) {
			return t.next(either(t.Screen.OrderSets, 428, 427))
		}
		if !t.comesBackForColonists(fleet1) {
			return t.next(430)
		}
		t.next(431)
		return t.repeats(fleet1)
	case 432:
		if !t.read(allRead) {
			return t.next(432)
		}
		if t.Looked || t.Plays {
			return t.yearDone(439)
		}
		if !t.Screen.Report {
			return t.next(434)
		}
		if t.Screen.ReportColumn == concentrationColumn && !t.Screen.ReportUpwards && t.Screen.ReportCargo == weightedAverage {
			return t.nextSeen(439)
		}
		return t.next(435)
	}
	return true
}

func (t *Tutorial) mineLayerIsDesigned() bool {
	if !t.Screen.Designer.Open {
		return t.next(450)
	}
	if t.me().DesignCount < 8 && !t.edits() {
		return t.next(451)
	}
	if t.parts(0) == 0 || !t.slotHolds(0, partEngine, 4, 1, 1) {
		return t.next(452)
	}
	if t.parts(2) == 0 || !t.slotHolds(2, partMineDispenser, 1, 3, 1) {
		return t.next(453)
	}
	return t.next(454)
}

func (t *Tutorial) year22() bool {
	const fuelWanted = 383
	switch t.Step {
	case 440:
		if t.fleet(fleet4).Fuel == fuelWanted {
			return true
		}
		if !t.commands(engine.ObjectFleet, fleet4) {
			return t.next(440)
		}
		return t.next(445)
	case 448:
		if t.queue(stoveTop) < 4 || !t.buildsShips(1, teamsterDesign, 1) {
			return t.next(448)
		}
		if !t.researches(1, 2, 30) {
			return t.next(449)
		}
		if !t.read(allRead) {
			return t.next(450)
		}
		if t.me().DesignCount < 8 || t.Screen.Designer.Open {
			return t.mineLayerIsDesigned()
		}
		ordered := t.queue(stoveTop) >= 5 && t.buildsShips(2, mineLayer, 1)
		t.mark(455)
		return ordered
	case 456:
		if t.toFleet(fleet5, 1, enemyFleet5, anything) {
			return t.yearDoneUnseen(461)
		}
		if t.commands(engine.ObjectFleet, fleet5) {
			return t.next(459)
		}
		return t.next(either(t.showsBelow(engine.ObjectFleet, enemyFleet5), 458, 456))
	}
	return true
}

func (t *Tutorial) freightersAreMerged() bool {
	if !t.carries(fleet7, 210) || !t.toPlanet(fleet7, 1, seaSquared, anything) {
		return t.next(472)
	}
	if !t.toPlanet(fleet7, 1, seaSquared, engine.TaskTransport) {
		return t.next(473)
	}
	if !t.transports(fleet7, 1, seaSquared, t.orders().UnloadColonists) {
		return t.next(474)
	}
	if !t.exists(fleet3) {
		return t.doneUnseen()
	}
	if !t.read(3) {
		return t.next(475)
	}
	if !t.commands(engine.ObjectFleet, fleet4) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet3), 477, 475))
	}
	if !t.Screen.Merge {
		return t.next(478)
	}
	return t.next(479)
}

// The last part of year 23: the damaged enemy is followed, and Armed Probe #9 guards Lever.
func (t *Tutorial) enemyIsFollowed() bool {
	if !t.read(14) || (!t.commands(engine.ObjectFleet, fleet5) && !t.commands(engine.ObjectFleet, fleet9)) || !(t.Looked || t.Plays) {
		if t.Screen.Battle {
			t.Looked = true
		}
		return t.next(482)
	}
	if w := t.waypoint(fleet5, 0); w.TargetKind() != engine.WaypointFleet {
		return t.next(484)
	}
	if t.waypoints(fleet9) >= 3 {
		if t.toPlanet(fleet9, 2, lever, anything) {
			return t.yearDone(487)
		}
		return t.next(487)
	}
	if !t.read(allRead) || !t.commands(engine.ObjectFleet, fleet9) {
		return t.next(485)
	}
	t.quiet = true
	atSpeedBump := t.toPlanet(fleet9, 1, speedBump, anything)
	if atSpeedBump {
		t.mark(487)
	} else {
		t.quiet = false
		t.toPlanet(fleet9, 1, laTeDa, anything)
		t.mark(486)
	}
	t.quiet = false
	return false
}

func (t *Tutorial) year23() bool {
	const populationColumn = 2
	switch t.Step {
	case 464:
		if t.carries(fleet7, 210) {
			return true
		}
		if !t.read(1) && !t.commands(engine.ObjectFleet, fleet5) {
			return t.nextUnseen(464)
		}
		if !t.read(2) && !t.commands(engine.ObjectFleet, fleet7) {
			return t.next(468)
		}
		if t.Looked || t.Plays {
			return true
		}
		if !t.Screen.Report || t.Screen.ReportColumn != populationColumn {
			return t.next(469)
		}
		return t.nextSeen(471)
	case 472:
		return t.freightersAreMerged()
	case 480:
		if !t.toPlanet(fleet8, 0, stoveTop, engine.TaskLayMines) {
			return t.next(480)
		}
		if t.queue(stoveTop) < 3 || !t.buildsShips(0, miniMiner, 1) {
			return t.nextUnseen(481)
		}
		return t.enemyIsFollowed()
	}
	return true
}

func (t *Tutorial) year24() bool {
	if t.Step != 488 {
		return true
	}
	if !t.toPlanet(fleet5, 1, wallaby, anything) {
		return t.next(488)
	}
	t.quiet = true
	merges := t.toFleet(fleet3, 1, fleet6, engine.TaskMerge)
	t.quiet = false
	if !merges {
		t.toPlanet(fleet3, 1, prune, anything)
		return t.next(489)
	}
	if t.read(allRead) {
		return t.yearDone(492)
	}
	return t.next(490)
}

// The Santa Maria gets the better engine.
func (t *Tutorial) colonyShipIsImproved() bool {
	const newEngine = 4
	if !t.read(3) {
		return t.next(496)
	}
	improved := t.Client.Game.ShipDesigns[0][santaMaria].Slots[0].Item == newEngine
	if improved && !t.Screen.Designer.Open {
		return true
	}
	if !t.mapShows(valueView) {
		return t.next(497)
	}
	if !t.Screen.Designer.Open {
		return t.next(499)
	}
	if improved {
		return t.next(503)
	}
	if !t.edits() {
		return t.next(either(t.designerShows(DesignerExisting, 2), 501, 500))
	}
	hasEngine := t.Screen.Designer.Design.Slots[0]
	return t.next(either(hasEngine.Count != 0 && hasEngine.Item == newEngine && t.slotHolds(1, partMechanical, 0, 1, 1), 503, 502))
}

func (t *Tutorial) year25() bool {
	switch t.Step {
	case 496:
		return t.colonyShipIsImproved()
	case 504:
		if t.queue(stoveTop) < 3 || !t.buildsShips(0, santaMaria, 3) {
			return t.next(504)
		}
		if !t.read(4) {
			return t.next(505)
		}
		if t.queue(seaSquared) != 3 || !t.builds(seaSquared, 2, engine.ProdAutoMaxTerraform, 2, leftoverYes) {
			return t.next(either(t.commands(engine.ObjectPlanet, seaSquared), 507, 505))
		}
		if !t.read(6) || !t.researches(2, 3, 30) {
			return t.next(508)
		}
		if t.read(allRead) {
			return t.yearDoneUnseen(511)
		}
		return t.next(509)
	}
	return true
}

// Three colony ships go to Lever, Speed Bump and Bloop.
func (t *Tutorial) threeColonyShipsAreSent() bool {
	const fleetsBefore = 10
	if !t.read(4) {
		return t.next(512)
	}
	if t.me().FleetCount() == fleetsBefore && !t.colonizes(fleet10, lever) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet10), 514, 513))
	}
	if t.me().FleetCount() == fleetsBefore {
		return t.next(515)
	}
	t.quiet = true
	if !t.colonizes(fleet10, speedBump) {
		t.quiet = false
		t.colonizes(fleet10, lever)
		return t.next(516)
	}
	if !t.colonizes(fleet11, bloop) {
		t.quiet = false
		t.colonizes(fleet11, lever)
		return t.next(517)
	}
	t.quiet = false
	return t.read(allRead) || t.next(518)
}

func (t *Tutorial) year26() bool {
	switch t.Step {
	case 512:
		return t.threeColonyShipsAreSent()
	case 520:
		if t.queue(stoveTop) < 4 || !t.buildsShips(1, teamsterDesign, 3) {
			return t.next(521)
		}
		t.quiet = true
		follows := t.toFleet(fleet5, 1, enemyFleet6, anything)
		t.quiet = false
		if follows {
			return t.yearDone(527)
		}
		t.colonizes(fleet5, wallaby)
		return t.next(either(t.showsBelow(engine.ObjectFleet, enemyFleet6) || t.showsBelow(engine.ObjectFleet, fleet5) || t.commands(engine.ObjectFleet, fleet5), 525, 523))
	}
	return true
}

func (t *Tutorial) destroyerIsDesigned() bool {
	if !t.Screen.Designer.Open && t.me().DesignCount >= 9 {
		if t.queue(stoveTop) >= 3 && t.buildsShips(0, destroyer, 10) {
			return t.yearDone(551)
		}
		return t.next(550)
	}
	if !t.edits() {
		return t.next(either(t.me().DesignCount >= 9, 549, 545))
	}
	if t.parts(0) != 1 || t.parts(1) != 1 || t.parts(2) != 1 || t.parts(3) != 1 || t.parts(4) != 2 {
		return t.next(546)
	}
	return t.next(either(t.parts(5) == 1 && t.parts(6) == 1, 549, 547))
}

func (t *Tutorial) year27() bool {
	switch t.Step {
	case 528:
		t.quiet = true
		follows := t.toFleet(fleet5, 0, enemyFleet6, anything)
		t.quiet = false
		if !follows {
			if t.commands(engine.ObjectFleet, fleet5) {
				return t.next(530)
			}
			return t.next(528)
		}
		if !t.read(1) {
			return t.next(532)
		}
		if !t.exists(fleet13) || t.fleet(fleet13).Flags&engine.FleetEmpty != 0 || t.carries(fleet13, 630) {
			return true
		}
		if t.commands(engine.ObjectFleet, fleet13) {
			return t.next(535)
		}
		return t.next(either(t.commands(engine.ObjectFleet, fleet9), 534, 532))
	case 536:
		if t.exists(fleet13) {
			return t.next(537)
		}
		if !t.read(8) {
			return t.next(538)
		}
		if !t.read(allRead) {
			return t.next(540)
		}
		t.next(542)
		return t.Screen.Designer.Open || t.me().DesignCount == 9
	case 544:
		return t.destroyerIsDesigned()
	}
	return true
}

func (t *Tutorial) year28() bool {
	if t.Step != 552 {
		return true
	}
	if !t.toPlanet(fleet5, 1, wallaby, anything) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet5), 554, 552))
	}
	if !t.read(6) {
		return t.next(555)
	}
	if !t.toPlanet(fleet13, 1, hacker, anything) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet13), 556, 555))
	}
	if t.read(allRead) {
		return t.yearDoneUnseen(559)
	}
	return t.next(557)
}

func (t *Tutorial) bomberIsDesigned() bool {
	const newDesign = 9
	if !t.Screen.Designer.Open {
		if t.me().DesignCount < 10 {
			return t.next(577)
		}
		if t.queue(stoveTop) >= 3 && t.buildsShips(0, bomber, 10) {
			return t.yearDoneUnseen(583)
		}
		return t.next(582)
	}
	if !t.Client.Game.ShipDesigns[0][newDesign].IsFree() && !t.edits() {
		return t.next(581)
	}
	if !t.edits() {
		return t.next(578)
	}
	if t.parts(0) != 2 {
		return t.next(579)
	}
	return t.next(either(t.parts(1) == 4 && t.parts(2) == 4 && t.parts(3) == 1, 581, 580))
}

func (t *Tutorial) year29() bool {
	const slow = 5
	switch t.Step {
	case 560:
		t.quiet = true
		done := t.goesTo(fleet4, 1, engine.WaypointPlanet, stoveTop, anything, slow)
		t.quiet = false
		if !done {
			return t.next(either(t.commands(engine.ObjectFleet, fleet4), 562, 560))
		}
		if !t.read(6) {
			return t.next(564)
		}
		if !t.toPlanet(fleet14, 1, hacker, anything) {
			return t.next(565)
		}
		return t.routeTo(stoveTop, hacker) || t.next(567)
	case 568:
		if !t.read(17) {
			return t.next(569)
		}
		if !t.researches(3, 0, 30) {
			return t.next(570)
		}
		if !t.read(allRead) {
			return t.next(571)
		}
		t.quiet = true
		done := t.toPlanet(fleet7, 0, seaSquared, engine.TaskScrap)
		t.quiet = false
		return done || t.next(either(t.commands(engine.ObjectFleet, fleet7), 574, 572))
	case 576:
		return t.bomberIsDesigned()
	}
	return true
}

func (t *Tutorial) year30() bool {
	if t.Step != 584 {
		return true
	}
	if !t.read(5) {
		return t.next(586)
	}
	if !t.read(allRead) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet15), 588, 586))
	}
	return t.yearDoneUnseen(590)
}

func (t *Tutorial) year31() bool {
	if t.Step != 592 {
		return true
	}
	if !t.read(6) || !t.commands(engine.ObjectPlanet, wallaby) {
		return t.next(592)
	}
	if t.queue(wallaby) < 4 || !t.builds(wallaby, 0, engine.ProdMine, 100, leftoverYes) {
		return t.next(594)
	}
	if t.read(allRead) {
		return t.yearDoneUnseen(598)
	}
	return t.next(596)
}

// The year ends with reading all messages; its last paragraph is marked already.
func (t *Tutorial) onlyMessagesLeft(paragraph int) bool {
	t.mark(paragraph)
	return t.read(allRead) && t.yearDoneUnseen(paragraph)
}

func (t *Tutorial) year32() bool {
	if t.Step != 600 {
		return true
	}
	if !t.read(2) {
		return t.next(600)
	}
	if !(t.Looked || t.Plays) {
		return t.next(602)
	}
	if !t.read(18) {
		return t.next(either(t.commands(engine.ObjectFleet, fleet13), 604, 600))
	}
	return t.onlyMessagesLeft(606)
}

func (t *Tutorial) year33() bool {
	if t.Step != 608 {
		return true
	}
	if !t.read(10) {
		return t.next(608)
	}
	if t.queue(stoveTop) < 3 || !t.buildsShips(0, bomber, 10) {
		return t.next(either(t.commands(engine.ObjectPlanet, stoveTop), 609, 608))
	}
	if t.read(allRead) {
		return t.yearDoneUnseen(612)
	}
	return t.next(611)
}

func (t *Tutorial) year34() bool {
	return t.Step != 616 || t.onlyMessagesLeft(619)
}

func (t *Tutorial) year35() bool {
	if t.Step != 624 {
		return true
	}
	if t.read(allRead) {
		return t.yearDoneUnseen(628)
	}
	return t.next(624)
}

func (t *Tutorial) year36() bool {
	if t.Step != 632 {
		return true
	}
	if t.read(allRead) {
		return t.yearDoneUnseen(637)
	}
	return t.next(636)
}
