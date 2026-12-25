package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
)

// need finds the original program and the decomp, or skips the test.
func need(t *testing.T) (exe, decomp string) {
	t.Helper()
	exe, decomp = os.Getenv("STARS_EXE"), os.Getenv("STARS_DECOMP")
	if exe == "" || decomp == "" {
		t.Skip("STARS_EXE or STARS_DECOMP is not set")
	}
	return exe, decomp
}

func tables(t *testing.T) *files.Tables {
	t.Helper()
	exe, _ := need(t)
	tables, err := (&program{exe: exe}).tables()
	if err != nil {
		t.Fatal(err)
	}
	return tables
}

func golden(t *testing.T, folder ...string) string {
	t.Helper()
	_, decomp := need(t)
	dir := filepath.Join(append([]string{decomp, "tests", "golden"}, folder...)...)
	if _, err := os.Stat(dir); err != nil {
		t.Skip("no golden games: run make golden-games in the decomp")
	}
	return dir
}

func copyOf(t *testing.T, folder string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(folder)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// content reads all files under a folder.
func content(t *testing.T, folder string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		all[strings.TrimPrefix(path, folder)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func run(t *testing.T, random *engine.Random, args ...string) (status int, out string) {
	t.Helper()
	exe, _ := need(t)
	var b bytes.Buffer
	p := program{out: &b, now: time.UnixMilli(1_000_000_000_123), exe: exe, random: random}
	status = p.run(args)
	return status, b.String()
}

// states are the generator before the computer players and before the turn of each year of a golden game.
type states struct{ computers, turn engine.Random }

func readStates(t *testing.T, game string) (all []states) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(game, "state.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	for n, line := range strings.Split(strings.TrimSpace(string(b)), "\n")[1:] {
		var year int
		var draws, before int64
		var s states
		if _, err := fmt.Sscan(line, &year, &draws, &s.turn.A, &s.turn.B, &before, &s.computers.A, &s.computers.B); err != nil && n == 0 {
			t.Fatal(err)
		}
		all = append(all, s)
	}
	return all
}

// withoutRemains takes out what the original leaves in waypoints by chance, see GOLDEN_GAMES.md.
func withoutRemains(b files.Block) files.Block {
	const withOrders, short, shortSize, unused = 19, 20, 8, engine.WaypointKeepsPlace | 0xc000
	if b.Type != withOrders && b.Type != short || len(b.Data) < shortSize {
		return b
	}
	b.Data = slices.Clone(b.Data)
	w := engine.Waypoint{Flags: binary.LittleEndian.Uint16(b.Data[6:])}
	if w.TargetKind() == engine.WaypointPlanet {
		binary.LittleEndian.PutUint16(b.Data[6:], w.Flags&^unused)
	}
	switch w.Task() {
	case engine.TaskTransport, engine.TaskLayMines, engine.TaskPatrol, engine.TaskTransfer:
	default:
		b.Type, b.Data = short, b.Data[:shortSize]
	}
	return b
}

// compare tells the first record in which two files differ. The salts in the headers come from the clock too.
func compare(t *testing.T, want, have string, tables *files.Tables) {
	t.Helper()
	read := func(path string) ([]files.Block, files.Header) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		blocks, h, err := files.ReadAll(data, tables.Seeds)
		if err != nil {
			t.Fatal(path, err)
		}
		h.PlayerSalt = uint16(h.Player()) & 31
		return blocks, h
	}
	a, ha := read(want)
	b, hb := read(have)
	if ha != hb || len(a) != len(b) {
		t.Errorf("%s: header %+v with %d blocks, want %+v with %d", filepath.Base(have), hb, len(b), ha, len(a))
		return
	}
	for n := range a {
		x, y := withoutRemains(a[n]), withoutRemains(b[n])
		if x.Type != y.Type || x.Type != 8 && !bytes.Equal(x.Data, y.Data) {
			t.Errorf("%s: block %d is type %d % x, want type %d % x", filepath.Base(have), n, y.Type, y.Data, x.Type, x.Data)
			return
		}
	}
}

func compareYear(t *testing.T, want, have string, tables *files.Tables) {
	t.Helper()
	names, _ := filepath.Glob(filepath.Join(want, "GOLD.*"))
	if content(t, want)["/GOLD.XY"] != content(t, have)["/GOLD.XY"] {
		t.Error("the universe file has changed")
	}
	if len(names) < 3 {
		t.Fatalf("files %v", names)
	}
	for _, name := range names { // the orders and histories there are those of the next year's computer players
		if name = filepath.Base(name); name == "GOLD.HST" || name[5] == 'M' {
			compare(t, filepath.Join(want, name), filepath.Join(have, name), tables)
		}
	}
}

// TestHostTurnEqualsGolden makes turns of all golden games: from a folder with the files of year N, with the orders
// that the computer players of the original gave, to those of year N + 1.
func TestHostTurnEqualsGolden(t *testing.T) {
	tables := tables(t)
	games, _ := filepath.Glob(filepath.Join(golden(t), "*", "state.tsv"))
	if len(games) == 0 {
		t.Skip("no golden games: run make golden-games in the decomp")
	}
	for _, path := range games {
		game := filepath.Dir(path)
		t.Run(filepath.Base(game), func(t *testing.T) {
			t.Parallel()
			all := readStates(t, game)
			if len(all) < 3 {
				t.Skip("the game has no turns")
			}
			for _, year := range []int{0, 1, len(all) / 2, len(all) - 2} {
				dir := copyOf(t, filepath.Join(game, "year_"+strconv.Itoa(year)))
				if status, out := run(t, &all[year].turn, "turn", dir, "-force"); status != done {
					t.Fatalf("year %d: status %d, %s", year, status, out)
				}
				compareYear(t, filepath.Join(game, "year_"+strconv.Itoa(year+1)), dir, tables)
				if left, _ := filepath.Glob(filepath.Join(dir, "GOLD.X[0-9]*")); len(left) != 0 {
					t.Errorf("year %d: left: %v", year, left)
				}
				if status, out := run(t, nil, "verify", dir); status != done {
					t.Errorf("year %d: verify: %d, %s", year, status, out)
				}
			}
		})
	}
}

func orders(t *testing.T, folder string, player int, tables *files.Tables) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(folder, "GOLD.HST"))
	if err != nil {
		t.Fatal(err)
	}
	h, message, ok := files.CheckFile(b, tables.Seeds, files.Want{Kind: files.KindHost, Player: files.Nobody})
	if !ok {
		t.Fatal(message)
	}
	x := files.WriteOrders(&files.Orders{Header: files.NewHeader(files.KindOrders, h.GameID, h.Turn, player, 5, h.Tag(), files.FlagTurnedIn)}, tables.Seeds)
	if err := os.WriteFile(filepath.Join(folder, "GOLD.X"+strconv.Itoa(player+1)), x, 0o666); err != nil {
		t.Fatal(err)
	}
}

func TestHostRefusesMissingOrders(t *testing.T) {
	tables := tables(t)
	dir := copyOf(t, golden(t, "empty", "year_3"))
	orders(t, dir, 0, tables)
	before := content(t, dir)
	status, out := run(t, nil, "turn", dir)
	if status != refused || !strings.Contains(out, "player 2 \"Rush'n\": no orders") || strings.Contains(out, "player 1") {
		t.Errorf("status %d, %s", status, out)
	}
	if !maps.Equal(before, content(t, dir)) {
		t.Error("the folder has changed")
	}
	if status, out := run(t, nil, "status", dir); status != done || !strings.HasPrefix(out, "year 2403\nplayer 1 \"Humanoid\": turned in\nplayer 2") {
		t.Errorf("status %d, %s", status, out)
	}
	orders(t, dir, 1, tables)
	if status, out := run(t, nil, "turn", dir); status != done || !strings.HasPrefix(out, "year 2404\n") {
		t.Errorf("with all orders: status %d, %s", status, out)
	}
	if status, _ := run(t, nil, "turn", dir); status != refused {
		t.Errorf("without new orders: status %d", status)
	}
	if status, out := run(t, nil, "turn", "-force", dir); status != done || !strings.HasPrefix(out, "year 2405\n") {
		t.Errorf("-force: status %d, %s", status, out)
	}
}

func TestHostFileInUse(t *testing.T) {
	tables := tables(t)
	dir := copyOf(t, golden(t, "empty", "year_3"))
	orders(t, dir, 0, tables)
	orders(t, dir, 1, tables)
	path := filepath.Join(dir, "GOLD.HST")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[17] |= files.FlagInUse >> 8 // the header is not ciphered
	if err := os.WriteFile(path, b, 0o666); err != nil {
		t.Fatal(err)
	}
	if status, out := run(t, nil, "turn", dir); status != refused || !strings.Contains(out, "has the game open") {
		t.Errorf("status %d, %s", status, out)
	}
	if status, out := run(t, nil, "turn", dir, "-force"); status != done {
		t.Errorf("status %d, %s", status, out)
	}
	if b, err := os.ReadFile(path); err != nil || b[17]&(files.FlagInUse>>8) != 0 {
		t.Error("the mark is still there", err)
	}
}

func TestStrictFlag(t *testing.T) {
	tables := tables(t)
	dir := copyOf(t, golden(t, "empty", "year_3"))
	store, err := host.OpenDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	orders(t, dir, 0, tables)
	b, _ := store.Read("GOLD.X1")
	o, _, err := files.ReadOrders(b, files.Want{GameID: binary.LittleEndian.Uint32(b[6:]), Turn: 3, FromProgram: true}, tables)
	if o == nil {
		t.Fatal(err)
	}
	o.Log = []files.Order{files.RepeatOrder{Fleet: 500}.Encode()}
	if err := store.Write("GOLD.X1", files.WriteOrders(o, tables.Seeds)); err != nil {
		t.Fatal(err)
	}
	if status, out := run(t, nil, "turn", dir, "-force"); status != badFile || !strings.Contains(out, "cannot be carried out") {
		t.Errorf("status %d, %s", status, out)
	}
	if status, out := run(t, nil, "turn", dir, "-force", "-strict"); status != done || !strings.Contains(out, "warning: ") {
		t.Errorf("status %d, %s", status, out)
	}
}

func TestNewGame(t *testing.T) {
	tables := tables(t)
	_, decomp := need(t)
	year := golden(t, "empty", "year_0")
	dir := t.TempDir()
	races, _ := filepath.Glob(filepath.Join(year, "*.R1"))
	for _, from := range append(races, filepath.Join(decomp, "tests", "golden_defs", "empty.def")) {
		b, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(from)), b, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	def := filepath.Join(dir, "empty.def")
	if status, out := run(t, nil, "new", def); status != done || !strings.HasPrefix(out, "year 2400\n") {
		t.Fatalf("status %d, %s", status, out)
	}
	// The number of the game comes from the clock; apart from the headers the turn files are those of the original.
	for _, name := range []string{"GOLD.m1", "GOLD.m2"} {
		have, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := os.ReadFile(filepath.Join(year, strings.ToUpper(name)))
		a, _, errA := files.ReadAll(want, tables.Seeds)
		b, _, errB := files.ReadAll(have, tables.Seeds)
		if errA != nil || errB != nil || !slices.EqualFunc(a, b, func(a, b files.Block) bool { return a.Type == b.Type && (a.Type == 8 || bytes.Equal(a.Data, b.Data)) }) {
			t.Errorf("%s has other records: %v, %v", name, errA, errB)
		}
	}
	before := content(t, dir)
	if status, _ := run(t, nil, "new", def); status != refused || !maps.Equal(before, content(t, dir)) {
		t.Errorf("a second game over the first: status %d", status)
	}
}

func TestExitStatus(t *testing.T) {
	need(t)
	dir := copyOf(t, golden(t, "empty", "year_3"))
	notes := filepath.Join(dir, "notes.txt")
	bad, two := copyOf(t, dir), copyOf(t, dir)
	for path, data := range map[string]string{notes: "not a definition", filepath.Join(bad, "GOLD.M2"): "nothing", filepath.Join(two, "Other.hst"): "x"} {
		if err := os.WriteFile(path, []byte(data), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		status int
		says   string
		args   []string
	}{
		{badFile, "usage:", nil},
		{badFile, "usage:", []string{"turn"}},
		{badFile, "usage:", []string{"play", dir}},
		{badFile, "usage:", []string{"status", dir, dir}},
		{badFile, "not defined: -x", []string{"status", dir, "-x"}},
		{done, "usage:", []string{"-h"}},
		{done, "all files are good", []string{"verify", dir}},
		{badFile, "GOLD.M2", []string{"verify", bad}},
		{badFile, "error:", []string{"status", filepath.Join(dir, "none")}},
		{badFile, "*.hst", []string{"status", t.TempDir()}},
		{refused, "more than one game", []string{"status", two}},
		{badFile, "error:", []string{"new", filepath.Join(dir, "none.def")}},
		{badFile, "line 1", []string{"new", notes}},
		{badFile, "error:", []string{"status", dir, "-exe", filepath.Join(dir, "none.exe")}},
		{badFile, "error:", []string{"status", dir, "-exe", notes}},
		{badFile, "STARS_EXE", []string{"status", dir, "-exe", ""}},
	} {
		if status, out := run(t, nil, c.args...); status != c.status || !strings.Contains(out, c.says) {
			t.Errorf("%v: status %d, %s", c.args, status, out)
		}
	}
}

// The files go away while the program looks at the game.
func TestFilesDisappear(t *testing.T) {
	tables := tables(t)
	dir := copyOf(t, golden(t, "empty", "year_3"))
	p := program{out: new(bytes.Buffer)}
	err := open(dir, tables, func(g *host.Game) error {
		if err := os.Remove(filepath.Join(dir, "GOLD.HST")); err != nil {
			return err
		}
		if p.show(g) == nil || p.ready(g) == nil {
			t.Error("no error without the host file")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestComputerPlayersEqualGolden plays the golden games from their first year on without the orders of the original:
// the computer players have to give the same.
func TestComputerPlayersEqualGolden(t *testing.T) {
	tables := tables(t)
	_, decomp := need(t)
	list, err := os.ReadFile(filepath.Join(decomp, "tests", "golden_defs", "games.txt")) // name, years, 1 when the computer players play
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(list)) {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] == "#" || f[2] != "1" {
			continue
		}
		game := golden(t, f[0])
		t.Run(filepath.Base(game), func(t *testing.T) {
			t.Parallel()
			all := readStates(t, game)
			dir := copyOf(t, filepath.Join(game, "year_0"))
			old, _ := filepath.Glob(filepath.Join(dir, "GOLD.[XH][0-9]*"))
			for _, name := range old {
				os.Remove(name)
			}
			err := open(dir, tables, func(g *host.Game) error {
				g.Random = all[0].computers
				for year := range min(len(all)-1, 10) {
					if err := g.Generate(time.UnixMilli(1)); err != nil || len(g.Warnings) != 0 {
						return fmt.Errorf("year %d: %w, warnings %v", year, err, g.Warnings)
					}
					compareYear(t, filepath.Join(game, "year_"+strconv.Itoa(year+1)), dir, tables)
					if t.Failed() {
						return fmt.Errorf("year %d", year)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestOriginalReadsPortFiles lets the original open turn files of the port and compares what it then knows with
// what it knows from its own files of that year.
func TestOriginalReadsPortFiles(t *testing.T) {
	_, decomp := need(t)
	open := filepath.Join(decomp, "build", "open_turn")
	if _, err := os.Stat(open); err != nil {
		t.Skip("build/open_turn is missing in the decomp: build tests/scripts/open_turn.c")
	}
	open, err := filepath.Abs(open)
	if err != nil {
		t.Fatal(err)
	}
	read := func(folder string, player int) (string, error) {
		out := filepath.Join(t.TempDir(), "out.txt")
		cmd := exec.Command(open, folder, strconv.Itoa(player), out)
		cmd.Dir = decomp
		if text, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("%w: %s", err, text)
		}
		b, err := os.ReadFile(out)
		return string(b), err
	}
	for _, c := range []struct {
		game          string
		year, players int
	}{{"empty", 3, 2}, {"ar", 20, 2}, {"ai_all", 40, 6}} {
		game := golden(t, c.game)
		dir := copyOf(t, filepath.Join(game, "year_"+strconv.Itoa(c.year)))
		next := filepath.Join(game, "year_"+strconv.Itoa(c.year+1))
		if status, out := run(t, &readStates(t, game)[c.year].turn, "turn", dir, "-force"); status != done {
			t.Fatal(out)
		}
		for player := 1; player <= c.players; player++ {
			// Without the histories: those of the golden game were already written by its computer players of the new year.
			want, err := read(withoutHistory(t, next, player), player)
			if err != nil {
				t.Fatal(err)
			}
			have, err := read(withoutHistory(t, dir, player), player)
			if err != nil {
				t.Errorf("%s, player %d: %v", c.game, player, err)
			} else if have != want || !strings.Contains(have, "\nplanet ") {
				t.Errorf("%s, player %d: the original knows something else:\n%.300s\nwant\n%.300s", c.game, player, have, want)
			}
		}
		if err := os.Truncate(filepath.Join(dir, "GOLD.M1"), 200); err != nil {
			t.Fatal(err)
		}
		if _, err := read(dir, 1); err == nil {
			t.Error("the original opens a damaged file")
		}
	}
}

func withoutHistory(t *testing.T, folder string, player int) string {
	t.Helper()
	dir := copyOf(t, folder)
	if err := os.Remove(filepath.Join(dir, "GOLD.H"+strconv.Itoa(player))); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return dir
}

// TestFolderThatCannotBeOpened: the definition can be read, but the folder of the new game cannot be listed.
func TestFolderThatCannotBeOpened(t *testing.T) {
	need(t)
	folder := t.TempDir()
	file := filepath.Join(folder, "game.def")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o700) })
	if f, err := os.Open(folder); err == nil {
		f.Close()
		t.Skip("this system or user opens every folder")
	}
	if status, out := run(t, nil, "new", file); status != badFile || !strings.Contains(out, "error:") {
		t.Errorf("status %d, %s", status, out)
	}
}

func TestVersion(t *testing.T) {
	var b bytes.Buffer
	p := program{out: &b}
	if status := p.run([]string{"-version"}); status != done || b.String() != "starshost "+stars.Version()+"\n" {
		t.Errorf("exit status %d, %q", status, b.String())
	}
}
