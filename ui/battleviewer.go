package ui

import (
	"image"
	"strconv"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	boardEdge   = 8 // of the frame of the board
	firstSquare = 10
	boardSide   = 10 // squares
	squareGap   = 3
)

// battleViewer plays the recording of a battle.
type battleViewer struct {
	*widget.Dialog
	*client.Battle
	app   *App
	page  *area
	cell  int // the side of a square
	board int // the side of the board

	playing     bool
	next        time.Time // of the step when it plays
	lastForward int       // the size of the steps that the timer goes, after the button for forward

	started time.Time // of the torpedoes that fly
}

func (a *App) showBattle(b *client.Battle) {
	const small, large, below = 32, 64, 24 + 13 + 8
	v := &battleViewer{Dialog: a.dialog("160"), Battle: b, app: a, cell: small, lastForward: 1}
	if edges := v.Rect.Size().Sub(v.Body().Size()); a.Stack.Size.X >= 673+textWidth+edges.X && a.Stack.Size.Y >= 673+below+edges.Y {
		v.cell = large
	}
	v.board = boardSide*(v.cell+squareGap) + squareGap
	v.page = &area{draw: v.draw, handle: v.click}
	v.place()
	x := v.Body().Min.X + v.board + textLeft + bold.Width(v.speedText())
	y := v.Body().Min.Y + line + speedGap
	const arrow = 14
	slower := newArrow(image.Rect(x, y, x+arrow, y+arrow), true, -1, func() { v.changeSpeed(-1) })
	faster := newArrow(slower.Rect.Add(image.Pt(arrow, 0)), true, 1, func() { v.changeSpeed(1) })
	behind(v.Dialog, v.page, slower, faster, &viewerClock{v: v}, over(pointerHot, v.overBoard))
	for n, press := range [...]func(steps int){
		func(int) { v.goTo(-1, false) },
		func(steps int) { v.goTo(max(-1, v.Phase-steps), false) },
		func(int) {
			v.next = time.Now().Add(v.wait(570))
			v.playing = true
			v.goTo(v.Phase+1, true)
		},
		func(steps int) {
			v.lastForward = steps
			v.goTo(v.Phase+steps, true)
		},
		func(int) { v.goTo(v.LastPhase, false) },
	} {
		button(v.Dialog, firstStepButton+n).OnClick = func() {
			wasPlaying := v.playing
			v.playing = false
			if wasPlaying && n == playButton {
				return
			}
			steps := 1
			switch {
			case a.mouse.Ctrl:
				steps = 100
			case a.mouse.Shift:
				steps = 10
			}
			v.lastForward = 1
			press(steps)
		}
	}
	done := func() {
		a.Stack.Close(v.Dialog)
		a.tutorialLooked()
	}
	button(v.Dialog, widget.IDOK).OnClick = done
	v.OnEscape = done
	a.showAt(v.Dialog, battlePlace)
	v.enable()
}

const (
	textWidth       = 250 // beside the board
	textLeft        = 14
	speedGap        = 12
	firstStepButton = 161
	playButton      = 2 // the third one
	fastest         = 4
)

// place gives the dialog the size of the board with the texts beside it and the buttons below it.
func (v *battleViewer) place() {
	const buttonTop, belowButtons, spacing, buttons = 16, 8, 8, 7
	body := v.Body()
	height := button(v.Dialog, widget.IDOK).Rect.Dy()
	size := image.Pt(v.board+textWidth, v.board+buttonTop+height+belowButtons)
	v.Rect.Max = v.Rect.Max.Add(size.Sub(body.Size()))
	v.page.Rect = v.Body()
	for n, id := range [...]int{161, 162, 163, 164, 165, widget.IDOK} {
		r := &button(v.Dialog, id).Rect
		at := image.Pt(r.Min.X, body.Min.Y+v.board+buttonTop)
		if v.cell == 64 {
			at.X = body.Min.X + (r.Dx()+spacing)*n - r.Dx()*buttons/2 + v.board/2 - buttonTop
		}
		*r = r.Add(at.Sub(r.Min))
	}
}

// speed is that of the settings, 0 to 4.
func (v *battleViewer) speed() int { return max(0, min(v.app.Settings.VCRSpeed, fastest)) }

func (v *battleViewer) speedText() string {
	const speed = 1252
	return v.app.Text(speed, v.speed()+1)
}

// wait is the time from one step to the next one; one below 0 is as fast as the screen.
func (v *battleViewer) wait(slowest int) time.Duration {
	const faster = 120
	return time.Duration(slowest-v.speed()*faster) * time.Millisecond
}

func (v *battleViewer) changeSpeed(by int) {
	v.app.Settings.VCRSpeed = max(0, min(v.speed()+by, fastest))
	v.app.SaveSettings()
	if v.playing {
		v.next = time.Now().Add(v.wait(470))
	}
}

// goTo shows a phase. With shots the torpedoes of its step fly, unless it goes as fast as it can.
func (v *battleViewer) goTo(phase int, shots bool) {
	v.Play(min(phase, v.LastPhase))
	v.started = time.Time{}
	if shots && v.speed() < fastest {
		v.started = time.Now()
	}
	v.enable()
}

// enable is enable_battle_buttons: which buttons can be used, and which one has the focus.
func (v *battleViewer) enable() {
	for n := range 5 {
		button(v.Dialog, firstStepButton+n).Disabled = n < playButton && v.Phase < 0 || n >= playButton && v.Phase >= v.LastPhase
	}
	switch { // so that Enter or the space bar plays, and then closes
	case v.Phase < 0:
		v.app.Stack.SetFocus(button(v.Dialog, firstStepButton+playButton))
	case v.Phase >= v.LastPhase:
		v.app.Stack.SetFocus(button(v.Dialog, widget.IDOK))
	}
}

// overBoard is set_board_cursor.
func (v *battleViewer) overBoard(at image.Point) bool {
	const end = 38
	at = at.Sub(v.page.Rect.Min)
	last := v.cell*boardSide + end
	return at.X > boardEdge && at.X < last && at.Y >= boardEdge && at.Y < last
}

// viewerClock goes on while the battle plays.
type viewerClock struct {
	widget.Base
	v *battleViewer
}

func (*viewerClock) Draw(*widget.Canvas) {}

func (k *viewerClock) Tick(*widget.Stack) {
	v := k.v
	if !v.playing || time.Now().Before(v.next) || v.flying() {
		return
	}
	if v.Phase >= v.LastPhase {
		v.playing = false
		return
	}
	v.next = time.Now().Add(v.wait(570))
	v.goTo(v.Phase+v.lastForward, true)
}

func (v *battleViewer) draw(c *widget.Canvas, r image.Rectangle) {
	v.drawFrame(c, r.Min)
	v.drawTexts(c, r.Min)
	for square := range boardSide * boardSide {
		v.drawSquare(c, r.Min, square%boardSide, square/boardSide)
	}
	v.drawShots(c, r.Min)
}

// drawFrame draws the edge of the board and the lines between its squares.
func (v *battleViewer) drawFrame(c *widget.Canvas, at image.Point) {
	r := image.Rect(boardEdge, boardEdge, boardEdge+v.board, boardEdge+v.board).Add(at)
	c.Frame(r, widget.Shadow, widget.Light)
	c.Frame(r.Inset(1), widget.Shadow, widget.Light)
	for n := 1; n < boardSide; n++ {
		p := (v.cell+squareGap)*n + boardEdge + 1
		box(c, at.X+p, at.Y+firstSquare, 1, v.board-4, widget.Shadow)
		box(c, at.X+firstSquare, at.Y+p, v.board-4, 1, widget.Shadow)
	}
}

func (v *battleViewer) corner(column, row int) image.Point {
	return image.Pt((v.cell+squareGap)*column+firstSquare, (v.cell+squareGap)*row+firstSquare)
}

func (v *battleViewer) drawSquare(c *widget.Canvas, at image.Point, column, row int) {
	const mostShips = 32767
	square := uint8(row<<4 | column)
	p := at.Add(v.corner(column, row))
	box(c, p.X, p.Y, v.cell+2, v.cell+2, widget.Black)
	if all := v.At(square); all.Design != nil {
		inside := p.Add(image.Pt(1, 1))
		v.app.Assets.drawStacks(c, inside, all.Design.Picture, int(v.app.Game.Game.Players[all.Owner].Picture()), all.Stacks, int(min(all.Ships, mostShips)), v.cell < 64)
	}
	marked := v.Selected < 0 && square == v.Square
	if v.Selected >= 0 {
		t := &v.Stacks[v.Selected]
		marked = t.Square == square && t.ShipCount != 0
	}
	if marked {
		length := v.cell + 1
		box(c, p.X, p.Y, length, 2, darkBlue)
		box(c, p.X, p.Y, 2, length, darkBlue)
		box(c, p.X, p.Y+v.cell, length, 2, darkBlue)
		box(c, p.X+v.cell, p.Y, 2, length, darkBlue)
	}
}

// drawStacks draws the ships of a square with the emblem of their owner. A small picture has a plus sign for each
// other kind, a large one has the number of kinds and of ships.
func (a *Assets) drawStacks(c *widget.Canvas, p image.Point, picture uint16, emblem, kinds, ships int, small bool) {
	size, emblems, emblemSize := 64, "80", 16
	if small {
		size, emblems, emblemSize = 32, "79", 8
	}
	a.drawShip(c, p, picture, small)
	a.part(c, emblems, square(emblemSize, emblem&7, 3-emblem>>3&7), p.Add(image.Pt(0, size-emblemSize)))
	if small {
		plusSigns(c, p, kinds, size, 5, 1)
		return
	}
	white := widget.Style{Size: 9, Color: widget.White}
	if kinds > 1 {
		c.Text(p.Add(image.Pt(1, 1)), strconv.Itoa(kinds), white)
	}
	if ships > 1 {
		textRight(c, p.X+size-1, p.Y+1, strconv.Itoa(ships), white)
	}
}

// ---- the texts

func (v *battleViewer) drawTexts(c *widget.Canvas, at image.Point) {
	const phase, selection, selectionTop, stepGap = 1251, 1171, 200, 4
	x, y := at.X+v.board+textLeft, at.Y+boardEdge
	c.Text(image.Pt(x, y), v.app.Text(phase, v.Phase+2, v.LastPhase+2, v.Round+1, v.LastRound+1), bold)
	y = at.Y + line + speedGap
	c.Text(image.Pt(x, y), v.speedText(), bold)
	if v.Phase >= 0 {
		y += line + stepGap
		for _, l := range v.StepText() {
			style := widget.Style{Bold: true}
			switch l.Color {
			case client.SelectedLine:
				style.Color = darkBlue
			case client.DamageLine:
				style.Color = darkRed
			}
			c.Text(image.Pt(x, y), l.Text, style)
			y += line
		}
	}
	y = at.Y + selectionTop
	c.Text(image.Pt(x, y), v.app.Text(selection, v.Square&15, v.Square>>4), bold)
	if v.Selected < 0 {
		return
	}
	t := v.SelectedText()
	y += line
	c.Text(image.Pt(x, y), t.Owner, bold)
	y += line
	c.Text(image.Pt(x, y), t.Ships, widget.Style{Bold: true, Color: darkBlue})
	y += line
	if t.Dead != "" {
		c.Text(image.Pt(x, y), t.Dead, bold)
		y += 5 * line
	} else {
		half := (textWidth - textLeft) / 2
		for n := range max(len(t.Left), len(t.Right)) {
			if n < len(t.Left) {
				c.Text(image.Pt(x, y), t.Left[n], bold)
			}
			if n < len(t.Right) {
				style := widget.Style{Bold: true}
				if n == 1 && t.Damaged {
					style.Color = darkRed
				}
				c.Text(image.Pt(x+half, y), t.Right[n], style)
			}
			y += line
		}
		for _, text := range t.Orders {
			c.Text(image.Pt(x, y), text, bold)
			y += line
		}
	}
	r := image.Rect(x, y+4, x+line+4, y+line+8)
	c.Raised(r)
	c.TextIn(r, "?", widget.Style{Bold: true, Align: 1})
}

// click selects a stack: the left button the next one of a square, the right one from a menu. A click on the texts
// of the selected stack shows its design.
func (v *battleViewer) click(s *widget.Stack, e widget.Event) bool {
	const descriptionRow = 2
	if e.Kind != widget.PointerDown {
		return false
	}
	at := e.Pos.Sub(v.page.Rect.Min).Sub(image.Pt(boardEdge, boardEdge))
	if at.X < 0 || at.Y < 0 {
		return false
	}
	column, row := at.X/(v.cell+squareGap), at.Y/(v.cell+squareGap)
	if row >= boardSide {
		return false
	}
	if column >= boardSide {
		if row >= descriptionRow && v.Selected >= 0 {
			t := &v.Stacks[v.Selected]
			after := v.After(v.Selected)
			shields := uint32(max(0, int32(t.Shields)-int32(after.Shields))) * uint32(after.Ships)
			v.app.explain(subject{Kind: subjectDesign, Player: uint16(t.Owner), Design: v.Design(t), Starbase: t.Kind == client.StackStarbase,
				Ships: after.Ships, Damage: after.Damage, Token: &tokenStrength{t.Mass, uint32(after.Armor), shields}}, e.Pos)
		}
		return true
	}
	square := uint8(row<<4 | column)
	if !e.Right {
		v.SelectNext(square)
		return true
	}
	var items []widget.MenuItem
	stacks, names := v.StacksAt(square)
	for n, stack := range stacks {
		items = append(items, widget.MenuItem{Text: noMnemonic(names[n]), Checked: stack == v.Selected, Action: func() { v.Square, v.Selected = square, stack }})
	}
	if len(items) > 0 {
		widget.OpenMenu(s, e.Pos, items)
	}
	return true
}

// ---- the shots

// shot is all that one stack gets from the attacker in a row.
type shot struct {
	target  uint8
	effects uint8
}

func (v *battleViewer) shots() (all []shot) {
	step := v.Step()
	if step == nil {
		return nil
	}
	for n, hit := range step.Hits {
		if n == 0 || hit.Stack != step.Hits[n-1].Stack {
			all = append(all, shot{target: hit.Stack})
		}
		all[len(all)-1].effects |= hit.Effects
	}
	return all
}

func squareOf(t *engine.BattleToken) image.Point { return image.Pt(int(t.Square&15), int(t.Square>>4)) }

func (v *battleViewer) middle(square image.Point) image.Point {
	return v.corner(square.X, square.Y).Add(image.Pt(v.cell/2+1, v.cell/2+1))
}

// muzzles are where the two beams and the torpedoes of a stack start, for the way from the target to it in squares.
func (v *battleViewer) muzzles(from, way image.Point) (beams [2]image.Point, torpedo image.Point) {
	third := v.cell / 3
	left, right := from.Sub(image.Pt(third, 0)), from.Add(image.Pt(third, 0))
	up, down := from.Sub(image.Pt(0, third)), from.Add(image.Pt(0, third))
	towardX, towardY := right, down
	if way.X > 0 {
		towardX = left
	}
	if way.Y > 0 {
		towardY = up
	}
	littleLean := func(along, across int) bool {
		return across == 0 || (across == 1 || across == -1) && max(along, -along) > 2
	}
	switch {
	case littleLean(way.Y, way.X):
		return [2]image.Point{right, left}, towardY
	case littleLean(way.X, way.Y):
		return [2]image.Point{up, down}, towardX
	}
	return [2]image.Point{towardY, towardX}, image.Pt(towardX.X, towardY.Y)
}

// flight is how many pictures the torpedoes of a shot have; 0 is none.
func (v *battleViewer) flight(s shot) int {
	const picturesPerSquare = 8
	way := v.way(s)
	if s.effects&client.HitTorpedo == 0 {
		return 0
	}
	return max(way.X, -way.X, way.Y, -way.Y) * picturesPerSquare
}

// way goes from the target to the attacker, in squares.
func (v *battleViewer) way(s shot) image.Point {
	return squareOf(&v.Stacks[v.Step().Stack]).Sub(squareOf(&v.Stacks[s.target]))
}

// picture is how many pictures of torpedoes there have been since the step began.
func (v *battleViewer) picture() int {
	const slowest, faster = 35, 10
	return int(time.Since(v.started) / (time.Duration(slowest-faster*v.speed()) * time.Millisecond))
}

// flying tells whether there are still torpedoes on their way.
func (v *battleViewer) flying() bool {
	if v.started.IsZero() || v.speed() >= fastest {
		return false
	}
	all := 0
	for _, s := range v.shots() {
		all += v.flight(s)
	}
	return v.picture() < all
}

// drawShots draws the beams and torpedoes of the shown step, and then a mark on each stack that was hit.
func (v *battleViewer) drawShots(c *widget.Canvas, at image.Point) {
	const half = 16
	icon := func(p image.Point, name string) {
		if img := v.app.Assets.Icon(name); img != nil {
			c.Picture(img, image.Rect(-half, -half, half, half).Add(at).Add(p))
		}
	}
	flying, picture := v.flying(), 0
	if flying {
		picture = v.picture()
	}
	for _, s := range v.shots() {
		way := v.way(s)
		if way == (image.Point{}) {
			continue
		}
		from, to := v.middle(squareOf(&v.Stacks[v.Step().Stack])), v.middle(squareOf(&v.Stacks[s.target]))
		beams, torpedo := v.muzzles(from, way)
		if s.effects&(client.HitBeam|client.HitBlueBeam) != 0 {
			color := red
			if s.effects&client.HitBlueBeam != 0 {
				color = blue
			}
			for _, muzzle := range beams {
				c.Line(at.Add(muzzle), at.Add(to), 1, color)
			}
			icon(to, "BANG1ICO")
		}
		pictures := v.flight(s)
		if pictures == 0 {
			continue
		}
		if flying && picture < pictures {
			n := max(0, picture-1) // the first two are at the same place
			p := image.Pt(torpedo.X-(torpedo.X-to.X)*n/pictures, torpedo.Y-(torpedo.Y-to.Y)*n/pictures)
			icon(p, "TORP"+strconv.Itoa(picture&3+1)+"ICO")
			return
		}
		picture -= pictures
		if s.effects&client.HitAllDeflected == 0 {
			icon(to, "BANG2ICO")
		}
	}
	if step := v.Step(); step != nil {
		for _, hit := range step.Hits {
			name := "BANG1ICO"
			if hit.Killed != 0 {
				name = "BANG3ICO"
			}
			icon(v.middle(squareOf(&v.Stacks[hit.Stack])), name)
		}
	}
}
