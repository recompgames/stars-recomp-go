package ui

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const richYear = "ai_all/year_47" // fleets, packets and battles

// openInbox opens a game with these messages and one comment of another player.
func openInbox(t *testing.T, messages ...files.Message) (*App, *events, *messagePane) {
	t.Helper()
	a, in := openGame(t, richYear, 1)
	setInbox(a, messages...)
	return a, in, a.messagePane.(*messagePane)
}

func setInbox(a *App, messages ...files.Message) {
	c := a.Game
	c.Messages, c.Extras.Comments = messages, []files.Comment{files.NewComment(1, 0, 0, "Leave my planets alone")}
	clear(c.Extras.Filter)
	c.ShowFiltered, c.Views = false, false
	c.StartAt(-1)
	a.Refresh()
}

func hasText(a *App, part string) bool {
	return strings.Contains(strings.Join(written(a), " "), part)
}

func TestMessagePane(t *testing.T) {
	home := func(id uint16) files.Message { return files.Message{ID: id, Subject: 0, Values: []uint16{3, 0}} }
	a, in, p := openInbox(t, home(54), home(54), home(53))
	c := a.Game
	first := c.MessageText()
	if c.Message != 0 || !p.prev.Disabled || p.next.Disabled || p.goOn.Disabled || p.goOn.Text != "Goto" {
		t.Fatalf("the first message: %d %+v", c.Message, p.goOn)
	}
	if !hasText(a, strings.Fields(first)[0]) {
		t.Errorf("%q is not written", first)
	}
	in.press(t, a, widget.Event{Pos: middle(p.next.Rect)})
	if c.Message != 1 || p.prev.Disabled {
		t.Error("Next leads to", c.Message)
	}
	in.press(t, a, widget.Event{Pos: middle(p.next.Rect), Shift: true})
	if c.Message != 3 || !p.next.Disabled || p.goOn.Text != "Reply" {
		t.Error("Next with Shift leads to", c.Message, p.goOn.Text)
	}
	in.press(t, a, widget.Event{Pos: middle(p.prev.Rect)})
	if c.Message != 2 {
		t.Error("Prev leads to", c.Message)
	}
	for _, step := range []struct {
		key  widget.Event
		want int
	}{{widget.Event{Key: widget.KeyHome}, 0}, {widget.Event{Key: widget.KeyDownArrow}, 1}, {widget.Event{Key: widget.KeyUp}, 0}, {widget.Event{Key: widget.KeyEnd}, 3}} {
		if p.key(step.key); c.Message != step.want {
			t.Errorf("key %v leads to %d, not %d", step.key.Key, c.Message, step.want)
		}
	}
	if p.key(widget.Event{Key: widget.KeyTab}) {
		t.Error("Tab is used")
	}

	// the check mark hides the kind of the message, the magnifier shows it again
	c.StartAt(-1)
	a.Refresh()
	check, magnifier := p.title.Min.Add(image.Pt(4, 4)), p.title.Max.Sub(image.Pt(4, 4))
	if p.spot(magnifier) != spotNothing || p.spot(image.Pt(0, 0)) != spotNothing || p.spot(middle(p.title)) != spotNothing {
		t.Error("something is in the title line")
	}
	in.press(t, a, widget.Event{Pos: middle(p.title)}) // nothing
	in.press(t, a, widget.Event{Pos: check})
	if !c.Filters() || c.Message == 1 {
		t.Fatal("the kind is not hidden")
	}
	c.Message = 0
	a.Refresh()
	expect(t, a, "FILTERED")
	in.press(t, a, widget.Event{Pos: magnifier})
	if !c.ShowFiltered {
		t.Error("the hidden messages are not shown")
	}
	written(a)
	c.Message = 0
	in.press(t, a, widget.Event{Pos: check})
	if c.Filters() || c.ShowFiltered {
		t.Error("the kind is still hidden")
	}

	// a long one has a scroll bar
	c.Extras.Comments[0] = files.NewComment(2, 0, 0, "Listen: "+strings.Repeat("many words ", 80))
	c.StartAt(2)
	a.Refresh()
	if p.long.Hidden || !hasText(a, "Listen:") {
		t.Error("no scroll bar")
	}
	p.long.Set(p.long.Max)
	if hasText(a, "Listen:") {
		t.Error("the text does not scroll")
	}
	c.StartAt(-1)
	a.Refresh()
	if !p.long.Hidden || p.long.Value != 0 {
		t.Error("the scroll bar is still there")
	}

	a.closeGame()
	if a.Refresh(); !p.next.Hidden || p.spot(check) != spotNothing || p.Handle(a.Stack, widget.Event{Kind: widget.PointerDown, Pos: check}) {
		t.Error("the pane is in use without a game")
	}
	written(a)
}

func TestWriteComments(t *testing.T) {
	a, in, p := openInbox(t, files.Message{ID: 60, Subject: 0xffff})
	c := a.Game
	c.Comments = nil
	envelope := image.Pt(p.title.Max.X-p.title.Dy()-10, middle(p.title).Y)
	if a.forOnePerson() {
		t.Fatal("the game is for one person")
	}
	in.press(t, a, widget.Event{Pos: envelope})
	if !p.writing || p.to.Rows[0] != "Everybody" || len(p.to.Rows) != 7 || p.goOn.Text != "Done" || !p.prev.Disabled {
		t.Fatalf("not writing: %+v", p.to.Rows)
	}
	in.typed(t, a, "Peace")
	p.to.Choose(3)
	expect(t, a, "To:")
	in.press(t, a, widget.Event{Pos: middle(p.next.Rect)})
	if text, to := c.CommentText(0); text != "Peace" || to != 3 || p.n != 1 || p.comment.Text() != "" {
		t.Fatalf("stored %q to %d, now %d", text, to, p.n)
	}
	if p.key(widget.Event{Key: widget.KeyEnd}) {
		t.Error("End is not for the text")
	}
	p.comment.SetText("War")
	p.to.Choose(0)
	in.press(t, a, widget.Event{Pos: middle(p.prev.Rect)})
	if p.n != 0 || p.comment.Text() != "Peace" || p.to.Index != 3 || len(c.Comments) != 2 {
		t.Errorf("comment %d is %q to %d", p.n, p.comment.Text(), p.to.Index)
	}
	p.comment.SetText("") // an empty one goes
	in.press(t, a, widget.Event{Pos: middle(p.next.Rect)})
	if len(c.Comments) != 1 {
		t.Error(len(c.Comments), "comments")
	}
	p.n = 1
	p.showComment()
	p.store(0) // the empty one behind the last is no comment
	if len(c.Comments) != 1 || p.n != 1 {
		t.Error(len(c.Comments), "comments, at", p.n)
	}
	p.n = 0
	p.showComment()
	a.Refresh()
	in.press(t, a, widget.Event{Pos: middle(p.remove.Rect)})
	if len(c.Comments) != 0 {
		t.Error("the comment is not deleted")
	}
	in.press(t, a, widget.Event{Pos: middle(p.goOn.Rect)})
	if p.writing || a.Stack.Focused() != nil {
		t.Error("still writing")
	}

	c.StartAt(0)
	a.Refresh()
	in.press(t, a, widget.Event{Pos: middle(p.goOn.Rect)}) // Reply
	if !p.writing || p.to.Index != 2 {
		t.Error("the answer goes to", p.to.Index)
	}
}

// TestStoreLastEmpty: emptying the last comment goes to the one before it.
func TestStoreLastEmpty(t *testing.T) {
	a, _, p := openInbox(t)
	c := a.Game
	c.Comments = nil
	c.StoreComment(0, 1, "one")
	c.StoreComment(1, 1, "two")
	p.toggleWriting()
	p.n = 1
	p.comment.SetText("")
	if p.store(0); len(c.Comments) != 1 || p.n != 0 {
		t.Error(len(c.Comments), "comments, at", p.n)
	}
}

func TestGotoOfMessages(t *testing.T) {
	a, _, p := openInbox(t)
	c := a.Game
	var done []Command
	for _, cmd := range []Command{CmdProduction, CmdResearch, CmdShipDesign, CmdRelations, CmdScore} {
		a.handle(cmd, handler{run: func() { done = append(done, cmd) }})
	}
	var part engine.DesignSlot
	a.browse = func(p engine.DesignSlot) { part = p }
	press := func(m files.Message) {
		t.Helper()
		setInbox(a, m)
		done = nil
		p.key(widget.Event{Key: widget.KeyEnter})
	}
	home := c.Me().HomePlanetID
	fleet := c.Game.Fleets[slices.IndexFunc(c.Game.Fleets, func(f *engine.Fleet) bool { return f.Owner == c.Player })]

	press(files.Message{ID: 60, Subject: 0xffff})
	if !p.goOn.Disabled || len(done) != 0 {
		t.Error("a message about nothing leads somewhere")
	}
	press(files.Message{ID: 62, Subject: home})
	if !c.HasPlanet() || c.ID != home || !c.Views || p.goOn.Text != "View" || len(done) != 0 {
		t.Error("the planet is not shown", done)
	}
	p.pressGoto()
	if !slices.Equal(done, []Command{CmdProduction}) {
		t.Error("View does", done)
	}
	press(files.Message{ID: 60, Subject: 0x8000 | fleet.ID})
	if !c.HasFleet() || c.ID != fleet.ID {
		t.Error("the fleet is not shown")
	}
	object := c.Game.MapObjects[0]
	press(files.Message{ID: 60, Subject: 0xfffa, Values: []uint16{object.IDKind}})
	if c.Place.At != (engine.Point{X: object.X, Y: object.Y}) {
		t.Error("the packet is not shown but", c.Place)
	}
	for subject, want := range map[uint16]Command{0xfffe: CmdResearch, 0xfffd: CmdShipDesign, 0x4800: CmdRelations, 0xfffc: CmdScore} {
		if press(files.Message{ID: 60, Subject: subject}); !slices.Equal(done, []Command{want}) {
			t.Errorf("%x does %v", subject, done)
		}
	}
	press(files.Message{ID: 60, Subject: 0xc203})
	if part != (engine.DesignSlot{Category: 4, Item: 3}) {
		t.Errorf("the browser shows %+v", part)
	}
	a.browse = nil
	p.pressGoto()

	press(files.Message{ID: 60, Subject: 0xfff9})
	if a.reports.open == nil || a.reports.open.kind != client.ReportBattles {
		t.Fatal("no list of battles")
	}
	p.pressGoto()
	if a.reports.open == nil {
		t.Error("the list is closed again")
	}

	battle, _, _, err := c.Extras.Battles[0].Decode()
	if err != nil {
		t.Fatal(err)
	}
	press(files.Message{ID: 60, Subject: 0x4000 | battle.ID, Values: []uint16{battle.X, battle.Y}})
	if c.Place.At != (engine.Point{X: battle.X, Y: battle.Y}) || !c.Views || a.isOpen("160") {
		t.Error("the place of the battle is not shown but", c.Place)
	}
	if p.pressGoto(); !a.isOpen("160") {
		t.Error("no battle")
	}
}

func TestLoaded(t *testing.T) {
	a, _, _ := openInbox(t, files.Message{ID: 60, Subject: 0xffff}, files.Message{ID: 61, Subject: 0xffff})
	c := a.Game
	c.StartAt(0)
	a.rememberSelection()
	c.StartAt(-1)
	c.Extras.Years = 3
	c.Me().StatusFlags &^= engine.PlayerStatusComputer
	a.loaded()
	if c.Message != 1 {
		t.Error("the message is", c.Message)
	}
	says(t, a, a.Text(529, 3), "OK")
	c.StartAt(-1)
	c.Extras.Years = 1
	c.Game.Header.Turn++ // another turn begins at the first one
	a.loaded()
	if c.Message != 0 {
		t.Error("the message is", c.Message)
	}
	onlyWindow(t, a)
}

func TestDiagonal(t *testing.T) {
	var at []image.Point
	c := &widget.Canvas{Image: ebiten.NewImage(200, 200), Scale: 1, OnText: func(p image.Point, _ string) { at = append(at, p) }}
	drawDiagonal(c, image.Rect(0, 0, 9, 50), "FILTERED") // too narrow
	drawDiagonal(c, image.Rect(0, 0, 12, 12), "FILTERED")
	if len(at) != 0 {
		t.Error("written where there is no room")
	}
	r := image.Rect(10, 20, 190, 90)
	if drawDiagonal(c, r, "FILTERED"); len(at) != 1 || !at[0].In(r) {
		t.Error("written at", at)
	}
}
