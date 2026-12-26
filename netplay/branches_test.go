package netplay

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

var errTest = errors.New("test")

// scriptConn answers with what is in it. deadlines and writes count down to the call that fails.
type scriptConn struct {
	bytes.Reader
	deadlines, writes int
	out               bytes.Buffer
	closed            int
}

func script(answers ...byte) *scriptConn {
	c := &scriptConn{deadlines: 100, writes: 100}
	c.Reset(answers)
	return c
}

func (c *scriptConn) Write(b []byte) (int, error) {
	if c.writes--; c.writes < 0 {
		return 0, errTest
	}
	return c.out.Write(b)
}

func (c *scriptConn) SetReadDeadline(time.Time) error {
	if c.deadlines--; c.deadlines < 0 {
		return errTest
	}
	return nil
}

func (c *scriptConn) SetWriteDeadline(time.Time) error { return c.SetReadDeadline(time.Time{}) }
func (c *scriptConn) Close() error                     { c.closed++; return nil }
func (c *scriptConn) RemoteID() string                 { return "script" }

// swarmConn is a connection of a swarm, where anybody may answer.
type swarmConn struct{ *scriptConn }

func (swarmConn) Binding() []byte { return []byte("binding") }

type joinFunc func() (Conn, error)

func (joinFunc) Host([32]byte) (Listener, error)                { return nil, errTest }
func (f joinFunc) Join(context.Context, [32]byte) (Conn, error) { return f() }

func message(kind byte, body ...byte) []byte {
	return append(append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), kind), body...)
}

func hello(version byte) []byte {
	return message(msgHello, append([]byte{version}, make([]byte, nonceSize)...)...)
}

func TestBrokenHello(t *testing.T) {
	keys, _ := testKeys()
	for _, c := range []struct {
		name  string
		conn  *scriptConn
		fails int // the write that fails
		wrong bool
		err   error
	}{
		{"nothing", script(), 9, false, io.EOF},
		{"another version", script(hello(2)...), 9, false, errOtherVersion},
		{"a hello of the wrong length", script(message(msgHello, 2)...), 9, true, errProtocol},
		{"gone before our hello", script(hello(protocolVersion)...), 0, false, errTest},
		{"gone before the proof", script(hello(protocolVersion)...), 9, false, io.EOF},
		{"no proof", script(append(hello(protocolVersion), message(msgStatus)...)...), 9, true, errProtocol},
	} {
		c.conn.writes = c.fails
		if wrong, err := hostHello(c.conn, &keys); wrong != c.wrong || err != c.err {
			t.Errorf("host, %s: %t, %v; want %t, %v", c.name, wrong, err, c.wrong, c.err)
		}
	}
	for _, c := range []struct {
		name  string
		conn  *scriptConn
		fails int
		err   string
	}{
		{"cannot write", script(), 0, "test"},
		{"nothing", script(), 9, "EOF"},
		{"another version", script(hello(2)...), 9, "the host uses another version of network play"},
		{"gone before our proof", script(hello(protocolVersion)...), 1, "test"},
		{"no proof", script(hello(protocolVersion)...), 9, ErrNotAccepted.Error()},
	} {
		c.conn.writes = c.fails
		if err := clientHello(c.conn, &keys); err == nil || err.Error() != c.err {
			t.Errorf("client, %s: %v, want %s", c.name, err, c.err)
		}
	}
}

// A player with another version learns it from the host's hello, and nothing else is sent.
func TestOtherVersion(t *testing.T) {
	keys, _ := testKeys()
	c := script(hello(protocolVersion + 1)...)
	if wrong, err := hostHello(c, &keys); wrong || err != errOtherVersion {
		t.Errorf("host: %t, %v", wrong, err)
	}
	sent := c.out.Bytes()
	if len(sent) != 5+helloSize || sent[4] != msgHello || sent[5] != protocolVersion {
		t.Fatalf("the host sent %x", sent)
	}
	sent[5]-- // to a client of this program the host now has another version
	if err := clientHello(script(sent...), &keys); err == nil || err.Error() != "the host uses another version of network play" {
		t.Errorf("client: %v", err)
	}
}

// Who has failed too often in the meantime gets no answer, even with the right code.
func TestBlockedDuringHello(t *testing.T) {
	tb := newTable(t)
	keys, _ := testKeys()
	for range maxFailures {
		tb.srv.failures.fail("c", tb.clock.now())
	}
	a, b := net.Pipe()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		tb.srv.talk(memConn{a, "c"})
		a.Close()
	}()
	if err := clientHello(memConn{b, "h"}, &keys); err != nil {
		t.Fatal(err)
	}
	b.SetDeadline(time.Now().Add(10 * time.Second))
	b.Write(message(msgStatus)) // nobody reads it
	if n, err := b.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("an answer: %d, %v", n, err)
	}
	b.Close()
	<-ended
}

func TestBrokenMessages(t *testing.T) {
	refused := message(msgRefused, byte(TryAgain), 0, 0)
	for _, c := range []struct {
		name              string
		conn              *scriptConn
		deadlines, writes int
		want              error
		closed            int
	}{
		{"cannot write", script(), 9, 0, errTest, 0},
		{"no deadline", script(), 0, 9, errTest, 0},
		{"no answer", script(), 9, 9, io.EOF, 0},
		{"no deadline for the head", script(refused...), 1, 9, errTest, 0},
		{"no deadline for the body", script(refused...), 2, 9, errTest, 0},
		{"half a refusal", script(refused[:6]...), 9, 9, io.ErrUnexpectedEOF, 0},
		{"a refusal", script(refused...), 9, 9, Refusal{Code: TryAgain}, 0},
		{"too much", script(message(msgOK, 1)...), 9, 9, errProtocol, 1},
		{"something else", script(message(msgHello)...), 9, 9, errProtocol, 1},
	} {
		c.conn.deadlines, c.conn.writes = c.deadlines, c.writes
		if err := (&Client{conn: c.conn}).Login(1, 2); err != c.want || c.conn.closed != c.closed {
			t.Errorf("%s: %v, closed %d times; want %v, %d", c.name, err, c.conn.closed, c.want, c.closed)
		}
	}
	c := script()
	for _, player := range []int{-1, 256} {
		if err := (&Client{conn: c}).Login(player, 0); err != (Refusal{Code: WrongLogin}) || c.out.Len() != 0 {
			t.Errorf("player %d: %v", player, err)
		}
	}
}

func TestRefusalTexts(t *testing.T) {
	for r, want := range map[Refusal]string{
		{Code: TryAgain}:     "the host is making the turn, try again",
		{Code: WrongLogin}:   "wrong race or password",
		{Code: TooManyTries}: "too many wrong passwords, wait a minute",
		{BadOrders, 29}:      "the host refused the orders file (message 29)",
		{Code: NoTurnFile}:   "the host has no turn file for this race",
		{Code: HostTrouble}:  "the host had a problem",
	} {
		if r.Error() != want {
			t.Errorf("%d: %q, want %q", r.Code, r.Error(), want)
		}
	}
}

func TestDialInSwarm(t *testing.T) {
	keys, _ := testKeys()
	var strangers []*scriptConn
	stranger := func() (Conn, error) {
		strangers = append(strangers, script(hello(protocolVersion)...))
		return swarmConn{strangers[len(strangers)-1]}, nil
	}
	if _, err := Dial(context.Background(), joinFunc(stranger), keys); err != ErrNotAccepted || len(strangers) != maxPeers {
		t.Errorf("%v after %d peers", err, len(strangers))
	}
	for n, c := range strangers {
		if c.closed != 1 {
			t.Errorf("peer %d was closed %d times", n, c.closed)
		}
	}
	strangers = nil
	_, err := Dial(context.Background(), joinFunc(func() (Conn, error) {
		if len(strangers) == 2 {
			return nil, errTest
		}
		return stranger()
	}), keys)
	if !errors.Is(err, errTest) || !errors.Is(err, ErrNotAccepted) {
		t.Errorf("no third peer: %v", err)
	}
	if c, err := Dial(context.Background(), newMemThatFails(), keys); c != nil || !errors.Is(err, errTest) {
		t.Errorf("no peer: %v", err)
	}
}

func newMemThatFails() Transport { return joinFunc(func() (Conn, error) { return nil, errTest }) }

// lateConn calls atEnd when the last byte of the beginning has come.
type lateConn struct {
	Conn
	left  int
	atEnd func()
}

func (c *lateConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if c.left -= n; c.left == 0 {
		c.atEnd()
	}
	return n, err
}

func TestDialEndsWithContext(t *testing.T) {
	keys, _ := testKeys()
	tb := newTable(t)
	ctx, cancel := context.WithCancel(context.Background())
	join := joinFunc(func() (Conn, error) {
		c, err := tb.net.Join(ctx, keys.Topic)
		return &lateConn{c, 5 + helloSize + 5 + 32, cancel}, err
	})
	if c, err := Dial(ctx, join, keys); c != nil || err != context.Canceled {
		t.Errorf("%v", err)
	}
}

func TestDeriveKeysOfBadCode(t *testing.T) {
	if k, err := DeriveKeys("ABCD"); err != ErrBadCode || k != (Keys{}) {
		t.Errorf("%v, %v", k, err)
	}
}

func TestOldFailuresAreForgotten(t *testing.T) {
	var a attempts
	start := time.Unix(1e9, 0)
	for n := range maxRemotes {
		a.fail(string(rune('a'+n)), start.Add(time.Duration(n%2)*failureTime))
	}
	a.fail("new", start.Add(failureTime)) // half of them are a minute old
	if _, known := a.failed["new"]; !known || len(a.failed) != maxRemotes/2+1 {
		t.Errorf("%d remote ids are remembered, want %d", len(a.failed), maxRemotes/2+1)
	}
}

// oddGame is a game whose files cannot be read or stored, and whose turns are not made.
type oddGame struct{ *fakeGame }

func (oddGame) TurnFile(int) ([]byte, error)   { return nil, errTest }
func (oddGame) SubmitOrders(int, []byte) error { return errTest }
func (oddGame) Generate(time.Time) error       { return nil }

func TestHostTrouble(t *testing.T) {
	keys, _ := testKeys()
	s := NewServer(oddGame{&fakeGame{}}, keys, time.Now)
	_, err := s.TurnFile(0)
	wantRefusal(t, err, Refusal{Code: NoTurnFile})
	wantRefusal(t, s.ImportOrders(ordersFile(0, "")), Refusal{Code: HostTrouble})
	wantRefusal(t, s.ImportOrders([]byte("no orders")), Refusal{BadOrders, msgNotAGame})
	wantRefusal(t, s.ImportOrders(ordersFile(0, string(make([]byte, MaxOrdersFile)))), Refusal{BadOrders, msgBadOrders})
	s.GenerateNow()
	waitFor(t, "the turn", func() bool { _, making := s.Status(); return !making })
	if err := s.Err(); err == nil || err.Error() != "netplay: the turn was not made" {
		t.Errorf("Err = %v", err)
	}
	s.Close()
	l, _ := newMem().Host(keys.Topic)
	if err := s.Serve(l); err != net.ErrClosed {
		t.Errorf("Serve after Close: %v", err)
	}
	if _, err := l.Accept(); err != net.ErrClosed {
		t.Errorf("the listener is still open: %v", err)
	}
}

func TestBadRequestsEndConnection(t *testing.T) {
	tb := newTable(t)
	for name, request := range map[string][]byte{
		"unknown kind": message(99),
		"short login":  message(msgLogin, 0, 97),
		"half a login": message(msgLogin, 0, 97, 0, 0, 0)[:7],
	} {
		c := tb.dial(t, "a")
		if _, err := c.conn.Write(request); err != nil {
			t.Fatal(name, err)
		}
		if name == "half a login" {
			c.Close()
		} else if n, err := c.conn.Read(make([]byte, 1)); n != 0 || err != io.EOF {
			t.Errorf("%s: %d, %v", name, n, err)
		}
		waitFor(t, name, func() bool { tb.srv.mu.Lock(); defer tb.srv.mu.Unlock(); return len(tb.srv.conns) == 0 })
	}
}

func TestLANErrors(t *testing.T) {
	l := LAN{"127.0.0.1:99999"}
	if _, err := l.Host([32]byte{}); err == nil {
		t.Error("Host on a port that does not exist")
	}
	if _, err := l.Join(context.Background(), [32]byte{}); err == nil {
		t.Error("Join on a port that does not exist")
	}
}

func TestLocalAddresses(t *testing.T) {
	var addrs []net.Addr
	for _, s := range []string{"127.0.0.1/8", "192.0.2.5/24", "2001:db8::1/64", "169.254.1.1/16", "198.51.100.7/24"} {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		addrs = append(addrs, &net.IPNet{IP: ip, Mask: n.Mask})
	}
	if got := usableAddresses(addrs); len(got) != 2 || got[0] != "192.0.2.5" || got[1] != "198.51.100.7" {
		t.Errorf("%v", got)
	}
	for _, s := range LocalAddresses() {
		if a, err := netip.ParseAddr(s); err != nil || !a.Is4() || a.IsLoopback() {
			t.Error("an address that is no use to other devices")
		}
	}
}

func TestHalfFrame(t *testing.T) {
	var b bytes.Buffer
	writeFrame(&b, frame{frameData, 1, []byte("abc")})
	if _, err := readFrame(bytes.NewReader(b.Bytes()[:6])); err != io.ErrUnexpectedEOF {
		t.Errorf("%v", err)
	}
}

func TestPearDir(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	here, err1 := os.Stat(filepath.Dir(PearDir()))
	want, err2 := os.Stat(filepath.Dir(exe))
	if err1 != nil || err2 != nil || !os.SameFile(here, want) || filepath.Base(PearDir()) != "bare" {
		t.Error("not next to the program")
	}
}

func TestBareCannotStart(t *testing.T) {
	name := "bare"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dir := t.TempDir()
	for _, f := range []string{name, "stars-net.bundle"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("no program"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := NewPear(dir, "").Host([32]byte{}); err == nil || err == ErrNotInstalled {
		t.Errorf("Host: %v", err)
	}
}

func opened(id uint32) frame {
	return frame{frameOpened, id, make([]byte, remoteKeySize+handshakeHashSize)}
}

func TestPearWaitingConnections(t *testing.T) {
	w := newFakeWorklet()
	p := w.bridge.Pear()
	if p.State() != "" {
		t.Errorf("state %q before the start", p.State())
	}
	if _, err := p.Host([32]byte{1}); err != nil {
		t.Fatal(err)
	}
	w.expect(t, frameHost, 0, append([]byte{1}, make([]byte, 31)...))
	for id := range uint32(pearWaiting + 1) {
		w.says(opened(id + 1))
	}
	w.expect(t, frameClosed, pearWaiting+1, nil) // there is no room for the last one

	// Another topic: those who wait for the one before are sent away.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		c   Conn
		err error
	}
	joined := make(chan result, 1)
	go func() { c, err := p.Join(ctx, [32]byte{2}); joined <- result{c, err} }()
	for id := range uint32(pearWaiting) {
		w.expect(t, frameClosed, id+1, nil)
	}
	w.expect(t, frameJoin, 0, append([]byte{2}, make([]byte, 31)...))
	if w.starts != 1 {
		t.Errorf("%d starts", w.starts)
	}

	w.says(opened(50))
	first := <-joined
	if first.err != nil {
		t.Fatal(first.err)
	}
	first.c.Close()
	w.expect(t, frameClosed, 50, nil)
	if !first.c.(*pearConn).arrived([]byte("late"), 0) || first.c.(*pearConn).unread.Len() != 0 {
		t.Error("a closed connection keeps what arrives")
	}

	// One that ended while it waited is passed over.
	w.says(opened(51))
	w.says(frame{kind: frameClosed, conn: 51})
	w.says(opened(52))
	c, err := p.Join(ctx, [32]byte{2})
	if err != nil || c.(*pearConn).id != 52 {
		t.Errorf("joined %v, %v", c, err)
	}
	ended, end := context.WithCancel(ctx)
	end()
	if _, err := p.Join(ended, [32]byte{2}); err != context.Canceled {
		t.Errorf("Join without time: %v", err)
	}
	go func() { _, err := p.Join(ctx, [32]byte{2}); joined <- result{nil, err} }()
	time.Sleep(20 * time.Millisecond)
	w.bridge.Ended(w.session)
	if r := <-joined; r.err != errPearEnded {
		t.Errorf("Join when the program ends: %v", r.err)
	}
	if _, err := p.Host([32]byte{1}); err != nil || w.starts != 2 {
		t.Errorf("a new start: %v, %d starts", err, w.starts)
	}
}

func TestPearAcceptUntilClose(t *testing.T) {
	w := newFakeWorklet()
	l, err := w.bridge.Pear().Host([32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan error, 1)
	go func() { _, err := l.Accept(); accepted <- err }()
	time.Sleep(20 * time.Millisecond)
	l.Close()
	if err := <-accepted; err != net.ErrClosed {
		t.Errorf("Accept = %v", err)
	}
}

// A worklet that does not react to the end is stopped after three seconds.
func TestPearKilled(t *testing.T) {
	t.Parallel()
	w := newFakeWorklet()
	p := w.bridge.Pear()
	if _, err := p.Host([32]byte{}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := p.Close(); err != nil || w.stops == 0 || time.Since(start) < pearStopTime {
		t.Errorf("%v, %d stops after %v", err, w.stops, time.Since(start))
	}
	if p.worker != nil {
		t.Error("there is still a worker")
	}
}

// brokenPipe takes some frames, then nothing more.
type brokenPipe struct{ left int }

func (b *brokenPipe) Write(data []byte) (int, error) {
	if b.left--; b.left < 0 {
		return 0, errTest
	}
	return len(data), nil
}
func (*brokenPipe) Close() error { return nil }

func TestPearPipeBreaks(t *testing.T) {
	broken := func(frames int) (p *Pear, says *io.PipeWriter, kills *int) {
		in, out := io.Pipe()
		kills = new(int)
		return &Pear{launch: func() (*pearProgram, error) {
			return &pearProgram{in: &brokenPipe{frames}, out: in, wait: func() error { return nil }, kill: func() { *kills++; out.Close() }}, nil
		}}, out, kills
	}
	p, _, kills := broken(0)
	if _, err := p.Host([32]byte{}); err != errPearEnded {
		t.Errorf("Host = %v", err)
	}
	if <-p.worker.done; *kills == 0 {
		t.Error("the program still runs")
	}
	p, _, _ = broken(0)
	if _, err := p.Join(context.Background(), [32]byte{}); err != errPearEnded || p.joined {
		t.Errorf("Join = %v", err)
	}
	p, says, _ := broken(2)
	l, err := p.Host([32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFrame(says, opened(1)); err != nil {
		t.Fatal(err)
	}
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := c.Write(make([]byte, frameChunk+1)); n != frameChunk || err != errPearEnded {
		t.Errorf("Write = %d, %v; want one chunk", n, err)
	}
}
