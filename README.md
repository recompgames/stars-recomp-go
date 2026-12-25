# stars-recomp-go

A new implementation of **Stars! 2.6i**, the 1995 turn-based space strategy game for 16-bit Windows,
written in Go with [Ebitengine](https://ebitengine.org/). The goal is the same game, running natively
on Windows, Linux, macOS, Android phones and Android TV, so that nobody needs an emulator to play or
to host.

**Status: before the first release.** The game can be played on the desktop, in the network and by exchanging files. What was tested, what was
not, and what is left out is in the [release notes](docs/RELEASE_NOTES.md); how it was built is in [docs/PLAN.md](docs/PLAN.md).

## What it looks like

![Eighty years of a game with six computer players, the ship designer, research and a battle](docs/images/gameplay.gif)

The port running natively on macOS on Apple silicon, without an emulator: an empire growing from 2402 to 2480, the ship designer, research, and a
battle in the viewer. The game was made and played by the port itself, with six computer players.

| | |
|--|--|
| ![Title window](docs/images/title.png) | ![Main window with map, planet and messages](docs/images/map.png) |
| ![Ship and starbase designer](docs/images/designer.png) | ![Battle viewer](docs/images/battle.png) |

## What "the same game" means

- Every rule, every rounding and every random draw matches the original: the same orders give the same turn.
- The original's game files are read and written byte for byte. Existing games open in the port, and a
  player on the original 2.6i can take part in a game hosted by the port.
- On the desktop the interface keeps the original's panes, dialogs, pictures and keys. Phone and TV show
  the same content in layouts made for touch and for a remote control.

## You need your own copy of the game

Apart from the screenshots above, this repository contains no pictures, texts, tables or files of the original. On first start the app
asks for your own `stars26i.exe` and reads what it needs from it. Only this file is accepted:

```
SHA-256  5770dade2db0e11918631d5c128c0bf7ab48e371f7b2267a4ff02531bb8e198e   stars26i.exe (3 216 832 bytes)
```

The original's serial number and registration check is not part of the port.

### Importing it

Start the game and drop the file `stars26i.exe` on its window. On Android the button of the first screen opens the file picker. The app keeps
a copy in its own folder (on the desktop `stars-recomp-go` in the user's folder for settings, or the folder given with `-data`), so this is
needed once. The command line tool reads the file each time, from `-exe <file>` or the variable `STARS_EXE`.

## What there is

| Part | What it is |
|--|--|
| Rules and turn generator | Exact integer and 80-bit floating point arithmetic, the shared random sequence, economy, movement, minefields, packets, battles, invasion, scores |
| Files | The original's universe, host, turn, orders, history and race files |
| Computer players | All kinds of the original, giving the same orders |
| `starshost` | A command-line turn generator for play-by-email hosts |
| The game | Desktop, phone and TV interface |
| Network play | New: one player hosts and the others join with a game code, peer to peer through the [Pear](https://pears.com/) stack. It moves the same files, so the rules are untouched |

Not in the first release: help, printing.

## How it is proven

The specification is the [stars-decomp](https://github.com/recompgames/stars-decomp) project: a C
version of the original program in which every function was compared with the original machine code,
and a guide for ports written from it. This port is checked against it at four levels:

1. the worked examples of the guide, as unit tests;
2. single functions against the original, on thousands of inputs;
3. whole games: turns made by the port must equal the turns the original made from the same orders;
4. screens and orders: the same clicks must give the same orders file.

Test data made by the original stays on the developer's computer. Tests that need it are skipped when
it is not there.

## Hosting

**In the network.** File, Host Network Game opens a window with the game code. The others choose File, Join Network Game and type the code, or
the address for a game in the local network. The turn is made when everybody has submitted, or when the time that the host has set is over.
Whoever has the code can take a race that has no password, and the local network is not encrypted: see the
[release notes](docs/RELEASE_NOTES.md).

**With files**, by e-mail for example, as with the original: in the window with File, Open on the host file, or without a window:

```
starshost new game.def            # a new game beside its definition file
starshost status <game folder>    # who has turned in
starshost turn <game folder>      # the next year, when all orders are there; -force: in any case
starshost verify <game folder>    # reads every file of the game
```

## Building

Go 1.25 is needed, and `make` for the packages. On Linux the window also needs a C compiler and the development files of X11 and OpenGL (on Debian
and Ubuntu `gcc libc6-dev libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev pkg-config`), on a Mac
the command line tools of Xcode. Windows needs nothing else.

```
go run ./cmd/stars                      # the game
go run ./cmd/starshost                  # the host on the command line
go run ./tools/fetch_bare.go            # once, for play over the internet: the network program, into dist/bare
```

For play over the internet the folder `bare` has to lie next to the program; the packages have it. They go to `dist/`:

| Command | Where | What |
|--|--|--|
| `make desktop-windows` | any system | the game for Windows, amd64 |
| `make desktop-macos` | a Mac | `Stars.app` for Apple and Intel processors |
| `make desktop-linux` | Linux | the game for the processor of that computer |
| `make host-all` | any system | `starshost` for six systems |
| `make android-apk` | any system with the Android SDK, NDK and a JDK 17 | one debug APK for phone and TV, in `mobile/android/app/build/outputs/apk/debug` |
| `make test check-clean` | any system | build, tests, and the check that nothing of the original and no path of a computer is tracked |
| `make cover` | with both variables below | [what no test runs](docs/COVERAGE.md) |

The version stands in the file `VERSION`.

Development needs two environment variables. Without them the tests that compare with the original are skipped:

| Variable | Points to |
|--|--|
| `STARS_DECOMP` | a checkout of `stars-decomp` |
| `STARS_EXE` | your own `stars26i.exe` |

## Licence

The code of this repository is under the [MIT licence](LICENSE). Stars! belongs to its authors and
owners; this licence covers nothing of theirs.
