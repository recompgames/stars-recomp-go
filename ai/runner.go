package ai

import (
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// PlayTurn plays the turn of a computer player on its view of the game, the way ReadTurn gives it, and answers with
// its orders. view.Random goes on from the state it has. memory is what the player kept last year, nil for
// nothing, and newMemory what it keeps now.
func (s *Session) PlayTurn(view *engine.Game, data *gamedata.Data, player uint16, memory []byte) (orders []files.Order, newMemory []byte) {
	return s.playTurn(view, data, player, memory, (*commander).play)
}

func (s *Session) playTurn(view *engine.Game, data *gamedata.Data, player uint16, memory []byte, play func(*commander)) (orders []files.Order, newMemory []byte) {
	view.Data = data
	c := &commander{Game: view, Session: s, me: player, memory: make([]byte, memorySize)}
	c.fleet.ID, c.cursor.ID = none, none
	le.PutUint16(c.memory, emptyMemory)
	copy(c.memory, memory)
	if c.player().IsOut() {
		return nil, memory
	}
	s.keepOldDesigns(&view.ShipDesigns[player])
	defer func() { s.designs = view.ShipDesigns[player] }()
	c.info = make([]planetInfo, c.Header.PlanetCount)
	c.rateDesigns()
	c.noteBombers()
	c.squareMinefields()
	c.listOwnPlanets()
	if c.kind() == 4 {
		play(c)
	} else {
		c.hubs = readHubs(c.memory)
		play(c)
		c.hubs.write(c.memory)
	}
	if used := le.Uint16(c.memory); used > emptyMemory {
		newMemory = c.memory[:min(int(used), memorySize)]
	}
	return c.orders, newMemory
}

// keepOldDesigns: the original reads the ship designs of every player into the same table, and only marks it as free
// before. QUIRK: a free slot so holds what the computer player before had there, and the kinds look at the age, the
// hull and the parts of free designs.
func (s *Session) keepOldDesigns(table *[shipDesigns]engine.ShipDesign) {
	for slot := range table {
		if table[slot].IsFree() {
			table[slot] = s.designs[slot]
			table[slot].Flags |= engine.DesignFree
			table[slot].SeenByPlayers = 0
		}
	}
}

// play runs the turn of the player's kind. Kind 6 does nothing.
func (c *commander) play() {
	switch c.kind() {
	case 0:
		c.playKind0()
	case 1:
		c.playKind1()
	case 2:
		c.playKind2()
	case 3:
		c.playKind3()
	case 4:
		c.playKind4()
	case 5:
		c.playKind5()
	case 7:
		c.playKind7()
	}
}

func (c *commander) rateDesigns() {
	for player := range c.Header.PlayerCount {
		for slot := range c.ShipDesigns[player] {
			if d := &c.ShipDesigns[player][slot]; !d.IsFree() {
				d.Rating = c.BattleRating(d)
			}
		}
	}
}

// listOwnPlanets lists the player's planets in a random order, but in the tutorial in that of the table.
func (c *commander) listOwnPlanets() {
	for n := range c.Planets {
		if c.Planets[n].Owner == c.me {
			c.own = append(c.own, &c.Planets[n])
		}
	}
	for n := 0; n < len(c.own)-1 && !c.TutorialRuns; n++ {
		other := n + c.below(len(c.own)-n)
		c.own[n], c.own[other] = c.own[other], c.own[n]
	}
}

// Files are the files of one player: the turn it gets, and the orders and the history that it gives.
type Files struct{ Turn, Orders, History []byte }

// RunComputerPlayers plays the turns of all computer players of a game that have no orders yet, in the order of
// their numbers, and puts their orders and history files into players. host is the game as the host has it: its flags
// say who is a computer player, and its random state goes through all their turns. marks are bits like
// files.FlagShareware for the headers. A player whose turn file cannot be read is passed over; the first such
// error is the answer.
func (s *Session) RunComputerPlayers(host *engine.Game, t *files.Tables, players []Files, marks uint16) error {
	return s.runComputerPlayers(host, t, players, marks, (*commander).play)
}

func (s *Session) runComputerPlayers(host *engine.Game, t *files.Tables, players []Files, marks uint16, play func(*commander)) (first error) {
	const salts = 2000
	for n := range players {
		p, own := &host.Players[n], &players[n]
		if !p.IsComputer() || own.Orders != nil {
			continue
		}
		view, x, err := files.ReadTurn(own.Turn, host, own.History, t)
		if err != nil {
			if first == nil {
				first = fmt.Errorf("ai: player %d: %w", n+1, err)
			}
			continue
		}
		view.Random, view.TutorialRuns = host.Random, host.TutorialRuns
		view.Players[n].RecordFlags, view.Players[n].StatusFlags = p.RecordFlags, p.StatusFlags
		orders, memory := s.playTurn(view, t.Data, uint16(n), x.Notes, play)
		header := func(kind files.Kind, marks uint16) files.Header {
			salt := view.Random.Below(salts)
			return files.NewHeader(kind, view.Header.GameID, view.Header.Turn, n, salt, view.Header.Flags81>>1&7, marks)
		}
		own.Orders = files.WriteOrders(&files.Orders{Header: header(files.KindOrders, marks|files.FlagTurnedIn), Log: orders}, t.Seeds)
		x.Header, x.Notes = header(files.KindHistory, marks), slices.Clone(memory)
		if own.History == nil {
			x.Forget()
		}
		own.History = files.WriteHistory(view, x, t)
		host.Random = view.Random
	}
	return first
}
