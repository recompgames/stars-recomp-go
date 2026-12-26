package ui

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	addressSetting = "address" // in Settings.Extra
	netBase        = "Game"    // the name of a network game's files
	dialTime       = 60 * time.Second
)

// netJoined is the connection to the host of the open game. The files travel between the host and a folder of this
// device, and the rest of the program works on that folder.
type netJoined struct {
	a      *App
	keys   netplay.Keys
	way    netplay.Transport
	pear   *netplay.Pear // nil in a local network
	ctx    context.Context
	cancel context.CancelFunc
	ended  chan struct{} // run has returned

	player  int
	folder  string
	gameID  uint32
	hash    atomic.Uint32 // of the race's password
	newHash atomic.Uint32 // of the one that was ordered
	wake    chan struct{} // there is something for the host
	cutOff  atomic.Bool   // the host cannot be reached, and the player knows it

	mu     sync.Mutex
	unsent []byte // the newest orders, until the host has them

	submitted bool // the host has, or gets, orders that are turned in; for the drawing loop
	atHost    bool // the same when the game was joined

	// What follows belongs to the goroutine that talks with the host.
	client   *netplay.Client
	loggedIn bool
	year     int // of the turn file in the folder
	told     bool
	sent     []byte // the orders of the last talk
}

// netJoinDialog asks how the host is found.
func (a *App) netJoinDialog() { a.joinDialog("", overLAN) }

func (a *App) joinDialog(code string, way int) {
	const width, height = 330, 190
	d := widget.NewDialog("Join Network Game", image.Pt(width, height))
	in := d.Body().Inset(12)
	row := func(n int) image.Rectangle { return image.Rect(in.Min.X, in.Min.Y+n*20, in.Max.X, in.Min.Y+n*20+18) }
	over := overChoice(d, row(0))
	const words = 110
	text := func(n int, words1, value string) *widget.TextField {
		r := row(n)
		textLine(d, image.Rect(r.Min.X, r.Min.Y+3, r.Min.X+words, r.Max.Y), words1)
		f := widget.NewTextField(image.Rect(r.Min.X+words, r.Min.Y, r.Max.X, r.Min.Y+20), value, 60)
		d.Add(f)
		return f
	}
	codeField := text(2, "Game code:", code)
	address := text(3, "Address of the host:", a.Settings.Extra[addressSetting])
	over.OnChange = func(n int) { address.Disabled = n != overLAN }
	over.Choose(way)
	address.Disabled = way != overLAN
	d.Default = widget.NewButton(image.Rect(in.Max.X-168, in.Max.Y-23, in.Max.X-88, in.Max.Y), "Join", func() {
		code, err := netplay.ParseCode(codeField.Text())
		host := strings.TrimSpace(address.Text())
		if err == nil && over.Index == overLAN && host == "" {
			err = errors.New("the address that the host's window shows is missing")
		}
		if err != nil {
			a.sayError(err)
			return
		}
		a.Stack.Close(d)
		if over.Index == overLAN {
			if a.Settings.Extra == nil {
				a.Settings.Extra = map[string]string{}
			}
			a.Settings.Extra[addressSetting] = host
			a.SaveSettings()
		}
		a.closeTurn(func() {
			a.closeGame()
			a.connectOr(code, over.Index, host, func() { a.joinDialog(code, over.Index) })
		})
	})
	d.Cancel = widget.NewButton(image.Rect(in.Max.X-80, in.Max.Y-23, in.Max.X, in.Max.Y), "Cancel", func() { a.Stack.Close(d) })
	d.Add(d.Default, d.Cancel)
	d.Show(a.Stack)
	a.Stack.SetFocus(codeField)
}

// connect looks for the host and asks which races there are.
func (a *App) connect(code string, over int, address string) {
	a.connectOr(code, over, address, func() {})
}

// connectOr calls failed when there is no connection, before it says why.
func (a *App) connectOr(code string, over int, address string, failed func()) {
	if over == overInternet && a.lacksBare() {
		a.offerBare(func() { a.connectOr(code, over, address, failed) }, failed)
		return
	}
	n := &netJoined{a: a, way: netplay.LAN{Address: address}, wake: make(chan struct{}, 1), ended: make(chan struct{})}
	if over == overInternet {
		n.pear = a.newPear()
		n.way = n.pear
	}
	n.ctx, n.cancel = context.WithCancel(context.Background())
	var status netplay.GameStatus
	d := a.work("Looking for the host...", func(*atomic.Bool) (err error) {
		if n.keys, err = netplay.DeriveKeys(code); err != nil {
			return err
		}
		return n.ask(false, func() (err error) {
			status, err = n.client.Status()
			return err
		})
	}, func(err error) {
		if err != nil {
			stopped := n.ctx.Err() != nil
			n.giveUp()
			failed()
			if !stopped {
				a.sayRefusal(err)
			}
			return
		}
		n.chooseRace(status)
	})
	d.OnEscape = n.cancel
	if n.pear != nil {
		words := widget.Find[*widget.Label](d, 1071)
		d.Add(&clock{every: time.Second, run: func() {
			if s := n.pear.State(); s != "" {
				words.Text = "Looking for the host... (" + s + ")"
			}
		}})
	}
}

// giveUp ends a connection from which no game was opened.
func (n *netJoined) giveUp() {
	close(n.ended)
	go n.close()
}

// ask does something with the connection, which is made when it is missing. An error other than a refusal ends it.
func (n *netJoined) ask(login bool, do func() error) error {
	if n.client == nil {
		ctx, stop := context.WithTimeout(n.ctx, dialTime)
		defer stop()
		c, err := netplay.Dial(ctx, n.way, n.keys)
		if err != nil {
			return err
		}
		n.client, n.loggedIn = c, false
	}
	stop := context.AfterFunc(n.ctx, func() { n.client.Close() })
	defer stop()
	err := func() error {
		if login && !n.loggedIn {
			err := n.client.Login(n.player, n.hash.Load())
			var r netplay.Refusal
			if next := n.newHash.Load(); next != n.hash.Load() && errors.As(err, &r) && r.Code == netplay.WrongLogin {
				err = n.client.Login(n.player, next) // the turn with the new password is made
			}
			if err != nil {
				return err
			}
			n.loggedIn = true
		}
		return do()
	}()
	var r netplay.Refusal
	if err != nil && !errors.As(err, &r) {
		n.client.Close()
		n.client = nil
	}
	return err
}

// chooseRace asks for the race and its password.
func (n *netJoined) chooseRace(status netplay.GameStatus) {
	const width, height = 330, 260
	a := n.a
	d := widget.NewDialog("Join Network Game", image.Pt(width, height))
	in := d.Body().Inset(12)
	textLine(d, image.Rect(in.Min.X, in.Min.Y, in.Max.X, in.Min.Y+16), "Which race is yours?")
	list := widget.NewList(image.Rect(in.Min.X, in.Min.Y+20, in.Max.X, in.Max.Y-60))
	list.Columns = []int{4, 170}
	var players []int
	for p, s := range status.Players {
		if !s.Computer {
			players = append(players, p)
			list.Rows = append(list.Rows, fmt.Sprintf("%d  %s\t%s", p+1, s.Name, a.stateName(s)))
		}
	}
	textLine(d, image.Rect(in.Min.X, in.Max.Y-50, in.Min.X+80, in.Max.Y-34), "Password:")
	password := widget.NewTextField(image.Rect(in.Min.X+80, in.Max.Y-54, in.Max.X, in.Max.Y-33), "", 16)
	password.Password = true
	d.Default = widget.NewButton(image.Rect(in.Max.X-168, in.Max.Y-23, in.Max.X-88, in.Max.Y), "Play", func() {
		if list.Index < 0 { // no race is proposed: that of the host itself would be the first one
			a.sayError(errors.New("choose your race in the list first"))
			return
		}
		n.player = players[list.Index]
		hash := engine.PasswordHash(client.Bytes(password.Text()))
		n.hash.Store(hash)
		n.newHash.Store(hash)
		a.files.passwords.hash, a.files.passwords.text = hash, password.Text()
		n.enter(d)
	})
	d.Cancel = widget.NewButton(image.Rect(in.Max.X-80, in.Max.Y-23, in.Max.X, in.Max.Y), "Cancel", func() {
		a.Stack.Close(d)
		n.giveUp()
	})
	list.OnOpen = func(int) { d.Default.OnClick() }
	d.Add(list, password, d.Default, d.Cancel)
	d.Show(a.Stack)
	a.Stack.SetFocus(list)
}

// enter logs in, fetches the files and opens the turn. races is closed when the host agrees.
func (n *netJoined) enter(races *widget.Dialog) {
	a := n.a
	d := a.work("Fetching the turn...", func(*atomic.Bool) error {
		err := n.ask(true, n.fetchAll)
		var r netplay.Refusal
		if err != nil && !errors.As(err, &r) && n.ctx.Err() == nil {
			err = n.ask(true, n.fetchAll) // the host may have hung up while the player was thinking
		}
		return err
	}, func(err error) {
		if n.ctx.Err() != nil {
			a.Stack.Close(races)
			n.giveUp()
			return
		}
		if err != nil {
			a.sayRefusal(err)
			return
		}
		a.Stack.Close(races)
		a.files.net = n
		go n.run()
		a.openTurn(n.folder, netBase, n.player, nil)
		if a.Game == nil { // the file was refused, and the player knows why
			a.files.leave()
		}
	})
	d.OnEscape = n.cancel
}

var errBadFile = errors.New("the host has sent a file that does not belong to this game")

// fetchAll brings the universe and the turn into the folder of the game.
func (n *netJoined) fetchAll() error {
	status, err := n.client.Status()
	if err != nil {
		return err
	}
	n.atHost = n.player < len(status.Players) && status.Players[n.player].State == netplay.TurnedIn
	universe, err := n.client.FetchUniverse()
	if err != nil {
		return err
	}
	h, _, ok := files.CheckFile(universe, n.a.tables().Seeds, files.Want{Kind: files.KindUniverse, Player: files.Nobody})
	if !ok {
		return errBadFile
	}
	n.gameID = h.GameID
	n.folder = filepath.Join(n.a.Dir, "network", fmt.Sprintf("%08x-%d", h.GameID, n.player+1))
	if err := writeFile(n.folder, netBase+".xy", universe); err != nil {
		return err
	}
	return n.fetchTurn()
}

func (n *netJoined) fetchTurn() error {
	turn, err := n.client.FetchTurn()
	if err != nil {
		return err
	}
	h, _, ok := files.CheckFile(turn, n.a.tables().Seeds, files.Want{Kind: files.KindTurn, Player: n.player, GameID: n.gameID, LastYear: true})
	if !ok {
		return errBadFile
	}
	if err := writeFile(n.folder, netBase+"."+numbered("m", n.player), turn); err != nil {
		return err
	}
	n.year, n.told = int(h.Turn), false
	return nil
}

// opened is called when a turn is open.
func (n *netJoined) opened(c *client.Client) {
	n.hash.Store(c.Me().Password)
	n.newHash.Store(c.Me().Password)
	for _, o := range c.Log() {
		if o.Kind == files.OrderPassword {
			n.newHash.Store(binary.LittleEndian.Uint32(o.Data))
		}
	}
	atHost := n.atHost
	n.submitted, n.atHost = atHost, false // the next turn that is opened is of another year
	path := n.a.files.path(numbered("x", n.player))
	data, err := readFile(path)
	if err != nil {
		return
	}
	g := &c.Game.Header
	h, _, ok := files.CheckFile(data, n.a.tables().Seeds, files.Want{Kind: files.KindOrders, Player: n.player, GameID: g.GameID, Turn: g.Turn, Tag: g.Flags81 >> 1 & 7})
	if !ok || h.Turn != g.Turn {
		n.taken(nil)
		return
	}
	turnedIn := h.Flags&files.FlagTurnedIn != 0
	if _, err := os.Stat(n.mark()); err == nil || turnedIn && !atHost {
		n.send(data)
		n.submitted = turnedIn
	}
}

// mark is a file that is there while the host does not have the newest orders of the folder.
func (n *netJoined) mark() string {
	return filepath.Join(n.folder, netBase+"."+numbered("x", n.player)+".unsent")
}

// send gives the host new orders as soon as it can be reached. Older ones that are still waiting are dropped.
func (n *netJoined) send(data []byte) {
	n.mu.Lock()
	n.unsent = data
	if err := writeFile(n.folder, filepath.Base(n.mark()), nil); err != nil {
		n.a.sayError(err)
	}
	n.mu.Unlock()
	select {
	case n.wake <- struct{}{}:
	default: // it is awake
	}
}

// waiting are the orders that the host does not have yet, or nil.
func (n *netJoined) waiting() []byte {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.unsent
}

// taken says that orders need not be sent any more. Newer ones stay.
func (n *netJoined) taken(data []byte) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if len(data) == len(n.unsent) && (len(data) == 0 || &data[0] == &n.unsent[0]) {
		n.unsent = nil
		_ = os.Remove(n.mark()) // mostly it is not there; orders that are sent twice do no harm
	}
}

// afterSending gives the last orders some time to reach the host before the connection is closed by then.
func (a *App) afterSending(then func()) {
	n := a.files.net
	if n == nil || n.waiting() == nil {
		then()
		return
	}
	const patience = 10 * time.Second
	a.work("Sending your orders to the host...", func(stop *atomic.Bool) error {
		for end := time.Now().Add(patience); n.waiting() != nil && !n.cutOff.Load() && !stop.Load() && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
		return nil
	}, func(error) {
		if n.waiting() == nil {
			then()
			return
		}
		widget.Message(a.Stack, "Stars!", "The host does not have your orders yet. They are sent when you join the game again. Close it now?", []string{"Yes", "No"}, func(answer int) {
			if answer == 0 {
				then()
			}
		})
	})
}

// close hangs up and waits until the goroutine is gone.
func (n *netJoined) close() {
	n.cancel()
	<-n.ended
	if n.client != nil {
		n.client.Close()
	}
	if n.pear != nil {
		n.pear.Close()
	}
}

// run carries the orders to the host and new turns to the folder until the game is closed.
func (n *netJoined) run() {
	defer close(n.ended)
	const again = 5 * time.Second // after the host could not be reached
	next := time.NewTimer(netplay.AskEvery)
	defer next.Stop()
	for {
		select {
		case <-n.ctx.Done():
			return
		case <-n.wake:
		case <-next.C:
		}
		err := n.ask(true, func() error { return n.exchange() })
		var r netplay.Refusal
		pause := netplay.AskEvery
		switch refused := errors.As(err, &r); {
		case n.ctx.Err() != nil:
			return
		case err == nil:
			n.cutOff.Store(false)
		case refused && r.Code == netplay.TryAgain:
			pause = time.Second
		case refused && r.Code == netplay.BadOrders:
			n.taken(n.sent)
			n.a.Do(func() { n.a.sayRefusal(err) })
		default:
			pause = again
			if !n.cutOff.Swap(true) {
				n.a.Do(func() {
					n.a.sayError(fmt.Errorf("the host cannot be reached, the program goes on trying: %s", inWords(err)))
				})
			}
		}
		next.Reset(pause)
	}
}

// exchange is one talk with the host.
func (n *netJoined) exchange() error {
	status, err := n.client.Status()
	if err != nil {
		return err
	}
	if status.Year != n.year {
		late := n.waiting()
		if err := n.fetchTurn(); err != nil {
			return err
		}
		if late != nil {
			n.taken(late)
			n.a.Do(func() {
				if !n.submitted {
					return // the player had taken them back
				}
				n.a.sayError(errors.New("the host has made the next turn without your last orders, because they came too late"))
			})
		}
	}
	if n.sent = n.waiting(); n.sent != nil {
		if err := n.client.SubmitOrders(n.sent); err != nil {
			return err
		}
		n.taken(n.sent)
	}
	if !n.told {
		n.told = true
		n.a.Do(n.notice)
	}
	return nil
}

// notice tells the player that the next year is there. While a window is open it waits for that to close; the one
// that waits for the turn takes it by itself.
func (n *netJoined) notice() {
	a := n.a
	switch {
	case a.files.net != n || a.Game == nil || !a.newerTurn():
	case len(a.Stack.Layers()) > 1:
		time.AfterFunc(time.Second, func() { a.Do(n.notice) })
	default:
		a.takeNewTurn()
	}
}
