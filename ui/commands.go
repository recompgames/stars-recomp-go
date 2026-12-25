package ui

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Command is what a menu entry, a key or a button does, by its number in the
// menu of the original.
type Command uint16

const (
	CmdNew           Command = 3800
	CmdCustomRace    Command = 129
	CmdOpen          Command = 3801
	CmdClose         Command = 113
	CmdSave          Command = 3802
	CmdSubmit        Command = 3803
	CmdPrintMap      Command = 213
	CmdExit          Command = 3810
	CmdToolbar       Command = 179
	CmdFind          Command = 4200
	CmdZoom25        Command = 3901 // eight more follow
	CmdLayoutLarge   Command = 130  // and medium and small
	CmdPlayerColors  Command = 2445
	CmdRace          Command = 156
	CmdParameters    Command = 158
	CmdWait          Command = 106
	CmdGenerate      Command = 105
	CmdGenerateKey   Command = 108 // F9
	CmdShipDesign    Command = 125
	CmdResearch      Command = 126
	CmdBattlePlans   Command = 2012
	CmdRelations     Command = 2014
	CmdPassword      Command = 270
	CmdPlanets       Command = 2301
	CmdFleets        Command = 2303
	CmdEnemyFleets   Command = 2304
	CmdBattles       Command = 2305
	CmdScore         Command = 95
	CmdDumpUniverse  Command = 85
	CmdDumpPlanets   Command = 84
	CmdDumpFleets    Command = 83
	CmdIntroduction  Command = 2498
	CmdGuide         Command = 257
	CmdBrowser       Command = 256
	CmdTutorial      Command = 2501
	CmdAbout         Command = 99
	CmdGenerate10    Command = 60010 // F12; from here on they are not in the menu
	CmdGenerate100   Command = 60100 // Ctrl+F12
	CmdGenerate1000  Command = 60200 // Shift+F12
	CmdNextReport    Command = 60001 // F3: the first report, the next one, or none
	CmdProduction    Command = 60002 // q
	CmdRename        Command = 60003 // r
	CmdOpenRecent    Command = 60020 // eight more follow: Settings.RecentFiles
	CmdNetHost       Command = 60030 // the two at the end of the file menu are new
	CmdNetJoin       Command = 60031
	CmdAgent         Command = 60032 // below them, but not on Android
	networkPlace             = 6     // in the file menu, before the first line
	recentFilesPlace         = 9     // of the first one in the file menu
)

// handler carries a command out. Without enabled it can always be used.
type handler struct {
	run              func()
	enabled, checked func() bool
}

// handle says what a command does. Each window does this for its own commands
// in the ...Commands function of its file.
func (a *App) handle(c Command, h handler) { a.commands[c] = h }

// CanDo tells whether a command has a handler and can be used now.
func (a *App) CanDo(c Command) bool {
	h, ok := a.commands[c]
	return ok && (h.enabled == nil || h.enabled())
}

// Command carries a command out, when it can be used now.
func (a *App) Command(c Command) {
	if a.CanDo(c) {
		a.commands[c].run()
	}
}

// inGame and severalPlayers are for handler.enabled.
func (a *App) inGame() bool { return a.Game != nil }

func (a *App) severalPlayers() bool { return a.Game != nil && a.Game.Game.Header.PlayerCount > 1 }

// registerCommands calls everyone who has commands.
func (a *App) registerCommands() {
	a.commands = map[Command]handler{CmdExit: {run: a.Quit}}
	viewCommands(a)
	orderCommands(a)
	designCommands(a)
	gameCommands(a)
	reportCommands(a)
	agentCommands(a)
}

// menus makes the menu of the original with the present state of the commands.
func (a *App) menus() []widget.MenuItem {
	source, err := a.Assets.Data.Image.Menu("STARSMENU")
	if err != nil {
		panic(err) // the program was checked when it was imported
	}
	menus := a.menuItems(source)
	files := &menus[0].Items
	var recent []widget.MenuItem
	for n, path := range a.Settings.RecentFiles {
		item := a.menuItem(CmdOpenRecent + Command(n))
		item.Text = "&" + strconv.Itoa(n+1) + " " + strings.ReplaceAll(filepath.Base(path), "&", "&&")
		recent = append(recent, item)
	}
	rest := (*files)[recentFilesPlace:]
	if len(recent) == 0 {
		rest = rest[1:] // no second line
	}
	*files = append(append((*files)[:recentFilesPlace:recentFilesPlace], recent...), rest...)
	hostGame, joinGame := a.menuItem(CmdNetHost), a.menuItem(CmdNetJoin)
	hostGame.Text, joinGame.Text = "&Host Network Game...", "&Join Network Game..."
	added := []widget.MenuItem{hostGame, joinGame}
	if _, ok := a.commands[CmdAgent]; ok {
		item := a.menuItem(CmdAgent)
		item.Text = "A&I Agent..."
		added = append(added, item)
	}
	*files = slices.Insert(*files, networkPlace, added...)
	return menus
}

func (a *App) menuItem(c Command) widget.MenuItem {
	item := widget.MenuItem{Action: func() { a.Command(c) }, Disabled: !a.CanDo(c)}
	if h := a.commands[c]; h.checked != nil {
		item.Checked = h.checked()
	}
	return item
}

func (a *App) menuItems(source []gamedata.MenuItem) []widget.MenuItem {
	var out []widget.MenuItem
	for _, m := range source {
		var item widget.MenuItem
		switch {
		case len(m.Items) > 0:
			item.Items = a.menuItems(m.Items)
		case m.Text != "":
			item = a.menuItem(Command(m.ID))
		}
		item.Text, item.Key, _ = strings.Cut(m.Text, "\t")
		if item.Key == "F3" {
			item.Key += " " // the key goes from one report to the next one
		}
		out = append(out, item)
	}
	return out
}
