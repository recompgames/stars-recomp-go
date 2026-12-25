package files

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

func gameTables(t testing.TB) *Tables {
	path := os.Getenv("STARS_EXE")
	if path == "" {
		t.Skip("STARS_EXE is not set")
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	d, err := gamedata.Load(exe)
	if err != nil {
		t.Fatal(err)
	}
	return NewTables(d)
}

func goldenRoot(t testing.TB) string {
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	return filepath.Join(root, "tests", "golden")
}

var fileKind = regexp.MustCompile(`(?i)\.(xy|hst|m|x|h|r)(\d*)$`)

// goldenFiles calls do for every file of the golden games, with the universe of its folder.
func goldenFiles(t *testing.T, tables *Tables, do func(name, kind string, data []byte, universe *engine.Game)) {
	t.Helper()
	root := goldenRoot(t)
	universes := map[string]*engine.Game{}
	count := 0
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		m := fileKind.FindStringSubmatch(path)
		if err != nil || e.IsDir() || m == nil {
			return err
		}
		name, _ := filepath.Rel(root, path)
		dir := filepath.Dir(path)
		if universes[dir] == nil {
			found, _ := filepath.Glob(filepath.Join(dir, "*.[xX][yY]"))
			for up := dir; len(found) == 0 && up != root; {
				up = filepath.Dir(up)
				found, _ = filepath.Glob(filepath.Join(up, "*.[xX][yY]"))
				if len(found) == 0 {
					found, _ = filepath.Glob(filepath.Join(up, "year_0", "*.[xX][yY]"))
				}
			}
			if len(found) == 0 {
				t.Errorf("%s: no universe file", name)
				return nil
			}
			data, err := os.ReadFile(found[0])
			if err != nil {
				return err
			}
			if universes[dir], _, err = ReadUniverse(data, tables); err != nil {
				t.Errorf("%s: %v", found[0][len(root):], err)
				return filepath.SkipDir
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		count++
		do(name, string(bytes.ToLower([]byte(m[1]))), data, universes[dir])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 8 {
		t.Fatalf("only %d golden files", count)
	}
	t.Logf("%d files", count)
}

// again reads a file and writes it.
func again(kind string, data []byte, universe *engine.Game, tables *Tables) ([]byte, error) {
	switch kind {
	case "xy":
		g, x, err := ReadUniverse(data, tables)
		if err != nil {
			return nil, err
		}
		return WriteUniverse(g, x, tables), nil
	case "hst":
		g, x, err := ReadHost(data, universe, tables)
		if err != nil {
			return nil, err
		}
		return WriteHost(g, x, tables), nil
	case "m":
		games, extras, err := ReadTurnYears(data, universe, tables)
		if err != nil {
			return nil, err
		}
		var out []byte
		for n := range games {
			out = append(out, WriteTurn(games[n], extras[n], tables)...)
		}
		return out, nil
	case "h":
		r, err := NewReader(data, tables.Seeds)
		if err != nil {
			return nil, err
		}
		if _, err := r.Next(); err != nil {
			return nil, err
		}
		g, x, err := ReadHistory(data, universe, r.Header().Player(), tables)
		if err != nil {
			return nil, err
		}
		return WriteHistory(g, x, tables), nil
	}
	return nil, nil
}

func TestGoldenRoundTrip(t *testing.T) {
	tables, failed := gameTables(t), 0
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		if kind == "x" || kind == "r" || failed > 5 {
			return
		}
		got, err := again(kind, data, universe, tables)
		if err != nil {
			failed++
			t.Errorf("%s: %v", name, err)
			return
		}
		if bytes.Equal(got, data) {
			return
		}
		failed++
		if kind == "xy" {
			t.Errorf("%s differs", name)
			return
		}
		want, _, _ := ReadAll(data, tables.Seeds)
		have, _, err := ReadAll(got, tables.Seeds)
		for n := range want {
			if n >= len(have) || want[n].Type != have[n].Type || !bytes.Equal(want[n].Data, have[n].Data) {
				t.Errorf("%s: block %d of %d, type %d: % x", name, n, len(want), want[n].Type, want[n].Data)
				if n < len(have) {
					t.Errorf("written: type %d: % x (%v)", have[n].Type, have[n].Data, err)
				}
				return
			}
		}
		t.Errorf("%s: %d bytes, written %d", name, len(data), len(got))
	})
}

func TestGoldenFullyRead(t *testing.T) {
	// The readers refuse a block with bytes left over, so reading is the test.
	tables := gameTables(t)
	blocks := map[uint8]int{}
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		if kind == "xy" || kind == "x" || kind == "r" {
			return
		}
		if _, err := again(kind, data, universe, tables); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		all, h, err := ReadAll(data, tables.Seeds)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for _, b := range all {
			blocks[b.Type]++
		}
		for folder, turn := range map[string]uint16{"turn_1": 1, "turn_2": 2} {
			if name == filepath.Join(folder, "GOLD.HST") && h.Turn != turn {
				t.Errorf("%s has turn %d", name, h.Turn)
			}
		}
	})
	t.Logf("blocks by type: %v", blocks)
}

func TestGoldenPlayersView(t *testing.T) {
	// A turn file on top of the history file of the same folder, as a player's program loads them.
	tables := gameTables(t)
	root := goldenRoot(t)
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		if kind != "m" {
			return
		}
		history, _ := os.ReadFile(filepath.Join(root, regexp.MustCompile(`\.M(\d+)$`).ReplaceAllString(name, ".H$1")))
		g, x, err := ReadTurn(data, universe, history, tables)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		alone, _, err := ReadTurn(data, universe, nil, tables)
		if err != nil || len(alone.Fleets) != len(g.Fleets) || len(alone.Planets) > len(g.Planets) {
			t.Errorf("%s without history: %v", name, err)
		}
		for n := range g.Planets {
			if n > 0 && g.Planets[n-1].ID >= g.Planets[n].ID {
				t.Errorf("%s: planets not sorted", name)
			}
		}
		// What the player then remembers has to be readable again.
		x.Header.Flags = x.Header.Flags&^0xff | uint16(KindHistory)
		if _, _, err := ReadHistory(WriteHistory(g, x, tables), universe, x.Header.Player(), tables); err != nil {
			t.Errorf("%s: history: %v", name, err)
		}
	})
}

func TestGoldenOrders(t *testing.T) {
	tables, failed, files := gameTables(t), 0, 0
	kinds := map[uint8]int{}
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		if kind != "x" || failed > 5 {
			return
		}
		files++
		all, h, err := ReadAll(data, tables.Seeds)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		o, message, err := ReadOrders(data, Want{Player: h.Player(), GameID: h.GameID, Turn: h.Turn, Tag: h.Tag()}, tables)
		if err != nil || o == nil {
			failed++
			t.Errorf("%s: %d, %v", name, message, err)
			return
		}
		for _, order := range o.Log {
			kinds[order.Kind]++
			cmd, err := order.Decode(tables)
			if err != nil {
				t.Fatal(err)
			}
			got := cmd.Encode()
			if order.Kind == OrderDesign {
				order.Data = append([]byte{}, order.Data...)
				order.Data[1] &= 31 // bits that the original leaves there by chance
			}
			if got.Kind != order.Kind || !bytes.Equal(got.Data, order.Data) {
				failed++
				t.Errorf("%s: order %d % x, encoded %d % x", name, order.Kind, order.Data, got.Kind, got.Data)
			}
		}
		again, _, _ := ReadAll(WriteOrders(o, tables.Seeds), tables.Seeds)
		clear(all[0].Data[2:])
		if len(again) != len(all) {
			t.Fatalf("%s: %d blocks, written %d", name, len(all), len(again))
		}
		for n := range all {
			if again[n].Type != all[n].Type || !bytes.Equal(again[n].Data, all[n].Data) {
				t.Errorf("%s: block %d differs", name, n)
			}
		}
	})
	t.Logf("%d orders files, orders by kind: %v", files, kinds)
}

func TestGoldenRaceFiles(t *testing.T) {
	tables, files := gameTables(t), 0
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		if kind != "r" {
			return
		}
		files++
		race, message, err := ReadRace(data, tables.Seeds)
		r, _ := NewReader(data, tables.Seeds)
		if _, bad := r.Next(); err != nil || bad != nil {
			t.Errorf("%s: %d, %v", name, message, err)
		} else if !bytes.Equal(WriteRace(r.Header(), race, tables.Seeds), data) {
			t.Errorf("%s differs", name)
		}
	})
	t.Logf("%d race files", files)
}

func TestGoldenValues(t *testing.T) {
	tables := gameTables(t)
	want := map[string][2]uint32{filepath.Join("turn_1", "GOLD.HST"): {1083, 1150}, filepath.Join("turn_2", "GOLD.HST"): {1234, 1322}}
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		colonists, ok := want[name]
		if !ok {
			return
		}
		delete(want, name)
		g, _, err := ReadHost(data, universe, tables)
		if err != nil {
			t.Fatal(err)
		}
		for n, id := range []int{10, 13} {
			if got := g.Planets[id].SurfaceCargo[engine.CargoColonists]; got != colonists[n] {
				t.Errorf("%s: planet %d has %d, want %d", name, id, got, colonists[n])
			}
		}
	})
	if len(want) != 0 {
		t.Errorf("not found: %v", want)
	}
}
