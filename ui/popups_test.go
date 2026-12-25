package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// popupTexts opens a pop-up and gives the texts in it, and closes it.
func popupTexts(t *testing.T, a *App, s subject, at image.Point) []string {
	t.Helper()
	before := len(written(a))
	a.showInfo(s, at)
	p, ok := a.Stack.Top().(*popup)
	if !ok {
		t.Fatalf("%+v: no pop-up but %T", s, a.Stack.Top())
	}
	if screen := (image.Rectangle{Max: a.Stack.Size}); !p.box.In(screen) {
		t.Errorf("%+v: the pop-up is at %v", s, p.box)
	}
	out := written(a)[before:]
	a.Stack.Dispatch(widget.Event{Kind: widget.PointerUp, Pos: at})
	if a.Stack.Top() == p {
		t.Errorf("%+v: the pop-up stays", s)
	}
	return out
}

func TestPopups(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	c := a.Game
	home := c.Me().HomePlanetID
	fleet := c.Game.Fleets[slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.Owner == c.Player })]
	slot := slices.IndexFunc(fleet.ShipCount[:], func(n uint16) bool { return n > 0 })
	at := image.Pt(500, 400)
	name := c.PlayerName(2, client.NameForm{Start: true, Plural: true, Article: true})
	for _, test := range []struct {
		subject subject
		want    []string
	}{
		{subject{Kind: subjectMineral, Planet: home, Index: 1}, []string{"Boranium", a.Text(607), client.Format("%dkT", c.ExplainMineral(home, 1).OnSurface), a.Text(608)}},
		{subject{Kind: subjectPlayer, Player: 2}, []string{name, a.Text(604, 3)}},
		{subject{Kind: subjectPlace, Planet: home}, []string{c.PlanetName(home), client.Format("%d", int(home)+1), client.Format("%d", int(c.Game.Positions[home].X))}},
		{subject{Kind: subjectFleet, Fleet: fleet}, []string{"#", c.DesignName(c.Player, slot), client.Format("%d", fleet.Ships(slot))}},
		{subject{Kind: subjectText, Text: "Hello"}, []string{"Hello"}},
	} {
		got := popupTexts(t, a, test.subject, at)
		for _, want := range test.want {
			if !slices.Contains(got, want) {
				t.Errorf("%q is not in %q", want, got)
			}
		}
	}
	for _, s := range []subject{
		{Kind: subjectEnvironment, Planet: home}, {Kind: subjectColonists, Planet: home}, {Kind: subjectInstallations, Planet: home, Index: 1},
		{Kind: subjectResources, Planet: home}, {Kind: subjectFixedOrders},
	} {
		if got := popupTexts(t, a, s, image.Pt(3, 3)); len(got) == 0 {
			t.Errorf("%+v says nothing", s)
		}
	}

	// a planet that was never seen has no known minerals
	for n := range c.Game.Positions {
		if c.Game.PlanetByID(uint16(n)) == nil {
			if got := popupTexts(t, a, subject{Kind: subjectMineral, Planet: uint16(n)}, at); !slices.Contains(got, a.Text(590)) || slices.Contains(got, a.Text(608)) {
				t.Errorf("an unknown planet has %q", got)
			}
			break
		}
	}

	fleet.Damage[slot] = 50<<engine.FleetDamageShift | 100
	if got := popupTexts(t, a, subject{Kind: subjectFleet, Fleet: fleet}, at); !slices.Contains(got, a.Text(822)) || !slices.Contains(got, client.DamageText(fleet, slot)) {
		t.Errorf("a damaged fleet has %q", got)
	}
	if got := popupTexts(t, a, subject{Kind: subjectFleet, Fleet: &engine.Fleet{}}, at); !slices.Equal(got, []string{a.Text(605)}) {
		t.Errorf("a fleet without ships has %q", got)
	}

	// the parts and designs are shown by other functions
	var part engine.DesignSlot
	var design *engine.ShipDesign
	a.explainPart = func(p engine.DesignSlot, _ image.Point) { part = p }
	a.explainDesign = func(s subject, _ image.Point) { design = s.Design }
	a.showInfo(subject{Kind: subjectPart, Part: engine.DesignSlot{Category: 4, Item: 2}}, at)
	a.showInfo(subject{Kind: subjectDesign, Design: &c.Game.ShipDesigns[0][0]}, at)
	if part.Item != 2 || design != &c.Game.ShipDesigns[0][0] {
		t.Error("a part or a design is not shown")
	}

	a.explainText(1025, 100, at)
	shown := a.Stack.Top().(*popup)
	if shown.box.Dx() > 102 || !shown.Handle(a.Stack, widget.Event{Kind: widget.PointerDown}) || shown.Handle(a.Stack, widget.Event{Kind: widget.Wheel}) {
		t.Error("the text is in", shown.box)
	}
	written(a)
	a.Stack.Close(shown)

	a.openPopup(at, image.Pt(20, 20), true, func(*widget.Canvas, image.Rectangle) {})
	written(a)
}

func TestFlow(t *testing.T) {
	width := func(s string) int { return widget.Style{}.Width(s) }
	for _, test := range []struct {
		text string
		room int
		want []string
	}{
		{"one two", 500, []string{"one two"}},
		{"one two", width("one two") - 1, []string{"one", "two"}},
		{"incomprehensible", 10, []string{"incomprehensible"}}, // not broken
		{"one  two", width("one") + 1, []string{"one", "two"}},
		{"one two ", width("one two"), []string{"one two "}},
	} {
		f := flow{}
		f.wrap(client.Span{Text: test.text}, test.room)
		var got []string
		for _, s := range f.out {
			got = append(got, s.Text)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%q in %d: %q", test.text, test.room, got)
		}
	}
	line := []client.Span{{Text: "a"}}
	_, plain := placeSpans(client.Explanation{Lines: [][]client.Span{line, line}})
	_, gap := placeSpans(client.Explanation{Lines: [][]client.Span{line, nil, line}})
	_, half := placeSpans(client.Explanation{Lines: [][]client.Span{{{Text: "a"}, {Text: "b"}}, nil, line}})
	if gap.Y-plain.Y != widget.LineHeight || half.Y-plain.Y != widget.LineHeight/2 {
		t.Error("the gaps are", gap.Y-plain.Y, half.Y-plain.Y)
	}
	_, titled := placeSpans(client.Explanation{Title: "T", Width: 90, Flow: [][]client.Span{line}})
	_, bare := placeSpans(client.Explanation{Width: 90, Flow: [][]client.Span{line}})
	if titled.Y-bare.Y != widget.LineHeight+popupMargin {
		t.Error("with a title it is higher by", titled.Y-bare.Y)
	}
}

func TestAbout(t *testing.T) {
	a, in := newProgram(t)
	a.Command(CmdAbout)
	expect(t, a, a.Text(551, 2, 60, 'i'))
	roll := func(steps int) {
		for range steps {
			for _, w := range top(t, a).Kids {
				if k, ok := w.(*clock); ok {
					k.next = time.Time{}
					k.Tick(a.Stack)
				}
			}
		}
	}
	const perLine, around = (line + 1) / 2, 82 // steps, lines
	first := a.Text(624)
	if hasText(a, first) {
		t.Error("the credits do not begin below")
	}
	roll(8 * perLine)
	if !hasText(a, first) {
		t.Errorf("%q does not roll in", first)
	}
	roll(around * perLine)
	if !hasText(a, first) {
		t.Errorf("%q does not come again", first)
	}
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	onlyWindow(t, a)
}

func TestAboutVersion(t *testing.T) {
	a, _ := newProgram(t)
	a.Command(CmdAbout)
	expect(t, a, "This program: version "+stars.Version())
}

func TestPopupSize(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	size := func(open func()) image.Point {
		t.Helper()
		open()
		p := a.Stack.Top().(*popup)
		a.Stack.Close(p)
		return p.box.Size()
	}
	at := image.Pt(500, 500)
	if got := size(func() { a.showPart(engine.DesignSlot{Category: 4, Item: 2}, at) }); got.X != 344 {
		t.Error("the pop-up of a part is", got)
	}
	if got := size(func() { a.showDesign(subject{Design: &a.Game.Game.ShipDesigns[0][0]}, at) }); got.X != 340 {
		t.Error("the pop-up of a design is", got)
	}
	if got := size(func() { a.explainPlace(a.Game.Me().HomePlanetID, at) }); got.Y != 60 {
		t.Error("the pop-up of a place is", got)
	}
	const short = 590
	if got, want := size(func() { a.explainText(short, 180, at) }), (widget.Style{}).Width(a.Text(short))+10; got.X != want {
		t.Errorf("the pop-up of a short text is %v and not %d wide", got, want)
	}

	a.showExplanation(client.Explanation{Title: "Title", Width: 192, Flow: [][]client.Span{{{Text: strings.Repeat("word ", 50)}}}}, at)
	p := a.Stack.Top().(*popup)
	x := -1
	p.Draw(&widget.Canvas{Image: ebiten.NewImage(800, 600), Scale: 1, OnText: func(p image.Point, s string) {
		if s == "Title" {
			x = p.X
		}
	}})
	if middle, want := x+bold.Width("Title")/2, p.box.Min.X+1+(p.box.Dx()-10)/2; middle < want-1 || middle > want+1 {
		t.Errorf("the middle of the title is at %d and not at %d", middle, want)
	}
}
