# Bug Reproduction

## 包的性质

当前 test_model_fix 保存的是被测模型修复后的结果源码，不是初始含 Bug 源码。要复现原始缺陷，必须检出下面固定的 parent SHA；不要在当前修复结果源码上期待重新出现修复前失败。生成系统使用的可信验证补丁和完整验证日志仅在本地留存，不提交到结果分支。

## 问题现象

全场总览和停药期普查一跑就崩：panic: runtime error: invalid memory address or nil pointer dereference，帮我修掉。

停药期普查会把看到的每个失败归到一类里再数个数（停药期未过一类、批次数据自相矛盾一类，等等）。归类的时候要先问一句「这是不是我们自己造的失败」，那个助手会连着回一个「有没有」；从别的层上来的失败没有我们的类别，该归到 INTERNAL，而不是当成有类别去读。现在的表现（演示数据 7 个批次，其中 L-2607 的称重日期早于入栏日期，这条自相矛盾会从更底下那层冒出来）：

1. zhuchang overview 退出码 2，直接 panic: runtime error: invalid memory address or nil pointer dereference；
2. zhuchang withdrawal 同样崩；zhuchang overview -barn B-03 也崩；
3. HTTP 的 /api/report/overview 与 /api/report/withdrawal 都是 500；
4. 拿一个普通的 errors.New 造的失败去归类，立刻崩；拿一个从别的层包上来、不带我们类别的失败去归类，也崩；
5. 拿我们自己造的失败去归类完全正常：类别对、说明文字对、「是我们的」答 true；
6. 空失败（nil）归类也正常，返回一张空的归类；
7. zhuchang overview -barn B-04 与 zhuchang withdrawal -barn B-04 完全正常——那个口径里没有那条从别的层上来的失败；
8. zhuchang book -batch L-2605 与 book -batch L-2602（一个批次的用药本）完全正常；
9. 停药期本身算得对：可出栏 3 个、停药中 4 个这两个数在别处（ready / batches）都对。

复现：拿一个 errors.New("某个别处的失败") 去归类。

期望行为：
- 从别处上来、不带我们类别的失败归到 INTERNAL，「是我们的」答 false，说明文字取那个失败自己的文字；
- 我们自己造的失败归到它自己的类别，「是我们的」答 true，说明文字取它自己的说明；
- 空失败返回一张空的归类；
- 不管失败从哪来，归类都不许崩；
- 停药期普查能把 7 个批次看完，按类别归堆（WITHDRAWAL 3、INTERNAL 1），并打出「可出栏 3 个，停药中 4 个，问题 2 类」；
- zhuchang overview 与 withdrawal 退出码 0。

仓库里已有覆盖这个行为的测试。修完请保证 go test ./... 全绿。

## 含 Bug 版本

- 仓库：vance1028/zhuchang-04
- 仓库地址：https://github.com/vance1028/zhuchang-04.git
- parent SHA：f25bdd1ebb3faa27fd5d276965d4134030e5ae16

## 复现步骤

```bash
git clone -- https://github.com/vance1028/zhuchang-04.git bug-repro
cd bug-repro
git checkout --detach f25bdd1ebb3faa27fd5d276965d4134030e5ae16
go test ./internal/health/ -run TestFile -count=1 -v
```

## 双架构完整错误信息

### linux/amd64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/health/ -run TestFile -count=1 -v
=== RUN   TestFileAFailureFromAnotherLayer
--- FAIL: TestFileAFailureFromAnotherLayer (0.00s)
panic: runtime error: invalid memory address or nil pointer dereference [recovered]
	panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x8 pc=0x512a8a]

goroutine 6 [running]:
testing.tRunner.func1.2({0x5305c0, 0x65e720})
	/usr/local/go/src/testing/testing.go:1631 +0x24a
testing.tRunner.func1()
	/usr/local/go/src/testing/testing.go:1634 +0x377
panic({0x5305c0?, 0x65e720?})
	/usr/local/go/src/runtime/panic.go:770 +0x132
zhuchang/internal/health.File({0x58c4a0?, 0xc00001a260?})
	/app/internal/health/health.go:229 +0x4a
zhuchang/internal/health_test.TestFileAFailureFromAnotherLayer(0xc00012a4e0)
	/app/internal/health/file_behavior_test.go:24 +0x3e5
testing.tRunner(0xc00012a4e0, 0x561b70)
	/usr/local/go/src/testing/testing.go:1689 +0xfb
created by testing.(*T).Run in goroutine 1
	/usr/local/go/src/testing/testing.go:1742 +0x390
FAIL	zhuchang/internal/health	0.004s
FAIL

```

stderr：

```text
warning: internal/health/file_behavior_test.go has type 100755, expected 100644
warning: internal/health/file_behavior_test.go has type 100755, expected 100644

```

### linux/arm64

- 容器内复现预期退出码：1
- 容器内复现实际退出码：1

stdout：

```text
$ go test ./internal/health/ -run TestFile -count=1 -v
=== RUN   TestFileAFailureFromAnotherLayer
--- FAIL: TestFileAFailureFromAnotherLayer (0.01s)
panic: runtime error: invalid memory address or nil pointer dereference [recovered]
	panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x8 pc=0x1199c0]

goroutine 33 [running]:
testing.tRunner.func1.2({0x1374c0, 0x263800})
	/usr/local/go/src/testing/testing.go:1631 +0x1c4
testing.tRunner.func1()
	/usr/local/go/src/testing/testing.go:1634 +0x33c
panic({0x1374c0?, 0x263800?})
	/usr/local/go/src/runtime/panic.go:770 +0x124
zhuchang/internal/health.File({0x193768?, 0x4000204000?})
	/app/internal/health/health.go:229 +0x40
zhuchang/internal/health_test.TestFileAFailureFromAnotherLayer(0x40001ac4e0)
	/app/internal/health/file_behavior_test.go:24 +0x348
testing.tRunner(0x40001ac4e0, 0x168a60)
	/usr/local/go/src/testing/testing.go:1689 +0xec
created by testing.(*T).Run in goroutine 1
	/usr/local/go/src/testing/testing.go:1742 +0x318
FAIL	zhuchang/internal/health	0.214s
FAIL

```

stderr：

```text
warning: internal/health/file_behavior_test.go has type 100755, expected 100644
warning: internal/health/file_behavior_test.go has type 100755, expected 100644

```

## 通过条件

通过标准：
1. 定向复现命令在修复后全部通过：go test ./internal/health/ -run TestFile -count=1 -v
2. 全量回归通过：go test ./... -count=1（本仓库全量可跑，未做范围收敛）
3. go build ./...、go vet ./... 与 go test ./... 均通过
4. 仓库自带的 Dockerfile 仍可 docker build --target runtime 成功并 docker run <image> overview 起来
5. 断言的是公开行为：普通 errors.New 的失败、从别层包上来的失败、我们自己造的六种类别的失败、以及 nil 四类输入下归类的三个字段，外加停药期普查的整张表与按类别归堆的计数
6. 不得通过修改或跳过测试、放宽断言使结果变绿
7. 不得靠在调用处 recover 把 panic 吞掉来掩盖：用例断言归类返回的三个字段各自的值，recover 交不出这些值
8. 不得改动演示数据把那条自相矛盾的批次去掉：internal/seed 的用例断言 L-2607 的称重日期早于入栏日期，internal/report 的用例断言普查结果里有 INTERNAL 1
