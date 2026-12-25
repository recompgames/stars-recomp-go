# Desktop checklist

Every window and command of sections 2 to 20 of the specification of the user interface (`ui.md` of the decomp). `[x]` is there and has a test in
`ui` or `client`; `[ ]` is missing, with the reason. None of it has been compared with the running original side by side yet.

## Main window (2)

- [x] Toolbar, map, command pane, message window, info panel; first click selects, second click commands
- [x] Layouts Large, Medium and Small; dividers; caption; the selection and the message come back after loading
- [x] File: New, Custom Race Wizard, Open, Close, Save, Save And Submit, recent files 1–9, Exit
- [x] File: Host Network Game, Join Network Game (new, not in the original)
- [ ] File: Print Map — printing is left out (20.2); the item is grey
- [x] View: Toolbar, Find, Zoom (nine steps), Window Layout, Player Colors, Race, Game Parameters
- [x] Turn: Wait for New, Generate; F12, Ctrl+F12 and Shift+F12 for 10, 100 and 1000 years
- [x] Commands: Ship Design, Research, Battle Plans, Player Relations, Change Password
- [x] Report: Planets, Fleets, Enemy Fleets, Battles, F3 from one to the next, Score, Dump to Text File (universe, planets, fleets)
- [ ] Help: Introduction, Player's Guide (F1) — they open the original's Windows help file, which is not a part of the program; the items are grey
- [x] Help: Technology Browser, Tutorial, About (its button Order Info is left out: the original can no longer be ordered)
- [x] Keys without a menu item: `+` `-` `n` `p` `N` `P` `q` `r` `f` `1`–`6` `7` `8` `9` `0` `)` Backspace Delete `,` `.` Enter arrows Home End `[` `]` `v` Esc

## Files, turns and the host (3)

- [x] Title window with New, Open, Continue and Exit; the two buttons for network games below them are new; the original's line about its own distribution is left out by decision of the owner. On a phone and a television there is none
- [x] Options of the command line, as in `stars -g5 GAME.HST`; letters may stand together:
  - a file: open this turn, game to host or race; without an extension it is the game to host
  - `-a` the file is the definition of a new game: make it; `-g`*n* make *n* turns (up to 1000, one without a number); both end the program
  - `-b` *list*: a turn for each game of a text file; as in the original the last character of each line is cut off, so the lines must end with CR LF
  - `-c` the game that was played last; `-p` *password* (15 characters); `-h` ask for a password each time
  - `-dm` `-dp` `-df` write the text files of the universe, the planets and the fleets, and end
  - `-t` only when all have turned in, or when the turn is a new one; `-w` wait for the players or for the next turn
  - `-x` ended Windows and does nothing; a `/` instead of the `-` works only on Windows, because a path begins with it elsewhere
  - `-data` *folder* is new: where the settings and the copy of the original are. The exit code is 1 when `-g` has made a turn, as in the original
- [ ] Check of the registration — left out on purpose
- [x] Opening of turn, host and race files; password; asking to save; history; submitting
- [x] Host window: states of the players, Generate Now, Auto Generate, password, Human/AI/Inactive
- [x] Host window: hidden names (NoHostNames): `no_host_names` in `settings.json`, as the original has it only in its ini file

## Panes and dialogs (4–14)

- [x] 4 Info panel for planets, fleets, packets, wormholes, minefields and deep space
- [x] 6 Scanner: scale, six views, overlays, filters, selecting, menu of a place, measuring, adding, dragging and deleting waypoints, warp of a new leg, Find
- [ ] 6 Scanner: the edge of the circles (minefields, scanners) pixel for pixel — Windows itself draws them (`Ellipse` of GDI); how is not in the program, and there is no picture of the original to check against. Size, place and pattern are right
- [x] 7 Planet tiles
- [x] 8 Production dialog and production templates
- [x] 9 Cargo and ship transfer
- [x] 9 Arrow buttons that cannot be used are grey with a white edge
- [x] 10 Fleet tiles, waypoint tasks, transport sets, Rename, Merge, Split, Split All
- [x] 11 Ship and starbase designer
- [x] 12 Research dialog and technology browser
- [x] 13 Race wizard
- [x] 14 New game: simple dialog and the three pages

## Messages and reports (15, 16)

- [x] Previous, Next, Shift for first and last, Goto, View, Reply, title with the mark for unsaved changes
- [x] Check mark and magnifier for the filter; long messages scroll
- [x] Writing, changing and deleting comments to players
- [x] Four reports: sorting up and down and by kind of cargo, hiding and showing columns, scrolling, size and place kept, clicks on every column
- [x] Automatic items of a queue in italics, here, in the production tile and in the production dialog

## Player dialogs (17)

- [x] Battle plans, relations; opened from the fleet tile, the fleet gets the plan that is shown when the dialog closes
- [x] Scores: score sheet, victory conditions, chart with the menu of its title

## Battle viewer, pop-ups, tutorial (18, 19)

- [x] Board (two sizes), first, back, play, stop, forward, last, Shift and Ctrl, speed 1–5, beams and torpedoes, texts, menu of a square, design of a stack
- [x] Pop-ups: mineral, environment, colonists, mines, factories, resources, fleet, design, hull, part, player, place, text, quick orders
- [x] Tutorial: the game, its 36 years, the marked paragraph, warnings, Hide, Panic! (Redo Turn, Complete Turn), going on later, leaving
- [ ] Tutorial: button Hint — it opens the help file

## Help, printing, export, settings (20)

- [ ] 20.1 Help buttons of the dialogs — left out with the help file
- [ ] 20.2 Printing — left out; the release notes have to say so
- [x] 20.3 Text files of the universe, the planets and the fleets, short and detailed
- [x] 20.4 The settings that still make sense, in a file of the program's own; Stars.ini itself is not read
