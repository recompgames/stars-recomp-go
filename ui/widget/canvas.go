package widget

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/recompgames/stars-recomp-go/ui/font"
)

// The colours of the windows.
var (
	Black     = color.RGBA{0, 0, 0, 255}
	White     = color.RGBA{255, 255, 255, 255}
	Face      = color.RGBA{192, 192, 192, 255} // buttons and dialogs
	Light     = color.RGBA{255, 255, 255, 255} // the lit edge
	Shadow    = color.RGBA{128, 128, 128, 255}
	Track     = color.RGBA{224, 224, 224, 255} // behind the thumb of a scroll bar
	Selection = color.RGBA{0, 0, 128, 255}
)

const (
	TextSize   = 11.0 // the original's 8 point
	LineHeight = 13
)

// Style says how to write a text. The zero value is black, normal and left.
type Style struct {
	Size   float64 // 0 = TextSize
	Bold   bool
	Italic bool
	Color  color.Color
	Align  int     // 0 left, 1 centre, 2 right
	Turn   float64 // counterclockwise around the corner of Canvas.Text, in radians
}

func (st Style) size() float64 {
	if st.Size == 0 {
		return TextSize
	}
	return st.Size
}

func (st Style) source() *text.GoTextFaceSource {
	if st.Italic {
		return font.Italic()
	}
	return font.Source()
}

// Line is the height of a line.
func (st Style) Line() int { return int(math.Round(st.size() * LineHeight / TextSize)) }

// Width measures a text in logical pixels.
func (st Style) Width(s string) int {
	w := text.Advance(s, &text.GoTextFace{Source: st.source(), Size: st.size()})
	if st.Bold {
		w++
	}
	return int(math.Ceil(w))
}

// Wrap breaks a text into lines of at most width; "\n" always breaks. A word
// that is too long gets a line of its own.
func (st Style) Wrap(s string, width int) []string {
	var lines []string
	for _, paragraph := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		line := ""
		for n, word := range strings.Split(paragraph, " ") {
			switch {
			case n == 0:
				line = word
			case st.Width(line+" "+word) <= width:
				line += " " + word
			default:
				lines = append(lines, line)
				line = word
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// Canvas draws on an image in logical pixels.
type Canvas struct {
	Image *ebiten.Image
	Scale float64 // pixels of the image per logical pixel
	// Offset is where the logical point 0, 0 lies in the image, in pixels.
	Offset image.Point
	// OnText, when it is set, is told of each text, so that a test sees what is written.
	OnText func(p image.Point, s string)
	// OnStyle and OnFill do the same for the look of a text and for the rectangles, because the pixels of an image cannot
	// be read in a test.
	OnStyle func(s string, st Style)
	OnFill  func(r image.Rectangle, col color.Color)
}

func (c *Canvas) device(r image.Rectangle) image.Rectangle {
	f := func(v int) int { return int(math.Round(float64(v) * c.Scale)) }
	return image.Rect(f(r.Min.X), f(r.Min.Y), f(r.Max.X), f(r.Max.Y)).Add(c.Offset)
}

// point is the middle of a logical pixel in the image.
func (c *Canvas) point(p image.Point) (x, y float32) {
	f := func(v, offset int) float32 { return float32((float64(v)+0.5)*c.Scale) + float32(offset) }
	return f(p.X, c.Offset.X), f(p.Y, c.Offset.Y)
}

// Clip returns a canvas that only draws inside r.
func (c *Canvas) Clip(r image.Rectangle) *Canvas {
	part := *c
	part.Image = c.Image.SubImage(c.device(r)).(*ebiten.Image)
	return &part
}

// ClipRect is the part that can be drawn on.
func (c *Canvas) ClipRect() image.Rectangle {
	b := c.Image.Bounds().Sub(c.Offset)
	return image.Rect(int(float64(b.Min.X)/c.Scale), int(float64(b.Min.Y)/c.Scale),
		int(math.Ceil(float64(b.Max.X)/c.Scale)), int(math.Ceil(float64(b.Max.Y)/c.Scale)))
}

// Fill paints a rectangle.
func (c *Canvas) Fill(r image.Rectangle, col color.Color) {
	if c.OnFill != nil {
		c.OnFill(r, col)
	}
	d := c.device(r)
	vector.FillRect(c.Image, float32(d.Min.X), float32(d.Min.Y), float32(d.Dx()), float32(d.Dy()), col, false)
}

// Frame paints the four edges of a rectangle, one pixel wide, inside of it.
func (c *Canvas) Frame(r image.Rectangle, topLeft, bottomRight color.Color) {
	c.Fill(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), topLeft)
	c.Fill(image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), topLeft)
	c.Fill(image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), bottomRight)
	c.Fill(image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), bottomRight)
}

// Raised paints a box that stands out, Sunken one that lies deeper.
func (c *Canvas) Raised(r image.Rectangle) {
	c.Fill(r, Face)
	c.Frame(r, Light, Black)
	c.Frame(r.Inset(1), Face, Shadow)
}

func (c *Canvas) Sunken(r image.Rectangle, inside color.Color) {
	c.Fill(r, inside)
	c.Frame(r, Shadow, Light)
}

// Line draws from the middle of one pixel to the middle of another.
func (c *Canvas) Line(from, to image.Point, width float64, col color.Color) {
	x0, y0 := c.point(from)
	x1, y1 := c.point(to)
	vector.StrokeLine(c.Image, x0, y0, x1, y1, float32(width*c.Scale), col, from.X != to.X && from.Y != to.Y)
}

// Circle draws the edge of a circle, Disc a filled one.
func (c *Canvas) Circle(middle image.Point, radius, width float64, col color.Color) {
	x, y := c.point(middle)
	vector.StrokeCircle(c.Image, x, y, float32(radius*c.Scale), float32(width*c.Scale), col, true)
}

func (c *Canvas) Disc(middle image.Point, radius float64, col color.Color) {
	x, y := c.point(middle)
	vector.FillCircle(c.Image, x, y, float32(radius*c.Scale), col, true)
}

// Picture draws an image, scaled to r.
func (c *Canvas) Picture(img *ebiten.Image, r image.Rectangle) {
	d, size := c.device(r), img.Bounds().Size()
	if size.X == 0 || size.Y == 0 {
		return
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(float64(d.Dx())/float64(size.X), float64(d.Dy())/float64(size.Y))
	op.GeoM.Translate(float64(d.Min.X), float64(d.Min.Y))
	if d.Dx()%size.X != 0 || d.Dy()%size.Y != 0 {
		op.Filter = ebiten.FilterLinear
	}
	c.Image.DrawImage(img, &op)
}

// Text writes one line with its upper left corner at p.
func (c *Canvas) Text(p image.Point, s string, st Style) {
	if s == "" {
		return
	}
	if c.OnText != nil {
		c.OnText(p, s)
	}
	if c.OnStyle != nil {
		c.OnStyle(s, st)
	}
	var op text.DrawOptions
	op.GeoM.Rotate(-st.Turn)
	op.GeoM.Translate(math.Round(float64(p.X)*c.Scale)+float64(c.Offset.X), math.Round(float64(p.Y)*c.Scale)+float64(c.Offset.Y))
	if st.Color == nil {
		st.Color = Black
	}
	op.ColorScale.ScaleWithColor(st.Color)
	face := &text.GoTextFace{Source: st.source(), Size: st.size() * c.Scale}
	text.Draw(c.Image, s, face, &op)
	if st.Bold {
		op.GeoM.Translate(math.Max(1, math.Round(0.5*c.Scale)), 0)
		text.Draw(c.Image, s, face, &op)
	}
}

// TextIn writes one line in the vertical middle of r, aligned as the style says.
func (c *Canvas) TextIn(r image.Rectangle, s string, st Style) {
	c.Text(image.Pt(alignedX(r, s, st), r.Min.Y+(r.Dy()-st.Line()+1)/2), s, st)
}

func alignedX(r image.Rectangle, s string, st Style) int {
	switch st.Align {
	case 1:
		return r.Min.X + (r.Dx()-st.Width(s))/2
	case 2:
		return r.Max.X - st.Width(s)
	}
	return r.Min.X
}

// TextBox writes a text in lines from the top of r. A "&" marks a letter to underline.
func (c *Canvas) TextBox(r image.Rectangle, s string, st Style) {
	s, _ = mnemonic(s)
	for n, line := range st.Wrap(s, r.Dx()) {
		y := r.Min.Y + n*st.Line()
		c.Text(image.Pt(alignedX(r, line, st), y), line, st)
	}
}

// caption writes the text of a button or menu and underlines the marked letter.
func (c *Canvas) caption(r image.Rectangle, s string, st Style) {
	s, at := mnemonic(s)
	c.TextIn(r, s, st)
	if at < 0 {
		return
	}
	runes := []rune(s)
	x, y := alignedX(r, s, st)+st.Width(string(runes[:at])), r.Min.Y+(r.Dy()+st.Line())/2-1
	col := st.Color
	if col == nil {
		col = Black
	}
	c.Fill(image.Rect(x, y, x+st.Width(string(runes[at:at+1])), y+1), col)
}

// captionFor writes a caption, grey when the widget is disabled.
func (c *Canvas) captionFor(b *Base, r image.Rectangle, s string, st Style) {
	if b.Disabled {
		st.Color = White
		c.caption(r.Add(image.Pt(1, 1)), s, st)
		st.Color = Shadow
	}
	c.caption(r, s, st)
}

// focusFrame marks the widget that gets the keys.
func (c *Canvas) focusFrame(r image.Rectangle) { c.Frame(r, Shadow, Shadow) }
