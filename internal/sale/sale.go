// Package sale settles the lots that went to market and works out what a batch
// earned.
package sale

import (
	"context"
	"sort"

	"zhuchang/internal/errs"
	"zhuchang/internal/health"
	"zhuchang/internal/model"
	"zhuchang/internal/rate"
	"zhuchang/internal/scope"
	"zhuchang/internal/store"
)

// Service settles sales.
type Service struct {
	store  *store.Store
	health *health.Service
}

// New builds a sale service.
func New(st *store.Store, hs *health.Service) *Service {
	return &Service{store: st, health: hs}
}

// Line is one lot settled.
type Line struct {
	// SaleID is the sale's number.
	SaleID string `json:"sale_id"`
	// BatchID is the batch the lot came from.
	BatchID string `json:"batch_id"`
	// Day is the day the lot went.
	Day string `json:"day"`
	// Head is how many head went.
	Head int `json:"head"`
	// WeightG is the weight on the scale, in grams.
	WeightG int64 `json:"weight_g"`
	// DeductG is the weight taken off, in grams.
	DeductG int64 `json:"deduct_g"`
	// NetG is the weight paid on, in grams.
	NetG int64 `json:"net_g"`
	// AvgG is the average weight a head, in grams.
	AvgG int64 `json:"avg_g"`
	// DeductPermille is what part of the weight was taken off, in per mille.
	DeductPermille int64 `json:"deduct_permille"`
	// PriceCentsPerKg is the price agreed, in cents a kilo.
	PriceCentsPerKg int64 `json:"price_cents_per_kg"`
	// GrossCents is what the lot earned, in cents.
	GrossCents int64 `json:"gross_cents"`
}

// settle works one sale out.
func settle(one model.Sale) Line {
	out := Line{
		SaleID:          one.ID,
		BatchID:         one.BatchID,
		Day:             model.DayLabel(one.At),
		Head:            one.Head,
		WeightG:         one.WeightG,
		DeductG:         one.DeductG,
		NetG:            one.NetG(),
		PriceCentsPerKg: one.PriceCentsPerKg,
	}
	out.AvgG = rate.Must(one.WeightG, int64(one.Head)*rate.Scale)
	out.DeductPermille = rate.Must(one.DeductG, one.WeightG)
	out.GrossCents = out.NetG * one.PriceCentsPerKg / 1000
	return out
}

// Lines lists every lot in the scope, newest first.
func (s *Service) Lines(ctx context.Context) ([]Line, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	sales := s.store.ListSales(store.Span{From: terms.Span.From, To: terms.Span.To})
	out := make([]Line, 0, len(sales))
	for _, one := range sales {
		if terms.BarnID != "" {
			batch, err := s.store.Batch(one.BatchID)
			if err != nil {
				return nil, err
			}
			if s.store.BarnOfPen(batch.PenID) != terms.BarnID {
				continue
			}
		}
		out = append(out, settle(one))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day > out[j].Day
		}
		return out[i].SaleID < out[j].SaleID
	})
	return out, nil
}

// Sheet is every lot in the scope added up.
type Sheet struct {
	// Lines is one line per lot, newest first.
	Lines []Line `json:"lines"`
	// Sales is how many lots the sheet covers.
	Sales int `json:"sales"`
	// Head is how many head went.
	Head int `json:"head"`
	// WeightG, DeductG and NetG are the weights added up, in grams.
	WeightG int64 `json:"weight_g"`
	// DeductG is the weight taken off, in grams.
	DeductG int64 `json:"deduct_g"`
	// NetG is the weight paid on, in grams.
	NetG int64 `json:"net_g"`
	// AvgG is the average weight a head, in grams.
	AvgG int64 `json:"avg_g"`
	// DeductPermille is what part of the weight was taken off, in per mille.
	DeductPermille int64 `json:"deduct_permille"`
	// GrossCents is what the lots earned, in cents.
	GrossCents int64 `json:"gross_cents"`
	// AvgCentsPerKg is what a kilo fetched on average, in cents.
	AvgCentsPerKg int64 `json:"avg_cents_per_kg"`
	// Balanced says the lines add up to the total.
	Balanced bool `json:"balanced"`
}

// Of adds every lot in the scope up.
func (s *Service) Of(ctx context.Context) (Sheet, error) {
	lines, err := s.Lines(ctx)
	if err != nil {
		return Sheet{}, err
	}
	out := Sheet{Lines: lines, Sales: len(lines)}
	var checked int64
	for _, line := range lines {
		out.Head += line.Head
		out.WeightG += line.WeightG
		out.DeductG += line.DeductG
		out.NetG += line.NetG
		out.GrossCents += line.GrossCents
		checked += line.NetG * line.PriceCentsPerKg / 1000
	}
	out.AvgG = rate.Must(out.WeightG, int64(out.Head)*rate.Scale)
	out.DeductPermille = rate.Must(out.DeductG, out.WeightG)
	out.AvgCentsPerKg = rate.Must(out.GrossCents*1000, out.NetG*rate.Scale)
	out.Balanced = checked == out.GrossCents
	return out, nil
}

// Ship settles a lot that is about to go, refusing when the batch may not go yet.
func (s *Service) Ship(ctx context.Context, one model.Sale) (Line, error) {
	if _, err := scope.Read(ctx); err != nil {
		return Line{}, err
	}
	if err := one.Fit(); err != nil {
		return Line{}, errs.Wrap(errs.CodeBadRequest, err, "settle a lot")
	}
	batch, err := s.store.Batch(one.BatchID)
	if err != nil {
		return Line{}, err
	}
	if one.Head > batch.Head {
		return Line{}, errs.New(errs.CodeBadRequest,
			"sale %s sends %d head, batch %s holds %d", one.ID, one.Head, batch.ID, batch.Head)
	}
	if err := s.health.Clear(ctx, one.BatchID); err != nil {
		return Line{}, err
	}
	return settle(one), nil
}

// Ready lists the batches in the scope that may go to market now, heaviest first.
func (s *Service) Ready(ctx context.Context) ([]model.Batch, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]model.Batch, 0)
	for _, batch := range s.store.ListBatches(store.BatchFilter{BarnID: terms.BarnID, Open: true}) {
		if err := s.health.Clear(ctx, batch.ID); err != nil {
			continue
		}
		out = append(out, batch)
	}
	sort.Slice(out, func(i, j int) bool {
		ai := rate.Must(out[i].WeightG, int64(out[i].Head)*rate.Scale)
		aj := rate.Must(out[j].WeightG, int64(out[j].Head)*rate.Scale)
		if ai != aj {
			return ai > aj
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
