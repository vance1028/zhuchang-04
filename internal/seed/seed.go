// Package seed is the demonstration farm the ledger ships with, so every subcommand
// and every route prints something without a real farm behind it.
package seed

import (
	"time"

	"zhuchang/internal/model"
	"zhuchang/internal/store"
)

// Now is the instant the demonstration farm is pinned to.
func Now() time.Time {
	return model.At(2026, time.August, 16, 16, 0)
}

// at builds an instant in August 2026.
func at(day, hour, minute int) time.Time {
	return model.At(2026, time.August, day, hour, minute)
}

// day builds midnight of a day in 2026.
func day(month time.Month, d int) time.Time {
	return model.Day(2026, month, d)
}

// Load builds the demonstration farm.
func Load() (*store.Store, error) {
	st := store.New(Now())

	for _, barn := range []model.Barn{
		{ID: "B-01", Name: "一号妊娠舍", Kind: model.KindGestation, Pens: 4, Capacity: 120},
		{ID: "B-02", Name: "二号产房", Kind: model.KindFarrow, Pens: 3, Capacity: 36},
		{ID: "B-03", Name: "三号保育舍", Kind: model.KindNursery, Pens: 3, Capacity: 300},
		{ID: "B-04", Name: "四号育肥舍", Kind: model.KindFinish, Pens: 4, Capacity: 480},
		{ID: "B-05", Name: "五号育肥舍", Kind: model.KindFinish, Pens: 2, Capacity: 240, Closed: true},
	} {
		if err := st.PutBarn(barn); err != nil {
			return nil, err
		}
	}

	for _, pen := range []model.Pen{
		{ID: "P-101", BarnID: "B-01", Name: "妊娠一栏", Capacity: 30},
		{ID: "P-102", BarnID: "B-01", Name: "妊娠二栏", Capacity: 30},
		{ID: "P-103", BarnID: "B-01", Name: "妊娠三栏", Capacity: 30},
		{ID: "P-104", BarnID: "B-01", Name: "妊娠四栏", Capacity: 30},
		{ID: "P-201", BarnID: "B-02", Name: "产房一栏", Capacity: 12},
		{ID: "P-202", BarnID: "B-02", Name: "产房二栏", Capacity: 12},
		{ID: "P-203", BarnID: "B-02", Name: "产房三栏", Capacity: 12},
		{ID: "P-301", BarnID: "B-03", Name: "保育一栏", Capacity: 100},
		{ID: "P-302", BarnID: "B-03", Name: "保育二栏", Capacity: 100},
		{ID: "P-303", BarnID: "B-03", Name: "保育三栏", Capacity: 100},
		{ID: "P-401", BarnID: "B-04", Name: "育肥一栏", Capacity: 120},
		{ID: "P-402", BarnID: "B-04", Name: "育肥二栏", Capacity: 120},
		{ID: "P-403", BarnID: "B-04", Name: "育肥三栏", Capacity: 120},
		{ID: "P-404", BarnID: "B-04", Name: "育肥四栏", Capacity: 120},
		{ID: "P-501", BarnID: "B-05", Name: "育肥五栏", Capacity: 120, Closed: true},
		{ID: "P-502", BarnID: "B-05", Name: "育肥六栏", Capacity: 120, Closed: true},
	} {
		if err := st.PutPen(pen); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Sow{
		{ID: "S-001", PenID: "P-101", Parity: 3, Stage: model.StagePregnant,
			BredAt: day(time.May, 20), DueAt: day(time.September, 11), BornAt: day(time.January, 8)},
		{ID: "S-002", PenID: "P-101", Parity: 2, Stage: model.StagePregnant,
			BredAt: day(time.May, 26), DueAt: day(time.September, 17), BornAt: day(time.February, 2)},
		{ID: "S-003", PenID: "P-101", Parity: 5, Stage: model.StageBred,
			BredAt: day(time.August, 10), DueAt: day(time.December, 2), BornAt: day(time.March, 14)},
		{ID: "S-004", PenID: "P-102", Parity: 1, Stage: model.StageBred,
			BredAt: day(time.August, 14), DueAt: day(time.December, 6), BornAt: day(time.April, 1)},
		{ID: "S-005", PenID: "P-102", Parity: 4, Stage: model.StageEmpty,
			BornAt: day(time.January, 20)},
		{ID: "S-006", PenID: "P-102", Parity: 0, Stage: model.StageEmpty,
			BornAt: day(time.June, 5)},
		{ID: "S-007", PenID: "P-103", Parity: 6, Stage: model.StagePregnant,
			BredAt: day(time.June, 2), DueAt: day(time.September, 24), BornAt: day(time.February, 18)},
		{ID: "S-008", PenID: "P-201", Parity: 3, Stage: model.StageNursing,
			BredAt: day(time.April, 12), DueAt: day(time.August, 4), BornAt: day(time.January, 30)},
		{ID: "S-009", PenID: "P-201", Parity: 2, Stage: model.StageNursing,
			BredAt: day(time.April, 18), DueAt: day(time.August, 10), BornAt: day(time.March, 3)},
		{ID: "S-010", PenID: "P-202", Parity: 7, Stage: model.StageNursing,
			BredAt: day(time.April, 22), DueAt: day(time.August, 14), BornAt: day(time.January, 12)},
		{ID: "S-011", PenID: "P-104", Parity: 8, Stage: model.StageEmpty,
			BornAt: day(time.January, 5)},
		{ID: "S-012", Parity: 9, Stage: model.StageCulled, BornAt: day(time.January, 2)},
	} {
		if err := st.PutSow(one); err != nil {
			return nil, err
		}
	}

	for _, batch := range []model.Batch{
		{ID: "L-2601", PenID: "P-301", InAt: at(2, 9, 0), InHead: 96, Head: 92,
			InWeightG: 672000, WeightG: 1932000, WeighedAt: at(15, 9, 0), Dead: 3, Culled: 1},
		{ID: "L-2602", PenID: "P-302", InAt: at(6, 9, 0), InHead: 88, Head: 86,
			InWeightG: 616000, WeightG: 1462000, WeighedAt: at(15, 9, 0), Dead: 2},
		{ID: "L-2603", PenID: "P-401", InAt: day(time.June, 18), InHead: 112, Head: 108,
			InWeightG: 2800000, WeightG: 11880000, WeighedAt: at(15, 10, 0), Dead: 2, Culled: 2},
		{ID: "L-2604", PenID: "P-402", InAt: day(time.July, 2), InHead: 104, Head: 100,
			InWeightG: 2704000, WeightG: 9500000, WeighedAt: at(15, 10, 0), Dead: 3, Culled: 1},
		{ID: "L-2605", PenID: "P-403", InAt: day(time.July, 20), InHead: 100, Head: 97,
			InWeightG: 2500000, WeightG: 6790000, WeighedAt: at(15, 10, 0), Dead: 3},
		{ID: "L-2606", PenID: "P-404", InAt: day(time.March, 8), InHead: 120, Head: 0,
			InWeightG: 3000000, WeightG: 0, WeighedAt: day(time.July, 28), Dead: 4, Culled: 3, Sold: 113},
		// L-2607 carries a data entry slip: it was weighed before it came in.
		{ID: "L-2607", PenID: "P-303", InAt: at(10, 9, 0), InHead: 60, Head: 60,
			InWeightG: 480000, WeightG: 660000, WeighedAt: at(1, 9, 0)},
	} {
		if err := st.PutBatch(batch); err != nil {
			return nil, err
		}
	}

	for _, feed := range []model.Feed{
		{ID: "F-01", Name: "教槽料", Kind: model.KindNursery, PriceCentsPerTon: 980000},
		{ID: "F-02", Name: "保育料", Kind: model.KindNursery, PriceCentsPerTon: 620000},
		{ID: "F-03", Name: "育肥前期料", Kind: model.KindFinish, PriceCentsPerTon: 410000},
		{ID: "F-04", Name: "育肥后期料", Kind: model.KindFinish, PriceCentsPerTon: 385000},
		{ID: "F-05", Name: "妊娠母猪料", Kind: model.KindGestation, PriceCentsPerTon: 430000},
	} {
		if err := st.PutFeed(feed); err != nil {
			return nil, err
		}
	}

	for _, draw := range []model.Intake{
		{ID: "I-0001", BatchID: "L-2601", FeedID: "F-01", At: at(4, 8, 0), Grams: 420000},
		{ID: "I-0002", BatchID: "L-2601", FeedID: "F-02", At: at(9, 8, 0), Grams: 980000},
		{ID: "I-0003", BatchID: "L-2601", FeedID: "F-02", At: at(14, 8, 0), Grams: 1120000},
		{ID: "I-0004", BatchID: "L-2602", FeedID: "F-01", At: at(8, 8, 0), Grams: 360000},
		{ID: "I-0005", BatchID: "L-2602", FeedID: "F-02", At: at(13, 8, 0), Grams: 840000},
		{ID: "I-0006", BatchID: "L-2603", FeedID: "F-03", At: day(time.July, 6), Grams: 9600000},
		{ID: "I-0007", BatchID: "L-2603", FeedID: "F-04", At: day(time.August, 1), Grams: 12400000},
		{ID: "I-0008", BatchID: "L-2603", FeedID: "F-04", At: at(12, 8, 0), Grams: 3800000},
		{ID: "I-0009", BatchID: "L-2604", FeedID: "F-03", At: day(time.July, 18), Grams: 7200000},
		{ID: "I-0010", BatchID: "L-2604", FeedID: "F-04", At: at(7, 8, 0), Grams: 9100000},
		{ID: "I-0011", BatchID: "L-2605", FeedID: "F-03", At: day(time.August, 3), Grams: 5600000},
		{ID: "I-0012", BatchID: "L-2605", FeedID: "F-03", At: at(13, 8, 0), Grams: 4200000},
		{ID: "I-0013", BatchID: "L-2606", FeedID: "F-04", At: day(time.July, 10), Grams: 21600000},
	} {
		if err := st.PutIntake(draw); err != nil {
			return nil, err
		}
	}

	for _, dose := range []model.Dose{
		{ID: "D-0001", BatchID: "L-2601", Drug: "猪瘟疫苗", At: at(5, 9, 0), WithdrawDays: 0},
		{ID: "D-0002", BatchID: "L-2601", Drug: "泰乐菌素", At: at(12, 9, 0), WithdrawDays: 14},
		{ID: "D-0003", BatchID: "L-2602", Drug: "猪瘟疫苗", At: at(9, 9, 0), WithdrawDays: 0},
		{ID: "D-0004", BatchID: "L-2603", Drug: "圆环疫苗", At: day(time.July, 4), WithdrawDays: 0},
		{ID: "D-0005", BatchID: "L-2604", Drug: "阿莫西林", At: at(14, 9, 0), WithdrawDays: 21},
		{ID: "D-0006", BatchID: "L-2605", Drug: "伊维菌素", At: at(15, 9, 0), WithdrawDays: 28},
		{ID: "D-0007", SowID: "S-003", Drug: "细小病毒疫苗", At: at(11, 9, 0), WithdrawDays: 0},
		{ID: "D-0008", SowID: "S-008", Drug: "缩宫素", At: at(4, 9, 0), WithdrawDays: 7},
	} {
		if err := st.PutDose(dose); err != nil {
			return nil, err
		}
	}

	for _, loss := range []model.Death{
		{ID: "X-0001", BatchID: "L-2601", At: at(5, 7, 0), Head: 2, Reason: "腹泻"},
		{ID: "X-0002", BatchID: "L-2601", At: at(11, 7, 0), Head: 1, Reason: "压死"},
		{ID: "X-0003", BatchID: "L-2601", At: at(13, 7, 0), Head: 1, Culled: true, Reason: "弱仔"},
		{ID: "X-0004", BatchID: "L-2602", At: at(10, 7, 0), Head: 2, Reason: "腹泻"},
		{ID: "X-0005", BatchID: "L-2603", At: day(time.July, 9), Head: 2, Reason: "呼吸道"},
		{ID: "X-0006", BatchID: "L-2603", At: at(3, 7, 0), Head: 2, Culled: true, Reason: "僵猪"},
		{ID: "X-0007", BatchID: "L-2604", At: day(time.July, 25), Head: 3, Reason: "呼吸道"},
		{ID: "X-0008", BatchID: "L-2604", At: at(8, 7, 0), Head: 1, Culled: true, Reason: "腿病"},
		{ID: "X-0009", BatchID: "L-2605", At: at(6, 7, 0), Head: 3, Reason: "应激"},
		{ID: "X-0010", BatchID: "L-2606", At: day(time.May, 4), Head: 4, Reason: "呼吸道"},
		{ID: "X-0011", BatchID: "L-2606", At: day(time.June, 12), Head: 3, Culled: true, Reason: "僵猪"},
	} {
		if err := st.PutDeath(loss); err != nil {
			return nil, err
		}
	}

	for _, one := range []model.Sale{
		{ID: "M-0001", BatchID: "L-2606", At: day(time.July, 28), Head: 60,
			WeightG: 7200000, DeductG: 36000, PriceCentsPerKg: 1680},
		{ID: "M-0002", BatchID: "L-2606", At: at(4, 8, 0), Head: 53,
			WeightG: 6519000, DeductG: 32000, PriceCentsPerKg: 1725},
	} {
		if err := st.PutSale(one); err != nil {
			return nil, err
		}
	}
	return st, nil
}
