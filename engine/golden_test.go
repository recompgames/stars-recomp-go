package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// goldenHost reads the host file of the first turn of the golden game.
func goldenHost(t *testing.T) *engine.Game {
	root, program := os.Getenv("STARS_DECOMP"), os.Getenv("STARS_EXE")
	if root == "" || program == "" {
		t.Skip("STARS_DECOMP or STARS_EXE is not set")
	}
	read := func(path string) []byte {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	data, err := gamedata.Load(read(program))
	if err != nil {
		t.Fatal(err)
	}
	tables, folder := files.NewTables(data), filepath.Join(root, "tests", "golden", "turn_1")
	universe, _, err := files.ReadUniverse(read(filepath.Join(folder, "GOLD.XY")), tables)
	if err != nil {
		t.Fatal(err)
	}
	g, _, err := files.ReadHost(read(filepath.Join(folder, "GOLD.HST")), universe, tables)
	if err != nil {
		t.Fatal(err)
	}
	g.Data = data
	return g
}

func TestGoldenGrowth(t *testing.T) {
	g := goldenHost(t)
	for id, want := range map[uint16][3]uint32{10: {1083, 1234, 62}, 13: {1150, 1322, 50}} {
		p := g.PlanetByID(id)
		before := p.SurfaceCargo[engine.CargoColonists]
		g.GrowPopulation(p)
		if got := [3]uint32{before, p.SurfaceCargo[engine.CargoColonists], uint32(p.ColonistHundredths())}; got != want {
			t.Errorf("planet %d: %v, want %v", id, got, want)
		}
	}
}
