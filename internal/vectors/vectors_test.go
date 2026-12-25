package vectors

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// recorder is a test whose failure is caught.
type recorder struct {
	testing.TB
	message string
}

func (r *recorder) Helper() {}
func (r *recorder) Fatalf(format string, args ...any) {
	r.message = fmt.Sprintf(format, args...)
	panic(r)
}

func openText(t *testing.T, text string) (*File, *recorder) {
	root := t.TempDir()
	dir := filepath.Join(root, "build", "vectors")
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f.tsv"), []byte(text), 0o666); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STARS_DECOMP", root)
	r := &recorder{TB: t}
	return Open(r, "f"), r
}

func TestVectorsReader(t *testing.T) {
	f, _ := openText(t, "# f: a b = c\n1\t-2\t=\t3\n=\t0\n")
	in, out, ok := f.Next()
	if !ok || !slices.Equal(in, []int64{1, -2}) || !slices.Equal(out, []int64{3}) {
		t.Errorf("first case: %v %v %v", in, out, ok)
	}
	in, out, ok = f.Next()
	if !ok || len(in) != 0 || !slices.Equal(out, []int64{0}) {
		t.Errorf("case without inputs: %v %v %v", in, out, ok)
	}
	if _, _, ok = f.Next(); ok {
		t.Error("a case after the end")
	}
}

func TestVectorsReaderRejectsBadLine(t *testing.T) {
	f, r := openText(t, "# f: a = b\n1\t=\t2\n1\t2\n")
	f.Next()
	defer func() {
		if recover() != any(r) || !strings.Contains(r.message, "line 3") {
			t.Errorf("the bad line gave %q", r.message)
		}
	}()
	f.Next()
}
