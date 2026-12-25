package ui

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// hostNet hosts the game of a folder in the local network, on any port, and answers the port.
func hostNet(t *testing.T, a *App, folder, hours string) (port int) {
	t.Helper()
	a.netHostFile(folder, "Three")
	fields := ofType[*widget.TextField](t, a)
	fields[0].SetText("port")
	push(t, a, "Host")
	says(t, a, "the port must be a number", "OK")
	fields[0].SetText("0")
	fields[1].SetText("9999")
	push(t, a, "Host")
	says(t, a, "the hours must be a number", "OK")
	fields[1].SetText(hours)
	push(t, a, "Host")
	until(t, a, "the network game", idle(a))
	if a.files.srv == nil {
		t.Fatalf("no network game: %q", written(a))
	}
	t.Cleanup(func() {
		if a.files.srv != nil {
			a.files.srv.close()
		}
	})
	srv := a.files.srv
	return srv.port
}

// join connects a new program with the host and plays the race with this place in the list.
func join(t *testing.T, host *App, port, row int, password string) *App {
	t.Helper()
	a, _ := newProgram(t)
	a.Command(CmdNetJoin)
	fields := ofType[*widget.TextField](t, a)
	push(t, a, "Join")
	says(t, a, "a game code has", "OK")
	fields[0].SetText(strings.ToLower(host.files.srv.code))
	push(t, a, "Join")
	says(t, a, "the address", "OK")
	fields[1].SetText(fmt.Sprint("127.0.0.1:", port))
	push(t, a, "Join")
	until(t, a, "the connection", idle(a))
	list := ofType[*widget.List](t, a)[0]
	if len(list.Rows) != 2 {
		t.Fatalf("races %q", list.Rows)
	}
	push(t, a, "Play")
	says(t, a, "choose your race", "OK")
	list.Select(row)
	if password != "" {
		push(t, a, "Play")
		until(t, a, "the answer", idle(a))
		says(t, a, netplay.Refusal{Code: netplay.WrongLogin}.Error(), "OK")
		ofType[*widget.TextField](t, a)[0].SetText(password)
	}
	push(t, a, "Play")
	until(t, a, "the turn", idle(a))
	if a.Game == nil || int(a.Game.Player) != row || year(a) != 2400 {
		t.Fatalf("no turn: %q", written(a))
	}
	onlyWindow(t, a)
	return a
}

func TestNetworkGame(t *testing.T) {
	h, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, h, folder, "", "abc")
	port := hostNet(t, h, folder, "2")
	srv := h.files.srv
	hurry(t, h)
	texts := strings.Join(written(h), "|")
	for _, want := range []string{srv.code, "not encrypted", "without a password", "(no password)", "computer", "Year 2400, the turn is made in ", fmt.Sprint(":", port)} {
		if !strings.Contains(texts, want) {
			t.Errorf("%q is not in %q", want, texts)
		}
	}
	push(t, h, "Close")
	h.Command(CmdNetHost) // the window again
	one, two := join(t, h, port, 0, ""), join(t, h, port, 1, "abc")
	if !strings.HasPrefix(two.files.folder, two.Dir) || len(two.Settings.RecentFiles) != 0 {
		t.Error("the files are in", two.files.folder)
	}

	// both submit, and the next year comes to both
	state := func(player int) netplay.State {
		st, _ := srv.server.Status()
		if len(st.Players) == 0 {
			return -9
		}
		return st.Players[player].State
	}
	one.Command(CmdSubmit)
	until(t, one, "the orders of player 1", func() bool { return state(0) == netplay.TurnedIn })
	one.Command(CmdWait)
	push(t, one, "Stop Waiting")
	says(t, one, one.Text(394), "Yes")
	until(t, one, "that the orders are taken back", func() bool { return state(0) == netplay.NotSubmitted })
	one.Command(CmdSubmit)
	two.Command(CmdPassword)
	for _, id := range []int{idPasswordText, idPasswordAgain} {
		field(top(t, two), id).SetText("new")
	}
	top(t, two).Default.OnClick()
	two.Command(CmdWait)
	until(t, two, "the next year at the host", func() bool { st, _ := srv.server.Status(); return st.Year == 1 })
	if err := srv.server.Err(); err != nil {
		t.Fatal(err)
	}
	if used, err := srv.game.InUse(); err != nil || !used {
		t.Error("the game is not marked as in use any more", err)
	}
	// the programs ask every 30 seconds; new orders make them talk with the host at once
	one.files.net.send([]byte("x"))
	two.files.net.send([]byte("x"))
	for _, a := range []*App{one, two} {
		until(t, a, "the next year", func() bool {
			return len(a.Stack.Layers()) > 1 && len(ofType[*clock](t, a)) == 0 || a == two && len(ofType[*widget.TextField](t, a)) > 0
		})
		if a == two { // the original asks for a new password too
			field(top(t, a), idPasswordText).SetText("new")
			top(t, a).Default.OnClick()
		}
		if year(a) != 2401 {
			t.Error("year", year(a))
		}
		says(t, a, a.Text(694), "OK")
		onlyWindow(t, a)
	}
	if two.files.net.hash.Load() != engine.PasswordHash([]byte("new")) {
		t.Error("the new password is not used")
	}

	// a refused file is reported
	one.files.net.send([]byte("x"))
	until(t, one, "the refusal", func() bool { return len(one.Stack.Layers()) > 1 })
	push(t, one, "OK")

	// the host by hand: orders in, a turn out, and the turn now
	hurry(t, h)
	export, in := t.TempDir(), t.TempDir()
	srv.list.Select(1)
	hurry(t, h)
	h.Settings.Extra[folderSetting] = export
	push(t, h, "Export Turn...")
	push(t, h, "Save")
	want, err := os.ReadFile(filepath.Join(folder, "Three.m2"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(export, "Three.m2")); err != nil || !bytes.Equal(got, want) {
		t.Error("the exported turn", err)
	}
	by, _ := newProgram(t)
	by.askedPassword("new")
	by.openPath(filepath.Join(export, "Three.m2"))
	if by.Game == nil {
		t.Fatalf("the exported files cannot be played: %q", written(by))
	}
	by.Command(CmdSubmit)
	push(t, h, "Import Orders...")
	write(t, h, "Three.x2")
	push(t, h, "Open")
	if state(1) != netplay.TurnedIn {
		t.Error("the orders are not taken", state(1))
	}
	if err := os.WriteFile(filepath.Join(in, "bad.x1"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.Settings.Extra[folderSetting] = in
	push(t, h, "Import Orders...")
	write(t, h, "bad.x1")
	push(t, h, "Open")
	says(t, h, h.fileText(files.MsgNotAGame, "the orders file"), "OK")
	push(t, h, "Generate Now")
	says(t, h, "Make the next turn now", "Yes")
	until(t, h, "the turn", func() bool { st, _ := srv.server.Status(); return st.Year == 2 })

	// the host goes away; the player is told once, and the program goes on
	one.Command(CmdClose)
	if one.files.net != nil {
		t.Error("the connection stays")
	}
	push(t, h, "Stop Hosting")
	until(t, h, "the end", idle(h))
	onlyWindow(t, h)
	if used, err := srv.game.InUse(); err != nil || used || h.files.srv != nil {
		t.Error("the game is still in use", err)
	}
	two.files.net.send([]byte("x"))
	until(t, two, "the message", func() bool { return len(two.Stack.Layers()) > 1 })
	says(t, two, "the host cannot be reached", "OK")
	two.leaveProgram()
}

func TestJoinFails(t *testing.T) {
	h, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, h, folder)
	port := hostNet(t, h, folder, "0")
	if strings.Contains(strings.Join(written(h), "|"), "the turn is made in") {
		t.Error("there is a deadline")
	}
	a, _ := newProgram(t)
	a.connect("ABCD-EFGH-JKLM", overLAN, fmt.Sprint("127.0.0.1:", port))
	until(t, a, "the refusal", idle(a))
	says(t, a, netplay.ErrNotAccepted.Error(), "OK")

	// the player stops while nobody answers
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	a.connect("ABCD-EFGH-JKLM", overLAN, silent.Addr().String())
	time.Sleep(10 * time.Millisecond)
	top(t, a).OnEscape()
	until(t, a, "the end", idle(a))
	onlyWindow(t, a)

	// ... or changes his mind before he chooses a race
	a.connect(h.files.srv.code, overLAN, fmt.Sprint("127.0.0.1:", port))
	until(t, a, "the connection", idle(a))
	push(t, a, "Cancel")
	onlyWindow(t, a)

	// nobody else can use the port
	b, _ := newProgram(t)
	other := t.TempDir()
	twoPeople(t, b, other)
	b.startServer(mustOpenHost(t, b, other, "Three"), overLAN, port, 0)
	until(t, b, "the refusal", idle(b))
	push(t, b, "OK")
	if b.files.srv != nil {
		t.Error("two hosts at one port")
	}
	h.leaveProgram()
}

func TestInternetNotInstalled(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	a.Settings.Extra = map[string]string{"bare": t.TempDir()}
	a.netHostFile(folder, "Three")
	over := ofType[*widget.Radio](t, a)[0].Group
	over.Choose(overInternet)
	over.OnChange(overInternet)
	if !ofType[*widget.TextField](t, a)[0].Disabled {
		t.Error("the port can be changed")
	}
	push(t, a, "Host")
	until(t, a, "the refusal", idle(a))
	says(t, a, netplay.ErrNotInstalled.Error(), "OK")
	a.Command(CmdNetJoin)
	over = ofType[*widget.Radio](t, a)[0].Group
	over.Choose(overInternet)
	over.OnChange(overInternet)
	ofType[*widget.TextField](t, a)[0].SetText("ABCD-EFGH-JKLM")
	push(t, a, "Join")
	until(t, a, "the refusal", idle(a))
	says(t, a, netplay.ErrNotInstalled.Error(), "OK")
	onlyWindow(t, a)
}

// TestNetworkGameOverInternet needs the network program and the network.
func TestNetworkGameOverInternet(t *testing.T) {
	if os.Getenv("STARS_NET_TESTS") != "1" {
		t.Skip("STARS_NET_TESTS is not 1: this test uses the internet")
	}
	dir := os.Getenv("STARS_BARE")
	if dir == "" {
		t.Skip("STARS_BARE is not set: it names the folder that tools/fetch_bare.go filled")
	}
	h, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, h, folder)
	h.Settings.Extra = map[string]string{"bare": dir}
	h.startServer(mustOpenHost(t, h, folder, "Three"), overInternet, 0, 0)
	until(t, h, "the network game", idle(h))
	if h.files.srv == nil {
		t.Fatalf("no network game: %q", written(h))
	}
	if texts := strings.Join(written(h), "|"); !strings.Contains(texts, "Internet:  ") || !strings.Contains(texts, "is encrypted") {
		t.Error("the window says", texts)
	}
	a, _ := newProgram(t)
	a.Settings.Extra = map[string]string{"bare": dir}
	a.connect(h.files.srv.code, overInternet, "")
	until(t, a, "the connection", idle(a))
	ofType[*widget.List](t, a)[0].Select(0)
	push(t, a, "Play")
	until(t, a, "the turn", idle(a))
	if a.Game == nil || year(a) != 2400 {
		t.Fatalf("no turn: %q", written(a))
	}
	a.leaveProgram()
	h.leaveProgram()
}

func TestRaceName(t *testing.T) {
	race := engine.Player{}
	copy(race.Name[:], "Human")
	copy(race.PluralName[:], "Humans")
	for want, form := range map[string]client.NameForm{"Human": {}, "Humans": {Plural: true}, "The Humans": {Start: true, Plural: true, Article: true}, "the Human": {Article: true}} {
		if got := client.RaceName(&race, form); got != want {
			t.Errorf("%+v: %q and not %q", form, got, want)
		}
	}
}
