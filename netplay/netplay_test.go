package netplay

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeGame is a game of two people (0 and 1, passwords 97 and 9506), one
// computer player and a person without a password who is dead.
type fakeGame struct {
	mu     sync.Mutex
	year   int
	orders [4][]byte
	calls  int
	hold   chan struct{} // Generate waits for it
	broken bool
}

type fakeError int

func (fakeError) Error() string        { return "refused" }
func (e fakeError) MessageNumber() int { return int(e) }

func (g *fakeGame) Year() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.year
}

func (g *fakeGame) Players() []Player {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := []Player{{"One", NoOrders, false, 97}, {"Two", NoOrders, false, 9506}, {"Robot", TurnedIn, true, 5}, {"Gone", Dead, false, 0}}
	for i := range 2 {
		if g.orders[i] != nil {
			p[i].State = TurnedIn
		}
	}
	return p
}

func (g *fakeGame) TurnFile(player int) ([]byte, error) {
	return bytes.Repeat([]byte{byte('A' + player)}, 100_000), nil
}

func (g *fakeGame) UniverseFile() ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.broken {
		return nil, errors.New("broken")
	}
	return []byte("universe"), nil
}

func (g *fakeGame) SubmitOrders(player int, file []byte) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(file) > 18 && file[18] == 'x' {
		return fakeError(29)
	}
	g.orders[player] = file
	return nil
}

func (g *fakeGame) Generate(time.Time) error {
	if g.hold != nil {
		<-g.hold
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	if g.broken {
		return errors.New("broken")
	}
	g.year++
	g.orders = [4][]byte{}
	return nil
}

func (g *fakeGame) stored(player int) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.orders[player]
}

// ordersFile has the header block of an orders file of player, then rest.
func ordersFile(player int, rest string) []byte {
	b := binary.LittleEndian.AppendUint16(nil, 8<<10|16)
	b = append(b, "J3J3....****"...)
	b = binary.LittleEndian.AppendUint16(b, uint16(77<<5|player))
	return append(append(b, 1, 1), rest...)
}

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// The derivation is slow, so all tests share the keys, which nothing changes.
var testKeys = sync.OnceValues(func() (Keys, Keys) {
	a, err1 := DeriveKeys("ABCD-EFGH-JKLM")
	b, err2 := DeriveKeys("abcd efgh jkln")
	if err1 != nil || err2 != nil {
		panic("keys")
	}
	return a, b
})

type table struct {
	game  *fakeGame
	clock *fakeClock
	srv   *Server
	net   *memTransport
}

func newTable(t testing.TB) *table {
	keys, _ := testKeys()
	tb := &table{&fakeGame{}, &fakeClock{t: time.Unix(1e9, 0)}, nil, newMem()}
	tb.srv = NewServer(tb.game, keys, tb.clock.now)
	l, _ := tb.net.Host(keys.Topic)
	go tb.srv.Serve(l)
	t.Cleanup(tb.srv.Close)
	return tb
}

func (tb *table) dial(t testing.TB, id string) *Client {
	t.Helper()
	keys, _ := testKeys()
	c, err := Dial(context.Background(), tb.net.as(id), keys)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func (tb *table) login(t testing.TB, id string, player int, hash uint32) *Client {
	t.Helper()
	c := tb.dial(t, id)
	if err := c.Login(player, hash); err != nil {
		t.Fatal(err)
	}
	return c
}

func wantRefusal(t *testing.T, err error, want Refusal) {
	t.Helper()
	var r Refusal
	if !errors.As(err, &r) || r != want {
		t.Errorf("error = %v, want %v", err, want)
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func TestCodeKeysStable(t *testing.T) {
	a, other := testKeys()
	again, err := DeriveKeys(" abcdefgh-jklm")
	if err != nil || again != a {
		t.Errorf("another run gives other keys (%v)", err)
	}
	if a.Topic == a.proof || a.Topic == other.Topic || a.proof == other.proof || a.Topic == other.proof {
		t.Error("two keys are equal")
	}
	// Fixed: an update of the app must still find the other devices. Computed
	// with Python's hashlib.pbkdf2_hmac.
	const topic = "2d22a3dc6193eecc8820c123f3daab1bfd34491efe1c0758c0a1918082e484f3"
	if got := hex.EncodeToString(a.Topic[:]); got != topic {
		t.Errorf("topic = %s", got)
	}
	for _, bad := range []string{"", "ABCD-EFGH-JKL", "ABCD-EFGH-JKLMN", "ABCD-EFGH-JKL0", "ABCD-EFGH-JKLÄ"} {
		if _, err := DeriveKeys(bad); err != ErrBadCode {
			t.Errorf("%q: %v", bad, err)
		}
	}
	code := NewCode()
	if p, err := ParseCode(code); err != nil || p != code || len(code) != 14 || code == NewCode() {
		t.Errorf("new code %q -> %q, %v", code, p, err)
	}
}

func TestExchange(t *testing.T) {
	tb := newTable(t)
	c := tb.dial(t, "a")
	st, err := c.Status()
	if err != nil || len(st.Players) != 4 || st.SecondsLeft != -1 || !st.Players[0].HasPassword || st.Players[3].HasPassword || !st.Players[2].Computer {
		t.Fatalf("status %+v, %v", st, err)
	}
	_, err = c.FetchTurn()
	wantRefusal(t, err, Refusal{Code: WrongLogin})
	_, err = c.FetchUniverse()
	wantRefusal(t, err, Refusal{Code: WrongLogin})
	wantRefusal(t, c.SubmitOrders(ordersFile(0, "")), Refusal{Code: WrongLogin})
	wantRefusal(t, c.Login(2, 5), Refusal{Code: WrongLogin}) // a computer player
	wantRefusal(t, c.Login(9, 0), Refusal{Code: WrongLogin})
	if err := c.Login(3, 1234); err != nil { // no password
		t.Error(err)
	}
	if err := c.Login(1, 9506); err != nil {
		t.Fatal(err)
	}
	if b, err := c.FetchTurn(); err != nil || len(b) != 100_000 || b[0] != 'B' {
		t.Errorf("turn file: %d bytes, %v", len(b), err)
	}
	if b, err := c.FetchUniverse(); err != nil || string(b) != "universe" {
		t.Errorf("universe file %q, %v", b, err)
	}
	tb.game.mu.Lock()
	tb.game.broken = true
	tb.game.mu.Unlock()
	_, err = c.FetchUniverse()
	wantRefusal(t, err, Refusal{Code: NoTurnFile})
	tb.game.mu.Lock()
	tb.game.broken = false
	tb.game.mu.Unlock()
	wantRefusal(t, c.SubmitOrders(ordersFile(1, "x")), Refusal{BadOrders, 29})
	wantRefusal(t, c.SubmitOrders([]byte("junk")), Refusal{BadOrders, 13})
	if err := c.SubmitOrders(ordersFile(1, "ok")); err != nil || !bytes.Equal(tb.game.stored(1), ordersFile(1, "ok")) {
		t.Errorf("orders not stored: %v", err)
	}
	// By hand, for the player that the file names.
	wantRefusal(t, tb.srv.ImportOrders(ordersFile(2, "")), Refusal{BadOrders, 3})
	wantRefusal(t, tb.srv.ImportOrders(ordersFile(31, "")), Refusal{BadOrders, 3})
	if b, err := tb.srv.TurnFile(0); err != nil || b[0] != 'A' {
		t.Error(err)
	}
	if err := tb.srv.ImportOrders(ordersFile(0, "")); err != nil {
		t.Error(err)
	}
	waitFor(t, "a turn after the import", func() bool { return tb.game.Year() == 1 })
}

// record keeps what a client receives.
type record struct {
	Conn
	got bytes.Buffer
}

func (r *record) Read(b []byte) (int, error) {
	n, err := r.Conn.Read(b)
	r.got.Write(b[:n])
	return n, err
}

func TestWrongCode(t *testing.T) {
	tb := newTable(t)
	_, other := testKeys()
	c, _ := tb.net.Join(context.Background(), other.Topic)
	r := &record{Conn: c}
	if err := clientHello(r, &other); err != ErrNotAccepted {
		t.Errorf("hello = %v", err)
	}
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("still connected: %v", err)
	}
	// The host's own Hello, whose 32 random bytes say nothing, and no more.
	if got := r.got.Bytes(); len(got) != 5+helloSize || got[4] != msgHello || got[5] != protocolVersion {
		t.Errorf("received %x", got)
	}
}

// An answer from one connection or side must not work in another.
func TestProofIsBound(t *testing.T) {
	k, _ := testKeys()
	a, b := make([]byte, nonceSize), bytes.Repeat([]byte{1}, nonceSize)
	proofs := [][]byte{k.proofOf("client", a, b, nil), k.proofOf("host", a, b, nil), k.proofOf("client", b, a, nil), k.proofOf("client", a, a, nil), k.proofOf("client", b, b, nil), k.proofOf("client", a, b, []byte{1})}
	for i := range proofs {
		for j := range i {
			if bytes.Equal(proofs[i], proofs[j]) {
				t.Errorf("proofs %d and %d are equal", i, j)
			}
		}
	}
}

func TestMessageBeforeHello(t *testing.T) {
	tb := newTable(t)
	c, _ := tb.net.Join(context.Background(), [32]byte{})
	if err := writeMessage(c, time.Second, msgFetchTurn, nil); err != nil {
		t.Fatal(err)
	}
	if n, err := c.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("read %d, %v; want the end", n, err)
	}
}

func TestWrongPassword(t *testing.T) {
	tb := newTable(t)
	c := tb.dial(t, "a")
	if err := c.Login(0, 97); err != nil {
		t.Fatal(err)
	}
	// A failed login also ends the one before.
	wantRefusal(t, c.Login(1, 97), Refusal{Code: WrongLogin})
	b, err := c.FetchTurn()
	wantRefusal(t, err, Refusal{Code: WrongLogin})
	if b != nil {
		t.Error("the turn file was sent")
	}
	for range 4 {
		wantRefusal(t, c.Login(1, 97), Refusal{Code: WrongLogin})
	}
	wantRefusal(t, c.Login(1, 9506), Refusal{Code: TooManyTries})
	tb.clock.add(time.Minute)
	if err := c.Login(1, 9506); err != nil {
		t.Error(err)
	}
}

func TestOrdersForOtherPlayer(t *testing.T) {
	tb := newTable(t)
	c := tb.login(t, "a", 0, 97)
	wantRefusal(t, c.SubmitOrders(ordersFile(1, "")), Refusal{BadOrders, 3})
	if tb.game.stored(0) != nil || tb.game.stored(1) != nil {
		t.Error("something was stored")
	}
}

func TestOrdersTooLarge(t *testing.T) {
	tb := newTable(t)
	c := tb.login(t, "a", 0, 97)
	wantRefusal(t, c.SubmitOrders(ordersFile(0, strings.Repeat("a", MaxOrdersFile))), Refusal{BadOrders, 1})
	// Only the head: the answer must come without the body.
	head := binary.LittleEndian.AppendUint32(nil, 64<<10+1)
	if _, err := c.conn.Write(append(head, msgSubmitOrders)); err != nil {
		t.Fatal(err)
	}
	b, err := expect(c.conn, time.Second, msgRefused, refusedSize)
	if err != nil || b[0] != byte(BadOrders) {
		t.Errorf("answer %v, %v", b, err)
	}
	if _, err := c.conn.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("still connected: %v", err)
	}
	if tb.game.stored(0) != nil {
		t.Error("something was stored")
	}
	d := tb.login(t, "a", 0, 97)
	if err := d.SubmitOrders(ordersFile(0, strings.Repeat("a", MaxOrdersFile-18))); err != nil {
		t.Errorf("64 KiB: %v", err)
	}
}

func TestRateLimit(t *testing.T) {
	tb := newTable(t)
	keys, other := testKeys()
	ctx := context.Background()
	for i := range 5 {
		if _, err := Dial(ctx, tb.net.as("bad"), other); err != ErrNotAccepted {
			t.Fatalf("attempt %d: %v", i, err)
		}
		waitFor(t, "the count", func() bool {
			tb.srv.failures.mu.Lock()
			defer tb.srv.failures.mu.Unlock()
			return len(tb.srv.failures.failed["bad"]) == i+1
		})
	}
	atOnce := func() {
		t.Helper()
		c, _ := tb.net.as("bad").Join(ctx, keys.Topic)
		if n, err := c.Read(make([]byte, 1)); n != 0 || err != io.EOF {
			t.Errorf("not refused at once: %d, %v", n, err)
		}
	}
	atOnce()
	tb.clock.add(59 * time.Second)
	atOnce()
	if _, err := Dial(ctx, tb.net.as("bad"), keys); err == nil {
		t.Error("the correct code is accepted within the minute")
	}
	tb.dial(t, "good") // others are not concerned
	tb.clock.add(time.Second)
	tb.dial(t, "bad")

	var a attempts
	for i := range 3 * maxRemotes {
		a.fail(string(rune(i)), time.Unix(int64(i/100), 0))
	}
	if len(a.failed) > maxRemotes {
		t.Errorf("%d remote ids are remembered", len(a.failed))
	}
}

func TestConnectionLimits(t *testing.T) {
	tb := newTable(t)
	if maxConnsOfRemote != 8 {
		t.Errorf("one device may have %d connections, want 8", maxConnsOfRemote)
	}
	for i := range maxConns {
		tb.dial(t, string(rune('a'+i/maxConnsOfRemote)))
		if i == maxConnsOfRemote-1 {
			c, _ := tb.net.as("a").Join(context.Background(), [32]byte{})
			if _, err := c.Read(make([]byte, 1)); err != io.EOF {
				t.Errorf("one device has too many connections: %v", err)
			}
		}
	}
	c, _ := tb.net.as("z").Join(context.Background(), [32]byte{})
	if _, err := c.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("too many connections: %v", err)
	}
}

func TestDeadline(t *testing.T) {
	tb := newTable(t)
	tb.srv.SetTurnTime(time.Hour)
	c := tb.login(t, "a", 0, 97)
	if err := c.SubmitOrders(ordersFile(0, "")); err != nil {
		t.Fatal(err)
	}
	tb.clock.add(time.Hour - time.Second)
	tb.srv.Poll()
	if st, err := c.Status(); err != nil || st.Year != 0 || st.SecondsLeft != 1 || st.Players[0].State != TurnedIn || st.Players[1].State != NoOrders {
		t.Errorf("before the deadline: %+v, %v", st, err)
	}
	tb.clock.add(time.Second)
	tb.srv.Poll()
	waitFor(t, "the turn", func() bool { st, making := tb.srv.Status(); return !making && st.Year == 1 })
	tb.srv.Poll()
	if st, err := c.Status(); err != nil || st.Year != 1 || st.SecondsLeft != 3600 {
		t.Errorf("the next year: %+v, %v", st, err)
	}
}

func TestAllInMakesTurn(t *testing.T) {
	tb := newTable(t)
	tb.game.hold = make(chan struct{})
	tb.srv.SetTurnTime(time.Hour)
	a, b := tb.login(t, "a", 0, 97), tb.login(t, "b", 1, 9506)
	if err := a.SubmitOrders(ordersFile(0, "")); err != nil {
		t.Fatal(err)
	}
	if err := b.SubmitOrders(ordersFile(1, "")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the making", func() bool { _, making := tb.srv.Status(); return making })
	_, err := a.Status()
	wantRefusal(t, err, Refusal{Code: TryAgain})
	_, err = a.FetchTurn()
	wantRefusal(t, err, Refusal{Code: TryAgain})
	_, err = a.FetchUniverse()
	wantRefusal(t, err, Refusal{Code: TryAgain})
	wantRefusal(t, a.SubmitOrders(ordersFile(0, "")), Refusal{Code: TryAgain})
	wantRefusal(t, a.Login(0, 97), Refusal{Code: TryAgain})
	close(tb.game.hold)
	waitFor(t, "the turn", func() bool { st, err := a.Status(); return err == nil && st.Year == 1 })
}

func TestFailedTurn(t *testing.T) {
	tb := newTable(t)
	tb.game.broken = true
	tb.srv.GenerateNow()
	waitFor(t, "the error", func() bool { return tb.srv.Err() != nil })
	tb.srv.SetTurnTime(time.Second)
	tb.clock.add(time.Second)
	tb.srv.Poll()
	waitFor(t, "the second error", func() bool { return tb.srv.Err() != nil })
	tb.srv.Poll() // must not try again by itself
	tb.srv.Close()
	if tb.game.calls != 2 {
		t.Errorf("%d attempts", tb.game.calls)
	}
}

func TestLanTransport(t *testing.T) {
	keys, other := testKeys()
	srv := NewServer(&fakeGame{}, keys, time.Now)
	l, err := LAN{"127.0.0.1:0"}.Host(keys.Topic)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error)
	go func() { served <- srv.Serve(l) }()
	lan := LAN{net.JoinHostPort("127.0.0.1", strconv.Itoa(l.(*LANListener).Port()))}
	if _, err := Dial(context.Background(), lan, other); err != ErrNotAccepted {
		t.Errorf("wrong code: %v", err)
	}
	c, err := Dial(context.Background(), lan, keys)
	if err != nil {
		t.Fatal(err)
	}
	if c.conn.RemoteID() != "127.0.0.1" {
		t.Errorf("remote id %q", c.conn.RemoteID())
	}
	if err := c.Login(1, 9506); err != nil {
		t.Fatal(err)
	}
	if b, err := c.FetchTurn(); err != nil || len(b) != 100_000 {
		t.Errorf("turn file: %d bytes, %v", len(b), err)
	}
	srv.Close()
	if err := <-served; !errors.Is(err, net.ErrClosed) {
		t.Errorf("Serve = %v", err)
	}
	if _, err := c.Status(); err == nil {
		t.Error("still connected after Close")
	}
	for in, want := range map[string]string{"10.0.0.1": "10.0.0.1:2426", "10.0.0.1:5": "10.0.0.1:5", "": ":2426", "::1": "[::1]:2426", "[::1]": "[::1]:2426"} {
		if got := (LAN{in}).address(); got != want {
			t.Errorf("address of %q = %q", in, got)
		}
	}
}

func FuzzMessages(f *testing.F) {
	msg := func(kind byte, body []byte) []byte {
		return append(append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), kind), body...)
	}
	login := msg(msgLogin, []byte{0, 97, 0, 0, 0})
	f.Add(msg(msgStatus, nil))
	f.Add(append(login, msg(msgSubmitOrders, ordersFile(0, "abc"))...))
	f.Add(append(login, msg(msgFetchTurn, nil)...))
	f.Add(append(login, 0, 4, 1, 0, msgSubmitOrders))
	f.Add([]byte{255, 255, 255, 255, msgSubmitOrders})
	f.Fuzz(func(t *testing.T, stream []byte) {
		keys, _ := testKeys()
		game := &fakeGame{}
		srv := NewServer(game, keys, time.Now)
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			if clientHello(memConn{b, "h"}, &keys) != nil {
				t.Error("hello failed")
				return
			}
			go io.Copy(io.Discard, b)
			b.Write(stream)
		}()
		srv.talk(memConn{a, "c"})
		a.Close()
		srv.Close()
		for i, o := range game.orders {
			if o == nil {
				continue
			}
			if p, err := playerOfFile(o); err != nil || p != i || len(o) > MaxOrdersFile {
				t.Errorf("player %d has the orders of %d (%v)", i, p, err)
			}
		}
		if _, err := srv.TurnFile(0); err != nil && !srv.closed {
			t.Error(err)
		}
	})
}
