// Package page cuts a long listing into pages.
//
// A page is asked for by number and size, and the slice handed back is a window on
// the rows. Both ends of that window have to be pulled back inside the rows before
// the slice expression runs: clamping only the far end is not enough, because a
// page number past the end of the listing leaves the near end past the far end, and
// a slice whose low bound is above its high bound is not an empty slice, it is a
// panic. A page past the end of a listing is simply an empty page.
package page

import (
	"fmt"

	"zhuchang/internal/errs"
)

// Size limits.
const (
	// DefaultSize is the page size used when none is asked for.
	DefaultSize = 20
	// MaxSize is the largest page the ledger will cut.
	MaxSize = 200
)

// Ask is a request for one page.
type Ask struct {
	// Number is the page wanted, counted from one.
	Number int
	// Size is how many rows a page holds.
	Size int
}

// Fit checks a request over and fills in what was left out.
func (a Ask) Fit() (Ask, error) {
	out := a
	if out.Number == 0 {
		out.Number = 1
	}
	if out.Size == 0 {
		out.Size = DefaultSize
	}
	if out.Number < 1 {
		return Ask{}, errs.New(errs.CodeBadRequest, "page %d is not a page", a.Number)
	}
	if out.Size < 1 {
		return Ask{}, errs.New(errs.CodeBadRequest, "a page of %d row(s) is not a page", a.Size)
	}
	if out.Size > MaxSize {
		return Ask{}, errs.New(errs.CodeBadRequest,
			"a page of %d row(s) is over the limit of %d", a.Size, MaxSize)
	}
	return out, nil
}

// Offset is how many rows come before the page.
func (a Ask) Offset() int {
	return (a.Number - 1) * a.Size
}

// Cut is what one page came out as.
type Cut struct {
	// Number is the page cut, counted from one.
	Number int `json:"number"`
	// Size is how many rows a page holds.
	Size int `json:"size"`
	// Rows is how many rows this page actually holds.
	Rows int `json:"rows"`
	// Total is how many rows the whole listing holds.
	Total int `json:"total"`
	// Pages is how many pages the listing cuts into.
	Pages int `json:"pages"`
	// First and Last are the row numbers this page covers, counted from one;
	// both are zero on an empty page.
	First int `json:"first"`
	// Last is the last row number this page covers.
	Last int `json:"last"`
	// More says another page follows this one.
	More bool `json:"more"`
}

// Empty reports whether the page holds nothing.
func (c Cut) Empty() bool {
	return c.Rows == 0
}

// pages is how many pages a listing of n rows cuts into at this size.
func pages(total, size int) int {
	if total <= 0 || size <= 0 {
		return 0
	}
	return (total + size - 1) / size
}

// bounds works out the window a page covers over a listing of n rows.
//
// Both ends are pulled back inside the listing, so a page past the end of the
// listing comes back as an empty window rather than a pair of bounds the slice
// expression cannot take.
func bounds(total int, ask Ask) (int, int) {
	from := ask.Offset()
	if from > total {
		from = total
	}
	to := from + ask.Size
	if to > total {
		to = total
	}
	return from, to
}

// Of cuts one page out of a run of rows.
func Of[T any](rows []T, ask Ask) ([]T, Cut, error) {
	fit, err := ask.Fit()
	if err != nil {
		return nil, Cut{}, err
	}
	total := len(rows)
	from, to := bounds(total, fit)
	window := rows[from:to]

	out := Cut{
		Number: fit.Number,
		Size:   fit.Size,
		Rows:   len(window),
		Total:  total,
		Pages:  pages(total, fit.Size),
	}
	if out.Rows > 0 {
		out.First = from + 1
		out.Last = to
	}
	out.More = to < total
	return window, out, nil
}

// Line prints the page's shape the way every listing prints it.
func (c Cut) Line() string {
	if c.Empty() {
		return fmt.Sprintf("第 %d 页，本页 0 条，共 %d 条、%d 页", c.Number, c.Total, c.Pages)
	}
	return fmt.Sprintf("第 %d 页，本页 %d 条（第 %d~%d 条），共 %d 条、%d 页",
		c.Number, c.Rows, c.First, c.Last, c.Total, c.Pages)
}
