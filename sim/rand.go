package sim

import "math"

// Rand is the seeded source every choice in a rehearsal goes through: one seed,
// one replayable run. It is proof's generator (sfc32 seeded through splitmix32),
// so the same seed makes the same choices as a proof scenario in JavaScript.
type Rand struct {
	a, b, c, d uint32
}

// NewRand returns the source for seed.
func NewRand(seed int) *Rand {
	sm := uint32(int32(seed))
	next := func() uint32 {
		sm += 0x9e3779b9
		t := sm ^ sm>>16
		t *= 0x21f0aaad
		t ^= t >> 15
		t *= 0x735a2d97
		return t ^ t>>15
	}
	return &Rand{next(), next(), next(), next()}
}

// Float returns a number in [0, 1).
func (r *Rand) Float() float64 {
	t := r.a + r.b
	r.a = r.b ^ r.b>>9
	r.b = r.c + r.c<<3
	r.c = r.c<<21 | r.c>>11
	r.d++
	t += r.d
	r.c += t
	return float64(t) / 4294967296
}

// Int returns a whole number from lo to hi, both included.
func (r *Rand) Int(lo, hi int) int {
	return lo + int(math.Floor(r.Float()*float64(hi-lo+1)))
}

// Bool returns true with probability p.
func (r *Rand) Bool(p float64) bool { return r.Float() < p }

// Pick returns one item of list.
func Pick[T any](r *Rand, list []T) T {
	return list[int(math.Floor(r.Float()*float64(len(list))))]
}

// Shuffle returns a shuffled copy of list.
func Shuffle[T any](r *Rand, list []T) []T {
	out := append([]T(nil), list...)
	for i := len(out) - 1; i > 0; i-- {
		j := int(math.Floor(r.Float() * float64(i+1)))
		out[i], out[j] = out[j], out[i]
	}
	return out
}
