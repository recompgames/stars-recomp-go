# Review: is the desktop interface the original's?

**No running screens were compared.** The original stops at its dialog for the serial number, and by decision of the owner (2026-12-25) nothing was done
to get past it. This review compares the Go code with the C version of the original, the original's own dialog templates, menus, accelerators and texts, and
`ui.md`. What only a picture can show (colours as they appear, spacing, how texts fall) is not proven here.

## Commit and builds

- Port: commit 59ba9b3, with changes of other work in the tree (among them `ui/title.go`, `ui/designer.go`, `ui/input.go`, `ui/opengame.go`, `ui/reports.go`, `ui/widget`).
- Decomp: commit 15d7227. Its few pictures (`re/frames`) show the title, New Game, the first advanced page, the first page of the race wizard and the
  file dialog. They come from the decomp's own runtime, which draws frames and controls itself; there is none of the main window with a game.
- Three suspected differences were also run in a throwaway test outside the repository: the key F, Turn > Generate with others, the view of the scores.

## States

How the C was compared: **full** = the C and the Go of this window were read side by side; **part** = only what the row names; **Go only** = the Go was read
without the C beside it; **no** = not compared. Positions, sizes and texts of the controls of a dialog come from the player's own copy of the template and of
the texts, so a row names them only where the code moves them. "same" means that no difference was found in the code. Fonts and system frames differ by decision.

### Main window

| State | Read | Panes and controls | Pictures and colours | Texts, numbers, order | Selection and focus | Differences |
|---|---|---|---|---|---|---|
| Game just opened | full | same places; wanted heights are lost in a low window | same | file name in the caption | same | B .55 |
| Planet selected | full | same tiles | same | same; Deceased is not diagonal | double click on the queue | B .57 |
| Fleet selected | full | frame of the picture 70 instead of 68 | same | same | place of the design pop-up | B .57 |
| Nine zoom steps | full | same | same rules | same percentages | same | none |
| Views and overlays | full | same | same rules | same | same | none |
| Toolbar | full | border; place of the menus | same | same tips, later than they should be | no beep | B .56 |
| Info panel | full | same | same | same | same | none |
| Messages | full | same; long messages have a scroll bar instead of an edit box | same | same | same keys | none filed |
| Menus | full, entry by entry | from the resource | – | from the resource | same keys | A .54; C: Help, Print Map |

### Dialogs and reports

The checklist names 34 dialogs, reports and other windows; the table has 34 rows.

| # | Window | Read | Result | Differences |
|---|---|---|---|---|
| 1 | Title window | full | same, but for the two network buttons and the line left out | C |
| 2 | Open and save a file | no | a box of the system in the original, an own one in the port | C |
| 3 | Password question | Go only | – | not judged |
| 4 | Change Password | Go only | – | not judged |
| 5 | Find | part: command and place | same | B .58 place |
| 6 | Host window | part: list, menu, buttons, questions | rows and menu elsewhere | B .59, .58 |
| 7 | Auto Generate waiting | part | a window instead of an icon with a caption | C: no icons with captions here |
| 8 | Waiting for a turn | part | the same | C |
| 9 | Production | full | same | B .58 place |
| 10 | Production templates | full | same | B .58 place |
| 11 | Cargo and ship transfer | part: all but the last drawing functions | same | B .58 place |
| 12 | Transport sets | part: commands, texts | same | B .58 place |
| 13 | Rename | part: commands, limits | same | B .58 place |
| 14 | Merge | part: commands, list | same | B .58 place |
| 15 | Split | Go only | – | not judged |
| 16 | Ship designer | part: views, buttons, lists, places, questions | same | none |
| 17 | Research | full | same | none |
| 18 | Technology browser | part: frame, list, buttons; not the panel of a part | same | none |
| 19 | Race wizard, six pages | part: frame, page 1, buttons of page 3; not pages 2, 4, 5 and 6 | range buttons 44 instead of 60 wide | B .60, .58 |
| 20 | New Game, simple | full | same choices at the start (Standard, Small) | B .58 place |
| 21 | New Game, universe | part | same | B .58 place |
| 22 | New Game, players | part: menu and choices | place of the menu | B .59, .58 |
| 23 | New Game, victory | full | same | B .58 place |
| 24 | Report of planets | full | same columns, order, clicks | none |
| 25 | Report of fleets | full | same | none |
| 26 | Report of enemy fleets | full | same | none |
| 27 | Report of battles | full | same | none |
| 28 | Battle plans | full, but for deleting a plan | same | none |
| 29 | Player relations | full | same | none |
| 30 | Scores, conditions, chart | part: commands and views; not the drawing of the sheet and the chart | begins with the scores each time | B .58 |
| 31 | Battle viewer | part: buttons, texts, board, clicks; not the shots | same | B .58 place |
| 32 | Pop-ups | Go only | – | not judged |
| 33 | About | no | – | not judged |
| 34 | Tutorial window | no | – | not judged |

## Behaviour

| Action | Result |
|---|---|
| Every menu entry | same commands. Missing or grey: Introduction, Player's Guide (F1), Print Map: class C. New: the two network commands |
| Accelerators | same keys; F9 and the menu entry Generate are two commands in the original and one in the port: A .54 |
| Key F | never goes on to the fleets: A .53 |
| Keys + - n p N P q r 1–9 0 ) , . v Enter arrows Home End | same |
| Mouse on the map: click, second click, right click, Shift click, dragging | same in the code |
| Rows and headings of the reports, buttons of a message | same |
| Stopping a series of years | Escape instead of Shift and Ctrl held: B .55 |
| Escape at the question about saving | leaves it; an addition, not filed |
| What is remembered | places of many dialogs and the view of the scores are not: B .58 |
| Order of Tab in each dialog | not compared one by one |

## Numbers

No number was compared with a screen of the original. The code that makes the numbers of the tiles, the info panel and the reports was read against the C, and no
difference was found: minerals, concentrations, population, resources, fuel, cargo, distances and times of waypoints. The check with three turns that
the task asks for is not done.

## Scanner

Read against `scanner_draw.c` and `scanner.c`: planet symbols and population circles, fleets and their direction, minefields, packets, wormholes, circles of
the scanners, paths, names and counts follow the same rules at every zoom step. Lines that the original mixes with what is below them (XOR) have plain
colours, and the edge of circles is not the one of Windows; both were known and are in the checklist or in the notes of task 31.

## Phone and TV

Not reviewed on a screen. Both layouts show the same panes and dialogs through the same code as the desktop, so pictures, texts and numbers have one source;
their menus also have words of their own, which the original does not have.

## Counts

- Class A (would mislead an old player): **2**
- Class B (visible, harmless): **16**, in 6 issues
- Class C (allowed by decision, not filed): help and its buttons, printing, serial number and registration, the title line about distribution, font and system frames,
  file box, network and import screens, waiting as an icon

The check of the review itself: the comparison of the menus does find the missing entries of the Help menu.

## Not compared

- Every pair of pictures, pixel counts and colour values: the original cannot be run without a serial number.
- Rows marked "no" or "Go only", and what a row marked "part" leaves out: not enough time was spent on them for a judgement.
- The order of Tab, and the numbers of three turns against the original.
- Phone and television on a screen; a real mouse, wheel or finger.

### Not confirmed

- Whether the wider font cuts off or wraps texts that the original does not.
- Whether the plain colours of the mixed lines look wrong to an old player.

## Issues filed

All begin with `stars-recomp-go-kkk`.

| Issue | Class | Subject |
|---|---|---|
| .53 | A | Key F never goes on from the first planet to the first fleet |
| .54 | A | Turn > Generate in a game with others turns in without the question |
| .55 | B (3) | Main window: caption, heights of the dividers, stopping a series |
| .56 | B (4) | Toolbar: border, place of the menus, tips, beep |
| .57 | B (4) | Command pane: Deceased, frame of the fleet, queue, design pop-up |
| .58 | B (2) | Places of dialogs and the view of the scores are not remembered |
| .59 | B (2) | Host window and players of a new game: rows and menus |
| .60 | B (1) | Race wizard: width of the range buttons |

## Verdict

**Not faithful**, because of .53 and .54. In the code that was compared everything else is the original's but for the 16 harmless differences. Even with both
corrected, "faithful" would hold only for the code that was read: the windows under "Not compared" and every picture remain open.
