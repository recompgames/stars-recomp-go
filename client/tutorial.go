package client

import (
	"slices"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/newgame"
)

// TutorialParagraphs is how many paragraphs a step of the tutorial has.
const TutorialParagraphs = 8

const (
	lastTutorialYear = 36
	EndOfTutorial    = 80 * TutorialParagraphs
	noWarning        = -1
	allRead          = 9999 // messages
	anything         = 0xffff
)

// TutorialScreen is what the tutorial has to know about the windows of the program.
type TutorialScreen struct {
	View          uint16 // of the map
	Production    bool   // these windows are open
	Templates     bool   // of production queues
	OrderSets     bool   // the player's own cargo orders
	Research      bool
	Browser       bool
	Battle        bool
	Merge         bool
	Cargo         bool // the one to load a fleet, or to move ships
	Split         bool // it moves ships
	UnloadsExact  bool // the tile for the task shows this action
	Report        bool
	ReportColumn  int
	ReportCargo   int
	ReportUpwards bool
	Designer      DesignerScreen
}

// The views of the ship designer.
const (
	DesignerExisting = 0
	DesignerHulls    = 1
	DesignerEnemy    = 2
	DesignerParts    = 3
	DesignerEdits    = 4
)

// DesignerScreen is what the ship designer shows.
type DesignerScreen struct {
	Open      bool
	Starbases bool
	View      int // DesignerExisting to DesignerEdits
	Choice    int // the number of the line in the list of designs or hulls
	Design    engine.ShipDesign
}

// Tutorial follows what the player does in the game of the tutorial.
type Tutorial struct {
	Client *Client // the turn that is open now
	Screen TutorialScreen
	// Step is the first paragraph of the step, Paragraph the one that is to be done next.
	Step, Paragraph int
	// Looked: the player has seen what the step wants to show.
	Looked bool
	// Plays: the player has asked to have this year done.
	Plays bool
	// YearDone: there is nothing left to do but to make the next year.
	YearDone bool
	// Over: the last year is over.
	Over bool

	// Warn tells the player what is wrong, by the number of a text.
	Warn func(text int)
	// SetTemplate sets the default production template, Template gives it; ok is false when it is not in use.
	SetTemplate func(gamedata.Queue)
	Template    func() (queue gamedata.Queue, ok bool)
	// SetOrders and Orders are for the player's first set of cargo orders.
	SetOrders func(name string, orders [5]uint16)
	Orders    func() (name string, orders [5]uint16, ok bool)

	quiet       bool
	lastWarning int
	times       int
}

// TutorialTurn is a turn file of the tutorial's game, whose turns are not made but come with the program. From
// number 32 on they are in a second place; number 37 is the file of the host in the last year.
func TutorialTurn(data *gamedata.Data, number uint16) ([]byte, bool) {
	const firstType, secondType, secondSet = 10002, 10004, 32
	if number >= secondSet {
		return files.TutorialOrders(data.Image.Raw(secondType, "10005"), number-secondSet)
	}
	return files.TutorialOrders(data.Image.Raw(firstType, "10003"), number)
}

// TutorialPlay is the file with the orders that the tutorial gives itself when it does the year for the player.
func TutorialPlay(data *gamedata.Data, turn uint16) []byte {
	const ordersType = 10000
	file, _ := files.TutorialOrders(data.Image.Raw(ordersType, "10001"), turn)
	return file
}

// NewTutorialGame makes the game of the tutorial; the generator is left as the original leaves it.
func NewTutorialGame(data *gamedata.Data, random *engine.Random) (newgame.Settings, []engine.Player) {
	const fileName = 482
	s, races := newgame.TutorialGame(data)
	s.FileName, _ = data.Text(fileName)
	s.TutorialRuns = true
	random.Seed(newgame.TutorialSeed, data.Rules.RandomSeedValues)
	return s, races
}

// Start finds the step that the year has got to.
func (t *Tutorial) Start() {
	t.lastWarning = noWarning
	t.Step, t.Paragraph, t.Looked = 0, 0, false
	done := t.check()
	for done && !t.YearDone {
		t.Step += TutorialParagraphs
		done = t.check()
	}
	if !t.Over && t.Step != 0 {
		if !t.YearDone {
			t.Step -= TutorialParagraphs
		}
		t.Paragraph = t.Step
		t.Next()
	}
}

// Again is for a year that begins, or begins again.
func (t *Tutorial) Again(plays bool) {
	t.YearDone, t.Plays = false, plays
	t.Next()
}

// Next looks how far the step is, and goes to the next one when it is done. changed: another paragraph is to be
// shown. Over tells that the tutorial has ended.
func (t *Tutorial) Next() (changed bool) {
	const allDone = 516
	before := t.Paragraph
	done := t.check()
	changed = t.Paragraph != before
	if !done {
		return changed
	}
	if !t.YearDone {
		t.skipDone()
		changed = true
	}
	if t.Step >= EndOfTutorial {
		t.Over = true
	}
	if t.Over && t.lastWarning != allDone {
		t.warn(allDone)
	}
	return changed
}

// skipDone goes to the first step that is not done yet.
func (t *Tutorial) skipDone() {
	for {
		t.Step += TutorialParagraphs
		t.Paragraph = t.Step
		t.lastWarning = noWarning
		t.quiet, t.Looked = true, false
		if !t.check() || t.YearDone {
			break
		}
	}
	t.quiet = false
}

// warn holds the same warning back three times and gives it the fourth time.
func (t *Tutorial) warn(warning int) {
	const heldBack = 3
	if t.quiet {
		t.lastWarning = noWarning
		return
	}
	times := heldBack
	if t.lastWarning == warning {
		times = t.times
		t.times++
	}
	if times >= heldBack {
		t.times = 0
		t.lastWarning = warning
		t.Warn(warning)
	}
}

// ---- what the player did

// sameText compares without a look at capitals, as the original's C library does.
func sameText(a, b string) bool { return lowerASCII(a) == lowerASCII(b) }

func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		return r
	}, s)
}

// hasOrderSet: the player has made this set of cargo orders.
func (t *Tutorial) hasOrderSet(wanted [5]uint16, name int) bool {
	const wrongName = 514
	text, _ := t.Client.Game.Data.Text(name)
	have, orders, ok := t.Orders()
	if t.Plays {
		for kind := range orders {
			orders[kind] = wanted[kind]&^engine.OrderAmountMask | orders[kind]&engine.OrderAmountMask
		}
		t.SetOrders(text, orders)
		return true
	}
	if !ok {
		return false
	}
	for kind, order := range orders {
		if order>>engine.OrderActionShift != 0 && order>>engine.OrderActionShift != wanted[kind]>>engine.OrderActionShift {
			return false
		}
	}
	if !sameText(have, text) {
		t.warn(wrongName)
		return false
	}
	return true
}

// hasTemplate: the player has taken over this default production queue.
func (t *Tutorial) hasTemplate(which int) bool {
	wanted := t.Client.Game.Data.Tutorial.DefaultQueues[which]
	if t.Plays {
		t.SetTemplate(wanted)
		return true
	}
	have, ok := t.Template()
	n := wanted.Count
	return ok && have.Kind == wanted.Kind && have.Count == n && slices.Equal(have.Items[:n], wanted.Items[:n])
}

func (t *Tutorial) mapShows(view uint16) bool {
	const viewMask = 15
	return t.Plays || t.Screen.View&viewMask == view
}

// showsBelow: the summary shows this thing.
func (t *Tutorial) showsBelow(kind, id uint16) bool {
	thing := t.Client.PlaceThing()
	return thing.Kind == kind && (id == anything || thing.ID == id)
}

func (t *Tutorial) commands(kind, id uint16) bool {
	return t.Plays || t.Client.Kind == kind && t.Client.ID == id
}

func (t *Tutorial) read(count int) bool {
	if count == allRead {
		return t.Client.NextMessage(0) < 0
	}
	return t.Client.Message >= count
}

func (t *Tutorial) hidden(message uint16) bool {
	if !t.Client.hides(message) {
		if !t.Plays {
			return false
		}
		t.Client.SetFilter(message, true)
	}
	return true
}

func (t *Tutorial) me() *engine.Player { return &t.Client.Game.Players[0] }

func (t *Tutorial) researches(field, next uint8, percent int8) bool {
	p := t.me()
	return p.ResearchNow() == field && p.ResearchNext() == next && p.ResearchPercent == percent
}

// fleet and planet give an empty record for one that is gone: the original reads its zeros through address 0.
func (t *Tutorial) fleet(id uint16) *engine.Fleet {
	if f := t.Client.Game.FleetByID(id); f != nil {
		return f
	}
	return &engine.Fleet{}
}

func (t *Tutorial) planet(id uint16) *engine.Planet {
	if p := t.Client.Game.PlanetByID(id); p != nil {
		return p
	}
	return &engine.Planet{}
}

func (t *Tutorial) exists(fleet uint16) bool { return t.Client.Game.FleetByID(fleet) != nil }

func (t *Tutorial) waypoint(fleet uint16, n int) engine.Waypoint {
	if f := t.fleet(fleet); n < len(f.Waypoints) {
		return f.Waypoints[n]
	}
	return engine.Waypoint{}
}

func (t *Tutorial) waypoints(fleet uint16) int { return len(t.fleet(fleet).Waypoints) }

// goesTo compares a waypoint of a fleet with what the tutorial asks for. A wrong place or task is warned about.
func (t *Tutorial) goesTo(fleet uint16, n int, kind, target, task, warp uint16) bool {
	const wrongPlace, needsNoTask, needsTask = 488, 489, 490
	if t.waypoints(fleet) <= n {
		return false
	}
	w := t.waypoint(fleet, n)
	if w.TargetKind() != kind || w.TargetID != target {
		t.warn(wrongPlace)
		return false
	}
	if w.Task() != task && task != anything {
		if w.Task() != engine.TaskNone {
			if task == engine.TaskNone {
				t.warn(needsNoTask)
			} else {
				t.warn(needsTask)
			}
		}
		return false
	}
	return warp == anything || w.Warp() == warp
}

func (t *Tutorial) toPlanet(fleet uint16, n int, planet, task uint16) bool {
	return t.goesTo(fleet, n, engine.WaypointPlanet, planet, task, anything)
}

func (t *Tutorial) toFleet(fleet uint16, n int, target, task uint16) bool {
	return t.goesTo(fleet, n, engine.WaypointFleet, target, task, anything)
}

// colonizes: the fleet is on its way to a planet. When it is still at home, its holds must be full of colonists.
func (t *Tutorial) colonizes(fleet, planet uint16) bool {
	const hold = 25
	if !t.exists(fleet) {
		return false
	}
	f := t.fleet(fleet)
	ships := uint16(0)
	for _, n := range f.ShipCount {
		ships += n
	}
	return (f.PlanetID != stoveTop || t.carries(fleet, ships*hold)) && t.toPlanet(fleet, 1, planet, engine.TaskColonize)
}

// carries: the fleet has just so many colonists and nothing else in its holds.
func (t *Tutorial) carries(fleet uint16, colonists uint16) bool {
	const wrongCargo = 491
	if !t.exists(fleet) {
		return false
	}
	same, wrong := true, false
	for kind, have := range t.fleet(fleet).Cargo {
		want := uint16(0)
		if kind == engine.Minerals {
			want = colonists
		}
		wrong = wrong || want == 0 && have != 0
		same = same && have == uint32(int32(int16(want)))
	}
	if wrong {
		t.warn(wrongCargo)
	}
	return same
}

// transports: the fleet has a transport task with these orders. The amount counts only where it is an exact one.
func (t *Tutorial) transports(fleet uint16, n int, planet uint16, wanted [5]uint16) bool {
	const wrongOrder = 610
	if !t.toPlanet(fleet, n, planet, engine.TaskTransport) {
		return false
	}
	for kind, have := range t.waypoint(fleet, n).Orders {
		action := have >> engine.OrderActionShift
		if action != wanted[kind]>>engine.OrderActionShift {
			if action != 0 {
				t.warn(wrongOrder)
			}
			return false
		}
		if (action == engine.OrderUnloadExact || action == engine.OrderSetAmount) && (have^wanted[kind])&engine.OrderAmountMask != 0 {
			return false
		}
	}
	return true
}

// What builds wants to know about the resources for research.
const (
	leftoverNo  = 0
	leftoverYes = 1
)

func (t *Tutorial) queueHas(planet uint16, n int, class, item, quantity uint16, leftover int) bool {
	const wrongItem, wrongQuantity, wrongLeftover = 487, 492, 1290
	p := t.planet(planet)
	if len(p.Queue) <= n {
		return false
	}
	e, have := p.Queue[n], leftoverNo
	if p.Installations2&engine.PlanetLeftoverResearchOnly != 0 {
		have = leftoverYes
	}
	switch {
	case e.Class() != class || e.Item() != item:
		t.warn(wrongItem)
	case e.Quantity() != quantity:
		t.warn(wrongQuantity)
	case leftover != have:
		t.warn(wrongLeftover)
	default:
		return true
	}
	return false
}

func (t *Tutorial) builds(planet uint16, n int, item, quantity uint16, leftover int) bool {
	return t.queueHas(planet, n, engine.ProdClassPlanet, item, quantity, leftover)
}

func (t *Tutorial) buildsShips(n int, design, quantity uint16) bool {
	return t.queueHas(stoveTop, n, engine.ProdClassShip, design, quantity, leftoverNo)
}

func (t *Tutorial) queue(planet uint16) int { return len(t.planet(planet).Queue) }

func (t *Tutorial) routeTo(planet, target uint16) bool {
	return t.planet(planet).RouteTarget&engine.TargetPlanetMask == target+1
}

// ---- the ship designer

func (t *Tutorial) designerShows(view, choice int) bool {
	d := &t.Screen.Designer
	return d.Open && d.View == view && d.Choice == choice
}

func (t *Tutorial) edits() bool {
	return t.Screen.Designer.Open && t.Screen.Designer.View == DesignerEdits
}

func (t *Tutorial) parts(slot int) uint8 { return t.Screen.Designer.Design.Slots[slot].Count }

// slotHolds: a slot of the shown design has a part. Fewer than wanted, but at least `least`, is right so far.
func (t *Tutorial) slotHolds(slot int, category uint16, item, count, least uint8) bool {
	const wrongNumber, wrongPart = 497, 498
	if !t.edits() {
		return false
	}
	have := t.Screen.Designer.Design.Slots[slot]
	samePart := have.Category == category && have.Item == item
	if have.Count < min(count, least) || have.Count > max(count, least) {
		t.warn(wrongNumber)
	} else if have.Count == count && !samePart {
		t.warn(wrongPart)
	}
	return have.Count == count && samePart
}

// What the player wants to do in the ship designer.
const (
	DesignDelete = iota
	DesignCopy
	DesignEdit
	DesignAccept
	DesignCancelEdit
)

// Allows tells whether the player may press this button of the ship designer now, and warns when not.
func (t *Tutorial) Allows(action int) bool {
	const notDelete, finishDesign = 493, 499
	warning := finishDesign
	switch action {
	case DesignDelete:
		warning = notDelete
	case DesignCopy:
		warning = t.warningForCopy()
	case DesignEdit:
		warning = t.warningForEdit()
	case DesignAccept:
		warning = t.warningForAccept()
	}
	if warning != 0 {
		t.warn(warning)
	}
	return warning == 0
}

// The warnings of the ship designer; 0 is none.
const (
	notNow           = 494
	designedAlready  = 495
	chooseStarbase   = 496
	notThisStep      = 500
	wrongPicture     = 501
	destroyerParts   = 502
	missingParts     = 503
	mineLayerParts   = 504
	bomberParts      = 505
	chooseOtherHull  = 506
	chooseColonizer  = 507
	nameTheGater     = 508
	nameTheMineLayer = 509
	gaterParts       = 511
)

func (t *Tutorial) turn() int { return int(t.Client.Game.Header.Turn) }

// warningForCopy knows the hull that is copied in a year, and the number of designs once that is done.
func (t *Tutorial) warningForCopy() int {
	copies := [...]struct {
		turn, step int
		designs    uint8
		hull       int
	}{{13, 328, 7, 7}, {22, 448, 8, 3}, {27, 544, 9, 4}, {29, 576, 10, 8}}
	if t.turn() == 20 && t.Step == 416 {
		if t.me().StarbaseDesignCount() == 2 {
			return designedAlready
		}
		if t.designerShows(DesignerExisting, 0) && t.Screen.Designer.Starbases {
			return 0
		}
		return chooseStarbase
	}
	for _, c := range copies {
		if t.turn() != c.turn || t.Step != c.step {
			continue
		}
		if t.me().DesignCount == c.designs {
			return designedAlready
		}
		if t.designerShows(DesignerHulls, c.hull) {
			return 0
		}
		return chooseOtherHull
	}
	return notNow
}

func (t *Tutorial) warningForEdit() int {
	if t.turn() != 25 || t.Step != 496 {
		return notNow
	}
	if t.designerShows(DesignerExisting, santaMaria) {
		return 0
	}
	return chooseColonizer
}

func (t *Tutorial) isNamed(text int) bool {
	name, _ := t.Client.Game.Data.Text(text)
	return sameText(Text(t.Screen.Designer.Design.Name[:]), name)
}

// warningForAccept is about the design that is made in a year.
func (t *Tutorial) warningForAccept() int {
	steps := map[int]int{13: 336, 20: 416, 22: 448, 27: 544, 29: 576}
	if step, ok := steps[t.turn()]; ok && t.Step != step {
		return notThisStep
	}
	is := func(ok bool, warning int) int {
		if ok {
			return 0
		}
		return warning
	}
	const gaterPicture, destroyerPicture, gaterName, mineLayerName = 137, 25, 1219, 513
	picture := t.Screen.Designer.Design.Picture
	switch t.turn() {
	case 13:
		return is(t.slotHolds(0, partEngine, 3, 1, 1) && t.slotHolds(1, partScanner, 1, 1, 1) && t.slotHolds(2, partMiningRobot, 2, 1, 1) &&
			t.slotHolds(3, partMiningRobot, 2, 1, 1), missingParts)
	case 20:
		if !t.slotHolds(0, partOrbital, 0, 1, 1) {
			return gaterParts
		}
		if !t.isNamed(gaterName) {
			return nameTheGater
		}
		return is(picture == gaterPicture, wrongPicture)
	case 22:
		if !t.slotHolds(0, partEngine, 4, 1, 1) || !t.slotHolds(2, partMineDispenser, 1, 3, 3) {
			return mineLayerParts
		}
		return is(t.isNamed(mineLayerName), nameTheMineLayer)
	case 25:
		return is(t.slotHolds(0, partEngine, 4, 1, 1) && t.slotHolds(1, partMechanical, 0, 1, 1), missingParts)
	case 27:
		const laser = 3
		if !(t.slotHolds(0, partEngine, 10, 1, 1) && t.slotHolds(1, partBeam, laser, 1, 1) && t.slotHolds(2, partBeam, laser, 1, 1) &&
			t.slotHolds(3, partBeam, laser, 1, 1) && t.slotHolds(4, partArmor, 2, 2, 2) && t.slotHolds(5, partMechanical, 5, 1, 1) &&
			t.slotHolds(6, partElectrical, 5, 1, 1)) {
			return destroyerParts
		}
		return is(picture == destroyerPicture, wrongPicture)
	case 29:
		return is(t.slotHolds(0, partEngine, 10, 2, 2) && t.slotHolds(1, partBomb, 1, 4, 4) && t.slotHolds(2, partBomb, 1, 4, 4) &&
			t.slotHolds(3, partMechanical, 5, 1, 1), bomberParts)
	}
	return notNow
}

// AllowsMerge tells whether the right ones of the first four fleets in the dialog are chosen, and warns when not:
// the first two in year 23, the two others in year 27.
func (t *Tutorial) AllowsMerge(chosen []bool) bool {
	const freighterYear, colonistYear, notNow, wrongFleets = 23, 27, 512, 510
	if t.turn() != freighterYear && t.turn() != colonistYear {
		t.warn(notNow)
		return false
	}
	for n := range 4 {
		if (n < len(chosen) && chosen[n]) != ((n < 2) == (t.turn() == freighterYear)) {
			t.warn(wrongFleets)
			return false
		}
	}
	return true
}
