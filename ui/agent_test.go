//go:build !android

package ui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/recompgames/stars-recomp-go/agent"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

type args = map[string]any

// agentBoxes opens the window of the switch and answers with its two boxes.
func agentBoxes(t *testing.T, a *App) (on, submit *widget.CheckBox) {
	t.Helper()
	a.Command(CmdAgent)
	boxes := ofType[*widget.CheckBox](t, a)
	return boxes[0], boxes[1]
}

func tick(a *App, b *widget.CheckBox) {
	at := b.Rect.Min.Add(b.Rect.Size().Div(2))
	a.Stack.Dispatch(widget.Event{Kind: widget.PointerDown, Pos: at, Clicks: 1})
	a.Stack.Dispatch(widget.Event{Kind: widget.PointerUp, Pos: at})
}

func switchOn(t *testing.T, a *App) *agentServer {
	t.Helper()
	on, _ := agentBoxes(t, a)
	tick(a, on)
	push(t, a, "Close")
	if !on.Checked || !a.agent.on() {
		t.Fatalf("it is not on: %q", written(a))
	}
	t.Cleanup(a.agent.stop)
	return a.agent.server
}

type withToken string

func (token withToken) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(token))
	return http.DefaultTransport.RoundTrip(r)
}

// agentClient connects as an MCP client does.
func agentClient(t *testing.T, s *agentServer) *mcp.ClientSession {
	t.Helper()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: s.url(), HTTPClient: &http.Client{Transport: withToken(s.token)}, MaxRetries: -1, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

type toolAnswer struct {
	have    args
	refusal string
	err     error
}

// begin uses a tool without the drawing loop.
func begin(c *mcp.ClientSession, tool string, in args) <-chan toolAnswer {
	out := make(chan toolAnswer, 1)
	go func() {
		r, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: in})
		if err != nil {
			out <- toolAnswer{err: err}
			return
		}
		if r.IsError {
			out <- toolAnswer{refusal: r.Content[0].(*mcp.TextContent).Text}
			return
		}
		var have args
		data, _ := json.Marshal(r.StructuredContent)
		err = json.Unmarshal(data, &have)
		out <- toolAnswer{have: have, err: err}
	}()
	return out
}

// use does so while the window is drawn.
func use(t *testing.T, a *App, c *mcp.ClientSession, tool string, in args) (have args, refusal string) {
	t.Helper()
	answer := begin(c, tool, in)
	var got toolAnswer
	until(t, a, "the answer of "+tool, func() bool {
		select {
		case got = <-answer:
			return true
		default:
			return false
		}
	})
	if got.err != nil {
		t.Fatal(tool, got.err)
	}
	return got.have, got.refusal
}

func refused(t *testing.T, a *App, c *mcp.ClientSession, tool string, in args, want error) {
	t.Helper()
	if have, refusal := use(t, a, c, tool, in); !strings.Contains(refusal, want.Error()) {
		t.Errorf("%s %v: %v %q instead of %q", tool, in, have, refusal, want)
	}
}

// inTurn has the turn of a player of twoPeople open, with an agent that knows it.
func inTurn(t *testing.T) (a *App, in *events, s *agentServer, c *mcp.ClientSession) {
	t.Helper()
	a, in = newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	a.openPath(filepath.Join(folder, "Three.m1"))
	if a.Game == nil {
		t.Fatalf("no turn: %q", written(a))
	}
	s = switchOn(t, a)
	c = agentClient(t, s)
	if have, refusal := use(t, a, c, "game_status", nil); refusal != "" || have["year"] != 2400.0 || have["player"] != 1.0 || have["submitted"] != false {
		t.Fatal(have, refusal)
	}
	return a, in, s, c
}

func home(a *App) uint16 { return a.Game.Me().HomePlanetID }

func mines(a *App, count int) args {
	return args{"planet_id": home(a), "queue": []args{{"item": "mine", "quantity": count}}}
}

func TestAgentOffByDefault(t *testing.T) {
	a, _ := newProgram(t)
	if a.agent.on() || strings.Contains(a.caption(), "AI") {
		t.Error("it is on")
	}
	on, submit := agentBoxes(t, a)
	if on.Checked || submit.Checked || !submit.Disabled {
		t.Error("a box is checked, or turns can be allowed")
	}
	for _, l := range ofType[*widget.Label](t, a) {
		if lines := l.Style.Wrap(l.Text, l.Rect.Dx()); len(lines)*widget.LineHeight > l.Rect.Dy() {
			t.Errorf("no room for %q", lines)
		}
	}
	if menu := a.menus()[0].Items; !slices.ContainsFunc(menu, func(m widget.MenuItem) bool { return m.Text == "A&I Agent..." && !m.Disabled }) {
		t.Error("it is not in the menu")
	}
	for _, f := range ofType[*widget.TextField](t, a) {
		if f.Text() != "" {
			t.Errorf("%q is shown", f.Text())
		}
	}
	tick(a, on)
	if tick(a, submit); !a.agent.server.maySubmit {
		t.Error("turns cannot be allowed")
	}
	token := a.agent.server.token
	fields := ofType[*widget.TextField](t, a)
	if fields[0].Text() != a.agent.server.url() || fields[1].Text() != token || len(token) != 43 {
		t.Errorf("shown: %q %q", fields[0].Text(), fields[1].Text())
	}
	if !strings.HasSuffix(a.caption(), " -- AI agent on") {
		t.Error("the title is", a.caption())
	}

	// each start has another token and forgets what was allowed; nothing is written down
	tick(a, on)
	if tick(a, on); a.agent.server.token == token || a.agent.server.maySubmit || submit.Checked {
		t.Error("the second start is like the first one")
	}
	token = a.agent.server.token
	a.SaveSettings()
	settings, err := os.ReadFile(filepath.Join(a.Dir, settingsFile))
	if err != nil || bytes.Contains(settings, []byte(token)) || bytes.Contains(settings, []byte("gent")) {
		t.Error("the settings know it:", err)
	}
	again := NewApp(a.Dir, nil)
	if a.agent.stop(); again.agent.on() {
		t.Error("it is on after a restart")
	}
}

func TestAgentCopies(t *testing.T) {
	a, _ := newProgram(t)
	on, _ := agentBoxes(t, a)
	tick(a, on)
	defer a.agent.stop()
	var copied []string
	var fails error
	a.agent.copy = func(text string, _ [][]string) error { copied = append(copied, text); return fails }
	push(t, a, "Copy 1")
	push(t, a, "Copy 2")
	if s := a.agent.server; !slices.Equal(copied, []string{s.url(), s.token}) {
		t.Errorf("%q", copied)
	}
	fails = errors.New("no such thing")
	push(t, a, "Copy 1")
	says(t, a, "the text cannot be copied: no such thing", "OK")

	file := filepath.Join(t.TempDir(), "x")
	if err := pipeTo("Größe", [][]string{{"no-such-program"}, {"tee", file}, {"no-such-program"}}); err != nil {
		t.Skip("there is no tee:", err)
	}
	if data, err := os.ReadFile(file); string(data) != "Größe" {
		t.Errorf("%q %v", data, err)
	}
	if err := pipeTo("", [][]string{{"no-such-program"}}); err == nil {
		t.Error("a missing program does it")
	}
	for system, first := range map[string]string{"darwin": "pbcopy", "windows": "clip", "linux": "wl-copy"} {
		if have := clipboards(system); have[0][0] != first {
			t.Error(system, have)
		}
	}
}

func TestAgentNeedsToken(t *testing.T) {
	a, _, s, _ := inTurn(t)
	_, port, _ := net.SplitHostPort(s.address)
	const order = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"game_status","arguments":{}}}`
	right := "Bearer " + s.token
	for _, x := range []struct {
		name, path, host, origin, token string
		want                            int
	}{
		{"nothing", "/mcp", "", "", "", 401},
		{"wrong token", "/mcp", "", "", "Bearer " + strings.Repeat("A", 43), 401},
		{"no scheme", "/mcp", "", "", s.token, 401},
		{"foreign origin", "/mcp", "", "http://example.com", right, 403},
		{"other port", "/mcp", "", "http://127.0.0.1:1", right, 403},
		{"no origin", "/mcp", "", "null", right, 403},
		{"foreign host", "/mcp", "example.com:" + port, "", right, 403},
		{"other path", "/", "", "", right, 404},
		{"right", "/mcp", "", "", right, 200},
		{"by name", "/mcp", "localhost:" + port, "http://localhost:" + port, right, 200},
	} {
		s.a.mu.Lock()
		waiting := len(s.a.todo)
		s.a.mu.Unlock()
		r, _ := http.NewRequest("POST", "http://"+s.address+x.path, strings.NewReader(order))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		if x.host != "" {
			r.Host = x.host
		}
		if x.origin != "" {
			r.Header.Set("Origin", x.origin)
		}
		if x.token != "" {
			r.Header.Set("Authorization", x.token)
		}
		status := make(chan int, 1)
		go func() {
			answer, err := http.DefaultClient.Do(r)
			if err != nil {
				status <- 0
				return
			}
			io.Copy(io.Discard, answer.Body)
			answer.Body.Close()
			status <- answer.StatusCode
		}()
		have := -1
		if x.want != 200 { // without the drawing loop, where the tool would run
			have = <-status
			s.a.mu.Lock()
			if len(s.a.todo) != waiting {
				t.Error(x.name, "runs a tool")
			}
			s.a.mu.Unlock()
		} else {
			until(t, a, x.name, func() bool {
				select {
				case have = <-status:
					return true
				default:
					return false
				}
			})
		}
		if have != x.want {
			t.Error(x.name, have, "instead of", x.want)
		}
	}
}

func TestAgentListensLocally(t *testing.T) {
	a, _ := newProgram(t)
	listen := a.agent.listen
	a.agent.listen = func(string, string) (net.Listener, error) { return nil, io.EOF }
	on, _ := agentBoxes(t, a)
	tick(a, on)
	says(t, a, inWords(io.EOF), "OK")
	if push(t, a, "Close"); on.Checked || a.agent.on() {
		t.Error("it is on without a port")
	}
	a.agent.listen = listen
	s := switchOn(t, a)
	address, err := net.ResolveTCPAddr("tcp", s.address)
	if err != nil || !address.IP.IsLoopback() || address.Port == 0 {
		t.Error(address, err)
	}
}

func TestAgentOrderIsShown(t *testing.T) {
	a, in, s, c := inTurn(t)
	g := a.Game
	refresh := a.main()
	if _, refusal := use(t, a, c, "set_production", mines(a, 7)); refusal != "" {
		t.Fatal(refusal)
	}
	if have, refusal := use(t, a, c, "get_planet", args{"planet_id": home(a)}); refusal != "" || !strings.Contains(fmt.Sprint(have), "quantity:7") {
		t.Error(have, refusal)
	}
	queue := g.Game.PlanetByID(home(a)).Queue
	if a.Game != g || a.main() != refresh || len(queue) != 1 || queue[0].Quantity() != 7 || !g.Changed || len(g.Planet.Queue) != 1 {
		t.Fatal(queue, g.Changed, g.Planet.Queue)
	}
	a.Command(CmdSave)
	folder := a.files.folder
	if a.reopen(nil); a.Game == g || len(a.Game.Game.PlanetByID(home(a)).Queue) != 1 {
		t.Error("the order was not saved in", folder)
	}

	// a waypoint: the fleet is commanded, so that the map shows its way
	var id uint16 = client.None
	for _, f := range a.Game.Game.Fleets {
		if f.Owner == a.Game.Player {
			id = f.ID
		}
	}
	to := a.Game.Game.Positions[(home(a)+1)%a.Game.Game.Header.PlanetCount]
	if _, refusal := use(t, a, c, "set_route", args{"fleet_id": id, "waypoints": []args{{"x": to.X, "y": to.Y}}}); refusal != "" {
		t.Fatal(refusal)
	}
	if !a.Game.HasFleet() || a.Game.ID != id || len(a.Game.Fleet.Waypoints) != 2 || a.Game.Fleet.Waypoints[1].X != to.X {
		t.Error(a.Game.Kind, a.Game.ID, a.Game.Fleet.Waypoints)
	}

	// a refused order leaves everything as it was, and the windows go on with the same client
	g = a.Game
	g.Message = 0
	was, log := *g, len(g.Log())
	_, refusal := use(t, a, c, "set_route", args{"fleet_id": id, "waypoints": []args{{"x": to.X + 9, "y": to.Y}, {"x": 1, "y": 1}}})
	if refusal == "" || a.Game != g || len(g.Log()) != log || g.Game == was.Game || g.Notify == nil || g.Zoom != was.Zoom || g.Message != 0 {
		t.Error(refusal, len(g.Log()), g.Zoom)
	}
	if !g.HasFleet() || g.ID != id || g.Place != was.Place || g.Fleet.Waypoints[1] != g.Game.FleetByID(id).Waypoints[1] || g.Fleet.Waypoints[1].X != to.X || !g.Changed {
		t.Error("the selection is another one", g.Kind, g.ID, g.Fleet.Waypoints)
	}

	// nor does a mistake in a tool end the game
	s.seen = s.turn()
	log = len(g.Log())
	err := s.Change(func(c *client.Client) error {
		c.Do(files.PasswordOrder{Hash: 7})
		panic("x")
	})
	if !errors.Is(err, agent.ErrPanic) || a.Game != g || len(g.Log()) != log || !g.Changed || g.Me().Password == 7 {
		t.Error(err, len(g.Log()), g.Changed)
	}

	// while the mouse holds something a tool waits
	at := a.main().scanner.Rect.Min.Add(a.main().scanner.Rect.Size().Div(2))
	*in = append(*in, widget.Event{Kind: widget.PointerDown, Pos: at, Clicks: 1})
	update(t, a)
	if !a.Stack.Held() {
		t.Fatal("the map does not hold the mouse")
	}
	answer := begin(c, "game_status", nil)
	for range 50 {
		update(t, a)
		time.Sleep(time.Millisecond)
	}
	select {
	case got := <-answer:
		t.Error("it did not wait", got)
	default:
	}
	*in = append(*in, widget.Event{Kind: widget.PointerUp, Pos: at})
	until(t, a, "the answer", func() bool { return len(answer) == 1 })
	if got := <-answer; got.err != nil || got.refusal != "" {
		t.Error(got)
	}
}

func TestAgentShowsMergedFleets(t *testing.T) {
	a, _, s, _ := inTurn(t)
	g := a.Game
	// the commanded fleet goes away in an order
	var own []uint16
	for _, f := range g.Game.Fleets {
		if f.Owner == g.Player {
			own = append(own, f.ID)
		}
	}
	g.Command(engine.ObjectFleet, own[1])
	err := s.Change(func(c *client.Client) error {
		c.Command(engine.ObjectFleet, own[1])
		c.Game.Fleets = slices.DeleteFunc(slices.Clone(c.Game.Fleets), func(f *engine.Fleet) bool { return f.ID == own[1] })
		return nil
	})
	if err != nil || !g.HasPlanet() || g.ID != home(a) {
		t.Error(err, g.Kind, g.ID)
	}
}

func TestAgentWhileDialogOpen(t *testing.T) {
	a, _, s, c := inTurn(t)
	a.Command(CmdProduction)
	d := top(t, a)
	lists := ofType[*widget.List](t, a)
	lists[0].Select(0)
	push(t, a, "Add ->")
	rows := fmt.Sprint(lists[0].Rows, lists[1].Rows)
	for _, tool := range []string{"set_production", "game_status", "save_orders"} {
		in := args{}
		if tool == "set_production" {
			in = mines(a, 7)
		}
		refused(t, a, c, tool, in, errAgentWindow)
	}
	if top(t, a) != d || fmt.Sprint(lists[0].Rows, lists[1].Rows) != rows || a.Game.Changed {
		t.Error("the window is another one")
	}
	d.Default.OnClick()
	if queue := a.Game.Game.PlanetByID(home(a)).Queue; len(queue) != 1 {
		t.Error("the player's own edit is lost:", queue)
	}
	onlyWindow(t, a)

	// the window of the switch does not matter
	a.Command(CmdAgent)
	if _, refusal := use(t, a, c, "set_production", mines(a, 7)); refusal != "" {
		t.Error(refusal)
	}
	a.sayError(errors.New("something"))
	refused(t, a, c, "game_status", nil, errAgentWindow)
	says(t, a, "something", "OK")
	push(t, a, "Close")

	a.files.busy = true
	refused(t, a, c, "game_status", nil, errAgentBusy)
	a.files.busy = false
	a.tutorial = &tutorial{}
	if err := s.refusal(); err != errAgentTutorial {
		t.Error(err)
	}
	a.tutorial = nil
	a.Game.Changed = false
	a.Command(CmdClose)
	refused(t, a, c, "game_status", nil, errAgentNoTurn)
}

func TestAgentTimeout(t *testing.T) {
	a, _, s, c := inTurn(t)
	s.patience = 50 * time.Millisecond
	got := <-begin(c, "set_production", mines(a, 7))
	if !strings.Contains(got.refusal, errAgentTime.Error()) {
		t.Error(got)
	}
	for range 3 {
		update(t, a)
	}
	if len(a.Game.Log()) != 0 || a.Game.Changed || len(a.Game.Game.PlanetByID(home(a)).Queue) != 0 {
		t.Error("it was done later")
	}

	// work that has begun is waited for
	started, end := make(chan bool), make(chan error, 1)
	go func() {
		end <- s.Run(context.Background(), func() error { close(started); time.Sleep(2 * s.patience); return io.EOF })
	}()
	until(t, a, "the work", func() bool {
		select {
		case <-started:
			return true
		default:
			return false
		}
	})
	if err := <-end; err != io.EOF {
		t.Error(err)
	}
}

func TestAgentMayNotSubmit(t *testing.T) {
	a, _, s, c := inTurn(t)
	refused(t, a, c, "submit_turn", nil, errAgentSubmit)
	if a.submitted() || findFile(a.files.folder, "Three", "x1") != "" {
		t.Error("it was submitted")
	}
	if have, refusal := use(t, a, c, "save_orders", nil); refusal != "" || have["submitted"] != false {
		t.Error(have, refusal)
	}
	a.Command(CmdSubmit)
	refused(t, a, c, "save_orders", nil, errAgentSubmit) // that would take it back
	if !a.submitted() {
		t.Error("the player's turn was taken back")
	}

	s.maySubmit = true
	if have, refusal := use(t, a, c, "save_orders", nil); refusal != "" || have["submitted"] != false {
		t.Error(have, refusal)
	}
	if have, refusal := use(t, a, c, "submit_turn", nil); refusal != "" || have["submitted"] != true || have["unsaved_changes"] != false {
		t.Error(have, refusal)
	}

	// it cannot be written
	folder := a.files.folder
	a.files.folder = filepath.Join(folder, "Three.m1")
	s.seen = s.turn()
	if err := s.Save(true); err == nil || !strings.Contains(err.Error(), "could not be saved") {
		t.Error(err)
	}
	a.files.folder = folder

	// in a game of one person there is nothing to submit
	b, _ := newProgram(t)
	newTinyGame(t, b, t.TempDir())
	s = switchOn(t, b)
	s.maySubmit = true
	c = agentClient(t, s)
	use(t, b, c, "game_status", nil)
	refused(t, b, c, "submit_turn", nil, errAgentAlone)
}

func TestAgentNextYear(t *testing.T) {
	a, _, s, c := inTurn(t)
	if _, refusal := use(t, a, c, "set_production", mines(a, 7)); refusal != "" {
		t.Fatal(refusal)
	}
	refused(t, a, c, "reload_turn", nil, agent.ErrUnsaved)

	// a turn that cannot be opened leaves the old one
	turn := filepath.Join(a.files.folder, "Three.m1")
	data, err := os.ReadFile(turn)
	if err != nil {
		t.Fatal(err)
	}
	g := a.Game
	os.WriteFile(turn, []byte("nothing"), 0o600)
	refused(t, a, c, "reload_turn", args{"discard_changes": true}, errAgentReload)
	if a.Game != g || !g.Changed {
		t.Error("the turn is gone")
	}
	top(t, a).Default.OnClick()
	os.WriteFile(turn, data, 0o600)

	h := mustOpenHost(t, a, a.files.folder, "Three")
	if err := h.Generate(time.Now()); err != nil {
		t.Fatal(err)
	}
	refused(t, a, c, "save_orders", nil, agent.ErrNewerTurn)
	folder := a.files.folder
	history := filepath.Join(folder, "Three.h1")
	os.Remove(history)
	os.Mkdir(history, 0o700)
	if _, refusal := use(t, a, c, "reload_turn", args{"discard_changes": true}); !strings.Contains(refusal, "could not be saved for the new year") {
		t.Error(refusal)
	}
	os.Remove(history)
	have, refusal := use(t, a, c, "reload_turn", args{"discard_changes": true})
	if refusal != "" || have["year"] != 2401.0 || year(a) != 2401 || a.Game.Changed || findFile(folder, "Three", "h1") == "" {
		t.Error(have, refusal)
	}

	// the player opens another turn: orders for the old one are not carried out in it
	a.openPath(filepath.Join(folder, "Three.m2"))
	says(t, a, "Note: 2 years of data read.", "OK")
	refused(t, a, c, "set_production", mines(a, 7), errAgentOther)
	refused(t, a, c, "save_orders", nil, errAgentOther)
	if have, _ := use(t, a, c, "game_status", nil); have["player"] != 2.0 || s.seen.player != 1 {
		t.Error(have)
	}
	if _, refusal := use(t, a, c, "set_production", mines(a, 7)); refusal != "" {
		t.Error(refusal)
	}
}

// The player opens another turn, or a copy of the same one: the agent does not take away orders that it does not know.
func TestAgentKeepsOtherTurns(t *testing.T) {
	a, _, _, c := inTurn(t)
	copied := t.TempDir()
	if err := os.CopyFS(copied, os.DirFS(a.files.folder)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(copied, "Three.m1"), filepath.Join(a.files.folder, "Three.m2")} {
		if _, refusal := use(t, a, c, "game_status", nil); refusal != "" {
			t.Fatal(refusal)
		}
		a.Game.Changed = false
		a.openPath(path)
		if err := a.Game.Do(files.PasswordOrder{Hash: 7}); err != nil {
			t.Fatal(err)
		}
		g, given := a.Game, len(a.Game.Log())
		refused(t, a, c, "reload_turn", args{"discard_changes": true}, errAgentOther)
		refused(t, a, c, "set_production", mines(a, 7), errAgentOther)
		refused(t, a, c, "save_orders", nil, errAgentOther)
		if a.Game != g || !g.Changed || len(g.Log()) != given {
			t.Error(path, "the player's orders are gone")
		}
	}
}

// An error does not tell where the files of the player lie.
func TestAgentHidesFolder(t *testing.T) {
	a, _, s, _ := inTurn(t)
	folder := a.files.folder
	s.maySubmit = true
	quiet := func(what string, err error) {
		t.Helper()
		if err == nil || strings.Contains(err.Error(), folder) || !strings.Contains(err.Error(), "could not be saved") {
			t.Errorf("%s: %v", what, err)
		}
	}
	orders := filepath.Join(folder, "Three.x1")
	os.Mkdir(orders, 0o700) // renaming fails
	quiet("a folder in the way", s.Save(false))
	os.Remove(orders)
	h := mustOpenHost(t, a, folder, "Three")
	if err := h.Generate(time.Now()); err != nil {
		t.Fatal(err)
	}
	history := filepath.Join(folder, "Three.h1")
	os.Remove(history)
	os.Mkdir(history, 0o700)
	quiet("the history", s.Reload(true))
	if err := withoutPath(&fs.PathError{Op: "open", Path: folder, Err: fs.ErrPermission}); err != fs.ErrPermission {
		t.Error(err)
	}
	if err := withoutPath(io.EOF); err != io.EOF {
		t.Error(err)
	}
}

// A request that never ends, or a connection that says nothing, does not stay for ever, also without the token.
func TestAgentHangsUp(t *testing.T) {
	a, _ := newProgram(t)
	s := switchOn(t, a)
	if have := s.http.ReadTimeout; have < 2*s.patience || have > time.Minute {
		t.Error("a request may take", have)
	}
}

func TestAgentInNetworkGame(t *testing.T) {
	h, _ := newProgram(t)
	twoPeople(t, h, t.TempDir())
	folder := t.TempDir()
	twoPeople(t, h, folder)
	port := hostNet(t, h, folder, "0")
	a := join(t, h, port, 0, "")
	s := switchOn(t, a)
	s.maySubmit = true
	c := agentClient(t, s)
	use(t, a, c, "game_status", nil)
	if _, refusal := use(t, a, c, "set_production", mines(a, 7)); refusal != "" {
		t.Error(refusal)
	}
	if have, refusal := use(t, a, c, "submit_turn", nil); refusal != "" || have["submitted"] != true {
		t.Error(have, refusal)
	}
	until(t, a, "the orders at the host", func() bool { return a.files.net.waiting() == nil })
	data, err := os.ReadFile(findFile(folder, "Three", "x1"))
	if err != nil {
		t.Fatal(err)
	}
	o, _, err := files.ReadOrders(data, files.Want{Kind: files.KindOrders, Player: 0, GameID: a.Game.Game.Header.GameID, Turn: 0, Tag: a.Game.Game.Header.Flags81 >> 1 & 7}, a.tables())
	if err != nil || o == nil || len(o.Log) != len(a.Game.Log()) || len(o.Log) == 0 {
		t.Error("the host has other orders", err)
	}
	a.files.net.close()
}

func TestAgentStops(t *testing.T) {
	a, _, s, c := inTurn(t)
	closed := func(what string, s *agentServer) {
		t.Helper()
		if conn, err := net.DialTimeout("tcp", s.address, time.Second); err == nil {
			conn.Close()
			t.Error("the port is open", what)
		}
	}
	// what waits is given up
	end := make(chan error, 1)
	go func() { end <- s.Run(context.Background(), func() error { return io.EOF }) }()
	for waiting := 0; waiting == 0; time.Sleep(time.Millisecond) {
		a.mu.Lock()
		waiting = len(a.todo)
		a.mu.Unlock()
	}
	on, _ := agentBoxes(t, a)
	tick(a, on)
	push(t, a, "Close")
	if err := <-end; err != errAgentOff || on.Checked || a.agent.on() || strings.Contains(a.caption(), "AI") {
		t.Error(err, a.caption())
	}
	if err := s.refusal(); err != errAgentOff {
		t.Error(err)
	}
	closed("after it was switched off", s)
	if got := <-begin(c, "game_status", nil); got.err == nil {
		t.Error("a tool still answers", got)
	}

	s = switchOn(t, a)
	a.Game.Changed = false
	a.Command(CmdExit)
	if a.Update() != ebiten.Termination {
		t.Fatal("the program goes on")
	}
	closed("after the end of the program", s)
}
