package ui

import (
	"fmt"
	"image"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const popupMargin = 4

// popup is a small window that tells more about something while a mouse button is held. It fills the screen, so that the
// release of the button reaches it wherever the pointer is.
type popup struct {
	widget.Base
	box  image.Rectangle
	face bool // in the colour of the dialogs, not white
	draw func(c *widget.Canvas, r image.Rectangle)
	done func()
}

func (p *popup) Draw(c *widget.Canvas) {
	c.Fill(p.box, widget.Black)
	inside := p.box.Inset(1)
	if p.face {
		c.Fill(inside, widget.Face)
	} else {
		c.Fill(inside, widget.White)
	}
	p.draw(c.Clip(inside), inside)
}

func (p *popup) Handle(s *widget.Stack, e widget.Event) bool {
	if e.Kind == widget.PointerUp {
		s.Close(p)
		return true
	}
	return e.Kind == widget.PointerDown
}

// openPopup shows a pop-up with room for size, its lower right corner at a point if it fits there (show_info_popup).
func (a *App) openPopup(at, size image.Point, face bool, draw func(c *widget.Canvas, r image.Rectangle)) {
	size = size.Add(image.Pt(2, 2))
	corner := at.Sub(size)
	corner.X = max(0, min(corner.X, a.Stack.Size.X-size.X))
	corner.Y = max(0, min(corner.Y, a.Stack.Size.Y-size.Y))
	p := &popup{box: image.Rectangle{Min: corner, Max: corner.Add(size)}, face: face, draw: draw}
	p.Rect = image.Rectangle{Max: a.Stack.Size}
	a.Stack.Popup(p, nil, a.tutorialLooked)
}

// showInfo is App.explain.
func (a *App) showInfo(s subject, at image.Point) {
	c := a.Game
	switch s.Kind {
	case subjectMineral:
		a.explainMineral(s, at)
	case subjectPlayer:
		a.explainPlayer(s.Player, at)
	case subjectFleet:
		a.explainFleet(s.Fleet, at)
	case subjectPlace:
		a.explainPlace(s.Planet, at)
	case subjectEnvironment:
		a.showExplanation(c.ExplainEnvironment(s.Planet, s.Index), at)
	case subjectColonists:
		a.showExplanation(c.ExplainColonists(s.Planet), at)
	case subjectInstallations:
		a.showExplanation(c.ExplainInstallations(s.Planet, s.Index != 0), at)
	case subjectResources:
		a.showExplanation(c.ExplainResources(s.Planet), at)
	case subjectText:
		a.showExplanation(client.ExplainText(s.Text), at)
	case subjectFixedOrders:
		a.showExplanation(c.ExplainFixedOrders(), at)
	case subjectPart:
		if a.explainPart != nil {
			a.explainPart(s.Part, at)
		}
	case subjectDesign:
		if a.explainDesign != nil {
			a.explainDesign(s, at)
		}
	}
}

// span is a piece of a text at its place.
type span struct {
	at image.Point
	client.Span
}

// flow places pieces of text one behind the other; a piece that does not fit in the line goes on in the next one.
type flow struct {
	left   int         // where a line begins
	at     image.Point // of the pen
	widest int
	out    []span
}

func (f *flow) put(s client.Span) {
	f.out = append(f.out, span{f.at, s})
	f.at.X += widget.Style{Bold: s.Bold}.Width(s.Text)
	f.widest = max(f.widest, f.at.X)
}

func (f *flow) newLine() { f.at = image.Pt(f.left, f.at.Y+widget.LineHeight) }

// wrap puts a piece into lines that end at right (draw_text_wrapped). A word that is wider than a line is not broken.
func (f *flow) wrap(s client.Span, right int) {
	style := widget.Style{Bold: s.Bold}
	for text := s.Text; text != ""; {
		end := wrapAt(style, text, right-f.at.X)
		if end == 0 && f.at.X == f.left {
			end = len(text)
		}
		if end > 0 {
			f.put(client.Span{Text: text[:end], Bold: s.Bold})
		}
		if text = text[end:]; text == "" {
			return
		}
		for text != "" && text[0] == ' ' {
			text = text[1:]
		}
		f.newLine()
	}
}

// wrapAt is how much of a text fits, without the spaces at its end unless all of it does.
func wrapAt(style widget.Style, text string, room int) int {
	trimmed := func(end int) int {
		for end > 0 && text[end-1] == ' ' {
			end--
		}
		return end
	}
	end := trimmed(len(text))
	if style.Width(text[:end]) <= room {
		return len(text)
	}
	for end > 0 && style.Width(text[:end]) > room {
		for end > 0 && text[end-1] != ' ' {
			end--
		}
		end = trimmed(end)
	}
	return end
}

// placeSpans puts the pieces of an explanation at their places, and tells how large it is.
func placeSpans(e client.Explanation) (out []span, size image.Point) {
	f := flow{left: popupMargin, at: image.Pt(popupMargin, popupMargin), widest: popupMargin}
	if e.Title != "" {
		if e.Width != 0 {
			f.at.Y = 2 + popupMargin
		}
		f.at.Y += widget.LineHeight
	}
	for n, line := range e.Lines {
		if line == nil { // an empty line before the first gap, half a line for the others
			f.at.Y += widget.LineHeight / 2
			if n > 0 && len(e.Lines[n-1]) == 1 {
				f.at.Y += widget.LineHeight - widget.LineHeight/2
			}
			continue
		}
		for _, s := range line {
			f.put(s)
		}
		f.newLine()
	}
	right := f.widest
	if e.Width != 0 {
		right = popupMargin + e.Width
		if e.Title == "" {
			f.at.Y = 2
		}
	}
	for _, paragraph := range e.Flow {
		for _, s := range paragraph {
			f.wrap(s, right)
		}
		f.newLine()
	}
	return f.out, image.Pt(f.widest+popupMargin, f.at.Y+popupMargin)
}

func (a *App) showExplanation(e client.Explanation, at image.Point) {
	pieces, size := placeSpans(e)
	a.openPopup(at, size, false, func(c *widget.Canvas, r image.Rectangle) {
		if e.Title != "" {
			c.TextIn(image.Rect(r.Min.X, r.Min.Y+2, r.Max.X, r.Min.Y+2+widget.LineHeight), e.Title, widget.Style{Bold: true, Align: 1})
		}
		for _, s := range pieces {
			c.Text(r.Min.Add(s.at), s.Text, widget.Style{Bold: s.Bold})
		}
	})
}

// labelled writes captions that end at x and the values behind them, from the line below y on.
func labelled(c *widget.Canvas, at image.Point, captions, values []string, captionStyle widget.Style) {
	for n, caption := range captions {
		y := at.Y + n*widget.LineHeight
		c.Text(image.Pt(at.X-captionStyle.Width(caption), y), caption, captionStyle)
		c.Text(image.Pt(at.X, y), values[n], widget.Style{})
	}
}

func (a *App) explainMineral(s subject, at image.Point) {
	const widest, unknown, concentration, onSurface, miningRate = 600, 590, 606, 607, 608
	info := a.Game.ExplainMineral(s.Planet, s.Index)
	values := []string{a.Text(unknown), a.Game.ConcentrationText(info)}
	if info.OnSurface >= 0 {
		values[0] = fmt.Sprintf("%dkT", info.OnSurface)
	}
	captions := []string{a.Text(onSurface), a.Text(concentration)}
	if info.Mined >= 0 {
		captions, values = append(captions, a.Text(miningRate)), append(values, fmt.Sprintf("%dkT/yr", info.Mined))
	}
	size := image.Pt(widget.Style{}.Width(a.Text(widest))+8, (len(values)+1)*widget.LineHeight+8)
	a.openPopup(at, size, false, func(c *widget.Canvas, r image.Rectangle) {
		c.TextIn(image.Rect(r.Min.X, r.Min.Y+popupMargin, r.Max.X, r.Min.Y+popupMargin+widget.LineHeight), cargoNames[s.Index], widget.Style{Bold: true, Align: 1})
		x := widget.Style{}.Width(a.Text(concentration)) + popupMargin
		labelled(c, r.Min.Add(image.Pt(x, widget.LineHeight+popupMargin)), captions, values, widget.Style{})
	})
}

func (a *App) explainPlayer(player uint16, at image.Point) {
	const number = 604
	name := a.Game.PlayerName(player, client.NameForm{Start: true, Plural: true, Article: true})
	size := image.Pt(max(bold.Width(name), bold.Width(a.Text(number, engine.MaxPlayers)))+8, (widget.LineHeight+popupMargin)*2)
	a.openPopup(at, size, false, func(c *widget.Canvas, r image.Rectangle) {
		for n, text := range []string{name, a.Text(number, player+1)} {
			y := r.Min.Y + popupMargin + n*widget.LineHeight
			c.TextIn(image.Rect(r.Min.X, y, r.Max.X, y+widget.LineHeight), text, widget.Style{Bold: true, Align: 1})
		}
	})
}

// explainPlace tells the name, the number and the position of a planet.
func (a *App) explainPlace(planet uint16, at image.Point) {
	const caption, widestID, y, x, id = 598, 599, 601, 602, 603
	name, place := a.Game.PlanetName(planet), a.Game.Game.Positions[planet]
	labels := bold.Width(a.Text(caption))
	size := image.Pt(labels+8+max(widget.Style{}.Width(name), widget.Style{}.Width(a.Text(widestID))), (widget.LineHeight+2)*4)
	a.openPopup(at, size, false, func(c *widget.Canvas, r image.Rectangle) {
		labelled(c, r.Min.Add(image.Pt(labels+popupMargin, popupMargin)), []string{a.Text(caption), a.Text(id), a.Text(x), a.Text(y)},
			[]string{name, fmt.Sprint(planet + 1), fmt.Sprint(place.X), fmt.Sprint(place.Y)}, bold)
	})
}

// explainFleet lists the designs of a fleet, the number of ships and, of an own fleet, the damage.
func (a *App) explainFleet(f *engine.Fleet, at image.Point) {
	const shipName, damageCaption, widestDamage, none, gaps, nameLength = 597, 822, 1276, 605, 16, 9
	type line struct{ name, count, damage string }
	var lines []line
	own := f.Owner == a.Game.Player
	title := a.Text(shipName)[:nameLength]
	names, counts, damages := bold.Width(title), 0, 0
	for slot := range f.ShipCount {
		if f.Ships(slot) <= 0 {
			continue
		}
		l := line{name: a.Game.DesignName(f.Owner, slot), count: fmt.Sprint(f.Ships(slot))}
		names, counts = max(names, widget.Style{}.Width(l.name)), max(counts, widget.Style{}.Width(l.count))
		if own && f.Damage[slot] != 0 {
			l.damage = client.DamageText(f, slot)
			if f.Damage[slot]>>engine.FleetDamageShift != 0 {
				damages = widget.Style{}.Width(a.Text(widestDamage)) + popupMargin
			}
		}
		lines = append(lines, l)
	}
	size := image.Pt(damages+counts+names+gaps, widget.LineHeight*(len(lines)+1)+8)
	a.openPopup(at, size, false, func(c *widget.Canvas, r image.Rectangle) {
		if len(lines) == 0 {
			c.Text(r.Min.Add(image.Pt(popupMargin, popupMargin)), a.Text(none), bold)
			return
		}
		end, y := r.Max.X-popupMargin, r.Min.Y+popupMargin
		c.Text(image.Pt(r.Min.X+popupMargin, y), title, bold)
		textRight(c, end-damages, y, "#", bold)
		if damages != 0 {
			textRight(c, end, y, a.Text(damageCaption), bold)
			box(c, r.Min.X+popupMargin, r.Min.Y+widget.LineHeight+2, r.Dx()-8, 1, widget.Black)
		}
		for _, l := range lines {
			y += widget.LineHeight
			style := widget.Style{}
			if l.damage != "" {
				style.Color = red
			}
			c.Text(image.Pt(r.Min.X+popupMargin, y), l.name, style)
			textRight(c, end-damages, y, l.count, style)
			textRight(c, end, y, l.damage, style)
		}
	})
}

// explainText shows a text of the game in lines of a width.
func (a *App) explainText(text, width int, at image.Point) {
	words := a.Text(text)
	size := image.Pt(width+2*popupMargin, len(widget.Style{}.Wrap(words, width))*line+2*popupMargin)
	a.openPopup(at, size, false, func(c *widget.Canvas, r image.Rectangle) { c.TextBox(r.Inset(popupMargin), words, widget.Style{}) })
}
