package engine

import (
	"math"
	"math/big"
	"math/bits"
)

// F80 is a number of the x87: a 64-bit significand, every operation rounded to nearest even.
// The value is Sig * 2^(Exp-63) with the top bit of Sig set; Sig is 0 for zero. The zero value is +0.
// Between the smallest normal and the smallest denormal number the precision is not reduced as on
// the x87; no value of the game comes near.
type F80 struct {
	Sig  uint64
	Exp  int32
	Sign bool
}

const (
	f80Max     = 16383
	f80Min     = -16445
	f80Special = math.MaxInt32 // Exp of an infinity (Sig = 1<<63) or NaN (any other Sig)
	topBit     = 1 << 63
)

var f80NaN = F80{Sig: 3 << 62, Exp: f80Special, Sign: true} // the "indefinite" of the x87

func (a F80) IsNaN() bool { return a.Exp == f80Special && a.Sig != topBit }
func (a F80) isInf() bool { return a.Exp == f80Special && a.Sig == topBit }

func f80Inf(sign bool) F80 { return F80{Sig: topBit, Exp: f80Special, Sign: sign} }

// round makes the number hi.lo * 2^(exp-63); the top bit of hi is set, and the lowest bit of lo also
// stands for everything below it.
func round(sign bool, exp int32, hi, lo uint64) F80 {
	if lo > topBit || lo == topBit && hi&1 != 0 {
		hi++
		if hi == 0 {
			hi = topBit
			exp++
		}
	}
	if exp > f80Max {
		return f80Inf(sign)
	}
	if exp < f80Min {
		return F80{Sign: sign}
	}
	return F80{Sig: hi, Exp: exp, Sign: sign}
}

// F80FromInt64 is exact.
func F80FromInt64(v int64) F80 {
	if v == 0 {
		return F80{}
	}
	u := uint64(v)
	if v < 0 {
		u = -u
	}
	shift := bits.LeadingZeros64(u)
	return F80{Sig: u << shift, Exp: int32(63 - shift), Sign: v < 0}
}

// F80FromInt32 is exact.
func F80FromInt32(v int32) F80 { return F80FromInt64(int64(v)) }

// F80FromFloat64 is exact.
func F80FromFloat64(v float64) F80 {
	sign := math.Signbit(v)
	switch {
	case v == 0:
		return F80{Sign: sign}
	case math.IsInf(v, 0):
		return f80Inf(sign)
	case v != v:
		return f80NaN
	}
	frac, exp := math.Frexp(math.Abs(v))
	return F80{Sig: uint64(math.Ldexp(frac, 64)), Exp: int32(exp - 1), Sign: sign}
}

// F80FromFloat32 is exact.
func F80FromFloat32(v float32) F80 { return F80FromFloat64(float64(v)) }

// store rounds to a significand of the given bits, with minExp the exponent of the smallest normal number.
func (a F80) store(precision, minExp int32) float64 {
	var v float64
	switch {
	case a.IsNaN():
		return math.NaN()
	case a.isInf():
		v = math.Inf(1)
	case a.Sig != 0:
		shift := 64 - precision + max(minExp-a.Exp, 0)
		if shift > 64 {
			break // less than half of the smallest denormal number
		}
		q := a.Sig >> shift // 0 for a shift of 64
		rest := a.Sig << (64 - shift)
		if rest > topBit || rest == topBit && q&1 != 0 {
			q++
		}
		v = math.Ldexp(float64(q), int(a.Exp-63+shift))
	}
	if a.Sign {
		return -v
	}
	return v
}

// Float64 rounds to nearest even.
func (a F80) Float64() float64 { return a.store(53, -1022) }

// Float32 rounds to nearest even, straight from the 64-bit significand.
func (a F80) Float32() float32 { return float32(a.store(24, -126)) }

// Ftol cuts toward zero to 64 bits and keeps the low 32; NaN and magnitudes from 2^63 on give 0.
func (a F80) Ftol() int32 {
	if a.Exp < 0 || a.Exp >= 63 {
		return 0
	}
	v := a.Sig >> (63 - a.Exp)
	if a.Sign {
		v = -v
	}
	return int32(uint32(v))
}

// Neg changes the sign.
func (a F80) Neg() F80 {
	a.Sign = !a.Sign
	return a
}

// Less compares; it is false when one of the numbers is NaN.
func (a F80) Less(b F80) bool {
	switch {
	case a.IsNaN() || b.IsNaN() || a.Sig == 0 && b.Sig == 0:
		return false
	case a.Sign != b.Sign:
		return a.Sign
	case a.Sign:
		return a.magnitudeLess(b, true)
	}
	return a.magnitudeLess(b, false)
}

func (a F80) magnitudeLess(b F80, swap bool) bool {
	if swap {
		a, b = b, a
	}
	switch {
	case a.Sig == 0 || b.Sig == 0:
		return a.Sig == 0 && b.Sig != 0
	case a.Exp != b.Exp:
		return a.Exp < b.Exp
	}
	return a.Sig < b.Sig
}

// Add returns a + b.
func (a F80) Add(b F80) F80 {
	switch {
	case a.IsNaN() || b.IsNaN() || a.isInf() && b.isInf() && a.Sign != b.Sign:
		return f80NaN
	case a.isInf():
		return a
	case b.isInf():
		return b
	case a.Sig == 0 && b.Sig == 0:
		return F80{Sign: a.Sign && b.Sign}
	case b.Sig == 0:
		return a
	case a.Sig == 0:
		return b
	}
	if a.magnitudeLess(b, false) {
		a, b = b, a
	}
	// b in the scale of a, with what falls off below kept in the lowest bit
	var hi, lo uint64
	switch d := uint(a.Exp - b.Exp); {
	case d < 64:
		hi, lo = b.Sig>>d, b.Sig<<(64-d)
	case d < 128:
		lo = b.Sig >> (d - 64)
		if b.Sig<<(128-d) != 0 {
			lo |= 1
		}
	default:
		lo = 1
	}
	if a.Sign == b.Sign {
		sum, carry := bits.Add64(a.Sig, hi, 0)
		if carry == 0 {
			return round(a.Sign, a.Exp, sum, lo)
		}
		return round(a.Sign, a.Exp+1, sum>>1|topBit, sum<<63|lo>>1|lo&1)
	}
	lo, borrow := bits.Sub64(0, lo, 0)
	hi, _ = bits.Sub64(a.Sig, hi, borrow)
	if hi == 0 && lo == 0 {
		return F80{}
	}
	exp := a.Exp
	if hi == 0 {
		hi, lo = lo, 0
		exp -= 64
	}
	shift := bits.LeadingZeros64(hi)
	return round(a.Sign, exp-int32(shift), hi<<shift|lo>>(64-shift), lo<<shift)
}

// Sub returns a - b.
func (a F80) Sub(b F80) F80 {
	if b.IsNaN() {
		return f80NaN
	}
	return a.Add(b.Neg())
}

// Mul returns a * b.
func (a F80) Mul(b F80) F80 {
	sign := a.Sign != b.Sign
	switch {
	case a.IsNaN() || b.IsNaN() || a.isInf() && b.Sig == 0 || a.Sig == 0 && b.isInf():
		return f80NaN
	case a.isInf() || b.isInf():
		return f80Inf(sign)
	case a.Sig == 0 || b.Sig == 0:
		return F80{Sign: sign}
	}
	hi, lo := bits.Mul64(a.Sig, b.Sig)
	if hi&topBit != 0 {
		return round(sign, a.Exp+b.Exp+1, hi, lo)
	}
	return round(sign, a.Exp+b.Exp, hi<<1|lo>>63, lo<<1)
}

// Div returns a / b.
func (a F80) Div(b F80) F80 {
	sign := a.Sign != b.Sign
	switch {
	case a.IsNaN() || b.IsNaN() || a.isInf() && b.isInf() || a.Sig == 0 && b.Sig == 0:
		return f80NaN
	case a.isInf() || b.Sig == 0:
		return f80Inf(sign)
	case a.Sig == 0 || b.isInf():
		return F80{Sign: sign}
	}
	exp, hi, lo := a.Exp-b.Exp, a.Sig>>1, a.Sig<<63
	if a.Sig < b.Sig {
		exp, hi, lo = exp-1, a.Sig, 0
	}
	q, rest := bits.Div64(hi, lo, b.Sig)
	below, rest := bits.Div64(rest, 0, b.Sig)
	if rest != 0 {
		below |= 1
	}
	return round(sign, exp, q, below)
}

// Sqrt is the correctly rounded square root; that of a negative number is NaN.
func (a F80) Sqrt() F80 {
	switch {
	case a.IsNaN() || a.Sign && a.Sig != 0:
		return f80NaN
	case a.Sig == 0 || a.isInf():
		return a
	}
	hi, lo := a.Sig>>1, a.Sig<<63
	if a.Exp&1 != 0 {
		hi, lo = a.Sig, 0
	}
	// digit by digit: root*root + rest is the part of hi.lo seen so far
	var root, restHi, rest uint64
	for range 64 {
		restHi, rest = restHi<<2|rest>>62, rest<<2|hi>>62
		hi, lo = hi<<2|lo>>62, lo<<2
		tryHi, try := root>>62, root<<2|1
		root <<= 1
		if restHi > tryHi || restHi == tryHi && rest >= try {
			var borrow uint64
			rest, borrow = bits.Sub64(rest, try, 0)
			restHi -= tryHi + borrow
			root |= 1
		}
	}
	var below uint64 // a root is never exactly between two numbers
	if restHi != 0 || rest > root {
		below = topBit | 1
	}
	return round(false, a.Exp>>1, root, below)
}

// Pow is base to the power of y as the original's run-time library works it out, for a positive base.
// The logarithm and the power of two are taken in double precision (crt_pow_34_0d84 and fp80_fyl2x
// of the C; foundations.md 6.3 describes the logarithm as if it had 80 bits).
// It panics where the original reports an error.
func Pow(base, y F80) F80 {
	one := F80FromInt32(1)
	x, exponent := base.Float64(), y.Float64()
	if !(x >= 0x1p-1022) || math.IsInf(x, 0) || y.Exp == f80Special {
		panic("engine: Pow outside its domain")
	}
	if y.Sig == 0 {
		return one
	}
	t := float64(float64(ln(x)/float64(math.Ln2)) * exponent)
	if !(math.Abs(t) < 1<<14) {
		panic("engine: Pow outside its domain")
	}
	n := math.RoundToEven(t)
	f := t - n
	r := F80FromFloat64(exp2(math.Abs(f)) - 1).Add(one)
	if f < 0 {
		r = one.Div(r)
	}
	r.Exp += int32(n)
	return r
}

// ln and exp2 are correctly rounded doubles, on every computer the same: they come from fixed-point
// numbers with fixedBits bits behind the point.
const fixedBits = 256

func fixed(v float64) *big.Int {
	i, _ := new(big.Float).SetMantExp(big.NewFloat(v), fixedBits).Int(nil)
	return i
}

func fixedToFloat64(i *big.Int) float64 {
	f := new(big.Float).SetInt(i)
	v, _ := f.SetMantExp(f, -fixedBits).Float64()
	return v
}

func fixedMul(a, b *big.Int) *big.Int {
	p := new(big.Int).Mul(a, b)
	return p.Rsh(p, fixedBits)
}

// lnFixed is ln m = 2 atanh((m-1) / (m+1)), for m near 1.
func lnFixed(m float64) *big.Int {
	one, z := fixed(1), fixed(m)
	s := new(big.Int).Sub(z, one)
	s.Lsh(s, fixedBits).Quo(s, z.Add(z, one))
	square, term, sum := fixedMul(s, s), s, new(big.Int).Set(s)
	for k := int64(3); term.BitLen() > 1; k += 2 { // a negative term is rounded down and ends at -1
		term = fixedMul(term, square)
		sum.Add(sum, new(big.Int).Quo(term, big.NewInt(k)))
	}
	return sum.Lsh(sum, 1)
}

func ln2Fixed() *big.Int { return new(big.Int).Neg(lnFixed(0.5)) }

func ln(x float64) float64 {
	m, exp := math.Frexp(x)
	if m < 0.75 {
		m, exp = 2*m, exp-1
	}
	sum := new(big.Int).Mul(big.NewInt(int64(exp)), ln2Fixed())
	return fixedToFloat64(sum.Add(sum, lnFixed(m)))
}

// exp2 is 2^x for 0 <= x <= 1.
func exp2(x float64) float64 {
	z, term, sum := fixedMul(fixed(x), ln2Fixed()), fixed(1), fixed(1)
	for k := int64(1); term.Sign() != 0; k++ {
		term = fixedMul(term, z)
		term.Quo(term, big.NewInt(k))
		sum.Add(sum, term)
	}
	return fixedToFloat64(sum)
}
