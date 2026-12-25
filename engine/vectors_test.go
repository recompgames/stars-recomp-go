package engine

import (
	"testing"

	"github.com/recompgames/stars-recomp-go/internal/vectors"
)

// eachVector runs check on every case of a vector file; check returns what the Go function answers.
func eachVector(t *testing.T, name string, check func(in []int64) []int64) {
	t.Helper()
	f := vectors.Open(t, name)
	cases, bad := 0, 0
	for {
		in, want, ok := f.Next()
		if !ok {
			break
		}
		cases++
		got := check(in)
		same := len(got) == len(want)
		for i := 0; same && i < len(got); i++ {
			same = got[i] == want[i]
		}
		if !same {
			if bad++; bad <= 5 {
				t.Errorf("%s line %d: %v = %v, want %v", name, f.Line(), in, got, want)
			}
		}
	}
	t.Logf("%s: %d cases", name, cases)
	if bad > 0 || cases < 5000 {
		t.Errorf("%s: %d of %d cases differ", name, bad, cases)
	}
}

func flag(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func TestVectorsRandomBelow(t *testing.T) {
	eachVector(t, "random_below", func(in []int64) []int64 {
		r := Random{A: int32(in[0]), B: int32(in[1])}
		n := r.Below(int16(in[2]))
		return []int64{int64(n), int64(r.A), int64(r.B)}
	})
}

func TestVectorsDistanceSquared(t *testing.T) {
	eachVector(t, "distance_squared", func(in []int64) []int64 {
		return []int64{int64(DistanceSquared(uint16(in[0]), uint16(in[1]), uint16(in[2]), uint16(in[3])))}
	})
}

func TestVectorsRouteInCircle(t *testing.T) {
	eachVector(t, "route_in_circle", func(in []int64) []int64 {
		from, to, inside := RouteInCircle(uint16(in[0]), uint16(in[1]), uint16(in[2]), uint16(in[3]), uint16(in[4]), uint16(in[5]), int32(in[6]), int16(in[7]))
		return []int64{flag(inside), int64(from), int64(to)}
	})
}

func TestVectorsPasswordHash(t *testing.T) {
	eachVector(t, "password_hash", func(in []int64) []int64 {
		text := make([]byte, len(in))
		for i, b := range in {
			text[i] = byte(b)
		}
		return []int64{int64(int32(PasswordHash(text)))}
	})
}
