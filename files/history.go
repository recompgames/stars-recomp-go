package files

import (
	"fmt"

	"github.com/recompgames/stars-recomp-go/engine"
)

// ReadHistory reads what a player knew before the turn file of this year.
func ReadHistory(data []byte, universe *engine.Game, player int, t *Tables) (*engine.Game, *FileExtras, error) {
	l, err := newLoader(universe, t, player)
	if err != nil {
		return nil, nil, err
	}
	if err := l.history(data); err != nil {
		return nil, nil, err
	}
	return l.g, l.x, nil
}

func (l *loader) history(data []byte) error {
	if err := l.openGameFile(data, KindHistory); err != nil {
		return err
	}
	if err := l.next(); err != nil {
		return err
	}
	if l.b.Type != blkHistory || len(l.b.Data) != 4 {
		return fmt.Errorf("files: the history file begins with a block of type %d", l.b.Type)
	}
	l.x.historyFleets = le.Uint16(l.b.Data[2:])
	planets := int(int16(le.Uint16(l.b.Data)))
	if err := l.next(); err != nil {
		return err
	}
	for ; planets > 0; planets-- {
		p, err := l.onePlanet(true, false)
		if err != nil {
			return err
		}
		if int(p.Owner) == l.player {
			forgetOwnership(p)
			l.kept.wasOwn[p.ID] = true
		}
	}
	if l.b.Type == blkFilter {
		if len(l.b.Data) > filterSize {
			return fmt.Errorf("files: a message filter of %d bytes", len(l.b.Data))
		}
		l.x.Filter = l.b.Data
		if err := l.next(); err != nil {
			return err
		}
	}
	var ships, starbases [engine.MaxPlayers]int
	for ; l.b.Type == blkPlayer; l.nextOrStop() {
		p, n, err := l.onePlayer()
		if err != nil {
			return err
		}
		ships[n], starbases[n] = int(p.DesignCount), int(p.StarbaseDesignCount())
		l.kept.counts[n] = [3]uint16{p.PlanetCount, p.FleetAndSBCounts, uint16(p.DesignCount)}
		// The designs are counted off below; the turn file tells the numbers anew.
		p.PlanetCount, p.FleetAndSBCounts, p.DesignCount = 0, 0, 0
		p.TurnFlags &= playerTurnKept
		l.g.Players[n] = p
	}
	for owner, count := range ships {
		if err := l.readDesigns(false, owner, engine.None, count); err != nil {
			return err
		}
	}
	for owner, count := range starbases {
		if err := l.readDesigns(true, owner, engine.None, count); err != nil {
			return err
		}
	}
	for ; l.b.Type == blkScore; l.nextOrStop() {
		s, n, err := l.oneScore()
		if err != nil {
			return err
		}
		KeepScore(&l.x.ScoreHistory[n], s, l.r.Header().Turn)
	}
	for ; l.b.Type == blkNotes; l.nextOrStop() {
		l.x.Notes = append(l.x.Notes, l.b.Data...)
		if len(l.x.Notes) > mostNotes {
			return fmt.Errorf("files: more than %d bytes of notes", mostNotes)
		}
	}
	if l.stopped != nil {
		return l.stopped
	}
	// The original reads map objects here and forgets them when it reads the turn file. It never writes them.
	if err := l.mapObjectTable(true); err != nil {
		return err
	}
	l.g.MapObjects = nil
	return l.endBlock(0)
}

// WriteHistory writes the history file of the player in the header of x, which
// must be of KindHistory. g is the player's view of the game; the filter, the
// scores and the notes come from x. Players need the counts of their designs.
func WriteHistory(g *engine.Game, x *FileExtras, t *Tables) []byte {
	w, player := NewWriter(x.Header, t.Seeds), x.Header.Player()
	fleets := x.historyFleets
	if !x.kept.isRead {
		fleets = g.Players[player].FleetCount()
	}
	w.Block(blkHistory, le.AppendUint16(le.AppendUint16(nil, uint16(len(g.Planets))), fleets))
	for _, p := range g.Planets {
		if x.kept.wasOwn[p.ID] {
			p.Owner = uint16(player)
		}
		writePlanet(w, &p, false, true, &x.kept)
	}
	filter := x.Filter
	if filter == nil {
		filter = make([]byte, filterSize)
	}
	w.Block(blkFilter, filter)
	players := g.Players[:g.Header.PlayerCount]
	for n := range players {
		if n != player && players[n].RecordFlags&engine.PlayerRecordLongMask != 0 {
			p := players[n]
			if counts, ok := x.kept.counts[n]; ok {
				p.PlanetCount, p.FleetAndSBCounts, p.DesignCount = counts[0], counts[1], uint8(counts[2])
			}
			w.Block(blkPlayer, appendPlayer(nil, &p))
		}
	}
	for n := range players {
		if n != player && inFile(&players[n]) {
			writeDesigns(w, g.ShipDesigns[n][:], n, false, &x.kept, t)
		}
	}
	for n := range players {
		if n != player && inFile(&players[n]) {
			writeDesigns(w, g.StarbaseDesigns[n][:], n, false, &x.kept, t)
		}
	}
	oldest := uint16(0)
	if x.Header.Turn > 100 {
		oldest = x.Header.Turn - 100
	}
	for n := range players {
		for _, s := range x.ScoreHistory[n] {
			if s.Rank >= oldest {
				w.Block(blkScore, appendStruct(nil, s))
			}
		}
	}
	if notes := x.Notes; len(notes) > 2 { // 2 is the size of notes without anything in them
		for ; len(notes) > maxBlock; notes = notes[maxBlock:] {
			w.Block(blkNotes, notes[:maxBlock])
		}
		w.Block(blkNotes, notes)
	}
	w.Block(blkEnd, nil)
	return w.Bytes()
}
