package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

// addSalvage leaves minerals in space: on *heap, or on a new one that *heap then names. A heap holds 30000 kT;
// when it is full the rest goes to another one. Nothing happens at the place of a planet. When all amounts are
// 0, less than 10 kT of each are left there. Without room for another heap the rest is lost and *heap stays.
func addSalvage(g *engine.Game, heap **engine.MapObject, minerals [engine.Minerals]int32, owner, x, y uint16) {
	useUpAsSalvage(g, heap, &minerals, owner, x, y)
}

// useUpAsSalvage is addSalvage for amounts that the caller goes on with: what is left there was not used.
func useUpAsSalvage(g *engine.Game, heap **engine.MapObject, minerals *[engine.Minerals]int32, owner, x, y uint16) {
	const (
		full, unit = 3000, 10
		noTarget   = engine.TargetPlanetMask
		isNew      = 1 << 14 // of PacketTarget
		kinds      = engine.Minerals
	)
	if slices.Contains(g.Positions[:g.Header.PlanetCount], engine.Point{X: x, Y: y}) {
		return
	}
	total := minerals[0] + minerals[1] + minerals[2]
	for total == 0 {
		for kind := range minerals {
			minerals[kind] = int32(g.Random.Below(10))
			total += minerals[kind]
		}
	}
	newHeap := func() *engine.MapObject {
		m := g.CreateMapObject(owner, engine.KindPacket)
		if m != nil {
			m.X, m.Y = x, y
			*m.PacketTarget() = noTarget
		}
		return m
	}
	h := *heap
	if h != nil {
		for kind := range minerals {
			minerals[kind] += int32(h.Mineral(kind))
			total += int32(h.Mineral(kind))
			h.SetMineral(kind, 0)
		}
		*h.PacketSize() &^= engine.PacketSizeMask
	} else if h = newHeap(); h == nil {
		return
	}
	*h.PacketTarget() |= isNew
	for kind := 0; total > 0; kind = (kind + 1) % kinds {
		units, put := int32(*h.PacketSize()&engine.PacketSizeMask), minerals[kind]
		size, tooMuch := int32(full), units*unit+put > full*unit
		if tooMuch {
			put = (full - units) * unit
		} else {
			size = units + (put+unit-1)/unit
		}
		*h.PacketSize() = *h.PacketSize()&^engine.PacketSizeMask | uint16(size)&engine.PacketSizeMask
		h.SetMineral(kind, h.Mineral(kind)+int16(put))
		minerals[kind] -= put
		total -= put
		if tooMuch {
			if h = newHeap(); h == nil {
				return
			}
		}
	}
	*heap = h
}
