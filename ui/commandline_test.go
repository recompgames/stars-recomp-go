package ui

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/newgame"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

func TestCommandLineWords(t *testing.T) {
	read := func(name string) ([]byte, error) {
		switch name {
		case "list":
			return []byte("a.hst\r\n\r\nb.hst\r\nc.hstx"), nil
		case "nothing":
			return nil, nil
		}
		return nil, errors.New("no file")
	}
	for _, test := range []struct {
		args  string // divided by |
		last  string
		slash bool
		want  commandLine
	}{
		{args: ""},
		{args: "", last: "old.m1"},
		{args: "x y.m1||-", want: commandLine{file: "x y.m1"}},
		{args: "-c", last: "old.m1", want: commandLine{file: "old.m1"}},
		{args: "-c"},
		{args: "a.m1|-C", want: commandLine{file: "a.m1"}},
		{args: "-g5|game.hst", want: commandLine{file: "game.hst", generate: true, turns: 4}},
		{args: "-g|game.hst", want: commandLine{file: "game.hst", generate: true}},
		{args: "-g2000|x", want: commandLine{file: "x", generate: true, turns: 999}},
		{args: "-g0w", want: commandLine{generate: true, wait: true}},
		{args: "-pabc", want: commandLine{given: true, password: "abc"}},
		{args: "-p|abc|x", want: commandLine{file: "x", given: true, password: "abc"}},
		{args: "-p abc", want: commandLine{given: true, password: "abc"}},
		{args: "-p", want: commandLine{given: true}},
		{args: "-p123456789012345tw", want: commandLine{given: true, password: "123456789012345", whenComplete: true, wait: true}},
		{args: "-dpf|x", want: commandLine{file: "x", planets: true, fleets: true}},
		{args: "-DM", want: commandLine{universe: true}},
		{args: "-a|g.def", want: commandLine{file: "g.def", create: true}},
		{args: "-htx", want: commandLine{noHint: true, whenComplete: true}},
		{args: "-b|list", want: commandLine{file: "a.hst", batch: []string{"b.hst", "c.hst"}, generate: true}},
		{args: "-blist", want: commandLine{file: "a.hst", batch: []string{"b.hst", "c.hst"}, generate: true}},
		{args: "-b|none|-c", last: "old.m1"},
		{args: "-b|nothing"},
		{args: "/g3", want: commandLine{file: "/g3"}},
		{args: "/g3", slash: true, want: commandLine{generate: true, turns: 2}},
	} {
		var args []string
		if test.args != "" {
			args = strings.Split(test.args, "|")
		}
		got := parseLine(args, test.last, test.slash, read)
		if len(got.batch) == 0 {
			got.batch = nil
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("%q: %+v\nand not %+v", test.args, got, test.want)
		}
	}
}

// ends runs the program until it ends by itself.
func ends(t *testing.T, a *App) {
	t.Helper()
	for end := time.Now().Add(60 * time.Second); a.Update() != ebiten.Termination; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the program goes on: %q", written(a))
		}
	}
}

// yearOf is that of the turn of the first player.
func yearOf(t *testing.T, folder, base string) int {
	t.Helper()
	a, _ := newProgram(t)
	a.openTurn(folder, base, 0, nil)
	if a.Game == nil {
		t.Fatalf("no turn: %q", written(a))
	}
	return year(a)
}

func TestCommandLineGenerate(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	newTinyGame(t, a, folder)
	game := filepath.Join(folder, "Tiny.hst")

	b, _ := newProgram(t)
	b.CommandLine([]string{"-g2", game})
	ends(t, b)
	if got := yearOf(t, folder, "Tiny"); got != 2402 || b.ExitCode != 1 {
		t.Error("the year is", got, "and the exit code", b.ExitCode)
	}

	// each game of a batch once, the last one as often as asked for; one is missing
	other := t.TempDir()
	newTinyGame(t, a, other)
	list := filepath.Join(folder, "list")
	names := game + "\r\n" + filepath.Join(folder, "None.hst") + "\r\n" + filepath.Join(other, "Tiny.hst") + "\r\n"
	if err := os.WriteFile(list, []byte(names), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ = newProgram(t)
	b.CommandLine([]string{"-g2", "-b", list})
	until(t, b, "the message about the missing game", func() bool { _, ok := b.Stack.Top().(*widget.Dialog); return ok && !b.files.busy })
	push(t, b, "OK")
	ends(t, b)
	if one, two := yearOf(t, folder, "Tiny"), yearOf(t, other, "Tiny"); one != 2403 || two != 2402 {
		t.Error("the years are", one, two)
	}

	b, _ = newProgram(t)
	b.CommandLine([]string{"-g", filepath.Join(folder, "None.hst")})
	until(t, b, "the message", func() bool { _, ok := b.Stack.Top().(*widget.Dialog); return ok && !b.files.busy })
	push(t, b, "OK")
	if ends(t, b); b.ExitCode != 0 {
		t.Error("without a turn the exit code is", b.ExitCode)
	}
}

func TestCommandLineWaits(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder)
	game := filepath.Join(folder, "Three.hst")
	turnIn := func() {
		t.Helper()
		for player := range 2 {
			p, _ := newProgram(t)
			p.openTurn(folder, "Three", player, nil)
			if err := p.saveTurn(true); err != nil {
				t.Fatal(err)
			}
		}
	}

	b, _ := newProgram(t)
	b.CommandLine([]string{"-gt", game}) // nobody has turned in
	ends(t, b)
	if b.ExitCode != 0 {
		t.Error("a turn was made")
	}

	w, _ := newProgram(t)
	w.CommandLine([]string{"-gw", game}) // it waits like the host's window
	until(t, w, "the host's window", func() bool { return len(w.Stack.Layers()) > 1 && !w.files.busy })
	turnIn()
	clocks := 0
	for _, k := range top(t, w).Kids {
		if c, ok := k.(*clock); ok {
			c.next = time.Time{}
			clocks++
		}
	}
	if clocks == 0 {
		t.Fatalf("it does not wait: %q", written(w))
	}
	ends(t, w)
	if got := yearOf(t, folder, "Three"); got != 2401 || w.ExitCode != 1 {
		t.Error("the year is", got, "and the exit code", w.ExitCode)
	}

	turnIn()
	b, _ = newProgram(t)
	b.CommandLine([]string{"-tg9", game}) // one turn, then they are missing again
	ends(t, b)
	if got := yearOf(t, folder, "Three"); got != 2402 {
		t.Error("the year is", got)
	}
}

func TestCommandLineOpens(t *testing.T) {
	a, _ := newProgram(t)
	folder := t.TempDir()
	twoPeople(t, a, folder, "one", "two")
	open := func(args ...string) *App {
		t.Helper()
		b, _ := newProgram(t)
		b.Settings.AddRecent(filepath.Join(folder, "Three.m1"))
		b.CommandLine(args)
		update(t, b)
		return b
	}
	turn := filepath.Join(folder, "Three.m1")

	b := open("-pone", turn)
	if b.Game == nil || b.Settings.RecentFiles[0] != turn {
		t.Fatalf("the password does not open the turn: %q", written(b))
	}
	b = open("-c", "-p", "one")
	if b.Game == nil {
		t.Errorf("the last game is not open: %q", written(b))
	}

	// a right password is kept, but not with h
	for args, asks := range map[string]bool{"-c": false, "-ch": true} {
		b = open(args)
		field(top(t, b), idPasswordText).SetText("one")
		top(t, b).Default.Click()
		if b.Game == nil {
			t.Fatalf("%s: not open: %q", args, written(b))
		}
		b.reopen(nil)
		if got := len(b.Stack.Layers()) > 1; got != asks {
			t.Errorf("%s: asks again = %v", args, got)
		}
	}

	// w waits for the next turn, d writes files and ends
	b = open("-cwpone")
	expect(t, b, "Waiting for the new turn...")
	b = open("-dmpf", "-pone", turn)
	for range 3 {
		push(t, b, "OK")
	}
	ends(t, b)
	for _, ext := range []string{"map", "pla", "fle"} {
		if findFile(folder, "Three", ext) == "" {
			t.Errorf("no .%s file", ext)
		}
	}

	// t is over at once when the turn was seen
	b = open("-tpone", turn)
	if b.Game == nil || b.leaving {
		t.Fatal("a new turn is not shown")
	}
	b.rememberSelection()
	seen := b.Settings
	b, _ = newProgram(t)
	b.Settings = seen
	b.CommandLine([]string{"-tpone", turn})
	ends(t, b)

	// the host's window, and the program ends with it
	b = open(filepath.Join(folder, "Three"))
	top(t, b).Cancel.Click()
	ends(t, b)

	// a race
	race := filepath.Join(folder, "own.r1")
	if err := os.WriteFile(race, files.WriteRace(files.Header{}, newgame.StandardRace(0, a.Assets.Data), a.tables().Seeds), 0o600); err != nil {
		t.Fatal(err)
	}
	b = open(race)
	top(t, b)
	if b.leaving {
		t.Error("it ends after the race")
	}

	// before there is a program the options wait
	b, _ = newTestApp(t)
	b.CommandLine([]string{"-pone", turn})
	update(t, b)
	if err := b.ImportProgram(readExe(t)); err != nil {
		t.Fatal(err)
	}
	if update(t, b); b.Game == nil {
		t.Errorf("the turn is not open: %q", written(b))
	}
}

func TestCommandLineCreates(t *testing.T) {
	folder := t.TempDir()
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skip("STARS_DECOMP is not set")
	}
	paths, _ := filepath.Glob(filepath.Join(root, "tests", "golden", "empty", "year_0", "*.R1"))
	paths = append(paths, filepath.Join(root, "tests", "golden_defs", "empty.def"))
	for _, from := range paths {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, filepath.Base(from)), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := newProgram(t)
	a.CommandLine([]string{"-a", filepath.Join(folder, "empty.def")})
	ends(t, a)
	if entries, _ := filepath.Glob(filepath.Join(folder, "*.*")); !slices.ContainsFunc(entries, func(s string) bool { return strings.EqualFold(filepath.Ext(s), ".hst") }) {
		t.Errorf("no game in %q", entries)
	}
	for _, bad := range []string{"empty.def", "none.def"} { // the game is there already; no such file
		a, _ = newProgram(t)
		a.CommandLine([]string{"-a", filepath.Join(folder, bad)})
		until(t, a, "the message", func() bool { _, ok := a.Stack.Top().(*widget.Dialog); return ok && !a.files.busy })
		push(t, a, "OK")
		ends(t, a)
	}
}
