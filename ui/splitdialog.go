package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// askName asks for a name. accept gets what was typed.
func (a *App) askName(title int, name string, longest int, change func(*widget.TextField), accept func(string)) {
	const nameDialog, nameBox = "2019", 268
	d := a.dialog(nameDialog)
	d.Title = a.Text(title)
	field := widget.Find[*widget.TextField](d, nameBox)
	field.Limit = longest
	field.SetText(name)
	field.Accept = func(r rune) bool { return r >= ' ' && r <= 'ÿ' } // what the files can hold
	if change != nil {
		field.OnChange = func(string) { change(field) }
	}
	d.Default.OnClick = func() {
		a.Stack.Close(d)
		accept(field.Text())
	}
	a.showAt(d, namePlace)
	a.Stack.SetFocus(field)
}

func (a *App) renameFleet() {
	const title, longest, widest = 716, 31, 160
	cut := func(s string) string {
		text := []rune(s)
		for (widget.Style{}).Width(string(text)) > widest {
			text = text[:len(text)-1]
		}
		return string(text)
	}
	a.keepPlace(namePlace, a.commandPane.Common().Rect) // QUIRK: the original notes the place of the pane before it asks
	a.askName(title, a.Game.FleetName(a.Game.ID), longest, func(f *widget.TextField) {
		if s := cut(f.Text()); s != f.Text() {
			f.SetText(s)
		}
	}, func(s string) { a.done(a.Game.Rename(cut(s))) })
}

// mergeFleets lets the player choose which fleets here become one (MERGEFLEETSDLG).
func (a *App) mergeFleets() {
	const mergeDialog, listID, allID, noneID = "82", 81, 2040, 2041
	d := a.dialog(mergeDialog)
	fleets := a.Game.MergeChoice()
	chosen := make([]bool, len(fleets))
	list := widget.Find[*widget.List](d, listID)
	for n, id := range fleets {
		name := a.Game.FleetName(id)
		if len(a.Game.Game.FleetByID(id).Waypoints) > 1 {
			name += " *"
		}
		list.Rows = append(list.Rows, name)
		chosen[n] = len(fleets) == 2 || id == a.Game.ID
	}
	list.Index = slices.Index(fleets, a.Game.ID)
	list.DrawRow = func(c *widget.Canvas, n int, r image.Rectangle, marked bool) {
		st := widget.Style{}
		c.Fill(r, widget.White)
		if chosen[n] {
			c.Fill(r, widget.Selection)
			st.Color = widget.White
		}
		if marked && list.Focused() {
			c.Frame(r, widget.Shadow, widget.Shadow)
		}
		r.Min.X += 3
		c.TextIn(r, list.Rows[n], st)
	}
	list.Toggle = func(n int) { chosen[n] = !chosen[n] }
	all := func(on bool) func() {
		return func() {
			for n := range chosen {
				chosen[n] = on
			}
		}
	}
	widget.Find[*widget.Button](d, allID).OnClick = all(true)
	widget.Find[*widget.Button](d, noneID).OnClick = all(false)
	d.Default.OnClick = func() {
		var ids []uint16
		merged := make([]bool, len(fleets))
		for n, id := range fleets {
			// QUIRK: a fleet that was not chosen when the tutorial refused does not come back
			if !chosen[n] {
				fleets[n] = client.None
			} else if id != client.None {
				ids, merged[n] = append(ids, id), true
			}
		}
		if !a.tutorialAllowsMerge(merged) {
			return
		}
		a.Stack.Close(d)
		a.done(a.Game.Merge(ids))
	}
	a.showAt(d, mergePlace)
}

const (
	presets         = 4
	defaultTemplate = 554
	unusedText      = 1197
	customText      = 1198
)

// presetDialog names, fills and clears four sets of the player. fill takes the present orders over into a set.
type presetDialog struct {
	place              string // the key of showAt
	title, renameTitle int
	fixed              bool // the first set always is there and has its own name
	name               func(n int) *string
	fill, clear        func(n int)
	draw               func(c *widget.Canvas, r image.Rectangle, n int) // the set under the list of them, not nil for transports
	lines              func(n int) []string                             // else the lines of the list there
	note               func(n int) string                               // and what is written below that
	restore            func()
}

func (a *App) customize(p presetDialog) {
	const (
		dialogID, firstRadio, listID           = "89", 1073, 1047
		importID, deleteID, renameID, headline = 2070, 2071, 1051, 1200
	)
	d := a.dialog(dialogID)
	d.Title = a.Text(p.title)
	list := widget.Find[*widget.List](d, listID)
	list.Hidden = p.lines == nil
	remove, rename := widget.Find[*widget.Button](d, deleteID), widget.Find[*widget.Button](d, renameID)
	first := widget.Find[*widget.Radio](d, firstRadio)
	last := widget.Find[*widget.Radio](d, firstRadio+presets-1)
	if p.lines != nil { // room for the note
		d.Rect.Max.Y = list.Rect.Max.Y + 2 + line + 9
	}
	chosen := 0
	show := func() {
		for n := range presets {
			text := *p.name(n)
			if text == "" {
				text = a.Text(unusedText, n+1)
			}
			widget.Find[*widget.Radio](d, firstRadio+n).Text = noMnemonic(text)
		}
		off := *p.name(chosen) == "" || p.fixed && chosen == 0
		remove.Disabled, rename.Disabled = off, off
		if p.lines != nil {
			list.Rows, list.Index = p.lines(chosen), -1
			list.ScrollTo(0)
		}
	}
	first.Group.Choose(0)
	first.Group.OnChange = func(n int) {
		chosen = n
		show()
	}
	named := func(then func()) func() {
		return func() {
			if p.fixed && chosen == 0 {
				then()
				return
			}
			name := *p.name(chosen)
			if name == "" {
				name = a.Text(customText, chosen)
			}
			const longest = 12
			a.askName(p.renameTitle, name, longest, nil, func(s string) {
				if s == "" {
					s = a.Text(customText, chosen)
				}
				*p.name(chosen) = s
				then()
			})
		}
	}
	widget.Find[*widget.Button](d, importID).OnClick = named(func() {
		p.fill(chosen)
		show()
	})
	rename.OnClick = named(show)
	remove.OnClick = func() {
		*p.name(chosen) = ""
		p.clear(chosen)
		show()
	}
	frame := &area{draw: func(c *widget.Canvas, _ image.Rectangle) {
		r := first.Rect.Union(last.Rect).Inset(-line / 2)
		r.Min.X, r.Max.X = r.Min.X-line/2, r.Max.X+line/2
		c.Frame(r, widget.Shadow, widget.Light)
		heading := a.Text(headline)
		at := image.Pt(r.Min.X+8, r.Min.Y-line/2)
		box(c, at.X, at.Y, bold.Width(heading), line, widget.Face)
		c.Text(at, heading, bold)
		if p.lines == nil {
			p.draw(c, image.Rect(d.Body().Min.X, r.Max.Y+8, r.Max.X, d.Body().Max.Y), chosen)
		} else if *p.name(chosen) != "" {
			c.Text(image.Pt(r.Min.X, list.Rect.Max.Y+2), p.note(chosen), bold)
		}
	}}
	frame.Rect = d.Body()
	d.Kids = append([]widget.Widget{frame}, d.Kids...)
	d.Default.OnClick = func() {
		a.Stack.Close(d)
		a.SaveSettings()
	}
	d.Cancel.OnClick = func() {
		a.Stack.Close(d)
		p.restore()
	}
	show()
	a.showAt(d, p.place)
}

// customizeTransports is for the player's own transport orders (ZIPORDERDLG).
func (a *App) customizeTransports() {
	const title, renameTitle, empty, firstAction = 555, 1201, 1207, 109
	before := slices.Clone(a.Settings.Transports)
	sets := append(a.Settings.Transports, make([]TransportPreset, presets)...)[:max(presets, len(before))]
	a.Settings.Transports = sets
	a.customize(presetDialog{
		place: transportPlace,
		title: title, renameTitle: renameTitle,
		name:    func(n int) *string { return &sets[n].Name },
		fill:    func(n int) { sets[n].Orders = a.Game.Fleet.Waypoints[a.Game.Waypoint].Orders },
		clear:   func(int) {},
		restore: func() { a.Settings.Transports = before },
		draw: func(c *widget.Canvas, r image.Rectangle, n int) {
			if sets[n].Name == "" {
				c.Text(image.Pt(r.Min.X+12, r.Min.Y), a.Text(empty), bold)
				return
			}
			right := r.Min.X + bold.Width(cargoNames[2]) + 8
			for kind, order := range sets[n].Orders {
				y := r.Min.Y + kind*line
				textRight(c, right, y, cargoNames[kind], widget.Style{Bold: true, Color: cargoColors[kind]})
				text := a.Text(firstAction + int(order>>engine.OrderActionShift))
				// QUIRK: percentages, too, are shown in kT.
				if start, ok := strings.CutSuffix(text, "..."); ok {
					text = fmt.Sprintf("%s %dkT", start, order&engine.OrderAmountMask)
				}
				c.Text(image.Pt(right+6, y), text, bold)
			}
		},
	})
}
