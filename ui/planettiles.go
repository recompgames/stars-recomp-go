package ui

import (
	"fmt"
	"image"
	"image/color"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const notAvailable = 1243

func (p *commandPane) mineralsTile() *tile {
	const title, minesText, kilotonsText, starred = 784, 785, 875, 735
	a := p.app
	return &tile{
		letter: 'B', open: true, height: 6*line + 5,
		title:  func() string { return a.Text(title) },
		layout: func(image.Rectangle) {},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			g, planet, y := a.Game, &a.Game.Planet, r.Min.Y
			for n := range engine.Minerals {
				c.Text(image.Pt(r.Min.X, y), cargoNames[n], widget.Style{Bold: true, Color: cargoColors[n]})
				textRight(c, r.Max.X, y, a.Text(kilotonsText, planet.SurfaceCargo[n]), widget.Style{})
				y += line
			}
			divide(c, r, y)
			y++
			mines := a.Text(countOfText, planet.Mines(), g.Game.MaxMines(planet, g.Player, false))
			factories := a.Text(countOfText, planet.Factories(), g.Game.MaxFactories(planet, g.Player, false))
			if g.Me().LivesInStarbases() {
				mines, factories = a.Text(starred, g.Game.OperatedMines(planet)), a.Text(notAvailable)
			}
			value(c, r, y, a.Text(minesText), mines, nil)
			value(c, r, y+line, a.Text(minesText+1), factories, nil)
		},
		click: func(e widget.Event, r image.Rectangle) bool {
			about := subject{Kind: subjectMineral, Planet: a.Game.ID, Index: inLine(e, r.Min.Y, engine.Minerals)}
			if about.Index < 0 {
				about.Kind, about.Index = subjectInstallations, inLine(e, r.Min.Y+engine.Minerals*line+1, 2)
			}
			if !e.Right && about.Index >= 0 {
				p.explain(about, e.Pos)
			}
			return true
		},
	}
}

func (p *commandPane) statusTile() *tile {
	const (
		title, population, resources, scannerType, scannerRange = 888, 788, 787, 789, 790
		defenses, defenseType, coverage, percent                = 794, 795, 796, 895
		twoRanges, longRange, shortRange, organic, starbasesSee = 791, 792, 793, 1246, 1247
		rows                                                    = 7
	)
	a := p.app
	// the lines of the tile; after 2 and 4 of them there is a line across
	row := func(r image.Rectangle, n int) int {
		y := r.Min.Y + n*line
		if n >= 2 {
			y++
		}
		if n >= 4 {
			y++
		}
		return y
	}
	return &tile{
		letter: 'E', open: true, height: 8*line + 6,
		title:  func() string { return a.Text(title) },
		layout: func(image.Rectangle) {},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			g, planet := a.Game, &a.Game.Planet
			none, starbases := a.Text(noneText), g.Me().LivesInStarbases()
			kept, all := g.KeptResources(planet)
			values := [rows]string{
				client.Commas(int64(planet.SurfaceCargo[engine.CargoColonists]) * 100),
				a.Text(countOfText, kept, all),
				none, none, none, none, none,
			}
			if starbases {
				values[2] = a.Text(organic)
				values[4], values[5], values[6] = a.Text(notAvailable), a.Text(notAvailable), a.Text(notAvailable)
			} else {
				values[4] = a.Text(countOfText, planet.Defenses(), g.Game.MaxDefenses(planet, g.Player, false))
				if item, ok := g.Game.BestDefense(g.Player); ok {
					values[5] = g.PartName(engine.PartsPlanetary, item)
				}
				if leaks, _ := g.Game.PlanetDefenseLeaks(planet); leaks < 1 {
					covered := 1 - leaks
					whole := int(100 * covered)
					values[6] = fmt.Sprintf("%d.%02d%%", whole, int((float64(covered)-float64(whole)*0.01)*10000))
				}
			}
			if starbases || planet.Scanner() != engine.PlanetNoScanner {
				if !starbases {
					values[2] = g.PartName(engine.PartsPlanetary, g.Game.BestPlanetScanner(g.Player))
				}
				normal, inside := g.Game.PlanetScannerRange(planet)
				switch {
				case inside > 0:
					values[3] = a.Text(twoRanges, inside, normal)
				case normal > 0 && normal < 100:
					values[3] = a.Text(longRange, normal)
				case normal > 0:
					values[3] = a.Text(shortRange, normal)
				}
			}
			for n, caption := range [rows]int{population, resources, scannerType, scannerRange, defenses, defenseType, coverage} {
				value(c, r, row(r, n), a.Text(caption), values[n], nil)
			}
			divide(c, r, row(r, 2)-1)
			divide(c, r, row(r, 4)-1)
		},
		click: func(e widget.Event, r image.Rectangle) bool {
			g, planet := a.Game, &a.Game.Planet
			about := subject{Planet: planet.ID}
			switch y := e.Pos.Y; {
			case e.Right || y >= row(r, rows):
				return true
			case y < row(r, 1):
				about.Kind = subjectColonists
			case y < row(r, 2)-1:
				about.Kind = subjectResources
			case y < row(r, 4)-1 && g.Me().LivesInStarbases():
				about.Kind, about.Text = subjectText, a.Text(starbasesSee)
			case y < row(r, 4)-1:
				if planet.Scanner() == engine.PlanetNoScanner {
					return true
				}
				about.Kind, about.Part = subjectPart, engine.DesignSlot{Category: engine.PartsPlanetary, Item: g.Game.BestPlanetScanner(g.Player)}
			default:
				if planet.Defenses() == 0 {
					return true
				}
				item, _ := g.Game.BestDefense(g.Player)
				about.Kind, about.Part = subjectPart, engine.DesignSlot{Category: engine.PartsPlanetary, Item: item}
			}
			p.explain(about, e.Pos)
			return true
		},
	}
}

// aimName is the planet in a word of the kind of DriverTarget.
func (a *App) aimName(target uint16) string {
	if target &= engine.TargetPlanetMask; target != 0 {
		return a.Game.PlanetName(target - 1)
	}
	return a.Text(noneText)
}

// aimButton stays pressed until a planet is clicked on the map.
func (p *commandPane) aimButton(text int, aim aimMode) *widget.Button {
	return p.button(text, func() {
		s := p.app.main().scanner
		if s.aim == aim {
			s.aim = aimNothing
		} else {
			s.aim = aim
		}
	})
}

func (p *commandPane) productionTile() *tile {
	const (
		title, change, clearAll, sure = 797, 422, 423, 481
		completion, routeTo, route    = 530, 1242, 890
		emptyQueue                    = 811
		normalRows, smallRows         = 5, 3
	)
	a := p.app
	queue := &widget.List{RowHeight: line + 2, Index: -1, OnOpen: func(int) { a.Command(CmdProduction) }}
	queue.DrawRow = func(c *widget.Canvas, n int, r image.Rectangle, selected bool) {
		a.drawQueueLine(c, &a.Game.Planet, n, r, selected)
	}
	buttons := []*widget.Button{
		p.button(change, func() { a.Command(CmdProduction) }),
		p.button(clearAll, func() {
			a.Ask(sure, func() {
				a.Game.ClearQueue()
				a.Refresh()
			})
		}),
		p.aimButton(route, aimRoute),
	}
	var of uint16
	return &tile{
		letter: 'G', second: true, open: true, height: 10*line + 20, saved: 2 * (line + 2),
		title: func() string { return a.Text(title) },
		kids:  []widget.Widget{queue, buttons[0], buttons[1], buttons[2]},
		layout: func(r image.Rectangle) {
			y := r.Min.Y + 4
			queue.Rect = image.Rect(r.Min.X, y, r.Max.X, y+p.smaller(normalRows, smallRows)*queue.RowHeight+2)
			queue.Rows = make([]string, len(a.Game.Planet.Queue))
			if of != a.Game.Planet.ID {
				of = a.Game.Planet.ID
				queue.Index = -1
				queue.ScrollTo(0)
			}
			thirds(r, queue.Rect.Max.Y+2+2*line+4, buttons...)
			buttons[1].Disabled = len(a.Game.Planet.Queue) == 0
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			planet, y := &a.Game.Planet, queue.Rect.Max.Y+2
			if len(planet.Queue) > 0 {
				value(c, r, y, a.Text(completion), a.Game.ReadyText(planet, max(0, queue.Index)), nil)
			}
			value(c, r, y+line, a.Text(routeTo), a.aimName(planet.RouteTarget), nil)
			buttons[2].Down = a.main().scanner.aim == aimRoute
		},
		over: func(c *widget.Canvas, _ image.Rectangle) {
			if len(a.Game.Planet.Queue) == 0 {
				c.Text(queue.Rect.Min.Add(image.Pt(3, 2)), a.Text(emptyQueue), bold)
			}
		},
	}
}

// queueColors are those of client.When.
var queueColors = [...]color.RGBA{
	client.Someday: widget.Black, client.NextYear: darkGreen, client.BegunNext: darkBlue, client.Later: red, client.NotNeeded: widget.Shadow,
}

func (a *App) drawQueueLine(c *widget.Canvas, planet *engine.Planet, n int, r image.Rectangle, selected bool) {
	q := a.Game.QueueLine(planet, n)
	drawListLine(c, r, q.Name, q.Number, queueColors[q.When], selected, q.Automatic)
}

// drawListLine draws a line of the lists of the pane: a selected one is white on its colour, an automatic one has its name in italics.
func drawListLine(c *widget.Canvas, r image.Rectangle, name, number string, col color.RGBA, selected, italic bool) {
	if selected {
		c.Fill(r, col)
		col = widget.White
	}
	r = r.Inset(2)
	c.Clip(r).Text(r.Min.Sub(image.Pt(0, 1)), name, widget.Style{Bold: true, Italic: italic, Color: col})
	if number != "" {
		textRight(c, r.Max.X, r.Min.Y-1, number, widget.Style{Bold: true, Color: col})
	}
}

func (p *commandPane) starbaseTile() *tile {
	const (
		noStarbase, dock, armor, shields, damageText, driver = 818, 819, 820, 821, 822, 824
		points, unlimited, destination, setDest              = 823, 732, 1124, 889
		noLimit, driverItems                                 = 65535, 2
	)
	a := p.app
	aim := p.aimButton(setDest, aimDriver)
	base := func() *engine.ShipDesign {
		if planet := &a.Game.Planet; planet.HasStarbase() {
			return &a.Game.Game.StarbaseDesigns[a.Game.Player][planet.StarbaseSlot()]
		}
		return nil
	}
	gauge := func(r image.Rectangle) image.Rectangle {
		return image.Rect(aim.Rect.Max.X+4, aim.Rect.Min.Y+3, r.Max.X, aim.Rect.Min.Y+3+line)
	}
	pulled := -1 // the warp less 4 while the mouse moves it
	warpOf := func() int {
		return int(a.Game.Planet.DriverTarget & engine.TargetWarpMask >> engine.TargetWarpShift)
	}
	return &tile{
		letter: 'H', second: true, open: true, height: 8*line + 15,
		title: func() string {
			if design := base(); design != nil {
				return client.Text(design.Name[:])
			}
			return a.Text(noStarbase)
		},
		kids: []widget.Widget{aim},
		layout: func(r image.Rectangle) {
			y := r.Min.Y + 6*line + 1
			aim.Rect = image.Rect(r.Min.X, y, r.Min.X+r.Dx()/3, y+line+6)
			best, _ := a.Game.Game.MassDriverWarp(&a.Game.Planet)
			aim.Hidden, aim.Disabled = base() == nil, best == 0
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			design := base()
			if design == nil {
				return
			}
			aim.Down = a.main().scanner.aim == aimDriver
			none := a.Text(noneText)
			amount := func(v uint32) string {
				if v == 0 {
					return none
				}
				return a.Text(points, v)
			}
			y := r.Min.Y
			room := fmt.Sprintf(kilotons, a.Game.Game.Hull(design.Hull).Hold)
			switch a.Game.Game.Hull(design.Hull).Hold {
			case 0:
				room = none
			case noLimit:
				room = a.Text(unlimited)
			}
			value(c, r, y, a.Text(dock), room, nil)
			value(c, r, y+line, a.Text(armor), amount(uint32(design.Strength)), nil)
			value(c, r, y+2*line, a.Text(shields), amount(a.Game.Game.DesignShieldStrength(design, a.Game.Player)), nil)
			y += 3 * line
			if damage := a.Game.Planet.StarbaseLow >> engine.StarbaseDamageShift; damage != 0 {
				value(c, r, y, a.Text(damageText), fmt.Sprintf("%d%%", max(damage, 5)/5), darkRed)
			} else {
				value(c, r, y, a.Text(damageText), none, nil)
			}
			y += line
			divide(c, r, y)
			y++
			best, two := a.Game.Game.MassDriverWarp(&a.Game.Planet)
			speed := none
			if best > 0 {
				speed = a.Text(warpText, best)
				if two != 0 {
					speed += "+"
				}
			}
			value(c, r, y, a.Text(driver), speed, nil)
			value(c, r, y+line, a.Text(destination), a.aimName(a.Game.Planet.DriverTarget), nil)
			if best == 0 {
				return
			}
			warp := warpOf()
			if pulled >= 0 {
				warp = pulled
			}
			drawDriverWarp(c, gauge(r), a, int(best), two != 0, warp+engine.TargetWarpBase)
		},
		click: func(e widget.Event, r image.Rectangle) bool {
			design := base()
			best, _ := a.Game.Game.MassDriverWarp(&a.Game.Planet)
			switch n := inLine(e, r.Min.Y, 4); {
			case design == nil || e.Right:
			case n >= 0:
				p.explain(subject{Kind: subjectDesign, Design: design, Player: a.Game.Player, Starbase: true, Damage: starbaseDamage(&a.Game.Planet)}, e.Pos)
			case best == 0:
			case inLine(e, r.Min.Y+4*line+1, 1) == 0:
				p.explain(subject{Kind: subjectPart, Part: engine.DesignSlot{Category: engine.PartsOrbital, Item: uint8(best + driverItems)}}, e.Pos)
			case e.Pos.In(gauge(r)):
				p.pullGauge(e, gauge(r), warpOf(), int(best)-1, 1, int(best)-1, func(v int) { pulled = v }, func(v int) {
					pulled = -1
					planet := &a.Game.Planet
					planet.DriverTarget = planet.DriverTarget&^engine.TargetWarpMask | uint16(v)<<engine.TargetWarpShift
					a.Game.SetPlanet(planet)
					a.Refresh()
				})
			}
			return true
		},
	}
}

// drawDriverWarp shows the speed of packets: purple while it is safe, yellow for two more, then red (draw_warp_bar).
func drawDriverWarp(c *widget.Canvas, r image.Rectangle, a *App, best int, two bool, warp int) {
	const slowest = 5
	warp = max(warp, slowest)
	safe := best
	if two {
		safe++
	}
	col := red
	if warp <= safe {
		col = purple
	} else if warp < safe+3 {
		col = yellow
	}
	below := engine.TargetWarpBase
	shown := min(warp, best-1+below) // what the bar has room for
	drawGauge(c, r, []uint32{uint32(warp - below)}, []color.RGBA{col}, int32(best-1), a.Text(gaugeWarpText, shown))
}
