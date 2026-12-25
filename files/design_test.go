package files

import (
	"path/filepath"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// TestDesignsAreReckoned checks that all designs of the host have mass, cost and armor after reading.
func TestDesignsAreReckoned(t *testing.T) {
	tables, found := gameTables(t), 0
	goldenFiles(t, tables, func(name, kind string, data []byte, universe *engine.Game) {
		if name != filepath.Join("turn_1", "GOLD.HST") {
			return
		}
		g, _, err := ReadHost(data, universe, tables)
		if err != nil {
			t.Fatal(err)
		}
		for owner := range g.ShipDesigns {
			for _, d := range g.ShipDesigns[owner] {
				if d.IsFree() {
					continue
				}
				found++
				if d.Mass == 0 || d.Resources == 0 || d.Strength == 0 {
					t.Errorf("player %d, %s: mass %d, resources %d, armor %d", owner, d.Name.String(), d.Mass, d.Resources, d.Strength)
				}
			}
		}
	})
	if found == 0 {
		t.Error("no designs")
	}
}
