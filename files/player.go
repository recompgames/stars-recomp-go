package files

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	playerLongSize  = 112 // of the record in front of the relations
	playerShortSize = 8
	playerTurnKept  = 7 // the bits of Player.TurnFlags that are in the files
)

// appendStruct writes a record that has the layout of the original in engine too.
func appendStruct(rec []byte, v any) []byte {
	rec, err := binary.Append(rec, le, v)
	if err != nil {
		panic(err) // only for a type without a fixed size
	}
	return rec
}

func readStruct(b []byte, v any, what string) error {
	if len(b) != binary.Size(v) {
		return fmt.Errorf("files: the record of %s has %d bytes", what, len(b))
	}
	_, err := binary.Decode(b, le, v)
	return err
}

func readPlayer(b []byte, version uint16) (engine.Player, error) {
	c, p := cursor{b: b}, engine.Player{}
	whole := make([]byte, binary.Size(p))
	size := playerShortSize
	if len(b) > 6 && b[6]&engine.PlayerRecordLongMask == engine.PlayerRecordLongMask {
		size = playerLongSize
	}
	copy(whole, c.take(size))
	if size == playerLongSize {
		n := int(c.u8())
		if n > engine.MaxPlayers {
			return p, fmt.Errorf("files: a player with %d relations", n)
		}
		copy(whole[playerLongSize:], c.take(n))
	}
	if _, err := binary.Decode(whole, le, &p); err != nil {
		return p, err
	}
	if err := c.name(&p.Name); err != nil {
		return p, err
	}
	if version&4064 < 1760 {
		// Before 2.55 there was no plural name; the original makes it.
		name := strings.TrimRight(p.Name.String(), " ")
		if name != "" && !strings.HasSuffix(name, "s") && !strings.HasSuffix(name, "se") {
			name += "s"
		}
		p.PluralName.Set(name)
	} else if err := c.name(&p.PluralName); err != nil {
		return p, err
	}
	return p, c.end("a player")
}

func appendPlayer(rec []byte, p *engine.Player) []byte {
	whole := appendStruct(nil, p)
	if p.RecordFlags&engine.PlayerRecordLongMask != engine.PlayerRecordLongMask {
		rec = append(rec, whole[:playerShortSize]...)
	} else {
		n := engine.MaxPlayers
		for n > 0 && p.Relations[n-1] == 0 {
			n--
		}
		rec = append(append(rec, whole[:playerLongSize]...), byte(n))
		rec = append(rec, p.Relations[:n]...)
	}
	return appendName(appendName(rec, p.Name.String()), p.PluralName.String())
}

// readBattlePlan reads the record of a plan; a deleted one has only 2 bytes.
func readBattlePlan(b []byte) (engine.BattlePlan, error) {
	c, p := cursor{b: b}, engine.BattlePlan{}
	p.OwnerAndNumber, p.Flags = c.u8(), c.u8()
	if p.Flags&engine.BattlePlanDeleted == 0 {
		p.Targets, p.AttackWho = c.u8(), c.u8()
		if err := c.name(&p.Name); err != nil {
			return p, err
		}
	}
	return p, c.end("a battle plan")
}

func appendBattlePlan(rec []byte, p *engine.BattlePlan) []byte {
	rec = append(rec, p.OwnerAndNumber, p.Flags)
	if p.Flags&engine.BattlePlanDeleted != 0 {
		return rec
	}
	return appendName(append(rec, p.Targets, p.AttackWho), p.Name.String())
}
