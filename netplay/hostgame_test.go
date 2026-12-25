package netplay

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/host"
)

// people is how many players of the golden game are people here; the others stay computer players.
const people = 3

// realGame is a golden game of six computer players of which the first three became people.
type realGame struct {
	tables *files.Tables
	folder string // the golden game
}

func newRealGame(t *testing.T) *realGame {
	t.Helper()
	program, decomp := os.Getenv("STARS_EXE"), os.Getenv("STARS_DECOMP")
	if program == "" || decomp == "" {
		t.Skip("STARS_EXE or STARS_DECOMP is not set")
	}
	folder := filepath.Join(decomp, "tests", "golden", "ai_all")
	if _, err := os.Stat(folder); err != nil {
		t.Skip("no golden games: run make golden-games in the decomp")
	}
	exe, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	return &realGame{files.NewTables(data), folder}
}

// open makes a new folder with the first year of the game.
func (r *realGame) open(t *testing.T) (*host.Game, string) {
	t.Helper()
	dir := t.TempDir()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(r.folder, "year_0", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	xy, hst := read("GOLD.XY"), read("GOLD.HST")
	u, _, err := files.ReadUniverse(xy, r.tables)
	if err != nil {
		t.Fatal(err)
	}
	g, x, err := files.ReadHost(hst, u, r.tables)
	if err != nil {
		t.Fatal(err)
	}
	for n := range people {
		g.Players[n].StatusFlags &^= engine.PlayerStatusComputer
		g.Players[n].Password = uint32(1000 * n) // the first has none
	}
	all := map[string][]byte{"GOLD.XY": xy, "GOLD.HST": files.WriteHost(g, &files.FileExtras{Header: x.Header, Password: x.Password}, r.tables)}
	for n := range int(g.Header.PlayerCount) {
		name := "GOLD.M" + strconv.Itoa(n+1)
		all[name] = read(name)
	}
	for name, b := range all {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	store, err := host.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	h, err := host.Open(store, "", r.tables)
	if err != nil {
		t.Fatal(err)
	}
	h.Random = engine.Random{A: 71, B: 41}
	return h, dir
}

// orders gives the player's orders of a year of the golden game, for the turn file that the player got here.
func (r *realGame) orders(t *testing.T, year, player int, turnFile []byte) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.folder, "year_"+strconv.Itoa(year), "GOLD.X"+strconv.Itoa(player+1)))
	if err != nil {
		t.Fatal(err)
	}
	blocks, h, err := files.ReadAll(b, r.tables.Seeds)
	if err != nil || len(blocks) == 0 {
		t.Fatal(err)
	}
	o, _, err := files.ReadOrders(b, files.Want{GameID: h.GameID, Turn: h.Turn, FromProgram: true}, r.tables)
	if o == nil {
		t.Fatal(err)
	}
	mine, message, ok := files.CheckFile(turnFile, r.tables.Seeds, files.Want{Kind: files.KindTurn, Player: player, GameID: h.GameID, Turn: h.Turn})
	if !ok {
		t.Fatalf("turn file of year %d: message %d", year, message)
	}
	o.Header = files.NewHeader(files.KindOrders, mine.GameID, mine.Turn, player, 5, mine.Tag(), files.FlagTurnedIn)
	return files.WriteOrders(o, r.tables.Seeds)
}

func folderContent(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	all := map[string][]byte{}
	for _, pattern := range []string{"GOLD*", "backup/GOLD*"} {
		names, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, name := range names {
			b, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(dir, name)
			all[rel] = b
		}
	}
	return all
}

// play lets two clients and one player who gets and sends the files by hand play some years over a network, and the
// same orders go to a host who only has files. Both folders have to stay the same.
func (r *realGame) play(t *testing.T, keys Keys, hosting Transport, joining [2]Transport, years int) {
	now := func() time.Time { return time.UnixMilli(1_000_000_000_123) }
	netGame, netDir := r.open(t)
	fileGame, fileDir := r.open(t)
	fileGame.StrictOrders = true // starshost turn -strict
	srv := NewServer(HostGame(netGame), keys, now)
	defer srv.Close()
	l, err := hosting.Host(keys.Topic)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	var clients [2]*Client
	for n := range clients {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		c, err := Dial(ctx, joining[n], keys)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if err := c.Login(n, uint32(1000*n)); err != nil {
			t.Fatal(err)
		}
		clients[n] = c
	}
	byHand := func(player int) ([]byte, error) { return srv.TurnFile(player) }
	for year := range years {
		for player := range people {
			fetch, submit := byHand, srv.ImportOrders
			if player < len(clients) {
				fetch, submit = func(int) ([]byte, error) { return clients[player].FetchTurn() }, clients[player].SubmitOrders
			}
			got, err := fetch(player)
			if err != nil {
				t.Fatal(err)
			}
			if want, err := fileGame.TurnFile(player); err != nil || !bytes.Equal(got, want) {
				t.Fatalf("year %d: player %d got another turn file, %v", year, player, err)
			}
			if player < len(clients) && year == 0 {
				want, err := fileGame.UniverseFile()
				if xy, err2 := clients[player].FetchUniverse(); err != nil || err2 != nil || !bytes.Equal(xy, want) {
					t.Fatalf("another universe file, %v, %v", err, err2)
				}
			}
			orders := r.orders(t, year, player, got)
			if err := submit(orders); err != nil {
				t.Fatalf("year %d, player %d: %v", year, player, err)
			}
			if err := fileGame.SubmitOrders(player, orders); err != nil {
				t.Fatal(err)
			}
		}
		if err := fileGame.Generate(now()); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(time.Minute)
		for {
			st, err := clients[0].Status()
			if err == nil && st.Year == year+1 {
				break
			}
			var refusal Refusal
			if err != nil && !errors.As(err, &refusal) || srv.Err() != nil || time.Now().After(deadline) {
				t.Fatalf("no turn %d: %v, %v", year+1, err, srv.Err())
			}
			time.Sleep(5 * time.Millisecond)
		}
		a, b := folderContent(t, netDir), folderContent(t, fileDir)
		if len(a) < 2*(1+6)+1 || !maps.EqualFunc(a, b, bytes.Equal) {
			t.Fatalf("year %d: the two folders differ", year+1)
		}
	}
}

func TestNetGameEqualsFileGame(t *testing.T) {
	r := newRealGame(t)
	keys, _ := testKeys()
	m := newMem()
	r.play(t, keys, m, [2]Transport{m.as("a"), m.as("b")}, 5)
}

func TestHostGame(t *testing.T) {
	r := newRealGame(t)
	h, dir := r.open(t)
	g := HostGame(h)
	if !h.StrictOrders {
		t.Error("the orders of the network are trusted")
	}
	players := g.Players()
	if len(players) != 6 || players[0].State != NoOrders || players[0].Computer || players[1].PasswordHash != 1000 || !players[3].Computer || players[3].State != TurnedIn {
		t.Errorf("players %+v", players)
	}
	file, err := g.TurnFile(1)
	if err != nil || g.Year() != 0 {
		t.Fatal(err)
	}
	var m interface{ MessageNumber() int }
	if err := g.SubmitOrders(1, file); !errors.As(err, &m) || m.MessageNumber() != files.MsgNotAGame {
		t.Errorf("a turn file as orders: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "GOLD.HST")); err != nil {
		t.Fatal(err)
	}
	if g.Year() != -1 || g.Players() != nil || g.Generate(time.Now()) == nil {
		t.Error("a game without its host file")
	}
}
