package scope_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/scope"
)

// span is a run of days around the demonstration instant.
func span() scope.Span {
	now := model.At(2026, 8, 16, 16, 0)
	to := model.StartOfDay(now).AddDate(0, 0, 1)
	return scope.Span{From: to.AddDate(0, 0, -30), To: to}
}

// TestLiveTermsComeBackUsable is the plain statement of what building the terms of a
// query promises: the context handed back is still live, so the work can be done
// through it.
func TestLiveTermsComeBackUsable(t *testing.T) {
	ctx, cancel, err := scope.Of(context.Background(), "B-04", span(), "console", true)
	if err != nil {
		t.Fatalf("build the terms: %v", err)
	}
	defer cancel()

	if err := ctx.Err(); err != nil {
		t.Fatalf("the context handed back is already over: %v: "+
			"the cancel function belongs to whoever does the work, not to the builder", err)
	}
	select {
	case <-ctx.Done():
		t.Fatal("the context handed back is already done")
	default:
	}

	held, err := scope.Read(ctx)
	if err != nil {
		t.Fatalf("read the terms back: %v", err)
	}
	if held.BarnID != "B-04" {
		t.Errorf("the terms are for barn %q, want B-04", held.BarnID)
	}
	if held.Actor != "console" {
		t.Errorf("the terms say %q is asking, want console", held.Actor)
	}
	if !held.Raw {
		t.Error("the terms do not allow raw rows")
	}
}

func TestLiveDeadlineIsInTheFuture(t *testing.T) {
	ctx, cancel, err := scope.Of(context.Background(), "", span(), "console", false)
	if err != nil {
		t.Fatalf("build the terms: %v", err)
	}
	defer cancel()

	due, ok := ctx.Deadline()
	if !ok {
		t.Fatal("the context carries no deadline")
	}
	if !due.After(time.Now()) {
		t.Errorf("the deadline is %s, which is already past", due)
	}
	if left := time.Until(due); left > scope.Window {
		t.Errorf("the deadline is %s away, want at most %s", left, scope.Window)
	}
}

func TestLiveOverManyBuilds(t *testing.T) {
	// Twelve builds in a row: none of them may hand back a context that is already
	// over.
	for i := 0; i < 12; i++ {
		ctx, cancel, err := scope.Of(context.Background(), "", span(), "console", true)
		if err != nil {
			t.Fatalf("build %d: %v", i+1, err)
		}
		if err := ctx.Err(); err != nil {
			cancel()
			t.Fatalf("build %d handed back a context that is already over: %v", i+1, err)
		}
		if _, err := scope.Read(ctx); err != nil {
			cancel()
			t.Fatalf("build %d: read the terms back: %v", i+1, err)
		}
		cancel()
	}
}

func TestLiveWorkDoneThroughTheContext(t *testing.T) {
	// The shape every caller uses: build the terms, defer the cancel, then do the
	// work. The work must not be refused.
	done := func() error {
		ctx, cancel, err := scope.Of(context.Background(), "B-01", span(), "console", true)
		if err != nil {
			return err
		}
		defer cancel()
		for i := 0; i < 5; i++ {
			if _, err := scope.Read(ctx); err != nil {
				return err
			}
		}
		return nil
	}
	if err := done(); err != nil {
		t.Fatalf("do the work through the terms: %v", err)
	}
}

func TestLiveNarrowAndBarn(t *testing.T) {
	ctx, cancel, err := scope.Of(context.Background(), "", span(), "console", true)
	if err != nil {
		t.Fatalf("build the terms: %v", err)
	}
	defer cancel()

	narrow := span()
	narrow.From = narrow.To.AddDate(0, 0, -7)
	tighter, err := scope.Narrow(ctx, narrow)
	if err != nil {
		t.Fatalf("narrow the span: %v", err)
	}
	held, err := scope.Read(tighter)
	if err != nil {
		t.Fatalf("read the narrowed terms: %v", err)
	}
	if got := held.Span.Days(); got != 7 {
		t.Errorf("the narrowed span covers %d day(s), want 7", got)
	}

	barn, err := scope.Barn(ctx, "B-03")
	if err != nil {
		t.Fatalf("narrow to a barn: %v", err)
	}
	held, err = scope.Read(barn)
	if err != nil {
		t.Fatalf("read the barn terms: %v", err)
	}
	if held.BarnID != "B-03" {
		t.Errorf("the terms are for barn %q, want B-03", held.BarnID)
	}
}

func TestLiveCarries(t *testing.T) {
	ctx, cancel, err := scope.Of(context.Background(), "", span(), "console", true)
	if err != nil {
		t.Fatalf("build the terms: %v", err)
	}
	defer cancel()
	if !scope.Carries(ctx) {
		t.Error("the context handed back does not carry usable terms")
	}
	if scope.Carries(context.Background()) {
		t.Error("a bare context is reported to carry terms")
	}
}

func TestLiveCancelReallyStops(t *testing.T) {
	// The cancel function has to work when the caller calls it, and only then.
	ctx, cancel, err := scope.Of(context.Background(), "", span(), "console", true)
	if err != nil {
		t.Fatalf("build the terms: %v", err)
	}
	if _, err := scope.Read(ctx); err != nil {
		cancel()
		t.Fatalf("read the terms before cancelling: %v", err)
	}
	cancel()
	if _, err := scope.Read(ctx); err == nil {
		t.Error("the terms were still readable after the caller cancelled")
	} else if code := errs.CodeOf(err); code != errs.CodeNoScope {
		t.Errorf("reading cancelled terms failed with code %q, want NO_SCOPE", code)
	}
}

func TestLiveCancelOfTheParentStops(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	ctx, cancel, err := scope.Of(parent, "", span(), "console", true)
	if err != nil {
		stop()
		t.Fatalf("build the terms: %v", err)
	}
	defer cancel()
	if _, err := scope.Read(ctx); err != nil {
		stop()
		t.Fatalf("read the terms: %v", err)
	}
	stop()
	if _, err := scope.Read(ctx); err == nil {
		t.Error("the terms were still readable after the parent was cancelled")
	} else if !errors.Is(err, errs.ErrNoScope) {
		t.Errorf("reading terms under a cancelled parent gave %v", err)
	}
}

func TestLiveRefusals(t *testing.T) {
	if _, _, err := scope.Of(context.Background(), "", span(), "", true); err == nil {
		t.Error("terms with nobody asking were accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoScope {
		t.Errorf("the failure carries code %q, want NO_SCOPE", code)
	}

	bad := scope.Span{}
	if _, _, err := scope.Of(context.Background(), "", bad, "console", true); err == nil {
		t.Error("terms with no span were accepted")
	}

	back := span()
	back.From, back.To = back.To, back.From
	if _, _, err := scope.Of(context.Background(), "", back, "console", true); err == nil {
		t.Error("terms with a span that runs backwards were accepted")
	}

	if _, err := scope.Read(context.Background()); err == nil {
		t.Error("a bare context was read as carrying terms")
	}
	if _, err := scope.Read(nil); err == nil {
		t.Error("no context at all was read as carrying terms")
	}
}

func TestLiveWithNeedsNoDeadline(t *testing.T) {
	// Terms put on a context by hand carry no deadline and stay readable.
	ctx := scope.With(context.Background(), scope.Terms{
		BarnID: "B-02", Span: span(), Actor: "test", Raw: true,
	})
	if _, ok := ctx.Deadline(); ok {
		t.Error("terms put on by hand brought a deadline with them")
	}
	held, err := scope.Read(ctx)
	if err != nil {
		t.Fatalf("read terms put on by hand: %v", err)
	}
	if held.BarnID != "B-02" {
		t.Errorf("the terms are for barn %q, want B-02", held.BarnID)
	}
}

func TestLiveSpanHelpers(t *testing.T) {
	s := span()
	if got := s.Days(); got != 30 {
		t.Errorf("the span covers %d day(s), want 30", got)
	}
	if !s.Holds(model.At(2026, 8, 16, 12, 0)) {
		t.Error("the span does not hold an instant inside it")
	}
	if s.Holds(model.At(2026, 8, 17, 0, 0)) {
		t.Error("the span holds its own end")
	}
	if s.Holds(model.At(2026, 7, 1, 0, 0)) {
		t.Error("the span holds an instant before it")
	}
	if got := s.Label(); got != "2026-07-18~2026-08-17" {
		t.Errorf("the span reads %q", got)
	}
}
