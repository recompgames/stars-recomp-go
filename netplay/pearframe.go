package netplay

import (
	"encoding/binary"
	"errors"
	"io"
)

// Frames between Go and worklet/index.js, in both directions:
//
//	u32 LE length of the rest | u8 kind | u32 LE connection number | payload
const (
	frameHost   = 1 // to the worklet: the topic
	frameJoin   = 2 // to the worklet: the topic
	frameLeave  = 3 // to the worklet
	frameOpened = 4 // from the worklet: remote public key, handshake hash
	frameData   = 5
	frameClosed = 6
	frameError  = 7 // from the worklet: text
	frameState  = 8 // from the worklet: text
	frameEnd    = 9 // to the worklet in the Android app, where there is no pipe to close
)

const (
	frameHeader = 5 // kind and connection number
	maxFrame    = 1 << 20
	frameChunk  = 64 << 10 // the most data that is put into one frame
)

var errFrame = errors.New("netplay: bad frame from the network program")

type frame struct {
	kind    byte
	conn    uint32
	payload []byte
}

func writeFrame(w io.Writer, f frame) error {
	if len(f.payload) > maxFrame-frameHeader {
		return errFrame
	}
	b := make([]byte, 0, 4+frameHeader+len(f.payload))
	b = binary.LittleEndian.AppendUint32(b, uint32(frameHeader+len(f.payload)))
	b = append(b, f.kind)
	b = binary.LittleEndian.AppendUint32(b, f.conn)
	_, err := w.Write(append(b, f.payload...))
	return err
}

func readFrame(r io.Reader) (frame, error) {
	var head [4 + frameHeader]byte
	if _, err := io.ReadFull(r, head[:4]); err != nil {
		return frame{}, err
	}
	size := binary.LittleEndian.Uint32(head[:])
	if size < frameHeader || size > maxFrame {
		return frame{}, errFrame
	}
	if _, err := io.ReadFull(r, head[4:]); err != nil {
		return frame{}, err
	}
	f := frame{head[4], binary.LittleEndian.Uint32(head[5:]), make([]byte, size-frameHeader)}
	_, err := io.ReadFull(r, f.payload)
	return f, err
}
