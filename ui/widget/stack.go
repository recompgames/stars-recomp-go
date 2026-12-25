package widget

import (
	"image"
	"maps"
	"slices"
)

// Widget is a rectangle that draws itself and takes events. Embed Base and
// overwrite what differs.
type Widget interface {
	Common() *Base
	Draw(c *Canvas)
	// Handle answers whether the event was used. What a widget does not use
	// goes to the widgets around it.
	Handle(s *Stack, e Event) bool
	// Focusable says whether the widget takes keys.
	Focusable() bool
}

// Container is a widget with others inside. Later children lie above earlier ones.
type Container interface {
	Widget
	Children() []Widget
}

// These are optional.
type (
	// shortcutter gets the keys that neither the focused widget nor those around it used.
	shortcutter interface {
		Shortcut(s *Stack, e Event) bool
	}
	focusWatcher interface {
		FocusChanged(focused bool)
	}
	// Ticker is called 60 times a second while the widget is shown.
	Ticker interface {
		Tick(s *Stack)
	}
)

// Base has what every widget has.
type Base struct {
	ID       int // the control's number in the original's dialogs, or 0
	Rect     image.Rectangle
	Hidden   bool
	Disabled bool
	focused  bool
}

func (b *Base) Common() *Base             { return b }
func (b *Base) Handle(*Stack, Event) bool { return false }
func (b *Base) Focusable() bool           { return false }
func (b *Base) Focused() bool             { return b.focused }

func children(w Widget) []Widget {
	if c, ok := w.(Container); ok {
		return c.Children()
	}
	return nil
}

// Walk calls f for w and all visible widgets inside it, outer ones first.
func Walk(w Widget, f func(Widget)) {
	if w.Common().Hidden {
		return
	}
	f(w)
	for _, c := range children(w) {
		Walk(c, f)
	}
}

// Move shifts a widget and all inside it, the hidden ones too.
func Move(w Widget, by image.Point) {
	w.Common().Rect = w.Common().Rect.Add(by)
	for _, c := range children(w) {
		Move(c, by)
	}
}

type layer struct {
	root    Widget
	focus   Widget
	popup   bool
	outside func(Event) bool
	closed  func()
	beside  []Widget // see ShowBeside
}

// Stack is all that is on the screen: the main window at the bottom, dialogs
// and menus above it. Only the top layer gets events.
type Stack struct {
	Size image.Point // of the screen, in logical pixels
	// OnKey gets the keys that no widget used.
	OnKey func(Event) bool
	// Floats are small windows that stay above all others but menus and pop-ups. A click on one works even
	// while a dialog is open; they get no keys.
	Floats []Widget
	// Compact is set on a phone and a television.
	Compact *Compact

	layers  []*layer
	capture Widget // gets the pointer until the button is released
}

func (s *Stack) top() *layer {
	if len(s.layers) == 0 {
		return nil
	}
	return s.layers[len(s.layers)-1]
}

// Top returns the uppermost window, dialog or menu.
func (s *Stack) Top() Widget {
	if l := s.top(); l != nil {
		return l.root
	}
	return nil
}

// Under is the window that the mouse works on at a place: the one that holds it, or else what a press would reach.
func (s *Stack) Under(p image.Point) Widget {
	l := s.top()
	if l == nil {
		return nil
	}
	if !l.popup {
		for _, w := range slices.Backward(append(slices.Clone(l.beside), s.Floats...)) {
			holds := s.capture == nil && p.In(w.Common().Rect)
			Walk(w, func(part Widget) { holds = holds || part == s.capture })
			if holds {
				return w
			}
		}
	}
	return l.root
}

// Layers returns the windows from the bottom up.
func (s *Stack) Layers() []Widget {
	var out []Widget
	for _, l := range s.layers {
		out = append(out, l.root)
	}
	return out
}

// Held tells whether a widget has the pointer because a button or finger is down on it.
func (s *Stack) Held() bool { return s.capture != nil }

// Windows returns the layers and the windows that lie beside or above them.
func (s *Stack) Windows() []Widget {
	out := append(s.Layers(), s.Floats...)
	for _, l := range s.layers {
		out = append(out, l.beside...)
	}
	return out
}

// Push shows a window above all others; those below get no events until it is closed.
func (s *Stack) Push(root Widget) {
	s.capture = nil
	if l := s.top(); l != nil {
		setFocused(l.focus, false) // it comes back in Close
	}
	s.layers = append(s.layers, &layer{root: root})
}

// Popup shows root until a click outside of it or Escape. outside may take that
// click; otherwise it goes on to what lies below. closed is called in any case. Both may be nil.
func (s *Stack) Popup(root Widget, outside func(Event) bool, closed func()) {
	s.Push(root)
	l := s.top()
	l.popup, l.outside, l.closed = true, outside, closed
}

// ShowBeside shows a window above the one at the top, which stays in use. What is opened later lies above both. It
// gets no keys. When the window below is closed it stays.
func (s *Stack) ShowBeside(w Widget) {
	l := s.top()
	l.beside = append(l.beside, w)
}

// Close takes a window away, and everything above it but the windows beside.
func (s *Stack) Close(root Widget) {
	for _, l := range s.layers {
		if at := slices.Index(l.beside, root); at >= 0 {
			l.beside = slices.Delete(l.beside, at, at+1)
			return
		}
	}
	at := slices.IndexFunc(s.layers, func(l *layer) bool { return l.root == root })
	if at < 0 {
		return
	}
	gone := s.layers[at:]
	s.layers = slices.Clone(s.layers[:at])
	s.capture = nil
	for _, l := range gone {
		if at > 0 {
			s.layers[at-1].beside = append(s.layers[at-1].beside, l.beside...)
		}
	}
	for _, l := range slices.Backward(gone) {
		setFocused(l.focus, false)
		if l.closed != nil {
			l.closed()
		}
	}
	if w := s.Focused(); w != nil {
		setFocused(w, true)
	}
}

// OnClose has closed called when a window that is open goes away.
func (s *Stack) OnClose(root Widget, closed func()) {
	for _, l := range s.layers {
		if l.root == root {
			l.closed = closed
		}
	}
}

// ClosePopups closes the menus and lists at the top.
func (s *Stack) ClosePopups() {
	for l := s.top(); l != nil && l.popup; l = s.top() {
		s.Close(l.root)
	}
}

// Resize tells the size of the screen and keeps the dialogs on it. The caller
// lays out the main window.
func (s *Stack) Resize(size image.Point) {
	if s.Size == size {
		return
	}
	s.Size = size
	s.ClosePopups()
	for _, l := range s.layers {
		if d, ok := l.root.(*Dialog); ok {
			d.center(size)
		}
	}
}

// ---- focus

// Focusables lists the widgets of the top layer that can have the focus, in order.
func (s *Stack) Focusables() []Widget {
	var out []Widget
	if l := s.top(); l != nil {
		collectFocusable(l.root, &out)
	}
	return out
}

func collectFocusable(w Widget, out *[]Widget) {
	b := w.Common()
	if b.Hidden || b.Disabled {
		return
	}
	if w.Focusable() {
		*out = append(*out, w)
	}
	for _, c := range children(w) {
		collectFocusable(c, out)
	}
}

// Focused returns the widget that gets the keys, or nil.
func (s *Stack) Focused() Widget {
	l := s.top()
	if l == nil || l.focus == nil {
		return nil
	}
	if !slices.Contains(s.Focusables(), l.focus) { // hidden, disabled or removed meanwhile
		setFocused(l.focus, false)
		l.focus = nil
	}
	return l.focus
}

func setFocused(w Widget, on bool) {
	if w == nil || w.Common().focused == on {
		return
	}
	w.Common().focused = on
	if f, ok := w.(focusWatcher); ok {
		f.FocusChanged(on)
	}
}

// SetFocus gives the keys to a widget of the top layer; nil takes them from all.
func (s *Stack) SetFocus(w Widget) {
	l := s.top()
	if l == nil || l.focus == w || w != nil && !slices.Contains(s.Focusables(), w) {
		return
	}
	setFocused(l.focus, false)
	l.focus = w
	setFocused(w, true)
}

// Next moves the focus to the next widget, from the last one to the first.
func (s *Stack) Next() { s.step(1) }

// Prev moves the focus the other way.
func (s *Stack) Prev() { s.step(-1) }

func (s *Stack) step(by int) {
	all := s.Focusables()
	if len(all) == 0 {
		return
	}
	at := slices.Index(all, s.Focused())
	if at < 0 && by < 0 {
		at = 0
	}
	for range all {
		at = (at + by + len(all)) % len(all)
		if b, ok := all[at].(*Radio); !ok || s.Compact != nil || b.standsForGroup(all) {
			break
		}
	}
	s.SetFocus(all[at])
}

// Activate does what Enter does on the focused widget.
func (s *Stack) Activate() { s.Dispatch(Event{Kind: KeyDown, Key: KeyEnter}) }

// ---- events

// path returns the widgets at a place, from the outermost to the innermost.
func path(w Widget, p image.Point) []Widget {
	b := w.Common()
	if b.Hidden || !p.In(b.Rect) {
		return nil
	}
	for _, c := range slices.Backward(children(w)) {
		if inner := path(c, p); inner != nil {
			return append([]Widget{w}, inner...)
		}
	}
	return []Widget{w}
}

// pathTo returns the widgets around target, and target.
func pathTo(w, target Widget) []Widget {
	if w == target {
		return []Widget{w}
	}
	for _, c := range children(w) {
		if inner := pathTo(c, target); inner != nil {
			return append([]Widget{w}, inner...)
		}
	}
	return nil
}

// Dispatch hands an event to the widget it is for.
func (s *Stack) Dispatch(e Event) bool {
	l := s.top()
	if l == nil {
		return false
	}
	if c := s.Compact; c != nil {
		switch {
		case e.Kind == KeyDown && c.Remote && s.remote(e):
			return true
		case e.Kind == Pinch:
			return s.pinch(e)
		case e.Kind == Wheel:
			s.pan(e.Pos, image.Pt(0, 3*LineHeight*e.Notches))
			return true
		case e.Kind <= PointerUp:
			return s.finger(e)
		}
	}
	return s.dispatchPointer(l, e)
}

// dispatchPointer hands an event to a widget at its own place.
func (s *Stack) dispatchPointer(l *layer, e Event) bool {
	switch e.Kind {
	case KeyDown, Char:
		return s.dispatchKey(l, e)
	case PointerMove, PointerUp:
		if w := s.capture; w != nil {
			if e.Kind == PointerUp {
				s.capture = nil
			}
			return w.Handle(s, e)
		}
	case PointerDown:
		s.capture = nil
		if l.popup && !e.Pos.In(l.root.Common().Rect) {
			s.Close(l.root)
			if l.outside != nil && l.outside(e) {
				return true
			}
			return s.Dispatch(e)
		}
		for _, f := range slices.Backward(s.Floats) {
			if at := path(f, e.Pos); at != nil && !l.popup {
				s.hand(at, e, func() bool { return s.top() == l && slices.Contains(s.Floats, f) })
				return true
			}
		}
		for _, f := range slices.Backward(l.beside) {
			if at := path(f, e.Pos); at != nil {
				s.hand(at, e, func() bool { return s.top() == l && slices.Contains(l.beside, f) })
				return true
			}
		}
	}
	at := path(l.root, e.Pos)
	for _, w := range at {
		if w.Common().Disabled {
			return false
		}
	}
	if e.Kind == PointerDown {
		for _, w := range slices.Backward(at) {
			if w.Focusable() {
				s.SetFocus(w)
				break
			}
		}
	}
	return s.hand(at, e, func() bool { return s.top() == l })
}

// hand gives an event to the innermost widget that uses it. There tells whether their window is still there.
func (s *Stack) hand(at []Widget, e Event, there func() bool) bool {
	for _, w := range slices.Backward(at) {
		if w.Handle(s, e) {
			// not when the handler has opened or closed a window
			if e.Kind == PointerDown && there() {
				s.capture = w
			}
			return true
		}
	}
	return false
}

func (s *Stack) dispatchKey(l *layer, e Event) bool {
	if w := s.Focused(); w != nil {
		for _, w := range slices.Backward(pathTo(l.root, w)) {
			used := false
			s.inFocus(func() { used = w.Handle(s, e) })
			if used {
				return true
			}
		}
	} else if l.root.Handle(s, e) {
		return true
	}
	if e.Kind != KeyDown {
		return false
	}
	used := false
	var after Widget // a label whose letter was pressed: the widget behind it gets the focus
	Walk(l.root, func(w Widget) {
		if used || w.Common().Disabled {
			return
		}
		if after != nil && w.Focusable() {
			s.SetFocus(w)
			used = true
			return
		}
		if label, ok := w.(*Label); ok && e.isMnemonic(label.Text) {
			after = w
		}
		if c, ok := w.(shortcutter); ok {
			used = c.Shortcut(s, e)
		}
	})
	if used {
		return true
	}
	switch {
	case e.Key == KeyEscape && l.popup:
		s.Close(l.root)
		return true
	case e.Key == KeyTab && e.Shift, e.Key == KeyUp, e.Key == KeyLeft:
		s.Prev()
		return true
	case e.Key == KeyTab, e.Key == KeyDownArrow, e.Key == KeyRight:
		s.Next()
		return true
	}
	return s.OnKey != nil && s.OnKey(e)
}

// Tick runs what goes on by itself, such as a button that repeats while it is held.
func (s *Stack) Tick() {
	if c := s.Compact; c != nil {
		c.crossed = max(0, c.crossed-1)
		s.tickTouch()
		maps.DeleteFunc(c.pages, func(w Widget, _ *page) bool {
			return !slices.Contains(s.Layers(), w) && !slices.Contains(s.Floats, w)
		})
	}
	var all []Ticker
	for _, root := range s.Windows() {
		Walk(root, func(w Widget) {
			if t, ok := w.(Ticker); ok {
				all = append(all, t)
			}
		})
	}
	for _, t := range all {
		t.Tick(s)
	}
}

// Draw draws all layers.
func (s *Stack) Draw(c *Canvas) {
	below := len(s.layers) // the windows that lie below the floats
	for below > 0 && s.layers[below-1].popup {
		below--
	}
	for n, root := range slices.Insert(s.Layers(), below, s.Floats...) {
		if b := root.Common(); s.Compact != nil && !b.Hidden && !b.Rect.Empty() {
			if p := s.page(root, n >= below && n < below+len(s.Floats)); p != nil {
				p.draw(s, c)
				continue
			}
		}
		drawWidget(c, root)
		for _, l := range s.layers {
			if l.root == root {
				for _, w := range l.beside {
					drawWidget(c, w)
				}
			}
		}
	}
	if s.Compact != nil && s.Compact.Remote {
		s.drawRemote(c)
	}
}

func drawWidget(c *Canvas, w Widget) {
	if !w.Common().Hidden && w.Common().Rect.Overlaps(c.ClipRect()) {
		w.Draw(c)
	}
}
