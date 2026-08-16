package store_test

import (
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/seed"
	"zhuchang/internal/store"
)

func demo(t *testing.T) *store.Store {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	return st
}

func TestLookups(t *testing.T) {
	st := demo(t)
	if _, err := st.Barn("B-01"); err != nil {
		t.Errorf("find B-01: %v", err)
	}
	if _, err := st.Pen("P-101"); err != nil {
		t.Errorf("find P-101: %v", err)
	}
	if _, err := st.Sow("S-001"); err != nil {
		t.Errorf("find S-001: %v", err)
	}
	if _, err := st.Batch("L-2601"); err != nil {
		t.Errorf("find L-2601: %v", err)
	}
	if _, err := st.Feed("F-01"); err != nil {
		t.Errorf("find F-01: %v", err)
	}
	for name, call := range map[string]func() error{
		"a barn":  func() error { _, err := st.Barn("B-99"); return err },
		"a pen":   func() error { _, err := st.Pen("P-999"); return err },
		"a sow":   func() error { _, err := st.Sow("S-999"); return err },
		"a batch": func() error { _, err := st.Batch("L-9999"); return err },
		"a ration": func() error {
			_, err := st.Feed("F-99")
			return err
		},
	} {
		err := call()
		if err == nil {
			t.Errorf("%s that is not on the books was found", name)
			continue
		}
		if code := errs.CodeOf(err); code != errs.CodeNotFound {
			t.Errorf("looking %s up failed with code %q, want NOT_FOUND", name, code)
		}
	}
}

func TestListingsAreOrdered(t *testing.T) {
	st := demo(t)
	barns := st.ListBarns()
	if len(barns) != 5 {
		t.Fatalf("the farm holds %d barn(s), want 5", len(barns))
	}
	for i := 1; i < len(barns); i++ {
		if barns[i].ID < barns[i-1].ID {
			t.Errorf("barn %d (%s) comes after %s", i+1, barns[i].ID, barns[i-1].ID)
		}
	}
	pens := st.ListPens(store.PenFilter{})
	if len(pens) != 16 {
		t.Errorf("the farm holds %d pen(s), want 16", len(pens))
	}
	if got := len(st.ListPens(store.PenFilter{BarnID: "B-04"})); got != 4 {
		t.Errorf("B-04 holds %d pen(s), want 4", got)
	}
}

func TestSowFilters(t *testing.T) {
	st := demo(t)
	if got := len(st.ListSows(store.SowFilter{})); got != 12 {
		t.Errorf("the farm holds %d sow(s), want 12", got)
	}
	if got := len(st.ListSows(store.SowFilter{BarnID: "B-01"})); got != 8 {
		t.Errorf("B-01 holds %d sow(s), want 8", got)
	}
	if got := len(st.ListSows(store.SowFilter{PenID: "P-101"})); got != 3 {
		t.Errorf("P-101 holds %d sow(s), want 3", got)
	}
	if got := len(st.ListSows(store.SowFilter{Stage: model.StagePregnant})); got != 3 {
		t.Errorf("%d sow(s) are pregnant, want 3", got)
	}
	if got := len(st.ListSows(store.SowFilter{Stage: model.StageCulled})); got != 1 {
		t.Errorf("%d sow(s) are culled, want 1", got)
	}
}

func TestBatchFilters(t *testing.T) {
	st := demo(t)
	if got := len(st.ListBatches(store.BatchFilter{})); got != 7 {
		t.Errorf("the farm holds %d batch(es), want 7", got)
	}
	if got := len(st.ListBatches(store.BatchFilter{Open: true})); got != 6 {
		t.Errorf("%d batch(es) still hold head, want 6", got)
	}
	if got := len(st.ListBatches(store.BatchFilter{BarnID: "B-03"})); got != 3 {
		t.Errorf("B-03 holds %d batch(es), want 3", got)
	}
	if got := len(st.ListBatches(store.BatchFilter{PenID: "P-401"})); got != 1 {
		t.Errorf("P-401 holds %d batch(es), want 1", got)
	}
}

func TestRecordListings(t *testing.T) {
	st := demo(t)
	if got := len(st.ListIntakes(store.Span{})); got != 13 {
		t.Errorf("the farm holds %d draw(s), want 13", got)
	}
	if got := len(st.ListIntakes(store.Span{BatchID: "L-2601"})); got != 3 {
		t.Errorf("L-2601 drew feed %d time(s), want 3", got)
	}
	if got := len(st.ListDoses(store.Span{BatchID: "L-2601"})); got != 2 {
		t.Errorf("L-2601 carries %d dose(s), want 2", got)
	}
	if got := len(st.ListDeaths(store.Span{BatchID: "L-2606"})); got != 2 {
		t.Errorf("L-2606 carries %d loss(es), want 2", got)
	}
	if got := len(st.ListSales(store.Span{BatchID: "L-2606"})); got != 2 {
		t.Errorf("L-2606 carries %d sale(s), want 2", got)
	}
	// Records come back oldest first.
	sales := st.ListSales(store.Span{})
	if len(sales) != 2 || sales[0].ID != "M-0001" {
		t.Errorf("the sales came out %v", sales)
	}
	// A span keeps only what falls inside it.
	span := store.Span{From: model.Day(2026, 8, 1), To: model.Day(2026, 8, 10)}
	if got := len(st.ListSales(span)); got != 1 {
		t.Errorf("%d sale(s) fall in the first ten days of August, want 1", got)
	}
}

func TestHeadAndRoom(t *testing.T) {
	st := demo(t)
	for id, want := range map[string]int{
		"P-101": 3, "P-201": 2, "P-301": 92, "P-303": 60, "P-401": 108, "P-404": 0,
	} {
		if got := st.HeadInPen(id); got != want {
			t.Errorf("%s holds %d head, want %d", id, got, want)
		}
	}
	room, err := st.RoomInPen("P-301")
	if err != nil {
		t.Fatalf("read the room in P-301: %v", err)
	}
	if room != 8 {
		t.Errorf("P-301 takes %d more head, want 8", room)
	}
	if _, err := st.RoomInPen("P-999"); err == nil {
		t.Error("the room in a pen that is not on the books was read")
	}
	if got := st.BarnOfPen("P-301"); got != "B-03" {
		t.Errorf("P-301 sits in %q, want B-03", got)
	}
	if got := st.BarnOfPen("P-999"); got != "" {
		t.Errorf("a pen that is not on the books sits in %q", got)
	}
}

func TestPutRefusals(t *testing.T) {
	st := demo(t)
	if err := st.PutBarn(model.Barn{ID: "B-99"}); err == nil {
		t.Error("a barn that does not check out was recorded")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
	if err := st.PutPen(model.Pen{ID: "P-999", BarnID: "B-99", Capacity: 10}); err == nil {
		t.Error("a pen in a barn that is not on the books was recorded")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}
	bad := model.Sow{ID: "S-999", PenID: "P-999", Stage: model.StageEmpty,
		BornAt: model.Day(2026, 1, 1)}
	if err := st.PutSow(bad); err == nil {
		t.Error("a sow in a pen that is not on the books was recorded")
	}
	if err := st.PutIntake(model.Intake{
		ID: "I-9999", BatchID: "L-9999", FeedID: "F-01",
		At: st.Now(), Grams: 1000,
	}); err == nil {
		t.Error("a draw against a batch that is not on the books was recorded")
	}
	if err := st.PutDose(model.Dose{
		ID: "D-9999", SowID: "S-999", Drug: "x", At: st.Now(),
	}); err == nil {
		t.Error("a dose on a sow that is not on the books was recorded")
	}
}
