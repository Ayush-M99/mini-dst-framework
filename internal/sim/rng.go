package sim

import (
	"math/bits"
)

type DeterministicRNG struct {
	s [4]uint64
}

func NewRNG(seed uint64) *DeterministicRNG {
	var rng DeterministicRNG
	rng.Seed(seed)
	return &rng
}

func (r *DeterministicRNG) Seed(seed uint64) {
	r.s[0] = seed
	for i := 1; i < 4; i++ {
		r.s[i] = splitmix64(r.s[i-1])
	}
}

func splitmix64(z uint64) uint64 {
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *DeterministicRNG) Next() uint64 {
	result := bits.RotateLeft64(r.s[0]+r.s[3], 23) + r.s[0] // the "++" scrambler
	t := r.s[1] << 17
	r.s[2] ^= r.s[0]
	r.s[3] ^= r.s[1]
	r.s[1] ^= r.s[2]
	r.s[0] ^= r.s[3]
	r.s[2] ^= t
	r.s[3] = bits.RotateLeft64(r.s[3], 45)
	return result
}

func (r *DeterministicRNG) Float64() float64 {
	return float64(r.Next()>>11) * (1.0 / 9007199254740992.0)
}

func (r *DeterministicRNG) Uint64() uint64 {
	return r.Next()
}

func (r *DeterministicRNG) Uint32() uint32 {
	return uint32(r.Next())
}

func (r *DeterministicRNG) Int63() int64 {
	return int64(r.Next() & 0x7fffffffffffffff)
}

func (r *DeterministicRNG) Split() *DeterministicRNG {
	return NewRNG(r.Next())
}

func (r *DeterministicRNG) Intn(n int) int {
	if n <= 0 {
		return 0
	}
	return int(r.Next() % uint64(n))
}