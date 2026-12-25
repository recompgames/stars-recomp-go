package ui

import (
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

// showAt shows a dialog where it was the last time, or in the middle. Give keepPlace the same key when it closes.
func (a *App) showAt(d *widget.Dialog, key string) {
	d.Show(a.Stack)
	widget.Move(d, a.placeOf(key, d.Rect).Min.Sub(d.Rect.Min))
}
