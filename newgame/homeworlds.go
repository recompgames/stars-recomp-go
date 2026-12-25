package newgame

import "github.com/recompgames/stars-recomp-go/engine"

const homeTries = 50

// homeRules are the limits for the places of the home worlds.
type homeRules struct {
	low, high       uint16 // x and y lie between these
	nearest         int32  // the least distance between two of them, squared
	neighbourWithin int32  // every one has another at most this far away, squared
}

// chooseHomeWorlds gives the planets of the players. When it finds none it asks for a little less and starts again.
// Deliberate difference: the original would do that for ever, this gives up after 1000 rounds.
func (g *game) chooseHomeWorlds() ([]uint16, error) {
	const relax, rounds = 35, 1000
	size := int32(g.size())
	base := 6 * size
	spacing := max(size*size/int32(g.Header.PlayerCount)-base, 0) * 9 / 10
	spacing = int32(g.Header.StartingDistance)*spacing/3 + base
	r := g.homeLimits()
	r.nearest, r.neighbourWithin = spacing*9/10, spacing*7/6
	for range rounds {
		if homes, ok := g.placeHomes(r); ok {
			return homes, nil
		}
		r.nearest -= spacing / relax
		r.neighbourWithin += spacing / relax
	}
	return nil, errHomeWorlds
}

// homeLimits: the more players, the closer to the edge their home worlds may be.
func (g *game) homeLimits() homeRules {
	size, low, high := g.size(), int16(0), int16(0)
	switch players := g.Header.PlayerCount; {
	case players > 4:
		low, high = size/20, engine.MulDiv(size, 19, 20)
	case players > 2:
		low, high = size/10, engine.MulDiv(size, 9, 10)
	default:
		low, high = engine.MulDiv(size, 3, 20), engine.MulDiv(size, 17, 20)
	}
	return homeRules{low: uint16(low) + engine.UniverseOrigin, high: uint16(high) + engine.UniverseOrigin}
}

func (g *game) placeHomes(r homeRules) ([]uint16, bool) {
	homes := []uint16{g.placeFirstHome()}
	for len(homes) < int(g.Header.PlayerCount) {
		home, ok := g.placeNextHome(r, homes)
		if !ok {
			return nil, false
		}
		homes = append(homes, home)
	}
	return homes, true
}

// placeFirstHome gives a random planet near the middle, or the one of 50 that is closest to it.
func (g *game) placeFirstHome() (closest uint16) {
	size := g.size()
	low, high := size/4+engine.UniverseOrigin, 3*size/4+engine.UniverseOrigin
	outside := func(at uint16) int32 { return int32(max(low-int16(at), int16(at)-high, 0)) }
	best := int32(100000000)
	for range homeTries {
		home := g.Random.Below(int16(len(g.Positions)))
		at := g.Positions[home]
		dx, dy := outside(at.X), outside(at.Y)
		if dx == 0 && dy == 0 {
			return home
		}
		if away := dx*dx + dy*dy; away < best {
			best, closest = away, home
		}
	}
	return closest
}

// placeNextHome tries random planets, then all in turn.
func (g *game) placeNextHome(r homeRules, homes []uint16) (home uint16, ok bool) {
	count := uint16(len(g.Positions))
	for range homeTries {
		home = g.Random.Below(int16(count))
		if g.homeIsGood(r, homes, home) {
			return home, true
		}
	}
	for start := home; ; {
		if home = (home + 1) % count; home == start {
			return 0, false
		}
		if g.homeIsGood(r, homes, home) {
			return home, true
		}
	}
}

func (g *game) homeIsGood(r homeRules, homes []uint16, home uint16) bool {
	at := g.Positions[home]
	if at.X < r.low || at.Y < r.low || at.X > r.high || at.Y > r.high {
		return false
	}
	hasNeighbour := false
	for _, other := range homes {
		to := g.Positions[other]
		distance := engine.DistanceSquared(at.X, at.Y, to.X, to.Y)
		if distance <= 0 || distance < r.nearest {
			return false
		}
		hasNeighbour = hasNeighbour || distance <= r.neighbourWithin
	}
	return hasNeighbour
}
