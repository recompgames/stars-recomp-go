package files

import "testing"

func checkOne(t *testing.T, name string, h Header, w Want, message int, ok bool) {
	t.Helper()
	if m, o := CheckHeader(h, w); m != message || o != ok {
		t.Errorf("%s: %d, %v, want %d, %v", name, m, o, message, ok)
	}
}

func TestHeaderWrongVersion(t *testing.T) {
	for _, c := range []struct {
		version uint16
		message int
	}{{2<<12 | 2624, 1220}, {2<<12 | 1567, 1220}, {2<<12 | 2656, 698}, {3 << 12, 698}, {1<<12 | 2000, 1220}, {2<<12 | 1568, NoMessage}, {2<<12 | 2623, NoMessage}, {Version, NoMessage}} {
		h := NewHeader(KindTurn, 1, 5, 0, 0, 0, 0)
		h.Version = c.version
		checkOne(t, "version", h, Want{Kind: KindTurn}, c.message, c.message == NoMessage)
	}
}

func TestHeaderOtherGame(t *testing.T) {
	h := NewHeader(KindTurn, 1, 5, 2, 0, 0, 0)
	checkOne(t, "other game", h, Want{Kind: KindTurn, Player: 2, GameID: 2, Turn: 5}, 29, false)
	checkOne(t, "other player", h, Want{Kind: KindTurn, Player: 1, GameID: 2, Turn: 5}, 3, false)
	checkOne(t, "no game yet", h, Want{Kind: KindTurn, Player: 2, Turn: 7}, NoMessage, true)
}

func TestHeaderOtherTurn(t *testing.T) {
	h := NewHeader(KindTurn, 1, 4, 2, 0, 0, 0)
	w := Want{Kind: KindTurn, Player: 2, GameID: 1, Turn: 5}
	checkOne(t, "other turn", h, w, 28, false)
	w.Kind = KindHistory
	checkOne(t, "history", h, w, NoMessage, true)
	w.Kind, w.Turn = KindTurn, 0
	checkOne(t, "first turn", h, w, NoMessage, true)
}

func TestHeaderMarks(t *testing.T) {
	host := NewHeader(KindHost, 1, 5, Nobody, 0, 0, FlagInUse)
	checkOne(t, "in use", host, Want{Kind: KindHost, Player: Nobody, GameID: 1, Turn: 5}, 21, false)
	checkOne(t, "hosting", host, Want{Kind: KindHost, Player: Nobody, GameID: 1, Turn: 5, Hosting: true}, NoMessage, true)
	orders := NewHeader(KindOrders, 1, 5, 0, 0, 3, 0)
	w := Want{Kind: KindOrders, GameID: 1, Turn: 5, Tag: 3, MakingTurns: true}
	checkOne(t, "not turned in", orders, w, RefusedNotTurnedIn, false)
	w.AcceptUnfinished = true
	checkOne(t, "accepted", orders, w, NoMessage, true)
	w.Tag = 4
	checkOne(t, "tag", orders, w, 29, false)
	w.Tutorial = true
	checkOne(t, "tutorial", orders, w, NoMessage, true)
}

func TestHeaderOfFile(t *testing.T) {
	if _, m, ok := CheckFile([]byte{0, 0, 1, 2}, testSeeds(), Want{}); m != MsgNotAGame || ok {
		t.Errorf("no header: %d, %v", m, ok)
	}
	w := NewWriter(NewHeader(KindTurn, 1, 4, 2, 9, 0, FlagHasYears), testSeeds())
	w.Block(blkEnd, []byte{4, 0})
	w.Header(NewHeader(KindTurn, 1, 5, 2, 9, 0, 0))
	want := Want{Kind: KindTurn, Player: 2, GameID: 1, Turn: 5, LastYear: true}
	year := len(w.Bytes())
	w.Block(blkEnd, []byte{5, 0})
	if h, m, ok := CheckFile(w.Bytes(), testSeeds(), want); h.Turn != 5 || m != NoMessage || !ok {
		t.Errorf("last year: turn %d, %d, %v", h.Turn, m, ok)
	}
	// Another type with 2 bytes passes, unless the test is strict.
	odd := append(append([]byte{}, w.Bytes()[:year]...), 2, 40<<2, 0, 0)
	if _, m, _ := CheckFile(odd, testSeeds(), want); m == NoMessage {
		t.Errorf("odd end: no message")
	}
	want.StrictEnd = true
	if _, m, ok := CheckFile(odd, testSeeds(), want); m != NoMessage || ok {
		t.Errorf("odd end, strict: %d, %v", m, ok)
	}
}
