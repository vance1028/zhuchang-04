// Command zhuchang keeps a pig farm's production ledger: what is standing in every
// barn, how the batches are growing, what feed they drew, which pigs are still inside
// a withdrawal period, and what the lots that went to market earned.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"zhuchang/internal/api"
	"zhuchang/internal/errs"
	"zhuchang/internal/model"
	"zhuchang/internal/page"
	"zhuchang/internal/report"
	"zhuchang/internal/scope"
	"zhuchang/internal/seed"
	"zhuchang/internal/store"
)

// Version is what the tool calls itself.
const Version = "zhuchang 1.0.0"

// Port is the port the server listens on by default.
const Port = "8840"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "zhuchang: %v\n", err)
		os.Exit(1)
	}
}

// run does one command.
func run(args []string, out io.Writer) error {
	st, err := seed.Load()
	if err != nil {
		return err
	}
	a := &app{out: out, store: st, report: report.New(st)}
	return a.do(args)
}

// app is one run of the tool.
type app struct {
	out    io.Writer
	store  *store.Store
	report *report.Service
}

// do picks the subcommand and runs it.
func (a *app) do(args []string) error {
	if len(args) == 0 {
		a.usage()
		return nil
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(a.out, Version)
		return nil
	case "help", "-h", "--help":
		a.usage()
		return nil
	case "overview":
		return a.overview(args[1:])
	case "barns":
		return a.barns(args[1:])
	case "pens":
		return a.pens(args[1:])
	case "sows":
		return a.sows(args[1:])
	case "batches":
		return a.batches(args[1:])
	case "feeds":
		return a.feeds(args[1:])
	case "standing":
		return a.standing(args[1:])
	case "growth":
		return a.growth(args[1:])
	case "card":
		return a.card(args[1:])
	case "losses":
		return a.losses(args[1:])
	case "sales":
		return a.sales(args[1:])
	case "withdrawal":
		return a.withdrawal(args[1:])
	case "book":
		return a.book(args[1:])
	case "ready":
		return a.ready(args[1:])
	case "move":
		return a.move(args[1:])
	case "serve":
		return a.serve(args[1:])
	default:
		return errs.New(errs.CodeBadRequest, "%q is not a zhuchang subcommand", args[0])
	}
}

// usage prints what the tool can do.
func (a *app) usage() {
	fmt.Fprintln(a.out, Version)
	fmt.Fprintln(a.out, "用法: zhuchang <子命令> [参数]")
	for _, line := range []string{
		"overview    全场总览",
		"barns       猪舍清单",
		"pens        栏位存栏与占栏率",
		"sows        母猪台账（可按阶段、可分页）",
		"batches     育肥批次台账（可分页）",
		"feeds       饲料清单",
		"standing    存栏结构（按猪舍、按母猪阶段）",
		"growth      全场生长汇总（日增重、料肉比、成活率）",
		"card        看一个批次的生长卡",
		"losses      死淘原因分布",
		"sales       出栏结算表",
		"withdrawal  停药期普查",
		"book        看一个批次的用药本",
		"ready       现在可以出栏的批次",
		"move        转群（母猪或批次换栏）",
		"serve       起 HTTP 服务",
		"version     版本",
	} {
		fmt.Fprintln(a.out, "  "+line)
	}
}

// flags builds a flag set that reports a bad request instead of leaving.
func flags(name string) *flag.FlagSet {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	return set
}

// parse reads a subcommand's flags.
func parse(set *flag.FlagSet, args []string) error {
	if err := set.Parse(args); err != nil {
		return errs.Wrap(errs.CodeBadRequest, err, "read the flags for %s", set.Name())
	}
	if set.NArg() > 0 {
		return errs.New(errs.CodeBadRequest, "%s does not take %q", set.Name(), set.Arg(0))
	}
	return nil
}

// scoped builds the terms of a query, and the cancel function that goes with them.
func (a *app) scoped(barn string, days int) (context.Context, context.CancelFunc, error) {
	now := a.store.Now()
	if days <= 0 {
		days = 30
	}
	to := model.StartOfDay(now).AddDate(0, 0, 1)
	span := scope.Span{From: to.AddDate(0, 0, -days), To: to}
	return scope.Of(context.Background(), barn, span, "console", true)
}

// table builds a writer that lines columns up.
func (a *app) table() *tabwriter.Writer {
	return tabwriter.NewWriter(a.out, 0, 0, 2, ' ', 0)
}

// asked builds a page request out of two flags.
func asked(number, size int) page.Ask {
	return page.Ask{Number: number, Size: size}
}

// overview prints the shape of the whole farm.
func (a *app) overview(args []string) error {
	set := flags("overview")
	barn := set.String("barn", "", "只看某个猪舍")
	days := set.Int("days", 30, "回看多少天")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, *days)
	if err != nil {
		return err
	}
	defer cancel()

	o, err := a.report.Of(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "口径 %s\n", o.Terms)
	fmt.Fprintf(a.out, "猪舍 %d 个，栏位 %d 个，母猪 %d 头，批次 %d 个，饲料 %d 种\n",
		o.Barns, o.Pens, o.Sows, o.Batches, o.Feeds)
	fmt.Fprintf(a.out, "存栏 %d 头，栏位容量 %d 头，占栏率 %s，紧张猪舍 %d 个\n",
		o.Head, o.Capacity, model.PermilleLabel(o.FillPermille), o.Tight)
	fmt.Fprintf(a.out, "怀孕待产 %d 头，哺乳 %d 头\n", o.Carrying, o.Nursing)
	fmt.Fprintf(a.out, "成活率 %s（%s），料肉比 %s，均重 %s\n",
		model.PermilleLabel(o.SurvivePermille), o.Band,
		model.RatioLabel(o.FeedPerGain), model.WeightLabel(o.AvgG))
	fmt.Fprintf(a.out, "停药期未过 %d 个批次，可出栏 %d 个批次\n", o.Holds, o.Ready)
	fmt.Fprintf(a.out, "期内出栏收入 %s\n", model.MoneyLabel(o.GrossCents))
	return nil
}

// barns prints the barns.
func (a *app) barns(args []string) error {
	set := flags("barns")
	if err := parse(set, args); err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "编号\t名称\t用途\t栏位\t容量\t状态")
	for _, one := range a.store.ListBarns() {
		state := "在用"
		if one.Closed {
			state = "停用"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%s\n",
			one.ID, one.Name, one.Kind, one.Pens, one.Capacity, state)
	}
	w.Flush()
	fmt.Fprintf(a.out, "共 %d 个猪舍\n", len(a.store.ListBarns()))
	return nil
}

// pens prints the pen board.
func (a *app) pens(args []string) error {
	set := flags("pens")
	barn := set.String("barn", "", "只看某个猪舍")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	rows, err := a.report.Pens(ctx)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "栏位\t猪舍\t名称\t容量\t存栏\t母猪\t余位\t占栏率\t状态")
	for _, row := range rows {
		state := "在用"
		if row.Closed {
			state = "停用"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s\n",
			row.PenID, row.BarnID, row.Name, row.Capacity, row.Head, row.Sows,
			row.Room, model.PermilleLabel(row.FillPermille), state)
	}
	w.Flush()
	fmt.Fprintf(a.out, "共 %d 个栏位\n", len(rows))
	return nil
}

// sows prints the sow board.
func (a *app) sows(args []string) error {
	set := flags("sows")
	barn := set.String("barn", "", "只看某个猪舍")
	stage := set.String("stage", "", "只看某个阶段")
	number := set.Int("page", 1, "第几页")
	size := set.Int("size", 20, "每页几条")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	out, err := a.report.SowBoard(ctx, asked(*number, *size), model.Stage(*stage))
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "耳号\t栏位\t胎次\t阶段\t日龄\t预产期\t还有")
	for _, row := range out.Rows {
		due := "-"
		left := "-"
		if row.Day != "" {
			due = row.Day
			left = model.DayLabelOf(row.DueInDays)
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%d\t%s\t%s\n",
			row.SowID, dashed(row.PenID), row.Parity, row.Stage, row.AgeDays, due, left)
	}
	w.Flush()
	fmt.Fprintln(a.out, out.Cut.Line())
	return nil
}

// dashed prints an empty string as a dash.
func dashed(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// batches prints the batch board.
func (a *app) batches(args []string) error {
	set := flags("batches")
	barn := set.String("barn", "", "只看某个猪舍")
	number := set.Int("page", 1, "第几页")
	size := set.Int("size", 20, "每页几条")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	out, err := a.report.Batches(ctx, asked(*number, *size))
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "批次\t栏位\t天数\t存栏\t均重\t日增重\t料肉比\t成活率\t评级\t可出栏")
	for _, row := range out.Rows {
		clear := "可以"
		if !row.Clear {
			clear = "停药中"
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			row.BatchID, row.PenID, row.Days, row.Head,
			model.WeightLabel(row.AvgG), model.WeightLabel(row.DailyGainG),
			model.RatioLabel(row.FeedPerGain), model.PermilleLabel(row.SurvivePermille),
			row.Band, clear)
	}
	w.Flush()
	fmt.Fprintln(a.out, out.Cut.Line())
	return nil
}

// feeds prints the rations.
func (a *app) feeds(args []string) error {
	set := flags("feeds")
	if err := parse(set, args); err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "编号\t名称\t适用\t吨价")
	for _, one := range a.store.ListFeeds() {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
			one.ID, one.Name, one.Kind, model.MoneyLabel(one.PriceCentsPerTon))
	}
	w.Flush()
	fmt.Fprintf(a.out, "共 %d 种饲料\n", len(a.store.ListFeeds()))
	return nil
}

// standing prints the stock board.
func (a *app) standing(args []string) error {
	set := flags("standing")
	barn := set.String("barn", "", "只看某个猪舍")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	board, err := a.report.Standing(ctx)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "猪舍\t名称\t用途\t容量\t存栏\t母猪\t余位\t占栏率\t紧张")
	for _, row := range board.Barns {
		tight := "否"
		if row.Tight {
			tight = "是"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\t%s\n",
			row.BarnID, row.Name, row.Kind, row.Capacity, row.Head, row.Sows,
			row.Room, model.PermilleLabel(row.FillPermille), tight)
	}
	w.Flush()
	fmt.Fprintf(a.out, "全场存栏 %d 头，容量 %d 头，占栏率 %s，余位 %d，紧张猪舍 %d 个\n",
		board.Head, board.Capacity, model.PermilleLabel(board.FillPermille),
		board.Room, board.Tight)

	sw := a.table()
	fmt.Fprintln(sw, "母猪阶段\t头数\t占比")
	for _, row := range board.ByStage {
		fmt.Fprintf(sw, "%s\t%d\t%s\n",
			row.Stage, row.Sows, model.PermilleLabel(row.SharePermille))
	}
	sw.Flush()
	return nil
}

// growth prints the growth roll.
func (a *app) growth(args []string) error {
	set := flags("growth")
	barn := set.String("barn", "", "只看某个猪舍")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	roll, err := a.report.Growth(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "批次 %d 个，入栏 %d 头，现存 %d 头，已出栏 %d 头\n",
		roll.Batches, roll.InHead, roll.Head, roll.Sold)
	fmt.Fprintf(a.out, "死亡 %d 头，淘汰 %d 头，成活率 %s（%s）\n",
		roll.Dead, roll.Culled, model.PermilleLabel(roll.SurvivePermille), roll.Band)
	fmt.Fprintf(a.out, "总增重 %s，总耗料 %s，料肉比 %s\n",
		model.WeightLabel(roll.GainG), model.WeightLabel(roll.FeedG),
		model.RatioLabel(roll.FeedPerGain))
	fmt.Fprintf(a.out, "现存均重 %s\n", model.WeightLabel(roll.AvgG))
	return nil
}

// card prints one batch's growth card.
func (a *app) card(args []string) error {
	set := flags("card")
	batch := set.String("batch", "", "批次号")
	if err := parse(set, args); err != nil {
		return err
	}
	if strings.TrimSpace(*batch) == "" {
		return errs.New(errs.CodeBadRequest, "card needs a -batch")
	}
	ctx, cancel, err := a.scoped("", 30)
	if err != nil {
		return err
	}
	defer cancel()

	c, err := a.report.Card(ctx, *batch)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "批次 %s，栏位 %s，已养 %d 天\n", c.BatchID, c.PenID, c.Days)
	fmt.Fprintf(a.out, "入栏 %d 头、均重 %s；现存 %d 头、均重 %s\n",
		c.InHead, model.WeightLabel(c.InAvgG), c.Head, model.WeightLabel(c.AvgG))
	fmt.Fprintf(a.out, "死亡 %d 头，淘汰 %d 头，已出栏 %d 头，成活率 %s（%s）\n",
		c.Dead, c.Culled, c.Sold, model.PermilleLabel(c.SurvivePermille), c.Band)
	fmt.Fprintf(a.out, "总增重 %s，日增重 %s，耗料 %s，料肉比 %s\n",
		model.WeightLabel(c.GainG), model.WeightLabel(c.DailyGainG),
		model.WeightLabel(c.FeedG), model.RatioLabel(c.FeedPerGain))
	return nil
}

// losses prints the losses by reason.
func (a *app) losses(args []string) error {
	set := flags("losses")
	barn := set.String("barn", "", "只看某个猪舍")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	rows, err := a.report.Losses(ctx)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "原因\t头数\t记录\t占比")
	head := 0
	for _, row := range rows {
		fmt.Fprintf(w, "%s\t%d\t%d\t%s\n",
			row.Reason, row.Head, row.Records, model.PermilleLabel(row.SharePermille))
		head += row.Head
	}
	w.Flush()
	fmt.Fprintf(a.out, "共 %d 类原因，合计 %d 头\n", len(rows), head)
	return nil
}

// sales prints the sale sheet.
func (a *app) sales(args []string) error {
	set := flags("sales")
	barn := set.String("barn", "", "只看某个猪舍")
	days := set.Int("days", 60, "回看多少天")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, *days)
	if err != nil {
		return err
	}
	defer cancel()

	sheet, err := a.report.Sheet(ctx)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "单号\t批次\t日期\t头数\t毛重\t扣重\t净重\t均重\t单价\t金额")
	for _, line := range sheet.Lines {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			line.SaleID, line.BatchID, line.Day, line.Head,
			model.WeightLabel(line.WeightG), model.WeightLabel(line.DeductG),
			model.WeightLabel(line.NetG), model.WeightLabel(line.AvgG),
			model.MoneyLabel(line.PriceCentsPerKg), model.MoneyLabel(line.GrossCents))
	}
	w.Flush()
	fmt.Fprintf(a.out, "共 %d 单，%d 头，净重 %s，均重 %s，扣重占比 %s\n",
		sheet.Sales, sheet.Head, model.WeightLabel(sheet.NetG),
		model.WeightLabel(sheet.AvgG), model.PermilleLabel(sheet.DeductPermille))
	fmt.Fprintf(a.out, "收入 %s，均价 %s/公斤，账目平衡 %t\n",
		model.MoneyLabel(sheet.GrossCents), model.MoneyLabel(sheet.AvgCentsPerKg),
		sheet.Balanced)
	return nil
}

// withdrawal prints the medicine sweep.
func (a *app) withdrawal(args []string) error {
	set := flags("withdrawal")
	barn := set.String("barn", "", "只看某个猪舍")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	swept, err := a.report.Swept(ctx)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "批次\t说明")
	for _, f := range swept.Findings {
		fmt.Fprintf(w, "%s\t%s\n", f.Where, f.Why)
	}
	w.Flush()
	fmt.Fprintf(a.out, "看了 %d 个批次，可出栏 %d 个，停药中 %d 个，问题 %d 类\n",
		swept.Looked, swept.Clear, swept.Total(), swept.Kinds())
	if len(swept.Buckets) > 0 {
		parts := make([]string, 0, len(swept.Buckets))
		for _, b := range swept.Buckets {
			parts = append(parts, fmt.Sprintf("%s %d", b.Code, b.Count))
		}
		fmt.Fprintf(a.out, "按类别 %s\n", strings.Join(parts, "，"))
	}
	return nil
}

// book prints one batch's medicine book.
func (a *app) book(args []string) error {
	set := flags("book")
	batch := set.String("batch", "", "批次号")
	if err := parse(set, args); err != nil {
		return err
	}
	if strings.TrimSpace(*batch) == "" {
		return errs.New(errs.CodeBadRequest, "book needs a -batch")
	}
	ctx, cancel, err := a.scoped("", 30)
	if err != nil {
		return err
	}
	defer cancel()

	b, err := a.report.Book(ctx, *batch)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "单号\t药品\t日期\t停药天数")
	for _, dose := range b.Doses {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\n",
			dose.ID, dose.Drug, model.DayLabel(dose.At), dose.WithdrawDays)
	}
	w.Flush()
	if b.Clear {
		fmt.Fprintf(a.out, "批次 %s 现在可以出栏\n", b.BatchID)
		return nil
	}
	fmt.Fprintf(a.out, "批次 %s 停药至 %s，还有 %d 条未过\n",
		b.BatchID, model.DayLabel(b.ClearAt), len(b.Holds))
	for _, hold := range b.Holds {
		fmt.Fprintln(a.out, "  "+hold.Label())
	}
	return nil
}

// ready prints the batches that may go to market now.
func (a *app) ready(args []string) error {
	set := flags("ready")
	barn := set.String("barn", "", "只看某个猪舍")
	if err := parse(set, args); err != nil {
		return err
	}
	ctx, cancel, err := a.scoped(*barn, 30)
	if err != nil {
		return err
	}
	defer cancel()

	rows, err := a.report.Ready(ctx)
	if err != nil {
		return err
	}
	w := a.table()
	fmt.Fprintln(w, "批次\t栏位\t存栏\t总重")
	for _, one := range rows {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n",
			one.ID, one.PenID, one.Head, model.WeightLabel(one.WeightG))
	}
	w.Flush()
	fmt.Fprintf(a.out, "可出栏 %d 个批次\n", len(rows))
	return nil
}

// move moves a sow or a batch into another pen.
func (a *app) move(args []string) error {
	set := flags("move")
	sow := set.String("sow", "", "母猪耳号")
	batch := set.String("batch", "", "批次号")
	pen := set.String("pen", "", "目标栏位")
	if err := parse(set, args); err != nil {
		return err
	}
	if strings.TrimSpace(*pen) == "" {
		return errs.New(errs.CodeBadRequest, "move needs a -pen")
	}
	if (*sow == "") == (*batch == "") {
		return errs.New(errs.CodeBadRequest, "move needs either a -sow or a -batch")
	}

	if *sow != "" {
		before, err := a.store.Sow(*sow)
		if err != nil {
			return err
		}
		if err := a.store.MoveSow(*sow, *pen); err != nil {
			return err
		}
		after, err := a.store.Sow(*sow)
		if err != nil {
			return err
		}
		fmt.Fprintf(a.out, "母猪 %s 从 %s 转到 %s\n",
			after.ID, dashed(before.PenID), after.PenID)
		fmt.Fprintf(a.out, "目标栏位 %s 现存 %d 头\n", *pen, a.store.HeadInPen(*pen))
		return nil
	}

	before, err := a.store.Batch(*batch)
	if err != nil {
		return err
	}
	if err := a.store.MoveBatch(*batch, *pen); err != nil {
		return err
	}
	after, err := a.store.Batch(*batch)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "批次 %s（%d 头）从 %s 转到 %s\n",
		after.ID, after.Head, before.PenID, after.PenID)
	fmt.Fprintf(a.out, "目标栏位 %s 现存 %d 头\n", *pen, a.store.HeadInPen(*pen))
	return nil
}

// serve runs the HTTP server.
func (a *app) serve(args []string) error {
	set := flags("serve")
	addr := set.String("addr", "127.0.0.1:"+Port, "监听地址")
	if err := parse(set, args); err != nil {
		return err
	}
	return api.Serve(*addr, api.Deps{Store: a.store, Report: a.report})
}
