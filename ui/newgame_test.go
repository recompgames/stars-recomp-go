package ui

import (
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// entry finds a line of a menu by the texts on the way to it.
func entry(t *testing.T, items []widget.MenuItem, path ...string) *widget.MenuItem {
	t.Helper()
	for n := range items {
		if strings.ReplaceAll(items[n].Text, "&", "") == strings.ReplaceAll(path[0], "&", "") {
			if len(path) == 1 {
				return &items[n]
			}
			return entry(t, items[n].Items, path[1:]...)
		}
	}
	t.Fatalf("no %q in %+v", path[0], items)
	return nil
}

// ofType lists the parts of the dialog at the top that have this type.
func ofType[W widget.Widget](t *testing.T, a *App) (out []W) {
	t.Helper()
	for _, w := range top(t, a).Kids {
		if found, ok := w.(W); ok {
			out = append(out, found)
		}
	}
	return out
}

// menuOf opens the menu of a player on the second page.
func menuOf(t *testing.T, a *App, player int) []widget.MenuItem {
	t.Helper()
	ofType[*playerMark](t, a)[player].OnClick()
	m, ok := a.Stack.Top().(*widget.Menu)
	if !ok {
		t.Fatalf("no menu but %T", a.Stack.Top())
	}
	a.Stack.Close(m)
	return m.Items
}

func page(t *testing.T, a *App, by int) { t.Helper(); button(top(t, a), pageButtons[by]).OnClick() }

func TestAdvancedNewGame(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdNew)
	a.Stack.Close(a.Stack.Top())
	a.Command(CmdNew)
	button(top(t, a), idAdvanced).OnClick()
	d := top(t, a)
	expect(t, a, a.Text(268, 1))
	radios(d, idFirstSize).Choose(0)
	radios(d, idFirstDensity).Choose(3)
	field(d, idGameTitle).SetText("A Title")
	check(d, 1019).Checked = true
	page(t, a, pageNext)
	expect(t, a, a.Text(268, 2))
	page(t, a, pageBack)
	if d = top(t, a); radios(d, idFirstDensity).Index != 3 || field(d, idGameTitle).Text() != "A Title" || !check(d, 1019).Checked {
		t.Error("the first page has forgotten something")
	}
	page(t, a, pageNext)

	// nobody at the first place clears all
	const nobody, computer, predefined, custom, edit, fresh = 762, 761, 759, 760, 764, 765
	entry(t, menuOf(t, a, 0), a.Text(nobody)).Action()
	page(t, a, pageNext)
	says(t, a, a.Text(385), "OK")
	entry(t, menuOf(t, a, 2), a.Text(computer), "Cybertrons", "Expert").Action() // and the two before
	entry(t, menuOf(t, a, 0), a.Text(predefined), a.Text(517)).Action()
	entry(t, menuOf(t, a, 1), a.Text(predefined), "The Silicanoids").Action()
	expect(t, a, a.Text(517), a.Text(769, "Cybertrons", "Expert"), a.Text(763))
	items := menuOf(t, a, 1)
	if !entry(t, items, a.Text(predefined), "The Silicanoids").Checked || entry(t, items, a.Text(nobody)).Checked || !entry(t, menuOf(t, a, 5), a.Text(nobody)).Checked {
		t.Error("the marks of the menu are wrong")
	}

	// an own race from a predefined one, which is then changed
	entry(t, items, a.Text(edit)).Action()
	page(t, a, pageCancel)
	entry(t, menuOf(t, a, 1), a.Text(edit)).Action()
	field(top(t, a), idRaceName).SetText("Mine")
	field(top(t, a), idPluralName).SetText("Mines")
	page(t, a, pageFinish)
	write(t, a, "mine")
	push(t, a, "Save")
	expect(t, a, a.Text(768, "Mines", "mine.r1"))
	entry(t, menuOf(t, a, 1), a.Text(edit)).Action()
	field(top(t, a), idPluralName).SetText("Ours")
	field(top(t, a), idPassword).SetText("pw")
	page(t, a, pageFinish)
	field(top(t, a), idPasswordText).SetText("pw")
	top(t, a).Default.OnClick()
	push(t, a, "Save")
	says(t, a, "mine.r1 already exists", "Yes")
	expect(t, a, a.Text(768, "Ours", "mine.r1"))
	entry(t, menuOf(t, a, 0), a.Text(custom), "The Ours").Action()
	// the race is read again from its file, with its password
	entry(t, menuOf(t, a, 2), a.Text(custom), a.Text(766)).Action()
	write(t, a, "mine.r1")
	push(t, a, "Open")
	if d := top(t, a); d.Cancel != nil && len(ofType[*playerMark](t, a)) == 0 {
		field(d, idPasswordText).SetText("pw")
		d.Default.OnClick()
	}
	if n := len(ofType[*playerMark](t, a)); n != engine.MaxPlayers {
		t.Fatalf("%d places: %q", n, written(a))
	}
	entry(t, menuOf(t, a, 3), a.Text(custom), a.Text(fresh)).Action()
	page(t, a, pageCancel)
	entry(t, menuOf(t, a, 1), a.Text(predefined), a.Text(519)).Action()
	expect(t, a, a.Text(519))
	entry(t, menuOf(t, a, 1), a.Text(computer), "Robotoids", "Easy").Action()

	page(t, a, pageNext)
	expect(t, a, a.Text(268, 3), "30")
	years := ofType[*arrowButton](t, a)
	a.mouse.Shift = true
	years[len(years)-4].OnClick()
	a.mouse.Shift = false
	page(t, a, pageBack)
	page(t, a, pageBack)
	page(t, a, pageFinish)
	push(t, a, "Cancel") // back to the first page
	expect(t, a, a.Text(268, 1))
	page(t, a, pageFinish)
	write(t, a, "Big")
	push(t, a, "Save")
	until(t, a, "the new game", idle(a))
	h := mustOpenHost(t, a, folder, "Big")
	if name, err := h.Name(); err != nil || name != "A Title" {
		t.Error(name, err)
	}
	all, err := h.Status()
	if err != nil || len(all) != 3 || all[0].Computer || !all[1].Computer || all[2].Computer || all[0].Password == 0 {
		t.Errorf("%+v, %v", all, err)
	}
	expect(t, a, "2401") // two people: the window of the host
	top(t, a).Cancel.OnClick()

	// the settings of the open game
	a.askedPassword("pw")
	a.openPath(filepath.Join(folder, "Big.m1"))
	if a.Game == nil {
		t.Fatalf("no game: %q", written(a))
	}
	a.Command(CmdParameters)
	expect(t, a, a.Text(269, 1))
	d = top(t, a)
	if !field(d, idGameTitle).ReadOnly || !check(d, 1019).Checked || !check(d, 1019).Disabled || radios(d, idFirstDensity).Index != 3 {
		t.Error("the first page of the open game")
	}
	page(t, a, pageNext)
	expect(t, a, a.Text(518)) // the others are not known
	if marks := ofType[*playerMark](t, a); len(marks) != 3 || !marks[0].Disabled {
		t.Error("players", len(marks))
	}
	other := &a.Game.Game.Players[1]
	other.StatusFlags |= 1
	name := a.Game.PlayerName(1, client.NameForm{Start: true, Plural: true, Article: true})
	expect(t, a, name)
	other.TurnFlags |= engine.PlayerTurnOut
	expect(t, a, name+" (Deceased)")
	page(t, a, pageNext)
	page(t, a, pageFinish)
	onlyWindow(t, a)
	a.Command(CmdRace)
	expect(t, a, a.Text(267, 1))
	for range 5 {
		page(t, a, pageNext)
		written(a)
	}
	page(t, a, pageFinish)
	onlyWindow(t, a)
}

// askedPassword makes the program know a password as if it had been typed.
func (a *App) askedPassword(text string) {
	a.files.passwords.hash, a.files.passwords.text = engine.PasswordHash(client.Bytes(text)), text
}

func TestOwnRaceInSimpleGame(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdNew)
	button(top(t, a), idCustomize).OnClick()
	page(t, a, pageCancel)
	button(top(t, a), idCustomize).OnClick()
	field(top(t, a), idRaceName).SetText("Mine")
	field(top(t, a), idPluralName).SetText("Mines")
	page(t, a, pageFinish)
	write(t, a, "mine")
	push(t, a, "Save")
	races := widget.Find[*widget.DropDown](top(t, a), idRaceList)
	if races.Index != client.StandardRaces || races.Rows[races.Index] != "Mine" {
		t.Errorf("the list has %q", races.Rows)
	}
	button(top(t, a), idCustomize).OnClick()
	page(t, a, pageCancel)
	radios(top(t, a), idFirstSize).Choose(0)
	button(top(t, a), idStart).OnClick()
	write(t, a, "One")
	push(t, a, "Save")
	until(t, a, "the new game", idle(a))
	if a.Game == nil || client.Text(a.Game.Me().Name[:]) != "Mine" {
		t.Fatal("the game has another race")
	}
	// the same name again replaces the game
	a.Command(CmdNew)
	button(top(t, a), idStart).OnClick()
	write(t, a, "One")
	push(t, a, "Save")
	says(t, a, "One.xy already exists", "No")
	push(t, a, "Save")
	says(t, a, "One.xy already exists", "Yes")
	until(t, a, "the new game", idle(a))
	if name := client.Text(a.Game.Me().Name[:]); name != "Humanoid" {
		t.Error("the race of the second game is", name)
	}
}

func TestVictoryPage(t *testing.T) {
	a, _ := newProgram(t)
	n := &newGame{wizard: wizard{a: a}}
	n.settings, n.players = newgame.SimpleSettings(0, 0, a.Assets.Data, &a.files.random)
	n.turnTo(3)
	box := check(top(t, a), 291)
	box.OnChange(false)
	if n.settings.VictoryConditions[0]&engine.ConditionCounts != 0 {
		t.Error("the condition still counts")
	}
	before := n.settings.VictoryConditions
	arrows := ofType[*arrowButton](t, a)
	arrows[0].OnClick()
	arrows[3].OnClick()
	if got := n.settings.VictoryConditions; got[0] != before[0]+1 || got[1] != before[1]-1 {
		t.Errorf("%v after %v", got, before)
	}
	page(t, a, pageCancel)
	onlyWindow(t, a)
	for range engine.MaxPlayers + 1 {
		n.addOwn(0, ownRace{})
	}
	if len(n.own) != engine.MaxPlayers {
		t.Error("own races", len(n.own))
	}
}

func TestRacePages(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdCustomRace)
	d := top(t, a)
	races := radios(d, idFirstRace)
	races.Choose(client.RandomRace)
	races.OnChange(client.RandomRace)
	if !button(d, pageButtons[pageNext]).Disabled {
		t.Error("a random race has more pages")
	}
	races.Choose(2)
	races.OnChange(2)
	if name := field(d, idRaceName).Text(); name != "Insectoid" {
		t.Error("the name is", name)
	}
	expect(t, a, "Advantage", "Points Left")
	arrows := ofType[*arrowButton](t, a)
	arrows[1].OnClick()
	arrows[0].OnClick()
	field(d, idPassword).SetText("a")
	page(t, a, pageNext)

	d = top(t, a)
	if radios(d, 271).Index != engine.TraitWarMonger {
		t.Error("the trait of the Insectoids is", radios(d, 271).Index)
	}
	radios(d, 271).Choose(engine.TraitJackOfAllTrades)
	radios(d, 271).OnChange(engine.TraitJackOfAllTrades)
	written(a)
	page(t, a, pageNext)
	d = top(t, a)
	check(d, 292).OnChange(true)
	expect(t, a, a.Text(302+1))
	check(d, 292).OnChange(false)
	page(t, a, pageNext)

	// the environment: buttons, the mouse and growth
	d = top(t, a)
	written(a)
	bars := ofType[*area](t, a)
	bars = slices.DeleteFunc(bars, func(b *area) bool { return b.handle == nil })
	bar := bars[2] // the Insectoids are immune to gravity and live at every temperature
	before := written(a)
	for _, e := range []widget.Event{{Kind: widget.PointerMove}, {Kind: widget.PointerDown}, {Kind: widget.PointerMove}, {Kind: widget.PointerUp}} {
		e.Pos = image.Pt((bar.Rect.Min.X+bar.Rect.Max.X)/2, bar.Rect.Min.Y+3)
		bar.handle(a.Stack, e)
	}
	if slices.Equal(before, written(a)) {
		t.Error("the range is not dragged")
	}
	check(d, 292).OnChange(true)
	expect(t, a, "N/A")
	check(d, 292).OnChange(false)
	arrows = ofType[*arrowButton](t, a)
	arrows[len(arrows)-1].OnClick()
	before = written(a)
	a.mouse.Shift = true
	arrows[4].OnClick()
	push(t, a, ">>     <<")
	push(t, a, "<<     >>")
	a.mouse.Shift = false
	if slices.Equal(before, written(a)) {
		t.Error("the buttons do nothing")
	}
	page(t, a, pageNext)
	d = top(t, a)
	arrows = ofType[*arrowButton](t, a)
	for range 20 {
		arrows[3].OnClick()
	}
	check(d, 291).OnChange(true)
	written(a)
	page(t, a, pageNext)
	d = top(t, a)
	for n := range engine.TechFields {
		radios(d, 271+3*n).Choose(0)
		radios(d, 271+3*n).OnChange(0)
	}
	check(d, 291).OnChange(true)
	expect(t, a, a.Text(84)+" Research")
	page(t, a, pageBack)
	page(t, a, pageNext)
	for n := range engine.TechFields {
		radios(top(t, a), 271+3*n).OnChange(2)
	}
	page(t, a, pageFinish)
	tooMany, _, _ := strings.Cut(a.Assets.Text(1286), "%")
	says(t, a, tooMany, "OK")
}

func TestSaveRace(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdCustomRace)
	field(top(t, a), idPassword).SetText("a")
	page(t, a, pageFinish)
	top(t, a).Cancel.OnClick()
	page(t, a, pageFinish)
	field(top(t, a), idPasswordText).SetText("a")
	top(t, a).Default.OnClick()
	write(t, a, "x.r1")
	readOnly(t, folder)
	push(t, a, "Save")
	writable(t, folder)
	says(t, a, a.Text(263), "OK")
	expect(t, a, a.Text(266, 1))
	page(t, a, pageFinish)
	field(top(t, a), idPasswordText).SetText("a")
	top(t, a).Default.OnClick()
	write(t, a, "own")
	push(t, a, "Save")
	onlyWindow(t, a)
	path := filepath.Join(folder, "own.r1")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	race, _, err := client.OpenRace(data, a.tables())
	if err != nil || race.Password != engine.PasswordHash([]byte("a")) || client.Text(race.Name[:]) != "Humanoid" {
		t.Errorf("%q, %v", client.Text(race.Name[:]), err)
	}
	a.openPath(path)
	field(top(t, a), idPasswordText).SetText("a")
	top(t, a).Default.OnClick()
	if got := field(top(t, a), idPassword).Text(); got != "a" {
		t.Error("the password of the opened race is", got)
	}
	page(t, a, pageCancel)
	onlyWindow(t, a)
}

func TestRangeButtonsWidth(t *testing.T) {
	a, _ := newProgram(t)
	r := a.runRaceWizard(client.NewRaceWizard(newgame.StandardRace(0, a.Assets.Data), a.Assets.Data), false, "", nil)
	r.turnTo(pageEnvironment)
	d := top(t, a)
	count := 0
	for _, b := range ofType[*widget.Button](t, a) {
		if b.Text == "<<     >>" || b.Text == ">>     <<" {
			if count++; b.Rect.Dx() != 57 {
				t.Errorf("%q is %d wide", b.Text, b.Rect.Dx())
			}
			for n := range 3 {
				if b.Rect.Overlaps(check(d, 291+n).Rect) {
					t.Errorf("%q lies over a check box", b.Text)
				}
			}
		}
	}
	if count != 6 {
		t.Error(count, "buttons")
	}
	for n := range 3 {
		const mark = 17 // before the text
		b := check(d, 291+n)
		if text := strings.ReplaceAll(b.Text, "&", ""); mark+(widget.Style{}).Width(text) > b.Rect.Dx() {
			t.Errorf("%q does not fit into %d", text, b.Rect.Dx())
		}
	}
}

func TestPlayerMenuIsCentred(t *testing.T) {
	a, in := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	a.openPath(filepath.Join(folder, "Three.hst"))
	centred := func(where string, mark *playerMark) {
		t.Helper()
		at := middle(mark.Rect).Add(image.Pt(2, 1))
		in.press(t, a, widget.Event{Pos: at})
		m, ok := a.Stack.Top().(*widget.Menu)
		if !ok {
			t.Fatalf("%s: no menu but %T", where, a.Stack.Top())
		}
		half := m.Rect.Dx() / 2
		if want := max(0, at.X-half); m.Rect.Min != image.Pt(want, at.Y) {
			t.Errorf("%s: the menu is at %v for a click at %v", where, m.Rect, at)
		}
		a.Stack.Close(m)
		mark.OnClick() // without a mouse
		if got := a.Stack.Top().Common().Rect.Min; got != image.Pt(mark.Rect.Min.X, mark.Rect.Max.Y) {
			t.Errorf("%s: by the keyboard the menu is at %v", where, got)
		}
		a.Stack.Close(a.Stack.Top())
	}
	marks := ofType[*playerMark](t, a)
	body := top(t, a).Body()
	for n, m := range marks { // TestHostRows
		if got := m.Rect.Min.Sub(body.Min).Y; got != 48+17*n {
			t.Errorf("player %d is at %d", n+1, got)
		}
	}
	centred("host", marks[1])
	top(t, a).Cancel.OnClick()
	a.Command(CmdNew)
	button(top(t, a), idAdvanced).OnClick()
	page(t, a, pageNext)
	centred("new game", ofType[*playerMark](t, a)[2])
}

func TestNewGameBadFolder(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdNew)
	button(top(t, a), idAdvanced).OnClick()
	radios(top(t, a), idFirstSize).Choose(0)
	radios(top(t, a), idFirstDensity).Choose(3)
	page(t, a, pageFinish)
	write(t, a, filepath.Join("no", "such.xy"))
	push(t, a, "Save")
	says(t, a, "there is no folder", "OK")

	// a game that cannot be written: the question comes again too
	ofType[*widget.TextField](t, a)[0].SetText("One")
	readOnly(t, folder)
	push(t, a, "Save")
	until(t, a, "the message", idle(a))
	push(t, a, "OK")
	writable(t, folder)
	write(t, a, "Two")
	push(t, a, "Save")
	until(t, a, "the new game", idle(a))
	if a.Game == nil {
		t.Fatalf("no game: %q", written(a))
	}
	if h := &a.Game.Game.Header; h.UniverseSize != 0 || h.PlanetDensity != 3 || findFile(folder, "Two", "xy") == "" {
		t.Errorf("the settings are lost: %+v", h)
	}
}

func TestFailedGameKeepsOld(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	a.Command(CmdSave)
	all := func() string {
		var out strings.Builder
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(filepath.Join(folder, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out.WriteString(e.Name() + ":" + string(data))
		}
		return out.String()
	}
	before := all()
	again := func() {
		a.Command(CmdNew)
		button(top(t, a), idStart).OnClick()
		write(t, a, "Tiny")
		push(t, a, "Save")
		says(t, a, "Tiny.xy already exists", "Yes")
		until(t, a, "the end", idle(a))
	}
	readOnly(t, folder)
	again()
	push(t, a, "OK")
	push(t, a, "Cancel")
	writable(t, folder)
	if all() != before || a.Game == nil || a.GameName != "Tiny.m1" {
		t.Error("the old game is changed or closed")
	}
	if again(); all() == before || findFile(folder, "Tiny", "x1") != "" {
		t.Error("the old game is not replaced")
	}
}
