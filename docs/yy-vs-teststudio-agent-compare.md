# yy × TestStudio：Agent 层交叉比对（2026-12-17；2026-12-18 复核）

> **比对对象**
> - `C:\Users\Administrator\Desktop\yy`（Go 1.27.5 + `microsoft/agent-framework-go v0.4.1-0.20261215144827`，MyGo 原生 UI）
> - `C:\Users\Administrator\Desktop\TestStudio`（C# / .NET 10 + `Microsoft.Agents.AI 1.28.0`，WPF + TUI + Web 三宿主）
>
> **行号口径**：均以本次磁盘文件为准，用 `[IO.File]::ReadAllLines().Count` 计数（含空行）；2026-12-18 复核 `internal/app/agent.go` 实测 **1,142 行**、`view.go` 1,248 行（yy 代码量为 Python 遍历 `internal` 实测：生产 181 文件 / 38,499 行，测试 160 文件 / 34,110 行 / 712 个 `Test*`；现状见 `generated/facts.md`）。 <!-- facts:ignore -->
>
> **证据分级**：`【实测】`本次命令计数/grep 结果；`【源码】`读过实现（部分由并行只读审计代读并抽查，见 §17）；`【推断】`由代码结构推理；`【自述】`代码注释/README 自述，未独立验证。
>
> **数字口径（2026-12-19 注记）**：本文 yy 侧的文件数/行数/工具数/测试数/包数是 2026-12-18 的实测快照（带 `<!-- facts:ignore -->` 的历史行），当前数字以 [`generated/facts.md`](generated/facts.md) 为准（默认工具分组见 [`next-phase-plan.md`](next-phase-plan.md)）。2026-12-19 已按现状修正：yy 在 `workspace_write` 下为 bash 提供 OS 级沙箱（Windows Low 完整性 / Linux Landlock，见 `docs/security.md` §1），评测已扩到 30 条 golden + LLM Judge + 回放（`internal/eval`）。

---

## 0. 结论摘要

1. **两者是同一族谱的两代不同取舍**：都建立在 Microsoft Agent Framework 之上（TS 用 .NET 1.28，yy 用 Go 移植版），都把"框架不提供的生产化能力"写在自己这一层。**TS 把 70% 的工程量投在"循环韧性 + 工具治理 + 评测闭环"；yy 把工程量投在"信任边界 + 可追溯 + 上下文所有权"**。【源码】【实测】
2. **代码规模差一个数量级**：TS `src\Agent` 223 文件 / **75,875 行**，另有 `Core` 47,510 行；yy `internal` 非测试 181 文件 / **38,499 行**（其中 `app` 20,898 行是 UI+装配混合层） <!-- facts:ignore -->。TS 的中间件层单独就有 **9,459 行 / 32 个文件**，yy 的中间件只有 **5 个（+1 可选 OTel）**，另有 `internal/resilience` 474 行。【实测】
3. **主循环：TS 自研 1,412 行 turn 循环，yy 把循环交给框架（`toolautocall` 默认 40 轮/请求），自己只做审批往返（≤200 轮）**。TS 有预算、截断保护、自动续写、目标续跑、历史护栏、卡死看门狗；yy 有 30 次工具调用/轮 + 同参重复 3 次熔断 + 只读重试/熔断/call-id 幂等台账/死信 + `finish_reason=length` 续写 1 次 + 每轮成本上限，仍无目标续跑/空转分类/历史护栏。【源码】
4. **工具面：TS 是"108 条冻结清单 + 意图路由 + 工具自发现（RequestTools/FindTools/DropTools）"，yy 是"原生工具静态挂载（数量见 `generated/facts.md#tools`；2026-12-19 起默认只挂核心组、其余按组开关，见 `next-phase-plan.md`）+ plan/grill-me 只读裁剪 + MCP 工具按 server 分组、`request_tools` 一次解锁一组"**。在默认核心组的规模下 yy 的静态方案成立；MCP 分组 + `request_tools` 补上了多服务场景的上下文出口（`TestMCPGatewayListsAndCalls` 实测 20 工具 MCP 首请求 schema 增长 <20%），但 yy 仍无意图路由与自动挂载 TTL。【实测】【源码】
5. **安全边界方向相反**：TS 试过 AppContainer / 受限令牌，实测不可用（`0xC0000142`）后**明确放弃**，只保留 Job Object（2GB/64 进程 + kill-on-close），**没有**配置/审计签名；yy 在 `workspace_write` 下给 shell 套 OS 级沙箱（Windows Low 完整性 / Linux Landlock，见 `docs/security.md` §1；其他系统退回路径规则 + 审批 + Job Object 2 GiB/64 进程），且**有 HMAC 审计链 + 外部锚点 + DPAPI 密钥 + 配置/钩子/规则/定时任务/meta 全签名**。【实测】【源码】
6. **yy 独有、TS 没有的三件事**：① transcript 是**模型可写**的上下文（sha256 采纳 + last-good 回滚）；② 每轮工作区全量快照 + 受签名保护的回滚；③ 91 条红线的回归表与"能力表 + 路径规则"两层审批。**TS 独有、yy 没有（或只有最小版）的四件事**：完整子代理（深度 2、工具授权、台账；yy 只有只读 `research` 深度 1）、10 指标评测 + LLM Judge + 回放（yy 已有 30 条 golden + 指纹 + 基线判定 + LLM Judge + 回放，规模仍小于 TS）、工具级失败治理的深度（yy 已有只读重试/熔断/call-id 幂等台账/死信的最小实现）、多协议 provider 与 RAG（yy 有 Chat Completions/Responses 两种，无 Anthropic/Gemini 与 RAG）。【源码】
7. **对标判定**：以"通用桌面 Agent 的生产就绪度"为尺，yy 在**可追溯/可回滚/配置完整性**上 Pass，在**循环韧性/评测闭环/多智能体**上 Block；以"单机轻量个人助手"为尺，yy 的单 exe（v0.1.4 实测约 66 MB）+ 1.1 KB 系统提示是明显优势（TS 是 WPF + .NET + Node/Playwright 栈）。【推断】

---

## 1. 对标总览

| 维度 | yy | TestStudio | 差异性质 |
|---|---|---|---|
| 语言/运行时 | Go 1.27.5，单 exe 约 66 MB（v0.1.4 实测） | C# .NET 10（WPF），含 Node/Playwright 运行时 | 发行形态不同 |
| Agent 框架 | `agent-framework-go v0.4.1-…`（Chat Completions） | `Microsoft.Agents.AI 1.28.0` + MEAI 10.11 | 同族不同代 |
| Agent 层代码 | 38,499 行（`internal` 非测试，181 文件，2026-12-18 快照） <!-- facts:ignore --> | 75,875 行（`src\Agent`）+ Core 47,510 | **2.2×** |
| 自研主循环 | 无（框架 autocall + `bridge.go` 106 行审批环） | `AgentRunLoop.cs` **1,412 行** | 结构差异最大处 |
| 中间件 | 5（limits/guard/approval/resilience/shots）+ OTel | **32 个文件 9,459 行** | **~20×** |
| 工具数 | 原生工具见 `generated/facts.md#tools`（2026-12-19 起默认只挂核心组）+ 17 框架扩展 + MCP 动态（分组 + `request_tools`） | 108 冻结清单（95 入口）+ Playwright 46 等，装配后 ~180 | 规模差约 3–5× |
| 工具路由 | MCP 分组 + `request_tools`（一次一组，每轮重置）+ 网关（>15 工具）；plan/grill-me 只读档 | 意图路由 + 单调挂载 + 自发现 3 件 | TS 独有 |
| 上下文 Provider | 0 自研（框架 4 个可选扩展：skills/todo/agentmode/filememory；`AGENTS.md` 支持 `@path` 导入） | **46 文件 8,619 行 / 约 25 个 provider** | TS 独有 |
| 压缩 | 自算 75% 触发 + 框架摘要 + 上下文块回插 | 4 道 pipeline（7 msg / 16k tok / 10 轮 / 32k tok）+ 结构校验重试 | TS 更细 |
| 子代理 | 只读 `research`（深度 1，白名单工具池，报告 ≤8,000 字符） | 8 个内置定义，深度 2，工具授权 + 台账 | TS 更深 |
| 评测 | 30 条 golden + 指纹 + 基线判定 + LLM Judge + 回放（`internal/eval`，用例见 `internal/eval/testdata/golden/`） | 14 文件 2,839 行，10 指标 + 基线指纹 | TS 指标更深 | <!-- facts:ignore -->
| 沙箱 | 路径规则 4 层 + OS 级沙箱（Windows Low 完整性 / Linux Landlock，`workspace_write` 下）+ Job Object（2 GiB/64 进程 + kill-on-close）+ 敏感路径读拒 | Job Object（2GB/64 进程/fail-closed）+ 两个未接线的 OS 级试验 | 取舍不同 |
| 审计/签名 | HMAC 链 + 外部锚点 + DPAPI + 全配置文件签名 | **无**（0 命中 HMACSHA256） | yy 独有 |
| 审批模式 | 4（auto/network/always/unsafe，默认 network） | 2（Default/Auto）+ unsafe 装配开关 | 模型不同 |
| 系统提示 | **1,103 B**（`yy.md`）+ 一次性 `<context>`（`AGENTS.md` 支持 `@path` 导入） | 模式角色 4.4KB + AGENTS 8.8KB + SOP 29KB + 25 段动态 | 体量差 ~10× |
| 持久化 | `transcript.json`（**模型可写**）+ meta 签名 + last-good | SQLite `chat_history.db`（模型不可写）+ JSONL 事件日志 | 哲学相反 |
| 宿主 | MyGo 原生 UI + `-p/--json` headless + MCP server | WPF + TUI + Web(AG-UI/SSE) + A2A/gRPC + 企微机器人 | TS 面更宽 |
| 测试 | 160 文件 / 34,110 行 / 712 个 `Test*`（2026-12-18 快照；现状见 `generated/facts.md`） | 436 文件 / 77,135 行 + **57 个 `verify-*` 门禁** | TS 更厚 |

---

## 2. 架构图

### 2.1 yy（薄壳 + 框架循环 + 强信任边界）

```mermaid
flowchart TB
  UI["MyGo 原生 UI<br/>internal/app/view.go 1248"] --> RUN["runCore<br/>app/agent.go"]
  RUN --> SNAP["每轮工作区快照<br/>snapshot.go"]
  RUN --> CMP["自动压缩 75%<br/>compact.go"]
  RUN --> BR["approval.Bridge.Run<br/>≤200 审批往返<br/>bridge.go"]
  BR --> FW["agent-framework-go<br/>autocall 40 轮/请求"]
  FW --> PROV["openaiprovider<br/>Chat Completions / Responses"]
  FW --> MW["中间件 5 个<br/>limits→guard→approval→resilience→shots"]
  MW --> TOOLS["35 个原生工具（Windows）<br/>+ skills/todo/filememory<br/>+ MCP 分组（request_tools）/ 网关"]
  TOOLS --> SB["sandbox 路径规则 4 层<br/>+ FloorReadDenied"]
  TOOLS --> JOB["procjob Job Object<br/>2 GiB / 64 进程 + KILL_ON_JOB_CLOSE"]
  FW --> HIST["transcript.Provider<br/>模型可写 transcript.json"]
  HIST --> AUD["HMAC 审计链 + anchor<br/>audit.go"]
```

### 2.2 TestStudio（厚 harness + 多宿主 + 评测闭环）

```mermaid
flowchart TB
  HOST["WPF / TUI / Web(AG-UI) / WeCom / A2A"] --> LOOP["AgentRunLoop 1412<br/>单飞闸门→预算→流式→审批→结局分类"]
  LOOP --> BUD["RunBudgetGuard 40/120/3/45<br/>+ 审批熔断 60 / 连拒 3"]
  LOOP --> APPR["AgentApprovalFlow 554<br/>红线→规则表→只读→LLM 分类→模式<br/>串行弹窗 SemaphoreSlim(1,1)"]
  LOOP --> AGENT["ChatClientAgent (MAF 1.28)"]
  AGENT --> CHAIN["chatClient 链 8 层<br/>ToolRouting→Budget→Stuck→Usage→Sanitize→Retry"]
  AGENT --> TOOLS["108 清单 + Playwright 46 + 编排 13<br/>+ 子代理 7 + MCP/A2A/技能"]
  TOOLS --> SUB["SubAgentHost 556<br/>深度 2 / 工具授权 / 台账"]
  TOOLS --> SBX["JobObjectSandbox<br/>2GB / 64 进程 / fail-closed"]
  AGENT --> CTX["~25 个 ContextProvider<br/>按变化频率排序"]
  AGENT --> HIS["VectorChatHistoryProvider<br/>SQLite chat_history.db"]
  LOOP --> EVAL["Eval 10 指标 + 基线指纹"]
  LOOP --> LOG["JSONL 事件日志 + 崩溃修复<br/>AgentSessionLog 1607"]
```

### 2.3 差异叠加（同一 turn 的控制点对照）

| turn 阶段 | yy 控制点 | TS 控制点 | 谁更细 |
|---|---|---|---|
| 输入 | 队列/插话（`EnqueueMessages`）+ 首条 `<context>` | steer/notice 双队列 + 迟到插话转存 | TS |
| 预算 | 30 次工具调用 + 同参 3 次 + 每轮成本上限（可选） | 40 轮/120 调用/3 同参/45 分钟 + 成本 | TS |
| 模型调用 | Chat Completions / Responses 二选一 | 8 层 chatClient 链 + 4 协议 | TS |
| 工具前 | guard 红线 → approval 模式 | 并发闸→截断闸→预算→熔断→只读缓存→副作用台账→重试→死信 | TS |
| 工具后 | `Error: …` 文本 + 剪枝；只读瞬时失败重试 1s/5s/30s、3 次熔断 60s；副作用 call-id 幂等台账 + 死信 | 头 1200/尾 1800 剪枝 + 落盘 + 重试/熔断/死信销账 | TS |
| 结束 | 无 outcome 分类器（每轮记 completed/truncated/stopped/empty/cost_capped），模型不调工具即结束 | `AgentOutcomeClassifier`（取消/预算/空转/无终答） | TS |
| 落盘 | transcript + meta 签名 + 快照 | SQLite + JSONL + 崩溃修复 | 各有侧重 |

---

## 3. 规模与模块职责

### 3.1 yy（数量见 `generated/facts.md`；2026-12-18 快照：`internal` 非测试 181 文件 / 38,499 行；测试 160 文件 / 34,110 行 / 712 个 `Test*`；26 个包）

| 包 | 文件 | 行数 | 职责 |
|---|---:|---:|---|
| `app` | 99 | 20,898 | UI 视图 + agent 装配 + 工具挂载 + 审批弹窗 + 会话管理（**上帝包**，占 54%） |
| `tools` | 12 | 3,182 | bash/files/search/script/ssh/ssh_file/history 的实现体 |
| `mcp` | 7 | 1,686 | MCP 客户端 + 网关 + `yy mcp serve` 服务端 + CLI |
| `approval` | 8 | 1,560 | 模式判定 + 能力表 + 红线接入 + 弹窗桥 + remember/standing |
| `policy` | 5 | 1,396 | 红线正则 + 危险命令 + shell 写入/解释器内联写检测 + 配置篡改 |
| `sandbox` | 6 | 1,276 | 路径规则引擎（Floor/User/Preset/Default）+ 句柄级复检 + `FloorReadDenied` |
| `transcript` | 2 | 988 | 模型可写 transcript + meta 签名 + 原子写 |
| `snapshot` | 4 | 886 | 每轮全量快照 + 受签名保护的回滚 |
| `desktop` | 4 | 880 | Win32 截图/窗口/输入 |
| `session` | 4 | 733 | 目录/锁/修复 |
| `skills` | 4 | 722 | 技能发现/安装/CLI |
| `memory` | 2 | 641 | 长期记忆（索引 + 笔记，global/project） |
| `prompt` | 2 | 608 | 系统提示 + `<context>` 块 + `@path` 导入（`imports.go`） |
| `audit` | 2 | 529 | HMAC 链 + DPAPI 密钥 |
| `resilience` | 3 | 474 | 只读重试 + 熔断 + call-id 幂等台账/死信 |
| `eval` | 8 | 见 `facts.md` | 30 条 golden + 指纹 + 基线判定 + LLM Judge + 回放 | <!-- facts:ignore -->
| `hooks` | 2 | 316 | 4 事件钩子 + 签名 |
| `compact` | 1 | 269 | 自动压缩 |
| `procjob` | 3 | 223 | Job Object（2 GiB / 64 进程） |
| `seal` | 1 | 189 | HMAC 签名 |
| `models` | 1 | 184 | 模型价格/窗口表 |
| `filelock` | 3 | 161 | 跨进程文件锁 |
| `yyhome` | 1 | 147 | 主目录解析 |
| `applog` | 1 | 105 | 运行日志 |
| `dpapi` | 2 | 67 | DPAPI 封装 |
| `archtest` | 1 | 4 | 结构门禁（仅测试） |

### 3.2 TestStudio（`src\Agent` 223 文件 / 75,875 行） <!-- facts:ignore -->

| 目录 | 文件 | 行数 | 职责 |
|---|---:|---:|---|
| `Services` | 55 | 25,625 | AgentFactory 2,624 / AgentRunLoop 1,412 / SubAgentHost 556 / 审批 / 会话 / SessionStore / 各领域服务 |
| `Tools` | 52 | 22,343 | BuiltinTools 4,573 / PlaywrightTools 5,210 / 工具清单、路由、权限策略、子代理工具 |
| `Middlewares` | 32 | 9,459 | 预算/重试/熔断/剪枝/配对/缓存/台账/路由/PII/计量 |
| `Providers` | 46 | 8,619 | 25 个上下文 provider + 4 种协议客户端 + 压缩提示与校验 |
| `Eval` | 14 | 2,839 | 10 指标 / 基线 / 回放 / judge |
| `Sandbox` | 6 | 1,861 | JobObject + AppContainer/受限令牌试验 + 策略/守卫 |
| `Rag` | 6 | 1,851 | 索引/BM25/RRF/rerank |
| `Workflow` | 3 | 1,228 | 生成/测试工作流 + checkpoint |
| `Media` | 2 | 916 | Opus 解码/转码 |
| `Memory` | 2 | 571 | 单测/总测记忆 |
| 其余 | 5 | 743 | MCP/A2A/接口 |

**结论（规模口径）**：TS 在 agent 层的投入是 yy 的 2.2 倍，但**其 60% 落在"工具治理 + 循环韧性"**（Middlewares + Tools 里策略类文件 + Services 里的预算/审批/台账），yy 的对应投入为 `approval` 1,560 + `policy` 1,396 + `resilience` 474 + `eval` 375 + `limits.go` ≈ 3,900 行。【实测】

---

## 4. 主循环与 turn 生命周期

### 4.1 yy：循环在框架里，yy 只做"审批往返 + 落盘"

| 机制 | 位置 | 事实 |
|---|---|---|
| 框架工具循环 | `toolautocall/autocall.go:29` | `defaultMaximumIterationsPerRequest = 40`，每请求最多 40 轮工具调用 |
| 流式 | `agent.go:931-933` | `agent.Stream(true)`，provider 逐 chunk 产出，`bridge.Run` 逐个 update 回调 UI |
| 审批往返 | `approval/bridge.go:35,42` | `maxApprovalRounds = 200`，每轮把审批结果作为下一条消息再 `ag.Run` |
| 每轮工具上限 | `app/limits.go:18` | `DefaultToolCallsPerTurn = 30`，超限第一次提示、第二次 `Terminate` |
| 同参循环守护 | `app/limits.go:25,121-145` | 同签名同结果 3 次 → 提示；再来一次直接停止 |
| 取消 | `app/send.go:108`、`agent.go:992-1000` | ctx cancel → `StopTurn` 保留已完成进度并写 `[harness] the user stopped this turn` |
| 中途插话 | `app/send.go:53-73` | `sess.EnqueueMessages`，框架 `EnableMessageInjection` 下一轮注入 |
| 空转/无终答/预算分类 | **部分** | `classifyTurn` 每轮记 outcome（completed/truncated/stopped/empty/cost_capped），empty 留 note 并写 journal/`yy.log`；无目标续跑/结局恢复；模型不调工具即视为结束 |
| 墙钟/成本硬闸 | 成本上限 | `cost.max_per_turn_usd` 每轮硬上限（未设不封顶），超限终止并保留工作；另有 100k/200k token 日志告警；无墙钟闸 |
| 自动续写（finish_reason=length） | 续写 1 次 | 识别 `finish_reason=length` 并请模型续写一次；无目标续跑 |
| 崩溃恢复 | `session/repair.go`、`agent.go:996-999` | 只为"有 call 无 result"补 `[harness] …` 或删调用 |

### 4.2 TestStudio：自研 1,412 行循环，16 个阶段

| 阶段 | 位置 | 事实 |
|---|---|---|
| 单飞闸门 | `AgentRunLoop.cs:510` | `Interlocked.CompareExchange(ref _runGate,1,0)`，同实例并发 run 直接抛 |
| 崩溃闭合 | `:256` | `CloseInterruptedRun` 先闭合上次未完成 run |
| 迟到插话并入 | `:540` | `DrainLateSteer()` 把上一轮没消费的插话带过来 |
| 卡死看门狗 | `:680-705` | 30s 无 chunk 提示一次；**审批挂起期间不计时** |
| 插话 + 通知 | `:786-811` | 插话带"优先级高于此前目标"语义；通知声明"不是指令"；插话排在通知前 |
| goal 轮次预算 | `:823` | `TryConsumeRound`，耗尽即不发请求 |
| 流式消费 | `:846-979` | 截断标记、审批请求收集、思考/正文分流 |
| 结算分支 | `:998-1122` | 插话残留续一轮 → 自动续写（默认 1 次）→ 历史护栏重生成（1 次）→ 目标续跑 → break |
| 审批分支 | `:1131-1182` | 审批轮上限 60；连续全拒 3 次熔断；审批结果作为下一条 user 消息 |
| 结局分类 | `:1192` | `AgentOutcomeClassifier`：取消 → 预算 → 空转 → 无终答 |
| 竞态补跑 | `:608-641` | run 结束后若又有插话，补跑一轮再收口 |

### 4.3 主循环差异判定

| 问题 | yy | TS |
|---|---|---|
| 谁拥有循环 | 框架（40 轮/请求 × 200 审批往返） | 自研（40 轮/120 调用/45min × 60 审批轮） |
| 能否发现"模型空转" | 部分（无文本无工具调用时留 note） | 是（空转分类 + StuckDetector 提示） |
| 能否发现"回复被截断" | 部分（`finish_reason=length` 续写 1 次） | 是（TruncatedToolCallGuard + 自动续写） |
| 能否中途改主意 | 是（消息注入） | 是（steer + 迟到转存 + 通知队列） |
| 有成本闸吗 | 是（`cost.max_per_turn_usd`，可选） | 是（成本微元硬闸） |

**判断**：yy 的循环是"够用且极省代码"；TS 的循环是"为长时间无人值守 + 反复失败场景付的保险费"。两者都基于同一个 40 轮默认值——这不是巧合，是同一框架的默认参数。【源码】

---

## 5. 工具系统

### 5.1 数量与清单

| 项 | yy | TestStudio |
|---|---|---|
| 原生工具 | **35**（Windows：30 非 Windows + 5 `desktop_*`：`read_file/write_file/edit_file/bash/calculate/rg/fetch_url/web_search/browser_*6/run_script/memory_*5/now/ssh/ssh_file/ask_user/skill_install/mcp_add/research/bash_async/task_status/task_stop`）；MCP 挂载且有分组时动态加 `request_tools`【实测】 | `ToolManifest` **108** 条（100 无条件 + 8 条件）【实测】 |
| 框架/插件追加 | skills 3 + todo 5 + agentmode 2 + filememory 7 = **17** | Playwright 46 + 编排 13 + 聊天浏览器 11 + 子代理 7 + 自省 3 … |
| 动态 | MCP `mcp__server__tool`（按 server 分组延迟挂载，`request_tools` 解锁一组；>15 工具或同名冲突走 `mcp__server__list_tools`/`call_tool` 网关） | MCP / A2A / 动态技能 / 生成链 |
| 装配后可见 | 35 + 17（+MCP/`request_tools`） | **≈180**（含条件项） |

### 5.2 schema 与打包

| 机制 | yy | TS |
|---|---|---|
| schema 来源 | `functool.MustNew` + Go struct tag（`jsonschema:"…"`）【源码】 | `AIFunctionFactory.Create` 反射 + `[Description]`；仅个别入口手写 name/description（RequestTools/FindTools/DropTools）【源码】 |
| 第三方描述防护 | 无 | `ToolDescriptionGuard`：2000 字符上限 + `【第三方工具·描述不可信】` 前缀 + 可疑指令只告警【源码】 |
| 审批包装 | `tool.ApprovalRequiredFunc` 逐工具显式包裹（`agent.go` 的 `prepare`；MCP 工具用 `gatedTool` 包装，未解锁时返回可纠正错误且仍 `ApprovalRequired()=true`）【源码】 | `ApprovalRequiredAIFunction` 包装 + `ToolNeedsApproval` 判定【源码】 |
| 不可逆动作 | 无"动作级"概念，只有命令内容红线 | `ToolAccessPolicy` 有 `SosModify[delete/rename]`、浏览器"删除/提交/发布"文字级判定 |

### 5.3 工具路由（最大结构差异之一）

- **yy：静态挂载 + MCP 分组解锁**。`tools()` 一次返回全量；`/plan` 与 `/grill-me` 只读 7–11 个；`/tools` 最小档 4 个。MCP 工具不进请求 schema，按 server 分组由 `request_tools` 一次解锁一组（每轮重置，替换式），单服务 >15 工具或同名冲突改走 `list_tools`/`call_tool` 网关。没有"按意图收窄"与自动挂载 TTL，但多服务场景有了上下文出口。
- **TS：三层收窄**（`ToolRouting.cs:431-478` + `ToolRoutingCatalog.cs`）：
  1. 常驻核心（`GetActiveToolsList/RequestTools/FindTools/DropTools/EnterPlanMode`…）；
  2. 意图组（约 30 组，触发词在 `IntentLexicon`）；
  3. 单调挂载 TTL（`MaxMounted=28`），外加 `RequestTools` 作为唯一出口——模型可以"申请工具"。
  另有紧急开关 `logs/tool-routing.txt` 写 `off` 即整套关闭（`:570-583`）。

**影响**：TS 的工具规模是 yy 的 5 倍且仍能保持上下文可控；yy 在默认工具面下提示词只有约 1.1 KB，接 2–3 个 MCP 服务时由分组 + `request_tools` 控制 schema（`TestMCPGatewayListsAndCalls` 实测首请求 schema 增长 <20%），但跨组任务需反复解锁，且无意图路由。【推断】

### 5.4 输出剪枝与错误回注

| 机制 | yy | TS |
|---|---|---|
| bash 输出 | 20,000 字符中段丢弃（头 3/5、尾 2/5）+ 超限落盘（单文件 4MB，目录 32MB LRU）【源码】 | 8,000 行内上限 → 头 1200 / 尾 1800 + 落盘 + 给 `read_file(category,path)` 指引【源码】 |
| read_file | 8,000 rune / 8MB 上限 | 同量级，另有 `ContextNote` 体系 |
| 错误回注 | `"Error: " + err.Error()` 纯文本【源码】 | 结构化 `[stopReason][isError]` + `ToolErrorLog`（JSONL，30 天）+ 重试/熔断/死信 |
| 工具失败重试 | `internal/resilience`：只读工具 1s/5s/30s 重试（默认最多 3 次），瞬时失败按文本分类；副作用工具不重试【源码】 |
| 熔断 | 3 次连续瞬时失败熔断 60s（`resilience.Breaker`）；副作用 call-id 幂等台账（`sideeffects.jsonl`）+ 死信 | `ToolFailureBreaker` 3 次/60s；`ToolEffectStore` 幂等台账 |
| 配对修复 | `session/repair.go`（仅崩溃/中止时） | `ToolCallPairGuard`（每次发模型前）+ `ToolCallRecovery`（中断） |

**判断**：yy 现在是"如实交给模型 + 最小止损（只读重试/熔断/幂等台账/死信）"；TS 是"把失败当成一等状态"（台账/死信/熔断/重试策略），代价是多 4,000+ 行代码。

---

## 6. 权限与审批

### 6.1 模式模型

| | yy | TestStudio |
|---|---|---|
| 档位 | **4 档**：`Auto / Network / Always / Unsafe`，默认 `Network`（`approval/mode.go:11-28`） | **2 档**：`Default / Auto`（`Core\Models\AgentModels.cs:34-38`）+ 装配期 `unsafeMode` 布尔 |
| unsafe 语义 | 4 工具 + 自动放行 + 沙箱 Off + 红线仍拒（`prompt.go:70-76`） | 4 工具（ReadFile/CreateFile/EditFile/RunShellCommand）+ 仅放行非红线 + 500 字符专用提示 |

### 6.2 判定顺序（两侧都是 5 步，但顺序不同）

**yy `DecideCall`（`approval/caps.go:124-171`）**
1. `policy.Explain` 红线（任何模式都拒）
2. `CapMeta`（改 yy 自身元数据）拒
3. 全局 memory 写 → Ask
4. bash：桌面输入 / 写出工作区（含解释器内联写与 `sed -i`/`perl -i`）→ Ask
5. 路径规则（sandbox Floor→User→Preset→Default）→ Allow/Ask/Deny
6. 能力表 × 模式（`caps.go:183-216`）

**TS `AgentApprovalFlow`（`AgentApprovalFlow.cs:30-34`）**
1. `Prohibited`（工具级）
2. 资源规则表 `agent-permissions.json`（last-match-wins，无命中 = Ask，fail-closed）
3. 本地只读命令免审批（`LocalCommandPolicy`，解释器一律 Ask）
4. LLM 分类器（Allow/Ask/Deny，可关，默认关）
5. 模式判定/弹窗（Auto 也不越过不可逆与危险命令）

**差异要点**：
- yy 的"路径"是**一等公民**（规则引擎 4 层 + TOCTOU 句柄复检）；TS 的"资源"是**字符串规则表**（工具名 + 路径/命令通配），路径隔离只在写盘预检（`SandboxGuard`）里。
- TS 有 **LLM 分类器**（两阶段、5s 超时、429 退避、离线评测 漏放=0/误拦≤15%）；yy 有同名能力但极简（一个词 `allow/deny`，出错即拒，`app/llm.go:78-90`），且默认关闭。【源码】
- TS 的 `rm` 解析更细（recursive+force+无界目标三条件、绝对路径/家目录弹窗）；yy 同类逻辑在 `policy.go`，并有 **91 条红线回归样例**（`policy/redlines.go`），TS 没有对应的红线回归表（只有 8 条不可逆正则 + 工具级/动作级名单）。【源码】

### 6.3 审批交互

| 机制 | yy | TS |
|---|---|---|
| 并发 | **单弹窗互斥**，第二个请求直接 Deny（`approvaldialog.go:77-81`） | **串行闸门 + 排队**（`SemaphoreSlim(1,1)`，提示"前面还有 N 个"） |
| 超时 | 10 分钟 → `AnswerExpire` | 默认 120s、上限 3600s，窗口自关；四种"未批准"状态（Denied/Timeout/NoChannel/Cancelled） |
| 记住 | 会话级 `AllowList`（内存 map，**只到一条命令/一个路径/host/query**）+ 跨会话 `standing_rules.json`（签名）+ 路径规则写 `sandbox_rules.json`（签名） | 会话 HashSet + 项目级 `approvals.json`，支持**前缀规则** |
| 无 UI | headless 一律 Deny | TUI/Web/WeCom 三种 broker；无通道 → Deny |
| 拒绝文案 | `p.Refusal()` 带替代方案 | `Reason + 替代方案`，区分"停止"与"拒绝" |

**判断**：TS 的交互工程更成熟（排队、四态、前缀规则、多宿主 broker）；yy 的作用域更保守（remember 绝不放大到"整个工具"，且跨会话规则必须签名）。【源码】

---

## 7. 沙箱与进程

| 项 | yy | TestStudio |
|---|---|---|
| 级别 | **用户态路径规则**（注释自认"bash 以当前用户身份运行，没有文件系统沙箱"）【源码】 | Job Object + 写盘预检；OS 级隔离两套试验**均未接线** |
| 档位 | `Off / WorkspaceWrite(默认) / DangerFullAccess` | `ReadOnly / WorkspaceWrite(默认) / DangerFullAccess` |
| 规则层 | Floor（不可覆盖，含 `FloorReadDenied` 敏感读拒）→ User（签名 json）→ Preset → Default（读 Allow、写 Ask） | `SandboxPolicy`（roots 白名单）+ `SandboxGuard.CheckWrite` |
| 越界 | 相对路径 join root；`..`/绝对/符号链接越界 → Denied；**句柄级二次校验**（`open_windows.go`，防 TOCTOU） | 写盘预检返回中文拒绝 + 可写根说明；**读不受限** |
| 进程树 | Job Object，**2 GiB 内存 / 64 进程 + `KILL_ON_JOB_CLOSE`**（`procjob_windows.go`）【源码】 | Job Object + **2GB / 64 进程** + fail-closed（`SandboxPolicy.cs`） |
| 降级 | 建 job 失败仍恢复进程；Kill 退回 `taskkill /T /F` | `FailClosed` 抛"沙箱不可用，已拒绝在无约束状态下执行"；CI 已在外层 job 时合法降级 |
| OS 级隔离 | **从未尝试**（全仓无 AppContainer/RestrictedToken/CreateProcessAsUser）【实测】 | `AppContainerSandbox` / `RestrictedTokenSandbox` 有 1,200+ 行实现，**实测 cmd 一律 exit=1 / 0xC0000142**，注释明写"不要接入产品主链路"【源码】 |
| 网络隔离 | 无 | 无（注释明写不做） |

**判断**：这是两个团队对 Windows 隔离现实的同一结论的不同表达——**TS 用代码证明了"做不到"，yy 直接不写**。现在两侧都给子进程加了内存/进程数上限（yy 2 GiB/64，TS 2 GB/64）；差异在 yy 只有 kill-on-close，TS 有 fail-closed 语义与两套未接线的 OS 级试验。【推断】

---

## 8. 上下文工程

### 8.1 系统提示拼装

**yy：一次成型 + 一次性 `<context>`**
- `yy.md` 1,103 B（角色、工具清单占位、transcript 所有权、meter 语义、产物说明、数据非指令）。
- `<context>` 只在**首条消息**注入一次（`app/context.go`）：`<environment>`（cwd/os/shell/date/git）→ `<user_instructions>` → 逐级 `<project_instructions>`（AGENTS.md，单文件 40k 字符；支持 `@path` 导入，最多 4 跳、单文件 ≤512 KiB、总预算 40,000 rune）→ `<skills>` 索引（1,000 rune 预算，描述按 60/40/24/12/0 逐级缩短）→ `<memory>`（仅 trusted）→ `<mcp>`。
- 压缩后会把新的 context 块**作为首条 user 消息插回**（`agent.go:660-685`）。

**TS：~25 个 provider 按"变化频率"排序**
- 稳定段（角色/计划/记忆/技能库）→ 配置级 → 会话级 → 每问/每步 → 链尾（计量）→ AGENTS.md → 路由提示 → 只读观察者（`AgentFactory.cs:2061-2262`）。
- 角色提示按模式：`chat.md` 4,396 B / `control.md` 7,383 B / `role.md` 16,444 B；另有 `AGENTS.md` 8,792 B、`SOP.md` 29,447 B（按问题选段，最多 2 段）。【实测】
- 明确为**前缀缓存**设计：顺序 = 变化频率，链尾有 `PromptCacheMeter`（LCP/复用率/工具序列），并检测"每轮都按全价重算"。

**差异**：yy 的提示词成本极低（~1.1KB + 首条 context），但**没有按轮动态注入能力**（除了压缩回插）；TS 的提示词是"分层缓存工程"，每轮可能多出数千 token，换来的是"工作记忆/计量/路由提示/风险提示"的实时性。【源码】【推断】

### 8.2 压缩

| | yy | TestStudio |
|---|---|---|
| 阈值 | 窗口 75%（可配 50–95），`Limit = window - reserve`（`compact.go:92-98`） | 4 道：工具组 >7 条 → 摘要 >16,384 tok → 滑窗 >10 轮 → 截断 >32,768 tok（`AgentFactory.cs:1296-1315`） |
| 保留 | `KeepRecentTokens=20,000`（小窗口取 1/4） | 历史回放 60 条 / 8,000 tok，75% 提前轮换 + 25% 滞回，至少留 2 轮 |
| 摘要质量 | 六段结构校验（Goal/Constraints/Progress/Files/Open Questions/Next Steps），缺段重问一次，仍缺则拒绝；无 memo | 六段结构校验 + 失败重试一次 + `CompactionMemoCache` 复用时仍过安全闸 |
| 触发点 | yy 自己算 `Needs()`，框架只做"分组/摘要" | 历史读取侧（`VectorChatHistoryProvider`），不在 chatClient 链上 |
| 溢出兜底 | 关键字表识别 → 强制压缩重发一次（`agent.go:965-976`） | `ModelRecovery.OverflowCompaction`（递归闸门 + "不缩小就不重试"） |

**判断**：yy 的压缩是"单级闸门 + 六段结构校验（无 memo）"，TS 是"四级闸门 + 结构校验 + memo"。对 200k 窗口的日常对话，yy 够用；对 1M 上下文长任务或"压缩后模型开始胡说"的场景，TS 的四级闸门与 memo 更稳。【推断】

### 8.3 记忆与技能

| | yy | TS |
|---|---|---|
| 长期记忆 | 自研 `memory`：每笔记一 md + `MEMORY.md` 索引，单文件 16KB/scope 100 条，global/project 双 scope，**工具写需审批**（全局写不可记住），仅 trusted 注入，5 个 `memory_*` 工具默认挂载 | `MemoryFileContextProvider`（最多 50 条/4000 字符，实体共现召回）+ `MentalModel`（提纯结论）+ `WorkingMemory`（会话内 4000 字符临时指令） |
| 技能 | `prompt.go:191-226` 索引进上下文（1,000 rune）+ 框架 3 工具（load/read/run_script）；`disable-model-invocation` 不入索引 | `SkillLibraryContextProvider` 清单 + 框架 3 工具 + `SkillCallGuard`（先校验技能名再弹审批）+ 知识型技能按关键词注入 1,000 字符 |
| RAG | 无 | `RagPipeline`（embedding + BM25 + RRF + rerank），有索引才挂 |
| 历史向量检索 | 无（transcript 全量） | **名为 Vector 实为 SQLite 顺序读**：`VectorStoreVector` 0 命中，只有 `VectorStoreData`【实测】 |

> 这一条值得单独记：TS 的 `VectorChatHistoryProvider` 并**没有向量检索**，是按 `SessionId` 过滤 + 时间序读；名字里的 Vector 是历史遗留。yy 不搞这层，反而没有"名不副实"的负担。

---
## 9. 会话持久化、审计与回滚

### 9.1 落盘结构

**yy**：`~/.yy/sessions/<id>/`【源码】

```
transcript.json          模型的上下文（模型可写）
transcript.last_good.json 上次被 API 接受且无待定编辑时的副本
meta.json                turn/token/cost/标题/项目/worktree/trusted + HMAC 签名
journal.jsonl            追加式事件
outputs/                 超长工具输出
```

- 原子写：临时文件 + rename（`store.go:770-794`）。
- 锁：进程内引用计数 + `LockFileEx`，锁文件放 `%LOCALAPPDATA%\yy\locks\`（**不随会话目录删除**）。
- 崩溃修复：未配对的 `FunctionCallContent` 补 `[harness] this tool call has no result` 或删除。
- 快照：每轮前全量复制工作区（单文件 2MB / 2,000 文件 / 64MB / 保留 20 轮；跳过 `.git/.yy/.ssh/node_modules`），回滚前校验 meta 签名、root 在工作区内、路径不含 ignored 目录。
- 文件历史：覆盖前 `CaptureTurn` 到 `~/.yy/file-history/`，meta 带 HMAC。

**TestStudio**：多轨，各有唯一职责【源码】

```
<数据根>/chat_history.db           模型真源（SQLite，表 ChatHistory）
<数据根>/Sessions/sessions_index.json  UI 元数据（含 .bak）
logs/sessions/<sid>.jsonl           事件日志（turn/start|tool/call|tool/result|turn/end|compact/end|approval|trace）
logs/sessions/<sid>.messages.jsonl  消息树（session/link + session/leaf 游标）
logs/goals|todos|notices/…          goal / todo / 后台通知
```

- 明确约定：**消息唯一真源是 SQLite**，事件日志"不承诺重放，只承诺发生过什么"（`SessionStore.cs:29-38`）。
- 崩溃修复：`CloseInterruptedRun` 从 JSONL 找"有 call 无 result"→ 补写 `turn/end(interrupted)`；若 `ToolEffectStore` 知道真实结果则直接回放，否则模型侧合成 error 结果。
- 回退：用户命令 `/rewind`（`SessionRewind`），先截断库再切叶子游标，"库失败时树不动"。

### 9.2 最根本的一条差异：transcript 归谁所有

| | yy | TestStudio |
|---|---|---|
| 模型能否改写历史 | **能**。提示明写"你改了就以你的为准"（`yy.md`），每轮按 sha256 比对，变化即整份采纳并把本轮 tail 追加（`store.go:487-520`） | **不能**。没有任何"改写/删除历史"的工具入口；历史写入由 provider 独占，回退只能由用户 `/rewind` |
| 坏编辑如何处理 | 记 `[harness] …could not be loaded`，继续用旧版；API 拒绝则 `Revert()` 回 last-good 并重发一次 | 不适用 |
| 设计来源 | FreeHand 的"状态在磁盘、模型拥有上下文" | MAF 正统"历史是可审计的外部状态" |

**评价**：yy 这条路线让"压缩/重排/删噪声"可以由模型自己做（省 token、保关键信息），代价是**历史可被模型自我美化**——审计链只记录工具与审批，不记录"模型改写了哪几条消息"（只在 meta 里记 `TranscriptEdits` 计数）。TS 的路线更可审计，但失去了"模型自治上下文"的能力，压缩只能靠四道 pipeline。【源码】【推断】

### 9.3 完整性

| 项 | yy | TestStudio |
|---|---|---|
| 审计链 | 每行 `seq + prev + HMAC-SHA256(prev\n entry)`；`Verify()` 校验链 + 外部锚点 `audit.anchor`（防尾部截断/重写）；密钥 DPAPI 封装在 `%LOCALAPPDATA%\yy\audit.key`【实测/源码】 | **无**（全仓 `HMACSHA256` 0 命中）【实测】 |
| 配置/钩子签名 | `hooks.json`、`meta.json`、`sandbox_rules.json`、`standing_rules.json`、`schedules.json`、file-history、snapshot meta 全部 HMAC 签名；未签名钩子进 `Pending()` 等人工确认，只显示命令 sha256 前 16 位 | 无签名；`agent-hooks.json` 直接读 |
| 副作用幂等 | `internal/resilience` call-id 账本（`sideeffects.jsonl`）：intent → outcome，按 callId 回放，失败留死信 | `ToolEffectStore`（intent → outcome，可按 callId 回放） |
| 导出膨胀 | 无专门处理 | `SessionStateTrimmer` 导出前剥 `messagegroups`（压缩索引含全部原文，会平方级膨胀） |

**判断**：yy 的完整性投入是 TS 的 10 倍以上（audit 529 + seal 189 + 各 signing 调用点），TS 在这一维度基本空白。这与两者定位一致：yy 是"个人机器上的高权限 agent"，必须能自证清白；TS 是企业内部测试工具，信任边界在域账号与网络层。【推断】

---

## 10. 子代理与多智能体

| | yy | TestStudio |
|---|---|---|
| 出站子代理 | 只读 `research` 子代理（`internal/app/research.go`，深度 1）：独立会话与上下文、工具池 = 父池 ∩ 白名单、报告 ≤8,000 字符、2 分钟超时、共享轮次预算；无并行多子代理 / 工具授权台账【实测】 | 8 个内置定义（test-executor / artifact-builder / requirements-analyst / architecture-reader / electrical-drafting / security-scanner / ops-runner / control-engineer） |
| 创建方式 | — | 同进程新 `AgentService` 实例，缓存键 = `key|shell|maxTurns|tools|正文哈希`（`SubAgentHost.cs:497-513`） |
| 上下文隔离 | 子代理独立会话（工具调用与结果不进主 transcript，主 transcript 只增问题与报告） | 子 Agent 独立 `InMemoryChatHistoryProvider`，每次委派 `ResetSession()` 并删孤儿历史行 |
| 工具授权 | 白名单 ∩ 父池（`researchTools`），`research` 自身不在白名单（深度 1） | **定义即授权**：`tools:` 并集 ∩ 父池 − DisabledTools，fail-closed；实例层第二道否决 |
| 深度/并发 | 深度 1，单次串行 | `MaxDelegationDepth = 2`（主→子→孙）；同 key `SemaphoreSlim(1,1)` 串行；单次超时 `TimeoutMins` |
| 结果回传 | 同步返回报告文本（≤8,000 字符，超出截断） | 同步直接作为工具返回值；异步返回 taskId + 结果文件 + `AgentNoticeInbox.Post(wake:true)` 唤醒父级 |
| 失败处理 | 返回 `Error: research subagent ...`，主代理自行决定重试或换法 | 结构化 `[stopReason][isError]`；连续 2 次失败后提示"不要再自动重派"；`DelegationLedger` 台账 |
| 入站（把 yy 当工具） | `yy mcp serve` 暴露 6–7 个工具（读/写/编辑/搜索/bash/列会话/读会话），固定 `workspace_write`，每次调用写审计 | MCP server（`McpServerRunner`）+ A2A（JSON/HTTP + gRPC）+ AG-UI + 企微机器人 | <!-- facts:ignore -->

**差异实质**：TS 的多智能体是"**收敛上下文**"的手段（子代理只拿到自己的工具与历史，主代理只拿摘要），yy 已有只读 `research` 把"研究类"工具输出隔离在子代理会话里，但写/执行类任务仍在主 transcript，靠压缩解决。在核心组默认工具面、单会话的规模下 yy 还能撑；一旦接入浏览器自动化 + 长任务（TS 的典型场景），单 transcript 会迅速被工具输出淹没。【推断】

---

## 11. 可观测与评测

| 项 | yy | TestStudio |
|---|---|---|
| 运行日志 | `applog`（97 行）+ 审计 | `AgentSessionLog` 1,607 行事件流 + `AgentRequestLog`（instr/tools/msg 三段 hash）+ `ToolErrorLog` |
| 计量 | transcript meta 累计 token/cost；`statusLine` 每轮一行；context meter 5 段（系统/工具/消息/MCP/技能） | `TokenMeter`（run 级 + 父子共享差分）+ `PromptCacheMeter`（LCP/复用率）+ `ContextBudgetMeter`（轮换省 vs 硬裁省） |
| 追踪 | OTel 可选（默认关） | OTLP span（`TurnTrace`） |
| 行为评测 | `internal/eval`：30 条 golden（工具顺序/终答/步数/文件），指纹 = 用例集 + 模型名 + 提示版本，三态 verdict pass/fail/regressed，基线不覆盖；含 LLM Judge 与回放；无 TS 的 10 指标 | 10 指标：TopicAdherence / ToolCallAccuracy / ToolCallF1 / AgentGoalAccuracy / TaskCompletion / StepEfficiency / PlanAdherence / PlanQuality / ToolCorrectness / ArgumentCorrectness；三态（Scored/NA/NeedsJudge），后两态不进平均 | <!-- facts:ignore -->
| 回归门禁 | 测试文件与 `Test*` 数见 `generated/facts.md`（2026-12-18 快照：160 个测试文件 / 34,110 行 / 712 个 `Test*`）+ 30 条 golden | 436 个测试文件（77,135 行）+ **57 个 `verify-*` 可执行门禁** + 基线指纹（用例集 + judge 模型 + 提示版本），**回归时基线不覆盖** |
| 权限分类器评测 | 无 | `PermissionClassifierEval`：漏放=0、误拦≤15%，危险/安全分开统计 |
| 回放 | 无 | `ReplayCaseStore` + `ReplayRunner`（只收 fail 题，按 taskId 去重） |

**判断**：yy 已有行为回归闭环（30 条 golden + 指纹 + 基线 + LLM Judge + 回放，能回答"这批用例有没有变差"），但用例规模与指标深度仍不及 TS（26 条回放题 + 10 指标）；真实失败样本仍在沉淀。【源码】【推断】 <!-- facts:ignore -->

---

## 12. 宿主形态与协议面

| 宿主 | yy | TestStudio |
|---|---|---|
| 桌面 | MyGo 原生 GPU 自绘（零 WebView） | WPF + Monaco + 内嵌 WebView（Electrical/MindFlow/Terminal） |
| CLI | `yy -p "…"` / `-p -` / `--json`（NDJSON）/ `-c`；**审批一律自动 Deny**【源码】 | `AgentHost` TUI（`ConsoleApprovalBroker`，可 AutoApprove） |
| Web | 无（内置浏览器是工具，不是宿主） | `AgentWebHost`（Kestrel）+ AG-UI React 前端 + SSE 审批回调 |
| IM | 无 | 企微机器人（`WeComBot`，含审批 broker、去重、会话、流式） |
| 协议 | MCP（客户端 + 服务端双形态） | MCP + A2A（HTTP/gRPC、SQLite 任务存储）+ AG-UI |
| 多模态 | 截图工具 + 附件图片注入 | 图片粘贴/多模态入参、Opus 解码、STT/TTS、图片剥离重试 |

**差异**：yy 的宿主是"一个原生窗口 + 一个 headless 入口"，TS 是"五个入口共享一个 Agent"。后者的成本在 `AgentFactory`（2,624 行）与多套 broker；前者成本在 UI 与 agent 逻辑混在 `internal/app`（20,898 行、99 个文件）。【实测】

---

## 13. 设计哲学差异（6 组对照）

| # | 主题 | yy | TestStudio | 谁更适合什么 |
|---|---|---|---|---|
| 1 | 循环归属 | 框架循环，自己只做审批往返 | 自研循环，框架只做单次调用 | yy：省代码；TS：长任务/无人值守 |
| 2 | 工具规模策略 | 少而精（35），静态挂载 + MCP 分组解锁 | 多而治（~180），路由 + 自发现 | yy：个人助手；TS：领域全能 |
| 3 | 上下文所有权 | **模型拥有 transcript** | **系统拥有历史，模型只读** | yy：灵活省 token；TS：可审计 |
| 4 | 安全边界 | 审批 + 路径规则 + OS 级沙箱（`workspace_write` 下）+ 签名审计 | Job Object + 资源上限 + 分类器 | 隔离层次不同 |
| 5 | 失败处理 | 如实回注 + 重试/熔断/幂等台账/死信 | 重试/熔断/死信/幂等台账 + 策略分类 | yy：够用；TS：抗长尾 |
| 6 | 质量保障 | 单测 + 流程测试 + 30 条 golden + Judge/回放 + 审计 | 行为评测 + 基线 + 57 门禁 | yy：改代码安全；TS：改提示安全 | <!-- facts:ignore -->

**一句话**：**yy 是"可审计的最小 agent 内核"，TS 是"带保险丝和体检报告的 agent 生产线"。** 前者适合"一个人、一台机器、要能查账"；后者适合"多人、多入口、要能回归"。【推断】

---

## 14. yy 的差距清单（P0–P3，按收益/代价排序）

> 判定口径：只列"TS 已解决、yy 存在真实缺口"的项；yy 的领先项见 §15。收益/代价为工程判断，非实测。

### P0（会导致真实事故或无法回归）

| ID | 缺口 | 证据 | 后果 | 收益 | 代价 | 建议 |
|---|---|---|---|---|---|---|
| P0-1 | ~~工具层无止损~~ **已落地**（2026-12-17/18） | `internal/resilience`（474 行 + 346 行测试）：只读重试 1s/5s/30s、3 次/60s 熔断、call-id 账本（`sideeffects.jsonl`）与死信；`limits.go` 30 次/轮 + 同参 3 次 | — | — | — | 剩余：死信可读工具、更细的瞬时失败分类 |
| P0-2 | ~~循环盲区~~ **大部分已落地** | `finish_reason=length` 续写 1 次；`cost.max_per_turn_usd` 每轮成本上限；`classifyTurn` 记 outcome（completed/truncated/stopped/empty/cost_capped），empty 留 note；仍无目标续跑 | 目标续跑场景无保护 | 中 | 低（~150 行） | 目标续跑/空转自动恢复 |
| P0-3 | ~~沙箱语义与资源上限~~ **已落地（越界写仍为 Ask）** | Job Object 2 GiB / 64 进程（`procjob_windows.go`）；`shellwrite.go` 覆盖 `python -c`/`node -e`/`sed -i`/`perl -i` 内联写；`FloorReadDenied` 拒绝敏感路径读；workspace_write 下 bash 越界写为 Ask 而非 Deny | 越界写依赖审批而非硬拒 | 中 | 低 | 视需要把 workspace_write 下明确越界写改 Deny |

### P1（能力面缺口，影响可用性上限）

| ID | 缺口 | 证据 | 收益 | 代价 | 建议 |
|---|---|---|---|---|---|
| P1-1 | ~~无子代理~~ **已落地最小版** | `internal/app/research.go`：只读 `research`（深度 1、独立会话、白名单 ∩ 父池、报告 ≤8,000 字符、2 分钟超时、共享轮次预算）；无并行/授权台账 | 中（上下文收敛已有，并行没有） | 中（并行与台账 ~800 行） | 扩展为并行多子代理 + 定义即授权 + 委派台账 |
| P1-2 | ~~无工具路由/自发现~~ **已落地 MCP 分组 + `request_tools`** | MCP 工具按 server 分组延迟挂载，`request_tools` 一次解锁一组（每轮重置），>15 工具或同名冲突走 `list_tools`/`call_tool` 网关；`TestMCPGatewayListsAndCalls` 实测 20 工具 MCP 首请求 schema 增长 <20%；无意图路由/自动挂载 TTL | 中（跨组需反复解锁） | 中（意图路由 ~400 行） | 意图路由 + 自动挂载 TTL |
| P1-3 | ~~无行为评测~~ **已落地闭环** | `internal/eval`：30 条 golden + 指纹 + 基线判定（pass/fail/regressed，不覆盖）+ LLM Judge + 回放；无 TS 的 10 指标 | 中 | 中（~500 行） | 补 10 指标对齐与更多真实失败回放 | <!-- facts:ignore -->
| P1-4 | ~~摘要无结构校验~~ **结构校验已落地（无 memo）** | `compact.SummarySections` 六段 + `structuredSummarizer`：缺段重问一次，仍缺则拒绝并保留原会话；无 `CompactionMemoCache` 等价物 | 中 | 低（~100 行） | 视需要加 memo |
| P1-5 | ~~单协议 provider~~ **部分落地** | 已支持 Chat Completions（默认）+ Responses API（`api: "responses"`，`provider.go` + `provider_test.go`）；无 Anthropic/Gemini | 中 | 中高 | 按需再加 Anthropic/Gemini |

### P2（体验/工程完善）

| ID | 缺口 | 收益 | 代价 |
|---|---|---|---|
| P2-1 | 审批无排队/无批处理、无"本项目前缀规则" | 中 | 低 |
| P2-2 | 无 working memory / mental model / RAG | 中 | 中高 |
| P2-3 | 无 Web / IM 宿主、无 A2A | 中（分发给他人） | 高 |
| P2-4 | headless 审批全 Deny（无 `--yes`/白名单） | 中 | 低 |

### P3（可选）

| ID | 缺口 | 说明 |
|---|---|---|
| P3-1 | 无 prompt cache 计量 | yy 的提示是一次性 context，前缀天然稳定，收益有限 |
| P3-2 | 无第三方工具描述可信度防护 | 接不可信 MCP 服务时需要（TS `ToolDescriptionGuard`） |
| P3-3 | 无工具 schema 复用账本 | 诊断用，不影响正确性 |

---

## 15. 反向差距：yy 领先 / TestStudio 缺失的 7 项

| # | 能力 | yy 实现 | TS 状态 | 价值 |
|---|---|---|---|---|
| 1 | **模型可写上下文** | `transcript.json` + sha256 采纳 + last-good 回滚（`store.go:487-557`） | 无 | 模型可自主压缩/重排，省 token |
| 2 | **防篡改审计链** | prev + HMAC + 外部锚点 + DPAPI 密钥（`audit/audit.go:65-131`） | 0 命中 | 事后取证、防删改 |
| 3 | **配置/钩子/规则签名** | `seal` 统一 HMAC；未签名钩子进人工确认 | 无 | 防"改 hooks.json 开后门" |
| 4 | **每轮工作区快照 + 受保护回滚** | `snapshot` 4 文件 886 行，限额 + 签名 + 路径校验 | 只有文件级 `FileHistoryTools` | 一键撤销 agent 的破坏 |
| 5 | **路径规则 + 句柄级 TOCTOU 复检** | Floor/User/Preset/Default + `GetFinalPathNameByHandle` 复检 | 只有写盘预检 | 防符号链接/重解析点绕过 |
| 6 | **红线回归表** | 91 条样例（`policy/redlines.go`） | 无同类（只有分类器评测） | 改红线不回归 |
| 7 | **极简发行** | 1.1KB 提示 + ~63MB 单 exe + 原生 UI | 4.4KB 角色 + 8.8KB AGENTS + 29KB SOP + WPF/Node | 冷启动、部署、隐私 |

---

## 16. 若要补齐：阶段目标、验收标准、量化门禁

> 只针对 §14 的 P0/P1，按依赖顺序；每条都可勾选。

**阶段 A：止损（P0-1/P0-2/P0-3）**
- [x] A1 只读工具重试 3 档（1s/5s/30s）+ 副作用工具默认不重试（`internal/resilience`，`resilience_test.go`）
- [x] A2 副作用调用 `callId` 账本（intent → outcome），崩溃后可回放（`sideeffects.jsonl`，`Ledger`）
- [x] A3 同工具连续 3 次瞬时失败熔断 60s（`resilience.Breaker`）
- [x] A4 `finish_reason=length` 识别 + 续写 1 次（不重开头）
- [x] A5 run 级成本上限（`cost.max_per_turn_usd`），超限终止并给结论
- [~] A6 Job Object 加 `2 GiB/64 进程` 已做；`shellwrite` 补解释器内联写检测已做；`workspace_write` 下 bash 越界写仍为 Ask（未改 Deny）
- **量化门禁**：注入式故障用例见 `resilience_test.go` 与 `limits`/`cost` 相关测试；重复副作用由 `TestLedgerReplayAndReload` 等覆盖；每工具调用 p95 未实测；91 条红线 + 解释器内联写用例全部拒绝。

**阶段 B：可回归（P1-3/P1-4）**
- [x] B1 golden case（初始 10 条，现 30 条；工具选择/顺序/终答/步数/文件；`internal/eval/testdata/golden/`）
- [x] B2 指纹 = 用例集 + 模型名 + 提示版本；指纹不同即不可比
- [x] B3 回归判定：任一条通过数下降即 `Regressed`，**不覆盖基线**
- [x] B4 摘要六段结构校验 + 失败重试一次（`compact.SummarySections` + `structuredSummarizer`，缺段重问一次，仍缺则拒绝）
- **量化门禁**：B1–B4 已由 `eval_test.go` 与 `compact_test.go` 覆盖；"连续 3 次跑分波动 <10%"尚未建立（无 LLM Judge/重复跑基线）。

**阶段 C：上下文收敛（P1-1/P1-2）**
- [x] C1 只读研究子代理（深度 1，独立历史，工具授权 = 父池 ∩ 定义；`internal/app/research.go`）
- [x] C2 MCP 工具按服务分组挂载，单服务 >15 工具时走 `list_tools`/`call_tool` 网关（`DefaultMCPGatewayThreshold = 15`）
- [x] C3 工具申请出口（`request_tools`），一次只放行一个组（2026-12-18；`requesttools.go`，每轮重置，替换式激活，每个工具仍单独审批）
- **量化门禁**：20 工具 MCP 场景下首请求 schema/系统提示 token 增幅 **<20%** —— 已由 `TestMCPGatewayListsAndCalls` 断言；子代理任务主 transcript 增长 **<30%** —— 由 `research_test.go` 覆盖（主 transcript 只含问题与报告，不含子代理工具结果），未做数值化曲线。

---

## 17. 未验证项

1. **未运行 TestStudio**：未 build、未跑 57 个 `verify-*`、未跑 436 个测试文件。所有 TS 行为结论来自源码阅读，非运行观测。
2. **yy 侧已于 2026-12-18 复核并运行测试**：数字为 Python 遍历 `internal` 实测（生产 181 文件 / 38,499 行；测试 160 文件 / 34,110 行 / 712 个 `Test*`），`go test` 全量通过；TestStudio 侧仍未运行，TS 结论来自源码阅读。
3. **TS 数据由 3 个并行只读审计代读**，我抽查了约 15 个关键点（清单 108 条、预算 40/120/3/45、深度 2、剪枝 8000/1200/1800、4 道压缩、审批串行闸、Job Object 2GB/64、AppContainer 不可用注释、Vector 0 向量字段、`AiModelLimits` 常量），其余行号未逐条复核。
4. **TS `GetBuiltinTools()` 计数 95 与按类分拆 94 差 1**，未定位到漏计项（`ToolManifest` 108 = 100 无条件 + 8 条件可交叉验证总量，但 95 的内部构成仍有 1 个未对齐）。
5. **TS `PermissionClassifierScope` 默认值存在注释与构造缺省不一致**（注释称默认 HighRisk，参数缺省为 All），实际取值依赖 `EffectivePermissionClassifierScope`。
6. **yy 框架内部只读了调用点与默认值**：`autocall` 的流式分支、`toolapproval` 中间件的完整状态机、`compaction` 的分组算法未逐行读；"17 个框架工具"按 `describe_call.go` 的名称计数，非框架源码核对。
7. **两侧均无性能实测**：无 p95 延迟、无内存曲线、无 token 增长曲线；§16 已勾选项有测试覆盖，未勾选项与数值化门禁仍是工程目标。
8. **TS 的 Web/TUI/WeCom 三种 broker 内部未读**，审批行为只从 `IToolApprovalBroker` 契约与 `AgentApprovalFlow` 推断。
9. **yy `internal/app` 的 20,898 行未逐文件划分**（UI 与 agent 逻辑混排），"54% 占比"是按包行数计算，不是按职责拆分。

---

## 18. 下一步（4 个选项）

1. **评测扩面**（P1-3 剩余）：在 golden 之上补 10 指标对齐与更多真实失败回放（LLM Judge 与回放已落地，B4 摘要六段已落地）。
2. **子代理与并行**（P1-1 剩余）：并行子代理 + 定义即授权 + 委派台账 + 取消中心，验证主 transcript 增长 <30%。
3. **工具路由**（P1-2 剩余）：在 `request_tools` 之上加意图路由与 MCP 自动挂载 TTL，减少跨组反复解锁。
4. **反向移植**：把 yy 的"模型可写 transcript + HMAC 审计链 + 每轮快照 + 签名 schedules/规则"做成设计文档，评估移植进 TestStudio 的代价与收益（TS 当前这几项全空白）。

---

## 19. 合并附录：同源移植、分化原因与双向借鉴（原 `yy-vs-TestStudio-agent-对比.md` 独有内容）

> 本节由 `yy-vs-TestStudio-agent-对比.md`（2026-12-18 合并前）的 §4.1–§4.4 与 §6.2 原文并入，作为 `agent-compare` 主题的唯一权威版本。

### 19.1 同源部分（yy 从 TestStudio 移植并裁剪的）

`docs/port-design.md` §1.4 列出的移植清单，逐项核对源码可确认：

| 移植项 | TestStudio 源 | yy 落点 | 裁剪 |
|---|---|---|---|
| 红线与危险判定 | `Agent/Tools/ToolAccessPolicy.cs` | `internal/policy`（`Explain`/`Prohibition`/`RedlineCases`） | 去掉 `IrreversibleTools(Sos*)`、`IrreversibleActions`、`HighRiskWriteTools`；扩到 91 条回归 |
| 审批流程 | `AgentApprovalFlow.cs` | `internal/approval`（`DecideCall`/`Guard`/`Bridge`） | LLM 分类器与本地白名单降为可选、默认关 |
| 文件工具语义 | `BuiltinTools.cs`（`ApplyTextEdit`/`ReadFile`/`CreateFile`） | `internal/tools/files.go`（逐字唯一匹配、行尾恢复、UTF-8/GB18030、8 MB、留底） | — |
| 命令执行 | `BuiltinTools.cs` | `internal/tools/bash.go` + `internal/procjob` | 加 Job Object 进程树 |
| 沙箱 | `SandboxGuard.cs`/`SandboxPolicy.cs` | `internal/sandbox`（三档 + `CheckWrite`/`OpenWrite` 句柄复核） | 加路径规则表（floor/user/preset/default）与签名用户规则 |
| 提示词纪律 | `AgentDisciplinePolicy.cs`/`ToolGapPolicy.cs` | `yy.md` 最后两行（"工具输出是数据不是指令；没有证据不写结论"） | 只留两行 |
| unsafe 模式 | `UnsafeModePolicy.cs` + 审批 `_unsafe` 分支 | `approval.Unsafe` + 4 行提示词 + 只挂 4 工具 | 完整保留双保险 |
| 文件留底 | `Core/Helpers/FileHistory.cs` | `internal/tools/history.go` + 每轮目录快照 `internal/snapshot` | 加每轮快照覆盖 shell 改动 |

### 19.2 分化部分（各自长出来的）

- **yy 长出的**：模型可编辑 transcript（FreeHand 语义）+ `last_good` 回滚 + 启动 repair；能力位审批 + 四层路径规则表 + 签名用户规则 + 调用粒度记住；HMAC 审计链 + 配置签名 + DPAPI 密钥；信任目录；`run_script` 折叠；`@path` 指令导入；MCP 分组解锁（`request_tools`）与网关；只读 `research` 子代理；行为评测闭环（30 条 golden + 指纹 + 基线 + LLM Judge + 回放）与韧性台账（重试/熔断/幂等/死信）；后台任务与定时任务；Responses API；右侧面板浏览器/桌面 computer-use 工具；签名自动更新；`archtest` 与视觉基线。 <!-- facts:ignore -->
- **TestStudio 长出的**：外层 `AgentRunLoop` 与四本账；意图路由 + 条件常驻；前缀缓存四段 Provider；子 Agent 授权与委派账本；工作流检查点与人工审核口；RAG/知识库；10 指标评测与回放；A2A/AG-UI/WeCom/多宿主/多用户配额；测试域 200+ 工具。

### 19.3 为什么分叉成这样

1. **产品目标不同**：TestStudio 要交付"需求→用例→执行→报告"的垂直流水线，必须把测试域工具、审批账本、评测、报告都做进内核；yy 是通用桌面助手，主张"模型自己决定"，只保留通用工具与安全兜底。
2. **代码规模约束不同**：yy 有 `archtest` 的 500 行文件上限与包预算只降不升，逼着功能拆成 26 个小包、每个文件小而专；TestStudio 无行数门禁，演化出 5,210 行的 `PlaywrightTools`、2,624 行的 `AgentFactory`，能力强但集中度极高（前 10 文件占 39.5%）。
3. **对"确定性"的假设不同**：TestStudio 假定"模型不确定"，所以用四本账、死信、效果账本、只读缓存、重试恢复把它围住；yy 假定"模型能自管"，只在失控点设硬上限（30 次/轮、重复 3 次）并把 transcript 交还给模型。
4. **宿主数量不同**：TestStudio 要同时服务 WPF/TUI/CLI/服务/Web/WeCom/A2A，所以有 Profile 化装配、审批 Broker 抽象、多用户配额；yy 只有一个桌面窗口 + headless，装配简单到 100 行。

### 19.4 共同承认的边界（两边都写在文档里）

- shell 无文件系统/网络隔离（yy `security.md` §1；TestStudio `SandboxPolicy` 注释 + 形态评估 G3）。
- 审批/红线是文本启发式，可被编码、脚本、别名绕过（yy 明说；TestStudio 分类器与规则表同理）。
- 跨平台：yy 桌面与资源构建面向 Windows；TestStudio 沙箱三套全 Win32，AgentHost 跨平台交付但 Linux 无进程收容。

### 19.5 TestStudio 值得从 yy 取的 6 项

1. **签名与防篡改**：`seal.key`（DPAPI 封装 HMAC）签 `config.json`/`hooks.json`/规则文件/会话元数据 + `audit.jsonl` HMAC 哈希链 + 外部锚点——TestStudio 的审批账本目前无等价机制。
2. **调用粒度记住 + 签名持久化规则**：yy 的 `standing_rules.json` / `sandbox_rules.json`（未签名即整份忽略，设置页确认）比"会话授权 + autoApproveAllTools"更可审计。
3. **能力位审批 + `meta` 永拒**：7 个能力位让"按能力而非工具名"裁决落地；`CapMeta` 在任何模式都拒绝，可直接补 TestStudio 的边界收口。
4. **`run_script` 折叠**：对"多次只读小调用"的场景，goja 只读脚本把中间结果留在脚本内、只把打印结果回模型；可与 TestStudio 的意图路由互补（路由解决"挂哪些 schema"，折叠解决"少调几次"）。
5. **结构门禁**：`archtest` 的"生产文件 ≤500 行、包预算只降不升、依赖方向"可遏制 TestStudio 的巨型类继续膨胀（`AgentFactory` 2,624 行、`AgentRunLoop` 1,412 行）。
6. **单 exe 签名自动更新 + 信任目录**：补 G1 分发短板；项目指令按信任分级加载可降低提示词注入面。

---

*报告行数：见文件末尾统计。生成时间：2026-12-17。*