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

func main() {
	log.SetFlags(0)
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
