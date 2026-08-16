// Package model is the vocabulary the whole farm ledger shares: barns, pens, sows,
// finishing batches, feed, doses, deaths and sales, and how a weight, a price or an
// instant is printed.
package model

import (
	"fmt"
	"time"
)

// Beijing is the zone the ledger reads and prints instants in.
var Beijing = time.FixedZone("CST", 8*60*60)

// At builds an instant in the ledger's zone.
func At(year int, month time.Month, day, hour, minute int) time.Time {
	return time.Date(year, month, day, hour, minute, 0, 0, Beijing)
}

// Day builds midnight of a day in the ledger's zone.
func Day(year int, month time.Month, day int) time.Time {
	return At(year, month, day, 0, 0)
}

// Stamp prints an instant the way every listing prints it.
func Stamp(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(Beijing).Format("2006-01-02 15:04")
}

// DayLabel prints just the day an instant falls on.
func DayLabel(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(Beijing).Format("2006-01-02")
}

// StartOfDay is midnight of the day an instant falls on, in the ledger's zone.
func StartOfDay(t time.Time) time.Time {
	local := t.In(Beijing)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, Beijing)
}

// BarnKind says what a barn is for.
type BarnKind string

// The kinds of barn a farm has.
const (
	// KindGestation is where bred and pregnant sows are kept.
	KindGestation BarnKind = "gestation"
	// KindFarrow is where sows farrow and nurse.
	KindFarrow BarnKind = "farrow"
	// KindNursery is where weaned piglets are kept.
	KindNursery BarnKind = "nursery"
	// KindFinish is where pigs are grown out.
	KindFinish BarnKind = "finish"
)

// barnKinds is every kind of barn, in the order a listing prints them.
var barnKinds = []BarnKind{KindGestation, KindFarrow, KindNursery, KindFinish}

// BarnKinds hands back every kind of barn.
func BarnKinds() []BarnKind {
	out := make([]BarnKind, len(barnKinds))
	copy(out, barnKinds)
	return out
}

// KnownBarnKind reports whether the kind is one a farm has.
func KnownBarnKind(k BarnKind) bool {
	for _, one := range barnKinds {
		if one == k {
			return true
		}
	}
	return false
}

// Stage says where a sow is in her cycle.
type Stage string

// The stages a sow goes through.
const (
	// StageEmpty is a sow that is not carrying.
	StageEmpty Stage = "empty"
	// StageBred is a sow that has been served but is not confirmed.
	StageBred Stage = "bred"
	// StagePregnant is a confirmed pregnancy.
	StagePregnant Stage = "pregnant"
	// StageNursing is a sow with a litter on her.
	StageNursing Stage = "nursing"
	// StageCulled is a sow that has left the herd.
	StageCulled Stage = "culled"
)

// stages is every stage, in the order a listing prints them.
var stages = []Stage{StageEmpty, StageBred, StagePregnant, StageNursing, StageCulled}

// Stages hands back every stage a sow goes through.
func Stages() []Stage {
	out := make([]Stage, len(stages))
	copy(out, stages)
	return out
}

// KnownStage reports whether the stage is one a sow goes through.
func KnownStage(s Stage) bool {
	for _, one := range stages {
		if one == s {
			return true
		}
	}
	return false
}

// Gestation is how many days a sow carries.
const Gestation = 114

// Barn is one building on the farm.
type Barn struct {
	// ID is the barn's number.
	ID string `json:"id"`
	// Name is what the farm calls it.
	Name string `json:"name"`
	// Kind says what the barn is for.
	Kind BarnKind `json:"kind"`
	// Pens is how many pens the barn holds.
	Pens int `json:"pens"`
	// Capacity is how many head the barn holds altogether.
	Capacity int `json:"capacity"`
	// Closed says the barn is out of use.
	Closed bool `json:"closed"`
}

// Fit checks a barn over.
func (b Barn) Fit() error {
	if b.ID == "" {
		return fmt.Errorf("a barn with no number")
	}
	if !KnownBarnKind(b.Kind) {
		return fmt.Errorf("barn %s is of kind %q", b.ID, b.Kind)
	}
	if b.Pens <= 0 {
		return fmt.Errorf("barn %s holds %d pen(s)", b.ID, b.Pens)
	}
	if b.Capacity <= 0 {
		return fmt.Errorf("barn %s holds %d head", b.ID, b.Capacity)
	}
	return nil
}

// Pen is one pen inside a barn.
type Pen struct {
	// ID is the pen's number.
	ID string `json:"id"`
	// BarnID is the barn the pen sits in.
	BarnID string `json:"barn_id"`
	// Name is what the farm calls it.
	Name string `json:"name"`
	// Capacity is how many head the pen holds.
	Capacity int `json:"capacity"`
	// Closed says the pen is out of use.
	Closed bool `json:"closed"`
}

// Fit checks a pen over.
func (p Pen) Fit() error {
	if p.ID == "" {
		return fmt.Errorf("a pen with no number")
	}
	if p.BarnID == "" {
		return fmt.Errorf("pen %s sits in no barn", p.ID)
	}
	if p.Capacity <= 0 {
		return fmt.Errorf("pen %s holds %d head", p.ID, p.Capacity)
	}
	return nil
}

// Sow is one breeding female.
type Sow struct {
	// ID is her ear tag.
	ID string `json:"id"`
	// PenID is the pen she stands in.
	PenID string `json:"pen_id"`
	// Parity is how many litters she has had.
	Parity int `json:"parity"`
	// Stage says where she is in her cycle.
	Stage Stage `json:"stage"`
	// BredAt is when she was last served.
	BredAt time.Time `json:"bred_at"`
	// DueAt is when she is due to farrow.
	DueAt time.Time `json:"due_at"`
	// BornAt is when she herself was born.
	BornAt time.Time `json:"born_at"`
}

// Fit checks a sow over.
func (s Sow) Fit() error {
	if s.ID == "" {
		return fmt.Errorf("a sow with no ear tag")
	}
	if !KnownStage(s.Stage) {
		return fmt.Errorf("sow %s is at stage %q", s.ID, s.Stage)
	}
	if s.Parity < 0 {
		return fmt.Errorf("sow %s is at parity %d", s.ID, s.Parity)
	}
	if s.Stage != StageCulled && s.PenID == "" {
		return fmt.Errorf("sow %s stands in no pen", s.ID)
	}
	if s.BornAt.IsZero() {
		return fmt.Errorf("sow %s has no date of birth", s.ID)
	}
	return nil
}

// Carrying reports whether the sow is served or confirmed in pig.
func (s Sow) Carrying() bool {
	return s.Stage == StageBred || s.Stage == StagePregnant
}

// Batch is one group of pigs grown out together.
type Batch struct {
	// ID is the batch number.
	ID string `json:"id"`
	// PenID is the pen the batch stands in.
	PenID string `json:"pen_id"`
	// InAt is when the batch came in.
	InAt time.Time `json:"in_at"`
	// Head is how many head are alive in the batch now.
	Head int `json:"head"`
	// InHead is how many head came in.
	InHead int `json:"in_head"`
	// InWeightG is the weight of the batch when it came in, in grams.
	InWeightG int64 `json:"in_weight_g"`
	// WeightG is the weight of the batch as last weighed, in grams.
	WeightG int64 `json:"weight_g"`
	// WeighedAt is when the batch was last weighed.
	WeighedAt time.Time `json:"weighed_at"`
	// Dead is how many head died.
	Dead int `json:"dead"`
	// Culled is how many head were culled.
	Culled int `json:"culled"`
	// Sold is how many head have gone to market.
	Sold int `json:"sold"`
}

// Fit checks a batch over.
func (b Batch) Fit() error {
	if b.ID == "" {
		return fmt.Errorf("a batch with no number")
	}
	if b.PenID == "" {
		return fmt.Errorf("batch %s stands in no pen", b.ID)
	}
	if b.InHead <= 0 {
		return fmt.Errorf("batch %s came in with %d head", b.ID, b.InHead)
	}
	if b.Head < 0 || b.Head > b.InHead {
		return fmt.Errorf("batch %s holds %d of the %d head it came in with",
			b.ID, b.Head, b.InHead)
	}
	if b.InAt.IsZero() {
		return fmt.Errorf("batch %s has no date of entry", b.ID)
	}
	if b.InWeightG <= 0 {
		return fmt.Errorf("batch %s came in weighing %d g", b.ID, b.InWeightG)
	}
	if b.WeightG < 0 {
		return fmt.Errorf("batch %s weighs %d g", b.ID, b.WeightG)
	}
	return nil
}

// Gone is how many head left the batch other than by sale.
func (b Batch) Gone() int {
	return b.Dead + b.Culled
}

// Feed is one ration the farm buys.
type Feed struct {
	// ID is the ration's code.
	ID string `json:"id"`
	// Name is what the farm calls it.
	Name string `json:"name"`
	// Kind is the barn kind the ration is meant for.
	Kind BarnKind `json:"kind"`
	// PriceCentsPerTon is what a tonne costs, in cents.
	PriceCentsPerTon int64 `json:"price_cents_per_ton"`
}

// Fit checks a ration over.
func (f Feed) Fit() error {
	if f.ID == "" {
		return fmt.Errorf("a ration with no code")
	}
	if !KnownBarnKind(f.Kind) {
		return fmt.Errorf("ration %s is meant for kind %q", f.ID, f.Kind)
	}
	if f.PriceCentsPerTon <= 0 {
		return fmt.Errorf("ration %s costs %d cents a tonne", f.ID, f.PriceCentsPerTon)
	}
	return nil
}

// Intake is one draw of feed against a batch.
type Intake struct {
	// ID is the draw's number.
	ID string `json:"id"`
	// BatchID is the batch the feed went to.
	BatchID string `json:"batch_id"`
	// FeedID is the ration drawn.
	FeedID string `json:"feed_id"`
	// At is when the feed was drawn.
	At time.Time `json:"at"`
	// Grams is how much was drawn, in grams.
	Grams int64 `json:"grams"`
}

// Fit checks a draw over.
func (i Intake) Fit() error {
	if i.ID == "" {
		return fmt.Errorf("a draw with no number")
	}
	if i.BatchID == "" || i.FeedID == "" {
		return fmt.Errorf("draw %s names no batch or no ration", i.ID)
	}
	if i.Grams <= 0 {
		return fmt.Errorf("draw %s is for %d g", i.ID, i.Grams)
	}
	if i.At.IsZero() {
		return fmt.Errorf("draw %s has no date", i.ID)
	}
	return nil
}

// Dose is one vaccination or treatment.
type Dose struct {
	// ID is the dose's number.
	ID string `json:"id"`
	// BatchID is the batch dosed, empty for a sow.
	BatchID string `json:"batch_id"`
	// SowID is the sow dosed, empty for a batch.
	SowID string `json:"sow_id"`
	// Drug is what was given.
	Drug string `json:"drug"`
	// At is when it was given.
	At time.Time `json:"at"`
	// WithdrawDays is how many days must pass before the pig may be sold.
	WithdrawDays int `json:"withdraw_days"`
}

// Fit checks a dose over.
func (d Dose) Fit() error {
	if d.ID == "" {
		return fmt.Errorf("a dose with no number")
	}
	if d.BatchID == "" && d.SowID == "" {
		return fmt.Errorf("dose %s names neither a batch nor a sow", d.ID)
	}
	if d.BatchID != "" && d.SowID != "" {
		return fmt.Errorf("dose %s names both a batch and a sow", d.ID)
	}
	if d.Drug == "" {
		return fmt.Errorf("dose %s names no drug", d.ID)
	}
	if d.At.IsZero() {
		return fmt.Errorf("dose %s has no date", d.ID)
	}
	if d.WithdrawDays < 0 {
		return fmt.Errorf("dose %s asks for %d withdrawal day(s)", d.ID, d.WithdrawDays)
	}
	return nil
}

// Death is one head lost.
type Death struct {
	// ID is the record's number.
	ID string `json:"id"`
	// BatchID is the batch the head came from.
	BatchID string `json:"batch_id"`
	// At is when it happened.
	At time.Time `json:"at"`
	// Head is how many head were lost.
	Head int `json:"head"`
	// Culled says the head were culled rather than found dead.
	Culled bool `json:"culled"`
	// Reason is what the stockman wrote down.
	Reason string `json:"reason"`
}

// Fit checks a loss over.
func (d Death) Fit() error {
	if d.ID == "" {
		return fmt.Errorf("a loss with no number")
	}
	if d.BatchID == "" {
		return fmt.Errorf("loss %s names no batch", d.ID)
	}
	if d.Head <= 0 {
		return fmt.Errorf("loss %s is for %d head", d.ID, d.Head)
	}
	if d.At.IsZero() {
		return fmt.Errorf("loss %s has no date", d.ID)
	}
	return nil
}

// Sale is one lot sent to market.
type Sale struct {
	// ID is the sale's number.
	ID string `json:"id"`
	// BatchID is the batch the lot came from.
	BatchID string `json:"batch_id"`
	// At is when the lot went.
	At time.Time `json:"at"`
	// Head is how many head went.
	Head int `json:"head"`
	// WeightG is the weight of the lot on the scale, in grams.
	WeightG int64 `json:"weight_g"`
	// DeductG is the weight taken off for gut fill, in grams.
	DeductG int64 `json:"deduct_g"`
	// PriceCentsPerKg is the price agreed, in cents a kilo.
	PriceCentsPerKg int64 `json:"price_cents_per_kg"`
}

// Fit checks a sale over.
func (s Sale) Fit() error {
	if s.ID == "" {
		return fmt.Errorf("a sale with no number")
	}
	if s.BatchID == "" {
		return fmt.Errorf("sale %s names no batch", s.ID)
	}
	if s.Head <= 0 {
		return fmt.Errorf("sale %s is for %d head", s.ID, s.Head)
	}
	if s.WeightG <= 0 {
		return fmt.Errorf("sale %s weighs %d g", s.ID, s.WeightG)
	}
	if s.DeductG < 0 || s.DeductG >= s.WeightG {
		return fmt.Errorf("sale %s deducts %d g of %d g", s.ID, s.DeductG, s.WeightG)
	}
	if s.PriceCentsPerKg <= 0 {
		return fmt.Errorf("sale %s is at %d cents a kilo", s.ID, s.PriceCentsPerKg)
	}
	if s.At.IsZero() {
		return fmt.Errorf("sale %s has no date", s.ID)
	}
	return nil
}

// NetG is the weight the lot is paid on.
func (s Sale) NetG() int64 {
	return s.WeightG - s.DeductG
}

// Finding is one thing a check noticed.
type Finding struct {
	// Where is what the check was looking at.
	Where string `json:"where"`
	// Why is the sentence the ledger prints.
	Why string `json:"why"`
	// Err is the failure that stands for this finding.
	Err error `json:"-"`
}

// Grams and kilos, so a weight reads the way people read it.
const gramsPerKg = 1000

// WeightLabel prints a weight in grams as kilos.
func WeightLabel(g int64) string {
	if g < 0 {
		return "-"
	}
	return fmt.Sprintf("%.1f公斤", float64(g)/gramsPerKg)
}

// MoneyLabel prints an amount in cents as yuan.
func MoneyLabel(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d元", sign, cents/100, cents%100)
}

// PermilleLabel prints a per mille figure as a percentage.
func PermilleLabel(permille int64) string {
	sign := ""
	if permille < 0 {
		sign = "-"
		permille = -permille
	}
	return fmt.Sprintf("%s%d.%d%%", sign, permille/10, permille%10)
}

// RatioLabel prints a per mille figure as a plain ratio, for feed to gain.
func RatioLabel(permille int64) string {
	sign := ""
	if permille < 0 {
		sign = "-"
		permille = -permille
	}
	return fmt.Sprintf("%s%d.%03d", sign, permille/1000, permille%1000)
}

// Days counts whole calendar days from one instant to another, in the ledger's
// zone; the same day is zero days.
func Days(from, to time.Time) int {
	if from.IsZero() || to.IsZero() {
		return 0
	}
	a, b := StartOfDay(from), StartOfDay(to)
	return int(b.Sub(a).Hours() / 24)
}

// DayLabelOf prints a count of days.
func DayLabelOf(days int) string {
	if days <= 0 {
		return "今天"
	}
	return fmt.Sprintf("%d天", days)
}
