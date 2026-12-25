package ui

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// pointerAt is the pointer of the original at a place.
func pointerAt(a *App, p image.Point) string {
	a.mouse = widget.Event{Pos: p}
	return a.pointer()
}

// pointersOf looks everywhere in the dialog at the top and gives a place for each pointer that is there.
func pointersOf(a *App) map[string]image.Point {
	found := map[string]image.Point{}
	r := a.Stack.Top().Common().Rect
	for y := r.Min.Y; y < r.Max.Y; y += 3 {
		for x := r.Min.X; x < r.Max.X; x += 3 {
			if p := pointerAt(a, image.Pt(x, y)); p != "" {
				found[p] = image.Pt(x, y)
			}
		}
	}
	return found
}

func TestDialogPointers(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	only := func(where, pointer string) image.Point {
		t.Helper()
		found := pointersOf(a)
		at, ok := found[pointer]
		if !ok || len(found) != 1 {
			t.Errorf("%s has the pointers %v and not %s alone", where, found, pointer)
		}
		return at
	}
	explains := func(where string) {
		t.Helper()
		*in = append(*in, widget.Event{Kind: widget.PointerDown, Pos: only(where, pointerInfo), Clicks: 1})
		update(t, a)
		if _, ok := a.Stack.Top().(*popup); !ok {
			t.Error(where, "explains nothing at its pointer")
		}
		*in = append(*in, widget.Event{Kind: widget.PointerUp})
		update(t, a)
	}

	v := viewerOf(t, a, biggestBattle(t, a.Game))
	only("the battle viewer", pointerHot)
	corner := v.page.Rect.Min
	for _, c := range []struct {
		x, y int
		want string
	}{{9, 8, pointerHot}, {8, 8, ""}, {9, 7, ""}, {357, 357, pointerHot}, {358, 300, ""}, {300, 358, ""}} {
		if got := pointerAt(a, corner.Add(image.Pt(c.x, c.y))); got != c.want {
			t.Errorf("the board has %q at %d, %d", got, c.x, c.y)
		}
	}
	a.mouse.Pos, a.mouse.Touch = corner.Add(image.Pt(50, 50)), true
	if a.pointer() != "" {
		t.Error("a finger has a pointer")
	}
	a.Stack.Close(v.Dialog)

	a.Command(CmdResearch)
	explains("the research")
	top(t, a).Cancel.OnClick()
	show(a, engine.ObjectPlanet, a.Game.Me().HomePlanetID)
	a.Command(CmdProduction)
	explains("the production")
	top(t, a).Cancel.OnClick()

	a.scoreView = viewChart
	a.Command(CmdScore)
	only("the chart", pointerHot)
	a.scoreView = viewScores
	if found := pointersOf(a); len(found) != 0 {
		t.Error("the table of the scores has", found)
	}
	a.Stack.Close(a.Stack.Top())

	a.browse(engine.DesignSlot{Category: engine.PartsShipHulls, Count: 1}) // beside the main window
	picture := a.browser.page.Rect.Min.Add(image.Pt(partPictureX+5, partPictureY+5))
	if got := pointerAt(a, picture); got != pointerInfo {
		t.Errorf("the picture of a hull has %q", got)
	}
	a.browse(engine.DesignSlot{Category: engine.PartsArmor, Count: 1})
	if got := pointerAt(a, picture); got != "" {
		t.Errorf("the picture of a plate has %q", got)
	}
	a.browser.close()

	a.showParameters()
	for page := 2; page <= 3; page++ {
		push(t, a, "Next >")
		if found := pointersOf(a); len(found) != 0 {
			t.Errorf("page %d can only be read but has %v", page, found)
		}
	}
}

func TestPointersOfNewGames(t *testing.T) {
	a, _ := newProgram(t)
	n := &newGame{wizard: wizard{a: a}}
	for page := 2; page <= 3; page++ {
		n.turnTo(page)
		if at, ok := pointersOf(a)[pointerHot]; !ok {
			t.Error("no pointer on page", page)
		} else if len(pointersOf(a)) != 1 {
			t.Error("more than one pointer on page", page, "at", at)
		}
	}
	n.close()
	folder := t.TempDir()
	twoPeople(t, a, folder)
	a.openPath(filepath.Join(folder, "Three.hst"))
	mark := ofType[*playerMark](t, a)[0]
	if got := pointerAt(a, middle(mark.Rect)); got != pointerHot {
		t.Errorf("the mark of a player has %q", got)
	}
}

func TestPointersOfRaces(t *testing.T) {
	a, r := wizardAt(t, pageEnvironment)
	d := top(t, a)
	arrows := ofType[*arrowButton](t, a)
	between := image.Pt((arrows[0].Rect.Max.X+arrows[1].Rect.Min.X)/2, middle(arrows[0].Rect).Y) // the bar
	for _, p := range []image.Point{between, middle(arrows[0].Rect), middle(arrows[6].Rect)} {
		if got := pointerAt(a, p); got != pointerHot {
			t.Errorf("%v has %q", p, got)
		}
	}
	for _, b := range ofType[*widget.Button](t, a) {
		if b.Text == "<<     >>" && pointerAt(a, middle(b.Rect)) != pointerHot {
			t.Error("a button below a bar has no pointer")
		}
	}
	a.Stack.Dispatch(widget.Event{Kind: widget.PointerDown, Pos: between, Clicks: 1})
	if got := pointerAt(a, d.Rect.Min); got != pointerGrab {
		t.Errorf("%q while a range is dragged", got)
	}
	a.Stack.Dispatch(widget.Event{Kind: widget.PointerUp, Pos: between})
	check(d, 291).OnChange(true)
	for _, p := range []image.Point{between, middle(arrows[0].Rect)} {
		if got := pointerAt(a, p); got != "" {
			t.Errorf("%q where the race is immune", got)
		}
	}
	r.turnTo(pageProduction)
	if found := pointersOf(a); len(found) != 1 || found[pointerHot] == (image.Point{}) {
		t.Error("page 5 has the pointers", found)
	}
	r.turnTo(pageResearch)
	if found := pointersOf(a); len(found) != 0 {
		t.Error("page 6 has the pointers", found)
	}
}

func TestPointersOfDesigner(t *testing.T) {
	a, in, d := designing(t)
	d.view("Available Hull Types")
	d.line("Scout")
	if found := pointersOf(a); len(found) != 0 {
		t.Error("the hulls have the pointers", found)
	}
	in.button(t, a, "Copy Selected Design")
	var arrow image.Point
	for _, b := range inWindow[*arrowButton](a) {
		arrow = middle(b.Rect)
	}
	part, other, slot := d.part("Quick Jump 5"), d.part("Tritanium"), d.slot(0)
	list := d.list().Rect
	for p, want := range map[image.Point]string{
		arrow: pointerHot, list.Min.Add(image.Pt(63, 40)): pointerHot, list.Min.Add(image.Pt(64, 40)): "", slot: ""} {
		if got := pointerAt(a, p); got != want {
			t.Errorf("%v has %q and not %q", p, got, want)
		}
	}

	body := top(t, a).Body()
	left, right := image.Pt(body.Min.X+designerWidth/2-1, body.Max.Y-5), image.Pt(body.Min.X+designerWidth/2, body.Max.Y-5)
	drag := func(from image.Point, want map[image.Point]string) {
		t.Helper()
		*in = append(*in, widget.Event{Kind: widget.PointerDown, Pos: from, Clicks: 1})
		update(t, a)
		for p, pointer := range want {
			if got := pointerAt(a, p); got != pointer {
				t.Errorf("a part from %v has at %v %q and not %q", from, p, got, pointer)
			}
		}
		*in = append(*in, widget.Event{Kind: widget.PointerUp, Pos: right})
		update(t, a)
	}
	part = d.part("Quick Jump 5")
	drag(part, map[image.Point]string{slot: "", d.slot(1): pointerCarry, left: pointerCarry, right: pointerCarry})
	other = d.part("Tritanium")
	drag(other, map[image.Point]string{slot: pointerCarry})
	d.carry(d.part("Quick Jump 5"), slot, widget.Event{})
	drag(slot, map[image.Point]string{slot: "", d.slot(1): pointerCarry, left: pointerRemove, right: pointerCarry})
}
