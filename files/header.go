package files

import (
	"encoding/binary"
	"errors"
)

// Kind says what a file holds.
type Kind uint8

// The kinds of files.
const (
	KindUniverse Kind = iota
	KindOrders
	KindHost
	KindTurn
	KindHistory
	KindRace
)

// Bits of Header.Flags; the low byte is the kind, the top three bits are the tag.
const (
	FlagTurnedIn  = 1 << 8
	FlagInUse     = 1 << 9
	FlagHasYears  = 1 << 10
	FlagGameOver  = 1 << 11
	FlagShareware = 1 << 12
)

const (
	headerSize = 16
	// Version is the file version of the original 2.6i.
	Version = 10794
	// Nobody is the player number of the host and of files without a player.
	Nobody    = -1
	signature = 'J' | '3'<<8 | 'J'<<16 | '3'<<24
)

// Header is the first block of every file.
type Header struct {
	Signature  uint32
	GameID     uint32
	Version    uint16
	Turn       uint16
	PlayerSalt uint16
	Flags      uint16
}

// NewHeader makes a header. player is Nobody for the host; tag has 3 bits
// (bits 1 to 3 of GameHeader.flags_81); marks are Flag values.
func NewHeader(kind Kind, gameID uint32, turn uint16, player int, salt uint16, tag uint8, marks uint16) Header {
	return Header{signature, gameID, Version, turn, salt<<5 | uint16(player)&31, uint16(kind) | marks | uint16(tag&7)<<13}
}

// Kind of the file.
func (h Header) Kind() Kind { return Kind(h.Flags) }

// Tag of the turn, 0 to 7; an orders file has the tag of the turn it answers.
func (h Header) Tag() uint8 { return uint8(h.Flags >> 13) }

// Player is the player's number from 0 on, or Nobody.
func (h Header) Player() int { return int(int16(h.PlayerSalt<<11) >> 11) }

// Salt that starts the cipher. The top bits repeat bit 15, as in the original.
func (h Header) Salt() uint16 { return uint16(int16(h.PlayerSalt) >> 5) }

func (h Header) major() uint16 { return h.Version >> 12 }
func (h Header) minor() uint16 { return h.Version & 4064 }

func (h Header) bytes() []byte {
	b := make([]byte, 0, headerSize)
	b = binary.LittleEndian.AppendUint32(b, h.Signature)
	b = binary.LittleEndian.AppendUint32(b, h.GameID)
	for _, v := range [...]uint16{h.Version, h.Turn, h.PlayerSalt, h.Flags} {
		b = binary.LittleEndian.AppendUint16(b, v)
	}
	return b
}

func parseHeader(b []byte) (Header, error) {
	if len(b) != headerSize {
		return Header{}, errors.New("files: the file header does not have 16 bytes")
	}
	le := binary.LittleEndian
	return Header{le.Uint32(b), le.Uint32(b[4:]), le.Uint16(b[8:]), le.Uint16(b[10:]), le.Uint16(b[12:]), le.Uint16(b[14:])}, nil
}
