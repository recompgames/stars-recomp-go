package netplay

import (
	"io"
	"sync"
)

// Worklet runs worklet/index.js inside the Android app and passes its frames
// without looking into them. The app calls Received with what the worklet sends
// and Ended when it is gone, both with the number that StartWorklet got, because
// the news of an old worklet may come late; mobile/netbridge.go is between the two.
type Worklet interface {
	StartWorklet(session int) error // ends the one before
	SendToWorklet(data []byte)
	StopWorklet() // at once; also when none runs
}

// WorkletBridge makes a Transport from a Worklet.
type WorkletBridge struct {
	worklet Worklet
	calling sync.Mutex // for calls of worklet that belong to one session

	mu      sync.Mutex
	session int            // the newest one
	out     *io.PipeWriter // to its reader of the frames; nil before the first start
}

func NewWorkletBridge(w Worklet) *WorkletBridge { return &WorkletBridge{worklet: w} }

// Pear is a transport. The app has one worklet: a transport that starts it ends
// what another one still does with it.
func (b *WorkletBridge) Pear() *Pear {
	return &Pear{launch: func() (*pearProgram, error) {
		in, out := io.Pipe()
		b.calling.Lock()
		defer b.calling.Unlock()
		b.mu.Lock()
		if b.out != nil {
			b.out.Close()
		}
		b.session++
		b.out = out
		s := workletSession{b, b.session}
		b.mu.Unlock()
		if err := b.worklet.StartWorklet(s.number); err != nil {
			return nil, err
		}
		return &pearProgram{in: s, out: in, wait: func() error { return nil }, kill: func() {
			out.Close() // first, because the worklet may be waiting for the reader
			s.do(b.worklet.StopWorklet)
		}}, nil
	}}
}

// pipe is that of a session, nil when it is not the newest one.
func (b *WorkletBridge) pipe(session int) *io.PipeWriter {
	b.mu.Lock()
	defer b.mu.Unlock()
	if session != b.session {
		return nil
	}
	return b.out
}

// Received takes bytes from the worklet, in order.
func (b *WorkletBridge) Received(session int, data []byte) {
	if out := b.pipe(session); out != nil {
		out.Write(data) // an error says that nobody listens any more
	}
}

// Ended says that the worklet has ended, by itself or because it was told to.
func (b *WorkletBridge) Ended(session int) {
	if out := b.pipe(session); out != nil {
		out.Close()
	}
}

// workletSession is the input of the worklet from one start to the next.
type workletSession struct {
	b      *WorkletBridge
	number int
}

// do calls the worklet, unless it belongs to a later session by now.
func (s workletSession) do(call func()) {
	s.b.calling.Lock()
	defer s.b.calling.Unlock()
	if s.b.pipe(s.number) != nil {
		call()
	}
}

func (s workletSession) Write(data []byte) (int, error) {
	s.do(func() { s.b.worklet.SendToWorklet(data) })
	return len(data), nil
}

func (s workletSession) Close() error { return writeFrame(s, frame{kind: frameEnd}) }
