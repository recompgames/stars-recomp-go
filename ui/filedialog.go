package ui

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// fileChoice is what chooseFile asks for. The original takes the dialog of Windows; this one looks the same on every
// system.
type fileChoice struct {
	title     string
	name      string // proposed
	save      bool   // the file will be written
	extension string // for a name without one, with save
	filter    string // the first letters of the extensions that are shown, with | between them
	chosen    func(path string)
	cancelled func() // may be nil
}

// shows tells whether the list shows a file.
func (f *fileChoice) shows(name string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	return ext != "" && slices.ContainsFunc(strings.Split(f.filter, "|"), func(start string) bool {
		rest, ok := strings.CutPrefix(ext, start)
		return ok && strings.Trim(rest, "0123456789") == ""
	})
}

const folderSetting = "folder" // in Settings.Extra

// folder is where the player's games are: the last one that was used, or one in the data folder.
func (a *App) folder() string {
	if dir := a.Settings.Extra[folderSetting]; dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	dir := filepath.Join(a.Dir, "games")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.sayError(err)
	}
	return dir
}

// useFolder keeps the folder for the next time.
func (a *App) useFolder(dir string) {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() || a.Settings.Extra[folderSetting] == dir {
		return
	}
	if a.Settings.Extra == nil {
		a.Settings.Extra = map[string]string{}
	}
	a.Settings.Extra[folderSetting] = dir
	a.SaveSettings()
}

// chooseFile lets the player choose a file of a folder, or type a name.
func (a *App) chooseFile(f fileChoice) *widget.Dialog {
	const width, height, margin, buttonWidth = 380, 300, 10, 80
	d := widget.NewDialog(f.title, image.Pt(width, height))
	in := d.Body().Inset(margin)
	where := &widget.Label{}
	where.Rect = image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+widget.LineHeight+2)
	list := widget.NewList(image.Rect(in.Min.X, in.Min.Y+20, in.Max.X, in.Max.Y-58))
	name := widget.NewTextField(image.Rect(in.Min.X, in.Max.Y-52, in.Max.X, in.Max.Y-31), f.name, 0)
	dir := a.folder()

	fill := func() {
		const mostLetters = 62
		where.Text = dir
		if r := []rune(dir); len(r) > mostLetters {
			where.Text = "…" + string(r[len(r)-mostLetters:])
		}
		where.Text = strings.ReplaceAll(where.Text, "&", "&&")
		entries, err := os.ReadDir(dir)
		if err != nil {
			a.sayError(err)
		}
		var folders, files []string
		for _, e := range entries {
			switch hidden := strings.HasPrefix(e.Name(), "."); {
			case hidden:
			case e.IsDir():
				folders = append(folders, e.Name()+string(filepath.Separator))
			case f.shows(e.Name()):
				files = append(files, e.Name())
			}
		}
		list.Rows = slices.Concat([]string{".." + string(filepath.Separator)}, folders, files)
		list.Select(-1)
	}
	enter := func(folder string) {
		dir = filepath.Join(dir, folder)
		fill()
		if !f.save {
			name.SetText("")
		}
	}
	closeIt := func() { a.Stack.Close(d) }
	take := func(path string) {
		closeIt()
		a.useFolder(filepath.Dir(path))
		f.chosen(path)
	}
	accept := func() {
		text := strings.TrimSpace(name.Text())
		if text == "" {
			return
		}
		path := text
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, text)
		}
		info, err := os.Stat(path)
		switch {
		case err == nil && info.IsDir():
			dir = path
			fill()
			name.SetText("")
			return
		case !f.save:
			if err != nil {
				a.sayError(fmt.Errorf("the file %s cannot be opened", filepath.Base(path)))
				return
			}
			take(path)
			return
		}
		if folder, err := os.Stat(filepath.Dir(path)); err != nil || !folder.IsDir() {
			a.sayError(fmt.Errorf("there is no folder %s", filepath.Dir(path)))
			return
		}
		if filepath.Ext(path) == "" {
			path += "." + f.extension
		}
		if _, err := os.Stat(path); err == nil {
			widget.Message(a.Stack, f.title, filepath.Base(path)+" already exists. Do you want to replace it?", []string{"Yes", "No"}, func(n int) {
				if n == 0 {
					take(path)
				}
			})
			return
		}
		take(path)
	}
	list.OnSelect = func(n int) {
		if n >= 0 && n < len(list.Rows) && !strings.HasSuffix(list.Rows[n], string(filepath.Separator)) {
			name.SetText(list.Rows[n])
		}
	}
	list.OnOpen = func(n int) {
		if row := list.Rows[n]; strings.HasSuffix(row, string(filepath.Separator)) {
			enter(row)
			return
		}
		list.OnSelect(n)
		accept()
	}
	word := "Open"
	if f.save {
		word = "Save"
	}
	d.Default = widget.NewButton(image.Rect(in.Max.X-2*buttonWidth-8, in.Max.Y-23, in.Max.X-buttonWidth-8, in.Max.Y), word, accept)
	d.Cancel = widget.NewButton(image.Rect(in.Max.X-buttonWidth, in.Max.Y-23, in.Max.X, in.Max.Y), "Cancel", func() {
		closeIt()
		if f.cancelled != nil {
			f.cancelled()
		}
	})
	d.Add(where, list, name, d.Default, d.Cancel)
	d.Show(a.Stack)
	fill()
	a.Stack.SetFocus(name)
	return d
}
