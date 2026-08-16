// Package health keeps the medicine book: what was given, when a withdrawal period
// runs out, and whether a batch may go to market yet.
//
// Failures from here are sorted into buckets by their code.
package health

import (
	"context"
	"fmt"
	"sort"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/scope"
	"zhuchang/internal/store"
)

// Service reads the medicine book.
type Service struct {
	store *store.Store
}

// New builds a health service.
func New(st *store.Store) *Service {
	return &Service{store: st}
}

// Hold is one withdrawal period still running.
type Hold struct {
	// DoseID is the dose the hold comes from.
	DoseID string `json:"dose_id"`
	// BatchID is the batch held, empty for a sow.
	BatchID string `json:"batch_id"`
	// SowID is the sow held, empty for a batch.
	SowID string `json:"sow_id"`
	// Drug is what was given.
	Drug string `json:"drug"`
	// GivenAt is when it was given.
	GivenAt time.Time `json:"given_at"`
	// ClearAt is the first day the pig may go to market.
	ClearAt time.Time `json:"clear_at"`
	// DaysLeft is how many days are still to run.
	DaysLeft int `json:"days_left"`
}

// Label prints the hold the way every listing prints it.
func (h Hold) Label() string {
	return fmt.Sprintf("%s 停药至 %s，还有 %s",
		h.Drug, model.DayLabel(h.ClearAt), model.DayLabelOf(h.DaysLeft))
}

// clearOf is the first day a dose's withdrawal period is over.
func clearOf(d model.Dose) time.Time {
	return model.StartOfDay(d.At).AddDate(0, 0, d.WithdrawDays)
}

// Holds lists the withdrawal periods still running on a batch, the longest first.
func (s *Service) Holds(ctx context.Context, batchID string) ([]Hold, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.Batch(batchID); err != nil {
		return nil, err
	}
	now := s.store.Now()

	out := make([]Hold, 0)
	for _, dose := range s.store.ListDoses(store.Span{BatchID: batchID}) {
		clear := clearOf(dose)
		if !clear.After(model.StartOfDay(now)) {
			continue
		}
		out = append(out, Hold{
			DoseID:   dose.ID,
			BatchID:  dose.BatchID,
			SowID:    dose.SowID,
			Drug:     dose.Drug,
			GivenAt:  dose.At,
			ClearAt:  clear,
			DaysLeft: model.Days(now, clear),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DaysLeft != out[j].DaysLeft {
			return out[i].DaysLeft > out[j].DaysLeft
		}
		return out[i].DoseID < out[j].DoseID
	})
	_ = terms
	return out, nil
}

// Clear reports whether a batch may go to market, and refuses when it may not.
func (s *Service) Clear(ctx context.Context, batchID string) error {
	holds, err := s.Holds(ctx, batchID)
	if err != nil {
		return err
	}
	if len(holds) == 0 {
		return nil
	}
	worst := holds[0]
	return errs.New(errs.CodeWithdrawal,
		"batch %s had %s on %s and may not go to market before %s (%d day(s) to run)",
		batchID, worst.Drug, model.DayLabel(worst.GivenAt),
		model.DayLabel(worst.ClearAt), worst.DaysLeft)
}

// Bucket is one pile of failures that share a code.
type Bucket struct {
	// Code is the code the failures share.
	Code errs.Code `json:"code"`
	// Count is how many failures fell in the pile.
	Count int `json:"count"`
	// Where lists what the failures were about, in listing order.
	Where []string `json:"where"`
}

// Sorted is what a whole sweep of the medicine book found.
type Sorted struct {
	// Looked is how many batches the sweep looked at.
	Looked int `json:"looked"`
	// Clear is how many of them may go to market.
	Clear int `json:"clear"`
	// Buckets is one pile per code, the largest first.
	Buckets []Bucket `json:"buckets"`
	// Findings is everything the sweep noticed, in listing order.
	Findings []model.Finding `json:"findings"`
}

// Kinds is how many distinct codes the sweep found.
func (s Sorted) Kinds() int {
	return len(s.Buckets)
}

// Total is how many failures the sweep found.
func (s Sorted) Total() int {
	n := 0
	for _, b := range s.Buckets {
		n += b.Count
	}
	return n
}

// codeOf reads the code off a failure for the purpose of filing it.
//
// It agrees with File on every code, so a sweep's buckets line up with what a
// single filing would say: a failure that carries no fault of the ledger's own is
// filed under INTERNAL, never read as if it carried one.
func codeOf(err error) errs.Code {
	return File(err).Code
}

// records checks a batch's own record over.
//
// This is where a failure from another layer comes up: the model's own checks are
// plain failures, they carry no fault of ours, and a sweep has to be able to file
// them all the same.
func records(b model.Batch) error {
	if b.Head > 0 && !b.WeighedAt.IsZero() && b.WeighedAt.Before(b.InAt) {
		return fmt.Errorf("batch %s was weighed on %s, before it came in on %s",
			b.ID, model.DayLabel(b.WeighedAt), model.DayLabel(b.InAt))
	}
	return b.Fit()
}

// Sweep goes over every batch in the scope and files what it finds by code.
func (s *Service) Sweep(ctx context.Context) (Sorted, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return Sorted{}, err
	}

	out := Sorted{}
	piles := map[errs.Code]*Bucket{}
	var order []errs.Code

	for _, batch := range s.store.ListBatches(store.BatchFilter{BarnID: terms.BarnID}) {
		out.Looked++
		err := records(batch)
		if err == nil {
			err = s.Clear(ctx, batch.ID)
		}
		if err == nil {
			out.Clear++
			continue
		}
		code := codeOf(err)
		pile, seen := piles[code]
		if !seen {
			pile = &Bucket{Code: code}
			piles[code] = pile
			order = append(order, code)
		}
		pile.Count++
		pile.Where = append(pile.Where, batch.ID)
		out.Findings = append(out.Findings, model.Finding{
			Where: batch.ID, Why: err.Error(), Err: err,
		})
	}

	sort.Slice(order, func(i, j int) bool {
		if piles[order[i]].Count != piles[order[j]].Count {
			return piles[order[i]].Count > piles[order[j]].Count
		}
		return order[i] < order[j]
	})
	for _, code := range order {
		out.Buckets = append(out.Buckets, *piles[code])
	}
	return out, nil
}

// Filed is what one failure was filed as.
type Filed struct {
	// Code is the bucket the failure went in.
	Code errs.Code `json:"code"`
	// Ours says the failure carried a fault of the ledger's own.
	Ours bool `json:"ours"`
	// What is the sentence the ledger prints.
	What string `json:"what"`
}

// File sorts one failure into a bucket, whatever it came from.
//
// The helper it leans on hands back whether the failure carried a fault of the
// ledger's own, and that report has to be looked at before anything is read off
// the pointer: a chain that carries no fault of ours leaves the pointer nil, and
// such a failure is filed under INTERNAL with its own sentence, not read as if it
// carried one of our codes.
func File(err error) Filed {
	if err == nil {
		return Filed{}
	}
	fault, ok := errs.As(err)
	if !ok {
		return Filed{Code: errs.CodeInternal, What: err.Error()}
	}
	return Filed{Code: fault.Code, Ours: true, What: fault.What}
}

// Book is the whole medicine book for one batch.
type Book struct {
	// BatchID is the batch the book is for.
	BatchID string `json:"batch_id"`
	// Doses is every dose against the batch, oldest first.
	Doses []model.Dose `json:"doses"`
	// Holds is the withdrawal periods still running.
	Holds []Hold `json:"holds"`
	// Clear says the batch may go to market.
	Clear bool `json:"clear"`
	// ClearAt is the first day the batch may go, zero when it may go now.
	ClearAt time.Time `json:"clear_at"`
}

// Of reads the whole medicine book for one batch.
func (s *Service) Of(ctx context.Context, batchID string) (Book, error) {
	holds, err := s.Holds(ctx, batchID)
	if err != nil {
		return Book{}, err
	}
	out := Book{
		BatchID: batchID,
		Doses:   s.store.ListDoses(store.Span{BatchID: batchID}),
		Holds:   holds,
		Clear:   len(holds) == 0,
	}
	if len(holds) > 0 {
		out.ClearAt = holds[0].ClearAt
	}
	return out, nil
}
