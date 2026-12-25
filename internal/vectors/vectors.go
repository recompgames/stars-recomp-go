package vectors

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// File is an open vector file.
type File struct {
	t    testing.TB
	name string
	line int
	scan *bufio.Scanner
}

// Open opens $STARS_DECOMP/build/vectors/<name>.tsv, or skips the test when it is not there.
func Open(t testing.TB, name string) *File {
	t.Helper()
	file := filepath.Join("build", "vectors", name+".tsv")
	root := os.Getenv("STARS_DECOMP")
	if root == "" {
		t.Skipf("STARS_DECOMP is not set: no %s", file)
	}
	f, err := os.Open(filepath.Join(root, file))
	if os.IsNotExist(err) {
		t.Skipf("%s is missing in STARS_DECOMP: run make vectors there", file)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return &File{t: t, name: name, scan: bufio.NewScanner(f)}
}

// Line is the number of the line that Next returned last.
func (f *File) Line() int { return f.line }

// Next returns the inputs and the results of the next case; ok is false at the end of the file. A bad line fails the test.
func (f *File) Next() (in, out []int64, ok bool) {
	f.t.Helper()
	for f.scan.Scan() {
		f.line++
		text := f.scan.Text()
		if strings.HasPrefix(text, "#") {
			continue
		}
		results := false
		for _, column := range strings.Split(text, "\t") {
			if column == "=" && !results {
				results = true
				continue
			}
			v, err := strconv.ParseInt(column, 10, 64)
			if err != nil {
				f.t.Fatalf("%s.tsv line %d: %v", f.name, f.line, err)
			}
			if results {
				out = append(out, v)
			} else {
				in = append(in, v)
			}
		}
		if !results {
			f.t.Fatalf("%s.tsv line %d: no = between inputs and results", f.name, f.line)
		}
		return in, out, true
	}
	if err := f.scan.Err(); err != nil {
		f.t.Fatalf("%s.tsv after line %d: %v", f.name, f.line, err)
	}
	return nil, nil, false
}
