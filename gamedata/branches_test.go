package gamedata

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// smallImage has two segments that the program does not have: an empty one, and one whose length 0 stands for 64 KiB.
func smallImage() *Image {
	const ne, sectors, resources = 0x40, 0x80, 0xa0
	data := make([]byte, 0x200+0x10000)
	put := func(at int, words ...uint16) {
		for n, w := range words {
			binary.LittleEndian.PutUint16(data[at+2*n:], w)
		}
	}
	put(0x3c, ne)
	put(ne+0x1c, 3)
	put(ne+0x22, sectors-ne, resources-ne)
	put(ne+0x32, 9)                                          // sectors of 512 bytes
	put(sectors, 0, 5, 0, 0)                                 // no data in the file
	put(sectors+8, 1, 0, 0, 0)                               // 64 KiB
	put(sectors+16, 1, 3, 0, 0)                              // 3 bytes
	put(resources, 4)                                        // units of 16 bytes
	put(resources+2, 0x8000|14, 1, 0, 0, 0x20, 1, 0, 0x8007) // icon group 7: 16 bytes
	copy(data[0x200:], "abcdef")
	return parse(data)
}

func TestSegmentsOfTheTable(t *testing.T) {
	im := smallImage()
	for n, want := range map[int]int{0: 0, 1: 0, 2: 0x10000, 3: 3, 4: 0, -1: 0} {
		if got := im.Segment(n); len(got) != want || (got == nil) != (n < 1 || n > 3) {
			t.Errorf("segment %d has %d bytes, want %d", n, len(got), want)
		}
	}
	if got := im.Segment(3); string(got) != "abc" {
		t.Errorf("segment 3 is %q", got)
	}
}

func TestResourcesThatAreNotThere(t *testing.T) {
	im := smallImage()
	if got := im.Raw(TypeGroupIcon, "7"); len(got) != 16 {
		t.Fatalf("the icon group has %d bytes, want 16", len(got))
	}
	if im.Raw(TypeMenu, "7") != nil {
		t.Error("a resource of another type is found")
	}
	_, bitmap := im.Bitmap("NONE")
	_, icon := im.Icon("NONE")
	_, short := im.Icon("7")
	_, cursor := im.Cursor("NONE")
	_, dialog := im.Dialog("NONE")
	_, menu := im.Menu("NONE")
	for name, err := range map[string]error{"bitmap": bitmap, "icon": icon, "cursor": cursor, "dialog": dialog, "menu": menu} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if short != errTruncated {
		t.Errorf("a group of 16 bytes: %v, want %v", short, errTruncated)
	}
}

func TestReadsBehindTheEndPanic(t *testing.T) {
	for name, read := range map[string]func(){
		"get":    func() { get[uint32]([]byte{1, 2}, 0) },
		"values": func() { values[int](make([]byte, 100), 0, 1) }, // int has no fixed size
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			read()
		}()
	}
}

func TestPicturesOfOtherKinds(t *testing.T) {
	if _, err := decodeDIB(makeDIB(4, 1, 8, 2, make([]byte, 4))); err == nil {
		t.Error("the run lengths of 4 bits are taken for 8")
	}
	if _, err := decodeDIB(makeDIB(4, 1, 8, 1, []byte{0, 2, 1})); err != errTruncated {
		t.Errorf("a skip that is cut off: %v", err)
	}
	if _, err := decodeDIB(makeDIB(4, 1, 8, 1, []byte{2, 7})); err != errTruncated {
		t.Errorf("run lengths without an end: %v", err)
	}
}

func TestMenuBehindItsHeader(t *testing.T) {
	item := []byte{0x80, 0, 5, 0, 'x', 0} // the last item, number 5
	for name, data := range map[string][]byte{"at once": {0, 0, 0, 0}, "after two bytes": {0, 0, 6, 0, 9, 9}} {
		got, err := decodeMenu(append(bytes.Clone(data), item...))
		if err != nil || len(got) != 1 || got[0].ID != 5 || got[0].Text != "x" {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
