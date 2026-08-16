// Package report is what the ledger prints about the farm as a whole.
package report

import (
	"context"
	"sort"

	"zhuchang/internal/errs"
	"zhuchang/internal/growth"
	"zhuchang/internal/health"
	"zhuchang/internal/model"
	"zhuchang/internal/page"
	"zhuchang/internal/rate"
	"zhuchang/internal/sale"
	"zhuchang/internal/scope"
	"zhuchang/internal/stock"
	"zhuchang/internal/store"
)

// Service builds the reports.
type Service struct {
	store  *store.Store
	stock  *stock.Service
	growth *growth.Service
	health *health.Service
	sale   *sale.Service
}

// New builds a report service.
func New(st *store.Store) *Service {
	hs := health.New(st)
	return &Service{
		store:  st,
		stock:  stock.New(st),
		growth: growth.New(st),
		health: hs,
		sale:   sale.New(st, hs),
	}
}

// Overview is the shape of the whole farm.
type Overview struct {
	// Terms is the scope the overview was built under.
	Terms string `json:"terms"`
	// Barns, Pens, Sows, Batches and Feeds are how much is on the books.
	Barns int `json:"barns"`
	// Pens is how many pens are on the books.
	Pens int `json:"pens"`
	// Sows is how many sows are on the books.
	Sows int `json:"sows"`
	// Batches is how many batches are on the books.
	Batches int `json:"batches"`
	// Feeds is how many rations are on the books.
	Feeds int `json:"feeds"`
	// Head is how many head stand on the farm.
	Head int `json:"head"`
	// Capacity is how many head the farm holds.
	Capacity int `json:"capacity"`
	// FillPermille is how full the farm is, in per mille.
	FillPermille int64 `json:"fill_permille"`
	// Tight is how many barns are over nine tenths full.
	Tight int `json:"tight"`
	// Carrying is how many sows are served or in pig.
	Carrying int `json:"carrying"`
	// Nursing is how many sows have a litter on them.
	Nursing int `json:"nursing"`
	// SurvivePermille is the survival rate over the open batches, in per mille.
	SurvivePermille int64 `json:"survive_permille"`
	// FeedPerGain is the feed to gain ratio over the open batches, in per mille.
	FeedPerGain int64 `json:"feed_per_gain"`
	// AvgG is the average weight standing now, in grams.
	AvgG int64 `json:"avg_g"`
	// Band says how the survival rate reads.
	Band rate.Band `json:"band"`
	// Holds is how many batches are inside a withdrawal period.
	Holds int `json:"holds"`
	// Ready is how many batches may go to market now.
	Ready int `json:"ready"`
	// GrossCents is what the lots in the scope earned, in cents.
	GrossCents int64 `json:"gross_cents"`
}

// Of works the shape of the whole farm out.
func (s *Service) Of(ctx context.Context) (Overview, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return Overview{}, err
	}
	counts := s.store.Counts()
	board, err := s.stock.Board(ctx)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{
		Terms:        terms.Label(),
		Barns:        counts.Barns,
		Pens:         counts.Pens,
		Sows:         counts.Sows,
		Batches:      counts.Batches,
		Feeds:        counts.Feeds,
		Head:         board.Head,
		Capacity:     board.Capacity,
		FillPermille: board.FillPermille,
		Tight:        board.Tight,
	}
	for _, one := range s.store.ListSows(store.SowFilter{BarnID: terms.BarnID}) {
		if one.Carrying() {
			out.Carrying++
		}
		if one.Stage == model.StageNursing {
			out.Nursing++
		}
	}

	if roll, err := s.growth.Sum(ctx); err == nil {
		out.SurvivePermille = roll.SurvivePermille
		out.FeedPerGain = roll.FeedPerGain
		out.AvgG = roll.AvgG
		out.Band = roll.Band
	}

	swept, err := s.health.Sweep(ctx)
	if err != nil {
		return Overview{}, err
	}
	out.Holds = swept.Total()

	ready, err := s.sale.Ready(ctx)
	if err != nil {
		return Overview{}, err
	}
	out.Ready = len(ready)

	sheet, err := s.sale.Of(ctx)
	if err != nil {
		return Overview{}, err
	}
	out.GrossCents = sheet.GrossCents
	return out, nil
}

// Row is one line of the batch board.
type Row struct {
	// BatchID is the batch's number.
	BatchID string `json:"batch_id"`
	// PenID is the pen the batch stands in.
	PenID string `json:"pen_id"`
	// Days is how many days the batch has been in.
	Days int `json:"days"`
	// Head is how many head stand in it.
	Head int `json:"head"`
	// AvgG is the average weight a head, in grams.
	AvgG int64 `json:"avg_g"`
	// DailyGainG is the average daily gain a head, in grams.
	DailyGainG int64 `json:"daily_gain_g"`
	// FeedPerGain is the feed to gain ratio, in per mille.
	FeedPerGain int64 `json:"feed_per_gain"`
	// SurvivePermille is the survival rate, in per mille.
	SurvivePermille int64 `json:"survive_permille"`
	// Band says how the survival rate reads.
	Band rate.Band `json:"band"`
	// Clear says the batch may go to market.
	Clear bool `json:"clear"`
	// Why is why it may not, when it may not.
	Why string `json:"why"`
}

// Board is one page of the batch board.
type Board struct {
	// Rows is one line per batch, best daily gain first.
	Rows []Row `json:"rows"`
	// Cut says which page this is.
	Cut page.Cut `json:"cut"`
}

// Batches builds one page of the batch board.
func (s *Service) Batches(ctx context.Context, ask page.Ask) (Board, error) {
	cards, err := s.growth.Cards(ctx)
	if err != nil {
		return Board{}, err
	}
	rows := make([]Row, 0, len(cards))
	for _, card := range cards {
		row := Row{
			BatchID:         card.BatchID,
			PenID:           card.PenID,
			Days:            card.Days,
			Head:            card.Head,
			AvgG:            card.AvgG,
			DailyGainG:      card.DailyGainG,
			FeedPerGain:     card.FeedPerGain,
			SurvivePermille: card.SurvivePermille,
			Band:            card.Band,
			Clear:           true,
		}
		if err := s.health.Clear(ctx, card.BatchID); err != nil {
			row.Clear = false
			row.Why = err.Error()
		}
		rows = append(rows, row)
	}
	window, cut, err := page.Of(rows, ask)
	if err != nil {
		return Board{}, err
	}
	return Board{Rows: window, Cut: cut}, nil
}

// SowRow is one line of the sow board.
type SowRow struct {
	// SowID is her ear tag.
	SowID string `json:"sow_id"`
	// PenID is the pen she stands in.
	PenID string `json:"pen_id"`
	// Parity is how many litters she has had.
	Parity int `json:"parity"`
	// Stage says where she is in her cycle.
	Stage model.Stage `json:"stage"`
	// AgeDays is how old she is, in days.
	AgeDays int `json:"age_days"`
	// DueInDays is how many days until she is due, zero when she is not carrying.
	DueInDays int `json:"due_in_days"`
	// Day is the day she is due, empty when she is not carrying.
	Day string `json:"day"`
}

// Sows builds one page of the sow board.
type Sows struct {
	// Rows is one line per sow, by ear tag.
	Rows []SowRow `json:"rows"`
	// Cut says which page this is.
	Cut page.Cut `json:"cut"`
}

// SowBoard builds one page of the sow board.
func (s *Service) SowBoard(ctx context.Context, ask page.Ask, stage model.Stage) (Sows, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return Sows{}, err
	}
	if stage != "" && !model.KnownStage(stage) {
		return Sows{}, errs.New(errs.CodeBadRequest, "%q is not a stage a sow goes through", stage)
	}
	now := s.store.Now()
	sows := s.store.ListSows(store.SowFilter{BarnID: terms.BarnID, Stage: stage})
	rows := make([]SowRow, 0, len(sows))
	for _, one := range sows {
		row := SowRow{
			SowID:   one.ID,
			PenID:   one.PenID,
			Parity:  one.Parity,
			Stage:   one.Stage,
			AgeDays: model.Days(one.BornAt, now),
		}
		if one.Carrying() && !one.DueAt.IsZero() {
			row.DueInDays = model.Days(now, one.DueAt)
			row.Day = model.DayLabel(one.DueAt)
		}
		rows = append(rows, row)
	}
	window, cut, err := page.Of(rows, ask)
	if err != nil {
		return Sows{}, err
	}
	return Sows{Rows: window, Cut: cut}, nil
}

// LossRow is one reason head were lost, and how many.
type LossRow struct {
	// Reason is what the stockman wrote down.
	Reason string `json:"reason"`
	// Head is how many head were lost for it.
	Head int `json:"head"`
	// Records is how many records carry it.
	Records int `json:"records"`
	// SharePermille is what part of the losses that is, in per mille.
	SharePermille int64 `json:"share_permille"`
}

// Losses gathers the losses in the scope by reason, the worst first.
func (s *Service) Losses(ctx context.Context) ([]LossRow, error) {
	terms, err := scope.Read(ctx)
	if err != nil {
		return nil, err
	}
	byReason := map[string]*LossRow{}
	var order []string
	total := 0
	for _, loss := range s.store.ListDeaths(store.Span{}) {
		if terms.BarnID != "" {
			batch, err := s.store.Batch(loss.BatchID)
			if err != nil {
				return nil, err
			}
			if s.store.BarnOfPen(batch.PenID) != terms.BarnID {
				continue
			}
		}
		row, seen := byReason[loss.Reason]
		if !seen {
			row = &LossRow{Reason: loss.Reason}
			byReason[loss.Reason] = row
			order = append(order, loss.Reason)
		}
		row.Head += loss.Head
		row.Records++
		total += loss.Head
	}
	out := make([]LossRow, 0, len(order))
	for _, reason := range order {
		row := *byReason[reason]
		row.SharePermille = rate.MustCounts(row.Head, total)
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Head != out[j].Head {
			return out[i].Head > out[j].Head
		}
		return out[i].Reason < out[j].Reason
	})
	return out, nil
}

// Sheet is the sale sheet for the scope.
func (s *Service) Sheet(ctx context.Context) (sale.Sheet, error) {
	return s.sale.Of(ctx)
}

// Swept is the medicine sweep for the scope.
func (s *Service) Swept(ctx context.Context) (health.Sorted, error) {
	return s.health.Sweep(ctx)
}

// Standing is the stock board for the scope.
func (s *Service) Standing(ctx context.Context) (stock.Board, error) {
	return s.stock.Board(ctx)
}

// Pens is the pen board for the scope.
func (s *Service) Pens(ctx context.Context) ([]stock.PenRow, error) {
	return s.stock.Pens(ctx)
}

// Growth is the growth roll for the scope.
func (s *Service) Growth(ctx context.Context) (growth.Roll, error) {
	return s.growth.Sum(ctx)
}

// Card is one batch's growth card.
func (s *Service) Card(ctx context.Context, batchID string) (growth.Card, error) {
	return s.growth.Of(ctx, batchID)
}

// Book is one batch's medicine book.
func (s *Service) Book(ctx context.Context, batchID string) (health.Book, error) {
	return s.health.Of(ctx, batchID)
}

// Ready is the batches that may go to market now.
func (s *Service) Ready(ctx context.Context) ([]model.Batch, error) {
	return s.sale.Ready(ctx)
}
