package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/files"
)

func give(t *testing.T, a *App, percent uint8) {
	t.Helper()
	if err := a.Game.Do(files.ResearchOrder{Percent: percent}); err != nil {
		t.Fatal(err)
	}
}

func keep(t *testing.T, a *App) {
	t.Helper()
	if err := a.KeepDraft(); err != nil {
		t.Fatal(err)
	}
}

// again starts the program after the system has ended the other one.
func again(t *testing.T, a *App) *App {
	t.Helper()
	next := NewApp(a.Dir, nil)
	next.Input = &events{}
	next.Stack.Resize(image.Pt(1000, 720))
	update(t, next)
	return next
}

func there(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDraftSurvivesTheEnd(t *testing.T) {
	a, _ := newProgram(t)
	keep(t, a) // without a game
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	draft, orders := filepath.Join(folder, "Tiny.m1.draft"), filepath.Join(folder, "Tiny.x1")
	keep(t, a)
	if there(draft) {
		t.Fatal("a draft without a change")
	}
	if b := again(t, a); b.Game != nil {
		t.Fatal("a game without a draft is opened at the start")
	}

	give(t, a, 37)
	log := len(a.Game.Log())
	keep(t, a)
	if !a.Game.Changed || len(a.Game.Log()) != log || there(orders) {
		t.Error("the open turn or the orders file is another one after KeepDraft")
	}
	b := again(t, a)
	if b.Game == nil || !b.Game.Changed || len(b.Game.Log()) < log || b.Game.Me().ResearchPercent != 37 || there(orders) {
		t.Fatalf("the order is lost: %q", written(b))
	}
	onlyWindow(t, b)

	// not saving is still possible
	b.Command(CmdClose)
	button(top(t, b), 1067).OnClick()
	if there(draft) || there(orders) {
		t.Error("something stays of what is not to be saved")
	}
	b.Command(CmdOpenRecent)
	if b.Game.Changed || b.Game.Me().ResearchPercent == 37 {
		t.Error("the order is still there")
	}

	give(t, b, 38)
	keep(t, b)
	b.Command(CmdSave)
	if there(draft) || !there(orders) {
		t.Error("the draft stays beside the saved orders")
	}

	give(t, b, 39)
	keep(t, b)
	b.Command(CmdGenerate)
	until(t, b, "the turn", idle(b))
	if there(draft) || year(b) != 2401 || b.Game.Me().ResearchPercent != 39 {
		t.Error("the draft goes into the next year")
	}
}

func TestDraftThatDoesNotFit(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	draft := filepath.Join(folder, "Tiny.m1.draft")
	give(t, a, 37)
	keep(t, a)
	old, err := os.ReadFile(draft)
	if err != nil {
		t.Fatal(err)
	}
	a.Command(CmdGenerate)
	until(t, a, "the turn", idle(a))
	for name, data := range map[string][]byte{"last year": old, "nonsense": []byte("nonsense"), "cut": old[:len(old)-3]} {
		if err := os.WriteFile(draft, data, 0o600); err != nil {
			t.Fatal(err)
		}
		b := again(t, a)
		if b.Game == nil || b.Game.Changed || there(draft) {
			t.Errorf("%s: %q", name, written(b))
		}
	}
	// the right year, but damaged inside
	give(t, a, 40)
	keep(t, a)
	data, _ := os.ReadFile(draft)
	if err := os.WriteFile(draft, data[:len(data)-3], 0o600); err != nil {
		t.Fatal(err)
	}
	if b := again(t, a); b.Game == nil || b.Game.Changed || there(draft) {
		t.Errorf("damaged: %q", written(b))
	}
}

func TestDraftLeavesSubmittedOrders(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	turn, orders := filepath.Join(folder, "Three.m1"), filepath.Join(folder, "Three.x1")
	a.openPath(turn)
	if err := a.saveTurn(true); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(orders)
	if err != nil {
		t.Fatal(err)
	}
	give(t, a, 37)
	keep(t, a)
	if after, _ := os.ReadFile(orders); !bytes.Equal(before, after) {
		t.Error("the submitted orders are changed")
	}
	// orders from another device take the place of the draft
	a.Settings.Extra = map[string]string{folderSetting: folder}
	a.storeGameFile("Three.x1", before)
	if there(turn + draftExt) {
		t.Error("the draft hides the orders that were imported")
	}
}

func TestKeepDraftFails(t *testing.T) {
	a, _ := newProgram(t)
	folder := filepath.Join(t.TempDir(), "games")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	newTinyGame(t, a, folder)
	give(t, a, 37)
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if a.KeepDraft() == nil || !a.Game.Changed {
		t.Error("the player does not hear that the orders cannot be kept")
	}
}

// The activity calls from its own thread while the game runs.
func TestKeepDraftWhileRunning(t *testing.T) {
	a, _ := newProgram(t)
	newTinyGame(t, a, t.TempDir())
	done := make(chan error)
	go func() {
		var err error
		for range 20 {
			if err == nil {
				err = a.KeepDraft()
			}
			time.Sleep(time.Millisecond)
		}
		done <- err
	}()
	for n := uint8(1); ; n++ {
		a.Do(func() { give(t, a, n%100) })
		update(t, a)
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
			return
		default:
		}
	}
}
