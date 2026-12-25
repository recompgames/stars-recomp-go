package engine

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

// Point is a place in the universe.
type Point struct{ X, Y uint16 }

// Game is everything the original keeps in globals. The order of the tables is part of the rules:
// planets are sorted by id, fleets by id (owner, then number), map objects by IDKind.
type Game struct {
	Data            *gamedata.Data // the tables of the player's copy of the program; read only
	Header          GameHeader
	Players         [MaxPlayers]Player // Header.PlayerCount of them are in the game
	Positions       []Point            // of all planets of the universe, by planet id
	PlanetNames     []uint16           // the number of each planet's name, by planet id
	Planets         []Planet           // all of them, or in a player's file those the player knows
	Fleets          []*Fleet
	ShipDesigns     [MaxPlayers][ShipDesignsPerPlayer]ShipDesign
	StarbaseDesigns [MaxPlayers][StarbaseDesignsPerPlayer]ShipDesign
	BattlePlans     [MaxPlayers][]BattlePlan
	MapObjects      []*MapObject
	Scores          []ScoreRecord // by player; empty when there are none
	Random          Random
	TutorialRuns    bool // the program shows the tutorial, which bends a few rules; GameTutorial only tells that the game is its game

	Landings         []Landing // these two live for one turn
	ForeignTransfers []ForeignTransfer
}

// CheckInvariants reports the first thing that should hold after a turn and does not.
// QUIRK: a jump through a stargate can leave a fleet with -1 ships of a design; files leave them out, but the design counts them.
func (g *Game) CheckInvariants() error {
	var counts [MaxPlayers]uint16
	var ships [MaxPlayers][ShipDesignsPerPlayer]uint32
	for n, f := range g.Fleets {
		if n > 0 && g.Fleets[n-1].ID >= f.ID {
			return fmt.Errorf("fleet %d of the table has id %d after %d", n, f.ID, g.Fleets[n-1].ID)
		}
		if f.Owner >= MaxPlayers || f.ID != FleetID(f.Owner, f.ID&511) {
			return fmt.Errorf("fleet %d has owner %d", f.ID, f.Owner)
		}
		counts[f.Owner]++
		for slot := range f.ShipCount {
			ships[f.Owner][slot] += uint32(int32(f.Ships(slot)))
		}
		for kind, amount := range f.Cargo {
			if int32(amount) < 0 {
				return fmt.Errorf("fleet %d has %d of cargo %d", f.ID, int32(amount), kind)
			}
		}
		if int32(f.Fuel) < 0 {
			return fmt.Errorf("fleet %d has %d of fuel", f.ID, int32(f.Fuel))
		}
	}
	for player := range g.Players {
		if count := g.Players[player].FleetCount(); count != counts[player] {
			return fmt.Errorf("player %d counts %d fleets and has %d", player, count, counts[player])
		}
		for slot := range g.ShipDesigns[player] {
			d := &g.ShipDesigns[player][slot]
			if !d.IsFree() && d.TotalRemaining != ships[player][slot] {
				return fmt.Errorf("design %d of player %d counts %d ships and has %d", slot, player, d.TotalRemaining, ships[player][slot])
			}
		}
	}
	for n := range g.Planets {
		p := &g.Planets[n]
		if n > 0 && g.Planets[n-1].ID >= p.ID {
			return fmt.Errorf("planet %d of the table has id %d after %d", n, p.ID, g.Planets[n-1].ID)
		}
		for kind, amount := range p.SurfaceCargo {
			if int32(amount) < 0 {
				return fmt.Errorf("planet %d has %d of cargo %d", p.ID, int32(amount), kind)
			}
		}
	}
	for n, m := range g.MapObjects {
		if n > 0 && g.MapObjects[n-1].IDKind >= m.IDKind {
			return fmt.Errorf("map object %d of the table has id %d after %d", n, m.IDKind, g.MapObjects[n-1].IDKind)
		}
		for kind := 0; m.Kind() == KindPacket && kind < Minerals; kind++ {
			if m.Mineral(kind) < 0 {
				return fmt.Errorf("packet %d has %d of mineral %d", m.IDKind, m.Mineral(kind), kind)
			}
		}
	}
	return nil
}
