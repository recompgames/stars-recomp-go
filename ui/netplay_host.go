package ui

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The original has no network play, so these windows and their words are new.

const (
	overLAN = iota
	overInternet
)

const portSetting = "port" // in Settings.Extra

// netHosted is a network game whose host is this program. It goes on while its window is closed.
type netHosted struct {
	a        *App
	game     *host.Game // the server's; only for what needs no file while it runs
	server   *netplay.Server
	code     string
	port     int
	reached  string        // where the players find the host
	pear     *netplay.Pear // nil in a local network
	ended    error         // why nobody can connect any more
	list     *widget.List
	statuses []netplay.PlayerStatus
}

// servedGame keeps the mark "in use", which a new turn takes out of the host file.
type servedGame struct {
	netplay.Game
	game *host.Game
}

func (g servedGame) Generate(now time.Time) error {
	if err := g.Game.Generate(now); err != nil {
		return err
	}
	_ = g.game.MarkInUse(true) // the turn is made; the mark only warns another host
	return nil
}

// textLine adds a text to a dialog of this program.
func textLine(d *widget.Dialog, r image.Rectangle, text string) *widget.Label {
	l := &widget.Label{Text: text}
	l.Rect = r
	d.Add(l)
	return l
}

// overChoice adds the choice of the way to the other players.
func overChoice(d *widget.Dialog, r image.Rectangle) *widget.RadioGroup {
	g := widget.NewRadioGroup()
	r.Max.Y = r.Min.Y + 18
	d.Add(g.Add(r, "In the local network"), g.Add(r.Add(image.Pt(0, 20)), "Over the internet (game code)"))
	g.Choose(overLAN)
	return g
}

// netHostDialog shows the running network game, or lets the host choose a game.
func (a *App) netHostDialog() {
	if a.files.srv != nil {
		a.files.srv.show()
		return
	}
	a.chooseFile(fileChoice{title: "Host Network Game", filter: "hst", chosen: func(path string) {
		name := filepath.Base(path)
		a.netHostFile(filepath.Dir(path), strings.TrimSuffix(name, filepath.Ext(name)))
	}})
}

// netHostFile opens the game and asks how it is to be hosted.
func (a *App) netHostFile(folder, base string) {
	a.openAsHost(folder, base, func(h *host.Game) {
		const width, height = 330, 190
		d := widget.NewDialog("Host Network Game", image.Pt(width, height))
		in := d.Body().Inset(12)
		row := func(n int) image.Rectangle { return image.Rect(in.Min.X, in.Min.Y+n*20, in.Max.X, in.Min.Y+n*20+18) }
		over := overChoice(d, row(0))
		port := strconv.Itoa(netplay.DefaultPort)
		if kept := a.Settings.Extra[portSetting]; kept != "" {
			port = kept
		}
		const words = 170
		number := func(n int, text, value string) *widget.TextField {
			r := row(n)
			textLine(d, image.Rect(r.Min.X, r.Min.Y+3, r.Min.X+words, r.Max.Y), text)
			f := widget.NewTextField(image.Rect(r.Min.X+words, r.Min.Y, r.Min.X+words+60, r.Min.Y+20), value, 5)
			d.Add(f)
			return f
		}
		portField := number(2, "Port in the local network:", port)
		hours := number(3, "Hours for each year (0 = no end):", "0")
		over.OnChange = func(n int) { portField.Disabled = n != overLAN }
		d.Default = widget.NewButton(image.Rect(in.Max.X-168, in.Max.Y-23, in.Max.X-88, in.Max.Y), "Host", func() {
			p, err := strconv.ParseUint(strings.TrimSpace(portField.Text()), 10, 16)
			if err != nil && over.Index == overLAN {
				a.sayError(errors.New("the port must be a number up to 65535"))
				return
			}
			const longest = 24 * 365
			t, err := strconv.ParseUint(strings.TrimSpace(hours.Text()), 10, 16)
			if err != nil || t > longest {
				a.sayError(fmt.Errorf("the hours must be a number up to %d", longest))
				return
			}
			a.Stack.Close(d)
			if over.Index == overLAN {
				if a.Settings.Extra == nil {
					a.Settings.Extra = map[string]string{}
				}
				a.Settings.Extra[portSetting] = strconv.FormatUint(p, 10)
				a.SaveSettings()
			}
			a.startServer(h, over.Index, int(p), time.Duration(t)*time.Hour)
		})
		d.Cancel = widget.NewButton(image.Rect(in.Max.X-80, in.Max.Y-23, in.Max.X, in.Max.Y), "Cancel", func() { a.Stack.Close(d) })
		d.Add(d.Default, d.Cancel)
		d.Show(a.Stack)
	})
}

// startServer makes the game code and waits for the players from now on.
func (a *App) startServer(h *host.Game, over, port int, turnTime time.Duration) {
	if over == overInternet && a.lacksBare() {
		a.offerBare(func() { a.startServer(h, over, port, turnTime) }, func() {})
		return
	}
	s := &netHosted{a: a, game: h, code: netplay.NewCode()}
	var l netplay.Listener
	a.work("Preparing the game code...", func(*atomic.Bool) error {
		keys, err := netplay.DeriveKeys(s.code)
		if err != nil {
			return err
		}
		if over == overInternet {
			s.pear = a.newPear()
			if l, err = s.pear.Host(keys.Topic); err != nil {
				s.pear.Close()
				return err
			}
		} else {
			if l, err = (netplay.LAN{Address: ":" + strconv.Itoa(port)}).Host(keys.Topic); err != nil {
				return err
			}
			s.port = l.(*netplay.LANListener).Port()
			var all []string
			for _, address := range netplay.LocalAddresses() {
				all = append(all, address+":"+strconv.Itoa(s.port))
			}
			s.reached = strings.Join(all, "  ")
		}
		if err := h.MarkInUse(true); err != nil {
			l.Close()
			if s.pear != nil {
				s.pear.Close()
			}
			return err
		}
		s.server = netplay.NewServer(servedGame{netplay.HostGame(h), h}, keys, time.Now)
		s.server.SetTurnTime(turnTime)
		return nil
	}, func(err error) {
		if err != nil {
			a.sayHost(err)
			return
		}
		a.files.srv = s
		go func() {
			err := s.server.Serve(l)
			a.Do(func() { s.ended = err })
		}()
		s.show()
	})
}

// pearDir is the folder of the network program; a test or a developer may name another one in the settings.
func (a *App) pearDir() string {
	if dir := a.Settings.Extra["bare"]; dir != "" {
		return dir
	}
	return netplay.PearDir()
}

// close ends the hosting. It waits for a turn that is being made.
func (s *netHosted) close() {
	s.server.Close()
	if s.pear != nil {
		s.pear.Close()
	}
	_ = s.game.MarkInUse(false) // the mark only warns another host
}

// show is the window of the host.
func (s *netHosted) show() {
	a := s.a
	const width, height, buttons = 480, 330, 112
	d := widget.NewDialog("Host Network Game", image.Pt(width, height))
	in := d.Body().Inset(10)
	row := func(n int) image.Rectangle { return image.Rect(in.Min.X, in.Min.Y+n*17, in.Max.X, in.Min.Y+n*17+15) }
	textLine(d, row(0), "Game code:  "+s.code).Style.Bold = true
	reach := textLine(d, row(1), "")
	safety := "In the local network the bytes are not encrypted."
	if s.pear != nil {
		safety = "The players need only the game code. The connection is encrypted."
	}
	if a.layout != layoutDesktop { // the system stops the network of an app that is not seen
		safety += " Keep the app open while the others exchange their turns."
	}
	textLine(d, row(2), safety)
	textLine(d, row(3), "A race without a password is open to anybody who has the code.")
	state := textLine(d, row(4), "")
	s.list = widget.NewList(image.Rect(in.Min.X, row(5).Min.Y+4, in.Max.X-buttons-10, in.Max.Y))
	s.list.Columns = []int{4, 190}
	y := s.list.Rect.Min.Y
	add := func(text string, click func()) *widget.Button {
		b := widget.NewButton(image.Rect(in.Max.X-buttons, y, in.Max.X, y+23), text, click)
		y += 28
		d.Add(b)
		return b
	}
	d.Add(s.list)
	generate := add("Generate Now", func() {
		widget.Message(a.Stack, "Stars!", "Make the next turn now, even if orders are missing?", []string{"Yes", "No"}, func(n int) {
			if n == 0 {
				s.server.GenerateNow()
			}
		})
	})
	export := add("Export Turn...", s.export)
	add("Import Orders...", s.importOrders)
	add("Stop Hosting", func() {
		a.Stack.Close(d)
		a.files.srv = nil
		a.work("Ending the network game...", func(*atomic.Bool) error {
			s.close()
			return nil
		}, func(error) { a.files.random = s.game.Random })
	})
	d.Cancel = add("Close", func() { a.Stack.Close(d) })
	d.Default = d.Cancel
	look := &clock{every: time.Second, run: func() {
		reach.Text = "Addresses:  " + s.reached
		if s.pear != nil {
			reach.Text = "Internet:  " + s.pear.State()
		}
		if s.ended != nil {
			reach.Text = "Nobody can connect any more: " + s.ended.Error()
		}
		state.Text, generate.Disabled = s.look()
		export.Disabled = s.list.Index < 0
	}}
	look.run()
	d.Add(look)
	d.Show(a.Stack)
}

// look brings the list up to date and says how the year stands.
func (s *netHosted) look() (state string, making bool) {
	st, making := s.server.Status()
	if making {
		return "The next turn is being made...", true
	}
	s.statuses = st.Players
	s.list.Rows = s.list.Rows[:0]
	for n, p := range st.Players {
		text := s.a.stateName(p)
		if !p.Computer && !p.HasPassword && p.State != netplay.Dead {
			text += " (no password)"
		}
		s.list.Rows = append(s.list.Rows, fmt.Sprintf("%d  %s\t%s", n+1, p.Name, text))
	}
	const firstYear = 2400
	state = fmt.Sprintf("Year %d", firstYear+st.Year)
	if st.SecondsLeft >= 0 {
		state += fmt.Sprintf(", the turn is made in %d:%02d:%02d", st.SecondsLeft/3600, st.SecondsLeft/60%60, st.SecondsLeft%60)
	}
	if err := s.server.Err(); err != nil {
		state = "The turn could not be made: " + inWords(err)
	}
	return state, false
}

// stateName is how a player stands.
func (a *App) stateName(p netplay.PlayerStatus) string {
	const states = 700 // and dead before it
	if p.Computer && p.State != netplay.Dead {
		return "computer"
	}
	return a.Assets.Text(states + int(p.State))
}

// export writes the turn file of a player, and the universe beside it, for one who takes part by files.
func (s *netHosted) export() {
	a, player := s.a, s.list.Index
	if player < 0 {
		return
	}
	name := s.game.Base() + "." + numbered("m", player)
	a.chooseFile(fileChoice{title: "Export Turn", name: name, save: true, extension: numbered("m", player), filter: "m", chosen: func(path string) {
		turn, err := s.server.TurnFile(player)
		universe, err2 := s.server.UniverseFile()
		if err := firstError(err, err2); err != nil {
			a.sayRefusal(err)
			return
		}
		folder, file := filepath.Split(path)
		base := strings.TrimSuffix(file, filepath.Ext(file))
		if err := firstError(writeFile(folder, base+".xy", universe), writeFile(folder, file, turn)); err != nil {
			a.sayError(err)
		}
	}})
}

// importOrders takes an orders file that came by hand.
func (s *netHosted) importOrders() {
	a := s.a
	a.chooseFile(fileChoice{title: "Import Orders", filter: "x", chosen: func(path string) {
		data, err := readFile(path)
		if err != nil {
			a.sayError(err)
			return
		}
		if err := s.server.ImportOrders(data); err != nil {
			a.sayRefusalOf(err, filepath.Base(path))
		}
	}})
}

// sayRefusal shows why the host did not do something.
func (a *App) sayRefusal(err error) { a.sayRefusalOf(err, "with your orders") }

func (a *App) sayRefusalOf(err error, file string) {
	var r netplay.Refusal
	if errors.As(err, &r) && r.Code == netplay.BadOrders && r.Message > files.NoMessage {
		a.sayFile(r.Message, file)
		return
	}
	a.sayError(err)
}
