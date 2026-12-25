package netplay

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"testing"
	"time"
)

// fakeWorklet is the app's side of the bridge.
type fakeWorklet struct {
	bridge  *WorkletBridge
	starts  int
	stops   int
	refuses error
	got     chan frame
}

func newFakeWorklet() *fakeWorklet {
	w := &fakeWorklet{got: make(chan frame, 100)}
	w.bridge = NewWorkletBridge(w)
	return w
}

func (w *fakeWorklet) StartWorklet() error { w.starts++; return w.refuses }
func (w *fakeWorklet) StopWorklet()        { w.stops++ }
func (w *fakeWorklet) SendToWorklet(data []byte) {
	f, err := readFrame(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	w.got <- f
}

func (w *fakeWorklet) says(f frame) {
	var b bytes.Buffer
	writeFrame(&b, f)
	for _, half := range [][]byte{b.Bytes()[:3], b.Bytes()[3:]} { // frames do not arrive in one piece
		w.bridge.Received(half)
	}
}

func (w *fakeWorklet) expect(t *testing.T, kind byte, conn uint32, payload []byte) {
	t.Helper()
	select {
	case f := <-w.got:
		if f.kind != kind || f.conn != conn || !bytes.Equal(f.payload, payload) {
			t.Fatalf("the worklet got kind %d, connection %d, %q; want %d, %d, %q", f.kind, f.conn, f.payload, kind, conn, payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the worklet got nothing, want kind %d", kind)
	}
}

func TestAndroidTransportFrames(t *testing.T) {
	w := newFakeWorklet()
	w.bridge.Received([]byte("before a start this goes nowhere"))
	w.bridge.Ended()
	p := w.bridge.Pear()
	topic := [32]byte{1, 2, 3}
	l, err := p.Host(topic)
	if err != nil {
		t.Fatal(err)
	}
	w.expect(t, frameHost, 0, topic[:])

	key, hash := bytes.Repeat([]byte{7}, remoteKeySize), bytes.Repeat([]byte{8}, handshakeHashSize)
	w.says(frame{frameOpened, 5, append(bytes.Clone(key), hash...)})
	w.says(frame{kind: frameState, payload: []byte("connected")})
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	if c.RemoteID() != hex.EncodeToString(key) || !bytes.Equal(binding(c), hash) {
		t.Errorf("remote %s, binding %x", c.RemoteID(), binding(c))
	}

	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	w.says(frame{frameData, 5, []byte("from the player")})
	b := make([]byte, 15)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "from the player" {
		t.Errorf("read %q, %v", b, err)
	}
	if n, err := c.Write([]byte("from the host")); n != 13 || err != nil {
		t.Errorf("write: %d, %v", n, err)
	}
	w.expect(t, frameData, 5, []byte("from the host"))

	w.says(frame{kind: frameClosed, conn: 5})
	if n, err := c.Read(b); n != 0 || err != io.EOF {
		t.Errorf("read after closed: %d, %v", n, err)
	}
	if p.State() != "connected" {
		t.Errorf("state %q", p.State())
	}

	l.Close()
	w.expect(t, frameLeave, 0, nil)
	if _, err := l.Accept(); err != net.ErrClosed {
		t.Errorf("Accept after Close: %v", err)
	}
	go w.bridge.Ended()
	if err := p.Close(); err != nil {
		t.Error(err)
	}
	w.expect(t, frameEnd, 0, nil)
	if w.starts != 1 || w.stops == 0 {
		t.Errorf("%d starts, %d stops", w.starts, w.stops)
	}

	// The same bridge once more, for a player.
	p = w.bridge.Pear()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	joined := make(chan error, 1)
	go func() {
		c, err := p.Join(ctx, topic)
		if err == nil && c.RemoteID() != hex.EncodeToString(key) {
			err = errors.New("another remote")
		}
		joined <- err
	}()
	w.expect(t, frameJoin, 0, topic[:])
	w.says(frame{frameOpened, 1, append(bytes.Clone(key), hash...)})
	if err := <-joined; err != nil {
		t.Error(err)
	}
	// A worklet that sends nonsense is stopped, and what it still sends blocks nobody.
	w.bridge.Received(bytes.Repeat([]byte{255}, 100))
	w.bridge.Received([]byte("more"))
	select {
	case <-p.worker.done:
	case <-ctx.Done():
		t.Error("the transport still reads")
	}
}

// The rules of net.Conn, which the server of the host relies on.
func TestPearConnEnds(t *testing.T) {
	w := newFakeWorklet()
	p := w.bridge.Pear()
	l, err := p.Host([32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	<-w.got
	open := func(id uint32) Conn {
		w.says(frame{frameOpened, id, make([]byte, remoteKeySize+handshakeHashSize)})
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	b := []byte("x")
	c := open(1)
	c.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	if _, err := c.Read(b); err != os.ErrDeadlineExceeded {
		t.Errorf("a late read: %v", err)
	}
	c.SetReadDeadline(time.Time{})
	c.SetWriteDeadline(time.Now())
	if _, err := c.Write(b); err != os.ErrDeadlineExceeded {
		t.Errorf("a late write: %v", err)
	}
	c.SetReadDeadline(time.Now().Add(time.Hour))
	c.Close()
	w.expect(t, frameClosed, 1, nil)
	c.Close() // sends nothing more, as the next expect shows
	if _, err := c.Read(b); err != net.ErrClosed {
		t.Errorf("read after Close: %v", err)
	}
	if _, err := c.Write(b); err != net.ErrClosed {
		t.Errorf("write after Close: %v", err)
	}

	c = open(2)
	w.says(frame{frameData, 2, make([]byte, maxFrame-frameHeader)})
	w.says(frame{frameData, 2, make([]byte, maxFrame-frameHeader)})
	w.says(frame{frameData, 2, make([]byte, 100)}) // more than an unread request may have
	w.expect(t, frameClosed, 2, nil)

	c = open(3)
	w.says(frame{kind: frameClosed, conn: 3})
	c.Read(b)
	if _, err := c.Write(b); err != io.ErrClosedPipe {
		t.Errorf("write to a player who left: %v", err)
	}
	c.Close()
	w.bridge.Ended()
	if _, err := l.Accept(); err != errPearEnded {
		t.Errorf("Accept after the end: %v", err)
	}
	if p.State() != errPearEnded.Error() {
		t.Errorf("state %q", p.State())
	}
	select {
	case f := <-w.got:
		t.Errorf("the worklet got kind %d", f.kind)
	default:
	}
}

func TestWorkletDoesNotStart(t *testing.T) {
	w := newFakeWorklet()
	w.refuses = errors.New("no library for this device")
	if _, err := w.bridge.Pear().Host([32]byte{}); err != w.refuses {
		t.Errorf("Host: %v", err)
	}
}
