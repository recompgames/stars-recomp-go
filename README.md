# stars-recomp-go

A new implementation of **Stars! 2.6i**, the 1995 turn-based space strategy game for 16-bit Windows,
written in Go with [Ebitengine](https://ebitengine.org/). The goal is the same game, running natively
on Windows, Linux, macOS, Android phones and Android TV, so that nobody needs an emulator to play or
to host.

**Status: version 0.1.1**, with [packages](https://github.com/recompgames/stars-recomp-go/releases) for Windows, macOS
and Linux. The Android app is built from the source. The game can be played alone against the computer, with others over the internet from peer to
peer or in the local network, and by exchanging files. What was tested, what was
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

- Every rule, every rounding and every random draw follows the original: the same orders give the same turn. The few known differences, most of
  them on purpose, are in the [release notes](docs/RELEASE_NOTES.md#differs-from-the-original).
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

Start the game and drop the file `stars26i.exe` on its window, or type where it is. On Android the button of the first screen opens the file picker; a television needs [another way](docs/RELEASE_NOTES.md#android). The app keeps
a copy in its own folder (on the desktop `stars-recomp-go` in the user's folder for settings, or the folder given with `-data`), so this is
needed once. The command line tool reads the file each time, from `-exe <file>` or the variable `STARS_EXE`.

## What there is

| Part | What it is |
|--|--|
| Rules and turn generator | Exact integer and 80-bit floating point arithmetic, the shared random sequence, economy, movement, minefields, packets, battles, invasion, scores |
| Files | The original's universe, host, turn, orders, history and race files |
| Computer players | All kinds of the original, by the same rules; two kinds sometimes choose differently ([why](docs/RELEASE_NOTES.md#differs-from-the-original)) |
| `starshost` | A command-line turn generator for play-by-email hosts |
| `starsmcp` | New: lets an AI agent play the turn of one player over MCP, the Model Context Protocol ([guide](docs/AGENTS_MCP.md)) |
| The game | Desktop, phone and TV interface |
| Network play | New: one player hosts and the others join with a game code, [over the internet from peer to peer](#network-play) or in the local network |

Not in the first release: help, printing, sound.

## How it is proven

The specification is the [stars-decomp](https://github.com/recompgames/stars-decomp) project: a C
version of the original program in which every function was compared with the original machine code,
and a guide for ports written from it. This port is checked against it at four levels:

1. the worked examples of the guide, as unit tests;
2. single functions against the original, on thousands of inputs;
3. whole games: turns made by the port must equal the turns the original made from the same orders;
4. orders: the orders files of those games are read, carried out and written again byte for byte.

The interface has tests of its own and was reviewed against the decompiled program. It has not been compared with the original's running windows yet.

Test data made by the original stays on the developer's computer. Tests that need it are skipped when
it is not there.

## Network play

The original has no network play: its players exchange files. Here one player's program is the host, and the others connect to it directly.

- **No game server and no account.** Over the internet the players find each other through the public network of [Hyperswarm](https://github.com/holepunchto/hyperswarm),
  part of the [Pear](https://pears.com/) stack, by a key made from the game code. The connection goes from peer to peer, through the routers at home without
  port forwarding, and is encrypted.
- **One download.** The connections are made by [Bare](https://github.com/holepunchto/bare), a program of its own project that is not in the packages. The
  game offers to download it (about 25 MB) the first time you play over the internet, and checks it. The local network needs nothing.
- **The same game.** Only game files in the formats of the original travel, so the rules are untouched. The host can also export a turn and import
  orders by hand, for a player who uses the original program.
- **On the desktop and on Android.** On Linux with an ARM processor there is only the local network.

To play:

1. The host makes a game with File, New, then chooses File, Host Network Game and the file of the game (`.hst`), and whether to play over the internet or in the local network.
   A time limit in hours for each year can be set.
2. The window shows the game code. Give it only to the players. It is a new one each time that the hosting is started.
3. The others choose File, Join Network Game and type the code; in the local network also the address that the host's window shows. Then each takes a race
   and gives its password.
4. The next year is made when everybody has submitted, when the time is over, or when the host chooses Generate Now.

Good to know:

- The host has to keep the program open. Orders that are submitted while it is away are kept, and sent when the player joins again.
- A race without a password can be taken by anybody who has the code. The local network is not encrypted.
- Some pairs of networks cannot connect directly. The program says so; play in the same local network then, or exchange files.
- It was tested on computers and emulators in one home network, over the internet too, but not yet between two different internet connections.

The [release notes](docs/RELEASE_NOTES.md#network-play-what-it-does-not-protect) tell what it does not protect.

## Hosting with files

By e-mail for example, as with the original: in the window with File, Open on the host file, or without a window:

```
starshost new game.def            # a new game beside its definition file
starshost status <game folder>    # who has turned in
starshost turn <game folder>      # the next year, when all orders are there; -force: in any case
starshost verify <game folder>    # reads every file of the game
```

## Playing with an AI agent

An AI agent that speaks MCP can play the turn of one player, on the desktop: `starsmcp` offers it as tools from the files of a game, and the running game
does so for the open turn with File, AI Agent..., also in a network game. There it is off at first, and submits turns only if you allow it. The agent sees
and does only what the player could. What it reads goes to the provider of the AI model.
[docs/AGENTS_MCP.md](docs/AGENTS_MCP.md) tells how to connect it, and what it can and cannot do. Nobody has tried it with a language model yet.

## Building

With Go 1.27.5 or newer installed (on Linux also some libraries, on a Mac the command line tools of Xcode):

```sh
git clone https://github.com/recompgames/stars-recomp-go.git
cd stars-recomp-go
go run ./cmd/stars        # the game
go run ./cmd/starshost    # the host on the command line
make test check-clean     # tests
```

[docs/BUILDING.md](docs/BUILDING.md) has the rest: what each system needs, internet play, packages, Android, tests against the original.

## Licence

The code of this repository is under the [MIT licence](LICENSE). Stars! belongs to its authors and
owners; this licence covers nothing of theirs.
