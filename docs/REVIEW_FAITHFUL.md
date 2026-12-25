# Review: is the desktop interface the original's?

**No running screens were compared.** The original stops at its dialog for the serial number, and by decision of the owner (2026-12-25) nothing was done
to get past it. This review compares the Go code with the C version of the original, the original's own dialog templates, menus, accelerators and texts, and
`ui.md`. What only a picture can show (colours as they appear, spacing, how texts fall) is not proven here.

## Commit and builds

- Port: commit 59ba9b3, with changes of other work in the tree (among them `ui/title.go`, `ui/designer.go`, `ui/input.go`, `ui/opengame.go`, `ui/reports.go`, `ui/widget`).
- Second round (the windows left open, and the corrections of .53 to .60): commit eae09a1, again with changes of other work in the tree.
- Third round (2026-12-25): the corrections of .67 to .70, .78 to .83 were read in the uncommitted tree above eae09a1.
- Decomp: commit 15d7227. Its few pictures (`re/frames`) show the title, New Game, the first advanced page, the first page of the race wizard and the
  file dialog. They come from the decomp's own runtime, which draws frames and controls itself; there is none of the main window with a game.
- Some suspected differences were also run in throwaway tests outside the repository: the key F, Turn > Generate with others, the view of the scores, the order of
  Tab of every dialog template, and the keys Enter and Down in Player Relations and the battle viewer.

## States

How the C was compared: **full** = the C and the Go of this window were read side by side; **part** = only what the row names; **Go only** = the Go was read
without the C beside it; **no** = not compared. Positions, sizes and texts of the controls of a dialog come from the player's own copy of the template and of
the texts, so a row names them only where the code moves them. "same" means that no difference was found in the code. Fonts and system frames differ by decision.

### Main window

| State | Read | Panes and controls | Pictures and colours | Texts, numbers, order | Selection and focus | Differences |
|---|---|---|---|---|---|---|
| Game just opened | full | same places; wanted heights are lost in a low window | same | file name in the caption | same | B .55, corrected |
| Planet selected | full | same tiles | same | same; Deceased is not diagonal | double click on the queue | B .57, corrected |
| Fleet selected | full | frame of the picture 70 instead of 68 | same | same | place of the design pop-up | B .57, corrected |
| Nine zoom steps | full | same | same rules | same percentages | same | none |
| Views and overlays | full | same | same rules | same | same | none |
| Toolbar | full | border; place of the menus | same | same tips, later than they should be | no beep | B .56, corrected but for the beep |
| Info panel | full | same | same | same | same | none |
| Messages | full | same; long messages have a scroll bar instead of an edit box | same | same | same keys | none filed |
| Menus | full, entry by entry | from the resource | – | from the resource | same keys | A .54, corrected; C: Help, Print Map |

### Dialogs and reports

The checklist names 34 dialogs, reports and other windows; the table has 34 rows. The differences .53 to .60, .68 and .78 to .83 are corrected, but for the beep of .56;
the numbers stay in the rows to show what was found.
The pointers inside dialogs (.76) and the keys of radio buttons (.77) belong to many windows and are not repeated in each row.

| # | Window | Read | Result | Differences |
|---|---|---|---|---|
| 1 | Title window | full | same, but for the two network buttons and the line left out | C |
| 2 | Open and save a file | no | a box of the system in the original, an own one in the port | C |
| 3 | Password question | full | same prompts, limits and waiting times; what follows a wrong entry differs | B .80 |
| 4 | Change Password | full | same | B .80 |
| 5 | Find | part: command and place | same | B .58 place |
| 6 | Host window | part: list, menu, buttons, questions | rows and menu elsewhere | B .59, .58 |
| 7 | Auto Generate waiting | part | a window instead of an icon with a caption | C: no icons with captions here |
| 8 | Waiting for a turn | part | the same | C |
| 9 | Production | full | same | B .58 place |
| 10 | Production templates | full | same | B .58 place |
| 11 | Cargo and ship transfer | full | same | B .58 place |
| 12 | Transport sets | full | same | B .58 place |
| 13 | Rename | full | same | B .58 place |
| 14 | Merge | full | same | B .58 place |
| 15 | Split | full | same | B .58 place |
| 16 | Ship designer | full | same hull, slots, numbers, dragging | B .83, .76 |
| 17 | Research | full | same | none |
| 18 | Technology browser | full, with the panel of all kinds of parts | same texts, numbers, charts and remarks | B .81 |
| 19 | Race wizard, six pages | full | same texts and choices | B .60, .58, .82 |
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
| 30 | Scores, conditions, chart | full | same; the column of the captions is wider for the font | B .58 |
| 31 | Battle viewer | full | same; the large board is chosen by the room, not by the class of the screen | B .58 place, .78 |
| 32 | Pop-ups | full | same texts, order, bold and plain | B .79 |
| 33 | About | full | same credits; Order Info left out | C |
| 34 | Tutorial window | full | same paragraphs, marks and Panic dialog; higher because of the font; no Hint | C: Hint |

## Behaviour

| Action | Result |
|---|---|
| Every menu entry | same commands. Missing or grey: Introduction, Player's Guide (F1), Print Map: class C. New: the two network commands |
| Accelerators | same keys; F9 and the menu entry Generate are two commands in the original and one in the port: A .54, corrected |
| Key F | never went on to the fleets: A .53, corrected |
| Keys + - n p N P q r 1–9 0 ) , . v Enter arrows Home End | same |
| Mouse on the map: click, second click, right click, Shift click, dragging | same in the code |
| Rows and headings of the reports, buttons of a message | same |
| Stopping a series of years | Shift and Ctrl held, or Escape: B .55, corrected |
| Escape at the question about saving | leaves it; an addition, not filed |
| What is remembered | places of many dialogs and the view of the scores were not: B .58, corrected |
| Order of Tab in each dialog | the order of the templates in every dialog. Drawn arrows are extra stops, which the original reaches only with the mouse (not filed) |
| Radio buttons with the keyboard | Tab stops at each; arrows move the focus without choosing: B .77, open |
| Enter on a radio button, check box or closed drop-down list | used the control instead of the default button: A .68, corrected; the remote control of a television still presses the control |
| Pointer inside dialogs | always the arrow: B .76, open |
| Shift at the buttons of the race wizard | did nothing for the growth rate: B .82, corrected |

## Numbers

No number was compared with a screen of the original. The code that makes the numbers of the tiles, the info panel and the reports was read against the C, and no
difference was found: minerals, concentrations, population, resources, fuel, cargo, distances and times of waypoints. The check with three turns that
the task asks for is not done.

## Colours and pictures

The values were compared in the code, not on a screen. The colours of `make_brushes_and_pens` in `startup.c` (minerals, environment, bars, pens, tips), of the scanner,
the production queue and the text of the dialogs are the same in `ui/pictures.go`. The numbers of the bitmaps and the places on their sheets are the same for
ships, parts, empty slots, emblems, marks, cargo and dock patterns. Grey is 128 in the port where the original has 127 in a few places. The colours of the system
(button face, edges) are fixed in the port.

## Scanner

Read against `scanner_draw.c` and `scanner.c`: planet symbols and population circles, fleets and their direction, minefields, packets, wormholes, circles of
the scanners, paths, names and counts follow the same rules at every zoom step. Lines that the original mixes with what is below them (XOR) have plain
colours, and the edge of circles is not the one of Windows; both were known and are in the checklist or in the notes of task 31.

## Phone and TV

Not reviewed on a screen. Both layouts show the same panes and dialogs through the same code as the desktop, so pictures, texts and numbers have one source;
their menus also have words of their own, which the original does not have.

## Counts

- Class A (would mislead an old player): **3** found (.53, .54, .68), **all corrected**
- Class B (visible, harmless): **35** found, 31 corrected. Open are the beep of .56, the pointers (.76) and two points of the radio buttons (.77)
- Class C (allowed by decision, not filed): help and its buttons, printing, serial number and registration, the title line about distribution, font and system frames,
  file box, network and import screens, waiting as an icon

The corrections were read in the code, and their tests in `ui` and `ui/widget` pass. Research, Player Relations and the battle viewer were also run in a throwaway
test: Enter closes Player Relations and leaves the choice alone, and the viewer has its focus on Play at the beginning and on Done at the end.
Of the other review, .67 (technology browser hid dialogs), .69 (Enter in an amount) and .70 (Merge with the keyboard) were looked at briefly and are corrected. The check of the review itself: the comparison of the menus does find the missing
entries of the Help menu.

### Known small differences

- .76: the mouse pointer does not change inside dialogs. In work.
- .77: Tab stops at every radio button, and the arrow keys move the focus without choosing. Open.
- .72 (other review): the button Done of the ship designer cannot be reached with the mouse in the smallest window. In work.
- No beep, because the port has no sound.
- .86: a player who has missed a year can submit orders again. The original repeats the tag of the first missed year in the orders file, and its
  host then usually refuses the file. The port uses the tag of the last year, by decision of the owner (client.Open).
- A history file that is cut off gives text 4 also when it is opened from the file dialog, where the original returns without a word. This is kept on purpose:
  the player learns why nothing opens.

For the owner to decide:

- The port has no sound, so the beep for things that cannot be done is missing everywhere (toolbar, dropping a part, and others). Add it, or allow it as class C.
- The original accepts one fixed password besides the right one. The port does not, and this review did not file it.

## Not compared

- Every pair of pictures and pixel counts: the original cannot be run without a serial number.
- The numbers of three turns against the original.
- Phone and television on a screen; a real mouse, wheel or finger.
- Windows marked "part" in the table (6, 7, 8, 21, 22 and Find): only what the row names was read.

### Not confirmed

- Whether the wider font cuts off or wraps texts that the original does not.
- Whether the plain colours of the mixed lines look wrong to an old player.

## Issues filed

All begin with `stars-recomp-go-kkk`.

| Issue | Class | Subject | State |
|---|---|---|---|
| .53 | A | Key F never goes on from the first planet to the first fleet | corrected |
| .54 | A | Turn > Generate in a game with others turns in without the question | corrected |
| .55 | B (3) | Main window: caption, heights of the dividers, stopping a series | corrected |
| .56 | B (4) | Toolbar: border, place of the menus, tips, beep | corrected but for the beep |
| .57 | B (4) | Command pane: Deceased, frame of the fleet, queue, design pop-up | corrected |
| .58 | B (2) | Places of dialogs and the view of the scores are not remembered | corrected |
| .59 | B (2) | Host window and players of a new game: rows and menus | corrected |
| .60 | B (1) | Race wizard: width of the range buttons | corrected; the exact width is 57, see .82 |
| .68 | A | Enter on a radio button, check box or arrow (filed by the other review) | corrected |
| .76 | B (1) | Pointers inside dialogs | open |
| .77 | B (2) | Radio buttons: Tab and arrow keys | open |
| .78 | B (1) | Battle viewer: focus on Play and Done | corrected |
| .79 | B (3) | Pop-ups: size, titles, reason for a part | corrected |
| .80 | B (2) | Password dialogs after a wrong entry | corrected |
| .81 | B (3) | Technology panel: bold values, a line | corrected |
| .82 | B (5) | Race wizard: Shift at the growth rate, arrows, sizes | corrected |
| .83 | B (2) | Ship designer: frame of the slot, line of the list | corrected |

## Verdict

**Faithful in its code, with the known small differences above. The running original was not compared.**

All three class A differences are corrected, and none is known to be open. This rests on the C, the dialog templates, menus, accelerators, texts, colours and picture
numbers. It does not prove that the screens look like those of the original: that needs the running original, which stops at its serial number. The windows marked
"part" and the points under "Not compared" stay outside this verdict.
