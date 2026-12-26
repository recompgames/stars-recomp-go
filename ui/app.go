package ui

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// screen is a widget that fills the window.
type screen interface {
	widget.Widget
	resize(size image.Point)
}

// App is the game as Ebitengine runs it. Only Update and Draw touch the
// widgets; other goroutines hand their work over with Do.
type App struct {
	Stack    *widget.Stack
	Settings Settings
	Assets   *Assets // nil until the player has given the program
	Dir      string  // the data folder
	Input    widget.Input
	// PickProgram opens the system's file picker; its answer comes through
	// ImportProgram. Nil where the player types or drops the file.
	PickProgram func()

	// Game is the open turn, or nil. ShowGame changes it.
	Game     *client.Client
	GameName string // of its file, for the title

	// ExitCode is what the program ends with: 1 when the command line had a turn made.
	ExitCode int

	args    []string    // the command line, until there is a program to follow it
	line    commandLine // what it asks for
	leaving bool        // the program ends when the last dialog is closed

	files gameFiles   // where the open game is, see opengame.go
	agent agentSwitch // for AI agents, see agent.go

	commands                 map[Command]handler
	commandPane, messagePane pane
	// explain shows the pop-up about something, at a point; reportCommands sets it
	explain func(s subject, at image.Point)
	// order lists the ids of the player's planets or fleets as n and p go through them
	order func(kind uint16) []uint16
	// designing tells the tutorial what the ship designer shows; designCommands sets it
	designing func() client.DesignerScreen
	// browse opens the technology browser with a part; designCommands sets it
	browse func(part engine.DesignSlot)
	// explainPart and explainDesign show the pop-ups about a part and a design with openPopup; designCommands sets them
	explainPart   func(part engine.DesignSlot, at image.Point)
	explainDesign func(s subject, at image.Point)
	browser       *techBrowser   // nil when it is not open
	tutorial      *tutorial      // nil when it does not run, see tutorial.go
	reports       *reportWindows // of the open turn, see reports.go

	// NewPear makes the transport for play over the internet; nil for the one of a desktop.
	NewPear func() *netplay.Pear
	bare    netplay.BareRuntime // what lacksBare can download; empty when there is nothing for this system

	shell             Shell
	layout            layout
	touch, mouseThere bool
	remote            remoteKeys

	scoreView int         // which page of the scores was shown last
	stopKeys  func() bool // Shift and Ctrl are down: they end a series of years

	screen screen
	mouse  widget.Event // the last one of the mouse
	device float64      // pixels per device-independent pixel
	quit   bool

	running sync.Mutex // held by Update and Draw, for KeepDraft

	mu   sync.Mutex
	todo []func()
}

// DefaultDir is the data folder of the game in the user's config folder.
func DefaultDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "stars-recomp-go"), nil
}

// NewApp starts with the import screen when dir has no copy of the program.
// pick is App.PickProgram.
func NewApp(dir string, pick func()) *App {
	a := &App{Stack: &widget.Stack{}, Dir: dir, PickProgram: pick, device: 1, mouseThere: true}
	a.Input = &deviceInput{scale: a.scale}
	a.bare, _ = netplay.BareHere() // an error: there is none for this system
	a.stopKeys = func() bool { return ebiten.IsKeyPressed(ebiten.KeyShift) && ebiten.IsKeyPressed(ebiten.KeyControl) }
	var settingsErr error
	a.Settings, settingsErr = LoadSettings(dir)
	assets, err := loadProgram(dir)
	if err == nil {
		a.start(assets)
	} else {
		s := newImportScreen(a)
		if !errors.Is(err, fs.ErrNotExist) {
			s.showError(err)
		}
		a.show(s)
	}
	if settingsErr != nil {
		widget.Message(a.Stack, "Settings", "The settings cannot be read, so the defaults are used: "+settingsErr.Error(), []string{"OK"}, nil)
	}
	return a
}

// Do runs f in the next Update. It may be called from any goroutine.
func (a *App) Do(f func()) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.todo = append(a.todo, f)
}

// Quit ends the program after this Update.
func (a *App) Quit() { a.quit = true }

// SaveSettings stores the settings, and tells the player when that fails.
func (a *App) SaveSettings() {
	if err := a.Settings.Save(a.Dir); err != nil {
		widget.Message(a.Stack, "Settings", "The settings cannot be stored: "+err.Error(), []string{"OK"}, nil)
	}
}

// ImportProgram takes the bytes of the player's stars26i.exe. When they are not
// those of the supported version it answers with an error and stores nothing.
// It may be called from any goroutine.
func (a *App) ImportProgram(exe []byte) error {
	assets, err := storeProgram(a.Dir, exe)
	if err != nil {
		return err
	}
	a.Do(func() { a.start(assets) })
	return nil
}

// show puts a screen in the place of the one before; dialogs are closed.
func (a *App) show(s screen) {
	if a.screen != nil {
		a.Stack.Close(a.screen)
	}
	a.screen = s
	s.resize(a.Stack.Size)
	a.Stack.Push(s)
	a.Stack.Next()
}

func (a *App) start(assets *Assets) {
	a.Assets = assets
	a.commandPane, a.messagePane = newEmptyPane(), newEmptyPane()
	a.explain, a.order = func(subject, image.Point) {}, a.byNumber
	a.registerCommands()
	a.ShowGame(nil, "")
	a.followLine()
}

// scale is the number of screen pixels per logical pixel.
func (a *App) scale() float64 { return a.device * a.zoom() }

// LayoutF makes the screen as fine as the monitor.
func (a *App) LayoutF(width, height float64) (float64, float64) {
	if m := ebiten.Monitor(); m != nil {
		a.device = m.DeviceScaleFactor()
	}
	return a.arrange(width, height)
}

// arrange lays all out for a screen, given in device-independent pixels, and answers its size in pixels.
func (a *App) arrange(width, height float64) (float64, float64) {
	w, h := math.Max(1, math.Ceil(width*a.device)), math.Max(1, math.Ceil(height*a.device))
	a.setLayout(width, height)
	size := a.screenSize(w, h)
	if size != a.Stack.Size {
		a.Stack.Resize(size)
		a.screen.resize(size)
	}
	return w, h
}

// Layout is not called, because there is LayoutF.
func (a *App) Layout(width, height int) (int, int) { return width, height }

func (a *App) Update() error {
	a.running.Lock()
	defer a.running.Unlock()
	a.mu.Lock()
	todo := a.todo
	a.todo = nil
	a.mu.Unlock()
	for _, f := range todo {
		f()
	}
	if s, ok := a.screen.(*importScreen); ok {
		if err := s.dropped(ebiten.DroppedFiles()); err != nil {
			s.showError(err)
		}
	}
	if ebiten.IsWindowBeingClosed() {
		a.closeWindow()
	}
	for _, e := range append(a.Input.Events(), a.remote.events()...) {
		a.dispatch(e)
	}
	a.Stack.Tick()
	if a.leaving && a.Stack.Top() == widget.Widget(a.screen) {
		a.leaveProgram()
	}
	if a.quit {
		a.agent.stop()
		return ebiten.Termination
	}
	return nil
}

func (a *App) Draw(img *ebiten.Image) {
	a.running.Lock()
	defer a.running.Unlock()
	c := &widget.Canvas{Image: img, Scale: a.scale(), Offset: a.margin(img.Bounds().Size())}
	if a.layout != layoutDesktop {
		img.Fill(widget.Black)
		a.Stack.Draw(c)
		return
	}
	a.Stack.Draw(c)
	mode := ebiten.CursorModeVisible
	if m, ok := a.screen.(*mainScreen); ok && a.Stack.Top() == widget.Widget(m) {
		m.toolbar.drawTip(c)
	}
	if a.Assets != nil {
		if pointer, ok := a.Assets.Cursors[a.pointer()]; ok {
			mode = ebiten.CursorModeHidden
			at := a.mouse.Pos.Sub(image.Pt(pointer.X, pointer.Y))
			c.Picture(pointer.Image, pointer.Image.Bounds().Add(at))
		}
	}
	if ebiten.CursorMode() != mode {
		ebiten.SetCursorMode(mode)
	}
}

// dropped imports a file that was dropped onto the window.
func (s *importScreen) dropped(files fs.FS) error {
	if files == nil {
		return nil
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return err
	}
	if len(entries) != 1 {
		return fmt.Errorf("%d files were dropped; please drop only %s", len(entries), programFile)
	}
	s.importFile(files, entries[0].Name())
	return nil
}
