package bloom

import "math"

const (
	minFPR  = 1e-12   // below this k would exceed maxK anyway and m grows without a useful gain
	maxFPR  = 0.5     // a filter that is wrong half the time is still a valid filter
	maxKeys = 1 << 32 // no real SSTable has more keys; keeps the float arithmetic below in range
)

// Params derives the filter size from the number of keys n and the target
// false-positive rate p, using the standard formulas:
//
//	m = ceil( -n * ln(p) / (ln 2)^2 )     number of bits, rounded UP
//	k = round( (m / n) * ln 2 )           hash positions, rounded to nearest
//
// m is rounded up because too few bits pushes the real rate above p. k is
// clamped to [1, maxK]: for very small p the formula wants dozens of hashes,
// and every Add and MayContain would pay for them.
//
// Params returns the formulas' exact numbers. It does NOT round m to a whole
// number of 64-bit words; the engine's constructor does that on top.
//
// Out-of-range input is clamped instead of rejected, so Params never panics:
// n below 1 counts as 1 and above maxKeys as maxKeys; p is forced into
// [minFPR, maxFPR], and a NaN p counts as minFPR.

func Params(n int, p float64) (m uint64, k uint32) {
	if n < 1 {
		n = 1
	}
	if n > maxKeys {
		n = maxKeys
	}
	switch {
	case math.IsNaN(p) || p < minFPR:
		p = minFPR
	case p > maxFPR:
		p = maxFPR
	}

	ln2 := math.Ln2
	mf := math.Ceil(-float64(n) * math.Log(p) / (ln2 * ln2))
	if mf < 1 {
		mf = 1
	}
	m = uint64(mf)

	kf := math.Round(float64(m) / float64(n) * ln2)
	switch {
	case kf < 1:
		k = 1
	case kf > maxK:
		k = maxK
	default:
		k = uint32(kf)
	}
	return m, k
}
