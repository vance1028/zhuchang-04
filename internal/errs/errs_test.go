package errs_test

import (
	"errors"
	"os"
	"testing"

	"zhuchang/internal/errs"
)

func TestCodesAndSentinels(t *testing.T) {
	codes := errs.Codes()
	if len(codes) != 7 {
		t.Fatalf("there are %d code(s), want 7", len(codes))
	}
	codes[0] = errs.Code("nonsense")
	if errs.Codes()[0] != errs.CodeBadRequest {
		t.Error("changing the list handed back changed the list itself")
	}
	for _, code := range errs.Codes() {
		if !errs.Known(code) {
			t.Errorf("%q is listed but not recognised", code)
		}
		err := errs.New(code, "something about %s", code)
		if got := errs.CodeOf(err); got != code {
			t.Errorf("CodeOf a %s failure gave %q", code, got)
		}
		if !errors.Is(err, errs.Sentinel(code)) {
			t.Errorf("a %s failure is not recognised by its own sentinel", code)
		}
	}
	if errs.Known(errs.Code("nonsense")) {
		t.Error("nonsense is recognised as a code")
	}
	if errs.CodeOf(errs.New(errs.Code("nonsense"), "x")) != errs.CodeInternal {
		t.Error("an unknown code did not become INTERNAL")
	}
}

func TestStatuses(t *testing.T) {
	for _, c := range []struct {
		code errs.Code
		want int
	}{
		{errs.CodeBadRequest, 400},
		{errs.CodeNotFound, 404},
		{errs.CodeNoScope, 403},
		{errs.CodeFull, 409},
		{errs.CodeWithdrawal, 409},
		{errs.CodeNoRows, 409},
		{errs.CodeInternal, 500},
	} {
		if got := errs.StatusOf(errs.New(c.code, "x")); got != c.want {
			t.Errorf("a %s failure is answered with %d, want %d", c.code, got, c.want)
		}
	}
	if got := errs.StatusOf(nil); got != 200 {
		t.Errorf("no failure is answered with %d, want 200", got)
	}
	if got := errs.StatusOf(errors.New("plain")); got != 500 {
		t.Errorf("a plain error is answered with %d, want 500", got)
	}
}

func TestChains(t *testing.T) {
	bottom := errors.New("the scale would not read")
	middle := errs.Wrap(errs.CodeNoRows, bottom, "weigh the batch")
	top := errs.Wrap(errs.CodeNoRows, middle, "work the card out")

	if got := errs.Depth(top); got != 3 {
		t.Errorf("the chain holds %d failure(s), want 3", got)
	}
	if got := errs.Deepest(top); got != bottom {
		t.Errorf("the bottom of the chain is %v", got)
	}
	if !errors.Is(top, bottom) {
		t.Error("the bottom of the chain is not reachable from the top")
	}
	if got := errs.CodeOf(top); got != errs.CodeNoRows {
		t.Errorf("the chain carries code %q, want NO_ROWS", got)
	}
	if errors.Unwrap(errs.Wrap(errs.CodeFull, nil, "bare")) != nil {
		t.Error("wrapping nothing left something underneath")
	}
}

func TestAsReportsWhetherAnythingWasThere(t *testing.T) {
	fault, ok := errs.As(errs.New(errs.CodeFull, "pen is full"))
	if !ok || fault == nil {
		t.Fatal("a fault of ours was not found")
	}
	if fault.Code != errs.CodeFull {
		t.Errorf("the fault carries code %q, want FULL", fault.Code)
	}
	for _, err := range []error{nil, errors.New("plain"), os.ErrNotExist} {
		fault, ok := errs.As(err)
		if ok {
			t.Errorf("%v was reported as one of ours", err)
		}
		if fault != nil {
			t.Errorf("%v was reported as not ours but handed back %v", err, fault)
		}
	}
}

func TestSameKindAndTally(t *testing.T) {
	a := errs.New(errs.CodeWithdrawal, "one")
	b := errs.Wrap(errs.CodeWithdrawal, os.ErrClosed, "another")
	c := errs.New(errs.CodeFull, "a third")
	if !errs.SameKind(a, b) {
		t.Error("two WITHDRAWAL failures are not reported the same kind")
	}
	if errs.SameKind(a, c) {
		t.Error("a WITHDRAWAL failure and a FULL one are reported the same kind")
	}

	tally := errs.NewTally()
	for i := 0; i < 3; i++ {
		tally.Add(errs.New(errs.CodeWithdrawal, "held %d", i))
	}
	tally.Add(errors.New("plain"))
	tally.Add(nil)
	if tally.Total() != 4 || tally.Kinds() != 2 {
		t.Errorf("the tally holds %d failure(s) of %d kind(s), want 4 and 2",
			tally.Total(), tally.Kinds())
	}
	want := []string{"WITHDRAWAL 3", "INTERNAL 1"}
	got := tally.Lines()
	if len(got) != len(want) {
		t.Fatalf("the tally reads %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("tally line %d is %q, want %q", i+1, got[i], want[i])
		}
	}
}

func TestGather(t *testing.T) {
	folded := errs.Gather("check the books over", []error{
		nil,
		errs.New(errs.CodeBadRequest, "one"),
		errs.New(errs.CodeBadRequest, "two"),
	})
	if folded == nil {
		t.Fatal("folding two failures gave nothing")
	}
	if got := errs.CodeOf(folded); got != errs.CodeBadRequest {
		t.Errorf("the folded failure carries code %q, want BAD_REQUEST", got)
	}
	if errs.Gather("nothing", []error{nil, nil}) != nil {
		t.Error("folding nothing gave a failure")
	}
	one := errs.Gather("one only", []error{errs.New(errs.CodeFull, "full")})
	if got := errs.CodeOf(one); got != errs.CodeFull {
		t.Errorf("folding one failure gave code %q, want FULL", got)
	}
}
