package files

import "github.com/recompgames/stars-recomp-go/engine"

// ReadHost reads a host file. universe is what ReadUniverse gave. Mass, armor
// and cost of the designs are worked out with the technology of their owners.
func ReadHost(data []byte, universe *engine.Game, t *Tables) (*engine.Game, *FileExtras, error) {
	l, err := newLoader(universe, t, Nobody)
	if err != nil {
		return nil, nil, err
	}
	if err := l.openGameFile(data, KindHost); err != nil {
		return nil, nil, err
	}
	l.takeTag(l.x.Header, l.x.Header.Turn)
	l.begin(l.x.Header, l.x.Header.Turn)
	l.x.GameOver = l.x.Header.Flags&FlagGameOver != 0
	if err := l.readYear(); err != nil {
		return nil, nil, err
	}
	return l.g, l.x, nil
}

// WriteHost writes the host file with the header of x. It writes what is marked,
// see WriteTurn; for the host that is everything.
func WriteHost(g *engine.Game, x *FileExtras, t *Tables) []byte { return writeYear(g, x, t) }

// out writes one year of a game.
type out struct {
	w      *Writer
	g      *engine.Game
	x      *FileExtras
	t      *Tables
	player int
}

func writeYear(g *engine.Game, x *FileExtras, t *Tables) []byte {
	o := &out{NewWriter(x.Header, t.Seeds), g, x, t, x.Header.Player()}
	isHost := o.player == Nobody
	players := g.Players[:g.Header.PlayerCount]
	if !isHost {
		for _, b := range x.Battles {
			b.write(o.w)
		}
	}
	o.players(players)
	if isHost && x.Password != 0 {
		o.w.Block(blkPassword, le.AppendUint32(nil, x.Password))
	}
	if !isHost {
		writeMessages(o.w, x.Messages, x.Comments)
	}
	for n := range g.Planets {
		if g.Planets[n].Flags&goesIntoFile != 0 {
			o.planet(g.Planets[n])
		}
	}
	for n := range players {
		if inFile(&players[n]) {
			writeDesigns(o.w, g.ShipDesigns[n][:], n, true, &x.kept, t)
		}
	}
	for _, f := range g.Fleets {
		if f.Flags&goesIntoFile != 0 {
			o.fleet(f)
		}
	}
	for n := range players {
		if inFile(&players[n]) {
			writeDesigns(o.w, g.StarbaseDesigns[n][:], n, true, &x.kept, t)
		}
	}
	if !isHost && len(g.Scores) != 0 {
		for n := range players {
			if showsScore(g, o.player, n, x.GameOver) {
				o.w.Block(blkScore, appendStruct(nil, g.Scores[n]))
			}
		}
	}
	o.mapObjects()
	for n := range players {
		for k := range g.BattlePlans[n] {
			if isHost || n == o.player {
				o.w.Block(blkBattlePlan, appendBattlePlan(nil, &g.BattlePlans[n][k]))
			}
		}
	}
	o.w.Block(blkEnd, le.AppendUint16(nil, x.Header.Turn))
	return o.w.Bytes()
}

func inFile(p *engine.Player) bool { return p.StatusFlags&engine.PlayerStatusInFile != 0 }

// players writes the records with the numbers of what this file holds, whatever the game counts.
func (o *out) players(players []engine.Player) {
	var fleets [engine.MaxPlayers]uint16
	planets := 0
	for _, f := range o.g.Fleets {
		if f.Flags&goesIntoFile != 0 {
			fleets[f.Owner]++
		}
	}
	for n := range o.g.Planets {
		if o.g.Planets[n].Flags&goesIntoFile != 0 {
			planets++
		}
	}
	for n := range players {
		if !inFile(&players[n]) && !players[n].IsOut() {
			continue
		}
		p := players[n]
		p.PlanetCount = 0
		if n == max(o.player, 0) { // in the host file the first player has all planets
			p.PlanetCount = uint16(planets)
		}
		p.DesignCount = uint8(markedDesigns(o.g.ShipDesigns[n][:]))
		p.FleetAndSBCounts = fleets[n] | uint16(markedDesigns(o.g.StarbaseDesigns[n][:]))<<engine.PlayerStarbaseCountShift
		if p.IsOut() || o.player != Nobody && players[o.player].PrimaryTrait() == engine.TraitClaimAdjuster {
			p.RecordFlags |= engine.PlayerRecordLongMask
		}
		if flags, ok := o.x.kept.turnFlags[n]; ok {
			p.TurnFlags = flags
		}
		o.w.Block(blkPlayer, appendPlayer(nil, &p))
	}
}

// planet writes a planet and its queue. What is known at level 2 is written as level 3, without the starbase.
func (o *out) planet(p engine.Planet) {
	whole := p.InfoLevel == engine.InfoLevelEverything
	if p.InfoLevel == 2 {
		p.InfoLevel = wellKnown
		p.Flags &^= engine.PlanetHasStarbase
	}
	writePlanet(o.w, &p, whole, false, &o.x.kept)
	if whole && p.Queue != nil {
		o.w.Block(blkQueue, appendQueue(nil, p.Queue))
	}
}

// showsScore: the own score, that of a player who is out, and all when the game
// is over, or from the 20th year on when scores are public.
func showsScore(g *engine.Game, player, other int, over bool) bool {
	return over || other == player || g.Players[other].IsOut() || g.Header.Options()&engine.GamePublicScores != 0 && g.Header.Turn >= 20
}

func (o *out) mapObjects() {
	var shown []*engine.MapObject
	for _, m := range o.g.MapObjects {
		if o.player == Nobody || seesObject(o.player, m) || m.Kind() == engine.KindMinefield && int(m.Owner()) == o.player {
			shown = append(shown, m)
		}
	}
	if len(shown) == 0 {
		return
	}
	o.w.Block(blkMapObject, le.AppendUint16(nil, uint16(len(shown))))
	for _, m := range shown {
		record := *m
		if turn, ok := o.x.kept.objectTurn[m.IDKind]; ok {
			record.Turn = turn
		}
		o.w.Block(blkMapObject, appendStruct(nil, record))
	}
}

func seesObject(player int, m *engine.MapObject) bool {
	switch m.Kind() {
	case engine.KindMinefield:
		return *m.SeenByMask()>>player&1 != 0
	case engine.KindPacket:
		return *m.PacketTarget()&engine.PacketSeen != 0
	case engine.KindTrader:
		return *m.TraderMotion()&engine.TraderSeen != 0
	}
	return *m.WormholeState()&engine.WormholeSeen != 0
}
