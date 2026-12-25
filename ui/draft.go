package ui

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/files"
)

// Android may end an app that is not seen without a word. The orders of the open turn are kept in a draft beside its
// file until then, and not in the orders file: the player may still refuse to save them, and in a network game the
// orders file may be the one that was submitted.

const draftExt = ".draft"

// draft is the file for the orders of a player that were not saved.
func (f *gameFiles) draft(player int) string { return f.path(numbered("m", player)) + draftExt }

func (f *gameFiles) dropDraft(player int) { _ = os.Remove(f.draft(player)) } // mostly there is none

// KeepDraft writes the draft when there is something to save. The game goes on as before. It may be called from any
// goroutine but the one of Update.
func (a *App) KeepDraft() error {
	a.running.Lock()
	defer a.running.Unlock()
	if a.Game == nil || !a.Game.Changed || a.files.base == "" {
		return nil
	}
	c := *a.Game // Save changes the client
	c.Notify = nil
	path := a.files.draft(int(c.Player))
	if err := writeFile(filepath.Dir(path), filepath.Base(path), c.Save(a.zipPreset(), false, salt())); err != nil {
		return fmt.Errorf("the orders cannot be kept: %w", err)
	}
	return nil
}

// withDraft answers the client with the orders of the draft, or nil when there is none for this turn.
func (a *App) withDraft(f client.Files, next *gameFiles, c *client.Client) *client.Client {
	player := int(c.Player)
	data, err := readFile(next.draft(player))
	if err != nil {
		return nil
	}
	h, _, ok := files.CheckFile(data, a.tables().Seeds, files.Want{Kind: files.KindOrders, Player: player, GameID: c.Game.Header.GameID})
	if ok && h.Turn == c.Game.Header.Turn {
		f.Orders = data
		if kept, message, err := client.Open(f, a.tables()); err == nil && message == files.NoMessage {
			kept.Changed = true
			return kept
		}
	}
	next.dropDraft(player)
	return nil
}

// openDraft goes on with the game that was played last when the system ended the program in the middle of it.
func (a *App) openDraft() {
	if len(a.Settings.RecentFiles) == 0 {
		return
	}
	path := a.Settings.RecentFiles[0]
	if _, err := os.Stat(path + draftExt); err == nil {
		a.Do(func() { a.openPath(path) })
	}
}
