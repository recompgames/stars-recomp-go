package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// designing opens the designer in the tenth year of a game.
func designing(t *testing.T) (*App, *events, *designerTest) {
	t.Helper()
	a, in := openGame(t, "people/year_10", 1)
	a.Command(CmdShipDesign)
	return a, in, &designerTest{t: t, a: a, in: in}
}

type designerTest struct {
	t  *testing.T
	a  *App
	in *events
}

func (d *designerTest) screen() client.DesignerScreen { return d.a.designing() }

func (d *designerTest) lines() *widget.DropDown { return inWindow[*widget.DropDown](d.a)[0] }

func (d *designerTest) list() *partList { return inWindow[*partList](d.a)[0] }

// view presses a radio button.
func (d *designerTest) view(text string) {
	d.t.Helper()
	for _, r := range inWindow[*widget.Radio](d.a) {
		if strings.ReplaceAll(r.Text, "&", "") == text {
			d.in.press(d.t, d.a, widget.Event{Pos: middle(r.Rect)})
			return
		}
	}
	d.t.Fatalf("no view %q", text)
}

// line chooses a line of the drop-down list by its text.
func (d *designerTest) line(text string) {
	d.t.Helper()
	n := slices.Index(d.lines().Rows, text)
	if n < 0 {
		d.t.Fatalf("no line %q in %q", text, d.lines().Rows)
	}
	d.lines().Choose(n)
}

// slot is the middle of a slot of the hull.
func (d *designerTest) slot(n int) image.Point {
	place := d.a.Game.Game.Hull(d.screen().Design.Hull).Slots[n].Place
	return d.a.Stack.Top().(*widget.Dialog).Body().Min.Add(image.Pt(designerWidth-330+slotSize/2, 32+slotSize/2)).Add(image.Pt(int(place&15), int(place>>4)).Mul(slotSize / 2))
}

// part is the picture of a part in the list, which is scrolled there.
func (d *designerTest) part(name string) image.Point {
	d.t.Helper()
	l := d.list()
	for n := range l.Rows {
		l.ScrollTo(n)
		if d.name(n) == name {
			return l.Rect.Min.Add(image.Pt(30, 30+(n-l.Top())*partRowHeight))
		}
	}
	d.t.Fatalf("no part %q", name)
	return image.Point{}
}

// name is what the list shows in a row; its rows hold no texts.
func (d *designerTest) name(row int) (name string) {
	c := &widget.Canvas{Image: ebiten.NewImage(300, partRowHeight), Scale: 1, OnText: func(_ image.Point, s string) { name = s }}
	d.list().DrawRow(c, row, image.Rect(0, 0, 300, partRowHeight), false)
	return name
}

// carry moves a part with the mouse, with keys held down when it is dropped.
func (d *designerTest) carry(from, to image.Point, drop widget.Event) {
	d.t.Helper()
	*d.in = append(*d.in, widget.Event{Kind: widget.PointerDown, Pos: from, Clicks: 1}, widget.Event{Kind: widget.PointerMove, Pos: to})
	update(d.t, d.a)
	written(d.a)
	drop.Kind, drop.Pos = widget.PointerUp, to
	*d.in = append(*d.in, drop)
	update(d.t, d.a)
}

func (d *designerTest) slotIs(n int, want engine.DesignSlot) {
	d.t.Helper()
	if got := d.screen().Design.Slots[n]; got != want {
		d.t.Errorf("slot %d holds %v, not %v", n, got, want)
	}
}

func TestDesignerViews(t *testing.T) {
	a, in, d := designing(t)
	expect(t, a, "Ship & Starbase Designer", "Smaugarian Peeping Tom", "Cost of one Smaugarian Peeping Tom", "0 of 1", "300mg", "20dp", "(none)", "Mass: 17kT", "1 / ¾")
	built := func() {
		t.Helper()
		s := d.screen().Design
		expect(t, a, fmt.Sprintf("%d of %d", s.TotalRemaining, s.TotalBuilt))
	}
	d.line("Design 8")
	built()
	if !buttonOf(t, a, "Edit Selected Design").Disabled || buttonOf(t, a, "Delete Selected Design").Disabled {
		t.Error("a design with ships can be deleted but not changed")
	}
	d.view("Available Hull Types")
	expect(t, a, "Small Freighter", "Cost of one Small Freighter Hull", "Cargo", "70kT", "max", "needs 1", "130mg")
	d.line("Galleon")
	expect(t, a, "Cost of one Galleon Hull")
	d.view("Enemy Hulls")
	if s := d.screen(); s.View != client.DesignerEnemy || len(d.lines().Rows) != 7 {
		t.Errorf("%d designs of the others: %q", len(d.lines().Rows), d.lines().Rows)
	}
	enemies := a.Game.ForeignDesigns(false)
	whole := slices.IndexFunc(enemies, func(p client.DesignPlace) bool { return a.Game.Design(p).Version == engine.InfoLevelEverything })
	d.lines().Choose(whole)
	expect(t, a, "Cost of one "+client.Text(a.Game.Design(enemies[whole]).Name[:]), a.Text(1181))
	in.press(t, a, widget.Event{Pos: a.Stack.Top().(*widget.Dialog).Body().Min.Add(image.Pt(250, 320))}) // beside the slots
	// a design of which only the hull was seen looks like the bare hull
	enemy := a.Game.Design(a.Game.ForeignDesigns(false)[1])
	enemy.Version = engine.InfoLevelEverything - 1
	d.lines().Choose(1)
	if got := d.screen().Design; got.Hull != enemy.Hull || got.Slots[0].Count != 0 {
		t.Errorf("the hull is shown as %+v", got)
	}
	d.view("Components")
	if s := d.screen(); s.View != client.DesignerParts || !buttonOf(t, a, "Copy Selected Design").Disabled {
		t.Errorf("%+v", s)
	}
	d.in.press(t, a, widget.Event{Pos: d.part("Tritanium").Add(image.Pt(100, 0))}) // the name, not the picture
	expect(t, a, "Cost of one Tritanium", "Mass: 60kT")
	d.in.press(t, a, widget.Event{Pos: d.part("Tritanium")})
	if a.Stack.Top() != widget.Widget(inWindow[*widget.Dialog](a)[0]) {
		t.Error("a part moves although nothing is edited")
	}
	d.line("Bombs")
	expect(t, a, "Lady Finger Bomb")

	d.view("Starbases")
	d.view("Existing Designs")
	expect(t, a, "Cost of one Starbase", "Unlimited", "Space", "Dock", "8 of 16", "14 / --", "182")
	d.line("Design 21")
	built()
	d.view("Enemy Hulls")
	if len(d.lines().Rows) != 3 {
		t.Errorf("%q", d.lines().Rows)
	}
	for _, p := range a.Game.ForeignDesigns(true) {
		a.Game.Design(p).Flags |= engine.DesignFree
	}
	d.view("Existing Designs")
	d.view("Enemy Hulls")
	if s := d.screen(); s.Choice != -1 || s.Design != (engine.ShipDesign{}) {
		t.Errorf("without enemies: %+v", s)
	}
	d.in.press(t, a, widget.Event{Pos: a.Stack.Top().Common().Rect.Max.Sub(image.Pt(200, 200))})
	d.in.button(t, a, "Done")
	if a.designing != nil || len(a.Stack.Layers()) != 1 {
		t.Error("the designer stays open")
	}
}

func TestDesignerEdits(t *testing.T) {
	a, in, d := designing(t)
	c := a.Game
	before := len(c.OwnDesigns(false))
	d.view("Available Hull Types")
	d.line("Destroyer")
	in.button(t, a, "Copy Selected Design")
	if s := d.screen(); s.View != client.DesignerEdits || len(c.OwnDesigns(false)) != before+1 {
		t.Fatalf("%+v", s)
	}
	in.button(t, a, "OK") // there is no engine yet
	if d, ok := a.Stack.Top().(*widget.Dialog); !ok || d.Title != "Stars!" {
		t.Error("a ship without an engine is accepted")
	}
	in.button(t, a, "OK")

	const jump, laser = 1, 0
	engines := engine.DesignSlot{Category: engine.PartsEngines, Item: jump, Count: 1}
	d.carry(d.part("Quick Jump 5"), d.slot(0), widget.Event{})
	d.slotIs(0, engines)
	expect(t, a, "Cost of one Quick Jump 5", "1 of 1")
	weapon := slices.IndexFunc(c.Game.Hull(d.screen().Design.Hull).Slots[:], func(s gamedata.HullSlot) bool { return s.Categories&engine.PartsBeams != 0 })
	armor := slices.IndexFunc(c.Game.Hull(d.screen().Design.Hull).Slots[:], func(s gamedata.HullSlot) bool { return s.Categories&engine.PartsArmor != 0 && s.Max >= 2 })
	in.press(t, a, widget.Event{Pos: d.slot(armor)}) // an empty slot tells what it takes
	expect(t, a, strings.Split(c.SlotNeeds(c.Game.Hull(d.screen().Design.Hull).Slots[armor]), "\n")[0])
	d.carry(d.part("Tritanium"), d.slot(weapon), widget.Event{}) // does not fit
	d.slotIs(weapon, engine.DesignSlot{})
	d.carry(d.part("Tritanium"), d.slot(armor), widget.Event{Shift: true})
	plates := engine.DesignSlot{Category: engine.PartsArmor, Count: 2}
	d.slotIs(armor, plates)
	in.press(t, a, widget.Event{Pos: d.slot(armor)})
	expect(t, a, "Cost of 2 Tritaniums", "Mass: 120kT")
	d.carry(d.part("Laser"), d.slot(weapon), widget.Event{})
	d.slotIs(weapon, engine.DesignSlot{Category: engine.PartsBeams, Item: laser, Count: 1})

	// taken out to the left half, one at a time, and dropped beside the slots to the right
	d.carry(d.slot(armor), d.part("Tritanium"), widget.Event{})
	plates.Count = 1
	d.slotIs(armor, plates)
	d.carry(d.slot(armor), d.slot(armor).Add(image.Pt(0, 200)), widget.Event{})
	d.slotIs(armor, plates)

	// the keys do nothing while the mouse holds a part
	*in = append(*in, widget.Event{Kind: widget.PointerDown, Pos: d.slot(armor), Clicks: 1})
	update(t, a)
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	in.key(t, a, widget.Event{Key: widget.KeyEnter})
	if s := d.screen(); s.View != client.DesignerEdits {
		t.Error("a key ended the change")
	}
	*in = append(*in, widget.Event{Kind: widget.PointerUp, Pos: d.slot(armor)})
	update(t, a)

	picture := d.screen().Design.Picture
	arrows := inWindow[*arrowButton](a)
	in.press(t, a, widget.Event{Pos: middle(arrows[1].Rect)})
	if d.screen().Design.Picture == picture {
		t.Error("the picture stays")
	}
	in.press(t, a, widget.Event{Pos: middle(arrows[0].Rect)})
	if d.screen().Design.Picture != picture {
		t.Error("the picture does not come back")
	}

	name := inWindow[*widget.TextField](a)[0]
	name.SetText("")
	a.Stack.SetFocus(name)
	in.typed(t, a, strings.Repeat("W", 30))
	if text := name.Text(); len(text) >= 30 || (widget.Style{}).Width(text) > 160 {
		t.Errorf("the name grows to %q", text)
	}
	name.SetText("")
	in.typed(t, a, "Wasp")
	in.button(t, a, "OK")
	if s := d.screen(); s.View != client.DesignerExisting || client.Text(s.Design.Name[:]) != "Wasp" || s.Design.Slots[0] != engines {
		t.Errorf("after OK: %+v", s)
	}

	log := len(c.Log())
	in.button(t, a, "Edit Selected Design")
	d.carry(d.slot(armor), d.part("Tritanium"), widget.Event{Ctrl: true})
	if left := d.screen().Design.Slots[armor].Count; left != 0 {
		t.Errorf("%d plates are left", left)
	}
	in.button(t, a, "Cancel")
	d.line("Wasp")
	if d.slotIs(armor, plates); len(c.Log()) != log {
		t.Error("a cancelled change is an order")
	}
	in.button(t, a, "Copy Selected Design")
	if got := inWindow[*widget.TextField](a)[0].Text(); got != "Wasp (2)" {
		t.Errorf("the copy is called %q", got)
	}
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	if len(c.OwnDesigns(false)) != before+1 || a.designing != nil {
		t.Errorf("%d designs, not %d", len(c.OwnDesigns(false)), before+1)
	}
}

// hold presses a button of the mouse, runs check and lets it go.
func (e *events) hold(t *testing.T, a *App, at image.Point, right bool, check func()) {
	t.Helper()
	*e = append(*e, widget.Event{Kind: widget.PointerDown, Pos: at, Clicks: 1, Right: right})
	update(t, a)
	check()
	*e = append(*e, widget.Event{Kind: widget.PointerUp, Pos: at, Right: right})
	update(t, a)
}

func TestDesignerExplains(t *testing.T) {
	a, in := openGame(t, "people/year_10", 1)
	a.Game.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitHyperExpansion // it has an engine for one hull only
	a.Command(CmdShipDesign)
	d := &designerTest{t: t, a: a, in: in}
	in.hold(t, a, d.slot(0), true, func() { expect(t, a, "Quick Jump 5", "Fuel Usage vs. Warp Speed", "Available") })
	in.button(t, a, "Copy Selected Design")
	in.hold(t, a, d.part("Laser"), true, func() { expect(t, a, "Laser", "Power:  ", "Range:  ") })
	in.hold(t, a, d.part("Settler's Delight"), false, func() {
		if _, ok := a.Stack.Top().(*popup); !ok {
			t.Error("nothing tells why the engine cannot be used")
		}
	})
}

func TestDesignerDeletes(t *testing.T) {
	a, in, d := designing(t)
	c := a.Game
	count := len(c.OwnDesigns(false))
	in.button(t, a, "Delete Selected Design") // no ships, no question
	if count--; len(c.OwnDesigns(false)) != count {
		t.Fatal("not deleted")
	}
	d.line("Design 12")
	in.button(t, a, "Delete Selected Design")
	expect(t, a, "Delete Design")
	in.key(t, a, widget.Event{Key: widget.KeyEnter}) // that is a no
	if len(c.OwnDesigns(false)) != count {
		t.Error("deleted by Enter")
	}
	in.button(t, a, "Delete Selected Design")
	in.button(t, a, "Yes")
	if count--; len(c.OwnDesigns(false)) != count || slices.Contains(d.lines().Rows, "Design 12") {
		t.Error("not deleted after a yes")
	}
	for c.HasFreeDesign(false) {
		if _, err := c.CopyHull(4); err != nil {
			t.Fatal(err)
		}
	}
	d.view("Available Hull Types")
	if !buttonOf(t, a, "Copy Selected Design").Disabled {
		t.Error("a copy without room")
	}
}

func TestResearchDialog(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	c := a.Game
	a.Command(CmdResearch)
	expect(t, a, "Weapons, Tech Level 4", "280", "3 years   ", "125", "110", "15", "Beta Torpedo", "Phaser Bazooka")
	press := func(field string) {
		for _, r := range inWindow[*widget.Radio](a) {
			if r.Text == field {
				in.press(t, a, widget.Event{Pos: middle(r.Rect)})
			}
		}
	}
	press("Energy")
	expect(t, a, "Energy, Tech Level 4")
	next := inWindow[*widget.DropDown](a)[0]
	lowest := len(next.Rows) - 1
	next.Choose(3) // Propulsion
	next.Choose(0)
	next.Choose(lowest)
	percent := func(want string) {
		t.Helper()
		expect(t, a, want)
	}
	arrows := inWindow[*arrowButton](a)
	in.press(t, a, widget.Event{Pos: middle(arrows[0].Rect)})
	percent("16")
	in.press(t, a, widget.Event{Pos: middle(arrows[0].Rect), Shift: true})
	percent("26")
	in.press(t, a, widget.Event{Pos: middle(arrows[1].Rect)})
	percent("25")
	in.button(t, a, "Done")
	if me := c.Me(); me.ResearchPercent != 25 || len(c.Log()) != 1 {
		t.Errorf("%d%%, orders %v", me.ResearchPercent, c.Log())
	}
	a.Command(CmdResearch)
	next = inWindow[*widget.DropDown](a)[0]
	if next.Index != lowest {
		t.Error("the next field is line", next.Index)
	}
	next.Choose(3)
	in.button(t, a, "Done")
	c.Me().TraitBits |= 1<<engine.LesserGeneralizedResearch | 1<<engine.LesserBleedingEdge
	c.Me().TechLevels[0] = 26
	a.Command(CmdResearch)
	if next = inWindow[*widget.DropDown](a)[0]; next.Index != 3 {
		t.Error("the next field is line", next.Index)
	}
	expect(t, a, a.Text(825))
	body := a.Stack.Top().(*widget.Dialog).Body()
	var at image.Point
	place := func(text string) image.Point {
		a.Stack.Draw(&widget.Canvas{Image: ebiten.NewImage(1000, 720), Scale: 1, OnText: func(p image.Point, s string) {
			if strings.Contains(s, text) {
				at = p
			}
		}})
		return at.Add(image.Pt(20, 5))
	}
	c.Me().TechLevels[1] = 4
	press("Weapons")
	in.hold(t, a, place("Beta Torpedo"), false, func() { expect(t, a, "Accuracy:  ") })
	first := place(a.Text(306))
	for _, p := range []image.Point{first, first.Add(image.Pt(0, line+5))} {
		in.hold(t, a, p, false, func() {
			if _, ok := a.Stack.Top().(*popup); !ok {
				t.Error("nothing is explained at", p)
			}
		})
	}
	in.press(t, a, widget.Event{Pos: body.Max.Sub(image.Pt(10, 10))})
	c.Me().TraitBits = 0
	in.press(t, a, widget.Event{Pos: body.Max.Sub(image.Pt(10, 10))})
	if _, ok := a.Stack.Top().(*widget.Dialog); !ok {
		t.Error("nothing to explain there")
	}
}

func TestBattlePlansDialog(t *testing.T) {
	a, in := openGame(t, "people/year_10", 1)
	c := a.Game
	a.Command(CmdBattlePlans)
	lists := inWindow[*widget.DropDown](a)
	names := lists[slices.IndexFunc(lists, func(l *widget.DropDown) bool { return slices.Contains(l.Rows, "Default") })]
	if !buttonOf(t, a, "Rename...").Disabled || !buttonOf(t, a, "Delete").Disabled {
		t.Error("the first plan is the one that stays")
	}
	count := len(names.Rows)
	in.button(t, a, "Copy")
	field := inWindow[*widget.TextField](a)[0]
	field.SetText("")
	in.typed(t, a, "Raiders")
	in.button(t, a, "OK")
	if len(names.Rows) != count+1 || names.Rows[count] != "Raiders" || names.Index != count {
		t.Fatalf("%q, %d", names.Rows, names.Index)
	}
	for _, l := range lists {
		if l != names {
			l.Choose(2)
		}
	}
	in.press(t, a, widget.Event{Pos: middle(inWindow[*widget.CheckBox](a)[0].Rect)})
	names.Choose(0)
	names.Choose(count)
	in.button(t, a, "Rename...")
	in.typed(t, a, "2")
	in.button(t, a, "OK")
	in.button(t, a, "Close")
	plan := c.Game.BattlePlans[0][count]
	if got := client.Text(plan.Name[:]); !strings.Contains(got, "2") || plan.Targets != 0x22 || plan.Flags&15 != 2 || plan.Flags&engine.BattlePlanDumpCargo == 0 {
		t.Errorf("the plan is %q %+v", got, plan)
	}
	if len(c.Log()) == 0 {
		t.Error("no orders")
	}

	a.Command(CmdBattlePlans)
	names = inWindow[*widget.DropDown](a)[slices.Index(lists, names)]
	names.Choose(count)
	in.button(t, a, "Delete")
	if len(names.Rows) != count {
		t.Errorf("not deleted: %q", names.Rows)
	}
	in.button(t, a, "Copy")
	in.button(t, a, "OK")
	fleet := c.Game.Fleets[slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.Owner == c.Player })]
	fleet.BattlePlan = uint8(count)
	in.button(t, a, "Delete")
	in.button(t, a, "Cancel")
	if len(names.Rows) != count+1 {
		t.Error("deleted although a fleet uses it")
	}
	in.button(t, a, "Delete")
	in.button(t, a, "OK")
	if len(names.Rows) != count || fleet.BattlePlan != uint8(count-1) {
		t.Errorf("%q, the fleet has plan %d", names.Rows, fleet.BattlePlan)
	}

	alone, _ := openGame(t, "turn_1", 1)
	alone.Command(CmdBattlePlans)
	expect(t, alone, "Everyone")
}

func TestRelationsDialog(t *testing.T) {
	a, in := openGame(t, "people/year_10", 1)
	c := a.Game
	a.Command(CmdRelations)
	list := inWindow[*widget.List](a)[0]
	if len(list.Rows) != 3 {
		t.Fatalf("%q", list.Rows)
	}
	press := func(text string) {
		for _, r := range inWindow[*widget.Radio](a) {
			if strings.ReplaceAll(r.Text, "&", "") == text {
				in.press(t, a, widget.Event{Pos: middle(r.Rect)})
			}
		}
	}
	press("Friend")
	list.Select(2)
	press("Enemy")
	list.Select(0)
	expect(t, a, list.Rows[0])
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	others := c.OtherPlayers()
	if r := c.Me().Relations; r[others[0]] != engine.RelationFriend || r[others[2]] != engine.RelationEnemy || len(c.Log()) != 1 {
		t.Errorf("%v, orders %v", r, c.Log())
	}
}

func TestTechBrowser(t *testing.T) {
	a, in := openGame(t, "people/year_10", 1)
	a.Command(CmdBrowser)
	expect(t, a, "Technology Browser", "Tritanium", "Armor Strength:  ", "50", "--- None ---", "Available")
	a.Command(CmdBrowser)
	a.browse(engine.DesignSlot{Category: engine.PartsBombs, Item: 1, Count: 1}) // opens it
	expect(t, a, "Black Cat Bomb")
	a.browse(engine.DesignSlot{Category: engine.PartsArmor, Count: 1})
	b := a.browser
	find := func(text string) image.Point {
		for _, k := range b.d.Kids {
			if w, ok := k.(*widget.Button); ok && strings.ReplaceAll(w.Text, "&", "") == text {
				return middle(w.Rect)
			}
		}
		t.Fatalf("no %q", text)
		return image.Point{}
	}
	in.press(t, a, widget.Event{Pos: find("Next ->")})
	expect(t, a, "Crobmnium")
	in.press(t, a, widget.Event{Pos: find("<- Prev")})
	expect(t, a, "Tritanium")

	// the list opens above the window, which floats
	kinds := widget.Find[*widget.DropDown](b.d, 267)
	in.press(t, a, widget.Event{Pos: middle(kinds.Rect)})
	expect(t, a, "Bombs")
	in.press(t, a, widget.Event{Pos: image.Pt(kinds.Rect.Min.X+20, kinds.Rect.Max.Y+3*14+7)})
	expect(t, a, "Lady Finger Bomb")

	// every part and every hull has its page
	texts := map[string]bool{}
	for _, category := range a.Assets.Data.Rules.BrowserCategories {
		for n := 0; a.Game.Game.ItemUsable(category, uint8(n), 0) != engine.UsableNoPart; n++ {
			a.browse(engine.DesignSlot{Category: category, Item: uint8(n), Count: 1})
			name := a.Game.Record(category, uint8(n)).Name
			got := written(a)
			if !slices.Contains(got, name) || !slices.Contains(got, "Tech Req:") {
				t.Errorf("%q is not on its page: %q", name, got)
			}
			for _, s := range got {
				texts[strings.TrimSpace(s)] = true
			}
		}
	}
	for _, s := range []string{"Fuel Usage vs. Warp Speed", "Safe hull mass:", "Mines laid per year:", "Accuracy:", "Dock Capacity:", "UnAvail"} {
		if !texts[s] {
			t.Errorf("%q is on no page", s)
		}
	}

	picture := b.page.Rect.Min.Add(image.Pt(partPictureX+10, partPictureY+10))
	a.browse(engine.DesignSlot{Category: engine.PartsStarbaseHulls, Item: 0, Count: 1})
	in.hold(t, a, picture, false, func() { expect(t, a, "Cost:", "up to 12", "100dp") })
	a.browse(engine.DesignSlot{Category: engine.PartsArmor, Item: 0, Count: 1})
	in.hold(t, a, picture, false, func() {
		if len(a.Stack.Layers()) != 1 {
			t.Error("armor has no slots")
		}
	})
	usable := widget.Find[*widget.CheckBox](b.d, 266)
	in.press(t, a, widget.Event{Pos: image.Pt(usable.Rect.Min.X+5, middle(usable.Rect).Y)})
	b.Empty = true
	expect(t, a, a.Text(828))

	c := a.Game
	a.ShowGame(c, "GOLD.M1") // the browser stays over a new turn
	if a.browser != b {
		t.Error("the browser closed")
	}
	a.Command(CmdBrowser)
	if a.browser != nil || a.isOpen("128") {
		t.Error("the browser stays open")
	}
	a.Command(CmdBrowser)
	a.browser.follow(nil)
	if a.browser != nil {
		t.Error("the browser stays without a game")
	}
}

func TestPartPicture(t *testing.T) {
	for n, want := range map[int]struct {
		sheet string
		x, y  int
	}{0: {"500", 0, 0}, 7: {"500", 448, 0}, 8: {"500", 0, 64}, 64: {"502", 0, 0}, 95: {"502", 448, 192}} {
		if sheet, at := partPicture(n); sheet != want.sheet || at != image.Rect(want.x, want.y, want.x+64, want.y+64) {
			t.Errorf("picture %d is at %v of %s", n, at, sheet)
		}
	}
}

// The tutorial and the client can refuse what the buttons of the designer do.
func TestDesignerRefusals(t *testing.T) {
	a, in, _ := newTutor(t)
	a.Command(CmdShipDesign)
	d := &designerTest{t: t, a: a, in: in}
	c := a.Game
	designs := len(c.OwnDesigns(false))
	closeWarning := func() {
		t.Helper()
		if a.designing == nil {
			t.Fatal("the designer is closed")
		}
		if dialog, ok := a.Stack.Top().(*widget.Dialog); !ok || dialog.Title == a.Text(724) || len(a.Stack.Layers()) < 3 {
			t.Fatalf("no warning but %T", a.Stack.Top())
		}
		in.key(t, a, widget.Event{Key: widget.KeyEscape})
	}
	in.button(t, a, "Delete Selected Design")
	closeWarning()
	in.button(t, a, "Copy Selected Design")
	closeWarning()
	if d.screen().View != client.DesignerExisting || len(c.OwnDesigns(false)) != designs {
		t.Error("the tutorial does not stop the player")
	}
	tutor := a.tutorial
	a.tutorial = nil
	in.button(t, a, "Copy Selected Design")
	a.tutorial = tutor
	for _, text := range []string{"OK", "Cancel"} {
		in.button(t, a, text)
		if len(a.Stack.Layers()) > 2 { // the tutorial does not repeat a warning at once
			closeWarning()
		}
		if d.screen().View != client.DesignerEdits {
			t.Error("the tutorial allows", text)
		}
	}
}

func TestDesignerErrors(t *testing.T) {
	a, in, d := designing(t)
	c := a.Game
	for c.HasFreeDesign(false) {
		if _, err := c.CopyHull(4); err != nil {
			t.Fatal(err)
		}
	}
	in.button(t, a, "Copy Selected Design") // the button does not know that there is no room any more
	if len(a.Stack.Layers()) != 3 || d.screen().View != client.DesignerExisting {
		t.Error("a copy without room")
	}
	in.key(t, a, widget.Event{Key: widget.KeyEscape})
	in.button(t, a, "Edit Selected Design")
	c.Design(c.OwnDesigns(false)[0]).TotalRemaining = 1 // it got a ship in the meantime
	in.button(t, a, "OK")
	if len(a.Stack.Layers()) != 3 || d.screen().View != client.DesignerEdits {
		t.Error("the design is stored over one with ships")
	}
}

// explained opens the pop-up about a design and lists what it says.
func explained(t *testing.T, a *App, s subject) []string {
	t.Helper()
	s.Kind = subjectDesign
	a.explainDesign(s, image.Pt(500, 600))
	if _, ok := a.Stack.Top().(*popup); !ok {
		t.Fatal("no pop-up")
	}
	defer a.Stack.ClosePopups()
	return written(a)
}

func hasTexts(t *testing.T, got []string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !slices.Contains(got, s) {
			t.Errorf("%q is not in %q", s, got)
		}
	}
}

func TestDesignPopup(t *testing.T) {
	a, _ := openGame(t, "people/year_10", 1)
	c := a.Game
	for hull, want := range map[uint16][]string{32: {"up to 12"}, 33: {"200kT", "Space", "Dock"}, 34: {"Unlimited"}, 36: {"Unlimited"}} {
		d := c.BareHull(hull)
		hasTexts(t, explained(t, a, subject{Design: &d, Hull: true}), append(want, "Cost:")...)
	}
	base := *c.Design(c.OwnDesigns(true)[0])
	c.Me().Attrs[engine.RaceAttrPrimaryTrait] = engine.TraitAlternateReality
	hasTexts(t, explained(t, a, subject{Design: &base, Starbase: true, Damage: 50<<engine.FleetDamageShift | 100}), "10%",
		client.Commas(int64(a.Assets.Data.Rules.ColonistsByStarbaseHull[base.Hull-engine.FirstStarbaseHull])*100))

	scout := *c.Design(c.OwnDesigns(false)[0])
	scout.TotalBuilt, scout.TotalRemaining = 1234567, 1234567
	hasTexts(t, explained(t, a, subject{Design: &scout, Ships: 4, Damage: 100<<engine.FleetDamageShift | 50}), a.Text(1167, 2, 20), "1234567 of 1234567")
	scout.TotalBuilt, scout.TotalRemaining = 1000, 100
	hasTexts(t, explained(t, a, subject{Design: &scout}), "100 of 1000")
	stack := subject{Design: &scout, Token: &tokenStrength{Mass: 99, Armor: 77, Shields: 55}}
	if got := explained(t, a, stack); slices.Contains(got, "77dp") {
		t.Error("a destroyed stack has armor")
	}
	stack.Ships = 1
	hasTexts(t, explained(t, a, stack), "77dp", "55dp", a.Text(623, 99))
	detector := scout
	detector.Slots[1].Item = 1 // a scanner that sees more than the place where it is
	detector.Slots[2] = tachyonDetector(t, c)
	ranges := c.Game.DesignScannerRanges(&detector, c.Player)
	hasTexts(t, explained(t, a, subject{Design: &detector}), a.Text(1185, ranges.Normal, ranges.Penetrating, ranges.CloakLeft))

	a.Stack.Resize(image.Pt(800, 560)) // no room for the abilities
	if got := explained(t, a, subject{Design: &scout}); slices.Contains(got, a.Text(1181)) {
		t.Errorf("%q", got)
	}

	planet := &engine.Planet{}
	if starbaseDamage(planet) != 0 {
		t.Error("damage of a whole starbase")
	}
	planet.StarbaseLow = 50 << engine.StarbaseDamageShift
	if got := starbaseDamage(planet); got>>engine.FleetDamageShift != 50 || got&engine.FleetDamagePercentMask != 100 {
		t.Errorf("damage %b", got)
	}
}

// tachyonDetector is the part that makes cloaks worse.
func tachyonDetector(t *testing.T, c *client.Client) engine.DesignSlot {
	t.Helper()
	d := *c.Design(c.OwnDesigns(false)[0])
	for n := 0; c.Game.Part(engine.PartsElectrical, uint8(n)) != nil; n++ {
		d.Slots[2] = engine.DesignSlot{Category: engine.PartsElectrical, Item: uint8(n), Count: 1}
		if c.Game.DesignScannerRanges(&d, c.Player).CloakLeft < 100 {
			return d.Slots[2]
		}
	}
	t.Fatal("no such part")
	return engine.DesignSlot{}
}

func TestPartPopup(t *testing.T) {
	a, _ := openGame(t, "turn_1", 2)
	me := a.Game.Me()
	show := func(category uint16, item uint8) []string {
		a.explainPart(engine.DesignSlot{Category: category, Item: item, Count: 1}, image.Pt(500, 500))
		defer a.Stack.ClosePopups()
		return written(a)
	}
	// the engines tell who can use them
	hasTexts(t, show(engine.PartsEngines, 0), a.Text(833))
	for item, remark := range map[uint8]int{0: 41, 2: 43, 7: 45, 10: 42} {
		got := show(engine.PartsEngines, item)
		if first := (widget.Style{Size: 9.6}).Wrap(a.Text(remark), panelWidth-8)[0]; !slices.Contains(got, first) {
			t.Errorf("engine %d lacks %q", item, first)
		}
	}
	cost, _ := a.Game.CostToReach(a.Game.Record(engine.PartsArmor, 1).Tech)
	hasTexts(t, show(engine.PartsArmor, 1), a.Text(832, cost))
	last := uint8(len(a.Game.Game.Data.Parts[4]) - 1)
	cost, _ = a.Game.CostToReach(a.Game.Record(engine.PartsBeams, last).Tech)
	if cost < 100000 {
		t.Fatal("too cheap for the test:", cost)
	}
	hasTexts(t, show(engine.PartsBeams, last), a.Text(831, (cost+500)/1000))
	me.TraitBits |= 1 << engine.LesserBleedingEdge
	me.TechLevels = a.Game.Record(engine.PartsArmor, 1).Tech
	hasTexts(t, show(engine.PartsArmor, 1), "Bleeding Edge")
}

// A ship that is designed, saved and turned in is there in the next year.
func TestDesignIsPlayed(t *testing.T) {
	a, in := newProgram(t)
	newTinyGame(t, a, t.TempDir())
	a.Command(CmdShipDesign)
	d := &designerTest{t: t, a: a, in: in}
	d.view("Available Hull Types")
	d.line("Scout")
	in.button(t, a, "Copy Selected Design")
	d.carry(d.part("Quick Jump 5"), d.slot(0), widget.Event{})
	name := inWindow[*widget.TextField](a)[0]
	name.SetText("")
	a.Stack.SetFocus(name)
	in.typed(t, a, "Runner")
	in.button(t, a, "OK")
	in.button(t, a, "Done")
	a.Command(CmdGenerate)
	until(t, a, "the turn", idle(a))
	c := a.Game
	if year(a) != 2401 || !slices.ContainsFunc(c.OwnDesigns(false), func(p client.DesignPlace) bool {
		d := c.Design(p)
		return client.Text(d.Name[:]) == "Runner" && d.Slots[0].Count == 1
	}) {
		t.Errorf("the design is lost in %d", year(a))
	}
}

func TestDialogsKeepTheirPlace(t *testing.T) {
	a, in := openGame(t, "ai_all/year_65", 1)
	c := a.Game
	fleet := slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool {
		c.Show(engine.ObjectFleet, f.ID)
		return f.Owner == c.Player && c.ID == f.ID && c.CanSplit() && len(c.MergeChoice()) > 2
	})
	id := c.Game.Fleets[fleet].ID
	onFleet := func(run func()) func() {
		return func() { show(a, engine.ObjectFleet, id); run() }
	}
	onPlanet := func(run func()) func() {
		return func() { show(a, engine.ObjectPlanet, a.byNumber(engine.ObjectPlanet)[0]); run() }
	}
	race := func(run func(r *raceWizard)) func() {
		return func() {
			run(a.runRaceWizard(client.NewRaceWizard(*c.Me(), a.Assets.Data), true, "", nil))
		}
	}
	for name, open := range map[string]func(){
		"find":       func() { a.find() },
		"production": onPlanet(func() { a.Command(CmdProduction) }),
		"templates": onPlanet(func() {
			a.Command(CmdProduction)
			r := top(t, a).Body()
			in.press(t, a, widget.Event{Pos: image.Pt(r.Min.X+12, r.Max.Y-38), Right: true})
			choose(t, a, noMnemonic(a.Text(customizeText)))
		}),
		"battle":           func() { a.showBattle(biggestBattle(t, c)) },
		"transport sets":   onFleet(a.customizeTransports),
		"name":             func() { a.askName(716, "x", 5, nil, func(string) {}) },
		"merge":            onFleet(a.mergeFleets),
		"cargo":            onFleet(func() { a.transfer(c.OpenSplit(id)) }),
		"scores":           func() { a.Command(CmdScore) },
		"new game":         func() { a.newGameDialog() },
		"parameters":       func() { a.Command(CmdParameters) },
		"race":             race(func(*raceWizard) {}),
		"battle plans":     func() { a.Command(CmdBattlePlans) },
		"research":         func() { a.Command(CmdResearch) },
		"the ship designs": func() { a.Command(CmdShipDesign) },
	} {
		open()
		closeAll := func() {
			for len(a.Stack.Layers()) > 1 {
				a.Stack.Close(a.Stack.Top())
			}
		}
		d := top(t, a)
		widget.Move(d, image.Pt(40, 30).Sub(d.Rect.Min))
		closeAll()
		open()
		if got := top(t, a).Rect.Min; got != image.Pt(40, 30) {
			t.Errorf("%s: the dialog comes back at %v", name, got)
		}
		closeAll()
		a.designing = nil
	}
	stored, err := LoadSettings(a.Dir) // after a restart
	if err != nil || len(stored.Extra) < 12 {
		t.Errorf("stored %v, %v", stored.Extra, err)
	}

	// the pages of a wizard keep it from one to the next
	race(func(r *raceWizard) {
		widget.Move(r.page, image.Pt(5, 7).Sub(r.page.Rect.Min))
		r.turnTo(pagePrimary)
		if got := r.page.Rect.Min; got != image.Pt(5, 7) {
			t.Error("the second page is at", got)
		}
		r.close()
	})()

	// the host window
	h, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, h, folder)
	for n, want := range []image.Point{{}, {X: 11, Y: 12}} {
		h.openPath(filepath.Join(folder, "Three.hst"))
		d := top(t, h)
		if n == 1 && d.Rect.Min != want {
			t.Error("the host window is at", d.Rect.Min)
		}
		widget.Move(d, image.Pt(11, 12).Sub(d.Rect.Min))
		d.Cancel.OnClick()
	}

	// a smaller window: all of the dialog is on it
	a.setExtra(findPlace, "900 700 1100 900")
	a.find()
	if d := top(t, a); !d.Rect.In(image.Rectangle{Max: a.Stack.Size}) {
		t.Error("the dialog is beside the screen:", d.Rect)
	}
	in.key(t, a, widget.Event{Key: widget.KeyEscape})

	// QUIRK: the name of a fleet is asked at the corner of the pane
	show(a, engine.ObjectFleet, id)
	a.renameFleet()
	if got := top(t, a).Rect.Min; got != a.commandPane.Common().Rect.Min {
		t.Error("the new name is asked at", got)
	}
	in.key(t, a, widget.Event{Key: widget.KeyEscape})

	// a phone places dialogs itself
	a.layout = layoutPhone
	a.setExtra(findPlace, "1 2 3 4")
	a.find()
	a.Stack.Close(a.Stack.Top())
	if a.Settings.Extra[findPlace] != "1 2 3 4" {
		t.Error("a phone notes the place", a.Settings.Extra[findPlace])
	}
}

func TestScoreViewIsKept(t *testing.T) {
	a, _ := openGame(t, richYear, 1)
	a.Command(CmdScore)
	push(t, a, "Switch")
	push(t, a, "Done")
	onlyWindow(t, a)
	a.Command(CmdScore)
	expect(t, a, a.Text(1194))
}

func TestEscapeClosesBrowser(t *testing.T) {
	a, in := openGame(t, "turn_1", 1)
	press := func(k widget.Key) { in.key(t, a, widget.Event{Key: k}) }
	press(widget.KeyF1 + 1)
	if a.browser == nil {
		t.Fatal("no browser")
	}
	press(widget.KeyF1 + 2)
	if a.reports.open == nil {
		t.Fatal("no report")
	}
	if press(widget.KeyEscape); a.browser != nil || a.reports.open == nil {
		t.Error("Escape does not close the browser first")
	}
	if press(widget.KeyEscape); a.reports.open != nil {
		t.Error("the report stays")
	}

	// a dialog lies above it
	press(widget.KeyF1 + 1)
	press(widget.KeyF1 + 7)
	d := top(t, a)
	in.press(t, a, widget.Event{Pos: middle(d.Cancel.Rect)})
	if a.Stack.Top() == widget.Widget(d) || a.browser == nil {
		t.Error("the browser hides the button of the dialog")
	}
	press(widget.KeyEscape)

	// the window of the tutorial stays above dialogs
	a.newTutorial()
	a.tutorial.window.Rect = image.Rect(0, 0, 300, 300)
	a.Stack.Floats = append(a.Stack.Floats, a.tutorial.window)
	press(widget.KeyF1 + 4)
	if windows := a.Stack.Floats; len(windows) == 0 || windows[len(windows)-1] != widget.Widget(a.tutorial.window) || len(a.Stack.Layers()) != 2 {
		t.Error("the tutorial is not above the dialog")
	}
}

func TestPartLineColour(t *testing.T) {
	a, _, d := designing(t)
	d.view("Components")
	x := a.Stack.Top().(*widget.Dialog)
	list := d.list()
	list.Select(1)
	colors := func(row int) (back color.Color) {
		c := &widget.Canvas{Image: ebiten.NewImage(300, 100), Scale: 1, OnFill: func(_ image.Rectangle, col color.Color) {
			if back == nil {
				back = col
			}
		}}
		list.DrawRow(c, row, image.Rect(0, 0, 200, partRowHeight), row == list.Index)
		return back
	}
	a.Stack.SetFocus(list)
	if colors(1) != widget.Black || colors(0) != widget.White {
		t.Error("the selected line is not black in a list with the focus")
	}
	a.Stack.SetFocus(x.Cancel)
	if colors(1) != widget.White {
		t.Error("the selected line is black although the focus is elsewhere")
	}
}

// partStyles draws a part in the technology browser and tells how each text looks.
func partStyles(a *App, category uint16, item uint8) map[string]widget.Style {
	all := map[string]widget.Style{}
	p := techPanel{a: a, part: engine.DesignSlot{Category: category, Item: item, Count: 1}}
	p.draw(&widget.Canvas{Image: ebiten.NewImage(panelWidth, panelHeight), Scale: 1, OnStyle: func(s string, st widget.Style) { all[s] = st }}, image.Rect(0, 0, panelWidth, panelHeight))
	return all
}

func TestTechPanelFonts(t *testing.T) {
	a, _ := openGame(t, "turn_1", 1)
	check := func(category uint16, item uint8, label int, value string, more int) {
		t.Helper()
		got := partStyles(a, category, item)
		first := func(text int) string { return plain.Wrap(a.Text(text), panelWidth-100)[0][:12] }
		if v, ok := got[value]; !ok || v.Bold || !got[a.Text(label)].Bold {
			t.Errorf("%q is written with %+v and its label with %+v", value, v, got[a.Text(label)])
		}
		for s, st := range got {
			if more != 0 && strings.HasPrefix(s, first(more)) && st.Bold {
				t.Errorf("%q is bold", s)
			}
		}
	}
	check(engine.PartsShields, 3, 837, fmt.Sprint(a.Game.Game.Part(engine.PartsShields, 3).Value), 63)
	check(engine.PartsArmor, 6, 838, fmt.Sprint(a.Game.Game.Part(engine.PartsArmor, 6).Value), 62)
	check(engine.PartsOrbital, 0, 1089, "100kT", 720)
	check(engine.PartsOrbital, 8, 836, fmt.Sprint(a.Game.Game.Part(engine.PartsOrbital, 8).Value), 721)

	a.Command(CmdBrowser)
	b := a.browser
	b.Empty = true
	line := false
	b.draw(&widget.Canvas{Image: ebiten.NewImage(panelWidth, panelHeight), Scale: 1, OnFill: func(r image.Rectangle, col color.Color) {
		line = line || r == image.Rect(4, panelHeight-2*13-2, panelWidth-4, panelHeight-2*13-1) && col == widget.Light
	}}, image.Rect(0, 0, panelWidth, panelHeight))
	if !line {
		t.Error("no line above the remark when there is no item")
	}
}
