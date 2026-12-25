/*
Package ui is the window of the game, drawn with Ebitengine. It shows what
package client knows and decides nothing about orders itself.

How the parts fit together, for who adds a pane or a dialog:

  - App.Game is the open turn (nil without one), App.Assets the texts and
    pictures of the player's program, App.Settings what is remembered. App.ShowGame
    opens another turn. Everything runs in Update; a goroutine uses App.Do.
  - Commands. Menus, toolbar and keys only name a Command. Its handler has the
    functions run, enabled and checked and is set with a.handle(CmdX, handler{...})
    in one of the functions that registerCommands calls: viewCommands (view.go),
    orderCommands (orders.go), designCommands (designs.go), gameCommands (games.go)
    and reportCommands (reports.go). A command without a handler is grey.
    a.Command(CmdX) runs one from code.
  - Orders. A change is made by a method of client.Client, which changes the
    player's copy of the game and writes the log: take c.CopyFleet or c.CopyPlanet,
    change the copy and give it to c.SetFleet or c.SetPlanet, or use c.Do with a
    typed order of package files. Call a.Refresh() after it. What the rules of an
    order need goes into package client, with a test there.
  - Panes. mainwindow.go gives the interface pane: layout(r) and refresh().
    a.commandPane is the one at the left, a.messagePane the one for messages; the
    functions above replace the empty ones. A pane that wants keys has
    key(Event) (arrows, Enter, Page Up) or typed(rune) as well.
  - Dialogs. widget.FromTemplate(a.Assets.Data.Image.Dialog(id), a.Assets.Icon)
    makes the original's dialog; widget.Find[*widget.TextField](d, id) finds a
    control; set d.Default.OnClick and d.Cancel.OnClick, then d.Show(a.Stack).
    App.find in view.go is an example. Each dialog and pane has its own file.
    a.Say(text) and a.Ask(text, yes) show messages.
  - Painted areas. An area (pictures.go) is a widget made of a draw and a handle
    function, for what is not a control. The same file has the colours and box,
    drawShip, drawFleet, drawEmblem, drawGauge, drawFuel, drawCargo, Assets.part.
  - Pop-ups. a.explain(subject{...}, at) explains a thing of the game; the kinds of
    subject are in infopanel.go. a.thingMenu makes a menu of things at a place.
  - The map. a.main().scanner has center, intoView, flash and aim, with which the
    planet pane lets the player click on a target for packets or a route.
  - Tutorial. tutorialWatch looks at everything that a step can depend on whenever it changes. A window that only has
    to be looked at calls a.tutorialLooked when it closes; dialogs are recognised by Dialog.Template.
  - Windows beside the main window. Stack.Floats lie above everything and Stack.ShowBeside puts a window below the dialogs that
    open later; both leave the main window in use. a.placeOf and a.keepPlace remember
    where a window was.
  - Without a game the main window of a desktop is the title (title.go). App.CommandLine takes the options of the original
    (commandline.go); App.line is what is still to be done of them.
  - Phones and televisions (layout.go). The windows are the same ones and know nothing about it: widget.Compact shows
    each as a page. A painted widget says with Clickable whether a click on it does something, with Shape which
    part of its Rect it uses, and gets a page of controls from its children. Only the main window has a shape of its
    own there (layout_phone.go, layout_tv.go).
  - AI agents (agent.go). While the player has it switched on, the tools of package agent work on App.Game. They wait for
    App.Do and are refused while a dialog is open, so a dialog need not expect that something changes below it.
  - a.order(kind) lists the player's things for the keys n and p; the reports set it.
*/
package ui
