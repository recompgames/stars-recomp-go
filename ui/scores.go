package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// The views of the dialog about the scores.
const (
	viewScores = iota
	viewConditions
	viewChart
	scoreViews
)

const (
	scoreChartKey = "report_chart" // in Settings.Extra
	scoreRowsY    = 88
	cellHeight    = 16 // of the font of 10 points
)

// scoreDialog shows the scores, the conditions of victory and the chart; a button goes from one to the next.
type scoreDialog struct {
	*widget.Dialog
	app      *App
	page     *area
	captions int // the width of the captions
	chart    int // the number that the chart shows
}

func (a *App) showScores() {
	s := &scoreDialog{Dialog: a.dialog("102"), app: a, chart: client.ScoreScore}
	fmt.Sscan(a.Settings.Extra[scoreChartKey], &s.chart)
	s.chart &= client.ScoreNumbers - 1
	s.page = &area{draw: s.draw, handle: s.click}
	behind(s.Dialog, s.page, over(pointerHot, s.inTitle))
	button(s.Dialog, switchView).OnClick = func() {
		a.scoreView = (a.scoreView + 1) % scoreViews
		s.place()
	}
	s.place()
	a.showAt(s.Dialog, scorePlace)
}

const switchView = 198

// halves is so many lines of one and a half times the height.
func halves(n int) int { return 3 * line * n / 2 }

// place gives the dialog the size and the title of the view (place_score_dialog).
func (s *scoreDialog) place() {
	const titles, longestScore, longestCondition, fewest = 1193, 433, 930, 4
	size, digit := image.Pt(600, 400), bold.Width("8")
	if s.app.scoreView != viewChart {
		columns := max(fewest, int(s.app.Game.Game.Header.PlayerCount))
		if s.app.scoreView == viewScores {
			s.captions = bold.Width(s.app.Text(longestScore)) + 8
			size.X = 5 * columns * digit
		} else {
			s.captions = bold.Width(s.app.Text(longestCondition)) + 6*digit
			for row := range client.ConditionRows {
				pieces, _ := s.app.Game.ConditionLine(row)
				s.captions = max(s.captions, widthOf(pieces)+8) // the letters are wider than those of the original
			}
			size.X = halves(columns)
		}
		size = image.Pt(size.X+s.captions+8, 33*line/2+scoreRowsY)
	}
	body := s.Body()
	s.Rect.Max = s.Rect.Max.Add(size.Sub(body.Size()))
	s.page.Rect = s.Body()
	next, done := button(s.Dialog, switchView), s.Cancel
	width := next.Rect.Dx()
	gap := (size.X - 3*width) / 4 // the third button was for help
	y := body.Min.Y + size.Y - 4 - next.Rect.Dy()
	next.Rect = next.Rect.Add(image.Pt(body.Min.X+gap, y).Sub(next.Rect.Min))
	done.Rect = done.Rect.Add(image.Pt(body.Min.X+2*gap+width, y).Sub(done.Rect.Min))
	s.Title = s.app.Text(titles + s.app.scoreView)
}

func (s *scoreDialog) draw(c *widget.Canvas, r image.Rectangle) {
	switch s.app.scoreView {
	case viewScores:
		s.drawScores(c, r.Min)
	case viewConditions:
		s.drawConditions(c, r.Min)
	default:
		s.drawChart(c, r)
	}
}

// drawNames writes the names of the players, slanting, above their columns.
func (s *scoreDialog) drawNames(c *widget.Canvas, at image.Point, x, step int) {
	const namesY, sine = 84, 0.7071135624381276
	game := s.app.Game
	for player := range int(game.Game.Header.PlayerCount) {
		name := game.PlayerName(uint16(player), client.NameForm{Start: true, Plural: true, Article: true})
		along := int(float64(bold.Width(name)) * sine)
		style := widget.Style{Bold: true, Turn: -math.Pi / 4}
		if game.IsOut(player) {
			style.Color = widget.Shadow
		} else if game.IsWinner(player) {
			style.Color = blue
		}
		c.Text(at.Add(image.Pt(halves(1)-along+x+player*step, namesY-line/2-along)), name, style)
	}
}

func columnLine(c *widget.Canvas, at image.Point, x, halfLines int) {
	box(c, at.X+x, at.Y+scoreRowsY-line/4, 1, line*halfLines/2+1, widget.Shadow)
}

func (s *scoreDialog) rowLine(c *widget.Canvas, at image.Point, y, width int) {
	box(c, at.X+s.captions+4, at.Y+y-line/4, width, 1, widget.Shadow)
}

// drawScores is the table with the numbers of the players, the best ones in blue (draw_score_sheet).
func (s *scoreDialog) drawScores(c *widget.Canvas, at image.Point) {
	const digits, halfLines = 5, 27
	game := s.app.Game
	players, step := int(game.Game.Header.PlayerCount), digits*bold.Width("8")
	s.drawNames(c, at, (step-halves(1))/2+s.captions, step)
	for n := range players + 1 {
		columnLine(c, at, s.captions+4+n*step, halfLines)
	}
	for row := range client.ScoreRows {
		y := scoreRowsY + row*halves(1)
		s.rowLine(c, at, y, step*players)
		textRight(c, at.X+s.captions, at.Y+y, game.ScoreCaption(row), bold)
		for player := range players {
			number := game.SheetNumber(player, row)
			if number < 0 || game.IsOut(player) {
				continue
			}
			style := widget.Style{Bold: true}
			if number == game.BestScore(row) {
				style.Color = blue
			}
			textRight(c, at.X+s.captions+2+(player+1)*step, at.Y+y, engine.FormatShort(number), style)
		}
	}
	s.rowLine(c, at, scoreRowsY+client.ScoreRows*halves(1), step*players)
}

const pieceGap = 4

func widthOf(line []client.TextPiece) (width int) {
	for _, p := range line {
		width += bold.Width(p.Text)
		if p.Gap {
			width += pieceGap
		}
	}
	return width
}

// drawConditions tells which conditions of victory there are and which of them each player meets
// (draw_victory_conditions_sheet).
func (s *scoreDialog) drawConditions(c *widget.Canvas, at image.Point) {
	const halfLines, markHeight, rows = 21, 12, client.ConditionRows + 2
	game, players, step := s.app.Game, int(s.app.Game.Game.Header.PlayerCount), halves(1)
	s.drawNames(c, at, s.captions, step)
	mark := image.Pt((step-markHeight)/2, (step-11)/2-line/4+scoreRowsY)
	for player := range players {
		x := s.captions + 4 + player*step
		columnLine(c, at, x, halfLines)
		for row := range client.ConditionRows {
			met, counts := game.Meets(player, row)
			if !met {
				continue
			}
			col := widget.Black
			if game.IsOut(player) || !counts {
				col = widget.Shadow
			} else if game.IsWinner(player) {
				col = blue
			}
			s.app.main().scanner.sprites.draw(c, sprite{size: image.Pt(14, markHeight), bitmap: "199", color: col}, at.Add(mark).Add(image.Pt(x, halves(row))))
		}
	}
	columnLine(c, at, s.captions+4+players*step, halfLines)
	y := scoreRowsY
	for row := range rows {
		const left = 8
		pieces, off := game.ConditionLine(row)
		x, style := left, widget.Style{Bold: true}
		if row < client.ConditionRows {
			x = s.captions - widthOf(pieces)
		}
		if off {
			style.Color = widget.Shadow
		}
		if row <= client.ConditionRows {
			s.rowLine(c, at, y, halves(players))
		}
		if row == client.ConditionRows {
			y += line / 2
		}
		for _, p := range pieces {
			if p.Gap {
				x += pieceGap
			}
			c.Text(at.Add(image.Pt(x, y)), p.Text, style)
			x += bold.Width(p.Text)
		}
		y += halves(1)
	}
}

// chartField is where the curves are.
func chartField(body image.Rectangle) image.Rectangle {
	const margin, linesBelow = 48, 4
	return image.Rect(body.Min.X+margin, body.Min.Y+cellHeight+line, body.Max.X-margin, body.Max.Y-linesBelow*line)
}

// curveColor is that of a player, white for the own one.
func (s *scoreDialog) curveColor(player int) color.RGBA {
	if player == int(s.app.Game.Player) {
		return widget.White
	}
	return playerColors[player]
}

// drawChart draws a number over the last hundred years, with a curve for each player (draw_score_chart).
func (s *scoreDialog) drawChart(c *widget.Canvas, body image.Rectangle) {
	const markerLeft, titleSize = 15, 13.0
	game, field := s.app.Game, chartField(body)
	title := image.Rect(field.Min.X, body.Min.Y+line/2, field.Max.X, body.Min.Y+line/2+cellHeight)
	c.TextIn(title, game.ChartTitle(s.chart), widget.Style{Size: titleSize, Bold: true, Align: 1})
	diamond(c, image.Rect(body.Min.X+markerLeft, title.Min.Y, body.Min.X+markerLeft+cellHeight, title.Max.Y))
	c.Frame(field, widget.Shadow, widget.Light)
	c.Frame(field.Inset(1), widget.Shadow, widget.Light)
	in := field.Inset(2)
	c.Fill(in, widget.Black)

	chart := game.Chart(s.chart)
	if steps := chart.Years / chart.Step; steps > 0 {
		for n := range steps + 1 {
			x, year := in.Min.X+n*in.Dx()/steps, fmt.Sprint(chart.FirstTurn+n*chart.Step+client.FirstYear)
			c.Text(image.Pt(x-bold.Width(year)/2, in.Max.Y+6), year, bold)
			if n > 0 && n < steps {
				box(c, x, in.Min.Y-2, 1, in.Dy()+4, widget.Shadow)
			}
		}
	}
	if chart.Most < 0 {
		return
	}
	height := func(value int32) int { return in.Max.Y - int(int32(in.Dy())*value/chart.Most) }
	for number := chart.MostStep; number < chart.Most; number += chart.MostStep {
		y := height(number)
		if y < in.Min.Y+line/2 {
			break
		}
		textRight(c, in.Min.X-6, y-line/2, fmt.Sprint(number), bold)
		box(c, in.Min.X-2, y, in.Dx()+4, 1, widget.Shadow)
	}
	y := in.Min.Y + 6
	for player := range engine.MaxPlayers {
		curve, known := chart.Curves[player]
		if !known {
			continue
		}
		col := s.curveColor(player)
		c.Text(image.Pt(in.Min.X+6, y), game.PlayerName(uint16(player), client.NameForm{Start: true, Plural: true}), widget.Style{Bold: true, Color: col})
		y += line
		var last image.Point
		for n, p := range curve {
			at := image.Pt(in.Min.X+p.Turn*in.Dx()/max(1, chart.Years), height(p.Value))
			if n > 0 {
				c.Line(last, at, 1, col)
			}
			last = at
		}
		if len(curve) == 1 {
			box(c, last.X, last.Y, 1, 1, col)
		}
	}
}

// click opens the menu of the title of the chart: which number it shows.
// inTitle tells whether a place is in the title of the chart.
func (s *scoreDialog) inTitle(at image.Point) bool {
	y := at.Y - s.page.Rect.Min.Y
	return s.app.scoreView == viewChart && at.In(s.page.Rect) && y > 2 && y < cellHeight+line-2
}

func (s *scoreDialog) click(_ *widget.Stack, e widget.Event) bool {
	if e.Kind != widget.PointerDown || !s.inTitle(e.Pos) {
		return false
	}
	var items []widget.MenuItem
	for n := range client.ScoreNumbers {
		items = append(items, widget.MenuItem{Text: noMnemonic(s.app.Game.ChartTitle(n)), Checked: n == s.chart, Action: func() {
			s.chart = n
			s.app.setExtra(scoreChartKey, fmt.Sprint(n))
			s.app.SaveSettings()
		}})
	}
	widget.OpenMenu(s.app.Stack, e.Pos, items)
	return true
}
