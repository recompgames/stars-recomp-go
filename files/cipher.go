// Package files reads and writes the files of the original game: universe,
// host, turn, orders, history and race files, byte for byte.
package files

import "encoding/binary"

// Seeds are the start values of the number generators. They belong to the
// original program: take them from gamedata, or give a table of your own in a
// test. The cipher uses the first 64.
type Seeds []int16

const seedsUsed = 64

// cipher is the generator pair of the game with its own state, and without the
// correction that the game's random numbers get.
type cipher struct{ a, b int32 }

func cipherStep(seed, mult, q, mod int32) int32 {
	next := seed/-q*mod + seed*mult
	if next < 0 {
		next += mod
	}
	return next
}

func (c *cipher) next() uint32 {
	c.a = cipherStep(c.a, 40014, 53668, 2147483563)
	c.b = cipherStep(c.b, 40692, 52774, 2147483399)
	return uint32(c.a - c.b)
}

func cipherIndices(salt uint16) (a, b int) {
	a, b = int(salt%32), int(salt/32%32)
	if salt&1024 != 0 {
		return a + 32, b
	}
	return a, b + 32
}

func startCipher(h Header, seeds Seeds) cipher {
	a, b := cipherIndices(h.Salt())
	c := cipher{int32(seeds[a]), int32(seeds[b])}
	skip := int(uint16(h.Player())%4+1) * int(h.GameID%4+1) * int(h.Turn%4+1)
	if h.Flags&FlagShareware != 0 {
		skip++
	}
	for ; skip > 0; skip-- {
		c.next()
	}
	return c
}

// apply enciphers or deciphers a body in place; the two are the same.
func (c *cipher) apply(body []byte) {
	for ; len(body) >= 4; body = body[4:] {
		binary.LittleEndian.PutUint32(body, binary.LittleEndian.Uint32(body)^c.next())
	}
	if len(body) > 0 {
		for bits, n := c.next(), 0; n < len(body); n, bits = n+1, bits>>8 {
			body[n] ^= byte(bits)
		}
	}
}
