// Package stock works out what is standing on the farm right now: head by barn, by
// pen and by sow stage, and how full every barn is.
package stock

import (
	"context"
	"sort"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/rate"
	"zhuchang/internal/scope"
	"zhuchang/internal/store"
)

// Service counts what is standing.
type Service struct {
	store *store.Store
}

// New builds a stock service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// PenRow is one pen's standing.
type PenRow struct {
	// PenID is the pen's number.
	PenID string `json:"pen_id"`
	// BarnID is the barn the pen sits in.
	BarnID string `json:"barn_id"`
	// Name is what the farm calls the pen.
	Name string `json:"name"`
	// Capacity is how many head the pen holds.
	Capacity int `json:"capacity"`
	// Head is how many head stand in it.
	Head int `json:"head"`
	// Sows is how many of those are sows.
	Sows int `json:"sows"`
	// Room is how many more head it will take.
	Room int `json:"room"`
	// FillPermille is how full the pen is, in per mille.
	FillPermille int64 `json:"fill_permille"`
	// Closed says the pen is out of use.
	Closed bool `json:"closed"`
}

// BarnRow is one barn's standing.
type BarnRow struct {
	// BarnID is the barn's number.
	BarnID string `json:"barn_id"`
	// Name is what the farm calls the barn.
	Name string `json:"name"`
	// Kind says what the barn is for.
	Kind model.BarnKind `json:"kind"`
	// Pens is how many pens the barn holds.
	Pens int `json:"pens"`
	// Capacity is how many head the barn holds.
	Capacity int `json:"capacity"`
	// Head is how many head stand in it.
	Head int `json:"head"`
	// Sows is how many of those are sows.
	Sows int `json:"sows"`
	// Room is how many more head it will take.
	Room int `json:"room"`
	// FillPermille is how full the barn is, in per mille.
	FillPermille int64 `json:"fill_permille"`
	// Tight says the barn is over nine tenths full.
	Tight bool `json:"tight"`
	// Closed says the barn is out of use.
	Closed bool `json:"closed"`
}

// Board is the whole farm's standing.
type Board struct {
	// Barns is one row per barn, in barn order.
	Barns []BarnRow `json:"barns"`
	// Head is how many head stand on the farm.
	Head int `json:"head"`
	// Sows is how many of those are sows.
	Sows int `json:"sows"`
	// Capacity is how many head the farm holds.
	Capacity int `json:"capacity"`
	// Room is how many more head the farm will take.
	Room int `json:"room"`
	// FillPermille is how full the farm is, in per mille.
	FillPermille int64 `json:"fill_permille"`
	// Tight is how many barns are over nine tenths full.
	Tight int `json:"tight"`
	// ByStage is how many sows stand at each stage, in stage order.
	ByStage []StageRow `json:"by_stage"`
}

// StageRow is how many sows stand at one stage.
type StageRow struct {
	// Stage is the stage counted.
	Stage model.Stage `json:"stage"`
	// Sows is how many sows stand at it.
	Sows int `json:"sows"`
	// SharePermille is what part of the herd that is, in per mille.
	SharePermille int64 `json:"share_permille"`
}

// Pens works out every pen's standing.
func (s *Service) Pens(ctx context.Context) ([]PenRow, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	pens := s.store.ListPens(store.PenFilter{BarnID: terms.BarnID})
	out := make([]PenRow, 0, len(pens))
	for _, pen := range pens {
		head := s.store.HeadInPen(pen.ID)
		room, err := s.store.RoomInPen(pen.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, PenRow{
			PenID:        pen.ID,
			BarnID:       pen.BarnID,
			Name:         pen.Name,
			Capacity:     pen.Capacity,
			Head:         head,
			Sows:         len(s.store.ListSows(store.SowFilter{PenID: pen.ID})),
			Room:         room,
			FillPermille: rate.MustCounts(head, pen.Capacity),
			Closed:       pen.Closed,
		})
	}
	return out, nil
}

// Pen works out one pen's standing.
func (s *Service) Pen(ctx context.Context, penID string) (PenRow, error) {
	rows, err := s.Pens(ctx)
	if err != nil {
		return PenRow{}, err
	}
	for _, row := range rows {
		if row.PenID == penID {
			return row, nil
		}
	}
	return PenRow{}, errs.New(errs.CodeNotFound, "pen %s is not in the scope", penID)
}

// Barns works out every barn's standing.
func (s *Service) Barns(ctx context.Context) ([]BarnRow, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	pens, err := s.Pens(ctx)
	if err != nil {
		return nil, err
	}
	byBarn := map[string][]PenRow{}
	for _, pen := range pens {
		byBarn[pen.BarnID] = append(byBarn[pen.BarnID], pen)
	}

	out := make([]BarnRow, 0)
	for _, barn := range s.store.ListBarns() {
		if terms.BarnID != "" && barn.ID != terms.BarnID {
			continue
		}
		row := BarnRow{
			BarnID:   barn.ID,
			Name:     barn.Name,
			Kind:     barn.Kind,
			Pens:     barn.Pens,
			Capacity: barn.Capacity,
			Closed:   barn.Closed,
		}
		for _, pen := range byBarn[barn.ID] {
			row.Head += pen.Head
			row.Sows += pen.Sows
			row.Room += pen.Room
		}
		row.FillPermille = rate.MustCounts(row.Head, row.Capacity)
		row.Tight = row.FillPermille > 900
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BarnID < out[j].BarnID })
	return out, nil
}

// Board works out the whole farm's standing.
func (s *Service) Board(ctx context.Context) (Board, error) {
	barns, err := s.Barns(ctx)
	if err != nil {
		return Board{}, err
	}
	terms, err := scope.Read(ctx)
	if err != nil {
		return Board{}, err
	}

	out := Board{Barns: barns}
	for _, barn := range barns {
		out.Head += barn.Head
		out.Sows += barn.Sows
		out.Capacity += barn.Capacity
		out.Room += barn.Room
		if barn.Tight {
			out.Tight++
		}
	}
	out.FillPermille = rate.MustCounts(out.Head, out.Capacity)

	herd := len(s.store.ListSows(store.SowFilter{BarnID: terms.BarnID}))
	for _, stage := range model.Stages() {
		sows := len(s.store.ListSows(store.SowFilter{BarnID: terms.BarnID, Stage: stage}))
		out.ByStage = append(out.ByStage, StageRow{
			Stage:         stage,
			Sows:          sows,
			SharePermille: rate.MustCounts(sows, herd),
		})
	}
	return out, nil
}

// Tight lists the barns that are over nine tenths full, the fullest first.
func (s *Service) Tight(ctx context.Context) ([]BarnRow, error) {
	barns, err := s.Barns(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]BarnRow, 0, len(barns))
	for _, barn := range barns {
		if barn.Tight {
			out = append(out, barn)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FillPermille != out[j].FillPermille {
			return out[i].FillPermille > out[j].FillPermille
		}
		return out[i].BarnID < out[j].BarnID
	})
	return out, nil
}
