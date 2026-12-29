package ui

import (
	"context"
	"path/filepath"
	"sync/atomic"

	"github.com/recompgames/stars-recomp-go/netplay"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

const bareOffer = `Internet play needs the program Bare, which is not part of this game. It is free software of its own project (github.com/holepunchto/bare), and parts of it are under the LGPL.

Download it now from registry.npmjs.org, about 25 MB? This is needed once. Without it you can play in the local network.`

// bareDir is where a downloaded program bare is kept. Another version gets another folder.
func (a *App) bareDir() string { return filepath.Join(a.Dir, "bare", a.bare.Version) }

// lacksBare says whether play over the internet needs a download first, and there is one for this system.
func (a *App) lacksBare() bool {
	return a.NewPear == nil && a.bare.URL != "" && netplay.LacksBare(a.pearDir(), a.bareDir())
}

// offerBare asks whether to download the program bare. It calls then when it is there, and otherwise not.
func (a *App) offerBare(then, otherwise func()) {
	widget.Message(a.Stack, "Stars!", bareOffer, []string{"Yes", "No"}, func(answer int) {
		if answer != 0 {
			otherwise()
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		a.work("Downloading Bare...", func(*atomic.Bool) error {
			return a.bare.Install(ctx, a.bareDir())
		}, func(err error) {
			stopped := ctx.Err() != nil
			cancel()
			if err == nil {
				then()
				return
			}
			otherwise()
			if !stopped {
				a.sayError(err)
			}
		}).OnEscape = cancel
	})
}
