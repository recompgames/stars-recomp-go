// Package mobile is the game as a library for the Android app in mobile/android.
// ebitenmobile bind makes its functions callable from Kotlin. The app calls, in
// this order: SetDataDir, SetShell, SetNetSink, SetDevice, Start.
package mobile

import (
	"bytes"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2/mobile"
	"github.com/recompgames/stars-recomp-go/ui"
)

// Shell is what the game asks of the activity. The calls come from the game's
// own goroutine, not from the thread of the activity.
type Shell interface {
	// PickFile opens the system's file picker. Its answer goes to ImportProgram
	// when program is true, and to ImportGameFile otherwise.
	PickFile(program bool)
	// ShareFile offers a file to other apps; ExportFile gives its content.
	ShareFile(name string)
	// ShowKeyboard shows or hides the keyboard of the screen.
	ShowKeyboard(show bool)
}

// The functions that Kotlin calls belong to the package, so the one game of the
// process has to be kept here.
var app *ui.App

// SetDataDir makes the game with the app's private folder.
func SetDataDir(path string) {
	app = ui.NewApp(path, nil)
}

// SetShell gives the game the activity; after a new activity again.
func SetShell(s Shell) { app.SetShell(shellOf(s)) }

func shellOf(s Shell) ui.Shell {
	return ui.Shell{
		PickProgram:  func() { s.PickFile(true) },
		PickGameFile: func() { s.PickFile(false) },
		ShareFile:    s.ShareFile,
		ShowKeyboard: s.ShowKeyboard,
	}
}

// SetDevice says whether the player has a finger. If not, there is the remote
// control of a television. A mouse counts as a finger, because Ebitengine
// reports it on Android as one.
func SetDevice(touch bool) { app.SetDevice(touch, false) }

// Start hands the game to the view. It may be called once in a process.
func Start() { mobile.SetGame(app) }

// The bytes that Kotlin hands over are only there until the function returns, so what is kept has to be copied.

// ImportProgram takes the player's copy of the original program. It answers with
// the reason when the file cannot be used, else with "".
func ImportProgram(data []byte) string { return text(app.ImportProgram(bytes.Clone(data))) }

// ImportGameFile stores a file of a game (a turn, orders, a map, a race, a host
// file) in the folder of the games, and opens it when it can be opened.
func ImportGameFile(name string, data []byte) string {
	return text(app.ImportGameFile(name, bytes.Clone(data)))
}

// ExportFile answers with the content of a file that ShareFile has named, nil
// when there is none.
func ExportFile(name string) []byte {
	if !filepath.IsLocal(name) {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(app.Dir, name))
	if err != nil {
		return nil
	}
	return data
}

// Background is called when the player may not come back: what was not saved is
// kept for the next start. It answers like ImportProgram, and waits for the game's
// own goroutine, so the view must still run.
func Background() string { return text(app.KeepDraft()) }

// Select and Back are the keys of a remote control, and Back also the gesture of
// a phone, that the view does not hand to the game.
func Select(down bool) { app.Select(down) }
func Back()            { app.Back() }

// TypeText takes what was typed on the keyboard of the screen, TypeDelete its
// backspace and TypeEnter its enter key.
func TypeText(s string) { app.TypeText(s) }
func TypeDelete()       { app.TypeKey(true) }
func TypeEnter()        { app.TypeKey(false) }

func text(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
