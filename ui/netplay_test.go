package ui

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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
	// the programs ask every 30 seconds; this makes them talk with the host at once
	one.files.net.wake <- struct{}{}
	two.files.net.wake <- struct{}{}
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
	says(t, h, h.fileText(files.MsgNotAGame, "bad.x1"), "OK")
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

// stateOf is the state of a player at the host.
func stateOf(a *App, player int) (year int, state netplay.State) {
	st, _ := a.files.srv.server.Status()
	if len(st.Players) == 0 { // the turn is being made
		return -1, -9
	}
	return st.Year, st.Players[player].State
}

func arrives(t *testing.T, a, h *App, want netplay.State) {
	t.Helper()
	until(t, a, "the state at the host", func() bool { _, s := stateOf(h, 0); return s == want })
}

// makeYear makes the next turn at the host by hand.
func makeYear(t *testing.T, h *App) {
	t.Helper()
	before, _ := stateOf(h, 0)
	until(t, h, "the button", func() bool { // the window learns a little later that the last turn is made
		return slices.ContainsFunc(ofType[*widget.Button](t, h), func(b *widget.Button) bool {
			return b.Text == "Generate Now" && !b.Hidden && !b.Disabled
		})
	})
	push(t, h, "Generate Now")
	says(t, h, "Make the next turn now", "Yes")
	until(t, h, "the turn", func() bool { y, _ := stateOf(h, 0); return y == before+1 })
}

// joinLate joins as the first player, in a program that may have files of the game already.
func joinLate(t *testing.T, a, h *App, port int) {
	t.Helper()
	a.connect(h.files.srv.code, overLAN, fmt.Sprint("127.0.0.1:", port))
	until(t, a, "the connection", idle(a))
	ofType[*widget.List](t, a)[0].Select(0)
	push(t, a, "Play")
	until(t, a, "the turn", idle(a))
	if a.Game == nil {
		t.Fatalf("no turn: %q", written(a))
	}
}

// A turn file has several years when the player has missed some.
func TestJoinAfterMissedYear(t *testing.T) {
	for _, missed := range []int{0, 1, 3} {
		t.Run(fmt.Sprint(missed), func(t *testing.T) {
			h, _ := newProgram(t)
			folder := t.TempDir()
			twoPeople(t, h, folder)
			port := hostNet(t, h, folder, "0")
			for range missed {
				makeYear(t, h)
			}
			a, _ := newProgram(t)
			joinLate(t, a, h, port)
			for len(a.Stack.Layers()) > 1 { // years of data read
				push(t, a, "OK")
			}
			if year(a) != 2400+missed {
				t.Fatal("year", year(a))
			}
			a.Command(CmdSubmit)
			arrives(t, a, h, netplay.TurnedIn)
			onlyWindow(t, a)

			// two years are made while the player is there, one without orders and one with orders that come too late
			a.Command(CmdSave) // takes the orders back
			arrives(t, a, h, netplay.NotSubmitted)
			for n := range 2 {
				makeYear(t, h)
				if n == 1 {
					a.Command(CmdSubmit)
					until(t, a, "the message", func() bool { return len(a.Stack.Layers()) > 1 })
					says(t, a, "the host has made the next turn without your last orders", "OK")
				} else {
					a.files.net.wake <- struct{}{}
				}
				until(t, a, "the next year", func() bool { return len(a.Stack.Layers()) > 1 })
				says(t, a, a.Text(694), "OK")
				for len(a.Stack.Layers()) > 1 {
					push(t, a, "OK")
				}
				if year(a) != 2401+missed+n {
					t.Fatal("year", year(a))
				}
			}
			if a.files.net.waiting() != nil {
				t.Error("orders of an old year are waiting")
			}
			a.Command(CmdSubmit)
			arrives(t, a, h, netplay.TurnedIn)
			if y, _ := stateOf(h, 0); y != missed+2 {
				t.Error("the host is in year", y)
			}

			// orders that the player takes back too late are nothing to tell about
			makeYear(t, h)
			a.Command(CmdSave)
			until(t, a, "the next year", func() bool { return len(a.Stack.Layers()) > 1 })
			says(t, a, a.Text(694), "OK")
			if a.files.net.waiting() != nil {
				t.Error("orders of an old year are waiting")
			}
			a.closeGame()
			h.leaveProgram()
		})
	}
}

func TestOrdersSentAfterRejoin(t *testing.T) {
	h, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, h, folder)
	port := hostNet(t, h, folder, "0")
	a, _ := newProgram(t)
	joinLate(t, a, h, port)
	hostAgain := func() {
		h.closeGame()
		port = hostNet(t, h, folder, "0")
	}
	goAway := func() {
		push(t, h, "Stop Hosting")
		until(t, h, "the end", idle(h))
	}

	// orders that were only saved are not sent
	a.Command(CmdSave)
	a.Command(CmdClose)
	onlyWindow(t, a)
	joinLate(t, a, h, port)
	if a.files.net.waiting() != nil || a.files.net.submitted {
		t.Error("orders are sent that were not submitted")
	}

	// the host goes away, and the player submits, and orders a new password
	goAway()
	a.Command(CmdPassword)
	for _, id := range []int{idPasswordText, idPasswordAgain} {
		field(top(t, a), id).SetText("new")
	}
	top(t, a).Default.OnClick()
	a.Command(CmdWait)
	hurry(t, a)
	expect(t, a, "The host does not have your orders yet...")
	until(t, a, "the message", func() bool { return a.files.net.cutOff.Load() && len(a.Stack.Layers()) > 2 })
	says(t, a, "the host cannot be reached", "OK")
	push(t, a, "Stop Waiting")
	says(t, a, a.Text(394), "No")
	a.Command(CmdClose)
	until(t, a, "the question", idle(a))
	says(t, a, "The host does not have your orders yet", "No")
	if a.Game == nil {
		t.Fatal("the game is closed")
	}
	a.Command(CmdClose)
	until(t, a, "the question", idle(a))
	says(t, a, "The host does not have your orders yet", "Yes")
	if a.Game != nil {
		t.Fatal("the game is open")
	}
	hostAgain()
	if _, s := stateOf(h, 0); s != netplay.NoOrders {
		t.Fatal("state", s)
	}
	joinLate(t, a, h, port)
	arrives(t, a, h, netplay.TurnedIn)
	until(t, a, "that nothing waits", func() bool { return a.files.net.waiting() == nil })
	if _, err := os.Stat(a.files.net.mark()); err == nil {
		t.Error("the mark stays")
	}
	if a.files.net.newHash.Load() != engine.PasswordHash([]byte("new")) {
		t.Error("the ordered password is forgotten")
	}

	// the host has them: joining again sends nothing, but the player can take them back, even while the host is away
	a.Command(CmdClose)
	joinLate(t, a, h, port)
	if a.files.net.waiting() != nil || !a.files.net.submitted {
		t.Error("the orders are sent again")
	}
	goAway()
	a.Command(CmdSave)
	until(t, a, "the message", func() bool { return len(a.Stack.Layers()) > 1 })
	says(t, a, "the host cannot be reached", "OK")
	a.Command(CmdClose)
	until(t, a, "the question", idle(a))
	says(t, a, "The host does not have your orders yet", "Yes")
	hostAgain()
	joinLate(t, a, h, port)
	arrives(t, a, h, netplay.NotSubmitted)

	// closing right after Submit still sends them
	a.Command(CmdSubmit)
	a.Command(CmdClose)
	until(t, a, "the end", func() bool { return a.Game == nil })
	if _, s := stateOf(h, 0); s != netplay.TurnedIn {
		t.Error("the orders are lost", s)
	}

	// orders of an older year are not sent, whatever their mark says
	makeYear(t, h)
	net := filepath.Join(a.Dir, "network")
	marks, _ := filepath.Glob(filepath.Join(net, "*"))
	if len(marks) != 1 {
		t.Fatal(marks)
	}
	if err := os.WriteFile(filepath.Join(marks[0], "Game.x1.unsent"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a.connect(h.files.srv.code, overLAN, fmt.Sprint("127.0.0.1:", port))
	until(t, a, "the connection", idle(a))
	ofType[*widget.List](t, a)[0].Select(0)
	ofType[*widget.TextField](t, a)[0].SetText("new")
	push(t, a, "Play")
	until(t, a, "the turn", idle(a))
	if a.Game == nil || year(a) != 2401 || a.files.net.waiting() != nil || a.files.net.submitted {
		t.Fatalf("an old order file is sent: %q", written(a))
	}
	if _, err := os.Stat(a.files.net.mark()); err == nil {
		t.Error("the mark stays")
	}
	onlyWindow(t, a)
	a.closeGame()
	h.leaveProgram()
}

// pipes is a transport in memory. The host can go away and come back.
type pipes struct {
	calls chan net.Conn
	gone  chan struct{} // closed when the present host has gone
}

type pipeEnd struct{ net.Conn }

func (pipeEnd) RemoteID() string { return "pipe" }

type pipeListener struct {
	pipes
	close func()
}

func (p *pipes) Host([32]byte) (netplay.Listener, error) {
	gone := make(chan struct{})
	p.gone = gone
	return &pipeListener{*p, sync.OnceFunc(func() { close(gone) })}, nil
}

func (l *pipeListener) Accept() (netplay.Conn, error) {
	select {
	case c := <-l.calls:
		return pipeEnd{c}, nil
	case <-l.gone:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error { l.close(); return nil }

func (p *pipes) Join(ctx context.Context, _ [32]byte) (netplay.Conn, error) {
	a, b := net.Pipe()
	select {
	case p.calls <- b:
		return pipeEnd{a}, nil
	case <-p.gone:
		return nil, errors.New("nobody is there")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// The same over a transport in memory: years missed before joining, and orders for a host that is away.
func TestMissedYearsInMemory(t *testing.T) {
	for _, missed := range []int{1, 3} {
		h, _ := newProgram(t)
		folder := t.TempDir()
		twoPeople(t, h, folder)
		game := mustOpenHost(t, h, folder, "Three")
		for range missed {
			if err := game.Generate(time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		keys, err := netplay.DeriveKeys(netplay.NewCode())
		if err != nil {
			t.Fatal(err)
		}
		way := &pipes{calls: make(chan net.Conn)}
		a, _ := newProgram(t)
		var server *netplay.Server
		host := func() {
			l, _ := way.Host(keys.Topic)
			server = netplay.NewServer(netplay.HostGame(mustOpenHost(t, h, folder, "Three")), keys, time.Now)
			go server.Serve(l)
		}
		play := func() {
			n := &netJoined{a: a, keys: keys, way: way, wake: make(chan struct{}, 1), ended: make(chan struct{})}
			n.ctx, n.cancel = context.WithCancel(context.Background())
			races := widget.NewDialog("Races", image.Pt(100, 100))
			races.Show(a.Stack)
			n.enter(races)
			until(t, a, "the turn", idle(a))
			for len(a.Stack.Layers()) > 1 { // years of data read
				push(t, a, "OK")
			}
			if a.Game == nil || year(a) != 2400+missed {
				t.Fatalf("no turn of this year: %q", written(a))
			}
		}
		turnedIn := func() bool { st, _ := server.Status(); return st.Players[0].State == netplay.TurnedIn }

		host()
		play()
		server.Close()
		a.Command(CmdSubmit)
		until(t, a, "the message", func() bool { return len(a.Stack.Layers()) > 1 })
		says(t, a, "the host cannot be reached", "OK")
		a.Command(CmdClose)
		until(t, a, "the question", idle(a))
		says(t, a, "The host does not have your orders yet", "Yes")
		host()
		if turnedIn() {
			t.Fatal("the host has the orders already")
		}
		play()
		until(t, a, "the orders", turnedIn)
		a.closeGame()
		server.Close()
	}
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
	push(t, a, "Cancel") // the dialog is there again
	onlyWindow(t, a)
}

func TestBareIsOffered(t *testing.T) {
	name := "bare"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var archive bytes.Buffer
	z := gzip.NewWriter(&archive)
	w := tar.NewWriter(z)
	const program = "no program: it cannot start"
	w.WriteHeader(&tar.Header{Name: "package/bin/" + name, Mode: 0o644, Size: int64(len(program))})
	w.Write([]byte(program))
	w.Close()
	z.Close()
	var asked atomic.Int32
	hang, hanging := make(chan struct{}), make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Path == "/slow" {
			hanging <- struct{}{}
			select {
			case <-hang:
			case <-r.Context().Done():
			}
			return
		}
		w.Write(archive.Bytes())
	}))
	defer srv.Close()
	defer close(hang)

	a, _ := newProgram(t)
	folder, network := t.TempDir(), t.TempDir()
	twoPeople(t, a, folder)
	a.Settings.Extra = map[string]string{"bare": network}
	if err := os.WriteFile(filepath.Join(network, "stars-net.bundle"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.bare = netplay.BareRuntime{Version: "1", URL: srv.URL, SHA256: strings.Repeat("0", 64)}
	there := func() bool {
		_, err := os.Stat(filepath.Join(a.Dir, "bare", "1", name))
		return err == nil
	}
	host := func() {
		t.Helper()
		a.netHostFile(folder, "Three")
		ofType[*widget.Radio](t, a)[0].Group.Choose(overInternet)
		push(t, a, "Host")
	}

	host() // No
	push(t, a, "No")
	onlyWindow(t, a)
	if asked.Load() != 0 {
		t.Fatal("it was downloaded without a yes")
	}

	a.joinDialog("ABCD-EFGH-JKLM", overInternet) // a wrong checksum: the player is told, and the dialog is there again
	push(t, a, "Join")
	push(t, a, "Yes")
	until(t, a, "the refusal", idle(a))
	if !strings.Contains(strings.Join(written(a), " "), "SHA-256") || there() {
		t.Errorf("after a wrong checksum: %q, kept: %t", written(a), there())
	}
	push(t, a, "OK")
	push(t, a, "Cancel")
	onlyWindow(t, a)

	good := a.bare
	a.bare.URL += "/slow" // stopped with Escape: no message
	host()
	push(t, a, "Yes")
	<-hanging
	a.Stack.Top().(*widget.Dialog).OnEscape()
	until(t, a, "the end", idle(a))
	onlyWindow(t, a)

	a.bare = good
	a.bare.SHA256 = fmt.Sprintf("%x", sha256.Sum256(archive.Bytes()))
	host()
	push(t, a, "Yes")
	until(t, a, "the start of the program", func() bool { return idle(a)() && there() && len(a.Stack.Layers()) > 1 })
	if a.lacksBare() || strings.Contains(strings.Join(written(a), " "), netplay.ErrNotInstalled.Error()) {
		t.Errorf("bare is not used: %q", written(a))
	}
	push(t, a, "OK") // this one cannot run
	onlyWindow(t, a)
}

func TestJoinKeepsCode(t *testing.T) {
	a, _ := newProgram(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := l.Addr().String()
	l.Close()
	a.Command(CmdNetJoin)
	fields := ofType[*widget.TextField](t, a)
	fields[0].SetText("ABCD-EFGH-JKLM")
	fields[1].SetText(nobody)
	push(t, a, "Join")
	until(t, a, "the message", idle(a))
	says(t, a, "nobody answers at this address (", "OK")
	fields = ofType[*widget.TextField](t, a)
	if fields[0].Text() != "ABCD-EFGH-JKLM" || fields[1].Text() != nobody || fields[1].Disabled {
		t.Errorf("the fields have %q and %q", fields[0].Text(), fields[1].Text())
	}
	push(t, a, "Cancel")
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

// oddGame is a host's game that goes wrong.
type oddGame struct {
	netplay.Game
	universe, turn func() ([]byte, error)
	generate       func() error
}

func (g oddGame) UniverseFile() ([]byte, error) {
	if g.universe != nil {
		return g.universe()
	}
	return g.Game.UniverseFile()
}

func (g oddGame) TurnFile(player int) ([]byte, error) {
	if g.turn != nil {
		return g.turn()
	}
	return g.Game.TurnFile(player)
}

func (g oddGame) Generate(now time.Time) error {
	if g.generate != nil {
		return g.generate()
	}
	return g.Game.Generate(now)
}

// serve hosts a game at a free port, and joins it as the first player.
func serve(t *testing.T, a *App, game netplay.Game) (*netplay.Server, *netJoined) {
	t.Helper()
	code := netplay.NewCode()
	keys, err := netplay.DeriveKeys(code)
	if err != nil {
		t.Fatal(err)
	}
	l, err := netplay.LAN{Address: "127.0.0.1:0"}.Host(keys.Topic)
	if err != nil {
		t.Fatal(err)
	}
	s := netplay.NewServer(game, keys, time.Now)
	go s.Serve(l)
	t.Cleanup(s.Close)
	n := &netJoined{a: a, folder: t.TempDir(), keys: keys, wake: make(chan struct{}, 1), ended: make(chan struct{})}
	n.way = netplay.LAN{Address: fmt.Sprint("127.0.0.1:", l.(*netplay.LANListener).Port())}
	n.ctx, n.cancel = context.WithCancel(context.Background())
	t.Cleanup(func() {
		n.cancel()
		if n.client != nil {
			n.client.Close()
		}
	})
	return s, n
}

func TestBadFilesOfHost(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder, "abc")
	game := func() netplay.Game { return netplay.HostGame(mustOpenHost(t, a, folder, "Three")) } // one for each server: they all run until the end
	hash := engine.PasswordHash([]byte("abc"))
	trouble := func() ([]byte, error) { return nil, errors.New("no file") }
	garbage := func() ([]byte, error) { return []byte("this is no file of a game"), nil }
	for name, c := range map[string]struct {
		game oddGame
		want error // nil = any
	}{
		"no universe":      {oddGame{universe: trouble}, nil},
		"another universe": {oddGame{universe: garbage}, errBadFile},
		"no turn":          {oddGame{turn: trouble}, nil},
		"another turn":     {oddGame{turn: garbage}, errBadFile},
	} {
		c.game.Game = game()
		_, n := serve(t, a, c.game)
		n.hash.Store(hash)
		n.newHash.Store(hash)
		if err := n.ask(true, n.fetchAll); err == nil || c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// the new password counts when the old one is refused
	_, n := serve(t, a, game())
	n.newHash.Store(hash)
	if err := n.ask(true, n.fetchAll); err != nil || !n.loggedIn {
		t.Fatal("the new password is not tried:", err)
	}

	// the connection is gone; the mark of unsent orders cannot be written
	if n.client.Close(); n.fetchAll() == nil {
		t.Error("files from a host that is gone")
	}
	n.client = nil
	if err := n.ask(true, n.fetchAll); err != nil {
		t.Fatal(err)
	}
	readOnly(t, n.folder)
	complains(t, a, "a mark that cannot be written", func() { n.send([]byte("orders")) })
	writable(t, n.folder)
	if n.waiting() == nil {
		t.Error("the orders do not wait")
	}

	// the files cannot be written
	turn := filepath.Join(n.folder, netBase+".m1")
	remove(t, turn)
	if err := os.MkdirAll(filepath.Join(turn, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := n.ask(true, n.fetchTurn); err == nil {
		t.Error("the turn is written over a folder")
	}
	if err := os.RemoveAll(n.folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(n.folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := n.ask(true, n.fetchAll); err == nil {
		t.Error("the universe is written without a folder")
	}

	// a new year whose turn cannot be fetched
	_, n = serve(t, a, oddGame{Game: game(), turn: trouble})
	n.newHash.Store(hash)
	n.year = -1
	if err := n.ask(true, n.exchange); err == nil || n.year != -1 || n.told {
		t.Error("the year without a turn is taken:", err)
	}
}

func TestEnterTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	game := func() netplay.Game { return netplay.HostGame(mustOpenHost(t, a, folder, "Three")) } // one for each server: they all run until the end
	good, err := game().TurnFile(0)
	if err != nil {
		t.Fatal(err)
	}
	races := func(n *netJoined) *widget.List {
		var status netplay.GameStatus
		if err := n.ask(false, func() (err error) { status, err = n.client.Status(); return err }); err != nil {
			t.Fatal(err)
		}
		n.chooseRace(status)
		list := ofType[*widget.List](t, a)[0]
		list.Select(0)
		return list
	}

	// the player gives up while the turn is on its way
	asked, answer := make(chan struct{}), make(chan struct{})
	_, n := serve(t, a, oddGame{Game: game(), turn: func() ([]byte, error) { close(asked); <-answer; return good, nil }})
	races(n).OnOpen(0)
	<-asked
	top(t, a).OnEscape()
	until(t, a, "the end", idle(a))
	close(answer)
	if onlyWindow(t, a); a.Game != nil || a.files.net != nil {
		t.Error("the game is open")
	}

	// a turn that has the right head but is cut off
	_, n = serve(t, a, oddGame{Game: game(), turn: func() ([]byte, error) { return good[:len(good)/2], nil }})
	races(n)
	push(t, a, "Play")
	until(t, a, "the turn", idle(a))
	says(t, a, a.fileText(files.MsgDamaged, netBase+".m1"), "OK")
	if onlyWindow(t, a); a.Game != nil || a.files.net != nil {
		t.Error("a damaged turn is open")
	}

	// the host has hung up while the player was thinking
	_, n = serve(t, a, game())
	list := races(n)
	n.client.Close()
	list.OnOpen(0)
	until(t, a, "the turn", idle(a))
	if a.Game == nil || a.files.net != n {
		t.Fatalf("no turn: %q", written(a))
	}
	a.Command(CmdPassword)
	for _, f := range ofType[*widget.TextField](t, a) {
		f.SetText("abc")
	}
	push(t, a, "OK")
	if hash := engine.PasswordHash([]byte("abc")); n.newHash.Load() != hash || len(a.Game.Log()) != 1 {
		t.Errorf("the connection has the password %d; %d orders", n.newHash.Load(), len(a.Game.Log()))
	}
	a.closeGame()
}

func TestBusyHost(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	h := mustOpenHost(t, a, folder, "Three")
	game := netplay.HostGame(h)
	began, end := make(chan struct{}, 1), make(chan error)
	s, n := serve(t, a, oddGame{Game: game, generate: func() error { began <- struct{}{}; return <-end }})
	if err := n.ask(true, n.fetchAll); err != nil {
		t.Fatal(err)
	}

	// the window of the host
	host := &netHosted{a: a, game: h, server: s, code: "CODE"}
	a.files.srv = host
	a.layout = layoutPhone
	host.show()
	if got := strings.Join(written(a), "|"); !strings.Contains(got, "Keep the app open") {
		t.Errorf("the phone does not say that the app has to stay open: %q", got)
	}
	a.layout = layoutDesktop
	a.Stack.Close(a.Stack.Top())
	a.Command(CmdNetHost)
	expect(t, a, "Game code:  CODE")

	s.GenerateNow()
	<-began
	if state, making := host.look(); !making || state != "The next turn is being made..." {
		t.Error("the host says", state)
	}
	n.told = true
	go n.run()
	n.send([]byte("no orders"))
	time.Sleep(50 * time.Millisecond) // the host answers that he is busy
	end <- errors.New("no power")
	until(t, a, "the refusal of the orders", func() bool { return len(a.Stack.Layers()) == 3 }) // a second later they are sent again
	push(t, a, "OK")
	if state, making := host.look(); making || !strings.HasSuffix(state, "no power") {
		t.Error("the host says", state)
	}
	host.ended = errors.New("no cable")
	hurry(t, a)
	expect(t, a, "Nobody can connect any more: no cable")

	host.list.Select(-1)
	layers := len(a.Stack.Layers())
	if host.export(); len(a.Stack.Layers()) != layers {
		t.Error("the turn of nobody is exported")
	}
	a.files.srv = nil
	a.Stack.Close(a.Stack.Top())
	n.close() // while it waits
	<-n.ended

	// ... and while the host answers
	asked, answer := make(chan struct{}), make(chan struct{})
	_, n = serve(t, a, oddGame{Game: game, turn: func() ([]byte, error) { close(asked); <-answer; return nil, errors.New("late") }})
	n.year = -1
	go n.run()
	n.send([]byte("no orders"))
	<-asked
	n.close()
	close(answer)
	if update(t, a); len(a.Stack.Layers()) != 1 {
		t.Errorf("the player is told: %q", written(a))
	}
}

func TestHostFilesTrouble(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	a.Settings.Extra = map[string]string{folderSetting: folder, portSetting: "4321"}
	twoPeople(t, a, folder)
	h := mustOpenHost(t, a, folder, "Three")
	if a.pearDir() != netplay.PearDir() {
		t.Error("the network program is looked for in", a.pearDir())
	}
	a.Command(CmdNetHost)
	write(t, a, "Three.hst")
	push(t, a, "Open")
	if got := ofType[*widget.TextField](t, a)[0].Text(); got != "4321" {
		t.Error("the port is", got)
	}
	push(t, a, "Cancel")
	onlyWindow(t, a)

	readOnly(t, folder)
	complains(t, a, "a host file that cannot be marked", func() { a.startServer(h, overLAN, 0, 0) })
	if writable(t, folder); a.files.srv != nil {
		t.Error("the game is hosted")
	}

	failure := errors.New("no file")
	bad := oddGame{Game: netplay.HostGame(h), turn: func() ([]byte, error) { return nil, failure }, generate: func() error { return failure }}
	if err := (servedGame{bad, h}).Generate(time.Now()); err != failure {
		t.Error("the error of the turn is", err)
	}
	s, _ := serve(t, a, bad)
	host := &netHosted{a: a, game: h, server: s, list: widget.NewList(image.Rect(0, 0, 100, 100), "one", "two")}
	host.list.Select(0)
	host.export()
	complains(t, a, "a turn that cannot be read", func() { push(t, a, "Save"); push(t, a, "Yes") })

	s, _ = serve(t, a, netplay.HostGame(mustOpenHost(t, a, folder, "Three"))) // the first server still looks at h
	host.server = s
	other := t.TempDir()
	a.Settings.Extra[folderSetting] = other
	host.export()
	readOnly(t, other)
	complains(t, a, "a turn that cannot be written", func() { push(t, a, "Save") })
	writable(t, other)

	unreadable(t, filepath.Join(other, "Three.x1"))
	host.importOrders()
	write(t, a, "Three.x1")
	complains(t, a, "orders that cannot be read", func() { push(t, a, "Open") })
}
