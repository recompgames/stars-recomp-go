package ui

import (
	"image"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const relationsPlace = "relations_place"

// openRelations lets the player choose who is a friend, neutral or an enemy (RELATIONSDLG).
func (a *App) openRelations() {
	const players, firstRelation, title = 2003, 2004, 887
	d := a.dialog("2008")
	r := a.Game.OpenRelations()
	others := a.Game.OtherPlayers()
	list := widget.Find[*widget.List](d, players)
	for _, player := range others {
		list.Rows = append(list.Rows, a.Game.PlayerName(player, client.NameForm{}))
	}
	group := radios(d, firstRelation)
	list.OnSelect = func(n int) {
		for _, b := range group.Buttons { // they are not in the order of their numbers
			if b.ID-firstRelation == r.With(others[n]) {
				group.Index = b.Index()
			}
		}
	}
	group.OnChange = func(index int) { r.Set(others[list.Index], group.Buttons[index].ID-firstRelation) }
	frame := &widget.GroupBox{Text: a.Text(title)}
	frame.Rect = group.Buttons[0].Rect.Union(group.Buttons[len(group.Buttons)-1].Rect).Inset(-line)
	frame.Rect.Max = frame.Rect.Max.Sub(image.Pt(0, halfLine))
	behind(d, frame)
	d.Cancel.OnClick = func() {
		r.Keep()
		a.keepPlace(relationsPlace, d.Rect)
		a.Stack.Close(d)
		a.Refresh()
	}
	list.Select(0)
	a.showAt(d, relationsPlace)
}
