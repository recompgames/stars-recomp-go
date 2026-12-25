package ui

import (
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// programFile is the name of the player's copy of the program, in the original and in the data folder.
const programFile = "stars26i.exe"

// maxProgram is more than the program has; nothing longer is read.
const maxProgram = 16 << 20

// storeProgram checks the bytes of the program and then keeps a copy in dir.
func storeProgram(dir string, exe []byte) (*Assets, error) {
	assets, err := NewAssets(exe)
	if err != nil {
		return nil, err
	}
	if err := writeFile(dir, programFile, exe); err != nil {
		return nil, fmt.Errorf("the copy cannot be stored: %w", err)
	}
	return assets, nil
}

// loadProgram reads the copy that an earlier start has stored.
func loadProgram(dir string) (*Assets, error) {
	exe, err := os.ReadFile(filepath.Join(dir, programFile))
	if err != nil {
		return nil, err
	}
	return NewAssets(exe)
}

// importScreen asks for the player's copy of the program.
type importScreen struct {
	widget.Panel
	app    *App
	box    *widget.Panel
	path   *widget.TextField
	status *widget.Label
}

const importText = "This game needs the pictures, texts and tables of the original Stars! 2.6i. " +
	"They belong to its owners and are not part of this program, so it reads them from your own copy.\n\n" +
	"Please give the file stars26i.exe of version 2.6i. It is only read; a copy is kept in the data folder of this game."

func newImportScreen(app *App) *importScreen {
	s := &importScreen{app: app, box: &widget.Panel{}}
	s.Color = widget.Face
	const width = 440
	label := func(y, height int, text string, st widget.Style) *widget.Label {
		l := &widget.Label{Text: text, Style: st}
		l.Rect = image.Rect(0, y, width, y+height)
		s.box.Add(l)
		return l
	}
	label(0, 24, "Welcome", widget.Style{Size: 18, Bold: true})
	label(36, 8*widget.LineHeight, importText, widget.Style{})
	y := 150
	if app.PickProgram != nil {
		s.box.Add(widget.NewButton(image.Rect(0, y, 160, y+48), "Choose the file…", app.PickProgram))
		y += 60
	} else {
		label(y, widget.LineHeight, "&File (or drop it onto this window):", widget.Style{})
		s.path = widget.NewTextField(image.Rect(0, y+16, width-90, y+37), "", 0)
		s.box.Add(s.path, widget.NewButton(image.Rect(width-80, y+15, width, y+38), "&Import", s.importPath))
		y += 50
	}
	s.status = label(y, 6*widget.LineHeight, "", widget.Style{})
	s.box.Rect = image.Rect(0, 0, width, y+6*widget.LineHeight)
	s.Add(s.box)
	return s
}

func (s *importScreen) resize(size image.Point) {
	s.Rect = image.Rectangle{Max: size}
	at := size.Sub(s.box.Rect.Size()).Div(2)
	widget.Move(s.box, image.Pt(max(8, at.X), max(8, at.Y)).Sub(s.box.Rect.Min))
}

func (s *importScreen) Handle(_ *widget.Stack, e widget.Event) bool {
	if e.Kind == widget.KeyDown && e.Key == widget.KeyEnter && s.path != nil {
		s.importPath()
		return true
	}
	return false
}

func (s *importScreen) showError(err error) {
	// "&" would mark a letter
	s.status.Text = strings.ReplaceAll("This file cannot be used: "+inWords(err), "&", "&&")
}

func (s *importScreen) importPath() {
	path := strings.Trim(strings.TrimSpace(s.path.Text()), `"'`)
	if path == "" {
		s.status.Text = "Please type where the file is."
		return
	}
	s.importFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
}

// importFile reads a file that was named or dropped.
func (s *importScreen) importFile(files fs.FS, name string) {
	info, err := fs.Stat(files, name)
	switch {
	case err != nil:
	case !info.Mode().IsRegular():
		err = fmt.Errorf("%s is not a file", name)
	case info.Size() > maxProgram:
		err = fmt.Errorf("%s is too long", name)
	default:
		var exe []byte
		if exe, err = fs.ReadFile(files, name); err == nil {
			err = s.app.ImportProgram(exe)
		}
	}
	if err != nil {
		s.showError(err)
	}
}
