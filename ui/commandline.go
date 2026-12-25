package ui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
	"github.com/recompgames/stars-recomp-go/ui/widget"
)

// commandLine is what the original's options ask for (read_command_line in src/app/program.c).
type commandLine struct {
	file  string   // "" = none
	batch []string // the games after it

	create       bool // a: the file is the definition of a new game
	generate     bool // g: make turns
	turns        int  // that many after the first
	whenComplete bool // t: only when all players have turned in, and the game is only opened when it has a new turn
	wait         bool // w: wait for the players, or for the next turn
	noHint       bool // h: do not remember a password
	given        bool // p
	password     string

	universe, planets, fleets bool // dm, dp, df: write the text files

	forHost bool // the file is that of the host, whose window is all there is to see
}

// parseLine reads the words of the command line. last is the game that was played last. read gets the batch file.
// slash says that a "/" begins options too; elsewhere than on Windows it begins a path.
func parseLine(args []string, last string, slash bool, read func(string) ([]byte, error)) (l commandLine) {
	const longestPassword, mostTurns = 15, 1000
	name, hasFile := last, false
	// next is the word after an option letter: the rest of this argument, or the next one
	next := func(rest string, most int) (word, left string) {
		if rest = strings.TrimLeft(rest, " "); rest == "" && len(args) > 0 {
			rest, args = args[0], args[1:]
		}
		letters := []rune(rest)
		n := min(most, len(letters))
		return string(letters[:n]), string(letters[n:])
	}
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "" {
			continue
		}
		if arg[0] != '-' && !(slash && arg[0] == '/') {
			name, hasFile = arg, true
			continue
		}
		for rest := arg[1:]; rest != ""; {
			letter := rest[0] | 0x20
			rest = rest[1:]
			switch letter {
			case 'a':
				l.create = true
			case 'b':
				var file string
				file, rest = next(rest, len(rest)+1<<16)
				name = ""
				if text, err := read(file); err == nil {
					if names := batchNames(string(text)); len(names) > 0 {
						name, l.batch, l.generate, hasFile = names[0], names[1:], true, true
					}
				}
			case 'c':
				hasFile = name != ""
			case 'd':
				what := strings.ToLower(rest)
				rest = ""
				l.planets = l.planets || strings.Contains(what, "p")
				l.fleets = l.fleets || strings.Contains(what, "f")
				l.universe = l.universe || strings.Contains(what, "m")
			case 'g':
				l.generate = true
				turns := 0
				for ; rest != "" && rest[0] >= '0' && rest[0] <= '9'; rest = rest[1:] {
					turns = min(mostTurns, turns*10+int(rest[0]-'0'))
				}
				if turns > 0 {
					l.turns = turns - 1
				}
			case 'h':
				l.noHint = true
			case 'p':
				l.given = true
				l.password, rest = next(rest, longestPassword) // QUIRK: more letters are taken for options
			case 't':
				l.whenComplete = true
			case 'w':
				l.wait = true
			}
		}
	}
	if hasFile {
		l.file = name
	}
	return l
}

// batchNames are the lines of a batch file. QUIRK: the last character of a line is cut off, because it should be a
// carriage return, also when it is none.
func batchNames(text string) (names []string) {
	for text != "" {
		var name string
		name, text, _ = strings.Cut(text, "\n")
		_, size := utf8.DecodeLastRuneInString(name)
		if name = name[:len(name)-size]; name != "" {
			names = append(names, name)
		}
	}
	return names
}

// CommandLine follows the options of the original, as soon as the player has given the program. It may be called from
// any goroutine.
func (a *App) CommandLine(args []string) {
	a.Do(func() {
		a.args = args
		if a.Assets != nil {
			a.followLine()
		}
	})
}

// followLine is start_program in src/app/main_window.c.
func (a *App) followLine() {
	last := ""
	if len(a.Settings.RecentFiles) > 0 {
		last = a.Settings.RecentFiles[0]
	}
	a.line = parseLine(a.args, last, runtime.GOOS == "windows", readFile)
	a.args = nil
	l, p := &a.line, &a.files.passwords
	p.asks = l.noHint
	if l.given {
		p.hash, p.text = engine.PasswordHash(client.Bytes(l.password)), l.password
	}
	switch {
	case l.file == "": // the title stays, but for a turn that was not saved
		a.openDraft()
	case l.create:
		a.createFromFile()
	case l.generate:
		a.generateFromLine()
	default:
		a.openFromLine()
	}
}

// createFromFile makes the game that a definition file describes, beside that file.
func (a *App) createFromFile() {
	path, tables, random := a.line.file, a.tables(), a.files.random
	a.work("", func(*atomic.Bool) error {
		definition, err := readFile(path)
		if err != nil {
			return err
		}
		store, err := host.OpenDir(filepath.Dir(path))
		if err != nil {
			return err
		}
		_, err = host.Create(store, definition, tables, random, time.Now())
		return err
	}, func(err error) {
		if err != nil {
			a.sayHost(err)
		}
		a.leaving = true
	})
}

// generateFromLine makes one turn of each game of the batch, and of the last one as many as were asked for.
func (a *App) generateFromLine() {
	const idText = 1071
	l, tables, random, backups := a.line, a.tables(), a.files.random, a.Settings.Backups
	var d *widget.Dialog
	var errs []error
	open, made := false, false
	// turn makes one, unless somebody is missing who has to be waited for
	turn := func(h *host.Game) (complete bool, err error) {
		if l.wait || l.whenComplete {
			all, err := h.Status()
			if err != nil || missing(all) > 0 {
				return false, err
			}
		}
		if now, err := h.Turn(); err == nil {
			text := a.yearText(now + 1)
			a.Do(func() { widget.Find[*widget.Label](d, idText).Text = text })
		}
		h.Random, h.Backups = random, backups
		if err := h.Generate(time.Now()); err != nil {
			return false, err
		}
		random, made = h.Random, true
		return true, nil
	}
	d = a.work("", func(stop *atomic.Bool) error {
		h, err := openHostFile(l.file, tables)
		for !stop.Load() {
			complete := false
			if err == nil {
				complete, err = turn(h)
			}
			if err != nil {
				errs = append(errs, err)
			} else if !complete && !l.whenComplete {
				open = true
				return nil
			}
			switch {
			case len(l.batch) > 0:
				l.file, l.batch = l.batch[0], l.batch[1:]
				h, err = openHostFile(l.file, tables)
			case !complete || l.turns == 0:
				return nil
			default:
				l.turns--
			}
		}
		return nil
	}, func(error) {
		a.files.random = random
		if made {
			a.ExitCode = 1
		}
		for _, err := range errs {
			a.sayHost(err)
		}
		if open {
			a.line.file = l.file
			a.openFromLine()
			return
		}
		a.leaving = true
	})
}

func openHostFile(path string, tables *files.Tables) (*host.Game, error) {
	store, err := host.OpenDir(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	return host.Open(store, strings.TrimSuffix(name, filepath.Ext(name)), tables)
}

// openFromLine opens the file and does what else was asked for (start_with_file).
func (a *App) openFromLine() {
	l := &a.line
	path := l.file
	if full, err := filepath.Abs(path); err == nil { // it is remembered as the last game
		path = full
	}
	if filepath.Ext(path) == "" {
		path += ".hst"
	}
	ext := strings.ToLower(filepath.Ext(path))
	l.forHost = ext == ".hst" && !l.generate
	seenGame, seenPlayer, seenTurn := a.Settings.GameID, 0, uint16(0)
	_, _ = fmt.Sscan(a.Settings.Extra[messageTurn], &seenPlayer, &seenTurn) // nothing was seen yet when it is empty
	a.openFile(path, func() {
		h := &a.Game.Game.Header
		switch {
		case l.whenComplete && seenGame == h.GameID && seenTurn >= h.Turn:
			a.leaving = true
		case l.generate:
		case l.universe || l.planets || l.fleets:
			for n, asked := range [...]bool{l.universe, l.planets, l.fleets} {
				if asked {
					a.Command([...]Command{CmdDumpUniverse, CmdDumpPlanets, CmdDumpFleets}[n])
				}
			}
			a.leaving = true
		case l.wait:
			l.wait = false
			a.Command(CmdWait)
		}
	})
	if strings.HasPrefix(ext, "."+raceFilter) {
		a.leaving = l.whenComplete
	}
}
