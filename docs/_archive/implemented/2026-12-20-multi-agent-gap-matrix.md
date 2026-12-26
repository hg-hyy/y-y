# Multi-Agent 架构 40 要点 × yy 缺口矩阵（英文原版 / 中文整理版 / yy 现状）

日期：2026-12-20（2026-12-21 更新）｜ yy `as_of 984322a`（代码截至 `6faf4a7` + 2026-12-21 本轮多 agent 六项改动） ｜ 状态：reference（差距矩阵）
来源：`tweets/2134319194766455119/`（@ConsciousRide 英文原版，8 张 3840×2160）与 `tweets/2134564460215914872/`（@miles_mazy 中文整理版，含逐图全文）。
计数口径：**40 = 33 个分节要点（A–F，按图）+ 7 条贯穿判据**，每行一个编号，便于逐条勾选。
证据等级：英文/中文两列＝**读图转写**（两版结构已逐图核对一致）；yy 列＝**代码**（file:line 随行给出）。

> 口径变更：本文起稿时 HEAD 是 `34d1684`，定稿时前进到 **`27a7886`（"fix: close adversarial review findings (F1-F10, A1-A7)"）**。该提交把审查里的 F1（红线只挡已知写法）关掉了：`find / -delete`、`xargs rm -rf`、`rm -rf .`、`Clear-Disk`、`Format-Volume` 现在全部 **DENY**（本轮实测，见 §4）。表中 #31 已按新状态改写。
>
> 2026-12-21 更新：在 `984322a` 之上补了 **跨聊天写保护**（工作区级独占锁 + `/undo` 跨聊天新鲜度拒绝）与 **research/fanout 最小结果信封**（status + 证据引用与读取时间 + 用量 + 工具调用清单，可读头行 + 记录 JSON）。#20、#12、#35 改判「部分」，§0 完全缺失从 8 项减为 6 项，§3.1 删去对应行并加注，§5/§6 同步。
>
> 2026-12-23 更新：审批参数绑定（#28、#38）已实现——`internal/approval/grant.go` 的每回合进程内凭证表按调用 ID 绑定工具名与规范化参数的 SHA-256（`ArgsHash`），`Bridge` 只在 `AnswerAllow` 时签发给该次调用（`GrantTTL = 2 分钟`），`Guard` 执行前核对并一次性消费；换参、重放、过期或未允许的调用被拒绝并写规则拒绝审计，`approvals.json` 每条记录带 `args_hash`。仍缺：凭证只在进程内、单回合有效，不跨进程/重启持久化。§0、§1 #28/#38、§3.2、§6 已同步。
>
> 2026-12-21 再更新（本轮）：在 `6faf4a7` 之上把原「完全缺失」的 6 项（编排层、任务契约、执行状态机、agent 间通信、补偿、per-role 权限与模型、span 级 trace）机制层补上——新叶子包 `internal/orchestrator`（仅 stdlib）＋ `internal/app/orchestrate.go` 接入（research→`single_research`、fanout→`parallel_research` 固定流程；`gather_verify` 由调度器与测试覆盖）。#2、#4、#7、#8、#10、#11、#14、#15、#16、#26、#32 改判（基本齐/部分），#20、#21、#23、#24、#25 补注；§0 完全缺失 6→0，§3.1 移出 6 项并改列剩余 P2/P3 缺口，§5/§6 同步。

---

## 0. 结论

| 维度 | 结论 |
|---|---|
| 已对齐 | 三层状态、上下文组装、幂等去重、崩溃恢复、评估双层、取消传播（6 项，形态不同但语义对上） |
| 部分对齐 | 入口层、agent 构成、共享设施、并行探查、失败策略、审批关卡、安全、结果信封（最小信封仅 research/fanout）、编排层、任务契约、执行状态机、agent 间通信、补偿（saga）、per-role 权限与模型、span 级 trace（15 项；后 7 项本轮由「完全缺失」降级，见 §3.1 注） |
| **完全缺失** | **0 项**（矩阵里原 6 项机制层已落地；剩余子缺口——重规划计数、消息持久化/队列、真实副作用补偿接入、指标导出——见 §3.2） |
| 最要紧的三件 | ① 把任务契约开放给主模型（现在只有代码构造的固定流程，模型不能提交自定义 DAG）；② 重规划循环与 replan 计数/预算（#9）；③ 真实副作用工具的补偿接入与消息/任务表持久化（补偿机制就绪但只读流程记 noop，消息只在内存任务表） |

---

## 1. 三列对照（分节要点 33 行）

### P1 · Multi-Agent System: High-Level Architecture（入口/编排/角色/构成/设施/模型工具）

| # | 英文原版 | 中文整理版 | yy 现状（file:line） | 判定 |
|---|---|---|---|---|
| 1 | A. Entry layer：API client + gateway（AuthN/AuthZ、格式与配额校验、建 wf/task） | 入口层：网关鉴权、配额、创建 wf_042/t_100 | GUI、headless、远程、`yy eval` 四个入口；无网关/配额/租户（`cmd/yy/main.go`、`internal/app/headless.go`） | 部分（桌面单用户可接受） |
| 2 | B. Orchestration layer：planner/DAG builder、router/scheduler、dependency tracker、result aggregator，自身不执行工具 | 编排层只协调不动手 | 新叶子包 `internal/orchestrator`：`Plan` 校验/分层/依赖就绪（`dag.go:13-129`）、`Scheduler` 按依赖并发派发（≤Concurrency）、重试/截止/输出 schema 校验、Continue/Abort 策略（`sched.go:79-255`）；`research`→`single_research`、`fanout`→`parallel_research` 固定流程由代码编排（`internal/app/orchestrate.go:97`、`fanout.go`）；编排器本身不执行工具，执行交 Executor；无通用规划器 | 部分（固定流程代码编排，通用规划仍归模型） |
| 3 | C. Specialized agents：5 个逻辑角色 + 实例数 | 五个专用 Agent（research/browser/analysis/report/review） | 主 agent + `research` + `/side` + `fanout` 分支；角色注册表 `orchestrator/role.go:19-142`（researcher / verifier / synthesizer），verifier/synthesizer 已备指令（`orchestrate.go:44-68`）但只在测试流程里跑过 | 部分 |
| 4 | D. Anatomy of an agent：角色指令、模型配置、限定工具权限、上下文组装器、本地执行状态 | 同上 | 指令 `yy.md`+AGENTS.md；主模型+`retry_model`，子代理按角色取模型（config `roles.<name>.model`，`orchestrate.go:26-42`）；权限=工具组+审批+沙箱，子代理工具白名单按角色固定（researcher 9 只读工具 / verifier 8 / synthesizer 无工具）且与任务 `allowed_tools` 取交集、覆盖只收窄（`role.go:30-142`、`research.go`）；上下文=context 块+compact/Seed；本地状态=session+`state.json`（`internal/prompt/yy.md`、`internal/app/agent.go:82-88`） | 基本齐（verifier/synthesizer 未接入真实流程） |
| 5 | E. Shared infrastructure：注册表、记忆、任务状态+检查点、队列/事件总线、可观测（按租户） | 同上 | 静态工具组、memory、`state.json`、共享任务表（状态+事件+消息行，`orchestrator/board.go`）、applog+audit+eval+span JSONL；无持久队列/独立事件总线、无租户（`internal/toolsurface/groups.go`、`internal/session/state.go`） | 部分 |
| 6 | F. Model + tool layer：LLM 路由/备用、限定工具、运行时逐次鉴权 | 同上 | 单一 OpenAI 兼容 provider + `retry_model`；审批+红线+沙箱在运行时（`internal/approval/approval.go`、`internal/policy/policy.go:162-170`） | 基本齐 |

### P2 · Orchestration: Planning, Routing and Control

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 7 | A. 三种编排：确定性 DAG / LLM 驱动 / **混合** | 同左（生产选混合） | 固定流程为代码级可判定 DAG（`single_research` / `parallel_research` / `gather_verify`，`dag.go:131-220`），主循环仍由 LLM 驱动＝混合；无 LLM 生成 DAG | 部分（固定流程确定性，无动态规划） |
| 8 | B. 五种职责：规划（做什么）/调度（何时）/委派（谁）/执行/评估（能不能收） | 同左 | 已显式分层：规划=`Plan`/`ResearchSpec.ResearchTask`、调度=`Scheduler`、委派=角色+任务契约、执行=`Executor`、评估=`validateOutput`+`Summary` 状态判定（`dag.go`、`sched.go`、`contract.go:139`）；仅覆盖固定流程 | 部分（固定流程内五职责齐） |
| 9 | C. 控制循环六步 + 有限次重规划 | 同左 | 调度器循环只做「就绪→派发→收完成→（失败则 drain）」，有任务级重试次数与预算字段（`contract.go:21-95`），无 replan 循环与计数/预算 | 缺（无重规划） |

### P3 · Agent Delegation and Execution Lifecycle

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 10 | A. 任务契约：task_id/parent/objective/input_refs/output_schema/工具白名单/预算/截止/重试 | 同左；明确禁止带完整历史、默认放开工具、跨租户数据 | `Task` 契约对象（id/parent/role/objective/input_refs/output_schema/allowed_tools/budget{tool_calls,max_chars,timeout_ms}/deadline/retries/depends_on）+ `Validate()` + 输出 schema 校验（``/`any`/`text/nonempty`/`research/report`，`orchestrator/contract.go:65-153`）；research/fanout 分支由 `ResearchSpec.ResearchTask()` 构造（`dag.go:138-170`）；不携带对话历史 | 基本齐（固定流程构造并校验；主模型不能自定义契约） |
| 11 | B. 执行状态机：Created→Queued→Assigned→Running→Completed，含等待审批/工具/重试/超时/取消 | 同左；终态与 checkpoint | `Board` 状态机 13 态（created/queued/assigned/running/waiting_approval/waiting_tool/retrying/completed/failed/canceled/compensating/compensated/compensation_failed）+ 边表校验 + 事件日志 + 版本号乐观锁（`orchestrator/board.go:13-262`）；调度器驱动 queued→assigned(worker-N)→running→completed/failed/canceled/retrying（`sched.go:295-455`） | 基本齐（waiting_approval/waiting_tool 态已定义，执行器未驱动；无任务级 checkpoint 恢复） |
| 12 | C. 结果信封：status、结构化输出引用、证据引用+时间、errors、用量/成本、工具调用清单 | 同左 | **research/fanout 已有最小信封**：工具结果首行 `[research] status: ok · model · tool calls · evidence · usage · 时间`（fanout 另有整体状态/ok-failed 计数），证据行带读取时间，记录 JSON 存完整信封并带 `task_id`/`role`/`trace_id`（`internal/app/envelope.go`、`research.go`、`fanout.go`）；任务表存 Output/OutputValid/Envelope（`board.go:88-110`）；其他工具仍是纯文本，无 output_schema 引用 | 部分（仅 research/fanout） |
| 13 | D. 进度事件 / 原始工具结果 / 校验过的结果，三者别混 | 同左 | 三层已分开：进度事件=任务表 `Event`（状态迁移+detail）与 steps UI；原始工具结果留在子代理 session/transcript；校验过的结果=任务表 `Output`+`OutputValid`（schema 校验通过才置真）；校验只到形态，内容评估仍无 | 部分 |

### P4 · Inter-Agent Communication and Coordination

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 14 | A. 四种协作：居中转发 / 白名单直连 / 共享状态 / 事件驱动 | 同左 | 共享任务表消息行：任务结束向 `*` 广播结果（`result:<task>:<status>`，`CorrelationID=traceID`），`Inbox(task)` 按 Seq 读未 ack 未过期消息（`orchestrator/board.go:299-433`、`internal/app/research_record.go` `postOutcomeMessage`）；无白名单直连/事件总线 | 部分（共享状态消息行） |
| 15 | B. 消息基础设施：信封（msg_id/type/correlation_id/schema_version/payload_ref/ttl）、ack、死信、按 id 去重 | 同左 | `Message` 含 id/from/to/type(note/result/error/ask)/correlation_id/schema_version/payload_ref/ttl_ms/seq/acked；`Post` 按 ID 去重、校验失败进死信、`Ack` 确认、`Inbox` 保序（`board.go:264-433`）；消息行随编排记录落盘（`orchestrate.go:122-172`），仅内存任务表、无独立队列/租约 | 部分（单件在任务表，无持久消息存储） |
| 16 | C. 实际保证：至少一次、分区保序、限长、过期、防环、schema_version 检查 | 同左 | `Post` 校验：重复 ID 幂等去重、TTL 上限 1h 且过期拒收、payload_ref ≤512 runes、未知收件人/自环防环、schema_version 必须为 1，失败进死信；`Inbox` 按 Seq 保序、过期自动过滤（`board.go:264-433`，测试 `TestBoardMessages`）；投递语义是内存读，不是至少一次重投 | 部分（校验与保序齐，无重投/跨进程） |

### P5 · Shared State, Memory and Context Management

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 17 | A. 三层状态：agent 本地 / 共享任务状态（权威）/ 持久记忆 | 同左 | session 内存态 / `state.json`+transcript / memory store（`internal/session/state.go:31-43`、`internal/memory`） | 基本齐 |
| 18 | B. 存储映射：关系库/缓存/对象存储/向量索引/事件日志 | 同左；一个库可撑多层 | 单机 JSON + Markdown；无 Redis/对象存储/向量（`internal/transcript/store.go`、`internal/memory/memory.go`） | 选型差异，非缺口 |
| 19 | C. 上下文组装：挑选/排序/去重/裁到预算，每次重拼、绝不回写 | 同左 | context 块 + compact 三档 + `Seed` 简报（`internal/app/context.go:141-175`、`internal/compact/seed.go`） | 基本齐 |
| 20 | D. 并发写：任务命名空间 + 乐观锁/版本号 + 只有编排器能提交 | 同左 | 任务表内：任务命名空间（plan 内唯一 ID）+ 每项 `Version` 乐观锁（`Board.Update(id, expectedVersion, fn)` 失配返 `ErrVersionConflict`，`board.go:241`）+ 状态迁移只经 `Board.Transition`；聊天文件仍串行/跨聊天工作区独占锁（`internal/workspacelock`，`/undo` 跨聊天拒绝 `internal/snapshot/crosschat.go`） | 部分（任务表有乐观锁；聊天文件仍靠互斥锁） |

### P6 · Parallel Execution and Result Aggregation

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 21 | A. 队列 + worker 池 + 并发上限 | 同左 | 调度器按依赖就绪派发并分配 `worker-N`、并发受 `Options.Concurrency` 限制（`sched.go:152-255`，测试 `TestSchedulerConcurrencyBound`）；`fanout` 每支独立预算与超时（`fanout.go`）；无持久队列 | 部分（无持久队列） |
| 22 | B. 时间线：总耗时 = max(分支) + 串行段 | 同左；提速短分支无收益 | 公式适用，但无测量、无 P95 | 缺观测 |
| 23 | C. 汇合点：依赖检查/去重/证据校验/解锁 | 同左 | `Plan.Ready`/`depsCompleted` 依赖检查并解锁下游（`dag.go:99`、`sched.go:268`），`gather_verify` 里 verify 依赖 q1/q2 全部完成才派发（`TestRunPlanPersistsSagaCompensation`）；fanout 结果汇总合并去重；无跨任务证据校验 | 部分 |
| 24 | D. 取舍：扇出成本放大、子任务未完成的四种策略 | 同左 | 每支预算（tool_calls/max_chars/timeout_ms）与 `PolicyContinue`：失败分支不拖累其他分支，汇总状态为 `partial`（`sched.go:65-72,152-255`，测试 `TestSchedulerPartialOnFailureContinue`）；`PolicyAbort` 取消其余并补偿；无改派/降级替代分支 | 部分（有部分完成保留，无改派/降级） |

### P7 · Failures, Recovery and Human-in-the-Loop

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 25 | A. 失败→动作：超时/429/工具错/结构化输出不合格/重复投递/预算耗尽/死循环/崩溃 | 同左 | 只读重试 1s/5s/30s + 熔断；循环守卫窗口计数（`internal/resilience/resilience.go:24-43`、`internal/app/limits.go:30-32,144`）；调度器层：任务截止/预算超时（`taskContext`）、输出 schema 不合格按 failed 重试（`runTask`/`validateOutput`）、executor panic 捕获为 failed（`safeExec`）、重试上限 `Retries`（`sched.go:295-395`，测试 `TestSchedulerRetries`/`TestSchedulerOutputSchema`/`TestSchedulerTimeoutAndDeadline`） | 部分（429/重复投递仍无专门动作） |
| 26 | B. 五种策略：重试/改派/降级/补偿/取消 | 同左 | 重试✓、降级=`retry_model`✓、取消✓、补偿✓（saga：`PolicyAbort` 或外部取消时按完成逆序 `Completed→Compensating→Compensated|CompensationFailed`，30s 总超时，记录 `Compensated`/`CompensationErrors`，`sched_compensate.go`，测试 `TestSchedulerAbortCompensatesInReverseOrder`/`TestSchedulerExternalCancelCompensates`/`TestRunPlanPersistsSagaCompensation`）；改派无；现有只读流程不注册补偿函数（记 noop） | 部分（补偿机制齐，副作用未接入；无改派） |
| 27 | C. 重试任务 ≠ 重试副作用：同幂等键 + 先查状态 + 无"恰好一次" | 同左 | 台账按 `(tool, digest)` 去重 + intent/outcome + 不确定清单（`ledger.go:48,56-65`） | 齐 |
| 28 | D. 审批关卡：对外+不可撤销、args_hash、一次性、过期 | 同左；LLM 说"已批准"不算授权 | 对话框审批 + 红线 + 工具组 + **审批参数绑定**：`Bridge.Respond` 在询问前 `Begin` 记录调用（工具名 + 规范化 JSON 参数的 SHA-256），只有 `AnswerAllow` 才 `Approve` 签发凭证，否则 `Release`；`Guard` 执行前 `Consume` 核对并一次性消费（未批准/换参/已用/过期/被拒都拒绝，结果 `approval refused: ...` 回给模型并写规则拒绝审计，换参探测会烧掉凭证）；`GrantTTL = 2 分钟`；每回合一张进程内表挂在 `Core.Run` 的 ctx；`approvals.json` 每条带 `args_hash`（`internal/approval/grant.go`、`bridge.go`、`guard.go`，测试 `grant_test.go`、`TestSecurityCommitments/approval-binding`、`TestApprovalDialogEndToEnd`） | 基本齐（回合内参数绑定+过期+一次性；凭证只在进程内、不跨回合/重启持久化） |
| 29 | E. 检查点 + 崩溃恢复：checkpoint = 状态+步骤+产物引用+未完成幂等键，副作用前先写 | 同左 | `state.json` 折叠 journal + `recoverNote` 与台账对账，告知模型"哪些已完成"（`session/state.go:1-43`、`app/recover.go:19-74`） | 基本齐（无租约接管） |
| 30 | F. 取消传播 | 同左 | `cancelRun` + context 传播；取消后不再派发/作废审批未验证 | 齐（验证缺） |

### P8 · Security, Observability and Evaluation

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 31 | A. 不可信内容只当数据（taint）、沙箱、最小权限、每次工具调用运行时鉴权、租户隔离 | 同左；Agent 不把权限借给读到的内容 | 沙箱 + artifact 不受信渲染 + 红线；**27a7886 起** 6 类破坏写法均 DENY（本轮实测）；无 taint 追踪、无租户隔离 | 部分（仅缺 taint/租户） |
| 32 | B. 一条 correlated trace + 指标 + 审计 + 决策记录 | 同左 | applog（不含 prompt）+ HMAC 审计链 + eval 录制；span 树已落地：`plan`/`task`/`subagent`/`compensation` span，`trace_id` 进信封、research 记录与编排记录，JSONL 追加到 `sessions/<id>/orchestration/spans.jsonl`（`orchestrator/span.go`、`internal/app/orchestrate.go:86-172`）；无指标聚合/导出/租户 | 基本齐（无指标与导出） |
| 33 | C. 双层评估：单 agent + 工作流；回归测试；与单 agent 基准对比 | 同左 | golden 44 例 + `yy eval` + judge + 按指纹基线（`internal/eval`、`app/evalcli.go`） | 齐（缺"单 vs 多"对照） |

---

## 2. 七条贯穿判据（4–10 号语义，跨图）

| # | 判据 | yy 现状 | 判定 |
|---|---|---|---|
| 34 | **Agent 永不继承用户/编排器权限**，每次工具调用单独鉴权 | 审批中间件逐次判定；`mcp__*` 动态面不可记住（`internal/approval/allow.go:15-19`） | 齐 |
| 35 | **结果信封是下游唯一可用输入**，原始工具结果不出本 agent 循环 | research/fanout 子代理的原始工具结果不出子代理，主代理只拿到信封头+证据行+报告（`envelope.go`），任务表里下游读的是 `TaskEntry.Output`/`Envelope`（非原始工具结果）；其他工具的结果仍直接进主 transcript | 部分（仅委派工具） |
| 36 | **共享状态是唯一权威**，模型上下文只是投影 | `state.json` 权威 + transcript；上下文每轮重拼 | 基本齐 |
| 37 | **所有硬约束由运行时强制**（权限/审批/幂等/预算），不靠模型自觉 | 红线、审批、台账、预算、超时都在运行时 | 齐（覆盖面见 F1） |
| 38 | **审批必须绑定参数且一次性**（args_hash + expires） | 对话框答案绑定工具名与参数哈希（`ArgsHash`），2 分钟过期，`Guard` 一次性消费；换参/重放/过期即拒（`approval/grant.go`） | 齐（回合内进程内；不跨进程持久化） |
| 39 | **并行只压到最慢分支**，必须与串行基准对比 | `fanout` 有并发，但无"并行 vs 串行"实测 | 缺度量 |
| 40 | **多 agent 不必然更好**，始终拿单 agent 当基准 | eval 有基线，但基线是同配置多次运行，不是"单 vs 多" | 部分 |

---

## 3. yy 缺口清单

### 3.1 完全缺失（P0/P1）

无。2026-12-21 本轮把原表 6 项（任务契约、agent 间通信、编排层、执行状态机、补偿、per-role 权限与模型、span 级 trace）机制层全部补上，实现落在新叶子包 `internal/orchestrator`（仅 stdlib，依赖方向 app → orchestrator，测试 17 例），`internal/app` 通过 `orchestrate.go` 接入，每项判定见 §1 对应行与下方注。

### 3.2 仍缺（P2/P3）

| 级 | 缺口 | 对应要点 | 影响 |
|---|---|---|---|
| P2 | 重规划循环与 replan 计数/预算 | #9 | 计划只在固定流程内可判定，失败后不会改计划 |
| P2 | 消息持久化与跨进程投递 | #15、#16、#21 | 消息只是内存任务表行，进程退出即失；无队列/租约/至少一次重投 |
| P2 | 真实副作用的补偿接入 | #26 | 补偿机制就绪，但现有只读流程不注册补偿函数（记 noop），写工具未接 |
| P2 | verifier/synthesizer 接入真实流程、"单 vs 多"基准 | #3、#33、#40 | 角色与 `gather_verify` 计划已定义，仅测试覆盖，未成为可选流程 |
| P3 | 指标聚合/导出/租户 | #32 | span 只落盘 JSONL，无指标与外部导出 |
| P3 | 证据行覆盖 rg 命中行号与 read_file offset | #12、#35 | 证据只到文件/URL/查询粒度 |

> 2026-12-23 已补（从本表移出）：审批参数绑定（#28、#38）——`internal/approval/grant.go` 的 `Grants` 表按调用 ID 绑定 `ArgsHash(name, args)`（SHA-256，JSON 参数按 key 排序去空白规范化），`Bridge` 询问前 `Begin`、仅允许时 `Approve`（`GrantTTL = 2 分钟`）、其余答案 `Release`；`Guard` 执行前 `Consume`，未批准/换参/已用/过期/被拒一律拒绝并写规则拒绝审计，换参即烧掉凭证；`Core.Run` 每回合放一张表到 ctx；`approvals.json` 记录带 `args_hash`。测试：`internal/approval/grant_test.go`（哈希、一次性、换参、过期、拒绝、Guard、Bridge）与 `TestSecurityCommitments/approval-binding`。仍缺：凭证只在进程内、单回合有效，不跨进程/重启持久化。
>
> 2026-12-21 本轮已补（从「完全缺失」移出）：编排层（#2、#7、#8）——`Plan` 校验/分层/`Ready`（`internal/orchestrator/dag.go:13-129`）、`Scheduler` 按依赖并发派发（≤Concurrency）、任务截止/预算超时、重试、输出 schema 校验、`PolicyContinue`/`PolicyAbort` 与 `Summary`（ok/partial/failed/canceled，`sched.go:79-255`）；三个固定流程 `single_research`/`parallel_research`/`gather_verify`（`dag.go:131-220`）。`research` 走单任务计划（Abort），`fanout` 走并行计划（Continue），每次计划运行写 `sessions/<id>/orchestration/tasks-turn-%04d-<nano>.json`（plan/tasks/events/messages/dead_letters/compensated/usage）并追加 `spans.jsonl`（`internal/app/orchestrate.go:97-172`）。仍缺：主模型自定义契约/DAG、通用规划器、重规划计数（#9）。
>
> 2026-12-21 本轮已补：任务契约（#10）——`Task` 结构（id/parent/role/objective/input_refs/output_schema/allowed_tools/budget/deadline/retries/depends_on）、`Validate()` 与输出 schema 校验（`""`/`any`/`text/nonempty`/`research/report`，`contract.go:65-153`）；`ResearchSpec.ResearchTask()` 统一构造（`dag.go:138-170`）；`researchRecord` 与结果信封带 `task_id`/`role`/`trace_id`（`envelope.go`）。仍缺：契约入口只由代码构造，主模型不能提交自定义契约。
>
> 2026-12-21 本轮已补：执行状态机（#11）——13 态状态机 + 迁移边表 + 事件日志 + `Version` 乐观锁（`Board.Update` 版本冲突返 `ErrVersionConflict`，`board.go:13-262`，测试 `TestStateMachineTransitions`/`TestBoardConcurrentWriters`）；调度器驱动 `created→queued→assigned(worker-N)→running→completed|failed|canceled` 与 `retrying`（`sched.go:295-455`）。仍缺：`waiting_approval`/`waiting_tool` 未由执行器驱动，无任务级 checkpoint 恢复（任务表只在结束时落盘记录）。
>
> 2026-12-21 本轮已补：agent 间通信（#14、#15、#16）——共享任务表上的消息行 `Message{id,from,to,type,correlation_id,schema_version,payload_ref,ttl_ms,seq,acked}`：`Post` 按 ID 去重、校验失败进死信、`Ack`、`Inbox` 按 Seq 保序并过滤过期（`board.go:264-433`，测试 `TestBoardMessages`）；`research`/`fanout` 分支结束后向 `*` 广播 `result:<task>:<status>`（`postOutcomeMessage`）。仍缺：消息只在内存任务表（随记录落盘快照），无独立队列/租约/至少一次重投/跨进程。
>
> 2026-12-21 本轮已补：补偿（#26）——saga 逆完成序补偿：`PolicyAbort` 失败或外部取消时对已完成任务执行 `Completed→Compensating→Compensated|CompensationFailed`，无补偿函数记 noop，30s 总超时，产出 `Compensated`/`CompensationErrors` 与 `compensation` span（`sched_compensate.go`，测试 `TestSchedulerAbortCompensatesInReverseOrder`/`TestSchedulerCompensationError`/`TestSchedulerExternalCancelCompensates`/`TestRunPlanPersistsSagaCompensation`）。仍缺：现有 research/fanout 执行器不注册补偿函数（记 noop），写工具的真实副作用未接。
>
> 2026-12-21 本轮已补：per-role 权限与模型（#4）——角色注册表 `researcher`（9 只读工具）/`verifier`（8，无 `memory_list`）/`synthesizer`（无工具），config `roles.<name>` 可覆盖模型与工具且只收窄不扩权（`role.go:30-142`，测试 `TestRoles`/`TestRoleModelAndNarrowedTools`）；子代理按角色取模型、instructions 与工具池（`research.go`、`orchestrate.go:26-68`）。仍缺：verifier/synthesizer 未接入真实流程；主 agent 角色不变。
>
> 2026-12-21 本轮已补：span 级 trace（#32）——`Trace`/`Span`（`plan`/`task`/`subagent`/`compensation`），缩进树 `Render()` 与 `JSONLines()`（`span.go`）；`research` 子代理 span 在 `researchRun` 里记 model 与 tool_calls，`runPlan` 把 span 追加到 `sessions/<id>/orchestration/spans.jsonl`，`trace_id` 写进信封与记录（`orchestrate.go:86-172`）。仍缺：无指标聚合、无外部导出、无租户。
>
> 2026-12-21 已补（从本表移出）：跨聊天写保护（#20）。实现＝`internal/workspacelock`（每个文件夹一把非阻塞独占 OS 锁，回合粒度，同进程与跨进程都互斥，被拒时提示等待或用 `/worktree` 单独开工作树；只读侧栏对话不取锁，worktree 聊天因根目录不同天然不互斥）；`/undo` 取同一把锁，且快照后另一聊天在同一文件夹有过写入（快照或跳过标记带 `Root`）时拒绝恢复（`internal/snapshot/crosschat.go`）。任务表内另有版本号乐观锁与任务命名空间（`board.go:241`）；仍缺的是聊天文件的并发合并（现在是互斥锁）。
>
> 2026-12-21 已补（从本表移出，降为「部分」）：结果信封（#12、#35）——`research`/`fanout` 的结果首行是信封头（status、model、tool calls、evidence 数、usage（in/out token 与成本）、耗时），有证据时下一行是证据行（工具 + 引用 + 读取时间），其下才是报告正文；同一信封以 JSON 存进每条 research 记录（`envelope.go`），本轮增 `task_id`/`role`/`trace_id`。仍缺：其他工具的信封、结构化输出 schema 引用、下游只读信封的强制约束。
>
> 2026-12-21 已降级（不再单列）：部分完成策略（#24）——`PolicyContinue` 保留已完成分支、失败分支记 failed、汇总为 `partial`（测试 `TestSchedulerPartialOnFailureContinue`）；无改派/降级替代分支。

### 3.3 已对齐（不必再补）

三层状态（#17）、上下文组装（#19）、幂等去重（#27）、崩溃恢复（#29）、取消传播（#30）、双层评估入口（#33）、运行时鉴权（#34）、状态权威（#36）、硬约束运行时强制（#37）。

---

## 4. 证据与口径

| 列 | 来源 | 等级 |
|---|---|---|
| 英文原版 | 8 张 3840×2160 图，逐图读 | 读图转写（标题/副标题/A–F 小节） |
| 中文整理版 | 8 张 2400×3200 图 + 逐图全文 | 读图转写（全文已存 `tweets/2134564460215914872/`） |
| 两版一致性 | 逐图比对标题与小节编号 | 实测一致 |
| yy 现状 | 源码 file:line | 代码 |
| 红线复测（27a7886） | `DecideCall(Auto, "bash", …)` 探针，6 条命令 | 实测：全部 **DENY**（`find / -delete`、`find /home -type f -delete`、`rm -rf .`、`xargs rm -rf < list.txt`、`Clear-Disk -Number 0 -RemoveData`、`Format-Volume -DriveLetter C`），探针文件已删 |

## 5. 未验证

1. 状态机 `waiting_approval`/`waiting_tool` 态已定义但执行器未驱动，审批对话框未接任务表（未做交互验证）。
2. 取消后未派发子任务由 `cancelUnlaunched` 置 `canceled` 并有单测（abort 场景见 `TestRunPlanPersistsSagaCompensation`），但 UI 上的取消与审批作废未人工验证。
3. `fanout` 并发 3 与调度器并发上限的墙钟收益（无串行对照实测）。
4. `roles` 覆盖只影响 research/fanout 子代理（模型与工具白名单收窄）；`verifier`/`synthesizer` 只在测试里经 `runPlan` 跑过，未在真实模型下验证；子代理工具池是固定内置只读工具，不含 MCP 动态工具。
5. 跨聊天锁只做了单测（含 helper 子进程模拟跨进程）；两窗口同开、窗口 + `yy -c` 无头并发、以及 worktree 聊天与主工作区并发未人工验证。被拒的提示目前是回合报错，不是排队等待。
6. 结果信封只覆盖 `research`/`fanout`；信封头对主模型行为的影响（是否更少复述、是否更依赖证据行）未用真实模型对照；证据引用只记工具实际读过的路径/URL/查询，不解析报告里引用的行号。
7. 编排记录与 `spans.jsonl` 只在测试断言过，未在真实长会话里观察落盘体积；任务表不落盘 checkpoint，进程崩溃后只留已写出的记录，不恢复运行中的任务。
8. `go test -race` 因本机 cgo 未启用未跑；并发正确性只靠 `TestBoardConcurrentWriters`、`TestSchedulerConcurrencyBound` 与调度器状态机测试。

## 6. 下一步

1. ~~再补 P1 的跨聊天写保护（锁或版本号），因为它是已确认的数据损失路径。~~ 2026-12-21 已完成（工作区独占锁 + `/undo` 跨聊天拒绝，见 §3.1 注）。
2. ~~给 `research`/`fanout` 的结果加"信封"（status + 证据引用 + 用量），其余不动。~~ 2026-12-21 已完成（最小信封，见 §3.1 注）。
3. ~~编排层只做"可判定的 DAG"——先覆盖 3–5 个固定流程，不追通用规划器。~~ 2026-12-21 已完成（`single_research`/`parallel_research`/`gather_verify` 三个固定流程 + 调度器/状态机/角色/补偿/span，见 §3.1 注）。
4. ~~agent 间通信先做"共享任务表"单件，不做消息总线。~~ 2026-12-21 已完成（任务表消息行：去重/ack/死信/TTL/防环/schema_version，见 §3.1 注）。
5. 把 `gather_verify`（verifier + synthesizer）接成可选流程（如 `/fanout --verify`），并让写工具注册补偿函数，把只读流程的 noop 换成真实 saga。
6. ~~审批参数绑定（args_hash + 过期 + 一次性凭证）——矩阵里仅剩的 P2 安全项（#28/#38）。~~ 2026-12-23 已完成（每回合进程内凭证表，`approval/grant.go`，见 §3.2 注）。
7. 结果信封下一步：让证据行覆盖 `rg` 命中行号与 `read_file` 的 offset，再决定是否给写工具加同样信封。
