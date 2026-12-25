package ui

import (
	"image"
	"time"

	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// about shows the version of the original that this program follows, and its credits, which roll upwards.
func (a *App) about() {
	const (
		versionLabel, creditsLabel, orderInfo = 1025, 1055, 118
		version, credits, lines               = 551, 624, 69
		first, last, shown, step              = -11, 70, 10, 2
		interval                              = 50 * time.Millisecond
	)
	d := a.dialog("90")
	widget.Find[*widget.Label](d, versionLabel).Text = a.Text(version, 2, 60, 'i')
	order := button(d, orderInfo)
	order.Hidden = true // the original can no longer be ordered
	own := &widget.Label{Text: "This program: version " + stars.Version()}
	own.Rect = image.Rect(d.Body().Min.X+widget.LineHeight/2, order.Rect.Min.Y+5, d.Default.Rect.Min.X, order.Rect.Max.Y)
	d.Add(own)
	top, offset := first, 0
	page := &area{draw: func(c *widget.Canvas, r image.Rectangle) {
		for n := range shown {
			if text := top + n; text >= 0 && text < lines {
				y := r.Min.Y - offset + n*line
				c.TextIn(image.Rect(r.Min.X, y, r.Max.X, y+line), a.Text(credits+text), widget.Style{Bold: true, Align: 1})
			}
		}
	}}
	page.Rect = widget.Find[*widget.Label](d, creditsLabel).Rect
	d.Add(page, &clock{every: interval, run: func() {
		if offset += step; offset >= line {
			offset = 0
			if top++; top > last {
				top = first
			}
		}
	}})
	d.Default.OnClick = func() { a.Stack.Close(d) }
	d.Cancel = d.Default
	d.Show(a.Stack)
}
