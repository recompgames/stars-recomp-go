package vectors

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTest stands for a test: it notes how Open or Next ended it.
type fakeTest struct {
	testing.TB
	said string
	done []func()
}

type ended struct{}

func (r *fakeTest) Helper()          {}
func (r *fakeTest) Cleanup(f func()) { r.done = append(r.done, f) }
func (r *fakeTest) Fatal(args ...any) {
	r.said = "fatal: " + fmt.Sprint(args...)
	panic(ended{})
}
func (r *fakeTest) Fatalf(format string, args ...any) { r.Fatal(fmt.Sprintf(format, args...)) }
func (r *fakeTest) Skipf(format string, args ...any) {
	r.said = "skip: " + fmt.Sprintf(format, args...)
	panic(ended{})
}

func outcome(f func(t testing.TB)) (said string) {
	r := &fakeTest{}
	defer func() {
		if p := recover(); p != nil && p != any(ended{}) {
			panic(p)
		}
		for _, f := range r.done {
			f()
		}
		said = r.said
	}()
	f(r)
	return
}

func TestHowTestsEnd(t *testing.T) {
	folder := t.TempDir()
	dir := filepath.Join(folder, "build", "vectors")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"good": "# names\n1\t-2\t=\t3\n", "bad": "1\tx\n", "none": "1\t2\n", "long": strings.Repeat("1", 1<<17)} {
		if err := os.WriteFile(filepath.Join(dir, name+".tsv"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) func(testing.TB) {
		return func(t testing.TB) {
			f := Open(t, name)
			in, out, ok := f.Next()
			if f.Line() != 2 || !ok || fmt.Sprint(in, out) != "[1 -2] [3]" {
				panic(fmt.Sprint(f.Line(), in, out, ok))
			}
			if _, _, ok := f.Next(); ok {
				panic("a case behind the end")
			}
		}
	}
	t.Setenv("STARS_DECOMP", "")
	if got := outcome(read("good")); !strings.HasPrefix(got, "skip: STARS_DECOMP is not set") {
		t.Error(got)
	}
	t.Setenv("STARS_DECOMP", folder)
	for name, want := range map[string]string{
		"good": "", "missing": "skip: ", "bad": "fatal: bad.tsv line 1", "none": "fatal: none.tsv line 1: no =", "long": "fatal: long.tsv after line 0",
		strings.Repeat("n", 5000): "fatal: ", // a name that no system opens
	} {
		if got := outcome(read(name)); !strings.HasPrefix(got, want) || want == "" && got != "" {
			t.Errorf("%.20s: %q, want %q", name, got, want)
		}
	}
}
