package files

import (
	"errors"
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
)

const (
	goesIntoFile = 1 // of the flags of planets, fleets and designs
	mostYears    = 101
	mostNotes    = 8096
	hasYear      = 1 << 15 // of ScoreRecord.IDFlags in a history: Rank is the year
	filterSize   = 49      // bytes with a bit for each message
)

// FileExtras is what is in a file and not in the state of the game.
type FileExtras struct {
	Header   Header
	Password uint32 // host file: the host's password as a hash, 0 for none

	Battles  []Battle  // turn file: the battles the player took part in
	Messages []Message // turn file
	Comments []Comment // turn file: from other players
	GameOver bool      // turn file: the scores of all players are shown

	// The planets that the player sees for the first time, for the messages that
	// the original makes about them.
	NewPlanets []NewPlanet
	Years      int  // turn file: how many years it holds
	BadHistory bool // the history file is damaged: MsgBadHistory is to be shown

	// These three are in the history file.
	ScoreHistory [engine.MaxPlayers][]engine.ScoreRecord // sorted by year, which is in Rank
	Filter       []byte                                  // a bit for each message that the player hides
	Notes        []byte                                  // of a computer player

	historyFleets uint16 // a number in the history file that only says how much room to make
	kept          kept
}

// kept is what a reader takes out of the records or changes, as the original
// does, so that a file that was read can be written again as it was. It is empty
// in extras that a program makes for a new file.
type kept struct {
	isRead     bool // the masses of the fleets of others are in Fleet.Damage
	updated    map[uint16]bool
	noRepair   map[uint16]bool
	route      map[uint16]bool // a record tells of a route that is not in it
	keepsPlace map[[2]int]bool // fleet id and waypoint
	turnFlags  map[int]uint16
	objectTurn map[uint16]uint16
	picture    map[[2]int]uint8  // owner and number of a design: a picture that did not fit the hull
	strength   map[[2]int]uint16 // the same: armor, or mass of a record that is not full, as the record had it
	counts     map[int][3]uint16 // the counts of the players in the history file
	wasOwn     map[uint16]bool   // planets in the history file that were the player's own
}

// Forget makes the extras of a file that was read fit for a new file.
func (x *FileExtras) Forget() { x.kept = kept{} }

// loader reads the files of a game into g and x. b is the block to look at next.
type loader struct {
	r      *Reader
	b      Block
	t      *Tables
	g      *engine.Game
	x      *FileExtras
	player int
	turn   uint16
	kept   *kept

	stopped                 error
	planetsLeft, fleetsLeft int // records that follow, as the players' records say
}

func (l *loader) next() (err error) {
	l.b, err = l.r.Next()
	return err
}

// nextOrStop is next in the head of a loop; the error stays in stopped.
func (l *loader) nextOrStop() {
	if l.stopped = l.next(); l.stopped != nil {
		l.b = Block{}
	}
}

func (l *loader) open(data []byte, kind Kind) error {
	var err error
	if l.r, err = NewReader(data, l.t.Seeds); err != nil {
		return err
	}
	if err = l.next(); err != nil {
		return err
	}
	h := l.r.Header()
	if m := checkVersion(h); m != NoMessage {
		return fmt.Errorf("files: the version %d of the file is not supported (message %d)", h.Version, m)
	}
	if h.Kind() != kind {
		return fmt.Errorf("files: a file of kind %d, not %d", h.Kind(), kind)
	}
	return nil
}

// newLoader starts with the planets and the settings of the universe.
func newLoader(universe *engine.Game, t *Tables, player int) (*loader, error) {
	if n := universe.Header.PlayerCount; n == 0 || n > engine.MaxPlayers || player >= int(n) {
		return nil, fmt.Errorf("files: player %d of %d", player, n)
	}
	g := &engine.Game{Data: t.Data, Header: universe.Header, Positions: universe.Positions, PlanetNames: universe.PlanetNames}
	l := &loader{t: t, g: g, x: new(FileExtras), player: player}
	l.resetKept()
	for n := range g.ShipDesigns {
		freeDesigns(g.ShipDesigns[n][:])
		freeDesigns(g.StarbaseDesigns[n][:])
	}
	return l, nil
}

func (l *loader) resetKept() {
	l.kept = &l.x.kept
	*l.kept = kept{true, map[uint16]bool{}, map[uint16]bool{}, map[uint16]bool{}, map[[2]int]bool{}, map[int]uint16{}, map[uint16]uint16{}, map[[2]int]uint8{}, map[[2]int]uint16{}, map[int][3]uint16{}, map[uint16]bool{}}
}

func (l *loader) openGameFile(data []byte, kind Kind) error {
	if err := l.open(data, kind); err != nil {
		return err
	}
	h := l.r.Header()
	if h.GameID != l.g.Header.GameID {
		return errors.New("files: the file belongs to another game")
	}
	if h.Player() != l.player {
		return fmt.Errorf("files: the file is of player %d, not %d", h.Player(), l.player)
	}
	l.x.Header = h
	return nil
}

// takeTag takes the tag of the turn from the first header of a file (take_game_flags). In the first turn that
// of the universe file stays.
func (l *loader) takeTag(h Header, turn uint16) {
	if turn != 0 || h.Flags&FlagHasYears != 0 {
		l.g.Header.Flags81 = l.g.Header.Flags81&^14 | h.Tag()<<1
	}
}

func (l *loader) begin(h Header, turn uint16) {
	l.x.Header, l.turn = h, turn
	l.g.Header.Turn = turn
}

// readYear reads one year: all blocks from the one behind the header to the end block.
func (l *loader) readYear() error {
	if err := l.next(); err != nil {
		return err
	}
	for _, read := range []func() error{l.battles, l.players, l.messages, l.planets, l.shipDesigns, l.fleets, l.starbaseDesigns, l.scores, l.mapObjects, l.battlePlans} {
		if err := read(); err != nil {
			return err
		}
	}
	return l.endBlock(2)
}

func (l *loader) endBlock(size int) error {
	if l.b.Type != blkEnd || len(l.b.Data) != size {
		return fmt.Errorf("files: block of type %d with %d bytes where the file should end", l.b.Type, len(l.b.Data))
	}
	return nil
}

func (l *loader) players() error {
	planets, fleets := 0, 0
	for l.b.Type == blkPlayer {
		p, n, err := l.onePlayer()
		if err != nil {
			return err
		}
		planets += int(p.PlanetCount)
		fleets += int(p.FleetCount())
		p.PlanetCount = 0
		p.FleetAndSBCounts &^= engine.PlayerFleetCountMask
		if l.kept.turnFlags[n] = p.TurnFlags; p.TurnFlags&^playerTurnKept != 0 {
			p.TurnFlags &= playerTurnKept
		}
		l.g.Players[n] = p
		if err := l.next(); err != nil {
			return err
		}
	}
	l.planetsLeft, l.fleetsLeft = planets, fleets
	if l.player == Nobody && l.b.Type == blkPassword {
		c := cursor{b: l.b.Data}
		l.x.Password = c.u32()
		if err := c.end("the password"); err != nil {
			return err
		}
		return l.next()
	}
	return nil
}

func (l *loader) onePlayer() (engine.Player, int, error) {
	p, err := readPlayer(l.b.Data, l.r.Header().Version)
	if err == nil && uint16(p.PlayerID) >= l.g.Header.PlayerCount {
		err = fmt.Errorf("files: player %d of %d", p.PlayerID, l.g.Header.PlayerCount)
	}
	return p, int(p.PlayerID), err
}

// onePlanet reads a record into its place; the table is sorted by id once there is one.
func (l *loader) onePlanet(fromHistory, merge bool) (*engine.Planet, error) {
	if l.b.Type != blkPlanet && (fromHistory || l.b.Type != blkPlanetFull) {
		return nil, fmt.Errorf("files: block of type %d in place of a planet", l.b.Type)
	}
	id, err := l.planetID(l.b)
	if err != nil {
		return nil, err
	}
	n, known := len(l.g.Planets), false
	if merge {
		n, known = slices.BinarySearchFunc(l.g.Planets, id, func(p engine.Planet, id uint16) int { return int(p.ID) - int(id) })
	} else if n > 0 && l.g.Planets[n-1].ID >= id {
		return nil, fmt.Errorf("files: planet %d behind planet %d", id, l.g.Planets[n-1].ID)
	}
	if !known {
		l.g.Planets = slices.Insert(l.g.Planets, n, engine.Planet{})
	}
	p := &l.g.Planets[n]
	if err := l.readPlanet(l.b, p, fromHistory, known); err != nil {
		return nil, err
	}
	return p, l.next()
}

func (l *loader) planets() error {
	merge := len(l.g.Planets) != 0
	for ; l.planetsLeft > 0; l.planetsLeft-- {
		p, err := l.onePlanet(false, merge)
		if err != nil {
			return err
		}
		if p.Owner != engine.None {
			l.g.Players[p.Owner].PlanetCount++
		}
		if l.b.Type != blkQueue {
			continue
		}
		if p.Queue, err = readQueue(l.b.Data); err != nil {
			return err
		}
		if err := l.next(); err != nil {
			return err
		}
	}
	return nil
}

func readQueue(b []byte) ([]engine.ProdItem, error) {
	if len(b)%4 != 0 {
		return nil, fmt.Errorf("files: a production queue with %d bytes", len(b))
	}
	queue := make([]engine.ProdItem, len(b)/4)
	for n := range queue {
		queue[n] = engine.ProdItem(le.Uint32(b[4*n:]))
	}
	return queue, nil
}

func appendQueue(rec []byte, queue []engine.ProdItem) []byte {
	for _, item := range queue {
		rec = le.AppendUint32(rec, uint32(item))
	}
	return rec
}

// keepsDesigns: a player who is out of the game loses the designs, in the host file too. The original keeps them
// while it makes turns, but it loads the host file before it notes that it does.
func (l *loader) keepsDesigns(owner int) bool {
	return owner == l.player || !l.g.Players[owner].IsOut()
}

// builder is the player whose technology counts for the designs of owner: the host reckons with that of each,
// a player with that of the own ones only.
func (l *loader) builder(owner int) uint16 {
	if l.player == Nobody || l.player == owner {
		return uint16(owner)
	}
	return engine.None
}

func (l *loader) shipDesigns() error {
	for owner := range l.g.Players[:l.g.Header.PlayerCount] {
		p := &l.g.Players[owner]
		if owner == l.player {
			freeDesigns(l.g.ShipDesigns[owner][:])
		} else if p.StatusFlags&engine.PlayerStatusInFile == 0 {
			continue
		}
		if err := l.readDesigns(false, owner, l.builder(owner), int(p.DesignCount)); err != nil {
			return err
		}
	}
	for owner := range l.g.Players[:l.g.Header.PlayerCount] {
		l.g.Players[owner].DesignCount = uint8(countDesigns(l.g.ShipDesigns[owner][:], l.keepsDesigns(owner)))
	}
	return nil
}

func (l *loader) starbaseDesigns() error {
	for owner := range l.g.Players[:l.g.Header.PlayerCount] {
		if p := &l.g.Players[owner]; p.StatusFlags&engine.PlayerStatusInFile != 0 {
			if err := l.readDesigns(true, owner, l.builder(owner), int(p.StarbaseDesignCount())); err != nil {
				return err
			}
		}
	}
	for owner := range l.g.Players[:l.g.Header.PlayerCount] {
		count := countDesigns(l.g.StarbaseDesigns[owner][:], l.keepsDesigns(owner))
		p := &l.g.Players[owner]
		p.FleetAndSBCounts = p.FleetCount() | uint16(count)<<engine.PlayerStarbaseCountShift
	}
	return nil
}

func (l *loader) fleets() error {
	l.g.Fleets = nil
	for ; l.fleetsLeft > 0; l.fleetsLeft-- {
		f, err := l.readFleet()
		if err != nil {
			return err
		}
		if n := len(l.g.Fleets); n > 0 && l.g.Fleets[n-1].ID >= f.ID {
			return fmt.Errorf("files: fleet %d behind fleet %d", f.ID, l.g.Fleets[n-1].ID)
		}
		l.g.Fleets = append(l.g.Fleets, f)
		l.g.Players[f.Owner].AddFleets(1)
	}
	return nil
}

func (l *loader) oneScore() (engine.ScoreRecord, int, error) {
	var s engine.ScoreRecord
	err := readStruct(l.b.Data, &s, "a score")
	n := int(s.IDFlags & engine.ScorePlayerMask)
	if err == nil && n >= int(l.g.Header.PlayerCount) {
		err = fmt.Errorf("files: score of player %d", n)
	}
	return s, n, err
}

func (l *loader) scores() error {
	for l.b.Type == blkScore {
		s, n, err := l.oneScore()
		if err != nil {
			return err
		}
		if len(l.g.Scores) == 0 {
			l.g.Scores = make([]engine.ScoreRecord, l.g.Header.PlayerCount)
		}
		l.g.Scores[n] = s
		if !showsScore(l.g, l.player, n, false) {
			l.x.GameOver = true
		}
		KeepScore(&l.x.ScoreHistory[n], s, l.turn)
		if err := l.next(); err != nil {
			return err
		}
	}
	return nil
}

// KeepScore puts a score into the history of a player, which is sorted by year.
// A score of a year that is there already is replaced. A full history loses its
// oldest year.
func KeepScore(history *[]engine.ScoreRecord, s engine.ScoreRecord, turn uint16) {
	if s.IDFlags&hasYear == 0 {
		s.Rank = turn
		s.IDFlags |= hasYear
	}
	h := *history
	n, count := 0, len(h)
	for n < count && h[n].Rank < s.Rank {
		n++
	}
	switch {
	case n < count && h[n].Rank == s.Rank:
	case n == count && count < mostYears:
		h = append(h, s)
	case count >= mostYears:
		if n > 0 {
			n--
		}
		copy(h[:n], h[1:])
	default:
		h = slices.Insert(h, n, s)
	}
	h[n] = s
	*history = h
}

// mapObjectTable reads the count and the objects, if there are any.
func (l *loader) mapObjectTable(keepTurns bool) error {
	l.g.MapObjects = nil
	if l.b.Type != blkMapObject {
		return nil
	}
	if len(l.b.Data) != 2 {
		return fmt.Errorf("files: the number of map objects has %d bytes", len(l.b.Data))
	}
	count := int(le.Uint16(l.b.Data))
	if count > engine.MaxMapObjects {
		return fmt.Errorf("files: %d map objects", count)
	}
	for ; count > 0; count-- {
		if err := l.next(); err != nil {
			return err
		}
		if l.b.Type != blkMapObject {
			return errors.New("files: a map object is missing")
		}
		m := new(engine.MapObject)
		if err := readStruct(l.b.Data, m, "a map object"); err != nil {
			return err
		}
		if n := len(l.g.MapObjects); n > 0 && l.g.MapObjects[n-1].IDKind >= m.IDKind {
			return fmt.Errorf("files: map object %d behind %d", m.IDKind, l.g.MapObjects[n-1].IDKind)
		}
		if !keepTurns {
			l.kept.objectTurn[m.IDKind] = m.Turn
			m.Turn = l.turn
		}
		l.g.MapObjects = append(l.g.MapObjects, m)
	}
	return l.next()
}

func (l *loader) mapObjects() error {
	if err := l.mapObjectTable(false); err != nil {
		return err
	}
	if l.b.Type == blkIgnored {
		return l.next()
	}
	return nil
}

func (l *loader) battlePlans() error {
	for l.b.Type == blkBattlePlan {
		p, err := readBattlePlan(l.b.Data)
		if err != nil {
			return err
		}
		owner := int(p.OwnerAndNumber & 15)
		plans := &l.g.BattlePlans[owner]
		if owner >= int(l.g.Header.PlayerCount) || len(*plans) >= engine.BattlePlansPerPlayer {
			return fmt.Errorf("files: battle plan %d of player %d", len(*plans), owner)
		}
		p.OwnerAndNumber = uint8(owner | len(*plans)<<4)
		*plans = append(*plans, p)
		if err := l.next(); err != nil {
			return err
		}
	}
	return nil
}

// forgetOwnership: the planet was the player's own; whether it still is the next year tells.
func forgetOwnership(p *engine.Planet) {
	p.Owner, p.InfoLevel, p.Queue = engine.None, wellKnown, nil
}

// beginNextYear clears what every year of a turn file tells anew.
func (l *loader) beginNextYear() {
	for n := range l.g.Players {
		p := &l.g.Players[n]
		p.DesignCount, p.FleetAndSBCounts, p.PlanetCount = 0, 0, 0
		l.g.BattlePlans[n] = nil
	}
	for n := range l.g.Planets {
		if p := &l.g.Planets[n]; int16(p.Owner) == int16(l.player) {
			forgetOwnership(p)
		}
	}
}
