package ui

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Assets is what the interface shows out of the player's copy of the program.
// The pictures go by the names and numbers of the original's resources.
type Assets struct {
	Data    *gamedata.Data
	Bitmaps map[string]*ebiten.Image
	Icons   map[string]*ebiten.Image
	Cursors map[string]Cursor
}

// Cursor is a mouse pointer with the pixel that points.
type Cursor struct {
	Image *ebiten.Image
	X, Y  int
}

// NewAssets reads the bytes of the program and makes its pictures.
func NewAssets(exe []byte) (*Assets, error) {
	data, err := gamedata.Load(exe)
	if err != nil {
		return nil, err
	}
	a := &Assets{Data: data, Bitmaps: map[string]*ebiten.Image{}, Icons: map[string]*ebiten.Image{}, Cursors: map[string]Cursor{}}
	for _, r := range data.Image.Resources() {
		var err error
		switch r.Type {
		case gamedata.TypeBitmap:
			p, e := data.Image.Bitmap(r.ID)
			if err = e; err == nil {
				// the background of two sheets is the colour of the windows
				if n := map[string]int{"1079": 249, "178": 253}[r.ID]; n != 0 {
					p.(*image.Paletted).Palette[n] = widget.Face
				}
				a.Bitmaps[r.ID] = ebiten.NewImageFromImage(p)
			}
		case gamedata.TypeGroupIcon:
			p, e := data.Image.Icon(r.ID)
			if err = e; err == nil {
				a.Icons[r.ID] = ebiten.NewImageFromImage(p)
			}
		case gamedata.TypeGroupCursor:
			c, e := data.Image.Cursor(r.ID)
			if err = e; err == nil {
				a.Cursors[r.ID] = Cursor{ebiten.NewImageFromImage(c.Image), c.HotSpot.X, c.HotSpot.Y}
			}
		}
		if err != nil {
			return nil, fmt.Errorf("picture %s: %w", r.ID, err)
		}
	}
	return a, nil
}

// Icon is for widget.FromTemplate.
func (a *Assets) Icon(name string) *ebiten.Image { return a.Icons[name] }

// Text returns a text of the game, or nothing when it is left out.
func (a *Assets) Text(n int) string {
	s, _ := a.Data.Text(n)
	return s
}
