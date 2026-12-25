# Release notes

The first release of a new implementation of Stars! 2.6i for Windows, Linux, macOS, Android phones and Android TV.

## What you need

Your own `stars26i.exe` (SHA-256 `5770dade2db0e11918631d5c128c0bf7ab48e371f7b2267a4ff02531bb8e198e`). The app asks for it at the first start
and reads its pictures, texts and tables from it. Nothing of the original is in the packages.

| Package | System |
|--|--|
| `stars-<version>-windows-amd64.zip` | Windows 10 or later, 64-bit Intel or AMD |
| `stars-<version>-linux-amd64.tar.gz` | Linux with X11 or XWayland and OpenGL |
| `stars-<version>-linux-arm64.tar.gz` | the same on arm64; no play over the internet, because there is no pinned network runtime for it |
| `stars-<version>-macos-arm64.zip`, `...-macos-amd64.zip` | macOS 12 or later, Apple or Intel processor |
| `stars-<version>-android-<processor>.apk` | Android 10 or later, phone and TV: `arm64-v8a` for nearly all phones, `armeabi-v7a` for older ones and many televisions, `x86_64` for emulators |
| `starshost-<version>-<system>.zip` | the host on the command line, for games by e-mail |

The desktop packages are not signed by a known developer. macOS refuses the first start until you allow it in System Settings, Privacy &
Security; Windows shows a warning. The Android packages are debug builds.

### Android

Android 10 (API level 29) is the oldest version that the network runtime runs on. Each package is 75 to 95 MB
large, most of it this runtime. If one does not install, try that of another processor. Files of a game come in and go out through the file menu, "open with" and the share sheet.

A television has no file picker. Copy the program into the app's folder with a computer that has `adb`:

1. Switch on the developer options and debugging of the television, and connect: `adb connect <address of the television>`.
2. Install the package and start the app once, so that its folder is there.
3. `adb push stars26i.exe /sdcard/Android/data/tech.recompgames.starsrecomp/files/`
4. Leave the app with the home key and start it again. It takes the file and deletes this copy. Files of a game come in the same way.

On the map the arrows go to the next planet or fleet, select chooses it, and a long select opens a menu with everything else. In a picture, such as
the hull in the ship designer, select starts a cross that the arrows move; back ends it. While a window of the tutorial is open, back goes to it.

When you leave the app with orders that are not saved, it keeps them in a draft and shows them again at the next start, also when Android has
ended it in the meantime; in a network game when you join it again. They are not saved or submitted by that: File, Save is still needed, and closing the turn still asks.

A player who hosts a network game must keep the app open: Android stops the network of an app in the background.

## What is in it

- The game with the original's rules, files and computer players: a game can go back and forth between this program and the original.
- The desktop interface with the original's panes, dialogs, pictures and keys; layouts of the same content for touch and for a remote control.
- `starshost`: new games and turns from files.
- New: network games. One player hosts, the others join with a game code, in the local network or over the internet from peer to peer.

## Tested

- **Whole games.** The original program played 17 games, 940 years, with its own computer players and with random orders of people. From the
  same files and the same state of the random generator this program makes the same turns. Its computer players give the same orders in 16 of the
  games; in the longest one, of 200 years, two kinds of them differ in 2 and in 60 years, because the original uses values there that it never set.
  One mark in the notes of a computer player, in one year of another game, cannot be worked out from the files for the same reason.
- **New games.** Each of those games is also created the same way from its definition file.
- **Single functions** against the original's machine code, on many thousands of inputs: costs, planets, battles, movement, orders.
- **Every statement** of the rules, files, turns, computer players, host and network play is run by a test, but for the few that
  [COVERAGE.md](COVERAGE.md) lists with a reason.
- **The interface** by tests that press its keys and buttons, and by a script that drove the real window on macOS: import, new game, turns, the
  tutorial, two windows playing a network game with each other.
- **Network play** on one computer in one home network, over the local network and over the internet, on a Mac with an Apple processor.

## Not tested

- **Side by side with the original's screens.** The interface was made from the decompiled program. Nobody has compared the two by eye yet.
- **Windows and Linux.** The Windows package was built on a Mac and never started. The Linux package has not been built or started; the build
  is written for a Linux computer. The package for Macs with an Intel processor was built, but not started.
- **Real Android devices.** Phone and TV were tried on emulators only. Other remote controls than the emulator's may send other keys.
- **Network play between two computers**, through two different internet connections, or over mobile data.
- **The original program with files of this one** beyond the turns that the tests let it read: a long game shared by both has not been played.
- Computer players after year 80 of a game, their genesis devices and the packets of kind 5: only tests written from the decompiled code.
- Order files of real people; files made by versions of Stars! before 2.80.
- Situations in which the original itself stops or overwrites its own memory. There is nothing to compare with.
- A game folder on a network drive, loss of power while a turn is written, screen readers, real touch screens.

## Left out

- **Printing** (File, Print Map) and **help** (Introduction, Player's Guide, the Help and Hint buttons). The help is a Windows help file of
  its own.
- **The check of the serial number** and the registration. The original's hidden master password is not there either.
- Chat, a list of open games, and playing on in the background on Android.

[DESKTOP_CHECKLIST.md](DESKTOP_CHECKLIST.md) goes through every window and command and names the smaller gaps.

## Network play: what it does not protect

- **Whoever has the game code can take part.** A race without a password can be taken by anybody with the code. Give the code only to the
  players, and use race passwords.
- **Race passwords are weak.** They are the original's 32-bit number, which is easy to guess for someone who has a file of the game, and many
  passwords have the same number. Do not use a password that you use elsewhere. Five wrong tries block a device for a minute.
- **The local network is not encrypted.** Others in it can read and change what is sent. Over the internet the connection is encrypted.
- **The host sees everything**, as the host of the original does.
- **Some pairs of networks do not connect.** Direct connections over the internet need a way through both routers, and not all let one through.
  The program says so. Then use the same local network, or exchange the files by hand.
- Players see each other's internet address, and the network behind it (Hyperswarm) learns that somebody uses this game code's topic.
- For network games the host drops orders that a client must not give, such as those for foreign fleets. The original does not check them, and
  games by file behave like the original unless the host asks for the check (`starshost turn -strict`).
