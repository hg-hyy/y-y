# 长程 Agent Harness 工程清单 × yy 现状对照

日期：2026-12-20 ｜ `as_of 4131552` ｜ 状态：reference（调研 + 缺口，已交叉验证：见 §10）
输入材料：用户提供的两段笔记（① 上下文治理四件套 + 工具/状态/循环/重试/上下文/人/可观测七组约束；② 长程任务三支柱：分层记忆压缩 / 状态快照 / 幂等断点恢复）；2026-12-20 补入两篇 X 推文作外部参考（§6），其中 Codex 架构一节的实质内容在 6 张图内，标注为"读图提取"。
输出范围：只做「材料要点 = 事实来源 → yy 已有实现（file:line）→ 缺口与改法」，不改产品代码。

---

## 0. 一句话结论

材料描述的三支柱，yy 已经建了 **骨架的 70%**（三档压缩、六段硬锚点摘要、副作用台账 intent/outcome、只读重试+熔断、回合文件快照、只读研究子代理、bash/ssh/MCP/异步任务的全文输出外置、44 工具/默认 14 个/980 测试），但**四道关键闸门默认没开或缺失**：工具结果清理（Tiers）默认关、`run_script` 截断与 prune 剪掉的内容无全文可回溯、幂等键只是框架 CallID（换轮即失效，且 provider 不给 ID 时台账直接跳过）、没有 run 级 checkpoint（崩溃只能"修好悬挂调用再重来整轮"）。

| 维度 | 材料要求 | yy 现状 | 评级 |
|---|---|---|---|
| 分层记忆 | 热/温/冷四层 + 阈值触发 + 硬锚点 | 三档（50/70/90）+ 六段摘要 + 4 KB×2 常驻记忆 + worklog 按需检索 | 良（默认没开） |
| 工具结果清理 | 截断输出、全文外置、留句柄 | bash/ssh/MCP/异步任务超长输出已落 `sessions/<id>/outputs/` 并在结果附路径（4 MB/文件、32 MB/聊天）；缺口是 `run_script` 32k 截断不落盘、prune 剪掉的旧结果不外置 | 中 |
| 状态快照 | 编排状态/记忆/资源/治理四类 + 可回滚 | 只有「回合前工作区文件快照」+ 生命周期 journal；无编排状态快照 | 中 |
| 幂等恢复 | 确定性幂等键 + 执行器去重 + 对账 | 有 intent/outcome 台账 + 重放 + dead letter；键 = CallID，非内容哈希 | 中 |
| 可观测 | 每步 trace、prompt+模型版本、离线回放 | applog（模型调用 token、回合耗时，不含 prompt、无逐工具耗时）+ HMAC 审计链（每次工具调用 invoked/refused 摘要，300 rune）+ eval 录制/回放框架（只在测试接线，生产不录） | 中 |

---

## 1. 材料要点提炼

### 1.1 第一段（工程约束清单）

四件上下文机制 + 七组硬约束，本质是「把 LLM 的无状态循环当成分布式系统来运维」：

| 组 | 材料要求 | 对应的故障模式 |
|---|---|---|
| 工具调用 | schema 校验、错误可读可恢复、外部调用超时、写/发/扣款带幂等键 | 参数漂移、死循环重试、重复扣款 |
| 状态 | 每步 checkpoint、崩溃可续跑、plan 与 chat 分离 | 崩溃即从零开始 |
| 循环 | 步数上限、同参重复检测、token/墙钟预算 | 无限工具循环烧钱 |
| 重试 | 退避+抖动、非幂等不盲重试、回退到钉住的模型版本 | 雪崩、重复副作用、模型漂移 |
| 上下文 | 窗口满前压缩、工具输出截断外置、压缩后重载关键指令 | 上下文腐化（context rot） |
| 人 | 不可逆动作审批闸、反复失败升级 | 误删/误发 |
| 可观测 | 逐步 trace、记录 prompt 与模型版本、失败离线回放成 eval | 无法归因、回归无门禁 |

### 1.2 第二段（长程三支柱）

| 支柱 | 关键机制 | 最容易做错的点 |
|---|---|---|
| 分层记忆 | L1 工作区（30–50% 窗口）/ L2 情景摘要（按阶段）/ L3 语义实体（按需检索）/ L4 原始轨迹（只追加）；阈值+阶段双触发；Schema 强制硬锚点；**增量压缩**（prev+delta） | 自由摘要把 ID/约束"总结没了"；每次全量重算 |
| 状态快照 | 编排状态、记忆引用、资源句柄、治理审批；步前/步后/挂起前/定时四类时机；checkpoint_id + parent + step_seq 支持分叉回滚 | 只存对话不存"下一步做什么"；快照不可回滚 |
| 幂等恢复 | 租约接管防双活 → 载快照 → **悬挂动作对账**（查外部真实状态）→ 四道防线：全局幂等键 hash(run,step,action,payload)、执行器去重、下游唯一索引/CAS、先草拟后确认 | 把随机时间戳/重试序号拼进键（重试变新键） |

闭环：执行前组记忆+生成键+写前置快照 → 执行中落 L4+幂等去重 → 执行后校验+后置快照+异步压缩 → 故障时还原+对账+跳过已生效副作用。

---

## 2. yy 现状对照矩阵（源码核实）

| # | 材料条目 | yy 实现 | 证据 | 判定 |
|---|---|---|---|---|
| 1 | 窗口满前压缩 | 默认 75% 阈值自动压缩；上下文溢出错误时强制压缩+重试 | `internal/app/compactconfig.go:6,33`；`internal/runtime/core.go:174-185,274-286` | ✅ |
| 2 | 保留硬锚点 | 六段强制摘要（Goal/Constraints/Progress/Files/Open Questions/Next Steps），缺段重问一次，再缺则**拒绝替换** | `internal/compact/compact.go:36,216-282` | ✅ 强于材料默认 |
| 3 | 分层（热温冷） | 三档：50% 剪工具结果 / 70% 摘要 / 90% 硬折叠（保留摘要+系统消息+最新 4 条） | `internal/compact/tiers.go:21-42,58-94,214-287` | ⚠️ 代码有，**默认关**（`compactconfig.go:28`） |
| 4 | 工具结果清理 | prune 把早于最近 2 轮的工具结果缩短：多行留首尾 3 行，单行/≤6 行留首尾约 100 rune，中间写 `…[N chars pruned]` | `tiers.go:34-42,101-207,180-207` | ⚠️ 默认关；**被剪内容不外置**，`store.Compact` 覆写 transcript 后无法回溯 |
| 5 | 工具输出截断 | bash 模型侧 20,000 **rune** 截断，全文已落 `sessions/<id>/outputs/` 并在结果末尾附 `[full output saved to …]`（ssh、MCP 网关、异步任务同链路；单文件 4 MB 上限保留首尾 2 MB、每聊天 32 MB LRU）；`run_script` 32,768 rune 截断**不落盘**（脚本源码上限 64 KB） | `internal/tools/bash.go:31-33,440-444,462-464`；`internal/app/agent.go:505`、`tooloutput.go:14-33`、`outputs.go:18-33,39-82`、`mcptools.go:37`、`async.go:176`；`internal/tools/script.go:33-36,103` | bash/ssh/MCP/异步 ✅ 已外置；`run_script` ❌；prune ❌ |
| 6 | 压缩后重载指令 | 每回合用 `c.Instructions(store.Path())` 重建系统提示；硬折叠保留 system 组 | `internal/runtime/core.go:189`；`tiers.go:241-246` | ✅ |
| 7 | 增量压缩 | 每次对现有全量历史再总结；旧 `[Summary]` 确实作为普通消息进入 summarizer 输入（框架只排除 system 与已排除组） | `compact.go:173-213`；framework `agent/compaction/summarization.go:110-132`、`group.go:74-76` | ⚠️ 全量重算，非 prev+delta |
| 8 | 外部结构化笔记 | 长期记忆 = Markdown + MEMORY.md 索引，4 KB/作用域注入；worklog 六字段（结果/决策/死路/环境/未决/成本），30 天折叠，**不常驻、按需搜** | `internal/memory/memory.go:1-10,46-48`；`internal/memory/worklog.go:1-34` | ✅ |
| 9 | 子代理隔离 | `research` 只读子代理：全新上下文、只读工具交集、8000 字符回报、2 分钟超时、深度=1 | `internal/app/research.go:1-68,135` | ✅（仅只读一种） |
| 10 | 参数 schema 校验 | 大多数工具由 `functool.MustNew` 声明式构造（52 处），MCP 动态工具/网关为自定义 `tool.Tool`；参数类型由框架按 schema 校验 | `internal/app/*_tools.go`（`functool.MustNew`）、`internal/runtime/mcp.go` | ✅ |
| 11 | 外部调用超时 | 已有分散的 per-call 超时：bash 默认 120 s/最大 30 min、ssh、search、MCP 客户端、浏览器、脚本 30 s；子代理 2 min、SSH 终端连接 30 s | `tools/bash.go:28-36,200`、`tools/ssh.go:112`、`tools/search.go:87`、`mcp/client.go:210`、`runtime/browser.go:246`、`tools/script.go:40`；`research.go:46,135`；`sshterminal.go:23,60` | ⚠️ 有 per-call 超时，但无统一策略/配置项 |
| 12 | 写操作幂等键 | 台账：intent 先落盘（fsync）→ 执行 → outcome；同 CallID 有 outcome 直接重放结果。CallID 是模型给的 tool_call id（同一次调用/同 run 内重试不变；跨轮/重启/重发是新的）；provider 未给 ID 时 `callID == ""`，台账整段跳过 | `internal/resilience/ledger.go:14-32,116-161`；`internal/app/resilience.go:82-122`；framework `agent/harness/toolautocall/autocall.go:1228` | ⚠️ 键=CallID，**不是内容哈希**；空 ID 无保护 |
| 13 | 悬挂动作对账 | intent 无 outcome → 不重跑，写 dead letter，回一句"结果未知，先查工作区" | `app/resilience.go:91-99,124-134`；`ledger.go:163-175` | ⚠️ 有"不重跑"，**无自动对账** |
| 14 | 重试退避+抖动 | 只读调用 1s/5s/30s 三次；熔断 3 次连续瞬时失败 → 冷却 60s | `internal/resilience/resilience.go:20-43` | ⚠️ 固定退避，无抖动 |
| 15 | 非幂等不盲重试 | 未知工具默认按副作用处理；副作用调用不重试 | `resilience.go:84-100`；`app/resilience.go:78-122` | ✅ |
| 16 | 钉住模型版本重试 | 未发现 fallback/pin 逻辑（`fallback` 只出现在压缩与窗口默认值） | grep `Fallback` 结果仅 `agent.go:58,215`、`compactconfig.go:8`、`contextmeter.go:42,70` | ❌ |
| 17 | 步数预算 | 每回合 30 次工具调用（可配），超预算先提示再一次即停 | `internal/app/limits.go:16-19,118-135` | ✅ |
| 18 | 同参重复检测 | 只比对**连续**同签名同结果，第 3 次告警、第 4 次终止 | `limits.go:26,130-131,137-157` | ⚠️ A,B,A,B 摇摆检测不到 |
| 19 | token 预算 | 单次 >100k、单回合 >200k 记警告；成本上限触发 cancel | `limits.go:27-30,171-217` | ⚠️ 只告警/上限，无"预算递减" |
| 20 | 墙钟预算 | 无回合级墙钟 deadline（回合只有 cancelRun 与成本上限）；per-call 超时分散在各工具（见 #11） | `runtime/core.go:199-202`；grep 非测试 `WithDeadline` 0 处、`WithTimeout` 20+ 处（tools/app/runtime/mcp） | ❌（回合级） |
| 21 | 每步 checkpoint | 无 checkpoint 概念；每回合前工作区文件快照（≤2 MB/文件、2000 文件、64 MB、留 20 回合）支持 /undo 与重试分叉 | `internal/snapshot/snapshot.go:28-39,62-78`；`runtime/core.go:163-167` | ⚠️ 只快照文件，不快照编排状态 |
| 22 | 崩溃续跑 | 生命周期 journal（append-only jsonl：turn_end/undo/repair/rename/task_*/turn_stats/memory_*/fork/clear）+ 启动时修复"未应答工具调用"；`/resume` 只切会话不续步 | `internal/session/journal.go:14-20,34-58`；`internal/app/sessions.go:49-59,186-220`；`runtime/core.go:320-351` | ⚠️ 修悬挂调用，不续未完成步骤 |
| 23 | plan 与 chat 分离 | plan/todo 是框架扩展（`todo.New(nil)`），**默认关**；状态存在框架 `agent.Session` 的内存 state map，yy 的 session 只缓存在进程内 `model.sessions`，**进程重启即丢**，没有落盘 | `internal/app/agent.go:103-104,239-256`；`config.go:260-274`；framework `agent/session.go:38-47`、`agent/harness/todo/todo.go:154-173` | ⚠️ 仅进程内，重启不恢复 |
| 24 | 不可逆动作审批 | 审批中间件在 resilience **外层**：被拒的调用到不了台账；有红线规则与审批桥 | `app/resilience.go:15-19`；`internal/approval`、`internal/policy` | ✅ |
| 25 | 反复失败升级 | 重试耗尽 → harness 注记 + dead letter（`deadletter.jsonl`）；循环守卫终止 | `app/resilience.go:73-75,117-119,124-134` | ⚠️ dead letter 无 UI 呈现 |
| 26 | 逐步 trace | applog 记模型调用 token、回合总耗时、压缩/重试/台账重放/dead letter，**不含 prompt 与结果正文，也没有逐工具名与耗时**；审计链 HMAC 每条 tool/action/detail（detail 截 300 rune），每次工具执行前 `toolInvoked` 记 invoked + 参数摘要 | `internal/app/limits.go:197`；`runtime/core.go:350`；`internal/audit/audit.go:45,54-65,108-110`；`app/agent.go:630-632`；`internal/applog` | ⚠️ 无逐工具 trace span，不到"请求体" |
| 27 | 离线回放成 eval | eval 包有 Recorder/ReplayServer（请求规范化哈希 + 原始响应 + prompt 版本 + 工具序列/最终答复比对），但**只在测试接线**（`replay_flow_test.go`），生产运行不录制；golden 40 例含 24-compaction-summary | `internal/eval/replay.go:21-51,244-380`；`app/replay_flow_test.go:44,83`；`internal/eval/testdata/golden` | ✅ 回放框架（测试用）；生产不录 |

工具面：44 个工具 / 默认 14 个（`docs/generated/facts.md:19-25`）；测试函数 980（同文件 `tests.funcs`，第 29 行）。注：`as_of` 提交 4131552 的 facts 是 43 工具 / 默认 13 / 895 测试；上面的数字按当前工作区（含未提交改动）复核。

---

## 3. 已经做对、且比材料更狠的地方

| 点 | 说明 |
|---|---|
| 摘要拒绝机制 | 六段缺一不落盘（`compact.go:256-282`），比"让模型自由总结"多一道门；摘要失败整段历史原样返回（`tiers.go:70-72`），不会用坏摘要换掉好历史 |
| 台账 fsync 前置 | intent 在调用**之前**落盘并 `Sync()`（`ledger.go:103-114`），崩溃窗口最小化；重放走 outcome 原文而非重跑 |
| 只读/副作用二分 | 未知工具（含 MCP）默认按副作用处理（`resilience.go:84-100`），保守默认正确 |
| 快照与重试分叉 | 同一回合的 retry 单独一个 attempt 目录（`snapshot.go:62-70`），模拟了材料里的 parent_checkpoint 思路 |
| 审计链 | HMAC 链式防篡改（`audit.go:73-79`），比"写日志"强，且明确不存结果正文（隐私/体积） |
| 工具输出外置 | bash、ssh、MCP 网关、异步任务的完整输出写 `sessions/<id>/outputs/<kind>-turn-NNNN-*.txt`，结果末尾附路径；单文件 4 MB 上限（保留首尾 2 MB）、每聊天 32 MB LRU 配额（`app/outputs.go`、`tooloutput.go`、`agent.go:505`、`mcptools.go:37`、`async.go:176`） |

---

## 4. P0 缺口（按影响排序，均可在现有包内改）

**P0-1 工具结果清理默认关闭，等于第 2 条机制不存在**
`Tiers` 是 `*bool`，`nil` 即 false（`internal/app/compactconfig.go:20,28`）；`doctor` 只在它已开启时才打印三档（`doctor.go:54-58`），README 也写明默认关（`README.md:42,188`）。默认路径下只有 75% 单阈值摘要，**旧工具结果一直原样躺在历史里**，直到整段被摘要吞掉。
改法：`tiers()` 改默认 true（保留显式 `false` 关闭），doctor/README 同步口径；先跑 `go test ./internal/compact` 与 `./internal/eval` 回归。

**P0-2 外置链路已存在，但 `run_script` 与 prune 是缺口**
bash、ssh、MCP 网关、异步任务的完整输出**已经**落到 `sessions/<id>/outputs/` 并在结果末尾附 `[full output saved to …]`（`app/agent.go:505`、`tooloutput.go:14-33`、`outputs.go:18-82`、`mcptools.go:37`、`async.go:176`；单文件 4 MB 上限保留首尾 2 MB、每聊天 32 MB LRU）。真正缺的是两处：
- `run_script` 在 32,768 rune 处截断（`tools/script.go:34-36,103`），不落盘、不附路径；
- prune 把旧工具结果压到首尾 3 行/约 100 rune 并写 `…[N chars pruned]`（`tiers.go:180-207`），被剪中段不落盘；而 `store.Compact` 会覆写 transcript（`store.go:159-168`），压缩后无法回溯。
改法：`run_script` 复用 `saveLongOutput`；`pruneMessage` 把被剪内容写 `outputs/pruned-<callID>.txt`（或保留原 outputs 路径引用），在 marker 里带路径；不新建 `toolout/` 目录，沿用现有 `outputs/` 与配额。

**P0-3 幂等键是 CallID，跨轮/重发即失效**
台账以 `inv.CallID` 为主键（`app/resilience.go:84-87`）；`Digest(args)` 只写进记录用于展示（`resilience.go:85`），**不参与去重**。CallID 来自模型返回的 tool_call id（framework `toolautocall/autocall.go:1228`）：同一次调用在 yy 的重试循环里不变，但跨轮/崩溃重启/模型重新发起同一条 `write_file`/`bash` 会拿到新 CallID → 二次执行；provider 没给 ID 时 `callID == ""`，`app/resilience.go:86` 整段跳过台账（既不记也不重放）。材料四道防线里的第一条（hash(run, step, action, payload)）在 yy 是缺的。
改法：`Begin` 增加第二索引 `digest → 最近 outcome`（同工具、同 digest、时间窗可配），命中则按"疑似重复副作用"返回 outcome 或要求确认；空 CallID 用 digest+时间窗兜底；对 `write_file`/`edit_file` 之外的破坏性工具默认启用。

**P0-4 没有 run 级 checkpoint，崩溃只能整轮重来**
`checkpoint` 在源码中零命中；`snapshot` 只保工作区文件（`snapshot.go:1-6`），`session/journal.go` 只记回合/会话生命周期事件（turn_end、undo、repair、rename、task_*、turn_stats、memory_*、fork、clear；`runtime/core.go:320-351`、`usagemetrics.go`、`async.go`），不记"当前第几步、待办队列、已排除路径"。`todo` 状态存在框架 `agent.Session` 的内存 state map（framework `agent/session.go:38-47`、`todo.go:154-173`），yy 的 session 只缓存在进程内 `model.sessions`（`agent.go:239-256`），**进程重启即丢**；`extensions.todo` 默认关（`config.go:260-274`）。
改法：回合内每次工具返回后追加一行 `journal` 事件（`type=tool, call_id, tool, digest, ok`）；回合开始时写 `type=turn_start, goal, plan`。恢复时读 journal 尾部 + 台账对账，把"已完成的 call_id 集合"喂回模型，而不是重来。`post_tool` hook 已存在（`hooks.go:23,235-242`，结果摘要截 2000 字符）可直接落 journal，或 runtime 直接 `session.AppendEvent`；状态索引先用 JSON 文件，不引 SQLite 依赖。

---

## 5. P1 / P2 缺口

| 级 | 缺口 | 证据 | 改法 |
|---|---|---|---|
| P1 | 循环检测只认连续重复 | `limits.go:130-131,148-155` | 换成"最近 N 次内同签名出现次数"（环形缓冲，N=6），覆盖 A,B,A,B |
| P1 | 无墙钟预算 | 无回合级 deadline（per-call 超时见 #11/#20） | 每回合 `context.WithDeadline`，到点像 cost cap 一样 cancel 并给"已做/未做"小结 |
| P1 | 摘要全量重算 | `compact.go:173-213`（旧 summary 也进输入） | 保留上一版摘要文本，下一轮以 `prev_summary + delta` 提示重写；需绕开框架 SummarizationStrategy 或自定义策略，省一次长输入 |
| P1 | dead letter 不可见 | 仅 `deadletter.jsonl` 与日志（`ledger.go:163-175`、`app/resilience.go:124-134`），无 UI 引用 | 聊天页加"未完成动作"小面板，读 `deadletter.jsonl` |
| P1 | 无模型 pin/降级 | 无 fallback 逻辑 | 配置里加 `retry_model`，仅在 transport/5xx 重试时切换，不换主模型 |
| P2 | 三档阈值与保护轮数写死 | `tiers.go:21-43` | 提到 `compactionConfig`（percent/prune/summary/collapse/protect_turns） |
| P2 | 子代理只有只读一种 | `research.go:38-46,60-70` | 增加 write-capable worker（同一 worktree、单写者锁），仍保持 8000 字符回报 |
| P2 | 生产 trace 不含请求体 | applog 明确不记正文 | 可选"诊断模式"把请求体写 `eval` 录制目录，默认关 |

---

## 6. 外部参考（2026-12-20 补：两篇 X 推文）

两篇来源不同、价值不同，分别对应"业务侧怎么验收"和"工程侧怎么落盘"。

### 6.1 shane wei《为什么 90% 的企业 Agent 死在了 Demo 阶段？》（2026-12-16，X 长文，24,460 浏览 / 141 赞 / 266 收藏）

| 主张 | 与本报告的关系 |
|---|---|
| 五概念分工：RAG 找文档 / 知识图谱连关系 / **Ontology 立规矩** / Agent 做推理 / Workflow&Runtime 兜底（状态持久化、权限校验、失败重试、关键节点强制暂停） | "兜底"这一层正是本报告 §2 的 #12–#25；材料把 yy 的台账/审批/重试重新归类为 runtime 职责，口径一致 |
| 受控闭环九步，最后一步是**"回读系统状态确认真正生效"** | 印证 #13（悬挂动作对账）与 P0-3：yy 现在只把工具返回文本记进 outcome（`app/resilience.go:113-116`），没有"执行后回读外部真实状态"的动作 |
| 六块硬骨头之一是**接口超时引发重试重复下单（幂等灾难）** | 直接支持 P0-3 升到最高优先级：这不是理论风险，是这类项目的头号生产事故 |
| 本体五部件里的 Rules & Computations：**"正式规则、权限判定、关键计算必须交给可测试的确定性代码，不能把模型临场编出来的解释当制度"** | 对 yy 的印证：红线（`internal/policy/redlines.go`）、沙箱路径规则、审批桥都是代码；模型只出方案。这条口径应写进 `docs/security.md` 的"模型不参与判定"一节 |
| FDE 五阶段里的**影子运行与对抗评估**：只出建议不动生产库，测试集故意塞过期/冲突/权限不足/超时/重复请求 | 对 yy 的直接可复用：`internal/eval` 已有录制/回放框架（`eval/replay.go`，目前只在测试接线），golden 40 例已有 missing-file 恢复（09）、截断续写（10/14）、审批拒绝恢复（21）、红线（17–19）等样本，但**没有重复请求/幂等类样本**，可作为 P1 评测补强 |
| 两个误解：不必推翻 ERP/MES；知识图谱 ≠ 本体 | 与 yy 无关（yy 不是企业集成产品），仅作背景，不采纳 |

### 6.2 shane wei《Codex 底层架构 6 图》（2026-12-19，正文一段 + 6 张图，5,748 浏览 / 57 赞）

图中自称基于 `xiaonancs/codex-source-analysis`（codex-rs ~120 crate）。**以下为读图提取，图内数字未经源码复核**。

| Codex 做法 | 对 yy 的增量结论 |
|---|---|
| **双轨持久化**：`rollout/` 顺序追加 JSONL（可重放、可迁移）+ `state/` SQLite StateDb（线程元数据、dynamic tools、可查询/upsert），由 `state_db_bridge` 在每轮 Turn 节点同步写 | 直接改写 P0-4 的做法：只加 journal 行还不够，**需要"轨迹 + 结构化状态"两条**。yy 轨迹侧已有 `transcript.json` + `journal.jsonl`，缺的是可查询的状态库（当前第几步、待办、已完成 call_id） |
| **Op 化调度**：`Submission / Op` 队列（UserInput / Interrupt / ExecApproval / Realtime），`submission_loop` 统一消费，让中断、审批、恢复都成为一等操作 | yy 的审批是中间件插入（`app/resilience.go:15-19`），恢复是启动时 `repair`（`sessions.go:48`）。Op 化不是必须，但"恢复点"应该落在**操作边界**上，与 P0-4 的 journal 写入点一致 |
| **策略与沙箱解耦**：`execpolicy`（Starlark allow/deny/ask）与 `network-proxy` 独立于 `sandboxing`，即使 `SandboxType::None` 策略仍生效 | 值得对照核查 yy：沙箱关闭（`Mode` 非 workspace_write）时，路径规则与审批是否仍生效。本报告未验证，列入 §8 |
| **hooks 四断点**：`PreToolUse` / `PostToolUse` / `Compact` / `Stop` | yy 已有 7 个事件（`on_session_start`/`pre_tool`/`post_tool`/`pre_bash`/`post_bash`/`pre_compact`/`post_turn`），**覆盖更宽**；P0-4 可以直接借 `post_tool` 写 journal，不必新增机制 |
| `memories/{read,write,mcp}` + `external-agent-migration` + `agent-graph-store` | yy 的 `internal/memory` 是 Markdown + 索引 + 4 KB 注入（`memory.go:1-10,46-48`），无 embeddings 也无迁移；差异属选型，不构成缺口 |

### 6.3 两篇合起来改变了什么

1. **P0-3 优先级上调**：第一条材料给了"幂等灾难"的现场证据（超时重试重复下单），第二条给了工程侧的对照（策略/执行/状态分离）。P0-3 应从"P0"里的第三位提到第一位。
2. **P0-4 方案升级**：从"只加 journal 行"改为"journal 行 + 一个可查询的状态文件（SQLite 或 JSON 索引）"，与 Codex 双轨对齐；实现上先用 `post_tool` hook + `session.AppendEvent` 起步，不引入新依赖。
3. **新增一条待核查项**：沙箱关闭时策略是否仍生效（见 §8 第 6 条）。
4. **证据等级声明**：第二篇的实质内容只在 6 张图里，本报告对它的引用一律标为"读图提取"，不当作已验证事实。

---

## 7. 建议落地顺序

| 阶段 | 内容 | 判定标准 |
|---|---|---|
| S1（半天级） | P0-1 打开 Tiers 默认 + doctor/文档口径；P0-3 台账 digest 索引（含空 CallID 兜底） | `go test ./internal/compact ./internal/resilience ./internal/app` 全绿；构造重复 write_file 用例证明第二次不执行 |
| S2 | P0-2 `run_script` 接 `saveLongOutput` + prune 外置；P0-4 journal 记录工具步 | `run_script` 超 32k 输出后能在 `outputs/` 找到全文；prune 后 marker 带外置路径；journal 里出现 `type=tool` 行，重启后能列出已完成 call_id |
| S3 | P1 循环检测环形窗口 + 墙钟预算 + dead letter 面板 | e2e：A,B,A,B 调用第 6 次被拦；回合超时给"已做/未做" |
| S4 | 增量摘要 + 模型 pin + 阈值可配 | 摘要输入 token 下降（用 `meta.json` 的 `LastContextTokens` 前后对比） |

---

## 8. 核查项（未验证 / 已核实）

> 2026-12-20 交叉验证后：第 1、2、3、5、6 条已核实并写为结论；第 4 条已于 2026-12-20 晚实测（见下），仍属未验证的只有第 7 条（读图数字）。

1. ~~`todos_*` / `plan` 状态在进程重启后是否恢复~~ **已核实：不恢复**。状态只在框架 `agent.Session` 的内存 `state` map（`agent/session.go:38-47`、`todo.go:154-173`），yy 的 session 只缓存在进程内 `model.sessions`（`app/agent.go:239-256`），仓库无 todo 落盘文件。
2. ~~框架 `inv.CallID` 在同一次 run 内的重试中是否保持不变~~ **已核实**：`CallID` 直接取自模型返回的 `FunctionCallContent.CallID`（framework `toolautocall/autocall.go:1228`）；yy 的重试在同一 `inv` 上循环 `next(ctx)`，所以同一次调用重试期间不变；跨轮/重启/模型重发是新的 tool_call id；provider 未给 ID 时为空，台账跳过（`app/resilience.go:86`）。
3. ~~eval 回放是否覆盖压缩/剪枝路径~~ **已核实并补齐**：原 40 例只有 `24-compaction-summary` 覆盖单阈值摘要 + 上下文块回填，没有 tiers/prune 的 golden 用例；2026-12-20 晚已补 `44-tiers-prune.json`（4 回合、`model_window=4000`，真实链路触发 prune：transcript 出现 `chars pruned; full result saved to` 且不含被剪中段标记 `MIDDLE-ONE-SECRET`；`eval.Case` 新增 `TranscriptNotContains`）。`internal/compact/tiers_test.go` 另有 6 项单测。
4. ~~20k bash 输出经 prune 的实际 token 节省~~ **已实测（2026-12-20 晚）**：`TestTiersPruneSavesTokensOn20kOutput`（20k 字符多行工具结果在最老回合 + 3 个 1k 字符回合，窗口 10000 token）：`res.BeforeTokens=5871 → AfterTokens=822`，整段历史节省 **86%**（被剪的那条结果自身从约 5.5k 降到约 0.1k token，接近原按常量推算的 ~98%；差额来自其余 3 回合与用户消息）。
5. ~~audit 是否记录 MCP 工具调用~~ **已核实：记录**。主代理的所有工具调用（含 `mcp__*`）都经过 `approval.Guard` 的 `OnInvoke → toolInvoked`，写 `audit.TypeTool` + `call.Label()`（`app/agent.go:630-632`、`approval/guard.go:87-88`），detail 截 300 rune；`internal/mcp` 服务端每个工具也有 wrapper 写 `invoked/failed`（`internal/mcp/server.go:79-90`）。不含完整参数与结果正文。
6. ~~沙箱关闭时路径规则与审批是否仍生效~~ **已核实：策略与审批独立于沙箱模式**。`approval.DecideCall` 先查红线 `policy.Explain`、guard 名单、`CapMeta`（任何模式都拒），再做路径规则与能力判定（`approval/caps.go:133-191`）；沙箱 `Off`/`DangerFullAccess` 只让 `DecideForMode` 把非 floor/非 user 的 `Ask` 降为 `Allow`（`sandbox/rules.go:215-225`），floor 规则（凭据目录、`~/.yy` 等）与用户规则仍生效；审批模式 `Unsafe` 只放宽审批与沙箱，红线与 `CapMeta` 仍拒。
7. 第二篇 6 张图中自带的数字（tui 193,863 行、state 15,480 行、core-plugins 21,197 行、app-server v2 约 26 模块）来自读图，未用源码复核，不得引用为事实。

---

## 9. 下一步

1. 先做 S1：打开 Tiers 默认 + 台账 digest 去重索引（含空 CallID 兜底），跑 `go test ./internal/...` 出对照数据。
2. 先做 P0-2 的剩余两处：`run_script` 接 `saveLongOutput`、prune 外置（沿用 `outputs/`），给出 20k 输出的前后 token 实测。
3. 先做 P0-4 journal 记录工具步 + 重启后"已完成 call_id"恢复，做一个崩溃续跑 demo。
4. 先补 P1 三项小改（环形循环检测 / 回合级墙钟预算 / dead letter 面板）。
5. 第 8 节第 2 条已核实（CallID = provider tool_call id，跨轮即变、空 ID 跳过台账），可直接按"digest 索引 + 空 ID 兜底"设计 P0-3。

---

## 10. 交叉验证（2026-12-20，按当前工作区复核）

对全文逐条核对源码与生成数据，修正了以下事实错误/过时口径（其余条目与行号核对一致）：

| # | 原文 | 复核结果 | 依据 |
|---|---|---|---|
| 1 | 44 工具 / 970 测试；`as_of 4131552` | 当前工作区 44 工具 / 默认 14 / **980 测试**；提交 4131552 的 facts 为 43 / 13 / 895（"970"两边都不是） | `docs/generated/facts.md:19-29`；`git show 4131552:docs/generated/facts.md` |
| 2 | P0-2"全仓库没有工具输出外置落盘路径 / bash 截断即丢全文" | **错**。bash、ssh、MCP 网关、异步任务早已把完整输出写 `sessions/<id>/outputs/` 并在结果附 `[full output saved to …]`；单文件 4 MB（留首尾 2 MB）、每聊天 32 MB LRU。真实缺口只剩 `run_script` 截断不落盘与 prune 不外置 | `app/agent.go:505`、`tooloutput.go:14-33`、`outputs.go:18-82`、`mcptools.go:37`、`async.go:176`、`tools/script.go:103` |
| 3 | #20"`WithDeadline|WithTimeout` 仅 research/ssh 两处" | **错**。回合级 deadline 确实没有，但 per-call 超时有 20+ 处（bash、command、ssh、search、mcp client、browser、script、update、voice、worktree 等） | 非测试 grep `WithTimeout`；`tools/bash.go:200` 等 |
| 4 | P0-1"doctor 已经把三档当卖点打印" | 不准确。`doctor` 只在 `tiers()` 为真时打印（`doctor.go:56-57`），默认关时不显示；README 也写明默认关 | `doctor.go:54-58`、`README.md:42,188` |
| 5 | #7"旧 `[Summary]` 作为普通消息参与" | **正确**，但原引用 `compact.go:173-199` 偏窄；框架只排除 system 与已排除组，summary 组确实进入 summarizer 输入 | `summarization.go:110-132`、`group.go:74-76` |
| 6 | #23 / §8-1"todo 跨进程未验证" | 已核实：**不跨进程**。状态只在框架 session 内存 map，yy 的 session 只缓存在进程内，无落盘 | `agent/session.go:38-47`、`todo.go:154-173`、`app/agent.go:239-256` |
| 7 | §8-2 CallID 稳定性未验证 | 已核实：`CallID` = provider 的 `FunctionCallContent.CallID`；同一次调用重试不变，跨轮/重启/重发变新；**空 CallID 时台账整段跳过**（新增缺口） | `toolautocall/autocall.go:1228`、`app/resilience.go:86` |
| 8 | §8-3"未见 compact 专项" | 不准确。golden 共 40 例，`24-compaction-summary` 覆盖单阈值摘要 + 上下文回填；缺的是 tiers/prune 的 golden（只有单测） | `internal/eval/testdata/golden/24-compaction-summary.json`、`compact/tiers_test.go` |
| 9 | #27 / §8-4 eval 录制"可重放比对" | 框架存在但**只在测试接线**（`replay_flow_test.go`），生产不录制任何请求/响应 | `app/replay_flow_test.go:44,83`；非测试代码无 `Recorder/ReplayServer` |
| 10 | #26"applog 记模型调用/工具名/耗时" | 不准确。applog 记模型调用 token 与回合总耗时、压缩/重试/台账/dead letter，**没有逐工具名与耗时** | `limits.go:197`、`runtime/core.go:350`、applog grep |
| 11 | §8-5 MCP 审计未核对 | 已核实：主代理所有工具（含 `mcp__*`）经 `approval.Guard.OnInvoke → toolInvoked` 写 `TypeTool`；`yy mcp serve` 服务端每个工具也有 wrapper 审计；detail 截 300 rune，不含结果正文 | `app/agent.go:630-632`、`approval/guard.go:87-88`、`internal/mcp/server.go:79-90`、`audit.go:45,108-110` |
| 12 | §8-6 沙箱关闭时策略是否生效未核查 | 已核实：**生效**。红线、guard 名单、`CapMeta` 任何模式都拒；沙箱 Off/Full 只把非 floor/非 user 的路径 `Ask` 降为 `Allow`，floor 与用户规则仍生效；`Unsafe` 也不越过红线与 `CapMeta` | `approval/caps.go:133-191`、`sandbox/rules.go:215-225` |
| 13 | #10"工具由 functool 声明式构造" | 52 处 `functool.MustNew`，MCP 动态工具/网关为自定义 `tool.Tool`；schema 校验结论不变 | `internal/app/*_tools.go`、`runtime/mcp.go` |
| 14 | #4 prune"只留首尾 3 行" | 多行如此；单行或 ≤6 行结果改为保留首尾约 100 rune；marker 的 N 是字节数 | `tiers.go:180-207` |
| 15 | #5"脚本 32 KB" | 32 KB 是源码上限（`ScriptMaxBytes`）；输出截断是 32,768 **rune**（`ScriptMaxOutput`） | `tools/script.go:33-36,103` |
| 16 | #26 审计行号 `audit.go:53-64`、§3 `audit.go:71-77`、`ledger.go:103-114`、`compact.go:263-281` 等 | 少量行号漂移，已更新为 `audit.go:54-65,73-79`、`ledger.go:103-114`（正确）、`compact.go:256-282`、`tiers.go:70-72` 等 | 见正文引用 |

**复核后仍成立的 P0 结论**：P0-1（Tiers 默认关）、P0-3（幂等键=CallID 且空 ID 无保护）、P0-4（无 run 级 checkpoint）；**P0-2 范围收窄**为 `run_script` 截断 + prune 外置两处。§8 的 1、2、3、5、6 已从"未验证"转为已核实结论；仍属未验证的只有 §8-4（token 节省实测）与 §8-7（读图数字）。

---

## 11. 落地记录（2026-12-20，S1–S4 已实现）

按 §7 顺序完成，均未改默认工具面；`go test ./...` 与 `internal/archtest` 全绿。

| 阶段 | 落地内容 | 代码位置 | 测试 |
|---|---|---|---|
| S1 | P0-1 `tiers()` 默认 true（`false` 才回单阈值），doctor 显示开/关与阈值；P0-3 台账增加 `(tool, digest)` 第二索引 + 时间窗（`resilience.Policy.DedupeWindow`，默认 10 分钟）：`write_file`/`edit_file` 同参重放结果，其余副作用工具首次命中返回"疑似重复"、模型再次发出同一调用才执行（确认协议），明确失败不算重复，空 CallID 用合成 `auto-` id 仍受台账保护 | `internal/app/compactconfig.go`、`internal/resilience/ledger.go`、`resilience.go`、`internal/app/resilience.go` | `TestSideEffectDigestReplaysWriteFile`、`TestSideEffectDigestNeedsConfirmForBash`、`TestSideEffectDigestWindowExpires`、`TestSideEffectEmptyCallIDDeduped`、`TestSideEffectDefiniteFailureNotDuplicate`、`TestLedgerDigestIndex`、`TestLedgerConfirmDuplicate`、`TestCompactionTiersOnByDefault` |
| S2 | P0-2 `run_script` 经 `ScriptEnv.SaveLongOutput` 复用 `saveLongOutput`；prune 经 `compact.WithPrunedSaver` 把被剪结果写 `outputs/pruned-<callID>.txt` 并在 marker 带路径；P0-4 `turn_start`（goal 去掉 `<context>` 块、plan）与每工具返回一条 `tool` 事件（call_id/tool/digest/failed/摘要），折叠进 `state.json`；回合开始时若 state 仍 open，在用户消息前注入 `[harness]` 恢复注记（journal 已完成调用 + 台账对账补漏 + 未定结果调用） | `internal/tools/script.go`、`internal/app/scripttool.go`、`internal/compact/tiers.go`、`internal/app/outputs.go`、`internal/session/state.go`、`journal.go`、`internal/approval/guard.go`、`internal/app/guardhook.go`、`recover.go`、`internal/runtime/core.go` | `TestRunScriptSavesLongOutput`、`TestTiersPruneSavesFullResult`、`TestStateFoldsJournal`、`TestStateSurvivesCorruptFile`、`TestTurnJournalRecordsToolSteps`、`TestRecoveryNoteNamesCompletedCalls`、`TestSavePrunedOutputWritesUnderOutputs` |
| S3 | P1 循环守卫改为最近 6 次已完成调用的环形窗口（第 2 次同参同结果告警、第 3 次拦截并终止，覆盖 A,B,A,B）；`tools.max_turn_seconds` 回合级 `context.WithDeadline`，到点停止、保留进度并写"已做（调用次数+最后工具）/未做"注记，`turn_end` 记 `timed_out`；聊天页输入框上方"未完成动作"面板读 `deadletter.jsonl`（展开/隐藏） | `internal/app/limits.go`、`configtools.go`、`internal/runtime/core.go`、`outcome.go`、`internal/app/deadletter.go`、`internal/resilience/ledger.go` | `TestLoopGuardCatchesInterleavedRepeat`、`TestLoopGuardStopsRepeatedFailure`、`TestWallClockStopsTurn`、`TestDeadLetterPanelShowsUnfinishedActions` |
| S4 | P2 三档阈值与保护轮数可配（`compaction.prune_percent/summary_percent/collapse_percent/protect_turns`，`/doctor` 打印）；P1 增量摘要（`incremental.go`：上一版 `[Summary]` 进 system 提示 `## Previous summary`，旧消息不再重发，只附 delta）；P1 `retry_model`（HTTP 传输层对主模型的传输错误/5xx 重发一次并替换 body 的 `model`，主模型保持不变） | `internal/compact/compact.go`、`tiers.go`、`incremental.go`、`internal/app/compactconfig.go`、`doctor.go`、`config.go`、`retrymodel.go`、`agent.go` | `TestTiersThresholdsConfigurable`、`TestIncrementalSummaryMergesPreviousSummary`、`TestRetryModelTransportSwitchesOn5xx`、`TestRetryModelTransportRetriesTransportError`、`TestRetryModelEndToEnd` |

说明与取舍：
- §7 的"确认"没有引入交互式对话框（中间件在审批层内侧，无法再弹窗），而是用无状态的"再发一次即确认"协议：首次重复拒绝并说明原因，模型确需重复时原样再发即执行。
- 增量摘要的输入与"旧摘要 + delta"同量级（旧历史在首次摘要后已不在上下文里），收益主要在提示结构与锚点保留，而非再省一次长输入。
- 已补（2026-12-20 晚第二批）：§8-4 实测 20k 输出 prune 前后 5871→822 token（历史节省 86%）；`44-tiers-prune.json` golden 覆盖 prune 层（`TestTiersPruneSavesTokensOn20kOutput`、`TestLoadCases` 44 例、`TestGoldenEval` 基线重录）。
