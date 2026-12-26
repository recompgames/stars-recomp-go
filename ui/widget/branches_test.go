package widget

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/gamedata"
)

// fills draws a widget and gives the rectangles of a colour.
func fills(w Widget, col color.Color) (out []image.Rectangle) {
	w.Draw(&Canvas{Image: ebiten.NewImage(800, 600), Scale: 1, OnFill: func(r image.Rectangle, with color.Color) {
		if with == col {
			out = append(out, r)
		}
	}})
	return out
}

func alt(r rune) Event { return Event{Kind: KeyDown, Key: KeyRune, Rune: r, Alt: true} }

func TestMnemonicsOfMarks(t *testing.T) {
	box := &CheckBox{Text: "&Box"}
	group := NewRadioGroup()
	one, two := group.Add(image.Rect(0, 40, 80, 60), "&One"), group.Add(image.Rect(0, 60, 80, 80), "&Two")
	s := newStack(box, one, two)
	if send(s, alt('b')); !box.Checked || s.Focused() != box {
		t.Error("the box is not checked")
	}
	if send(s, alt('t')); group.Index != 1 || s.Focused() != two || !box.Checked {
		t.Error("radio button", group.Index)
	}
	if s.Dispatch(alt('x')) {
		t.Error("a letter of nothing is used")
	}
}

func TestRightClickOnButton(t *testing.T) {
	clicks := 0
	b := NewButton(image.Rect(10, 10, 60, 30), "x", func() { clicks++ })
	s := newStack(b)
	e := down(20, 20)
	e.Right = true
	send(s, e, up(20, 20))
	if clicks != 0 || b.held {
		t.Error("the right button of the mouse presses it")
	}
}

func TestButtonPicture(t *testing.T) {
	b := NewButton(image.Rect(10, 10, 60, 30), "x", nil)
	b.Image = ebiten.NewImage(8, 8)
	wrote := false
	b.Draw(&Canvas{Image: ebiten.NewImage(80, 40), Scale: 1, OnText: func(image.Point, string) { wrote = true }})
	if wrote {
		t.Error("the text is written over the picture")
	}
	c := &Canvas{Image: ebiten.NewImage(80, 40), Scale: 1}
	c.Picture(ebiten.NewImageFromImage(image.NewRGBA(image.Rect(0, 0, 1, 1))).SubImage(image.Rectangle{}).(*ebiten.Image), b.Rect) // an empty one draws nothing
}

func TestPanelColor(t *testing.T) {
	p := &Panel{Color: Track}
	p.Rect = image.Rect(5, 5, 50, 50)
	if got := fills(p, Track); !slices.Equal(got, []image.Rectangle{p.Rect}) {
		t.Error("filled", got)
	}
	if p.Color = nil; len(fills(p, Track)) != 0 {
		t.Error("a panel without a colour is filled")
	}
}

func TestDialogEdges(t *testing.T) {
	d := NewDialog("Test", image.Pt(200, 100))
	s := newStack()
	d.Show(s)
	at := d.Rect
	grip := at.Min.Add(image.Pt(50, 8))
	send(s, down(grip.X, grip.Y), move(grip.X, -300)) // above the screen
	if d.Rect != at {
		t.Error("the title leaves the screen", d.Rect)
	}
	send(s, move(grip.X+7, grip.Y+5), up(grip.X+7, grip.Y+5))
	if d.Rect != at.Add(image.Pt(7, 5)) {
		t.Error("the dialog is at", d.Rect)
	}
	if d.Handle(s, key(KeyEnter)) || d.Handle(s, key(KeyEscape)) || d.Handle(s, Event{Kind: Wheel}) {
		t.Error("a dialog without buttons uses keys")
	}
	if s.Resize(s.Size); d.Rect == at {
		t.Error("the same size moves the dialog")
	}
	s.Resize(image.Pt(1000, 800))
	if got := d.Rect.Min.Add(d.Rect.Max).Div(2); got != image.Pt(500, 400) {
		t.Error("the middle of the dialog is", got)
	}
}

func TestTemplateKinds(t *testing.T) {
	const visible = 0x50000000
	picture := ebiten.NewImage(32, 30)
	d := FromTemplate(gamedata.DialogTemplate{Width: 200, Height: 100, Controls: []gamedata.Control{
		{Class: "BUTTON", ID: 10, Style: visible | 3, Text: "box", Width: 40, Height: 10},
		{Class: "BUTTON", ID: 11, Style: visible | 7, Text: "group", Width: 40, Height: 10},
		{Class: "SCROLLBAR", ID: 12, Style: visible, Width: 40, Height: 10},
		{Class: "SCROLLBAR", ID: 13, Style: visible | 1, Width: 10, Height: 40},
		{Class: "STATIC", ID: 14, Style: visible | 3, Text: "icon", Width: 5, Height: 5},
		{Class: "STATIC", ID: 15, Style: visible | 7, Text: "frame", Width: 40, Height: 10},
		{Class: "THING", ID: 16, Style: visible, Width: 40, Height: 10},
	}}, func(name string) *ebiten.Image {
		if name != "ICON" {
			t.Error("asked for", name)
		}
		return picture
	})
	if Find[*CheckBox](d, 10) == nil || Find[*GroupBox](d, 11) == nil || Find[*Label](d, 15).Text != "frame" || Find[*Panel](d, 16) == nil {
		t.Error("wrong controls")
	}
	if !Find[*ScrollBar](d, 12).Horizontal || Find[*ScrollBar](d, 13).Horizontal {
		t.Error("wrong scroll bars")
	}
	if p := Find[*Picture](d, 14); p.Image != picture || p.Rect.Size() != image.Pt(32, 30) {
		t.Error("the picture has the size", p.Rect.Size())
	}
}

func TestShortcutNames(t *testing.T) {
	for want, e := range map[string]Event{
		"Ctrl+N": {Key: KeyRune, Rune: 'n', Ctrl: true}, "Alt+F4": {Key: KeyF1 + 3, Alt: true}, "Shift+F12": {Key: KeyF1 + 11, Shift: true},
		"Del": {Key: KeyDelete}, "": {Key: KeyLeft, Ctrl: true},
	} {
		if got := e.Shortcut(); got != want {
			t.Errorf("%q and not %q", got, want)
		}
	}
}

func TestScrollBarMouse(t *testing.T) {
	bar := &ScrollBar{Max: 100}
	bar.Rect = image.Rect(100, 100, 116, 300)
	s := newStack(bar)
	click := func(y int) int {
		send(s, down(108, y), up(108, y))
		return bar.Value
	}
	if got := click(298); got != 1 {
		t.Error("the last arrow gives", got)
	}
	if got := click(280); got != 11 {
		t.Error("below the thumb", got)
	}
	if got := click(102); got != 10 {
		t.Error("the first arrow gives", got)
	}
	if got := click(117); got != 0 {
		t.Error("above the thumb", got)
	}
	if bar.Handle(s, move(108, 120)) {
		t.Error("a move without a button is used")
	}
	send(s, Event{Kind: Wheel, Pos: image.Pt(108, 200), Notches: -2})
	if bar.Value != 6 {
		t.Error("the wheel gives", bar.Value)
	}
	if bar.Handle(s, key(KeyLeft)) || bar.Handle(s, Event{Kind: Char, Rune: 'x'}) {
		t.Error("other keys are used")
	}
	// an arrow that is held repeats
	send(s, down(108, 298))
	for range repeatFirst + repeatNext {
		bar.Tick(s)
	}
	if send(s, up(108, 298)); bar.Value != 9 {
		t.Error("held, it is at", bar.Value)
	}
	if bar.Tick(s); bar.Value != 9 {
		t.Error("it goes on")
	}
	if len(fills(bar, Track)) != 1 {
		t.Error("it is not drawn")
	}
	s.SetFocus(nil)
	none := len(fills(bar, Shadow))
	s.SetFocus(bar)
	if got := len(fills(bar, Shadow)); got <= none {
		t.Error("the focus is not shown")
	}
}

func TestListKeys(t *testing.T) {
	opened := -1
	l := NewList(image.Rect(0, 0, 100, 72), "a", "b", "c", "d", "e", "f", "g", "h", "i", "j")
	l.OnOpen = func(n int) { opened = n }
	s := newStack(l)
	s.SetFocus(l)
	if send(s, key(KeyEnter)); opened != -1 {
		t.Error("no row is opened as", opened)
	}
	l.Select(99)
	if l.Index != -1 {
		t.Error("a row that is not there is selected")
	}
	page := l.Visible()
	for _, step := range []struct {
		key  Key
		want int
	}{{KeyDownArrow, 0}, {KeyPageDown, page}, {KeyPageUp, 0}, {KeyEnd, 9}, {KeyPageDown, 9}, {KeyHome, 0}} {
		if send(s, key(step.key)); l.Index != step.want {
			t.Errorf("key %d: row %d and not %d", step.key, l.Index, step.want)
		}
	}
	if send(s, key(KeyEnter)); opened != 0 {
		t.Error("opened", opened)
	}
	if l.Handle(s, key(KeyTab)) {
		t.Error("Tab is used")
	}
	short := NewList(image.Rect(0, 0, 100, 72), "a")
	if short.Handle(s, Event{Kind: Wheel, Notches: 1}) {
		t.Error("a list that shows all uses the wheel")
	}
}

func TestFocusBackwards(t *testing.T) {
	s := newStack()
	s.Next() // nothing can have it
	if s.Focused() != nil || (&Stack{}).Dispatch(down(1, 1)) {
		t.Error("an empty stack has a focus or uses an event")
	}
	one, two := NewButton(image.Rect(0, 0, 9, 9), "1", nil), NewButton(image.Rect(20, 0, 29, 9), "2", nil)
	s = newStack(one, two)
	s.SetFocus(nil)
	if s.Prev(); s.Focused() != two {
		t.Error("the first step back does not go to the last one")
	}
	if send(s, Event{Kind: KeyDown, Key: KeyTab, Shift: true}); s.Focused() != one {
		t.Error("Shift+Tab")
	}
}

func TestMenuKeys(t *testing.T) {
	var chosen string
	item := func(text string) MenuItem { return MenuItem{Text: text, Action: func() { chosen = text }} }
	items := []MenuItem{item("&One"), {}, {Text: "&More", Items: []MenuItem{item("&Sub"), item("Su&c")}}, {Text: "&Grey", Action: func() { chosen = "grey" }, Disabled: true}}
	s := newStack()
	open := func() *Menu { chosen = ""; s.ClosePopups(); return OpenMenu(s, image.Pt(10, 10), items) }

	m := open()
	if send(s, key(KeyUp)); m.Index != 3 {
		t.Error("up from nothing marks", m.Index)
	}
	send(s, key(KeyEnter))
	if chosen != "" || s.Top() != Widget(m) {
		t.Error("a grey entry can be chosen")
	}
	send(s, key(KeyUp), key(KeyRight)) // the menu beside it
	sub, ok := s.Top().(*Menu)
	if !ok || sub == m || sub.Index != 0 {
		t.Fatal("no second menu with its first entry marked")
	}
	if send(s, key(KeyRight)); s.Top() != Widget(sub) {
		t.Error("right leaves a menu that has nothing beside it")
	}
	if send(s, key(KeyLeft)); s.Top() != Widget(m) {
		t.Fatal("left does not close it")
	}
	send(s, key(KeyLeft)) // nothing to the left
	if s.Top() != Widget(m) || m.Handle(s, key(KeyTab)) || m.Handle(s, Event{Kind: Char}) {
		t.Error("the menu is closed, or uses keys that are not for it")
	}
	letter := func(r rune) { send(s, Event{Kind: KeyDown, Key: KeyRune, Rune: r}) }
	letter('m')
	letter('c')
	if chosen != "Su&c" || len(s.Layers()) != 1 {
		t.Errorf("chosen %q, %d windows", chosen, len(s.Layers()))
	}

	m = open()
	line := m.row(1)
	send(s, move(20, line.Min.Y+2), up(20, line.Min.Y+2))
	if chosen != "" || s.Top() != Widget(m) {
		t.Error("the line between entries can be chosen")
	}
	if got := m.at(image.Pt(500, 500)); got != -1 {
		t.Error("beside the menu is entry", got)
	}
	m.Index = 0
	if got := fills(m, Selection); !slices.Equal(got, []image.Rectangle{m.row(0)}) {
		t.Error("marked", got)
	}
}

func TestMenuBarKeys(t *testing.T) {
	chosen := ""
	menu := func(name string) MenuItem {
		return MenuItem{Text: "&" + name, Items: []MenuItem{{Text: "go", Key: "Ctrl+" + name[:1], Action: func() { chosen = name }}}}
	}
	bar := &MenuBar{Menus: func() []MenuItem { return []MenuItem{menu("File"), menu("View"), menu("Help")} }}
	bar.Rect = image.Rect(0, 0, 800, 20)
	other := NewButton(image.Rect(0, 40, 50, 60), "x", nil)
	s := newStack(bar, other)
	if len(fills(bar, Selection)) != 0 {
		t.Error("a title is marked")
	}
	s.SetFocus(bar)
	if len(fills(bar, Selection)) != 1 {
		t.Error("the title with the focus is not marked")
	}
	if send(s, key(KeyLeft)); bar.index != 2 {
		t.Error("left of the first is", bar.index)
	}
	if send(s, key(KeyRight), key(KeyRight)); bar.index != 1 {
		t.Error("then right twice", bar.index)
	}
	if send(s, key(KeyDownArrow), key(KeyEnter)); chosen != "View" {
		t.Errorf("chosen %q", chosen)
	}
	if bar.Handle(s, key(KeyPageUp)) || bar.Handle(s, Event{Kind: Char}) {
		t.Error("keys that are not for it are used")
	}
	send(s, down(700, 5)) // beside the titles
	if len(s.Layers()) != 1 {
		t.Error("a menu opens beside the titles")
	}
	s.SetFocus(other)
	if bar.Handle(s, key(KeyDownArrow)) {
		t.Error("the bar takes the arrow without the focus")
	}
	send(s, alt('h'), key(KeyEnter))
	if chosen != "Help" {
		t.Errorf("Alt and a letter: %q", chosen)
	}
	send(s, Event{Kind: KeyDown, Key: KeyRune, Rune: 'f', Ctrl: true})
	if chosen != "File" {
		t.Errorf("shortcut: %q", chosen)
	}
}

func TestTextFieldKeys(t *testing.T) {
	f := &TextField{Limit: 5}
	f.Rect = image.Rect(0, 0, 100, 20)
	s := newStack(f)
	s.SetFocus(f)
	f.SetText("abcdefgh")
	check := func(what, text string, caret, end int) {
		t.Helper()
		if f.Text() != text || f.caret != caret || f.end != end {
			t.Errorf("%s: %q, caret %d, end %d", what, f.Text(), f.caret, f.end)
		}
	}
	check("limit", "abcde", 5, 5)
	send(s, Event{Kind: KeyDown, Key: KeyRune, Rune: 'a', Ctrl: true})
	check("Ctrl+A", "abcde", 5, 0)
	send(s, key(KeyRight))
	check("right of a selection", "abcde", 5, 5)
	send(s, key(KeyHome), Event{Kind: KeyDown, Key: KeyRight, Shift: true}, key(KeyLeft))
	check("left of a selection", "abcde", 0, 0)
	send(s, key(KeyDelete))
	check("Delete", "bcde", 0, 0)
	e := down(90, 10)
	e.Clicks = 2
	send(s, e, up(90, 10))
	check("double click", "bcde", 4, 0)
	send(s, Event{Kind: Char, Rune: 'x', Ctrl: true})
	check("Ctrl and a letter", "bcde", 4, 0)
	if f.key(key(KeyEnter)) || f.key(key(KeyUp)) || f.key(key(KeyEscape)) || f.Handle(s, Event{Kind: Wheel}) || !f.key(key(KeySpace)) {
		t.Error("the wrong keys are used")
	}
	f.ReadOnly = true
	send(s, Event{Kind: Char, Rune: 'x'}, key(KeyBackspace))
	check("read only", "bcde", 4, 0)

	lines := &TextField{Multiline: true}
	lines.Rect = image.Rect(0, 0, 100, 60)
	s = newStack(lines)
	s.SetFocus(lines)
	typed(s, "ab")
	send(s, key(KeyEnter))
	typed(s, "cd")
	if lines.Text() != "ab\ncd" {
		t.Errorf("%q", lines.Text())
	}
	if lines.key(key(KeyDownArrow)) {
		t.Error("there is a line below the last")
	}
	send(s, down(3, 4), up(3, 4))
	if lines.caret != 0 {
		t.Error("a click into the first line sets the caret to", lines.caret)
	}
	send(s, down(3, 50), up(3, 50))
	if lines.caret != 3 {
		t.Error("a click below the last line sets the caret to", lines.caret)
	}
}

func TestDropDownFocus(t *testing.T) {
	d := NewDropDown(image.Rect(0, 0, 100, 21))
	d.Rows = []string{"a"}
	if len(fills(d, Selection)) != 0 {
		t.Error("marked without the focus")
	}
	s := newStack(d)
	s.SetFocus(d)
	if len(fills(d, Selection)) != 1 {
		t.Error("the focus is not shown")
	}
}

func TestListWheel(t *testing.T) {
	l := NewList(rect(0, 0, 200, 100), "a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n")
	s := newStack(l)
	if send(s, Event{Kind: Wheel, Pos: image.Pt(20, 20), Notches: -1}); l.bar.Value == 0 {
		t.Error("the wheel does not move the list")
	}
}

// focusBoard is a painting that takes the keys.
type focusBoard struct{ painting }

func (*focusBoard) Focusable() bool { return true }

func TestSpotOnce(t *testing.T) {
	b, inner := &focusBoard{}, NewTextField(rect(10, 10, 60, 16), "5", 3)
	b.Rect, b.Kids = rect(0, 0, 150, 100), []Widget{inner}
	s, d := phoneStack(b)
	count := map[Widget]int{}
	for _, x := range s.page(d, false).spots(s.Compact) {
		count[x.w]++
	}
	if count[b] != 1 || count[inner] != 1 {
		t.Error("the board can be pressed", count[b], "times, its field", count[inner])
	}
}

func TestPhoneWheel(t *testing.T) {
	var many []Widget
	for n := range 30 {
		box := &CheckBox{Text: "x"}
		box.Rect = rect(0, 20*n, 100, 18)
		many = append(many, box)
	}
	s, d := phoneStack(many...)
	drawn(s)
	before := s.page(d, false).at
	if !s.Dispatch(Event{Kind: Wheel, Pos: image.Pt(150, 300), Notches: -1}) || s.page(d, false).at == before {
		t.Error("the wheel does not move the page")
	}
}

func TestSubMenuOfBar(t *testing.T) {
	side := 0
	s := newStack()
	m := OpenMenu(s, image.Pt(10, 10), []MenuItem{{Text: "More", Items: []MenuItem{{Text: "Sub", Action: func() {}}}}})
	m.side = func(direction int) { side += direction }
	send(s, key(KeyDownArrow), key(KeyRight))
	if s.Top() == Widget(m) {
		t.Fatal("no second menu")
	}
	if send(s, key(KeyRight)); side != 1 {
		t.Error("right does not go to the next menu of the bar:", side)
	}
}

func TestLettersComeAsCharacters(t *testing.T) {
	f := NewTextField(rect(0, 0, 100, 20), "", 5)
	x := Event{Kind: KeyDown, Key: KeyRune, Rune: 'x'}
	control := x
	control.Ctrl = true
	if !f.key(x) || f.key(control) || f.Text() != "" {
		t.Errorf("the key of a letter is not kept from others, or writes %q", f.Text())
	}
}

func TestFontOfStyle(t *testing.T) {
	regular, bold := Style{}.source(), Style{Bold: true}.source()
	italic, both := Style{Italic: true}.source(), Style{Bold: true, Italic: true}.source()
	if regular == bold || regular == italic || regular == both || bold == italic || bold == both || italic == both {
		t.Error("two styles have the same font")
	}
}
