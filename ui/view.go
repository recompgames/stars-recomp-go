package ui

import (
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// viewCommands is for the view menu.
func viewCommands(a *App) {
	a.handle(CmdToolbar, handler{enabled: a.inGame, checked: func() bool { return a.Settings.Toolbar }, run: func() {
		a.Settings.Toolbar = !a.Settings.Toolbar
		a.rearrange()
	}})
	a.handle(CmdFind, handler{enabled: a.inGame, run: a.find})
	for n := client.Zoom25; n <= client.Zoom400; n++ {
		a.handle(CmdZoom25+Command(n-client.Zoom25), handler{enabled: a.inGame, checked: func() bool { return a.Settings.ScanZoom == n },
			run: func() { a.main().setZoom(n) }})
	}
	for n := range 3 {
		a.handle(CmdLayoutLarge+Command(n), handler{enabled: a.inGame, checked: func() bool { return a.Settings.Layout == n }, run: func() {
			a.Settings.Layout = n
			a.rearrange()
		}})
	}
	a.handle(CmdPlayerColors, handler{enabled: a.inGame, checked: func() bool { return a.Settings.PlayerColors }, run: func() {
		a.Settings.PlayerColors = !a.Settings.PlayerColors
		a.SaveSettings()
		a.Refresh()
	}})
}

// rearrange puts the panes to new places after a change of the settings.
func (a *App) rearrange() {
	a.main().resize(a.Stack.Size)
	a.SaveSettings()
}

// find asks for the name of a planet or a fleet and goes there.
func (a *App) find() {
	const (
		nameBox  = 268
		longest  = 39
		notFound = 520
	)
	template, err := a.Assets.Data.Image.Dialog("4202")
	if err != nil {
		panic(err) // the program was checked when it was imported
	}
	d := widget.FromTemplate(template, a.Assets.Icon)
	name := widget.Find[*widget.TextField](d, nameBox)
	name.Limit = longest
	d.Cancel.OnClick = func() { a.Stack.Close(d) }
	d.Default.OnClick = func() {
		if !a.Game.Find(name.Text()) {
			a.Say(notFound)
			return
		}
		a.Stack.Close(d)
		m := a.main()
		m.scanner.intoView(a.Game.Place.At)
		m.scanner.flash()
		a.Refresh()
	}
	a.showAt(d, findPlace)
	a.Stack.SetFocus(name)
}
