# Building on your own computer

You can build and test everything without the original program. To *play*, the app asks for your own `stars26i.exe`
(see the [README](../README.md#you-need-your-own-copy-of-the-game)).

## Quick start

```sh
git clone https://github.com/recompgames/stars-recomp-go.git
cd stars-recomp-go
go run ./cmd/stars        # the game; the first build takes a few minutes
```

When the window opens, drop `stars26i.exe` on it. This is needed once.

## What you need

| System | Install |
|--|--|
| All | [Go](https://go.dev/dl/) 1.27.5 or newer, and Git |
| macOS 13 or newer | the command line tools of Xcode: `xcode-select --install` |
| Windows | nothing else for the game. The `make` targets need a Unix shell with `make` and `zip`, for example MSYS2 or WSL |
| Linux | a C compiler and the libraries of the window, see below |

Debian and Ubuntu:

```sh
sudo apt-get install gcc libc6-dev libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev \
  libxrandr-dev libxxf86vm-dev libasound2-dev pkg-config make zip
```

Node.js is only needed to change the network program, and the Android tools only for the Android app.

## Build a program you can keep

```sh
go build -o dist/stars ./cmd/stars            # on Windows: -o dist/stars.exe
go build -o dist/starshost ./cmd/starshost    # the host on the command line
go build -o dist/starsmcp ./cmd/starsmcp      # lets an AI agent play, see AGENTS_MCP.md
go run ./tools/fetch_bare.go                  # once: internet play, into dist/bare
```

- On Windows, run this once before `go build`, or the program has no icon. The `.syso` file is not tracked, and Go finds it by itself:

  ```sh
  go run ./tools/icon dist/icons
  go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico dist/icons/stars.ico -o cmd/stars/icon_windows_amd64.syso
  ```

  Add `-ldflags -H=windowsgui` to `go build` for a program that opens no console.
- Internet play needs the folder `bare` next to the program, so it does not work with `go run ./cmd/stars`. Without the folder, everything
  else works, including play in the local network.
- `fetch_bare.go` downloads a pinned version and checks its SHA-256. There is none for Linux on arm64. The packages are made with
  `-without-program`: they have no Bare in them, because it contains code under the LGPL, and the game offers to download the same version.
- `go run ./cmd/stars -data <folder>` keeps settings and the imported program in a folder of your choice, which is useful for trying things out.

## Tests

```sh
make test check-clean     # build, vet, format and tests; no original data or personal paths in tracked files
go test ./...             # only the tests, on any system
```

Tests that compare with the original are skipped unless these are set:

| Variable | Points to |
|--|--|
| `STARS_EXE` | your own `stars26i.exe` |
| `STARS_DECOMP` | a checkout of [stars-decomp](https://github.com/recompgames/stars-decomp) |

```sh
export STARS_EXE=/path/to/stars26i.exe STARS_DECOMP=/path/to/stars-decomp
go test ./...
STARS_GOLDEN_GAMES=1 go test ./turn ./ai      # whole games against the original
make cover                                    # what no test runs, see COVERAGE.md
```

The test data is made by the original and is not in either repository. In `stars-decomp`, `make vectors`, `make move-vectors`,
`make battle-vectors`, `make event-vectors` and `make golden-games` create it ([GOLDEN_GAMES.md](GOLDEN_GAMES.md)). Run one at a time.
`STARS_NET_TESTS=1` also runs the tests that use the public network.

On Linux without a screen, run the tests with `xvfb-run -a go test ./...`.

## Packages

A release is made on GitHub by the [release workflow](../.github/workflows/release.yml), only when a version tag is pushed. It tests, builds and
publishes the packages of each system by itself, so one that fails does not stop the others: "Re-run failed jobs" adds it later. The tag has to be `v` and the version in the file `VERSION`:

```sh
git tag v$(cat VERSION) && git push origin v$(cat VERSION)
```

The same packages can be built by hand.

They go to `dist/`. A target stops when its folder is there already: delete that folder to build again. The version is in the file `VERSION`.

| Command | Build it on | Result |
|--|--|--|
| `make desktop-macos` | a Mac | `Stars.app` for Apple and for Intel processors |
| `make desktop-windows` | any system | the game for Windows, amd64 |
| `make desktop-linux` | Linux | the game for the processor of that computer |
| `make host-all` | any system | `starshost` and `starsmcp` for Windows, Linux and macOS, amd64 and arm64 |
| `make android-apk` | any system with the tools below | three debug APKs, one for each kind of processor, all for phone and TV |

`Stars.app` is not signed by Apple. If macOS refuses to open it, allow it once under System Settings, Privacy & Security.

## Android

Install a JDK 17 and the Android SDK (Android Studio has both), then the parts that are used:

```sh
sdkmanager "platforms;android-36" "build-tools;36.0.0" "ndk;28.2.13676358"
export ANDROID_HOME=/path/to/android/sdk
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/28.2.13676358"
make android-apk
adb install -r dist/stars-$(cat VERSION)-android-arm64-v8a.apk
```

- The first build downloads Bare Kit (about 400 MB) and checks its SHA-256. `make android-apk BARE_KIT_ZIP=<file>` uses a copy you have.
- The app needs Android 10 (API level 29) or newer. The same APK runs on phones and on Android TV.
- `arm64-v8a` is for nearly all phones, `armeabi-v7a` for older ones and many televisions, `x86_64` for emulators on a computer with an Intel
  or AMD processor. `adb shell getprop ro.product.cpu.abilist` prints what a device takes, the best one first.
- The name and the number of the version come from the file `VERSION`: 1.2.3 has the number 10203, and Android installs no lower number over a
  higher one. A debug APK of another computer has another key: remove the old app first, which also deletes its games.
- `JAVA_HOME` must name the JDK 17 when several are installed.
- The licence texts of all parts are in each APK as `assets/THIRD_PARTY_LICENSES`, and in `dist/stars-<version>-android-THIRD_PARTY_LICENSES`.
  A library without a known licence stops the build. `netplay/licenses` lists
  what Bare Kit and the Bare program contain: a new version of one of them needs a new list, and the build says so.

## Changing the network program

The small JavaScript program in `netplay/worklet` is committed ready to use. After a change there:

```sh
cd netplay/worklet
npm ci
npm test
npm run pack      # writes stars-net.bundle again
```

## When something fails

| Message | Reason |
|--|--|
| `X11/Xlib.h: No such file or directory` | the Linux libraries above are missing |
| `xcrun: error: invalid active developer path` | run `xcode-select --install` |
| `... is there already: delete it to build again` | delete that folder in `dist/` |
| "internet play is not installed" in the game | the folder `bare` is not next to the program |
| The app refuses the program file | only the version with the SHA-256 in the README is accepted |

## Before you send a change

- Run `make test check-clean`.
- Never commit anything of the original: no program, game files, tables, texts or test data. Tests write only to temporary folders.
- No paths of your own computer in files.
- The rules follow the original exactly, including its quirks. [PLAN.md](PLAN.md) explains the layout and the reasons.

## What was tried

The quick start, the tests, `starshost`, and the macOS and Android packages were built and run on a Mac with an Apple processor; the macOS package for Intel
processors was only built. The quick start, the tests and the Windows package were also run on Windows 11. The steps for Linux follow the [CI workflow](../.github/workflows/ci.yml). Reports are welcome.
