package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

func TestGateLoss(t *testing.T) {
	const gate100kT250ly = 0
	y, f := oneFleet(t, 100, 1, engine.TraitJackOfAllTrades)
	for _, c := range []struct{ mass, distance, loss int16 }{{100, 250, 0}, {100, 500, 25}, {200, 200, 43}, {200, 500, 57}} {
		loss, result := y.StargateLoss(gate100kT250ly, gate100kT250ly, c.distance, c.mass)
		if loss != c.loss || result != engine.GateArrives {
			t.Errorf("%d kT over %d ly: %d percent, want %d", c.mass, c.distance, loss, c.loss)
		}
	}
	if _, result := y.StargateLoss(gate100kT250ly, gate100kT250ly, 1251, 1); result != engine.GateTooFar {
		t.Error("1251 ly are not too far")
	}
	if _, result := y.StargateLoss(gate100kT250ly, gate100kT250ly, 1, 501); result != engine.GateTooHeavy {
		t.Error("501 kT are not too heavy")
	}
	// 8 percent for each of the 100 ships at a loss of 25, one draw each; none for the interstellar travelers
	random, want := y.Random, uint16(100)
	for range 100 {
		if random.Below(100) < 8 {
			want--
		}
	}
	y.damageJumpers(f, 0, 25)
	if f.ShipCount[0] != want || want == 100 || y.Random != random {
		t.Errorf("%d ships are left, want %d", f.ShipCount[0], want)
	}
	y, f = oneFleet(t, 100, 1, engine.TraitInterstellarTraveler)
	random = y.Random
	if y.damageJumpers(f, 0, 25); f.ShipCount[0] != 100 || y.Random != random {
		t.Errorf("%d ships of interstellar travelers are left", f.ShipCount[0])
	}
}
