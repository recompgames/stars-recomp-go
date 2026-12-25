// Command starshost hosts games on the command line: it makes new games and turns from files, for play by e-mail.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/host"
)

// Exit status.
const (
	done    = 0
	refused = 1
	badFile = 2 // also for a wrong command line, as package flag does it
)

const usage = `usage:
  starshost new <definition file>        make a new game beside its definition file
  starshost status <game folder>         show who has turned in
  starshost turn <game folder> [-force]  make the next turn; -force: also when orders are missing or the game is in use
                               [-strict] drop orders that cannot be carried out instead of giving up the turn
  starshost verify <game folder>         read every file of the game
  starshost -version                     show the version of this program
The data of the game comes from your copy of the original program: -exe <file>, or the environment variable STARS_EXE.
`

type program struct {
	out    io.Writer
	now    time.Time
	exe    string         // the original program
	random *engine.Random // nil: start it from the clock, as the original does
}

func main() {
	p := program{out: os.Stdout, now: time.Now(), exe: os.Getenv("STARS_EXE")}
	os.Exit(p.run(os.Args[1:]))
}

func (p *program) run(args []string) int {
	flags := flag.NewFlagSet("starshost", flag.ContinueOnError)
	flags.SetOutput(p.out)
	flags.Usage = func() { fmt.Fprint(p.out, usage) }
	force, strict := flags.Bool("force", false, ""), flags.Bool("strict", false, "")
	flags.StringVar(&p.exe, "exe", p.exe, "")
	version := flags.Bool("version", false, "")
	var words []string
	for { // flags may stand anywhere
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return done
			}
			return badFile
		}
		if flags.NArg() == 0 {
			break
		}
		words, args = append(words, flags.Arg(0)), flags.Args()[1:]
	}
	if *version {
		fmt.Fprintln(p.out, "starshost", stars.Version())
		return done
	}
	if len(words) != 2 {
		flags.Usage()
		return badFile
	}
	command := map[string]func(folder string, tables *files.Tables) error{
		"new":    p.create,
		"status": p.status,
		"turn":   func(folder string, tables *files.Tables) error { return p.turn(folder, tables, *force, *strict) },
		"verify": p.verify,
	}[words[0]]
	if command == nil {
		flags.Usage()
		return badFile
	}
	tables, err := p.tables()
	if err == nil {
		err = command(words[1], tables)
	}
	switch {
	case err == nil:
		return done
	case errors.Is(err, errRefused), errors.Is(err, host.ErrExists), errors.Is(err, host.ErrSeveral):
		fmt.Fprintln(p.out, err)
		return refused
	}
	fmt.Fprintln(p.out, "error:", err)
	return badFile
}

var errRefused = errors.New("nothing was done")

func (p *program) tables() (*files.Tables, error) {
	if p.exe == "" {
		return nil, errors.New("where is your copy of the original program? Use -exe or set STARS_EXE")
	}
	exe, err := os.ReadFile(p.exe)
	if err != nil {
		return nil, err
	}
	data, err := gamedata.Load(exe)
	if err != nil {
		return nil, err
	}
	return files.NewTables(data), nil
}

func (p *program) seed(tables *files.Tables) engine.Random {
	if p.random != nil {
		return *p.random
	}
	var r engine.Random
	r.SeedFromTime(uint32(p.now.UnixMilli()), tables.Data.Rules.RandomSeedValues)
	return r
}

func (p *program) create(definition string, tables *files.Tables) error {
	text, err := os.ReadFile(definition)
	if err != nil {
		return err
	}
	store, err := host.OpenDir(filepath.Dir(definition))
	if err != nil {
		return err
	}
	defer store.Close()
	g, err := host.Create(store, text, tables, p.seed(tables), p.now)
	if err != nil {
		return err
	}
	return p.show(g)
}

// open opens the game of a folder and hands it to use.
func open(folder string, tables *files.Tables, use func(*host.Game) error) error {
	store, err := host.OpenDir(folder)
	if err != nil {
		return err
	}
	defer store.Close()
	g, err := host.Open(store, "", tables)
	if err != nil {
		return err
	}
	return use(g)
}

func (p *program) status(folder string, tables *files.Tables) error {
	return open(folder, tables, p.show)
}

func (p *program) show(g *host.Game) error {
	turn, errTurn := g.Turn()
	players, errStatus := g.Status()
	if err := errors.Join(errTurn, errStatus); err != nil {
		return err
	}
	const firstYear = 2400
	fmt.Fprintf(p.out, "year %d\n", firstYear+turn)
	for n, s := range players {
		state := s.State.String()
		if s.Computer {
			state = "computer player"
		}
		fmt.Fprintf(p.out, "player %d %q: %s\n", n+1, s.Name, state)
	}
	return nil
}

func (p *program) turn(folder string, tables *files.Tables, force, strict bool) error {
	return open(folder, tables, func(g *host.Game) error {
		if !force {
			if err := p.ready(g); err != nil {
				return err
			}
		}
		g.Random, g.StrictOrders = p.seed(tables), strict
		if err := g.Generate(p.now); err != nil {
			return err
		}
		for _, w := range g.Warnings {
			fmt.Fprintln(p.out, "warning:", w)
		}
		return p.show(g)
	})
}

// ready refuses a turn that somebody still has to wait for.
func (p *program) ready(g *host.Game) error {
	inUse, errUse := g.InUse()
	players, errStatus := g.Status()
	if err := errors.Join(errUse, errStatus); err != nil {
		return err
	}
	if inUse {
		return fmt.Errorf("another program has the game open as its host: %w; -force makes the turn all the same", errRefused)
	}
	missing := 0
	for n, s := range players {
		if s.Missing() {
			missing++
			fmt.Fprintf(p.out, "waiting for player %d %q: %s\n", n+1, s.Name, s.State)
		}
	}
	if missing > 0 {
		return fmt.Errorf("orders are missing: %w; -force makes the turn all the same", errRefused)
	}
	return nil
}

func (p *program) verify(folder string, tables *files.Tables) error {
	return open(folder, tables, func(g *host.Game) error {
		if err := g.Verify(); err != nil {
			return err
		}
		fmt.Fprintln(p.out, "all files are good")
		return nil
	})
}
