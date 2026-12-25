package ui

import (
	"image"
	"strconv"
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Controls of the window of the host (HOSTMODEDIALOG, src/app/host_mode.c).
const (
	idHostGenerate = 1031
	idHostAuto     = 1032
	idHostName     = 1033
	idHostFile     = 1034
	idHostPassword = 2015
	idHostYear     = 2016
	idHostSince    = 2017
)

// hostMode is the window in which the host sees who has turned in, says who plays for a player and has the next turn
// made.
type hostMode struct {
	a       *App
	game    *host.Game
	dialog  *widget.Dialog
	all     []host.PlayerStatus
	changed time.Time // when a state was last another one

	readOnly bool // nothing can be changed
}

// hostFolder opens a game as its host and shows the window.
func (a *App) hostFolder(folder, base string) {
	a.openAsHost(folder, base, func(h *host.Game) {
		m := &hostMode{a: a, game: h}
		m.readOnly = h.MarkInUse(true) != nil
		m.show()
		if a.line.wait {
			a.line.wait = false
			m.autoGenerate()
		}
	})
}

// openAsHost opens a game after the questions of the original: is another host at work, and what is the password.
func (a *App) openAsHost(folder, base string, opened func(*host.Game)) {
	const inUse = 21
	store, err := host.OpenDir(folder)
	if err != nil {
		a.sayError(err)
		return
	}
	h, err := host.Open(store, base, a.tables())
	if err != nil {
		a.sayHost(err)
		return
	}
	h.Random, h.Backups = a.files.random, a.Settings.Backups
	password, err := h.Password()
	used, err2 := h.InUse()
	if err := firstError(err, err2); err != nil {
		a.sayHost(err)
		return
	}
	start := func() { a.askPassword(password, true, func(string) { opened(h) }, nil) }
	if used {
		widget.Message(a.Stack, "Stars!", a.fileText(inUse, base+".hst"), []string{"Yes", "No"}, func(n int) {
			if n == 0 {
				start()
			}
		})
		return
	}
	start()
}

func firstError(all ...error) error {
	for _, err := range all {
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *hostMode) show() {
	a := m.a
	d := a.dialog("115")
	m.dialog = d
	name, err := m.game.Name()
	if err != nil {
		a.sayHost(err)
	}
	set := func(id int, text string) { widget.Find[*widget.Label](d, id).Text = text }
	set(idHostName, name)
	set(idHostFile, m.game.Base())
	button(d, idHostGenerate).OnClick = m.generateNow
	button(d, idHostAuto).OnClick = m.autoGenerate
	button(d, idHostPassword).OnClick = func() {
		password, err := m.game.Password()
		if err != nil {
			a.sayHost(err)
			return
		}
		a.askPassword(password, true, func(string) {
			a.newPassword(true, func(text string) {
				const notWritten = 19
				if err := m.game.SetPassword(text); err != nil {
					a.sayFile(notWritten, m.game.Base()+".hst")
					return
				}
				a.files.passwords.hash, a.files.passwords.text = engine.PasswordHash(client.Bytes(text)), text
			})
		}, nil)
	}
	d.Cancel.OnClick = func() {
		a.Stack.Close(d)
		if !m.readOnly {
			if err := m.game.MarkInUse(false); err != nil {
				a.sayHost(err)
			}
		}
		a.files.random = m.game.Random
		a.leaving = a.line.forHost
	}
	if err := m.look(); err != nil {
		a.sayHost(err)
		return
	}
	m.addPlayers()
	button(d, idHostGenerate).Disabled, button(d, idHostPassword).Disabled = m.readOnly, m.readOnly
	d.Add(&clock{next: time.Now().Add(lookEvery), every: lookEvery, run: m.lookAndSay})
	since := &clock{every: time.Second, run: func() { set(idHostSince, a.sinceText(time.Since(m.changed))) }}
	since.run()
	d.Add(since)
	a.showAt(d, hostPlace)
}

func (m *hostMode) lookAndSay() {
	if err := m.look(); err != nil {
		m.a.sayHost(err)
	}
}

// look finds out who has turned in.
func (m *hostMode) look() error {
	all, err := m.game.Status()
	turn, err2 := m.game.Turn()
	if err := firstError(err, err2); err != nil {
		return err
	}
	changed := len(all) != len(m.all)
	for n := range all {
		changed = changed || all[n].State != m.all[n].State
	}
	if changed {
		m.changed = time.Now()
	}
	m.all = all
	const nextYear = 2401
	widget.Find[*widget.Label](m.dialog, idHostYear).Text = strconv.Itoa(turn + nextYear)
	button(m.dialog, idHostAuto).Disabled = m.readOnly || people(all) == 0
	return nil
}

// addPlayers paints the list; the diamonds are buttons.
func (m *hostMode) addPlayers() {
	const (
		numberText = 736
		left, top  = 6, 48
		step, mark = 17, 14
		numberEnd  = left + mark + 34
	)
	body := m.dialog.Body()
	right := button(m.dialog, idHostGenerate).Rect.Min.X - 4
	for n := range m.all {
		y := body.Min.Y + top + n*step
		b := newPlayerMark(func() []widget.MenuItem { return m.playerMenu(n) }, m.a.Stack)
		b.Rect = image.Rect(body.Min.X+left, y, body.Min.X+left+mark, y+mark)
		words := &area{draw: func(c *widget.Canvas, r image.Rectangle) {
			number := r
			number.Max.X = r.Min.X + numberEnd - left - mark
			c.TextIn(number, m.a.Text(numberText, n+1), widget.Style{Bold: true, Align: 2})
			r.Min.X = number.Max.X + 6
			col := darkGreen
			if m.all[n].State > 0 {
				col = darkRed
			}
			c.TextIn(r, m.stateText(n), widget.Style{Bold: true, Color: col})
		}}
		words.Rect = image.Rect(b.Rect.Max.X, y, right, y+mark)
		b.Disabled = m.readOnly
		m.dialog.Add(b, words)
	}
	m.dialog.Add(overMarks(m.dialog))
}

// stateText is the state of a player, with the name.
func (m *hostMode) stateText(n int) string {
	const (
		states   = 700 // and dead before it
		playerIs = 748
	)
	p := &m.all[n]
	if m.a.Settings.NoHostNames {
		return " " + m.a.Text(states+int(p.State))
	}
	name := client.RaceName(&p.Race, client.NameForm{Start: true, Plural: true, Article: true})
	if p.Race.Name[0] == 0 {
		name = p.Name // with its number
	}
	return m.a.Text(playerIs, name, m.a.Text(states+int(p.State)))
}

// playerMenu lets the host say who plays for a player: a person can go on holiday and come back.
func (m *hostMode) playerMenu(n int) []widget.MenuItem {
	const texts = 521
	now := m.all[n].PlayedBy()
	var items []widget.MenuItem
	for by := host.Human; by <= host.Inactive; by++ {
		items = append(items, widget.MenuItem{Text: m.a.Text(texts + int(by)), Checked: by == now,
			Disabled: (by == host.Computer) != (now == host.Computer), Action: func() {
				if by == now {
					return
				}
				if err := m.game.SetInactive(n, by == host.Inactive); err != nil {
					m.a.sayHost(err)
					return
				}
				m.lookAndSay()
			}})
	}
	return items
}

// generateNow makes the next turn; Shift makes 10, Ctrl 100 and both together 1000.
func (m *hostMode) generateNow() {
	const notAllAreIn, manyTurns = 612, 1312
	a, count := m.a, 1
	switch mouse := a.mouse; {
	case mouse.Shift && mouse.Ctrl:
		count = 1000
	case mouse.Shift:
		count = 10
	case mouse.Ctrl:
		count = 100
	}
	if count > 1 {
		widget.Message(a.Stack, "Stars!", a.Text(manyTurns, count), []string{"Yes", "No"}, func(n int) {
			if n == 0 {
				m.make(count)
			}
		})
		return
	}
	if err := m.look(); err != nil {
		a.sayHost(err)
		return
	}
	if m.missing() > 0 {
		a.Ask(notAllAreIn, func() { m.make(1) })
		return
	}
	m.make(1)
}

func (m *hostMode) missing() int { return missing(m.all) }

func missing(all []host.PlayerStatus) (count int) {
	for _, p := range all {
		if p.Missing() {
			count++
		}
	}
	return count
}

// make makes turns and shows the window again.
func (m *hostMode) make(count int) {
	m.a.Stack.Close(m.dialog)
	m.turns(count, m.show)
}

func (m *hostMode) turns(count int, then func()) {
	m.a.makeTurns(m.game, count, func(err error) {
		err = firstError(err, m.game.MarkInUse(true)) // the turn has written the host file anew
		then()
		if err != nil {
			m.a.sayHost(err)
		}
	})
}

// autoGenerate waits until everybody has turned in and makes the turn, again and again until the host stops it.
func (m *hostMode) autoGenerate() {
	const title, titleEnd, onlyComputers = 778, 779, 696
	a := m.a
	a.Stack.Close(m.dialog)
	d := widget.NewDialog("Stars!", image.Pt(280, 86))
	in := d.Body().Inset(12)
	words := &widget.Label{Style: widget.Style{Align: 1}}
	words.Rect = image.Rect(in.Min.X, in.Min.Y+4, in.Max.X, in.Min.Y+22)
	middle := (in.Min.X + in.Max.X) / 2
	back := func() {
		a.Stack.Close(d)
		m.show()
	}
	d.Cancel = widget.NewButton(image.Rect(middle-50, in.Max.Y-23, middle+50, in.Max.Y), "Host Mode...", back)
	d.Default = d.Cancel
	d.Add(words, d.Cancel, &clock{every: lookEvery, run: func() {
		if a.Stack.Top() != widget.Widget(d) {
			return
		}
		if err := m.look(); err != nil {
			a.Stack.Close(d)
			a.sayHost(err)
			return
		}
		if people(m.all) == 0 {
			back()
			a.Say(onlyComputers)
			return
		}
		out := m.missing()
		words.Text = a.Text(title, out)
		if out != 1 {
			words.Text += "s"
		}
		words.Text += a.Text(titleEnd)
		if out == 0 {
			a.Stack.Close(d)
			if !a.line.generate {
				m.turns(1, m.autoGenerate)
				return
			}
			m.turns(1, func() { // the command line has asked for no more than this
				if err := m.game.MarkInUse(false); err != nil {
					a.sayHost(err)
				}
				a.leaving = true
			})
		}
	}})
	d.Show(a.Stack)
}

// sinceText is a time as the host's window writes it.
func (a *App) sinceText(d time.Duration) string {
	const seconds, minutes, hours, days = 740, 741, 742, 743
	s := int(d / time.Second)
	switch {
	case s < 60:
		return a.Text(seconds, s)
	case s < 60*60:
		return a.Text(minutes, s/60, s%60)
	case s < 24*60*60:
		return a.Text(hours, s/3600, s/60%60, s%60)
	}
	return a.Text(days, s/86400, s/3600%24, s/60%60, s%60)
}
