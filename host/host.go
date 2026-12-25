// Package host runs a game from its folder of files: it looks who has turned in, takes the orders and makes the
// turns. It is the only package that knows about folders of game files.
package host

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/recompgames/stars-recomp-go/ai"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/turn"
)

// MaxOrdersFile is the largest orders file that is looked at; its log has at most 32000 bytes.
const MaxOrdersFile = 64 << 10

const (
	extUniverse, extHost           = "xy", "hst"
	extOrders, extTurn, extHistory = "x", "m", "h" // and the number of the player, from 1
	backupFolder                   = "backup"
	tutorialType, tutorialOrders   = 10000, "10001"
	tutorialSeed                   = 1234567890
	msgCannotOpen                  = 4
)

// Store is the folder of a game. Write replaces a file as a whole or leaves the old one; the name may have the
// backup folder and a slash in front. An error for a file that is not there is fs.ErrNotExist.
type Store interface {
	Read(name string) ([]byte, error)
	Write(name string, data []byte) error
	List() ([]string, error) // the files without those of the backup folders
	Rename(from, to string) error
	Remove(name string) error
}

// Error is a file that cannot be used, or a refusal. Message is the number of the text that the original shows.
type Error struct {
	Message int
	File    string
	Err     error // may be nil
}

func (e *Error) Error() string {
	s := fmt.Sprintf("%s: %s", e.File, messageText(e.Message))
	if e.Err != nil {
		s += " (" + e.Err.Error() + ")"
	}
	return s
}

func (e *Error) Unwrap() error { return e.Err }

// MessageNumber is for netplay, which sends the number to the player.
func (e *Error) MessageNumber() int { return e.Message }

func messageText(message int) string {
	switch message {
	case files.MsgBadUniverse:
		return "bad universe file"
	case files.MsgBadOrders:
		return "orders that cannot be carried out"
	case msgCannotOpen:
		return "the file cannot be opened"
	case files.MsgNotAGame:
		return "not a file of the game"
	case files.MsgOtherTurn:
		return "out of date, it is for another year"
	case files.MsgOtherGame:
		return "belongs to another game"
	case files.MsgFromTheFuture:
		return "orders from the future"
	case files.MsgNewerVersion:
		return "made by a newer version"
	case files.MsgOlderVersion:
		return "made by an older version"
	}
	return "damaged file"
}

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

func (s State) String() string {
	switch s {
	case Dead:
		return "dead"
	case TurnedIn:
		return "turned in"
	case NoOrders:
		return "no orders"
	case NotSubmitted:
		return "saved, not submitted"
	case OtherYear:
		return "orders for another year"
	case OtherGame:
		return "orders for another game"
	}
	return "damaged orders"
}

// PlayerStatus is what the host knows about a player.
type PlayerStatus struct {
	Name     string
	State    State
	Message  int // what the original says about the orders file, else files.NoMessage
	Computer bool
	Password uint32 // the hash of the race's password, 0 for none

	Race engine.Player // the player's record

	away bool // a person for whom nobody plays
}

// Missing tells whether the host has to wait for the player.
func (p PlayerStatus) Missing() bool { return p.State != TurnedIn && p.State != Dead }

// Game is a game in its folder. Only one goroutine may use it at a time.
type Game struct {
	// Random is the generator of the program that hosts the game. The caller seeds it, as the original does with
	// the clock when it starts, and it goes on from turn to turn.
	Random engine.Random
	// StrictOrders is turn.Options.StrictOrders: for a host who does not trust the players' files. The original
	// has no such thing.
	StrictOrders bool
	// TutorialRuns is set when the program shows the tutorial, see engine.Game.
	TutorialRuns bool
	// Backups is the number of backup folders that take turns, "Backups" of the original's settings.
	Backups int
	// Warnings are what went wrong in the last turn that was made without stopping it: orders that were dropped,
	// files that were passed over.
	Warnings []error

	store     Store
	tables    *files.Tables
	base      string            // the name of the files without extension
	names     map[string]string // the names of the files that are there, by extension in small letters
	all       []string          // the names of all files of the folder
	computers ai.Session
}

// year is what the files of the host tell.
type year struct {
	*engine.Game
	universe *engine.Game
	extras   *files.FileExtras
	password uint32
	inUse    bool
	file     []byte // the host file
}

// Open opens the game of a folder. base is the name of its files without extension, or empty for the only game
// there. A turn that a crash has cut off while its files were put in place is finished first.
func Open(store Store, base string, tables *files.Tables) (*Game, error) {
	names, err := listFinished(store)
	if err != nil {
		return nil, err
	}
	h := &Game{store: store, tables: tables, base: base}
	for _, name := range names {
		if stem, ext := split(name); ext == extHost && (base == "" || strings.EqualFold(stem, base)) {
			if h.base != "" && h.base != base {
				return nil, fmt.Errorf("%w: %s and %s", ErrSeveral, h.base, stem)
			}
			h.base = stem
		}
	}
	if h.base == "" {
		return nil, &Error{msgCannotOpen, "*." + extHost, fs.ErrNotExist}
	}
	if _, err := h.load(); err != nil {
		return nil, err
	}
	return h, nil
}

// What is refused although no file is bad.
var (
	ErrSeveral = errors.New("host: more than one game in the folder")
	ErrExists  = errors.New("host: there is a game with this name in the folder already")
)

// Create makes a new game out of a definition file. The race files that it names are in the folder too. now goes
// into the number of the game and the salts of the files.
func Create(store Store, definition []byte, tables *files.Tables, random engine.Random, now time.Time) (*Game, error) {
	readRace := func(name string) ([]byte, error) { return readAnyCase(store, lastPart(name)) }
	s, races, _, err := newgame.ParseDefinition(definition, readRace, tables.Data, &random)
	if err != nil {
		return nil, err
	}
	return CreateFrom(store, s, races, tables, random, now)
}

// CreateFrom makes a new game out of settings and races; the files get the name of Settings.FileName. A game of the
// same name is refused with ErrExists.
func CreateFrom(store Store, s newgame.Settings, races []engine.Player, tables *files.Tables, random engine.Random, now time.Time) (*Game, error) {
	return create(store, s, races, tables, random, now, false)
}

// Replace is CreateFrom for a name that may be taken: all files of the old game go, but only when those of the new one
// are written.
func Replace(store Store, s newgame.Settings, races []engine.Player, tables *files.Tables, random engine.Random, now time.Time) (*Game, error) {
	return create(store, s, races, tables, random, now, true)
}

func create(store Store, s newgame.Settings, races []engine.Player, tables *files.Tables, random engine.Random, now time.Time, replace bool) (*Game, error) {
	h := &Game{store: store, tables: tables, base: lastPart(s.FileName)}
	if err := h.look(); err != nil {
		return nil, err
	}
	if !replace && (h.names[extUniverse] != "" || h.names[extHost] != "") {
		return nil, ErrExists
	}
	g, err := newgame.Create(s, races, tables.Data, &random, clock(now))
	if err != nil {
		return nil, err
	}
	r := turn.FirstFiles(g, tables, turn.Options{Tick: clock(now)})
	c := commit{h: h}
	c.write(extUniverse, r.Universe)
	for n, file := range r.Turns {
		c.write(numbered(extTurn, n), file)
	}
	for n := range engine.MaxPlayers {
		for _, ext := range []string{extTurn, extOrders, extHistory} {
			if h.names[numbered(ext, n)] != "" && (ext != extTurn || n >= len(r.Turns)) {
				c.remove(numbered(ext, n))
			}
		}
	}
	c.write(extHost, r.Host)
	if err := c.run(); err != nil {
		return nil, err
	}
	h.Random = g.Random
	return h, h.look()
}

// clock is the original's: milliseconds in 32 bits.
func clock(now time.Time) uint32 { return uint32(now.UnixMilli()) }

func numbered(ext string, player int) string { return ext + strconv.Itoa(player+1) }

// split takes a file name apart; the extension is in small letters.
func split(name string) (stem, ext string) {
	e := path.Ext(name)
	return strings.TrimSuffix(name, e), strings.ToLower(strings.TrimPrefix(e, "."))
}

// lastPart leaves the folders out of a path of any system.
func lastPart(name string) string { return name[strings.LastIndexAny(name, `\/:`)+1:] }

// readAnyCase reads a file whose name may be written in other letters: the original's system knows no difference.
func readAnyCase(store Store, name string) ([]byte, error) {
	names, err := store.List()
	if err != nil {
		return nil, err
	}
	if n := slices.IndexFunc(names, func(s string) bool { return strings.EqualFold(s, name) }); n >= 0 {
		name = names[n]
	}
	return store.Read(name)
}

// look finds the files of the game.
func (h *Game) look() error {
	names, err := listFinished(h.store)
	if err != nil {
		return err
	}
	h.all, h.names = names, map[string]string{}
	for _, name := range names {
		if stem, ext := split(name); strings.EqualFold(stem, h.base) {
			h.names[ext] = name
		}
	}
	return nil
}

// name is the name of a file of the game, also of one that is not there yet.
func (h *Game) name(ext string) string {
	if have := h.names[ext]; have != "" {
		return have
	}
	if e := path.Ext(h.names[extHost]); e != "" && e == strings.ToUpper(e) {
		ext = strings.ToUpper(ext)
	}
	return h.base + "." + ext
}

// read reads a file of the game, nil for one that is not there.
func (h *Game) read(ext string) ([]byte, error) {
	if h.names[ext] == "" {
		return nil, nil
	}
	return h.store.Read(h.names[ext])
}

// load reads the files of the host.
func (h *Game) load() (*year, error) {
	if err := h.look(); err != nil {
		return nil, err
	}
	xy, err := h.need(extUniverse, files.Want{Kind: files.KindUniverse, Player: files.Nobody})
	if err != nil {
		return nil, err
	}
	y := new(year)
	if y.universe, _, err = files.ReadUniverse(xy, h.tables); err != nil {
		return nil, &Error{files.MsgBadUniverse, h.name(extUniverse), err}
	}
	hst, err := h.need(extHost, files.Want{Kind: files.KindHost, Player: files.Nobody, GameID: y.universe.Header.GameID, Hosting: true})
	if err != nil {
		return nil, err
	}
	g, x, err := files.ReadHost(hst, y.universe, h.tables)
	if err != nil {
		return nil, &Error{files.MsgDamaged, h.name(extHost), err}
	}
	y.file, y.Game, y.extras, y.password, y.inUse = hst, g, x, x.Password, x.Header.Flags&files.FlagInUse != 0
	return y, nil
}

// need reads a file that has to be there and makes the checks of files.md section 5.
func (h *Game) need(ext string, want files.Want) ([]byte, error) {
	data, err := h.read(ext)
	if err == nil && data == nil {
		err = fs.ErrNotExist
	}
	if err != nil {
		return nil, &Error{msgCannotOpen, h.name(ext), err}
	}
	header, message, ok := files.CheckFile(data, h.tables.Seeds, want)
	if ok && header.Kind() != want.Kind {
		message, ok = files.MsgNotAGame, false
	}
	if !ok {
		return nil, &Error{message, h.name(ext), nil}
	}
	return data, nil
}

func (y *year) tutorial() bool { return y.Header.Options()&engine.GameTutorial != 0 }

func (y *year) want(player int) files.Want {
	return files.Want{Kind: files.KindOrders, Player: player, GameID: y.Header.GameID, Turn: y.Header.Turn, Tag: y.Header.Flags81 >> 1 & 7,
		Tutorial: y.tutorial(), Hosting: true, MakingTurns: true}
}

// Turn is the number of turns that have been made. The year on the calendar is 2400 more.
func (h *Game) Turn() (int, error) {
	y, err := h.load()
	if err != nil {
		return 0, err
	}
	return int(y.Header.Turn), nil
}

// InUse tells whether the host file has the mark of a host that has the game open.
func (h *Game) InUse() (bool, error) {
	y, err := h.load()
	return err == nil && y.inUse, err
}

func playerName(p *engine.Player, n int) string {
	if p.Name[0] == 0 {
		return fmt.Sprintf("Player %d", n+1)
	}
	return text(p.Name)
}

func text(t engine.Text32) string {
	raw, _, _ := bytes.Cut(t[:], []byte{0})
	name := make([]rune, len(raw)) // one byte for each character
	for i, c := range raw {
		name[i] = rune(c)
	}
	return string(name)
}

// Status tells for each player whether the orders of this year are in.
func (h *Game) Status() ([]PlayerStatus, error) {
	y, err := h.load()
	if err != nil {
		return nil, err
	}
	all := make([]PlayerStatus, y.Header.PlayerCount)
	want := y.want(0)
	for n := range all {
		p, s := &y.Players[n], &all[n]
		s.Name, s.Computer, s.Password, s.Message = playerName(p, n), p.IsComputer(), p.Password, files.NoMessage
		s.Race, s.away = *p, p.AIKind() == personAway
		if s.Computer {
			continue
		}
		data, err := h.read(numbered(extOrders, n))
		if err != nil {
			return nil, err
		}
		if data != nil {
			want.Player = n
			s.Message = h.checkOrders(data, &want)
		}
		switch {
		case s.Message == files.MsgOtherTurn:
			s.State = OtherYear
		case s.Message == files.MsgOtherGame:
			s.State = OtherGame
		case s.Message >= 0:
			s.State = Damaged
		case data != nil && s.Message == files.NoMessage:
			s.State = TurnedIn
		case p.IsOut():
			s.State = Dead
		case data != nil:
			s.State = NotSubmitted
		default:
			s.State = NoOrders
		}
		if s.Message < 0 {
			s.Message = files.NoMessage
		}
	}
	return all, nil
}

// checkOrders tells what is wrong with an orders file.
func (h *Game) checkOrders(data []byte, want *files.Want) (message int) {
	if len(data) > MaxOrdersFile {
		return files.MsgBadOrders
	}
	header, message, ok := files.CheckFile(data, h.tables.Seeds, *want)
	if !ok {
		return message
	}
	if want.Turn == 0 { // QUIRK: at the start of a game the turn of a file is believed, for the players that follow too
		want.Turn, want.Tag = header.Turn, header.Tag()
	}
	if o, message, _ := files.ReadOrders(data, *want, h.tables); o == nil {
		return max(message, files.MsgBadOrders)
	}
	return files.NoMessage
}

// SubmitOrders stores the orders file of a player after all checks of files.md section 5 and after the whole log
// has been read. When the file is refused the error is an *Error and nothing has changed. A file that is not
// marked as turned in is stored too: the player goes on with the turn.
func (h *Game) SubmitOrders(player int, data []byte) error {
	y, err := h.load()
	if err != nil {
		return err
	}
	name := h.name(numbered(extOrders, player))
	if player < 0 || player >= int(y.Header.PlayerCount) || y.Players[player].IsComputer() {
		return &Error{files.MsgDamaged, name, errors.New("no such person")}
	}
	want := y.want(player)
	want.AcceptUnfinished = true
	message := h.checkOrders(data, &want)
	if message == files.NoMessage && want.Turn != y.Header.Turn {
		message = files.MsgOtherTurn
	}
	if message != files.NoMessage {
		return &Error{message, name, nil}
	}
	return h.store.Write(name, data)
}

// TurnFile gives the turn file of a player.
func (h *Game) TurnFile(player int) ([]byte, error) {
	if err := h.look(); err != nil {
		return nil, err
	}
	return h.need(numbered(extTurn, player), files.Want{Kind: files.KindTurn, Player: player})
}

// UniverseFile gives the file that every player needs besides the turn file.
func (h *Game) UniverseFile() ([]byte, error) {
	if err := h.look(); err != nil {
		return nil, err
	}
	return h.need(extUniverse, files.Want{Kind: files.KindUniverse, Player: files.Nobody})
}

// Generate makes the next year out of the orders that are there: the computer players play, the turn is made, the
// old files go to the backup folder and the new ones take their place. After an error the old year is complete.
// now only goes into the salts of the files.
func (h *Game) Generate(now time.Time) error {
	y, err := h.load()
	if err != nil {
		return err
	}
	count := int(y.Header.PlayerCount)
	all, old := make([]ai.Files, count), make([]bool, count)
	for n := range all {
		p := &all[n]
		var errs [3]error
		p.Orders, errs[0] = h.read(numbered(extOrders, n))
		p.Turn, errs[1] = h.read(numbered(extTurn, n))
		p.History, errs[2] = h.read(numbered(extHistory, n))
		if err := errors.Join(errs[:]...); err != nil {
			return err
		}
		old[n] = all[n].Orders != nil
	}

	y.Random, y.TutorialRuns = h.Random, h.TutorialRuns
	computers := h.computers
	var warnings []error
	if err := computers.RunComputerPlayers(y.Game, h.tables, all, 0); err != nil {
		warnings = append(warnings, fmt.Errorf("computer players: %w", err))
	}
	if h.TutorialRuns {
		y.Random.Seed(tutorialSeed, h.tables.Data.Rules.RandomSeedValues)
	}

	orders, turns := make([]*files.Orders, count), make([][]byte, count)
	for n := range all {
		o, err := h.ordersOf(y, n, all[n].Orders)
		if err != nil {
			warnings = append(warnings, err)
		}
		orders[n] = o
		if all[n].Orders == nil {
			turns[n] = all[n].Turn // the new year goes behind the old one
		}
	}
	oldTurn := int(y.Header.Turn)
	r, err := makeTurn(y, h.tables, orders, turn.Options{Tick: clock(now), HostPassword: y.password, StrictOrders: h.StrictOrders, OldTurns: turns})
	if err != nil {
		return &Error{files.MsgBadOrders, h.name(extHost), err}
	}
	for _, rejected := range r.Rejected {
		warnings = append(warnings, rejected)
	}

	folder := backupFolder
	if h.Backups > 1 {
		folder += strconv.Itoa(oldTurn % h.Backups)
	}
	c := commit{h: h, folder: folder + "/"}
	for n := range all {
		c.backUp(numbered(extOrders, n), all[n].Orders)
		c.backUp(numbered(extTurn, n), all[n].Turn)
		if old[n] {
			c.remove(numbered(extOrders, n))
		}
		if y.Players[n].IsComputer() && !old[n] && all[n].History != nil {
			c.write(numbered(extHistory, n), all[n].History)
		}
		c.write(numbered(extTurn, n), r.Turns[n])
	}
	c.backUp(extHost, y.file)
	c.write(extHost, r.Host)
	if err := c.run(); err != nil {
		return err
	}
	h.Random, h.computers, h.Warnings = y.Random, computers, warnings
	return nil
}

// makeTurn is turn.Generate for files that anybody may have written: no order may end the program, or leave a game
// that cannot be opened again.
func makeTurn(y *year, tables *files.Tables, orders []*files.Orders, opt turn.Options) (r *turn.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the turn cannot be made: %v", p)
		}
	}()
	if r, err = turn.Generate(y.Game, tables, orders, opt); err == nil {
		_, _, err = files.ReadHost(r.Host, y.universe, tables)
	}
	return r, err
}

// ordersOf reads the orders of a player as the original does while it makes a turn: only the game and the year of
// the file count, and a file that cannot be used is passed over.
func (h *Game) ordersOf(y *year, player int, data []byte) (*files.Orders, error) {
	name := h.name(numbered(extOrders, player))
	want := y.want(player)
	want.FromProgram = true
	if y.tutorial() && player == 0 {
		if file, ok := files.TutorialOrders(h.tables.Data.Image.Raw(tutorialType, tutorialOrders), y.Header.Turn); ok {
			data, name = file, "the tutorial"
		}
	}
	if data == nil {
		return nil, nil
	}
	if len(data) > MaxOrdersFile {
		return nil, &Error{files.MsgBadOrders, name, errors.New("too large")}
	}
	o, message, err := files.ReadOrders(data, want, h.tables)
	if o != nil {
		return o, nil
	}
	if err == nil && message == files.NoMessage {
		return nil, fmt.Errorf("%s: orders for another game or an earlier year are ignored", name)
	}
	return nil, &Error{message, name, err}
}

// Verify reads every file of the game, and the race files of the folder, and gives the first error.
func (h *Game) Verify() error {
	y, err := h.load()
	if err != nil {
		return err
	}
	for n := range int(y.Header.PlayerCount) {
		if err := h.verifyPlayer(y, n); err != nil {
			return err
		}
	}
	for _, name := range h.all {
		_, ext := split(name)
		if n, err := strconv.Atoi(strings.TrimPrefix(ext, "r")); err != nil || n < 1 || ext[0] != 'r' {
			continue
		}
		data, err := h.store.Read(name)
		if err != nil {
			return &Error{msgCannotOpen, name, err}
		}
		if _, message, err := files.ReadRace(data, h.tables.Seeds); err != nil || message != files.NoMessage {
			return &Error{message, name, err}
		}
	}
	return nil
}

func (h *Game) verifyPlayer(y *year, n int) error {
	ext := numbered(extTurn, n)
	data, err := h.need(ext, files.Want{Kind: files.KindTurn, Player: n, GameID: y.Header.GameID, Turn: y.Header.Turn, LastYear: true, StrictEnd: true})
	if err != nil {
		return err
	}
	if _, _, err := files.ReadTurnYears(data, y.universe, h.tables); err != nil {
		return &Error{files.MsgDamaged, h.name(ext), err}
	}
	if ext = numbered(extHistory, n); h.names[ext] != "" {
		data, err := h.need(ext, files.Want{Kind: files.KindHistory, Player: n, GameID: y.Header.GameID})
		if err != nil {
			return err
		}
		if _, _, err := files.ReadHistory(data, y.universe, n, h.tables); err != nil {
			return &Error{files.MsgBadHistory, h.name(ext), err}
		}
	}
	if ext = numbered(extOrders, n); h.names[ext] != "" {
		data, err := h.read(ext)
		if err != nil {
			return &Error{msgCannotOpen, h.name(ext), err}
		}
		want := y.want(n)
		want.AcceptUnfinished = true
		if message := h.checkOrders(data, &want); message != files.NoMessage {
			return &Error{message, h.name(ext), nil}
		}
	}
	return nil
}
