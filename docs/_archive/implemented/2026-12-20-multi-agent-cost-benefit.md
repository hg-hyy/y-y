# 多 Agent 的必要性与收益评估（含成本/墙钟公式与 yy 三档建议）

日期：2026-12-20 ｜ yy `as_of 4131552` ｜ 状态：reference（评估）
结论一句话：**多 Agent 不是必需品，是"用 token 换上下文隔离 / 并行墙钟 / 独立视角"的交易**；对 yy 这种单用户桌面 agent，今天只有两处收益成立（只读并行探查、上下文隔离），并行写代码与 swarm 协作在"共享任务状态 + 内容级幂等"补齐前投入产出为负。

---

## 0. 结论表

| 问题 | 结论 |
|---|---|
| 是否必要 | 否。只在 5 个条件里命中 ≥1 条时才值得（§1） |
| 主要收益 | 上下文隔离（省 token、抗 context rot）、并行墙钟（仅当分支独立且不均衡）、独立视角（提质量）、权限收窄（安全）、异质模型（成本结构） |
| 主要代价 | 成本近似线性放大、协调开销超线性、交接成为新失败点、调试成本倍增 |
| 对 yy 的判定 | T0 单 agent 已覆盖多数场景；**T1 只读并行探查值得做**；T2 可写 worker/swarm 暂缓（前置条件未满足，§4） |
| 最要紧的一句 | yy 的瓶颈不是"agent 不够多"，是"状态不够硬"：内容级幂等、run 级 checkpoint、共享任务状态都没有 |

---

## 1. 必要性：五个条件

| # | 条件 | 多 Agent 真正解决的东西 | 不命中时的替代方案 |
|---|---|---|---|
| ① | **上下文必须隔离**：子任务要读几十个文件才得出一句话 | 主线 token 与 context rot（**不是速度**） | 单 agent + 分层压缩 + 工具结果外置 |
| ② | **真并行且不均衡**：分支是网络/IO 等待，关键路径被最慢分支卡住 | 墙钟 | 单 agent 顺序做，或异步工具 |
| ③ | **需要对抗性独立视角**：竞争假设调试、多视角审查 | 质量（对抗锚定效应） | 单 agent 强制列反例，但效果弱于真对抗 |
| ④ | **权限必须收窄**：处理不可信网页/外部内容的那一段必须只读 | 安全边界 | 单 agent 全只读，牺牲能力 |
| ⑤ | **角色需要异质模型/工具**：便宜模型检索、贵模型判断 | 成本结构 | 单模型 + 分档 prompt |

判据：一条都不命中时，多 Agent 只是把同一份工作复制 N 份再拼回去。

---

## 2. 成本 / 墙钟 / 可靠性公式

### 2.1 墙钟

```
T_parallel = max(τ_1 … τ_n) + Σ τ_serial
T_serial   = Σ τ_i + Σ τ_serial
speedup    = T_serial / T_parallel ≤ n / (1 + 串行占比 × n)
```

含义：提速上限被**最慢分支**锁死；分支越不均衡，并行收益越小；串行段越长，并行越无意义。

**算例（数字取自公开长图文的示例，非实测）**：三分支 38 s / 95 s / 52 s，其后串行 30 + 35 + 20 = 85 s。

- `T_parallel = max(38,95,52) + 85 = 180 s`
- 把 38 s 那条提速一半（19 s）：`T` 仍是 **180 s**，收益 0
- 把 95 s 那条提速到 60 s：`T = 60 + 85 = 145 s`，收益 19%
- 串行段压到 40 s：`T = 95 + 40 = 135 s`，收益 25%

结论：**并行要先找长尾分支，不是先加 agent**。

### 2.2 成本

```
C ≈ Σ_{i=1..n} (B_shared_i + B_task_i + O_tool_i)
B_shared_i ≈ 主线简报 / 契约 + 共享状态投影
放大倍数 ≈ 1 + (n-1)·B_shared / C_single
```

含义：每个 agent 都要背一份"共享上下文"，`(n−1)·B_shared` 是纯开销；工具循环的步数也会随分支数线性累加（token ≈ 分支数 × 每分支工具步数）。

**算例（推算）**：主线单次任务 30 次工具调用、平均每次 3k token → 约 90k 输入；若 3 分支各带 6k 简报、各 10 次工具调用 → 约 `3×(6k + 30k) = 108k`，**放大 1.2 倍**；若 5 分支且每个都要重读同一批文件，放大 2–3 倍很常见。

### 2.3 可靠性

```
P_success ≈ ∏_{i=1..n} p_i × ∏_{j=1..n-1} q_j
```

`p_i` = 分支成功率，`q_j` = 交接（信封格式 + 证据校验）通过率。每多一个分支和一次交接，端到端成功率都在乘一个 <1 的因子——这就是为什么"结果信封 + schema 校验"在多 Agent 里是硬要求，不是可选优化。

### 2.4 协调开销

| 规模 | 协调成本 | 经验判断 |
|---|---|---|
| 1 | 0 | 默认 |
| 3–5 | 消息 + 任务表认领 + 少量锁 | 常见甜点 |
| >5 | 超线性：互相等待、重复读、冲突处理 | 需要真正的调度器与限流，通常不划算 |

---

## 3. 负收益场景（yy 上尤其明显）

| 场景 | 为什么亏 |
|---|---|
| 同文件并行改代码 | 互相覆盖；没有单写者锁与 merge 纪律就是灾难 |
| 强依赖串行任务 | 并行度=1，只剩协调开销 |
| 小任务（读一个文件、改一行） | 协调成本 > 任务本身 |
| 需要频繁同步"刚发现的事" | 靠消息同步就退回串行，还多延迟 |
| 没有 trace / checkpoint | 失败无法归因，调试成本是单体的数倍 |

---

## 4. 对 yy 的评估与三档建议

### 4.1 现状（源码核实）

| 能力 | 现状 | 证据 |
|---|---|---|
| 单 agent 主循环 | 44 工具、默认挂载 14、1018 个测试函数（2026-12-20 晚口径） | `docs/generated/facts.md` |
| 上下文压缩 | 三档（50/70/90）**已改为默认开**（`compaction.tiers` 缺省 true，显式 false 才回单阈值）；阈值与保护轮数可配（`prune_percent`/`summary_percent`/`collapse_percent`/`protect_turns`）；已有 `[Summary]` 时增量为“上一版摘要进 system 提示 + 只发 delta” | `internal/app/compactconfig.go`、`internal/compact/compact.go`、`incremental.go` |
| 子代理 | 只有只读 `research`：8000 字符回报、2 分钟超时、深度固定 1 | `internal/app/research.go:34-68` |
| 共享任务状态 | 无 agent 间任务表；`todo` 扩展默认关且存在框架 session 内 | `internal/app/agent.go:103-104` |
| 幂等 | 第一索引仍是框架 `CallID`；**已增加第二索引 `(tool, args digest)` + 时间窗**（`resilience.Policy.DedupeWindow`，默认 10 分钟，负值关闭）：`write_file`/`edit_file` 同参重放已记录结果，其余副作用工具首次命中返回“疑似重复副作用”拒绝、模型原样再发一次即确认执行，明确失败不算重复，空 CallID 用合成 `auto-` id 仍受保护。注意：它按时间窗去重，不是跨 run/step 的确定性内容键 | `internal/resilience/ledger.go`、`resilience.go`、`internal/app/resilience.go` |
| run 级 checkpoint | `checkpoint` 零命中；`snapshot` 只覆盖工作区文件。已补 **journal + `state.json`**：`turn_start`（goal/plan）、每个完成的工具调用写 `tool` 事件（call_id/tool/digest/failed/摘要），折叠成 open 回合与已完成步骤；下一回合在用户消息前注入 `[harness]` 恢复注记（journal 已完成调用 + 台账对账 + 结果未定调用）。但它是“续做提示 + 步骤账本”，不是可回滚、可重放的 run 级 checkpoint | `internal/session/state.go`、`journal.go`、`internal/app/recover.go` |
| 并行聊天 | 每个聊天可独立 worktree（不是多 agent 协作） | `internal/app/worktree.go:117-207` |

### 4.2 三档

| 档位 | 内容 | 必要性 | 前置条件 | 判定 |
|---|---|---|---|---|
| **T0 单 agent** | 现状 | 覆盖多数场景 | —— | **保持默认** |
| **T1 只读并行探查** | 多个 `research` 并行扇出，主线合并结论 | **有真实收益**：上下文隔离 + 网络等待并行化，零写冲突 | 并发限流、结果去重、合并预算 | **现在就能做**（已落地 `fanout`，见 §9） |
| **T2 可写 worker / swarm** | 多实例改代码 + 共享任务表 + 消息 | 收益不确定，风险确定 | ① 内容级幂等键 ② run 级 checkpoint ③ 单写者锁 + 队级审批 ④ 逐步 trace | **暂缓** |

### 4.3 T2 准入清单（缺一不可）

1. **内容级幂等键**：`hash(run, step, tool, normalized_payload)`，不能只用 `CallID`（yy 现状见 §4.1；S1 的 digest 索引已补上“同工具同参数时间窗内去重”，但仍是时间窗启发式，不是确定性的 run/step 内容键）。
2. **run 级 checkpoint**：状态 + 步骤 + 产物引用 + 未完成幂等键，每步落盘；现在有文件快照 + journal/`state.json`（续做提示与已完成 call_id 账本），缺可恢复的 run 状态与产物引用。
3. **单写者锁 + 队级审批**：多实例共用工作区时，写操作串行化，审批归属明确。
4. **逐步 trace**：每个 agent/每次工具调用一个 span，否则多 Agent 的失败无法归因。
5. **结果信封**：交接只传"校验过的结构化结果 + 证据引用"，不传对话历史（`research` 的 8000 字符上限是雏形）。

---

## 5. 行业旁证（非实测，用于校准预期）

| 来源 | 事实 | 对本评估的意义 |
|---|---|---|
| Codex 官方 developer commands 文档 | agent teams「显著更耗 token」，协调开销随队友数上升，建议 3–5 个；同一文件编辑会覆盖、串行任务更适合单会话 | 与 §2.4 的甜点判断一致 |
| Claude Code 官方 agent teams 文档 | 至今为实验特性（`CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1`）；限制含不可嵌套、lead 不可移交、resume 后 in-process 队友停止 | 成熟度本身说明它不是必需品 |
| 公开长图文《多 Agent 系统架构》八图 | 明确"并行只压到最慢分支""扇出 token ≈ 分支数 × 工具循环步数""必须拿单 Agent 当基准" | 与本报告 §2 公式同构；其数字为示例 |

---

## 6. 未验证项（明确不算结论）

1. **T1 的真实墙钟收益**：yy 的 `research` 目前只能串行调用，没有并行版本，没有实测。（2026-12-20 晚：框架同轮多 tool call 默认串行、yy 未开启 `AllowConcurrentInvocations`；`fanout` 以工具内并发落地，单测用同时阻塞的三支证明了并发与按序合并，但真实 provider 的墙钟与 token 对照数字仍未实测，见 §9。）
2. **扇出的 token 放大倍数**：§2.2 是公式推算，未在 yy 上跑对照。
3. **并发上限**：yy 没有限流器，3 个并行 `research` 会不会撞上游 provider 的 429，未测。
4. **合并成本**：多份 8000 字符报告合并进主线后的输入增量，未测。
5. **T2 的写冲突概率**：没有多实例实验数据，只有"同文件会覆盖"的定性结论。
6. 行业旁证中的数据（Codex/Claude Code 的 token 倍率）均为定性描述，未取到具体倍数。

---

## 7. 下一步

1. 做 T1 最小实验：`research` 支持一次传多个问题并行跑，输出「串行 vs 并行」的墙钟与 token 对照表（唯一能立刻拿到正收益的形态）。
2. 把 §4.3 准入清单变成可勾选的自检项（10 条以内），作为"是否够格上 T2"的门槛。
3. 若 T1 证实收益，再评估"并行 research + 合并器"是否需要独立预算与限流。
4. T2 的三项前置（幂等键、checkpoint、单写者锁）按现有 P0 清单排期，不与多 Agent 混做。
5. 把本文 §2 的公式沉淀成测量脚本，任何多 Agent 提案先用它算一遍再讨论。

---

## 8. 核验记录（2026-12-20 晚，对照当前代码与框架源码）

对本文与一份同题评审笔记（一～四节：同项目两聊天的上下文分层、只读并行探查、未验证项、下一步）逐条核实：

### 8.1 成立

- **对话/会话隔离、系统提示与工具面共享**：每个聊天一个 `sessions/<sid>/`（`transcript.json` + `meta.json`），`m.sessions[conv]` 按聊天 id 各建 `agent.Session`，`instructions` 与工具表同一份。
- **`<context>` 每聊只在首条消息注入一次**（`firstPrompt` 在 `!store.Empty()` 时直接返回原文）；项目长期记忆按项目路径（`ProjectKey`：目录名 + 路径哈希）共享，worktree 聊天继承项目记忆。
- **同项目两聊天可同时运行、没有跨聊天写锁**（`beginSendIn` 注释明确“另一个聊天在后台跑”）。
- **`/undo` 越界**：`snapshot.restore` 对 `listCurrent(m.Root)` 里快照不认识的文件执行 `os.Remove`——另一个聊天在快照之后新建的文件会被回滚删掉。
- **`research`**：单问题（`ArgName: "question"`）、8000 字符上限、2 分钟超时、记录文件名 `research-turn-%04d-%d.json`（turn + UnixNano）；与 `/side` 共用 `researchTools` 白名单与 `readOnlyGate`（失败即拒、不弹窗）；`/side` 墙钟 5 分钟（`sideWallClock`）。
- **fan-out 四个前置问题**：分支共享父回合的 `turnLimits`（工具预算 30 次/回合、用量/成本累计都记到父回合），结果按 8000 字符/份线性放大，记录按时间戳命名。
- **T2 仍不具备准入**：无单写者锁、无队级审批、无跨 agent 共享任务表（`todo` 扩展默认关且只在框架 session 内存中）、无逐步 trace、无结构化结果信封（`research` 8000 字符文本是雏形）。

### 8.2 更正 / 已过时

- **测试数**：§4.1 的“约 970 测试函数”已过时，当前 `docs/generated/facts.md` 为 1018；工具面仍是 44 工具、默认 14。
- **三档压缩默认关**：已过时，`compaction.tiers` 默认开（S1）。
- **幂等只认 CallID**：已过时，S1 增加了 `(tool, args digest)` 时间窗第二索引与确认协议；但“确定性内容级键”仍缺，§4.3 的 T2 门槛结论不变。
- **run 级 checkpoint 零命中**：已过时一半，现有 journal + `state.json` + 恢复注记（S2），但没有可恢复的 run 状态机。
- **循环守卫“比较上一条签名 / lastSig 被并发覆盖”**：已过时，S3 改为最近 6 次已完成调用的环形窗口（`recent []recentCall`）+ `sync.Mutex`，不存在数据竞争；并发分支仍共享同一预算与窗口（语义干扰仍在，但机制不是 lastSig）。
- **“10 次工具调用档位共享”**：不准确。子代理没有独立档位，它直接复用父回合的 `turnLimits`（30 次预算），子代理内每次工具调用都会扣父回合预算，用量与成本也计入父回合。
- **“第二个聊天看不到第一个聊天之后新增的 AGENTS.md/记忆/技能”**：只对“先开、后改”的聊天成立；若第二个聊天在改动之后才发首条消息，`contextBlock` 在首条消息时现算，会包含最新内容。真正的问题是**单个长聊天首条消息后不刷新**。
- **`/side` 设计文档状态**：已实现并更新：`docs/2026-12-20-side-chat-design.md` 追加 §13 落地记录，`docs/registry.json` 状态为 `implemented`，“实现与草案的差异”已在该节。

### 8.3 未验证项 1 的答案（同轮多 tool call 是否并行）

查框架源码 `agent-framework-go` 的 `agent/harness/toolautocall/autocall.go`：`processFunctionCalls` 在 `len(funcCalls) > 1 && f.allowConcurrentInvocations` 时才会起 goroutine 并行，`Config.AllowConcurrentInvocations` **默认 false**；yy 只在有延迟 MCP 工具时构造 `&toolautocall.Config{AdditionalTools: deferred}`，**未开启**该开关。结论：**yy 当前同一轮内多个工具调用是串行执行的**；fan-out 只能做成“工具内并发”（方案 B，`fanout` 工具内并发调多个只读子代理），或先逐项审计审批弹窗、循环守卫、transcript 写入、遥测后再打开框架并发（风险高，不推荐作为第一步）。

---

## 9. 落地记录：T1 `fanout` 最小实现（2026-12-20 晚）

按方案 B 落地，默认工具面不变（仍 14 个核心工具、3664 字符 schema）；`fanout` 与 `research` 同组（`tools.research` 开启才挂载，`tools` 全开时 45 个工具、13555 字符 schema）。

| 项 | 落地内容 | 位置 |
|---|---|---|
| 工具契约 | `fanout(questions[1..3], max_chars_per=4000)`：空问题/超过 3 个直接 `Error:` 拒绝且不调模型；`max_chars_per` 钳到 200–8000；描述写明只读、互不依赖的问题才并行 | `internal/app/fanout.go`、`internal/tools/inputs.go`（`FanoutInput`） |
| 并发与超时 | 每个问题一个 goroutine（最多 3 路并发），整体 200 s、单项 90 s（变量可测）；每支继承主回合 ctx，主回合取消/成本上限会一起停 | `fanout.go`（`fanout`/`fanoutBranch`） |
| 独立预算与计量 | 每支 `newTurnLimits(10)`：独立 10 次工具调用预算与环形循环守卫，互不干扰也不花主回合 30 次预算；分支用量（token/调用数/成本）在返回时经 `turnLimits.Absorb` 并入主回合，跨成本上限照常触发停止；记录路径 `research-turn-<turn>-q<序号>-<nano>.json` | `fanout.go`、`limits.go`（`Absorb`/`Calls`）、`research.go`（`researchOpts`/`researchOne`） |
| 结果合并 | 按提问顺序输出：`1) 问题 — 1.2s, 3 tool call(s)` + 报告；每支报告先按 `max_chars_per` 截断（带截断标记），正文共享 12000 字符总额（从前往后分配，超限先截断再省略）；失败支只写自己的 `Error:` 项，整体不是错误 | `fanout.go`（`fanoutAssemble`） |
| 只读与审批 | 复用 `researchTools` 白名单 + `readOnlyGate`（子代理内不能调 `research`/`fanout`/`bash`/写文件，需询问即拒）；主代理调用按外部工具：`ask`/`auto` 询问、`unsafe` 放行、不能记住或始终允许、`CapFSRead|CapNet`、`ReachesNetwork` 计为联网；审批标签固定 `fanout`、详情写明并行数量与首个问题 | `internal/app/research.go`、`internal/approval/{approval.go,fanout.go,caps.go,allow.go}`、`internal/policy/policy.go` |
| 工具面与预算 | 加入 `toolsurface` 的 research 组与挂载顺序（`research, fanout`）；全开 schema 预算 44→45 工具、13000→13600 字符（实测 13555）；非桌面预算 9450→10300（实测 10268）；golden 基线按新指纹重录 | `internal/toolsurface/groups.go`、`internal/app/{tools_schema_test.go,toolsurface_test.go}`、`internal/eval/testdata/baseline.json` |

测试：`internal/app/fanout_test.go`（三支并发且按序合并、单支失败隔离、输入规则与两级字符上限、默认面不挂载；端到端经假模型走主代理→两支子代理→合并结果，并核对子代理只拿只读工具、记录按 `-q1-`/`-q2-` 命名）、`TestTurnLimitsAbsorb`（分支用量并入主回合并触发成本上限）、`TestFanoutToolPolicy`（审批 caps/各模式裁决/不可记住/标签与详情）。

仍未做（§6 其余未验证项）：真实 provider 下串行 vs 并行的墙钟与 token 对照、3 路并发是否触发上游 429（`fanout` 里没有限流器，靠模型自己最多传 3 个问题）；"合并器"与更强限流未做。
