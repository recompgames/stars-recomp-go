# Final review of the interface

Task: stars-recomp-go-kkk.43. The reviewer wrote none of the code and changed none. The faithfulness to the original is reviewed elsewhere
(`REVIEW_FAITHFUL.md`); this review looks for defects, dead ends, wrong values, lost data and use without a mouse.

## Commit and builds

- Desktop: commit 59ba9b3 with the uncommitted changes of 2026-12-25; the findings about the browser, F, the small window and the research dialog were
  tried again on commit 5eaf171 with uncommitted changes, while other people were still changing `ui`.
- macOS, arm64, Go 1.25. The program was the real `ui.App` in a real window. Its input came from a script (clicks, drags, wheel, keys, typed
  text) through the interface `ui.Input`, and the pictures were taken from the frames that it drew. So everything behind that interface was tried, and
  the code that reads the mouse, keyboard, fingers and remote control of a device was not.
- Phone and television: the same program with `App.SetDevice` and the sizes 800x360, 411x860 (phone) and 960x540 (television) in
  device-independent pixels. No APK was started in this review; the emulator checks are in the notes of tasks 36 and 37.
- All work was done on copies of games. No picture is in the repository.

## Desktop

One row for each of the 45 rows of `DESKTOP_CHECKLIST.md`.

| Row of the checklist | Result |
|---|---|
| Main window: toolbar, map, panes, clicks | works |
| Layouts, dividers, caption, selection after loading | works; at 1000 pixels the layout Large cuts the last button of the toolbar in half. Dividers not dragged |
| File: New to Exit, recent files | works; a name in a missing folder loses a new game: .66 |
| File: Host and Join Network Game | works in part, see Network: .62, .63 |
| File: Print Map | missing, by decision; grey |
| View menu | works; Toolbar, three layouts, Player Colors, Race, Parameters, smallest and largest zoom, Find |
| Turn: Wait for New, Generate, F12 | works; F9, F12 (10 years); Ctrl+F12 and Shift+F12 not pressed |
| Commands menu | works |
| Report menu, F3, Score, text files | works |
| Help: Introduction, Player's Guide | missing, by decision; grey |
| Help: Technology Browser, Tutorial, About | browser hides dialogs, Esc does not close it: .67; the version of this program is not shown: .73 |
| Keys without a menu item | works; F was wrong and is fixed (.53); not every key was pressed |
| Title window | works |
| Options of the command line | file, missing file, `-g`, `-g3`, `-p`, `-dpf` tried: work. The others not tried |
| Check of the registration | missing, by decision |
| Opening files, password, asking to save, history, submitting | works; messages without the name of the file: .65; damaged history not reported: .74 |
| Host window | works; Auto Generate and the password of the host not tried |
| Host window: hidden names | not tried |
| 4 Info panel | works for planets, fleets and deep space; packets, wormholes and minefields not selected |
| 6 Scanner | works; six views, filters, menu of a place, waypoints |
| 6 Scanner: edge of the circles | not judged here (faithfulness) |
| 7 Planet tiles | works |
| 8 Production dialog and templates | works; 40 entries at most, 1020 of one item |
| 9 Cargo and ship transfer | works; Enter after a click on an arrow moves one more: .68 |
| 9 Grey arrow buttons | works |
| 10 Fleet tiles | works; Enter in the amount field: .69; Merge by keyboard: .70 |
| 11 Designer | works; Done out of reach in the smallest window: .72; parts are placed only with the mouse, as in the original |
| 12 Research and browser | works; Enter does not press Done: .68 |
| 13 Race wizard | works, all six steps, negative points refused, password asked twice |
| 14 New game | works; .66, .68 |
| Messages: steps, Goto, View, Reply | works; Reply not tried |
| Filter, long messages | works; long messages not seen |
| Comments to players | writing works; changing and deleting not tried |
| Four reports | works |
| Automatic items in italics | works |
| Battle plans, relations | works |
| Scores | works; the chart was not looked at closely |
| Battle viewer | works; Ctrl and Shift, menu of a square not tried |
| Pop-ups | not each of them was opened |
| Tutorial | works: pages 1 to 19, years 2400 to 2405, Hide, Panic!, Complete Turn, leaving; a text in Panic! without its button: .73 |
| Tutorial: Hint | missing, by decision |
| 20.1 Help buttons | missing, by decision |
| 20.2 Printing | missing, by decision |
| 20.3 Text files | works |
| 20.4 Settings | works; kept after a new start |

First start without the original: empty field, missing file, folder, wrong file and right file were given to the import window. All answers are right; the
wording is raw (.73). There is no button to look for the file; it has to be typed or dropped.

Damaged games: cut turn file, garbage as universe, cut history, cut orders, a history file in the place of the orders, missing turn file, universe of another game. No crash.
A damaged orders file keeps the game from opening, as in the original, and the message does not tell which file (.65).

Old games of 20 to 60 years (golden games), opened as a player with many planets, one with 61 years in one file, one at zoom 25 % and 400 %: 55 to 60 frames
a second. A window of 3840x2160 drew 59.7 frames a second.

## Phone

Opened: menu, Orders, Summary, Messages, production, research, designer, new game, race wizard, planet report, host window, menu of a long press; one year made.

- Upright, Orders and Messages are wider than the screen; on its side production and research are enlarged up to four times: .71
- The title of the designer loses its ampersand: .73
- Orders that were not saved are lost when Android ends the app: known, .61

## TV

Opened with arrows, select and back only: map and cross, research, production, designer, new game, report, parameters.

- Production: Add, Remove, Item Up and Item Down lie on top of each other and cannot be read: .64
- Merge Fleets reaches only the first fleet: .70 (seen on the desktop with the same keys)

## Orders

Each action was done in the window, the turn saved, and the orders file read back.

| Action | Record in the file |
|---|---|
| Add waypoint | 4 |
| Change speed of a leg | 5 |
| Task of a waypoint | 5 |
| Transport with an amount | 5 |
| Delete waypoint | 3 |
| Repeat orders | 10 |
| Load colonists by hand | 1 |
| Split all | 24 and 23 for each ship |
| Move ships between fleets | 23 |
| Merge | 37 |
| Rename fleet | 44 |
| Battle plan of a fleet | 42 |
| New design | 27 |
| Change a design | 27 |
| Delete a design | 27, marked as deleted |
| New or changed battle plan | 30 |
| Delete a battle plan | 30, marked as deleted |
| Research field and share | 34 |
| Production queue, items up and down | 29 |
| Contribute only leftovers | 35 |
| Relations | 38 |
| Password | 36 |
| Default production template | 46, for a person; none for a computer player |
| Message to all players | comment |

Not done: detonating a minefield (43), kinds 2, 11 and 25.

## A whole game

New tiny game against two computer players, 32 years (2400 to 2432): one planet settled, two battles looked at, one invasion lost. Saved, closed, opened
again and continued several times; `starshost verify` found all files good in 2405 and 2427. No crash, nothing lost.

## Network

Two programs on one computer over the local network, two people and a computer player.

| Case | Result |
|---|---|
| Port 99999 | refused with a message |
| Code of a wrong form, wrong code | refused with a message; the code has to be typed again: .73 |
| Address without a host | raw error: .73 |
| No race chosen, wrong password | refused; the dialog stays |
| Join, submit, next year | works for a player who has missed no year |
| Join after a missed year, submit | **orders are dropped for ever, nobody is told**: .62 |
| Next year comes while orders are unsaved | the player is told and asked |
| Host stops, player submits, host comes back | told at first; after closing the game the orders are never sent: .63 |
| Export Turn, Import Orders | works; a wrong file is refused: .65 |
| Host closes the program | ends without asking; the port is free again |
| Internet without the network program | told that it is not installed |

## Not checked

- A real phone, a real television, a real mobile network, two computers, the connection over the internet
- The code between the device and `ui.Input`: mouse, keyboard, fingers, remote control, file pickers, dragging the edge of the window, dropping a file
- Windows and Linux
- A deadline of a network year that runs out; a race file with a password; every key and every pop-up; the rest of the tutorial after 2405
- `docs/images` holds pictures for the README made by somebody else; they were not a part of this review

Not confirmed: one run of `go test ./...` failed in `TestLastObjectAfterDetonation` of package `turn` while others were changing that package; the package passed when it was run again.

## Issues filed

| Issue | Priority | Title |
|---|---|---|
| .62 | 0 | A player who missed a year can never submit orders again |
| .63 | 1 | Orders submitted while the host is away are never sent after closing |
| .64 | 1 | Television: buttons of the production dialog on top of each other |
| .65 | 2 | Messages show marks instead of the file name |
| .66 | 2 | New game lost after a bad file name |
| .67 | 2 | Technology Browser hides dialogs, Esc |
| .68 | 2 | Enter on radio button, check box, arrow |
| .69 | 2 | Enter in the amount field |
| .70 | 2 | Merge Fleets without a mouse |
| .71 | 2 | Phone: sheets wider than the screen |
| .72 | 3 | Designer in the smallest window |
| .73 | 3 | Texts: version, ampersand, raw errors, help text, code |
| .74 | 3 | Damaged history file not reported |

## Verdict

**Not ready.** Blocking: .62 and .63 (orders of network games are lost), .64 (production on a television). Local games on the desktop are ready.
