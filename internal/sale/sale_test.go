package sale_test

import (
	"context"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/health"
	"zhuchang/internal/model"
	"zhuchang/internal/sale"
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

func svc(st *store.Store) *sale.Service {
	return sale.New(st, health.New(st))
}

func scoped(t *testing.T, st *store.Store, barn string, days int) context.Context {
	t.Helper()
	to := model.StartOfDay(st.Now()).AddDate(0, 0, 1)
	return scope.With(context.Background(), scope.Terms{
		BarnID: barn,
		Span:   scope.Span{From: to.AddDate(0, 0, -days), To: to},
		Actor:  "test",
		Raw:    true,
	})
}

func TestTheSaleSheet(t *testing.T) {
	st := loaded(t)
	sheet, err := svc(st).Of(scoped(t, st, "", 60))
	if err != nil {
		t.Fatalf("settle the lots: %v", err)
	}
	if sheet.Sales != 2 {
		t.Fatalf("the sheet covers %d lot(s), want 2", sheet.Sales)
	}
	if sheet.Head != 113 {
		t.Errorf("%d head went, want 113", sheet.Head)
	}
	if sheet.WeightG != 13719000 || sheet.DeductG != 68000 || sheet.NetG != 13651000 {
		t.Errorf("the sheet weighs %d g gross, %d g deducted, %d g net, want 13719000 / 68000 / 13651000",
			sheet.WeightG, sheet.DeductG, sheet.NetG)
	}
	if sheet.AvgG != 121407 {
		t.Errorf("the sheet averages %d g a head, want 121407", sheet.AvgG)
	}
	if sheet.DeductPermille != 5 {
		t.Errorf("the sheet deducted %d per mille, want 5", sheet.DeductPermille)
	}
	if sheet.GrossCents != 23225595 {
		t.Errorf("the sheet earned %d cents, want 23225595", sheet.GrossCents)
	}
	if sheet.AvgCentsPerKg != 1701 {
		t.Errorf("the sheet fetched %d cents a kilo, want 1701", sheet.AvgCentsPerKg)
	}
	if !sheet.Balanced {
		t.Error("the sheet does not balance")
	}
}

func TestTheLinesNewestFirst(t *testing.T) {
	st := loaded(t)
	lines, err := svc(st).Lines(scoped(t, st, "", 60))
	if err != nil {
		t.Fatalf("settle the lots: %v", err)
	}
	want := []string{"M-0002", "M-0001"}
	if len(lines) != len(want) {
		t.Fatalf("the sheet holds %d line(s), want 2", len(lines))
	}
	for i := range want {
		if lines[i].SaleID != want[i] {
			t.Errorf("line %d is %s, want %s", i+1, lines[i].SaleID, want[i])
		}
	}
	first := lines[0]
	if first.Head != 53 || first.NetG != 6487000 || first.PriceCentsPerKg != 1725 {
		t.Errorf("M-0002 sent %d head at %d cents a kilo on %d g net",
			first.Head, first.PriceCentsPerKg, first.NetG)
	}
	if first.GrossCents != 11190075 {
		t.Errorf("M-0002 earned %d cents, want 11190075", first.GrossCents)
	}
	if first.AvgG != 123000 {
		t.Errorf("M-0002 averaged %d g a head, want 123000", first.AvgG)
	}
	if first.DeductPermille != 5 {
		t.Errorf("M-0002 deducted %d per mille, want 5", first.DeductPermille)
	}
}

func TestASheetWithNothingInIt(t *testing.T) {
	st := loaded(t)
	sheet, err := svc(st).Of(scoped(t, st, "", 3))
	if err != nil {
		t.Fatalf("settle a span with no lots: %v", err)
	}
	if sheet.Sales != 0 {
		t.Errorf("the sheet covers %d lot(s), want 0", sheet.Sales)
	}
	if sheet.GrossCents != 0 || sheet.AvgG != 0 || sheet.DeductPermille != 0 {
		t.Errorf("an empty sheet reports %d cents, %d g and %d per mille",
			sheet.GrossCents, sheet.AvgG, sheet.DeductPermille)
	}
	if !sheet.Balanced {
		t.Error("an empty sheet does not balance")
	}
}

func TestReadyForMarket(t *testing.T) {
	st := loaded(t)
	rows, err := svc(st).Ready(scoped(t, st, "", 30))
	if err != nil {
		t.Fatalf("work out what may go: %v", err)
	}
	want := []string{"L-2603", "L-2602", "L-2607"}
	if len(rows) != len(want) {
		t.Fatalf("%d batch(es) may go, want 3", len(rows))
	}
	for i := range want {
		if rows[i].ID != want[i] {
			t.Errorf("batch %d that may go is %s, want %s", i+1, rows[i].ID, want[i])
		}
	}
}

func TestShipRefusesAHeldBatch(t *testing.T) {
	st := loaded(t)
	lot := model.Sale{
		ID: "M-9001", BatchID: "L-2605", At: st.Now(), Head: 10,
		WeightG: 700000, DeductG: 3500, PriceCentsPerKg: 1700,
	}
	_, err := svc(st).Ship(scoped(t, st, "", 30), lot)
	if err == nil {
		t.Fatal("a lot from a batch inside a withdrawal period was settled")
	}
	if code := errs.CodeOf(err); code != errs.CodeWithdrawal {
		t.Errorf("the failure carries code %q, want WITHDRAWAL", code)
	}
}

func TestShipAClearBatch(t *testing.T) {
	st := loaded(t)
	lot := model.Sale{
		ID: "M-9002", BatchID: "L-2603", At: st.Now(), Head: 20,
		WeightG: 2200000, DeductG: 11000, PriceCentsPerKg: 1700,
	}
	line, err := svc(st).Ship(scoped(t, st, "", 30), lot)
	if err != nil {
		t.Fatalf("settle a lot from a clear batch: %v", err)
	}
	if line.NetG != 2189000 {
		t.Errorf("the lot weighs %d g net, want 2189000", line.NetG)
	}
	if line.GrossCents != 3721300 {
		t.Errorf("the lot earned %d cents, want 3721300", line.GrossCents)
	}
	if line.AvgG != 110000 {
		t.Errorf("the lot averaged %d g a head, want 110000", line.AvgG)
	}
}

func TestShipRefusals(t *testing.T) {
	st := loaded(t)
	service := svc(st)
	ctx := scoped(t, st, "", 30)

	if _, err := service.Ship(context.Background(), model.Sale{}); err == nil {
		t.Error("settling with no terms was accepted")
	}
	if _, err := service.Ship(ctx, model.Sale{ID: "M-9003"}); err == nil {
		t.Error("settling a lot that does not check out was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}

	tooMany := model.Sale{
		ID: "M-9004", BatchID: "L-2603", At: st.Now(), Head: 500,
		WeightG: 5000000, DeductG: 1000, PriceCentsPerKg: 1700,
	}
	if _, err := service.Ship(ctx, tooMany); err == nil {
		t.Error("settling more head than the batch holds was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
}
