package ui

import (
	"fmt"
	"image"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// On a television the map fills the screen too. There is only a remote control:
// a cross on the map jumps from planet to planet and from fleet to fleet, select
// is a click, and a long select opens the menu with everything else. In the pages
// the arrows go from one control to the next (widget/focus.go).

// tvZoom makes the text of 11 logical pixels at least 24 device-independent ones, for a viewer ten feet away.
const tvZoom = 24.0 / widget.TextSize

// tvMargin is the part of the screen at each edge that a television may cut off.
const tvMargin = 0.05

// margin is how far the windows are from the corner of the screen, in pixels.
func (a *App) margin(screen image.Point) image.Point {
	if a.layout != layoutTV {
		return image.Point{}
	}
	return image.Pt(int(float64(screen.X)*tvMargin), int(float64(screen.Y)*tvMargin))
}

// screenSize is the room for the windows, in logical pixels.
func (a *App) screenSize(width, height float64) image.Point {
	if a.layout == layoutTV {
		width, height = width*(1-2*tvMargin), height*(1-2*tvMargin)
	}
	return image.Pt(int(width/a.scale()), int(height/a.scale()))
}

// Start puts the cross at the selected place.
func (s *scanner) Start() image.Point {
	v := s.view()
	if s.app.Game == nil {
		return v.Min.Add(v.Max).Div(2)
	}
	at := s.toWindow(s.app.Game.Place.At)
	if !at.In(v) {
		return v.Min.Add(v.Max).Div(2)
	}
	return at
}

// Snap goes to the nearest planet or fleet in a direction, and scrolls the map there. Where none is it moves a step.
func (s *scanner) Snap(from, dir image.Point, held bool) image.Point {
	if s.app.Game == nil {
		return from
	}
	if !from.In(s.view()) { // it is on the panel below the map
		from = s.Start()
	}
	g := s.app.Game.Game
	here := s.toMap(from)
	best, least := here, 0
	look := func(p engine.Point) {
		dx, dy := int(p.X)-int(here.X), int(here.Y)-int(p.Y) // y counts upwards on the map
		along, across := dx*dir.X+dy*dir.Y, dx*dir.Y+dy*dir.X
		across = max(across, -across)
		if along <= s.units(2) || across > along { // what is there already, or more in another direction
			return
		}
		if far := along*along + 4*across*across; least == 0 || far < least {
			best, least = p, far
		}
	}
	for _, p := range g.Positions {
		look(p)
	}
	for _, f := range g.Fleets {
		look(engine.Point{X: f.X, Y: f.Y})
	}
	if least == 0 || held && least > s.units(400)*s.units(400) {
		const step = 40
		x := max(mapOrigin, min(int(here.X)+dir.X*step, mapOrigin+s.size()))
		y := max(mapOrigin, min(int(here.Y)-dir.Y*step, mapOrigin+s.size()))
		best = engine.Point{X: uint16(x), Y: uint16(y)}
	}
	s.intoView(best)
	return s.toWindow(best)
}

// context is the menu of a long select on the map.
func (s *scanner) context(at image.Point) {
	a, m := s.app, s.app.main()
	if a.Game == nil {
		widget.OpenMenu(a.Stack, at, a.compactMenu())
		return
	}
	c, place := a.Game, s.toMap(at)
	zoom := func(by int) func() {
		return func() {
			s.center(place)
			s.pinch(by)
			a.Stack.Compact.MoveCross(s.toWindow(place))
		}
	}
	hit := c.Nearest(place, client.NearAll)
	menu := []widget.MenuItem{
		{Text: "Things Here", Items: a.thingMenu(c.ThingsAt(hit), hit.At, func(t client.Thing) { c.Choose(hit, t) })},
		{Text: "Add a Waypoint Here", Disabled: !c.HasFleet(), Action: func() {
			c.AddWaypoint(place)
			a.Refresh()
		}},
		{},
		{Text: "Orders", Action: m.compact.commands},
		{Text: "Summary", Action: m.compact.summary},
		{Text: "Messages", Action: m.compact.messages},
		{},
		{Text: "Zoom In", Action: zoom(1)},
		{Text: "Zoom Out", Action: zoom(-1)},
		{Text: fmt.Sprintf("Generate the Year %d", client.FirstYear+int(c.Game.Header.Turn)+1), Disabled: !a.CanDo(CmdGenerate), Action: func() { a.Command(CmdGenerate) }},
		{Text: "Menu", Items: a.compactMenu()},
	}
	widget.OpenMenu(a.Stack, at, menu)
}
