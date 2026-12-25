package netplay

import (
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"
)

const (
	maxConns         = 32
	maxConnsOfRemote = 8 // so that one device cannot take all of them
)

// Numbers of the original's texts about files.
const (
	msgBadOrders = 1
	msgDamaged   = 3
	msgNotAGame  = 13
)

// State is how a player stands with the orders of this year (files.md 12.3).
type State int

// The states.
const (
	Dead         State = -1
	TurnedIn     State = 0 // also every computer player
	NoOrders     State = 1
	NotSubmitted State = 2
	Damaged      State = 3
	OtherYear    State = 4
	OtherGame    State = 5
)

// Player is what the host knows about one player.
type Player struct {
	Name         string
	State        State
	Computer     bool
	PasswordHash uint32 // 0: no password; never sent
}

// Game is the host's game. Server calls it from one goroutine at a time.
type Game interface {
	Year() int         // changes when a turn is made
	Players() []Player // the index is the player's number in the files
	TurnFile(player int) ([]byte, error)
	UniverseFile() ([]byte, error) // what all players may know: names and places of the planets
	// SubmitOrders makes every check of files.md section 5, reads the whole log
	// and only then stores the file. When it refuses a file, its error has a
	// method MessageNumber() int; any other error is trouble of the host.
	SubmitOrders(player int, file []byte) error
	Generate(now time.Time) error
}

// GameStatus is what everybody who has the game code may know.
type GameStatus struct {
	Year        int
	SecondsLeft int // until the turn is made in any case; -1 without a deadline
	Players     []PlayerStatus
}

// PlayerStatus is a Player without the hash.
type PlayerStatus struct {
	Name        string
	State       State
	Computer    bool
	HasPassword bool // without one, anybody who has the game code can take the race
}

// Server is the host's side of a network game.
type Server struct {
	keys Keys
	now  func() time.Time

	failures attempts
	running  sync.WaitGroup // connections and the making of a turn

	mu        sync.Mutex // also guards game, except while making is true
	game      Game
	making    bool // the turn is being made
	failed    error
	clock     turnClock
	closed    bool
	listeners map[Listener]bool
	conns     map[Conn]bool
	remotes   map[string]int // connections of each remote id
}

// NewServer makes the host's side of game. now is time.Now, or a test's clock.
func NewServer(game Game, keys Keys, now func() time.Time) *Server {
	return &Server{keys: keys, now: now, game: game,
		listeners: map[Listener]bool{}, conns: map[Conn]bool{}, remotes: map[string]int{}}
}

// Serve answers the players that come through l until l or the server is closed.
// It may run for several transports at the same time.
func (s *Server) Serve(l Listener) error {
	defer l.Close()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return net.ErrClosed
	}
	s.listeners[l] = true
	s.mu.Unlock()

	done := make(chan struct{})
	defer close(done)
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				s.Poll()
			}
		}
	}()

	defer func() {
		s.mu.Lock()
		delete(s.listeners, l)
		s.mu.Unlock()
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		if !s.admit(c) {
			c.Close()
			continue
		}
		go func() {
			defer s.dismiss(c)
			s.talk(c)
		}()
	}
}

func (s *Server) admit(c Conn) bool {
	id := c.RemoteID()
	if s.failures.blocked(id, s.now()) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(s.conns) >= maxConns || s.remotes[id] >= maxConnsOfRemote {
		return false
	}
	s.conns[c] = true
	s.remotes[id]++
	s.running.Add(1)
	return true
}

func (s *Server) dismiss(c Conn) {
	c.Close()
	id := c.RemoteID()
	s.mu.Lock()
	delete(s.conns, c)
	if s.remotes[id]--; s.remotes[id] == 0 {
		delete(s.remotes, id)
	}
	s.mu.Unlock()
	s.running.Done()
}

// Close hangs up on everybody and waits for a turn that is being made.
func (s *Server) Close() {
	s.mu.Lock()
	s.closed = true
	for l := range s.listeners {
		l.Close()
	}
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.running.Wait()
}

// session is one connection after its Hello.
type session struct {
	*Server
	c      Conn
	player int // -1 before the login
}

func (s *Server) talk(c Conn) {
	wrong, err := hostHello(c, &s.keys)
	if wrong {
		s.failures.fail(c.RemoteID(), s.now())
	}
	// Other connections of this remote id may have failed in the meantime.
	if err != nil || s.failures.blocked(c.RemoteID(), s.now()) {
		return
	}
	t := session{s, c, -1}
	for {
		kind, size, err := readHead(c, idleTime)
		if err != nil {
			return
		}
		body, err := t.answer(kind, size)
		var refusal Refusal
		switch {
		case err == nil:
			err = writeMessage(c, bodyTime, msgOK, body)
		case errors.As(err, &refusal):
			err = t.refuse(refusal)
		}
		if err != nil {
			return
		}
		if kind == msgSubmitOrders {
			s.Poll()
		}
	}
}

func (t *session) refuse(r Refusal) error {
	return writeMessage(t.c, bodyTime, msgRefused, binary.LittleEndian.AppendUint16([]byte{byte(r.Code)}, uint16(r.Message)))
}

// answer carries out one request. An error that is not a Refusal ends the
// connection.
func (t *session) answer(kind byte, size uint32) ([]byte, error) {
	limit := uint32(0)
	switch kind {
	case msgStatus, msgFetchTurn, msgFetchUniverse:
	case msgLogin:
		limit = loginSize
	case msgSubmitOrders:
		limit = MaxOrdersFile
	default:
		return nil, errProtocol
	}
	if size > limit {
		if kind == msgSubmitOrders {
			t.refuse(Refusal{BadOrders, msgBadOrders})
		}
		return nil, errProtocol // the body stays unread, so this is the end
	}
	body, err := readBody(t.c, bodyTime, size)
	if err != nil {
		return nil, err
	}

	switch kind {
	case msgStatus:
		return t.status()
	case msgLogin:
		return nil, t.login(body)
	case msgFetchTurn:
		return t.TurnFile(t.player)
	case msgFetchUniverse:
		if t.player < 0 {
			return nil, Refusal{Code: WrongLogin}
		}
		return t.UniverseFile()
	default:
		if t.player < 0 {
			return nil, Refusal{Code: WrongLogin}
		}
		return nil, t.submit(t.player, body)
	}
}

func (t *session) status() ([]byte, error) {
	st, making := t.Status()
	if making {
		return nil, Refusal{Code: TryAgain}
	}
	return json.Marshal(st)
}

func (t *session) login(body []byte) error {
	t.player = -1
	if len(body) != loginSize {
		return errProtocol
	}
	id := t.c.RemoteID()
	if t.failures.blocked(id, t.now()) {
		return Refusal{Code: TooManyTries}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.making {
		return Refusal{Code: TryAgain}
	}
	n, players := int(body[0]), t.game.Players()
	if n < len(players) && !players[n].Computer {
		if want := players[n].PasswordHash; want == 0 || subtle.ConstantTimeEq(int32(want), int32(binary.LittleEndian.Uint32(body[1:]))) == 1 {
			t.player = n
			return nil
		}
	}
	t.failures.fail(id, t.now())
	return Refusal{Code: WrongLogin}
}

// TurnFile answers a player's turn file: the host screen exports it for a
// player who takes part by exchanging files.
func (s *Server) TurnFile(player int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.making:
		return nil, Refusal{Code: TryAgain}
	case player < 0 || player >= len(s.game.Players()):
		return nil, Refusal{Code: WrongLogin}
	}
	b, err := s.game.TurnFile(player)
	if err != nil || len(b) > maxTurnFile {
		return nil, Refusal{Code: NoTurnFile}
	}
	return b, nil
}

// UniverseFile answers the file that every player needs besides the turn file.
func (s *Server) UniverseFile() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.making {
		return nil, Refusal{Code: TryAgain}
	}
	b, err := s.game.UniverseFile()
	if err != nil || len(b) > maxTurnFile {
		return nil, Refusal{Code: NoTurnFile}
	}
	return b, nil
}

// ImportOrders stores an orders file that came by hand, for the player that its
// header names.
func (s *Server) ImportOrders(file []byte) error {
	player, err := playerOfFile(file)
	if err != nil {
		return err
	}
	if err := s.submit(player, file); err != nil {
		return err
	}
	s.Poll()
	return nil
}

func (s *Server) submit(player int, file []byte) error {
	if len(file) > MaxOrdersFile {
		return Refusal{BadOrders, msgBadOrders}
	}
	named, err := playerOfFile(file)
	if err != nil {
		return err
	}
	if named != player {
		return Refusal{BadOrders, msgDamaged}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.making || s.closed {
		return Refusal{Code: TryAgain}
	}
	if players := s.game.Players(); player >= len(players) || players[player].Computer {
		return Refusal{BadOrders, msgDamaged}
	}
	if err := s.game.SubmitOrders(player, file); err != nil {
		var m interface{ MessageNumber() int }
		if errors.As(err, &m) {
			return Refusal{BadOrders, m.MessageNumber()}
		}
		return Refusal{Code: HostTrouble}
	}
	s.failed = nil
	return nil
}

// playerOfFile reads the player's number from the header block of a file, which
// is never ciphered (files.md 3.3): u16 type 8 and size 16, then the player in
// the low 5 bits at offset 12.
func playerOfFile(file []byte) (int, error) {
	if len(file) < 18 || binary.LittleEndian.Uint16(file) != 8<<10|16 {
		return 0, Refusal{BadOrders, msgNotAGame}
	}
	return int(file[2+12] & 31), nil
}

// Status says how the game stands and whether the turn is being made; then the
// GameStatus is empty.
func (s *Server) Status() (st GameStatus, making bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.making {
		return st, true
	}
	st.Year = s.game.Year()
	st.SecondsLeft = -1
	if !s.clock.at.IsZero() {
		st.SecondsLeft = max(0, int(s.clock.at.Sub(s.now()).Seconds()))
	}
	for _, p := range s.game.Players() {
		st.Players = append(st.Players, PlayerStatus{p.Name, p.State, p.Computer, p.PasswordHash != 0})
	}
	return st, false
}

// SetTurnTime sets how long the players have for each year, from now on; 0
// waits for everybody.
func (s *Server) SetTurnTime(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clock.every = d
	s.clock.restart(s.now())
	s.failed = nil
}

// Err is the error of the last attempt to make a turn. After one, the turn is
// tried again when orders come in or the host asks for it.
func (s *Server) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failed
}

// Poll starts the making of the turn if everybody has submitted or the time is
// over. Serve calls it every second.
func (s *Server) Poll() { s.generate(false) }

// GenerateNow makes the turn although orders are missing.
func (s *Server) GenerateNow() { s.generate(true) }

func (s *Server) generate(force bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.making || !force && (s.failed != nil || !s.clock.passed(s.now()) && !s.allIn()) {
		return
	}
	s.making = true
	s.running.Add(1)
	year := s.game.Year()
	go func() {
		defer s.running.Done()
		err := s.game.Generate(s.now())
		s.mu.Lock()
		defer s.mu.Unlock()
		if err == nil && s.game.Year() == year {
			err = errors.New("netplay: the turn was not made")
		}
		s.making = false
		s.failed = err
		if err == nil {
			s.clock.restart(s.now())
		}
	}()
}

// allIn says whether every living person has submitted. Without any there is
// nobody to wait for, and years would pass by themselves.
func (s *Server) allIn() bool {
	people := false
	for _, p := range s.game.Players() {
		if p.Computer || p.State == Dead {
			continue
		}
		if p.State != TurnedIn {
			return false
		}
		people = true
	}
	return people
}
