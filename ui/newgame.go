package ui

import (
	"image"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/turn"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Controls of the dialogs of a new game (src/ui/new_game_dialogs.c).
const (
	idFirstDifficulty = 200
	idLastDifficulty  = 203
	idFirstSize       = 1000
	idLastSize        = 1004
	idFirstDensity    = 1005
	idLastDensity     = 1008
	idFirstDistance   = 1009
	idLastDistance    = 1012
	idRaceList        = 2074
	idCustomize       = 210
	idAdvanced        = 211
	idTutorial        = 212
	idStart           = 1072
	idGameTitle       = 1030
)

// The check boxes of the first advanced page and what they set.
var optionBoxes = map[int]uint16{
	1016: engine.GameMaximumMinerals, 1017: engine.GameSlowTech, 1018: engine.GameFastStart, 1019: engine.GameNoRandomEvents,
	1020: engine.GameComputersAllied, 1021: engine.GamePublicScores, 1050: engine.GameHighClumps,
}

// ownRace is a race that is no predefined one, with the name of its file, if it came from one.
type ownRace struct {
	race engine.Player
	file string
}

// newGame is the wizard of a new game, or of the settings of the open one.
type newGame struct {
	wizard
	viewOnly   bool
	settings   newgame.Settings
	difficulty int
	players    []newgame.Choice
	own        []ownRace
	shown      int // the highest page after which the opponents are not chosen again
	number     int
}

// newGameDialog shows the first, simple dialog of a new game.
func (a *App) newGameDialog() {
	const standard, small = 1, 1
	n := &newGame{wizard: wizard{a: a, place: newGamePlace}}
	d := a.dialog("209")
	difficulty, size, races := radios(d, idFirstDifficulty), radios(d, idFirstSize), widget.Find[*widget.DropDown](d, idRaceList)
	difficulty.Choose(standard)
	size.Choose(small)
	for k := range client.StandardRaces {
		race := newgame.StandardRace(k, a.Assets.Data)
		races.Rows = append(races.Rows, client.Text(race.Name[:]))
	}
	races.Index = 0
	const difficultyTitle, sizeTitle, raceTitle, advancedTitle, advancedText = 448, 449, 450, 453, 454
	race := &widget.GroupBox{Text: a.Text(raceTitle)}
	race.Rect = races.Rect.Inset(-widget.LineHeight)
	race.Rect.Max.Y = button(d, idCustomize).Rect.Max.Y + widget.LineHeight/2
	advanced := &widget.GroupBox{Text: a.Text(advancedTitle)}
	explained := &widget.Label{Text: a.Text(advancedText), Style: bold}
	words := &area{draw: func(c *widget.Canvas, r image.Rectangle) { c.TextBox(r, explained.Text, bold) }}
	lines := len(bold.Wrap(explained.Text, races.Rect.Dx()+6))
	words.Rect = image.Rectangle{Max: image.Pt(races.Rect.Dx()+6, lines*bold.Line())}.Add(image.Pt(races.Rect.Min.X, race.Rect.Max.Y+3*widget.LineHeight/2))
	more := button(d, idAdvanced)
	more.Hidden = false
	more.Rect = more.Rect.Sub(more.Rect.Min).Add(image.Pt(races.Rect.Min.X, words.Rect.Max.Y+widget.LineHeight/2))
	advanced.Rect = image.Rect(race.Rect.Min.X, race.Rect.Max.Y+widget.LineHeight/2, race.Rect.Max.X, more.Rect.Max.Y+widget.LineHeight/2)
	behind(d, around(d, a.Text(difficultyTitle), idFirstDifficulty, idLastDifficulty), around(d, a.Text(sizeTitle), idFirstSize, idLastSize), race, advanced, words)

	button(d, idCustomize).OnClick = func() {
		own := ownRace{race: newgame.StandardRace(min(races.Index, client.StandardRaces-1), a.Assets.Data)}
		if races.Index == client.StandardRaces {
			own = n.own[0]
		}
		w := client.NewRaceWizard(own.race, a.Assets.Data)
		var r *raceWizard
		r = a.runRaceWizard(w, false, own.file, func(saved bool) {
			if !saved {
				return
			}
			n.own = []ownRace{{w.Race, r.fileName}}
			races.Rows = append(races.Rows[:client.StandardRaces], client.Text(w.Race.Name[:]))
			races.Index = client.StandardRaces
		})
	}
	take := func() {
		n.difficulty = difficulty.Index
		n.settings, n.players = newgame.SimpleSettings(uint16(size.Index), n.difficulty, a.Assets.Data, &a.files.random)
		n.players[0] = newgame.Choice{Plays: newgame.PlaysStandardRace, Number: races.Index}
		if races.Index == client.StandardRaces {
			n.players[0] = newgame.Choice{Plays: newgame.PlaysOwnRace}
			n.own[0].file = "" // it is shown without the file
		} else {
			n.own = nil
		}
		a.Stack.Close(d)
	}
	button(d, idStart).OnClick = func() {
		take()
		n.askName(nil)
	}
	more.OnClick = func() {
		take()
		n.turnTo(1)
	}
	tutorial := button(d, idTutorial)
	tutorial.Disabled = !a.CanDo(CmdTutorial)
	tutorial.OnClick = func() {
		a.Stack.Close(d)
		a.Command(CmdTutorial)
	}
	a.showAt(d, newGamePlace)
}

// showParameters shows the settings of the open game on the same pages.
func (a *App) showParameters() {
	h := &a.Game.Game.Header
	n := &newGame{wizard: wizard{a: a, place: newGamePlace}, viewOnly: true, settings: newgame.Settings{
		Name: client.Text(h.GameName[:]), UniverseSize: h.UniverseSize, PlanetDensity: h.PlanetDensity, StartingDistance: h.StartingDistance,
		Options: h.Options(), VictoryConditions: h.VictoryConditions,
	}}
	n.turnTo(1)
}

func (n *newGame) turnTo(page int) {
	pages := [...]struct {
		id   string
		fill func(*widget.Dialog)
	}{1: {"390", n.universe}, 2: {"391", n.chosenPlayers}, 3: {"392", n.victory}}
	const title = 268
	text := title
	if n.viewOnly {
		text++
	}
	n.number = page
	d := n.open(pages[page].id, n.a.Text(text, page), n.leave)
	pages[page].fill(d)
	n.show(d)
}

func (n *newGame) leave(by int) {
	const needAPlayer = 385
	if by == pageCancel {
		n.close()
		return
	}
	switch {
	case n.number == 1 && !n.viewOnly:
		n.takeUniverse()
	case n.number == 2 && !n.viewOnly:
		if len(n.players) == 0 {
			n.a.Say(needAPlayer)
			return
		}
		n.shown = max(n.shown, 1)
		n.setYears()
	case n.number == 3:
		n.shown = 2
	}
	switch {
	case by == pageBack && n.number > 1:
		n.turnTo(n.number - 1)
	case by == pageFinish || n.number == 3:
		n.close()
		if !n.viewOnly {
			n.askName(func() { n.turnTo(1) })
		}
	default:
		n.turnTo(n.number + 1)
	}
}

// setYears: until the last page was seen, a larger universe takes longer.
func (n *newGame) setYears() {
	if n.shown < 2 {
		n.settings.SetVictory(engine.ConditionYears, int16(2*n.settings.UniverseSize))
	}
}

func (n *newGame) universe(d *widget.Dialog) {
	const longestTitle = 31
	const sizeTitle, densityTitle, distanceTitle = 449, 451, 452
	s := &n.settings
	size, density, distance := radios(d, idFirstSize), radios(d, idFirstDensity), radios(d, idFirstDistance)
	size.Choose(int(s.UniverseSize))
	density.Choose(int(s.PlanetDensity))
	distance.Choose(int(s.StartingDistance))
	title := field(d, idGameTitle)
	title.Limit = longestTitle
	title.SetText(s.Name)
	title.ReadOnly = n.viewOnly
	for id, option := range optionBoxes {
		b := check(d, id)
		b.Checked, b.Disabled = s.Options&option != 0, n.viewOnly
	}
	if n.viewOnly {
		for _, g := range []*widget.RadioGroup{size, density, distance} {
			for _, b := range g.Buttons {
				disable(b)
			}
		}
	}
	behind(d, around(d, n.a.Text(sizeTitle), idFirstSize, idLastSize), around(d, n.a.Text(densityTitle), idFirstDensity, idLastDensity),
		around(d, n.a.Text(distanceTitle), idFirstDistance, idLastDistance))
}

func (n *newGame) takeUniverse() {
	d, s := n.page, &n.settings
	s.UniverseSize, s.PlanetDensity, s.StartingDistance = uint16(radios(d, idFirstSize).Index), uint16(radios(d, idFirstDensity).Index), uint16(radios(d, idFirstDistance).Index)
	for id, option := range optionBoxes {
		if s.Options &^= option; check(d, id).Checked {
			s.Options |= option
		}
	}
	s.Name = field(d, idGameTitle).Text() // the file's name when it is empty
	n.setYears()
	if n.shown < 1 {
		// QUIRK: of more players that were chosen before, the last ones stay
		fresh := newgame.ChooseOpponents(s.UniverseSize, n.difficulty, &n.a.files.random)
		fresh[0] = n.players[0]
		n.players = append(fresh, n.players[min(len(fresh), len(n.players)):]...)
	}
}

// Names of the computer players, which the original has in its program.
var (
	computerKinds  = [...]string{"Robotoids", "Turindrones", "Automitrons", "Rototills", "Cybertrons", "Macinti", "Random"}
	computerLevels = [...]string{"Easy", "Standard", "Tough", "Expert", "Random"}
)

func (n *newGame) chosenPlayers(d *widget.Dialog) {
	const (
		top, step, mark = 6, 19, 14
		left            = 90
		caption, nobody = 604, 763
	)
	body := d.Body()
	for player := range engine.MaxPlayers {
		if n.viewOnly && player >= int(n.a.Game.Game.Header.PlayerCount) {
			break
		}
		y := body.Min.Y + top + player*step
		label := &widget.Label{Text: n.a.Text(caption, player+1) + ":", Style: widget.Style{Bold: true, Align: 2}}
		label.Rect = image.Rect(body.Min.X, y, body.Min.X+left-6, y+mark)
		diamond := newPlayerMark(func() []widget.MenuItem { return n.playerMenu(player) }, n.a.Stack)
		diamond.Rect = image.Rect(body.Min.X+left, y, body.Min.X+left+mark, y+mark)
		diamond.Disabled = n.viewOnly
		words := &area{draw: func(c *widget.Canvas, r image.Rectangle) {
			text, style := n.a.Text(nobody), bold
			switch {
			case n.viewOnly:
				text, style = n.knownPlayer(uint16(player))
			case player < len(n.players):
				text = n.choiceText(n.players[player])
			}
			c.TextIn(r, text, style)
		}}
		words.Rect = image.Rect(diamond.Rect.Max.X+6, y, body.Max.X, y+mark)
		d.Add(label, diamond, words)
	}
	d.Add(overMarks(d))
}

// knownPlayer is what the player knows about another one of the open game.
func (n *newGame) knownPlayer(player uint16) (string, widget.Style) {
	const unknown, isKnown = 518, 1
	p := &n.a.Game.Game.Players[player]
	if p.StatusFlags&isKnown == 0 {
		return n.a.Text(unknown), bold
	}
	name := n.a.Game.PlayerName(player, client.NameForm{Start: true, Plural: true, Article: true})
	if p.IsOut() {
		return name + " (Deceased)", widget.Style{Bold: true, Color: darkRed}
	}
	return name, bold
}

func (n *newGame) choiceText(c newgame.Choice) string {
	const random, expansion, theRace, raceAndFile, computer = 517, 519, 767, 768, 769
	switch {
	case c.Plays == newgame.PlaysComputer:
		return n.a.Text(computer, computerKinds[c.Number], computerLevels[c.Level])
	case c.Plays == newgame.PlaysOwnRace:
		own := &n.own[c.Number]
		if own.file != "" {
			if n.a.Settings.NoHostNames {
				return " " + own.file
			}
			return n.a.Text(raceAndFile, client.RaceName(&own.race, client.NameForm{Plural: true}), own.file)
		}
		return n.a.Text(theRace, client.RaceName(&own.race, client.NameForm{Plural: true}))
	case c.Number == newgame.RandomRace:
		return n.a.Text(random)
	case c.Number == newgame.ExpansionPlayer:
		return n.a.Text(expansion)
	}
	race := newgame.StandardRace(c.Number, n.a.Assets.Data)
	return n.a.Text(theRace, client.RaceName(&race, client.NameForm{Plural: true}))
}

// playerMenu lets the player choose who plays at a place.
func (n *newGame) playerMenu(player int) []widget.MenuItem {
	const (
		predefined, custom, computer, nobody, edit, fresh, open = 759, 760, 761, 762, 764, 765, 766
		random, expansion                                       = 517, 519
	)
	there := player < len(n.players)
	var now newgame.Choice
	if there {
		now = n.players[player]
	}
	plays := func(kind int) bool { return there && now.Plays == kind }
	set := func(c newgame.Choice) func() { return func() { n.setPlayer(player, c) } }
	name := func(race *engine.Player) string {
		return client.RaceName(race, client.NameForm{Start: true, Plural: true, Article: true})
	}

	var standards []widget.MenuItem
	last := false
	for k := range newgame.RandomRace {
		race := newgame.StandardRace(k, n.a.Assets.Data)
		c := newgame.Choice{Plays: newgame.PlaysStandardRace, Number: k}
		last = there && now == c
		standards = append(standards, widget.MenuItem{Text: name(&race), Action: set(c), Checked: last})
	}
	// QUIRK: these two have the mark of the race before them
	standards = append(standards, widget.MenuItem{Text: n.a.Text(random), Action: set(newgame.Choice{Plays: newgame.PlaysStandardRace, Number: newgame.RandomRace}), Checked: last},
		widget.MenuItem{Text: n.a.Text(expansion), Action: set(newgame.Choice{Plays: newgame.PlaysStandardRace, Number: newgame.ExpansionPlayer}), Checked: last})

	owns := []widget.MenuItem{{Text: n.a.Text(fresh), Action: func() {
		n.editRace(ownRace{race: newgame.StandardRace(0, n.a.Assets.Data)}, "", func(o ownRace) { n.addOwn(player, o) })
	}}, {Text: n.a.Text(open), Action: func() {
		n.a.chooseRaceFile(func(race engine.Player, file string) { n.addOwn(player, ownRace{race, file}) })
	}}}
	for k := range n.own {
		c := newgame.Choice{Plays: newgame.PlaysOwnRace, Number: k}
		owns = append(owns, widget.MenuItem{Text: name(&n.own[k].race), Action: set(c), Checked: there && now == c})
	}

	var kinds []widget.MenuItem
	for kind, kindName := range computerKinds {
		// QUIRK: the marks are those of the next predefined race and not of the computer player
		marked := plays(newgame.PlaysStandardRace) && now.Number == kind+1
		item := widget.MenuItem{Text: kindName, Checked: marked}
		for level, levelName := range computerLevels {
			item.Items = append(item.Items, widget.MenuItem{Text: levelName, Checked: marked && level == 0,
				Action: set(newgame.Choice{Plays: newgame.PlaysComputer, Number: kind, Level: level})})
		}
		kinds = append(kinds, item)
	}

	items := []widget.MenuItem{{Text: n.a.Text(predefined), Items: standards, Checked: plays(newgame.PlaysStandardRace)},
		{Text: n.a.Text(custom), Items: owns, Checked: plays(newgame.PlaysOwnRace)}}
	if plays(newgame.PlaysStandardRace) && now.Number < client.StandardRaces || plays(newgame.PlaysOwnRace) {
		items = append(items, widget.MenuItem{Text: n.a.Text(edit), Action: func() { n.edit(player) }})
	}
	items = append(items, widget.MenuItem{}, widget.MenuItem{Text: n.a.Text(computer), Items: kinds, Checked: plays(newgame.PlaysComputer)},
		widget.MenuItem{}, widget.MenuItem{Text: n.a.Text(nobody), Action: func() { n.players = n.players[:min(player, len(n.players))] }, Checked: !there})
	return items
}

// setPlayer fills the free places before a new player with the same choice. (Nobody at a place clears those behind.)
func (n *newGame) setPlayer(player int, c newgame.Choice) {
	for len(n.players) <= player {
		n.players = append(n.players, c)
	}
	n.players[player] = c
}

// addOwn keeps another own race for a player. A seventeenth one is lost, as in the original.
func (n *newGame) addOwn(player int, o ownRace) {
	if len(n.own) >= engine.MaxPlayers {
		return
	}
	n.own = append(n.own, o)
	n.setPlayer(player, newgame.Choice{Plays: newgame.PlaysOwnRace, Number: len(n.own) - 1})
}

func (n *newGame) editRace(o ownRace, password string, saved func(ownRace)) {
	w := client.NewRaceWizard(o.race, n.a.Assets.Data)
	w.Password = password
	var r *raceWizard
	r = n.a.runRaceWizard(w, false, o.file, func(ok bool) {
		if ok {
			saved(ownRace{w.Race, r.fileName})
		}
	})
}

// edit changes the race of a player: a predefined race becomes an own one, an own one is changed for all its players.
func (n *newGame) edit(player int) {
	c := n.players[player]
	if c.Plays == newgame.PlaysStandardRace {
		n.editRace(ownRace{race: newgame.StandardRace(c.Number, n.a.Assets.Data)}, "", func(o ownRace) { n.addOwn(player, o) })
		return
	}
	own := &n.own[c.Number]
	n.a.askPassword(own.race.Password, false, func(password string) {
		n.editRace(*own, password, func(o ownRace) { *own = o })
	}, nil)
}

func (n *newGame) victory(d *widget.Dialog) {
	const (
		firstBox, boxes = 291, 7
		firstText       = 921
		fast            = 5
	)
	s := &n.settings
	value := func(condition int) int {
		h := engine.GameHeader{UniverseSize: s.UniverseSize, VictoryConditions: s.VictoryConditions}
		return int(turn.ConditionValue(&h, condition))
	}
	d.Add(overMarks(d))
	body := d.Body()
	digit := bold.Width("8")
	condition := 0
	at := image.Point{}
	number := func(digits int, unit string) {
		k := condition
		condition++
		end := at.X + digits*digit + bold.Width(unit)
		words := &area{draw: func(c *widget.Canvas, r image.Rectangle) {
			c.TextIn(r, strconv.Itoa(value(k))+unit, widget.Style{Bold: true, Align: 2})
		}}
		words.Rect = image.Rect(at.X, at.Y, end, at.Y+widget.LineHeight+1)
		arrows := upDown(image.Pt(end+4, at.Y-3), func(by int) {
			if m := n.a.mouse; m.Shift || m.Ctrl {
				by *= fast
			}
			steps := int(s.VictoryConditions[k] & engine.ConditionValueMask)
			s.SetVictory(k, int16(steps+by))
		})
		arrows[0].Disabled, arrows[1].Disabled = n.viewOnly, n.viewOnly
		d.Add(words, arrows[0], arrows[1])
		at.X = end + 4 + 15 + 4
	}
	text := func(k int) {
		t := n.a.Text(k)
		l := &widget.Label{Text: t, Style: bold}
		l.Rect = image.Rect(at.X, at.Y, min(at.X+bold.Width(t)+2, body.Max.X), at.Y+widget.LineHeight+1)
		d.Add(l)
		at.X += bold.Width(t)
	}
	lines := [...]struct {
		digits, second int
		unit           string
	}{{3, 0, "%"}, {2, 1, ""}, {5, 0, ""}, {3, 0, "%"}, {3, 0, ""}, {3, 0, ""}, {3, 0, ""}, {1, 0, ""}, {3, 0, ""}}
	for line, l := range lines {
		if line < boxes {
			b := check(d, firstBox+line)
			k := condition
			b.Checked, b.Disabled = s.VictoryConditions[k]&engine.ConditionCounts != 0, n.viewOnly
			b.OnChange = func(on bool) { s.EnableVictory(k, on) }
			at = image.Pt(b.Rect.Max.X+2, b.Rect.Min.Y+(b.Rect.Dy()-widget.LineHeight)/2)
		} else { // the last two lines are below the boxes
			last := check(d, firstBox+boxes-1).Rect
			at = image.Pt(last.Min.X, last.Max.Y+6+(line-boxes)*3*widget.LineHeight/2)
		}
		text(firstText + 3*line)
		number(l.digits, l.unit)
		text(firstText + 3*line + 1)
		if l.second > 0 {
			number(l.second, "")
			text(firstText + 3*line + 2)
		}
	}
}

// askName asks for the name of the files and makes the game.
func (n *newGame) askName(cancelled func()) {
	n.a.chooseFile(fileChoice{title: "Game Name", name: "Game.xy", save: true, extension: "xy", filter: "xy", cancelled: cancelled, chosen: func(path string) {
		own := make([]engine.Player, len(n.own))
		for k := range own {
			own[k] = n.own[k].race
		}
		races, err := newgame.MakePlayers(n.players, own, n.a.Assets.Data, &n.a.files.random)
		if err != nil {
			n.a.sayError(err)
			return
		}
		base := filepath.Base(path)
		s := n.settings
		s.FileName = strings.TrimSuffix(base, filepath.Ext(base))
		if s.Name == "" {
			s.Name = s.FileName
		}
		n.a.createGame(filepath.Dir(path), s, races, func() { n.askName(cancelled) })
	}})
}

// playerMark is the blue mark in front of a player that opens a menu.
type playerMark struct {
	*widget.Button
	click *image.Point // of the mouse, while it is handled
}

// newPlayerMark makes one with a menu, which opens centred on the click, or below the mark without a mouse.
func newPlayerMark(items func() []widget.MenuItem, stack *widget.Stack) *playerMark {
	d := &playerMark{Button: widget.NewButton(image.Rectangle{}, "", nil)}
	d.OnClick = func() {
		if d.click != nil {
			widget.OpenMenuCentered(stack, *d.click, items())
		} else {
			widget.OpenMenu(stack, image.Pt(d.Rect.Min.X, d.Rect.Max.Y), items())
		}
	}
	return d
}

func (d *playerMark) Handle(s *widget.Stack, e widget.Event) bool {
	if e.Kind == widget.PointerUp && s.Compact == nil {
		d.click = &e.Pos
	}
	used := d.Button.Handle(s, e)
	d.click = nil
	return used
}

func (d *playerMark) Draw(c *widget.Canvas) {
	r := d.Rect
	half := min(r.Dx(), r.Dy()) / 2
	middle := r.Min.Add(image.Pt(half, half))
	for y := -half; y <= half; y++ {
		x := half - max(y, -y)
		c.Fill(image.Rect(middle.X-x, middle.Y+y, middle.X+x+1, middle.Y+y+1), widget.Black)
		if x > 0 {
			c.Fill(image.Rect(middle.X-x+1, middle.Y+y, middle.X+x, middle.Y+y+1), blue)
		}
	}
	if d.Focused() {
		c.Frame(r.Inset(-1), widget.Shadow, widget.Shadow)
	}
}

// chooseRaceFile lets the player choose a race file and reads it.
func (a *App) chooseRaceFile(chosen func(race engine.Player, file string)) {
	a.chooseFile(fileChoice{title: "Open Race", filter: raceFilter, chosen: func(path string) {
		if race, ok := a.readRace(path); ok {
			chosen(race, filepath.Base(path))
		}
	}})
}

// readRace reads a race file and says what is wrong with it.
func (a *App) readRace(path string) (engine.Player, bool) {
	data, err := readFile(path)
	if err != nil {
		a.sayFile(files.MsgDamaged, filepath.Base(path))
		return engine.Player{}, false
	}
	race, message, err := client.OpenRace(data, files.NewTables(a.Assets.Data))
	if err == nil {
		return race, true
	}
	if message == files.NoMessage {
		message = files.MsgNotAGame // the original says nothing about a file of another kind
	}
	a.sayFile(message, filepath.Base(path))
	return race, false
}

// seed starts the random generator of the program with the clock, as the original does.
func (f *gameFiles) seed(tables *files.Tables) {
	f.random.SeedFromTime(uint32(time.Now().UnixMilli()), tables.Data.Rules.RandomSeedValues)
}
