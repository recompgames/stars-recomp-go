package files

import (
	"encoding/binary"
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

// The second word of a planet's record: the info level and these bits.
const (
	planetFileLevel         = 127
	planetFileHomeWorld     = 1 << 7
	planetFileInFile        = 1 << 8
	planetFileStarbase      = 1 << 9
	planetFileTerraformed   = 1 << 10
	planetFileInstallations = 1 << 11
	planetFileArtifact      = 1 << 12
	planetFileCargo         = 1 << 13
	planetFileRoute         = 1 << 14
	planetFileUpdated       = 1 << 15

	planetGoesIntoFile = 1 // of Planet.Flags
	wellKnown          = 3 // Planet.InfoLevel from which its environment is known
	noScanner          = engine.PlanetNoScanner << 12
)

// planetHead is the first word of a planet's record; nobody is owner 31.
func planetHead(id, owner uint16) uint16 { return id&2047 | owner<<11 }

func setFlag(flags *uint8, bit uint8, on bool) {
	*flags &^= bit
	if on {
		*flags |= bit
	}
}

// cursor reads a record; past its end it gives zeros and remembers the error.
type cursor struct {
	b   []byte
	bad bool
}

func (c *cursor) take(n int) []byte {
	if n > len(c.b) {
		c.bad, c.b = true, nil
		return make([]byte, n)
	}
	b := c.b[:n]
	c.b = c.b[n:]
	return b
}
func (c *cursor) read(v any)  { binary.Decode(c.take(binary.Size(v)), le, v) } // v has a fixed size
func (c *cursor) u8() uint8   { return c.take(1)[0] }
func (c *cursor) u16() uint16 { return binary.LittleEndian.Uint16(c.take(2)) }
func (c *cursor) u32() uint32 { return binary.LittleEndian.Uint32(c.take(4)) }

// amount reads one of a list in which 2 bits for each tell the size.
func (c *cursor) amount(code uint16) uint32 {
	switch code & 3 {
	case 1:
		return uint32(c.u8())
	case 2:
		return uint32(c.u16())
	case 3:
		return c.u32()
	}
	return 0
}

// end is the error of a record that is too short or has bytes left over.
func (c *cursor) end(what string) error {
	if c.bad {
		return fmt.Errorf("files: the record of %s is too short", what)
	}
	if len(c.b) != 0 {
		return fmt.Errorf("files: %d bytes left over in the record of %s", len(c.b), what)
	}
	return nil
}

var le = binary.LittleEndian

// appendAmount writes what cursor.amount reads. Nothing is written for 0 or less.
func appendAmount(rec []byte, amount uint32, n int, codes *uint16) []byte {
	switch {
	case int32(amount) <= 0:
		return rec
	case amount <= 0xff:
		*codes |= 1 << (2 * n)
		return append(rec, byte(amount))
	case amount <= 0xffff:
		*codes |= 2 << (2 * n)
		return le.AppendUint16(rec, uint16(amount))
	}
	*codes |= 3 << (2 * n)
	return le.AppendUint32(rec, amount)
}

func (l *loader) planetID(b Block) (uint16, error) {
	if len(b.Data) < 4 {
		return 0, fmt.Errorf("files: the record of a planet is too short")
	}
	id := le.Uint16(b.Data) & 2047
	if id >= l.g.Header.PlanetCount {
		return 0, fmt.Errorf("files: planet %d of %d", id, l.g.Header.PlanetCount)
	}
	return id, nil
}

// readPlanet brings p up to date from its record. known: p holds what was known before.
func (l *loader) readPlanet(b Block, p *engine.Planet, fromHistory, known bool) error {
	c := cursor{b: b.Data}
	head, contents := c.u16(), c.u16()
	level := uint8(contents & planetFileLevel)
	if !known {
		*p = engine.Planet{}
	}
	isNew := false
	if !fromHistory && l.player != Nobody {
		isNew = !known || p.Flags&engine.PlanetUpdated != 0 && p.Turn == l.turn
		setFlag(&p.Flags, engine.PlanetUpdated, isNew)
	} else {
		setFlag(&p.Flags, engine.PlanetUpdated, contents&planetFileUpdated != 0)
	}
	p.ID, p.Owner = head&2047, uint16(int16(head)>>11)
	owned := p.Owner != engine.None
	if owned && p.Owner >= l.g.Header.PlayerCount {
		return fmt.Errorf("files: planet %d has owner %d", p.ID, p.Owner)
	}
	p.InfoLevel = max(p.InfoLevel, level)
	setFlag(&p.Flags, planetGoesIntoFile, contents&planetFileInFile != 0)
	setFlag(&p.Flags, engine.PlanetHasStarbase, contents&planetFileStarbase != 0 && owned)
	setFlag(&p.Flags, engine.PlanetHomeWorld, contents&planetFileHomeWorld != 0)
	if !fromHistory {
		p.Turn = l.turn
	}
	l.kept.updated[p.ID] = contents&planetFileUpdated != 0
	routeRead, whole := false, false
	if level >= wellKnown {
		if err := readSurvey(&c, p, contents, owned); err != nil {
			return err
		}
		if p.InfoLevel > wellKnown {
			if contents&planetFileCargo != 0 {
				codes := uint16(c.u8())
				for n := range p.SurfaceCargo {
					p.SurfaceCargo[n] = c.amount(codes >> (2 * n))
				}
			}
			whole = b.Type == blkPlanetFull
		}
	}
	if whole {
		if contents&planetFileInstallations != 0 {
			p.Installations, p.Installations2 = c.u32(), c.u32()
		} else {
			p.Installations2 = p.Installations2&^(engine.PlanetHasArtifact|engine.PlanetFieldMask) | noScanner
			if contents&planetFileArtifact != 0 {
				p.Installations2 |= engine.PlanetHasArtifact
			}
		}
		if owned && p.HasStarbase() {
			p.StarbaseLow, p.DriverTarget = c.u16(), c.u16()
			l.kept.noRepair[p.ID] = p.DriverTarget&engine.DriverNoRepair != 0
			p.DriverTarget &^= engine.DriverNoRepair
		}
		if owned && contents&planetFileRoute != 0 {
			p.RouteTarget, routeRead = c.u16(), true
		}
	} else {
		if p.HasStarbase() {
			p.StarbaseLow = p.StarbaseLow&^engine.StarbaseDesignMask | uint16(c.u8())&engine.StarbaseDesignMask
		}
		if fromHistory {
			p.Turn = c.u16()
		} else if isNew {
			l.x.NewPlanets = append(l.x.NewPlanets, NewPlanet{*p, l.g.Players[l.player], len(l.x.Messages)})
		}
	}
	l.kept.route[p.ID] = !routeRead && contents&planetFileRoute != 0
	if p.HasStarbase() && p.StarbaseSlot() >= engine.StarbaseDesignsPerPlayer {
		return fmt.Errorf("files: planet %d has starbase design %d", p.ID, p.StarbaseSlot())
	}
	return c.end(fmt.Sprintf("planet %d", p.ID))
}

func readSurvey(c *cursor, p *engine.Planet, contents uint16, owned bool) error {
	codes := uint16(c.u8())
	for n := range p.MineralFraction {
		if codes>>(2*n)&3 > 1 {
			return fmt.Errorf("files: planet %d has a mineral of more than a byte", p.ID)
		}
		p.MineralFraction[n] = uint8(c.amount(codes >> (2 * n)))
	}
	copy(p.MineralConcentration[:], c.take(3))
	copy(p.EnvCurrent[:], c.take(3))
	p.EnvOriginal = p.EnvCurrent
	if contents&planetFileTerraformed != 0 {
		copy(p.EnvOriginal[:], c.take(3))
	}
	for n := range p.EnvCurrent {
		if p.EnvCurrent[n] > 100 || p.EnvOriginal[n] > 100 {
			return fmt.Errorf("files: planet %d has an environment above 100", p.ID)
		}
	}
	if owned {
		p.PopulationEstimate = c.u16()
	}
	return nil
}

// writePlanet writes the record, the whole one or the reduced form. withTurn is
// for the history file, which tells of what year the knowledge is.
func writePlanet(w *Writer, p *engine.Planet, whole, withTurn bool, k *kept) {
	level, owned := uint16(p.InfoLevel&planetFileLevel), p.Owner != engine.None
	if !whole && p.InfoLevel > wellKnown {
		level = wellKnown + 1
		if withTurn {
			level = wellKnown
		}
	}
	contents, codes := level, uint16(0)
	for _, m := range [...]struct {
		on  bool
		bit uint16
	}{
		{p.Flags&planetGoesIntoFile != 0, planetFileInFile},
		{p.HasStarbase(), planetFileStarbase},
		{p.Flags&engine.PlanetHomeWorld != 0, planetFileHomeWorld},
		{p.Flags&engine.PlanetUpdated != 0, planetFileUpdated},
		{p.RouteTarget&engine.TargetPlanetMask != 0 || k.route[p.ID], planetFileRoute},
	} {
		if m.on {
			contents |= m.bit
		}
	}
	if updated, ok := k.updated[p.ID]; ok {
		contents &^= planetFileUpdated
		if updated {
			contents |= planetFileUpdated
		}
	}
	rec := make([]byte, 4, 80)
	if level > 1 {
		at := len(rec)
		rec = append(rec, 0)
		for n, v := range p.MineralFraction {
			rec = appendAmount(rec, uint32(v), n, &codes)
		}
		rec[at] = byte(codes)
		rec = append(append(rec, p.MineralConcentration[:]...), p.EnvCurrent[:]...)
		if p.EnvCurrent != p.EnvOriginal {
			contents |= planetFileTerraformed
			rec = append(rec, p.EnvOriginal[:]...)
		}
		if owned {
			rec = le.AppendUint16(rec, p.PopulationEstimate)
		}
	}
	if level > wellKnown {
		at := len(rec)
		rec, codes = append(rec, 0), 0
		for n, v := range p.SurfaceCargo {
			if n != engine.CargoColonists || p.InfoLevel >= engine.InfoLevelEverything {
				rec = appendAmount(rec, v, n, &codes)
			}
		}
		rec[at] = byte(codes)
		if codes == 0 {
			rec = rec[:at]
		} else {
			contents |= planetFileCargo
		}
	}
	kind := uint8(blkPlanet)
	if level > wellKnown && whole {
		kind = blkPlanetFull
		if p.Installations2&engine.PlanetHasArtifact != 0 {
			contents |= planetFileArtifact
		}
		if hasInstallations(p) {
			contents |= planetFileInstallations
			rec = le.AppendUint32(le.AppendUint32(rec, p.Installations), p.Installations2)
		}
		if owned && p.HasStarbase() {
			driver := p.DriverTarget
			if k.noRepair[p.ID] {
				driver |= engine.DriverNoRepair
			}
			rec = le.AppendUint16(le.AppendUint16(rec, p.StarbaseLow), driver)
		}
		if owned && p.RouteTarget&engine.TargetPlanetMask != 0 {
			rec = le.AppendUint16(rec, p.RouteTarget)
		}
	} else {
		if p.HasStarbase() {
			rec = append(rec, byte(p.StarbaseSlot()))
		}
		if withTurn {
			rec = le.AppendUint16(rec, p.Turn)
		}
	}
	le.PutUint16(rec, planetHead(p.ID, p.Owner))
	le.PutUint16(rec[2:], contents)
	w.Block(kind, rec)
}

func hasInstallations(p *engine.Planet) bool {
	if p.Owner != engine.None && (p.ColonistHundredths() != 0 || p.Installations2&engine.PlanetLeftoverResearchOnly != 0) {
		return true
	}
	return p.Installations&^0xff != 0 || p.Defenses() != 0 || p.Scanner() != engine.PlanetNoScanner
}
