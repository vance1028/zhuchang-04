package stock_test

import (
	"context"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/scope"
	"zhuchang/internal/seed"
	"zhuchang/internal/stock"
	"zhuchang/internal/store"
)

// loaded builds the demonstration farm.
func loaded(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	return st
}

// scoped puts the terms of a query on a bare context, without a deadline.
func scoped(t *testing.T, st *store.Store, barn string) context.Context {
	t.Helper()
	now := st.Now()
	to := model.StartOfDay(now).AddDate(0, 0, 1)
	return scope.With(context.Background(), scope.Terms{
		BarnID: barn,
		Span:   scope.Span{From: to.AddDate(0, 0, -30), To: to},
		Actor:  "test",
		Raw:    true,
	})
}

func TestPenBoard(t *testing.T) {
	st := loaded(t)
	rows, err := stock.New(st).Pens(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("work the pens out: %v", err)
	}
	if len(rows) != 16 {
		t.Fatalf("the farm holds %d pen(s), want 16", len(rows))
	}
	want := map[string]struct {
		head int
		sows int
		room int
		fill int64
	}{
		"P-101": {3, 3, 27, 100},
		"P-103": {1, 1, 29, 33},
		"P-201": {2, 2, 10, 167},
		"P-301": {92, 0, 8, 920},
		"P-303": {60, 0, 40, 600},
		"P-401": {108, 0, 12, 900},
		"P-404": {0, 0, 120, 0},
		"P-501": {0, 0, 0, 0},
	}
	byID := map[string]stock.PenRow{}
	for _, row := range rows {
		byID[row.PenID] = row
	}
	for id, w := range want {
		got, ok := byID[id]
		if !ok {
			t.Errorf("%s is missing from the board", id)
			continue
		}
		if got.Head != w.head || got.Sows != w.sows || got.Room != w.room ||
			got.FillPermille != w.fill {
			t.Errorf("%s holds %d head / %d sow(s) / %d room / %d per mille, want %d / %d / %d / %d",
				id, got.Head, got.Sows, got.Room, got.FillPermille,
				w.head, w.sows, w.room, w.fill)
		}
	}
}

func TestPenBoardOfOneBarn(t *testing.T) {
	st := loaded(t)
	rows, err := stock.New(st).Pens(scoped(t, st, "B-01"))
	if err != nil {
		t.Fatalf("work the pens out: %v", err)
	}
	if len(rows) != 4 {
		t.Errorf("B-01 holds %d pen(s), want 4", len(rows))
	}
	for _, row := range rows {
		if row.BarnID != "B-01" {
			t.Errorf("%s sits in %q, want B-01", row.PenID, row.BarnID)
		}
	}
}

func TestOnePen(t *testing.T) {
	st := loaded(t)
	svc := stock.New(st)
	row, err := svc.Pen(scoped(t, st, ""), "P-301")
	if err != nil {
		t.Fatalf("work P-301 out: %v", err)
	}
	if row.Head != 92 || row.FillPermille != 920 {
		t.Errorf("P-301 holds %d head at %d per mille, want 92 at 920", row.Head, row.FillPermille)
	}
	if _, err := svc.Pen(scoped(t, st, ""), "P-999"); err == nil {
		t.Error("a pen that is not on the books was found")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}
}

func TestBarnBoard(t *testing.T) {
	st := loaded(t)
	rows, err := stock.New(st).Barns(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("work the barns out: %v", err)
	}
	want := []struct {
		id       string
		capacity int
		head     int
		sows     int
		room     int
		fill     int64
	}{
		{"B-01", 120, 8, 8, 112, 67},
		{"B-02", 36, 3, 3, 33, 83},
		{"B-03", 300, 238, 0, 62, 793},
		{"B-04", 480, 305, 0, 175, 635},
		{"B-05", 240, 0, 0, 0, 0},
	}
	if len(rows) != len(want) {
		t.Fatalf("the farm holds %d barn(s), want %d", len(rows), len(want))
	}
	for i, w := range want {
		got := rows[i]
		if got.BarnID != w.id || got.Capacity != w.capacity || got.Head != w.head ||
			got.Sows != w.sows || got.Room != w.room || got.FillPermille != w.fill {
			t.Errorf("barn %d is %s with %d capacity / %d head / %d sow(s) / %d room / %d per mille, want %s %d %d %d %d %d",
				i+1, got.BarnID, got.Capacity, got.Head, got.Sows, got.Room, got.FillPermille,
				w.id, w.capacity, w.head, w.sows, w.room, w.fill)
		}
		if got.Tight {
			t.Errorf("%s is reported tight at %d per mille", got.BarnID, got.FillPermille)
		}
	}
}

func TestFarmBoard(t *testing.T) {
	st := loaded(t)
	board, err := stock.New(st).Board(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("work the farm out: %v", err)
	}
	if board.Head != 554 || board.Capacity != 1176 || board.Room != 382 {
		t.Errorf("the farm holds %d head of %d with %d room, want 554 / 1176 / 382",
			board.Head, board.Capacity, board.Room)
	}
	if board.FillPermille != 471 {
		t.Errorf("the farm is %d per mille full, want 471", board.FillPermille)
	}
	if board.Sows != 11 {
		t.Errorf("the farm holds %d sow(s) in pens, want 11", board.Sows)
	}
	if board.Tight != 0 {
		t.Errorf("%d barn(s) are tight, want 0", board.Tight)
	}

	want := []struct {
		stage model.Stage
		sows  int
		share int64
	}{
		{model.StageEmpty, 3, 250},
		{model.StageBred, 2, 167},
		{model.StagePregnant, 3, 250},
		{model.StageNursing, 3, 250},
		{model.StageCulled, 1, 83},
	}
	if len(board.ByStage) != len(want) {
		t.Fatalf("the board holds %d stage row(s), want %d", len(board.ByStage), len(want))
	}
	for i, w := range want {
		got := board.ByStage[i]
		if got.Stage != w.stage || got.Sows != w.sows || got.SharePermille != w.share {
			t.Errorf("stage row %d is %s with %d sow(s) at %d per mille, want %s %d %d",
				i+1, got.Stage, got.Sows, got.SharePermille, w.stage, w.sows, w.share)
		}
	}
}

func TestTightBarns(t *testing.T) {
	st := loaded(t)
	rows, err := stock.New(st).Tight(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("work the tight barns out: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("%d barn(s) are tight, want 0", len(rows))
	}

	// A barn filled right up has to be reported tight.
	small := store.New(st.Now())
	if err := small.PutBarn(model.Barn{
		ID: "B-91", Name: "小舍", Kind: model.KindFinish, Pens: 1, Capacity: 10,
	}); err != nil {
		t.Fatalf("put a barn: %v", err)
	}
	if err := small.PutPen(model.Pen{
		ID: "P-911", BarnID: "B-91", Name: "小栏", Capacity: 10,
	}); err != nil {
		t.Fatalf("put a pen: %v", err)
	}
	if err := small.PutBatch(model.Batch{
		ID: "L-9001", PenID: "P-911", InAt: model.Day(2026, 8, 1), InHead: 10, Head: 10,
		InWeightG: 100000, WeightG: 120000, WeighedAt: model.Day(2026, 8, 15),
	}); err != nil {
		t.Fatalf("put a batch: %v", err)
	}
	rows, err = stock.New(small).Tight(scoped(t, small, ""))
	if err != nil {
		t.Fatalf("work the tight barns out again: %v", err)
	}
	if len(rows) != 1 || rows[0].BarnID != "B-91" {
		t.Fatalf("the tight barns are %v, want B-91 only", rows)
	}
	if !rows[0].Tight || rows[0].FillPermille != 1000 {
		t.Errorf("B-91 is %d per mille full and tight=%t, want 1000 and true",
			rows[0].FillPermille, rows[0].Tight)
	}
}

func TestBoardRefusals(t *testing.T) {
	st := loaded(t)
	svc := stock.New(st)
	if _, err := svc.Pens(context.Background()); err == nil {
		t.Error("working the pens out with no terms was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoScope {
		t.Errorf("the failure carries code %q, want NO_SCOPE", code)
	}
	if _, err := svc.Board(context.Background()); err == nil {
		t.Error("working the farm out with no terms was accepted")
	}
}
