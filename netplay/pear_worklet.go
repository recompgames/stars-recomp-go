package netplay

import (
	"io"
	"sync"
)

// Worklet runs worklet/index.js inside the Android app and passes its frames
// without looking into them. The app calls Received with what the worklet sends
// and Ended when it is gone; mobile/netbridge.go is between the two.
type Worklet interface {
	StartWorklet() error
	SendToWorklet(data []byte)
	StopWorklet() // at once; also when none runs
}

// WorkletBridge makes a Transport from a Worklet.
type WorkletBridge struct {
	worklet Worklet

	mu  sync.Mutex
	out *io.PipeWriter // to the reader of the frames; nil before the first start
}

func NewWorkletBridge(w Worklet) *WorkletBridge { return &WorkletBridge{worklet: w} }

// Pear is the transport. The app has one worklet, so only one may be in use at a time.
func (b *WorkletBridge) Pear() *Pear {
	return &Pear{launch: func() (*pearProgram, error) {
		in, out := io.Pipe()
		b.mu.Lock()
		b.out = out
		b.mu.Unlock()
		if err := b.worklet.StartWorklet(); err != nil {
			return nil, err
		}
		return &pearProgram{in: workletInput{b.worklet}, out: in, wait: func() error { return nil },
			kill: func() { b.worklet.StopWorklet(); out.Close() }}, nil
	}}
}

// Received takes bytes from the worklet, in order.
func (b *WorkletBridge) Received(data []byte) {
	b.mu.Lock()
	out := b.out
	b.mu.Unlock()
	if out != nil {
		out.Write(data) // an error says that nobody listens any more
	}
}

// Ended says that the worklet has ended, by itself or because it was told to.
func (b *WorkletBridge) Ended() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.out != nil {
		b.out.Close()
	}
}

type workletInput struct{ worklet Worklet }

func (w workletInput) Write(data []byte) (int, error) {
	w.worklet.SendToWorklet(data)
	return len(data), nil
}

func (w workletInput) Close() error { return writeFrame(w, frame{kind: frameEnd}) }
