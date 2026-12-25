package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// newProgram starts the program without a game in a window of 1000 by 720.
func newProgram(t *testing.T) (*App, *events) {
	t.Helper()
	exe := readExe(t)
	a, in := newTestApp(t)
	if err := a.ImportProgram(exe); err != nil {
		t.Fatal(err)
	}
	a.Stack.Resize(image.Pt(1000, 720))
	update(t, a)
	a.files.random.Seed(12, a.Assets.Data.Rules.RandomSeedValues)
	return a, in
}

func top(t *testing.T, a *App) *widget.Dialog {
	t.Helper()
	d, ok := a.Stack.Top().(*widget.Dialog)
	if !ok {
		t.Fatalf("no dialog but %T", a.Stack.Top())
	}
	return d
}

// push clicks the button with this text in the dialog at the top.
func push(t *testing.T, a *App, text string) {
	t.Helper()
	d := top(t, a)
	for _, w := range d.Kids {
		b, ok := w.(*widget.Button)
		if !ok || b.Hidden || b.Disabled || strings.ReplaceAll(b.Text, "&", "") != text {
			continue
		}
		at := b.Rect.Min.Add(image.Pt(3, 3))
		a.Stack.Dispatch(widget.Event{Kind: widget.PointerDown, Pos: at, Clicks: 1})
		a.Stack.Dispatch(widget.Event{Kind: widget.PointerUp, Pos: at})
		return
	}
	t.Fatalf("no button %q in %q: %q", text, d.Title, written(a))
}

// write puts a text into the field that has the focus.
func write(t *testing.T, a *App, text string) {
	t.Helper()
	f, ok := a.Stack.Focused().(*widget.TextField)
	if !ok {
		t.Fatalf("%T has the focus", a.Stack.Focused())
	}
	f.SetText(text)
}

// says closes the message at the top, which must begin with the text.
func says(t *testing.T, a *App, text, answer string) {
	t.Helper()
	d := top(t, a)
	for _, w := range d.Kids {
		if l, ok := w.(*widget.Label); ok {
			if got := strings.ReplaceAll(l.Text, "&&", "&"); !strings.HasPrefix(got, text) {
				t.Fatalf("the message is %q and not %q", got, text)
			}
			push(t, a, answer)
			return
		}
	}
	t.Fatalf("no message but %q", d.Title)
}

// until runs the program until something has happened.
func until(t *testing.T, a *App, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); !done(); time.Sleep(time.Millisecond) {
		update(t, a)
		if time.Now().After(end) {
			t.Fatalf("%s does not happen: %q", what, written(a))
		}
	}
}

func idle(a *App) func() bool { return func() bool { return !a.files.busy } }

func year(a *App) int { return 2400 + int(a.Game.Game.Header.Turn) }

func onlyWindow(t *testing.T, a *App) {
	t.Helper()
	if n := len(a.Stack.Layers()); n != 1 {
		t.Errorf("%d windows are open: %q", n, written(a))
	}
}

// newTinyGame makes a game through the simple dialog.
func newTinyGame(t *testing.T, a *App, folder string) {
	t.Helper()
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.Command(CmdNew)
	radios(top(t, a), idFirstSize).Choose(0)
	radios(top(t, a), idFirstDifficulty).Choose(0)
	button(top(t, a), idStart).OnClick()
	write(t, a, "Tiny")
	push(t, a, "Save")
	until(t, a, "the new game", idle(a))
	if a.Game == nil {
		t.Fatalf("no game: %q", written(a))
	}
}

func TestSinglePlayerLoop(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	onlyWindow(t, a)
	h := &a.Game.Game.Header
	if year(a) != 2400 || h.PlayerCount != 2 || !a.forOnePerson() || a.withOthers() || a.CanDo(CmdWait) || !a.CanDo(CmdGenerate) {
		t.Fatalf("the new game: %+v", h)
	}
	for want := 2401; want <= 2403; want++ {
		a.Command(CmdGenerate)
		if a.CanDo(CmdGenerate) || a.CanDo(CmdExit) {
			t.Error("commands are possible while the turn is made")
		}
		until(t, a, "the turn", idle(a))
		onlyWindow(t, a)
		if year(a) != want {
			t.Fatalf("year %d and not %d", year(a), want)
		}
		if err := a.Game.Game.CheckInvariants(); err != nil {
			t.Error(err)
		}
	}
	a.Command(CmdGenerate10)
	says(t, a, a.Text(1312, 10), "No")
	a.Command(CmdGenerate10)
	says(t, a, a.Text(1312, 10), "Yes")
	until(t, a, "ten turns", idle(a))
	if year(a) != 2413 {
		t.Errorf("year %d after ten more", year(a))
	}
	// closed, and opened again from the list of the last files
	a.Command(CmdClose)
	if a.Game != nil || a.files.base != "" {
		t.Fatal("the game is still open")
	}
	a.Command(CmdOpenRecent)
	if a.Game == nil || year(a) != 2413 {
		t.Fatal("the last game is not opened")
	}
}

// change gives an order.
func change(a *App) { a.Game.Changed = true }

func TestCloseAsksToSave(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	x := filepath.Join(folder, "Tiny.x1")
	change(a)
	a.Command(CmdClose)
	d := top(t, a)
	d.OnEscape()
	if a.Game == nil {
		t.Fatal("Escape closes the game")
	}
	a.Command(CmdClose)
	button(top(t, a), 1067).OnClick()
	if _, err := os.Stat(x); a.Game != nil || err == nil {
		t.Error("the turn is stored or still open")
	}
	a.Command(CmdOpenRecent)
	change(a)
	a.Command(CmdClose)
	button(top(t, a), 1065).OnClick()
	if _, err := os.Stat(x); a.Game != nil || err != nil {
		t.Error("the turn is not stored", err)
	}
	a.Command(CmdOpenRecent)
	change(a)
	a.Command(CmdSave)
	if a.Game.Changed {
		t.Error("the turn is not stored")
	}
	a.Command(CmdExit)
	if a.Update() != ebiten.Termination {
		t.Error("the program goes on")
	}
}

func TestSaveFails(t *testing.T) {
	a, _ := newProgram(t)
	folder := filepath.Join(t.TempDir(), "games")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	newTinyGame(t, a, folder)
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	change(a)
	a.Command(CmdSave)
	top(t, a)
	push(t, a, "OK")
	if !a.Game.Changed {
		t.Error("the change is forgotten")
	}
	a.Command(CmdClose)
	button(top(t, a), 1065).OnClick()
	push(t, a, "OK")
	if a.Game == nil {
		t.Error("the unsaved turn is closed")
	}
	a.Command(CmdGenerate)
	push(t, a, "OK")
	onlyWindow(t, a)
}

// twoPeople makes a game with two people and a computer player, and opens it as its host.
func twoPeople(t *testing.T, a *App, folder string, passwords ...string) {
	t.Helper()
	random := a.files.random
	s, _ := newgame.SimpleSettings(0, 0, a.Assets.Data, &random)
	s.Name, s.FileName = "Three", "Three"
	races, err := newgame.MakePlayers([]newgame.Choice{{Plays: newgame.PlaysStandardRace}, {Plays: newgame.PlaysStandardRace, Number: 1},
		{Plays: newgame.PlaysComputer, Number: 0}}, nil, a.Assets.Data, &random)
	if err != nil {
		t.Fatal(err)
	}
	for n, p := range passwords {
		races[n].Password = engine.PasswordHash([]byte(p))
	}
	store, err := host.OpenDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.CreateFrom(store, s, races, a.tables(), random, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestHostMode(t *testing.T) {
	a, in := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	hst := filepath.Join(folder, "Three.hst")
	a.openPath(hst)
	d := top(t, a)
	expect(t, a, "2401")
	names := func(n int) string {
		return client.RaceName(&mustStatus(t, a, folder)[n].Race, client.NameForm{Start: true, Plural: true, Article: true})
	}
	expect(t, a, a.Text(748, names(0), a.Text(701)), a.Text(748, names(2), a.Text(700)))

	button(d, idHostGenerate).OnClick()
	says(t, a, a.Text(612), "Yes")
	until(t, a, "the turn", idle(a))
	expect(t, a, "2402")

	// a second host is warned
	b, _ := newProgram(t)
	b.openPath(hst)
	says(t, b, b.fileText(21, "Three.hst"), "No")
	onlyWindow(t, b)

	// player 2 goes away; the mark is that of nobody else
	d = top(t, a)
	var marks []*playerMark
	for _, w := range d.Kids {
		if m, ok := w.(*playerMark); ok {
			marks = append(marks, m)
		}
	}
	if len(marks) != 3 {
		t.Fatalf("%d marks", len(marks))
	}
	marks[1].OnClick()
	choose(t, a, a.Text(523))
	all := mustStatus(t, a, folder)
	if all[1].PlayedBy() != host.Inactive || all[1].Missing() || !all[0].Missing() {
		t.Errorf("%+v", all)
	}
	marks[1].OnClick()
	choose(t, a, a.Text(523)) // the same again changes nothing
	marks[1].OnClick()
	choose(t, a, a.Text(521))
	if all = mustStatus(t, a, folder); all[1].PlayedBy() != host.Human {
		t.Error("player 2 does not come back")
	}

	// many turns
	a.mouse.Shift = true
	button(d, idHostGenerate).OnClick()
	says(t, a, a.Text(1312, 10), "No")
	a.mouse.Shift, a.mouse.Ctrl = false, true
	button(d, idHostGenerate).OnClick()
	says(t, a, a.Text(1312, 100), "No")
	a.mouse.Shift = true
	button(d, idHostGenerate).OnClick()
	says(t, a, a.Text(1312, 1000), "No")
	a.mouse.Ctrl = false
	button(d, idHostGenerate).OnClick()
	says(t, a, a.Text(1312, 10), "Yes")
	until(t, a, "ten turns", idle(a))
	expect(t, a, "2412")
	a.mouse = widget.Event{}

	// the password of the host
	button(top(t, a), idHostPassword).OnClick()
	field(top(t, a), idPasswordText).SetText("one")
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	says(t, a, a.Text(231), "OK")
	field(top(t, a), idPasswordAgain).SetText("one")
	top(t, a).Default.OnClick()
	top(t, a).Cancel.OnClick()
	onlyWindow(t, a)
	b.openPath(hst) // not in use any more, but with a password
	field(top(t, b), idPasswordText).SetText("two")
	top(t, b).Default.OnClick()
	asked := top(t, b)
	if !asked.Default.Disabled {
		t.Error("the next try is possible at once")
	}
	until(t, b, "the message", func() bool { return top(t, b) != asked })
	says(t, b, b.Text(230), "OK")
	field(top(t, b), idPasswordText).SetText("one")
	top(t, b).Default.OnClick()
	expect(t, b, "2412")
}

func mustOpenHost(t *testing.T, a *App, folder, base string) *host.Game {
	t.Helper()
	store, err := host.OpenDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	h, err := host.Open(store, base, a.tables())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func mustStatus(t *testing.T, a *App, folder string) []host.PlayerStatus {
	t.Helper()
	all, err := mustOpenHost(t, a, folder, "Three").Status()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// hurry makes the clocks of the dialog at the top run at once.
func hurry(t *testing.T, a *App) {
	t.Helper()
	for _, w := range top(t, a).Kids {
		if c, ok := w.(*clock); ok {
			c.next = time.Time{}
		}
	}
	update(t, a)
}

func TestTurnsByFiles(t *testing.T) {
	folder := t.TempDir()
	h, _ := newProgram(t)
	twoPeople(t, h, folder, "", "abc")
	h.openPath(filepath.Join(folder, "Three.hst"))
	button(top(t, h), idHostAuto).OnClick()
	update(t, h)
	expect(t, h, h.Text(778, 2)+"s"+h.Text(779))

	one, _ := newProgram(t)
	one.openPath(filepath.Join(folder, "Three.m1"))
	if one.Game == nil || !one.withOthers() || !one.CanDo(CmdWait) || !one.CanDo(CmdPassword) {
		t.Fatal("player 1 has no turn")
	}
	two, in := newProgram(t)
	two.openPath(filepath.Join(folder, "Three.m2"))
	if two.Game != nil {
		t.Fatal("no password was needed")
	}
	in.typed(t, two, "abc")
	in.key(t, two, widget.Event{Key: widget.KeyEnter})
	if two.Game == nil || two.Game.Player != 1 {
		t.Fatal("player 2 has no turn")
	}

	one.Command(CmdSubmit)
	hurry(t, h)
	expect(t, h, h.Text(778, 1)+h.Text(779))
	two.Command(CmdWait)
	push(t, two, "Stop Waiting")
	says(t, two, two.Text(394), "Cancel")
	push(t, two, "Stop Waiting")
	says(t, two, two.Text(394), "Yes")
	onlyWindow(t, two)
	if all := mustStatus(t, h, folder); all[1].State != 2 || all[0].State != 0 {
		t.Errorf("the turn was not taken back: %+v", all)
	}
	two.Command(CmdGenerateKey) // with others it means to wait
	hurry(t, h)
	until(t, h, "the turn", idle(h))
	hurry(t, two)
	says(t, two, two.Text(694), "OK")
	if year(two) != 2401 {
		t.Error("year", year(two))
	}

	// player 1 was not waiting, and has changed something
	change(one)
	one.Command(CmdSave)
	says(t, one, one.Text(695), "Cancel")
	if year(one) != 2400 {
		t.Error("the turn is replaced")
	}
	one.Command(CmdWait)
	says(t, one, one.Text(695), "OK")
	if year(one) != 2401 || one.Game.Changed {
		t.Error("the new turn is not there")
	}
	push(t, h, "Host Mode...")
	expect(t, h, "2402")

	// a new password holds from the next year on
	two.Command(CmdPassword)
	for _, id := range []int{idPasswordText, idPasswordAgain} {
		field(top(t, two), id).SetText("new")
	}
	top(t, two).Default.OnClick()
	if !two.Game.Changed {
		t.Error("the password is no order")
	}
	two.Command(CmdSubmit)
	one.Command(CmdSubmit)
	button(top(t, h), idHostGenerate).OnClick()
	until(t, h, "the turn", idle(h))
	if all := mustStatus(t, h, folder); all[1].Password != engine.PasswordHash([]byte("new")) {
		t.Error("the password is the old one")
	}
}

// A turn opens without a history file whose content is wrong. The message about it comes before that about the orders.
// With one that is cut off it does not open, and the file stays.
func TestDamagedHistory(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	turn := filepath.Join(folder, "Three.m1")
	a.openPath(turn)
	if a.Game == nil {
		t.Fatal("no game")
	}
	history := a.Game.History(0)
	wrong := bytes.Clone(history)
	wrong[19] ^= 1 << 2       // another type for the first block behind the header
	a.Game.Game.Header.Turn++ // the orders are for another year
	orders := a.Game.Save(a.zipPreset(), false, 0)
	for name, data := range map[string][]byte{"Three.h1": wrong, "Three.x1": orders} {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.openPath(turn)
	says(t, a, a.fileText(files.MsgBadHistory, "Three.h1"), "OK")
	says(t, a, a.fileText(files.MsgFromTheFuture, "Three.x1"), "OK")
	if a.Game == nil || a.Game.Game.Header.Turn != 0 {
		t.Error("the turn is not open")
	}

	a, _ = newProgram(t)
	cut := history[:len(history)/2]
	path := filepath.Join(folder, "Three.h1")
	if err := os.WriteFile(path, cut, 0o600); err != nil {
		t.Fatal(err)
	}
	a.openPath(turn)
	says(t, a, a.fileText(files.MsgCannotOpen, "Three.h1"), "OK")
	if data, err := os.ReadFile(path); a.Game != nil || err != nil || !bytes.Equal(data, cut) {
		t.Errorf("the game is open, or the file has changed: %v", err)
	}
}

func TestOpenRefuses(t *testing.T) {
	a, in := newProgram(t)
	folder := t.TempDir()
	put := func(name string, data string) string {
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	refused := func(path, text string) {
		t.Helper()
		a.openPath(path)
		says(t, a, text, "OK")
		onlyWindow(t, a)
		if a.Game != nil {
			t.Error("a game is open")
		}
	}
	refused(put("a.txt", ""), a.fileText(files.MsgNotAGame, "a.txt"))
	refused(put("a.m17", ""), a.fileText(files.MsgNotAGame, "a.m17"))
	refused(put("a.m1", "x"), a.fileText(4, "a.xy"))
	put("a.xy", "x")
	refused(filepath.Join(folder, "a.m2"), a.fileText(4, "a.m2"))
	a.openPath(filepath.Join(folder, "a.m1"))
	push(t, a, "OK")
	a.openPath(put("a.hst", "x"))
	push(t, a, "OK")
	a.openPath(put("a.r1", "x"))
	push(t, a, "OK")
	onlyWindow(t, a)

	a.Settings.AddRecent(filepath.Join(folder, "gone.m1"))
	a.Command(CmdOpenRecent)
	says(t, a, a.fileText(4, "gone.m1"), "OK")
	a.openRecent(5)
	onlyWindow(t, a)

	// a turn of somebody else under this name
	twoPeople(t, a, folder)
	data, err := os.ReadFile(filepath.Join(folder, "Three.m1"))
	if err != nil {
		t.Fatal(err)
	}
	refused(put("Three.m2", string(data)), a.fileText(files.MsgDamaged, "Three.m2"))

	// the dialog for files
	a.Settings.Extra = map[string]string{folderSetting: filepath.Dir(folder)}
	a.Command(CmdOpen)
	var l *widget.List
	for _, w := range top(t, a).Kids {
		if found, ok := w.(*widget.List); ok {
			l = found
		}
	}
	sub := slices.Index(l.Rows, filepath.Base(folder)+string(filepath.Separator))
	if sub < 0 {
		t.Fatal("the folder is not in the list", l.Rows)
	}
	l.OnOpen(sub)
	if slices.Contains(l.Rows, "a.txt") || !slices.Contains(l.Rows, "Three.m1") || slices.Contains(l.Rows, "Three.xy") {
		t.Error("rows", l.Rows)
	}
	in.typed(t, a, "nothing.m1")
	push(t, a, "Open")
	says(t, a, "the file nothing.m1 cannot be opened", "OK")
	for _, w := range top(t, a).Kids {
		if f, ok := w.(*widget.TextField); ok {
			f.SetText("")
		}
	}
	push(t, a, "Open") // nothing happens
	l.OnOpen(slices.Index(l.Rows, "Three.m1"))
	if a.Game == nil || a.folder() != folder {
		t.Error("the game is not opened, or its folder is forgotten")
	}
	a.Settings.Extra[folderSetting] = filepath.Join(folder, "gone")
	if got := a.folder(); got != filepath.Join(a.Dir, "games") {
		t.Error("folder", got)
	}
}

func TestSinceText(t *testing.T) {
	a, _ := newProgram(t)
	for d, want := range map[time.Duration]string{
		59 * time.Second: a.Text(740, 59),
		61 * time.Second: a.Text(741, 1, 1),
		2*time.Hour + 3*time.Minute + 4*time.Second:        a.Text(742, 2, 3, 4),
		49*time.Hour + 3*time.Minute + 4*time.Second + 1e8: a.Text(743, 2, 1, 3, 4),
	} {
		if got := a.sinceText(d); got != want {
			t.Errorf("%v: %q and not %q", d, got, want)
		}
	}
}

func TestOneHostOnly(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	hst := filepath.Join(folder, "Tiny.hst")
	a.Command(CmdClose)
	a.Command(CmdOpenRecent)
	h, err := a.openHost()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.MarkInUse(true); err != nil {
		t.Fatal(err)
	}
	a.Command(CmdGenerate)
	says(t, a, a.Text(98), "Yes")
	push(t, a, "Stop Waiting")
	says(t, a, a.Text(394), "No")
	onlyWindow(t, a)
	if err := h.MarkInUse(false); err != nil {
		t.Fatal(err)
	}

	// Escape ends the making of many turns, but not before the first
	a.Command(CmdGenerate100)
	says(t, a, a.Text(1312, 100), "Yes")
	top(t, a).OnEscape()
	until(t, a, "the end", idle(a))
	if got := year(a); got < 2401 || got > 2402 {
		t.Error("year", got)
	}

	// the host file is damaged, then gone
	if err := os.WriteFile(hst, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.Command(CmdGenerate)
	push(t, a, "OK")
	a.Command(CmdClose)
	a.Command(CmdOpenRecent)
	a.Command(CmdGenerate)
	push(t, a, "OK")
	onlyWindow(t, a)
	if err := os.Remove(hst); err != nil {
		t.Fatal(err)
	}
	a.openPath(hst)
	push(t, a, "OK")
	onlyWindow(t, a)
}

func TestHostTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	hst := filepath.Join(folder, "Three.hst")
	a.openPath(hst)
	marks := ofType[*playerMark](t, a)
	button(top(t, a), idHostAuto).OnClick()
	if err := os.Remove(hst); err != nil {
		t.Fatal(err)
	}
	hurry(t, a) // the host file cannot be read, and the waiting ends
	push(t, a, "OK")
	onlyWindow(t, a)
	marks[1].OnClick()
	choose(t, a, a.Text(523))
	push(t, a, "OK")
	onlyWindow(t, a)
}

func TestOnlyComputers(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	random := a.files.random
	s, _ := newgame.SimpleSettings(0, 0, a.Assets.Data, &random)
	s.Name, s.FileName = "Three", "Three"
	computer := newgame.Choice{Plays: newgame.PlaysComputer}
	races, err := newgame.MakePlayers([]newgame.Choice{computer, computer}, nil, a.Assets.Data, &random)
	if err != nil {
		t.Fatal(err)
	}
	a.createGame(folder, s, races, func() {})
	until(t, a, "the new game", idle(a))
	if !button(top(t, a), idHostAuto).Disabled {
		t.Error("the host can wait for computers")
	}
	m := &hostMode{a: a, game: mustOpenHost(t, a, folder, "Three"), dialog: top(t, a)}
	m.all = mustStatus(t, a, folder)
	m.autoGenerate()
	update(t, a)
	says(t, a, a.Text(696), "OK")
	button(top(t, a), idHostGenerate).OnClick()
	until(t, a, "the turn", idle(a))
	expect(t, a, "2402")
}

// TestCapitals opens the files of the original, whose names are in capital letters.
func TestCapitals(t *testing.T) {
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	a, _ := newProgram(t)
	folder := t.TempDir()
	if err := os.CopyFS(folder, os.DirFS(filepath.Join(root, "tests", "golden", "turn_1"))); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(folder, "GOLD.X1")); err != nil {
		t.Fatal(err)
	}
	a.openPath(filepath.Join(folder, "GOLD.M1"))
	if a.Game == nil {
		t.Fatalf("no game: %q", written(a))
	}
	before := a.zipPreset()
	if before != a.Game.Me().ZipProduction {
		t.Error("the default template is not that of the player")
	}
	a.Settings.Productions = []ProductionPreset{{Kind: 1, Items: []uint16{0x0102, 0x0304}}}
	if got := a.zipPreset(); got != [26]uint8{1, 2, 2, 1, 4, 3} {
		t.Errorf("the default template is %v", got)
	}
	change(a)
	a.Command(CmdSave)
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(entries, func(e os.DirEntry) bool { return e.Name() == "GOLD.X1" }) {
		t.Error("the orders are not in GOLD.X1", entries)
	}
}

func TestCloseWindow(t *testing.T) {
	first, _ := newTestApp(t)
	if first.closeWindow(); first.Update() != ebiten.Termination {
		t.Error("the first screen cannot be closed")
	}
	a, _ := newProgram(t)
	newTinyGame(t, a, t.TempDir())
	change(a)
	a.closeWindow()
	button(top(t, a), 1065).OnClick()
	if _, err := os.Stat(a.files.path("x1")); err != nil || a.Update() != ebiten.Termination {
		t.Error("the turn is not saved before the window closes", err)
	}
}

func TestWrongPasswordsCostTime(t *testing.T) {
	a, _ := newProgram(t)
	for before, want := range map[int]time.Duration{0: time.Second, 9: 5 * time.Second, 99: 10 * time.Second} {
		a.files.passwords.wrong = before
		cancelled := false
		a.askPassword(1, false, func(string) { t.Error("a wrong password is right") }, func() { cancelled = true })
		top(t, a).Default.OnClick()
		if left := time.Until(ofType[*clock](t, a)[0].next); left > want || left < want-time.Second/2 {
			t.Errorf("after %d wrong ones: %v and not %v", before, left, want)
		}
		if top(t, a).Cancel.OnClick(); !cancelled {
			t.Error("not cancelled")
		}
	}
}

func TestFolders(t *testing.T) {
	a, _ := newProgram(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.m1"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var got string
	a.chooseFile(fileChoice{title: "x", filter: "m", chosen: func(path string) { got = path }})
	write(t, a, dir) // the name of a folder leads into it
	push(t, a, "Open")
	list := ofType[*widget.List](t, a)[0]
	if !slices.Contains(list.Rows, "a.m1") {
		t.Fatal("rows", list.Rows)
	}
	list.OnSelect(slices.Index(list.Rows, "a.m1"))
	push(t, a, "Open")
	if got != filepath.Join(dir, "a.m1") || a.Settings.Extra[folderSetting] != dir {
		t.Error("chosen", got)
	}
	// the games' own folder cannot be made
	a.Settings.Extra = nil
	a.Dir = filepath.Join(dir, "a.m1")
	a.Command(CmdOpen)
	texts := strings.Join(written(a), "|")
	if !strings.Contains(texts, "a.m1") || len(a.Stack.Layers()) < 3 {
		t.Error("no message about the folder:", texts)
	}
}

func TestGenerateFromMenuAsks(t *testing.T) {
	const isHosted = 98
	a, in := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	a.openPath(filepath.Join(folder, "Three.m1"))
	turnedIn := func() bool { return mustStatus(t, a, folder)[0].State == 0 }
	orders := filepath.Join(folder, "Three.x1")
	a.Command(CmdGenerate)
	if turnedIn() {
		t.Error("turned in before the answer")
	}
	says(t, a, a.Text(isHosted), "No")
	if _, err := os.Stat(orders); err == nil || turnedIn() {
		t.Error("turned in after No")
	}
	onlyWindow(t, a)
	a.Command(CmdGenerate)
	says(t, a, a.Text(isHosted), "Yes")
	push(t, a, "Stop Waiting")
	says(t, a, a.Text(394), "Yes")

	in.key(t, a, widget.Event{Key: widget.KeyF1 + 8})
	if !turnedIn() {
		t.Error("F9 does not turn in")
	}
	push(t, a, "Stop Waiting")
	says(t, a, a.Text(394), "Yes")
}

func TestShiftAndControlEndTheYears(t *testing.T) {
	a, _ := newProgram(t)
	newTinyGame(t, a, t.TempDir())
	a.stopKeys = func() bool { return true }
	a.makeTurns(mustOpenHost(t, a, a.files.folder, "Tiny"), 100, func(err error) {
		if err != nil {
			t.Error(err)
		}
	})
	until(t, a, "the end", idle(a))
	if got := yearOf(t, a.files.folder, "Tiny"); got != 2401 {
		t.Error("the years go on to", got)
	}
}

func TestFileTexts(t *testing.T) {
	a, _ := newProgram(t)
	for _, n := range []int{0, 1, 2, 17, 18, 19, 20, 21, 25, 27, 28, 30, 527, 528} {
		if text := a.fileText(n, "GAME.X1"); strings.Contains(text, `\`) || !strings.Contains(text, "GAME.X1") {
			t.Errorf("text %d: %q", n, text)
		}
	}
}

func TestMessageNamesFile(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	a.Command(CmdSave)
	a.Command(CmdClose)
	for _, test := range []struct {
		file string
		text int
	}{{"Tiny.x1", files.MsgBadOrders}, {"Tiny.xy", files.MsgBadUniverse}} {
		path := filepath.Join(folder, test.file)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		bad := []byte("garbage")
		if test.text == files.MsgBadOrders {
			bad = data[:30]
		}
		if err := os.WriteFile(path, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		a.openPath(filepath.Join(folder, "Tiny.m1"))
		says(t, a, a.fileText(test.text, test.file), "OK")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInWords(t *testing.T) {
	_, missing := os.Stat(filepath.Join(t.TempDir(), "x"))
	for want, err := range map[string]error{
		"there is no such file or folder (":         missing,
		"nobody answers at this address (":          &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)},
		"the other side has ended the connection (": io.EOF,
		"there was no answer in time (":             context.DeadlineExceeded,
		"this address is not known (":               &net.DNSError{Name: "x"},
		"this file or folder may not be used (":     fs.ErrPermission,
		"the port must be a number":                 errors.New("the port must be a number"),
	} {
		if got := inWords(err); !strings.HasPrefix(got, want) || !strings.Contains(got, err.Error()) {
			t.Errorf("%q and not %q", got, want)
		}
	}
}
