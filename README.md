# zhuchang

一个猪场生产台账的后端与命令行。纯 Go，只用标准库，没有第三方依赖，也不访问任何外部服务。

台账管的是一个自繁自养猪场：猪舍按用途分（妊娠舍、产房、保育舍、育肥舍），每个猪舍切成若干
栏位；母猪按胎次和阶段（空怀、已配、妊娠、哺乳、淘汰）在栏位间流转；育肥猪按批次入栏，
记入栏头数与总重，之后按批次记领料、用药、死淘、称重和出栏。台账在这些原始记录上算出：
存栏结构与占栏率、日增重与料肉比、成活率、死淘原因分布、停药期是否已过、出栏结算与均价。

## 装与跑

```sh
go build -o zhuchang ./cmd/zhuchang
./zhuchang overview
./zhuchang serve -addr 127.0.0.1:8840
```

不带参数或 `zhuchang help` 会打印子命令一览。台账自带一份演示数据（钉在 2026-08-16 16:00
+08:00），所以每个子命令和每条路由都能直接出东西。

## 子命令

| 子命令 | 做什么 |
| --- | --- |
| `overview` | 全场总览：存栏、占栏率、成活率、料肉比、停药期、出栏收入 |
| `barns` | 猪舍清单 |
| `pens` | 栏位存栏与占栏率，可 `-barn` 收窄 |
| `sows` | 母猪台账，可 `-stage` 收窄，可 `-page`/`-size` 分页 |
| `batches` | 育肥批次台账，可分页 |
| `feeds` | 饲料清单与吨价 |
| `standing` | 存栏结构：按猪舍一张表，按母猪阶段一张表 |
| `growth` | 全场生长汇总：入栏、现存、死淘、成活率、总增重、总耗料、料肉比 |
| `card -batch <批次>` | 一个批次的生长卡 |
| `losses` | 死淘原因分布 |
| `sales` | 出栏结算表：毛重、扣重、净重、均重、单价、金额、账目是否平衡 |
| `withdrawal` | 停药期普查，按类别归堆 |
| `book -batch <批次>` | 一个批次的用药本与未过的停药期 |
| `ready` | 现在可以出栏的批次 |
| `move -sow/-batch <编号> -pen <栏位>` | 转群 |
| `serve` | 起 HTTP 服务 |
| `version` | 版本 |

## HTTP

共 24 条路由：1 条 `GET /healthz`、21 条只读 `GET`、2 条写入 `POST`（转群）。

只读的账面路由（`/api/barns`、`/api/pens`、`/api/sows`、`/api/batches`、`/api/feeds`）不需要头。
报表路由（`/api/report/...`、`/api/batches/{id}/card`、`/api/batches/{id}/book`）需要
查询口径，因此必须带 `X-Actor` 头（说明谁在问，用于记账），可选 `X-Barn` 头把口径收窄到
一个猪舍，可选 `?days=N` 改回看天数，分页用 `?page=&size=`。

服务本身**没有鉴权**：`X-Actor` 只是记账用的署名，不是身份验证。只供本地与容器内使用。

失败按类别对应 HTTP 状态：`BAD_REQUEST` 400、`NOT_FOUND` 404、`NO_SCOPE` 403、
`FULL` 409、`WITHDRAWAL` 409、`NO_ROWS` 409、`INTERNAL` 500。

## 单位与口径

- 重量一律以**克**存放，打印时折成公斤（`660000` → `660.0公斤`）。
- 金额一律以**分**存放，打印时折成元（`23225595` → `232255.95元`）。
- 比率一律以**千分之几**存放：成活率、占栏率、占比按百分比打印（`965` → `96.5%`），
  料肉比按比值打印（`3391` → `3.391`）。
- 「天数」按日历天算：同一天是 0 天。

## 包

| 包 | 做什么 |
| --- | --- |
| `internal/errs` | 失败的类别、HTTP 状态、包装与链 |
| `internal/model` | 猪舍、栏位、母猪、批次、饲料、领料、用药、死淘、出栏，以及各种打印 |
| `internal/rate` | 比率（千分之几）的统一算法与评级 |
| `internal/page` | 分页 |
| `internal/scope` | 查询口径（猪舍、跨度、谁在问）与期限 |
| `internal/store` | 内存账本，读写锁 |
| `internal/stock` | 存栏结构与占栏率 |
| `internal/growth` | 日增重、均重、料肉比、成活率 |
| `internal/health` | 用药本、停药期、可否出栏 |
| `internal/sale` | 出栏结算 |
| `internal/report` | 总览与各张报表 |
| `internal/api` | HTTP |
| `internal/seed` | 演示数据 |
| `cmd/zhuchang` | 命令行 |

## 开发

```sh
gofmt -l .
go vet ./...
go test ./... -count=1
```

容器里跑同一套（`verify` 阶段就是干这个的）：

```sh
docker build --target verify -t zhuchang-verify .
```

编出静态二进制并跑一次：

```sh
docker build --target runtime -t zhuchang .
docker run --rm zhuchang overview
docker run --rm -p 8840:8840 zhuchang serve -addr 0.0.0.0:8840
```
