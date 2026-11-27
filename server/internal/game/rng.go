package game

// RNG is mulberry32: a tiny 32-bit PRNG that is trivial to reproduce
// bit-for-bit in JS (Math.imul + >>> 0). We are deliberately avoiding math/rand:
// its algorithm is not something the browser client can mirror.
type RNG struct{ s uint32 }

func NewRNG(seed uint32) *RNG { return &RNG{s: seed} }

func (r *RNG) Next() uint32 {
	r.s += 0x6D2B79F5
	t := r.s
	t = (t ^ (t >> 15)) * (t | 1)
	t ^= t + (t^(t>>7))*(t|61)
	return t ^ (t >> 14)
}

// Returns a uniform value in [0, n).
// n must be < 2^21 so JS can compute the same thing precisely with doubles:
// floor(next * n / 2^32)
func (r *RNG) Below(n int) int {
	return int((uint64(r.Next()) * uint64(n)) >> 32)
}

// Hashes arbitrary text (FNV-1a over UTF-8 bytes) so hosts can pick memorable seeds.
func SeedFromText(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

// Accepts either a decimal number that fits in 32 bits or any text.
func ParseSeed(s string) uint32 {
	if s != "" && len(s) <= 10 {
		var v uint64
		ok := true
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				ok = false
				break
			}
			v = v*10 + uint64(s[i]-'0')
		}
		if ok && v <= 0xFFFFFFFF {
			return uint32(v)
		}
	}
	return SeedFromText(s)
}
