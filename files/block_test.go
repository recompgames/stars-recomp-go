package files

import (
	"bytes"
	"testing"
)

// testSeeds is any table; only games of the original need the original's.
func testSeeds() Seeds {
	s := make(Seeds, seedsUsed)
	for i := range s {
		s[i] = int16(2*i + 3)
	}
	return s
}

func cipherStart(t *testing.T, h Header, a, b int, seedA, seedB int16, want [3]uint32) {
	t.Helper()
	if gotA, gotB := cipherIndices(h.Salt()); gotA != a || gotB != b {
		t.Fatalf("start indices %d, %d, want %d, %d", gotA, gotB, a, b)
	}
	seeds := make(Seeds, seedsUsed)
	seeds[a], seeds[b] = seedA, seedB
	c := startCipher(h, seeds)
	for i, w := range want {
		if got := c.next(); got != w {
			t.Errorf("output %d = %#x, want %#x", i, got, w)
		}
	}
}

func TestCipherStart1(t *testing.T) {
	h := Header{GameID: 0x12345678, PlayerSalt: 5<<5 | 31, Turn: 3}
	cipherStart(t, h, 5, 32, 17, 139, [3]uint32{0x06895152, 0xF4EA0CA2, 0x9C92E149})
}

func TestCipherStart2(t *testing.T) {
	h := Header{GameID: 0x12345678, PlayerSalt: 0x7FF<<5 | 1}
	if h.Salt() != 65535 {
		t.Fatalf("salt = %d", h.Salt())
	}
	cipherStart(t, h, 63, 31, 313, 137, [3]uint32{0x067269FC, 0xD78D4E0E, 0x097754C2})
}

func TestOddBlockLength(t *testing.T) {
	h := Header{GameID: 77, PlayerSalt: 9<<5 | 2, Turn: 6}
	c, body := startCipher(h, testSeeds()), make([]byte, 5)
	c.apply(body)
	d := startCipher(h, testSeeds())
	first, second := d.next(), d.next()
	want := []byte{byte(first), byte(first >> 8), byte(first >> 16), byte(first >> 24), byte(second)}
	if !bytes.Equal(body, want) || c != d {
		t.Errorf("body %x, want %x; states %v, %v", body, want, c, d)
	}
}

func TestBlockHead(t *testing.T) {
	w := NewWriter(Header{}, testSeeds())
	at := len(w.Bytes())
	w.Block(28, make([]byte, 12))
	if got := w.Bytes()[at : at+2]; !bytes.Equal(got, []byte{0x0C, 0x70}) {
		t.Errorf("head % X", got)
	}
}

func TestTruncatedBlock(t *testing.T) {
	w := NewWriter(NewHeader(KindRace, 0, 0, Nobody, 1, 0, 0), testSeeds())
	w.Raw([]byte{0x0C, 0x70, 1, 2, 3, 4, 5})
	if _, _, err := ReadAll(w.Bytes(), testSeeds()); err == nil {
		t.Error("no error")
	}
}

func TestReadAllWriteAll(t *testing.T) {
	h := NewHeader(KindTurn, 1234567, 3, 4, 999, 5, FlagHasYears)
	if h.Kind() != KindTurn || h.Tag() != 5 || h.Player() != 4 || h.Salt() != 999 {
		t.Errorf("header %+v", h)
	}
	next := h
	next.Turn++
	blocks := []Block{{6, []byte{1, 2, 3}}, {0, []byte{3, 0}}, {8, next.bytes()}, {41, nil}, {13, []byte{4, 5, 6, 7, 8}}, {0, []byte{4, 0}}}
	data, err := WriteAll(h, blocks, testSeeds())
	if err != nil {
		t.Fatal(err)
	}
	got, gotHeader, err := ReadAll(append(data, 1, 2, 3), testSeeds())
	if err != nil || gotHeader != h || len(got) != len(blocks) {
		t.Fatalf("%v %+v %v", got, gotHeader, err)
	}
	for i := range got {
		if got[i].Type != blocks[i].Type || !bytes.Equal(got[i].Data, blocks[i].Data) {
			t.Errorf("block %d: %v", i, got[i])
		}
	}
}

func TestPackText(t *testing.T) {
	for _, c := range []struct {
		text         string
		packed, name []byte
	}{
		{"Ea", []byte{0xB4, 0x1F}, []byte{2, 0xB4, 0x1F}},
		{"", nil, []byte{0, 0}},
		{"~", []byte{0xFE, 0x7F}, []byte{2, 0xFE, 0x7F}},
	} {
		if got := PackText(c.text); !bytes.Equal(got, c.packed) {
			t.Errorf("%q packed % X", c.text, got)
		}
		if got, err := UnpackText(c.packed); got != c.text || err != nil {
			t.Errorf("% X unpacked %q, %v", c.packed, got, err)
		}
		if got := appendName(nil, c.text); !bytes.Equal(got, c.name) {
			t.Errorf("%q as a name % X", c.text, got)
		}
		if got, n, err := takeName(append(c.name, 9)); got != c.text || n != len(c.name) || err != nil {
			t.Errorf("% X as a name %q, %d, %v", c.name, got, n, err)
		}
	}
	var all []byte
	for c := 1; c < 256; c++ {
		all = append(all, byte(c))
	}
	if got, err := UnpackText(PackText(string(all))); got != string(all) || err != nil {
		t.Errorf("all characters: %q, %v", got, err)
	}
	for _, damaged := range [][]byte{{0x0B}, {0xF1}, {0x0F, 0x00}, {0x1B, 0x0F, 0x1B}} {
		_, _ = UnpackText(damaged) // no panic
	}
	if _, err := UnpackText([]byte{0x0B}); err == nil {
		t.Error("a code without its second half was accepted")
	}
}

func TestPlanetHead(t *testing.T) {
	if got := planetHead(5, 2); got != 0x1005 {
		t.Errorf("owned: %#x", got)
	}
	if got := planetHead(5, 0xffff); got != 0xF805 {
		t.Errorf("unowned: %#x", got)
	}
}
