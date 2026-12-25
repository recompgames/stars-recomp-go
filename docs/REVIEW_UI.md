# Final review of the interface

Task: stars-recomp-go-kkk.43. The reviewer wrote none of the code and changed none. The faithfulness to the original is reviewed elsewhere
(`REVIEW_FAITHFUL.md`); this review looks for defects, dead ends, wrong values, lost data and use without a mouse.

## Commit and builds

- Desktop: commit 59ba9b3 with the uncommitted changes of 2026-12-25; the findings about the browser, F, the small window and the research dialog were
  tried again on commit 5eaf171 with uncommitted changes, while other people were still changing `ui`.
- Re-check of the desktop and the network: commit eae09a1 with the uncommitted changes of 2026-12-25 (after issue .86). See Re-check. The tables below tell what
  the first review found; a number of an issue there does not mean that it is still open.
- macOS, arm64, Go 1.25. The program was the real `ui.App` in a real window. Its input came from a script (clicks, drags, wheel, keys, typed
  text) through the interface `ui.Input`, and the pictures were taken from the frames that it drew. So everything behind that interface was tried, and
  the code that reads the mouse, keyboard, fingers and remote control of a device was not.
- Phone and television: the same program with `App.SetDevice` and the sizes 800x360, 411x860 (phone) and 960x540 (television) in
  device-independent pixels. In the re-check the APK 0.0.0-dev for arm64-v8a ran on emulators: phone API 35, 1080x2400; television API 36, 1920x1080.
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

## Re-check

By hand, in the running program; the network rows with two programs with separate data folders on one computer.

| Issue | Result |
|---|---|
| .62 | passes: after 1 and after 3 missed years the player is told how many years were read, submits, and the host takes the orders; with 3 missed years the next year was made with them. Orders that come too late: the player is told |
| .63 | passes: submitted while the host was away, asked at Close, ended, started again, joined again: the host has the orders |
| .65 | passes: the messages name the file |
| .66 | passes: the missing folder is told and the name is asked again |
| .67 | passes: F8 opens above the browser, Esc closes the browser |
| .68 | passes |
| .69 | passes |
| .70 | passes: merged with arrows, Space and Enter |
| .72 | passes: Done can be reached in a window of 520x380 |
| .73 | only the version in About was looked at again; it is shown |
| .74 | a cut history is now refused with the name of the file |
| .76 | passes |
| .77 | passes |
| .78 | passes: the viewer opens with Play chosen, Space plays |
| .79 | in part: the pop-up of a part looks right; it was not measured, and the text for a hull that never takes the part was not seen |
| .80 | passes: the text stays, OK is grey during the wait |
| .81 | passes |
| .82 | passes |
| .83 | passes |
| .85 | in part: a file of zeros is refused; the race of the issue was not tried |

No new defect was found on the desktop. After joining again the waiting orders are sent without a word to the player; that is not counted as a defect.

The APK on the emulators, the phone by touch and the television with the keys of the remote control only. On both: program imported, File, New directly after it, tiny
game, played to 2403.

| Issue | Result |
|---|---|
| .61 | passes on both: order given, Home, app ended with `am kill`, started again: the game opens by itself with the order. On the television the mines and factories ordered before that were built |
| .64 | passes: the five buttons can be read; items added, moved up and accepted with the remote control |
| .71 | passes: upright, Orders and Messages fit the width of the screen; production is readable in both positions |
| .75 | passes, with a limit: the fields and their choice fit an upright screen, but the rest of the research dialog is reached only by moving the page sideways |
| .84 | passes: import, then New at once; dialogs and pictures are whole. The damage depended on chance, so this alone does not prove the cause gone; the tests of the issue do |
| .87 | passes: Messages turned both ways keeps its text and its place |

New: the message with the folder for the program is cut off on a television (.91; the release notes name the folder), and the completion text of the production
dialog is cut on an upright phone (.92).

Both were repaired and looked at on the emulators afterwards, by the one who repaired them:

- .91: the folder stands in a window that stays until select or back closes it; a program that is in the folder already is taken without a message.
- .92: the text has a second line, on the phone in both positions and on the television.
- .93, found by that check: on a phone the queue of the Production tile covered the buttons Change, Clear and Route. Repaired, and seen for a planet; for the
  lists of a fleet there is only a test.

Short taps (below 0.1 seconds) were often lost while the emulator drew in software, at about 9 frames a second. With the graphics of the computer it drew 60, and
20 of 20 taps of 40 and 90 milliseconds arrived. So a very slow device may lose quick taps.

## Not checked

- Phone and television: network games, the tutorial, importing and sharing game files on the emulators; the packages for other processors
- A real phone, a real television, a real mobile network, two computers, the connection over the internet
- On the desktop, the code between the device and `ui.Input`: mouse, keyboard, dragging the edge of the window, dropping a file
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
| .91 | 2 | Television: the folder for the program file is cut off in the message |
| .92 | 3 | Phone, upright: completion text of the production dialog cut |
| .93 | 1 | Phone: the queue covers the buttons of the Production tile |

All are closed.

## Verdict

**Ready.** No defect is open from this review, and none that loses data, gives a wrong result or blocks play is known to this review.

- Desktop (macOS): ready, for local games and games over the local network.
- Phone and television: ready as far as emulators can show.

This does not cover what is listed under Not checked, above all real devices, Windows and Linux.
