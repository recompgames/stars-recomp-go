package widget

import (
	"image"
	"slices"
	"unicode"
)

// TextField is a text to edit. With Multiline it has several lines, which are
// broken at its width.
type TextField struct {
	Base
	Limit     int // most characters, 0 = no limit
	Password  bool
	ReadOnly  bool
	Multiline bool
	Accept    func(rune) bool // nil = every character that can be printed
	OnChange  func(string)

	text       []rune
	caret, end int // the selection lies between them; equal = none
	scroll     int // pixels to the left, or lines above
}

func NewTextField(r image.Rectangle, text string, limit int) *TextField {
	f := &TextField{Limit: limit}
	f.Rect = r
	f.SetText(text)
	return f
}

// Digits is for Accept: only numbers.
func Digits(r rune) bool { return r >= '0' && r <= '9' }

func (f *TextField) Text() string    { return string(f.text) }
func (f *TextField) Focusable() bool { return true }

// SetText replaces the text without a call of OnChange.
func (f *TextField) SetText(s string) {
	f.text = []rune(s)
	if f.Limit > 0 && len(f.text) > f.Limit {
		f.text = f.text[:f.Limit]
	}
	f.caret, f.end, f.scroll = len(f.text), len(f.text), 0
}

// SelectAll selects the whole text, with the caret at its end.
func (f *TextField) SelectAll() { f.end, f.caret = 0, len(f.text) }

// Cut leaves only the first letters, and the caret at its place.
func (f *TextField) Cut(letters int) {
	f.text = f.text[:letters]
	f.caret, f.end = min(f.caret, letters), min(f.end, letters)
}

// FocusChanged selects the whole line, so that typing replaces it.
func (f *TextField) FocusChanged(focused bool) {
	f.SelectAll()
	if !focused || f.Multiline {
		f.end = f.caret
	}
}

// Insert types a text at the caret, over what is selected, as far as the limit allows.
func (f *TextField) Insert(s string) {
	if f.ReadOnly {
		return
	}
	var add []rune
	from, to := min(f.caret, f.end), max(f.caret, f.end)
	room := len(f.text) - (to - from)
	for _, r := range s {
		ok := unicode.IsPrint(r) || r == '\n' && f.Multiline
		if ok && (f.Accept == nil || f.Accept(r)) && (f.Limit == 0 || room+len(add) < f.Limit) {
			add = append(add, r)
		}
	}
	if len(add) > 0 {
		f.replace(from, to, add)
	}
}

func (f *TextField) replace(from, to int, with []rune) {
	if f.ReadOnly || from == to && len(with) == 0 {
		return
	}
	f.text = slices.Replace(f.text, from, to, with...)
	f.caret = from + len(with)
	f.end = f.caret
	if f.OnChange != nil {
		f.OnChange(f.Text())
	}
}

// shown is the text as it is drawn.
func (f *TextField) shown() []rune {
	if !f.Password {
		return f.text
	}
	return slices.Repeat([]rune{'*'}, len(f.text))
}

func (f *TextField) inner() image.Rectangle { return f.Rect.Inset(3) }

// lines returns where each line starts; the last number is the end of the text + 1.
func (f *TextField) lines() []int {
	starts := []int{0}
	if f.Multiline {
		width := f.inner().Dx()
		start, space := 0, -1
		for n := 0; n < len(f.text); n++ {
			switch {
			case f.text[n] == '\n':
				start, space = n+1, -1
				starts = append(starts, start)
				continue
			case f.text[n] == ' ':
				space = n
				continue
			}
			if n > start && (Style{}).Width(string(f.text[start:n+1])) > width {
				start = n
				if space >= 0 {
					start = space + 1
				}
				space = -1
				starts = append(starts, start)
			}
		}
	}
	return append(starts, len(f.text)+1)
}

// line finds the line of a place in the text.
func (f *TextField) line(starts []int, at int) int {
	n := 0
	for n+2 < len(starts) && starts[n+1] <= at {
		n++
	}
	return n
}

// x is the distance of a place from the start of its line.
func (f *TextField) x(starts []int, at int) int {
	return Style{}.Width(string(f.shown()[starts[f.line(starts, at)]:at]))
}

// nearest finds the place in a line that is closest to x.
func (f *TextField) nearest(starts []int, line, x int) int {
	best, bestAway := starts[line], -1
	for at := starts[line]; at < starts[line+1]; at++ {
		away := Style{}.Width(string(f.shown()[starts[line]:at])) - x
		if away < 0 {
			away = -away
		}
		if bestAway < 0 || away < bestAway {
			best, bestAway = at, away
		}
	}
	return best
}

func (f *TextField) at(p image.Point) int {
	starts, r := f.lines(), f.inner()
	if !f.Multiline {
		return f.nearest(starts, 0, p.X-r.Min.X+f.scroll)
	}
	line := f.scroll + (p.Y-r.Min.Y)/LineHeight
	return f.nearest(starts, max(0, min(line, len(starts)-2)), p.X-r.Min.X)
}

func (f *TextField) moveTo(at int, selecting bool) {
	f.caret = max(0, min(at, len(f.text)))
	if !selecting {
		f.end = f.caret
	}
}

func (f *TextField) Handle(_ *Stack, e Event) bool {
	switch e.Kind {
	case PointerDown:
		f.moveTo(f.at(e.Pos), e.Shift)
		if e.Clicks == 2 {
			f.SelectAll()
		}
		return true
	case PointerMove:
		f.moveTo(f.at(e.Pos), true)
		return true
	case PointerUp:
		return true
	case Char:
		if !e.Ctrl && !e.Alt {
			f.Insert(string(e.Rune))
		}
		return true
	case KeyDown:
		return f.key(e)
	}
	return false
}

func (f *TextField) key(e Event) bool {
	from, to := min(f.caret, f.end), max(f.caret, f.end)
	switch e.Key {
	case KeyLeft:
		if from != to && !e.Shift {
			f.moveTo(from, false)
		} else {
			f.moveTo(f.caret-1, e.Shift)
		}
	case KeyRight:
		if from != to && !e.Shift {
			f.moveTo(to, false)
		} else {
			f.moveTo(f.caret+1, e.Shift)
		}
	case KeyHome, KeyEnd:
		starts := f.lines()
		line := f.line(starts, f.caret)
		at := starts[line]
		if e.Key == KeyEnd {
			at = starts[line+1] - 1
		}
		f.moveTo(at, e.Shift)
	case KeyUp, KeyDownArrow:
		if !f.Multiline {
			return false
		}
		starts := f.lines()
		line := f.line(starts, f.caret) - 1
		if e.Key == KeyDownArrow {
			line += 2
		}
		if line < 0 || line > len(starts)-2 {
			return false
		}
		f.moveTo(f.nearest(starts, line, f.x(starts, f.caret)), e.Shift)
	case KeyBackspace, KeyDelete:
		if from == to {
			if e.Key == KeyBackspace {
				from = max(0, from-1)
			} else {
				to = min(len(f.text), to+1)
			}
		}
		f.replace(from, to, nil)
	case KeyEnter:
		if !f.Multiline {
			return false
		}
		f.Insert("\n")
	case KeyRune:
		if e.Ctrl && e.Rune == 'a' {
			f.SelectAll()
			return true
		}
		return !e.Ctrl && !e.Alt // the character comes as Char
	case KeySpace, KeyPlus, KeyMinus:
		return true
	default:
		return false
	}
	return true
}

func (f *TextField) Draw(c *Canvas) {
	background := White
	if f.Disabled {
		background = Face
	}
	c.Sunken(f.Rect, background)
	starts, r := f.lines(), f.inner()
	caretLine, caretX := f.line(starts, f.caret), f.x(starts, f.caret)
	origin := r.Min
	if f.Multiline {
		rows := max(1, r.Dy()/LineHeight)
		f.scroll = max(caretLine-rows+1, min(f.scroll, caretLine))
		origin.Y -= f.scroll * LineHeight
	} else {
		f.scroll = max(0, caretX-r.Dx()+1, min(f.scroll, caretX))
		origin = origin.Add(image.Pt(-f.scroll, (r.Dy()-LineHeight+1)/2))
	}
	clip, shown := c.Clip(f.Rect.Inset(1)), f.shown()
	from, to := min(f.caret, f.end), max(f.caret, f.end)
	st := Style{}
	if f.Disabled {
		st.Color = Shadow
	}
	for n := range len(starts) - 1 {
		start, end := starts[n], starts[n+1]-1
		p := origin.Add(image.Pt(0, n*LineHeight))
		clip.Text(p, string(shown[start:end]), st)
		a, b := max(start, from), min(end, to)
		if !f.focused || a >= b {
			continue
		}
		xa, xb := st.Width(string(shown[start:a])), st.Width(string(shown[start:b]))
		marked := image.Rect(p.X+xa, p.Y, p.X+xb, p.Y+LineHeight)
		clip.Fill(marked, Selection)
		clip.Clip(marked.Intersect(f.Rect.Inset(1))).Text(p, string(shown[start:end]), Style{Color: White})
	}
	if f.focused {
		p := origin.Add(image.Pt(caretX, caretLine*LineHeight))
		clip.Fill(image.Rect(p.X, p.Y, p.X+1, p.Y+LineHeight), Black)
	}
}
