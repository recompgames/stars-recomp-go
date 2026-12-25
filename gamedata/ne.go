package gamedata

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
)

const (
	supportedSize   = 3216832
	supportedSHA256 = "5770dade2db0e11918631d5c128c0bf7ab48e371f7b2267a4ff02531bb8e198e"
	dgroup          = 35 // the segment with the initialized data, "DS" in the decomp
)

// Image is the program file: a 16-bit Windows NE executable.
type Image struct {
	data      []byte
	segments  [][]byte
	resources []Resource
}

// Open accepts only the one supported version of the program. All offsets that
// this package uses rest on that check. The image keeps data; do not change it.
func Open(data []byte) (*Image, error) {
	sum := sha256.Sum256(data)
	if digest := hex.EncodeToString(sum[:]); len(data) != supportedSize || digest != supportedSHA256 {
		return nil, fmt.Errorf("this is not the supported version, Stars! 2.6i (%d bytes, SHA-256 %s); the file has %d bytes, SHA-256 %s",
			supportedSize, supportedSHA256, len(data), digest)
	}
	return parse(data), nil
}

func parse(data []byte) *Image {
	im := &Image{data: data}
	ne := int(get[uint32](data, 0x3c))
	count := int(get[uint16](data, ne+0x1c))
	table := ne + int(get[uint16](data, ne+0x22))
	shift := get[uint16](data, ne+0x32)
	for n := range count {
		e := get[[4]uint16](data, table+8*n) // sector, length, flags, least size
		start, length := int(e[0])<<shift, int(e[1])
		if e[0] == 0 {
			length = 0
		} else if length == 0 {
			length = 0x10000
		}
		im.segments = append(im.segments, data[start:start+length])
	}
	im.resources = readResources(data, ne+int(get[uint16](data, ne+0x24)))
	return im
}

// Segment returns segment n, counted from 1, as it is in the file (without
// relocations), or nil when there is none. The caller must not change it.
func (im *Image) Segment(n int) []byte {
	if n < 1 || n > len(im.segments) {
		return nil
	}
	return im.segments[n-1]
}

// get reads one little-endian value of fixed size; the caller checks the length.
func get[T any](b []byte, at int) T {
	var v T
	if _, err := binary.Decode(b[at:], binary.LittleEndian, &v); err != nil {
		panic(err)
	}
	return v
}

func values[T any](b []byte, at, count int) []T {
	v := make([]T, count)
	// the exact length: Decode of a []int8 runs over the whole buffer
	if _, err := binary.Decode(b[at:at+binary.Size(v)], binary.LittleEndian, v); err != nil {
		panic(err)
	}
	return v
}

// latin1 decodes a text the way the decomp's extractor does.
func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// cText decodes the text up to the first 0.
func cText(b []byte) string {
	b, _, _ = bytes.Cut(b, []byte{0})
	return latin1(b)
}
