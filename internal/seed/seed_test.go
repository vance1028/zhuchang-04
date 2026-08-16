package seed_test

import (
	"testing"

	"zhuchang/internal/model"
	"zhuchang/internal/seed"
	"zhuchang/internal/store"
)

func TestTheDemonstrationFarm(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	counts := st.Counts()
	for name, c := range map[string]struct{ got, want int }{
		"barns":   {counts.Barns, 5},
		"pens":    {counts.Pens, 16},
		"sows":    {counts.Sows, 12},
		"batches": {counts.Batches, 7},
		"feeds":   {counts.Feeds, 5},
		"intakes": {counts.Intakes, 13},
		"doses":   {counts.Doses, 8},
		"deaths":  {counts.Deaths, 11},
		"sales":   {counts.Sales, 2},
	} {
		if c.got != c.want {
			t.Errorf("the farm holds %d %s, want %d", c.got, name, c.want)
		}
	}
	if !st.Now().Equal(seed.Now()) {
		t.Errorf("the farm is pinned to %s, want %s",
			model.Stamp(st.Now()), model.Stamp(seed.Now()))
	}
}

func TestTheBatchWithTheDataEntrySlip(t *testing.T) {
	// L-2607 was weighed before it came in. That is on purpose: it is what a failure
	// from another layer looks like when the medicine book is swept.
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	one, err := st.Batch("L-2607")
	if err != nil {
		t.Fatalf("find L-2607: %v", err)
	}
	if !one.WeighedAt.Before(one.InAt) {
		t.Errorf("L-2607 was weighed on %s and came in on %s; the slip is gone",
			model.DayLabel(one.WeighedAt), model.DayLabel(one.InAt))
	}
	if one.Head <= 0 {
		t.Errorf("L-2607 holds %d head, want some", one.Head)
	}
	if err := one.Fit(); err != nil {
		t.Errorf("L-2607 does not otherwise check out: %v", err)
	}
}

func TestTheHeldBatches(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	held := map[string]int{"L-2601": 14, "L-2604": 21, "L-2605": 28}
	for _, dose := range st.ListDoses(store.Span{}) {
		if want, ok := held[dose.BatchID]; ok && dose.WithdrawDays > 0 {
			if dose.WithdrawDays != want {
				t.Errorf("the dose on %s asks for %d withdrawal day(s), want %d",
					dose.BatchID, dose.WithdrawDays, want)
			}
			delete(held, dose.BatchID)
		}
	}
	if len(held) != 0 {
		t.Errorf("no withdrawal dose was found for %v", held)
	}
}

func TestTheClosedBarn(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	barn, err := st.Barn("B-05")
	if err != nil {
		t.Fatalf("find B-05: %v", err)
	}
	if !barn.Closed {
		t.Error("B-05 is not closed; the farm has no barn out of use")
	}
	for _, pen := range st.ListPens(store.PenFilter{BarnID: "B-05"}) {
		if !pen.Closed {
			t.Errorf("%s is in a closed barn but is not closed itself", pen.ID)
		}
		room, err := st.RoomInPen(pen.ID)
		if err != nil {
			t.Fatalf("read the room in %s: %v", pen.ID, err)
		}
		if room != 0 {
			t.Errorf("%s is closed but takes %d more head", pen.ID, room)
		}
	}
}

func TestTheCulledSow(t *testing.T) {
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	one, err := st.Sow("S-012")
	if err != nil {
		t.Fatalf("find S-012: %v", err)
	}
	if one.Stage != model.StageCulled {
		t.Errorf("S-012 is at stage %q, want culled", one.Stage)
	}
	if one.PenID != "" {
		t.Errorf("S-012 has left the herd but stands in %q", one.PenID)
	}
}
