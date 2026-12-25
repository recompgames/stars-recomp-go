package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// events is an Input that a test fills.
type events []widget.Event

func (e *events) Events() []widget.Event {
	out := *e
	*e = nil
	return out
}

func newTestApp(t *testing.T) (*App, *events) {
	t.Helper()
	a, in := NewApp(filepath.Join(t.TempDir(), "data"), nil), &events{}
	a.Input = in
	a.Stack.Resize(image.Pt(800, 600))
	a.screen.resize(a.Stack.Size)
	return a, in
}

func update(t *testing.T, a *App) {
	t.Helper()
	if err := a.Update(); err != nil {
		t.Fatal(err)
	}
}

func readExe(t *testing.T) []byte {
	t.Helper()
	path := os.Getenv("STARS_EXE")
	if path == "" {
		t.Skip("STARS_EXE is not set: it names the player's copy of the program")
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestImportRejectsWrongFile(t *testing.T) {
	a, in := newTestApp(t)
	wrong := filepath.Join(t.TempDir(), "wrong.exe")
	if err := os.WriteFile(wrong, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, r := range wrong {
		*in = append(*in, widget.Event{Kind: widget.Char, Rune: r})
	}
	*in = append(*in, widget.Event{Kind: widget.KeyDown, Key: widget.KeyEnter})
	update(t, a)
	update(t, a)
	s, ok := a.screen.(*importScreen)
	if !ok || !strings.Contains(s.status.Text, "not the supported version") {
		t.Fatalf("screen %T shows no error", a.screen)
	}
	if err := s.dropped(fstest.MapFS{"a": {}, "b": {}}); err == nil {
		t.Error("two dropped files are taken")
	}
	s.importFile(fstest.MapFS{"a": {Data: []byte("x")}}, "a")
	if left, _ := os.ReadDir(a.Dir); len(left) != 0 || a.Assets != nil {
		t.Errorf("%d files stored", len(left))
	}
}

func TestImportStoresFile(t *testing.T) {
	exe := readExe(t)
	a, _ := newTestApp(t)
	if err := a.screen.(*importScreen).dropped(fstest.MapFS{"STARS.EXE": {Data: exe}}); err != nil {
		t.Fatal(err)
	}
	update(t, a)
	stored, err := os.ReadFile(filepath.Join(a.Dir, programFile))
	if err != nil || !bytes.Equal(stored, exe) {
		t.Errorf("the copy is not stored: %v", err)
	}
	if a.Assets == nil || len(a.Assets.Bitmaps) == 0 || len(a.Assets.Icons) == 0 || len(a.Assets.Cursors) == 0 {
		t.Error("no pictures")
	}
	if _, ok := a.screen.(*mainScreen); !ok {
		t.Errorf("screen %T after the import", a.screen)
	}
	// the next start does not ask again
	if b := NewApp(a.Dir, nil); b.Assets == nil {
		t.Error("the stored copy is not found")
	}
	// a damaged copy is not used
	if err := os.WriteFile(filepath.Join(a.Dir, programFile), exe[:1000], 0o600); err != nil {
		t.Fatal(err)
	}
	if s, ok := NewApp(a.Dir, nil).screen.(*importScreen); !ok || s.status.Text == "" {
		t.Error("a damaged copy is used")
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	s, err := LoadSettings(dir)
	if err != nil || !reflect.DeepEqual(s, DefaultSettings()) {
		t.Fatalf("not the defaults: %v", err)
	}
	for _, p := range []string{"a", "b", "a", "c", "d", "e", "f", "g", "h", "i", "j"} {
		s.AddRecent(p)
	}
	s.Layout, s.ScanZoom, s.MineralScale = 2, 99, 50
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSettings(dir)
	if err != nil || got.Layout != 2 || got.ScanZoom != 4 || got.MineralScale != 5000 {
		t.Errorf("%+v, %v", got, err)
	}
	if want := strings.Split("jihgfedca", ""); !reflect.DeepEqual(got.RecentFiles, want) {
		t.Errorf("recent files %v", got.RecentFiles)
	}
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadSettings(dir); err == nil || !reflect.DeepEqual(got, DefaultSettings()) {
		t.Error("a damaged file is used")
	}
}
