package ui

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The colours of the original's pens and brushes (make_brushes_and_pens).
var (
	red        = color.RGBA{255, 0, 0, 255}
	green      = color.RGBA{0, 255, 0, 255}
	blue       = color.RGBA{0, 0, 255, 255}
	yellow     = color.RGBA{255, 255, 0, 255}
	cyan       = color.RGBA{0, 255, 255, 255}
	magenta    = color.RGBA{255, 0, 255, 255}
	darkRed    = color.RGBA{127, 0, 0, 255}
	darkGreen  = color.RGBA{0, 127, 0, 255}
	darkBlue   = color.RGBA{0, 0, 127, 255}
	darkYellow = color.RGBA{127, 127, 0, 255}
	purple     = color.RGBA{127, 0, 127, 255}
	olive      = color.RGBA{96, 96, 0, 255}
	paleYellow = color.RGBA{255, 255, 192, 255}

	// ironium, boranium, germanium, colonists, fuel
	cargoColors = [5]color.RGBA{blue, darkGreen, yellow, widget.White, red}
	// the bar of what there is and of what comes next year
	mineralBars = [3][2]color.RGBA{{blue, darkBlue}, {green, darkGreen}, {yellow, darkYellow}}
	// for gravity, temperature and radiation: the range of the race and the value
	environmentBars = [3][2]color.RGBA{{darkBlue, blue}, {darkRed, red}, {darkGreen, green}}

	// what stands for each player where the view shows owners
	playerColors = [engine.MaxPlayers]color.RGBA{
		rgb(4190448), rgb(255), rgb(65280), rgb(16711680), rgb(65535), rgb(16711935), rgb(16776960), rgb(127),
		rgb(32512), rgb(8323072), rgb(8355711), rgb(6801465), rgb(2326527), rgb(16744227), rgb(32639), rgb(6316128)}
)

// rgb makes a colour of a COLORREF.
func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v), uint8(v >> 8), uint8(v >> 16), 255} }

var (
	bold       = widget.Style{Bold: true}
	cargoNames = [5]string{"Ironium", "Boranium", "Germanium", "Colonists", "Fuel"}
	axisNames  = [3]string{"Gravity", "Temperature", "Radiation"}
)

// area is a painted part of a window: the pane or dialog around it says how it
// looks and what the mouse does there. Either function may be nil.
type area struct {
	widget.Base
	draw   func(c *widget.Canvas, r image.Rectangle)
	handle func(s *widget.Stack, e widget.Event) bool
}

func (a *area) Draw(c *widget.Canvas) { a.draw(c.Clip(a.Rect), a.Rect) }

func (a *area) Handle(s *widget.Stack, e widget.Event) bool { return a.handle != nil && a.handle(s, e) }

// box paints a rectangle by its corner and size, as fill_box does.
func box(c *widget.Canvas, x, y, w, h int, col color.Color) { c.Fill(image.Rect(x, y, x+w, y+h), col) }

// part shows a part of a bitmap with its corner at p.
func (a *Assets) part(c *widget.Canvas, bitmap string, from image.Rectangle, p image.Point) {
	c.Picture(a.Bitmaps[bitmap].SubImage(from).(*ebiten.Image), image.Rectangle{Min: p, Max: p.Add(from.Size())})
}

// square is the place of a picture of the given size in a sheet.
func square(size, column, row int) image.Rectangle {
	return image.Rect(column*size, row*size, column*size+size, row*size+size)
}

// drawShip draws the picture of a design, 64 or 32 pixels wide.
func (a *Assets) drawShip(c *widget.Canvas, p image.Point, picture uint16, small bool) {
	size, sheets := 64, [...]string{"552", "553", "554", "555", "556"}
	if small {
		size, sheets = 32, [...]string{"557", "558", "559", "560", "561"}
	}
	n := int(picture) % 148
	a.part(c, sheets[n>>5], square(size, n>>2&7, 3-n&3), p)
}

// drawFleet draws the design with the most ships of a fleet, and a plus sign in
// up to three corners when there are other designs.
func (a *App) drawFleet(c *widget.Canvas, p image.Point, f *engine.Fleet, small bool) {
	size, length, thick := 64, 8, 2
	if small {
		size, length, thick = 32, 5, 1
	}
	slot, kinds := a.Game.Game.MainDesign(f)
	if slot >= engine.ShipDesignsPerPlayer {
		return
	}
	a.Assets.drawShip(c, p, a.Game.Game.ShipDesigns[f.Owner][slot].Picture, small)
	plusSigns(c, p, kinds, size, length, thick)
}

// plusSigns marks up to three corners of a picture for the other kinds of ships.
func plusSigns(c *widget.Canvas, p image.Point, kinds, size, length, thick int) {
	near, far := 2, size-length-2
	corners := [...]image.Point{{near, near}, {far, near}, {far, far}}
	for _, at := range corners[:max(0, min(kinds, 4)-1)] {
		at = at.Add(p)
		box(c, at.X, at.Y+(length-1)/2, length, thick, widget.White)
		box(c, at.X+(length-1)/2, at.Y, thick, length, widget.White)
	}
}

// drawEmblem draws the picture of a player, 32 pixels wide.
func (a *App) drawEmblem(c *widget.Canvas, p image.Point, player uint16) {
	a.Assets.drawEmblem(c, p, int(a.Game.Game.Players[player].Picture()))
}

// drawEmblem draws one of the 32 pictures of races.
func (a *Assets) drawEmblem(c *widget.Canvas, p image.Point, n int) {
	a.part(c, "133", square(32, n%8, 3-n/8), p)
}

// drawGauge draws a bar with pieces of a total and a text on it, which is left
// out when it is too wide.
func drawGauge(c *widget.Canvas, r image.Rectangle, amounts []uint32, colors []color.RGBA, total int32, text string) {
	c.Fill(r, widget.Black)
	in := r.Inset(1)
	c.Fill(in, widget.Face)
	if sum := int64(0); total > 0 {
		for n, amount := range amounts {
			left := in
			left.Min.X += int(int64(in.Dx()) * sum / int64(total))
			sum += int64(amount)
			left.Max.X = in.Min.X + int(int64(in.Dx())*sum/int64(total))
			c.Fill(left.Intersect(in), colors[n])
		}
	}
	if st := (widget.Style{Bold: true, Align: 1}); r.Dx()-3 > st.Width(text) {
		c.TextIn(r, text, st)
	}
}

// drawFuel and drawCargo show what is in the tanks and holds of a fleet.
func (a *App) drawFuel(c *widget.Canvas, r image.Rectangle, f *engine.Fleet) {
	const ofFuel = 859
	total := a.Game.Game.FleetFuelCapacity(f)
	drawGauge(c, r, []uint32{f.Fuel}, cargoColors[4:], total, a.Text(ofFuel, f.Fuel, total))
}

func (a *App) drawCargo(c *widget.Canvas, r image.Rectangle, f *engine.Fleet) {
	const ofCargo = 858
	total := a.Game.Game.FleetCargoCapacity(f)
	a4 := f.Cargo
	drawGauge(c, r, a4[:], cargoColors[:4], total, a.Text(ofCargo, a4[0]+a4[1]+a4[2]+a4[3], total))
}

// Text is a text of the game with values printed into it.
func (a *App) Text(n int, values ...any) string { return client.Format(a.Assets.Text(n), values...) }

// sprites are the small pictures of the map. Their bitmaps are made for the
// raster operations of Windows, so they are put together here: a pixel shows
// where the mask is black or the picture is not.
type sprites struct {
	bitmaps map[string]image.Image
	cache   map[sprite]*ebiten.Image
}

// sprite is a part of SCANNERBMP with its mask, or, with a colour, the black
// pixels of another bitmap.
type sprite struct {
	size          image.Point
	picture, mask image.Point
	masked        bool
	bitmap        string // "" = that of the arrows
	color         color.RGBA
}

func newSprites(a *Assets) *sprites {
	bitmaps := map[string]image.Image{}
	for place, name := range map[string]string{"SCANNERBMP": "SCANNERBMP", "": "88", "249": "249", "199": "199", "134": "134"} {
		img, err := a.Data.Image.Bitmap(name)
		if err != nil {
			panic(err) // NewAssets has read it
		}
		bitmaps[place] = img
	}
	return &sprites{bitmaps, map[sprite]*ebiten.Image{}}
}

func isBlack(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r|g|b == 0
}

func (s *sprites) image(sp sprite) *ebiten.Image {
	if img := s.cache[sp]; img != nil {
		return img
	}
	sheet := s.bitmaps["SCANNERBMP"]
	out := image.NewRGBA(image.Rectangle{Max: sp.size})
	for y := range sp.size.Y {
		for x := range sp.size.X {
			px, mx := sp.picture.Add(image.Pt(x, y)), sp.mask.Add(image.Pt(x, y))
			switch {
			case sp.color.A != 0:
				if isBlack(s.bitmaps[sp.bitmap].At(px.X, px.Y)) {
					out.Set(x, y, sp.color)
				}
			case !sp.masked || isBlack(sheet.At(mx.X, mx.Y)) || !isBlack(sheet.At(px.X, px.Y)):
				out.Set(x, y, sheet.At(px.X, px.Y))
			}
		}
	}
	img := ebiten.NewImageFromImage(out)
	s.cache[sp] = img
	return img
}

// draw shows a sprite with its corner at p.
func (s *sprites) draw(c *widget.Canvas, sp sprite, p image.Point) {
	c.Picture(s.image(sp), image.Rectangle{Min: p, Max: p.Add(sp.size)})
}

// masked is a part of SCANNERBMP that lets the map show through.
func masked(w, h, x, y, maskX, maskY int) sprite {
	return sprite{size: image.Pt(w, h), picture: image.Pt(x, y), mask: image.Pt(maskX, maskY), masked: true}
}

// direction is which of the eight arrows points where something moves.
func direction(dx, dy int16) int {
	if dx == 0 && dy == 0 {
		return 0
	}
	eighths := (math.Atan2(float64(dy), float64(dx)) + math.Pi) * 1.2732395 // 4 / pi, as the original writes it
	return (1 - int(eighths+0.5)) & 7
}
