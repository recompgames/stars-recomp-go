package netplay

import (
	"context"
	"net"
	"sync"
)

// memTransport connects clients and hosts of one test without a network.
type memTransport struct {
	id string // RemoteID that the host sees
	ch chan Conn
}

func newMem() *memTransport { return &memTransport{"mem", make(chan Conn)} }

// as is the same network used by another device.
func (m *memTransport) as(id string) *memTransport { return &memTransport{id, m.ch} }

type memConn struct {
	net.Conn
	id string
}

func (c memConn) RemoteID() string { return c.id }

type memListener struct {
	m      *memTransport
	once   sync.Once
	closed chan struct{}
}

func (m *memTransport) Host([32]byte) (Listener, error) {
	return &memListener{m: m, closed: make(chan struct{})}, nil
}

func (l *memListener) Accept() (Conn, error) {
	select {
	case c := <-l.m.ch:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *memListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (m *memTransport) Join(ctx context.Context, _ [32]byte) (Conn, error) {
	a, b := net.Pipe()
	select {
	case m.ch <- memConn{a, m.id}:
		return memConn{b, "host"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
