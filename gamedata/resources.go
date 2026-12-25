package gamedata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"
)

// Resource types. The orders of the tutorial's game are type 10000.
const (
	TypeCursor      = 1
	TypeBitmap      = 2
	TypeIcon        = 3
	TypeMenu        = 4
	TypeDialog      = 5
	TypeAccelerator = 9
	TypeGroupCursor = 12
	TypeGroupIcon   = 14
)

// Resource is one resource. ID is its name in capitals, or its number in decimal.
type Resource struct {
	Type uint16
	ID   string
	Data []byte
}

// readResources reads the resource table; Open has checked that it is the known file.
func readResources(data []byte, table int) []Resource {
	var out []Resource
	shift := get[uint16](data, table)
	p := table + 2
	for {
		typ := get[uint16](data, p)
		if typ == 0 {
			return out
		}
		count := int(get[uint16](data, p+2))
		p += 8
		for range count {
			e := get[[4]uint16](data, p) // offset, length, flags, id
			start, size := int(e[0])<<shift, int(e[1])<<shift
			id := strconv.Itoa(int(e[3] & 0x7fff))
			if e[3]&0x8000 == 0 {
				at := table + int(e[3])
				id = latin1(data[at+1 : at+1+int(data[at])])
			}
			out = append(out, Resource{typ & 0x7fff, id, data[start : start+size]})
			p += 12
		}
	}
}

// Resources lists all resources in the order of the file.
func (im *Image) Resources() []Resource { return im.resources }

// Raw returns the bytes of a resource, or nil when there is none. They end with
// the padding of the file.
func (im *Image) Raw(typ uint16, id string) []byte {
	for _, r := range im.resources {
		if r.Type == typ && r.ID == id {
			return r.Data
		}
	}
	return nil
}

func (im *Image) find(typ uint16, id string) ([]byte, error) {
	if data := im.Raw(typ, id); data != nil {
		return data, nil
	}
	return nil, fmt.Errorf("no resource %q of type %d", id, typ)
}

var errTruncated = errors.New("the resource is cut off")

// ---- pictures

// Bitmap decodes a bitmap resource.
func (im *Image) Bitmap(id string) (image.Image, error) {
	data, err := im.find(TypeBitmap, id)
	if err != nil {
		return nil, err
	}
	return decodeDIB(data)
}

// Icon decodes the picture of an icon group such as "STARSICO".
func (im *Image) Icon(id string) (*image.NRGBA, error) {
	data, err := im.member(TypeGroupIcon, TypeIcon, id)
	if err != nil {
		return nil, err
	}
	return decodeMasked(data)
}

// Cursor is a mouse pointer; HotSpot is the pixel that points.
type Cursor struct {
	Image   *image.NRGBA
	HotSpot image.Point
}

// Cursor decodes the picture of a cursor group such as "SCANNERCUR".
func (im *Image) Cursor(id string) (Cursor, error) {
	data, err := im.member(TypeGroupCursor, TypeCursor, id)
	if err != nil {
		return Cursor{}, err
	}
	return decodeCursor(data)
}

func decodeCursor(data []byte) (Cursor, error) {
	if len(data) < 4 {
		return Cursor{}, errTruncated
	}
	picture, err := decodeMasked(data[4:])
	return Cursor{picture, image.Pt(int(get[uint16](data, 0)), int(get[uint16](data, 2)))}, err
}

// member finds the picture of a group. Every group of the program has exactly one.
func (im *Image) member(group, member uint16, id string) ([]byte, error) {
	data, err := im.find(group, id)
	if err != nil {
		return nil, err
	}
	if len(data) < 20 {
		return nil, errTruncated
	}
	return im.find(member, strconv.Itoa(int(get[uint16](data, 18))))
}

type dibHeader struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	ImageSize     uint32
	XPels, YPels  int32
	Used          uint32
	Important     uint32
}

const (
	dibHeaderSize = 40
	maxSide       = 1 << 13
	biRLE8        = 1
	biRLE4        = 2
)

// readDIBHeader returns the header, the palette (always 1 << Bits colours) and the bytes behind it.
func readDIBHeader(data []byte) (dibHeader, color.Palette, []byte, error) {
	var h dibHeader
	if len(data) < dibHeaderSize {
		return h, nil, nil, errTruncated
	}
	h = get[dibHeader](data, 0)
	if h.Bits != 1 && h.Bits != 4 && h.Bits != 8 {
		return h, nil, nil, fmt.Errorf("a bitmap with %d bits per pixel", h.Bits)
	}
	colors := uint32(1) << h.Bits
	if h.Used == 0 {
		h.Used = colors
	}
	if h.Size < dibHeaderSize || h.Used > colors || h.Width <= 0 || h.Width > maxSide || h.Height == 0 || h.Height > maxSide || h.Height < -maxSide {
		return h, nil, nil, errors.New("a bitmap with a bad header")
	}
	if uint64(len(data)) < uint64(h.Size)+4*uint64(h.Used) {
		return h, nil, nil, errTruncated
	}
	palette := make(color.Palette, colors)
	for n := range palette {
		palette[n] = color.RGBA{A: 255}
	}
	data = data[h.Size:]
	for n := range h.Used {
		palette[n] = color.RGBA{data[4*n+2], data[4*n+1], data[4*n], 255}
	}
	return h, palette, data[4*h.Used:], nil
}

func rowBytes(width, bits int) int { return (width*bits + 31) / 32 * 4 }

// unpackRows writes rows of 1, 4 or 8 bits per pixel, the bottom row first.
func unpackRows(pix, data []byte, width, height, bits int) error {
	stride := rowBytes(width, bits)
	if len(data) < stride*height {
		return errTruncated
	}
	for y := range height {
		row := data[(height-1-y)*stride:]
		for x := range width {
			bit := x * bits
			pix[y*width+x] = row[bit/8] >> (8 - bits - bit%8) & (1<<bits - 1)
		}
	}
	return nil
}

// decodeDIB decodes a bitmap without file header, as resources hold it.
func decodeDIB(data []byte) (*image.Paletted, error) {
	h, palette, data, err := readDIBHeader(data)
	if err != nil {
		return nil, err
	}
	width, height, bits := int(h.Width), int(h.Height), int(h.Bits)
	topDown := height < 0
	if topDown {
		height = -height
	}
	rle := h.Compression == biRLE8 && bits == 8 || h.Compression == biRLE4 && bits == 4
	if h.Compression != 0 && (!rle || topDown) {
		return nil, fmt.Errorf("a bitmap with compression %d and %d bits per pixel", h.Compression, bits)
	}
	if !rle && len(data) < rowBytes(width, bits)*height {
		return nil, errTruncated
	}
	out := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	if rle {
		return out, unpackRLE(out, data, bits)
	}
	if err := unpackRows(out.Pix, data, width, height, bits); err != nil {
		return nil, err
	}
	if topDown {
		for a, b := 0, height-1; a < b; a, b = a+1, b-1 {
			for x := range width {
				p, q := a*width+x, b*width+x
				out.Pix[p], out.Pix[q] = out.Pix[q], out.Pix[p]
			}
		}
	}
	return out, nil
}

// unpackRLE decodes the run length encodings of 4 and 8 bits per pixel. Pixels
// that the data skips keep colour 0; pixels outside of the picture are dropped.
func unpackRLE(out *image.Paletted, data []byte, bits int) error {
	width, height := out.Rect.Dx(), out.Rect.Dy()
	x, y := 0, height-1
	put := func(v byte) {
		if x < width && y >= 0 {
			out.Pix[y*width+x] = v
		}
		x++
	}
	// pixel n of a run or of literal bytes
	pixel := func(b []byte, n int) byte {
		if bits == 8 {
			return b[n]
		}
		if n%2 == 0 {
			return b[n/2] >> 4
		}
		return b[n/2] & 15
	}
	for {
		if len(data) < 2 {
			return errTruncated
		}
		count, code := int(data[0]), data[1]
		data = data[2:]
		switch {
		case count > 0:
			run := []byte{code}
			for n := range count {
				put(pixel(run, n%(8/bits)))
			}
		case code == 0:
			x, y = 0, y-1
		case code == 1:
			return nil
		case code == 2:
			if len(data) < 2 {
				return errTruncated
			}
			x, y = x+int(data[0]), y-int(data[1])
			data = data[2:]
		default:
			size := (int(code)*bits + 7) / 8
			padded := (size + 1) &^ 1
			if len(data) < padded {
				return errTruncated
			}
			for n := range int(code) {
				put(pixel(data, n))
			}
			data = data[padded:]
		}
	}
}

// decodeMasked decodes the bitmap of an icon or cursor: a colour picture and
// below it a mask of 1 bit per pixel, each half as high as the header says.
// Masked black is transparent. Windows inverts the screen where a masked pixel
// is not black; no picture can say that, so it is drawn in its own colour.
func decodeMasked(data []byte) (*image.NRGBA, error) {
	h, palette, data, err := readDIBHeader(data)
	if err != nil {
		return nil, err
	}
	width, height, bits := int(h.Width), int(h.Height)/2, int(h.Bits)
	if h.Compression != 0 || height <= 0 {
		return nil, errors.New("an icon with a bad header")
	}
	size := rowBytes(width, bits) * height
	if len(data) < size+rowBytes(width, 1)*height {
		return nil, errTruncated
	}
	picture, mask := make([]byte, width*height), make([]byte, width*height)
	if err := errors.Join(unpackRows(picture, data, width, height, bits), unpackRows(mask, data[size:], width, height, 1)); err != nil {
		return nil, err
	}
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	black := color.RGBA{A: 255}
	for n, v := range picture {
		if c := palette[v].(color.RGBA); mask[n] == 0 || c != black {
			out.SetNRGBA(n%width, n/width, color.NRGBA(c))
		}
	}
	return out, nil
}

// ---- dialogs and menus

// DialogTemplate is the layout of a dialog. Places and sizes are in dialog units.
type DialogTemplate struct {
	Style               uint32
	X, Y, Width, Height int16
	Menu, Class         string
	Caption             string
	FontSize            uint16
	FontName            string
	Controls            []Control
}

// Control is one control of a dialog. Text is "#" and a number when it names a
// resource by number.
type Control struct {
	X, Y, Width, Height int16
	ID                  uint16
	Style               uint32
	Class               string // BUTTON, EDIT, STATIC, LISTBOX, SCROLLBAR, COMBOBOX or a name of the program
	Text                string
}

// MenuItem is an entry of a menu; Items is set for a submenu, which has no ID.
type MenuItem struct {
	Flags uint16
	ID    uint16
	Text  string // with "&" before the shortcut letter, and a tab before the key
	Items []MenuItem
}

// reader takes values off the front of data; after the first failure it only gives zeros.
type reader struct {
	data []byte
	err  error
}

func (r *reader) take(n int) []byte {
	if r.err != nil || len(r.data) < n {
		r.err = errTruncated
		return make([]byte, n)
	}
	b := r.data[:n]
	r.data = r.data[n:]
	return b
}

func (r *reader) u8() uint8   { return r.take(1)[0] }
func (r *reader) u16() uint16 { return binary.LittleEndian.Uint16(r.take(2)) }
func (r *reader) i16() int16  { return int16(r.u16()) }
func (r *reader) u32() uint32 { return binary.LittleEndian.Uint32(r.take(4)) }

func (r *reader) text() string {
	n := bytes.IndexByte(r.data, 0)
	if n < 0 {
		r.err = errTruncated
		return ""
	}
	return latin1(r.take(n + 1)[:n])
}

func (r *reader) textOrNumber() string {
	if len(r.data) > 0 && r.data[0] == 0xff {
		r.u8()
		return "#" + strconv.Itoa(int(r.u16()))
	}
	return r.text()
}

// Dialog decodes a dialog resource.
func (im *Image) Dialog(id string) (DialogTemplate, error) {
	data, err := im.find(TypeDialog, id)
	if err != nil {
		return DialogTemplate{}, err
	}
	return decodeDialog(data)
}

func decodeDialog(data []byte) (DialogTemplate, error) {
	const hasFont = 0x40
	classes := [...]string{"BUTTON", "EDIT", "STATIC", "LISTBOX", "SCROLLBAR", "COMBOBOX"}
	r := &reader{data: data}
	var d DialogTemplate
	d.Style = r.u32()
	count := r.u8()
	d.X, d.Y, d.Width, d.Height = r.i16(), r.i16(), r.i16(), r.i16()
	d.Menu, d.Class, d.Caption = r.textOrNumber(), r.textOrNumber(), r.textOrNumber()
	if d.Style&hasFont != 0 {
		d.FontSize, d.FontName = r.u16(), r.text()
	}
	for range count {
		var c Control
		c.X, c.Y, c.Width, c.Height = r.i16(), r.i16(), r.i16(), r.i16()
		c.ID, c.Style = r.u16(), r.u32()
		if len(r.data) > 0 && r.data[0] >= 0x80 && int(r.data[0]) < 0x80+len(classes) {
			c.Class = classes[r.u8()-0x80]
		} else {
			c.Class = r.textOrNumber()
		}
		c.Text = r.textOrNumber()
		r.take(int(r.u8()))
		d.Controls = append(d.Controls, c)
	}
	if r.err != nil {
		return DialogTemplate{}, r.err
	}
	return d, nil
}

// Menu decodes a menu resource; the program has one, "STARSMENU".
func (im *Image) Menu(id string) ([]MenuItem, error) {
	data, err := im.find(TypeMenu, id)
	if err != nil {
		return nil, err
	}
	return decodeMenu(data)
}

func decodeMenu(data []byte) ([]MenuItem, error) {
	r := &reader{data: data}
	r.u16() // version
	// nedump reads the second word as the place of the first item, 0 = right behind the header
	if at := int(r.u16()); at > 4 {
		r.take(at - 4)
	}
	items := r.menuLevel()
	if r.err != nil {
		return nil, r.err
	}
	return items, nil
}

func (r *reader) menuLevel() []MenuItem {
	const popup, end = 0x10, 0x80
	var items []MenuItem
	for r.err == nil {
		item := MenuItem{Flags: r.u16()}
		if item.Flags&popup == 0 {
			item.ID = r.u16()
		}
		item.Text = r.text()
		if item.Flags&popup != 0 {
			item.Items = r.menuLevel()
		}
		items = append(items, item)
		if item.Flags&end != 0 {
			break
		}
	}
	return items
}
