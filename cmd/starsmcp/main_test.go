package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	stars "github.com/recompgames/stars-recomp-go"
	"github.com/recompgames/stars-recomp-go/agent"
	"github.com/recompgames/stars-recomp-go/client"
	"github.com/recompgames/stars-recomp-go/engine"
	"github.com/recompgames/stars-recomp-go/files"
	"github.com/recompgames/stars-recomp-go/host"
)

type output struct{ bytes.Buffer }

func (*output) Close() error { return nil }

// golden copies a year of a golden game and gives its folder.
func golden(t *testing.T) string {
	t.Helper()
	decomp := os.Getenv("STARS_DECOMP")
	if decomp == "" || os.Getenv("STARS_EXE") == "" {
		t.Skip("STARS_DECOMP or STARS_EXE is not set")
	}
	folder := t.TempDir()
	if err := os.CopyFS(folder, os.DirFS(filepath.Join(decomp, "tests", "golden", "empty", "year_5"))); err != nil {
		t.Fatal(err)
	}
	return folder
}

// run starts the program with nothing to read.
func run(exe string, args ...string) (status int, out, messages string) {
	var o output
	var m bytes.Buffer
	p := program{in: io.NopCloser(strings.NewReader("")), out: &o, messages: &m, exe: exe}
	status = p.run(args)
	return status, o.String(), m.String()
}

func TestOnlyProtocolOnStdout(t *testing.T) {
	folder := t.TempDir()
	noProgram := filepath.Join(folder, "other.exe")
	if err := os.WriteFile(noProgram, []byte("MZ"), 0o666); err != nil {
		t.Fatal(err)
	}
	type test struct {
		exe     string
		args    []string
		status  int
		message string
	}
	tests := []test{
		{"", nil, badFile, "usage:"},
		{"", []string{"a.m1", "b.m1"}, badFile, "usage:"},
		{"", []string{"-wrong"}, badFile, "usage:"},
		{"", []string{"-h"}, done, "usage:"},
		{"", []string{"-version"}, done, "starsmcp " + stars.Version()},
		{"", []string{"GAME.hst"}, badFile, "GAME.hst is not the name of a turn file"},
		{"", []string{"GAME.m17"}, badFile, "GAME.m17 is not"},
		{"", []string{"GAME.m0"}, badFile, "GAME.m0 is not"},
		{"", []string{".m1"}, badFile, ".m1 is not"},
		{"", []string{"GAME.m16"}, badFile, "STARS_EXE"},
		{"", []string{"-exe", filepath.Join(folder, "none.exe"), "GAME.m1"}, badFile, "none.exe"},
		{noProgram, []string{"GAME.m1"}, badFile, "error:"},
	}
	if exe := os.Getenv("STARS_EXE"); exe != "" {
		bad := filepath.Join(folder, "GAME.m1")
		if err := os.WriteFile(bad, []byte("no turn"), 0o666); err != nil {
			t.Fatal(err)
		}
		tests = append(tests,
			test{exe, []string{bad}, badFile, "the turn cannot be opened"},
			test{exe, []string{filepath.Join(folder, "none", "GAME.m1")}, badFile, "none"})
	}
	for _, test := range tests {
		status, out, messages := run(test.exe, test.args...)
		if status != test.status || out != "" || !strings.Contains(messages, test.message) {
			t.Errorf("%q: status %d, output %q, messages %q", test.args, status, out, messages)
		}
	}
}

const secret = "sesame"

// protect gives player 1 a password: the host makes the next turn with the order for it. It gives the turn file.
func protect(t *testing.T, store host.Store, tables *files.Tables) []byte {
	t.Helper()
	g, err := host.Open(store, "", tables)
	if err != nil {
		t.Fatal(err)
	}
	universe, errUniverse := g.UniverseFile()
	turn, errTurn := g.TurnFile(0)
	c, _, err := client.Open(client.Files{Universe: universe, Turn: turn}, tables)
	if err := errors.Join(errUniverse, errTurn, err); err != nil {
		t.Fatal(err)
	}
	errOrder := c.Do(files.PasswordOrder{Hash: engine.PasswordHash([]byte(secret))})
	errSubmit := g.SubmitOrders(0, c.Save(c.Me().ZipProduction, true, 0))
	if err := errors.Join(errOrder, errSubmit, g.Generate(time.UnixMilli(1))); err != nil {
		t.Fatal(err)
	}
	if turn, err = g.TurnFile(0); err != nil {
		t.Fatal(err)
	}
	return turn
}

func TestPasswordFromEnvironment(t *testing.T) {
	folder := golden(t)
	tables, err := (&program{exe: os.Getenv("STARS_EXE")}).tables()
	if err != nil {
		t.Fatal(err)
	}
	store, err := host.OpenDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	data := protect(t, store, tables)
	path := filepath.Join(folder, "GOLD.M1")
	for _, given := range []struct {
		password string
		status   int
	}{{"", badFile}, {"swordfish", badFile}, {secret, done}} {
		var out output
		var messages bytes.Buffer
		p := program{in: io.NopCloser(strings.NewReader("")), out: &out, messages: &messages, exe: os.Getenv("STARS_EXE"), password: given.password}
		status := p.run([]string{path})
		text := messages.String()
		if status != given.status || out.Len() != 0 || strings.Contains(text, "STARS_PASSWORD") != (status == badFile) {
			t.Errorf("%q: status %d, %q, %q", given.password, status, out.String(), text)
		}
		if strings.Contains(text, "swordfish") || strings.Contains(text, secret) {
			t.Error("the password is told:", text)
		}
	}
	if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, data) {
		t.Error("the turn file has changed", err)
	}
}

// session starts the program as an MCP client does. end closes the connection and gives the exit status.
func session(t *testing.T, password string, args ...string) (c *mcp.ClientSession, end func() (int, string)) {
	t.Helper()
	in, toServer := io.Pipe()
	fromServer, out := io.Pipe()
	var messages bytes.Buffer
	p := program{in: in, out: out, messages: &messages, exe: os.Getenv("STARS_EXE"), password: password}
	status := make(chan int, 1)
	go func() {
		status <- p.run(args)
		out.Close()
	}()
	c, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(context.Background(), &mcp.IOTransport{Reader: fromServer, Writer: toServer}, nil)
	if err != nil {
		t.Fatal(err, messages.String())
	}
	return c, func() (int, string) {
		c.Close()
		return <-status, messages.String()
	}
}

func TestTurnOverMCP(t *testing.T) {
	folder := golden(t)
	path := filepath.Join(folder, "GOLD.M1")

	c, end := session(t, "", "-readonly", path)
	tools, err := c.ListTools(context.Background(), nil)
	if err != nil || len(tools.Tools) == 0 || slices.ContainsFunc(tools.Tools, func(tool *mcp.Tool) bool { return !tool.Annotations.ReadOnlyHint }) {
		t.Error("read only:", tools, err)
	}
	if _, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: "submit_turn"}); err == nil {
		t.Error("submit_turn is there")
	}
	if status, messages := end(); status != done || messages != "" {
		t.Error(status, messages)
	}
	if _, err := os.Stat(filepath.Join(folder, "GOLD.X1")); err == nil {
		t.Error("orders were written")
	}

	c, end = session(t, "", path)
	r, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: "submit_turn"})
	if err != nil || r.IsError {
		t.Fatal(r, err)
	}
	var have agent.Status
	text, _ := json.Marshal(r.StructuredContent)
	if err := json.Unmarshal(text, &have); err != nil || !have.Submitted || have.Player != 1 || have.Year != 2405 {
		t.Errorf("%+v %v", have, err)
	}
	if status, messages := end(); status != done || messages != "" {
		t.Error(status, messages)
	}
	if _, err := os.Stat(filepath.Join(folder, "GOLD.X1")); err != nil {
		t.Error(err)
	}
}

func TestBrokenConnection(t *testing.T) {
	folder := golden(t)
	var out output
	var messages bytes.Buffer
	p := program{in: io.NopCloser(strings.NewReader("no JSON\n")), out: &out, messages: &messages, exe: os.Getenv("STARS_EXE")}
	if status := p.run([]string{filepath.Join(folder, "GOLD.M1")}); status != broken || !strings.Contains(messages.String(), "error:") || out.Len() != 0 {
		t.Error(status, out.String(), messages.String())
	}
}

// Neither the messages of the program nor any answer hold the password or what the game keeps of it.
func TestNoSecretInErrors(t *testing.T) {
	folder := golden(t)
	tables, err := (&program{exe: os.Getenv("STARS_EXE")}).tables()
	if err != nil {
		t.Fatal(err)
	}
	store, err := host.OpenDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	protect(t, store, tables)
	path := filepath.Join(folder, "GOLD.M1")
	quiet := func(where, text string) {
		t.Helper()
		hash := engine.PasswordHash([]byte(secret))
		for _, word := range []string{secret, "swordfish", fmt.Sprint(hash), fmt.Sprintf("%x", hash), folder} {
			if strings.Contains(strings.ToLower(text), strings.ToLower(word)) {
				t.Errorf("%s: %q tells %q", where, text, word)
			}
		}
	}
	var out output
	var messages bytes.Buffer
	p := program{in: io.NopCloser(strings.NewReader("")), out: &out, messages: &messages, exe: os.Getenv("STARS_EXE"), password: "swordfish"}
	if status := p.run([]string{path}); status != badFile || messages.Len() == 0 {
		t.Error(status, messages.String())
	}
	quiet("wrong password", messages.String()+out.String())

	c, end := session(t, secret, path)
	ask := func(tool string, arguments map[string]any) string {
		r, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
		if err != nil {
			t.Fatal(tool, err)
		}
		text, _ := json.Marshal(r)
		quiet(tool, string(text))
		return string(text)
	}
	for tool, err := range c.Tools(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		ask(tool.Name, nil) // most of them want arguments and refuse
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if text := ask("reload_turn", map[string]any{"discard_changes": true}); !strings.Contains(text, "isError") {
		t.Error("without the turn file:", text)
	}
	_, told := end()
	quiet("end", told)
}
