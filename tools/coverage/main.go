// Command coverage reads a coverage profile and prints every statement block
// that no test ran, with its function. It exits with 1 when such a block lies in
// a function that docs/COVERAGE.md does not list. Run it from the root of the
// repository:
//
//	go run ./tools/coverage <profile> docs/COVERAGE.md
//
// A function is listed by a table row that begins with its name in backquotes:
// | `engine.Random.Next` | reason |, the folder of the package first.
package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type block struct {
	file                             string
	line, column, endLine, endColumn int
}

type counted struct{ statements, count int }

func main() {
	os.Exit(run(".", os.Args[1:], os.Stdout))
}

// run reports on the sources under root: 0 all listed, 1 something is not, 2 the input is unusable.
func run(root string, args []string, out io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(out, "usage: coverage <profile> <list of accepted functions>")
		return 2
	}
	unlisted, err := report(root, args[0], args[1], out)
	if err != nil {
		fmt.Fprintln(out, "error:", err)
		return 2
	}
	if unlisted > 0 {
		fmt.Fprintf(out, "%d uncovered blocks are in functions that %s does not list\n", unlisted, args[1])
		return 1
	}
	return 0
}

func report(root, profile, list string, out io.Writer) (unlisted int, err error) {
	module, err := moduleOf(filepath.Join(root, "go.mod"))
	if err != nil {
		return 0, err
	}
	blocks, err := readProfile(profile, module)
	if err != nil {
		return 0, err
	}
	accepted, err := readList(list)
	if err != nil {
		return 0, err
	}

	order := make([]block, 0, len(blocks))
	for b := range blocks {
		order = append(order, b)
	}
	slices.SortFunc(order, func(a, b block) int {
		if c := strings.Compare(a.file, b.file); c != 0 {
			return c
		}
		return (a.line-b.line)*10000 + a.column - b.column
	})
	type total struct{ all, covered int }
	totals := map[string]total{}
	functions := map[string][]function{}
	used := map[string]bool{}
	for _, b := range order {
		c, folder := blocks[b], path.Dir(b.file)
		t := totals[folder]
		t.all += c.statements
		if c.count > 0 {
			t.covered += c.statements
		}
		totals[folder] = t
		if c.count > 0 || c.statements == 0 {
			continue
		}
		if functions[b.file] == nil {
			if functions[b.file], err = readFunctions(filepath.Join(root, filepath.FromSlash(b.file))); err != nil {
				return 0, err
			}
		}
		name := folder + "." + nameAt(functions[b.file], b.line)
		mark := "listed  "
		if used[name] = true; !accepted[name] {
			mark = "UNLISTED"
			unlisted++
		}
		fmt.Fprintf(out, "%s %s %s:%d-%d\n", mark, name, b.file, b.line, b.endLine)
	}
	for _, name := range sorted(accepted) {
		if !used[name] {
			fmt.Fprintf(out, "listed without need: %s\n", name)
		}
	}
	for _, folder := range sorted(totals) {
		t := totals[folder]
		fmt.Fprintf(out, "%6.1f%% %s (%d of %d statements)\n", 100*float64(t.covered)/float64(max(t.all, 1)), folder, t.covered, t.all)
	}
	return unlisted, nil
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func moduleOf(name string) (string, error) {
	text, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	m := regexp.MustCompile(`(?m)^module (\S+)`).FindSubmatch(text)
	if m == nil {
		return "", fmt.Errorf("%s names no module", name)
	}
	return string(m[1]), nil
}

// readProfile adds up the counts of blocks that occur more than once: with
// -coverpkg every test program writes a line for every block.
func readProfile(name, module string) (map[block]counted, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	blocks := map[block]counted{}
	lines := bufio.NewScanner(f)
	for n := 1; lines.Scan(); n++ {
		text := lines.Text()
		if strings.HasPrefix(text, "mode:") {
			continue
		}
		var b block
		var c counted
		colon := strings.LastIndex(text, ":")
		if colon < 0 {
			return nil, fmt.Errorf("%s:%d is not a line of a coverage profile", name, n)
		}
		if _, err := fmt.Sscanf(text[colon+1:], "%d.%d,%d.%d %d %d",
			&b.line, &b.column, &b.endLine, &b.endColumn, &c.statements, &c.count); err != nil {
			return nil, fmt.Errorf("%s:%d is not a line of a coverage profile: %w", name, n, err)
		}
		b.file = strings.TrimPrefix(text[:colon], module+"/")
		c.count += blocks[b].count
		blocks[b] = c
	}
	return blocks, lines.Err()
}

var row = regexp.MustCompile("(?m)^\\| *`([^`]+)` *\\| *[^| ]")

func readList(name string) (map[string]bool, error) {
	text, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	accepted := map[string]bool{}
	for _, m := range row.FindAllSubmatch(text, -1) {
		accepted[string(m[1])] = true
	}
	return accepted, nil
}

type function struct {
	name     string
	from, to int
}

func readFunctions(name string) ([]function, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, name, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var all []function
	for _, d := range file.Decls {
		f, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := f.Name.Name
		if f.Recv != nil {
			name = receiver(f.Recv.List[0].Type) + "." + name
		}
		all = append(all, function{name, set.Position(f.Pos()).Line, set.Position(f.End()).Line})
	}
	return all, nil
}

// receiver is the name of the type of a method, without pointer and type parameters.
func receiver(e ast.Expr) (name string) {
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && name == "" {
			name = id.Name
		}
		return name == ""
	})
	return name
}

// nameAt is the function around a line; a function literal of a package variable has none.
func nameAt(all []function, line int) string {
	for _, f := range all {
		if f.from <= line && line <= f.to {
			return f.name
		}
	}
	return "var"
}
