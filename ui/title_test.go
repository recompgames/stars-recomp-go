package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestTitle(t *testing.T) {
	a, in := newProgram(t) // 1000 by 720
	press := func(b *widget.Button) { in.press(t, a, widget.Event{Pos: middle(b.Rect)}) }
	b := a.main().title.buttons
	for n, x := range []int{62, 312, 562, 812} { // 125 wide, a gap of 125
		if want := image.Rect(x, 656, x+125, 688); b[n].Rect != want || b[n].Text != a.Text(475+n) {
			t.Errorf("button %d: %q at %v and not at %v", n, b[n].Text, b[n].Rect, want)
		}
	}
	texts := []string{a.Text(551, 2, 60, 'i')} // and the original's line about its distribution is left out
	for _, w := range a.main().title.children() {
		texts = append(texts, strings.ReplaceAll(w.(*widget.Button).Text, "&", ""))
	}
	got := map[string]bool{}
	for _, s := range written(a) {
		got[s] = true // the text of a button that is off is written twice
	}
	for _, s := range texts {
		if !got[s] {
			t.Errorf("%q is not on the title", s)
		}
		delete(got, s)
	}
	if len(got) != 0 {
		t.Errorf("more is on the title: %v", got)
	}
	if m := a.main(); m.cursor(m.places.command.Min) != "" || m.Handle(a.Stack, widget.Event{Kind: widget.PointerDown, Pos: image.Pt(m.places.x+1, 300)}) {
		t.Error("the lines between the panes are there")
	}
	press(b[2])
	if onlyWindow(t, a); a.Game != nil || !b[2].Disabled {
		t.Error("there is a last game")
	}
	for n, id := range map[int]int{0: idStart, 1: 0} {
		press(b[n])
		if d := top(t, a); id != 0 && button(d, id) == nil {
			t.Errorf("button %d shows %q", n, d.Title)
		}
		in.key(t, a, widget.Event{Key: widget.KeyEscape})
		onlyWindow(t, a)
	}
	for _, b := range a.main().title.network {
		press(b)
		top(t, a)
		in.key(t, a, widget.Event{Key: widget.KeyEscape})
		onlyWindow(t, a)
	}

	folder := t.TempDir()
	newTinyGame(t, a, folder)
	if a.main().titled() {
		t.Error("the title covers the game")
	}
	a.Command(CmdClose)
	b = a.main().title.buttons
	if !a.main().titled() || b[2].Disabled {
		t.Fatal("no title after the game, or it cannot be continued")
	}
	press(b[2])
	if a.Game == nil {
		t.Fatalf("the game does not go on: %q", written(a))
	}
	a.Command(CmdClose)
	if err := os.Remove(filepath.Join(folder, "Tiny.m1")); err != nil {
		t.Fatal(err)
	}
	a.ShowGame(nil, "")
	if b = a.main().title.buttons; !b[2].Disabled {
		t.Error("a game without a file can be continued")
	}

	// on a small screen the buttons are wider and lower
	a.Stack.Resize(image.Pt(520, 400))
	a.main().resize(a.Stack.Size)
	if want := image.Rect(-5, 342, 135, 368); b[0].Rect != want || b[0].Style.Size != 0 {
		t.Error("the first button is at", b[0].Rect, "and not at", want)
	}
	b[3].Click()
	if a.Update() != ebiten.Termination {
		t.Error("the program goes on")
	}
}

func TestNoHostNames(t *testing.T) {
	a, _ := newProgram(t)
	a.Settings.NoHostNames = true
	folder := t.TempDir()
	twoPeople(t, a, folder)
	a.openPath(filepath.Join(folder, "Three.hst"))
	expect(t, a, " "+a.Text(701), " "+a.Text(700))
	for n := range 3 {
		name := client.RaceName(&mustStatus(t, a, folder)[n].Race, client.NameForm{Plural: true})
		if strings.Contains(strings.Join(written(a), "\n"), name) {
			t.Error("the host sees the name", name)
		}
	}
	n := &newGame{wizard: wizard{a: a}, own: []ownRace{{newgame.StandardRace(0, a.Assets.Data), "own.r1"}}}
	ownChoice := newgame.Choice{Plays: newgame.PlaysOwnRace}
	own := n.choiceText(ownChoice)
	a.Settings.NoHostNames = false
	if with := n.choiceText(ownChoice); own != " own.r1" || !strings.Contains(with, "own.r1") || with == own {
		t.Errorf("%q, and with the name %q", own, with)
	}
}

// styles draws the window and tells how a text looks.
func styles(a *App, text string) (all []widget.Style) {
	a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(a.Stack.Size.X, a.Stack.Size.Y), Scale: 1, OnStyle: func(s string, st widget.Style) {
		if s == text {
			all = append(all, st)
		}
	}})
	return all
}

func TestItalicText(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	c := a.Game
	p := c.Game.PlanetByID(c.ID)
	alchemy, factory := engine.PackProdItem(engine.ProdAutoAlchemy, 3, engine.ProdClassPlanet), engine.PackProdItem(engine.ProdFactory, 2, engine.ProdClassPlanet)
	p.Queue = []engine.ProdItem{alchemy, factory}
	c.Show(engine.ObjectPlanet, c.ID)
	a.Refresh()
	check := func(where string) {
		t.Helper()
		for _, e := range p.Queue {
			all := styles(a, c.ItemName(p, e))
			if len(all) == 0 {
				t.Errorf("%s: %q is not written", where, c.ItemName(p, e))
			}
			for _, st := range all {
				if st.Italic != client.Automatic(e) || !st.Bold {
					t.Errorf("%s: %q looks like %+v", where, c.ItemName(p, e), st)
				}
			}
		}
	}
	check("tile")
	a.Command(CmdProduction)
	check("dialog")
	top(t, a).Cancel.Click()
	a.Command(CmdPlanets)
	p.Queue = p.Queue[:1]
	seen := false
	w := a.reports.open
	for column := range w.Columns() {
		for _, cell := range w.Cell(0, column) {
			if cell.Italic {
				seen = true
				var got widget.Style
				w.drawCell(&widget.Canvas{Image: ebiten.NewImage(200, 20), Scale: 1, OnStyle: func(s string, st widget.Style) {
					if s == cell.Text {
						got = st
					}
				}}, image.Rect(0, 0, 200, 20), 0, column)
				if !got.Italic {
					t.Errorf("report: %q looks like %+v", cell.Text, got)
				}
			}
		}
	}
	if !seen {
		t.Error("no cell of the report is in italics")
	}
}

func TestArrowOff(t *testing.T) {
	b := newArrow(image.Rect(10, 10, 26, 26), true, 1, nil)
	draw := func() map[color.Color][]image.Rectangle {
		all := map[color.Color][]image.Rectangle{}
		b.Draw(&widget.Canvas{Image: ebiten.NewImage(40, 40), Scale: 1, OnFill: func(r image.Rectangle, col color.Color) {
			if r.Dx() == 1 && r.Dy() < 8 { // the columns of the arrow, not the edges of the button
				all[col] = append(all[col], r)
			}
		}})
		return all
	}
	on := draw()
	b.Disabled = true
	off := draw()
	if len(on) != 1 || len(on[widget.Black]) != 4 {
		t.Fatal("an arrow that can be used:", on)
	}
	if len(off[widget.Black]) != 0 || len(off[widget.Light]) != 4 || len(off[widget.Shadow]) != 4 {
		t.Fatal("an arrow that is off:", off)
	}
	for n, r := range on[widget.Black] {
		if off[widget.Light][n] != r || off[widget.Shadow][n] != r.Sub(image.Pt(1, 1)) {
			t.Error("the grey arrow is at", off)
		}
	}
}

func TestPlanOfTile(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	c := a.Game
	const fleet = 3
	show(a, engine.ObjectFleet, fleet)
	plan := func() uint8 { return c.Game.FleetByID(fleet).BattlePlan }
	pick := func(n int) {
		widget.Find[*widget.DropDown](top(t, a), 1054).Choose(n)
		top(t, a).Default.Click()
	}
	a.Command(CmdBattlePlans) // from the menu the fleet keeps its plan
	if pick(1); plan() != 0 {
		t.Error("the menu gives the fleet plan", plan())
	}
	for _, list := range inWindow[*widget.DropDown](a) {
		if len(list.Rows) > 0 && list.Rows[0] == a.Text(883) {
			list.Choose(0)
			if pick(1); plan() != 1 || list.Index != 2 {
				t.Error("the fleet has plan", plan(), "and the list shows line", list.Index)
			}
			onlyWindow(t, a)
			return
		}
	}
	t.Error("no list of plans")
}
