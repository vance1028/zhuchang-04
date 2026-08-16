// Package store keeps the farm's books in memory behind one read write lock.
//
// The lock rule the whole package follows: an exported method takes the lock it
// needs and then does its work through the unexported helpers, which assume the
// lock is already held. A read lock is never upgraded to a write lock along the way,
// because Go's read write lock cannot do that: a writer waits for every reader to
// let go, so a goroutine that holds the read lock and then asks for the write lock
// is waiting for itself and the call never comes back. Whenever a method has to read
// and then write, it takes the write lock at the top.
package store

import (
	"sort"
	"sync"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/model"
)

// Store is the farm's books.
type Store struct {
	mu sync.RWMutex

	now time.Time

	barns   map[string]model.Barn
	pens    map[string]model.Pen
	sows    map[string]model.Sow
	batches map[string]model.Batch
	feeds   map[string]model.Feed

	intakes []model.Intake
	doses   []model.Dose
	deaths  []model.Death
	sales   []model.Sale
}

// New builds empty books pinned to an instant.
func New(now time.Time) *Store {
	return &Store{
		now:     now,
		barns:   map[string]model.Barn{},
		pens:    map[string]model.Pen{},
		sows:    map[string]model.Sow{},
		batches: map[string]model.Batch{},
		feeds:   map[string]model.Feed{},
	}
}

// Now is the instant the books are pinned to.
func (s *Store) Now() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.now
}

// PutBarn records a barn.
func (s *Store) PutBarn(b model.Barn) error {
	if err := b.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a barn")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.barns[b.ID] = b
	return nil
}

// PutPen records a pen.
func (s *Store) PutPen(p model.Pen) error {
	if err := p.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a pen")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.barns[p.BarnID]; !ok {
		return errs.New(errs.CodeNotFound, "pen %s names barn %s, which is not on the books",
			p.ID, p.BarnID)
	}
	s.pens[p.ID] = p
	return nil
}

// PutSow records a sow.
func (s *Store) PutSow(one model.Sow) error {
	if err := one.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a sow")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putSow(one)
}

// putSow records a sow; the write lock has to be held already.
func (s *Store) putSow(one model.Sow) error {
	if one.PenID != "" {
		if _, ok := s.pens[one.PenID]; !ok {
			return errs.New(errs.CodeNotFound,
				"sow %s names pen %s, which is not on the books", one.ID, one.PenID)
		}
	}
	s.sows[one.ID] = one
	return nil
}

// PutBatch records a batch.
func (s *Store) PutBatch(b model.Batch) error {
	if err := b.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a batch")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.putBatch(b)
}

// putBatch records a batch; the write lock has to be held already.
func (s *Store) putBatch(b model.Batch) error {
	if _, ok := s.pens[b.PenID]; !ok {
		return errs.New(errs.CodeNotFound,
			"batch %s names pen %s, which is not on the books", b.ID, b.PenID)
	}
	s.batches[b.ID] = b
	return nil
}

// PutFeed records a ration.
func (s *Store) PutFeed(f model.Feed) error {
	if err := f.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a ration")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feeds[f.ID] = f
	return nil
}

// PutIntake records a draw of feed.
func (s *Store) PutIntake(i model.Intake) error {
	if err := i.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a draw of feed")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.batches[i.BatchID]; !ok {
		return errs.New(errs.CodeNotFound, "draw %s names batch %s, which is not on the books",
			i.ID, i.BatchID)
	}
	if _, ok := s.feeds[i.FeedID]; !ok {
		return errs.New(errs.CodeNotFound, "draw %s names ration %s, which is not on the books",
			i.ID, i.FeedID)
	}
	s.intakes = append(s.intakes, i)
	return nil
}

// PutDose records a vaccination or treatment.
func (s *Store) PutDose(d model.Dose) error {
	if err := d.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a dose")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.BatchID != "" {
		if _, ok := s.batches[d.BatchID]; !ok {
			return errs.New(errs.CodeNotFound,
				"dose %s names batch %s, which is not on the books", d.ID, d.BatchID)
		}
	}
	if d.SowID != "" {
		if _, ok := s.sows[d.SowID]; !ok {
			return errs.New(errs.CodeNotFound,
				"dose %s names sow %s, which is not on the books", d.ID, d.SowID)
		}
	}
	s.doses = append(s.doses, d)
	return nil
}

// PutDeath records a loss.
func (s *Store) PutDeath(d model.Death) error {
	if err := d.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a loss")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.batches[d.BatchID]; !ok {
		return errs.New(errs.CodeNotFound, "loss %s names batch %s, which is not on the books",
			d.ID, d.BatchID)
	}
	s.deaths = append(s.deaths, d)
	return nil
}

// PutSale records a lot sent to market.
func (s *Store) PutSale(one model.Sale) error {
	if err := one.Fit(); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "record a sale")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.batches[one.BatchID]; !ok {
		return errs.New(errs.CodeNotFound, "sale %s names batch %s, which is not on the books",
			one.ID, one.BatchID)
	}
	s.sales = append(s.sales, one)
	return nil
}

// Barn looks one barn up.
func (s *Store) Barn(id string) (model.Barn, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out, ok := s.barns[id]
	if !ok {
		return model.Barn{}, errs.New(errs.CodeNotFound, "barn %s is not on the books", id)
	}
	return out, nil
}

// Pen looks one pen up.
func (s *Store) Pen(id string) (model.Pen, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out, ok := s.pens[id]
	if !ok {
		return model.Pen{}, errs.New(errs.CodeNotFound, "pen %s is not on the books", id)
	}
	return out, nil
}

// Sow looks one sow up.
func (s *Store) Sow(id string) (model.Sow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out, ok := s.sows[id]
	if !ok {
		return model.Sow{}, errs.New(errs.CodeNotFound, "sow %s is not on the books", id)
	}
	return out, nil
}

// Batch looks one batch up.
func (s *Store) Batch(id string) (model.Batch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out, ok := s.batches[id]
	if !ok {
		return model.Batch{}, errs.New(errs.CodeNotFound, "batch %s is not on the books", id)
	}
	return out, nil
}

// Feed looks one ration up.
func (s *Store) Feed(id string) (model.Feed, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out, ok := s.feeds[id]
	if !ok {
		return model.Feed{}, errs.New(errs.CodeNotFound, "ration %s is not on the books", id)
	}
	return out, nil
}

// ListBarns lists the barns, by number.
func (s *Store) ListBarns() []model.Barn {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Barn, 0, len(s.barns))
	for _, one := range s.barns {
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// PenFilter narrows a listing of pens.
type PenFilter struct {
	// BarnID keeps only the pens in one barn.
	BarnID string
}

// ListPens lists the pens, by number.
func (s *Store) ListPens(f PenFilter) []model.Pen {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listPens(f)
}

// listPens lists the pens; the lock has to be held already.
func (s *Store) listPens(f PenFilter) []model.Pen {
	out := make([]model.Pen, 0, len(s.pens))
	for _, one := range s.pens {
		if f.BarnID != "" && one.BarnID != f.BarnID {
			continue
		}
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// SowFilter narrows a listing of sows.
type SowFilter struct {
	// BarnID keeps only the sows in one barn.
	BarnID string
	// PenID keeps only the sows in one pen.
	PenID string
	// Stage keeps only the sows at one stage.
	Stage model.Stage
}

// ListSows lists the sows, by ear tag.
func (s *Store) ListSows(f SowFilter) []model.Sow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listSows(f)
}

// listSows lists the sows; the lock has to be held already.
func (s *Store) listSows(f SowFilter) []model.Sow {
	out := make([]model.Sow, 0, len(s.sows))
	for _, one := range s.sows {
		if f.PenID != "" && one.PenID != f.PenID {
			continue
		}
		if f.Stage != "" && one.Stage != f.Stage {
			continue
		}
		if f.BarnID != "" && s.barnOfPen(one.PenID) != f.BarnID {
			continue
		}
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// BatchFilter narrows a listing of batches.
type BatchFilter struct {
	// BarnID keeps only the batches in one barn.
	BarnID string
	// PenID keeps only the batches in one pen.
	PenID string
	// Open keeps only the batches that still hold head.
	Open bool
}

// ListBatches lists the batches, by number.
func (s *Store) ListBatches(f BatchFilter) []model.Batch {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.listBatches(f)
}

// listBatches lists the batches; the lock has to be held already.
func (s *Store) listBatches(f BatchFilter) []model.Batch {
	out := make([]model.Batch, 0, len(s.batches))
	for _, one := range s.batches {
		if f.PenID != "" && one.PenID != f.PenID {
			continue
		}
		if f.Open && one.Head <= 0 {
			continue
		}
		if f.BarnID != "" && s.barnOfPen(one.PenID) != f.BarnID {
			continue
		}
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ListFeeds lists the rations, by code.
func (s *Store) ListFeeds() []model.Feed {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Feed, 0, len(s.feeds))
	for _, one := range s.feeds {
		out = append(out, one)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// barnOfPen is the barn a pen sits in; the lock has to be held already.
func (s *Store) barnOfPen(penID string) string {
	if one, ok := s.pens[penID]; ok {
		return one.BarnID
	}
	return ""
}

// BarnOfPen is the barn a pen sits in, or "" when the pen is not on the books.
func (s *Store) BarnOfPen(penID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.barnOfPen(penID)
}

// Span narrows a listing of records by date.
type Span struct {
	// From is the first instant kept.
	From time.Time
	// To is the first instant not kept.
	To time.Time
	// BatchID keeps only the records against one batch.
	BatchID string
}

// holds reports whether an instant falls inside the span.
func (sp Span) holds(t time.Time) bool {
	if !sp.From.IsZero() && t.Before(sp.From) {
		return false
	}
	if !sp.To.IsZero() && !t.Before(sp.To) {
		return false
	}
	return true
}

// ListIntakes lists the draws of feed, oldest first.
func (s *Store) ListIntakes(sp Span) []model.Intake {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Intake, 0, len(s.intakes))
	for _, one := range s.intakes {
		if sp.BatchID != "" && one.BatchID != sp.BatchID {
			continue
		}
		if !sp.holds(one.At) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// ListDoses lists the doses, oldest first.
func (s *Store) ListDoses(sp Span) []model.Dose {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Dose, 0, len(s.doses))
	for _, one := range s.doses {
		if sp.BatchID != "" && one.BatchID != sp.BatchID {
			continue
		}
		if !sp.holds(one.At) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// ListDeaths lists the losses, oldest first.
func (s *Store) ListDeaths(sp Span) []model.Death {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Death, 0, len(s.deaths))
	for _, one := range s.deaths {
		if sp.BatchID != "" && one.BatchID != sp.BatchID {
			continue
		}
		if !sp.holds(one.At) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// ListSales lists the lots sent to market, oldest first.
func (s *Store) ListSales(sp Span) []model.Sale {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Sale, 0, len(s.sales))
	for _, one := range s.sales {
		if sp.BatchID != "" && one.BatchID != sp.BatchID {
			continue
		}
		if !sp.holds(one.At) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// HeadInPen is how many head stand in a pen; the lock has to be held already.
func (s *Store) headInPen(penID string) int {
	head := 0
	for _, one := range s.sows {
		if one.PenID == penID && one.Stage != model.StageCulled {
			head++
		}
	}
	for _, one := range s.batches {
		if one.PenID == penID {
			head += one.Head
		}
	}
	return head
}

// HeadInPen is how many head stand in a pen.
func (s *Store) HeadInPen(penID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.headInPen(penID)
}

// RoomInPen is how many more head a pen will take.
func (s *Store) RoomInPen(penID string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.roomInPen(penID)
}

// roomInPen is how many more head a pen will take; the lock has to be held already.
func (s *Store) roomInPen(penID string) (int, error) {
	pen, ok := s.pens[penID]
	if !ok {
		return 0, errs.New(errs.CodeNotFound, "pen %s is not on the books", penID)
	}
	if pen.Closed {
		return 0, nil
	}
	room := pen.Capacity - s.headInPen(penID)
	if room < 0 {
		return 0, nil
	}
	return room, nil
}

// MoveSow moves a sow into another pen.
//
// The move reads the pens and then writes the sow, so it takes the write lock at
// the top and works through the unexported helpers from there.
func (s *Store) MoveSow(sowID, penID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	one, ok := s.sows[sowID]
	if !ok {
		return errs.New(errs.CodeNotFound, "sow %s is not on the books", sowID)
	}
	if one.Stage == model.StageCulled {
		return errs.New(errs.CodeBadRequest, "sow %s has left the herd", sowID)
	}
	if one.PenID == penID {
		return nil
	}
	room, err := s.roomInPen(penID)
	if err != nil {
		return err
	}
	if room <= 0 {
		return errs.New(errs.CodeFull, "pen %s has no room left", penID)
	}
	one.PenID = penID
	return s.putSow(one)
}

// MoveBatch moves a batch into another pen.
//
// Like MoveSow, this reads and then writes, so it takes the write lock at the top.
func (s *Store) MoveBatch(batchID, penID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	one, ok := s.batches[batchID]
	if !ok {
		return errs.New(errs.CodeNotFound, "batch %s is not on the books", batchID)
	}
	if one.Head <= 0 {
		return errs.New(errs.CodeBadRequest, "batch %s holds no head", batchID)
	}
	if one.PenID == penID {
		return nil
	}
	room, err := s.roomInPen(penID)
	if err != nil {
		return err
	}
	if room < one.Head {
		return errs.New(errs.CodeFull, "pen %s takes %d more head, batch %s holds %d",
			penID, room, batchID, one.Head)
	}
	one.PenID = penID
	return s.putBatch(one)
}

// Counts is how much the books hold.
type Counts struct {
	// Barns, Pens, Sows, Batches and Feeds are how many of each are on the books.
	Barns int `json:"barns"`
	// Pens is how many pens are on the books.
	Pens int `json:"pens"`
	// Sows is how many sows are on the books.
	Sows int `json:"sows"`
	// Batches is how many batches are on the books.
	Batches int `json:"batches"`
	// Feeds is how many rations are on the books.
	Feeds int `json:"feeds"`
	// Intakes, Doses, Deaths and Sales are how many records of each are on the books.
	Intakes int `json:"intakes"`
	// Doses is how many doses are on the books.
	Doses int `json:"doses"`
	// Deaths is how many losses are on the books.
	Deaths int `json:"deaths"`
	// Sales is how many sales are on the books.
	Sales int `json:"sales"`
}

// Counts reads back how much the books hold.
func (s *Store) Counts() Counts {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Counts{
		Barns:   len(s.barns),
		Pens:    len(s.pens),
		Sows:    len(s.sows),
		Batches: len(s.batches),
		Feeds:   len(s.feeds),
		Intakes: len(s.intakes),
		Doses:   len(s.doses),
		Deaths:  len(s.deaths),
		Sales:   len(s.sales),
	}
}
