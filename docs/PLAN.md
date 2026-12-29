# Plan: Stars! 2.6i in Go with Ebitengine

A new implementation of Stars! 2.6i that runs natively on Windows, Linux, macOS, Android phones and
Android TV, so that players no longer need an emulator for the 16-bit original.

The port is non-commercial.

## 1. Decisions

| Subject | Decision |
|--|--|
| Fidelity | **Same game.** Every rule, every random draw and every file format matches the original: the same orders give the same turn, and existing game files open. |
| Source of truth | The `stars-decomp` repository: its guide `docs/REIMPLEMENTATION.md`, the chapters under `docs/reimplementation/`, and the C in `src/`. When a chapter and the C disagree, the C is right. Its older `docs/FILE_FORMATS.md` is corrected by section 15 of the chapter `files.md`; use the chapter. |
| Original pictures and texts | Never in this repository or in the app package. The only exception, decided by the owner, are the screenshots of the port in `docs/images`. The app reads them from the player's own `stars26i.exe`. |
| Interface | Desktop keeps the original's pane layout. Phone and TV show the same content in layouts made for touch and for a D-pad remote. |
| First release | Everything at once: single player, computer players, play-by-file hosting, network play, all five platforms. |
| Serial number check | Left out. The port does not reproduce it and gives no help in getting around it in the original. The port behaves as a registered copy: every feature is open to every player. |
| Network play | New in the port. One player's app is the host; the others find it with a game code, over the internet without port forwarding and without a server of ours. It uses the Pear stack (Hyperswarm), embedded the way the `flutter_pear` project does it. It moves the same turn and orders files, so rules and files are untouched (section 6a). |
| Fonts | One free font of similar shape and size is bundled. Dialogs are laid out to fit it; text need not match the original pixel for pixel. |
| Help | No help in the first release: the help buttons and menu entries are left out. The tutorial stays. |
| Source code | Public, under the licence in this repository. |
| Android testing | On emulators for phone and TV. No real device is available, so the release notes say that real devices are untested. |
| Language and libraries | Go, Ebitengine for the interface, `ebitenmobile` for Android. No cgo in the rules, so that every target cross-compiles. Network play adds the Bare JavaScript runtime as a separate program on desktop, which the player downloads from its own project because LGPL code is in it, and as the Bare Kit library on Android; Go only passes bytes to it. |
| Android version | Android 10 (API level 29) or newer, because Bare Kit needs it. |

## 2. Where things are

This repository never names a path on a developer's disk. Tests and tools find the other inputs
through environment variables, and are skipped with a message when one is not set:

| Variable | Points to |
|--|--|
| `STARS_DECOMP` | a checkout of the `stars-decomp` repository (guide, C source, golden games, extracted tables) |
| `STARS_EXE` | the player's own `stars26i.exe` (SHA-256 `5770dade...e198e`, 3 216 832 bytes) |

## 3. Layout

```
go.mod
engine/     rules: integers, random numbers, 80-bit floats, records, costs, growth, habitability, scanners
gamedata/   reads the tables, texts and pictures out of the player's stars26i.exe
files/      the original's files: block layer, cipher, universe, host, turn, orders, history, race
turn/       the turn generator: state and orders in, new state and messages out
newgame/    universe creation and the definition file
ai/         the computer players; they write orders as a person does
host/       what a host does with a folder of game files: check orders, run computer players, make the turn
client/     the player's side without a window: the view of a turn, the commands, the order log
agent/      lets an AI agent play a player's turn: what client can do as tools of MCP, the Model Context Protocol
internal/mcp/  the server of that protocol, on the standard library alone
netplay/    network play: game code, protocol, host and client in Go; transports for the local network and for Pear
netplay/worklet/  the small JavaScript program that runs Hyperswarm on the Bare runtime and relays bytes
ui/         Ebitengine: panes, dialogs, reports, input, the three layouts
cmd/stars/      the game
cmd/starshost/  turn generator on the command line, for play-by-file hosts
cmd/starsmcp/   MCP server on standard input and output for the turn file of one player
mobile/     the Android binding for ebitenmobile, plus the small Android host project
```

Rules for the layout:

- Only `ui` and `cmd/stars` import Ebitengine. Dependencies go one way: `gamedata` ← `engine` ← `files` ← `turn` ← `newgame` ← `ai` ← `host` ← `client`, `netplay` ← `ui`. `agent` stands on `client` and never imports `ui`; `ui` offers its tools in the running game, but not on Android.
- One state value holds what the original keeps in globals, the random generator included. No package-level state.
- The turn uses no clock, no files and no windows.
- The interface changes the game only by writing orders, as the original's client does.
- Players, planets, fleets and stacks live in slices in table order, never in maps that are iterated.

## 4. Things that are hard in Go

| Problem | Answer |
|--|--|
| 16-bit values that wrap | Exact types (`int16`, `uint16`, `int32`) and named helpers for the original's 32-bit arithmetic. Widen only where the C does. |
| Division | Go truncates toward zero like the original. Keep the order of multiplication and division of the C. |
| 80-bit floating point | Go has no 80-bit float. `engine` gets a small pure-Go implementation (64-bit significand and exponent, round to nearest even) of add, subtract, multiply, divide, square root, the conversions, `ftol` and the original's `pow` (foundations.md, section 6). Float constants are taken bit for bit from the extracted rules, never typed as decimals. |
| Fused multiply-add | Go may fuse `x*y + z` into one instruction on arm64 (Android, Apple silicon), which changes the last bit. Where the original uses plain doubles (for example `fourth_root`), every product gets an explicit `float64(x*y)` conversion, and the tests run on arm64 as well as amd64. |
| One shared random sequence | Draw in the order of the C, also where the value is not used. After each turn stage the tests compare the generator state with the original's. |
| Tables and texts at run time | The decomp's extractor is a Python script. `gamedata` does the same work in Go, because the app must do it on a phone: it reads the NE segments, the record tables and the packed texts (data-tables.md). Like the script it accepts only the one supported file, by size and SHA-256, and it leaves out the texts about serial numbers and registration. Test: its output equals the script's JSON. |
| Pictures, dialogs, menus, cursors | These are ordinary NE resources of the exe, as are the tutorial's turn files. `gamedata` reads the resource table and decodes the bitmaps. Test: equal to what the decomp's `nedump --dump-resources` writes. |
| Fonts | The original draws with Windows system fonts, which cannot be shipped. A free font of similar shape is bundled; its licence file goes into the repository. |
| Android file access | The player picks `stars26i.exe` with the system file picker; the Android host hands the bytes to Go. Game files are stored in the app's folder, with import and export for play-by-file. |
| Android TV | Launcher entry for TV, banner image, touch screen not required, every screen fully usable with D-pad, select and back. |

## 5. Proof

A step is done when a machine has checked it, not when it compiles.

1. **Worked examples.** The "Checks" at the end of each chapter become unit tests.
2. **One function against the original.** The decomp's harness calls the original function in an emulator. A scenario prints input and result pairs; the Go tests read them as vectors. The vector files stay outside this repository.
3. **Whole turns.** Load the golden host file of year N, apply the orders, make the turn, compare the decrypted records with year N + 1. Start with `turn_1` → `turn_2` as described in the guide, section 7.
4. **Round trip of files.** Every block of a real file is read to its last byte, and writing it again gives the same bytes.
5. **Orders from the interface.** A script of clicks gives the same orders file as the original gives for the same clicks.
6. **Screens.** Compare with the pictures that the decomp's `run_original --dump` saves, by eye, for the desktop layout.

The turn counts as proven when games with every race trait, every kind of computer player, battles
with starbases, minefields, packets, wormholes and more than 50 years come out equal.

### Limits of the decomp's own evidence

The C is the authority, but its review (`docs/reviews/pass1/correctness.md` in the decomp) names what
its tests did not reach. The port must not assume these parts are proven:

- 16 percent of `generate_turn` never ran: clashes of player keys, full design tables and similar rare states.
- Some changed constants survived the spot checks (for example 9 of 30 in `report_battle`), mostly offsets by one in states the tests do not reach.
- The golden games cover two turns of the tutorial only. Longer games, with and without orders, have to be made with the decomp's harness (guide, section 7, level 3) before phases 5 to 8 can be called proven.

Where a port test and the C disagree in such a place, test the original before changing either.

## 6. Phases

Each phase ends with its check. The next one does not start while a check fails.

| # | Phase | Contents | Check |
|--|--|--|--|
| 1 | Foundations | Go module, `engine`: integer helpers, random generator, 80-bit floats, distances | "Checks" of foundations.md |
| 2 | Game data | `gamedata`: read parts, hulls, technologies, races, texts, rules from the exe | equal to the output of the decomp's extractor |
| 3 | Files | `files`: block layer, cipher, packed text, all file kinds, read and write | round trip of the golden games and of real game files |
| 4 | Rules of single things | costs, capacity, growth, habitability, scanner ranges, race points | chapter checks, then vectors from the original |
| 5 | Turn without orders | the stages of turn.md in order | `turn_1` → `turn_2`, with the generator state after each stage |
| 6 | Orders | waypoint tasks, production, research, transfers, designs, plans | golden games with orders |
| 7 | Battles | combat, bombing, invasion, what a player may see | vectors and golden games with battles |
| 8 | Computer players | all kinds | long golden games with computer players |
| 9 | New game | race wizard rules, universe creation | same settings and seed give the same universe file |
| 10 | Host tool | `cmd/starshost`: make turns from files on the command line | a play-by-file game made by the tool equals the original's |
| 11 | Desktop interface | pictures from the exe, panes, scanner, tiles, all dialogs, reports, battle viewer | orders file equal for a script of clicks; screens compared |
| 12 | Phone layout | touch input, scaled panes, file import and export | every command reachable by touch on a small screen |
| 13 | TV layout | focus navigation with the remote | every command reachable with D-pad, select and back |
| 14 | Network play | `netplay`: game code, protocol, host and client; local network transport; Pear transport on desktop, then on Android | a game of two port clients and one player using plain files gives the same host file as the same orders made by `starshost`; two devices on different networks connect with the code only |
| 15 | Packaging | builds for the five targets, first-start import of the exe, release notes | the app starts a new game on each target from a clean install |

Phases 1 to 10 need no window and can be finished and tested before any interface exists. Phase 10
is usable by hosts on its own, though the release waits for phase 15.

## 6a. Network play

The original has none, so nothing here is checked against it. The rule is that the network only
carries files: what the host does with them is the proven turn generator.

**What the player sees**

- **Host.** One player's app holds the game (the host file) and shows a game code of 12 characters. The host's app must stay open for others to exchange turns.
- **Joining.** A player types the game code, picks a race and gives the race password that the game already has. No accounts and no personal data. On the same local network a player can also type the host's address.
- **Exchange.** The client downloads its turn file and uploads its orders file. Both are the original's formats, byte for byte.
- **Turn.** The host makes the turn when all players have submitted, or at a deadline the host sets, whichever comes first.
- **Players on the original program.** The host can export any player's turn file and import an orders file by hand, so somebody on the original 2.6i can play in the same game by email.

**How the devices find each other**

- The Pear stack (pears.com): both sides join the same Hyperswarm topic. The swarm finds the peers through its public distributed hash table, punches through home routers, and encrypts the connection end to end. No server of ours is involved.
- The topic is derived from the game code with a slow key derivation, so that the nodes of the public network, which see the topic, cannot try codes. The code itself never leaves the device.
- Hyperswarm is JavaScript on the Bare runtime. Following `flutter_pear`: on desktop the app starts the `bare` program as a child process and talks to it over its standard input and output; on Android the Bare Kit library runs the same JavaScript inside the app, and the Android host project passes bytes between it and Go.
- The JavaScript part only joins a topic and relays bytes. All of the protocol and every check is Go, behind one transport interface, and is tested without a network.

**Safety**

- **Proof of the code.** Anybody can join a topic. After connecting, both sides prove that they know the game code (a challenge answered with a key derived from the code) before anything about the game is sent.
- **Checks on what arrives.** An uploaded orders file comes from outside, so it passes every check the original makes when it opens a file (files.md, section 5), plus a size limit, before the host stores it. It must name the player of the session. A bad file is refused and never reaches the turn generator.
- **Limits.** Message sizes, failed attempts per peer, number of connections and waiting times are bounded.
- **Known weakness.** The game's race password is hashed very weakly (foundations.md, check 9). It keeps friends from opening each other's race by mistake; the game code is what keeps strangers out. On the local network transport the bytes are not encrypted, and the host screen says so.

**Known limits**

- Hole punching does not work between every pair of networks. When no connection can be made, the app says so and names the ways out: the same local network, or exchanging files by hand.
- Android may stop network activity of an app in the background.
- Desktop systems for which no pinned Bare runtime exists (for example Linux on arm64) get local network play only.
- Network play is checked on emulators and on the developer's networks only.

**Not in the first release.** Chat, a lobby of open games, a background service on Android.

## 7. Limits

- Original pictures, sounds and long texts stay out of the repository and out of the app package.
- Game data extracted from the exe, test vectors from the original, and golden games stay on the developer's computer.
- No absolute paths, user names or other personal data in anything committed.
- Say what was not tested. Odd behaviour and bugs of the original are kept; a fix goes behind an option that is off by default.

## 8. Open questions

None at the moment.

## 9. Work tracking

The tasks are in beads (`bd ready`), one epic with 41 implementation tasks that follow the phases above and three review tasks at the end: the logic, the interface on all three layouts, and how faithfully the desktop interface recreates the original's. The reviews change no code; they file each defect as a bug.
