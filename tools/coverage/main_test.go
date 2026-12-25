package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const source = `package p

type T[K any] struct{}

func (t *T[K]) Covered() int {
	return 1
}

func Missed() int {
	return 2
}

var literal = func() int {
	return 3
}
`

// check runs the tool on a small module and gives its exit code and output.
func check(t *testing.T, profile, list string) (int, string) {
	t.Helper()
	root := t.TempDir()
	for name, text := range map[string]string{
		"go.mod": "module example.org/m\n", "p/p.go": source, "a/a.go": "package a\n\nfunc First() int {\n\treturn 1\n}\n", "cover.out": "mode: set\n" + profile, "list.md": list,
	} {
		name = filepath.Join(root, name)
		os.MkdirAll(filepath.Dir(name), 0o755)
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	code := run(root, []string{filepath.Join(root, "cover.out"), filepath.Join(root, "list.md")}, &out)
	return code, out.String()
}

const (
	covered = "example.org/m/p/p.go:5.30,7.2 1 4\n"
	missed  = "example.org/m/p/p.go:9.19,11.2 1 0\n"
)

func want(t *testing.T, code, wantCode int, out string, parts ...string) {
	t.Helper()
	if code != wantCode {
		t.Errorf("exit code %d, want %d; output:\n%s", code, wantCode, out)
	}
	for _, p := range parts {
		if !strings.Contains(out, p) {
			t.Errorf("the output does not contain %q:\n%s", p, out)
		}
	}
}

func TestUncoveredFails(t *testing.T) {
	code, out := check(t, covered+missed, "| `p.Other` | reason |\n")
	want(t, code, 1, out, "UNLISTED p.Missed p/p.go:9-11", "listed without need: p.Other", "50.0% p (1 of 2 statements)")
}

func TestListedPasses(t *testing.T) {
	code, out := check(t, covered+missed, "| `p.Missed` | needs a window |\n")
	want(t, code, 0, out, "listed   p.Missed p/p.go:9-11")
}

// A row without a reason accepts nothing.
func TestReasonNeeded(t *testing.T) {
	code, out := check(t, missed, "| `p.Missed` | |\n")
	want(t, code, 1, out, "UNLISTED p.Missed")
}

func TestOrder(t *testing.T) {
	code, out := check(t, missed+"example.org/m/a/a.go:3.18,5.2 1 0\n", "")
	want(t, code, 1, out, "UNLISTED a.First a/a.go:3-5\nUNLISTED p.Missed")
}

func TestMergedBlocks(t *testing.T) {
	code, out := check(t, missed+strings.Replace(missed, " 0\n", " 3\n", 1)+missed, "")
	want(t, code, 0, out, "100.0% p (1 of 1 statements)")
}

func TestNames(t *testing.T) {
	code, out := check(t, "example.org/m/p/p.go:13.27,15.2 1 0\n"+strings.Replace(covered, " 4\n", " 0\n", 1), "")
	want(t, code, 1, out, "UNLISTED p.T.Covered p/p.go:5-7", "UNLISTED p.var p/p.go:13-15")
}

func TestUnusableInput(t *testing.T) {
	for _, profile := range []string{"no colon\n", "example.org/m/p/p.go:1.x 1 0\n", "example.org/m/p/none.go:1.1,2.2 1 0\n"} {
		code, out := check(t, profile, "")
		want(t, code, 2, out, "error:")
	}
	// Each file in turn is missing, or go.mod names no module.
	root := t.TempDir()
	profile, list := filepath.Join(root, "cover.out"), filepath.Join(root, "list.md")
	var out strings.Builder
	for _, step := range []struct{ write, text, says string }{
		{"", "", "go.mod"},
		{"go.mod", "go 1.25\n", "names no module"},
		{"go.mod", "module example.org/m\n", "cover.out"},
		{"cover.out", "mode: set\n", "list.md"},
	} {
		if step.write != "" {
			if err := os.WriteFile(filepath.Join(root, step.write), []byte(step.text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		out.Reset()
		want(t, run(root, []string{profile, list}, &out), 2, out.String(), "error:", step.says)
	}
	if code := run(".", nil, &out); code != 2 || !strings.Contains(out.String(), "usage:") {
		t.Errorf("exit code without arguments is %d, want 2 and the usage", code)
	}
}
