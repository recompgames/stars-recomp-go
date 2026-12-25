package engine

import (
	"bufio"
	"fmt"
	"math"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// x87sum is 80-bit addition with storage to a double.
func x87sum(a, b float64) float64 { return F80FromFloat64(a).Add(F80FromFloat64(b)).Float64() }

func TestF80SumCheck11(t *testing.T) {
	a, b := math.Float64frombits(0x40e7bfa39c48756d), math.Float64frombits(0x3f864a1220e0038b)
	if got := math.Float64bits(x87sum(a, b)); got != 0x40e7bfa3f570bdf0 {
		t.Errorf("80-bit sum %#x", got)
	}
	if got := math.Float64bits(a + b); got != 0x40e7bfa3f570bdf1 {
		t.Errorf("64-bit sum %#x: the example no longer shows a difference", got)
	}
}

func TestF80RoundTrip(t *testing.T) {
	for _, v := range []float64{0, math.Copysign(0, -1), 1, -1, math.Float64frombits(0x3fb999999999999a),
		math.Float64frombits(0x3f40624dd2f1a9fc), math.MaxFloat64, 0x1p-1022, 5e-324, 0x1.23456789abcdep-1030, math.Inf(1), math.Inf(-1)} {
		if got := F80FromFloat64(v).Float64(); math.Float64bits(got) != math.Float64bits(v) {
			t.Errorf("%g came back as %g", v, got)
		}
	}
	if !math.IsNaN(F80FromFloat64(math.NaN()).Float64()) {
		t.Error("NaN is lost")
	}
	if got := F80FromFloat64(0x1.000001p0).Float32(); got != 1 {
		t.Errorf("a tie stored to a float: %x", got)
	}
}

func TestF80Special(t *testing.T) {
	zero, one, inf := F80{}, F80FromInt32(1), F80FromFloat64(math.Inf(1))
	for name, v := range map[string]F80{"0/0": zero.Div(zero), "inf-inf": inf.Sub(inf), "0*inf": zero.Mul(inf), "inf/inf": inf.Div(inf), "sqrt -1": one.Neg().Sqrt(), "NaN+1": f80NaN.Add(one)} {
		if !v.IsNaN() {
			t.Errorf("%s is %v", name, v.Float64())
		}
	}
	if got := one.Neg().Div(zero).Float64(); !math.IsInf(got, -1) {
		t.Errorf("-1/0 = %g", got)
	}
	if got := one.Sub(one); got != zero {
		t.Errorf("1-1 = %v", got)
	}
	if !one.Neg().Less(zero) || zero.Less(zero.Neg()) || !one.Less(inf) || one.Less(f80NaN) || !F80FromInt32(-2).Less(one.Neg()) || !zero.Less(F80FromFloat64(0.5)) || F80FromFloat64(0.5).Less(zero) {
		t.Error("Less is wrong")
	}
}

func TestFtol(t *testing.T) {
	for v, want := range map[float64]int32{2.9: 2, -2.9: -2, 0.99: 0, 4294967298: 2, -4294967298: -2, 1 << 62: 0, 1 << 63: 0, -(1 << 63): 0, 3e30: 0} {
		if got := F80FromFloat64(v).Ftol(); got != want {
			t.Errorf("Ftol(%g) = %d, want %d", v, got, want)
		}
	}
	if got := f80NaN.Ftol(); got != 0 {
		t.Errorf("Ftol(NaN) = %d", got)
	}
}

func TestSqrtOfSquares(t *testing.T) {
	for n := int32(0); n <= 5000; n++ {
		if got := F80FromInt32(n * n).Sqrt(); got != F80FromInt32(n) {
			t.Fatalf("root of %d = %v", n*n, got.Float64())
		}
		if got := F80FromInt32(n*n + 1).Sqrt().Ftol(); n > 0 && got != n {
			t.Fatalf("root of %d+1 is cut to %d", n*n, got)
		}
	}
}

func TestCeilLegIdiom(t *testing.T) {
	for n, want := range map[int32]int32{6561: 81, 6562: 82, 6724: 82} {
		if got := F80FromInt32(n).Sqrt().Add(F80FromFloat64(0.9999)).Ftol(); got != want {
			t.Errorf("leg of root %d: %d, want %d", n, got, want)
		}
	}
}

func TestPowOfZeroExponent(t *testing.T) {
	for _, x := range []float64{2, 0.5, 100} {
		if got := Pow(F80FromFloat64(x), F80{}); got != F80FromInt32(1) {
			t.Errorf("%g^0 = %g", x, got.Float64())
		}
	}
}

func TestPowExact(t *testing.T) {
	for _, c := range [][3]float64{{2, 10, 1024}, {2, -3, 0.125}, {4, 0.5, 2}, {1, 7, 1}} {
		if got := Pow(F80FromFloat64(c[0]), F80FromFloat64(c[1])).Float64(); got != c[2] {
			t.Errorf("%g^%g = %g", c[0], c[1], got)
		}
	}
}

func TestDefenseLeaks(t *testing.T) {
	// as planet_defense_leaks: 1 - strength * 0.001, with the constant as a double
	base := F80FromInt32(1).Sub(F80FromInt32(10).Mul(F80FromFloat64(0.001)))
	if got := fmt.Sprintf("%.5f", Pow(base, F80FromInt32(100)).Float32()); got != "0.36603" {
		t.Errorf("100 defenses let %s through", got)
	}
}

// f80Cases gives operands as pairs of doubles whose quotients fill the 64-bit significand.
func f80Cases(n int) [][4]float64 {
	r := Random{A: 12345, B: 54321}
	number := func() float64 {
		m := uint64(r.Below(32767))<<45 ^ uint64(r.Below(32767))<<30 ^ uint64(r.Below(32767))<<15 ^ uint64(r.Below(32767))
		switch r.Below(3) {
		case 0:
			m &= 0xffff // few bits: exact results and ties
		case 1:
			m = 1<<52 - m&0xff
		}
		v := math.Ldexp(float64(m&(1<<53-1)|1), int(r.Below(40))-60)
		if r.Below(2) == 0 {
			return -v
		}
		return v
	}
	cases := make([][4]float64, n)
	for i := range cases {
		cases[i] = [4]float64{number(), number(), number(), number()}
		if i%4 == 0 {
			cases[i][1], cases[i][3] = 1, 1
		}
	}
	return cases
}

func f80Results(c [4]float64) string {
	a, b := F80FromFloat64(c[0]).Div(F80FromFloat64(c[1])), F80FromFloat64(c[2]).Div(F80FromFloat64(c[3]))
	abs := a
	abs.Sign = false
	var s strings.Builder
	for _, v := range []F80{a, a.Add(b), a.Sub(b), a.Mul(b), a.Div(b), abs.Sqrt()} {
		word := uint16(0)
		if v.Sig != 0 {
			word = uint16(v.Exp + 16383)
		}
		if v.Sign {
			word |= 0x8000
		}
		fmt.Fprintf(&s, "%04x%016x %016x %08x %d ", word, v.Sig, math.Float64bits(v.Float64()), math.Float32bits(v.Float32()), v.Ftol())
	}
	return s.String()
}

const longDoubleProgram = `
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <math.h>
static void out(long double v) {
  uint64_t sig, d; uint16_t se; uint32_t f; volatile double dv = v; volatile float fv = v;
  double dn = dv; float fn = fv;
  memcpy(&sig, &v, 8); memcpy(&se, (char *)&v + 8, 2); memcpy(&d, &dn, 8); memcpy(&f, &fn, 4);
  printf("%04x%016llx %016llx %08x %d ", se, (unsigned long long)sig, (unsigned long long)d, f, (int)(int32_t)(int64_t)v);
}
int main(void) {
  unsigned long long u[4];
  while (scanf("%llx %llx %llx %llx", u, u + 1, u + 2, u + 3) == 4) {
    double d[4]; memcpy(d, u, 32);
    volatile long double a = (long double)d[0] / d[1], b = (long double)d[2] / d[3];
    out(a); out(a + b); out(a - b); out(a * b); out(a / b); out(sqrtl(fabsl(a))); printf("\n");
  }
  return 0;
}
`

// TestF80AgainstProcessor compares random operations with a real x87.
func TestF80AgainstProcessor(t *testing.T) {
	compiler, err := exec.LookPath("cc")
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || err != nil {
		t.Skip("needs x86 Linux with a C compiler, where long double is the x87 type")
	}
	source, program := filepath.Join(t.TempDir(), "x87.c"), filepath.Join(t.TempDir(), "x87")
	if err := os.WriteFile(source, []byte(longDoubleProgram), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(compiler, "-O0", "-o", program, source, "-lm").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	compareF80(t, program)
}

func compareF80(t *testing.T, program string) {
	cases := f80Cases(20000)
	var in strings.Builder
	for _, c := range cases {
		fmt.Fprintf(&in, "%x %x %x %x\n", math.Float64bits(c[0]), math.Float64bits(c[1]), math.Float64bits(c[2]), math.Float64bits(c[3]))
	}
	command := exec.Command(program)
	command.Stdin = strings.NewReader(in.String())
	out, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(strings.NewReader(string(out)))
	n := 0
	for ; lines.Scan(); n++ {
		if got := f80Results(cases[n]); got != lines.Text() {
			t.Fatalf("%x:\n got %s\nwant %s", cases[n], got, lines.Text())
		}
	}
	if n != len(cases) {
		t.Fatalf("%d results of %d", n, len(cases))
	}
}

// TestF80Products checks the rounding of products against 128-bit integers.
func TestF80Products(t *testing.T) {
	for _, c := range [][2]uint64{{1<<63 | 1, 1<<63 | 1}, {math.MaxUint64, math.MaxUint64}, {3 << 62, 1<<63 | 1}} {
		hi, lo := bits.Mul64(c[0], c[1])
		if hi>>63 == 0 {
			hi, lo = hi<<1|lo>>63, lo<<1
		}
		if lo > 1<<63 || lo == 1<<63 && hi&1 != 0 {
			hi++
		}
		if got := (F80{Sig: c[0]}).Mul(F80{Sig: c[1]}); got.Sig != hi {
			t.Errorf("%x * %x = %x, want %x", c[0], c[1], got.Sig, hi)
		}
	}
}
