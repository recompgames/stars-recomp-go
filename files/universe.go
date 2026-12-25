package files

import (
	"errors"
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

// ReadUniverse reads a universe file: the settings of the game, and the places
// and the names of the planets.
func ReadUniverse(data []byte, t *Tables) (*engine.Game, *FileExtras, error) {
	g := new(engine.Game)
	l := loader{t: t, g: g, x: new(FileExtras), player: Nobody}
	if err := l.open(data, KindUniverse); err != nil {
		return nil, nil, err
	}
	l.x.Header = l.r.Header()
	if err := l.next(); err != nil {
		return nil, nil, err
	}
	if l.b.Type != blkGameHeader {
		return nil, nil, errors.New("files: the universe file has no settings")
	}
	if err := readStruct(l.b.Data, &g.Header, "the settings"); err != nil {
		return nil, nil, err
	}
	h := &g.Header
	if h.PlayerCount == 0 || h.PlayerCount > engine.MaxPlayers || h.PlanetCount > engine.MaxPlanets || h.UniverseSize > 4 {
		return nil, nil, fmt.Errorf("files: a universe of size %d with %d players and %d planets", h.UniverseSize, h.PlayerCount, h.PlanetCount)
	}
	places, err := l.r.Raw(4 * int(h.PlanetCount))
	if err != nil {
		return nil, nil, err
	}
	edge := engine.UniverseSizeUnit*(h.UniverseSize+1) + engine.UniverseOrigin
	x := uint16(engine.UniverseOrigin)
	for ; len(places) > 0; places = places[4:] {
		place := le.Uint32(places)
		x += uint16(place & 1023)
		y, name := uint16(place>>10&4095), uint16(place>>22)
		if x >= edge || y >= edge || name >= 1000 {
			return nil, nil, fmt.Errorf("files: planet at %d, %d with name %d", x, y, name)
		}
		g.Positions = append(g.Positions, engine.Point{X: x, Y: y})
		g.PlanetNames = append(g.PlanetNames, name)
	}
	if err := l.next(); err != nil {
		return nil, nil, err
	}
	if err := l.endBlock(2); err != nil {
		return nil, nil, err
	}
	return g, l.x, nil
}

// WriteUniverse writes a universe file with the header of x.
func WriteUniverse(g *engine.Game, x *FileExtras, t *Tables) []byte {
	w := NewWriter(x.Header, t.Seeds)
	w.Block(blkGameHeader, appendStruct(nil, g.Header))
	before := uint16(engine.UniverseOrigin)
	for n, at := range g.Positions {
		w.Raw(le.AppendUint32(nil, uint32(at.X-before)&1023|uint32(at.Y)<<10|uint32(g.PlanetNames[n])<<22))
		before = at.X
	}
	w.Block(blkEnd, le.AppendUint16(nil, g.Header.PlayerCount))
	return w.Bytes()
}
