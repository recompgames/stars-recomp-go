package host

import (
	"errors"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/newgame"
)

func TestGameWithoutPlayers(t *testing.T) {
	m := &memStore{files: map[string][]byte{}}
	if g, err := CreateFrom(m, newgame.Settings{FileName: "GAME.xy"}, nil, testTables(t), engine.Random{A: 1, B: 2}, testTime); err == nil || g != nil || len(m.files) != 0 {
		t.Errorf("a game without players: %v, %d files", err, len(m.files))
	}
}

// TestRefusedChange: when the host file cannot be read or the new one not be made, the old one stays.
func TestRefusedChange(t *testing.T) {
	m := golden(t, "empty", "year_0")
	g := open(t, m, testTables(t))
	before := m.copy()
	if err := g.change(extHost, func(_ *files.Header, blocks []files.Block) { blocks[0].Type = 64 }); err == nil || !sameFiles(before, m) {
		t.Errorf("a block of a type that does not exist: %v", err)
	}
	m.unread = ".HST"
	var e *Error
	if err := g.MarkInUse(true); !errors.As(err, &e) || !errors.Is(err, errDisk) || e.Message != msgCannotOpen || !sameFiles(before, m) {
		t.Errorf("the host file cannot be read: %v", err)
	}
	m.unread, m.noList = "", true
	if _, err := g.UniverseFile(); !errors.Is(err, errDisk) {
		t.Errorf("the folder cannot be read: %v", err)
	}
}
