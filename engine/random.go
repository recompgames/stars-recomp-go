package engine

// Random is the game's one generator of random numbers: two linear congruential generators.
type Random struct{ A, B int32 }

const (
	randomModulusA = 2147483563
	randomModulusB = 2147483399
)

// Below returns a number from 0 to limit-1, and 0 for a limit of 0 or less. The state moves on in every case.
func (r *Random) Below(limit int16) uint16 {
	r.A = int32(int64(r.A) * 40014 % randomModulusA)
	r.B = int32(int64(r.B) * 40692 % randomModulusB)
	number := r.A - r.B
	if number < 1 {
		number += randomModulusA - 1
	}
	if limit <= 0 {
		return 0
	}
	return uint16(uint32(number) % uint32(limit))
}

// Seed starts the generator from a number. table holds the 128 start values of the player's own copy of the game.
func (r *Random) Seed(n uint32, table []int16) {
	const half = 64
	r.start(n%half, n/half%half, half, table)
}

// SeedFromTime does the same as the original does with the clock at its start.
func (r *Random) SeedFromTime(n uint32, table []int16) {
	const all = 128
	r.start(n%all^53, n/all%all^92, all, table)
}

func (r *Random) start(a, b, size uint32, table []int16) {
	if a == b {
		b = (b + 1) % size
	}
	r.A, r.B = int32(table[a]), int32(table[b])
}
