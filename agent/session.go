// Package agent lets a program such as a language model play the turn of one player. It offers what package client
// can do as tools of MCP, the Model Context Protocol.
//
// The tool that gives each kind of order of the orders file (files/orders.go):
//
//	OrderCargoBytes, OrderCargoWords, OrderCargoLongs             transfer_cargo
//	OrderAddWaypoint, OrderDeleteWaypoint                         set_route
//	OrderChangeWaypoint, OrderWaypointTask                        set_route, set_waypoint_zero_task
//	OrderRepeat                                                   set_repeat_orders
//	OrderMoveShips, OrderSplitFleet                               split_fleet, split_all
//	OrderMergeFleets                                              merge_fleets
//	OrderFleetPlan                                                set_fleet_battle_plan
//	OrderFleetName                                                rename_fleet
//	OrderDetonate                                                 set_minefield_detonation
//	OrderProduction                                               set_production
//	OrderPlanetSettings                                           set_production, set_packet_target, set_ship_route
//	OrderDesign                                                   create_design, delete_design
//	OrderBattlePlan                                               set_battle_plan, delete_battle_plan
//	OrderResearch                                                 set_research
//	OrderRelations                                                set_relation
//	OrderPassword        none: a program must not lock the player out of the game
//	OrderZipProduction   none: the default queue of new planets is a help for people; set_production does it by planet
//
// Messages to other players are no orders but stand behind them in the file; send_message writes them.
package agent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
)

// What a player is told when something is refused.
var (
	ErrPassword  = errors.New("the turn has a password, and the one that was given is missing or wrong")
	ErrNewerTurn = errors.New("the next turn has been made, so orders for this year come too late: reload the turn")
	ErrUnsaved   = errors.New("there are unsaved orders: save them first, or say that they are to be discarded")
	ErrReadOnly  = errors.New("this turn was opened for reading only")
	ErrFull      = errors.New("the orders of this year take all the room that their file has, so no more can be given")
	ErrPanic     = errors.New("the tool has failed because of a mistake in this program")
	ErrLost      = errors.New("the client has gone, and the orders that it did not save are lost")
)

// Place is where the turn of a player is open: a Session has it from files, and package ui offers that of the running
// game. Run calls do while nobody else uses the turn. When it answers with an error of its own, do has not run and
// never will. All other methods but OnlyReads are for do alone.
type Place interface {
	Run(ctx context.Context, do func() error) error
	OnlyReads() bool // tools that change something are not offered

	Client() *client.Client
	// Change gives orders: all of what do does, or nothing when it fails.
	Change(do func(*client.Client) error) error
	Status() Status
	// Save writes the orders and what the player knows. submit marks the turn as done; without it an earlier mark is
	// taken back.
	Save(submit bool) error
	// Reload reads the files again, also those of a new year. Unsaved orders are lost, which discard has to allow.
	Reload(discard bool) error
}

// Session is the open turn of a player and the files that it comes from. It uses no file of anybody else.
type Session struct {
	// ReadOnly refuses everything that changes the turn or its files. Set it before NewServer.
	ReadOnly bool

	mu     sync.Mutex
	client *client.Client
	store  host.Store
	base   string
	player int // as in the names of the files, from 1
	hash   uint32
	tables *files.Tables
	files  client.Files // that the turn was opened from

	submitted bool     // the orders on the disk are marked as turned in
	warnings  []string // of opening
}

// Status is what the tools about the turn as a whole answer.
type Status struct {
	Year           int      `json:"year" jsonschema:"the year of the open turn"`
	Player         int      `json:"player" jsonschema:"the number of the player, from 1"`
	RaceName       string   `json:"race_name" jsonschema:"the name of the player's race"`
	UnsavedChanges bool     `json:"unsaved_changes" jsonschema:"orders were given that are not in the orders file yet"`
	Submitted      bool     `json:"submitted" jsonschema:"the saved orders are marked as turned in"`
	NewerTurn      bool     `json:"newer_turn" jsonschema:"the turn of a later year is there: use reload_turn to go on with it"`
	ReadOnly       bool     `json:"read_only" jsonschema:"orders cannot be given or saved"`
	Warnings       []string `json:"warnings,omitempty" jsonschema:"what was wrong with the files when the turn was opened"`
}

// Open reads the turn of a player, whose number is that in the names of the files: 1 for base.m1.
func Open(store host.Store, base string, player int, password string, tables *files.Tables) (*Session, error) {
	s := &Session{store: store, base: base, player: player, hash: engine.PasswordHash(client.Bytes(password)), tables: tables}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

// load opens the turn from the files. After an error the session is as before.
func (s *Session) load() error {
	var f client.Files
	for _, part := range []struct {
		ext    string
		data   *[]byte
		needed bool
	}{{"xy", &f.Universe, true}, {s.ext("m"), &f.Turn, true}, {s.ext("h"), &f.History, false}, {s.ext("x"), &f.Orders, false}} {
		data, err := s.read(part.ext)
		if err != nil && (part.needed || !errors.Is(err, fs.ErrNotExist)) {
			return fmt.Errorf("the turn cannot be opened: %w", err)
		}
		*part.data = data
	}
	c, message, err := client.Open(f, s.tables)
	if err != nil {
		return fmt.Errorf("the turn cannot be opened: %w", err)
	}
	if int(c.Player)+1 != s.player {
		return fmt.Errorf("the turn cannot be opened: the file .%s is that of player %d", s.ext("m"), c.Player+1)
	}
	if hash := c.Me().Password; hash != 0 && hash != s.hash {
		return ErrPassword
	}
	s.client, s.files, s.submitted, s.warnings = c, f, false, nil
	if message != files.NoMessage {
		s.warnings = append(s.warnings, "the saved orders were not used, because they are for another game, year or player; saving replaces them")
	} else if f.Orders != nil {
		h := c.Game.Header
		// client.Open has looked at the tag.
		want := files.Want{Kind: files.KindOrders, Player: int(c.Player), GameID: h.GameID, Turn: h.Turn, Tutorial: true}
		saved, _, ok := files.CheckFile(f.Orders, s.tables.Seeds, want)
		s.submitted = ok && saved.Flags&files.FlagTurnedIn != 0
	}
	if c.Extras.BadHistory {
		s.warnings = append(s.warnings, "the history file is damaged, so what was known from earlier years is missing")
	}
	return nil
}

// Run locks the session.
func (s *Session) Run(_ context.Context, do func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return do()
}

func (s *Session) OnlyReads() bool { return s.ReadOnly }

func (s *Session) Client() *client.Client { return s.client }

func (s *Session) Change(do func(*client.Client) error) error {
	c, err := Change(s.client, s.files, s.tables, do)
	s.client = c
	return err
}

// Change gives orders to a client that was opened from f: all of what do does, or nothing when it fails. It answers
// with the client to go on with, which after an error is another one.
func Change(c *client.Client, f client.Files, tables *files.Tables, do func(*client.Client) error) (*client.Client, error) {
	full, changed, notify := false, c.Changed, c.Notify
	saved := *c                                           // Save changes the client
	f.Orders = saved.Save(c.Me().ZipProduction, false, 0) // the player's own template, so that no order is logged for it
	c.Notify = func(text int, _ ...int) { full = full || text == files.MsgLogFull }
	err := safely(func() error { return do(c) })
	c.Notify = notify
	if err == nil && full {
		err = ErrFull
	}
	if err == nil {
		return c, nil
	}
	var before *client.Client
	failed := safely(func() (err error) {
		before, _, err = client.Open(f, tables)
		return err
	})
	if failed != nil {
		return c, errors.Join(err, fmt.Errorf("and what was done of it could not be taken back, so look at the orders: %w", failed))
	}
	before.Changed = changed
	return before, err
}

// safely turns a panic of do into an error, because it would end the program with all orders that are not saved.
func safely(do func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: %v", ErrPanic, p)
		}
	}()
	return do()
}

// Status tells how the turn stands.
func (s *Session) Status() Status {
	c := s.client
	return Status{
		Year: client.FirstYear + int(c.Game.Header.Turn), Player: s.player, RaceName: c.PlayerName(c.Player, client.NameForm{}),
		UnsavedChanges: c.Changed, Submitted: s.submitted, NewerTurn: s.NewerTurn(), ReadOnly: s.ReadOnly, Warnings: s.warnings,
	}
}

func (s *Session) Save(submit bool) error {
	switch {
	case s.ReadOnly:
		return ErrReadOnly
	case s.NewerTurn():
		return ErrNewerTurn
	}
	c := s.client
	changed := c.Changed
	err := s.write(s.ext("x"), c.Save(c.Me().ZipProduction, submit, salt()))
	if err == nil {
		s.submitted = submit
		err = s.write(s.ext("h"), c.History(salt()))
	}
	if err != nil {
		c.Changed = changed
		return fmt.Errorf("the turn could not be saved: %w", err)
	}
	return nil
}

func (s *Session) Reload(discard bool) error {
	switch {
	case s.ReadOnly:
		return ErrReadOnly
	case s.client.Changed && !discard:
		return ErrUnsaved
	}
	if s.NewerTurn() { // what the player knows goes into the new year with the history file
		if err := s.write(s.ext("h"), s.client.History(salt())); err != nil {
			return fmt.Errorf("what is known could not be saved for the new year: %w", err)
		}
	}
	return s.load()
}

// NewerTurn tells whether the file of the turn is newer than the open one.
func (s *Session) NewerTurn() bool {
	data, err := s.read(s.ext("m"))
	if err != nil {
		return false
	}
	have := s.client.Game.Header
	want := files.Want{Kind: files.KindTurn, Player: int(s.client.Player), GameID: have.GameID, LastYear: true}
	h, _, ok := files.CheckFile(data, s.tables.Seeds, want)
	return ok && h.Turn > have.Turn
}

func salt() uint16 { return uint16(rand.UintN(2000)) }

func (s *Session) ext(kind string) string { return kind + strconv.Itoa(s.player) }

// find gives the name of a file of the game, "" when it is not there. It may be written in other letters, because
// the original's system knows no difference.
func (s *Session) find(ext string) (string, error) {
	names, err := s.store.List()
	if err != nil {
		return "", err
	}
	for _, name := range names {
		if strings.EqualFold(name, s.base+"."+ext) {
			return name, nil
		}
	}
	return "", nil
}

func (s *Session) read(ext string) ([]byte, error) {
	name, err := s.find(ext)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, &fs.PathError{Op: "open", Path: s.base + "." + ext, Err: fs.ErrNotExist}
	}
	return s.store.Read(name)
}

// write replaces a file. A new one gets large letters when the universe file has them.
func (s *Session) write(ext string, data []byte) error {
	name, err := s.find(ext)
	if err != nil {
		return err
	}
	if name == "" {
		universe, err := s.find("xy")
		if err != nil {
			return err
		}
		if xy := path.Ext(universe); xy != "" && xy == strings.ToUpper(xy) {
			ext = strings.ToUpper(ext)
		}
		name = s.base + "." + ext
	}
	return s.store.Write(name, data)
}
