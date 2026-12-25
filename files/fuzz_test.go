package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// FuzzReadHost gives the readers of all game files damaged files: as they are,
// and as blocks in the clear that are put in a file with a good header. With
// STARS_DECOMP and STARS_EXE set it begins with the blocks of real files, and
// uses their tables and universes. The low 2 bits of which are the kind of file,
// the others the universe.
func FuzzReadHost(f *testing.F) {
	tables := testTables()
	universe := &engine.Game{Header: engine.GameHeader{GameID: 99, PlayerCount: 16, PlanetCount: 60}}
	for n := range 60 {
		universe.Positions = append(universe.Positions, engine.Point{X: uint16(1010 + n), Y: 1100})
		universe.PlanetNames = append(universe.PlanetNames, uint16(n))
	}
	xy := WriteUniverse(universe, &FileExtras{Header: NewHeader(KindUniverse, 99, 0, Nobody, 7, 0, 0)}, tables)
	f.Add(uint8(0), []byte{0, 0})
	f.Add(uint8(3), xy)
	universes := []*engine.Game{universe}
	if os.Getenv("STARS_EXE") != "" && os.Getenv("STARS_DECOMP") != "" {
		tables = gameTables(f)
		for _, dir := range []string{"turn_2", "ai_all/year_20"} {
			xy, err := os.ReadFile(filepath.Join(goldenRoot(f), dir, "GOLD.XY"))
			if err != nil {
				xy, err = os.ReadFile(filepath.Join(goldenRoot(f), filepath.Dir(dir), "year_0", "GOLD.XY"))
			}
			if err != nil {
				f.Log(err)
				continue
			}
			u, _, err := ReadUniverse(xy, tables)
			if err != nil {
				f.Fatal(err)
			}
			for kind, name := range []string{"GOLD.HST", "GOLD.M1", "GOLD.H1"} {
				data, err := os.ReadFile(filepath.Join(goldenRoot(f), dir, name))
				if err != nil {
					f.Log(err)
					continue
				}
				blocks, _, err := ReadAll(data, tables.Seeds)
				if err != nil {
					f.Fatal(err)
				}
				f.Add(uint8(len(universes)<<2|kind), fuzzBlocks(blocks))
			}
			universes = append(universes, u)
		}
	}
	f.Fuzz(func(t *testing.T, which uint8, plain []byte) {
		kind, universe := which&3, universes[int(which>>2)%len(universes)]
		head := func(k Kind, player int) Header { return NewHeader(k, universe.Header.GameID, 5, player, 7, 0, 0) }
		read := []func([]byte){
			func(b []byte) {
				if g, x, err := ReadHost(b, universe, tables); err == nil {
					WriteHost(g, x, tables)
				}
			},
			func(b []byte) {
				g, x, err := ReadTurn(b, universe, nil, tables)
				if err != nil {
					return
				}
				WriteTurn(g, x, tables)
				WriteHistory(g, x, tables)
				for _, battle := range x.Battles {
					battle.Decode()
				}
				for _, c := range x.Comments {
					_ = c.String()
				}
			},
			func(b []byte) {
				if g, x, err := ReadHistory(b, universe, 0, tables); err == nil {
					WriteHistory(g, x, tables)
				}
			},
			func(b []byte) {
				if g, x, err := ReadUniverse(b, tables); err == nil {
					WriteUniverse(g, x, tables)
				}
			},
		}[kind]
		h := [...]Header{head(KindHost, Nobody), head(KindTurn, 0), head(KindHistory, 0), head(KindUniverse, Nobody)}[kind]
		read(plain)
		read(fuzzFile(h, plain, tables.Seeds))
	})
}
