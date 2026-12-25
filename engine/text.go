package engine

import (
	"bytes"
	"strconv"
)

// PasswordHash is the number that stands for a password in the files; 0 only for an empty text.
func PasswordHash(s []byte) uint32 {
	var hash int32
	for i, c := range s {
		if c == 0 { // the end mark of the original's text
			s = s[:i]
			break
		}
		if i%2 == 0 {
			hash += int32(int8(c))
		} else {
			hash *= int32(int8(c))
		}
	}
	if hash == 0 && len(s) != 0 {
		return 1
	}
	return uint32(hash)
}

// FormatShort writes a number in thousands (k) from 10000 on, and in millions (M) from 1000000 on.
func FormatShort(v int32) string {
	unit, letter := int32(1000), "k"
	switch {
	case v < 10000:
		return strconv.Itoa(int(int16(v)))
	case v >= 1000000:
		unit, letter = 1000000, "M"
	}
	return strconv.Itoa(int(min(Add32(v, unit/2)/unit, 999))) + letter
}

// Text32 is a text of at most 31 bytes with an end mark, in the character set of the original.
type Text32 [32]byte

func (t *Text32) String() string {
	if n := bytes.IndexByte(t[:], 0); n >= 0 {
		return string(t[:n])
	}
	return string(t[:])
}

// Set stores s, cut to 31 bytes, and clears the rest.
func (t *Text32) Set(s string) {
	*t = Text32{}
	copy(t[:31], s)
}
