package netplay

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"
)

// A message is: u32 LE length of the body, u8 kind, body.
//
// The connection begins with
//
//	client: hello (version, nonce)    host: hello (version, nonce)
//	client: proof                     host: proof
//
// and the host closes it at the first thing that is wrong. After that the client
// asks and the host answers each request with msgOK or msgRefused.
const (
	msgHello         = 1
	msgProof         = 2
	msgStatus        = 3 // answer: JSON of GameStatus
	msgLogin         = 4 // u8 player, u32 LE password hash
	msgFetchTurn     = 5 // answer: the turn file
	msgSubmitOrders  = 6 // the orders file
	msgOK            = 7
	msgRefused       = 8 // u8 RefusalCode, u16 LE message number
	msgFetchUniverse = 9 // answer: the universe file, which every player needs once
)

const (
	protocolVersion = 1
	nonceSize       = 32
	helloSize       = 1 + nonceSize
	loginSize       = 5
	refusedSize     = 3

	// MaxOrdersFile is the largest orders file; its log has at most 32000 bytes.
	MaxOrdersFile = 64 << 10
	// maxTurnFile leaves room for the years that are appended while a player is away.
	maxTurnFile = 16 << 20
	maxStatus   = 64 << 10

	helloTime = 10 * time.Second // for the whole beginning
	idleTime  = 90 * time.Second // between requests; clients ask every 30 seconds
	bodyTime  = 60 * time.Second // for one body, in either direction
)

// RefusalCode says why the host did not do what was asked.
type RefusalCode uint8

// The reasons.
const (
	TryAgain     RefusalCode = 1 // the turn is being made
	WrongLogin   RefusalCode = 2 // no such race, wrong password, or no login yet
	TooManyTries RefusalCode = 3 // too many wrong passwords; wait a minute
	BadOrders    RefusalCode = 4 // Message is the number of the original's text
	NoTurnFile   RefusalCode = 5
	HostTrouble  RefusalCode = 6 // the host could not store the file
)

// Refusal is the error of a request that the host refused.
type Refusal struct {
	Code    RefusalCode
	Message int // for BadOrders
}

func (r Refusal) Error() string {
	switch r.Code {
	case TryAgain:
		return "the host is making the turn, try again"
	case WrongLogin:
		return "wrong race or password"
	case TooManyTries:
		return "too many wrong passwords, wait a minute"
	case BadOrders:
		return fmt.Sprintf("the host refused the orders file (message %d)", r.Message)
	case NoTurnFile:
		return "the host has no turn file for this race"
	}
	return "the host had a problem"
}

var (
	errProtocol = errors.New("netplay: unexpected message")
	// errOtherVersion is what the player reads.
	errOtherVersion = errors.New("the host uses another version of network play")
)

// ErrNotAccepted says that the two sides did not agree on the game code. The
// host does not say why it hangs up.
var ErrNotAccepted = errors.New("the host does not accept this game code (after five wrong tries it waits a minute)")

// writeMessage sends one message within limit.
func writeMessage(c Conn, limit time.Duration, kind byte, body []byte) error {
	if err := c.SetWriteDeadline(time.Now().Add(limit)); err != nil {
		return err
	}
	b := make([]byte, 0, 5+len(body))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(body)))
	b = append(b, kind)
	_, err := c.Write(append(b, body...))
	return err
}

// readHead reads the length and the kind of a message.
func readHead(c Conn, limit time.Duration) (kind byte, size uint32, err error) {
	if err := c.SetReadDeadline(time.Now().Add(limit)); err != nil {
		return 0, 0, err
	}
	var b [5]byte
	if _, err := io.ReadFull(c, b[:]); err != nil {
		return 0, 0, err
	}
	return b[4], binary.LittleEndian.Uint32(b[:]), nil
}

// readBody reads a body whose size the caller has checked. Memory grows with
// what arrives, not with what was announced.
func readBody(c Conn, limit time.Duration, size uint32) ([]byte, error) {
	if err := c.SetReadDeadline(time.Now().Add(limit)); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if _, err := io.CopyN(&b, c, int64(size)); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return b.Bytes(), nil
}

// expect reads a message that must have this kind and this size.
func expect(c Conn, limit time.Duration, kind byte, size uint32) ([]byte, error) {
	k, n, err := readHead(c, limit)
	if err != nil {
		return nil, err
	}
	if k != kind || n != size {
		return nil, errProtocol
	}
	return readBody(c, limit, n)
}

// proofOf is what one side answers. Both nonces and the side are in it, so that an
// answer of one connection or of one side is worth nothing anywhere else.
func (k *Keys) proofOf(side string, clientNonce, hostNonce, binding []byte) []byte {
	m := hmac.New(sha256.New, k.proof[:])
	m.Write([]byte(side)) // "client" or "host", then two nonces of fixed size
	m.Write(clientNonce)
	m.Write(hostNonce)
	m.Write(binding)
	return m.Sum(nil)
}

func newHello() []byte {
	b := make([]byte, helloSize)
	b[0] = protocolVersion
	rand.Read(b[1:]) // never fails
	return b
}

// hostHello is the host's side of the beginning. wrong is true when the peer
// did something that a player with the right code does not do; a connection that
// just ends is not counted against it.
func hostHello(c Conn, k *Keys) (wrong bool, err error) {
	theirs, err := expect(c, helloTime, msgHello, helloSize)
	if err != nil {
		return errors.Is(err, errProtocol), err
	}
	ours := newHello()
	if err := writeMessage(c, helloTime, msgHello, ours); err != nil {
		return false, err
	}
	if theirs[0] != protocolVersion { // the client learns it from our hello
		return false, errOtherVersion
	}
	proof, err := expect(c, helloTime, msgProof, sha256.Size)
	if err != nil {
		return errors.Is(err, errProtocol), err
	}
	if !hmac.Equal(proof, k.proofOf("client", theirs[1:], ours[1:], binding(c))) {
		return true, ErrNotAccepted
	}
	return false, writeMessage(c, helloTime, msgProof, k.proofOf("host", theirs[1:], ours[1:], binding(c)))
}

func clientHello(c Conn, k *Keys) error {
	ours := newHello()
	if err := writeMessage(c, helloTime, msgHello, ours); err != nil {
		return err
	}
	theirs, err := expect(c, helloTime, msgHello, helloSize)
	if err != nil {
		return err
	}
	if theirs[0] != protocolVersion {
		return errOtherVersion
	}
	if err := writeMessage(c, helloTime, msgProof, k.proofOf("client", ours[1:], theirs[1:], binding(c))); err != nil {
		return err
	}
	proof, err := expect(c, helloTime, msgProof, sha256.Size)
	if err != nil || !hmac.Equal(proof, k.proofOf("host", ours[1:], theirs[1:], binding(c))) {
		return ErrNotAccepted
	}
	return nil
}
