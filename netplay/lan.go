package netplay

import (
	"context"
	"net"
	"net/netip"
	"strconv"
)

// DefaultPort is the port of the local network transport.
const DefaultPort = 2426

// LAN is the Transport on plain TCP. The host listens on Address and a client
// connects to it; a missing port is DefaultPort. The topic is not used: it is
// Hello that finds out whether both mean the same game. The bytes are not
// encrypted, which the host screen must say.
type LAN struct {
	Address string
}

func (l LAN) address() string {
	if _, _, err := net.SplitHostPort(l.Address); err == nil {
		return l.Address
	}
	host := l.Address
	if n := len(host); n > 1 && host[0] == '[' && host[n-1] == ']' {
		host = host[1 : n-1]
	}
	return net.JoinHostPort(host, strconv.Itoa(DefaultPort))
}

// Host implements Transport. The Listener is a *LANListener.
func (l LAN) Host([32]byte) (Listener, error) {
	nl, err := net.Listen("tcp", l.address())
	if err != nil {
		return nil, err
	}
	return &LANListener{nl}, nil
}

// Join implements Transport.
func (l LAN) Join(ctx context.Context, _ [32]byte) (Conn, error) {
	c, err := new(net.Dialer).DialContext(ctx, "tcp", l.address())
	if err != nil {
		return nil, err
	}
	return lanConn{c}, nil
}

// LANListener is the Listener of LAN.
type LANListener struct{ l net.Listener }

// Accept implements Listener.
func (l *LANListener) Accept() (Conn, error) {
	c, err := l.l.Accept()
	if err != nil {
		return nil, err
	}
	return lanConn{c}, nil
}

// Close implements Listener.
func (l *LANListener) Close() error { return l.l.Close() }

// Port is the port that is listened on.
func (l *LANListener) Port() int { return l.l.Addr().(*net.TCPAddr).Port }

type lanConn struct{ net.Conn }

// RemoteID is the address without the port, which is another one each time.
func (c lanConn) RemoteID() string {
	host, _, _ := net.SplitHostPort(c.RemoteAddr().String())
	return host
}

// LocalAddresses lists the addresses of this device in its local networks, for
// the host screen. It is empty where the system does not tell.
func LocalAddresses() []string {
	addrs, _ := net.InterfaceAddrs()
	return usableAddresses(addrs)
}

func usableAddresses(addrs []net.Addr) []string {
	var out []string
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() && !p.Addr().IsLoopback() && !p.Addr().IsLinkLocalUnicast() {
			out = append(out, p.Addr().String())
		}
	}
	return out
}
