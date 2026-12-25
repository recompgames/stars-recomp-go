package host

import (
	"encoding/binary"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// PlayedBy tells who gives the orders of a player.
type PlayedBy int

// The host can let a person rest and bring the person back; a player that was made for the computer stays with it.
const (
	Human    PlayedBy = iota
	Computer          // from the start
	Inactive          // a person who is away: nobody plays
)

// Place and fields of the record of a player in a file.
const (
	playerBlock   = 6
	placeID       = 0
	placeStatus   = 7
	placePassword = 12
	computerBit   = 2    // of the status
	kindBits      = 0xe0 // of the status; all of them for a person who is away
	personAway    = 7    // these bits as a kind of computer player
)

// PlayedBy tells who plays for the player with this status.
func (p PlayerStatus) PlayedBy() PlayedBy {
	switch {
	case !p.Computer:
		return Human
	case p.away:
		return Inactive
	}
	return Computer
}

// SetInactive lets a person rest, or brings the person back. The password is turned over, so that nobody can open the
// turn in the meantime. A player that was made for the computer cannot be changed.
func (h *Game) SetInactive(player int, inactive bool) error {
	all, err := h.Status()
	if err != nil {
		return err
	}
	was := all[player].PlayedBy()
	if was == Computer {
		return &Error{files.MsgNotAGame, h.name(numbered(extTurn, player)), nil}
	}
	if (was == Inactive) == inactive {
		return nil
	}
	change := func(ext string, marks uint16) error {
		return h.change(ext, func(head *files.Header, blocks []files.Block) {
			head.Flags &^= marks
			for _, b := range blocks {
				if b.Type != playerBlock || len(b.Data) < placePassword+4 || int(b.Data[placeID]) != player {
					continue
				}
				if b.Data[placeStatus] |= computerBit | kindBits; !inactive {
					b.Data[placeStatus] &^= computerBit
				}
				password := b.Data[placePassword:]
				binary.LittleEndian.PutUint32(password, ^binary.LittleEndian.Uint32(password))
				return // only in the first year of a turn file with several
			}
		})
	}
	if err := change(numbered(extTurn, player), files.FlagTurnedIn); err != nil {
		return err
	}
	return change(extHost, 0)
}

// MarkInUse says in the host file that a host has the game open, or not any more.
func (h *Game) MarkInUse(on bool) error {
	return h.change(extHost, func(head *files.Header, _ []files.Block) {
		if head.Flags &^= files.FlagInUse; on {
			head.Flags |= files.FlagInUse
		}
	})
}

// change writes a file of the game again after a change of its header or its blocks.
func (h *Game) change(ext string, f func(head *files.Header, blocks []files.Block)) error {
	if err := h.look(); err != nil {
		return err
	}
	data, err := h.read(ext)
	if err != nil {
		return &Error{msgCannotOpen, h.name(ext), err}
	}
	blocks, head, err := files.ReadAll(data, h.tables.Seeds)
	if err != nil {
		return &Error{files.MsgDamaged, h.name(ext), err}
	}
	f(&head, blocks)
	if data, err = files.WriteAll(head, blocks, h.tables.Seeds); err != nil {
		return err
	}
	return h.store.Write(h.name(ext), data)
}

// Password is the hash of the host's password, 0 for none.
func (h *Game) Password() (uint32, error) {
	y, err := h.load()
	if err != nil {
		return 0, err
	}
	return y.password, nil
}

// SetPassword gives the host a new password; an empty text takes it away.
func (h *Game) SetPassword(text string) error {
	y, err := h.load()
	if err != nil {
		return err
	}
	g, x, err := files.ReadHost(y.file, y.universe, h.tables)
	if err != nil {
		return &Error{files.MsgDamaged, h.name(extHost), err}
	}
	x.Password = engine.PasswordHash([]byte(text))
	return h.store.Write(h.name(extHost), files.WriteHost(g, x, h.tables))
}

// Name is the title of the game, Base the name of its files without extension.
func (h *Game) Name() (string, error) {
	y, err := h.load()
	if err != nil {
		return "", err
	}
	return text(y.Header.GameName), nil
}

// Base is the name of the game's files without extension.
func (h *Game) Base() string { return h.base }
