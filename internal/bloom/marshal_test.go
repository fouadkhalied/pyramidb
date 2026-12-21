package bloom

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math/rand"
	"testing"
)

func TestMarshalRoundTrip(t *testing.T) {
	bf := New(1000, 10)
	for i := 0; i < 1000; i++ {
		bf.Add([]byte(fmt.Sprintf("key-%d", i)))
	}
	got, err := Unmarshal(bf.Marshal())
	if err != nil {
		t.Fatal(err)
	}
	if got.m != bf.m || got.k != bf.k || got.Count() != bf.Count() {
		t.Fatalf("m=%d k=%d count=%d; want m=%d k=%d count=%d", got.m, got.k, got.Count(), bf.m, bf.k, bf.Count())
	}
	for i := 0; i < 1000; i++ { // every key still found
		if !got.MayContain([]byte(fmt.Sprintf("key-%d", i))) {
			t.Fatalf("key-%d lost in the round trip", i)
		}
	}
	for i := 0; i < 500; i++ { // and the answers for other keys are identical
		k := []byte(fmt.Sprintf("other-%d", i))
		if got.MayContain(k) != bf.MayContain(k) {
			t.Fatalf("answers differ for %s", k)
		}
	}
}

func TestUnmarshalRejectsEveryTruncation(t *testing.T) {
	enc := New(100, 10).Marshal()
	for cut := 0; cut < len(enc); cut++ {
		if _, err := Unmarshal(enc[:cut]); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("prefix of %d bytes: err = %v, want ErrCorrupt", cut, err)
		}
	}
	if _, err := Unmarshal(append(append([]byte(nil), enc...), 0)); !errors.Is(err, ErrCorrupt) {
		t.Fatal("an extra trailing byte must be rejected")
	}
}

func TestUnmarshalRejectsBadHeaders(t *testing.T) {
	good := New(100, 10).Marshal()
	realM := binary.LittleEndian.Uint64(good[4:])
	// with rewrites k and m and FIXES the checksum, so it is the header checks that must reject it.
	with := func(k uint32, m uint64, body []byte) []byte {
		b := binary.LittleEndian.AppendUint32(nil, k)
		b = binary.LittleEndian.AppendUint64(b, m)
		b = append(b, body...)
		return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b))
	}
	realBody := good[headerLen : len(good)-crcLen]
	cases := []struct {
		name string
		data []byte
	}{
		{"k = 0", with(0, realM, realBody)},
		{"k too large", with(maxK+1, realM, realBody)},
		{"m = 0", with(7, 0, realBody)},
		{"m below the minimum", with(7, 32, realBody)},
		{"m not a multiple of 64", with(7, realM+1, realBody)},
		{"m larger than the data", with(7, realM+64, realBody)},
		{"m smaller than the data", with(7, realM-64, realBody)},
		{"huge m with a tiny body", with(7, 1<<62, make([]byte, 8))},
	}
	for _, c := range cases {
		if _, err := Unmarshal(c.data); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: err = %v, want ErrCorrupt", c.name, err)
		}
	}
}

// One flipped bit anywhere must be an error: it could turn a "maybe" into a "no".
func TestUnmarshalDetectsAnyFlippedBit(t *testing.T) {
	good := New(50, 10).Marshal()
	for i := range good {
		for bit := 0; bit < 8; bit++ {
			b := append([]byte(nil), good...)
			b[i] ^= 1 << bit
			if _, err := Unmarshal(b); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("flipping bit %d of byte %d was accepted", bit, i)
			}
		}
	}
}

func TestUnmarshalNeverPanicsOnGarbage(t *testing.T) {
	rnd := rand.New(rand.NewSource(1))
	for i := 0; i < 5000; i++ {
		b := make([]byte, rnd.Intn(80))
		rnd.Read(b)
		Unmarshal(b) // an error or a valid filter, never a panic
	}
}

// The writer feeds hashes, not keys. The bits must be identical either way.
func TestAddHashMatchesAdd(t *testing.T) {
	a, b := New(500, 10), New(500, 10)
	for i := 0; i < 500; i++ {
		k := []byte(fmt.Sprintf("key-%d", i))
		a.Add(k)
		b.AddHash(KeyHash(k))
	}
	if string(a.Marshal()) != string(b.Marshal()) {
		t.Fatal("AddHash(KeyHash(k)) must set exactly the bits Add(k) sets")
	}
}
