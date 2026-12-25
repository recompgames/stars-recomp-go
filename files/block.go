package files

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Block types.
const (
	blkEnd         = 0
	blkPlayer      = 6
	blkGameHeader  = 7
	blkFileHeader  = 8
	blkOrdersInfo  = 9
	blkMessage     = 12
	blkPlanetFull  = 13
	blkPlanet      = 14
	blkFleetFull   = 16
	blkFleet       = 17
	blkWaypointAll = 19
	blkWaypoint    = 20
	blkFleetName   = 21
	blkIgnored     = 22
	blkDesign      = 26
	blkQueue       = 28
	blkBattlePlan  = 30
	blkBattle      = 31
	blkHistory     = 32
	blkFilter      = 33
	blkPassword    = 36
	blkBattleMore  = 39
	blkComment     = 40
	blkNotes       = 41
	blkMapObject   = 43
	blkScore       = 45
)

var errNoHeader = errors.New("files: the file does not begin with a header")

// maxBlock is the longest body; the size has 10 bits.
const maxBlock = 1023

// Block is one block of a file, deciphered.
type Block struct {
	Type uint8
	Data []byte
}

// Reader takes a file apart into blocks.
type Reader struct {
	data   []byte
	seeds  Seeds
	cipher cipher
	header Header
	begun  bool
}

// NewReader reads from data, which is not changed.
func NewReader(data []byte, seeds Seeds) (*Reader, error) {
	if len(seeds) < seedsUsed {
		return nil, errors.New("files: the table of start values is too short")
	}
	return &Reader{data: data, seeds: seeds}, nil
}

// Header is the header that was read last.
func (r *Reader) Header() Header { return r.header }

// Rest is the number of bytes not yet read.
func (r *Reader) Rest() int { return len(r.data) }

// nextIsHeader tells whether a header, and with it another year, follows.
func (r *Reader) nextIsHeader() bool {
	return len(r.data) >= 2+headerSize && binary.LittleEndian.Uint16(r.data) == blkFileHeader<<10|headerSize
}

// Raw takes n bytes that are not in a block and not ciphered.
func (r *Reader) Raw(n int) ([]byte, error) {
	if n < 0 || n > len(r.data) {
		return nil, fmt.Errorf("files: %d bytes wanted, %d left: %w", n, len(r.data), io.ErrUnexpectedEOF)
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b, nil
}

// Next reads a block. A file header starts the cipher for the blocks behind it.
func (r *Reader) Next() (Block, error) {
	head, err := r.Raw(2)
	if err != nil {
		return Block{}, err
	}
	word := binary.LittleEndian.Uint16(head)
	body, err := r.Raw(int(word & maxBlock))
	if err != nil {
		return Block{}, err
	}
	b := Block{uint8(word >> 10), append([]byte{}, body...)}
	switch {
	case b.Type == blkFileHeader:
		if r.header, err = parseHeader(b.Data); err != nil {
			return Block{}, err
		}
		r.cipher, r.begun = startCipher(r.header, r.seeds), true
	case !r.begun:
		return Block{}, errNoHeader
	case b.Type != blkEnd:
		r.cipher.apply(b.Data)
	}
	return b, nil
}

// Writer puts a file together.
type Writer struct {
	out    []byte
	seeds  Seeds
	cipher cipher
}

// NewWriter begins a file with its header. The table must have 64 values.
func NewWriter(h Header, seeds Seeds) *Writer {
	w := &Writer{seeds: seeds}
	w.Header(h)
	return w
}

// Header writes a file header: at the start, and in front of every further year.
func (w *Writer) Header(h Header) {
	w.put(blkFileHeader, h.bytes())
	w.cipher = startCipher(h, w.seeds)
}

func (w *Writer) put(kind uint8, body []byte) int {
	if len(body) > maxBlock || kind > 63 {
		// The callers cut what is long; this is a mistake in the program.
		panic(fmt.Sprintf("files: block of type %d with %d bytes", kind, len(body)))
	}
	w.out = binary.LittleEndian.AppendUint16(w.out, uint16(kind)<<10|uint16(len(body)))
	at := len(w.out)
	w.out = append(w.out, body...)
	return at
}

// Block writes a block; the body is not changed.
func (w *Writer) Block(kind uint8, body []byte) {
	at := w.put(kind, body)
	if kind != blkEnd {
		w.cipher.apply(w.out[at:])
	}
}

// Raw writes bytes as they are, without a block.
func (w *Writer) Raw(b []byte) { w.out = append(w.out, b...) }

// Bytes is the file so far.
func (w *Writer) Bytes() []byte { return w.out }

// ReadAll reads all blocks behind the header. In a turn file with several years
// the headers of the later years are among the blocks. Bytes behind an end block
// that are not another year are ignored, as in the original. The universe file
// has bytes outside of blocks and needs ReadUniverse.
func ReadAll(data []byte, seeds Seeds) ([]Block, Header, error) {
	r, err := NewReader(data, seeds)
	if err != nil {
		return nil, Header{}, err
	}
	if _, err := r.Next(); err != nil { // the first block is a header, or it is an error
		return nil, Header{}, err
	}
	header := r.Header()
	if header.Kind() == KindUniverse {
		return nil, header, errors.New("files: a universe file is not made of blocks only")
	}
	var blocks []Block
	for {
		b, err := r.Next()
		if err != nil {
			return nil, header, err
		}
		blocks = append(blocks, b)
		if b.Type == blkEnd && !r.nextIsHeader() {
			return blocks, header, nil
		}
	}
}

// WriteAll is the reverse of ReadAll.
func WriteAll(h Header, blocks []Block, seeds Seeds) ([]byte, error) {
	if len(seeds) < seedsUsed {
		return nil, errors.New("files: the table of start values is too short")
	}
	w := NewWriter(h, seeds)
	for _, b := range blocks {
		if b.Type > 63 || len(b.Data) > maxBlock {
			return nil, fmt.Errorf("files: block of type %d with %d bytes", b.Type, len(b.Data))
		}
		if b.Type != blkFileHeader {
			w.Block(b.Type, b.Data)
			continue
		}
		next, err := parseHeader(b.Data)
		if err != nil {
			return nil, err
		}
		w.Header(next)
	}
	return w.Bytes(), nil
}
