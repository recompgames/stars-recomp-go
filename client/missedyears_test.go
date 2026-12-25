package client

import (
	"testing"
	"time"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/newgame"
)

// missYears makes a game of two people in which the second one misses years. It gives his files and the tag of the
// first year in his turn file.
func missYears(t *testing.T, tables *files.Tables, missed int, seed uint32) (*host.Game, Files, uint8) {
	t.Helper()
	var random engine.Random
	random.SeedFromTime(seed, tables.Data.Rules.RandomSeedValues)
	s, _ := newgame.SimpleSettings(0, 0, tables.Data, &random)
	s.Name, s.FileName = "Two", "Two"
	races, err := newgame.MakePlayers([]newgame.Choice{{Plays: newgame.PlaysStandardRace}, {Plays: newgame.PlaysStandardRace, Number: 1}}, nil, tables.Data, &random)
	if err != nil {
		t.Fatal(err)
	}
	store, err := host.OpenDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.UnixMilli(int64(seed))
	g, err := host.CreateFrom(store, s, races, tables, random, now)
	if err != nil {
		t.Fatal(err)
	}
	for range missed {
		if err := g.Generate(now); err != nil {
			t.Fatal(err)
		}
	}
	read := func(ext string) []byte {
		data, err := store.Read("Two." + ext)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	f := Files{Universe: read("xy"), Turn: read("m2")}
	h, _, _ := files.CheckFile(f.Turn, tables.Seeds, files.Want{Kind: files.KindTurn, Player: 1})
	return g, f, h.Tag()
}

// The tag of a year is drawn: of eight seeds some have other ones for the first and the last year.
const missedSeeds = 8

func TestLocalOrdersAfterMissedYears(t *testing.T) {
	tables := gameTables(t)
	for _, missed := range []int{0, 1, 3} {
		for seed := range uint32(missedSeeds) {
			g, f, _ := missYears(t, tables, missed, 1000+seed)
			c, message, err := Open(f, tables)
			if err != nil || message != files.NoMessage || int(c.Game.Header.Turn) != missed {
				t.Fatalf("%d missed: message %d, %v", missed, message, err)
			}
			if err := c.Do(files.PasswordOrder{Hash: 4711}); err != nil {
				t.Fatal(err)
			}
			if err := g.SubmitOrders(1, c.Save(ownZip(c), true, 5)); err != nil {
				t.Errorf("%d missed, seed %d: the host refuses the orders: %v", missed, seed, err)
				continue
			}
			if err := g.Generate(time.UnixMilli(5)); err != nil {
				t.Fatal(err)
			}
			if all, err := g.Status(); err != nil || all[1].Password != 4711 {
				t.Errorf("%d missed, seed %d: the order is not carried out: %v", missed, seed, err)
			}
		}
	}
}

func TestOldTagStillOpens(t *testing.T) {
	const flagsAt = 17 // the high byte of the flags; the header is not ciphered
	tables, differ := gameTables(t), 0
	for seed := range uint32(missedSeeds) {
		_, f, first := missYears(t, tables, 3, 1000+seed)
		c, _, err := Open(f, tables)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.Do(files.PasswordOrder{Hash: 4711}); err != nil {
			t.Fatal(err)
		}
		last := c.tag()
		if first == last {
			continue
		}
		differ++
		f.Orders = c.Save(ownZip(c), true, 5)
		if f.Orders[flagsAt]>>5 != last {
			t.Fatalf("the tag in the file is %d, not %d", f.Orders[flagsAt]>>5, last)
		}
		put := func(tag uint8) { f.Orders[flagsAt] = f.Orders[flagsAt]&31 | tag<<5 }
		put(first)
		again, message, err := Open(f, tables)
		if err != nil || message != files.NoMessage || len(again.Log()) != len(c.Log()) {
			t.Fatalf("seed %d: message %d, %v", seed, message, err)
		}
		if tag := again.Save(ownZip(again), true, 5)[flagsAt] >> 5; tag != last {
			t.Errorf("seed %d: saved again with the tag %d, not %d", seed, tag, last)
		}
		other := uint8(0)
		for other == first || other == last {
			other++
		}
		put(other)
		if c, message, _ := Open(f, tables); message != files.MsgOtherGame || len(c.Log()) != 0 {
			t.Errorf("seed %d: orders with another tag are taken: message %d", seed, message)
		}
	}
	if differ == 0 {
		t.Error("no seed gives two tags")
	}
}
