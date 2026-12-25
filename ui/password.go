package ui

import (
	"time"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// Controls of the two password dialogs.
const (
	idPasswordText   = 268
	idPasswordAgain  = 269
	idPasswordPrompt = 2018
)

// passwords is what the program remembers about them while it runs.
type passwords struct {
	hash  uint32 // of the last right one
	text  string
	wrong int
	asks  bool // each time anew: a right one is not kept
}

// askPassword asks for the password with this hash (PASSWORDDLG). Without a password, or when known is set and it was
// given before, it goes on at once. A wrong one costs a second, and more after many.
func (a *App) askPassword(hash uint32, known bool, right func(text string), cancelled func()) {
	const (
		prompt    = 846
		incorrect = 230
		longest   = 15
	)
	p := &a.files.passwords
	switch {
	case hash == 0:
		right("")
		return
	case known && hash == p.hash:
		right(p.text)
		return
	}
	d := a.dialog("140")
	widget.Find[*widget.Label](d, idPasswordPrompt).Text = a.Text(prompt)
	text := field(d, idPasswordText)
	text.Limit = longest
	end := d.Cancel.OnClick
	d.Cancel.OnClick = func() {
		end()
		if cancelled != nil {
			cancelled()
		}
	}
	wait := &clock{next: time.Now(), run: func() { d.Default.Disabled = false }}
	d.Default.OnClick = func() {
		if engine.PasswordHash(client.Bytes(text.Text())) != hash {
			p.wrong++
			pause := time.Second
			switch {
			case p.wrong >= 100:
				pause *= 10
			case p.wrong >= 10:
				pause *= 5
			}
			d.Default.Disabled, wait.next = true, time.Now().Add(pause)
			text.SetText("")
			a.Say(incorrect)
			return
		}
		given := text.Text()
		if !p.asks {
			p.hash, p.text = hash, given
		}
		end()
		right(given)
	}
	d.Add(wait)
	d.Show(a.Stack)
	a.Stack.SetFocus(text)
}

// newPassword asks for a new password twice (NEWPASSWORDDLG)..
func (a *App) newPassword(host bool, set func(text string)) {
	const (
		playerPrompt = 843
		hostPrompt   = 844
		hostTitle    = 845
		notTheSame   = 231
		longest      = 16
	)
	d := a.dialog("141")
	prompt := playerPrompt
	if host {
		prompt, d.Title = hostPrompt, a.Text(hostTitle)
	}
	widget.Find[*widget.Label](d, idPasswordPrompt).Text = a.Text(prompt)
	first, second := field(d, idPasswordText), field(d, idPasswordAgain)
	first.Limit, second.Limit = longest, longest
	d.Default.OnClick = func() {
		if first.Text() != second.Text() {
			a.Say(notTheSame)
			a.Stack.SetFocus(first)
			return
		}
		a.Stack.Close(d)
		set(first.Text())
	}
	d.Show(a.Stack)
	a.Stack.SetFocus(first)
}
