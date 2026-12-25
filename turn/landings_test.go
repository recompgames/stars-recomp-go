package turn

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
)

// land lets colonists down on planet 2 of a small game with three players, whose owner is player 2.
func land(defenders uint32, colonists ...int32) (*year, *engine.Planet) {
	y := smallYear(3)
	y.Header.PlayerCount = 3
	p := &y.Planets[2]
	p.Owner = 2
	p.SurfaceCargo[engine.CargoColonists] = defenders
	for player, n := range colonists {
		y.Landings = append(y.Landings, engine.Landing{Owner: uint16(player), Planet: 2, Colonists: n, Flags: engine.LandingMaySettle})
	}
	y.resolveLandings()
	return y, p
}

func TestLanding(t *testing.T) {
	y, p := land(800, 1000)
	if got := p.SurfaceCargo[engine.CargoColonists]; p.Owner != 0 || got != 272 {
		t.Errorf("owner %d with %d colonists, want 0 with 272", p.Owner, got)
	}
	if len(y.Landings) != 0 {
		t.Errorf("landings are left: %v", y.Landings)
	}
	if _, p = land(1200, 1000); p.Owner != 2 || p.SurfaceCargo[engine.CargoColonists] != 100 {
		t.Errorf("repelled: owner %d with %d colonists, want 2 with 100", p.Owner, p.SurfaceCargo[engine.CargoColonists])
	}
}

// TestLaterWeakerInvader: the winner fights a weaker attacker only if that one comes first in the order of the
// players.
func TestLaterWeakerInvader(t *testing.T) {
	if _, p := land(800, 1000, 500); p.Owner != 0 || p.SurfaceCargo[engine.CargoColonists] != 514 {
		t.Errorf("weaker one later: owner %d with %d, want 0 with 514", p.Owner, p.SurfaceCargo[engine.CargoColonists])
	}
	if _, p := land(800, 500, 1000); p.Owner != 1 || p.SurfaceCargo[engine.CargoColonists] != 257 {
		t.Errorf("weaker one first: owner %d with %d, want 1 with 257", p.Owner, p.SurfaceCargo[engine.CargoColonists])
	}
}

func TestNoRepairAfterGate(t *testing.T) {
	const damage = 50<<engine.FleetDamageShift | 100
	y := smallYear(2)
	f := addFleet(y.Game, 0, 0, 1)
	f.Damage[0], f.Flags = damage, engine.FleetStayed|engine.FleetHurt
	if y.repairShipsAndStarbases(); f.Damage[0] != damage {
		t.Errorf("damage %#x after a jump, want %#x", f.Damage[0], damage)
	}
	f.Flags = engine.FleetStayed // in space: 2 percent
	if y.repairShipsAndStarbases(); f.Damage[0] != 40<<engine.FleetDamageShift|100 {
		t.Errorf("damage %#x after a quiet year", f.Damage[0])
	}
}
