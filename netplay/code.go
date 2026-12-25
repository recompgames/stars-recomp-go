// Package netplay lets the players of one game exchange its files over a
// connection: a client downloads its turn file and uploads its orders file, and
// the host makes the turn. How the bytes travel is behind Transport.
package netplay

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
)

// codeAlphabet has 32 characters, none of which looks like another.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const (
	codeLength = 12 // 60 bits
	// The nodes of the public network see the topic; the slow derivation keeps
	// them from trying codes until one gives it.
	keyRounds = 200000
)

// ErrBadCode says that a text is not a game code.
var ErrBadCode = errors.New("a game code has 12 letters and digits, without I, O, 0 and 1")

// NewCode draws a game code, in groups of four.
func NewCode() string {
	var b [codeLength]byte
	rand.Read(b[:]) // never fails
	for i := range b {
		b[i] = codeAlphabet[b[i]%32]
	}
	return groupCode(string(b[:]))
}

func groupCode(s string) string { return s[:4] + "-" + s[4:8] + "-" + s[8:] }

// ParseCode takes a code as a person types it and answers it as NewCode writes it.
func ParseCode(typed string) (string, error) {
	s := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(typed))
	if len(s) != codeLength {
		return "", ErrBadCode
	}
	for i := range len(s) {
		if strings.IndexByte(codeAlphabet, s[i]) < 0 {
			return "", ErrBadCode
		}
	}
	return groupCode(s), nil
}

// Keys are made from the game code, which itself never leaves the device.
type Keys struct {
	Topic [32]byte // under which the devices find each other; public
	proof [32]byte // shows the other side that this one knows the code
}

// DeriveKeys is slow on purpose: call it once per game, not in the drawing loop.
func DeriveKeys(code string) (Keys, error) {
	var k Keys
	code, err := ParseCode(code)
	if err != nil {
		return k, err
	}
	for _, d := range []struct {
		salt string
		key  *[32]byte
	}{{"stars-recomp topic", &k.Topic}, {"stars-recomp proof", &k.proof}} {
		b, err := pbkdf2.Key(sha256.New, code, []byte(d.salt), keyRounds, len(d.key))
		if err != nil {
			return Keys{}, err
		}
		copy(d.key[:], b)
	}
	return k, nil
}
