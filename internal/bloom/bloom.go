// Package bloom is the Bloom filter used to skip SSTables on lookups for keys
// that are not in them.
//
// A filter answers "is this key possibly in the set?". "No" is always right.
// "Yes" can be wrong (a false positive), which only costs a wasted disk read.
// The one rule that must never break: a key that was added is always found.
package bloom

import "math/bits"

const (
	minBits = 64 // smallest filter: one word
	maxK    = 30 // upper bound on hash positions per key
)

// BloomFilter is a fixed-size bit array. Invariants (step 2, which reads a
// filter from disk, must check them before trusting the bytes):
//
//	m is a multiple of 64, m == 64*len(bits), and 1 <= k <= maxK
type BloomFilter struct {
	bits []uint64 // the bit array
	m    uint64   // number of bits
	k    uint32   // hash positions per key
}

// New sizes a filter for about expectedKeys keys at bitsPerKey bits per key.
// 10 bits per key gives roughly a 0.8% false-positive rate.
//
// k, the number of positions per key, is chosen to minimise false positives:
// about 0.69 * bitsPerKey (7 for 10 bits per key).
func New(expectedKeys, bitsPerKey int) *BloomFilter {
	if expectedKeys < 0 {
		expectedKeys = 0
	}
	if bitsPerKey < 1 {
		bitsPerKey = 1
	}

	m := uint64(expectedKeys) * uint64(bitsPerKey)
	if m < minBits {
		m = minBits
	}
	m = (m + 63) &^ 63 // round up to a whole number of 64-bit words

	k := (bitsPerKey*69 + 50) / 100 // round(0.69 * bitsPerKey) in integer arithmetic
	if k < 1 {
		k = 1
	}
	if k > maxK {
		k = maxK
	}

	return &BloomFilter{bits: make([]uint64, m/64), m: m, k: uint32(k)}
}

// Add inserts a key. Adding a key twice changes nothing.
func (bf *BloomFilter) Add(key []byte) {
	if bf.m == 0 {
		return // a zero-value filter holds nothing and MayContain always says "maybe"
	}
	h1, h2 := hashes(key)
	for i := uint32(0); i < bf.k; i++ {
		p := (h1 + uint64(i)*h2) % bf.m
		bf.bits[p/64] |= 1 << (p % 64)
	}
}

// MayContain reports whether key might have been added. False means it was
// definitely never added.
func (bf *BloomFilter) MayContain(key []byte) bool {
	if bf.m == 0 {
		return true // an empty-valued filter cannot rule anything out; "maybe" is the safe answer
	}
	h1, h2 := hashes(key)
	for i := uint32(0); i < bf.k; i++ {
		p := (h1 + uint64(i)*h2) % bf.m
		if bf.bits[p/64]&(1<<(p%64)) == 0 {
			return false
		}
	}
	return true
}

// Count returns the number of bits that are set.
func (bf *BloomFilter) Count() uint64 {
	var n uint64
	for _, w := range bf.bits {
		n += uint64(bits.OnesCount64(w))
	}
	return n
}

// hashes returns the two base hashes that every position is derived from
// (double hashing): position i is (h1 + i*h2) mod m, so one hash of the key
// yields as many positions as k needs.

func hashes(key []byte) (h1, h2 uint64) {
	// FNV-1a, 64 bit.
	h := uint64(14695981039346656037)
	for _, b := range key {
		h ^= uint64(b)
		h *= 1099511628211
	}
	// FNV mixes its low bits poorly for similar keys ("key-01", "key-02"), so
	// finish with the murmur3 mixing step before splitting the result in two.
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33

	h1 = uint64(uint32(h))
	h2 = uint64(uint32(h>>32)) | 1 // odd, so the positions walk through the whole array
	return h1, h2
}

func KeyHash(key []byte) uint64 {
	h1, h2 := hashes(key)
	return h1 | h2<<32 // both halves are below 2^32, so nothing is lost
}

// AddHash inserts a key by its KeyHash.
func (bf *BloomFilter) AddHash(h uint64) {
	if bf.m == 0 {
		return // a zero-value filter holds nothing and MayContain always says "maybe"
	}
	h1, h2 := h&0xffffffff, h>>32
	for i := uint32(0); i < bf.k; i++ {
		p := (h1 + uint64(i)*h2) % bf.m
		bf.bits[p/64] |= 1 << (p % 64)
	}
}
