package files

import (
	"errors"
	"io"

	"github.com/recompgames/stars-recomp-go/engine"
)

// ErrHistoryCut: the history file ends too early, and the game cannot be opened.
var ErrHistoryCut = errors.New("files: the history file is cut off")

var errNoPlayer = errors.New("files: the turn file belongs to no player")

// ReadTurn reads the turn file of a player. history is the player's history
// file, or nil. Without one, or with one that belongs to something else or has wrong
// content (FileExtras.BadHistory), the player only forgets; one that is cut off is ErrHistoryCut.
// A file with several years is read year after year: messages and battles of all
// years stay, and the rest is that of the last year.
func ReadTurn(data []byte, universe *engine.Game, history []byte, t *Tables) (*engine.Game, *FileExtras, error) {
	r, err := NewReader(data, t.Seeds)
	if err != nil {
		return nil, nil, err
	}
	if _, err := r.Next(); err != nil {
		return nil, nil, err
	}
	player := r.Header().Player()
	if player == Nobody {
		return nil, nil, errNoPlayer
	}
	l, err := newLoader(universe, t, player)
	if err != nil {
		return nil, nil, err
	}
	if history != nil {
		if err := l.history(history); err != nil {
			// The original says nothing about a file that is not a history file of this game.
			bad := l.x.Header != (Header{}) // its header was accepted
			if bad && errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, nil, ErrHistoryCut
			}
			l, _ = newLoader(universe, t, player)
			l.x.BadHistory = bad
			history = nil
		}
	}
	if err := l.openGameFile(data, KindTurn); err != nil {
		return nil, nil, err
	}
	l.resetKept()
	h := l.r.Header()
	turn := h.Turn
	if h.Flags&FlagHasYears != 0 {
		// QUIRK: the original takes the turn from the end of the file, and so
		// reads the first year as if it were the last.
		end := data[len(data)-min(4, len(data)):]
		if le.Uint16(end) != 2 {
			return nil, nil, errors.New("files: the turn file has no end")
		}
		turn = le.Uint16(end[2:])
	}
	merged := history != nil
	// QUIRK: the tag stays that of the first year, so the host refuses the orders for the last one unless it
	// has the same tag by chance. client.Open corrects that.
	l.takeTag(h, turn)
	for l.begin(h, turn); ; l.begin(h, h.Turn) {
		if err := l.readYear(); err != nil {
			return nil, nil, err
		}
		l.x.Years++
		if !l.r.nextIsHeader() {
			break
		}
		if err := l.nextYear(); err != nil {
			return nil, nil, err
		}
		merged, h = true, l.r.Header()
		l.beginNextYear()
	}
	l.countPlanets()
	if merged {
		l.x.Forget() // what was kept fits only a file that has nothing else in it
	}
	return l.g, l.x, nil
}

// countPlanets counts the planets of each player, those too that only the history tells of.
func (l *loader) countPlanets() {
	for n := range l.g.Players {
		l.g.Players[n].PlanetCount = 0
	}
	for n := range l.g.Planets {
		if p := &l.g.Planets[n]; p.Owner != engine.None {
			l.g.Players[p.Owner].PlanetCount++
		} else {
			p.Flags &^= engine.PlanetHasStarbase
		}
	}
}

func (l *loader) nextYear() error {
	l.next() // nextIsHeader saw the whole header
	if h := l.r.Header(); h.GameID != l.g.Header.GameID || h.Player() != l.player || h.Kind() != KindTurn {
		return errors.New("files: a year in the file belongs to another game")
	}
	return nil
}

// ReadTurnYears reads each year of a turn file by itself, without what the years
// before it told. Writing them one after the other gives the file again.
func ReadTurnYears(data []byte, universe *engine.Game, t *Tables) ([]*engine.Game, []*FileExtras, error) {
	var games []*engine.Game
	var extras []*FileExtras
	for {
		r, err := NewReader(data, t.Seeds)
		if err != nil {
			return nil, nil, err
		}
		if _, err = r.Next(); err != nil {
			return nil, nil, err
		}
		h := r.Header()
		if h.Player() == Nobody {
			return nil, nil, errNoPlayer
		}
		l, err := newLoader(universe, t, h.Player())
		if err != nil {
			return nil, nil, err
		}
		if err := l.openGameFile(data, KindTurn); err != nil {
			return nil, nil, err
		}
		l.takeTag(h, h.Turn)
		l.begin(h, h.Turn)
		if err := l.readYear(); err != nil {
			return nil, nil, err
		}
		games, extras = append(games, l.g), append(extras, l.x)
		if !l.r.nextIsHeader() {
			return games, extras, nil
		}
		data = data[len(data)-l.r.Rest():]
	}
}

// WriteTurn writes a turn file, or a year that is put behind those in one, with
// the header of x. What goes into it is marked in the game, as by the original:
// bit 0 of the flags of planets, fleets and designs, PlayerStatusInFile, the
// "seen" bits of map objects; InfoLevel and Version say how much is told.
func WriteTurn(g *engine.Game, x *FileExtras, t *Tables) []byte { return writeYear(g, x, t) }
