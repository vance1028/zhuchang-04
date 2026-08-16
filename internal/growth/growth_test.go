package growth_test

import (
	"context"
	"testing"

	"zhuchang/internal/errs"
	"zhuchang/internal/growth"
	"zhuchang/internal/model"
	"zhuchang/internal/rate"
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

func TestOneCard(t *testing.T) {
	st := loaded(t)
	card, err := growth.New(st).Of(scoped(t, st, ""), "L-2603")
	if err != nil {
		t.Fatalf("work L-2603 out: %v", err)
	}
	if card.Days != 59 {
		t.Errorf("L-2603 has been in %d day(s), want 59", card.Days)
	}
	if card.InHead != 112 || card.Head != 108 || card.Dead != 2 || card.Culled != 2 {
		t.Errorf("L-2603 came in %d, holds %d, lost %d and culled %d, want 112 / 108 / 2 / 2",
			card.InHead, card.Head, card.Dead, card.Culled)
	}
	if card.SurvivePermille != 964 {
		t.Errorf("L-2603 survives at %d per mille, want 964", card.SurvivePermille)
	}
	if card.Band != rate.BandGood {
		t.Errorf("L-2603 is banded %q, want 良", card.Band)
	}
	if card.InAvgG != 25000 || card.AvgG != 110000 {
		t.Errorf("L-2603 came in at %d g and stands at %d g, want 25000 and 110000",
			card.InAvgG, card.AvgG)
	}
	if card.GainG != 9180000 {
		t.Errorf("L-2603 put on %d g, want 9180000", card.GainG)
	}
	if card.FeedG != 25800000 {
		t.Errorf("L-2603 drew %d g of feed, want 25800000", card.FeedG)
	}
	if card.FeedPerGain != 2810 {
		t.Errorf("L-2603's feed to gain is %d per mille, want 2810", card.FeedPerGain)
	}
	if card.DailyGainG != 1441 {
		t.Errorf("L-2603 gains %d g a day, want 1441", card.DailyGainG)
	}
}

func TestEveryCard(t *testing.T) {
	st := loaded(t)
	cards, err := growth.New(st).Cards(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("work the cards out: %v", err)
	}
	want := []string{"L-2605", "L-2604", "L-2603", "L-2601", "L-2602", "L-2607", "L-2606"}
	if len(cards) != len(want) {
		t.Fatalf("the farm holds %d batch(es), want %d", len(cards), len(want))
	}
	for i := range want {
		if cards[i].BatchID != want[i] {
			t.Errorf("card %d is %s, want %s", i+1, cards[i].BatchID, want[i])
		}
	}
	// The board is ordered by daily gain, so it never rises as it goes down.
	for i := 1; i < len(cards); i++ {
		if cards[i].DailyGainG > cards[i-1].DailyGainG {
			t.Errorf("card %d gains %d g a day, over the %d before it",
				i+1, cards[i].DailyGainG, cards[i-1].DailyGainG)
		}
	}
	// Every batch with head standing has a survival rate over nine tenths.
	for _, card := range cards {
		if card.Head > 0 && card.SurvivePermille < 900 {
			t.Errorf("%s survives at only %d per mille", card.BatchID, card.SurvivePermille)
		}
	}
}

func TestTheWholeRoll(t *testing.T) {
	st := loaded(t)
	roll, err := growth.New(st).Sum(scoped(t, st, ""))
	if err != nil {
		t.Fatalf("add the batches up: %v", err)
	}
	if roll.Batches != 7 {
		t.Errorf("the roll covers %d batch(es), want 7", roll.Batches)
	}
	if roll.InHead != 680 || roll.Head != 543 || roll.Sold != 113 {
		t.Errorf("the roll took in %d, holds %d and sold %d, want 680 / 543 / 113",
			roll.InHead, roll.Head, roll.Sold)
	}
	if roll.Dead != 17 || roll.Culled != 7 {
		t.Errorf("the roll lost %d and culled %d, want 17 and 7", roll.Dead, roll.Culled)
	}
	if roll.SurvivePermille != 965 {
		t.Errorf("the roll survives at %d per mille, want 965", roll.SurvivePermille)
	}
	if roll.Band != rate.BandGood {
		t.Errorf("the roll is banded %q, want 良", roll.Band)
	}
	if roll.GainG != 22773000 {
		t.Errorf("the roll put on %d g, want 22773000", roll.GainG)
	}
	if roll.FeedG != 77220000 {
		t.Errorf("the roll drew %d g of feed, want 77220000", roll.FeedG)
	}
	if roll.FeedPerGain != 3391 {
		t.Errorf("the roll's feed to gain is %d per mille, want 3391", roll.FeedPerGain)
	}
	if roll.AvgG != 59344 {
		t.Errorf("the roll stands at %d g a head, want 59344", roll.AvgG)
	}
}

func TestRollOfOneBarn(t *testing.T) {
	st := loaded(t)
	roll, err := growth.New(st).Sum(scoped(t, st, "B-03"))
	if err != nil {
		t.Fatalf("add B-03 up: %v", err)
	}
	if roll.Batches != 3 {
		t.Errorf("B-03 holds %d batch(es), want 3", roll.Batches)
	}
	if roll.InHead != 244 || roll.Head != 238 {
		t.Errorf("B-03 took in %d and holds %d, want 244 and 238", roll.InHead, roll.Head)
	}
	if roll.SurvivePermille != 975 {
		t.Errorf("B-03 survives at %d per mille, want 975", roll.SurvivePermille)
	}
}

func TestBest(t *testing.T) {
	st := loaded(t)
	svc := growth.New(st)
	best, err := svc.Best(scoped(t, st, ""), 3)
	if err != nil {
		t.Fatalf("work the best out: %v", err)
	}
	want := []string{"L-2605", "L-2604", "L-2603"}
	if len(best) != len(want) {
		t.Fatalf("the best came out %d long, want 3", len(best))
	}
	for i := range want {
		if best[i].BatchID != want[i] {
			t.Errorf("best %d is %s, want %s", i+1, best[i].BatchID, want[i])
		}
	}
	if _, err := svc.Best(scoped(t, st, ""), 0); err == nil {
		t.Error("a listing of nothing was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
}

func TestGrowthRefusals(t *testing.T) {
	st := loaded(t)
	svc := growth.New(st)
	if _, err := svc.Of(context.Background(), "L-2603"); err == nil {
		t.Error("a card with no terms was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoScope {
		t.Errorf("the failure carries code %q, want NO_SCOPE", code)
	}
	if _, err := svc.Of(scoped(t, st, ""), "L-9999"); err == nil {
		t.Error("a card for a batch that is not on the books was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}
	if _, err := svc.Sum(scoped(t, st, "B-05")); err == nil {
		t.Error("a roll over a barn with no batches was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNoRows {
		t.Errorf("the failure carries code %q, want NO_ROWS", code)
	}
}
