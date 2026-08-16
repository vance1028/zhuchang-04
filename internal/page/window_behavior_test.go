package page_test

import (
	"fmt"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/page"
)

// rows builds a run of n numbered rows.
func rows(n int) []string {
	out := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, fmt.Sprintf("r%02d", i))
	}
	return out
}

// TestWindowPastTheEndIsEmpty is the plain statement of what a page promises: a page
// number past the end of a listing comes back empty, it does not take the ledger
// down.
func TestWindowPastTheEndIsEmpty(t *testing.T) {
	all := rows(12)
	window, cut, err := page.Of(all, page.Ask{Number: 9, Size: 5})
	if err != nil {
		t.Fatalf("cut page 9 of a listing of 12: %v", err)
	}
	if len(window) != 0 {
		t.Errorf("page 9 holds %v, want nothing", window)
	}
	if !cut.Empty() {
		t.Error("page 9 does not report itself empty")
	}
	if cut.Rows != 0 {
		t.Errorf("page 9 reports %d row(s), want 0", cut.Rows)
	}
	if cut.Total != 12 {
		t.Errorf("the listing holds %d row(s), want 12", cut.Total)
	}
	if cut.Pages != 3 {
		t.Errorf("the listing cuts into %d page(s), want 3", cut.Pages)
	}
	if cut.First != 0 || cut.Last != 0 {
		t.Errorf("an empty page covers rows %d~%d, want 0~0", cut.First, cut.Last)
	}
	if cut.More {
		t.Error("page 9 says another page follows it")
	}
}

func TestWindowFarPastTheEnd(t *testing.T) {
	// Every page number from just past the end to a long way past it has to come
	// back empty.
	all := rows(12)
	for _, number := range []int{4, 5, 6, 9, 20, 100, 1000, 999999} {
		window, cut, err := page.Of(all, page.Ask{Number: number, Size: 5})
		if err != nil {
			t.Errorf("cut page %d: %v", number, err)
			continue
		}
		if len(window) != 0 {
			t.Errorf("page %d holds %v, want nothing", number, window)
		}
		if cut.Total != 12 {
			t.Errorf("page %d reports a listing of %d, want 12", number, cut.Total)
		}
	}
}

func TestWindowOfAnEmptyListing(t *testing.T) {
	for _, number := range []int{1, 2, 7} {
		window, cut, err := page.Of([]string{}, page.Ask{Number: number, Size: 5})
		if err != nil {
			t.Errorf("cut page %d of nothing: %v", number, err)
			continue
		}
		if len(window) != 0 {
			t.Errorf("page %d of nothing holds %v", number, window)
		}
		if cut.Total != 0 || cut.Pages != 0 {
			t.Errorf("page %d of nothing reports %d row(s) over %d page(s)",
				number, cut.Total, cut.Pages)
		}
	}
	window, _, err := page.Of[string](nil, page.Ask{Number: 3, Size: 4})
	if err != nil {
		t.Fatalf("cut page 3 of no rows at all: %v", err)
	}
	if len(window) != 0 {
		t.Errorf("page 3 of no rows at all holds %v", window)
	}
}

func TestWindowOfEveryPage(t *testing.T) {
	all := rows(12)
	want := [][]string{
		{"r01", "r02", "r03", "r04", "r05"},
		{"r06", "r07", "r08", "r09", "r10"},
		{"r11", "r12"},
	}
	for at, expected := range want {
		window, cut, err := page.Of(all, page.Ask{Number: at + 1, Size: 5})
		if err != nil {
			t.Fatalf("cut page %d: %v", at+1, err)
		}
		if len(window) != len(expected) {
			t.Fatalf("page %d holds %v, want %v", at+1, window, expected)
		}
		for i := range expected {
			if window[i] != expected[i] {
				t.Errorf("page %d row %d is %q, want %q", at+1, i+1, window[i], expected[i])
			}
		}
		if cut.Rows != len(expected) {
			t.Errorf("page %d reports %d row(s), want %d", at+1, cut.Rows, len(expected))
		}
	}
}

func TestWindowRowNumbers(t *testing.T) {
	all := rows(12)
	for _, c := range []struct {
		number int
		first  int
		last   int
		more   bool
	}{
		{1, 1, 5, true},
		{2, 6, 10, true},
		{3, 11, 12, false},
	} {
		_, cut, err := page.Of(all, page.Ask{Number: c.number, Size: 5})
		if err != nil {
			t.Fatalf("cut page %d: %v", c.number, err)
		}
		if cut.First != c.first || cut.Last != c.last || cut.More != c.more {
			t.Errorf("page %d covers rows %d~%d with more=%t, want %d~%d and %t",
				c.number, cut.First, cut.Last, cut.More, c.first, c.last, c.more)
		}
	}
}

func TestWindowOfEverySizeAndNumber(t *testing.T) {
	// Twelve rows, every page size from 1 to 13, every page number from 1 to 20:
	// none of these may take the ledger down, and the rows a page holds may never
	// run past the listing.
	all := rows(12)
	for size := 1; size <= 13; size++ {
		for number := 1; number <= 20; number++ {
			window, cut, err := page.Of(all, page.Ask{Number: number, Size: size})
			if err != nil {
				t.Fatalf("cut page %d at size %d: %v", number, size, err)
			}
			if len(window) > size {
				t.Errorf("page %d at size %d holds %d row(s)", number, size, len(window))
			}
			if cut.Last > 12 {
				t.Errorf("page %d at size %d runs to row %d", number, size, cut.Last)
			}
			if cut.Rows != len(window) {
				t.Errorf("page %d at size %d reports %d row(s) but holds %d",
					number, size, cut.Rows, len(window))
			}
		}
	}
}

func TestWindowDefaults(t *testing.T) {
	all := rows(12)
	window, cut, err := page.Of(all, page.Ask{})
	if err != nil {
		t.Fatalf("cut a page with nothing asked for: %v", err)
	}
	if len(window) != 12 {
		t.Errorf("the default page holds %d row(s), want 12", len(window))
	}
	if cut.Number != 1 || cut.Size != page.DefaultSize {
		t.Errorf("the default page is page %d of size %d, want 1 and %d",
			cut.Number, cut.Size, page.DefaultSize)
	}
}

func TestWindowRefusals(t *testing.T) {
	all := rows(12)
	for name, ask := range map[string]page.Ask{
		"a page below one": {Number: -1, Size: 5},
		"a page of -3":     {Number: 1, Size: -3},
		"a page over the limit": {
			Number: 1, Size: page.MaxSize + 1,
		},
	} {
		_, _, err := page.Of(all, ask)
		if err == nil {
			t.Errorf("%s was accepted", name)
			continue
		}
		if code := errs.CodeOf(err); code != errs.CodeBadRequest {
			t.Errorf("%s failed with code %q, want BAD_REQUEST", name, code)
		}
	}
}

func TestWindowLine(t *testing.T) {
	all := rows(12)
	_, cut, err := page.Of(all, page.Ask{Number: 2, Size: 5})
	if err != nil {
		t.Fatalf("cut page 2: %v", err)
	}
	want := "第 2 页，本页 5 条（第 6~10 条），共 12 条、3 页"
	if got := cut.Line(); got != want {
		t.Errorf("the page line reads %q, want %q", got, want)
	}
	_, empty, err := page.Of(all, page.Ask{Number: 9, Size: 5})
	if err != nil {
		t.Fatalf("cut page 9: %v", err)
	}
	wantEmpty := "第 9 页，本页 0 条，共 12 条、3 页"
	if got := empty.Line(); got != wantEmpty {
		t.Errorf("the empty page line reads %q, want %q", got, wantEmpty)
	}
}

func TestWindowDoesNotTouchTheRows(t *testing.T) {
	all := rows(6)
	window, _, err := page.Of(all, page.Ask{Number: 1, Size: 3})
	if err != nil {
		t.Fatalf("cut page 1: %v", err)
	}
	if len(window) != 3 {
		t.Fatalf("page 1 holds %d row(s), want 3", len(window))
	}
	if all[0] != "r01" || all[5] != "r06" {
		t.Errorf("cutting a page changed the listing: %v", all)
	}
}

func TestWindowOffset(t *testing.T) {
	for _, c := range []struct {
		ask  page.Ask
		want int
	}{
		{page.Ask{Number: 1, Size: 5}, 0},
		{page.Ask{Number: 2, Size: 5}, 5},
		{page.Ask{Number: 9, Size: 5}, 40},
		{page.Ask{Number: 100, Size: 20}, 1980},
	} {
		if got := c.ask.Offset(); got != c.want {
			t.Errorf("page %d at size %d starts after %d row(s), want %d",
				c.ask.Number, c.ask.Size, got, c.want)
		}
	}
}
