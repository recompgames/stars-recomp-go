// Package engine holds the rules of Stars! 2.6i that everything else builds on:
// integer and 80-bit arithmetic, random numbers, the records of a game, ids and geometry.
package engine

import "math"

// Add32, Sub32 and Mul32 wrap in 32 bits.
func Add32(a, b int32) int32 { return a + b }
func Sub32(a, b int32) int32 { return a - b }
func Mul32(a, b int32) int32 { return a * b }

// Idiv32 truncates toward zero. It panics where the original stops with a divide error.
func Idiv32(a, b int32) int32 {
	if b == 0 || a == math.MinInt32 && b == -1 {
		panic("engine: divide error")
	}
	return a / b
}

// Imod32 is the remainder, with the sign of a.
func Imod32(a, b int32) int32 {
	Idiv32(a, b)
	return a % b
}

// Idiv16 divides 32 by 16 bits. It panics when the quotient does not fit in 16 bits, as the processor traps.
func Idiv16(a int32, b int16) int16 {
	q := Idiv32(a, int32(b))
	if q != int32(int16(q)) {
		panic("engine: divide error")
	}
	return int16(q)
}

// Imod16 is the remainder of Idiv16 and panics in the same cases.
func Imod16(a int32, b int16) int16 {
	Idiv16(a, b)
	return int16(a % int32(b))
}

// Abs16 leaves -32768 as it is.
func Abs16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

// Diff16 is a - b, wrapped to 16 bits.
func Diff16(a, b int16) int16 { return a - b }

// MulDiv is the Windows function: a * b / c rounded to nearest, halves away from zero;
// -32768 when c is 0 or the result does not fit.
func MulDiv(a, b, c int16) int16 {
	if c == 0 {
		return math.MinInt16
	}
	if c < 0 {
		a, c = -a, -c
	}
	product, half := int32(a)*int32(b), int32(c/2)
	if (a < 0) != (b < 0) {
		half = -half
	}
	q := (product + half) / int32(c)
	if q > math.MaxInt16 || q < -math.MaxInt16 {
		return math.MinInt16
	}
	return int16(q)
}
