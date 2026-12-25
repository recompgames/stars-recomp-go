// Command stars is the game.
package main

import (
	"flag"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/ui"
)

func main() {
	log.SetFlags(0)
	dir := flag.String("data", "", "folder for the settings and the copy of the original program (default: in the user's config folder)")
	flag.Parse()
	if *dir == "" {
		var err error
		if *dir, err = ui.DefaultDir(); err != nil {
			log.Fatal(err)
		}
	}
	app := ui.NewApp(*dir, nil)
	ebiten.SetWindowTitle("Stars!")
	ebiten.SetWindowSize(app.Settings.WindowWidth, app.Settings.WindowHeight)
	ebiten.SetWindowSizeLimits(520, 380, -1, -1) // the original's least size
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true) // the player is asked about an unsaved turn first
	if err := ebiten.RunGame(app); err != nil {
		log.Fatal(err)
	}
}
