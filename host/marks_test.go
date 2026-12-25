package host

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
)

func TestSetInactive(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_0")
	g := open(t, m, tables)
	before := m.copy()
	password := func() uint32 {
		all, err := g.Status()
		if err != nil {
			t.Fatal(err)
		}
		return all[1].Password
	}
	played := func() (out []PlayedBy) {
		all, err := g.Status()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range all {
			out = append(out, p.PlayedBy())
		}
		return out
	}
	if got := played(); got[1] != Human {
		t.Fatal(got)
	}
	was := password()
	for range 2 { // the second time changes nothing
		if err := g.SetInactive(1, true); err != nil {
			t.Fatal(err)
		}
	}
	if got := played(); got[0] != Human || got[1] != Inactive || password() != ^was || states(t, g)[1] != TurnedIn {
		t.Errorf("played by %v, password %x was %x", got, password(), was)
	}
	turnFile, err := g.TurnFile(1)
	if err != nil {
		t.Fatal(err)
	}
	universe, _, _ := files.ReadUniverse(m.files["GOLD.XY"], tables)
	view, _, err := files.ReadTurn(turnFile, universe, nil, tables)
	if err != nil || !view.Players[1].IsComputer() || view.Players[1].Password != ^was || view.Players[0].IsComputer() {
		t.Errorf("the turn file says %+v, %v", view.Players, err)
	}
	if err := g.SetInactive(1, false); err != nil || played()[1] != Human || password() != was {
		t.Errorf("not back: %v", err)
	}
	// The kind stays in the record, as in the original; everything else is as before.
	if n := len(m.files["GOLD.HST"]); n != len(before.files["GOLD.HST"]) {
		t.Errorf("the host file has %d bytes", n)
	}
}

func TestSetInactiveErrors(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_0")
	g := open(t, m, tables)
	full := m.copy()
	change(t, m, tables, func(g *engine.Game, _ *files.FileExtras) { g.Players[1].StatusFlags |= 2 })
	if err := g.SetInactive(1, true); message(t, err) != files.MsgNotAGame {
		t.Error(err)
	}
	m.files = full.copy().files
	delete(m.files, "GOLD.M2")
	if err := g.SetInactive(1, true); err == nil {
		t.Error("no turn file")
	}
	m.files["GOLD.M2"] = []byte("damaged")
	if err := g.SetInactive(1, true); message(t, err) != files.MsgDamaged {
		t.Error(err)
	}
	delete(m.files, "GOLD.HST")
	if err := g.SetInactive(1, true); err == nil {
		t.Error("no host file")
	}
}

func TestMarkInUse(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_0")
	g := open(t, m, tables)
	was := bytes.Clone(m.files["GOLD.HST"])
	for _, on := range []bool{true, false} {
		if err := g.MarkInUse(on); err != nil {
			t.Fatal(err)
		}
		if got, err := g.InUse(); got != on || err != nil {
			t.Error(on, got, err)
		}
	}
	if !bytes.Equal(was, m.files["GOLD.HST"]) {
		t.Error("the host file is another one after the mark was taken away")
	}
	m.noList = true
	if err := g.MarkInUse(true); err == nil {
		t.Error("a folder that cannot be read")
	}
}

func TestSetPassword(t *testing.T) {
	tables := testTables(t)
	m := golden(t, "empty", "year_0")
	g := open(t, m, tables)
	was := slices.Clone(m.files["GOLD.HST"])
	for _, text := range []string{"secret", ""} {
		if err := g.SetPassword(text); err != nil {
			t.Fatal(err)
		}
		if got, err := g.Password(); got != engine.PasswordHash([]byte(text)) || err != nil {
			t.Error(text, got, err)
		}
	}
	if !bytes.Equal(was, m.files["GOLD.HST"]) {
		t.Error("the host file is another one after the password was taken away")
	}
	if err := g.Generate(testTime); err != nil {
		t.Fatal(err)
	}
	if name, err := g.Name(); name == "" || g.Base() != "GOLD" || err != nil {
		t.Error(name, g.Base(), err)
	}
	delete(m.files, "GOLD.HST")
	_, errName := g.Name()
	_, errPassword := g.Password()
	for _, err := range []error{errName, errPassword, g.SetPassword("x")} {
		var e *Error
		if !errors.As(err, &e) {
			t.Errorf("no host file: %v", err)
		}
	}
}
