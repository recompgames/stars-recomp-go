package turn

import "github.com/recompgames/stars-recomp-go/engine"

const mapStart = 1000 // the lowest coordinate of the map

// mapWidth is a multiple of 400 light years.
func (y *year) mapWidth() uint16 { return (y.Header.UniverseSize + 1) * engine.UniverseSizeUnit }

// Fields of the state of a wormhole.
const (
	wormholeStartMask = 3 // how unstable it is from the start
	wormholeYear      = 1 << 2
	wormholeAgeMask   = 1023 << 2
)

// moveWormhole: a wormhole gets older and drifts a little; an unstable one may jump to a place far away. It
// looks for a place that is not crowded, or takes the best of 100.
func (w *objectMoves) moveWormhole(m *engine.MapObject) {
	const drift = 12
	old, state := engine.Point{X: m.X, Y: m.Y}, m.WormholeState()
	unstable := max(min(int16(*state&wormholeAgeMask/wormholeYear/5+*state&wormholeStartMask)-2, 6), 0)
	jumps := unstable > int16(w.Random.Below(100))
	if jumps {
		*m.SeenMask() = 0
		*state &^= wormholeAgeMask
	} else {
		*state = *state&^wormholeAgeMask | (*state+wormholeYear)&wormholeAgeMask
	}
	coordinate := func(old uint16) uint16 {
		if jumps {
			return w.Random.Below(int16(w.mapWidth())) + mapStart
		}
		return w.Random.Below(2*drift+1) + old - drift
	}
	least, best := uint16(16), engine.Point{}
	for range 100 {
		m.X = coordinate(old.X)
		m.Y = coordinate(old.Y)
		here := engine.Point{X: m.X, Y: m.Y}
		if here == old {
			continue
		}
		if w.crowding = w.placeCrowding(m); w.crowding == 0 {
			break
		}
		if w.crowding < least {
			least, best = w.crowding, here
		}
	}
	if w.crowding != 0 {
		m.X, m.Y = best.X, best.Y
	}
}

// placeCrowding tells how bad the place of a wormhole is: 15 when it is off the map or taken, else a bit for
// each closeness that is found, from 8 for very close to 1 (map_place_crowding).
func (y *year) placeCrowding(m *engine.MapObject) (crowding uint16) {
	const impossible, nearBorder = 15, 10
	end := int16(mapStart + y.mapWidth())
	lowest, highest := min(int16(m.X), int16(m.Y)), max(int16(m.X), int16(m.Y))
	if lowest < mapStart || highest > end || y.placeTaken(m) {
		return impossible
	}
	if lowest < mapStart+nearBorder || highest > end-nearBorder {
		crowding = 4
	}
	near := func(x, y uint16, limits [4]int32) {
		distance := engine.DistanceSquared(m.X, m.Y, x, y)
		for n, limit := range limits {
			if distance < limit {
				crowding |= 8 >> n
				return
			}
		}
	}
	for _, other := range y.MapObjects {
		switch {
		case other.Kind() != engine.KindWormhole || other == m:
		case other.IDKind == *m.WormholePartner():
			near(other.X, other.Y, [4]int32{5 * 5, 10 * 10, 30 * 30, 70 * 70})
		default:
			near(other.X, other.Y, [4]int32{4 * 4, 8 * 8, 15 * 15, 30 * 30})
		}
	}
	for _, p := range y.Positions {
		near(p.X, p.Y, [4]int32{5 * 5, 10 * 10, 20 * 20, 28 * 28})
	}
	return crowding
}

func (y *year) placeTaken(m *engine.MapObject) bool {
	for _, other := range y.MapObjects {
		if other != m && other.X == m.X && other.Y == m.Y {
			return true
		}
	}
	for _, p := range y.Positions {
		if p.X == m.X && p.Y == m.Y {
			return true
		}
	}
	for _, f := range y.Fleets {
		if f.X == m.X && f.Y == m.Y {
			return true
		}
	}
	return false
}
