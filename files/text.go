package files

import (
	"bytes"
	"errors"
	"strings"
)

// A packed text is a stream of half bytes, the high half first. The codes 0 to
// 10 are the most frequent characters, 11 to 14 with a second half byte one of
// 64 others, and 15 is followed by the two halves of any character, low first.
const (
	packedShort = " aehilnorst"
	packedLong  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789bcdfgjkmpquvwxyz+-,!.?:;'*%$"
	packedAny   = 15

	nameRoom = 31 // the most packed bytes of a name
	nameMost = 32 // the most characters the unpacker takes
)

var errText = errors.New("files: damaged text")

// PackText packs a text. It must not contain a 0.
func PackText(s string) []byte {
	var out []byte
	half := false
	put := func(v byte) {
		if half {
			out[len(out)-1] |= v
		} else {
			out = append(out, v<<4)
		}
		half = !half
	}
	for i := 0; i < len(s); i++ {
		if n := strings.IndexByte(packedShort, s[i]); n >= 0 {
			put(byte(n))
		} else if n := strings.IndexByte(packedLong, s[i]); n >= 0 {
			put(byte(n>>4 + len(packedShort)))
			put(byte(n & 15))
		} else {
			put(packedAny)
			put(s[i] & 15)
			put(s[i] >> 4)
		}
	}
	if half {
		put(packedAny)
	}
	return out
}

// UnpackText unpacks a whole packed text.
func UnpackText(b []byte) (string, error) {
	var out []byte
	at, end := 0, 2*len(b)
	next := func() byte {
		v := b[at/2] >> 4
		if at%2 != 0 {
			v = b[at/2] & 15
		}
		at++
		return v
	}
	for at < end {
		code := next()
		switch {
		case code < byte(len(packedShort)):
			out = append(out, packedShort[code])
		case code < packedAny:
			if at == end {
				return "", errText
			}
			out = append(out, packedLong[int(code-byte(len(packedShort)))<<4|int(next())])
		case at == end:
			// The filler.
		default:
			if end-at < 2 {
				return "", errText
			}
			low := next()
			out = append(out, next()<<4|low)
		}
	}
	return string(out), nil
}

// appendName puts a name into a record: a length and packed text, or 0 and the
// plain text with a 0 behind it when there is no name or packed it is too long.
func appendName(rec []byte, name string) []byte {
	if name != "" {
		if packed := PackText(name); len(packed) <= nameRoom {
			return append(append(rec, byte(len(packed))), packed...)
		}
	}
	return append(append(append(rec, 0), name...), 0)
}

// takeName reads a name in a record and tells how many bytes it takes there.
func takeName(b []byte) (string, int, error) {
	if len(b) == 0 {
		return "", 0, errText
	}
	n := int(b[0])
	if n == 0 {
		n = bytes.IndexByte(b[1:], 0)
		if n < 0 || n > nameMost {
			return "", 0, errText
		}
		return string(b[1 : 1+n]), n + 2, nil
	}
	if n >= len(b) {
		return "", 0, errText
	}
	s, err := UnpackText(b[1 : 1+n])
	if err != nil || len(s) > nameMost || strings.IndexByte(s, 0) >= 0 {
		return "", 0, errText
	}
	return s, n + 1, nil
}
