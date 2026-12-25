package ui

import (
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/newgame"
)

// gameCommands is for files, new games, races and the host: it handles the
// commands from CmdNew to CmdSubmit, CmdOpenRecent, CmdRace, CmdParameters,
// CmdWait, CmdPassword and the commands to generate turns.
func gameCommands(a *App) {
	a.files = gameFiles{}
	a.files.seed(a.tables())
	idle := func() bool { return !a.files.busy }

	a.handle(CmdNew, handler{enabled: idle, run: a.newGameDialog})
	a.handle(CmdCustomRace, handler{enabled: idle, run: func() {
		a.runRaceWizard(client.NewRaceWizard(newgame.StandardRace(0, a.Assets.Data), a.Assets.Data), false, "", nil)
	}})
	a.handle(CmdOpen, handler{enabled: idle, run: a.openCommand})
	a.handle(CmdClose, handler{enabled: a.hasPlayer, run: func() { a.closeTurn(a.closeGame) }})
	a.handle(CmdSave, handler{enabled: a.hasPlayer, run: func() { a.save(false) }})
	a.handle(CmdSubmit, handler{enabled: a.withOthers, run: func() { a.save(true) }})
	for n := range 9 {
		a.handle(CmdOpenRecent+Command(n), handler{enabled: idle, run: func() { a.openRecent(n) }})
	}
	a.handle(CmdExit, handler{enabled: idle, run: func() { a.closeTurn(a.leaveProgram) }})
	a.handle(CmdRace, handler{enabled: a.inGame, run: func() {
		a.runRaceWizard(client.NewRaceWizard(*a.Game.Me(), a.Assets.Data), true, "", nil)
	}})
	a.handle(CmdParameters, handler{enabled: a.inGame, run: a.showParameters})
	a.handle(CmdWait, handler{enabled: a.withOthers, run: a.waitForTurn})
	a.handle(CmdPassword, handler{enabled: func() bool { return a.withOthers() || a.hasPlayer() && int32(a.Game.Me().Password) > 0 }, run: a.changePassword})
	for command, count := range map[Command]int{CmdGenerateKey: 1, CmdGenerate10: 10, CmdGenerate100: 100, CmdGenerate1000: 1000} {
		a.handle(command, handler{enabled: a.hasPlayer, run: func() { a.generate(count) }})
	}
	a.handle(CmdGenerate, handler{enabled: a.hasPlayer, run: func() {
		const isHosted = 98
		if a.forOnePerson() || a.files.net != nil { // a network game has no other host that could work on the files
			a.generate(1)
			return
		}
		a.Ask(isHosted, func() { a.generate(1) }) // only the menu asks
	}})
	a.handle(CmdNetHost, handler{enabled: idle, run: a.netHostDialog})
	a.handle(CmdNetJoin, handler{enabled: idle, run: a.netJoinDialog})
}

// leaveProgram ends the program and what runs behind it.
func (a *App) leaveProgram() {
	if a.files.net != nil {
		a.files.net.close()
	}
	if a.files.srv != nil {
		a.files.srv.close()
	}
	a.Quit()
}

// closeWindow is for the button of the window that closes it: the same as the command, but there is always a way out
// of the first screen. While a turn is made nothing happens.
func (a *App) closeWindow() {
	if a.Assets == nil {
		a.Quit()
		return
	}
	a.Command(CmdExit)
}
