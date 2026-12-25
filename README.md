# stars-recomp-go

A new implementation of **Stars! 2.6i**, the 1995 turn-based space strategy game for 16-bit Windows,
written in Go with [Ebitengine](https://ebitengine.org/). The goal is the same game, running natively
on Windows, Linux, macOS, Android phones and Android TV, so that nobody needs an emulator to play or
to host.

**Status: planning.** There is no code yet. The plan is in [docs/PLAN.md](docs/PLAN.md).

## What "the same game" means

- Every rule, every rounding and every random draw matches the original: the same orders give the same turn.
- The original's game files are read and written byte for byte. Existing games open in the port, and a
  player on the original 2.6i can take part in a game hosted by the port.
- On the desktop the interface keeps the original's panes, dialogs, pictures and keys. Phone and TV show
  the same content in layouts made for touch and for a remote control.

## You need your own copy of the game

This repository contains no pictures, texts, tables or files of the original. On first start the app
asks for your own `stars26i.exe` and reads what it needs from it. Only this file is accepted:

```
SHA-256  5770dade2db0e11918631d5c128c0bf7ab48e371f7b2267a4ff02531bb8e198e   stars26i.exe (3 216 832 bytes)
```

The original's serial number and registration check is not part of the port.

## What is planned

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

## Building

Nothing to build yet. Development needs Go 1.25 and two environment variables:

| Variable | Points to |
|--|--|
| `STARS_DECOMP` | a checkout of `stars-decomp` |
| `STARS_EXE` | your own `stars26i.exe` |

## Licence

The code of this repository is under the [MIT licence](LICENSE). Stars! belongs to its authors and
owners; this licence covers nothing of theirs.
