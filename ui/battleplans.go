package ui

import (
	"image"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const plansPlace = "plans_place"

// openBattlePlans is the dialog of the battle plans (BATTLEPLANDLG in src/ui/player_dialogs.c).
func (a *App) openBattlePlans() {
	const (
		rename, copyPlan, dump, plans, primary, secondary, tactic, who, remove = 1051, 1052, 1053, 1054, 1055, 1056, 1057, 1058, 2071
		firstTarget, targets, firstTactic, tactics, nobody, everyone, inUse    = 396, 8, 404, 6, 120, 123, 842
	)
	d := a.dialog("2013")
	p := a.Game.OpenPlans()
	texts := func(first, count int) (all []string) {
		for n := range count {
			all = append(all, a.Text(first+n))
		}
		return all
	}
	list := func(id int, rows []string, change func(int)) *widget.DropDown {
		w := widget.Find[*widget.DropDown](d, id)
		w.Rows, w.OnChange = rows, change
		return w
	}
	first := list(primary, texts(firstTarget, targets), p.SetPrimary)
	second := list(secondary, texts(firstTarget, targets), p.SetSecondary)
	how := list(tactic, texts(firstTactic, tactics), p.SetTactic)
	whom := list(who, []string{a.Text(everyone)}, p.SetWho)
	if whom.Disabled = a.forOnePerson(); !whom.Disabled {
		whom.Rows = texts(nobody, everyone-nobody+1)
		for _, player := range a.Game.OtherPlayers() {
			whom.Rows = append(whom.Rows, a.Game.PlayerName(player, client.NameForm{Plural: true}))
		}
	}
	throw := check(d, dump)
	throw.OnChange = p.SetDump
	names := list(plans, nil, nil)
	again, makeCopy, drop := button(d, rename), button(d, copyPlan), button(d, remove)
	show := func() {
		names.Rows, names.Index = p.Names(), p.Shown
		first.Index, second.Index, how.Index = int(p.Targets&15), int(p.Targets>>4), int(p.Flags&15)
		if !whom.Disabled {
			whom.Index = p.Who()
		}
		throw.Checked = p.Dumps()
		again.Disabled, drop.Disabled, makeCopy.Disabled = p.Shown == 0, p.Shown == 0, !p.CanCopy()
	}
	show()
	names.OnChange = func(n int) {
		p.Show(n)
		show()
	}
	again.OnClick = func() { a.renamePlan(d.Rect.Min, p, show) }
	makeCopy.OnClick = func() {
		p.Copy()
		show()
		a.renamePlan(d.Rect.Min, p, show)
	}
	drop.OnClick = func() {
		take := func() {
			if err := p.Delete(); err != nil {
				a.sayError(err)
			}
			show()
		}
		if !p.InUse() {
			take()
			return
		}
		widget.Message(a.Stack, "Stars!", a.Text(inUse), []string{"OK", "Cancel"}, func(n int) {
			if n == 0 {
				take()
			}
		})
	}
	d.Default.OnClick = func() {
		p.Keep()
		a.keepPlace(plansPlace, d.Rect)
		a.Stack.Close(d)
		a.Refresh()
		a.tutorialStep()
	}
	d.Cancel = d.Default
	a.showAt(d, plansPlace)
	a.tutorialStep()
}

// renamePlan asks for the name of the plan that is shown.
func (a *App) renamePlan(plans image.Point, p *client.Plans, done func()) {
	const nameBox, longest, aside = 268, 31, 70
	d := a.dialog("2019")
	name := field(d, nameBox)
	name.Limit = longest
	name.SetText(client.Text(p.Name[:]))
	d.Default.OnClick = func() {
		p.Rename(name.Text())
		a.Stack.Close(d)
		done()
	}
	d.Show(a.Stack)
	widget.Move(d, plans.Add(image.Pt(aside, aside)).Sub(d.Rect.Min))
	a.Stack.SetFocus(name)
}
