package ai

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func TestStatusFlags(t *testing.T) {
	p := engine.Player{StatusFlags: 0x8a}
	if !p.IsComputer() || p.AILevel() != 2 || p.AIKind() != 4 {
		t.Errorf("0x8A is computer %v, level %d, kind %d", p.IsComputer(), p.AILevel(), p.AIKind())
	}
	if record := p.AIKind()*4 + p.AILevel(); record != 18 {
		t.Errorf("race record %d, want 18", record)
	}
}

func TestShuffleDraws(t *testing.T) {
	for _, tutorial := range []bool{false, true} {
		c := world(0)
		c.Planets = make([]engine.Planet, 7)
		c.own, c.TutorialRuns = nil, tutorial
		want, order := c.Random, []int{0, 1, 2, 3, 4, 5, 6}
		for n := 0; n < 6 && !tutorial; n++ {
			other := n + int(want.Below(int16(7-n))) // the limits 7 to 2
			order[n], order[other] = order[other], order[n]
		}
		c.listOwnPlanets()
		if c.Random != want || len(c.own) != 7 {
			t.Fatalf("tutorial %v: other draws than the six from Below(7) to Below(2), or %d planets", tutorial, len(c.own))
		}
		for n, p := range c.own {
			if p != &c.Planets[order[n]] {
				t.Errorf("tutorial %v: planet %d of the list is not number %d", tutorial, n, order[n])
			}
		}
	}
}

func TestMinefieldCount(t *testing.T) {
	c := world(0)
	field := &engine.MapObject{IDKind: engine.KindMinefield << 13}
	field.SetMineCount(100)
	c.MapObjects = []*engine.MapObject{field}
	c.squareMinefields()
	if got := field.MineCount(); got != 400 {
		t.Errorf("100 mines count as %d, want 400", got)
	}
}

// goldenYear reads a year of a game that the original made, or skips the test.
func goldenYear(t *testing.T, game string, year int) (host *engine.Game, players []Files, tables *files.Tables) {
	t.Helper()
	decomp := os.Getenv("STARS_DECOMP")
	if decomp == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	tables = files.NewTables(gameData(t))
	folder := filepath.Join(decomp, "tests", "golden", game, fmt.Sprintf("year_%d", year))
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(folder, "GOLD."+name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	universe, _, err := files.ReadUniverse(read("XY"), tables)
	if err != nil {
		t.Fatal(err)
	}
	if host, _, err = files.ReadHost(read("HST"), universe, tables); err != nil {
		t.Fatal(err)
	}
	for n := range host.Header.PlayerCount {
		players = append(players, Files{Turn: read(fmt.Sprintf("M%d", n+1)), Orders: read(fmt.Sprintf("X%d", n+1))})
	}
	return host, players, tables
}

func TestExistingOrdersNotReplayed(t *testing.T) {
	host, players, tables := goldenYear(t, "ai_all", 0)
	made := players[2].Orders
	players[2].Orders = nil
	host.Random = engine.Random{A: 1, B: 1}
	want := host.Random
	before := append([]Files(nil), players...)
	var played []uint16
	play := func(c *commander) { played = append(played, c.me) }
	if err := new(Session).runComputerPlayers(host, tables, players, 0, play); err != nil {
		t.Fatal(err)
	}
	if len(played) != 1 || played[0] != 2 {
		t.Fatalf("the players %v played, want only 2", played)
	}
	want.Below(2000)
	want.Below(2000)
	if host.Random != want { // one planet needs no shuffle
		t.Error("a player without a move takes other draws than the two salts")
	}
	for n := range players {
		if n != 2 && !bytes.Equal(players[n].Orders, before[n].Orders) {
			t.Errorf("the orders of player %d changed", n)
		}
	}
	// The header is that of the original but for the salt.
	_, header, err := files.ReadAll(players[2].Orders, tables.Seeds)
	if err != nil {
		t.Fatal(err)
	}
	_, original, err := files.ReadAll(made, tables.Seeds)
	if err != nil {
		t.Fatal(err)
	}
	if header.PlayerSalt = original.PlayerSalt; header != original {
		t.Errorf("header %+v, want %+v", header, original)
	}
	if _, history, err := files.ReadAll(players[2].History, tables.Seeds); err != nil || history.Kind() != files.KindHistory || history.Player() != 2 {
		t.Errorf("history file: %+v, %v", history, err)
	}
}

func TestUnreadableTurnIsPassedOver(t *testing.T) {
	host, players, tables := goldenYear(t, "ai_all", 0)
	for n := range players {
		players[n].Orders = nil
	}
	players[1].Turn = []byte("no turn file")
	played := 0
	err := new(Session).runComputerPlayers(host, tables, players, 0, func(*commander) { played++ })
	if err == nil || played != len(players)-1 || players[1].Orders != nil {
		t.Errorf("error %v, %d players played, orders of player 1: %d bytes", err, played, len(players[1].Orders))
	}
}

func TestPlayTurn(t *testing.T) {
	// What a player notes comes back the next year; a player that is out keeps its memory and gives no orders.
	c := world(4)
	memory := []byte{6, 0, 1, 2, 3, 4}
	orders, kept := new(Session).playTurn(c.Game, c.Data, 0, memory, func(c *commander) {
		if !bytes.Equal(c.memory[:6], memory) || len(c.memory) != memorySize {
			t.Error("kind 4 does not get its memory")
		}
		c.memory[5] = 9
		c.scrap(c.addFleet(0, 0, 0, 1))
	})
	if len(orders) != 1 || !bytes.Equal(kept, []byte{6, 0, 1, 2, 3, 9}) {
		t.Errorf("%d orders, memory %v", len(orders), kept)
	}
	c.player().TurnFlags = engine.PlayerTurnOut
	if orders, kept = new(Session).PlayTurn(c.Game, c.Data, 0, memory); orders != nil || !bytes.Equal(kept, memory) {
		t.Errorf("a player that is out: %d orders, memory %v", len(orders), kept)
	}
	if _, kept = new(Session).PlayTurn(world(6).Game, c.Data, 0, nil); kept != nil {
		t.Errorf("kind 6 keeps %v", kept)
	}
}
