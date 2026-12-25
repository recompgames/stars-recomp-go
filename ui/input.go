package ui

import (
	"image"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	keyRepeatFirst = 24 // ticks of 1/60 s
	keyRepeatNext  = 3
	doubleClick    = 30
	doubleAway     = 4 // logical pixels
)

// deviceInput makes events from the mouse, the keyboard and one finger.
type deviceInput struct {
	scale func() float64 // pixels of the screen per logical pixel

	tick      int
	pos       image.Point
	touch     ebiten.TouchID
	touching  bool
	lastDown  int
	lastPos   image.Point
	lastRight bool
	fingers   bool    // there were two
	pinch     float64 // how far apart they were at the last step
	wheel     float64
	keys      []ebiten.Key
	runes     []rune
}

var specialKeys = map[ebiten.Key]widget.Key{
	ebiten.KeyArrowUp: widget.KeyUp, ebiten.KeyArrowDown: widget.KeyDownArrow, ebiten.KeyArrowLeft: widget.KeyLeft, ebiten.KeyArrowRight: widget.KeyRight,
	ebiten.KeyEnter: widget.KeyEnter, ebiten.KeyNumpadEnter: widget.KeyEnter, ebiten.KeyEscape: widget.KeyEscape, ebiten.KeySpace: widget.KeySpace,
	ebiten.KeyTab: widget.KeyTab, ebiten.KeyHome: widget.KeyHome, ebiten.KeyEnd: widget.KeyEnd, ebiten.KeyPageUp: widget.KeyPageUp,
	ebiten.KeyPageDown: widget.KeyPageDown, ebiten.KeyBackspace: widget.KeyBackspace, ebiten.KeyDelete: widget.KeyDelete,
	ebiten.KeyEqual: widget.KeyPlus, ebiten.KeyNumpadAdd: widget.KeyPlus, ebiten.KeyMinus: widget.KeyMinus, ebiten.KeyNumpadSubtract: widget.KeyMinus,
}

// keyOf translates a key; for letters it follows the keyboard's layout.
func keyOf(k ebiten.Key) (widget.Key, rune) {
	if key, ok := specialKeys[k]; ok {
		return key, 0
	}
	if k >= ebiten.KeyF1 && k <= ebiten.KeyF12 {
		return widget.KeyF1 + widget.Key(k-ebiten.KeyF1), 0
	}
	if k >= ebiten.KeyDigit0 && k <= ebiten.KeyDigit9 {
		return widget.KeyRune, '0' + rune(k-ebiten.KeyDigit0)
	}
	if k >= ebiten.KeyA && k <= ebiten.KeyZ {
		if name := []rune(ebiten.KeyName(k)); len(name) == 1 && name[0] >= 'a' && name[0] <= 'z' {
			return widget.KeyRune, name[0]
		}
		return widget.KeyRune, 'a' + rune(k-ebiten.KeyA)
	}
	return widget.KeyNone, 0
}

func (d *deviceInput) down(p image.Point, right bool) widget.Event {
	clicks := 1
	away := p.Sub(d.lastPos)
	if d.lastDown > 0 && d.tick-d.lastDown <= doubleClick && right == d.lastRight && max(away.X, -away.X, away.Y, -away.Y) <= doubleAway {
		clicks, d.lastDown = 2, 0
	} else {
		d.lastDown = d.tick
	}
	d.lastPos, d.lastRight = p, right
	return widget.Event{Kind: widget.PointerDown, Pos: p, Right: right, Clicks: clicks}
}

// pinched tells whether two fingers have moved far enough for a step of the zoom.
func pinched(from, to float64) int {
	const step = 1.3
	switch {
	case to >= from*step:
		return 1
	case to*step <= from:
		return -1
	}
	return 0
}

// Events must be called once in each Update.
func (d *deviceInput) Events() []widget.Event {
	d.tick++
	var out []widget.Event
	add := func(e widget.Event) {
		e.Shift = ebiten.IsKeyPressed(ebiten.KeyShift)
		// the command key of a Mac does what Ctrl does elsewhere
		e.Ctrl = ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
		e.Alt = ebiten.IsKeyPressed(ebiten.KeyAlt)
		e.Touch = e.Touch || d.touching
		out = append(out, e)
	}
	logical := func(x, y int) image.Point {
		s := d.scale()
		return image.Pt(int(math.Floor(float64(x)/s)), int(math.Floor(float64(y)/s)))
	}

	if ids := ebiten.AppendTouchIDs(nil); len(ids) >= 2 {
		d.touching = false
		x0, y0 := ebiten.TouchPosition(ids[0])
		x1, y1 := ebiten.TouchPosition(ids[1])
		apart := math.Max(1, math.Hypot(float64(x1-x0), float64(y1-y0)))
		if d.pinch == 0 {
			d.pinch = apart
		}
		if by := pinched(d.pinch, apart); by != 0 {
			d.pinch = apart
			add(widget.Event{Kind: widget.Pinch, Pos: logical((x0+x1)/2, (y0+y1)/2), Notches: by, Touch: true})
		}
		d.fingers = true
	} else if d.fingers { // the last finger of two does nothing
		d.fingers, d.pinch = len(ids) > 0, 0
	} else if !d.touching {
		if ids := inpututil.AppendJustPressedTouchIDs(nil); len(ids) > 0 {
			d.touch, d.touching = ids[0], true
			d.pos = logical(ebiten.TouchPosition(d.touch))
			add(d.down(d.pos, false))
		}
	} else if inpututil.IsTouchJustReleased(d.touch) {
		d.touching = false
		add(widget.Event{Kind: widget.PointerUp, Pos: d.pos, Touch: true})
	} else if p := logical(ebiten.TouchPosition(d.touch)); p != d.pos {
		d.pos = p
		add(widget.Event{Kind: widget.PointerMove, Pos: p})
	}

	if x, y := ebiten.CursorPosition(); !d.touching && (x != 0 || y != 0) { // 0, 0 is what a phone says
		if p := logical(x, y); p != d.pos {
			d.pos = p
			add(widget.Event{Kind: widget.PointerMove, Pos: p})
		}
	}
	for button, right := range [...]bool{false, true} {
		b := [...]ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight}[button]
		if inpututil.IsMouseButtonJustPressed(b) {
			add(d.down(d.pos, right))
		}
		if inpututil.IsMouseButtonJustReleased(b) {
			add(widget.Event{Kind: widget.PointerUp, Pos: d.pos, Right: right})
		}
	}
	// the middle button measures, as the right one does with Shift
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) {
		add(d.down(d.pos, true))
		out[len(out)-1].Shift = true
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonMiddle) {
		add(widget.Event{Kind: widget.PointerUp, Pos: d.pos, Right: true})
	}
	// a touchpad gives parts of a notch
	_, wheel := ebiten.Wheel()
	d.wheel += wheel
	if n := math.Trunc(d.wheel); n != 0 {
		d.wheel -= n
		add(widget.Event{Kind: widget.Wheel, Pos: d.pos, Notches: int(n)})
	}

	d.keys = inpututil.AppendPressedKeys(d.keys[:0])
	for _, k := range inpututil.AppendJustPressedKeys(nil) { // a key may be released already
		if !slices.Contains(d.keys, k) {
			d.keys = append(d.keys, k)
		}
	}
	for _, k := range d.keys {
		held := max(1, inpututil.KeyPressDuration(k))
		if held != 1 && (held < keyRepeatFirst || (held-keyRepeatFirst)%keyRepeatNext != 0) {
			continue
		}
		if key, r := keyOf(k); key != widget.KeyNone {
			add(widget.Event{Kind: widget.KeyDown, Key: key, Rune: r, Held: held != 1})
		}
	}
	d.runes = ebiten.AppendInputChars(d.runes[:0])
	for _, r := range d.runes {
		add(widget.Event{Kind: widget.Char, Rune: r})
	}
	return out
}
