//go:build !android

package netplay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestFrameRoundTrip(t *testing.T) {
	var b bytes.Buffer
	var sent []frame
	for kind := byte(frameHost); kind <= frameState; kind++ {
		sent = append(sent, frame{kind, 1 << (3 * kind), bytes.Repeat([]byte{kind}, int(kind-1)*1000)})
	}
	sent = append(sent, frame{frameData, 1<<32 - 1, make([]byte, maxFrame-frameHeader)})
	for _, f := range sent {
		if err := writeFrame(&b, f); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range sent {
		got, err := readFrame(&b)
		if err != nil || got.kind != want.kind || got.conn != want.conn || !bytes.Equal(got.payload, want.payload) {
			t.Errorf("kind %d: got kind %d, connection %d, %d bytes, %v", want.kind, got.kind, got.conn, len(got.payload), err)
		}
	}
	if err := writeFrame(io.Discard, frame{payload: make([]byte, maxFrame-frameHeader+1)}); err != errFrame {
		t.Errorf("writing too much: %v", err)
	}
	for _, size := range []uint32{0, frameHeader - 1, maxFrame + 1, 1<<32 - 1} {
		head := binary.LittleEndian.AppendUint32(nil, size)
		if n := testing.AllocsPerRun(10, func() {
			// Only the length is there: with an allocation the error would be EOF.
			if _, err := readFrame(bytes.NewReader(head)); err != errFrame {
				t.Errorf("length %d: %v", size, err)
			}
		}); n > 3 {
			t.Errorf("length %d: %v allocations", size, n)
		}
	}
}

func TestWorkletMissing(t *testing.T) {
	p := NewPear(t.TempDir())
	if _, err := p.Host([32]byte{1}); err != ErrNotInstalled {
		t.Errorf("Host: %v", err)
	}
	if _, err := p.Join(context.Background(), [32]byte{1}); err != ErrNotInstalled {
		t.Errorf("Join: %v", err)
	}
	if p.worker != nil {
		t.Error("a process was started")
	}
	if err := p.Close(); err != nil {
		t.Error(err)
	}
}

// bareDir is where tools/fetch_bare.go puts the runtime.
func bareDir(t *testing.T) string {
	dir := filepath.Join("..", "dist", "bare")
	if _, err := os.Stat(filepath.Join(dir, "stars-net.bundle")); err != nil {
		t.Skip("dist/bare is missing: run go run ./tools/fetch_bare.go")
	}
	built, err1 := os.ReadFile(filepath.Join("worklet", "stars-net.bundle"))
	used, err2 := os.ReadFile(filepath.Join(dir, "stars-net.bundle"))
	if err1 != nil || err2 != nil || !bytes.Equal(built, used) {
		t.Fatal("dist/bare has another stars-net.bundle than netplay/worklet: run go run ./tools/fetch_bare.go")
	}
	return dir
}

func TestChildEndsWithParent(t *testing.T) {
	p := NewPear(bareDir(t))
	p.mu.Lock()
	w, err := p.start()
	p.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.done:
		t.Fatal("the program does not run")
	case <-time.After(time.Second):
	}
	w.in.Close()
	select {
	case <-w.done:
		if code := w.cmd.ProcessState.ExitCode(); code != 0 {
			t.Errorf("exit status %d", code)
		}
	case <-time.After(5 * time.Second):
		w.cmd.Process.Kill()
		t.Error("the program still runs 5 seconds after its standard input ended")
	}
}

// A program that is not the expected one must not be able to block the app.
func TestPearProgramEnds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bare"), []byte("#!"+sh+"\nprintf 'nonsense that is no frame'\nexec sleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stars-net.bundle"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewPear(dir)
	defer p.Close()
	l, err := p.Host([32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Accept(); err != errPearEnded {
		t.Errorf("Accept = %v", err)
	}
}

func needNetwork(t *testing.T) string {
	if os.Getenv("STARS_NET_TESTS") != "1" {
		t.Skip("STARS_NET_TESTS=1 is not set: this test uses the public network")
	}
	return bareDir(t)
}

func TestPearLoopback(t *testing.T) {
	dir := needNetwork(t)
	var topic [32]byte
	rand.Read(topic[:])
	host, client := NewPear(dir), NewPear(dir)
	defer host.Close()
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	l, err := host.Host(topic)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	accepted := make(chan Conn, 1)
	go func() {
		c, _ := l.Accept()
		accepted <- c
	}()
	c, err := client.Join(ctx, topic)
	if err != nil {
		t.Fatalf("%v (host %q, client %q)", err, host.State(), client.State())
	}
	var h Conn
	select {
	case h = <-accepted:
	case <-ctx.Done():
	}
	if h == nil {
		t.Fatal("the host has no connection")
	}
	t.Logf("connected after %v", time.Since(start).Round(time.Millisecond))
	if b := binding(c); len(b) != handshakeHashSize || !bytes.Equal(b, binding(h)) {
		t.Error("the two ends have different bindings")
	}
	if c.RemoteID() == h.RemoteID() || len(c.RemoteID()) != 64 {
		t.Errorf("remote ids %q, %q", c.RemoteID(), h.RemoteID())
	}

	data := [2][]byte{make([]byte, 1<<20), make([]byte, 1<<20)}
	result := make(chan error, 4)
	for i, conn := range []Conn{c, h} {
		rand.Read(data[i])
		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		go func() {
			_, err := conn.Write(data[i])
			result <- err
		}()
	}
	for i, conn := range []Conn{c, h} {
		go func() {
			got := make([]byte, 1<<20)
			_, err := io.ReadFull(conn, got)
			if err == nil && !slices.Equal(got, data[1-i]) {
				t.Error("the bytes have changed")
			}
			result <- err
		}()
	}
	for range 4 {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}

	c.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if _, err := c.Read(make([]byte, 1)); !os.IsTimeout(err) {
		t.Errorf("read after the deadline: %v", err)
	}
	c.Close()
	if n, err := h.Read(make([]byte, 1)); err != io.EOF {
		t.Errorf("after the other side closed: %d, %v", n, err)
	}
	l.Close()
	if _, err := l.Accept(); err != net.ErrClosed {
		t.Errorf("Accept after Close: %v", err)
	}
}

// The protocol with its proof, bound to the encrypted connection.
func TestPearExchange(t *testing.T) {
	dir := needNetwork(t)
	// A random code: a fixed one would let two test runs meet each other.
	keys, err := DeriveKeys(NewCode())
	if err != nil {
		t.Fatal(err)
	}
	host, client := NewPear(dir), NewPear(dir)
	defer host.Close()
	defer client.Close()
	srv := NewServer(&fakeGame{}, keys, time.Now)
	defer srv.Close()
	l, err := host.Host(keys.Topic)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for range 2 { // the second time after hanging up
		c, err := Dial(ctx, client, keys)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Login(1, 9506); err != nil {
			t.Fatal(err)
		}
		if b, err := c.FetchTurn(); err != nil || len(b) != 100_000 {
			t.Errorf("turn file: %d bytes, %v", len(b), err)
		}
		c.Close()
	}
}

// The game of TestNetGameEqualsFileGame between three devices of the public network.
func TestNetGameOverPear(t *testing.T) {
	dir := needNetwork(t)
	r := newRealGame(t)
	keys, err := DeriveKeys(NewCode())
	if err != nil {
		t.Fatal(err)
	}
	devices := [3]*Pear{NewPear(dir), NewPear(dir), NewPear(dir)}
	for _, d := range devices {
		defer d.Close()
	}
	r.play(t, keys, devices[0], [2]Transport{devices[1], devices[2]}, 2)
}
