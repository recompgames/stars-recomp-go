package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const (
	customizeText = 1199
	warpFactor    = 877
	warpsTotal    = engine.WarpStargate
	stargateText  = 899
)

var small = widget.Style{Size: 9} // the original's 7 point

func (p *commandPane) locationTile() *tile {
	const inSpace, goTo, jettison, transfer = 870, 414, 868, 869
	a := p.app
	buttons := []*widget.Button{
		p.button(goTo, func() {
			p.other = client.Thing{Kind: client.NearFleets, ID: a.Game.ID}
			a.main().show(engine.ObjectPlanet, a.Game.Fleet.PlanetID)
		}),
		p.button(transfer, func() { a.transfer(a.Game.OpenJettison()) }),
	}
	return &tile{
		letter: 'F', open: true, height: 3*line + 5, saved: 6,
		title: func() string {
			if id := a.Game.Fleet.PlanetID; id != client.None {
				return a.Game.PlanetName(id)
			}
			return a.Text(inSpace)
		},
		kids: []widget.Widget{buttons[0], buttons[1]},
		layout: func(r image.Rectangle) {
			thirds(r, r.Min.Y+p.smaller(4, 1), buttons[0], &widget.Button{}, buttons[1])
			f := &a.Game.Fleet
			buttons[0].Disabled = f.PlanetID == client.None || a.Game.Planet.Owner != a.Game.Player
			buttons[1].Disabled = !a.Game.CanJettison()
			buttons[1].Text = a.Text(transfer)
			if f.PlanetID == client.None {
				buttons[1].Text = a.Text(jettison)
			}
		},
	}
}

func (p *commandPane) cargoTile() *tile {
	const title, fuelText, cargoText, kilotonsText = 867, 729, 728, 875
	a := p.app
	fuel, hold := image.Rectangle{}, image.Rectangle{}
	return &tile{
		letter: 'B', second: true, open: true, height: 7*line + 14, saved: 4*line + 2,
		title: func() string { return a.Text(title) },
		layout: func(r image.Rectangle) {
			fuel = image.Rect(r.Min.X+bold.Width(a.Text(cargoText)), r.Min.Y+1, r.Max.X, r.Min.Y+1+line)
			hold = fuel.Add(image.Pt(0, line+p.smaller(4, 2)))
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			f := &a.Game.Fleet
			if p.pulled != nil {
				f = p.pulled.Sides[1].Fleet
			}
			c.Text(image.Pt(r.Min.X, fuel.Min.Y), a.Text(fuelText), bold)
			a.drawFuel(c, fuel, f)
			c.Text(image.Pt(r.Min.X, hold.Min.Y), a.Text(cargoText), bold)
			a.drawCargo(c, hold, f)
			if p.compact() {
				return
			}
			for n, amount := range f.Cargo {
				y := hold.Max.Y + 4 + n*line
				c.Text(image.Pt(r.Min.X, y), cargoNames[n], widget.Style{Bold: true, Color: cargoColors[n]})
				textRight(c, r.Max.X, y, a.Text(kilotonsText, amount), widget.Style{})
			}
		},
		click: func(e widget.Event, _ image.Rectangle) bool {
			if e.Pos.In(hold) && !e.Right && a.Game.CanJettison() {
				p.act(func() { a.transfer(a.Game.OpenJettison()) })
			}
			return true
		},
	}
}

// warpGauge draws a gauge for a speed. Yellow is faster than the engines are made for.
func (p *commandPane) warpGauge(c *widget.Canvas, r image.Rectangle, warp uint16, total int, text string) {
	col := red
	if warp > 10 || warp == 10 && p.app.Game.Game.BestWarp(&p.app.Game.Fleet, false) < 10 {
		col = yellow
	}
	drawGauge(c, r, []uint32{uint32(warp)}, []color.RGBA{col}, int32(total), text)
}

// menuLines counts the lines between the kinds in a menu of things.
func menuLines(things []client.Thing) (lines int) {
	for n := 1; n < len(things); n++ {
		if things[n].Kind != things[n-1].Kind {
			lines++
		}
	}
	return lines
}

// diamond is the blue mark that has a menu for the right mouse button.
func diamond(c *widget.Canvas, r image.Rectangle) {
	middle := r.Min.Add(r.Max).Div(2)
	half := min(r.Dx(), r.Dy()) / 2
	for y := -half; y <= half; y++ {
		wide := half - max(y, -y)
		box(c, middle.X-wide, middle.Y+y, 2*wide+1, 1, widget.Black)
		if wide > 0 {
			box(c, middle.X-wide+1, middle.Y+y, 2*wide-1, 1, blue)
		}
	}
}

func (p *commandPane) waypointTile() *tile {
	const (
		title, comingFrom, next, distance, travel, usage = 880, 881, 882, 879, 878, 874
		milligrams, stopped, warpNumber, repeatText      = 876, 855, 857, 782
		help                                             = 393
		normalRows, smallRows                            = 4, 3
	)
	a := p.app
	list := &widget.List{RowHeight: line, Index: -1}
	list.OnSelect = func(n int) {
		a.Game.SelectWaypoint(uint16(n))
		a.Refresh()
	}
	list.DrawRow = func(c *widget.Canvas, n int, r image.Rectangle, selected bool) {
		st := bold
		if selected {
			c.Fill(r, widget.Black)
			st.Color = widget.White
		}
		c.Clip(r).Text(r.Min.Add(image.Pt(2, 0)), list.Rows[n], st)
	}
	repeat := &widget.CheckBox{Text: a.Text(repeatText)}
	repeat.OnChange = func(on bool) {
		a.Game.SetRepeat(on)
		a.Refresh()
	}
	gauge, mark := image.Rectangle{}, image.Rectangle{}
	return &tile{
		letter: 'D', open: true, height: 11*line + 19, saved: line + 9,
		title: func() string { return a.Text(title) },
		kids:  []widget.Widget{list, repeat},
		layout: func(r image.Rectangle) {
			g := a.Game
			y := r.Min.Y + p.smaller(4, 2)
			list.Rect = image.Rect(r.Min.X, y, r.Max.X, y+p.smaller(normalRows, smallRows)*list.RowHeight+2)
			list.Rows = list.Rows[:0]
			for n := range g.Fleet.Waypoints {
				list.Rows = append(list.Rows, g.TargetName(&g.Fleet.Waypoints[n]))
			}
			if n := int(g.Waypoint); list.Index != n { // Select shows the line; it must not choose the waypoint again
				choose := list.OnSelect
				list.OnSelect = nil
				list.Select(n)
				list.OnSelect = choose
			}
			y = list.Rect.Max.Y + p.smaller(2, 0)
			gauge = image.Rectangle{}
			if g.Waypoint > 0 && len(g.Fleet.Waypoints) > 1 {
				left := r.Min.X + max(bold.Width(a.Text(comingFrom)), bold.Width(a.Text(next)))
				gauge = image.Rect(left, y+2*line-p.smaller(0, 1), r.Max.X-1, y+3*line-p.smaller(0, 1))
			}
			y += 5*line - p.smaller(0, 2)
			side := line | 1
			mark = image.Rect(r.Max.X-side, y, r.Max.X, y+side)
			repeat.Rect = image.Rect(r.Min.X, y, mark.Min.X-4, y+line)
			repeat.Checked = g.Fleet.Flags&engine.FleetRepeatsOrders != 0
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			g, y := a.Game, list.Rect.Max.Y+p.smaller(2, 0)
			ways := g.Fleet.Waypoints
			diamond(c, mark)
			caption, target, shown := comingFrom, "", int(g.Waypoint)
			if shown > 0 {
				target = g.TargetName(&ways[shown-1])
			} else {
				caption, shown = next, 1
				if len(ways) > 1 {
					target = g.TargetName(&ways[1])
				}
			}
			value(c, r, y, a.Text(caption), target, nil)
			if len(ways) <= 1 {
				return
			}
			from, to := &ways[shown-1], &ways[shown]
			y += line
			value(c, r, y, a.Text(distance), g.DistanceText(engine.Point{X: from.X, Y: from.Y}, engine.Point{X: to.X, Y: to.Y}), nil)
			y += line - p.smaller(0, 1)
			warp := to.Warp()
			if gauge.Empty() {
				text := a.Text(stargateText)
				if warp < engine.WarpStargate {
					text = a.Text(warpNumber, warp)
				}
				value(c, r, y, a.Text(warpFactor), text, nil)
			} else {
				text := a.Text(gaugeWarpText, warp)
				switch warp {
				case 0:
					text = a.Text(stopped)
				case engine.WarpStargate:
					text = a.Text(stargateText)
				}
				c.Text(image.Pt(r.Min.X, y), a.Text(warpFactor), bold)
				p.warpGauge(c, gauge, warp, warpsTotal, text)
			}
			y += line
			time, trouble := g.TravelTime(shown)
			value(c, r, y, a.Text(travel), time, [...]color.Color{client.NoTrouble: widget.Black, client.NeverThere: red, client.MaybeTrouble: darkYellow}[trouble])
			y += line - p.smaller(0, 1)
			fuel, col := g.Game.RouteFuel(&g.Fleet, shown, g.Player), color.Color(widget.Black)
			if fuel > int32(g.Fleet.Fuel) {
				col = red
			}
			value(c, r, y, a.Text(usage), a.Text(milligrams, fuel), col)
		},
		click: func(e widget.Event, _ image.Rectangle) bool {
			g := a.Game
			switch {
			case e.Pos.In(mark) && e.Right:
				things, checked := g.Targets()
				items := a.thingMenu(things, engine.Point{}, g.SetTarget)
				if checked >= 0 {
					items[checked+menuLines(things[:checked+1])].Checked = true
				}
				widget.OpenMenu(a.Stack, e.Pos, items)
			case e.Pos.In(mark):
				p.explain(subject{Kind: subjectText, Text: a.Text(help)}, e.Pos)
			case e.Pos.In(gauge) && !e.Right:
				w := &g.Fleet.Waypoints[g.Waypoint]
				p.pullGauge(e, gauge, int(w.Warp()), warpsTotal, 0, warpsTotal, func(v int) { w.SetWarp(uint16(v)) }, func(v int) {
					g.SetWarp(uint16(v))
					a.Refresh()
				})
			}
			return true
		},
	}
}

func (p *commandPane) compositionTile() *tile {
	const (
		title, planText, estimated, cloaked = 865, 1258, 862, 860
		infinite, lightYears, editPlans     = 861, 863, 883
		split, splitAll, merge              = 419, 420, 421
		normalRows, smallRows               = 5, 3
		fromCorner                          = 10 // of the list to the pop-up
	)
	a := p.app
	list := &widget.List{RowHeight: line + 2, Index: -1}
	slots := func() (slots []int) {
		for n := range a.Game.Fleet.ShipCount {
			if a.Game.Fleet.Ships(n) > 0 {
				slots = append(slots, n)
			}
		}
		return slots
	}
	design := func(slot int) *engine.ShipDesign { return &a.Game.Game.ShipDesigns[a.Game.Player][slot] }
	list.DrawRow = func(c *widget.Canvas, n int, r image.Rectangle, selected bool) {
		slot := slots()[n]
		text := widget.Black
		if selected {
			c.Fill(r, widget.Black)
			text = widget.White
		}
		if percent := client.DamagePercent(&a.Game.Fleet, slot); percent > 0 {
			box(c, r.Min.X, r.Min.Y, r.Dx()*percent/100, r.Dy(), red)
		}
		r = r.Inset(2)
		name := design(slot).Name
		c.Text(r.Min.Sub(image.Pt(0, 1)), client.Text(name[:]), widget.Style{Bold: true, Color: text})
		textRight(c, r.Max.X, r.Min.Y-1, strconv.Itoa(int(a.Game.Fleet.Ships(slot))), widget.Style{Bold: true, Color: text})
	}
	list.OnSelect = func(n int) {
		if n >= 0 {
			slot := slots()[n]
			p.explain(subject{Kind: subjectDesign, Design: design(slot), Player: a.Game.Player, Ships: int(a.Game.Fleet.Ships(slot)),
				Damage: a.Game.Fleet.Damage[slot]}, list.Rect.Min.Add(image.Pt(fromCorner, fromCorner)))
		}
	}
	plans := &widget.DropDown{Index: -1}
	plans.OnChange = func(n int) {
		if n == 0 {
			a.pickBattlePlan()
		} else {
			a.Game.SetBattlePlan(uint8(n - 1))
		}
		a.Refresh()
	}
	buttons := []*widget.Button{
		p.button(split, func() { a.transfer(a.Game.OpenSplit(a.Game.ID)) }),
		p.button(splitAll, func() { a.done(a.Game.SplitAll()) }),
		p.button(merge, a.mergeFleets),
	}
	var of uint16
	return &tile{
		letter: 'J', second: true, open: true, height: 12*line + 16, saved: 3*line + 8,
		title: func() string { return a.Text(title) },
		kids:  []widget.Widget{list, plans, buttons[0], buttons[1], buttons[2]},
		layout: func(r image.Rectangle) {
			g := a.Game
			y := r.Min.Y + p.smaller(4, 2)
			list.Rect = image.Rect(r.Min.X, y, r.Max.X, y+p.smaller(normalRows, smallRows)*list.RowHeight+2)
			list.Rows = make([]string, len(slots()))
			if of != g.ID {
				of, list.Index = g.ID, -1
			}
			y = list.Rect.Max.Y + 2
			plans.Rect = image.Rect(r.Min.X+bold.Width(a.Text(planText)), y, r.Max.X, y+comboHeight)
			plans.Rows = []string{a.Text(editPlans)}
			for n := range g.Game.BattlePlans[g.Player] {
				plans.Rows = append(plans.Rows, client.Text(g.Game.BattlePlans[g.Player][n].Name[:]))
			}
			plans.Index = int(g.Fleet.BattlePlan) + 1
			y += comboHeight + 3 + 2*line + 2 - p.smaller(0, line+1)
			thirds(r, y, buttons...)
			buttons[0].Disabled, buttons[1].Disabled, buttons[2].Disabled = !g.CanSplit(), !g.CanSplitAll(), !g.CanMerge()
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			g := a.Game
			c.Text(image.Pt(r.Min.X, plans.Rect.Min.Y+4), a.Text(planText), bold)
			y := plans.Rect.Max.Y + 3
			text := a.Text(infinite)
			if far, _ := g.Game.FleetRange(&g.Fleet, 0, g.Game.BestWarp(&g.Fleet, false)); far < engine.EndlessRange {
				text = a.Text(lightYears, far)
			}
			value(c, r, y, a.Text(estimated), text, nil)
			if p.compact() {
				return
			}
			text = a.Text(noneText)
			if percent := g.Game.FleetCloakPercent(&g.Fleet); percent != 0 {
				text = fmt.Sprintf("%d%%", percent)
			}
			value(c, r, y+line, a.Text(cloaked), text, nil)
		},
	}
}

// taskTile has the controls of the task of the selected waypoint.
func (p *commandPane) taskTile() *tile {
	const (
		title, minedText, intercept, automatic, sample = 873, 871, 1259, 1273, 872
		patrolWarps, amountDigits, tooMuch             = 10, 4, 31
	)
	a := p.app
	task, option, action := &widget.DropDown{}, &widget.DropDown{}, &widget.DropDown{}
	amount := widget.NewTextField(image.Rectangle{}, "", amountDigits)
	amount.Accept = widget.Digits
	label, unit, unitAt := "", "", image.Point{}
	gauge, mark, note := image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	current := func() *engine.Waypoint { return &a.Game.Fleet.Waypoints[a.Game.Waypoint] }
	kind := func() int { return client.CargoOfLine(option.Index) }
	task.OnChange = func(n int) {
		a.Game.SetTask(uint16(n))
		a.Refresh()
	}
	option.OnChange = func(n int) {
		if current().Task() != engine.TaskTransport { // there it only tells which cargo is shown
			a.Game.SetTaskOption(uint16(n))
		}
		a.Refresh()
	}
	amount.OnChange = func(s string) {
		typed, _ := strconv.Atoi(s) // nothing is 0
		if stored := a.Game.SetCargoAmount(kind(), typed); stored != typed {
			amount.SetText(strconv.Itoa(stored))
			a.Say(tooMuch)
		}
	}
	action.OnChange = func(n int) {
		a.Game.SetCargoAction(kind(), uint16(n))
		_, number := a.Game.CargoOrder(kind())
		amount.OnChange(strconv.Itoa(int(number))) // what was right for kT can be too much percent
		a.Refresh()
	}
	type place struct{ fleet, waypoint, task uint16 }
	var of place
	return &tile{
		letter: 'E', open: true, height: 6*line + 12, saved: 2,
		title: func() string { return a.Text(title) },
		kids:  []widget.Widget{task, option, action, amount},
		layout: func(r image.Rectangle) {
			g, w := a.Game, current()
			y := r.Min.Y + p.smaller(4, 2)
			task.Rect = image.Rect(r.Min.X, y, r.Max.X, y+comboHeight)
			task.Rows, task.Index = g.TaskNames(), int(w.Task())
			y += comboHeight + 3
			note = image.Rect(r.Min.X, y, r.Max.X, r.Max.Y)
			option.Rect = image.Rect(r.Min.X, y, r.Max.X, y+comboHeight)
			gauge, mark, label = image.Rectangle{}, image.Rectangle{}, ""
			transport := w.Task() == engine.TaskTransport
			action.Hidden, amount.Hidden = !transport, !transport
			if now := (place{g.ID, g.Waypoint, w.Task()}); of != now {
				of = now
				option.Index = 0
				if transport {
					option.Index = g.FirstOrdered()
				}
			}
			if !transport {
				option.Rows, option.Index = g.TaskOptions()
				option.Hidden = option.Rows == nil
				switch w.Task() {
				case engine.TaskLayMines:
					note.Min.Y += comboHeight + 3
				case engine.TaskTransfer:
					label = "To: "
					option.Rect.Min.X += bold.Width(label) + 4
				case engine.TaskPatrol:
					label = a.Text(intercept)
					option.Rect.Min.X += bold.Width(a.Text(warpFactor)) + 4
					gauge = image.Rect(option.Rect.Min.X, y+comboHeight+4, r.Max.X-1, y+comboHeight+4+line)
				}
				return
			}
			option.Hidden = false
			option.Rows = append([]string{cargoNames[engine.CargoFuel]}, cargoNames[:engine.CargoFuel]...)[:g.CargoLines()]
			option.Index = min(option.Index, len(option.Rows)-1)
			side := comboHeight | 1
			option.Rect.Max.X -= comboHeight - 2
			mark = image.Rect(r.Max.X-side+8, y+3, r.Max.X, y+side-5)
			y += comboHeight + 3
			units := 0
			for _, s := range []string{"kT", "mg"} {
				units = max(units, bold.Width(s))
			}
			column := bold.Width(a.Text(sample))
			action.Rect = image.Rect(r.Min.X, y, r.Max.X-column-8, y+comboHeight)
			amount.Rect = image.Rect(r.Max.X-column-4, y, r.Max.X-units-4, y+comboHeight)
			action.Rows = g.ActionNames(kind())
			do, number := g.CargoOrder(kind())
			action.Index = int(do)
			needed, percent := client.NeedsAmount(do)
			amount.Disabled = !needed
			unit, unitAt = "", image.Pt(r.Max.X-units-1, y+2)
			switch {
			case percent:
				unit = "%"
			case needed && kind() == engine.CargoFuel:
				unit = "mg"
			case needed:
				unit = "kT"
			}
			if s := strconv.Itoa(int(number)); !amount.Focused() || amount.Text() != "" && amount.Text() != s {
				amount.SetText(s)
			}
		},
		draw: func(c *widget.Canvas, r image.Rectangle) {
			c.Text(option.Rect.Min.Sub(image.Pt(option.Rect.Min.X-r.Min.X, -4)), label, bold)
			w := current()
			switch w.Task() {
			case engine.TaskTransport:
				c.Text(unitAt, unit, bold)
				diamond(c, mark)
			case engine.TaskPatrol:
				c.Text(image.Pt(r.Min.X, gauge.Min.Y), a.Text(warpFactor), bold)
				text := a.Text(automatic)
				if warp := w.PatrolWarp(); warp != 0 {
					text = a.Text(gaugeWarpText, warp)
				}
				p.warpGauge(c, gauge, w.PatrolWarp(), patrolWarps, text)
			}
			if mined, ok := a.Game.RemoteOutput(); ok {
				c.Text(note.Min, a.Text(minedText), widget.Style{})
				at := note.Min.Add(image.Pt(0, line))
				for n, v := range mined {
					number := strconv.Itoa(int(v))
					c.Text(at, number, widget.Style{Color: cargoColors[n]})
					at.X += widget.Style{}.Width(number)
					c.Text(at, "kT  ", widget.Style{})
					at.X += widget.Style{}.Width("kT  ")
				}
				return
			}
			if text, warning := a.Game.TaskNote(); text != "" {
				st := small
				if warning {
					st.Color = darkRed
				}
				c.TextBox(note, text, st)
			}
		},
		click: func(e widget.Event, _ image.Rectangle) bool {
			w := current()
			switch {
			case e.Pos.In(mark) && e.Right:
				p.transportMenu(e.Pos)
			case e.Pos.In(mark):
				p.explain(subject{Kind: subjectFixedOrders}, e.Pos)
			case e.Pos.In(gauge) && !e.Right:
				p.pullGauge(e, gauge, int(w.PatrolWarp()), patrolWarps, 0, patrolWarps, func(v int) { w.SetPatrolWarp(uint16(v)) }, func(v int) {
					a.Game.SetPatrolWarp(uint16(v))
					a.Refresh()
				})
			}
			return true
		},
	}
}

// transportMenu lists the ready-made transport orders and those of the player.
func (p *commandPane) transportMenu(at image.Point) {
	a := p.app
	var items []widget.MenuItem
	add := func(name string, run func()) {
		items = append(items, widget.MenuItem{Text: noMnemonic(name), Action: func() {
			run()
			a.Refresh()
		}})
	}
	for n, name := range client.FixedOrderNames() {
		add(name, func() { a.Game.SetFixedOrders(n) })
	}
	items = append(items, widget.MenuItem{})
	sets := slices.DeleteFunc(slices.Clone(a.Settings.Transports), func(t TransportPreset) bool { return t.Name == "" })
	for _, set := range sets {
		add(set.Name, func() { a.Game.SetOrders(set.Orders) })
	}
	if len(sets) > 0 {
		items = append(items, widget.MenuItem{})
	}
	add(a.Text(customizeText), a.customizeTransports)
	widget.OpenMenu(a.Stack, at, items)
}

// pickBattlePlan opens the dialog of the battle plans; the fleet gets the plan that is shown when it closes
// (pick_battle_plan in src/ui/fleet_pane.c).
func (a *App) pickBattlePlan() {
	const template, list = "2013", 1054
	a.Command(CmdBattlePlans)
	d, ok := a.Stack.Top().(*widget.Dialog)
	if !ok || d.Template != template {
		return
	}
	plans, end := widget.Find[*widget.DropDown](d, list), d.Default.OnClick
	d.Default.OnClick = func() {
		plan := plans.Index
		end()
		a.Game.SetBattlePlan(uint8(plan))
		a.Refresh()
	}
}
