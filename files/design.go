package files

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

// Design is one record of a design. Its place is Number among the designs of
// its owner, who follows from where the record stands.
func designNumber(d *engine.ShipDesign) int {
	return int(d.Flags & engine.DesignNumberMask >> engine.DesignNumberShift)
}

// readDesign reads the record of a design. A record that is not full has only
// hull, picture, mass and name. Mass (of a full one) and cost are left 0: see
// engine.Game.RecomputeDesignStats.
func readDesign(b []byte, t *Tables) (engine.ShipDesign, error) {
	c := cursor{b: b}
	var d engine.ShipDesign
	d.Version, d.Flags, d.Hull = c.u8(), c.u8(), uint16(c.u8())
	picture := uint16(c.u8())
	if int(d.Hull) >= len(t.Hulls) {
		return d, fmt.Errorf("files: design with hull %d", d.Hull)
	}
	if first := t.Hulls[d.Hull].Picture; picture < first || picture >= first+4 {
		picture = picture&3 | first
	}
	d.Picture = picture
	if d.Version == engine.InfoLevelEverything {
		d.Strength, d.SlotCount = c.u16(), c.u8()
		d.TurnDesigned, d.TotalBuilt, d.TotalRemaining = c.u16(), c.u32(), c.u32()
		if d.SlotCount > engine.DesignSlots {
			return d, fmt.Errorf("files: design with %d slots", d.SlotCount)
		}
		for n := range d.Slots[:d.SlotCount] {
			d.Slots[n] = engine.DesignSlot{Category: c.u16(), Item: c.u8(), Count: c.u8()}
		}
	} else {
		d.Mass = c.u16()
	}
	if err := c.name(&d.Name); err != nil {
		return d, err
	}
	return d, c.end("a design")
}

func (c *cursor) name(to *engine.Text32) error {
	s, n, err := takeName(c.b)
	if err == nil {
		c.b = c.b[n:]
		to.Set(s)
	}
	return err
}

// appendDesign writes what readDesign reads. A design of which not all is known
// goes by the name of its hull.
func appendDesign(rec []byte, d *engine.ShipDesign, t *Tables) []byte {
	rec = append(rec, d.Version, d.Flags, byte(d.Hull), byte(d.Picture))
	if d.Version != engine.InfoLevelEverything {
		return appendName(le.AppendUint16(rec, d.Mass), t.Hulls[d.Hull].Name)
	}
	rec = append(le.AppendUint16(rec, d.Strength), d.SlotCount)
	rec = le.AppendUint16(rec, d.TurnDesigned)
	rec = le.AppendUint32(le.AppendUint32(rec, d.TotalBuilt), d.TotalRemaining)
	for _, s := range d.Slots[:d.SlotCount] {
		rec = append(le.AppendUint16(rec, s.Category), s.Item, s.Count)
	}
	return appendName(rec, d.Name.String())
}

// StoreDesign puts a design in its place in one of the two tables of a player.
// A record that is not full does not replace a full one that looks the same.
func StoreDesign(table []engine.ShipDesign, base int, d engine.ShipDesign) error {
	n := designNumber(&d) - base
	if n < 0 || n >= len(table) {
		return fmt.Errorf("files: design number %d", n+base)
	}
	known := &table[n]
	if d.Version == engine.InfoLevelEverything || known.IsFree() || known.Version < engine.InfoLevelEverything || known.Hull != d.Hull || known.Picture != d.Picture {
		*known = d
	}
	return nil
}

func (l *loader) readDesigns(starbases bool, owner int, builder uint16, count int) error {
	table, base := l.g.ShipDesigns[owner][:], 0
	if starbases {
		table, base = l.g.StarbaseDesigns[owner][:], engine.StarbaseDesignBase
	}
	for ; count > 0; count-- {
		if l.b.Type != blkDesign {
			return fmt.Errorf("files: a design of player %d is missing", owner)
		}
		d, err := readDesign(l.b.Data, l.t)
		if err != nil {
			return err
		}
		if raw := l.b.Data[3]; raw != uint8(d.Picture) {
			l.kept.picture[[2]int{owner, designNumber(&d)}] = raw
		}
		if err := StoreDesign(table, base, d); err != nil {
			return err
		}
		// QUIRK: the mass of a design that is not fully known becomes that of its bare hull.
		known := &table[designNumber(&d)-base]
		if l.t.Data != nil && (known.Version < engine.InfoLevelEverything || known.Version == engine.InfoLevelEverything && builder != engine.None) {
			raw := known.Mass
			if known.Version == engine.InfoLevelEverything {
				raw = known.Strength
			}
			l.kept.strength[[2]int{owner, designNumber(&d)}] = raw
			l.g.RecomputeDesignStats(known, builder)
		}
		if err := l.next(); err != nil {
			return err
		}
	}
	return nil
}

func freeDesigns(table []engine.ShipDesign) {
	for n := range table {
		table[n].Flags |= engine.DesignFree
		table[n].SeenByPlayers = 0
	}
}

// countDesigns counts the designs in use. Those of a player who is out of the
// game are taken away from another player's view.
func countDesigns(table []engine.ShipDesign, keep bool) (count int) {
	for n := range table {
		switch {
		case table[n].IsFree():
		case keep:
			count++
		default:
			table[n].Flags |= engine.DesignFree
		}
	}
	return count
}

func markedDesigns(table []engine.ShipDesign) (count int) {
	for n := range table {
		if table[n].Flags&(engine.DesignFree|goesIntoFile) == goesIntoFile {
			count++
		}
	}
	return count
}

// writeDesigns writes the designs in use, or only those that are marked for the file.
func writeDesigns(w *Writer, table []engine.ShipDesign, owner int, onlyMarked bool, k *kept, t *Tables) {
	for n := range table {
		d := table[n]
		if d.IsFree() || onlyMarked && d.Flags&goesIntoFile == 0 {
			continue
		}
		if raw, ok := k.picture[[2]int{owner, designNumber(&d)}]; ok {
			d.Picture = uint16(raw)
		}
		if raw, ok := k.strength[[2]int{owner, designNumber(&d)}]; ok && d.Version == engine.InfoLevelEverything {
			d.Strength = raw
		} else if ok {
			d.Mass = raw
		}
		w.Block(blkDesign, appendDesign(nil, &d, t))
	}
}
