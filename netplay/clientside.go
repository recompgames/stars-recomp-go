package netplay

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// AskEvery is how often a client asks for the status. The host hangs up on a
// client that is silent for three times as long.
const AskEvery = 30 * time.Second

// Client is a player's side of a network game. After any error other than a
// Refusal the connection is gone: close the client and Dial again.
type Client struct {
	mu   sync.Mutex
	conn Conn
}

// maxPeers is how many answering devices are tried for one Dial.
const maxPeers = 8

// Dial connects to the host of the game with these keys. In a swarm anybody can
// answer under the topic, so a peer that does not know the code is passed over
// and the next one is tried until ctx ends.
func Dial(ctx context.Context, t Transport, keys Keys) (*Client, error) {
	var last error
	for range maxPeers {
		c, err := t.Join(ctx, keys.Topic)
		if err != nil {
			return nil, errors.Join(last, err)
		}
		stop := context.AfterFunc(ctx, func() { c.Close() })
		err = clientHello(c, &keys)
		if !stop() && err == nil {
			err = ctx.Err()
		}
		if err == nil {
			return &Client{conn: c}, nil
		}
		c.Close()
		if _, swarm := c.(boundConn); !swarm || ctx.Err() != nil {
			return nil, err
		}
		last = err
	}
	return nil, last
}

// Close hangs up.
func (c *Client) Close() error { return c.conn.Close() }

// ask sends a request and reads its answer of at most limit bytes.
func (c *Client) ask(kind byte, body []byte, limit uint32) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := writeMessage(c.conn, bodyTime, kind, body); err != nil {
		return nil, err
	}
	kind, size, err := readHead(c.conn, bodyTime)
	switch {
	case err != nil:
		return nil, err
	case kind == msgRefused && size == refusedSize:
		b, err := readBody(c.conn, bodyTime, size)
		if err != nil {
			return nil, err
		}
		return nil, Refusal{RefusalCode(b[0]), int(binary.LittleEndian.Uint16(b[1:]))}
	case kind != msgOK || size > limit:
		c.conn.Close() // the rest of the stream has no meaning any more
		return nil, errProtocol
	}
	return readBody(c.conn, bodyTime, size)
}

// Status asks how the game stands. It needs no Login.
func (c *Client) Status() (GameStatus, error) {
	var s GameStatus
	b, err := c.ask(msgStatus, nil, maxStatus)
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	return s, err
}

// Login says which race this player has. passwordHash is the hash of the race
// password as the original computes it, 0 for no password.
func (c *Client) Login(player int, passwordHash uint32) error {
	if player < 0 || player > 255 {
		return Refusal{Code: WrongLogin}
	}
	_, err := c.ask(msgLogin, binary.LittleEndian.AppendUint32([]byte{byte(player)}, passwordHash), 0)
	return err
}

// FetchTurn downloads the player's turn file.
func (c *Client) FetchTurn() ([]byte, error) { return c.ask(msgFetchTurn, nil, maxTurnFile) }

// FetchUniverse downloads the universe file, which stays the same for the whole game.
func (c *Client) FetchUniverse() ([]byte, error) { return c.ask(msgFetchUniverse, nil, maxTurnFile) }

// SubmitOrders uploads the player's orders file.
func (c *Client) SubmitOrders(file []byte) error {
	if len(file) > MaxOrdersFile {
		return Refusal{BadOrders, msgBadOrders}
	}
	_, err := c.ask(msgSubmitOrders, file, 0)
	return err
}
