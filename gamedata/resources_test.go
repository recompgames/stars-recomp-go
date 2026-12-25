package gamedata

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func openImage(t *testing.T) *Image {
	t.Helper()
	im, err := Open(readExe(t))
	if err != nil {
		t.Fatal(err)
	}
	return im
}

// dumpDir is the output of nedump --dump-resources.
func dumpDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(decompDir(t), "re", "resources")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("the decomp has no re/resources: make it with build/nedump --dump-resources")
	}
	return dir
}

// dumpName is the name that nedump gives to resource n, without the extension.
func dumpName(n int, r Resource) string {
	label, ok := map[uint16]string{TypeCursor: "cursor", TypeBitmap: "bitmap", TypeIcon: "icon", TypeMenu: "menu", TypeDialog: "dialog",
		TypeAccelerator: "accelerator", TypeGroupCursor: "group_cursor", TypeGroupIcon: "group_icon"}[r.Type]
	if !ok {
		label = fmt.Sprintf("type%d", r.Type)
	}
	return fmt.Sprintf("%04d-%s-%s", n, label, r.ID)
}

func readDump(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestResourceTableComplete(t *testing.T) {
	im := openImage(t)
	files, err := filepath.Glob(filepath.Join(dumpDir(t), "*.bin"))
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for n, r := range im.Resources() {
		got = append(got, dumpName(n, r)+".bin")
	}
	for _, f := range files {
		want = append(want, filepath.Base(f))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %d resources, want %d:\n%v\n%v", len(got), len(want), got, want)
	}
}

func TestRawAgainstNedump(t *testing.T) {
	im, dir := openImage(t), dumpDir(t)
	for n, r := range im.Resources() {
		if !bytes.Equal(im.Raw(r.Type, r.ID), readDump(t, dir, dumpName(n, r)+".bin")) {
			t.Errorf("%s differs", dumpName(n, r))
		}
	}
}

// bmpPixel reads a pixel of an uncompressed bottom-up .bmp file straight from
// its bytes, independently of the decoder.
func bmpPixel(f []byte, x, y int) color.Color {
	le := binary.LittleEndian
	width, height, bits := int(le.Uint32(f[18:])), int(le.Uint32(f[22:])), int(le.Uint16(f[28:]))
	stride := (width*bits + 31) / 32 * 4
	b := f[int(le.Uint32(f[10:]))+(height-1-y)*stride+x*bits/8]
	v := int(b)
	switch bits {
	case 4:
		v = int(b>>4) * (1 - x&1)
		if x&1 == 1 {
			v = int(b & 15)
		}
	case 1:
		v = int(b>>(7-x%8)) & 1
	}
	c := f[14+int(le.Uint32(f[14:]))+4*v:]
	return color.RGBA{c[2], c[1], c[0], 255}
}

func TestBitmapsAgainstNedump(t *testing.T) {
	im, dir := openImage(t), dumpDir(t)
	count := 0
	for n, r := range im.Resources() {
		if r.Type != TypeBitmap {
			continue
		}
		count++
		file := readDump(t, dir, dumpName(n, r)+".bmp")
		picture, err := im.Bitmap(r.ID)
		if err != nil {
			t.Errorf("%s: %v", r.ID, err)
			continue
		}
		size := picture.Bounds().Size()
		if w, h := int(binary.LittleEndian.Uint32(file[18:])), int(binary.LittleEndian.Uint32(file[22:])); size != image.Pt(w, h) {
			t.Errorf("%s: size %v, want %dx%d", r.ID, size, w, h)
			continue
		}
		wrong := 0
		for y := range size.Y {
			for x := range size.X {
				if picture.At(x, y) != bmpPixel(file, x, y) {
					wrong++
				}
			}
		}
		if wrong > 0 {
			t.Errorf("%s: %d pixels differ", r.ID, wrong)
		}
	}
	if count != 38 {
		t.Errorf("%d bitmaps", count)
	}
}

func TestIconsAndCursorsDecode(t *testing.T) {
	im := openImage(t)
	for _, r := range im.Resources() {
		var picture *image.NRGBA
		var err error
		switch r.Type {
		case TypeGroupIcon:
			picture, err = im.Icon(r.ID)
		case TypeGroupCursor:
			var c Cursor
			c, err = im.Cursor(r.ID)
			picture = c.Image
			if err == nil && !c.HotSpot.In(picture.Rect) {
				t.Errorf("%s: hot spot %v", r.ID, c.HotSpot)
			}
		default:
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", r.ID, err)
			continue
		}
		if picture.Rect.Size() != image.Pt(32, 32) {
			t.Errorf("%s: %v", r.ID, picture.Rect)
		}
		seen := false
		for n := 3; n < len(picture.Pix); n += 4 {
			seen = seen || picture.Pix[n] != 0
		}
		if !seen {
			t.Errorf("%s: nothing to see", r.ID)
		}
	}
}

// dumpText writes a text as nedump does, which gives numbers without quotes.
func dumpText(s string) string {
	if s == "" {
		return "-"
	}
	if s[0] == '#' {
		return s
	}
	return `"` + s + `"`
}

func TestDialogsDecode(t *testing.T) {
	im, dir := openImage(t), dumpDir(t)
	count := 0
	for n, r := range im.Resources() {
		if r.Type != TypeDialog {
			continue
		}
		count++
		d, err := im.Dialog(r.ID)
		if err != nil || len(d.Controls) == 0 {
			t.Errorf("%s: %d controls, %v", r.ID, len(d.Controls), err)
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "DIALOG style=0x%08x pos=%d,%d size=%dx%d items=%d\n", d.Style, d.X, d.Y, d.Width, d.Height, len(d.Controls))
		fmt.Fprintf(&b, "  menu=%s class=%s caption=%s\n", dumpText(d.Menu), dumpText(d.Class), dumpText(d.Caption))
		if d.FontName != "" {
			fmt.Fprintf(&b, "  font=%s %dpt\n", dumpText(d.FontName), d.FontSize)
		}
		for i, c := range d.Controls {
			class := c.Class
			if !strings.Contains(" BUTTON EDIT STATIC LISTBOX SCROLLBAR COMBOBOX ", " "+class+" ") {
				class = dumpText(class)
			}
			fmt.Fprintf(&b, "  [%d] id=%d pos=%d,%d size=%dx%d style=0x%08x class=%s text=%s\n",
				i, c.ID, c.X, c.Y, c.Width, c.Height, c.Style, class, dumpText(c.Text))
		}
		if want := latin1(readDump(t, dir, dumpName(n, r)+".txt")); b.String() != want {
			t.Errorf("%s: got\n%s\nwant\n%s", r.ID, b.String(), want)
		}
	}
	if count != 36 {
		t.Errorf("%d dialogs", count)
	}
}

func TestMenuDecodes(t *testing.T) {
	im, dir := openImage(t), dumpDir(t)
	items, err := im.Menu("STARSMENU")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("MENU version=0\n")
	var write func([]MenuItem, string)
	write = func(items []MenuItem, indent string) {
		for _, m := range items {
			if m.Items != nil {
				fmt.Fprintf(&b, "%sPOPUP \"%s\" flags=0x%04x\n", indent, m.Text, m.Flags)
				write(m.Items, indent+"  ")
			} else {
				fmt.Fprintf(&b, "%sITEM id=%d \"%s\" flags=0x%04x\n", indent, m.ID, m.Text, m.Flags)
			}
		}
	}
	write(items, "  ")
	for n, r := range im.Resources() {
		if r.Type == TypeMenu {
			if want := latin1(readDump(t, dir, dumpName(n, r)+".txt")); b.String() != want {
				t.Errorf("got\n%s\nwant\n%s", b.String(), want)
			}
		}
	}
}

// ---- pictures made here, for what the program's own do not show

func makeDIB(width, height int32, bits uint16, compression uint32, pixels []byte) []byte {
	b, _ := binary.Append(nil, binary.LittleEndian, dibHeader{Size: 40, Width: width, Height: height, Planes: 1, Bits: bits, Compression: compression})
	for n := range 1 << bits {
		b = append(b, byte(n), 0, byte(n), 0)
	}
	if bits == 1 { // black and white
		copy(b[44:], []byte{255, 255, 255, 0})
	}
	return append(b, pixels...)
}

func TestBitmapRejectsTruncated(t *testing.T) {
	whole := map[string][]byte{
		"1 bit":  makeDIB(33, 5, 1, 0, make([]byte, 8*5)),
		"4 bits": makeDIB(9, 9, 4, 0, make([]byte, 8*9)),
		"8 bits": makeDIB(64, 64, 8, 0, make([]byte, 64*64)),
		"RLE8":   makeDIB(4, 1, 8, 1, []byte{4, 7, 0, 1}),
		"RLE4":   makeDIB(4, 1, 4, 2, []byte{0, 4, 0x12, 0x34, 0, 1}),
	}
	for name, data := range whole {
		if _, err := decodeDIB(data); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		for n := range data { // half of it is one of these
			if _, err := decodeDIB(data[:n]); err == nil {
				t.Errorf("%s: no error for the first %d of %d bytes", name, n, len(data))
			}
			decodeMasked(data[:n])
			decodeCursor(data[:n])
			decodeDialog(data[:n])
			decodeMenu(data[:n])
		}
	}
	if _, err := decodeDIB(makeDIB(1<<30, 1<<30, 8, 0, nil)); err == nil {
		t.Error("no error for a huge picture")
	}
}

func TestBitmapRunLength(t *testing.T) {
	for _, c := range []struct {
		name          string
		width, height int32
		bits          uint16
		compression   uint32
		pixels, want  []byte
	}{
		{"RLE8", 4, 2, 8, 1, []byte{3, 7, 1, 8, 0, 0, 0, 3, 1, 2, 3, 0, 0, 1}, []byte{1, 2, 3, 0, 7, 7, 7, 8}},
		{"RLE8 skip", 3, 2, 8, 1, []byte{1, 9, 0, 2, 1, 1, 1, 5, 0, 1}, []byte{0, 0, 5, 9, 0, 0}},
		{"RLE4", 5, 2, 4, 2, []byte{5, 0x12, 0, 0, 0, 5, 0x34, 0x56, 0x70, 0, 0, 1}, []byte{3, 4, 5, 6, 7, 1, 2, 1, 2, 1}},
		{"top down", 2, -2, 8, 0, []byte{1, 2, 0, 0, 3, 4, 0, 0}, []byte{1, 2, 3, 4}},
	} {
		p, err := decodeDIB(makeDIB(c.width, c.height, c.bits, c.compression, c.pixels))
		if err != nil || !bytes.Equal(p.Pix, c.want) {
			t.Errorf("%s: %v, want %v (%v)", c.name, p, c.want, err)
		}
	}
}

func TestMaskedPicture(t *testing.T) {
	// one row: black, white, transparent, inverted
	p, err := decodeMasked(makeDIB(4, 2, 1, 0, []byte{0x50, 0, 0, 0, 0x30, 0, 0, 0}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte{0, 0, 0, 255, 255, 255, 255, 255, 0, 0, 0, 0, 255, 255, 255, 255}; !bytes.Equal(p.Pix, want) {
		t.Errorf("got %v, want %v", p.Pix, want)
	}
}
