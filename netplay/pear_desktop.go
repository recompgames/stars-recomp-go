//go:build !android

package netplay

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// ErrNotInstalled is the error of Host and Join when the bare program is missing.
var ErrNotInstalled = errors.New("internet play is not installed; local network play still works")

var errPearEnded = errors.New("the internet play program has ended")

const (
	pearStopTime  = 3 * time.Second // for leaving the swarm properly, before the program is killed
	pearWriteTime = 10 * time.Second
	pearWaiting   = 32 // connections that nobody has accepted yet
	// What a peer may send ahead of the reader. Requests to a host are small.
	maxUnreadHost = 2 << 20
	maxUnreadJoin = maxTurnFile + 1<<20

	remoteKeySize     = 32
	handshakeHashSize = 64
)

// Pear is the Transport over the internet. It starts the bare program, which
// runs worklet/index.js: that joins the topic in a Hyperswarm and relays the
// bytes of its connections. A Pear is host or client of one topic at a time;
// a new Host or Join of another topic ends the one before. Close it at the end.
type Pear struct {
	dir string

	mu     sync.Mutex
	worker *pearWorker
	topic  [32]byte
	joined bool // topic is the one that was joined
}

// NewPear makes the transport from a folder that tools/fetch_bare.go filled.
func NewPear(dir string) *Pear { return &Pear{dir: dir} }

// PearDir is the folder "bare" next to the program that runs.
func PearDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "bare"
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Join(filepath.Dir(exe), "bare")
}

// start answers the running worker, or starts one. p.mu is held.
func (p *Pear) start() (*pearWorker, error) {
	if p.worker != nil {
		select {
		case <-p.worker.done:
		default:
			return p.worker, nil
		}
	}
	p.worker, p.joined = nil, false
	program := filepath.Join(p.dir, "bare")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	bundle := filepath.Join(p.dir, "stars-net.bundle")
	for _, f := range []string{program, bundle} {
		if _, err := os.Stat(f); err != nil {
			return nil, ErrNotInstalled
		}
	}
	cmd := exec.Command(program, bundle)
	hideWindow(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	w := &pearWorker{cmd: cmd, in: in, conns: map[uint32]*pearConn{}, state: "looking",
		incoming: make(chan *pearConn, pearWaiting), done: make(chan struct{})}
	go w.read(out)
	p.worker = w
	return w, nil
}

// Host implements Transport.
func (p *Pear) Host(topic [32]byte) (Listener, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w, err := p.start()
	if err != nil {
		return nil, err
	}
	p.joined = false
	w.begin(maxUnreadHost)
	if err := w.send(frame{kind: frameHost, payload: topic[:]}); err != nil {
		return nil, err
	}
	return &pearListener{w: w, closed: make(chan struct{})}, nil
}

// Join implements Transport. Each call answers another connection under the
// topic, because the first peer that answers need not be the host.
func (p *Pear) Join(ctx context.Context, topic [32]byte) (Conn, error) {
	p.mu.Lock()
	w, err := p.start()
	if err == nil && !(p.joined && p.topic == topic) {
		w.begin(maxUnreadJoin)
		err = w.send(frame{kind: frameJoin, payload: topic[:]})
		p.topic, p.joined = topic, err == nil
	}
	p.mu.Unlock()
	if err != nil {
		return nil, err
	}
	for {
		select {
		case c := <-w.incoming:
			if c.over() {
				continue // it ended while it waited
			}
			return c, nil
		case <-w.done:
			return nil, errPearEnded
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// State is what the network program reports, for the screens: "looking",
// "connected" or the text of an error.
func (p *Pear) State() string {
	p.mu.Lock()
	w := p.worker
	p.mu.Unlock()
	if w == nil {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.state
}

// Close ends all connections and the program, and waits until it is gone.
func (p *Pear) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if w := p.worker; w != nil {
		w.in.Close() // it leaves the swarm and exits
		select {
		case <-w.done:
		case <-time.After(pearStopTime):
			w.cmd.Process.Kill()
			<-w.done
		}
		p.worker, p.joined = nil, false
	}
	return nil
}

type pearListener struct {
	w      *pearWorker
	once   sync.Once
	closed chan struct{}
}

func (l *pearListener) Accept() (Conn, error) {
	select {
	case <-l.closed:
		return nil, net.ErrClosed
	default:
	}
	select {
	case c := <-l.w.incoming:
		return c, nil
	case <-l.w.done:
		return nil, errPearEnded
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pearListener) Close() error {
	var err error
	l.once.Do(func() {
		close(l.closed)
		err = l.w.send(frame{kind: frameLeave})
	})
	return err
}

// pearWorker is one running bare program.
type pearWorker struct {
	cmd      *exec.Cmd
	incoming chan *pearConn
	done     chan struct{} // closed when the program is gone

	writing sync.Mutex
	in      io.WriteCloser

	mu        sync.Mutex
	conns     map[uint32]*pearConn
	maxUnread int
	state     string
}

// begin forgets the connections of the topic before.
func (w *pearWorker) begin(maxUnread int) {
	w.mu.Lock()
	w.maxUnread = maxUnread
	w.state = "looking"
	w.mu.Unlock()
	for {
		select {
		case c := <-w.incoming:
			c.Close()
		default:
			return
		}
	}
}

func (w *pearWorker) send(f frame) error {
	w.writing.Lock()
	defer w.writing.Unlock()
	// The program always reads, so this blocks only when it hangs. Where a pipe
	// has no deadlines the call does nothing.
	if d, ok := w.in.(interface{ SetWriteDeadline(time.Time) error }); ok {
		d.SetWriteDeadline(time.Now().Add(pearWriteTime))
	}
	if err := writeFrame(w.in, f); err != nil {
		w.cmd.Process.Kill() // half a frame may have been written
		return errPearEnded
	}
	return nil
}

// read carries out the frames of the program until it ends.
func (w *pearWorker) read(out io.Reader) {
	r := bufio.NewReader(out)
	for {
		f, err := readFrame(r)
		if err != nil {
			break
		}
		w.handle(f)
	}
	w.cmd.Process.Kill() // it has ended, or it sent nonsense
	w.cmd.Wait()
	w.mu.Lock()
	conns := w.conns
	w.conns = map[uint32]*pearConn{}
	w.state = errPearEnded.Error()
	w.mu.Unlock()
	for _, c := range conns {
		c.finish()
	}
	close(w.done)
}

func (w *pearWorker) handle(f frame) {
	w.mu.Lock()
	c := w.conns[f.conn]
	maxUnread := w.maxUnread
	switch f.kind {
	case frameState, frameError:
		w.state = string(f.payload)
	case frameClosed:
		delete(w.conns, f.conn)
	case frameOpened:
		if len(f.payload) == remoteKeySize+handshakeHashSize {
			c = &pearConn{w: w, id: f.conn, remote: hex.EncodeToString(f.payload[:remoteKeySize]), hash: f.payload[remoteKeySize:]}
			c.cond.L = &c.mu
			w.conns[f.conn] = c
		}
	}
	w.mu.Unlock()
	if c == nil {
		return // closed on this side in the meantime
	}
	switch f.kind {
	case frameOpened:
		select {
		case w.incoming <- c:
		default:
			go c.Close() // nobody accepts; not here, so that this side goes on reading
		}
	case frameData:
		if !c.arrived(f.payload, maxUnread) {
			go c.Close()
		}
	case frameClosed:
		c.finish()
	}
}

// pearConn is one connection of the swarm.
type pearConn struct {
	w      *pearWorker
	id     uint32
	remote string
	hash   []byte

	mu            sync.Mutex
	cond          sync.Cond
	unread        bytes.Buffer
	ended         bool // by the other side
	closed        bool // by this side
	readDeadline  time.Time
	writeDeadline time.Time
	timer         *time.Timer
}

// RemoteID is the public key of the other device in the swarm.
func (c *pearConn) RemoteID() string { return c.remote }

// Binding is the hash of the encrypted connection's handshake.
func (c *pearConn) Binding() []byte { return c.hash }

func (c *pearConn) arrived(b []byte, limit int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return true
	}
	if c.unread.Len()+len(b) > limit {
		return false
	}
	c.unread.Write(b)
	c.cond.Broadcast()
	return true
}

func (c *pearConn) finish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended = true
	c.cond.Broadcast()
}

func (c *pearConn) over() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ended || c.closed
}

func (c *pearConn) Read(b []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		switch {
		case c.closed:
			return 0, net.ErrClosed
		case !c.readDeadline.IsZero() && !time.Now().Before(c.readDeadline):
			return 0, os.ErrDeadlineExceeded
		case c.unread.Len() > 0 || len(b) == 0:
			return c.unread.Read(b)
		case c.ended:
			return 0, io.EOF
		}
		c.cond.Wait()
	}
}

// Write hands the bytes to the program, which keeps them until they are sent
// and drops a peer that does not read.
func (c *pearConn) Write(b []byte) (int, error) {
	done := 0
	for done < len(b) {
		c.mu.Lock()
		closed, ended := c.closed, c.ended
		late := !c.writeDeadline.IsZero() && !time.Now().Before(c.writeDeadline)
		c.mu.Unlock()
		switch {
		case closed:
			return done, net.ErrClosed
		case ended:
			return done, io.ErrClosedPipe
		case late:
			return done, os.ErrDeadlineExceeded
		}
		n := min(len(b)-done, frameChunk)
		if err := c.w.send(frame{frameData, c.id, b[done : done+n]}); err != nil {
			return done, err
		}
		done += n
	}
	return done, nil
}

func (c *pearConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readDeadline = t
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if !t.IsZero() {
		c.timer = time.AfterFunc(time.Until(t), func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			c.cond.Broadcast()
		})
	}
	c.cond.Broadcast()
	return nil
}

func (c *pearConn) SetWriteDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeDeadline = t
	return nil
}

func (c *pearConn) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	ended := c.ended
	if c.timer != nil {
		c.timer.Stop()
	}
	c.unread = bytes.Buffer{}
	c.cond.Broadcast()
	c.mu.Unlock()

	c.w.mu.Lock()
	delete(c.w.conns, c.id)
	c.w.mu.Unlock()
	if ended {
		return nil
	}
	return c.w.send(frame{kind: frameClosed, conn: c.id})
}
