package turn

import (
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

// rateDesigns gives the designs of a player the ratings that the scanners need while the files are written.
func (y *year) rateDesigns(player uint16) {
	for n := range y.StarbaseDesigns[player] {
		if d := &y.StarbaseDesigns[player][n]; !d.IsFree() {
			cloak, _ := y.DesignCloakPercent(d, player)
			d.Rating = uint32(100-cloak) * uint32(100-cloak)
		}
	}
	for n := range y.ShipDesigns[player] {
		if d := &y.ShipDesigns[player][n]; !d.IsFree() {
			d.Rating = y.DesignScannerRanges(d, player).Pack()
			if !y.DesignUsable(d, player) {
				d.Flags |= oldTechnology
			}
		}
	}
}

// writeFiles makes the new files: one for each player, then that of the host.
func (y *year) writeFiles(orders []*files.Orders) *Result {
	const tagMask = 14
	y.Header.Flags81 = y.Header.Flags81&^tagMask | uint8(y.Random.Below(8))<<1
	y.trace("random_below")
	r := &Result{Turns: make([][]byte, y.Header.PlayerCount)}
	for player := range y.Header.PlayerCount {
		file := y.turnFile(player)
		fromFile := int(player) < len(orders) && orders[player] != nil && !(y.Header.Options()&engine.GameTutorial != 0 && player == 0) // those of the tutorial are in the program
		if !fromFile && int(player) < len(y.opt.OldTurns) {
			file = addYear(y.opt.OldTurns[player], file)
		}
		r.Turns[player] = file
		y.markWhatPlayerSees(host) // so the ships of the others are counted in the next files
		y.trace("write_game_file")
	}
	r.Host = y.hostFile()
	y.trace("write_game_file")
	return r
}

func (y *year) hostFile() []byte {
	y.markWhatPlayerSees(host)
	file := files.WriteHost(y.Game, &files.FileExtras{Header: y.fileHeader(files.KindHost, files.Nobody), Password: y.opt.HostPassword}, y.tables)
	y.markWhatPlayerSees(host)
	return file
}

// addYear puts a year behind those that are in a turn file already.
func addYear(old, year []byte) []byte {
	const flagsAt = 2 + 14 // the high byte is behind it; the header is not ciphered
	if len(old) <= flagsAt+1 {
		return year
	}
	file := slices.Concat(old, year)
	file[flagsAt+1] |= files.FlagHasYears >> 8
	return file
}

func (y *year) fileHeader(kind files.Kind, player int) files.Header {
	const salts = 2000
	salt, marks := y.Random.Below(salts)+uint16(y.opt.Tick), y.opt.Marks
	if kind == files.KindHost && y.gameOver {
		marks |= files.FlagGameOver
	}
	return files.NewHeader(kind, y.Header.GameID, y.Header.Turn, player, salt, y.Header.Flags81>>1&7, marks)
}

func (y *year) turnFile(player uint16) []byte {
	y.markWhatPlayerSees(player)
	y.updateOrders(player)
	v := &viewer{year: y, player: player, bit: playerBit(player)}
	x := &files.FileExtras{GameOver: y.gameOver}
	for _, c := range y.comments {
		toAll, author := c.To == 0 && c.From != player, &y.Players[c.From]
		if toAll || c.To == player+1 {
			x.Comments = append(x.Comments, c)
			if toAll || author.StatusFlags&engine.PlayerStatusInFile == 0 {
				v.showNames(c.From)
			}
		}
	}
	for _, m := range y.messages {
		if m.Player != player || m.ID == deletedMessage {
			continue
		}
		x.Messages = append(x.Messages, m.Message)
		planet := m.Subject
		switch m.ID { // the planets that changed hands go into the file
		case msgColonistsLeft, msgInvaded, msgColonistsDied:
		case msgBombedEmpty:
			planet = m.Values[1]
		default:
			continue
		}
		if p := y.PlanetByID(planet); p != nil {
			v.showPlanet(p, levelSeen)
		}
	}
	x.Header = y.fileHeader(files.KindTurn, int(player))
	for _, b := range y.battles {
		if head, tokens, _, err := b.Decode(); err == nil && head.Players&v.bit != 0 {
			x.Battles = append(x.Battles, b)
			v.showBattle(&head, tokens)
		}
	}
	return files.WriteTurn(y.Game, x, y.tables)
}

// showBattle: the player knows the designs of all who fought, and the fleets that are left.
func (v *viewer) showBattle(head *engine.BattleRecord, tokens []engine.BattleToken) {
	for other := range v.Header.PlayerCount {
		if other != v.player && head.Players&playerBit(other) != 0 {
			v.showPlayer(other)
		}
	}
	for n := range tokens {
		t := &tokens[n]
		owner := uint16(t.Owner)
		if owner == v.player {
			continue
		}
		if t.Kind == tokenStarbase {
			d := &v.StarbaseDesigns[owner][t.DesignSlot-engine.StarbaseDesignBase]
			v.showStarbaseDesign(owner, d)
			d.Version = engine.CurrentRecordVersion
			continue
		}
		v.showPlayer(owner)
		d := &v.ShipDesigns[owner][t.DesignSlot]
		d.Flags |= goesIntoFile
		d.Version = engine.CurrentRecordVersion
		f := v.FleetByID(t.ObjectID)
		if f == nil || f.Flags&engine.FleetEmpty != 0 {
			continue
		}
		if f.Flags&goesIntoFile == 0 { // unlike showFleet this neither marks all designs nor the heading
			f.Flags |= goesIntoFile
			f.Version = 0
			v.Players[owner].AddFleets(1)
		}
		f.Version = max(f.Version, levelSeen)
	}
	if head.PlanetID != engine.None {
		v.showPlanet(v.PlanetByID(head.PlanetID), planetVisited)
	}
}

// updateOrders brings the orders of a player's fleets up to date with what the player sees now.
func (y *year) updateOrders(player uint16) {
	for n := 0; n < len(y.Fleets); n++ {
		f := y.Fleets[n]
		if f.Flags&engine.FleetEmpty != 0 || f.Owner != player {
			continue
		}
		if f.ShipCount == [engine.ShipDesignsPerPlayer]uint16{} {
			f.Flags |= engine.FleetEmpty
			continue
		}
		here := &f.Waypoints[0]
		if here.TargetKind() == engine.WaypointFleet {
			y.aimAtPlace(here, 0)
		}
		if here.Task() == engine.TaskNone && len(f.Waypoints) > 1 && f.Waypoints[1].Task() == engine.TaskPatrol {
			here.SetTask(engine.TaskPatrol) // the patrol begins on the way there
			here.SetPatrolWarp(f.Waypoints[1].PatrolWarp())
			here.SetPatrolRange(f.Waypoints[1].PatrolRange())
		}
		y.patrol(player, f)
		if f.Waypoints[0].Task() == engine.TaskTransport {
			continue
		}
		for k := 1; k < len(f.Waypoints); k++ {
			switch w := &f.Waypoints[k]; w.TargetKind() {
			case engine.WaypointMapObject:
				y.checkObjectTarget(player, f, w, uint16(k))
			case engine.WaypointFleet:
				y.checkFleetTarget(player, f, w, uint16(k))
			}
		}
	}
}

func aimWaypoint(w *engine.Waypoint, kind, id uint16) {
	w.Flags = w.Flags&^engine.WaypointTargetMask | kind
	w.TargetID = id
}

// aimAtPlace aims a waypoint at the planet that is where it is, or at that place in space.
func (y *year) aimAtPlace(w *engine.Waypoint, idInSpace uint16) {
	aimWaypoint(w, engine.WaypointSpace, idInSpace)
	if id := slices.Index(y.Positions, engine.Point{X: w.X, Y: w.Y}); id >= 0 {
		aimWaypoint(w, engine.WaypointPlanet, uint16(id))
	}
}

// checkObjectTarget: a waypoint at something that the player does not see any more becomes a place in space.
func (y *year) checkObjectTarget(player uint16, f *engine.Fleet, w *engine.Waypoint, k uint16) {
	const lostWormhole, lostTrader, lostMinefield = 248, 272, 273
	if m := y.MapObjectByID(w.TargetID); m != nil {
		v := &viewer{year: y, player: player, bit: playerBit(player)}
		if m.Kind() == engine.KindPacket || v.seesObject(m) {
			return
		}
		message := uint16(lostMinefield)
		switch m.Kind() {
		case engine.KindWormhole:
			message = lostWormhole
		case engine.KindTrader:
			message = lostTrader
		}
		y.send(f.Owner, message, f.ID|aboutTheFleet, f.ID)
	}
	aimWaypoint(w, engine.WaypointSpace, k)
}

// checkFleetTarget: a waypoint at a fleet that is gone or out of sight stays where the fleet was seen last.
func (y *year) checkFleetTarget(player uint16, f *engine.Fleet, w *engine.Waypoint, k uint16) {
	const fleetIsGone, lostAtPlanet, lostInSpace = 40, 41, 42
	keptPlace := w.Flags&engine.WaypointKeepsPlace != 0
	w.Flags &^= engine.WaypointKeepsPlace
	message, value := uint16(fleetIsGone), w.TargetID
	if target := y.FleetByID(w.TargetID); target != nil && target.Flags&engine.FleetEmpty == 0 {
		if target.Flags&goesIntoFile != 0 {
			return
		}
		message, value = lostInSpace, 0
		if target.PlanetID != engine.None && !keptPlace {
			message, value = lostAtPlanet, target.PlanetID
		}
	}
	y.send(player, message, f.ID|aboutTheFleet, f.ID, value)
	y.aimAtPlace(w, k)
}
