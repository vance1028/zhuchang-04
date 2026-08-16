// Package growth works out how a batch is doing: daily gain, average weight, feed
// drawn and the feed to gain ratio.
package growth

import (
	"context"
	"sort"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/rate"
	"zhuchang/internal/scope"
	"zhuchang/internal/store"
)

// Service works out how batches are doing.
type Service struct {
	store *store.Store
}

// New builds a growth service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Card is one batch's figures.
type Card struct {
	// BatchID is the batch's number.
	BatchID string `json:"batch_id"`
	// PenID is the pen the batch stands in.
	PenID string `json:"pen_id"`
	// Days is how many days the batch has been in.
	Days int `json:"days"`
	// InHead is how many head came in and Head how many are alive now.
	InHead int `json:"in_head"`
	// Head is how many head are alive now.
	Head int `json:"head"`
	// Dead and Culled are how many head were lost each way.
	Dead int `json:"dead"`
	// Culled is how many head were culled.
	Culled int `json:"culled"`
	// Sold is how many head have gone to market.
	Sold int `json:"sold"`
	// SurvivePermille is the survival rate, in per mille.
	SurvivePermille int64 `json:"survive_permille"`
	// InAvgG is the average weight in, and AvgG the average weight now, in grams.
	InAvgG int64 `json:"in_avg_g"`
	// AvgG is the average weight now, in grams.
	AvgG int64 `json:"avg_g"`
	// GainG is how much the batch put on altogether, in grams.
	GainG int64 `json:"gain_g"`
	// DailyGainG is the average daily gain per head, in grams.
	DailyGainG int64 `json:"daily_gain_g"`
	// FeedG is how much feed the batch drew, in grams.
	FeedG int64 `json:"feed_g"`
	// FeedPerGain is the feed to gain ratio, in per mille.
	FeedPerGain int64 `json:"feed_per_gain"`
	// Band says how the survival rate reads.
	Band rate.Band `json:"band"`
}

// Of works one batch's figures out.
func (s *Service) Of(ctx context.Context, batchID string) (Card, error) {
	if _, err := scope.Read(ctx); err != nil {
		return Card{}, err
	}
	batch, err := s.store.Batch(batchID)
	if err != nil {
		return Card{}, err
	}
	now := s.store.Now()

	out := Card{
		BatchID: batch.ID,
		PenID:   batch.PenID,
		Days:    model.Days(batch.InAt, now),
		InHead:  batch.InHead,
		Head:    batch.Head,
		Dead:    batch.Dead,
		Culled:  batch.Culled,
		Sold:    batch.Sold,
	}
	out.SurvivePermille = rate.MustCounts(batch.InHead-batch.Gone(), batch.InHead)
	out.Band = rate.BandOf(out.SurvivePermille)
	out.InAvgG = rate.Must(batch.InWeightG, int64(batch.InHead)*rate.Scale)
	if batch.Head > 0 {
		out.AvgG = rate.Must(batch.WeightG, int64(batch.Head)*rate.Scale)
	}
	out.GainG = batch.WeightG - onHand(batch)
	for _, draw := range s.store.ListIntakes(store.Span{BatchID: batch.ID}) {
		out.FeedG += draw.Grams
	}
	if out.GainG > 0 {
		out.FeedPerGain = rate.Must(out.FeedG, out.GainG)
	}
	if out.Days > 0 && batch.Head > 0 {
		out.DailyGainG = rate.Must(out.GainG, int64(batch.Head)*int64(out.Days)*rate.Scale)
	}
	return out, nil
}

// onHand is what the head standing now weighed when they came in.
func onHand(b model.Batch) int64 {
	if b.InHead == 0 {
		return 0
	}
	return b.InWeightG * int64(b.Head) / int64(b.InHead)
}

// Cards works every batch in the scope out, the best daily gain first.
func (s *Service) Cards(ctx context.Context) ([]Card, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	batches := s.store.ListBatches(store.BatchFilter{BarnID: terms.BarnID})
	out := make([]Card, 0, len(batches))
	for _, batch := range batches {
		card, err := s.Of(ctx, batch.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, card)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DailyGainG != out[j].DailyGainG {
			return out[i].DailyGainG > out[j].DailyGainG
		}
		return out[i].BatchID < out[j].BatchID
	})
	return out, nil
}

// Roll is the whole scope's figures added up.
type Roll struct {
	// Batches is how many batches the roll covers.
	Batches int `json:"batches"`
	// InHead and Head are how many head came in and stand now.
	InHead int `json:"in_head"`
	// Head is how many head stand now.
	Head int `json:"head"`
	// Dead, Culled and Sold are how many head left each way.
	Dead int `json:"dead"`
	// Culled is how many head were culled.
	Culled int `json:"culled"`
	// Sold is how many head went to market.
	Sold int `json:"sold"`
	// SurvivePermille is the survival rate over the whole roll, in per mille.
	SurvivePermille int64 `json:"survive_permille"`
	// GainG and FeedG are the gain and the feed over the whole roll, in grams.
	GainG int64 `json:"gain_g"`
	// FeedG is the feed drawn over the whole roll, in grams.
	FeedG int64 `json:"feed_g"`
	// FeedPerGain is the feed to gain ratio over the whole roll, in per mille.
	FeedPerGain int64 `json:"feed_per_gain"`
	// AvgG is the average weight standing now, in grams.
	AvgG int64 `json:"avg_g"`
	// Band says how the survival rate reads.
	Band rate.Band `json:"band"`
}

// Sum adds every batch in the scope up.
func (s *Service) Sum(ctx context.Context) (Roll, error) {
	cards, err := s.Cards(ctx)
	if err != nil {
		return Roll{}, err
	}
	if len(cards) == 0 {
		return Roll{}, errs.New(errs.CodeNoRows, "the scope holds no batches")
	}

	out := Roll{Batches: len(cards)}
	var weight int64
	for _, card := range cards {
		out.InHead += card.InHead
		out.Head += card.Head
		out.Dead += card.Dead
		out.Culled += card.Culled
		out.Sold += card.Sold
		out.GainG += card.GainG
		out.FeedG += card.FeedG
		weight += card.AvgG * int64(card.Head)
	}
	out.SurvivePermille = rate.MustCounts(out.InHead-out.Dead-out.Culled, out.InHead)
	out.Band = rate.BandOf(out.SurvivePermille)
	if out.GainG > 0 {
		out.FeedPerGain = rate.Must(out.FeedG, out.GainG)
	}
	if out.Head > 0 {
		out.AvgG = rate.Must(weight, int64(out.Head)*rate.Scale)
	}
	return out, nil
}

// Best lists the batches with the best daily gain, most first.
func (s *Service) Best(ctx context.Context, most int) ([]Card, error) {
	if most <= 0 {
		return nil, errs.New(errs.CodeBadRequest, "a listing of %d batch(es) is not a listing", most)
	}
	cards, err := s.Cards(ctx)
	if err != nil {
		return nil, err
	}
	if len(cards) > most {
		cards = cards[:most]
	}
	return cards, nil
}
