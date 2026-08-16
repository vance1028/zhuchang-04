package health_test

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/health"
)

// TestFileAFailureFromAnotherLayer is the plain statement of what filing a failure
// promises: a failure that carries no fault of the ledger's own is filed under
// INTERNAL, not read as if it did.
func TestFileAFailureFromAnotherLayer(t *testing.T) {
	for name, err := range map[string]error{
		"a plain error":        errors.New("the scale would not read"),
		"a formatted error":    fmt.Errorf("batch %s weighs %d g", "L-2601", -1),
		"an os error":          os.ErrNotExist,
		"a wrapped os error":   fmt.Errorf("open the book: %w", os.ErrPermission),
		"an error with no way": errors.New(""),
	} {
		filed := health.File(err)
		if filed.Ours {
			t.Errorf("%s was filed as one of ours", name)
		}
		if filed.Code != errs.CodeInternal {
			t.Errorf("%s was filed under %q, want INTERNAL", name, filed.Code)
		}
		if filed.What != err.Error() {
			t.Errorf("%s was filed as %q, want %q", name, filed.What, err.Error())
		}
	}
}

func TestFileOurOwnFailures(t *testing.T) {
	for _, code := range errs.Codes() {
		err := errs.New(code, "something about %s", code)
		filed := health.File(err)
		if !filed.Ours {
			t.Errorf("a %s failure was not filed as one of ours", code)
		}
		if filed.Code != code {
			t.Errorf("a %s failure was filed under %q", code, filed.Code)
		}
	}
}

func TestFileAWrappedFailureOfOurs(t *testing.T) {
	deep := errors.New("the scale would not read")
	err := errs.Wrap(errs.CodeWithdrawal, deep, "batch %s", "L-2605")
	filed := health.File(err)
	if !filed.Ours {
		t.Error("a wrapped failure of ours was not filed as one of ours")
	}
	if filed.Code != errs.CodeWithdrawal {
		t.Errorf("a wrapped failure of ours was filed under %q, want WITHDRAWAL", filed.Code)
	}
}

func TestFileAFailureOfOursUnderneathSomethingElse(t *testing.T) {
	// A fault of ours wrapped by a plain error is still ours: the chain has to be
	// walked, and what comes back has to be looked at before it is read.
	inner := errs.New(errs.CodeFull, "pen P-101 has no room left")
	outer := fmt.Errorf("move the sow: %w", inner)
	filed := health.File(outer)
	if !filed.Ours {
		t.Error("a fault of ours under a plain error was not found")
	}
	if filed.Code != errs.CodeFull {
		t.Errorf("it was filed under %q, want FULL", filed.Code)
	}
}

func TestFileNothing(t *testing.T) {
	filed := health.File(nil)
	if filed.Ours {
		t.Error("no failure at all was filed as one of ours")
	}
	if filed.Code != "" {
		t.Errorf("no failure at all was filed under %q, want nothing", filed.Code)
	}
	if filed.What != "" {
		t.Errorf("no failure at all was filed as %q", filed.What)
	}
}

func TestFileOverAMixedPile(t *testing.T) {
	// A pile of failures from every layer: filing must get through the whole pile.
	pile := []error{
		errs.New(errs.CodeWithdrawal, "one"),
		errors.New("two"),
		errs.Wrap(errs.CodeNotFound, os.ErrNotExist, "three"),
		fmt.Errorf("four: %w", os.ErrClosed),
		errs.New(errs.CodeFull, "five"),
		errors.New("six"),
	}
	ours, theirs := 0, 0
	for at, err := range pile {
		filed := health.File(err)
		if filed.Code == "" {
			t.Errorf("failure %d was filed under nothing", at+1)
		}
		if filed.Ours {
			ours++
		} else {
			theirs++
		}
	}
	if ours != 3 {
		t.Errorf("%d of the pile were ours, want 3", ours)
	}
	if theirs != 3 {
		t.Errorf("%d of the pile came from elsewhere, want 3", theirs)
	}
}

func TestFileOverManyRuns(t *testing.T) {
	// Twelve failings from another layer in a row: none of them may take the ledger
	// down.
	for i := 0; i < 12; i++ {
		err := fmt.Errorf("reading %d: %w", i, os.ErrNotExist)
		filed := health.File(err)
		if filed.Ours {
			t.Fatalf("run %d filed a failure from elsewhere as one of ours", i+1)
		}
		if filed.Code != errs.CodeInternal {
			t.Fatalf("run %d filed it under %q", i+1, filed.Code)
		}
	}
}

func TestFileMatchesTheHelper(t *testing.T) {
	// Filing has to agree with the helper it is built on: what the helper says was
	// not there must never be read.
	for _, err := range []error{
		errors.New("plain"),
		fmt.Errorf("wrapped: %w", os.ErrNotExist),
		errs.New(errs.CodeNoRows, "ours"),
	} {
		fault, ok := errs.As(err)
		filed := health.File(err)
		if ok != filed.Ours {
			t.Errorf("the helper says ours=%t but filing says ours=%t for %v",
				ok, filed.Ours, err)
		}
		if !ok && fault != nil {
			t.Errorf("the helper reported nothing was there but handed back %v", fault)
		}
		if ok && fault == nil {
			t.Error("the helper reported a fault was there but handed back nothing")
		}
	}
}
