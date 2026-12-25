// Command starsmcp lets an AI agent play the turn of one player. An MCP client starts it and speaks with it over
// standard input and output.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/agent"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/gamedata"
	"github.com/recompgames/stars-recomp-go/host"
)

// Exit status.
const (
	done    = 0
	broken  = 1 // the connection ended with an error, or before the orders were saved
	badFile = 2 // also for a wrong command line, as package flag does it
)

const usage = `usage:
  starsmcp [-exe <file>] [-readonly] <turn file>   offer the turn, for example GAME.m1, to an MCP client
  starsmcp -version                                show the version of this program
It speaks MCP over standard input and output, so an MCP client has to start it.
  -readonly  offer only the tools that change nothing
The password of the turn, if it has one, comes from the environment variable STARS_PASSWORD.
The data of the game comes from your copy of the original program: -exe <file>, or the environment variable STARS_EXE.
`

type program struct {
	in       io.ReadCloser
	out      io.WriteCloser // for MCP alone
	messages io.Writer
	exe      string // the original program
	password string
}

func main() {
	p := program{in: os.Stdin, out: os.Stdout, messages: os.Stderr, exe: os.Getenv("STARS_EXE"), password: os.Getenv("STARS_PASSWORD")}
	os.Exit(p.run(os.Args[1:]))
}

func (p *program) run(args []string) int {
	flags := flag.NewFlagSet("starsmcp", flag.ContinueOnError)
	flags.SetOutput(p.messages)
	flags.Usage = func() { fmt.Fprint(p.messages, usage) }
	flags.StringVar(&p.exe, "exe", p.exe, "")
	readOnly := flags.Bool("readonly", false, "")
	version := flags.Bool("version", false, "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return done
		}
		return badFile
	}
	if *version {
		fmt.Fprintln(p.messages, "starsmcp", stars.Version())
		return done
	}
	if flags.NArg() != 1 {
		flags.Usage()
		return badFile
	}
	folder, base, player, err := turnFile(flags.Arg(0))
	if err != nil {
		return p.fail(err, badFile)
	}
	tables, err := p.tables()
	if err != nil {
		return p.fail(err, badFile)
	}
	store, err := host.OpenDir(folder)
	if err != nil {
		return p.fail(err, badFile)
	}
	defer store.Close()
	session, err := agent.Open(store, base, player, p.password, tables)
	if errors.Is(err, agent.ErrPassword) {
		err = fmt.Errorf("%w: set STARS_PASSWORD", err)
	}
	if err != nil {
		return p.fail(err, badFile)
	}
	session.ReadOnly = *readOnly
	if err := agent.Serve(session, stars.Version(), &mcp.IOTransport{Reader: p.in, Writer: p.out}); err != nil {
		return p.fail(err, broken)
	}
	return done
}

func (p *program) fail(err error, status int) int {
	fmt.Fprintln(p.messages, "error:", err)
	return status
}

var turnExt = regexp.MustCompile(`^\.[mM]([1-9][0-9]?)$`)

// turnFile takes the path of a turn file apart. player is the number in its name.
func turnFile(path string) (folder, base string, player int, err error) {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	if m := turnExt.FindStringSubmatch(ext); m != nil {
		player, _ = strconv.Atoi(m[1])
	}
	base = strings.TrimSuffix(name, ext)
	if player == 0 || player > engine.MaxPlayers || base == "" {
		return "", "", 0, fmt.Errorf("%s is not the name of a turn file, such as GAME.m1", name)
	}
	return filepath.Dir(path), base, player, nil
}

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
