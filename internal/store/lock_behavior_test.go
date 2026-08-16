package store_test

import (
	"fmt"
	"testing"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/store"
)

// promptly is how long any single call on the books may take. Everything here is in
// memory, so a call that has not come back in this long is not slow, it is stuck.
const promptly = 3 * time.Second

// mustReturn runs one call on the books and fails the test if it does not come back.
//
// Every write is checked this way: a write on in memory books is a handful of map
// operations, so waiting whole seconds for one means it is never coming back, and a
// test that simply waits would hang the whole run instead of saying so.
func mustReturn(t *testing.T, what string, call func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(promptly):
		t.Fatalf("%s did not come back within %s: the call is stuck, not slow", what, promptly)
		return nil
	}
}

// farm builds a small farm of its own, so a call that never comes back cannot hold a
// lock the other tests need.
func farm(t *testing.T) *store.Store {
	t.Helper()
	st := store.New(model.At(2026, 8, 16, 16, 0))
	if err := st.PutBarn(model.Barn{
		ID: "B-01", Name: "一号舍", Kind: model.KindGestation, Pens: 3, Capacity: 90,
	}); err != nil {
		t.Fatalf("put a barn: %v", err)
	}
	for _, pen := range []model.Pen{
		{ID: "P-101", BarnID: "B-01", Name: "一栏", Capacity: 6},
		{ID: "P-102", BarnID: "B-01", Name: "二栏", Capacity: 4},
		{ID: "P-103", BarnID: "B-01", Name: "三栏", Capacity: 1},
	} {
		if err := st.PutPen(pen); err != nil {
			t.Fatalf("put %s: %v", pen.ID, err)
		}
	}
	for _, one := range []model.Sow{
		{ID: "S-001", PenID: "P-101", Parity: 2, Stage: model.StageEmpty,
			BornAt: model.Day(2026, 1, 8)},
		{ID: "S-002", PenID: "P-101", Parity: 3, Stage: model.StageEmpty,
			BornAt: model.Day(2026, 2, 2)},
		{ID: "S-003", PenID: "P-103", Parity: 1, Stage: model.StageEmpty,
			BornAt: model.Day(2026, 3, 3)},
	} {
		if err := st.PutSow(one); err != nil {
			t.Fatalf("put %s: %v", one.ID, err)
		}
	}
	if err := st.PutBatch(model.Batch{
		ID: "L-01", PenID: "P-102", InAt: model.Day(2026, 7, 1), InHead: 3, Head: 3,
		InWeightG: 90000, WeightG: 150000, WeighedAt: model.Day(2026, 8, 15),
	}); err != nil {
		t.Fatalf("put a batch: %v", err)
	}
	return st
}

// TestLockMoveASowComesBack is the plain statement of what a move promises: it comes
// back, and the sow is in the other pen afterwards.
func TestLockMoveASowComesBack(t *testing.T) {
	st := farm(t)

	err := mustReturn(t, "moving S-001 to P-102", func() error {
		return st.MoveSow("S-001", "P-102")
	})
	if err != nil {
		t.Fatalf("move S-001 to P-102: %v", err)
	}

	one, err := st.Sow("S-001")
	if err != nil {
		t.Fatalf("read S-001 back: %v", err)
	}
	if one.PenID != "P-102" {
		t.Errorf("S-001 stands in %q, want P-102", one.PenID)
	}
	if got := st.HeadInPen("P-101"); got != 1 {
		t.Errorf("P-101 holds %d head, want 1", got)
	}
	if got := st.HeadInPen("P-102"); got != 4 {
		t.Errorf("P-102 holds %d head, want 4", got)
	}
}

func TestLockMoveABatchComesBack(t *testing.T) {
	st := farm(t)

	err := mustReturn(t, "moving L-01 to P-101", func() error {
		return st.MoveBatch("L-01", "P-101")
	})
	if err != nil {
		t.Fatalf("move L-01 to P-101: %v", err)
	}
	one, err := st.Batch("L-01")
	if err != nil {
		t.Fatalf("read L-01 back: %v", err)
	}
	if one.PenID != "P-101" {
		t.Errorf("L-01 stands in %q, want P-101", one.PenID)
	}
}

func TestLockMoveOneAfterAnother(t *testing.T) {
	// Twelve moves in a row on the same books: every one of them has to come back.
	st := farm(t)
	pens := []string{"P-102", "P-101"}
	for i := 0; i < 12; i++ {
		to := pens[i%2]
		err := mustReturn(t, fmt.Sprintf("move %d of S-001 to %s", i+1, to), func() error {
			return st.MoveSow("S-001", to)
		})
		if err != nil {
			t.Fatalf("move %d: %v", i+1, err)
		}
	}
	one, err := st.Sow("S-001")
	if err != nil {
		t.Fatalf("read S-001 back: %v", err)
	}
	if one.PenID != "P-101" {
		t.Errorf("after twelve moves S-001 stands in %q, want P-101", one.PenID)
	}
}

func TestLockMoveIntoTheSamePen(t *testing.T) {
	st := farm(t)
	err := mustReturn(t, "moving S-001 into the pen it is already in", func() error {
		return st.MoveSow("S-001", "P-101")
	})
	if err != nil {
		t.Fatalf("move S-001 into P-101 again: %v", err)
	}
	if got := st.HeadInPen("P-101"); got != 2 {
		t.Errorf("P-101 holds %d head, want 2", got)
	}
}

func TestLockMoveRefusals(t *testing.T) {
	st := farm(t)

	err := mustReturn(t, "moving a sow that is not on the books", func() error {
		return st.MoveSow("S-999", "P-102")
	})
	if err == nil {
		t.Error("moving a sow that is not on the books was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}

	err = mustReturn(t, "moving a sow into a pen that is not on the books", func() error {
		return st.MoveSow("S-001", "P-999")
	})
	if err == nil {
		t.Error("moving a sow into a pen that is not on the books was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}

	err = mustReturn(t, "moving a sow into a full pen", func() error {
		return st.MoveSow("S-001", "P-103")
	})
	if err == nil {
		t.Error("moving a sow into a full pen was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeFull {
		t.Errorf("the failure carries code %q, want FULL", code)
	}

	err = mustReturn(t, "moving a batch into a pen with too little room", func() error {
		return st.MoveBatch("L-01", "P-103")
	})
	if err == nil {
		t.Error("moving a batch into a pen with too little room was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeFull {
		t.Errorf("the failure carries code %q, want FULL", code)
	}
}

func TestLockMoveAfterACull(t *testing.T) {
	st := farm(t)
	one, err := st.Sow("S-003")
	if err != nil {
		t.Fatalf("read S-003: %v", err)
	}
	one.Stage = model.StageCulled
	one.PenID = ""
	if err := st.PutSow(one); err != nil {
		t.Fatalf("cull S-003: %v", err)
	}
	err = mustReturn(t, "moving a culled sow", func() error {
		return st.MoveSow("S-003", "P-101")
	})
	if err == nil {
		t.Error("moving a culled sow was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
}

func TestLockReadsAndWritesInterleave(t *testing.T) {
	// Reads and writes taking turns on the same books: none of them may get stuck.
	st := farm(t)
	for i := 0; i < 8; i++ {
		if got := st.HeadInPen("P-101"); got < 0 {
			t.Fatalf("P-101 holds %d head", got)
		}
		if _, err := st.RoomInPen("P-102"); err != nil {
			t.Fatalf("read the room in P-102: %v", err)
		}
		to := "P-102"
		if i%2 == 1 {
			to = "P-101"
		}
		err := mustReturn(t, fmt.Sprintf("interleaved move %d", i+1), func() error {
			return st.MoveSow("S-002", to)
		})
		if err != nil {
			t.Fatalf("interleaved move %d: %v", i+1, err)
		}
		if _, err := st.Sow("S-002"); err != nil {
			t.Fatalf("read S-002 back: %v", err)
		}
	}
}

func TestLockManyMovesAtOnce(t *testing.T) {
	// Eight movers going at the same books at once, all through the exported call:
	// the whole run has to finish.
	st := farm(t)
	done := make(chan error, 8)
	for i := 0; i < 8; i++ {
		to := "P-102"
		if i%2 == 1 {
			to = "P-101"
		}
		go func(to string) { done <- st.MoveSow("S-001", to) }(to)
	}
	for i := 0; i < 8; i++ {
		select {
		case err := <-done:
			if err != nil && errs.CodeOf(err) != errs.CodeFull {
				t.Fatalf("mover %d: %v", i+1, err)
			}
		case <-time.After(promptly):
			t.Fatalf("only %d of 8 movers came back within %s", i, promptly)
		}
	}
	one, err := st.Sow("S-001")
	if err != nil {
		t.Fatalf("read S-001 back: %v", err)
	}
	if one.PenID != "P-101" && one.PenID != "P-102" {
		t.Errorf("S-001 stands in %q", one.PenID)
	}
}

func TestLockCountsStillRead(t *testing.T) {
	st := farm(t)
	err := mustReturn(t, "moving S-001 to P-102", func() error {
		return st.MoveSow("S-001", "P-102")
	})
	if err != nil {
		t.Fatalf("move S-001: %v", err)
	}
	counts := st.Counts()
	if counts.Sows != 3 || counts.Pens != 3 || counts.Batches != 1 {
		t.Errorf("the books hold %d sow(s), %d pen(s), %d batch(es), want 3 / 3 / 1",
			counts.Sows, counts.Pens, counts.Batches)
	}
	if got := st.BarnOfPen("P-102"); got != "B-01" {
		t.Errorf("P-102 sits in %q, want B-01", got)
	}
}
