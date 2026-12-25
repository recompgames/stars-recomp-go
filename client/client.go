// Package client is what a player's program knows and does, without a window: the player's view of the game, what is
// selected, and the log of orders. Every method that changes the game changes the view and writes the same records
// into the log as the original, so the interface only calls methods and never decides about orders.
package client

import (
	"errors"
	"fmt"
	"slices"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/turn"
)

// Client is an open turn of a player.
type Client struct {
	Game   *engine.Game
	Extras *files.FileExtras
	Player uint16
	Zoom   int // of the map, see MapToPixels; what is "near" depends on it
	Selection
	Inbox

	// Notify shows a message of the program: the number of a text and the numbers for it. It may be nil.
	Notify func(text int, values ...int)
	// Changed tells whether there is something to save.
	Changed bool
	// Comments are the messages of the player to others.
	Comments []files.Comment

	tables *files.Tables
	log    []files.Order
	last   int // the place of the newest order that was given since the turn was opened, or noOrder

	waitingCargo *cargoChange
	waitingShips *shipsChange
}

const noOrder = -1

// Files are the contents of the files of a turn. History and Orders are nil when there is no such file.
type Files struct {
	Universe, Turn, History, Orders []byte

	FromProgram bool // the orders are those of TutorialPlay
}

// Open reads a turn and carries out the orders that were saved for it. message is a text to show, or
// files.NoMessage; it can come with a good client.
func Open(f Files, tables *files.Tables) (c *Client, message int, err error) {
	universe, _, err := files.ReadUniverse(f.Universe, tables)
	if err != nil {
		return nil, files.MsgBadUniverse, err
	}
	g, x, err := files.ReadTurn(f.Turn, universe, f.History, tables)
	if errors.Is(err, files.ErrHistoryCut) {
		return nil, files.MsgCannotOpen, err
	}
	if err != nil {
		return nil, files.MsgDamaged, err
	}
	g.Data = tables.Data
	firstTag := g.Header.Flags81 >> 1 & 7
	if x.Years > 1 {
		// Differs from the original on purpose: it keeps the tag of the first year in the file, and then the host
		// usually refuses the orders of a player who has missed a year.
		g.Header.Flags81 = g.Header.Flags81&^14 | x.Header.Tag()<<1
	}
	c = &Client{Game: g, Extras: x, Player: uint16(x.Header.Player()), Zoom: ZoomDefault, tables: tables, last: noOrder}
	c.nothingSelected()
	c.openInbox()
	if f.Orders == nil {
		return c, files.NoMessage, nil
	}
	want := files.Want{
		Kind: files.KindOrders, Player: int(c.Player), GameID: g.Header.GameID, Turn: g.Header.Turn, Tag: c.tag(),
		Tutorial: g.Header.Options()&engine.GameTutorial != 0, FromProgram: f.FromProgram,
	}
	orders, message, err := files.ReadOrders(f.Orders, want, tables)
	if message == files.MsgOtherGame && firstTag != want.Tag { // they may be saved by the original, with its tag
		want.Tag = firstTag
		orders, message, err = files.ReadOrders(f.Orders, want, tables)
	}
	if err != nil {
		return nil, files.MsgBadOrders, err
	}
	if orders != nil {
		c.log, c.Comments = orders.Log, orders.Comments
		var failed []error
		for n, order := range c.log {
			if err := c.carryOut(order); err != nil {
				failed = append(failed, fmt.Errorf("client: order %d: %w", n, err))
			}
		}
		if len(failed) > 0 {
			return nil, files.MsgBadOrders, errors.Join(failed...)
		}
	}
	return c, message, nil
}

func (c *Client) carryOut(order files.Order) error {
	return turn.ApplyOrder(c.Game, c.tables, c.Player, order, func(uint16, uint16, uint16, ...uint16) {})
}

// tag of the turn, which the orders for it repeat.
func (c *Client) tag() uint8 { return c.Game.Header.Flags81 >> 1 & 7 }

// Me is the record of the player.
func (c *Client) Me() *engine.Player { return &c.Game.Players[c.Player] }

// Log is the log of orders. The caller must not change it.
func (c *Client) Log() []files.Order { return c.log }

// Save gives the orders file. zip is the default production template (kind, count and items of a ZipPreset): when
// it is not the one that the player's record has, an order for it is logged first. turnedIn marks the turn as done.
func (c *Client) Save(zip [26]uint8, turnedIn bool, salt uint16) []byte {
	length := min((int(zip[1])+1)*2, len(zip))
	if !c.Me().IsComputer() && !slices.Equal(c.Me().ZipProduction[:length], zip[:length]) {
		c.record(files.ZipProductionOrder{Data: zip[:length]}.Encode())
	}
	marks := uint16(0)
	if turnedIn {
		marks = files.FlagTurnedIn
	}
	h := c.Game.Header
	o := files.Orders{
		Header: files.NewHeader(files.KindOrders, h.GameID, h.Turn, int(c.Player), salt, c.tag(), marks),
		Log:    c.log, Comments: c.Comments,
	}
	c.Changed = false
	return files.WriteOrders(&o, c.tables.Seeds)
}

// record puts an order into the log. A full log is only reported: the order is still written (log_order).
func (c *Client) record(order files.Order) {
	const logSize = 32000
	length := len(order.Data) + 2
	for _, o := range c.log {
		length += len(o.Data) + 2
	}
	if int16(length) > logSize && c.Notify != nil {
		c.Notify(files.MsgLogFull)
	}
	c.Changed = true
	c.last = len(c.log)
	c.log = append(c.log, order)
}

// replaceLast takes the newest order away when it is one that the next order says again with a newer value.
func (c *Client) replaceLast(same func(files.Order) bool) {
	if c.last != noOrder && c.last < len(c.log) && same(c.log[c.last]) {
		c.log = c.log[:c.last]
	}
}

// takeBack removes the newest order: a split of a fleet that was not wanted after all.
func (c *Client) takeBack() { c.log = c.log[:len(c.log)-1] }

// Do carries out an order that the original logs just as it is given, and logs it.
func (c *Client) Do(command files.Command) error {
	order := command.Encode()
	if err := c.carryOut(order); err != nil {
		return err
	}
	c.record(order)
	return nil
}

// Detonate sets whether a minefield goes off every year.
func (c *Client) Detonate(object uint16, on bool) error {
	value := uint16(0)
	if on {
		value = 1
	}
	return c.Do(files.DetonateOrder{Object: object, Value: value})
}

// History gives the history file: what the player knows about the universe goes into the next year with it.
func (c *Client) History(salt uint16) []byte {
	h, x := c.Game.Header, *c.Extras
	x.Header = files.NewHeader(files.KindHistory, h.GameID, h.Turn, int(c.Player), salt, c.tag(), 0)
	return files.WriteHistory(c.Game, &x, c.tables)
}
