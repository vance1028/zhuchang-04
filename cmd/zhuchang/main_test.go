package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"zhuchang/internal/errs"
	"zhuchang/internal/report"
	"zhuchang/internal/seed"
)

// promptly is how long any one subcommand may take. Everything is in memory, so a
// subcommand that has not come back in this long is not slow, it is stuck.
const promptly = 3 * time.Second

// ran does one command and hands back what it printed and the failure, if any.
//
// The command runs under a watchdog: a subcommand that never comes back would
// otherwise hang the whole run until the test binary's own timeout killed it,
// which says nothing about which subcommand went wrong.
func ran(t *testing.T, args ...string) (string, error) {
	t.Helper()
	st, err := seed.Load()
	if err != nil {
		t.Fatalf("load the demonstration farm: %v", err)
	}
	var out bytes.Buffer
	a := &app{out: &out, store: st, report: report.New(st)}

	done := make(chan error, 1)
	go func() { done <- a.do(args) }()
	select {
	case err := <-done:
		// The command has to have finished before the buffer is read.
		return out.String(), err
	case <-time.After(promptly):
		t.Fatalf("zhuchang %s did not come back within %s",
			strings.Join(args, " "), promptly)
		return "", nil
	}
}

// ok runs a command and fails the test if it did not work.
func ok(t *testing.T, args ...string) string {
	t.Helper()
	out, err := ran(t, args...)
	if err != nil {
		t.Fatalf("zhuchang %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func carries(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("the output does not carry %q:\n%s", want, text)
		}
	}
}

func TestVersionAndHelp(t *testing.T) {
	carries(t, ok(t, "version"), Version)
	carries(t, ok(t, "help"), "用法: zhuchang", "overview", "withdrawal", "move")
	carries(t, ok(t), "用法: zhuchang")
}

func TestOverviewCommand(t *testing.T) {
	out := ok(t, "overview")
	carries(t, out,
		"口径 全场 2026-07-18~2026-08-17",
		"猪舍 5 个，栏位 16 个，母猪 12 头，批次 7 个，饲料 5 种",
		"存栏 554 头，栏位容量 1176 头，占栏率 47.1%，紧张猪舍 0 个",
		"怀孕待产 5 头，哺乳 3 头",
		"成活率 96.5%（良），料肉比 3.391，均重 59.3公斤",
		"停药期未过 4 个批次，可出栏 3 个批次",
		"期内出栏收入 232255.95元",
	)

	barn := ok(t, "overview", "-barn", "B-04")
	carries(t, barn, "口径 B-04", "存栏 305 头，栏位容量 480 头，占栏率 63.5%")
}

func TestBarnsAndPensCommands(t *testing.T) {
	carries(t, ok(t, "barns"), "B-01", "一号妊娠舍", "gestation", "停用", "共 5 个猪舍")
	out := ok(t, "pens")
	carries(t, out, "P-301", "92", "92.0%", "P-401", "90.0%", "共 16 个栏位")
	carries(t, ok(t, "pens", "-barn", "B-01"), "共 4 个栏位")
}

func TestSowsCommand(t *testing.T) {
	out := ok(t, "sows")
	carries(t, out,
		"S-001", "pregnant", "2026-09-11", "26天",
		"第 1 页，本页 12 条（第 1~12 条），共 12 条、1 页",
	)
	carries(t, ok(t, "sows", "-stage", "pregnant"), "第 1 页，本页 3 条（第 1~3 条），共 3 条、1 页")
	carries(t, ok(t, "sows", "-page", "2", "-size", "5"),
		"第 2 页，本页 5 条（第 6~10 条），共 12 条、3 页")
	carries(t, ok(t, "sows", "-page", "9", "-size", "5"),
		"第 9 页，本页 0 条，共 12 条、3 页")
}

func TestBatchesCommand(t *testing.T) {
	out := ok(t, "batches")
	carries(t, out,
		"L-2605", "2.245", "停药中",
		"L-2603", "110.0公斤", "可以",
		"L-2607", "100.0%", "优",
		"第 1 页，本页 7 条（第 1~7 条），共 7 条、1 页",
	)
	carries(t, ok(t, "batches", "-page", "2", "-size", "3"),
		"第 2 页，本页 3 条（第 4~6 条），共 7 条、3 页")
	carries(t, ok(t, "batches", "-page", "9", "-size", "3"),
		"第 9 页，本页 0 条，共 7 条、3 页")
}

func TestFeedsCommand(t *testing.T) {
	carries(t, ok(t, "feeds"), "F-01", "教槽料", "9800.00元", "共 5 种饲料")
}

func TestStandingCommand(t *testing.T) {
	out := ok(t, "standing")
	carries(t, out,
		"B-03", "238", "79.3%",
		"B-04", "305", "63.5%",
		"全场存栏 554 头，容量 1176 头，占栏率 47.1%，余位 382，紧张猪舍 0 个",
		"empty", "25.0%", "bred", "16.7%", "culled", "8.3%",
	)
}

func TestGrowthCommand(t *testing.T) {
	out := ok(t, "growth")
	carries(t, out,
		"批次 7 个，入栏 680 头，现存 543 头，已出栏 113 头",
		"死亡 17 头，淘汰 7 头，成活率 96.5%（良）",
		"总增重 22773.0公斤，总耗料 77220.0公斤，料肉比 3.391",
		"现存均重 59.3公斤",
	)
	carries(t, ok(t, "growth", "-barn", "B-03"), "批次 3 个，入栏 244 头，现存 238 头")
}

func TestCardCommand(t *testing.T) {
	out := ok(t, "card", "-batch", "L-2603")
	carries(t, out,
		"批次 L-2603，栏位 P-401，已养 59 天",
		"入栏 112 头、均重 25.0公斤；现存 108 头、均重 110.0公斤",
		"死亡 2 头，淘汰 2 头，已出栏 0 头，成活率 96.4%（良）",
		"总增重 9180.0公斤，日增重 1.4公斤，耗料 25800.0公斤，料肉比 2.810",
	)
	if _, err := ran(t, "card"); err == nil {
		t.Error("a card with no batch was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
	if _, err := ran(t, "card", "-batch", "L-9999"); err == nil {
		t.Error("a card for a batch that is not on the books was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}
}

func TestLossesCommand(t *testing.T) {
	carries(t, ok(t, "losses"),
		"呼吸道", "37.5%", "僵猪", "20.8%", "共 7 类原因，合计 24 头")
}

func TestSalesCommand(t *testing.T) {
	out := ok(t, "sales")
	carries(t, out,
		"M-0002", "L-2606", "2026-08-04", "111900.75元",
		"M-0001", "2026-07-28", "120355.20元",
		"共 2 单，113 头，净重 13651.0公斤，均重 121.4公斤，扣重占比 0.5%",
		"收入 232255.95元，均价 17.01元/公斤，账目平衡 true",
	)
}

func TestWithdrawalCommand(t *testing.T) {
	out := ok(t, "withdrawal")
	carries(t, out,
		"L-2601", "泰乐菌素", "2026-08-26",
		"L-2605", "伊维菌素", "2026-09-12",
		"L-2607", "was weighed on 2026-08-01, before it came in on 2026-08-10",
		"看了 7 个批次，可出栏 3 个，停药中 4 个，问题 2 类",
		"按类别 WITHDRAWAL 3，INTERNAL 1",
	)
}

func TestBookCommand(t *testing.T) {
	carries(t, ok(t, "book", "-batch", "L-2605"),
		"D-0006", "伊维菌素", "28",
		"批次 L-2605 停药至 2026-09-12，还有 1 条未过",
		"伊维菌素 停药至 2026-09-12，还有 27天",
	)
	carries(t, ok(t, "book", "-batch", "L-2602"),
		"D-0003", "猪瘟疫苗", "批次 L-2602 现在可以出栏")
	if _, err := ran(t, "book"); err == nil {
		t.Error("a book with no batch was accepted")
	}
}

func TestReadyCommand(t *testing.T) {
	carries(t, ok(t, "ready"),
		"L-2603", "11880.0公斤", "L-2602", "L-2607", "可出栏 3 个批次")
}

func TestMoveCommand(t *testing.T) {
	carries(t, ok(t, "move", "-sow", "S-005", "-pen", "P-103"),
		"母猪 S-005 从 P-102 转到 P-103", "目标栏位 P-103 现存 2 头")
	carries(t, ok(t, "move", "-batch", "L-2605", "-pen", "P-404"),
		"批次 L-2605（97 头）从 P-403 转到 P-404", "目标栏位 P-404 现存 97 头")

	if _, err := ran(t, "move", "-sow", "S-001"); err == nil {
		t.Error("a move with no pen was accepted")
	}
	if _, err := ran(t, "move", "-pen", "P-101"); err == nil {
		t.Error("a move with neither a sow nor a batch was accepted")
	}
	if _, err := ran(t, "move", "-sow", "S-001", "-batch", "L-2601", "-pen", "P-101"); err == nil {
		t.Error("a move naming both a sow and a batch was accepted")
	}
	if _, err := ran(t, "move", "-sow", "S-001", "-pen", "P-999"); err == nil {
		t.Error("a move into a pen that is not on the books was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeNotFound {
		t.Errorf("the failure carries code %q, want NOT_FOUND", code)
	}
}

func TestUnknownSubcommand(t *testing.T) {
	if _, err := ran(t, "nonsense"); err == nil {
		t.Error("an unknown subcommand was accepted")
	} else if code := errs.CodeOf(err); code != errs.CodeBadRequest {
		t.Errorf("the failure carries code %q, want BAD_REQUEST", code)
	}
	if _, err := ran(t, "overview", "-nonsense"); err == nil {
		t.Error("an unknown flag was accepted")
	}
	if _, err := ran(t, "overview", "extra"); err == nil {
		t.Error("a stray argument was accepted")
	}
}
