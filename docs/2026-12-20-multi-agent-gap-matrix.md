# Multi-Agent 架构 40 要点 × yy 缺口矩阵（英文原版 / 中文整理版 / yy 现状）

日期：2026-12-20（2026-12-21 更新）｜ yy `as_of 984322a` + 跨聊天写保护 + research/fanout 最小结果信封（本轮改动） ｜ 状态：reference（差距矩阵）
来源：`tweets/2134319194766455119/`（@ConsciousRide 英文原版，8 张 3840×2160）与 `tweets/2134564460215914872/`（@miles_mazy 中文整理版，含逐图全文）。
计数口径：**40 = 33 个分节要点（A–F，按图）+ 7 条贯穿判据**，每行一个编号，便于逐条勾选。
证据等级：英文/中文两列＝**读图转写**（两版结构已逐图核对一致）；yy 列＝**代码**（file:line 随行给出）。

> 口径变更：本文起稿时 HEAD 是 `34d1684`，定稿时前进到 **`27a7886`（"fix: close adversarial review findings (F1-F10, A1-A7)"）**。该提交把审查里的 F1（红线只挡已知写法）关掉了：`find / -delete`、`xargs rm -rf`、`rm -rf .`、`Clear-Disk`、`Format-Volume` 现在全部 **DENY**（本轮实测，见 §4）。表中 #31 已按新状态改写。
>
> 2026-12-21 更新：在 `984322a` 之上补了 **跨聊天写保护**（工作区级独占锁 + `/undo` 跨聊天新鲜度拒绝）与 **research/fanout 最小结果信封**（status + 证据引用与读取时间 + 用量 + 工具调用清单，可读头行 + 记录 JSON）。#20、#12、#35 改判「部分」，§0 完全缺失从 8 项减为 6 项，§3.1 删去对应行并加注，§5/§6 同步。

---

## 0. 结论

| 维度 | 结论 |
|---|---|
| 已对齐 | 三层状态、上下文组装、幂等去重、崩溃恢复、评估双层、取消传播（6 项，形态不同但语义对上） |
| 部分对齐 | 入口层、agent 构成、共享设施、并行探查、失败策略、审批关卡、安全、结果信封（最小信封仅 research/fanout）（8 项） |
| **完全缺失** | **编排层（planner/DAG/scheduler/aggregator）、任务契约、agent 间通信、补偿（saga）、per-role 权限与模型、span 级 trace**（6 项；跨聊天写保护与结果信封已在本轮补上，见 #20、#12/#35） |
| 最要紧的三件 | ① 任务契约+结果信封（没有它就没有可校验的交接）；② agent 间通信（现在并行但不相干）；③ 编排层（全靠模型即兴规划，无可审计执行图） |

---

## 1. 三列对照（分节要点 33 行）

### P1 · Multi-Agent System: High-Level Architecture（入口/编排/角色/构成/设施/模型工具）

| # | 英文原版 | 中文整理版 | yy 现状（file:line） | 判定 |
|---|---|---|---|---|
| 1 | A. Entry layer：API client + gateway（AuthN/AuthZ、格式与配额校验、建 wf/task） | 入口层：网关鉴权、配额、创建 wf_042/t_100 | GUI、headless、远程、`yy eval` 四个入口；无网关/配额/租户（`cmd/yy/main.go`、`internal/app/headless.go`） | 部分（桌面单用户可接受） |
| 2 | B. Orchestration layer：planner/DAG builder、router/scheduler、dependency tracker、result aggregator，自身不执行工具 | 编排层只协调不动手 | 只有 `runtime.Core` 单轮循环；`fanout` 在工具体内并发 3（`internal/app/fanout.go`） | **缺** |
| 3 | C. Specialized agents：5 个逻辑角色 + 实例数 | 五个专用 Agent（research/browser/analysis/report/review） | 主 agent + `research` + `/side` + `fanout` 分支；无角色注册表（`internal/app/research.go:64-68`） | 部分 |
| 4 | D. Anatomy of an agent：角色指令、模型配置、限定工具权限、上下文组装器、本地执行状态 | 同上 | 指令 `yy.md`+AGENTS.md；单一模型+`retry_model`；权限=工具组+审批+沙箱；上下文=context 块+compact/Seed；本地状态=session+`state.json`（`internal/prompt/yy.md`、`internal/app/agent.go:82-88`） | 部分（缺 per-role 权限与模型） |
| 5 | E. Shared infrastructure：注册表、记忆、任务状态+检查点、队列/事件总线、可观测（按租户） | 同上 | 静态工具组、memory、`state.json`、applog+audit+eval；无队列/事件总线、无租户（`internal/toolsurface/groups.go`、`internal/session/state.go`） | 部分 |
| 6 | F. Model + tool layer：LLM 路由/备用、限定工具、运行时逐次鉴权 | 同上 | 单一 OpenAI 兼容 provider + `retry_model`；审批+红线+沙箱在运行时（`internal/approval/approval.go`、`internal/policy/policy.go:162-170`） | 基本齐 |

### P2 · Orchestration: Planning, Routing and Control

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 7 | A. 三种编排：确定性 DAG / LLM 驱动 / **混合** | 同左（生产选混合） | 只有"模型在上下文里自己规划"，无代码级 DAG | **缺** |
| 8 | B. 五种职责：规划（做什么）/调度（何时）/委派（谁）/执行/评估（能不能收） | 同左 | 全部由模型隐式承担，无显式分层 | **缺** |
| 9 | C. 控制循环六步 + 有限次重规划 | 同左 | 只有 turn 循环；无 replan 计数与预算 | 缺 |

### P3 · Agent Delegation and Execution Lifecycle

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 10 | A. 任务契约：task_id/parent/objective/input_refs/output_schema/工具白名单/预算/截止/重试 | 同左；明确禁止带完整历史、默认放开工具、跨租户数据 | 只有 tool call 的 name+args；`fanout`/`research` 有字符与超时上限，但不是契约对象（`fanout.go`、`research.go:34-46`） | **缺** |
| 11 | B. 执行状态机：Created→Queued→Assigned→Running→Completed，含等待审批/工具/重试/超时/取消 | 同左；终态与 checkpoint | 无状态机；仅有 UI 的"等待审批"态（`internal/app/approvaldialog.go`） | **缺** |
| 12 | C. 结果信封：status、结构化输出引用、证据引用+时间、errors、用量/成本、工具调用清单 | 同左 | **research/fanout 已有最小信封**：工具结果首行 `[research] status: ok · model · tool calls · evidence · usage · 时间`（fanout 另有整体状态/ok-failed 计数），证据行带读取时间，记录 JSON 存完整信封（`internal/app/envelope.go`、`research.go`、`fanout.go`）；其他工具仍是纯文本，无 output_schema 引用 | 部分（仅 research/fanout） |
| 13 | D. 进度事件 / 原始工具结果 / 校验过的结果，三者别混 | 同左 | 前两者有（steps UI、transcript），第三层不存在 | 部分 |

### P4 · Inter-Agent Communication and Coordination

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 14 | A. 四种协作：居中转发 / 白名单直连 / 共享状态 / 事件驱动 | 同左 | research、side、fanout 彼此完全隔离，不通信 | **缺** |
| 15 | B. 消息基础设施：信封（msg_id/type/correlation_id/schema_version/payload_ref/ttl）、ack、死信、按 id 去重 | 同左 | 无消息层；`deadletter.jsonl` 是副作用死信，不是消息（`internal/resilience/ledger.go:163-175`） | **缺** |
| 16 | C. 实际保证：至少一次、分区保序、限长、过期、防环、schema_version 检查 | 同左 | N/A | 缺 |

### P5 · Shared State, Memory and Context Management

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 17 | A. 三层状态：agent 本地 / 共享任务状态（权威）/ 持久记忆 | 同左 | session 内存态 / `state.json`+transcript / memory store（`internal/session/state.go:31-43`、`internal/memory`） | 基本齐 |
| 18 | B. 存储映射：关系库/缓存/对象存储/向量索引/事件日志 | 同左；一个库可撑多层 | 单机 JSON + Markdown；无 Redis/对象存储/向量（`internal/transcript/store.go`、`internal/memory/memory.go`） | 选型差异，非缺口 |
| 19 | C. 上下文组装：挑选/排序/去重/裁到预算，每次重拼、绝不回写 | 同左 | context 块 + compact 三档 + `Seed` 简报（`internal/app/context.go:141-175`、`internal/compact/seed.go`） | 基本齐 |
| 20 | D. 并发写：任务命名空间 + 乐观锁/版本号 + 只有编排器能提交 | 同左 | 同一聊天串行（天然单写者）；跨聊天＝工作区独占锁（回合粒度，`internal/workspacelock`，跨进程），`/undo` 取同一把锁并在快照后另一聊天改过同文件夹时拒绝恢复（`internal/snapshot/crosschat.go`）；**无版本号/乐观锁、无任务命名空间** | 部分（有互斥锁，无版本号） |

### P6 · Parallel Execution and Result Aggregation

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 21 | A. 队列 + worker 池 + 并发上限 | 同左 | `fanout` 工具体内并发 3、每支独立预算与超时（`fanout.go`） | 部分（无队列） |
| 22 | B. 时间线：总耗时 = max(分支) + 串行段 | 同左；提速短分支无收益 | 公式适用，但无测量、无 P95 | 缺观测 |
| 23 | C. 汇合点：依赖检查/去重/证据校验/解锁 | 同左 | 工具内合并去重，无跨任务汇合 | 部分 |
| 24 | D. 取舍：扇出成本放大、子任务未完成的四种策略 | 同左 | 每支 token 与字符上限有；无"部分完成"策略 | 缺策略 |

### P7 · Failures, Recovery and Human-in-the-Loop

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 25 | A. 失败→动作：超时/429/工具错/结构化输出不合格/重复投递/预算耗尽/死循环/崩溃 | 同左 | 只读重试 1s/5s/30s + 熔断；循环守卫窗口计数（`internal/resilience/resilience.go:24-43`、`internal/app/limits.go:30-32,144`） | 部分（分类不全） |
| 26 | B. 五种策略：重试/改派/降级/补偿/取消 | 同左 | 重试✓、降级=`retry_model`✓、取消✓；**改派与补偿无**（`agent.go:82-88`） | 缺补偿 |
| 27 | C. 重试任务 ≠ 重试副作用：同幂等键 + 先查状态 + 无"恰好一次" | 同左 | 台账按 `(tool, digest)` 去重 + intent/outcome + 不确定清单（`ledger.go:48,56-65`） | 齐 |
| 28 | D. 审批关卡：对外+不可撤销、args_hash、一次性、过期 | 同左；LLM 说"已批准"不算授权 | 对话框审批 + 红线 + 工具组；**无 args_hash 绑定、无过期、无一次性凭证**（`approvaldialog.go`） | 部分 |
| 29 | E. 检查点 + 崩溃恢复：checkpoint = 状态+步骤+产物引用+未完成幂等键，副作用前先写 | 同左 | `state.json` 折叠 journal + `recoverNote` 与台账对账，告知模型"哪些已完成"（`session/state.go:1-43`、`app/recover.go:19-74`） | 基本齐（无租约接管） |
| 30 | F. 取消传播 | 同左 | `cancelRun` + context 传播；取消后不再派发/作废审批未验证 | 齐（验证缺） |

### P8 · Security, Observability and Evaluation

| # | 英文原版 | 中文整理版 | yy 现状 | 判定 |
|---|---|---|---|---|
| 31 | A. 不可信内容只当数据（taint）、沙箱、最小权限、每次工具调用运行时鉴权、租户隔离 | 同左；Agent 不把权限借给读到的内容 | 沙箱 + artifact 不受信渲染 + 红线；**27a7886 起** 6 类破坏写法均 DENY（本轮实测）；无 taint 追踪、无租户隔离 | 部分（仅缺 taint/租户） |
| 32 | B. 一条 correlated trace + 指标 + 审计 + 决策记录 | 同左 | applog（不含 prompt）+ HMAC 审计链 + eval 录制；无 span 树（`internal/audit/audit.go`、`internal/applog`） | 部分 |
| 33 | C. 双层评估：单 agent + 工作流；回归测试；与单 agent 基准对比 | 同左 | golden 44 例 + `yy eval` + judge + 按指纹基线（`internal/eval`、`app/evalcli.go`） | 齐（缺"单 vs 多"对照） |

---

## 2. 七条贯穿判据（4–10 号语义，跨图）

| # | 判据 | yy 现状 | 判定 |
|---|---|---|---|
| 34 | **Agent 永不继承用户/编排器权限**，每次工具调用单独鉴权 | 审批中间件逐次判定；`mcp__*` 动态面不可记住（`internal/approval/allow.go:15-19`） | 齐 |
| 35 | **结果信封是下游唯一可用输入**，原始工具结果不出本 agent 循环 | research/fanout 子代理的原始工具结果不出子代理，主代理只拿到信封头+证据行+报告（`envelope.go`）；其他工具的结果仍直接进主 transcript | 部分（仅委派工具） |
| 36 | **共享状态是唯一权威**，模型上下文只是投影 | `state.json` 权威 + transcript；上下文每轮重拼 | 基本齐 |
| 37 | **所有硬约束由运行时强制**（权限/审批/幂等/预算），不靠模型自觉 | 红线、审批、台账、预算、超时都在运行时 | 齐（覆盖面见 F1） |
| 38 | **审批必须绑定参数且一次性**（args_hash + expires） | 只有对话框确认，无参数绑定与过期 | 部分 |
| 39 | **并行只压到最慢分支**，必须与串行基准对比 | `fanout` 有并发，但无"并行 vs 串行"实测 | 缺度量 |
| 40 | **多 agent 不必然更好**，始终拿单 agent 当基准 | eval 有基线，但基线是同配置多次运行，不是"单 vs 多" | 部分 |

---

## 3. yy 缺口清单

### 3.1 完全缺失（P0/P1）

| 级 | 缺口 | 对应要点 | 影响 |
|---|---|---|---|
| P0 | 任务契约（结构化输入对象） | #10 | 委派只能靠自然语言，无法校验"该给什么、不该给什么" |
| P0 | agent 间通信（共享任务表/消息/去重） | #14、#15、#16 | 并行但不相干，无法协同 |
| P0 | 编排层（planner/DAG/scheduler/dependency tracker/aggregator） | #2、#7、#8、#9 | 无可审计执行图，无法确定性重放 |
| P1 | 执行状态机 | #11 | 任务级状态不可见、不可恢复 |
| P1 | 补偿（saga） | #26 | 取消/失败后无法撤销已完成对外动作 |
| P1 | per-role 权限与模型 | #4 | 工具组是全局开关，做不到"这个角色只读" |
| P2 | span 级 trace | #32 | 多 agent 上量后失败无法归因 |
| P2 | 审批参数绑定（args_hash/过期/一次性） | #28、#38 | "人点过同意"不绑定具体参数 |
| P2 | "部分完成"策略 | #24 | 分支失败后无既定处置规则 |

> 2026-12-21 已补（从本表移出）：跨聊天写保护（#20）。实现＝`internal/workspacelock`（每个文件夹一把非阻塞独占 OS 锁，回合粒度，同进程与跨进程都互斥，被拒时提示等待或用 `/worktree` 单独开工作树；只读侧栏对话不取锁，worktree 聊天因根目录不同天然不互斥）；`/undo` 取同一把锁，且快照后另一聊天在同一文件夹有过写入（快照或跳过标记带 `Root`）时拒绝恢复（`internal/snapshot/crosschat.go`）。仍缺的是**乐观锁/版本号**与任务命名空间——现在是互斥而非并发合并。
>
> 2026-12-21 已补（从本表移出，降为「部分」）：结果信封（#12、#35）——`research`/`fanout` 的结果首行是信封头（status、model、tool calls、evidence 数、usage（in/out token 与成本）、耗时），有证据时下一行是证据行（工具 + 引用 + 读取时间），其下才是报告正文；同一信封以 JSON 存进每条 research 记录（`envelope.go`）。仍缺：其他工具的信封、结构化输出 schema 引用、下游只读信封的强制约束。

### 3.2 已对齐（不必再补）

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

1. 执行状态机在 UI 上的"等待审批"态是否足以覆盖 #11 的部分语义（未做交互验证）。
2. 取消后"未派发子任务"与"作废审批"在 fanout 场景下的实际行为（未构造）。
3. `fanout` 并发 3 的墙钟收益（无串行对照实测）。
4. per-role 权限若只靠工具组开关，是否会在 MCP 工具上漏（MCP 工具不受组表约束）。
5. 跨聊天锁只做了单测（含 helper 子进程模拟跨进程）；两窗口同开、窗口 + `yy -c` 无头并发、以及 worktree 聊天与主工作区并发未人工验证。被拒的提示目前是回合报错，不是排队等待。
6. 结果信封只覆盖 `research`/`fanout`；信封头对主模型行为的影响（是否更少复述、是否更依赖证据行）未用真实模型对照；证据引用只记工具实际读过的路径/URL/查询，不解析报告里引用的行号。

## 6. 下一步

1. ~~再补 P1 的跨聊天写保护（锁或版本号），因为它是已确认的数据损失路径。~~ 2026-12-21 已完成（工作区独占锁 + `/undo` 跨聊天拒绝，见 §3.1 注）。
2. ~~给 `research`/`fanout` 的结果加"信封"（status + 证据引用 + 用量），其余不动。~~ 2026-12-21 已完成（最小信封，见 §3.1 注）。
3. 编排层只做"可判定的 DAG"——先覆盖 3–5 个固定流程，不追通用规划器。
4. agent 间通信先做"共享任务表"单件，不做消息总线。
5. 结果信封下一步：让证据行覆盖 `rg` 命中行号与 `read_file` 的 offset，再决定是否给写工具加同样信封。