package ui

import (
	"image"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// designCommands is for the ship designer, research, the technology browser,
// the battle plans and the relations: it handles CmdShipDesign, CmdResearch,
// CmdBrowser, CmdBattlePlans and CmdRelations.
func designCommands(a *App) {
	a.explainPart, a.explainDesign, a.browse = a.showPart, a.showDesign, a.browsePart
	a.handle(CmdShipDesign, handler{enabled: a.hasPlayer, run: a.openDesigner})
	a.handle(CmdResearch, handler{enabled: a.hasPlayer, run: a.openResearch})
	a.handle(CmdBattlePlans, handler{enabled: a.hasPlayer, run: a.openBattlePlans})
	a.handle(CmdRelations, handler{enabled: a.withOthers, run: a.openRelations})
	a.handle(CmdBrowser, handler{enabled: a.inGame, checked: func() bool { return a.browser != nil }, run: func() {
		if a.browser != nil {
			a.browser.close()
		} else {
			a.openBrowser()
		}
	}})
}

// The places of dialogs, in Settings.Extra. Some share one, as in the original.
const (
	findPlace       = "find_place"
	productionPlace = "production_place"
	templatePlace   = "template_place"
	transportPlace  = "transport_place"
	namePlace       = "name_place"
	mergePlace      = "merge_place"
	cargoPlace      = "cargo_place"
	scorePlace      = "score_place"
	battlePlace     = "battle_place"
	newGamePlace    = "new_game_place"
	racePlace       = "race_place"
	hostPlace       = "host_place"
)

// showAt shows a dialog where it was the last time, or in the middle, and keeps its place when it closes.
func (a *App) showAt(d *widget.Dialog, key string) {
	d.Show(a.Stack)
	if a.layout != layoutDesktop { // the others place dialogs themselves
		return
	}
	at := a.placeOf(key, d.Rect).Min
	widget.Move(d, onScreen(image.Rectangle{Min: at, Max: at.Add(d.Rect.Size())}, a.Stack.Size).Min.Sub(d.Rect.Min))
	a.Stack.OnClose(d, func() {
		a.keepPlace(key, d.Rect)
		a.SaveSettings()
	})
}
