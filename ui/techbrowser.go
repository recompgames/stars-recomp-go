package ui

import (
	"image"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// techBrowser is the window that goes through all parts and hulls. The other windows stay in use while it is open.
type techBrowser struct {
	*client.Browser
	app   *App
	d     *widget.Dialog
	panel techPanel
	page  *area
}

const browserPlace = "browser_place" // in Settings.Extra

func (a *App) openBrowser() {
	const onlyUsable, kinds, previous, next, firstKind = 266, 267, 1070, 1071, 1070
	const gap, row, rightEdge, comboHalf = 6, line + halfLine, 350, 166
	d := a.dialog("128")
	b := &techBrowser{Browser: a.Game.OpenBrowser(), app: a, d: d, panel: techPanel{a: a}}
	a.browser = b
	d.Rect = widget.NewDialog(d.Title, image.Pt(358, 15*line+panelTitle+103)).Rect
	corner := d.Body().Min
	put := func(w widget.Widget, x, y, width, height int) {
		w.Common().Rect = image.Rect(x, y, x+width, y+height).Add(corner)
	}
	back, forward, list, usable := button(d, previous), button(d, next), widget.Find[*widget.DropDown](d, kinds), check(d, onlyUsable)
	width := bold.Width(back.Text) + 14
	right, bottom := rightEdge-width, row+12*(line+8)+panelTitle
	put(back, gap, gap, width, row)
	put(forward, right, gap, width, row)
	put(list, width+2*gap, gap, (comboHalf-width)*2, list.Rect.Dy())
	put(d.Cancel, right, bottom, width, row)
	put(usable, gap, bottom, right-gap, row)
	b.page = &area{draw: b.draw, handle: b.press}
	put(b.page, gap, row+2*gap, panelWidth, panelHeight)
	behind(d, b.page, over(pointerInfo, b.overHull))

	for n := range len(a.Assets.Data.Rules.BrowserCategories) + 1 {
		list.Rows = append(list.Rows, a.Text(firstKind+n))
	}
	list.OnChange = b.ChooseKind
	usable.OnChange = func(on bool) { b.OnlyUsable = on }
	back.OnClick = func() { b.Step(false) }
	forward.OnClick = func() { b.Step(true) }
	d.Cancel.OnClick = b.close
	middle := d.Rect.Add(a.Stack.Size.Sub(d.Rect.Size()).Div(2))
	widget.Move(d, a.placeOf(browserPlace, middle).Min.Sub(d.Rect.Min))
	if a.layout == layoutDesktop {
		a.Stack.ShowBeside(d)
	} else { // no room for anything beside it
		a.Stack.Push(d)
	}
	a.tutorialStep()
}

func (b *techBrowser) close() {
	a := b.app
	a.Stack.Close(b.d)
	a.browser = nil
	a.keepPlace(browserPlace, b.d.Rect)
	a.SaveSettings()
	a.tutorialStep()
}

// follow goes on with another turn, or closes the browser when there is none.
func (b *techBrowser) follow(c *client.Client) {
	if c == nil {
		b.close()
		return
	}
	b.Continue(c)
}

// browsePart is App.browse.
func (a *App) browsePart(part engine.DesignSlot) {
	if a.browser == nil {
		a.openBrowser()
	}
	a.browser.Category, a.browser.Item, a.browser.Empty = part.Category, part.Item, false
}

func (b *techBrowser) draw(c *widget.Canvas, r image.Rectangle) {
	const noItem = 828
	if b.Empty {
		panelFrame(c, r)
		diagonal(c, r.Inset(5), b.app.Text(noItem), widget.Black)
		return
	}
	b.panel.part = engine.DesignSlot{Category: b.Category, Item: b.Item, Count: 1}
	b.panel.draw(c, r)
}

// overHull tells whether a place is in the picture of a hull. The designer uses the same pictures, so not while it is open.
func (b *techBrowser) overHull(at image.Point) bool {
	picture := square(slotSize, 0, 0).Add(b.page.Rect.Min).Add(image.Pt(partPictureX, partPictureY))
	return !b.Empty && isHull(b.Category) && b.app.designing == nil && at.In(picture)
}

// press shows the slots of a hull, when its picture is clicked.
func (b *techBrowser) press(_ *widget.Stack, e widget.Event) bool {
	a := b.app
	if e.Kind != widget.PointerDown || !b.overHull(e.Pos) {
		return false
	}
	number := uint16(b.Item)
	if b.Category == engine.PartsStarbaseHulls {
		number += engine.FirstStarbaseHull
	}
	hull := a.Game.BareHull(number)
	a.showDesign(subject{Kind: subjectDesign, Player: a.Game.Player, Design: &hull, Hull: true}, e.Pos)
	return true
}
