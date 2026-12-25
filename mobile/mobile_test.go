package mobile

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type activity struct{ asked []string }

func (a *activity) PickFile(program bool) {
	a.asked = append(a.asked, map[bool]string{true: "program", false: "game file"}[program])
}
func (a *activity) ShareFile(name string) { a.asked = append(a.asked, "share "+name) }
func (a *activity) ShowKeyboard(bool)     { a.asked = append(a.asked, "keyboard") }

func filesIn(t *testing.T, dir string) (out []string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func update(t *testing.T) {
	t.Helper()
	if err := app.Update(); err != nil {
		t.Fatal(err)
	}
}

func TestImportProgramRejects(t *testing.T) {
	dir := t.TempDir()
	SetDataDir(dir)
	if got := ImportProgram(make([]byte, 100)); got == "" {
		t.Error("100 bytes are taken as the program")
	}
	if got := filesIn(t, dir); len(got) != 0 {
		t.Errorf("stored: %q", got)
	}
	if got := ImportGameFile("game.exe", nil); !strings.Contains(got, "game.exe") {
		t.Errorf("a file of another kind: %q", got)
	}
}

func TestImportProgram(t *testing.T) {
	path := os.Getenv("STARS_EXE")
	if path == "" {
		t.Skip("STARS_EXE is not set: it names the player's copy of the program")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	SetDataDir(t.TempDir())
	if got := ImportProgram(data); got != "" {
		t.Fatal(got)
	}
	clear(data) // as gomobile may do after the call
	update(t)
	if app.Assets == nil {
		t.Fatal("the program is not opened")
	}
	if d, err := app.Assets.Data.Image.Dialog("93"); err != nil || len(d.Controls) == 0 {
		t.Error("the program uses bytes that are not its own:", err)
	}
}

func TestShell(t *testing.T) {
	asked := &activity{}
	s := shellOf(asked)
	s.PickProgram()
	s.PickGameFile()
	s.ShareFile("games/a.x1")
	s.ShowKeyboard(true)
	if want := []string{"program", "game file", "share games/a.x1", "keyboard"}; !slices.Equal(asked.asked, want) {
		t.Errorf("asked for %q", asked.asked)
	}
}

func TestFilesAndKeys(t *testing.T) {
	SetDataDir(t.TempDir())
	shell := &activity{}
	SetShell(shell)
	SetDevice(true)
	update(t)
	app.PickProgram()
	if want := []string{"program"}; !slices.Equal(shell.asked, want) {
		t.Errorf("asked for %q", shell.asked)
	}
	data := []byte("orders")
	if got := ImportGameFile("a.x1", data); got != "" {
		t.Fatal(got)
	}
	clear(data) // as gomobile may do after the call
	update(t)
	if got := ExportFile(filepath.Join("games", "a.x1")); string(got) != "orders" {
		t.Errorf("the file has %q", got)
	}
	for _, name := range []string{"games/b.x1", "../a", "/etc/hosts"} {
		if got := ExportFile(name); got != nil {
			t.Errorf("%s gives %d bytes", name, len(got))
		}
	}
	if got := Background(); got != "" {
		t.Errorf("without a game: %q", got)
	}
	// the message about the file goes with back; with nothing open the game asks before it ends
	windows := len(app.Stack.Layers())
	Back()
	update(t)
	if n := len(app.Stack.Layers()); n != windows-1 {
		t.Errorf("%d windows after back, %d before", n, windows)
	}
	TypeText("a")
	TypeDelete()
	TypeEnter()
	update(t)
	if n := len(shell.asked); shell.asked[n-1] != "keyboard" {
		t.Errorf("enter leaves the keyboard: %q", shell.asked)
	}
	Select(true)
	Select(false)
	update(t)
	if n := len(app.Stack.Layers()); n != windows-1 {
		t.Errorf("%d windows after some keys", n)
	}
	if n := len(shell.asked); shell.asked[n-1] != "program" {
		t.Errorf("select does not press the only button: %q", shell.asked)
	}
}

type worklet struct {
	sent    chan []byte
	session int
}

func (w *worklet) StartWorklet(session int) error {
	if w.sent == nil {
		return errors.New("no worklet")
	}
	w.session = session
	return nil
}
func (w *worklet) SendToWorklet(data []byte) { w.sent <- data }
func (w *worklet) StopWorklet()              { NetWorkletEnded(w.session) }

// TestNetBridge looks only at the way of the bytes; package netplay tests what they mean.
func TestNetBridge(t *testing.T) {
	SetDataDir(t.TempDir())
	SetNetSink(&worklet{})
	if _, err := app.NewPear().Host([32]byte{1}); err == nil {
		t.Error("hosting without a worklet")
	}
	w := &worklet{sent: make(chan []byte, 10)}
	SetNetSink(w)
	done := make(chan error)
	go func() {
		_, err := app.NewPear().Host([32]byte{1})
		done <- err
	}()
	select {
	case data := <-w.sent:
		if len(data) == 0 {
			t.Error("an empty frame")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing for the worklet")
	}
	NetFrameFromWorklet(w.session, []byte{1, 0, 0, 0, 200}) // no frame
	NetWorkletEnded(w.session)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("the end of the worklet is not noticed")
	}
}
