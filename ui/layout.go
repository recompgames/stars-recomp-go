package ui

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// layout is the way the content of the game is arranged.
type layout int

const (
	layoutDesktop layout = iota // the windows of the original
	layoutPhone                 // for a finger: layout_phone.go
	layoutTV                    // for a remote control: layout_tv.go
)

// chooseLayout picks the layout for a screen, given in device-independent pixels.
func chooseLayout(width, height float64, touch, mouse bool) layout {
	const leastWidth, leastHeight = 520, 380 // of the original's window
	switch {
	case mouse && width >= leastWidth && height >= leastHeight:
		return layoutDesktop
	case touch || mouse:
		return layoutPhone
	}
	return layoutTV
}

// Shell is what a phone or TV does for the game. The functions are called in
// Update and must not wait. On a desktop they are nil.
type Shell struct {
	PickProgram  func()            // the answer goes to ImportProgram
	PickGameFile func()            // the answer goes to ImportGameFile
	ShareFile    func(name string) // a path inside of App.Dir
	ShowKeyboard func(show bool)
}

// SetShell may be called from any goroutine.
func (a *App) SetShell(s Shell) {
	a.Do(func() {
		a.shell, a.PickProgram = s, s.PickProgram
		if old, ok := a.screen.(*importScreen); ok {
			next := newImportScreen(a)
			next.status.Text = old.status.Text
			a.show(next)
		}
	})
}

// SetDevice says what the player has: a finger, a mouse, or without both a
// remote control. It may be called from any goroutine.
func (a *App) SetDevice(touch, mouse bool) {
	a.Do(func() { a.touch, a.mouseThere = touch, mouse })
}

// newPear is the transport over the internet.
func (a *App) newPear() *netplay.Pear {
	if a.NewPear != nil {
		return a.NewPear()
	}
	return netplay.NewPear(a.pearDir(), a.bareDir())
}

// setLayout is called when the size of the screen is known; it answers the size
// of a logical pixel in device-independent pixels, without Settings.Scale.
func (a *App) setLayout(width, height float64) {
	next := chooseLayout(width, height, a.touch, a.mouseThere)
	if next == a.layout {
		return
	}
	a.layout = next
	switch next {
	case layoutDesktop:
		a.Stack.Compact = nil
	case layoutPhone:
		a.Stack.Compact = &widget.Compact{Target: targetSize(a.zoom())}
	case layoutTV:
		a.Stack.Compact = &widget.Compact{Target: widget.LineHeight + 8, Remote: true}
	}
	if c := a.Stack.Compact; c != nil {
		c.OnEdit = func(*widget.TextField) { a.keyboard(true) }
	}
	a.Stack.Size = image.Point{} // so that everything is laid out anew
}

// zoom is how many device-independent pixels a logical one has.
func (a *App) zoom() float64 { return a.Settings.Scale * [...]float64{1, phoneZoom, tvZoom}[a.layout] }

// targetSize is the least size of what a finger can hit: 48 device-independent pixels.
func targetSize(zoom float64) int { return int(math.Ceil(48 / zoom)) }

// gameFile tells whether a file is one of a game, by its extension.
func gameFile(name string) bool {
	f := fileChoice{filter: "m|x|h|r|hst|xy"}
	return f.shows(name)
}

// ImportGameFile stores a file that comes from another app in the folder of the
// games and opens it when it can be opened. It may be called from any goroutine.
func (a *App) ImportGameFile(name string, data []byte) error {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if !gameFile(name) || strings.HasPrefix(name, ".") {
		return fmt.Errorf("%s is no file of the game", name)
	}
	a.Do(func() { a.storeGameFile(name, data) })
	return nil
}

func (a *App) storeGameFile(name string, data []byte) {
	path := filepath.Join(a.folder(), name)
	store := func() {
		if err := writeFile(filepath.Dir(path), name, data); err != nil {
			a.sayError(err)
			return
		}
		ext := strings.ToLower(filepath.Ext(name))
		if player, err := strconv.Atoi(strings.TrimPrefix(ext, ".x")); err == nil { // they take the place of a draft
			f := gameFiles{folder: filepath.Dir(path), base: strings.TrimSuffix(name, filepath.Ext(name))}
			f.dropDraft(player - 1)
		}
		if a.Assets != nil && (strings.HasPrefix(ext, ".m") || strings.HasPrefix(ext, "."+raceFilter) || ext == ".hst") {
			a.openPath(path)
			return
		}
		widget.Message(a.Stack, "Stars!", name+" is in the folder of the games now.", []string{"OK"}, nil)
	}
	if old, err := os.ReadFile(path); err == nil && string(old) != string(data) {
		widget.Message(a.Stack, "Stars!", name+" already exists. Do you want to replace it?", []string{"Yes", "No"}, func(n int) {
			if n == 0 {
				store()
			}
		})
		return
	}
	store()
}

// shareFile lets the player choose a file of a game for another app.
func (a *App) shareFile() {
	a.chooseFile(fileChoice{title: "Share a File", filter: "x|m|h|r|hst|xy", chosen: func(path string) {
		name, err := filepath.Rel(a.Dir, path)
		if err != nil || !filepath.IsLocal(name) {
			a.sayError(fmt.Errorf("only files in the folder of this game can be shared"))
			return
		}
		a.shell.ShareFile(name)
	}})
}
