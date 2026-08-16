package rate_test

import (
	"fmt"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/rate"
)

// TestRatioKeepsTheDigitsBelowTheWhole is the plain statement of what a ratio
// promises: a part smaller than the whole is not nothing, it is a figure in per
// mille.
func TestRatioKeepsTheDigitsBelowTheWhole(t *testing.T) {
	for _, c := range []struct {
		part  int64
		whole int64
		want  int64
	}{
		{596, 620, 961},  // 成活率
		{494, 1176, 420}, // 占栏率
		{92, 100, 920},
		{86, 100, 860},
		{108, 120, 900},
		{1, 3, 333},
		{2, 3, 667},
		{1, 1000, 1},
		{1, 2000, 1},
		{1, 3000, 0},
		{0, 620, 0},
	} {
		got, err := rate.Of(c.part, c.whole)
		if err != nil {
			t.Errorf("Of(%d, %d): %v", c.part, c.whole, err)
			continue
		}
		if got != c.want {
			t.Errorf("Of(%d, %d) = %d, want %d: the part has to be scaled before the division, not after",
				c.part, c.whole, got, c.want)
		}
	}
}

func TestRatioOverAWhole(t *testing.T) {
	// A part larger than the whole keeps its digits too: a feed to gain ratio of
	// 3.418 is 3418 per mille, not 3000.
	for _, c := range []struct {
		part  int64
		whole int64
		want  int64
	}{
		{77220000, 22593000, 3418},
		{25800000, 9180000, 2810},
		{2520000, 1288000, 1957},
		{3720000, 2148000, 1732},
		{9100000, 3800000, 2395},
		{3, 2, 1500},
		{5, 4, 1250},
		{620, 620, 1000},
	} {
		got, err := rate.Of(c.part, c.whole)
		if err != nil {
			t.Errorf("Of(%d, %d): %v", c.part, c.whole, err)
			continue
		}
		if got != c.want {
			t.Errorf("Of(%d, %d) = %d, want %d", c.part, c.whole, got, c.want)
		}
	}
}

func TestRatioRoundsHalfUp(t *testing.T) {
	for _, c := range []struct {
		part  int64
		whole int64
		want  int64
	}{
		{1, 8, 125},
		{1, 16, 63},
		{3, 16, 188},
		{1, 1600, 1},
		{1, 2001, 0},
		{2, 2001, 1},
	} {
		got, err := rate.Of(c.part, c.whole)
		if err != nil {
			t.Errorf("Of(%d, %d): %v", c.part, c.whole, err)
			continue
		}
		if got != c.want {
			t.Errorf("Of(%d, %d) = %d, want %d", c.part, c.whole, got, c.want)
		}
	}
}

func TestRatioIsMonotonic(t *testing.T) {
	// A bigger part against the same whole is never a smaller figure, and every
	// part from 1 to 99 against 100 has to come out as its own figure rather than
	// collapsing onto zero.
	var last int64 = -1
	seen := map[int64]bool{}
	for part := int64(1); part < 100; part++ {
		got, err := rate.Of(part, 100)
		if err != nil {
			t.Fatalf("Of(%d, 100): %v", part, err)
		}
		if got < last {
			t.Errorf("Of(%d, 100) = %d, which is under the %d before it", part, got, last)
		}
		if got == 0 {
			t.Errorf("Of(%d, 100) = 0", part)
		}
		seen[got] = true
		last = got
	}
	if len(seen) != 99 {
		t.Errorf("the 99 parts gave %d distinct figure(s), want 99", len(seen))
	}
}

func TestRatioOfNegativeParts(t *testing.T) {
	for _, c := range []struct {
		part  int64
		whole int64
		want  int64
	}{
		{-1, 3, -333},
		{-2, 3, -667},
		{-596, 620, -961},
		{-1, 8, -125},
	} {
		got, err := rate.Of(c.part, c.whole)
		if err != nil {
			t.Errorf("Of(%d, %d): %v", c.part, c.whole, err)
			continue
		}
		if got != c.want {
			t.Errorf("Of(%d, %d) = %d, want %d", c.part, c.whole, got, c.want)
		}
	}
}

func TestRatioRefusals(t *testing.T) {
	if _, err := rate.Of(1, 0); err == nil {
		t.Error("a ratio against a whole of zero was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoRows {
		t.Errorf("the failure carries code %q, want NO_ROWS", code)
	}
	if _, err := rate.Of(1, -5); err == nil {
		t.Error("a ratio against a negative whole was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
	if got := rate.Must(1, 0); got != 0 {
		t.Errorf("Must against a whole of zero gave %d, want 0", got)
	}
}

func TestRatioOverCounts(t *testing.T) {
	got, err := rate.OfCounts(596, 620)
	if err != nil {
		t.Fatalf("OfCounts: %v", err)
	}
	if got != 961 {
		t.Errorf("OfCounts(596, 620) = %d, want 961", got)
	}
	if got := rate.MustCounts(494, 1176); got != 420 {
		t.Errorf("MustCounts(494, 1176) = %d, want 420", got)
	}
	if got := rate.MustCounts(0, 0); got != 0 {
		t.Errorf("MustCounts(0, 0) = %d, want 0", got)
	}
}

func TestRatioComplement(t *testing.T) {
	if got := rate.Complement(961); got != 39 {
		t.Errorf("Complement(961) = %d, want 39", got)
	}
	if got := rate.Complement(0); got != 1000 {
		t.Errorf("Complement(0) = %d, want 1000", got)
	}
}

func TestRatioMeanAndSpread(t *testing.T) {
	figures := []int64{961, 420, 920, 860}
	if got := rate.Sum(figures); got != 3161 {
		t.Errorf("Sum = %d, want 3161", got)
	}
	mean, err := rate.Mean(figures)
	if err != nil {
		t.Fatalf("Mean: %v", err)
	}
	if mean != 790 {
		t.Errorf("Mean = %d, want 790", mean)
	}
	spread, err := rate.Spread(figures)
	if err != nil {
		t.Fatalf("Spread: %v", err)
	}
	if spread != 541 {
		t.Errorf("Spread = %d, want 541", spread)
	}
	if _, err := rate.Mean(nil); err == nil {
		t.Error("the average of no figures was accepted")
	}
	if _, err := rate.Spread(nil); err == nil {
		t.Error("the spread of no figures was accepted")
	}
}

func TestRatioBands(t *testing.T) {
	for _, c := range []struct {
		permille int64
		want     rate.Band
	}{
		{0, rate.BandPoor},
		{899, rate.BandPoor},
		{900, rate.BandFair},
		{942, rate.BandFair},
		{949, rate.BandFair},
		{950, rate.BandGood},
		{961, rate.BandGood},
		{979, rate.BandGood},
		{980, rate.BandFine},
		{1000, rate.BandFine},
	} {
		if got := rate.BandOf(c.permille); got != c.want {
			t.Errorf("BandOf(%d) = %q, want %q", c.permille, got, c.want)
		}
	}
	if len(rate.Bands()) != 4 {
		t.Errorf("there are %d band(s), want 4", len(rate.Bands()))
	}
}

func TestRatioOfALongRun(t *testing.T) {
	// Twenty wholes, each with a part just under it: none of them may come out as
	// nothing, and none of them may come out as a flat thousand.
	for i := int64(1); i <= 20; i++ {
		whole := i * 100
		part := whole - i
		got, err := rate.Of(part, whole)
		if err != nil {
			t.Fatalf("Of(%d, %d): %v", part, whole, err)
		}
		if got == 0 {
			t.Errorf("Of(%d, %d) = 0", part, whole)
		}
		if got == rate.Scale {
			t.Errorf("Of(%d, %d) = %d, want under a whole", part, whole, got)
		}
		if want := int64(990); got != want {
			t.Errorf("Of(%d, %d) = %d, want %d", part, whole, got, want)
		}
	}
	_ = fmt.Sprint()
}
