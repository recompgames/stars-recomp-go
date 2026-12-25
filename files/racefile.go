package files

import (
	"errors"

	"github.com/recompgames/stars-recomp-go/engine"
)

// ErrNoRace is the answer for a file that holds no race; the original says
// nothing about it. Other errors stand for message 3 or 13.
var ErrNoRace = errors.New("files: not a race file")

// ReadRace reads a race file. The file has no check value: the points of the
// race are looked at when a game is made. message is what the original shows.
func ReadRace(data []byte, seeds Seeds) (race engine.Player, message int, err error) {
	r, err := NewReader(data, seeds)
	if err != nil {
		return race, NoMessage, err
	}
	b, err := r.Next()
	if err != nil {
		return race, NoMessage, ErrNoRace
	}
	h := r.Header()
	if b.Type != blkFileHeader || checkVersion(h) != NoMessage {
		return race, MsgNotAGame, errors.New("files: the race file has a wrong version")
	}
	if h.Kind() != KindRace {
		return race, NoMessage, ErrNoRace
	}
	if b, err = r.Next(); err != nil || b.Type != blkPlayer {
		return race, NoMessage, ErrNoRace
	}
	if race, err = readPlayer(b.Data, h.Version); err != nil {
		return race, MsgDamaged, err
	}
	if b, err = r.Next(); err != nil || b.Type != blkEnd {
		return race, MsgDamaged, errors.New("files: the race file has no end")
	}
	race.TurnFlags &= playerTurnKept
	return race, NoMessage, nil
}

// WriteRace writes a race file. h is a header of KindRace for Nobody. The record
// must be a long one: PlayerRecordLongMask is set in the file.
func WriteRace(h Header, race engine.Player, seeds Seeds) []byte {
	race.RecordFlags |= engine.PlayerRecordLongMask
	w := NewWriter(h, seeds)
	w.Block(blkPlayer, appendPlayer(nil, &race))
	w.Block(blkEnd, nil)
	return w.Bytes()
}
