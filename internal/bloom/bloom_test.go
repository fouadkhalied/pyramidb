package bloom

import (
	"encoding/binary"
	"fmt"
	"testing"
)

func TestNewSizing(t *testing.T) {
	bf := New(1000, 10)
	if bf.m < 10000 || bf.m%64 != 0 || uint64(len(bf.bits))*64 != bf.m {
		t.Fatalf("m=%d words=%d: want m >= 10000, a multiple of 64, and m == 64*words", bf.m, len(bf.bits))
	}
	if bf.k != 7 {
		t.Fatalf("k = %d, want 7 for 10 bits per key", bf.k)
	}

	cases := []struct {
		name                         string
		keys, bitsPerKey             int
		wantMinM, wantMinK, wantMaxK uint64
	}{
		{"no keys still gets one word", 0, 10, 64, 1, maxK},
		{"negative keys", -5, 10, 64, 1, maxK},
		{"zero bits per key is raised to 1", 100, 0, 64, 1, 1},
		{"huge bits per key caps k", 10, 1000, 64, maxK, maxK},
	}
	for _, c := range cases {
		f := New(c.keys, c.bitsPerKey)
		if f.m < c.wantMinM || f.m%64 != 0 || uint64(f.k) < c.wantMinK || uint64(f.k) > c.wantMaxK {
			t.Errorf("%s: m=%d k=%d", c.name, f.m, f.k)
		}
	}
}

// The one invariant: a key that was added is always found.
func TestNoFalseNegatives(t *testing.T) {
	bf := New(10000, 10)
	for i := 0; i < 10000; i++ {
		bf.Add([]byte(fmt.Sprintf("key-%06d", i)))
	}
	for i := 0; i < 10000; i++ {
		if !bf.MayContain([]byte(fmt.Sprintf("key-%06d", i))) {
			t.Fatalf("key-%06d was added but MayContain says no", i)
		}
	}
}

// 10 bits per key should give roughly 0.8% false positives. The keys are fixed
// strings, so this test never flakes.
func TestFalsePositiveRate(t *testing.T) {
	bf := New(10000, 10)
	for i := 0; i < 10000; i++ {
		bf.Add([]byte(fmt.Sprintf("key-%06d", i)))
	}
	const queries = 100000
	fp := 0
	for i := 0; i < queries; i++ {
		if bf.MayContain([]byte(fmt.Sprintf("absent-%06d", i))) {
			fp++
		}
	}
	rate := float64(fp) / queries
	if rate > 0.02 {
		t.Fatalf("false-positive rate %.2f%%, want under 2%%", rate*100)
	}
	if fp == 0 {
		t.Fatal("zero false positives: the test is not exercising the filter")
	}
}

// Binary keys that differ only in their last bytes (big-endian counters, such as
// record ids) are common in a key-value store. Plain FNV-1a hashing gives about
// 4% false positives on them; the mixing step in hashes() brings it back to ~0.8%.
func TestFalsePositiveRateBinaryKeys(t *testing.T) {
	key := func(i int) []byte {
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, uint64(i))
		return b
	}
	bf := New(10000, 10)
	for i := 0; i < 10000; i++ {
		bf.Add(key(i))
	}
	const queries = 100000
	fp := 0
	for i := 0; i < queries; i++ {
		if bf.MayContain(key(1_000_000 + i)) { // ids that were never added
			fp++
		}
	}
	if rate := float64(fp) / queries; rate > 0.02 {
		t.Fatalf("false-positive rate %.2f%% on counter keys, want under 2%%", rate*100)
	}
}

// The filter is written to disk and read by a later process, so the same key
// must map to the same bits on every run and every machine. These values pin
// the hash; if this test fails, you changed the on-disk format.
func TestHashesAreDeterministic(t *testing.T) {
	cases := []struct {
		key    string
		h1, h2 uint64
	}{
		{"", 3130599718, 4023394145},
		{"hello", 4256313924, 3922027201},
	}
	for _, c := range cases {
		h1, h2 := hashes([]byte(c.key))
		if h1 != c.h1 || h2 != c.h2 {
			t.Errorf("hashes(%q) = %d, %d; want %d, %d", c.key, h1, h2, c.h1, c.h2)
		}
		if h2%2 == 0 {
			t.Errorf("h2 for %q must be odd", c.key)
		}
	}
}

// k must actually be used. The exercise's filter was stuck at 3 positions.
func TestKIsRespected(t *testing.T) {
	const n = 100
	full := 0
	for i := 0; i < n; i++ {
		bf := New(1_000_000, 10) // large, so positions almost never collide
		bf.Add([]byte(fmt.Sprintf("key-%d", i)))
		c := bf.Count()
		if c > uint64(bf.k) {
			t.Fatalf("one key set %d bits, more than k=%d", c, bf.k)
		}
		if c == uint64(bf.k) {
			full++
		}
	}
	if full < 95 {
		t.Fatalf("only %d of %d keys set exactly k bits; k is not being used", full, n)
	}
}

func TestAddIsIdempotent(t *testing.T) {
	bf := New(1000, 10)
	bf.Add([]byte("hello"))
	once := bf.Count()
	if once == 0 {
		t.Fatal("Add set no bits")
	}
	bf.Add([]byte("hello"))
	if bf.Count() != once {
		t.Fatalf("adding the same key again changed the count: %d -> %d", once, bf.Count())
	}
}

func TestEmptyFilterSaysNo(t *testing.T) {
	bf := New(100, 10)
	for i := 0; i < 100; i++ {
		if bf.MayContain([]byte(fmt.Sprintf("key-%d", i))) {
			t.Fatalf("an empty filter said maybe for key-%d", i)
		}
	}
}

// A zero-value filter (m == 0) used to divide by zero. It cannot rule anything
// out, so "maybe" is the only safe answer, and Add must not panic.
func TestZeroValueFilterNeverRulesAnythingOut(t *testing.T) {
	var bf BloomFilter
	bf.Add([]byte("x"))
	if !bf.MayContain([]byte("x")) || !bf.MayContain([]byte("anything")) {
		t.Fatal("a zero-value filter must answer maybe")
	}
}

// The empty key and keys with zero bytes are legal user keys.
func TestUnusualKeys(t *testing.T) {
	bf := New(100, 10)
	keys := [][]byte{nil, {}, {0}, {0, 0, 0}, []byte("a\x00b")}
	for _, k := range keys {
		bf.Add(k)
	}
	for _, k := range keys {
		if !bf.MayContain(k) {
			t.Fatalf("key %q was added but not found", k)
		}
	}
}
