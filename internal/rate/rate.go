// Package rate works the farm's ratios out in whole per mille, so a survival rate,
// a stocking rate and a feed to gain ratio all come out of one place.
//
// Every ratio here is a part measured against a whole, and the answer is scaled to
// per mille before the division happens. The order matters: dividing first throws
// away everything below the whole, so a part smaller than the whole comes out as
// nothing at all and a part a little over the whole comes out as a flat multiple of
// a thousand. Scaling first and dividing once, with the remainder rounded half up,
// is what keeps a survival rate of 967 per mille from reading as zero.
package rate

import (
	"sort"

	"zhuchang/internal/errs"
)

// Scale is what a whole is worth: a ratio of one comes back as 1000.
const Scale = 1000

// Of works a part out against a whole, in per mille, rounded half up.
//
// The part is scaled by a thousand before the division, so the answer keeps three
// digits of the ratio instead of throwing them away.
func Of(part, whole int64) (int64, error) {
	if whole == 0 {
		return 0, errs.New(errs.CodeNoRows, "a ratio against a whole of zero")
	}
	if whole < 0 {
		return 0, errs.New(errs.CodeBadRequest, "a ratio against a whole of %d", whole)
	}
	scaled := part * Scale
	if scaled < 0 {
		return -((-scaled*2 + whole) / (whole * 2)), nil
	}
	return (scaled*2 + whole) / (whole * 2), nil
}

// Must works a part out against a whole and hands back zero when it cannot.
func Must(part, whole int64) int64 {
	out, err := Of(part, whole)
	if err != nil {
		return 0
	}
	return out
}

// OfCounts works a ratio out over two head counts.
func OfCounts(part, whole int) (int64, error) {
	return Of(int64(part), int64(whole))
}

// MustCounts works a ratio out over two head counts and hands back zero when it
// cannot.
func MustCounts(part, whole int) int64 {
	return Must(int64(part), int64(whole))
}

// Complement is what is left of a whole once a part is taken off it.
func Complement(permille int64) int64 {
	return Scale - permille
}

// Sum adds per mille figures up.
func Sum(permilles []int64) int64 {
	var out int64
	for _, one := range permilles {
		out += one
	}
	return out
}

// Mean is the average of a run of per mille figures, rounded half up.
func Mean(permilles []int64) (int64, error) {
	if len(permilles) == 0 {
		return 0, errs.New(errs.CodeNoRows, "the average of no figures")
	}
	return Of(Sum(permilles), int64(len(permilles))*Scale)
}

// Spread is the distance between the largest and the smallest figure.
func Spread(permilles []int64) (int64, error) {
	if len(permilles) == 0 {
		return 0, errs.New(errs.CodeNoRows, "the spread of no figures")
	}
	ordered := make([]int64, len(permilles))
	copy(ordered, permilles)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	return ordered[len(ordered)-1] - ordered[0], nil
}

// Band says which band a per mille figure falls in.
type Band string

// The bands a rate falls in.
const (
	// BandPoor is under 900 per mille.
	BandPoor Band = "差"
	// BandFair is 900 up to 950 per mille.
	BandFair Band = "一般"
	// BandGood is 950 up to 980 per mille.
	BandGood Band = "良"
	// BandFine is 980 per mille and over.
	BandFine Band = "优"
)

// BandOf says which band a per mille figure falls in.
func BandOf(permille int64) Band {
	switch {
	case permille < 900:
		return BandPoor
	case permille < 950:
		return BandFair
	case permille < 980:
		return BandGood
	default:
		return BandFine
	}
}

// Bands hands back every band, worst first.
func Bands() []Band {
	return []Band{BandPoor, BandFair, BandGood, BandFine}
}
