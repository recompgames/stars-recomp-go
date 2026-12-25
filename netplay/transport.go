package netplay

import (
	"context"
	"io"
	"time"
)

// Transport makes connections that carry bytes in order. The topic says which
// game is meant, for a transport that looks for its peers.
type Transport interface {
	Host(topic [32]byte) (Listener, error)
	Join(ctx context.Context, topic [32]byte) (Conn, error)
}

// Listener waits for the players. After Close, Accept answers net.ErrClosed.
type Listener interface {
	Accept() (Conn, error)
	Close() error
}

// Conn is one connection.
type Conn interface {
	io.ReadWriteCloser
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
	// RemoteID names the other device as well as the transport can: failed
	// attempts are counted under it.
	RemoteID() string
}

// boundConn is a Conn of a transport that encrypts. Binding is a value that
// both ends of this one encrypted connection share and no other connection has.
// It goes into the proof of the game code. Without it, a stranger who announces
// the topic could sit between two players, pass their proofs on, and read along.
type boundConn interface {
	Conn
	Binding() []byte
}

func binding(c Conn) []byte {
	if b, ok := c.(boundConn); ok {
		return b.Binding()
	}
	return nil
}
