package newgame

import (
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/turn"
)

// makeWormholes makes some pairs of wormholes, by the size of the universe.
func (g *game) makeWormholes() {
	extra, least := [...]int16{3, 3, 5, 4, 5}, [...]int16{0, 1, 1, 3, 4}
	size := g.Header.UniverseSize
	for range g.roll(extra[size]) + least[size] {
		first := g.makeWormhole(nil)
		g.makeWormhole(first)
	}
}

func (g *game) makeWormhole(partner *engine.MapObject) *engine.MapObject {
	hole := g.CreateMapObject(0, engine.KindWormhole)
	*hole.WormholeState() |= g.Random.Below(3)
	if partner != nil {
		*hole.WormholePartner(), *partner.WormholePartner() = partner.IDKind, hole.IDKind
	}
	g.placeWormhole(hole)
	return hole
}

// placeWormhole moves a wormhole to the first perfect one of 100 random places, or to the best.
func (g *game) placeWormhole(hole *engine.MapObject) {
	const tries, worst = 100, 16
	least, best := uint16(worst), engine.Point{}
	for range tries {
		hole.X = g.Random.Below(g.size()) + engine.UniverseOrigin
		hole.Y = g.Random.Below(g.size()) + engine.UniverseOrigin
		crowding := turn.PlaceCrowding(g.Game, hole)
		if crowding == 0 {
			return
		}
		if crowding < least {
			least, best = crowding, engine.Point{X: hole.X, Y: hole.Y}
		}
	}
	hole.X, hole.Y = best.X, best.Y
}
