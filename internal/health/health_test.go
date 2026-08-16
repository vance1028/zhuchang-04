package health_test

import (
	"context"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/health"
	"zhuchang/internal/model"
	"zhuchang/internal/scope"
	"zhuchang/internal/seed"
	"zhuchang/internal/store"
)

func loaded(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	return st
}

func scoped(t *testing.T, st *store.Store, barn string) context.Context {
	t.Helper()
	to := model.StartOfDay(st.Now()).AddDate(0, 0, 1)
	return scope.With(context.Background(), scope.Terms{
		BarnID: barn,
		Span:   scope.Span{From: to.AddDate(0, 0, -30), To: to},
		Actor:  "test",
		Raw:    true,
	})
}

func TestHoldsOnABatch(t *testing.T) {
	st := loaded(t)
	holds, err := health.New(st).Holds(scoped(t, st, ""), "L-2605")
	if err != nil {
		t.Fatalf("read the holds on L-2605: %v", err)
	}
	if len(holds) != 1 {
		t.Fatalf("L-2605 carries %d hold(s), want 1", len(holds))
	}
	if holds[0].Drug != "伊维菌素" {
		t.Errorf("the hold is for %q, want 伊维菌素", holds[0].Drug)
	}
	if got := model.DayLabel(holds[0].ClearAt); got != "2026-09-12" {
		t.Errorf("the hold clears on %s, want 2026-09-12", got)
	}
	if holds[0].DaysLeft != 27 {
		t.Errorf("the hold has %d day(s) to run, want 27", holds[0].DaysLeft)
	}
}

func TestNoHoldsOnAClearBatch(t *testing.T) {
	st := loaded(t)
	svc := health.New(st)
	holds, err := svc.Holds(scoped(t, st, ""), "L-2602")
	if err != nil {
		t.Fatalf("read the holds on L-2602: %v", err)
	}
	if len(holds) != 0 {
		t.Errorf("L-2602 carries %d hold(s), want none", len(holds))
	}
	if err := svc.Clear(scoped(t, st, ""), "L-2602"); err != nil {
		t.Errorf("L-2602 may not go to market: %v", err)
	}
}

func TestClearRefusesAHeldBatch(t *testing.T) {
	st := loaded(t)
	err := health.New(st).Clear(scoped(t, st, ""), "L-2604")
	if err == nil {
		t.Fatal("L-2604 was cleared for market while still inside a withdrawal period")
	}
	if code := errs.CodeOf(err); code != errs.CodeWithdrawal {
		t.Errorf("the failure carries code %q, want WITHDRAWAL", code)
	}
	if got := errs.StatusOf(err); got != 409 {
		t.Errorf("the failure would be answered with %d, want 409", got)
	}
}

func TestTheWholeSweep(t *testing.T) {
	st := loaded(t)
	swept, err := health.New(st).Sweep(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("sweep the medicine book: %v", err)
	}
	if swept.Looked != 7 {
		t.Errorf("the sweep looked at %d batch(es), want 7", swept.Looked)
	}
	if swept.Clear != 3 {
		t.Errorf("%d batch(es) may go to market, want 3", swept.Clear)
	}
	if swept.Total() != 4 {
		t.Errorf("the sweep found %d thing(s), want 4", swept.Total())
	}
	if swept.Kinds() != 2 {
		t.Errorf("the sweep found %d kind(s), want 2", swept.Kinds())
	}
	if len(swept.Findings) != 4 {
		t.Fatalf("the sweep noticed %d thing(s), want 4", len(swept.Findings))
	}

	want := []struct {
		code  errs.Code
		count int
	}{
		{errs.CodeWithdrawal, 3},
		{errs.CodeInternal, 1},
	}
	if len(swept.Buckets) != len(want) {
		t.Fatalf("the sweep holds %d bucket(s), want %d", len(swept.Buckets), len(want))
	}
	for i, w := range want {
		got := swept.Buckets[i]
		if got.Code != w.code || got.Count != w.count {
			t.Errorf("bucket %d is %s with %d, want %s with %d",
				i+1, got.Code, got.Count, w.code, w.count)
		}
	}
	// The batch with the data entry slip is the one filed under INTERNAL, and its
	// failure came up from another layer.
	if got := swept.Buckets[1].Where; len(got) != 1 || got[0] != "L-2607" {
		t.Errorf("the INTERNAL bucket holds %v, want [L-2607]", got)
	}
}

func TestSweepOfOneBarn(t *testing.T) {
	st := loaded(t)
	swept, err := health.New(st).Sweep(scoped(t, st, "B-04"))
	if err != nil {
		t.Fatalf("sweep B-04: %v", err)
	}
	if swept.Looked != 4 {
		t.Errorf("the sweep looked at %d batch(es) in B-04, want 4", swept.Looked)
	}
	if swept.Total() != 2 {
		t.Errorf("the sweep found %d thing(s) in B-04, want 2", swept.Total())
	}
	if swept.Kinds() != 1 {
		t.Errorf("the sweep found %d kind(s) in B-04, want 1", swept.Kinds())
	}
}

func TestTheWholeBook(t *testing.T) {
	st := loaded(t)
	svc := health.New(st)
	book, err := svc.Of(scoped(t, st, ""), "L-2601")
	if err != nil {
		t.Fatalf("read the book for L-2601: %v", err)
	}
	if len(book.Doses) != 2 {
		t.Errorf("L-2601 carries %d dose(s), want 2", len(book.Doses))
	}
	if book.Clear {
		t.Error("L-2601 is reported clear for market")
	}
	if got := model.DayLabel(book.ClearAt); got != "2026-08-26" {
		t.Errorf("L-2601 clears on %s, want 2026-08-26", got)
	}

	clear, err := svc.Of(scoped(t, st, ""), "L-2602")
	if err != nil {
		t.Fatalf("read the book for L-2602: %v", err)
	}
	if !clear.Clear {
		t.Error("L-2602 is not reported clear for market")
	}
	if !clear.ClearAt.IsZero() {
		t.Errorf("a clear batch carries a clearing day of %s", model.DayLabel(clear.ClearAt))
	}
}

func TestHealthRefusals(t *testing.T) {
	st := loaded(t)
	svc := health.New(st)
	if _, err := svc.Holds(context.Background(), "L-2601"); err == nil {
		t.Error("reading holds with no terms was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoScope {
		t.Errorf("the failure carries code %q, want NO_SCOPE", code)
	}
	if _, err := svc.Holds(scoped(t, st, ""), "L-9999"); err == nil {
		t.Error("reading holds on a batch that is not on the books was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}
	if _, err := svc.Sweep(context.Background()); err == nil {
		t.Error("sweeping with no terms was accepted")
	}
}
