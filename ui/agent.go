//go:build !android

package ui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/agent"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// An AI agent can use the open turn beside the player: the tools of package agent are offered over HTTP to programs on
// this computer that know the token. It is off until the player switches it on, and off again after a restart.

// Why a tool is refused in the running game.
var (
	errAgentOff      = errors.New("the player has switched the AI agent off")
	errAgentTime     = errors.New("the game did not answer in time, and nothing was done")
	errAgentNoTurn   = errors.New("no turn is open in the game: the player has to open one")
	errAgentBusy     = errors.New("the game is making a turn or waiting for one: try again later")
	errAgentTutorial = errors.New("the tutorial is running, and only the player can follow it")
	errAgentWindow   = errors.New("the player has a window open in the game, and what is done there must not get lost: try again when it is closed")
	errAgentOther    = errors.New("another turn is open now than before: call game_status and look around again before giving orders")
	errAgentSubmit   = errors.New("the player has not allowed the agent to submit turns, or to take a submitted one back")
	errAgentAlone    = errors.New("only one person plays this game, so turns are not submitted: save the orders, and the player makes the next year")
	errAgentReload   = errors.New("the turn could not be opened again; the window of the game says why, or asks for the password")
)

// agentSwitch is what App knows about it.
type agentSwitch struct {
	server *agentServer // nil when it is off
	dialog *widget.Dialog

	listen func(network, address string) (net.Listener, error)
	copy   func(text string, programs [][]string) error // to the clipboard
}

func (s *agentSwitch) on() bool { return s.server != nil }

// stop closes the port. What a tool still waits for is not done any more.
func (s *agentSwitch) stop() {
	if s.server != nil {
		close(s.server.ended)
		s.server.http.Close()
		s.server = nil
	}
}

// agentTurn tells turns apart.
type agentTurn struct {
	game         uint32
	player, turn uint16
	folder, base string // of its files, because a game can be copied
}

// agentServer is the agent.Place of the running game.
type agentServer struct {
	a        *App
	http     *http.Server
	address  string // with the port
	token    string
	ended    chan struct{}
	patience time.Duration // how long a tool waits for the drawing loop

	// What follows belongs to the drawing loop.
	maySubmit bool
	seen      agentTurn // what the agent was last told about
}

// agentReadTime is for a whole request. It must be longer than a tool waits, because the answer is given up after it.
const agentReadTime = 30 * time.Second

// startAgent listens on a free port of this computer alone.
func (a *App) startAgent() error {
	l, err := a.agent.listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	secret := make([]byte, 32)
	rand.Read(secret) // it never fails
	s := &agentServer{
		a: a, address: l.Addr().String(), token: base64.RawURLEncoding.EncodeToString(secret),
		ended: make(chan struct{}), patience: 10 * time.Second,
	}
	tools := agent.NewServer(s, stars.Version())
	s.http = &http.Server{
		Handler: s.guard(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return tools },
			&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       agentReadTime, // also of what comes without the token, and of connections that say nothing more
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	a.agent.server = s
	go s.http.Serve(l)
	return nil
}

func (s *agentServer) url() string { return "http://" + s.address + "/mcp" }

// guard lets only requests with the token through, and none that a page in a browser has sent.
func (s *agentServer) guard(next http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.address)
	here := []string{s.address, "localhost:" + port}
	want := []byte("Bearer " + s.token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		foreign := slices.ContainsFunc(r.Header.Values("Origin"), func(origin string) bool {
			host, plain := strings.CutPrefix(origin, "http://")
			return !plain || !slices.Contains(here, host)
		})
		switch {
		case foreign || !slices.Contains(here, r.Host):
			http.Error(w, "only for programs on this computer", http.StatusForbidden)
		case subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1:
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "the token is missing or wrong", http.StatusUnauthorized)
		case r.URL.Path != "/mcp":
			http.NotFound(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// Run does the work in the next Update in which the mouse holds nothing. When that takes too long it is never done.
func (s *agentServer) Run(ctx context.Context, do func() error) error {
	const waiting, begun, givenUp = 0, 1, 2
	var state atomic.Int32
	done := make(chan error, 1)
	var work func()
	work = func() {
		if state.Load() == waiting && s.a.Stack.Held() {
			s.a.Do(work)
			return
		}
		if !state.CompareAndSwap(waiting, begun) {
			return
		}
		err := s.refusal()
		if err == nil {
			err = do()
		}
		done <- err
	}
	s.a.Do(work)
	ctx, stop := context.WithTimeoutCause(ctx, s.patience, errAgentTime)
	defer stop()
	var err error
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		err = context.Cause(ctx)
	case <-s.ended:
		err = errAgentOff
	}
	if state.CompareAndSwap(waiting, givenUp) {
		return err
	}
	return <-done // it has begun, so it ends soon
}

// refusal says why the turn cannot be used now.
func (s *agentServer) refusal() error {
	a := s.a
	windows := a.Stack.Layers()
	if d := a.agent.dialog; d != nil && a.Stack.Top() == widget.Widget(d) { // nothing of the game is changed in it
		windows = windows[1:]
	}
	switch {
	case a.agent.server != s:
		return errAgentOff
	case a.files.busy:
		return errAgentBusy
	case a.Game == nil:
		return errAgentNoTurn
	case a.tutorial != nil:
		return errAgentTutorial
	case len(windows) > 1:
		return errAgentWindow
	}
	return nil
}

func (s *agentServer) OnlyReads() bool { return false }

func (s *agentServer) Client() *client.Client { return s.a.Game }

func (s *agentServer) turn() agentTurn {
	c := s.a.Game
	return agentTurn{c.Game.Header.GameID, c.Player, c.Game.Header.Turn, s.a.files.folder, s.a.files.base}
}

// Change gives orders, and the window shows them. The commanded thing becomes that of the order. After an error all is
// as before.
func (s *agentServer) Change(do func(*client.Client) error) error {
	if s.seen != s.turn() {
		return errAgentOther
	}
	c := s.a.Game
	was, fleets := *c, len(c.Game.Fleets)
	f := s.a.files.opened
	f.History = c.History(0) // with what was learned since the turn was opened
	now, err := agent.Change(c, f, s.a.tables(), do)
	if now != c { // the windows keep the client, so it gets the contents
		*c = *now
		c.Zoom, c.Notify, c.Inbox, c.Selection = was.Zoom, was.Notify, was.Inbox, was.Selection
		if f := c.CopyFleet(c.Fleet.ID); f != nil {
			c.Fleet = *f
		}
		if p := c.CopyPlanet(c.Planet.ID); p != nil {
			c.Planet = *p
		}
	} else if (c.Kind != was.Kind || c.ID != was.ID || len(c.Game.Fleets) != fleets) && !c.Show(c.Kind, c.ID) {
		c.ShowHome()
	}
	s.a.Refresh()
	return err
}

func (s *agentServer) Status() agent.Status {
	a := s.a
	s.seen = s.turn()
	return agent.Status{
		Year: client.FirstYear + int(a.Game.Game.Header.Turn), Player: int(a.Game.Player) + 1,
		RaceName: a.Game.PlayerName(a.Game.Player, client.NameForm{}), UnsavedChanges: a.Game.Changed,
		Submitted: a.submitted(), NewerTurn: a.newerTurn(),
	}
}

// submitted tells whether the newest saved orders of the open turn are marked as turned in.
func (a *App) submitted() bool {
	if a.files.net != nil {
		return a.files.net.submitted
	}
	c := a.Game
	data, err := a.files.optional(numbered("x", int(c.Player)))
	if err != nil || data == nil {
		return false
	}
	g := &c.Game.Header
	h, _, ok := files.CheckFile(data, a.tables().Seeds, files.Want{Kind: files.KindOrders, Player: int(c.Player), GameID: g.GameID, Turn: g.Turn, Tag: g.Flags81 >> 1 & 7})
	return ok && h.Turn == g.Turn && h.Flags&files.FlagTurnedIn != 0
}

func (s *agentServer) Save(submit bool) error {
	a := s.a
	switch {
	case s.seen != s.turn():
		return errAgentOther
	case submit && !a.withOthers():
		return errAgentAlone
	case !s.maySubmit && (submit || a.submitted()):
		return errAgentSubmit
	case a.newerTurn():
		return agent.ErrNewerTurn
	}
	if err := a.saveTurn(submit); err != nil {
		return fmt.Errorf("the turn could not be saved: %w", withoutPath(err))
	}
	a.Refresh()
	return nil
}

// withoutPath takes the place of a file out of an error, which would tell the agent about the player's computer.
func withoutPath(err error) error {
	var file *fs.PathError
	var two *os.LinkError
	switch {
	case errors.As(err, &file):
		return file.Err
	case errors.As(err, &two):
		return two.Err
	}
	return err
}

func (s *agentServer) Reload(discard bool) error {
	a := s.a
	c := a.Game
	changed := c.Changed
	switch {
	case s.seen != s.turn(): // the orders that would be discarded are not those that the agent knows
		return errAgentOther
	case changed && !discard:
		return agent.ErrUnsaved
	}
	if a.newerTurn() { // what the player knows goes into the new year with the history file
		if err := writeFile(a.files.folder, filepath.Base(a.files.path(numbered("h", int(c.Player)))), c.History(salt())); err != nil {
			return fmt.Errorf("what is known could not be saved for the new year: %w", withoutPath(err))
		}
	}
	opened := false
	a.reopen(func() { opened = true })
	if !opened {
		c.Changed = changed
		return errAgentReload
	}
	return nil
}

// ---- the window

// agentCommands is for the switch.
func agentCommands(a *App) {
	a.agent.listen, a.agent.copy = net.Listen, pipeTo
	a.handle(CmdAgent, handler{run: a.agentDialog, checked: a.agent.on})
}

// agentDialog is the window with the switch. The words are our own.
func (a *App) agentDialog() {
	const width, height, label, button = 400, 262, 60, 60
	d := widget.NewDialog("AI Agent", image.Pt(width, height))
	in := d.Body().Inset(12)
	line := func(y, high int) image.Rectangle {
		return image.Rect(in.Min.X, in.Min.Y+y, in.Max.X, in.Min.Y+y+high)
	}
	textLine(d, line(0, 48), "A program with an AI agent on this computer can look at the open turn and give orders in it, through the Model Context Protocol (MCP) over HTTP. It needs the address and the token.")
	on := &widget.CheckBox{Text: "&Let an AI agent use the open turn"}
	on.Rect = line(56, 18)
	submit := &widget.CheckBox{Text: "It may &submit turns"}
	submit.Rect = line(76, 18)
	d.Add(on, submit)
	secret := func(y int, name, copyName string) (*widget.TextField, *widget.Button) {
		r := line(y, 20)
		textLine(d, image.Rect(r.Min.X, r.Min.Y+3, r.Min.X+label, r.Max.Y), name)
		f := widget.NewTextField(image.Rect(r.Min.X+label, r.Min.Y, r.Max.X-button-6, r.Max.Y), "", 0)
		f.ReadOnly = true
		b := widget.NewButton(image.Rect(r.Max.X-button, r.Min.Y, r.Max.X, r.Max.Y), copyName, func() {
			if err := a.agent.copy(f.Text(), clipboards(runtime.GOOS)); err != nil {
				a.sayError(fmt.Errorf("the text cannot be copied: %w", err))
			}
		})
		d.Add(f, b)
		return f, b
	}
	address, copyAddress := secret(102, "Address:", "Copy &1")
	token, copyToken := secret(126, "Token:", "Copy &2")
	textLine(d, line(152, 50), "The token is new each time. Give it to no one: who has it can play for you. In a game with others, they may expect to play against people, so tell them first.")
	show := func() {
		s := a.agent.server
		on.Checked = s != nil
		submit.Disabled, copyAddress.Disabled, copyToken.Disabled = s == nil, s == nil, s == nil
		submit.Checked = s != nil && s.maySubmit
		address.SetText("")
		token.SetText("")
		if s != nil {
			address.SetText(s.url())
			token.SetText(s.token)
		}
		a.showTitle()
	}
	on.OnChange = func(yes bool) {
		a.agent.stop()
		if yes {
			if err := a.startAgent(); err != nil {
				a.sayError(err)
			}
		}
		show()
	}
	submit.OnChange = func(yes bool) { a.agent.server.maySubmit = yes }
	d.Default = widget.NewButton(image.Rect(in.Max.X-80, in.Max.Y-23, in.Max.X, in.Max.Y), "Close", func() { a.Stack.Close(d) })
	d.Cancel = d.Default
	d.Add(d.Default)
	show()
	a.agent.dialog = d
	d.Show(a.Stack)
}

// clipboards are the programs of a system that put their input into the clipboard. The window library cannot do it.
func clipboards(system string) [][]string {
	switch system {
	case "darwin":
		return [][]string{{"pbcopy"}}
	case "windows":
		return [][]string{{"clip"}}
	}
	return [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
}

// pipeTo gives a text to the first of the programs that takes it.
func pipeTo(text string, programs [][]string) error {
	const patience = 3 * time.Second
	var errs []error
	for _, p := range programs {
		ctx, stop := context.WithTimeout(context.Background(), patience)
		c := exec.CommandContext(ctx, p[0], p[1:]...)
		c.Stdin = strings.NewReader(text)
		err := c.Run()
		stop()
		if err == nil {
			return nil
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
