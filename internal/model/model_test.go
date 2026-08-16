package model_test

import (
	"testing"
	"time"

	"zhuchang/internal/model"
)

func TestZoneAndStamps(t *testing.T) {
	at := model.At(2026, time.August, 16, 16, 0)
	if got := model.Stamp(at); got != "2026-08-16 16:00" {
		t.Errorf("Stamp = %q", got)
	}
	if got := model.DayLabel(at); got != "2026-08-16" {
		t.Errorf("DayLabel = %q", got)
	}
	if got := model.Stamp(time.Time{}); got != "-" {
		t.Errorf("Stamp of nothing = %q, want -", got)
	}
	if got := model.DayLabel(model.StartOfDay(at)); got != "2026-08-16" {
		t.Errorf("StartOfDay landed on %q", got)
	}
	if h := model.StartOfDay(at).Hour(); h != 0 {
		t.Errorf("StartOfDay is at hour %d, want 0", h)
	}
	if _, offset := at.Zone(); offset != 8*60*60 {
		t.Errorf("the zone is %d seconds off UTC, want 28800", offset)
	}
}

func TestDays(t *testing.T) {
	now := model.At(2026, time.August, 16, 16, 0)
	for _, c := range []struct {
		then time.Time
		want int
	}{
		{model.At(2026, time.August, 16, 0, 0), 0},
		{model.At(2026, time.August, 16, 23, 59), 0},
		{model.At(2026, time.August, 15, 23, 0), 1},
		{model.At(2026, time.August, 10, 9, 0), 6},
		{model.Day(2026, time.January, 8), 220},
	} {
		if got := model.Days(c.then, now); got != c.want {
			t.Errorf("Days from %s = %d, want %d", model.DayLabel(c.then), got, c.want)
		}
	}
	if got := model.Days(time.Time{}, now); got != 0 {
		t.Errorf("Days from nothing = %d, want 0", got)
	}
	if got := model.DayLabelOf(0); got != "今天" {
		t.Errorf("DayLabelOf(0) = %q", got)
	}
	if got := model.DayLabelOf(27); got != "27天" {
		t.Errorf("DayLabelOf(27) = %q", got)
	}
}

func TestLabels(t *testing.T) {
	for _, c := range []struct {
		grams int64
		want  string
	}{
		{0, "0.0公斤"},
		{660000, "660.0公斤"},
		{11880000, "11880.0公斤"},
		{1700, "1.7公斤"},
		{-1, "-"},
	} {
		if got := model.WeightLabel(c.grams); got != c.want {
			t.Errorf("WeightLabel(%d) = %q, want %q", c.grams, got, c.want)
		}
	}
	for _, c := range []struct {
		cents int64
		want  string
	}{
		{0, "0.00元"},
		{1680, "16.80元"},
		{23225595, "232255.95元"},
		{-505, "-5.05元"},
	} {
		if got := model.MoneyLabel(c.cents); got != c.want {
			t.Errorf("MoneyLabel(%d) = %q, want %q", c.cents, got, c.want)
		}
	}
	for _, c := range []struct {
		permille int64
		want     string
	}{
		{0, "0.0%"},
		{471, "47.1%"},
		{965, "96.5%"},
		{1000, "100.0%"},
		{5, "0.5%"},
	} {
		if got := model.PermilleLabel(c.permille); got != c.want {
			t.Errorf("PermilleLabel(%d) = %q, want %q", c.permille, got, c.want)
		}
	}
	for _, c := range []struct {
		permille int64
		want     string
	}{
		{0, "0.000"},
		{3391, "3.391"},
		{2810, "2.810"},
		{1395, "1.395"},
	} {
		if got := model.RatioLabel(c.permille); got != c.want {
			t.Errorf("RatioLabel(%d) = %q, want %q", c.permille, got, c.want)
		}
	}
}

func TestKindsAndStages(t *testing.T) {
	if len(model.BarnKinds()) != 4 {
		t.Errorf("there are %d barn kind(s), want 4", len(model.BarnKinds()))
	}
	if len(model.Stages()) != 5 {
		t.Errorf("there are %d stage(s), want 5", len(model.Stages()))
	}
	kinds := model.BarnKinds()
	kinds[0] = model.BarnKind("nonsense")
	if model.BarnKinds()[0] != model.KindGestation {
		t.Error("changing the list handed back changed the list itself")
	}
	if !model.KnownBarnKind(model.KindFinish) || model.KnownBarnKind(model.BarnKind("x")) {
		t.Error("a barn kind is not recognised properly")
	}
	if !model.KnownStage(model.StageNursing) || model.KnownStage(model.Stage("x")) {
		t.Error("a stage is not recognised properly")
	}
	if model.Gestation != 114 {
		t.Errorf("gestation is %d days, want 114", model.Gestation)
	}
}

func TestFits(t *testing.T) {
	good := model.Barn{ID: "B-01", Kind: model.KindFinish, Pens: 2, Capacity: 100}
	if err := good.Fit(); err != nil {
		t.Errorf("a good barn does not check out: %v", err)
	}
	for name, bad := range map[string]model.Barn{
		"no number":   {Kind: model.KindFinish, Pens: 1, Capacity: 1},
		"bad kind":    {ID: "B", Kind: model.BarnKind("x"), Pens: 1, Capacity: 1},
		"no pens":     {ID: "B", Kind: model.KindFinish, Capacity: 1},
		"no capacity": {ID: "B", Kind: model.KindFinish, Pens: 1},
	} {
		if err := bad.Fit(); err == nil {
			t.Errorf("a barn with %s was accepted", name)
		}
	}

	sow := model.Sow{ID: "S-1", PenID: "P-1", Stage: model.StageEmpty, BornAt: model.Day(2026, 1, 1)}
	if err := sow.Fit(); err != nil {
		t.Errorf("a good sow does not check out: %v", err)
	}
	if sow.Carrying() {
		t.Error("an empty sow reports herself carrying")
	}
	sow.Stage = model.StagePregnant
	if !sow.Carrying() {
		t.Error("a pregnant sow does not report herself carrying")
	}

	batch := model.Batch{ID: "L-1", PenID: "P-1", InAt: model.Day(2026, 7, 1),
		InHead: 10, Head: 8, InWeightG: 1000, WeightG: 2000}
	if err := batch.Fit(); err != nil {
		t.Errorf("a good batch does not check out: %v", err)
	}
	batch.Dead, batch.Culled = 1, 1
	if got := batch.Gone(); got != 2 {
		t.Errorf("Gone = %d, want 2", got)
	}
	batch.Head = 11
	if err := batch.Fit(); err == nil {
		t.Error("a batch holding more head than it came in with was accepted")
	}

	sale := model.Sale{ID: "M-1", BatchID: "L-1", At: model.Day(2026, 8, 1),
		Head: 5, WeightG: 600000, DeductG: 3000, PriceCentsPerKg: 1680}
	if err := sale.Fit(); err != nil {
		t.Errorf("a good sale does not check out: %v", err)
	}
	if got := sale.NetG(); got != 597000 {
		t.Errorf("NetG = %d, want 597000", got)
	}
	sale.DeductG = sale.WeightG
	if err := sale.Fit(); err == nil {
		t.Error("a sale deducting its whole weight was accepted")
	}

	dose := model.Dose{ID: "D-1", BatchID: "L-1", Drug: "x", At: model.Day(2026, 8, 1)}
	if err := dose.Fit(); err != nil {
		t.Errorf("a good dose does not check out: %v", err)
	}
	dose.SowID = "S-1"
	if err := dose.Fit(); err == nil {
		t.Error("a dose naming both a batch and a sow was accepted")
	}
}
