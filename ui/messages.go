package ui

import (
	"fmt"
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// messageTurn is the key in Settings.Extra of the player and the turn that Settings.Message is about.
const messageTurn = "message_turn"

// messagePane shows the messages of the turn, one at a time, and lets the player write to others.
type messagePane struct {
	widget.Panel
	app        *App
	title      image.Rectangle
	text       image.Rectangle
	prev, goOn *widget.Button // goOn is Goto, View, Reply or Done
	next       *widget.Button
	remove     *widget.Button
	to         *widget.DropDown
	comment    *widget.TextField
	long       *widget.ScrollBar // of a message that is too long for the pane
	writing    bool
	n          int // the comment that is written
	icons      map[messageIcon]*ebiten.Image
	seen       string // the text that long scrolls
}

// messageIcon is a picture of the title line: its size and its rows in the two bitmaps.
type messageIcon struct{ width, height, picture, mask int }

var (
	iconCheck       = messageIcon{15, 14, 28, 0}
	iconNoCheck     = messageIcon{14, 12, 42, 14}
	iconMagnifier   = messageIcon{15, 15, 69, 41}
	iconMagnifierOn = messageIcon{15, 15, 54, 26}
	iconEnvelope    = messageIcon{15, 9, -1, 56} // only the mask, white on black
)

func newMessagePane(a *App) *messagePane {
	p := &messagePane{app: a, icons: map[messageIcon]*ebiten.Image{}}
	p.Color = widget.Face
	p.prev = widget.NewButton(image.Rectangle{}, "Prev", func() { p.step(false, a.mouse.Shift) })
	p.goOn = widget.NewButton(image.Rectangle{}, "Goto", p.pressGoto)
	p.next = widget.NewButton(image.Rectangle{}, "Next", func() { p.step(true, a.mouse.Shift) })
	p.remove = widget.NewButton(image.Rectangle{}, "Delete", func() {
		a.Game.StoreComment(p.n, 0, "")
		p.n = max(0, min(p.n-1, len(a.Game.Comments)))
		p.showComment()
		a.Refresh()
	})
	p.to = widget.NewDropDown(image.Rectangle{})
	p.comment = widget.NewTextField(image.Rectangle{}, "", client.MostCommentText)
	p.comment.Multiline = true
	p.long = &widget.ScrollBar{}
	p.Kids = []widget.Widget{p.prev, p.goOn, p.next, p.remove, p.to, p.comment, p.long}
	return p
}

const (
	messageMargin = 4
	messageIcons  = 48 // the room for them in the title line
)

func (p *messagePane) layout(r image.Rectangle) {
	const buttonLeft, buttonWidth, buttonHeight, textRight = 48, 44, line*3/2 - 1, 52
	p.Rect = r
	at := r.Min
	top := 2*line + 3
	for n, b := range [...]*widget.Button{p.prev, p.goOn, p.next} {
		corner := image.Pt(r.Max.X-buttonLeft, at.Y+top+n*(line*3/2+2))
		b.Rect = image.Rectangle{Min: corner, Max: corner.Add(image.Pt(buttonWidth, buttonHeight))}
	}
	p.title = image.Rect(at.X+messageMargin, at.Y+messageMargin, r.Max.X-messageMargin, at.Y+2*(line-2))
	p.text = image.Rect(at.X+messageMargin, at.Y+top, r.Max.X-textRight, r.Max.Y-messageMargin)
	const label, besideBox, deleteWidth, boxHeight, gap = 30, 84, 50, 21, 3
	in := p.text.Inset(messageMargin)
	p.to.Rect = image.Rect(in.Min.X+label, in.Min.Y, in.Min.X+label+in.Dx()-besideBox, in.Min.Y+boxHeight)
	p.remove.Rect = image.Rect(in.Max.X-deleteWidth, in.Min.Y, in.Max.X, in.Min.Y+buttonHeight)
	p.comment.Rect = image.Rect(in.Min.X, in.Min.Y+boxHeight+gap, in.Max.X, in.Max.Y)
	p.long.Rect = image.Rect(p.text.Max.X-widget.BarSize, p.text.Min.Y, p.text.Max.X, p.text.Max.Y)
}

// refresh brings the buttons up to date (update_message_controls).
func (p *messagePane) refresh() {
	c := p.app.Game
	if c == nil {
		p.writing = false
	}
	for _, b := range [...]*widget.Button{p.prev, p.goOn, p.next} {
		b.Hidden = c == nil
	}
	p.remove.Hidden, p.to.Hidden, p.comment.Hidden, p.long.Hidden = !p.writing, !p.writing, !p.writing, true
	switch {
	case c == nil:
	case p.writing:
		p.goOn.Text = "Done"
		p.prev.Disabled, p.goOn.Disabled, p.next.Disabled = p.n <= 0, false, false
	default:
		if !c.Filters() {
			c.ShowFiltered = false
		}
		target, _ := c.Goto()
		p.goOn.Text = "Goto"
		if c.ShowsComment() && c.Message < c.AllMessages() {
			p.goOn.Text = "Reply"
		} else if c.Views {
			p.goOn.Text = "View"
		}
		p.prev.Disabled, p.next.Disabled = c.PreviousMessage(0) < 0, c.NextMessage(0) < 0
		p.goOn.Disabled = !c.ShowsComment() && target == client.GotoNothing
		if text := c.MessageText(); text != p.seen {
			p.seen, p.long.Value = text, 0
		}
		lines, rows := len(p.lines()), (p.text.Dy()-2*messageMargin)/line
		p.long.Max, p.long.Page = max(0, lines-rows), max(1, rows)
		p.long.Value = min(p.long.Value, p.long.Max)
		p.long.Hidden = p.long.Max == 0
	}
}

// lines is the text of the message; one that is too long for the pane leaves room for the scroll bar.
func (p *messagePane) lines() []string {
	in := p.text.Inset(messageMargin)
	lines := bold.Wrap(p.seen, in.Dx())
	if len(lines) > in.Dy()/line {
		lines = bold.Wrap(p.seen, in.Dx()-widget.BarSize)
	}
	return lines
}

func (p *messagePane) Draw(c *widget.Canvas) {
	c.Fill(p.Rect, widget.Face)
	game := p.app.Game
	if game == nil {
		return
	}
	const commentTitle = 1288
	c = c.Clip(p.Rect)
	c.Frame(p.title, widget.Light, widget.Shadow)
	title := game.MessageTitle()
	if p.writing {
		title = p.app.Text(commentTitle, p.n+1, len(game.Comments))
	}
	letters := []rune(title)
	for len(letters) > 0 && bold.Width(string(letters)) > p.title.Dx()-messageIcons {
		letters = letters[:len(letters)-1]
	}
	c.TextIn(p.title, string(letters), widget.Style{Bold: true, Align: 1})
	p.drawIcons(c)
	c.Frame(p.text, widget.Shadow, widget.Light)
	in := p.text.Inset(messageMargin)
	if p.writing {
		textRight(c, in.Min.X+26, in.Min.Y, "To:", bold)
	} else {
		if game.Message < 0 && len(game.Messages) > 0 || game.ShownIsFiltered() {
			drawDiagonal(c, in, "FILTERED")
		}
		page := c.Clip(in)
		for n, text := range p.lines()[p.long.Value:] {
			page.Text(image.Pt(in.Min.X, in.Min.Y+n*line), text, bold)
		}
	}
	for _, kid := range p.Kids {
		if !kid.Common().Hidden {
			kid.Draw(c)
		}
	}
}

// drawDiagonal writes a white text from the lower left to the upper right corner, as large as it fits (draw_text_diagonal).
func drawDiagonal(c *widget.Canvas, r image.Rectangle, text string) {
	const least, leastFont, margin, linePercent = 10, 5, 8, 111
	if r.Dx() < least || r.Dy() < least {
		return
	}
	for size := max(r.Dx(), r.Dy()); size >= leastFont; size-- {
		high := size * linePercent / 100
		if high > r.Dy() {
			continue
		}
		style := widget.Style{Size: float64(size), Bold: true, Color: widget.White}
		style.Turn = math.Atan2(float64(r.Dy()-high), float64(r.Dx()))
		sin, cos := math.Sincos(style.Turn)
		wide, tall := float64(style.Width(text)), float64(high)
		width, height := int(sin*tall+cos*wide), int(cos*tall+sin*wide)
		if width+margin > r.Dx() || height+margin > r.Dy() {
			continue
		}
		c.Text(image.Pt(r.Min.X+(r.Dx()-width)/2, r.Max.Y+(height-r.Dy())/2-int(cos*tall)), text, style)
		return
	}
}

// icon puts a picture and its mask together: the mask is white, the black of the picture is black.
func (p *messagePane) icon(i messageIcon) *ebiten.Image {
	if img := p.icons[i]; img != nil {
		return img
	}
	sheets := p.app.main().scanner.sprites.bitmaps
	out := image.NewRGBA(image.Rect(0, 0, i.width, i.height))
	for y := range i.height {
		for x := range i.width {
			switch {
			case !isBlack(sheets["134"].At(x, i.mask+y)):
				out.Set(x, y, widget.White)
			case i.picture < 0 || isBlack(sheets["199"].At(x, i.picture+y)):
				out.Set(x, y, widget.Black)
			}
		}
	}
	p.icons[i] = ebiten.NewImageFromImage(out)
	return p.icons[i]
}

func (p *messagePane) drawIcons(c *widget.Canvas) {
	r, game := p.title, p.app.Game
	middle := func(height int) int { return (r.Dy()-height)/2 + r.Min.Y }
	draw := func(i messageIcon, x, y int) {
		at := image.Pt(x, y)
		c.Picture(p.icon(i), image.Rectangle{Min: at, Max: at.Add(image.Pt(i.width, i.height))})
	}
	if !p.writing && game.ShowsMessage() {
		y := middle(11)
		x := r.Min.X + y - r.Min.Y // as far from the left as from above
		if game.ShownIsFiltered() {
			draw(iconNoCheck, x-1, y)
		} else {
			draw(iconCheck, x, y-3)
		}
	}
	if !p.writing && game.Filters() {
		edge := r.Max.X - r.Dy() - 1
		box(c, edge, r.Min.Y, 1, r.Dy(), widget.Shadow)
		box(c, edge+1, r.Min.Y, 1, r.Dy(), widget.Light)
		icon := iconMagnifier
		if game.ShowFiltered {
			icon = iconMagnifierOn
		}
		y := middle(icon.height)
		draw(icon, y-r.Max.Y+r.Max.X, y)
	}
	if !p.app.forOnePerson() {
		x, y := r.Max.X-45, middle(7)
		box(c, x-1, y-1, iconEnvelope.width+2, iconEnvelope.height+2, widget.Black)
		draw(iconEnvelope, x, y)
	}
}

type messageSpot int

const (
	spotNothing    messageSpot = iota
	spotCheckMark              // hides the kind of the message
	spotMagnifier              // shows the hidden ones
	spotEnvelope               // to write
	envelopeInLine = 24        // its room
)

// spot is what is at a point of the title line (hit_test_message_window).
func (p *messagePane) spot(at image.Point) messageSpot {
	c := p.app.Game
	if c == nil || !at.In(p.title) {
		return spotNothing
	}
	height := p.title.Dy()
	switch magnifier := p.title.Max.X - height; {
	case at.X < p.title.Min.X+height && c.ShowsMessage() && !p.writing:
		return spotCheckMark
	case at.X >= magnifier && !p.writing:
		if c.Filters() {
			return spotMagnifier
		}
	case !p.app.forOnePerson() && at.X >= magnifier-envelopeInLine:
		return spotEnvelope
	}
	return spotNothing
}

func (p *messagePane) Handle(_ *widget.Stack, e widget.Event) bool {
	c := p.app.Game
	if e.Kind != widget.PointerDown || e.Right || c == nil {
		return false
	}
	switch p.spot(e.Pos) {
	case spotCheckMark:
		c.ToggleFilter()
	case spotMagnifier:
		c.ToggleShowFiltered()
	case spotEnvelope:
		p.toggleWriting()
	default:
		return true
	}
	p.app.Refresh()
	return true
}

// step goes to another message, or keeps the comment and goes to another one. far: to the first or last message.
func (p *messagePane) step(forward, far bool) {
	c := p.app.Game
	if p.writing {
		p.store(map[bool]int{true: 1, false: -1}[forward])
		p.showComment()
	} else {
		c.StepMessage(forward, far)
	}
	p.app.Refresh()
}

// store keeps the comment that is being written and goes to another one (store_edited_comment).
func (p *messagePane) store(step int) {
	c := p.app.Game
	text := p.comment.Text()
	before := len(c.Comments)
	c.StoreComment(p.n, uint16(max(0, p.to.Index)), text)
	if len(c.Comments) < before && p.n > 0 {
		p.n--
	}
	p.n = max(0, min(p.n+step, len(c.Comments)))
}

// showComment puts comment n, or an empty one, into the controls.
func (p *messagePane) showComment() {
	c := p.app.Game
	p.comment.SetText("")
	if p.n < len(c.Comments) {
		text, to := c.CommentText(p.n)
		p.comment.SetText(text)
		p.to.Choose(int(to))
	}
}

// toggleWriting starts or ends the writing of comments.
func (p *messagePane) toggleWriting() {
	c := p.app.Game
	if p.writing {
		p.store(0)
		p.writing = false
		p.app.Stack.SetFocus(nil)
		return
	}
	p.writing = true
	p.to.Rows = []string{"Everybody"}
	for player := range c.Game.Header.PlayerCount {
		p.to.Rows = append(p.to.Rows, c.PlayerName(player, client.NameForm{Start: true, Plural: true, Article: true}))
	}
	to := uint16(0)
	if c.ShowsComment() {
		p.n, to = c.Answer()
	}
	p.to.Index = int(to)
	p.n = min(p.n, len(c.Comments))
	p.showComment()
	p.refresh()
	p.app.Stack.SetFocus(p.comment)
}

// pressGoto is the button in the middle.
func (p *messagePane) pressGoto() {
	a, c := p.app, p.app.Game
	if p.writing || c.ShowsComment() {
		p.toggleWriting()
		a.Refresh()
		return
	}
	center := func(kind, id uint16) {
		a.main().show(kind, id)
		a.main().scanner.flash()
	}
	switch target, id := c.Goto(); target {
	case client.GotoPlanet:
		center(engine.ObjectPlanet, id)
		if c.GotoIsProduction() {
			if !c.Views {
				c.Views = true
			} else if c.HasPlanet() && c.ID == id {
				a.Command(CmdProduction)
			}
		}
	case client.GotoFleet:
		center(engine.ObjectFleet, id)
	case client.GotoMapObject:
		if object := c.Game.MapObjectByID(id); object != nil {
			c.SelectPlace(c.Nearest(engine.Point{X: object.X, Y: object.Y}, client.NearMapObjects), false)
			a.main().scanner.center(c.Place.At)
		}
	case client.GotoResearch:
		a.Command(CmdResearch)
	case client.GotoPart:
		if a.browse != nil {
			a.browse(engine.DesignSlot{Category: 1 << (id >> 8 & 15), Item: uint8(id)})
		}
	case client.GotoShipDesign:
		a.Command(CmdShipDesign)
	case client.GotoBattle:
		m := c.Messages[c.Message]
		c.SelectAt(m.Values[0], m.Values[1])
		a.main().scanner.center(c.Place.At)
		if c.Views {
			if battle := c.Battle(id); battle != nil {
				a.showBattle(battle)
			}
		}
		c.Views = true
	case client.GotoRelations:
		a.Command(CmdRelations)
	case client.GotoScore:
		a.Command(CmdScore)
	case client.GotoBattleList:
		if w := a.reports.open; w == nil || w.kind != client.ReportBattles {
			a.Command(CmdBattles)
		}
	}
	a.Refresh()
}

// key is for the arrows, Home, End and Enter.
func (p *messagePane) key(e widget.Event) bool {
	c := p.app.Game
	switch e.Key {
	case widget.KeyUp, widget.KeyDownArrow:
		p.step(e.Key == widget.KeyDownArrow, e.Shift)
	case widget.KeyHome, widget.KeyEnd:
		if p.writing {
			return false
		}
		c.StepMessage(e.Key == widget.KeyEnd, true)
		p.app.Refresh()
	case widget.KeyEnter:
		if !p.goOn.Disabled {
			p.pressGoto()
		}
	default:
		return false
	}
	return true
}

// loaded is called when a turn is on the screen: it goes back to the message that was shown when the player left this
// turn, and tells how many years there were.
func (a *App) loaded() {
	const yearsRead = 529
	c := a.Game
	if a.Settings.GameID == c.Game.Header.GameID && a.Settings.Message > 0 && a.Settings.Extra[messageTurn] == fmt.Sprint(c.Player, c.Game.Header.Turn) {
		c.StartAt(a.Settings.Message - 1)
		a.Refresh()
	}
	if c.Extras.Years > 1 && !c.Me().IsComputer() {
		a.Say(yearsRead, c.Extras.Years)
	}
	a.tutorialLoaded()
}
