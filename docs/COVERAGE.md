# Test coverage

`make cover` runs all tests, with the golden games and with the packages counted across test programs, and then `tools/coverage`. That prints every
block of statements that no test ran and fails when one lies in a function that is not in the list below. It needs `STARS_DECOMP` and `STARS_EXE`.

A block goes into the list only when no test can reach it: it needs a window or a device, belongs to another system, or handles a state that
cannot come about. A test that only runs code and checks nothing is no reason to take a line out.

| Package | Statements run |
|--|--:|
| engine | 100 % |
| files | 100 % |
| ai | 100 % |
| host | 99.6 % (2 of 474) |
| internal/vectors | 100 % |
| turn | 99.98 % (1 of 5271 not run) |
| client | 99.98 % (1 of 4457) |
| newgame | 99.8 % (2 of 937) |
| gamedata | 99.8 % (1 of 405) |
| agent | 100 % |
| internal/mcp | 100 % |
| netplay | 99.1 % (7 of 767) |
| cmd/starshost | 98.2 % (2 of 113) |
| cmd/starsmcp | 96.5 % (2 of 57: `main` alone) |
| tools/coverage | 99.2 % (1 of 120) |
| tools/icon | 94.0 % (3 of 50) |
| tools | 83.0 % (8 of 47) |
| ui | 99.2 % (73 of 9013) |
| ui/widget | 100 % |
| mobile | 96.4 % (1 of 28) |
| ui/font | 80 % (1 of 5) |
| cmd/stars | 45.5 % (18 of 33: `main` alone) |

## Functions with blocks that no test runs

| Function | Why |
|--|--|
| `client.Client.SplitAll` | The error of moving one ship into a fleet that was made for it a line before cannot happen |
| `gamedata.values` | Reading numbers of fixed size out of a slice of their size cannot fail |
| `newgame.Create` | The error that no home worlds were found: 1000 rounds of wider limits always find them |
| `turn.flyTo` | The step that is rounded onto the target. `object_step_toward` of the original has the branch, but at least one light year is left then, and rounding moves by half a one at most |
| `netplay.DeriveKeys` | The key derivation of the standard library fails only in its FIPS mode |
| `netplay.PearDir` | The system does not know which program runs |
| `netplay.findBare` | The name of the program on Windows |
| `netplay.launchBare` | Pipes that cannot be made because the process has no file handles left |
| `host.OpenDir` | The current folder of the program is gone, for a relative name |
| `host.DirStore.List` | The folder goes away between opening it and reading it |
| `cmd/starshost.main` | Only starts `program.run`, which the tests call |
| `cmd/starsmcp.main` | Only starts `program.run`, which the tests call |
| `tools.main` | Only reads the command line and calls `fetch` |
| `netplay.BareHost` | The names of Windows and of Intel processors, run only there |
| `tools/coverage.main` | Only calls `run` |
| `tools/icon.main` | Only calls `run` |
| `newgame.ParseDefinition` | The races were looked at when they were read, so the second look cannot refuse one |
| `cmd/stars.main` | Only opens the window and starts the program |
| `mobile.Start` | Only hands the game to the view, which exists on Android alone |
| `ui.App.LayoutF` | Asks the monitor for its scale; the rest is `ui.App.arrange`, which the tests call |
| `ui.App.Update` | A file dropped onto the window that is not the program, and a window that is being closed. The tests call `dropped`, `showError` and `closeWindow` |
| `ui.deviceInput.Events` | Mouse, keys and touches of a real window |
| `ui.keyOf` | The letters of the keyboard's layout, which only a system with a window knows |
| `ui.NewAssets` | A picture that is missing or damaged: the program was checked by its checksum when it was imported |
| `ui.newSprites` | A picture that is missing or damaged: the program was checked by its checksum when it was imported |
| `ui.newScanner` | A picture that is missing or damaged: the program was checked by its checksum when it was imported |
| `ui.newInfoPanel` | The field to detonate is shown only for a minefield of the player, so the order is not refused |
| `ui.techPanel.fillYellow` | A picture that is missing or damaged: the program was checked by its checksum when it was imported |
| `ui.App.dialog` | A dialog, menu or text that is missing in the program: as above |
| `ui.App.find` | A dialog, menu or text that is missing in the program: as above |
| `ui.App.menus` | A dialog, menu or text that is missing in the program: as above |
| `ui.App.yearText` | A dialog, menu or text that is missing in the program: as above |
| `ui/font.parsed` | The font is part of this program and can be read |
| `ui.App.openBattlePlans` | The order that the window makes is always valid, so the client does not refuse it |
| `ui.App.changePassword` | The order that the window makes is always valid, so the client does not refuse it |
| `ui.App.createFromFile` | The folder of a file that was read a line before cannot be opened |
| `ui.App.openAsHost` | The password and the mark of a host file that was read a line before cannot be read |
| `ui.App.startServer` | The key derivation fails only in the FIPS mode; a connection over the internet needs the network program and the network (TestNetworkGameOverInternet, with STARS_NET_TESTS=1) |
| `ui.App.connectOr` | The key derivation fails only in the FIPS mode; a connection over the internet needs the network program and the network (TestNetworkGameOverInternet, with STARS_NET_TESTS=1) |
| `ui.netHosted.close` | The lines for a game over the internet: as above |
| `ui.netHosted.show` | The lines for a game over the internet: as above |
