package engine

import (
	"math"
	"testing"
)

func TestDivisionTruncates(t *testing.T) {
	for _, c := range []struct {
		name      string
		got, want int32
	}{
		{"Idiv32(-7, 2)", Idiv32(-7, 2), -3},
		{"Imod32(-7, 2)", Imod32(-7, 2), -1},
		{"Idiv16(-7, 2)", int32(Idiv16(-7, 2)), -3},
		{"Imod16(-7, 2)", int32(Imod16(-7, 2)), -1},
		{"Abs16(-32768)", int32(Abs16(-32768)), -32768},
		{"Abs16(-5)", int32(Abs16(-5)), 5},
		{"Diff16(-32768, 1)", int32(Diff16(-32768, 1)), 32767},
		{"Add32", Add32(math.MaxInt32, 1), math.MinInt32},
		{"Sub32", Sub32(math.MinInt32, 1), math.MaxInt32},
		{"Mul32", Mul32(65536, 65537), 65536},
	} {
		if c.got != c.want {
			t.Errorf("%s = %d, want %d", c.name, c.got, c.want)
		}
	}
}

func TestDivideErrors(t *testing.T) {
	for name, f := range map[string]func(){
		"by zero":         func() { Idiv32(1, 0) },
		"smallest by -1":  func() { Imod32(math.MinInt32, -1) },
		"16-bit quotient": func() { Idiv16(65536, 2) },
		"16-bit rest":     func() { Imod16(65536, 2) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()
			f()
		}()
	}
}

func TestMulDivRoundsHalfAway(t *testing.T) {
	for _, c := range [][4]int16{{7, 1, 2, 4}, {-7, 1, 2, -4}, {7, -1, 2, -4}, {7, 1, -2, -4}, {1000, 15, 100, 150},
		{1, 1, 0, -32768}, {1000, 1000, 1, -32768}} {
		if got := MulDiv(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("MulDiv(%d, %d, %d) = %d, want %d", c[0], c[1], c[2], got, c[3])
		}
	}
}
