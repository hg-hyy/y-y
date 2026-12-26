# 《Testing for coding agents》五条验证判据 × yy internal/eval 与 golden 集对照

日期：2026-12-20 ｜ yy `as_of 4131552` ｜ 状态：reference（差距评估）
来源：Addy Osmani《Testing for coding agents》（X Article，2026-12-18），本地全文 `tweets/2133821323004760171/`
范围：只对"验证判据"，不改产品代码；实测数据为本机本轮所得。

---

## 0. 结论

| 判据 | yy internal/eval + golden | 给模型用的验证回路（bash 侧） | 判定 |
|---|---|---|---|
| ① 一步能跑 | ✅ 一条 `go test` 跑完 40 例（scripted model，无外部服务） | ⚠️ 只有自由 bash，没有固定验证入口，提示里也不要求 | 半 |
| ② 明确通过/失败 | ✅ 三态 verdict（pass / fail / regressed） | ⚠️ 靠退出码 + 模型自己读 go test 输出 | 半 |
| ③ 失败带信息 | ⚠️ 有 `want/got` 文案，但**只报第一个差异**且不截断 | ❌ bash 20k 字符**中段丢弃**，错误摘要常被截掉 | 差 |
| ④ 确定性 | ✅ scripted model + fingerprint + 按指纹隔离的 baseline | ❌ 真模型 + flaky 测试无任何标记 | 强/无 |
| ⑤ 够快 | ⚠️ **实测 40 例 77.3 s**（1.9 s/例），适合 CI 不适合内循环；无 per-case 超时 | ⚠️ bash 默认 120 s，无快/慢分层 | 半 |

**一句话**：yy 的 eval 是一套**给开发者用的确定性回归门**，五条里满足 ②④、半满足 ①⑤、弱在 ③；而文章真正讲的是**给 agent 自己用的验证回路**，这一侧 yy 几乎是空的（提示不提验证、没有专用入口、输出截断还会吞掉错误）。

---

## 1. 判据与判定口径

文章给出的五条（原文 `tweets/2133821323004760171/README` §"What an agent needs from a check"）：

| 判据 | 原文要点 | 本文判定口径 |
|---|---|---|
| ① 一步能跑 | 无需人工登录、无需先起服务 | 是否一条命令/一个工具调用即可完成 |
| ② 明确通过/失败 | 不需要 agent 去"解读"输出 | 是否有机器可判的二元/三态结论 |
| ③ 失败带信息 | "Expected total \$40, got \$45" 优于 "Test failed" | 失败是否带期望值/实际值，且信息完整可达 |
| ④ 确定性 | 不能让 agent 靠重跑蒙过 flaky | 结果是否可复现、指纹是否覆盖模型与提示 |
| ⑤ 够快 | 跑一小时的测试只会被留到最后 | 单轮验证耗时，能否支撑内循环 |

---

## 2. 对照矩阵（逐条，带证据）

### ① 一步能跑 —— eval ✅ / agent 侧 ⚠️

| 侧 | 事实 | 证据 |
|---|---|---|
| eval | 40 个 golden case 由 `TestGoldenEval` 一个测试入口跑完，模型是脚本化的 fake，MCP 用内置 fake server，home 隔离 | `internal/app/eval_flow_test.go:25-35,47-49`；`internal/eval/baseline.go:108-146` |
| eval | 用例不依赖真实 API key / 网络 | `eval_flow_test.go:61-75`（script → fake turns） |
| agent 侧 | 系统提示 13 行，**没有任何"跑测试/验证"的要求** | `internal/prompt/yy.md:1-13` |
| agent 侧 | 无 verify/test 工具，只能 `bash go test …` 自由发挥 | `internal/app/toolnames.go`（工具面）、`internal/tools/bash.go` |

差距：开发者侧一步能跑；**模型侧没有"一步"可跑**——它得自己知道这个项目该跑什么，提示也没教。

### ② 明确通过/失败 —— eval ✅ / agent 侧 ⚠️

| 侧 | 事实 | 证据 |
|---|---|---|
| eval | 三态结论：`pass` / `fail` / `regressed`（基线里曾 pass 的用例现在 fail 才算 regressed） | `internal/eval/eval.go:184-188,396-410` |
| eval | `Check()` 返回 `(bool, detail)`，调用方不需要解析文本 | `eval.go:226-305` |
| eval | 报告含 pass/fail/regressed 计数与 PassRate | `eval.go:202-222,434-437` |
| agent 侧 | bash 非零退出是"正常结果"而非错误，模型读文本自行判断 | `internal/tools/bash.go:184` |

差距：eval 结论机器可判；agent 侧结论仍要模型"解读"，这正是文章第 ② 条要避免的。

### ③ 失败带信息 —— eval ⚠️ / agent 侧 ❌

| 侧 | 事实 | 证据 |
|---|---|---|
| eval（好） | 差异文案带期望值：`tools = [..], want [..]`、`file p = "got", want "want"`、`final answer "…" does not contain "…"` | `eval.go:227-303` |
| eval（差） | **fail-fast**：任一断言不过立即 return，只报第一个差异 | `eval.go:226-267`（每个检查都 `return false, …`） |
| eval（差） | `Detail` 原样进报告，**无长度上限**；最终答案有 10KB 时会整段塞进 detail | `eval.go:411-412` |
| agent 侧（差） | bash 输出超 20,000 字符**丢中段**（保头保尾），而 go test 的失败摘要常在尾部之前、日志中段 | `internal/tools/bash.go:31-33,444,462-464` |
| agent 侧（差） | 没有"expected vs actual"的结构化结果，全靠自然语言日志 | 同上 |

差距：这是五条里最实质的差距。#3 在 eval 侧是"信息够但只给一条、且可能过长"；在 agent 侧是"信息可能被截掉"。

### ④ 确定性 —— eval ✅ / agent 侧 ❌

| 侧 | 事实 | 证据 |
|---|---|---|
| eval | 模型答案是脚本化 turn，不调真模型，结果可逐字复现 | `eval_flow_test.go:61-75` |
| eval | fingerprint = 用例集（canonical JSON）+ model 名 + prompt 版本哈希 | `eval.go:328-348` |
| eval | baseline 按 fingerprint 分桶，更换模型/提示不会污染旧指纹；regressed **不覆盖**已知通过 | `baseline.go:16-28,85-106` |
| eval | 提供 `Variance()`（重复跑的通过率波动，注释给出 <0.10 的门），但仓库内无调用方 | `eval.go:461-483` |
| agent 侧 | 真模型 + 用户项目的 flaky 测试；yy 只靠"同参同结果 3 次就停"的循环守卫兜底 | `internal/app/limits.go:26,141-157` |

差距：eval 的确定性是"脚本化"换来的，**只覆盖 harness 行为，不覆盖"模型能不能靠验证自我纠错"**；agent 侧对 flaky 没有识别、隔离或标记，与文章"flaky 必须当 bug"相反。

### ⑤ 够快 —— eval ⚠️ / agent 侧 ⚠️

| 侧 | 事实 | 证据 / 实测 |
|---|---|---|
| eval | 本轮实测 `go test ./internal/app -run TestGoldenEval`：**77.3 s**（40 例，约 1.9 s/例；含包构建） | 本机运行输出 `ok yy/internal/app 77.333s` |
| eval | 报告记录每例 ElapsedMS 与 P50/P95，慢例可见 | `eval.go:196-221,411-416` |
| eval（差） | `Run` 是**串行 for 循环**，Options 里没有 per-case 超时或总预算；单个 case 卡住会拖住整轮 | `eval.go:351-371` |
| agent 侧 | bash 默认 120 s、上限 30 min，没有"快验证/慢验证"分层 | `bash.go:29-35` |

判断：77 s 作为 CI 门禁可接受；作为 agent 每轮都跑的内循环**太慢**（文章要求"能跑很多次"）。

---

## 3. 三个结构性缺口（P0）

| # | 缺口 | 事实 | 影响 |
|---|---|---|---|
| P0-1 | **eval 没有生产入口** | `LoadCases` / `Run` 全仓库只被 `internal/app/eval_flow_test.go:27` 与 eval 自己的测试调用；`internal/eval` 未被 cmd 或 app 引用 | 它只是"测试里的库"，agent 与用户都无法触发；文章要的是 agent 能自己跑的检查 |
| P0-2 | **golden 40 例零覆盖"编码→验证"** | 40 个 case 全是 harness 行为：工具顺序、审批（20/21）、红线（17/18/19/38）、压缩（24）、MCP（29/40）、browser/desktop 开关（32–37）、research 子代理（39）；没有一条是"写代码 → 跑测试 → 看失败 → 修" | 文章的核心场景（验证回路）在 yy 的回归集里**没有任何指标** |
| P0-3 | **agent 侧无验证指令、无入口、输出会吞错误** | `yy.md` 13 行无验证要求；无 verify 工具；bash 超 20k 丢中段 | 即使模型想验证，也缺少"一步入口"与"完整失败信息"这两条 |

---

## 4. 附带发现

| 发现 | 说明 |
|---|---|
| Judge 是可选 LLM 评分 | temperature=0、fail-closed（判官挂了判 fail），只评最终答案质量；工具顺序/文件仍走确定性断言（`judge.go:22,29,54`） |
| 三分 split | case 支持 `train` / `held-out` / `regression`，报告按 split 汇总，防止调参集掩盖泛化退化（`eval.go:126-130,219-221`） |
| 基线多指纹 | `testdata/baseline.json` 里已有多组指纹（model=scripted），说明历史上换过提示/用例集 |
| 无真实 e2e | 34–37 号虽是浏览器 case，但都是脚本化工具调用，不是真实用户旅程（对比文章坚持的 Playwright 真浏览器） |

---

## 5. 改进清单（按文章五条对齐）

| 级 | 改动 | 对应判据 | 落点 |
|---|---|---|---|
| P0（已做） | `yy.md` 增补两行：改完代码先跑项目验证命令（`go test ./…` 或 package.json scripts），失败就修；并在 AGENTS.md 模板写清"本项目验证命令" | ①② | `internal/prompt/yy.md` |
| P0（已做） | bash 截断改"保头 + 保尾"或超阈值外置全文（与"工具输出外置"同源） | ③ | `internal/tools/bash.go:444` |
| P0（已做） | eval 增加 `yy eval` 子命令（只读）：跑 LoadCases+Run，输出 JSON 与退出码 | ①② | `cmd/yy`、`internal/eval` |
| P1（已做） | `Check` 聚合**全部**差异（上限如 8 条），`Detail` 截断到 4k | ③ | `eval.go:226-305,411` |
| P1（已做） | golden 增 3 条编码 case：① 写失败测试→让它过；② 改代码→跑 `go test`；③ 修 bug 先复现 | ②④ | `internal/eval/testdata/golden/` |
| P1（已做） | `Run` 支持 per-case 超时与总预算（默认 60 s / 10 min） | ⑤ | `eval.go:351-371` |
| P2（已做 2026-12-24） | 快慢分层：`verify-fast`（vet+lint+单包测试）与 `verify-full` 两个入口 | ⑤ | `scripts/verify_fast.py`、`scripts/verify_full.py`（`--list` 打印命令）+ `/init` 的 AGENTS.md 模板 |
| P2（已做 2026-12-24） | flaky 识别：同一验证命令连续两次结果不一致 → 标记并在结果里注明"疑似 flaky，勿重跑蒙过" | ④ | `internal/app/bashflaky.go`（挂在 `runContext`，同目录同命令本次运行内退出码变化时在 bash 结果末尾标注；超时不比较，只标注不拦截） |

---

## 6. 未验证项

1. 40 个 golden case 的具体断言覆盖（只读了 runner 与文件清单，未逐条读 40 份 JSON）。
2. 77.3 s 里构建占比：首次跑含编译，重复跑应更快；未做 A/B。
3. baseline 各指纹的用例数是否与当前 40 例一致（脚本统计输出异常，未核实）。
4. `Variance()` 是否在任何 CI 脚本里被调用（仓库内未搜到调用方）。
5. 文章提到的 TLA+ / 属性测试在 yy 中**完全没有对应物**，是否需要属产品取舍，未评估。

---

## 7. 下一步

1. 先做 P0 的两条低成本项：yy.md 加验证要求 + bash 保留尾部（改动小、直接命中 ①③）。
2. 给 eval 加 `yy eval` 只读子命令，让 agent 与 CI 用同一个入口。
3. 补 3 条"编码→验证"golden case，把文章的验证回路纳入回归指标。
4. 之后再谈快慢分层与 flaky 识别（P2），并复测 40 例耗时变化。

---

## 8. 落地记录（2026-12-20 晚）

按 §7 顺序完成了两条低成本 P0、3 条"编码→验证" golden 用例与只读 `yy eval`：

| 项 | 落地内容 | 位置 | 测试 |
|---|---|---|---|
| P0 验证指令 | system 提示增加“After changing code, run tests (go test ./... or package.json scripts) and fix failures.”；为守住 1600 字符预算压缩了冗余措辞（现 1600 以内） | `internal/prompt/yy.md` | `TestDefaultInstructionsBudget`（1600 上限）、`TestDefaultInstructionsFullOpenStable` |
| P0 bash 截断保尾 | `TruncateTail`：保留至多 `max/6`（上限 400）rune 的小头 + 其余预算全部给尾部，中间省略标记；预算小于标记时硬切末尾；`FormatShellResult` 与 `app/agent.go` 的 bash 包装改用它（ssh/远端 shell 同源），`TruncateMiddle` 仍供其他工具使用；全文外置路径不变 | `internal/tools/bash.go`、`internal/app/agent.go` | `TestTruncateTail`、`TestTruncateMiddle`、bash “long output” 用例、golden `tool-return-truncation` |
| P1 golden 3 条 | `verify-write-test-fix`（写失败测试→`go test` 失败→改代码→通过）、`verify-edit-run-tests`（改代码→`go test` 通过）、`verify-reproduce-bug`（修 bug 先跑 `go test` 复现失败→修复→通过）；新增 `eval.Case.Sandbox`（三条用例设 `"off"`，因 `go test` 要写工作区外构建缓存而被 OS 沙箱拦截）；用例的 `go test` 共用一份临时 `GOCACHE` | `internal/eval/testdata/golden/41-*.json`…`43-*.json`、`internal/eval/eval.go`、`internal/app/evalrunner.go` | `TestGoldenEval`（含新指纹基线重录） |
| P0 `yy eval` | 只读子命令 `yy eval [-cases dir] [-baseline file]`：脚本化运行器从 `eval_flow_test.go` 提到生产代码（`evalRunner`/`runEvalCase`），与 `TestGoldenEval` 同源；跑 `LoadCases`+`Run`，stdout 输出 JSON 报告，stderr 摘要；退出码 0 全过 / 1 失败或回归（含 baseline 无该指纹）/ 2 用法或加载错误；不写 baseline、每用例临时 profile 与工作区；入口在窗口与单实例锁之前分发 | `internal/app/evalrunner.go`、`evaloutcome.go`、`evalcli.go`、`entry.go` | `TestEvalCLIPassesAndFailsReadOnly`、`TestEvalCLIBaselineGateAndErrors` |

实施中发现并修掉的问题：
- **改完再跑同一验证命令被判“重复副作用”**：S1 的 `(tool, digest)` 时间窗索引把 `bash go test ./... → edit_file → bash go test ./...` 的第二次 bash 当成重复调用拒绝。新增 `Ledger.WrittenSince(t)`：若上次同参结果之后有成功的 `write_file`/`edit_file` 结果，则该调用视为新动作直接执行（`resilience_test.go` 的 `TestSideEffectRepeatAfterEditRuns` 覆盖；纯重复仍先拒绝一次）。
- **沙箱拦截构建缓存**：golden 环境默认 `workspace_write` 走 OS 沙箱，`go test` 写 `%LOCALAPPDATA%\go-build` 被拒（`Access is denied`）。`eval.Case.Sandbox` 让真实跑构建工具用例显式设 `off`，运行时再把 `GOCACHE` 指到所有用例共享的临时目录（冷编译一次约 22 s，之后走缓存）。
- **低完整性 shell 下 `yy eval` 的兼容**：从低完整性进程启动 `yy.exe eval` 时，`yyhome` 会用 LocalLow profile（与用例的临时 `%USERPROFILE%` 不一致），OS 沙箱探针也无法给文件打标签；另外在本机实测到「低完整性子进程启动打包版 PowerShell 后，本进程之后在 `%TEMP%` 建目录会 Access denied」。处理：eval 运行时用 `yyhome.ForceNormalProfile` 强制普通 profile；低完整性时 `app.evalNoOSSandbox=true`（跳过 OS 级 shell 沙箱，文件沙箱与红线仍生效）并把 golden 的 shell 偏好设为 bash（`app.shell()`，正常完整性仍按默认顺序）。正常完整性的 `go test`/用户命令行行为不变。
- **耗时**：新增 3 条用例里每轮共 5 次真实 `go test`，本机（Windows，单次 `go test` 约 3 s）`TestGoldenEval` 从约 85 s 升到约 257 s；`yy.exe eval` 单轮 43 例实测 61 s（含首次冷编译 go 构建缓存约 25 s，之后走共享缓存）。CI Linux 未复测（按本机缓存命中 3 s/次推算约 +60–90 s，待 CI 实测）。

**P1 补做（2026-12-20 晚第二批）**：
- `Check` 聚合全部差异：最多 `MaxCaseDiffs=8` 条、以 `; ` 连接，超出加 `…(+N more)`；只有一条差异时文案与原先逐字相同。覆盖 `TestCheckAggregatesAllDiffs`。
- `Run` 的 `Detail` 截断到 `MaxDetailChars=4000` rune，带 `…(+N chars truncated)` 标记；覆盖 `TestRunTruncatesDetail`。
- `Run` 支持 `Options.CaseTimeout`（默认 `DefaultCaseTimeout=60s`）与 `Options.TotalBudget`（默认 `DefaultTotalBudget=10min`）：超时用例记 `runner error: case timed out after …`，总预算耗尽后的用例记 `runner error: run budget of … exceeded …` 并不再运行；覆盖 `TestRunCaseTimeoutAndBudget`。golden 新用例另增 `44-tiers-prune`（验证 prune 层，见 long-running-harness 文档 §11）。

**P2 补做（2026-12-24）**：快慢分层与 flaky 识别已落地——`scripts/verify_fast.py`（gofmt、`go vet ./...`、`internal/archtest`、改动包的 `go test`，改到 `internal/app` 时只跑三项 CI 门禁测试；失败即停，`--list` 只打印命令）与 `scripts/verify_full.py`（追加 `go test ./... -timeout 30m`、mobile 测试与构建），自测 `scripts/test_verify.py`；`/init` 的 AGENTS.md 起始模板要求写明快慢两条验证命令；运行时侧 `internal/app/bashflaky.go` 对同一次运行内同目录同命令的退出码变化在结果末尾追加疑似 flaky 提示（测试 `internal/app/bashflaky_test.go`）。仍留：Judge 20 条人工标注校准、CI Linux 上新增验证用例耗时复测。
