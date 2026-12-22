package bloom

import (
	"math"
	"testing"
)

// Vectors computed with the lesson's formulas.
func TestParamsLessonVectors(t *testing.T) {
	cases := []struct {
		n    int
		p    float64
		m    uint64
		k    uint32
		note string
	}{
		{1000, 0.01, 9586, 7, "the lesson's worked example"},
		{1000, 0.05, 6236, 4, ""},
		{10000, 0.001, 143776, 10, ""},
		{1, 0.01, 10, 7, "tiny n: the engine's 64-bit minimum is applied on top, not here"},
		{500, 0.1, 2397, 3, ""},
		{1_000_000, 0.01, 9_585_059, 7, ""},
		{100_000, 1e-9, 4_313_277, 30, "the formula gives 29.89, which rounds to exactly the cap"},
	}
	for _, c := range cases {
		m, k := Params(c.n, c.p)
		if m != c.m || k != c.k {
			t.Errorf("Params(%d, %g) = %d, %d; want %d, %d (%s)", c.n, c.p, m, k, c.m, c.k, c.note)
		}
	}
}

// -1000*ln(0.01)/ln(2)^2 is 9585.06. Rounding to nearest would give 9585 bits,
// which is too few; only ceil gives 9586.
func TestParamsRoundsMUp(t *testing.T) {
	if m, _ := Params(1000, 0.01); m != 9586 {
		t.Fatalf("m = %d, want 9586 (round up, not to nearest)", m)
	}
}

// For p = 1e-12 the formula alone says k = 40. The cap must hold.
func TestParamsCapsK(t *testing.T) {
	_, k := Params(1000, 1e-12)
	if k != maxK {
		t.Fatalf("k = %d, want the cap %d", k, maxK)
	}
	n, p := 1000, 1e-12
	uncapped := math.Round(-math.Log(p) / math.Ln2)
	if uncapped <= maxK {
		t.Fatalf("test is not exercising the cap: the formula gives k = %v", uncapped)
	}
	_ = n
}

// Out-of-range input must not panic and must behave like the nearest valid input.
func TestParamsClampsBadInput(t *testing.T) {
	same := func(name string, n1 int, p1 float64, n2 int, p2 float64) {
		m1, k1 := Params(n1, p1)
		m2, k2 := Params(n2, p2)
		if m1 != m2 || k1 != k2 || m1 < 1 || k1 < 1 || k1 > maxK {
			t.Errorf("%s: Params(%d, %g) = %d, %d but Params(%d, %g) = %d, %d", name, n1, p1, m1, k1, n2, p2, m2, k2)
		}
	}
	same("n = 0", 0, 0.01, 1, 0.01)
	same("negative n", -50, 0.01, 1, 0.01)
	same("huge n", math.MaxInt, 0.01, maxKeys, 0.01)
	same("p = 0", 1000, 0, 1000, minFPR)
	same("negative p", 1000, -3, 1000, minFPR)
	same("NaN p", 1000, math.NaN(), 1000, minFPR)
	same("p = 1", 1000, 1, 1000, maxFPR)
	same("p above 1", 1000, 7, 1000, maxFPR)
	same("p = +Inf", 1000, math.Inf(1), 1000, maxFPR)
	same("p = -Inf", 1000, math.Inf(-1), 1000, minFPR)
}

// A smaller target rate must never need fewer bits, and more keys never fewer bits.
func TestParamsGrowsWithStricterTargetsAndMoreKeys(t *testing.T) {
	ps := []float64{0.5, 0.1, 0.05, 0.01, 0.001, 1e-6, 1e-9, 1e-12}
	var prev uint64
	for _, p := range ps {
		m, _ := Params(10000, p)
		if m < prev {
			t.Fatalf("p=%g needs %d bits, fewer than the %d a looser target needed", p, m, prev)
		}
		prev = m
	}
	prev = 0
	for _, n := range []int{1, 10, 100, 1000, 100000, 10_000_000} {
		m, _ := Params(n, 0.01)
		if m <= prev {
			t.Fatalf("n=%d needs %d bits, not more than %d", n, m, prev)
		}
		prev = m
	}
}

// The derived m and k, put into the textbook false-positive formula, must land
// close to the target. This checks the formulas AND the rounding, for every
// case where k is not capped (a capped k trades accuracy for speed on purpose).
func TestParamsMeetTheTarget(t *testing.T) {
	for _, n := range []int{1, 10, 100, 1000, 100000} {
		for _, p := range []float64{0.5, 0.1, 0.05, 0.01, 0.001, 1e-5, 1e-9} {
			m, k := Params(n, p)
			if k == maxK {
				continue
			}
			got := math.Pow(1-math.Exp(-float64(k)*float64(n)/float64(m)), float64(k))
			if got > p*1.15 { // k is rounded to a whole number, which costs a little
				t.Errorf("n=%d p=%g: m=%d k=%d gives a theoretical rate of %g", n, p, m, k, got)
			}
		}
	}
}
