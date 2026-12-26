package host

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/newgame"
)

var testTime = time.UnixMilli(1_000_000_000_123)

func testTables(t *testing.T) *files.Tables {
	t.Helper()
	program := os.Getenv("STARS_EXE")
	if program == "" {
		t.Skip("STARS_EXE is not set")
	}
	exe, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	data, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	return files.NewTables(data)
}

var errDisk = errors.New("the disk is full")

// memStore is a folder in memory. The change with the number failAt, from 1, fails, and with dead all after it too.
type memStore struct {
	files   map[string][]byte
	changes int
	failAt  int
	dead    bool
	unread  string // the end of the names that cannot be read
	noList  bool
	lists   int // how often the list can still be read, 0: always
}

func (m *memStore) Read(name string) ([]byte, error) {
	if m.unread != "" && strings.HasSuffix(name, m.unread) {
		return nil, errDisk
	}
	data, ok := m.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return slices.Clone(data), nil
}

func (m *memStore) change() error {
	m.changes++
	if m.changes == m.failAt || m.dead && m.failAt > 0 && m.changes > m.failAt {
		return errDisk
	}
	return nil
}

func (m *memStore) Write(name string, data []byte) error {
	if err := m.change(); err != nil {
		return err
	}
	m.files[name] = slices.Clone(data)
	return nil
}

func (m *memStore) List() ([]string, error) {
	if m.noList {
		return nil, errDisk
	}
	if m.lists > 0 {
		m.lists--
		m.noList = m.lists == 0
	}
	var names []string
	for _, name := range slices.Sorted(maps.Keys(m.files)) {
		if !strings.Contains(name, "/") {
			names = append(names, name)
		}
	}
	return names, nil
}

func (m *memStore) Rename(from, to string) error {
	data, err := m.Read(from)
	if err == nil {
		err = m.change()
	}
	if err == nil {
		delete(m.files, from)
		m.files[to] = data
	}
	return err
}

func (m *memStore) Remove(name string) error {
	if _, ok := m.files[name]; !ok {
		return fs.ErrNotExist
	}
	if err := m.change(); err != nil {
		return err
	}
	delete(m.files, name)
	return nil
}

func (m *memStore) copy() *memStore { return &memStore{files: maps.Clone(m.files)} }

// golden loads a year of a game that the original made.
func golden(t *testing.T, folder ...string) *memStore {
	t.Helper()
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	dir := filepath.Join(append([]string{root, "tests", "golden"}, folder...)...)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Skip("no golden games: run make golden-games in the decomp")
	}
	m := &memStore{files: map[string][]byte{}}
	for _, e := range entries {
		if m.files[e.Name()], err = os.ReadFile(filepath.Join(dir, e.Name())); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func open(t *testing.T, m Store, tables *files.Tables) *Game {
	t.Helper()
	g, err := Open(m, "", tables)
	if err != nil {
		t.Fatal(err)
	}
	g.Random = engine.Random{A: 71, B: 41}
	return g
}

// orders makes an orders file for a player of the game as it is now.
func orders(t *testing.T, g *Game, player int, marks uint16, log ...files.Order) []byte {
	t.Helper()
	y, err := g.load()
	if err != nil {
		t.Fatal(err)
	}
	h := files.NewHeader(files.KindOrders, y.Header.GameID, y.Header.Turn, player, 5, y.Header.Flags81>>1&7, marks)
	return files.WriteOrders(&files.Orders{Header: h, Log: log}, g.tables.Seeds)
}

func states(t *testing.T, g *Game) (all []State) {
	t.Helper()
	players, err := g.Status()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range players {
		all = append(all, p.State)
	}
	return all
}

func message(t *testing.T, err error) int {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v", err)
	}
	return e.MessageNumber()
}

func sameFiles(a, b *memStore) bool { return maps.EqualFunc(a.files, b.files, bytes.Equal) }

func turnOf(t *testing.T, g *Game) int {
	t.Helper()
	n, err := g.Turn()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStates(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_3")
	g := open(t, m, tables)
	in := orders(t, g, 0, files.FlagTurnedIn)
	y, err := g.load()
	if err != nil {
		t.Fatal(err)
	}
	header := func(change func(*files.Header)) []byte {
		o, _, err := files.ReadOrders(in, y.want(0), tables)
		if o == nil {
			t.Fatal(err)
		}
		change(&o.Header)
		return files.WriteOrders(o, tables.Seeds)
	}
	cut := in[:len(in)-3]
	for _, c := range []struct {
		name    string
		file    []byte
		state   State
		message int // of Status
		submit  int // of SubmitOrders
		text    string
	}{
		{"none", nil, NoOrders, files.NoMessage, files.MsgDamaged, "no orders"},
		{"turned in", in, TurnedIn, files.NoMessage, files.NoMessage, "turned in"},
		{"saved", header(func(h *files.Header) { h.Flags &^= files.FlagTurnedIn }), NotSubmitted, files.NoMessage, files.NoMessage, "saved, not submitted"},
		{"cut off", cut, Damaged, files.MsgDamaged, files.MsgDamaged, "damaged orders"},
		{"too large", make([]byte, 64<<10+1), Damaged, files.MsgBadOrders, files.MsgBadOrders, "damaged orders"},
		{"other year", header(func(h *files.Header) { h.Turn = 2 }), OtherYear, files.MsgOtherTurn, files.MsgOtherTurn, "orders for another year"},
		{"other game", header(func(h *files.Header) { h.GameID++ }), OtherGame, files.MsgOtherGame, files.MsgOtherGame, "orders for another game"},
		{"other player", orders(t, g, 1, files.FlagTurnedIn), Damaged, files.MsgDamaged, files.MsgDamaged, "damaged orders"},
	} {
		if c.file != nil {
			m.files["GOLD.X1"] = c.file
		}
		players, err := g.Status()
		if err != nil {
			t.Fatal(err)
		}
		p := players[0]
		if p.State != c.state || p.Message != c.message || p.State.String() != c.text || p.Missing() != (c.state != TurnedIn) {
			t.Errorf("%s: state %d %q, message %d", c.name, p.State, p.State, p.Message)
		}
		if players[1].State != NoOrders || p.Computer || p.Name == "" {
			t.Errorf("%s: players %+v", c.name, players)
		}
		delete(m.files, "GOLD.X1")
		before := m.copy()
		if err := g.SubmitOrders(0, c.file); c.submit == files.NoMessage {
			if err != nil || !bytes.Equal(m.files["GOLD.X1"], c.file) {
				t.Errorf("%s: SubmitOrders: %v", c.name, err)
			}
		} else if message(t, err) != c.submit || !sameFiles(before, m) {
			t.Errorf("%s: SubmitOrders: %v", c.name, err)
		}
		delete(m.files, "GOLD.X1")
	}
	for _, player := range []int{-1, 2} {
		if err := g.SubmitOrders(player, in); message(t, err) != files.MsgDamaged {
			t.Errorf("player %d: %v", player, err)
		}
	}
	if Dead.String() != "dead" || (PlayerStatus{State: Dead}).Missing() {
		t.Error("a dead player is waited for")
	}
}

// change writes the host file again with something changed.
func change(t *testing.T, m *memStore, tables *files.Tables, f func(*engine.Game, *files.FileExtras)) {
	t.Helper()
	u, _, err := files.ReadUniverse(m.files["GOLD.XY"], tables)
	if err != nil {
		t.Fatal(err)
	}
	g, x, err := files.ReadHost(m.files["GOLD.HST"], u, tables)
	if err != nil {
		t.Fatal(err)
	}
	f(g, x)
	m.files["GOLD.HST"] = files.WriteHost(g, &files.FileExtras{Header: x.Header, Password: x.Password}, tables)
}

func TestDeadAndComputers(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_3")
	change(t, m, tables, func(g *engine.Game, x *files.FileExtras) {
		g.Players[0].TurnFlags |= engine.PlayerTurnOut
		g.Players[1].StatusFlags |= engine.PlayerStatusComputer
		g.Players[1].Name = engine.Text32{}
		x.Header.Flags |= files.FlagInUse
	})
	g := open(t, m, tables)
	players, err := g.Status()
	if err != nil || players[0].State != Dead || players[1].State != TurnedIn || !players[1].Computer || players[1].Name != "Player 2" {
		t.Errorf("%+v, %v", players, err)
	}
	if used, err := g.InUse(); !used || err != nil {
		t.Errorf("in use %v, %v", used, err)
	}
	if err := g.SubmitOrders(1, orders(t, g, 1, files.FlagTurnedIn)); message(t, err) != files.MsgDamaged {
		t.Error(err)
	}
	// A computer player whose turn file cannot be read has no orders, and the turn is made.
	m.files["GOLD.M2"] = m.files["GOLD.M2"][:40]
	if err := g.Generate(testTime); err != nil || len(g.Warnings) != 1 || turnOf(t, g) != 4 {
		t.Errorf("%v, warnings %v", err, g.Warnings)
	}
}

// At the start of a game the original believes the year of an orders file (files.md 5, step 7), but it does not
// carry the orders out.
func TestOrdersFromTheFutureInFirstYear(t *testing.T) {
	tables := testTables(t)
	later, m := golden(t, "empty", "year_3"), golden(t, "empty", "year_0")
	file := orders(t, open(t, later, tables), 0, files.FlagTurnedIn)
	g := open(t, m, tables)
	m.files["GOLD.X1"], m.files["GOLD.X2"] = file, orders(t, g, 1, files.FlagTurnedIn)
	if s := states(t, g); s[0] != TurnedIn || s[1] != OtherYear {
		t.Errorf("states %v", s)
	}
	if err := g.SubmitOrders(0, file); message(t, err) != files.MsgOtherTurn {
		t.Error(err)
	}
	if err := g.Generate(testTime); err != nil || len(g.Warnings) != 1 || message(t, g.Warnings[0]) != files.MsgFromTheFuture {
		t.Errorf("%v, warnings %v", err, g.Warnings)
	}
}

func TestHostRejectsForeignOrders(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_1")
	g := open(t, m, tables)
	y, err := g.load()
	if err != nil {
		t.Fatal(err)
	}
	foreign := files.WriteOrders(&files.Orders{Header: files.NewHeader(files.KindOrders, y.Header.GameID+1, 1, 0, 5, y.Header.Flags81>>1&7, files.FlagTurnedIn),
		Log: []files.Order{{Kind: files.OrderPassword, Data: []byte{1, 2, 3, 4}}}}, tables.Seeds)
	if err := g.SubmitOrders(0, foreign); message(t, err) != 29 || m.files["GOLD.X1"] != nil {
		t.Errorf("SubmitOrders: %v", err)
	}
	m.files["GOLD.X1"] = foreign // brought there by hand
	players, err := g.Status()
	if err != nil || players[0].Message != 29 || players[0].State != OtherGame || !players[0].Missing() {
		t.Errorf("%+v, %v", players, err)
	}
	if err := g.Generate(testTime); err != nil || len(g.Warnings) != 1 {
		t.Fatalf("%v, warnings %v", err, g.Warnings)
	}
	if y, err = g.load(); err != nil || y.Players[0].Password == 0x04030201 {
		t.Error("the orders were carried out", err)
	}
}

func TestOrdersAreCarriedOut(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_1")
	g := open(t, m, tables)
	order := files.PasswordOrder{Hash: 97}.Encode()
	if err := g.SubmitOrders(1, orders(t, g, 1, files.FlagTurnedIn, order)); err != nil {
		t.Fatal(err)
	}
	old := m.copy()
	if err := g.Generate(testTime); err != nil || len(g.Warnings) != 0 {
		t.Fatal(err, g.Warnings)
	}
	players, err := g.Status()
	if err != nil || players[1].Password != 97 || players[0].Password == 97 || turnOf(t, g) != 2 {
		t.Errorf("%+v, %v", players, err)
	}
	// The backup has the old year; the orders have moved there.
	for _, name := range []string{"GOLD.HST", "GOLD.M1", "GOLD.M2", "GOLD.X2"} {
		if !bytes.Equal(m.files["backup/"+name], old.files[name]) {
			t.Errorf("backup of %s is another file", name)
		}
	}
	if m.files["GOLD.X2"] != nil || m.files["backup/GOLD.X1"] != nil {
		t.Error("orders files are where they should not be")
	}
	// Who sent no orders gets the new year behind the old one, the other a new file.
	u, _, err := files.ReadUniverse(m.files["GOLD.XY"], tables)
	if err != nil {
		t.Fatal(err)
	}
	for player, want := range []int{3, 1} {
		file, err := g.TurnFile(player)
		if err != nil {
			t.Fatal(err)
		}
		years, _, err := files.ReadTurnYears(file, u, tables)
		if err != nil || len(years) != want {
			t.Errorf("player %d has %d years, %v", player, len(years), err)
		}
	}
	if err := g.Verify(); err != nil {
		t.Error(err)
	}
	if _, err := g.TurnFile(2); message(t, err) != msgCannotOpen {
		t.Error(err)
	}
	// The next turn without orders clears the backup of the old ones.
	if err := g.Generate(testTime); err != nil || m.files["backup/GOLD.X2"] != nil {
		t.Error("the old orders are still in the backup", err)
	}
	g.Backups = 3
	if err := g.Generate(testTime); err != nil || m.files["backup0/GOLD.HST"] == nil {
		t.Error("no backup of year 3 in backup0", err)
	}
	if err := g.Generate(testTime); err != nil || m.files["backup1/GOLD.HST"] == nil {
		t.Error("no backup of year 4 in backup1", err)
	}
	delete(m.files, "backup0/GOLD.HST")
	g.Backups = 1
	if err := g.Generate(testTime); err != nil || m.files["backup0/GOLD.HST"] != nil {
		t.Error("the only backup has a number", err)
	}
}

// badOrder is the first player's order for a fleet that is not there.
var badOrder = files.MergeFleetsOrder{Fleets: []uint16{500, 501}}.Encode()

func TestStrictOrders(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_1")
	g := open(t, m, tables)
	if err := g.SubmitOrders(0, orders(t, g, 0, files.FlagTurnedIn, badOrder, files.PasswordOrder{Hash: 97}.Encode())); err != nil {
		t.Fatal(err)
	}
	before, random := m.copy(), g.Random
	if err := g.Generate(testTime); message(t, err) != files.MsgBadOrders || !sameFiles(before, m) || g.Random != random {
		t.Errorf("the turn should be given up without a change: %v", err)
	}
	g.StrictOrders = true
	if err := g.Generate(testTime); err != nil || len(g.Warnings) != 1 {
		t.Fatalf("%v, warnings %v", err, g.Warnings)
	}
	if players, err := g.Status(); err != nil || players[0].Password != 97 {
		t.Errorf("the good order was dropped too: %+v, %v", players, err)
	}
}

// TestHostCrashSafety stops the making of a turn at each change of the folder, once with a disk that works again
// afterwards and once for good, like a program that ends.
func TestHostCrashSafety(t *testing.T) {
	tables := testTables(t)
	start := golden(t, "ar", "year_3")
	delete(start.files, "GOLD.X1") // this computer player plays here and writes its history too
	whole := start.copy()
	if err := open(t, whole, tables).Generate(testTime); err != nil {
		t.Fatal(err)
	}
	made, after := whole.changes, 0
	for failAt := 1; failAt <= made; failAt++ {
		for _, dead := range []bool{false, true} {
			m := start.copy()
			g := open(t, m, tables)
			m.failAt, m.dead = failAt, dead
			if err := g.Generate(testTime); !errors.Is(err, errDisk) {
				t.Fatalf("change %d: %v", failAt, err)
			}
			_, decided := m.files["GOLD"+commitEnd]
			if !decided {
				for name, data := range start.files {
					if !bytes.Equal(m.files[name], data) {
						t.Fatalf("change %d: %s is not as in the old year", failAt, name)
					}
				}
			}
			m.failAt = 0
			g = open(t, m, tables)
			want := 3
			if decided {
				want = 4
				after++
			}
			if err := g.Verify(); err != nil || turnOf(t, g) != want {
				t.Fatalf("change %d: turn %d, want %d, %v", failAt, turnOf(t, g), want, err)
			}
			if !decided {
				if err := g.Generate(testTime); err != nil {
					t.Fatal(err)
				}
			}
			if !sameFiles(m, whole) {
				t.Fatalf("change %d: the new year is not the one without an error: %v", failAt, slices.Sorted(maps.Keys(m.files)))
			}
		}
	}
	if made < 12 || after == 0 {
		t.Errorf("%d changes, %d of them after the list", made, after)
	}
}

func TestUnreadableFiles(t *testing.T) {
	tables := testTables(t)
	start := golden(t, "ar", "year_3")
	for _, end := range []string{".X1", ".M2", ".H1", ".XY", ".HST"} {
		m := start.copy()
		g := open(t, m, tables)
		m.unread = end
		before := m.copy()
		if err := g.Generate(testTime); !errors.Is(err, errDisk) || !sameFiles(before, m) {
			t.Errorf("Generate without %s: %v", end, err)
		}
		if err := g.Verify(); !errors.Is(err, errDisk) {
			t.Errorf("Verify without %s: %v", end, err)
		}
	}
	m := start.copy()
	g := open(t, m, tables)
	m.unread = "T3.R1"
	if err := g.Verify(); !errors.Is(err, errDisk) {
		t.Error(err)
	}
	m.noList = true
	_, errTurn := g.Turn()
	_, errUse := g.InUse()
	_, errStatus := g.Status()
	_, errFile := g.TurnFile(0)
	_, errOpen := Open(m, "", tables)
	_, errCreate := Create(m, nil, tables, engine.Random{}, testTime)
	for n, err := range []error{errTurn, errUse, errStatus, errFile, errOpen, g.Verify(), g.Generate(testTime), g.SubmitOrders(0, nil)} {
		if !errors.Is(err, errDisk) {
			t.Errorf("call %d: %v", n, err)
		}
	}
	if errCreate == nil {
		t.Error("a game was made")
	}
	people := golden(t, "empty", "year_1")
	g = open(t, people, tables)
	people.files["GOLD.X1"], people.unread = nil, ".X1"
	if _, err := g.Status(); !errors.Is(err, errDisk) {
		t.Error(err)
	}
}

func TestVerify(t *testing.T) {
	tables := testTables(t)
	start := golden(t, "ar", "year_3")
	other := golden(t, "ar", "year_2")
	if err := open(t, start, tables).Verify(); err != nil {
		t.Fatal(err)
	}
	cut := func(m *memStore, name string, n int) { m.files[name] = m.files[name][:len(m.files[name])-n] }
	for _, c := range []struct {
		name, file string
		message    int
		change     func(m *memStore)
	}{
		{"cut universe", "GOLD.XY", files.MsgBadUniverse, func(m *memStore) { cut(m, "GOLD.XY", 9) }},
		{"cut host file", "GOLD.HST", files.MsgDamaged, func(m *memStore) { cut(m, "GOLD.HST", 90) }},
		{"no universe", "GOLD.XY", msgCannotOpen, func(m *memStore) { delete(m.files, "GOLD.XY") }},
		{"no game", "GOLD.HST", files.MsgNotAGame, func(m *memStore) { m.files["GOLD.HST"] = []byte{2, 5 << 2, 1, 2} }},
		{"universe as host", "GOLD.HST", files.MsgNotAGame, func(m *memStore) { m.files["GOLD.HST"] = m.files["GOLD.XY"] }},
		{"cut turn", "GOLD.M2", files.MsgDamaged, func(m *memStore) { cut(m, "GOLD.M2", 90) }},
		{"no turn", "GOLD.M1", msgCannotOpen, func(m *memStore) { delete(m.files, "GOLD.M1") }},
		{"old turn", "GOLD.M1", files.MsgOtherTurn, func(m *memStore) { m.files["GOLD.M1"] = other.files["GOLD.M1"] }},
		{"other's turn", "GOLD.M1", files.MsgDamaged, func(m *memStore) { m.files["GOLD.M1"] = m.files["GOLD.M2"] }},
		{"cut history", "GOLD.H2", files.MsgBadHistory, func(m *memStore) { cut(m, "GOLD.H2", 40) }},
		{"other's history", "GOLD.H1", files.MsgDamaged, func(m *memStore) { m.files["GOLD.H1"] = m.files["GOLD.H2"] }},
		{"cut orders", "GOLD.X1", files.MsgDamaged, func(m *memStore) { cut(m, "GOLD.X1", 5) }},
		{"old orders", "GOLD.X1", files.MsgOtherTurn, func(m *memStore) { m.files["GOLD.X1"] = other.files["GOLD.X1"] }},
		{"race", "T3.R1", files.NoMessage, func(m *memStore) { m.files["T3.R1"] = []byte{2, 5 << 2, 1, 2} }},
	} {
		m := start.copy()
		c.change(m)
		g, err := Open(m, "", tables)
		if err == nil {
			err = g.Verify()
		}
		var e *Error
		if !errors.As(err, &e) || e.File != c.file || e.Message != c.message || !strings.HasPrefix(e.Error(), c.file+": "+messageText(c.message)) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestMessageTexts(t *testing.T) {
	seen := map[string]int{}
	for _, m := range []int{files.MsgBadUniverse, files.MsgBadOrders, files.MsgDamaged, msgCannotOpen, files.MsgNotAGame, files.MsgOtherTurn, files.MsgOtherGame,
		files.MsgFromTheFuture, files.MsgNewerVersion, files.MsgOlderVersion} {
		if old, twice := seen[messageText(m)]; twice {
			t.Errorf("the messages %d and %d are the same", old, m)
		}
		seen[messageText(m)] = m
	}
}

func TestOpen(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_1")
	for _, name := range []string{"GOLD.XY", "GOLD.HST", "GOLD.M1", "GOLD.M2"} {
		m.files["Second"+strings.ToLower(filepath.Ext(name))] = m.files[name]
	}
	if _, err := Open(m, "", tables); !errors.Is(err, ErrSeveral) {
		t.Error(err)
	}
	g, err := Open(m, "second", tables)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.SubmitOrders(0, orders(t, g, 0, 0)); err != nil || m.files["Second.x1"] == nil {
		t.Error("the new file has another name", err)
	}
	if _, err := Open(&memStore{}, "", tables); message(t, err) != msgCannotOpen || !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	// A list that cannot be read or carried out.
	m = golden(t, "empty", "year_1")
	m.files["GOLD"+commitEnd] = []byte("-GOLD.M1\n")
	m.unread = commitEnd
	if _, err := Open(m, "", tables); !errors.Is(err, errDisk) {
		t.Error(err)
	}
}

func definition(t *testing.T) (*memStore, []byte) {
	t.Helper()
	m := golden(t, "empty", "year_0")
	maps.DeleteFunc(m.files, func(name string, _ []byte) bool { return strings.HasPrefix(name, "GOLD") })
	text, err := os.ReadFile(filepath.Join(os.Getenv("STARS_DECOMP"), "tests", "golden_defs", "empty.def"))
	if err != nil {
		t.Fatal(err)
	}
	return m, text
}

func TestCreate(t *testing.T) {
	tables := testTables(t)
	m, text := definition(t)
	m.files["t9.r1"] = m.files["T9.R1"] // the names of the race files are written in other letters
	delete(m.files, "T9.R1")
	g, err := Create(m, bytes.Replace(text, []byte("GOLD.xy"), []byte(`c:\games\GOLD.xy`), 1), tables, engine.Random{A: 1, B: 2}, testTime)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Verify(); err != nil || turnOf(t, g) != 0 {
		t.Error(err)
	}
	y, err := g.load()
	if err != nil || y.Header.GameID != uint32(testTime.UnixMilli()) || m.files["GOLD.xy"] == nil {
		t.Errorf("%v, files %v", err, slices.Sorted(maps.Keys(m.files)))
	}
	if g.Random == (engine.Random{A: 1, B: 2}) {
		t.Error("the random generator has not moved")
	}
	before := m.copy()
	if _, err := Create(m, text, tables, engine.Random{}, testTime); !errors.Is(err, ErrExists) || !sameFiles(before, m) {
		t.Error(err)
	}
	if err := g.Generate(testTime); err != nil || turnOf(t, g) != 1 {
		t.Error(err)
	}

	m, text = definition(t)
	m.failAt = 2
	if _, err := Create(m, text, tables, engine.Random{}, testTime); !errors.Is(err, errDisk) || len(m.files) != 10 {
		t.Error(err, len(m.files))
	}
	delete(m.files, "T6.R1")
	if _, err := Create(m, text, tables, engine.Random{}, testTime); err == nil || len(m.files) != 9 {
		t.Error("a game without a race", err)
	}
}

func TestCreateErrors(t *testing.T) {
	tables := testTables(t)
	m, text := definition(t)
	m.noList = true
	if _, err := Create(m, text, tables, engine.Random{}, testTime); err == nil {
		t.Error("a game in a folder that cannot be read")
	}
	// The list is read for each of the two races and then for the files of the game.
	m.noList, m.lists = false, 2
	if _, err := Create(m, text, tables, engine.Random{}, testTime); !errors.Is(err, errDisk) {
		t.Error(err)
	}
}

func TestDirStore(t *testing.T) {
	dir := t.TempDir()
	d, err := OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, data := range []string{"old and long", "new"} {
		if err := d.Write("backup1/A.hst", []byte(data)); err != nil {
			t.Fatal(err)
		}
		if got, err := d.Read("backup1/A.hst"); err != nil || string(got) != data {
			t.Errorf("%q, %v", got, err)
		}
	}
	if err := d.Write("A.xy", nil); err != nil {
		t.Fatal(err)
	}
	if err := d.Rename("A.xy", "B.xy"); err != nil {
		t.Fatal(err)
	}
	if names, err := d.List(); err != nil || !slices.Equal(names, []string{"B.xy"}) {
		t.Errorf("%v, %v", names, err)
	}
	if err := d.Remove("B.xy"); err != nil {
		t.Error(err)
	}
	if err := d.Remove("B.xy"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if _, err := d.Read("B.xy"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	// Not out of the folder, and not over a folder.
	for _, name := range []string{"../out", "../out/file", "backup1"} {
		if err := d.Write(name, []byte("x")); err == nil {
			t.Errorf("%s was written", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "..", "out")); err == nil {
		t.Error("a file outside of the folder")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*"+partEnd)); len(left) != 0 {
		t.Errorf("left: %v", left)
	}
	if err := os.Mkdir(filepath.Join(dir, "C.hst"+partEnd), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := d.Write("C.hst", []byte("x")); err == nil {
		t.Error("written although the new file cannot be made")
	}
	// The player may rename the folder of a game that is open, also on Windows.
	if err := errors.Join(os.Rename(dir, dir+"-new"), os.Rename(dir+"-new", dir)); err != nil {
		t.Error(err)
	}
	d.Close()
	if _, err := d.List(); err == nil {
		t.Error("a closed folder has a list")
	}
	if _, err := OpenDir(filepath.Join(dir, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
}

func TestOrdersTooLarge(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_1")
	m.files["GOLD.X2"] = make([]byte, MaxOrdersFile+1)
	g := open(t, m, tables)
	if err := g.Generate(testTime); err != nil || len(g.Warnings) != 1 || message(t, g.Warnings[0]) != files.MsgBadOrders {
		t.Errorf("%v, warnings %v", err, g.Warnings)
	}
}

func TestTutorialOrders(t *testing.T) {
	tables := testTables(t)
	start := golden(t, "turn_1")
	g := open(t, start.copy(), tables)
	y, err := g.load()
	if err != nil || !y.tutorial() {
		t.Fatal("not the game of the tutorial", err)
	}
	if o, err := g.ordersOf(y, 0, nil); err != nil || o == nil || o.Header.Turn != y.Header.Turn {
		t.Errorf("orders %v, %v", o, err)
	}
	if o, err := g.ordersOf(y, 1, nil); err != nil || o != nil {
		t.Errorf("orders of the other player %v, %v", o, err)
	}
	// The generator starts anew for each turn while the program shows the tutorial.
	var made []*memStore
	for _, a := range []int32{5, 6} {
		m := start.copy()
		g := open(t, m, tables)
		m.files["GOLD.X2"] = orders(t, g, 1, files.FlagTurnedIn) // so the computer player does not play
		g.TutorialRuns, g.Random.A = true, a
		if err := g.Generate(testTime); err != nil {
			t.Fatal(err)
		}
		made = append(made, m)
	}
	if !bytes.Equal(made[0].files["GOLD.HST"], made[1].files["GOLD.HST"]) {
		t.Error("two turns from two generators")
	}
}

// A game takes the place of an older one completely, or not at all.
func TestReplace(t *testing.T) {
	tables := testTables(t)
	m, text := definition(t)
	random := engine.Random{A: 1, B: 2}
	if _, err := Create(m, text, tables, random, testTime); err != nil {
		t.Fatal(err)
	}
	want := m.copy()
	other := []byte("old")
	for name := range want.files {
		if strings.HasPrefix(name, "GOLD.") {
			m.files[name] = other
		}
	}
	for _, name := range []string{"GOLD.X1", "GOLD.h2", "gold.m16", "GOLDEN.m1"} {
		m.files[name] = other
	}
	start := m.copy()
	replace := func(m *memStore) error {
		readRace := func(name string) ([]byte, error) { return readAnyCase(m, lastPart(name)) }
		random := random
		s, races, _, err := newgame.ParseDefinition(text, readRace, tables.Data, &random)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Replace(m, s, races, tables, random, testTime)
		return err
	}
	want.files["GOLDEN.m1"] = other
	if err := replace(m); err != nil || !sameFiles(want, m) {
		t.Errorf("%v, files %v", err, slices.Sorted(maps.Keys(m.files)))
	}
	for failAt := 1; ; failAt++ {
		m := start.copy()
		m.failAt = failAt
		err := replace(m)
		if err == nil {
			if failAt < 5 {
				t.Error("nothing has failed")
			}
			break
		}
		m.failAt, m.dead = 0, false
		if _, err := listFinished(m); err != nil {
			t.Fatal(err)
		}
		maps.DeleteFunc(m.files, func(name string, _ []byte) bool { return strings.HasSuffix(name, newEnd) })
		if !sameFiles(start, m) && !sameFiles(want, m) {
			t.Errorf("after trouble %d: files %v", failAt, slices.Sorted(maps.Keys(m.files)))
		}
	}
}
