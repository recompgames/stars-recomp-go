package files

import "errors"

// Numbers of the original's texts about files.
const (
	MsgBadUniverse     = 0
	MsgBadOrders       = 1
	MsgBadHistory      = 2
	MsgDamaged         = 3
	MsgCannotOpen      = 4
	MsgNotAGame        = 13
	MsgLogFull         = 16
	MsgInUse           = 21 // a question: open it anyway?
	MsgOtherTurn       = 28
	MsgOtherGame       = 29
	MsgFromTheFuture   = 30
	MsgNewerVersion    = 698
	MsgOlderVersion    = 1220
	NoMessage          = -1 // accepted, or refused without a word
	RefusedNotTurnedIn = -2 // refused without a word: the player has not turned in
)

// Want says which file is expected.
type Want struct {
	Kind   Kind
	Player int    // Nobody for the host's file
	GameID uint32 // 0 when no game is known yet: any game is accepted
	Turn   uint16 // 0 at the start: the file's turn is accepted
	Tag    uint8

	Tutorial         bool // GAME_TUTORIAL: orders with another tag are accepted
	FromProgram      bool // ReadOrders: the file is from TutorialOrders, only its game and turn are checked
	Hosting          bool // a host opens the file, so its mark "in use" does not matter
	MakingTurns      bool // only files that were turned in are accepted, whatever their kind
	AcceptUnfinished bool // also while turns are made
	LastYear         bool // CheckFile: the turn counts that a file with several years ends with
	StrictEnd        bool // CheckFile: test the type and the size of the last block (the original is content with one)
}

func checkVersion(h Header) int {
	// QUIRK: 2624 (version 2.82) is refused as older, not as newer.
	switch major, minor := h.major(), h.minor(); {
	case major == 2 && minor >= 1568 && minor < 2624:
		return NoMessage
	case major > 2 || major == 2 && minor > 2624:
		return MsgNewerVersion
	}
	return MsgOlderVersion
}

// CheckHeader makes the checks of the original when it opens a file, in its
// order. It answers with the number of the message to show and whether the file
// may be used. When Want.Turn is 0 the caller takes turn and tag from the header.
func CheckHeader(h Header, want Want) (messageNumber int, ok bool) {
	if m := checkVersion(h); m != NoMessage {
		return m, false
	}
	switch {
	case h.Player() != want.Player:
		return MsgDamaged, false
	case want.GameID == 0:
		return NoMessage, true
	case h.GameID != want.GameID:
		return MsgOtherGame, false
	case want.Kind == KindHistory, want.Turn == 0 && h.Turn != 0:
		return NoMessage, true
	case h.Turn != want.Turn:
		return MsgOtherTurn, false
	case want.Kind == KindHost && !want.Hosting && h.Flags&FlagInUse != 0:
		return MsgInUse, false
	case h.Flags&FlagTurnedIn == 0 && want.MakingTurns && !want.AcceptUnfinished:
		return RefusedNotTurnedIn, false
	case want.Kind == KindOrders && !want.Tutorial && h.Tag() != want.Tag:
		return MsgOtherGame, false
	}
	return NoMessage, true
}

// CheckFile is CheckHeader for a whole file. With LastYear the header that it
// answers has the turn of the last year in the file.
func CheckFile(data []byte, seeds Seeds, want Want) (h Header, messageNumber int, ok bool) {
	r, err := NewReader(data, seeds)
	if err != nil {
		return h, MsgDamaged, false
	}
	b, err := r.Next()
	h = r.Header()
	if b.Type != blkFileHeader {
		if err == nil || errors.Is(err, errNoHeader) {
			return h, MsgNotAGame, false
		}
		return h, MsgDamaged, false
	}
	first := h
	if want.LastYear && want.GameID != 0 && h.GameID == want.GameID && want.Kind != KindHistory && h.Flags&FlagHasYears != 0 &&
		checkVersion(h) == NoMessage && h.Player() == want.Player {
		if len(r.data) < 4 {
			return h, MsgDamaged, false
		}
		r.data = r.data[len(r.data)-4:]
		end, err := r.Next()
		switch {
		case err != nil:
			return h, MsgDamaged, false
		// QUIRK: one of the two is enough for the original.
		case end.Type != blkEnd && len(end.Data) != 2, want.StrictEnd && end.Type != blkEnd:
			return h, NoMessage, false
		case len(end.Data) < 2:
			return h, MsgDamaged, false
		}
		first.Turn = uint16(end.Data[0]) | uint16(end.Data[1])<<8
	}
	messageNumber, ok = CheckHeader(first, want)
	return first, messageNumber, ok
}
