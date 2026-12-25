// Command icon draws the icon of the program, the same stars as in the Android app, and writes it into a
// folder as stars.png, stars.ico (Windows) and stars.icns (macOS):
//
//	go run ./tools/icon <folder>
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

type star struct {
	x, y, radius float64 // of a picture that is 1 wide
	color        color.NRGBA
}

var (
	background = color.NRGBA{0x0b, 0x10, 0x26, 0xff}
	stars      = []star{
		{.50, .50, .40, color.NRGBA{0xff, 0xd7, 0x5e, 0xff}},
		{.77, .26, .11, color.NRGBA{0x8f, 0xa3, 0xd9, 0xff}},
		{.24, .75, .10, color.NRGBA{0x8f, 0xa3, 0xd9, 0xff}},
	}
)

// at is the colour of a point: a square with round corners, and stars with four points on it.
func at(x, y float64) color.NRGBA {
	const corner, waist = .18, .2
	dx, dy := max(math.Abs(x-.5)-.5+corner, 0), max(math.Abs(y-.5)-.5+corner, 0)
	if math.Hypot(dx, dy) > corner {
		return color.NRGBA{}
	}
	for _, s := range stars {
		dx, dy := math.Abs(x-s.x)/s.radius, math.Abs(y-s.y)/s.radius
		if min(dx, dy) <= (1-max(dx, dy))*waist {
			return s.color
		}
	}
	return background
}

func draw(size int) []byte {
	const fine = 8 // points in each direction for one pixel
	m := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			var r, g, b, a int
			for n := range fine * fine {
				c := at((float64(px)+(float64(n%fine)+.5)/fine)/float64(size), (float64(py)+(float64(n/fine)+.5)/fine)/float64(size))
				if c.A != 0 {
					r, g, b, a = r+int(c.R), g+int(c.G), b+int(c.B), a+1
				}
			}
			if a != 0 {
				m.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a * 255 / (fine * fine))})
			}
		}
	}
	var out bytes.Buffer
	png.Encode(&out, m) // cannot fail: the size is legal and a buffer takes everything
	return out.Bytes()
}

func ico(sizes ...int) []byte {
	const head, entry = 6, 16
	list, pictures := binary.LittleEndian.AppendUint16([]byte{0, 0, 1, 0}, uint16(len(sizes))), []byte(nil)
	for _, size := range sizes {
		picture := draw(size)
		list = append(list, byte(size), byte(size), 0, 0, 1, 0, 32, 0) // 256 is written as 0
		list = binary.LittleEndian.AppendUint32(list, uint32(len(picture)))
		list = binary.LittleEndian.AppendUint32(list, uint32(head+entry*len(sizes)+len(pictures)))
		pictures = append(pictures, picture...)
	}
	return append(list, pictures...)
}

func icns() []byte {
	out := []byte("icns\x00\x00\x00\x00")
	for _, kind := range []struct {
		name string
		size int
	}{{"ic07", 128}, {"ic08", 256}, {"ic09", 512}, {"ic10", 1024}} {
		picture := draw(kind.size)
		out = binary.BigEndian.AppendUint32(append(out, kind.name...), uint32(8+len(picture)))
		out = append(out, picture...)
	}
	binary.BigEndian.PutUint32(out[4:], uint32(len(out)))
	return out
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "icon:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("one folder is needed")
	}
	if err := os.MkdirAll(args[0], 0o755); err != nil {
		return err
	}
	for name, data := range map[string][]byte{"stars.png": draw(256), "stars.ico": ico(16, 32, 48, 256), "stars.icns": icns()} {
		if err := os.WriteFile(filepath.Join(args[0], name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}
