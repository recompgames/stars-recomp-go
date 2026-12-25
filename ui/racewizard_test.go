package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// wizardAt opens the race wizard at a page.
func wizardAt(t *testing.T, page int) (*App, *raceWizard) {
	t.Helper()
	a, _ := newProgram(t)
	r := a.runRaceWizard(client.NewRaceWizard(newgame.StandardRace(0, a.Assets.Data), a.Assets.Data), false, "", nil)
	r.turnTo(page)
	return a, r
}

func TestGrowthWithShift(t *testing.T) {
	a, r := wizardAt(t, pageEnvironment)
	var up, down *arrowButton
	for _, b := range ofType[*arrowButton](t, a) {
		switch {
		case b.horizontal:
		case b.direction < 0:
			up = b
		default:
			down = b
		}
	}
	for _, c := range []struct {
		b     *arrowButton
		shift bool
		want  int8
	}{{up, false, 16}, {up, true, 20}, {down, true, 5}, {down, false, 14}} {
		r.Race.GrowthRate = 15
		a.mouse.Shift = c.shift
		c.b.OnClick()
		if int8(r.Race.GrowthRate) != c.want {
			t.Errorf("Shift %v, direction %d: %d%% and not %d%%", c.shift, c.b.direction, r.Race.GrowthRate, c.want)
		}
	}
}

func TestWizardPlaces(t *testing.T) {
	a, r := wizardAt(t, pageEnvironment)
	body := r.page.Body()
	axis := 0
	var last image.Rectangle
	for _, b := range ofType[*arrowButton](t, a) {
		if !b.horizontal {
			last = last.Union(b.Rect)
			continue
		}
		want := image.Pt(b.Rect.Min.X, body.Min.Y+39+axis/2*57)
		if b.Rect.Min != want || b.Rect.Size() != image.Pt(19, 19) || !b.shaft {
			t.Errorf("range button %d stands at %v and not at %v", axis, b.Rect, want)
		}
		axis++
	}
	if axis != 6 || last.Min.Y != body.Min.Y+207 || last.Size() != image.Pt(15, 18) {
		t.Errorf("%d range buttons, the buttons of the growth rate at %v", axis, last)
	}

	r.turnTo(pageProduction)
	var ys []int
	for _, b := range ofType[*arrowButton](t, a) {
		if b.direction < 0 {
			ys = append(ys, b.Rect.Min.Y+3-r.page.Body().Min.Y)
		}
	}
	if want := []int{45, 71, 90, 109, 160, 179, 198}; !slices.Equal(ys, want) {
		t.Errorf("the lines of page 5 stand at %v and not at %v", ys, want)
	}
	if y := check(r.page, 291).Rect.Min.Y - r.page.Body().Min.Y; y != 128 {
		t.Error("the check box of page 5 stands at", y)
	}

	for page, gap := range map[int]int{pagePrimary: 6, pageLesser: 12} {
		r.turnTo(page)
		bottom := 0
		for _, b := range ofType[*widget.GroupBox](t, a) {
			bottom = max(bottom, b.Rect.Max.Y)
		}
		if got := button(r.page, pageButtons[pageCancel]).Rect.Min.Y - bottom; got != gap {
			t.Errorf("page %d has %d pixels above the buttons and not %d", page, got, gap)
		}
	}
}

func TestArrowWithShaft(t *testing.T) {
	for direction, want := range map[int][8]int{-1: {1, 3, 5, 7, 3, 3, 3, 3}, 1: {3, 3, 3, 3, 7, 5, 3, 1}} {
		b := newArrow(image.Rect(0, 0, 19, 19), true, direction, nil)
		b.shaft = true
		var heights [8]int // of the columns from the sixth pixel on
		b.arrow(&widget.Canvas{Image: ebiten.NewImage(20, 20), Scale: 1, OnFill: func(r image.Rectangle, _ color.Color) {
			if r.Min.Y+r.Max.Y != 21 {
				t.Errorf("%v is not in the middle", r)
			}
			for x := r.Min.X; x < r.Max.X; x++ {
				heights[x-6] = r.Dy()
			}
		}}, b.Rect, widget.Black)
		if heights != want {
			t.Errorf("direction %d: %v and not %v", direction, heights, want)
		}
	}
}
