package widget

import (
	"image"
	"image/color"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/recompgames/stars-recomp-go/gamedata"
)

func newStack(kids ...Widget) *Stack {
	s := &Stack{Size: image.Pt(800, 600)}
	p := &Panel{Kids: kids}
	p.Rect = image.Rect(0, 0, 800, 600)
	s.Push(p)
	return s
}

func down(x, y int) Event { return Event{Kind: PointerDown, Pos: image.Pt(x, y), Clicks: 1} }
func move(x, y int) Event { return Event{Kind: PointerMove, Pos: image.Pt(x, y)} }
func up(x, y int) Event   { return Event{Kind: PointerUp, Pos: image.Pt(x, y)} }
func key(k Key) Event     { return Event{Kind: KeyDown, Key: k} }

func send(s *Stack, events ...Event) {
	for _, e := range events {
		s.Dispatch(e)
	}
}

func typed(s *Stack, text string) {
	for _, r := range text {
		s.Dispatch(Event{Kind: Char, Rune: r})
	}
}

func TestButtonClick(t *testing.T) {
	clicks := 0
	b := NewButton(image.Rect(10, 10, 60, 30), "&Go", func() { clicks++ })
	s := newStack(b)
	send(s, down(20, 20), up(20, 20))
	if clicks != 1 {
		t.Errorf("%d clicks, want 1", clicks)
	}
	send(s, down(20, 20), move(100, 100), up(100, 100))
	send(s, down(100, 100), move(20, 20), up(20, 20))
	if clicks != 1 {
		t.Errorf("%d clicks after two that count for nothing", clicks)
	}
	s.Dispatch(Event{Kind: KeyDown, Key: KeyRune, Rune: 'g', Alt: true})
	if clicks != 2 {
		t.Error("Alt+G does not click")
	}
	b.Disabled = true
	send(s, down(20, 20), up(20, 20))
	b.Click()
	if clicks != 2 {
		t.Error("a disabled button was clicked")
	}
}

func TestButtonRepeat(t *testing.T) {
	clicks := 0
	b := NewButton(image.Rect(10, 10, 60, 30), "+", func() { clicks++ })
	b.Repeat = true
	s := newStack(b)
	s.Dispatch(down(20, 20))
	for range repeatFirst + 2*repeatNext {
		s.Tick()
	}
	s.Dispatch(up(20, 20))
	for range 100 {
		s.Tick()
	}
	if clicks != 4 {
		t.Errorf("%d clicks, want 4", clicks)
	}
}

func TestFocusOrder(t *testing.T) {
	ran := -1
	var kids []Widget
	for n := range 3 {
		kids = append(kids, NewButton(image.Rect(0, 30*n, 50, 30*n+20), "b", func() { ran = n }))
	}
	field := NewTextField(image.Rect(0, 90, 50, 110), "", 0)
	kids = append(kids, field)
	s := newStack(kids...)
	for n := range 9 {
		s.Next()
		if s.Focused() != kids[n%4] {
			t.Fatalf("step %d: wrong widget", n)
		}
	}
	s.Next()
	s.Activate()
	if ran != 1 {
		t.Errorf("Activate ran %d, want 1", ran)
	}
	s.Prev()
	s.Prev()
	if s.Focused() != field || !field.Focused() {
		t.Error("Prev does not wrap")
	}
	kids[0].Common().Disabled, kids[1].Common().Hidden = true, true
	s.Dispatch(key(KeyTab))
	if s.Focused() != kids[2] {
		t.Error("the focus does not skip disabled and hidden widgets")
	}
	kids[2].Common().Hidden = true
	if s.Focused() != nil {
		t.Error("a hidden widget has the focus")
	}
}

func TestListScroll(t *testing.T) {
	rows := make([]string, 100)
	l := NewList(image.Rect(0, 0, 100, 10*(LineHeight+1)+2), rows...)
	s := newStack(l)
	if l.Visible() != 10 {
		t.Fatalf("%d rows visible", l.Visible())
	}
	l.ScrollTo(95)
	if l.Top() != 90 {
		t.Errorf("first row %d, want 90", l.Top())
	}
	var selected []int
	l.OnSelect = func(n int) { selected = append(selected, n) }
	s.Dispatch(down(5, 5))
	s.Dispatch(up(5, 5))
	send(s, key(KeyUp), key(KeyPageUp), key(KeyHome), key(KeyEnd), key(KeyDownArrow))
	if want := []int{90, 89, 79, 0, 99}; !slices.Equal(selected, want) {
		t.Errorf("selected %v, want %v", selected, want)
	}
	// the thumb to the top, then an arrow
	bar := l.bar.Rect
	send(s, down(bar.Min.X+5, bar.Max.Y-BarSize-3), move(bar.Min.X+5, -50), up(0, 0))
	if l.Top() != 0 {
		t.Errorf("dragged to %d", l.Top())
	}
	send(s, down(bar.Min.X+5, bar.Max.Y-3), up(0, 0))
	if l.Top() != 1 || l.Index != 99 {
		t.Errorf("arrow: first row %d, selected %d", l.Top(), l.Index)
	}
	opened := -1
	l.OnOpen = func(n int) { opened = n }
	e := down(5, 5)
	e.Clicks = 2
	s.Dispatch(e)
	if opened != 1 {
		t.Errorf("double click opened %d", opened)
	}
	l.Rows = l.Rows[:3]
	if l.Top() != 0 || l.Index > 2 {
		t.Error("the list does not follow fewer rows")
	}
}

func TestTextFieldLimit(t *testing.T) {
	f := NewTextField(image.Rect(0, 0, 100, 20), "", 15)
	s := newStack(f)
	s.Next()
	typed(s, "abcdefghijklmnop")
	if f.Text() != "abcdefghijklmno" {
		t.Errorf("got %q", f.Text())
	}
	send(s, key(KeyHome), key(KeyDelete), key(KeyRight), key(KeyBackspace))
	typed(s, "XYZ")
	if f.Text() != "XYcdefghijklmno" {
		t.Errorf("after editing %q", f.Text())
	}
	s.Dispatch(Event{Kind: KeyDown, Key: KeyRune, Rune: 'a', Ctrl: true})
	f.Accept = Digits
	typed(s, "4x2")
	if f.Text() != "42" {
		t.Errorf("numbers only: %q", f.Text())
	}
}

func TestTextFieldLines(t *testing.T) {
	f := &TextField{Multiline: true}
	f.Rect = image.Rect(0, 0, 60, 100)
	s := newStack(f)
	s.Next()
	typed(s, "one two three four")
	starts := f.lines()
	if len(starts) < 3 {
		t.Fatalf("not broken: %v", starts)
	}
	for _, at := range starts[1 : len(starts)-1] {
		if f.text[at-1] != ' ' {
			t.Errorf("line starts at %d inside a word", at)
		}
	}
	send(s, key(KeyUp), key(KeyEnd), key(KeyEnter))
	if n := strings.Count(f.Text(), "\n"); n != 1 || len(f.lines()) < len(starts) {
		t.Errorf("%q", f.Text())
	}
}

func TestDialogKeysAndLayers(t *testing.T) {
	below := 0
	s := newStack(NewButton(image.Rect(0, 0, 800, 600), "b", func() { below++ }))
	s.Next()
	var pressed []int
	first := s.Focused()
	d := Message(s, "Title", "Text", []string{"&Yes", "&No"}, func(n int) { pressed = append(pressed, n) })
	if first.Common().Focused() {
		t.Error("two widgets show the focus")
	}
	send(s, down(1, 1), up(1, 1))
	if below != 0 {
		t.Error("a click went through the dialog")
	}
	if got := d.Rect.Add(d.Rect.Min); got.Min.X+got.Max.X < 780 {
		t.Errorf("not in the middle: %v", d.Rect)
	}
	before := d.Kids[1].Common().Rect
	send(s, down(d.Rect.Min.X+20, d.Rect.Min.Y+8), move(d.Rect.Min.X+30, d.Rect.Min.Y+18), up(0, 0))
	if d.Kids[1].Common().Rect != before.Add(image.Pt(10, 10)) {
		t.Error("the widgets do not move with the dialog")
	}
	s.Dispatch(key(KeyEscape))
	Message(s, "", "", []string{"Yes", "No"}, func(n int) { pressed = append(pressed, n) })
	s.Dispatch(key(KeyEnter))
	if !slices.Equal(pressed, []int{1, 0}) || len(s.Layers()) != 1 {
		t.Errorf("pressed %v, %d layers", pressed, len(s.Layers()))
	}
	s.Dispatch(key(KeyEnter))
	if below != 1 || !first.Common().Focused() {
		t.Error("the focus does not come back")
	}
}

func TestMenuBar(t *testing.T) {
	var ran []string
	run := func(name string) func() { return func() { ran = append(ran, name) } }
	can := false
	bar := &MenuBar{Menus: func() []MenuItem {
		return []MenuItem{
			{Text: "&File", Items: []MenuItem{{Text: "&New", Key: "Ctrl+N", Action: run("new")}, {}, {Text: "&Save", Key: "Ctrl+S", Action: run("save"), Disabled: !can}}},
			{Text: "&View", Items: []MenuItem{{Text: "&Zoom", Items: []MenuItem{{Text: "&25", Action: run("25")}, {Text: "&50", Action: run("50")}}}}},
		}
	}}
	bar.Rect = image.Rect(0, 0, 800, 20)
	s := newStack(bar)
	ctrl := func(r rune) Event { return Event{Kind: KeyDown, Key: KeyRune, Rune: r, Ctrl: true} }
	send(s, ctrl('n'), ctrl('s'))
	can = true
	send(s, ctrl('s'))
	// by pointer
	title := bar.titles(bar.Menus())[0].Min.Add(image.Pt(5, 5))
	send(s, down(title.X, title.Y), up(title.X, title.Y))
	menu, ok := s.Top().(*Menu)
	if !ok {
		t.Fatal("no menu")
	}
	p := menu.row(0).Min.Add(image.Pt(5, 5))
	send(s, move(p.X, p.Y), down(p.X, p.Y), up(p.X, p.Y))
	// a second click on the title closes the menu
	send(s, down(title.X, title.Y), up(title.X, title.Y), down(title.X, title.Y), up(title.X, title.Y))
	if len(s.Layers()) != 1 {
		t.Error("the menu is still open")
	}
	// by keys only: File, to the right View, Zoom, 50
	s.SetFocus(bar)
	send(s, key(KeyEnter), key(KeyRight), key(KeyRight), key(KeyDownArrow), key(KeyEnter))
	if want := []string{"new", "save", "new", "50"}; !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
	if len(s.Layers()) != 1 || s.Focused() != bar {
		t.Error("the menus are not closed")
	}
}

func TestDropDown(t *testing.T) {
	d := NewDropDown(image.Rect(0, 0, 100, 21), "a", "b", "c")
	changed := -1
	d.OnChange = func(n int) { changed = n }
	s := newStack(d)
	send(s, down(5, 5), up(5, 5))
	list := s.Top().Common().Rect
	send(s, down(5, list.Max.Y-5), up(5, list.Max.Y-5))
	if d.Index != 2 || changed != 2 || len(s.Layers()) != 1 {
		t.Errorf("index %d, told %d, %d layers", d.Index, changed, len(s.Layers()))
	}
	send(s, key(KeyEnter), key(KeyUp), key(KeyEnter))
	if d.Index != 1 || len(s.Layers()) != 1 {
		t.Errorf("by keys: index %d, %d layers", d.Index, len(s.Layers()))
	}
	send(s, key(KeyEnter), key(KeyUp), key(KeyEscape))
	send(s, down(5, 5), up(5, 5), down(5, 5), up(5, 5))
	if d.Index != 1 || len(s.Layers()) != 1 {
		t.Errorf("left without a choice: index %d, %d layers", d.Index, len(s.Layers()))
	}
}

func TestDropDownRowStyle(t *testing.T) {
	d := NewDropDown(image.Rect(0, 0, 100, 21), "a", "b")
	red := color.RGBA{R: 255, A: 255}
	d.RowStyle = func(row int) Style { return Style{Bold: row == 1, Color: red} }
	if st := d.style(1, false); !st.Bold || st.Color != red {
		t.Errorf("row 1 is drawn with %+v", st)
	}
	if st := d.style(0, true); st.Bold || st.Color != White {
		t.Errorf("the selected row 0 is drawn with %+v", st)
	}
}

func TestScrollBarKeys(t *testing.T) {
	bar := &ScrollBar{Horizontal: true, Max: 100}
	bar.Rect = image.Rect(10, 40, 210, 56)
	s := newStack(bar)
	s.Next()
	for _, step := range []struct {
		key  Key
		want int
	}{{KeyRight, 1}, {KeyPageDown, 11}, {KeyLeft, 10}, {KeyPageUp, 0}, {KeyDownArrow, 0}} {
		if send(s, key(step.key)); bar.Value != step.want {
			t.Errorf("key %d: value %d and not %d", step.key, bar.Value, step.want)
		}
	}
}

func TestMnemonic(t *testing.T) {
	for in, want := range map[string]struct {
		text string
		at   int
	}{"&File": {"File", 0}, "A && B": {"A & B", -1}, "Save &As": {"Save As", 5}, "x": {"x", -1}, "&&&x": {"&x", 1}} {
		if text, at := mnemonic(in); text != want.text || at != want.at {
			t.Errorf("%q: %q %d", in, text, at)
		}
	}
}

func TestFromTemplate(t *testing.T) {
	d := FromTemplate(gamedata.DialogTemplate{Width: 100, Height: 80, Caption: "Test", Controls: []gamedata.Control{
		{Class: "STATIC", ID: NoID, Style: 0x50020002, Text: "&Name:", Width: 40, Height: 8},
		{Class: "EDIT", ID: 268, Style: 0x508100a0, X: 44, Width: 40, Height: 12},
		{Class: "BUTTON", ID: 10, Style: 0x50020009, Text: "a", Y: 16, Width: 40, Height: 10},
		{Class: "BUTTON", ID: 11, Style: 0x50000009, Text: "b", Y: 28, Width: 40, Height: 10},
		{Class: "BUTTON", ID: 12, Style: 0x50020009, Text: "c", Y: 40, Width: 40, Height: 10},
		{Class: "BUTTON", ID: 1, Style: 0x50010001, Text: "OK", Y: 60, Width: 40, Height: 14},
		{Class: "BUTTON", ID: 2, Style: 0x58010000, Text: "Cancel", X: 44, Y: 60, Width: 40, Height: 14},
		{Class: "BUTTON", ID: 118, Style: 0x50010000, Text: "&Help", X: 88, Y: 60, Width: 10, Height: 14},
	}}, nil)
	s := newStack()
	d.Show(s)
	field := Find[*TextField](d, 268)
	if field == nil || !field.Password || Find[*Button](d, 268) != nil || Find[*Button](d, 118) != nil {
		t.Fatal("wrong controls")
	}
	if got, want := field.Rect.Sub(d.Body().Min), image.Rect(66, 0, 126, 20); got != want {
		t.Errorf("place %v, want %v", got, want)
	}
	a, b, c := Find[*Radio](d, 10), Find[*Radio](d, 11), Find[*Radio](d, 12)
	if a.Group != b.Group || a.Group == c.Group {
		t.Error("wrong radio groups")
	}
	if d.Default != Find[*Button](d, 1) || d.Cancel != Find[*Button](d, 2) || !d.Cancel.Disabled {
		t.Error("wrong OK and Cancel")
	}
	s.SetFocus(b)
	s.Dispatch(key(KeySpace))
	s.Dispatch(Event{Kind: KeyDown, Key: KeyRune, Rune: 'n', Alt: true})
	if a.Group.Index != 1 || s.Focused() != field {
		t.Errorf("radio %d, focus %T", a.Group.Index, s.Focused())
	}
}

// TestAllTemplates builds every dialog of the original and goes through it with the keys.
func TestAllTemplates(t *testing.T) {
	path := os.Getenv("STARS_EXE")
	if path == "" {
		t.Skip("STARS_EXE is not set: it names the player's copy of the program")
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	im, err := gamedata.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range im.Resources() {
		if r.Type != gamedata.TypeDialog {
			continue
		}
		template, err := im.Dialog(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		d := FromTemplate(template, nil)
		s := newStack()
		d.Show(s)
		all := s.Focusables()
		for range all {
			s.Next()
			if s.Focused() == nil {
				t.Errorf("%s: no focus", r.ID)
			}
		}
		for _, w := range all {
			// drop-down lists and lists of the original may be higher than the dialog
			if _, ok := w.(*Button); ok && !w.Common().Rect.Overlaps(d.Rect) {
				t.Errorf("%s: control %d at %v is outside of %v", r.ID, w.Common().ID, w.Common().Rect, d.Rect)
			}
		}
	}
}

// A list that a floating window opens lies above it and gets the clicks.
func TestDropDownInFloat(t *testing.T) {
	s := newStack()
	box := NewDropDown(image.Rect(10, 10, 110, 30), "one", "two", "three")
	window := NewDialog("Float", image.Pt(200, 200))
	Move(window, window.Rect.Min.Mul(-1))
	box.Rect = box.Rect.Add(window.Body().Min)
	window.Add(box)
	s.Floats = []Widget{window}
	at := box.Rect.Min.Add(image.Pt(5, 5))
	click := func(p image.Point) { send(s, down(p.X, p.Y), up(p.X, p.Y)) }
	click(at)
	if len(s.Layers()) != 2 {
		t.Fatal("the list does not open")
	}
	var written []string
	s.Draw(&Canvas{Image: ebiten.NewImage(640, 480), Scale: 1, OnText: func(_ image.Point, text string) { written = append(written, text) }})
	if n := len(written); n < 4 || written[n-1] != "three" {
		t.Errorf("the list is not drawn last: %q", written)
	}
	click(box.Rect.Min.Add(image.Pt(5, box.Rect.Dy()+LineHeight+LineHeight/2+2)))
	if box.Index != 1 || len(s.Layers()) != 1 {
		t.Errorf("line %d of %d layers", box.Index, len(s.Layers()))
	}
	click(at)
	click(at) // closes it again
	if len(s.Layers()) != 1 {
		t.Error("the list stays open")
	}
	click(at)
	click(window.Rect.Min.Add(image.Pt(150, 150)))
	if len(s.Layers()) != 1 {
		t.Error("a click beside the list does not close it")
	}
}

func TestTextFieldCut(t *testing.T) {
	f := &TextField{}
	f.SetText("Wasps")
	s := newStack(f)
	s.SetFocus(f)
	send(s, key(KeyEnd))
	f.Cut(3)
	typed(s, "p")
	if f.Text() != "Wasp" {
		t.Errorf("the text is %q", f.Text())
	}
}

// Enter belongs to the default button of a dialog, unless the focus is on another push button.
func TestEnterPressesDefault(t *testing.T) {
	var ran string
	d := NewDialog("Test", image.Pt(200, 200))
	at := d.Body().Min
	group := NewRadioGroup()
	place := func(y int) image.Rectangle { return image.Rect(0, y, 80, y+20).Add(at) }
	first, second := group.Add(place(0), "one"), group.Add(place(20), "two")
	box := &CheckBox{Text: "box"}
	box.Rect = place(40)
	list := NewDropDown(place(60), "a", "b")
	arrow, other := NewButton(place(80), "", func() { ran += "arrow " }), NewButton(place(100), "Other", func() { ran += "other " })
	arrow.LeaveEnter = true
	d.Default = NewButton(place(120), "OK", func() { ran += "default " })
	d.Add(first, second, box, list, arrow, other, d.Default)
	s := newStack()
	d.Show(s)
	enter := func(w Widget, k Key) string {
		ran = ""
		s.SetFocus(w)
		s.Dispatch(key(k))
		return ran
	}
	for _, w := range []Widget{first, second, box, list, arrow} {
		if got := enter(w, KeyEnter); got != "default " || group.Index != -1 || box.Checked || s.Top() != Widget(d) {
			t.Errorf("Enter on %T: %q, choice %d, box %t", w, got, group.Index, box.Checked)
		}
	}
	if got := enter(other, KeyEnter); got != "other " {
		t.Errorf("Enter on another button: %q", got)
	}
	enter(second, KeySpace)
	enter(box, KeySpace)
	if got := enter(arrow, KeySpace); got != "arrow " || group.Index != 1 || !box.Checked {
		t.Errorf("Space: %q, choice %d, box %t", got, group.Index, box.Checked)
	}

	// without a default button Enter stays with the widget, and so does the select key of a remote control
	d.Default.Hidden = true
	if enter(first, KeyEnter); group.Index != 0 {
		t.Error("Enter does nothing in a dialog without a default button")
	}
	d.Default.Hidden = false
	s.Compact = &Compact{Remote: true}
	if got := enter(second, KeyEnter); got != "" || group.Index != 1 {
		t.Errorf("the select key: %q, choice %d", got, group.Index)
	}
}

// Any part of a dialog that is larger than the screen can be brought onto it.
func TestLargeDialogCanBeMoved(t *testing.T) {
	s := newStack()
	s.Size = image.Pt(520, 380)
	d := NewDialog("Large", image.Pt(610, 489))
	d.Show(s)
	drag := func(from, by image.Point) image.Rectangle {
		to := from.Add(by)
		send(s, down(from.X, from.Y), move(to.X, to.Y), up(to.X, to.Y))
		return d.Rect
	}
	if d.Rect != image.Rect(0, 0, 616, 515) {
		t.Fatal(d.Rect)
	}
	if got := drag(image.Pt(300, 10), image.Pt(-200, -200)); got.Max != s.Size {
		t.Error("the lower right corner is at", got.Max)
	}
	if got := drag(image.Pt(300, 200), image.Pt(50, 60)); got.Min != image.Pt(-46, -75) {
		t.Error("the title is outside, and a drag of an empty place moves it to", got.Min)
	}
	if got := drag(image.Pt(300, 200), image.Pt(500, 500)); got.Min != (image.Point{}) {
		t.Error("back at", got.Min)
	}

	// only too high: across it stays inside
	d.Rect.Max.X = 300
	if got := drag(image.Pt(30, 10), image.Pt(900, -900)); got.Max != s.Size {
		t.Error("the high dialog ends at", got.Max)
	}

	// one that fits is moved by its title, which stays on the screen
	s.Close(d)
	d = NewDialog("Small", image.Pt(200, 100))
	d.Show(s)
	at := d.Rect.Min
	if got := drag(at.Add(image.Pt(50, 60)), image.Pt(10, 10)); got.Min != at {
		t.Error("an empty place moves it to", got.Min)
	}
	if got := drag(at.Add(image.Pt(50, 5)), image.Pt(0, -at.Y-1)); got.Min != at {
		t.Error("the title is above the screen:", got.Min)
	}
	if got := drag(at.Add(image.Pt(50, 5)), image.Pt(-10, -20)); got.Min != at.Sub(image.Pt(10, 20)) {
		t.Error("the title moves it to", got.Min)
	}
}

// A window beside another leaves it in use; what is opened later lies above both.
func TestShowBeside(t *testing.T) {
	pressed := ""
	under := NewButton(image.Rect(300, 300, 400, 400), "under", func() { pressed += "under " })
	s := newStack(under)
	window := func(title string, at image.Point) *Dialog {
		d := NewDialog(title, image.Pt(100, 100))
		Move(d, at)
		r := d.Body()
		d.Add(NewButton(r, title, func() { pressed += title + " " }))
		return d
	}
	click := func(x, y int) string {
		pressed = ""
		send(s, down(x, y), up(x, y))
		return pressed
	}
	texts := func() (out []string) {
		s.Draw(&Canvas{Image: ebiten.NewImage(800, 600), Scale: 1, OnText: func(_ image.Point, text string) { out = append(out, text) }})
		return out
	}
	beside, first, second := window("beside", image.Pt(280, 280)), window("first", image.Pt(300, 300)), window("second", image.Pt(320, 320))
	s.ShowBeside(beside)
	if len(s.Layers()) != 1 || !slices.Contains(s.Windows(), Widget(beside)) || click(330, 340) != "beside " || click(399, 399) != "under " {
		t.Errorf("the window beside: %d layers, %q", len(s.Layers()), pressed)
	}
	s.Push(first)
	if got := texts(); got[len(got)-1] != "first" || click(330, 340) != "first " || click(290, 330) != "" {
		t.Errorf("the dialog: %q, %q", got, pressed)
	}
	s.ShowBeside(second) // that of a dialog lies above it, and stays when the dialog is closed
	if got := texts(); got[len(got)-1] != "second" || click(350, 380) != "second " {
		t.Errorf("above the dialog: %q, %q", got, pressed)
	}
	s.Close(first)
	if len(s.Layers()) != 1 || click(350, 380) != "second " || click(290, 330) != "beside " {
		t.Errorf("after the dialog: %q", pressed)
	}
	s.Close(second)
	s.Close(beside)
	if len(s.Windows()) != 1 || click(350, 380) != "under " || new(Stack).Under(image.Pt(1, 1)) != nil {
		t.Errorf("%d windows, %q", len(s.Windows()), pressed)
	}
}

// The arrows move the mark of a list with Toggle, and a click, Space or the select key changes a row.
func TestToggleList(t *testing.T) {
	on := map[int]bool{}
	l := NewList(image.Rect(0, 0, 100, 100), "a", "b", "c")
	l.Toggle = func(n int) { on[n] = !on[n] }
	s := newStack(l)
	s.SetFocus(l)
	send(s, key(KeySpace), key(KeyDownArrow), key(KeyDownArrow), key(KeyEnter))
	if len(on) != 0 || l.Index != 1 {
		t.Error("changed without a mark or by the arrows:", on, l.Index)
	}
	send(s, key(KeySpace), down(10, 40), up(10, 40))
	if !on[1] || !on[2] {
		t.Error("Space and a click:", on)
	}
	s.Compact = &Compact{Target: finger, Remote: true}
	s.Dispatch(key(KeyEnter))
	if on[2] {
		t.Error("the select key does nothing")
	}
}

// radioDialog has a text field, three radio buttons and a button.
func radioDialog() (*Stack, *RadioGroup, []Widget) {
	d := NewDialog("Test", image.Pt(200, 200))
	place := func(y int) image.Rectangle { return image.Rect(0, y, 80, y+20).Add(d.Body().Min) }
	field, group := NewTextField(place(0), "", 0), NewRadioGroup()
	all := []Widget{field, group.Add(place(20), "one"), group.Add(place(40), "two"), group.Add(place(60), "three"), NewButton(place(80), "Other", nil)}
	d.Add(all...)
	s := newStack()
	d.Show(s)
	return s, group, all
}

func TestTabSkipsRadioGroup(t *testing.T) {
	s, group, all := radioDialog()
	stops := func(want ...int) {
		t.Helper()
		s.SetFocus(all[0])
		for _, n := range want {
			if s.Next(); s.Focused() != all[n] {
				t.Errorf("Tab leads to %d and not to %d", slices.Index(all, s.Focused()), n)
			}
		}
	}
	stops(1, 4, 0) // no choice
	group.Choose(1)
	stops(2, 4, 0)
	s.Prev()
	if s.Prev(); s.Focused() != all[2] {
		t.Error("Shift and Tab do not lead to the choice")
	}
	all[2].Common().Disabled = true
	stops(1, 4, 0)
	all[2].Common().Disabled = false
	s.Compact = &Compact{Remote: true}
	stops(1, 2, 3, 4, 0)
}

func TestArrowChoosesRadio(t *testing.T) {
	s, group, all := radioDialog()
	group.Choose(1)
	var changes []int
	group.OnChange = func(n int) { changes = append(changes, n) }
	s.SetFocus(all[2])
	press := func(k Key, want int) {
		t.Helper()
		changes = nil
		if send(s, key(k)); group.Index != want || s.Focused() != all[want+1] || !slices.Equal(changes, []int{want}) {
			t.Errorf("choice %d, focus on %d, changes %v; not %d", group.Index, slices.Index(all, s.Focused()), changes, want)
		}
	}
	press(KeyDownArrow, 2)
	press(KeyRight, 0)
	press(KeyUp, 2)
	press(KeyLeft, 1)
	all[1].Common().Disabled, all[3].Common().Hidden = true, true
	changes = nil
	if send(s, key(KeyDownArrow)); group.Index != 1 || changes != nil || s.Focused() != all[2] {
		t.Error("a button that cannot be used is chosen")
	}
	all[3].Common().Hidden = false
	press(KeyDownArrow, 2)
	s.Compact = &Compact{}
	changes = nil
	if send(s, key(KeyUp)); group.Index != 2 || changes != nil {
		t.Error("the arrow keys choose on a television")
	}
}

func TestUnder(t *testing.T) {
	if (&Stack{}).Under(image.Pt(1, 1)) != nil {
		t.Error("a window without windows")
	}
	s, _, all := radioDialog()
	below, float := s.Top(), &Panel{}
	float.Rect = image.Rect(0, 0, 20, 20)
	s.Floats = []Widget{float}
	in, out := image.Pt(5, 5), image.Pt(50, 50)
	if s.Under(in) != Widget(float) || s.Under(out) != below {
		t.Error("the window under the mouse is not found")
	}
	if s.capture = all[4]; s.Under(in) != below {
		t.Error("the window that holds the mouse is not found")
	}
	if s.capture = float; s.Under(out) != Widget(float) {
		t.Error("the small window that holds the mouse is not found")
	}
}
