package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// viewerOf shows a battle and gives the parts of its window.
func viewerOf(t *testing.T, a *App, b *client.Battle) *battleViewer {
	t.Helper()
	a.showBattle(b)
	for _, w := range top(t, a).Kids {
		if k, ok := w.(*viewerClock); ok {
			return k.v
		}
	}
	t.Fatal("no battle is shown")
	return nil
}

func biggestBattle(t *testing.T, c *client.Client) *client.Battle {
	t.Helper()
	var most *client.Battle
	for _, battle := range c.Extras.Battles {
		head, _, _, err := battle.Decode()
		if err != nil {
			t.Fatal(err)
		}
		if b := c.Battle(head.ID); most == nil || b.LastPhase > most.LastPhase {
			most = b
		}
	}
	return most
}

// TestBattleViewer watches a battle of the golden game from its beginning to its end.
func TestBattleViewer(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	a.Settings.VCRSpeed = 0
	b := biggestBattle(t, a.Game)
	v := viewerOf(t, a, b)
	press := func(n int, down widget.Event) {
		t.Helper()
		down.Pos = middle(button(v.Dialog, firstStepButton+n).Rect)
		in.press(t, a, down)
	}
	if v.cell != 32 || v.Phase != -1 || !button(v.Dialog, 161).Disabled || !button(v.Dialog, 162).Disabled || button(v.Dialog, 163).Disabled {
		t.Fatal("the battle does not stand at its beginning")
	}
	expect(t, a, a.Text(1251, 1, b.LastPhase+2, 1, b.LastRound+1), a.Text(1252, 1))
	press(3, widget.Event{})
	if v.Phase != 0 || button(v.Dialog, 161).Disabled {
		t.Error("one step forward leads to", v.Phase)
	}
	press(3, widget.Event{Shift: true})
	press(3, widget.Event{Ctrl: true})
	if v.Phase != 110 {
		t.Error("ten and a hundred steps more lead to", v.Phase)
	}
	press(1, widget.Event{Shift: true})
	press(1, widget.Event{})
	if v.Phase != 99 {
		t.Error("eleven steps back lead to", v.Phase)
	}
	press(1, widget.Event{Ctrl: true})
	if v.Phase != -1 {
		t.Error("the steps back go beyond the beginning:", v.Phase)
	}
	press(4, widget.Event{})
	if v.Phase != b.LastPhase || !button(v.Dialog, 163).Disabled || !button(v.Dialog, 165).Disabled || button(v.Dialog, 161).Disabled {
		t.Error("the end is at", v.Phase)
	}
	press(0, widget.Event{})
	if v.Phase != -1 {
		t.Error("the beginning is at", v.Phase)
	}

	// it plays by itself, and stops at the second press
	press(2, widget.Event{})
	if !v.playing || v.Phase != 0 {
		t.Fatal("it does not play")
	}
	update(t, a)
	if v.Phase != 0 {
		t.Error("the next step does not wait")
	}
	v.changeSpeed(9)
	if a.Settings.VCRSpeed != fastest || v.next.Before(time.Now().Add(-time.Second)) {
		t.Error("the speed is", a.Settings.VCRSpeed)
	}
	for v.playing {
		before := v.Phase
		v.next = time.Time{}
		update(t, a)
		written(a) // draws the shots of each step
		if v.playing && v.Phase != before+1 {
			t.Fatal("from", before, "to", v.Phase)
		}
	}
	if v.Phase != b.LastPhase {
		t.Error("it stops at", v.Phase)
	}
	press(0, widget.Event{})
	press(2, widget.Event{})
	press(2, widget.Event{})
	if v.playing || v.Phase != 0 {
		t.Error("the second press does not stop it")
	}

	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	onlyWindow(t, a)

	a.Stack.Resize(image.Pt(1400, 900)) // there is room for the large board
	if v = viewerOf(t, a, b); v.cell != 64 {
		t.Error("the squares are", v.cell)
	}
	v.goTo(20, true)
	written(a)
	push(t, a, "Done")
	onlyWindow(t, a)
}

func TestBattleViewerSpeed(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	v := viewerOf(t, a, biggestBattle(t, a.Game))
	a.Settings.VCRSpeed = 1
	r := v.Body().Min.Add(image.Pt(v.board+textLeft+bold.Width(v.speedText())+4, line+speedGap+7))
	in.press(t, a, widget.Event{Pos: r})
	if a.Settings.VCRSpeed != 0 {
		t.Error("slower is", a.Settings.VCRSpeed)
	}
	in.press(t, a, widget.Event{Pos: r.Add(image.Pt(14, 0))})
	if a.Settings.VCRSpeed != 1 {
		t.Error("faster is", a.Settings.VCRSpeed)
	}
	if v.wait(570) != 450*time.Millisecond {
		t.Error("a step takes", v.wait(570))
	}
}

func TestBattleViewerClicks(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	got := asked(a)
	v := viewerOf(t, a, biggestBattle(t, a.Game))
	square := uint8(0)
	for square = 0; v.At(square).Stacks < 2; square++ {
	}
	stacks, _ := v.StacksAt(square)
	at := v.page.Rect.Min.Add(v.corner(int(square&15), int(square>>4))).Add(image.Pt(8, 8))
	v.Square, v.Selected = 0xff, -1
	written(a)
	in.press(t, a, widget.Event{Pos: at})
	if v.Square != square || !slices.Contains(stacks, v.Selected) {
		t.Fatalf("square %x and stack %d are selected", v.Square, v.Selected)
	}
	first := v.Selected
	in.press(t, a, widget.Event{Pos: at})
	if v.Selected == first {
		t.Error("the second click does not go to the next stack")
	}
	expect(t, a, v.SelectedText().Owner, "?")
	in.press(t, a, widget.Event{Pos: at, Right: true})
	menu, ok := a.Stack.Top().(*widget.Menu)
	if !ok || len(menu.Items) != len(stacks) {
		t.Fatal("no menu of the stacks")
	}
	a.Stack.Close(menu)
	n := slices.Index(stacks, first)
	if menu.Items[n].Checked {
		t.Error("the wrong stack is checked")
	}
	if menu.Items[n].Action(); v.Selected != first {
		t.Error("the menu selects", v.Selected)
	}
	for square = 0; v.At(square).Stacks != 0; square++ { // an empty one has no menu
	}
	in.press(t, a, widget.Event{Pos: v.page.Rect.Min.Add(v.corner(int(square&15), int(square>>4))).Add(image.Pt(8, 8)), Right: true})
	if _, ok := a.Stack.Top().(*widget.Menu); ok {
		t.Error("a menu of nothing")
	}

	beside := v.page.Rect.Min.Add(image.Pt(v.board+40, 120))
	in.press(t, a, widget.Event{Pos: beside})
	if len(*got) != 1 || (*got)[0].Kind != subjectDesign || (*got)[0].Design != v.Design(&v.Stacks[v.Selected]) || (*got)[0].Token == nil {
		t.Errorf("the description shows %+v", *got)
	}
	v.Selected = -1
	for _, e := range []struct {
		event widget.Event
		used  bool
	}{
		{widget.Event{Kind: widget.PointerDown, Pos: beside}, true},
		{widget.Event{Kind: widget.PointerUp, Pos: beside}, false},
		{widget.Event{Kind: widget.PointerDown, Pos: v.page.Rect.Min}, false},
		{widget.Event{Kind: widget.PointerDown, Pos: v.page.Rect.Min.Add(image.Pt(60, v.board+40))}, false},
	} {
		if v.click(a.Stack, e.event) != e.used {
			t.Errorf("%+v", e)
		}
	}
	if len(*got) != 1 {
		t.Error("something is explained without a selection")
	}
}

// volley makes up a battle in which stack 0 fires at stack 1, two squares to the right, and at stack 2.
func volley(t *testing.T, a *App) *battleViewer {
	t.Helper()
	c := a.Game
	c.Extras.Battles = []files.Battle{files.NewBattle(engine.BattleRecord{ID: 9, SideCount: 2, Players: 3, PlanetID: client.None}, []engine.BattleToken{
		{ObjectID: 1, Kind: 2, Square: 0x44, ShipCount: 10},
		{ObjectID: 600, Owner: 1, Kind: 2, Square: 0x46, ShipCount: 4},
		{ObjectID: 601, Owner: 1, Kind: 2, Square: 0x74, ShipCount: 1},
	}, []files.BattleSteps{{BattleStep: engine.BattleStep{Square: 0x44}, Hits: []engine.BattleHit{
		{Stack: 1, Effects: client.HitBeam}, {Stack: 1, Effects: client.HitTorpedo, Killed: 1}, {Stack: 2, Effects: client.HitTorpedo | client.HitBlueBeam},
	}}})}
	b := c.Battle(9)
	if b == nil {
		t.Fatal("no battle")
	}
	return viewerOf(t, a, b)
}

func TestShots(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	a.Settings.VCRSpeed = 0
	v := volley(t, a)
	if v.shots() != nil {
		t.Error("shots before the battle")
	}
	v.playing = true
	v.goTo(0, true)
	all := v.shots()
	if want := []shot{{1, client.HitBeam | client.HitTorpedo}, {2, client.HitTorpedo | client.HitBlueBeam}}; !slices.Equal(all, want) {
		t.Fatalf("the shots are %+v", all)
	}
	if v.flight(all[0]) != 16 || v.flight(all[1]) != 24 || v.flight(shot{target: 1, effects: client.HitBeam}) != 0 {
		t.Error("the torpedoes have", v.flight(all[0]), v.flight(all[1]), "pictures")
	}
	if !v.flying() {
		t.Error("no torpedo flies")
	}
	v.next = time.Time{}
	update(t, a)
	if !v.playing {
		t.Error("the next step does not wait for the torpedoes")
	}
	for _, pictures := range []int{0, 5, 20, 39} { // of the first one, then of the second one
		v.started = time.Now().Add(-time.Duration(pictures) * 35 * time.Millisecond)
		if v.picture() < pictures || !v.flying() {
			t.Error("picture", v.picture(), "and not", pictures)
		}
		written(a)
	}
	v.started = time.Now().Add(-41 * 35 * time.Millisecond)
	if v.flying() {
		t.Error("the torpedoes still fly")
	}
	written(a)
	update(t, a)
	if v.playing {
		t.Error("it plays beyond the end")
	}
	a.Settings.VCRSpeed = fastest
	if v.goTo(0, true); v.flying() || !v.started.IsZero() {
		t.Error("torpedoes fly at the highest speed")
	}
	v.Stacks[1].Square = v.Stacks[0].Square // none are shown within a square
	written(a)
	v.Selected = 0
	v.Stacks[0].ShipCount = 0
	written(a)
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
}

func TestMuzzles(t *testing.T) {
	v := &battleViewer{cell: 32}
	from := image.Pt(100, 100)
	left, right, up, down := image.Pt(90, 100), image.Pt(110, 100), image.Pt(100, 90), image.Pt(100, 110)
	for _, test := range []struct {
		way     image.Point // from the target
		beams   [2]image.Point
		torpedo image.Point
	}{
		{image.Pt(0, 4), [2]image.Point{right, left}, up},
		{image.Pt(1, -4), [2]image.Point{right, left}, down},
		{image.Pt(4, 0), [2]image.Point{up, down}, left},
		{image.Pt(-4, 1), [2]image.Point{up, down}, right},
		{image.Pt(3, 3), [2]image.Point{up, left}, image.Pt(90, 90)},
		{image.Pt(-1, -2), [2]image.Point{down, right}, image.Pt(110, 110)},
	} {
		if beams, torpedo := v.muzzles(from, test.way); beams != test.beams || torpedo != test.torpedo {
			t.Errorf("%v: %v %v", test.way, beams, torpedo)
		}
	}
}

func TestStacksOfASquare(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	var got []string
	c := &widget.Canvas{Image: ebiten.NewImage(100, 100), Scale: 1, OnText: func(_ image.Point, s string) { got = append(got, s) }}
	a.Assets.drawStacks(c, image.Point{}, 0, 3, 3, 12, false)
	if !slices.Equal(got, []string{"3", "12"}) {
		t.Error("a large square has", got)
	}
	got = nil
	a.Assets.drawStacks(c, image.Point{}, 0, 3, 1, 1, false)
	a.Assets.drawStacks(c, image.Point{}, 0, 3, 3, 12, true)
	if got != nil {
		t.Error("a small square or one ship has", got)
	}
}

func TestBattleFocus(t *testing.T) {
	a, in := openGame(t, richYear, 1)
	v := viewerOf(t, a, biggestBattle(t, a.Game))
	play, done := button(v.Dialog, firstStepButton+playButton), button(v.Dialog, widget.IDOK)
	if a.Stack.Focused() != play {
		t.Errorf("%T has the focus at the beginning", a.Stack.Focused())
	}
	v.goTo(v.LastPhase, false)
	if a.Stack.Focused() != done {
		t.Errorf("%T has the focus at the end", a.Stack.Focused())
	}
	v.goTo(v.Phase-1, false)
	if a.Stack.Focused() != done {
		t.Error("a step back moves the focus")
	}
	v.goTo(-1, false)
	in.key(t, a, widget.Event{Key: widget.KeySpace})
	if !v.playing {
		t.Error("the space bar does not play")
	}
}
