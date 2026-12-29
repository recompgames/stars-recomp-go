package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/internal/mcp/mcptest"
	"github.com/recompgames/stars-recomp-go/newgame"
)

func gameTables(t *testing.T) *files.Tables {
	t.Helper()
	exe := os.Getenv("STARS_EXE")
	if exe == "" || os.Getenv("STARS_DECOMP") == "" {
		t.Skip("STARS_DECOMP or STARS_EXE is not set")
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(b)
	if err != nil {
		t.Fatal(err)
	}
	return files.NewTables(data)
}

// golden is a file of the golden game of two people.
func golden(t *testing.T, year int, name string) []byte {
	t.Helper()
	path := filepath.Join(os.Getenv("STARS_DECOMP"), "tests", "golden", "empty", "year_"+strconv.Itoa(year), name)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// memory is a folder of files. Writing a file whose name ends with failing fails, and so does the listing number
// noList, counted down.
type memory struct {
	files   map[string][]byte
	failing string
	noList  int
}

var errDisk = errors.New("the disk is full")

func (m *memory) Read(name string) ([]byte, error) { return m.files[name], nil }

func (m *memory) Write(name string, data []byte) error {
	if m.failing != "" && strings.HasSuffix(name, m.failing) {
		return errDisk
	}
	m.files[name] = data
	return nil
}

func (m *memory) List() ([]string, error) {
	if m.noList--; m.noList == 0 {
		return nil, errDisk
	}
	return slices.Sorted(maps.Keys(m.files)), nil
}

func (m *memory) Rename(string, string) error { return errDisk }
func (m *memory) Remove(string) error         { return errDisk }

const testYear = 5

// newTurn is a folder with the turn of player 1 that has no orders yet.
func newTurn(t *testing.T) (*memory, *files.Tables) {
	t.Helper()
	tables := gameTables(t)
	return &memory{files: map[string][]byte{
		"GOLD.XY": golden(t, testYear, "GOLD.XY"), "GOLD.M1": golden(t, testYear, "GOLD.M1"),
	}}, tables
}

func open(t *testing.T, store host.Store, tables *files.Tables) *Session {
	t.Helper()
	s, err := Open(store, "gold", 1, "", tables)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// give gives an order: the player's password.
func give(t *testing.T, s *Session, password string) {
	t.Helper()
	if err := s.client.Do(files.PasswordOrder{Hash: engine.PasswordHash(client.Bytes(password))}); err != nil {
		t.Fatal(err)
	}
}

// orders reads an orders file; its salt is taken out.
func orders(t *testing.T, data []byte, tables *files.Tables) (*files.Orders, []files.Block) {
	t.Helper()
	blocks, h, err := files.ReadAll(data, tables.Seeds)
	if err != nil {
		t.Fatal(err)
	}
	o, message, err := files.ReadOrders(data, files.Want{Player: h.Player(), GameID: h.GameID, Turn: h.Turn, Tag: h.Tag()}, tables)
	if o == nil {
		t.Fatal(message, err)
	}
	o.Header = files.NewHeader(h.Kind(), h.GameID, h.Turn, h.Player(), 0, h.Tag(), h.Flags&files.FlagTurnedIn)
	return o, blocks
}

func connect(t *testing.T, s *Session) *mcptest.Client {
	t.Helper()
	c, ended := start(t, func(r io.Reader, w io.Writer) error {
		return NewServer(s, "test").Serve(context.Background(), r, w)
	})
	t.Cleanup(func() {
		c.Close()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
	return c
}

// start connects a client with what serves. ended gives the error with which that ends.
func start(t *testing.T, serve func(io.Reader, io.Writer) error) (c *mcptest.Client, ended <-chan error) {
	t.Helper()
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	end := make(chan error, 1)
	go func() {
		err := serve(in, out)
		out.Close()
		end <- err
	}()
	c, err := mcptest.Stream(fromServer, toServer)
	if err != nil {
		t.Fatal(err)
	}
	return c, end
}

func toolsOf(t *testing.T, c *mcptest.Client) []mcptest.Tool {
	t.Helper()
	tools, err := c.Tools()
	if err != nil {
		t.Fatal(err)
	}
	return tools
}

// call uses a tool. refusal is the text of an answer that is marked as an error.
func call(t *testing.T, c *mcptest.Client, tool string, arguments map[string]any) (status Status, refusal string) {
	t.Helper()
	r, err := c.Call(tool, arguments)
	if err != nil {
		t.Fatal(err)
	}
	text := r.Text()
	if r.IsError {
		return status, text
	}
	if err := json.Unmarshal([]byte(text), &status); err != nil {
		t.Fatal(text, err)
	}
	return status, ""
}

func TestSaveEqualsClient(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	if err := s.Save(false); err != nil {
		t.Fatal(err)
	}
	c, _, err := client.Open(client.Files{Universe: store.files["GOLD.XY"], Turn: store.files["GOLD.M1"]}, tables)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := orders(t, c.Save(c.Me().ZipProduction, false, 7), tables)
	have, _ := orders(t, store.files["gold.X1"], tables) // large letters as those of the universe
	if !reflect.DeepEqual(have, want) || len(have.Log) != 0 {
		t.Errorf("%+v instead of %+v", have, want)
	}
	blocks, h, err := files.ReadAll(store.files["gold.H1"], tables.Seeds)
	wanted, _, _ := files.ReadAll(c.History(7), tables.Seeds)
	if err != nil || h.Kind() != files.KindHistory || !reflect.DeepEqual(blocks[1:], wanted[1:]) {
		t.Error("another history", h, err)
	}

	give(t, s, "secret")
	if err := s.Save(false); err != nil {
		t.Fatal(err)
	}
	if have, _ := orders(t, store.files["gold.X1"], tables); !reflect.DeepEqual(have.Log, s.client.Log()) || len(have.Log) != 1 {
		t.Error("saved", have.Log)
	}
}

func TestSmallLetters(t *testing.T) {
	store, tables := newTurn(t)
	small := map[string][]byte{}
	for name, data := range store.files {
		small[strings.ToLower(name)] = data
	}
	store.files = small
	if err := open(t, store, tables).Save(false); err != nil {
		t.Fatal(err)
	}
	if have := slices.Sorted(maps.Keys(small)); !slices.Equal(have, []string{"gold.h1", "gold.m1", "gold.x1", "gold.xy"}) {
		t.Error(have)
	}
}

func TestSubmitMark(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	c := connect(t, s)
	race := s.client.PlayerName(0, client.NameForm{})
	want := Status{Year: 2400 + testYear, Player: 1, RaceName: race}
	if have, refusal := call(t, c, "game_status", nil); !reflect.DeepEqual(have, want) || refusal != "" || race == "" {
		t.Errorf("%+v %s", have, refusal)
	}
	for _, step := range []struct {
		tool      string
		submitted bool
	}{{"submit_turn", true}, {"save_orders", false}, {"submit_turn", true}} {
		give(t, s, "")
		if have, _ := call(t, c, "game_status", nil); !have.UnsavedChanges {
			t.Error("the order is not seen")
		}
		have, refusal := call(t, c, step.tool, nil)
		if want.Submitted = step.submitted; !reflect.DeepEqual(have, want) || refusal != "" {
			t.Errorf("%s: %+v %s", step.tool, have, refusal)
		}
		o, _ := orders(t, store.files["gold.X1"], tables)
		if marked := o.Header.Flags&files.FlagTurnedIn != 0; marked != step.submitted {
			t.Errorf("%s: the file is marked: %v", step.tool, marked)
		}
		if again := open(t, store, tables).Status(); !reflect.DeepEqual(again, want) {
			t.Errorf("%s: opened again %+v", step.tool, again)
		}
	}
}

// newGame begins a game of two people in a folder. The hash is that of the first one's password.
func newGame(t *testing.T, tables *files.Tables, hash uint32) (*host.DirStore, *host.Game) {
	t.Helper()
	var random engine.Random
	random.SeedFromTime(1, tables.Data.Rules.RandomSeedValues)
	settings, _ := newgame.SimpleSettings(0, 0, tables.Data, &random)
	settings.Name, settings.FileName = "Gold", "gold"
	races, err := newgame.MakePlayers([]newgame.Choice{{Plays: newgame.PlaysStandardRace}, {Plays: newgame.PlaysStandardRace, Number: 1}}, nil, tables.Data, &random)
	if err != nil {
		t.Fatal(err)
	}
	races[0].Password = hash
	store, err := host.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	game, err := host.CreateFrom(store, settings, races, tables, random, time.UnixMilli(1))
	if err != nil {
		t.Fatal(err)
	}
	return store, game
}

func TestWrongPassword(t *testing.T) {
	const secret = "sesame"
	tables := gameTables(t)
	hash := engine.PasswordHash(client.Bytes(secret))
	store, _ := newGame(t, tables, hash)
	content := func() map[string]string {
		all := map[string]string{}
		names, err := store.List()
		for _, name := range names {
			data, e := store.Read(name)
			all[name], err = string(data), errors.Join(err, e)
		}
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	before := content()
	for _, password := range []string{"", "Sesame", "wrong"} {
		s, err := Open(store, "gold", 1, password, tables)
		if s != nil || err == nil {
			t.Fatalf("%q was accepted", password)
		}
		for _, hidden := range []string{secret, fmt.Sprint(hash), fmt.Sprintf("%x", hash)} {
			if err != ErrPassword || strings.Contains(err.Error(), hidden) {
				t.Errorf("%q: %v", password, err)
			}
		}
	}
	if !maps.Equal(content(), before) {
		t.Error("a file has changed")
	}
	if _, err := Open(store, "gold", 1, secret, tables); err != nil {
		t.Error(err)
	}
	if _, err := Open(store, "gold", 2, secret, tables); err != nil {
		t.Error("a password where none is needed:", err)
	}
}

func TestNewerTurnRefused(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	c := connect(t, s)
	if err := s.Save(false); err != nil {
		t.Fatal(err)
	}
	give(t, s, "")
	before := store.files["gold.X1"]
	old := store.files["gold.H1"]
	store.files["GOLD.M1"] = golden(t, testYear+1, "GOLD.M1")
	for _, tool := range []string{"save_orders", "submit_turn"} {
		if _, refusal := call(t, c, tool, nil); refusal != ErrNewerTurn.Error() {
			t.Error(tool, refusal)
		}
	}
	if !slices.Equal(store.files["gold.X1"], before) || !s.client.Changed {
		t.Error("something was saved")
	}
	if have, _ := call(t, c, "game_status", nil); !have.NewerTurn || have.Year != 2400+testYear {
		t.Errorf("%+v", have)
	}

	store.failing = "H1"
	if _, refusal := call(t, c, "reload_turn", map[string]any{"discard_changes": true}); !strings.Contains(refusal, errDisk.Error()) || !s.client.Changed {
		t.Error("without the history:", refusal)
	}
	store.failing = ""
	store.files["gold.H1"] = old[:0:0]
	have, refusal := call(t, c, "reload_turn", map[string]any{"discard_changes": true})
	if refusal != "" || have.NewerTurn || have.UnsavedChanges || have.Year != 2401+testYear || have.Warnings != nil {
		t.Errorf("%+v %s", have, refusal)
	}
	if len(store.files["gold.H1"]) != len(old) {
		t.Error("what the player knows was not kept for the new year")
	}
}

func TestReloadKeepsChanges(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	c := connect(t, s)
	give(t, s, "")
	before := maps.Clone(store.files)
	for _, arguments := range []map[string]any{nil, {"discard_changes": false}} {
		if _, refusal := call(t, c, "reload_turn", arguments); refusal != ErrUnsaved.Error() || len(s.client.Log()) != 1 {
			t.Error(refusal, s.client.Log())
		}
	}
	have, refusal := call(t, c, "reload_turn", map[string]any{"discard_changes": true})
	if refusal != "" || have.UnsavedChanges || len(s.client.Log()) != 0 {
		t.Errorf("%+v %s", have, refusal)
	}
	if !reflect.DeepEqual(store.files, before) {
		t.Error("reading the same year again has changed a file")
	}

	// A turn that cannot be read leaves the open one.
	kept := s.client
	delete(store.files, "GOLD.M1")
	if _, refusal := call(t, c, "reload_turn", nil); !strings.Contains(refusal, "gold.m1") || s.client != kept || s.NewerTurn() {
		t.Error(refusal)
	}
}

func TestFailedWrite(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	give(t, s, "")
	for _, failing := range []string{"X1", "H1"} {
		store.failing = failing
		if err := s.Save(true); !errors.Is(err, errDisk) || !s.client.Changed {
			t.Error(failing, err, s.client.Changed)
		}
		if saved := store.files["gold.X1"] != nil; s.Status().Submitted != saved {
			t.Error(failing, "submitted is told as", !saved)
		}
	}
	store.failing = ""
	for listing := 2; listing <= 3; listing++ { // the first is for the check for a newer turn
		delete(store.files, "gold.X1")
		store.noList = listing
		if err := s.Save(true); !errors.Is(err, errDisk) || !s.client.Changed || store.files["gold.X1"] != nil {
			t.Error("without a list:", err)
		}
	}
	if err := s.Save(true); err != nil || s.client.Changed {
		t.Error(err)
	}
}

// The names of the tools, in the order of the server.
var (
	reading  = []string{"game_status", "get_battle", "get_battle_plans", "get_design", "get_fleet", "get_planet", "get_players", "get_research", "list_battles", "list_designs", "list_fleets", "list_map_objects", "list_messages", "list_parts", "list_planets"}
	changing = []string{
		"create_design", "delete_battle_plan", "delete_design", "merge_fleets", "reload_turn", "rename_fleet", "save_orders", "send_message", "set_battle_plan",
		"set_fleet_battle_plan", "set_minefield_detonation", "set_packet_target", "set_production", "set_relation", "set_repeat_orders", "set_research", "set_route",
		"set_ship_route", "set_waypoint_zero_task", "split_all", "split_fleet", "submit_turn", "transfer_cargo",
	}
)

func TestReadonly(t *testing.T) {
	store, tables := newTurn(t)
	names := func(s *Session) (all []string) {
		for _, tool := range toolsOf(t, connect(t, s)) {
			if s.ReadOnly && !tool.Annotations.ReadOnlyHint {
				t.Error(tool.Name, "is not marked as reading")
			}
			all = append(all, tool.Name)
		}
		return all
	}
	s := open(t, store, tables)
	if have := names(s); !slices.Equal(have, slices.Sorted(slices.Values(slices.Concat(reading, changing)))) {
		t.Error(have)
	}
	s.ReadOnly = true
	if have := names(s); !slices.Equal(have, reading) {
		t.Error(have)
	}
	if err := errors.Join(s.Save(true), s.Reload(true)); err == nil || err.Error() != ErrReadOnly.Error()+"\n"+ErrReadOnly.Error() {
		t.Error(err)
	}
	if len(store.files) != 2 || !s.Status().ReadOnly {
		t.Error("something was written")
	}
}

func TestToolsWaitForEachOther(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	c := connect(t, s)
	s.mu.Lock()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		c.Call("save_orders", nil)
	}()
	select {
	case <-answered:
		t.Error("the tool ran beside another one")
	case <-time.After(100 * time.Millisecond):
	}
	s.mu.Unlock()
	<-answered
	if store.files["gold.X1"] == nil {
		t.Error("the tool did not run afterwards")
	}
}

func TestOpenRefuses(t *testing.T) {
	store, tables := newTurn(t)
	good := store.files
	for name, change := range map[string]func(){
		"gold.xy: file does not exist": func() { delete(store.files, "GOLD.XY") },
		"gold.m1: file does not exist": func() { delete(store.files, "GOLD.M1") },
		"that of player 2":             func() { store.files["GOLD.M1"] = golden(t, testYear, "GOLD.M2") },
		"cannot be opened":             func() { store.files["GOLD.M1"] = good["GOLD.M1"][:40] },
		errDisk.Error():                func() { store.noList = 3 }, // that for the history, which need not be there
	} {
		store.files = maps.Clone(good)
		change()
		if s, err := Open(store, "gold", 1, "", tables); s != nil || err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		} else if strings.Contains(name, "exist") && !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	}
}

func TestWarnings(t *testing.T) {
	store, tables := newTurn(t)
	next := open(t, &memory{files: map[string][]byte{"GOLD.XY": store.files["GOLD.XY"], "GOLD.M1": golden(t, testYear+1, "GOLD.M1")}}, tables)
	store.files["GOLD.X1"] = next.client.Save(next.client.Me().ZipProduction, true, 0)
	s := open(t, store, tables)
	if have := s.Status(); len(have.Warnings) != 1 || !strings.Contains(have.Warnings[0], "saved orders were not used") || have.Submitted {
		t.Errorf("orders of the next year: %+v", have)
	}
	delete(store.files, "GOLD.X1")
	history := s.client.History(0)
	history[19] ^= 1 << 2 // another type for the first block behind the header
	store.files["GOLD.H1"] = history
	if err := s.Reload(false); err != nil {
		t.Fatal(err)
	}
	if have := s.Status(); len(have.Warnings) != 1 || !strings.Contains(have.Warnings[0], "history file is damaged") {
		t.Errorf("a bad history: %+v", have)
	}
}

func TestServeTellsLostOrders(t *testing.T) {
	store, tables := newTurn(t)
	s := open(t, store, tables)
	for _, changed := range []bool{false, true} {
		c, ended := start(t, func(r io.Reader, w io.Writer) error { return Serve(s, "test", r, w) })
		if c.Version != "test" || c.Instructions != instructions {
			t.Errorf("%q %q", c.Version, c.Instructions)
		}
		c.Close()
		if err := <-ended; errors.Is(err, ErrLost) != changed || err != nil && !changed {
			t.Errorf("unsaved orders %v: %v", changed, err)
		}
		give(t, s, "")
	}
}
