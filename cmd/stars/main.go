// Command stars is the game. It takes the options of the original, see docs/DESKTOP_CHECKLIST.md, and
//
//	-data folder
//
// for where the settings and the copy of the original program are (default: in the user's config folder).
package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/ui"
)

// dataFolder takes -data out of the arguments, which are the original's otherwise.
func dataFolder(args []string) (dir string, rest []string, err error) {
	for n := 0; n < len(args); n++ {
		name, value, given := strings.Cut(args[n], "=")
		if name != "-data" && name != "--data" {
			rest = append(rest, args[n])
			continue
		}
		if !given {
			if n++; n < len(args) {
				value = args[n]
			}
		}
		if dir = value; dir == "" {
			return "", nil, errors.New("-data needs a folder")
		}
	}
	return dir, rest, nil
}

// backToStart undoes that Ebitengine, before main, goes to the Resources folder of the macOS app that program is in, where
// the relative names of the command line are not found. pwd is the shell's PWD: nothing else still knows the folder.
func backToStart(program, pwd string) {
	here, err := os.Stat(".")
	resources, err2 := os.Stat(filepath.Join(filepath.Dir(program), "..", "Resources"))
	if err == nil && err2 == nil && os.SameFile(here, resources) && filepath.IsAbs(pwd) {
		_ = os.Chdir(pwd) // a folder that is gone: stay
	}
}

func main() {
	log.SetFlags(0)
	if program, err := os.Executable(); err == nil && len(os.Args) > 1 {
		backToStart(program, os.Getenv("PWD"))
	}
	dir, args, err := dataFolder(os.Args[1:])
	if err == nil && dir == "" {
		dir, err = ui.DefaultDir()
	}
	if err != nil {
		log.Fatal(err)
	}
	app := ui.NewApp(dir, nil)
	app.CommandLine(args)
	ebiten.SetWindowTitle("Stars!")
	ebiten.SetWindowSize(app.Settings.WindowWidth, app.Settings.WindowHeight)
	ebiten.SetWindowSizeLimits(520, 380, -1, -1) // the original's least size
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true) // the player is asked about an unsaved turn first
	if err := ebiten.RunGame(app); err != nil {
		log.Fatal(err)
	}
	os.Exit(app.ExitCode)
}
