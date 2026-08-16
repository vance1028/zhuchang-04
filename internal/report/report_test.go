package report_test

import (
	"context"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/page"
	"zhuchang/internal/report"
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
		Span:   scope.Span{From: to.AddDate(0, 0, -60), To: to},
		Actor:  "test",
		Raw:    true,
	})
}

func TestOverview(t *testing.T) {
	st := loaded(t)
	o, err := report.New(st).Of(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("work the overview out: %v", err)
	}
	if o.Barns != 5 || o.Pens != 16 || o.Sows != 12 || o.Batches != 7 || o.Feeds != 5 {
		t.Errorf("the overview says %d / %d / %d / %d / %d, want 5 / 16 / 12 / 7 / 5",
			o.Barns, o.Pens, o.Sows, o.Batches, o.Feeds)
	}
	if o.Head != 554 || o.Capacity != 1176 {
		t.Errorf("the overview says %d head of %d, want 554 of 1176", o.Head, o.Capacity)
	}
	if o.FillPermille != 471 {
		t.Errorf("the overview says %d per mille full, want 471", o.FillPermille)
	}
	if o.Carrying != 5 || o.Nursing != 3 {
		t.Errorf("the overview says %d carrying and %d nursing, want 5 and 3",
			o.Carrying, o.Nursing)
	}
	if o.SurvivePermille != 965 {
		t.Errorf("the overview says %d per mille survive, want 965", o.SurvivePermille)
	}
	if o.FeedPerGain != 3391 {
		t.Errorf("the overview says a feed to gain of %d per mille, want 3391", o.FeedPerGain)
	}
	if o.AvgG != 59344 {
		t.Errorf("the overview says %d g a head, want 59344", o.AvgG)
	}
	if o.Holds != 4 || o.Ready != 3 {
		t.Errorf("the overview says %d held and %d ready, want 4 and 3", o.Holds, o.Ready)
	}
	if o.GrossCents != 23225595 {
		t.Errorf("the overview says %d cents earned, want 23225595", o.GrossCents)
	}
	if o.Terms != "全场 2026-06-18~2026-08-17" {
		t.Errorf("the overview was built under %q", o.Terms)
	}
}

func TestBatchBoard(t *testing.T) {
	st := loaded(t)
	board, err := report.New(st).Batches(scoped(t, st, ""), page.Ask{Number: 1, Size: 20})
	if err != nil {
		t.Fatalf("build the batch board: %v", err)
	}
	want := []string{"L-2605", "L-2604", "L-2603", "L-2601", "L-2602", "L-2607", "L-2606"}
	if len(board.Rows) != len(want) {
		t.Fatalf("the board holds %d row(s), want %d", len(board.Rows), len(want))
	}
	for i := range want {
		if board.Rows[i].BatchID != want[i] {
			t.Errorf("row %d is %s, want %s", i+1, board.Rows[i].BatchID, want[i])
		}
	}
	held := map[string]bool{"L-2601": true, "L-2604": true, "L-2605": true}
	for _, row := range board.Rows {
		if held[row.BatchID] == row.Clear {
			t.Errorf("%s is reported clear=%t", row.BatchID, row.Clear)
		}
		if !row.Clear && row.Why == "" {
			t.Errorf("%s may not go but no reason was given", row.BatchID)
		}
	}
	if board.Cut.Total != 7 || board.Cut.Pages != 1 {
		t.Errorf("the board cuts %d row(s) into %d page(s), want 7 and 1",
			board.Cut.Total, board.Cut.Pages)
	}
}

func TestBatchBoardPageByPage(t *testing.T) {
	st := loaded(t)
	svc := report.New(st)
	ctx := scoped(t, st, "")
	seen := 0
	for number := 1; number <= 3; number++ {
		board, err := svc.Batches(ctx, page.Ask{Number: number, Size: 3})
		if err != nil {
			t.Fatalf("build page %d: %v", number, err)
		}
		seen += len(board.Rows)
	}
	if seen != 7 {
		t.Errorf("three pages of three held %d row(s) altogether, want 7", seen)
	}
}

func TestBatchBoardPastTheEnd(t *testing.T) {
	// A page number past the end of the board is an empty page, not a failure.
	st := loaded(t)
	svc := report.New(st)
	ctx := scoped(t, st, "")
	for _, number := range []int{4, 9, 50, 1000} {
		board, err := svc.Batches(ctx, page.Ask{Number: number, Size: 3})
		if err != nil {
			t.Fatalf("build page %d: %v", number, err)
		}
		if len(board.Rows) != 0 {
			t.Errorf("page %d holds %d row(s), want none", number, len(board.Rows))
		}
		if board.Cut.Total != 7 {
			t.Errorf("page %d reports a board of %d, want 7", number, board.Cut.Total)
		}
	}
}

func TestSowBoard(t *testing.T) {
	st := loaded(t)
	svc := report.New(st)
	ctx := scoped(t, st, "")

	all, err := svc.SowBoard(ctx, page.Ask{Number: 1, Size: 20}, "")
	if err != nil {
		t.Fatalf("build the sow board: %v", err)
	}
	if len(all.Rows) != 12 {
		t.Fatalf("the board holds %d row(s), want 12", len(all.Rows))
	}
	if all.Rows[0].SowID != "S-001" {
		t.Errorf("the first row is %s, want S-001", all.Rows[0].SowID)
	}
	if all.Rows[0].AgeDays != 220 {
		t.Errorf("S-001 is %d day(s) old, want 220", all.Rows[0].AgeDays)
	}
	if all.Rows[0].DueInDays != 26 || all.Rows[0].Day != "2026-09-11" {
		t.Errorf("S-001 is due in %d day(s) on %q, want 26 and 2026-09-11",
			all.Rows[0].DueInDays, all.Rows[0].Day)
	}

	pregnant, err := svc.SowBoard(ctx, page.Ask{Number: 1, Size: 20}, model.StagePregnant)
	if err != nil {
		t.Fatalf("build the pregnant board: %v", err)
	}
	if len(pregnant.Rows) != 3 {
		t.Errorf("%d sow(s) are pregnant, want 3", len(pregnant.Rows))
	}

	if _, err := svc.SowBoard(ctx, page.Ask{}, model.Stage("nonsense")); err == nil {
		t.Error("a board of a stage that is not a stage was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
}

func TestSowBoardPastTheEnd(t *testing.T) {
	st := loaded(t)
	svc := report.New(st)
	ctx := scoped(t, st, "")
	for _, number := range []int{4, 9, 100} {
		board, err := svc.SowBoard(ctx, page.Ask{Number: number, Size: 5}, "")
		if err != nil {
			t.Fatalf("build sow page %d: %v", number, err)
		}
		if len(board.Rows) != 0 {
			t.Errorf("sow page %d holds %d row(s), want none", number, len(board.Rows))
		}
		if board.Cut.Total != 12 {
			t.Errorf("sow page %d reports a board of %d, want 12", number, board.Cut.Total)
		}
	}
}

func TestLosses(t *testing.T) {
	st := loaded(t)
	rows, err := report.New(st).Losses(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("gather the losses: %v", err)
	}
	want := []struct {
		reason string
		head   int
		share  int64
	}{
		{"呼吸道", 9, 375},
		{"僵猪", 5, 208},
		{"腹泻", 4, 167},
		{"应激", 3, 125},
		{"压死", 1, 42},
		{"弱仔", 1, 42},
		{"腿病", 1, 42},
	}
	if len(rows) != len(want) {
		t.Fatalf("the losses fall into %d reason(s), want %d", len(rows), len(want))
	}
	for i, w := range want {
		got := rows[i]
		if got.Reason != w.reason || got.Head != w.head || got.SharePermille != w.share {
			t.Errorf("loss %d is %s with %d head at %d per mille, want %s %d %d",
				i+1, got.Reason, got.Head, got.SharePermille, w.reason, w.head, w.share)
		}
	}
}

func TestReportPassThroughs(t *testing.T) {
	st := loaded(t)
	svc := report.New(st)
	ctx := scoped(t, st, "")

	if _, err := svc.Standing(ctx); err != nil {
		t.Errorf("the stock board: %v", err)
	}
	if _, err := svc.Pens(ctx); err != nil {
		t.Errorf("the pen board: %v", err)
	}
	if _, err := svc.Growth(ctx); err != nil {
		t.Errorf("the growth roll: %v", err)
	}
	if _, err := svc.Card(ctx, "L-2603"); err != nil {
		t.Errorf("a growth card: %v", err)
	}
	if _, err := svc.Book(ctx, "L-2601"); err != nil {
		t.Errorf("a medicine book: %v", err)
	}
	if _, err := svc.Sheet(ctx); err != nil {
		t.Errorf("the sale sheet: %v", err)
	}
	if _, err := svc.Swept(ctx); err != nil {
		t.Errorf("the medicine sweep: %v", err)
	}
	ready, err := svc.Ready(ctx)
	if err != nil {
		t.Fatalf("what may go: %v", err)
	}
	if len(ready) != 3 {
		t.Errorf("%d batch(es) may go, want 3", len(ready))
	}
}

func TestOverviewThroughTheRealTerms(t *testing.T) {
	// The shape every caller uses: build the terms with a deadline, defer the cancel,
	// then do the work.
	st := loaded(t)
	to := model.StartOfDay(st.Now()).AddDate(0, 0, 1)
	span := scope.Span{From: to.AddDate(0, 0, -60), To: to}
	ctx, cancel, err := scope.Of(context.Background(), "", span, "test", true)
	if err != nil {
		t.Fatalf("build the terms: %v", err)
	}
	defer cancel()

	o, err := report.New(st).Of(ctx)
	if err != nil {
		t.Fatalf("work the overview out through the real terms: %v", err)
	}
	if o.Head != 554 {
		t.Errorf("the overview says %d head, want 554", o.Head)
	}
}

func TestReportRefusals(t *testing.T) {
	st := loaded(t)
	svc := report.New(st)
	if _, err := svc.Of(context.Background()); err == nil {
		t.Error("an overview with no terms was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoScope {
		t.Errorf("the failure carries code %q, want NO_SCOPE", code)
	}
	if _, err := svc.Batches(context.Background(), page.Ask{}); err == nil {
		t.Error("a batch board with no terms was accepted")
	}
	if _, err := svc.Losses(context.Background()); err == nil {
		t.Error("losses with no terms were accepted")
	}
}
