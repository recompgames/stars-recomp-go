package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// reportCommands is for messages, reports, battles, pop-ups and help. It is the last of its kind, because a command
// that would leave the tutorial asks first.
func reportCommands(a *App) {
	a.messagePane = newMessagePane(a)
	a.explain, a.order = a.showInfo, a.reportOrder
	for kind, command := range reportMenu {
		a.handle(command, handler{enabled: a.inGame, run: func() { a.openReport(kind) },
			checked: func() bool { return a.reports != nil && a.reports.open != nil && a.reports.open.kind == kind }})
	}
	a.handle(CmdNextReport, handler{enabled: a.inGame, run: a.nextReport})
	a.handle(CmdScore, handler{enabled: a.hasPlayer, run: a.showScores})
	const mapWritten, planetsWritten, fleetsWritten = 1223, 1225, 1227
	a.handle(CmdDumpUniverse, handler{enabled: a.inGame, run: func() {
		a.export("map", mapWritten, func(out *bytes.Buffer) error { return a.Game.WriteMap(out) })
	}})
	a.handle(CmdDumpPlanets, handler{enabled: a.inGame, run: func() {
		a.export(a.exportExt("pla", "p"), planetsWritten, func(out *bytes.Buffer) error { return a.reports.WritePlanets(out, a.Settings.NewReports) })
	}})
	a.handle(CmdDumpFleets, handler{enabled: a.inGame, run: func() {
		a.export(a.exportExt("fle", "f"), fleetsWritten, func(out *bytes.Buffer) error { return a.reports.WriteFleets(out, a.Settings.NewReports) })
	}})
	a.handle(CmdTutorial, handler{run: a.startTutorial})
	a.handle(CmdAbout, handler{run: a.about})

	around := func(c Command, before func(run func())) {
		h := a.commands[c]
		run := h.run
		h.run = func() { before(run) }
		a.handle(c, h)
	}
	for _, c := range [...]Command{CmdNew, CmdOpen, CmdClose, CmdExit, CmdNetHost, CmdNetJoin} {
		around(c, a.leaveTutorial)
	}
	for n := range 9 {
		around(CmdOpenRecent+Command(n), a.leaveTutorial)
	}
	for _, c := range [...]Command{CmdGenerate, CmdGenerateKey, CmdGenerate10, CmdGenerate100, CmdGenerate1000} {
		around(c, a.tutorialGenerate)
	}
}

// reportMenu has the commands of the reports.
var reportMenu = [...]Command{client.ReportPlanets: CmdPlanets, client.ReportFleets: CmdFleets, client.ReportOtherFleets: CmdEnemyFleets,
	client.ReportBattles: CmdBattles}

// reportKeys are the names of the reports in the settings.
var reportKeys = [...]string{client.ReportPlanets: "planets", client.ReportFleets: fleetReportSort, client.ReportOtherFleets: "others",
	client.ReportBattles: "battles"}

// exportExt is the extension of a text file: that of the file with more columns has the number of the player.
func (a *App) exportExt(short, detailed string) string {
	if a.Settings.NewReports {
		return numbered(detailed, int(a.Game.Player))
	}
	return short
}

// export writes a text file beside those of the game and tells the player. The text after written says that it failed.
func (a *App) export(ext string, written int, write func(out *bytes.Buffer) error) {
	var out bytes.Buffer
	path := a.files.path(ext)
	err := write(&out)
	if err == nil {
		err = writeFile(filepath.Dir(path), filepath.Base(path), out.Bytes())
	}
	if err != nil {
		written++
	}
	name := filepath.Base(path)
	if ext == "map" { // its texts have the ending
		name = strings.TrimSuffix(name, filepath.Ext(name))
	}
	widget.Message(a.Stack, "Stars!", a.Text(written, name), []string{"OK"}, nil)
}

// setExtra keeps a setting that has no field of its own.
func (a *App) setExtra(key, value string) {
	if a.Settings.Extra == nil {
		a.Settings.Extra = map[string]string{}
	}
	a.Settings.Extra[key] = value
}

// placeOf is where a window was the last time; keepPlace keeps it.
func (a *App) placeOf(key string, otherwise image.Rectangle) image.Rectangle {
	r := otherwise
	fmt.Sscan(a.Settings.Extra[key], &r.Min.X, &r.Min.Y, &r.Max.X, &r.Max.Y)
	return onScreen(r, a.Stack.Size)
}

// onScreen moves a window that is partly beside the screen; one that is too large begins at the upper left corner.
func onScreen(r image.Rectangle, screen image.Point) image.Rectangle {
	return r.Add(image.Pt(max(0, min(r.Min.X, screen.X-r.Dx())), max(0, min(r.Min.Y, screen.Y-r.Dy()))).Sub(r.Min))
}

func (a *App) keepPlace(key string, r image.Rectangle) {
	a.setExtra(key, fmt.Sprintln(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y))
}

// reportWindows are the reports about the open turn. One of them at most has a window.
type reportWindows struct {
	*client.Reports
	open *reportWindow
}

func (a *App) newReports() *reportWindows {
	if a.Game == nil {
		return nil
	}
	r := &reportWindows{Reports: a.Game.OpenReports()}
	r.OrderSet = func(orders [5]uint16) string {
		for _, set := range a.Settings.Transports {
			if set.Name != "" && set.Orders == orders {
				return set.Name
			}
		}
		return ""
	}
	for kind, key := range reportKeys {
		sort := a.Settings.ReportSorts[key]
		_, known := a.Settings.ReportSorts[key]
		r.List[kind].ReportSort = client.ReportSort{Column: max(0, min(sort.Column, r.List[kind].Columns()-1)), Ascending: known && !sort.Descending}
		fmt.Sscan(a.Settings.Extra["report_hidden_"+key], &r.List[kind].Hidden)
		r.List[kind].Hidden &^= 1 // the names always stay
	}
	return r
}

// shown is the report that has a window, or nil.
func (r *reportWindows) shown() *client.Report {
	if r == nil || r.open == nil {
		return nil
	}
	return r.open.Report
}

// reportOrder is App.order.
func (a *App) reportOrder(kind uint16) (ids []uint16) {
	r := &a.reports.List[client.ReportFleets]
	if kind == engine.ObjectPlanet {
		r = &a.reports.List[client.ReportPlanets]
	}
	r.Sort()
	for row := range r.Len() {
		if kind == engine.ObjectPlanet {
			ids = append(ids, r.Planet(row).ID)
		} else {
			ids = append(ids, r.Fleet(row).ID)
		}
	}
	return ids
}

// nextReport goes from one report to the next one; the last one is closed.
func (a *App) nextReport() {
	next := client.ReportPlanets
	if w := a.reports.open; w != nil {
		next = min(w.kind+1, client.ReportBattles)
	}
	a.openReport(next)
}

// openReport puts a report in the place of the one that is open. The battles, when they are open, are closed instead.
func (a *App) openReport(kind int) {
	if w := a.reports.open; w != nil {
		w.close()
		if kind == client.ReportBattles && w.kind == kind {
			return
		}
	}
	w := &reportWindow{app: a, kind: kind, Report: &a.reports.List[kind], first: 1}
	w.Sort()
	w.Dialog = widget.NewDialog(w.Report.Title(), image.Point{})
	w.Rect = a.placeOf("report_place_"+reportKeys[kind], image.Rectangle{Max: image.Pt(600, 400)}.Add(a.Stack.Size.Sub(image.Pt(600, 400)).Div(2)))
	w.down = &widget.ScrollBar{OnChange: func(v int) { w.top = v }}
	w.across = &widget.ScrollBar{Horizontal: true, Page: 3, OnChange: w.scrollColumns}
	w.x = widget.NewButton(image.Rectangle{}, "x", w.close)
	w.Add(w.down, w.across, w.x)
	for column := range w.Columns() {
		w.widths = append(w.widths, a.columnWidth(kind, column, w.Caption(column)))
	}
	w.arrange()
	a.reports.open = w
}

// reportWindow is the window of a report. The main window stays in use while it is open.
type reportWindow struct {
	*widget.Dialog
	*client.Report
	app          *App
	kind         int
	down, across *widget.ScrollBar
	x            *widget.Button
	widths       []int
	first        int // the column behind the names
	top, rows    int // the first row, and how many fit
	sizing       bool
	from         image.Point
}

const (
	reportRow     = line + 4
	reportHeading = line + 6
	reportEdge    = 2 // left of and above the cells
)

func (w *reportWindow) close() {
	a := w.app
	a.keepPlace("report_place_"+reportKeys[w.kind], w.Rect)
	a.setExtra("report_hidden_"+reportKeys[w.kind], fmt.Sprint(w.Hidden))
	a.reports.open = nil
	a.SaveSettings()
}

// refresh sorts the rows again, because fleets may have come and gone. The planets stay where they are, as in the
// original.
func (w *reportWindow) refresh() {
	if w.kind == client.ReportFleets || w.kind == client.ReportOtherFleets {
		w.Sort()
	}
	w.arrange()
}

// columnWidth is the width of a column (column_caption).
func (a *App) columnWidth(kind, column int, caption string) int {
	const widestProduction, widestResources = 1111, 1113
	width, digit := bold.Width(caption), bold.Width("8")
	half := width/2 + 2*width
	switch kind {
	case client.ReportPlanets:
		switch column {
		case client.PlanetColName:
			width *= 2
		case client.PlanetColProduction:
			width = 3*width + 20
		case client.PlanetColStarbase, client.PlanetColDriver, client.PlanetColRoute:
			width = max(width, 15*digit)
		case client.PlanetColCapacity:
			width = max(width, 4*digit+2)
		case client.PlanetColValue:
			width = max(width, bold.Width(a.Text(widestProduction)))
		case client.PlanetColMines, client.PlanetColFactories:
			width = max(width, 5*digit)
		case client.PlanetColMinerals:
			width = max(width, 14*digit)
		case client.PlanetColMiningRate, client.PlanetColConcentration:
			width = max(width, 11*digit)
		case client.PlanetColResources:
			width = max(width, bold.Width(a.Text(widestResources)))
		}
	case client.ReportFleets:
		switch column {
		case client.FleetColLocation:
			width = half
		case client.FleetColETA:
			width = 2*width - digit
		case client.FleetColTask:
			width = width/2 + 4*width
		case client.FleetColFuel:
			width = max(width, 5*digit)
		case client.FleetColCargo:
			width = max(width, 19*digit)
		case client.FleetColCloak:
		default:
			width *= 2
		}
	case client.ReportOtherFleets:
		switch column {
		case client.FleetColName:
			width *= 3
		case client.FleetColID, client.OtherColComposition:
			width *= 2
		case client.FleetColLocation:
			width = half
		}
	default:
		if column == client.BattleColLocation {
			width = half
		}
	}
	return (width + 6) / 2 * 2
}

// visible tells whether a column is in the window: the names always, the others from the first one on.
func (w *reportWindow) visible(column int) bool {
	return w.Shows(column) && (column == 0 || column >= w.first)
}

// arrange gives the scroll bars their places and limits (size_report, place_column_bar).
func (w *reportWindow) arrange() {
	const aroundRows, belowRows = 36, 7
	body := w.Body()
	w.x.Rect = image.Rect(body.Max.X-18, w.Rect.Min.Y+5, body.Max.X-2, w.Rect.Min.Y+20)
	w.rows = max(0, min((body.Dy()-aroundRows)/reportRow, w.Len()))
	w.down.Max, w.down.Page = w.Len()-w.rows, max(1, w.rows-1)
	w.top = min(w.top, w.down.Max)
	w.down.Value, w.down.Hidden = w.top, w.down.Max == 0
	w.down.Rect = image.Rect(body.Max.X-widget.BarSize, body.Min.Y+reportHeading, body.Max.X, body.Min.Y+reportHeading+w.rows*reportRow+1)

	left := w.widths[0] + 2
	room := body.Dx() - left - widget.BarSize - 2
	scrolled, needed := 0, 0
	for column := w.Columns() - 1; column > 0; column-- {
		// QUIRK: a hidden column takes away the room of the one before it, because its bit is looked up one too high
		if w.Hidden>>(column+1)&1 != 0 {
			continue
		}
		if w.first > column {
			scrolled++
		}
		if room -= w.widths[column]; room < 0 {
			needed++
		}
	}
	if needed == 0 || scrolled > needed {
		scrolled, w.first = 0, 1
	}
	w.across.Max, w.across.Value, w.across.Hidden = needed, scrolled, needed == 0
	y := body.Min.Y + w.rows*reportRow + line + belowRows
	w.across.Rect = image.Rect(body.Min.X+left, y, body.Max.X-widget.BarSize, y+widget.BarSize)
}

// scrollColumns finds the first column for a place of the scroll bar; hidden ones do not count.
func (w *reportWindow) scrollColumns(to int) {
	for w.first = 1; w.first < w.Columns(); w.first++ {
		if w.Shows(w.first) {
			if to <= 0 {
				return
			}
			to--
		}
	}
}

// columns calls do with the left side and the width of each column that is in the window, until it says that it is enough.
func (w *reportWindow) columns(do func(column, x, width int) bool) {
	x := w.Body().Min.X + reportEdge
	for column, width := range w.widths {
		if w.visible(column) {
			if !do(column, x, width) {
				return
			}
			x += width
		}
	}
}

func (w *reportWindow) Draw(c *widget.Canvas) {
	w.Dialog.Draw(c)
	body := w.Body()
	for n := range 3 { // the corner that makes the window larger
		c.Line(body.Max.Sub(image.Pt(3+4*n, 0)), body.Max.Sub(image.Pt(0, 3+4*n)), 1, widget.Shadow)
	}
	in := body
	if !w.down.Hidden {
		in.Max.X -= widget.BarSize
	}
	c = c.Clip(in)
	y := body.Min.Y + reportEdge
	w.columns(func(column, x, width int) bool {
		r := image.Rect(x, y, x+width-1, body.Min.Y+reportHeading)
		text, at := w.Caption(column), r.Min.X+3
		if column != 0 {
			at = r.Min.X + r.Dx()/2 - bold.Width(text)/2
		}
		c.Text(image.Pt(at, r.Min.Y+2), text, bold)
		c.Frame(r, widget.Light, widget.Shadow)
		return x < in.Max.X
	})
	for row := w.top; row < w.top+w.rows; row++ {
		y += reportRow
		box(c, body.Min.X+reportEdge, y, 1, reportRow, widget.Shadow)
		w.columns(func(column, x, width int) bool {
			box(c, x+width-1, y, 1, reportRow, widget.Shadow)
			box(c, x, y+reportRow, width, 1, widget.Shadow)
			w.drawCell(c, image.Rect(x+2, y+2, x+width-3, y+line+3), row, column)
			return x < in.Max.X
		})
	}
	if !w.across.Hidden {
		w.across.Draw(c)
	}
}

func (w *reportWindow) drawCell(c *widget.Canvas, r image.Rectangle, row, column int) {
	c = c.Clip(r)
	digit := bold.Width("8")
	for _, t := range w.Cell(row, column) {
		style := widget.Style{Bold: true, Italic: t.Italic}
		switch t.Ink {
		case client.InkBlack:
		case client.InkRed:
			style.Color = red
		case client.InkDarkRed:
			style.Color = darkRed
		case client.InkDarkYellow:
			style.Color = darkYellow
		case client.InkDarkGreen:
			style.Color = darkGreen
		case client.InkDarkBlue:
			style.Color = darkBlue
		default:
			style.Color = cargoColors[t.Ink-client.InkCargo]
		}
		switch t.Align {
		case client.AlignLeft:
			part := r
			part.Max.X -= t.Digits * digit
			c.Clip(part).Text(r.Min, t.Text, style)
		case client.AlignRight:
			textRight(c, r.Max.X-t.Pixels-bold.Width(t.Beside), r.Min.Y, t.Text, style)
		case client.AlignAt:
			textRight(c, r.Min.X+t.Digits*digit+bold.Width(t.Beside), r.Min.Y, t.Text, style)
		case client.AlignCenter:
			c.Text(image.Pt(r.Min.X+r.Dx()/2-bold.Width(t.Text)/2, r.Min.Y), t.Text, style)
		}
	}
	if w.kind != client.ReportPlanets || column != client.PlanetColName {
		return
	}
	starbase, dock, driver, gate := w.StarbaseMarks(row)
	size := r.Dy()/3 - 1
	mark := func(shown bool, n int, col color.Color) {
		if shown {
			box(c, r.Max.X-size, r.Min.Y+n*(size+1), size, size, col)
		}
	}
	first := darkBlue
	if dock {
		first = yellow
	}
	mark(starbase, 0, first)
	mark(driver, 1, purple)
	mark(gate, 2, darkGreen)
}

func (w *reportWindow) Handle(s *widget.Stack, e widget.Event) bool {
	const corner, leastWidth, leastHeight = 12, 300, 220
	body := w.Body()
	switch {
	case e.Kind == widget.PointerDown && e.Pos.X >= w.Rect.Max.X-corner && e.Pos.Y >= w.Rect.Max.Y-corner:
		w.sizing, w.from = true, w.Rect.Max.Sub(e.Pos)
		return true
	case w.sizing && (e.Kind == widget.PointerMove || e.Kind == widget.PointerUp):
		to := e.Pos.Add(w.from).Sub(w.Rect.Min)
		w.Rect.Max = w.Rect.Min.Add(image.Pt(max(leastWidth, to.X), max(leastHeight, to.Y)))
		w.arrange()
		w.sizing = e.Kind == widget.PointerMove
		return true
	case e.Kind == widget.PointerDown && e.Pos.Y >= body.Min.Y:
		w.click(e)
		return true
	case e.Kind == widget.Wheel:
		w.down.Set(w.down.Value - 3*e.Notches)
		return true
	}
	return w.Dialog.Handle(s, e)
}

// click opens the menu of a heading, or does what the column of a cell is for (click_report).
func (w *reportWindow) click(e widget.Event) {
	at := e.Pos.Sub(w.Body().Min)
	if at.X < reportEdge || at.Y < reportEdge {
		return
	}
	found, left := -1, 0
	w.columns(func(column, x, width int) bool {
		if e.Pos.X < x+width {
			found, left = column, x
		}
		return found < 0
	})
	if found < 0 {
		return
	}
	if at.Y < reportHeading {
		widget.OpenMenu(w.app.Stack, e.Pos, w.menu(w.Menu(found)))
		return
	}
	row := (at.Y - reportHeading) / reportRow
	if row >= w.rows {
		return
	}
	row += w.top
	switch w.kind {
	case client.ReportPlanets:
		w.clickPlanet(e.Pos, w.Planet(row), found, left)
	case client.ReportFleets:
		w.clickFleet(e.Pos, w.Fleet(row), found)
	case client.ReportOtherFleets:
		w.app.reports.ShowOther(row)
		w.app.otherShown()
	default:
		w.clickBattle(row)
	}
}

func (w *reportWindow) menu(lines []client.ColumnChoice) (items []widget.MenuItem) {
	for _, l := range lines {
		item := widget.MenuItem{Text: noMnemonic(l.Text), Items: w.menu(l.Lines)}
		if l.Choose != nil {
			item.Action = func() {
				l.Choose()
				w.arrange()
				a, key := w.app, reportKeys[w.kind]
				if a.Settings.ReportSorts == nil {
					a.Settings.ReportSorts = map[string]Sort{}
				}
				a.Settings.ReportSorts[key] = Sort{Column: w.Column, Descending: !w.Ascending}
				a.setExtra("report_hidden_"+key, fmt.Sprint(w.Hidden))
				a.SaveSettings()
			}
		}
		items = append(items, item)
	}
	return items
}

// clickPlanet shows a planet and what the column says about it. left is the side of the column.
func (w *reportWindow) clickPlanet(at image.Point, p *engine.Planet, column, left int) {
	const marksRoom = 8
	a, c := w.app, w.app.Game
	a.main().show(engine.ObjectPlanet, p.ID)
	about := subject{Planet: p.ID}
	switch column {
	case client.PlanetColName, client.PlanetColStarbase:
		if !p.HasStarbase() || column == client.PlanetColName && at.X-w.Body().Min.X <= w.widths[0]-marksRoom {
			return
		}
		about = subject{Kind: subjectDesign, Player: c.Player, Starbase: true, Design: &c.Game.StarbaseDesigns[c.Player][p.StarbaseSlot()],
			Damage: starbaseDamage(p)}
	case client.PlanetColPopulation, client.PlanetColValue:
		about.Kind = subjectColonists
	case client.PlanetColProduction:
		a.Command(CmdProduction)
		return
	case client.PlanetColMines:
		about.Kind = subjectInstallations
	case client.PlanetColFactories:
		about.Kind, about.Index = subjectInstallations, 1
	case client.PlanetColDefenses:
		if p.Defenses() == 0 {
			return
		}
		item, _ := c.Game.BestDefense(c.Player)
		about = subject{Kind: subjectPart, Part: engine.DesignSlot{Category: engine.PartsPlanetary, Item: item}}
	case client.PlanetColMinerals, client.PlanetColMiningRate, client.PlanetColConcentration:
		about.Kind = subjectMineral
		for end := w.widths[column]; about.Index < engine.Minerals-1 && end/3 <= at.X-left; end += w.widths[column] {
			about.Index++
		}
	case client.PlanetColResources:
		about.Kind = subjectResources
	default:
		return
	}
	a.explain(about, at)
}

func (w *reportWindow) clickFleet(at image.Point, f *engine.Fleet, column int) {
	a, c := w.app, w.app.Game
	a.main().show(engine.ObjectFleet, f.ID)
	switch column {
	case client.FleetColDestination, client.FleetColETA, client.FleetColTask:
		if w.Leaves(f) {
			c.SelectWaypoint(1)
			a.Refresh()
		}
	case client.FleetColFuel, client.FleetColCargo:
		if f.PlanetID != client.None {
			a.transfer(c.OpenTransfer(engine.ObjectFleet, f.ID, engine.ObjectPlanet, f.PlanetID))
		} else {
			a.transfer(c.OpenTransfer(engine.ObjectFleet, f.ID, engine.ObjectSpace, client.None))
		}
	case client.FleetColComposition:
		a.explain(subject{Kind: subjectFleet, Fleet: f}, at)
	}
}

// otherShown shows the fleet of another player that a click or a key has selected.
func (a *App) otherShown() {
	a.main().scanner.intoView(a.Game.Place.At)
	a.Refresh()
}

// reportKey does what the brackets are for: the fleet before or behind the one that was shown last.
func (a *App) reportKey(r rune) bool {
	if n := strings.IndexRune("[]", r); n >= 0 && a.reports.open != nil && a.reports.open.kind == client.ReportOtherFleets && a.reports.open.Len() > 0 {
		a.reports.StepOther(n == 1)
		a.otherShown()
		return true
	}
	return false
}

// clickBattle shows the place of a battle, and the battle itself when that is shown already.
func (w *reportWindow) clickBattle(row int) {
	a, before := w.app, w.app.Game.Place.At
	battle := a.reports.ShowBattle(row)
	if a.Game.Place.At != before {
		a.main().scanner.center(a.Game.Place.At)
		a.Refresh()
	}
	if battle != nil {
		a.showBattle(battle)
	}
}
