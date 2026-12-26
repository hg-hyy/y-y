# yy 去框架评估：不用 agent-framework-go、自实现 Agent 内核的可行性与收益

> 状态 reference · 2026-12-24 · 口径：yy HEAD `63a4358`；框架 `github.com/microsoft/agent-framework-go@v0.4.1-0.20261215144827-6bb694456d3c`（`go.mod` 锁定，无 `replace`）；本地参考仓 `D:\github\go\agent-framework-go@6e1db04`（2026-12-18，比锁定版本领先 2 个提交，差异只在 otelprovider 与依赖）。除特别说明外，行数均为非测试 `.go` 文件的物理行数（`_test.go` 不计）。

## 0. 结论

1. **技术上可行，但成本明显高于"去掉一个依赖"的直觉**。yy 直接导入框架 14 个包，构建时链接 27 个框架包（19,762 行非测试代码）；53 个非测试文件 / 13,384 行（占 yy 非测试代码 88,375 行的 15.1%）直接 import 框架，另有 35 个测试文件 / 11,485 行依赖框架类型与假实现。
2. **自实现量级**：需新写约 5,000–7,500 行生产代码 + 4,000–6,000 行测试，改造约 4,000–7,000 行既有代码；单人约 6–10 周达到行为等价，双人约 3–5 周。最大难点不是工具循环（约 500–800 行），而是 OpenAI Responses API 适配（框架 1,963 行 + 9,052 行测试）与 Chat Completions 流式边界（792 行 + 3,395 行测试）。
3. **收益主要是"控制权"，不是"体积/性能"**：发布版 `yy.exe` 中框架符号仅 0.77 MiB（占带符号构建符号字节 100.5 MiB 的 0.8%），去框架对二进制体积收益 <1%，启动与吞吐无可见收益。真正的收益是消除当前 6 处对框架的规避/补丁、解锁并行工具调用 / 持久会话状态 / 增量压缩 / 确定性幂等键，并去掉 public preview 伪版本依赖与框架升级兼容工作流。
4. **建议：现阶段不做全量重写**。若想拿到大部分控制权收益，先做低风险、可回退的 S0——把框架类型收口到 `internal/agentx` 边界（3–5 天，`docs/port-design.md §1.3` 已记录该偏差与触发条件），再按 §6.2 的触发条件决定是否进入 S1（自有 Chat Completions 循环）。触发条件与验收标准见 §6。

## 1. 现状：yy 实际用了框架什么

### 1.1 依赖形态

- `go.mod` 锁定伪版本 `v0.4.1-0.20261215144827-6bb694456d3c`（上游 `6bb6944`，2026-12-15），无本地 `replace`；框架 README 明确标注 **public preview**（v0.4.x）。
- 本地参考仓 `D:\github\go\agent-framework-go` 在 `6e1db04`（2026-12-18），领先锁定版本 2 个提交。
- 升级路径：手动工作流 `.github/workflows/framework-check.yml`（bump 两个框架模块 → `go vet` → `go test ./... -timeout 30m`，45 分钟）。

### 1.2 导入与链接的包

直接导入 14 个包（括号内为含测试的 import 次数）：`message`（50）、`tool`（28）、`agent`（24）、`tool/functool`（22）、`agent/harness/toolapproval`（9）、`provider/openaiprovider`（5）、`agent/compaction`（5）、`agent/skills`（3）、`agent/skills/fsskills`（2）、`agent/harness/toolautocall`（2）、`agent/harness/todo`（2）、`provider/otelprovider`（1）、`agent/harness/filememory`（1）、`agent/harness/agentmode`（1）。

构建链接 27 个包、19,762 行非测试代码（`go list -deps ./... | grep agent-framework`），按行数：

| 框架包 | 非测试行数 | yy 用途 |
|---|---:|---|
| `provider/openaiprovider` | 3,329 | Chat Completions（792）与 Responses（1,963）适配、strict schema（342）、embedding（未用，随包编译） |
| `agent`（顶层 13 文件） | 3,021 | Agent/Session/options/middleware/history/context/message injection |
| `message` + `message/messagefilter` | 2,024 + 133 | 消息与 Content 类型 |
| `agent/compaction` | 1,958 | 分组、索引、摘要器接口（yy 的 `internal/compact` 建在其上） |
| `agent/harness/toolautocall` | 1,583 | 自动工具调用循环 |
| `agent/skills` + `fsskills` | 1,225 + 966 | 技能 provider（`skills.provider=true` 时） |
| `provider/otelprovider` | 865 | OTel 中间件（`extensions.otel` 时） |
| `agent/harness/filememory` | 817 | 文件记忆扩展（默认关） |
| `agent/harness/toolapproval` | 750 | 审批中间件与自动批准规则 |
| `agent/harness/agentmode` | 468 | plan/execute 扩展（默认关） |
| `embedding` + `format` + `format/jsonformat` | 452 + 18 + 349 | 随包链接，yy 未直接使用 |
| `agent/harness/todo` | 396 | todo 扩展（默认关） |
| `tool` + `tool/functool` + `tool/hostedtool` | 125 + 222 + 109 | 工具接口、声明式注册、托管工具类型 |
| `internal/*`（agentopts、filestore、jsonx、modelcall、sessionstate、slogx、storepaths、telemetry） | 952 | 框架内部支撑 |

框架仓库（不含 examples）非测试 Go 代码约 10.3 万行；其中 **yy 完全未使用**的大块：`workflow`（56 文件）、Azure/Foundry/Anthropic/Gemini/Copilot/A2A/AG-UI provider、`vectordata`、`agent/memory`、`agent/textsearch`、`tool/mcptool`（yy 用自有 `internal/mcp`）、`tool/shelltool`、structured output、`agent/harness/loop` 等（与 `docs/port-design.md §1.2` 的决策表一致）。

### 1.3 符号使用面（非测试文件中出现次数 Top 15）

| 符号 | 次数 | 符号 | 次数 |
|---|---:|---|---:|
| `message.Message` | 115 | `message.FunctionCallContent` | 12 |
| `functool.MustNew` / `functool.Config` | 58 / 58 | `message.FunctionResultContent` | 12 |
| `tool.ApprovalRequiredFunc` | 47 | `message.NewText` | 11 |
| `tool.Tool` | 35 | `agent.Agent` | 10 |
| `message.TextContent` | 14 | `agent.FunctionInvocationContext` | 8 |
| `message.RoleUser` | 13 | `agent.Option` | 8 |
| `agent.Session` / `agent.Middleware` | 12 / 12 | `message.RoleAssistant` | 7 |

全开 49 个工具中 58 处以 `functool.MustNew` 注册（含同工具多入口），47 处 `tool.ApprovalRequiredFunc`；自定义 `tool.Tool` 实现集中在 MCP 网关/延迟工具等少数位置。

### 1.4 耦合面

| 范围 | 文件数 | 行数 | 占比 |
|---|---:|---:|---:|
| yy 非测试代码总计 | 456 | 88,375 | — |
| 其中直接 import 框架（非测试） | 53 | 13,384 | 15.1% |
| yy 测试代码总计 | 322 | 70,236 | — |
| 其中 import 框架（测试） | 35 | 11,485 | 16.3% |

集中在 `internal/app`（约 40 个文件）、`internal/approval`、`internal/compact`、`internal/runtime`、`internal/transcript`、`internal/session`。历史（`transcript.Store` 实现框架 `HistoryProvider`）、审批（`approval.Bridge` 驱动审批往返）、压缩策略（`internal/compact`）、工具实现（`internal/tools` 等）**已经是 yy 自己的**；框架承担的是"管道"：消息 → 请求、流式 → 更新、工具调用 → 执行 → 回填、审批请求/响应消息、会话状态与消息注入队列。

### 1.5 体积与依赖

- 体积：带符号构建（`go build -trimpath`，未 `-s -w`）99.8 MB，`go tool nm -size` 求和得框架符号 **0.77 MiB**（占符号字节 100.5 MiB 的 0.8%）；发布版 `yy.exe` 71.6 MB（`-s -w`）。去框架对发布体积的收益预计 **<1 MB（<1%）**。
- 构建图第三方模块 38 个（含框架自身）。`go mod why -m` 抽查确认仅由框架引入：`google/jsonschema-go`、`google/uuid`、`opentelemetry` 5 件（`otel`、`auto/sdk`、`log`、`metric`、`trace`）、`go-logr` 2 件。去框架后模块数 38 → 约 29–30（保留 jsonschema 校验则 30；保留可选 OTel 扩展则再加回 7）。
- 框架自身 `go.mod` 声明的 Azure SDK、google genai、anthropic、copilot-sdk、a2a、ag-ui、neo4j、qdrant、grpc 等**未进入 yy 构建图**（Go 按包裁剪），不构成实际负担。

### 1.6 yy 为框架做的规避与补丁（收益的直接证据）

| # | 现象 | yy 现状 | 代价 | 位置 |
|---|---|---|---|---|
| 1 | Chat Completions 的 `reasoning_content` / `reasoning` 增量被框架丢弃 | 从 raw chunk 的 `ExtraFields` 自行读取 | 仅 Chat 路径有；Responses 路径行为未覆盖 | `internal/runtime/reasoning.go:1-5` |
| 2 | 工具错误被框架改写成 `Error: Function failed.`，隐藏原因 | `toolText` 把 error 转成普通结果 | 每个工具包装都要过一遍 | `internal/app/agent.go:432-440` |
| 3 | 同轮多工具调用默认串行（`toolautocall.AllowConcurrentInvocations` 默认 false） | 未开启；`fanout` 只能用"工具内并发" | 通用多工具回合墙钟 = 串行之和 | `docs/2026-12-20-multi-agent-cost-benefit.md §8` |
| 4 | todo/plan 状态存框架 `agent.Session` 内存 map | 进程重启即丢 | 长任务清单不可恢复 | `docs/2026-12-20-long-running-harness-gap.md`（#23、§8-1） |
| 5 | 摘要每次对全量历史重算，旧 `[Summary]` 进入 summarizer 输入 | 增量压缩需绕开框架 `SummarizationStrategy` | 每轮多一次长输入 | `docs/2026-12-20-long-running-harness-gap.md`（#7、§5 P1） |
| 6 | 消息注入队列存在框架私有 session state key `agent.pendingInjectedMessages` | yy 直接改写该 key | 与框架内部实现耦合 | `internal/app/queue.go:15-19` |
| 7 | 幂等键 = 框架 `CallID`（跨轮/重启/模型重发即变，provider 不给 ID 时为空） | 另加 `(tool, args digest)` + 时间窗兜底 | 非确定性内容键 | `internal/app/resilience.go:86`、`docs/2026-12-20-long-running-harness-gap.md` |

## 2. 去掉框架后要自己实现什么

| 模块 | 框架现成实现（非测试行） | yy 依赖程度 | 自实现估算 | 说明 |
|---|---:|---|---:|---|
| 消息模型 `message` + `messagefilter` | 2,157 | 高（115 处 `message.Message`） | 400–600 | 文本/推理/函数调用/函数结果/用量/数据/审批 6 类 Content；也可直接以 openai-go 类型为内部模型 |
| Chat Completions 适配（`chat.go`） | 792 | 高（默认路径） | 450–700 | 请求构造、流式增量、tool_call 按 index 累积、usage/缓存/推理字段、finish_reason、错误 |
| Responses 适配（`responses.go` + `strict_schema.go`） | 1,963 + 342 | 中（`api=responses` 时） | 900–1,400 | 事件流、item 映射、strict schema；框架侧有 9,052 + 504 行测试 |
| Agent 核心（Agent/Session/options/middleware/history/context/messageinjection） | 3,021 | 高 | 800–1,200 | yy 已有 history provider 与 transcript，只需循环编排、选项与注入 |
| 工具循环 `toolautocall` | 1,583 | 高 | 500–800 | 迭代上限、串/并行、审批往返、注入时点、终止、错误策略 |
| 审批中间件 `toolapproval` | 750 | 高（9 处 import；规则与桥接已在 yy） | 250–400 | 自动规则、请求/响应内容、standing 规则 |
| 工具注册与校验 `tool` + `functool` + `hostedtool` | 456 | 高（58 处 `MustNew`） | 300–500 | 结构体 → JSON Schema、入参校验；可保留 `jsonschema-go` |
| 压缩 `compaction` | 1,958 | 中（策略层 yy 已有 1,433 行） | 400–600 | 分组/索引/摘要器接口与 history 适配 |
| 技能 `skills` + `fsskills` | 2,191 | 低–中（`skills.provider` 开启时） | 500–800 | `load_skill` / `read_skill_resource` / `run_skill_script` |
| 可选扩展 `todo` / `agentmode` / `filememory` | 1,681 | 低（默认关） | 400–700 | 可顺势改为可持久化状态 |
| OTel 中间件 `otelprovider` | 865 | 低（默认关） | 150–250 | 或保留 `otel-go` 手写 |
| 内部支撑 `internal/*` | 952 | 随上述 | 计入上述 | 无独立复刻价值 |
| **合计** | **19,762**（链接口径） | — | **5,000–7,500** | 另加测试 4,000–6,000 行 |

**不复刻**：`workflow`、非 OpenAI 兼容 provider（Azure/Foundry/Anthropic/Gemini/Copilot/A2A/AG-UI）、`vectordata`、`embedding`、`agent/memory`、`agent/textsearch`、`tool/mcptool`、`tool/shelltool`、structured output —— yy 均未使用。

**迁移面**：53 个非测试文件（13,384 行）+ 35 个测试文件（11,485 行）需要改类型/签名/假实现，估计实际改动 4,000–7,000 行。可原样保留的 yy 资产：transcript（模型可编辑 transcript + 每轮写盘）、审批策略与红线（`internal/approval`、`internal/policy`）、压缩策略（`internal/compact`）、49 个工具实现、护栏（`limits`/`resilience`）、会话/日志/快照/undo。

## 3. 可行性判断

### 3.1 为什么可行

1. **单 Agent**：不用 workflow、多 Agent、checkpoint、RAG、向量库。
2. **只走 OpenAI 兼容两条 API**：Chat Completions（默认）+ Responses（配置切换），不需要其他 provider 适配。
3. **最难的三块已经是 yy 自己的**：历史（`transcript.Store` 实现 `HistoryProvider`，含模型编辑采纳与回退）、审批（`Bridge` + 规则 + 红线 + 沙箱）、压缩策略（`internal/compact` 的 tiers/seed）。框架只做"管道"。
4. **测试网密**：322 个测试文件 / 70,236 行，含 golden 40 例与 replay 回放层，可做等价性验证。

### 3.2 难点排序（难 → 易）

1. **Responses API**：1,963 行实现 + 9,052 行测试，事件类型多、item 映射与 strict schema 复杂。
2. **Chat Completions 流式边界**：多 tool_call 增量按 index 累积、非标准 reasoning 字段、usage 缓存字段、finish_reason、流中错误。
3. **工具循环与审批往返语义**：同轮多调用、审批请求/响应消息、`Bridge` ≤200 轮、消息注入时点、`RequirePerServiceCallHistoryPersistence` 的每调用持久化时机。
4. **技能 provider 与压缩接口适配**。
5. **可选扩展（todo/agentmode/filememory）与 OTel**。
6. **测试迁移**（35 个文件的框架假实现/回放替换）。

### 3.3 工作量估算

| 阶段 | 内容 | 单人耗时 |
|---|---|---:|
| S0 | 抽 `internal/agentx` 边界（接口 + 适配，不改行为） | 3–5 天 |
| S1 | 自有消息模型 + Chat Completions 适配 + 工具循环 + 审批/历史适配（默认路径可用） | 2–3 周 |
| S2 | Responses API + 压缩/技能接口 + 可选扩展 | 2–3 周 |
| S3 | 移除框架模块、35 个测试文件迁移、golden/replay/真机 A/B | 1–2 周 |
| **合计** | | **6–10 周**（双人 3–5 周） |

口径：5,000–7,500 行实现 + 4,000–6,000 行测试，按 150–250 有效行/日折算；未含真实端点联调的不确定性。

## 4. 收益

### 4.1 直接收益（控制权）

| 收益 | 证据 | 量级 |
|---|---|---|
| 消除 §1.6 的规避/补丁 | reasoning 原生映射、工具错误原文透传、注入队列自有、压缩增量 | 少约 200 行 workaround；行为更可控 |
| 解锁并行工具调用 | 框架默认串行；`fanout` 已证明工具内并发可行，通用工具仍串行 | 多工具回合墙钟可从"串行之和"降为"最长分支"（未实测） |
| 会话状态可持久化 | todo/plan 现仅存框架 session 内存，重启即丢 | 长任务清单跨重启可恢复 |
| 增量压缩 | 现每轮对全量历史重算，旧摘要进入 summarizer 输入 | 省一次长输入摘要（未实测 token 数） |
| 确定性幂等键 | 现依赖 provider 给 `CallID`，空则跳过台账 | 副作用台账跨轮/重启稳定 |
| 消除私有 state key | `queue.go` 直接写 `agent.pendingInjectedMessages` | 不再随框架内部实现变动而碎 |
| 每工具耗时/trace | 现只能在中间件外围拼 | 循环内可直接采集，支撑 trace 与评测 |

### 4.2 依赖与供应链收益

- 去掉 public preview 伪版本依赖（`v0.4.1-0.2026...`）；不再需要 `framework-check` 升级兼容验证；不受上游破坏性变更影响。
- 构建链接的 27 个框架包 → 自有约 8–10 个 internal 包。
- 第三方模块 38 → 约 29–30（可去掉 `uuid`、`otel` 5 件、`go-logr` 2 件；保留 OTel 扩展则加回 7；保留 schema 校验则保留 `jsonschema-go`）。
- 模型请求/响应全链路为自有代码，便于按 yy 安全模型（`docs/security.md`）审计。框架为 MIT、微软维护，当前无安全事件，此项是"可控"而非"更安全"。

### 4.3 不显著的收益（避免高估）

- **二进制体积**：框架符号 0.77 MiB / 100.5 MiB 符号字节（0.8%），发布版预计减少 <1 MB（stripped 差值未实测）。
- **启动/吞吐**：无证据显示框架层是瓶颈（无 profile 数据；模型网络延迟主导）。
- **构建时间**：未测。

## 5. 成本与风险

| 风险 | 说明 | 缓解 |
|---|---|---|
| 协议正确性 | Responses 事件流/映射（1,963 行 + 9,052 行测试）；Chat 流式边界（792 行 + 3,395 行测试） | replay 录制真实流量做回归；先 Chat 后 Responses；S1 不碰 Responses |
| 行为等价 | 消息注入、审批往返、per-call history 持久化、流式累积、context overflow 分类等隐性语义 | golden 40 例 + replay 回放 + 真机 A/B（§6.3） |
| 测试迁移 | 35 文件 / 11,485 行依赖框架类型与假实现 | S0 边界先行，假实现替换为自有 fake |
| 维护责任转移 | 模型协议演进（新 usage/推理字段、Responses 新事件）由 yy 承担 | 用 replay 样本固化契约；字段按未知容忍 |
| 机会成本 | 6–10 周不投入 `2026-12-24-remaining-work-plan.md` 的 P1 工程债 / P2 产品缺口 | 先 S0，后按触发条件决策 |
| 回归面 | 322 测试文件 / 70,236 行；`internal/app` 全量约 10 分钟 | CI 10 作业 + 覆盖率棘轮；分阶段合入 |

## 6. 建议

### 6.1 推荐路线

1. **现在不做全量重写**：框架工作正常、MIT、pin 可控、二进制占比 <1%，没有"必须马上换"的硬约束。
2. **先做 S0**：按 `docs/port-design.md §1.3` 的原始设计建立 `internal/agentx` 边界，把 `message.*` / `tool.*` / `agent.*` / `openaiprovider.*` 收口到接口，业务层只认 agentx 类型。收益：将来切换从"改 88 个文件"降为"换一个实现包"，同时把 §1.6 的需求显式化。
3. **触发任一条件再启动 S1–S3**（见 6.2），按 §6.3 验收。

### 6.2 触发条件

- 框架出现无法绕过的不兼容变更、长期停更或 preview 终止；
- 产品需要并行工具调用 / 持久会话状态（todo、plan 跨重启）/ 增量压缩 / 确定性幂等键，且框架内改造风险高于自实现；
- 新增非 OpenAI 兼容 provider 需要与现有管道深度耦合；
- 合规/审计要求模型请求路径全部为自有代码；
- 框架体积或依赖政策变化（当前不成立：仅 0.8% 符号字节）。
- **交叉验证补注（2026-12-24，见 [`yy-vs-teststudio-agent-compare.md`](yy-vs-teststudio-agent-compare.md) §20.3/§20.7）**：GAP-01~03（结束态/截断工具）与 GAP-08/10（入方向定界、PII 外发）先在**框架外交界面**以 guard 中间件或 transport 包装落地（不改上游 module cache）；只有证明这些能力必须改框架内循环才能实现时，才把“框架内改造风险高于自实现”作为启动 S1–S3 的触发依据。TestStudio 自研循环同样出现 4,500+ 行巨型文件、进程级静态状态串扰与 `NoWarn` 关告警，说明“去掉框架”本身不自动带来可维护性收益。

### 6.3 切换验收标准（S3 出口）

1. `go test ./... -timeout 30m` 全绿；golden 40 例全绿；replay 回放一致。
2. 真机 A/B（至少 DeepSeek 与 OpenAI 各一）：流式文本、`reasoning_content`、工具调用与多工具、审批往返、压缩、`finish_reason=length` 续写、context overflow 强制压缩。
3. 二进制不增大（stripped `yy.exe` ≤ 71.6 MB）；p95 首 token 与回合耗时不变差（需先建基线）。
4. `go.mod` 不再含 `agent-framework-go`；构建图第三方模块 ≤ 30（不含保留 OTel 的情况）。
5. 35 个依赖框架的测试文件全部迁移，断言不减少。

### 6.4 不建议

- 一次性大爆炸替换（S1–S3 必须可独立合入、可回退）；
- 同批重写压缩/技能/扩展（先等价，再优化）；
- 去掉工具入参 schema 校验（属安全面）。

## 7. 未验证项

1. 真机 A/B 的墙钟与首 token 数据未测（无基线）。
2. stripped 二进制的实际体积差值未测（只测了符号字节 0.77 MiB）。
3. 自实现 5,000–7,500 行的估算基于框架行数与功能对照，未做原型验证。
4. 并行工具调用开启后的墙钟收益，以及审批/账本/`limitsMiddleware`/transcript 并发改造量未实测。
5. `go.sum` / 第三方模块减少的精确清单未逐项 `go mod tidy` 验证（仅 `go mod why` 抽查 4 组）。
6. ~~框架 `6bb6944 → 6e1db04` 两个提交对 yy 的实际影响未评估~~ 已复核（§9）：实际 `6bb6944 → e5065a7` 共 6 个提交，仅 otelprovider 可选字段与依赖升级。

## 8. 测量口径（可复跑）

- 行数：Python 遍历 `.go`，排除 `_test.go`；框架侧排除 `examples/`。
- 导入/符号：`grep -rhoE '"github.com/microsoft/agent-framework-go[^"]*"' --include="*.go" .`；符号用正则 `pkg.Ident` 统计。
- 链接包：`go list -deps ./... | grep agent-framework`（27 个）；第三方模块：`go list -deps -f '{{if .Module}}{{.Module.Path}}{{end}}' ./... | sort -u`（38 个）。
- 体积：`go build -trimpath -o yy_sym.exe ./cmd/yy`（不 strip）→ `go tool nm -size yy_sym.exe`，按符号名包含 `agent-framework-go` 求和（0.77 MiB / 100.5 MiB）。
- 依赖归属：`go mod why -m github.com/google/jsonschema-go github.com/google/uuid go.opentelemetry.io/otel github.com/go-logr/logr`。

## 9. 上游跟踪（2026-12-24 复核）

口径：`git fetch origin main` 后 `origin/main = e5065a7`（2026-12-23）；yy 锁定 `6bb6944`（2026-12-15），本地参考仓原在 `6e1db04`（2026-12-18），现已对齐 `e5065a7`。最新 tag 仍为 `v0.4.0`（2026-12-09），仍走 `v0.4.1-0.2026...` 伪版本（public preview）。

### 9.1 新增提交（6bb6944..e5065a7，共 6 个）

| 提交 | 日期 | 内容 | 是否触及 yy 链接包 |
|---|---|---|---|
| `f8c98f0` | 12-17 | bump qdrant/go-client | 否（未链接） |
| `aab0101` | 12-18 | bump codeql-action | 否（CI） |
| `6e1db04` | 12-18 | otelprovider 新增 `EnableSensitiveData`（#1482） | 是：`provider/otelprovider` 6 文件 +418/−25，默认行为不变（默认仅读 `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`，为 nil 时保持不采集） |
| `a44c5ad` | 12-23 | bump golangci-lint-action 9.3→10.0 | 否（CI） |
| `1fc8387` | 12-23 | `_catalog` 符号映射 JSON（#1487） | 否 |
| `e5065a7` | 12-23 | bump coder/websocket 1.8.17、genai 1.85.0 | 否（未链接） |

`git diff --stat 6bb6944..e5065a7` 仅含 otelprovider、`_catalog/*.json`、2 个 workflow、`go.mod`/`go.sum`；agent 循环、`provider/openaiprovider`（chat/responses）、`toolautocall`、`compaction`、`session`、`todo`、`messageinjection` **零改动**。对 yy 的实际影响：仅 `otelprovider.NewMiddleware` 新增一个可选指针字段，不传则行为与锁定版本一致；无破坏性变更，无需升级。

### 9.2 7 项规避/缺口的上游状态

| # | 问题 | 上游状态（e5065a7） | 结论 |
|---|---|---|---|
| 1 | Chat 流式 `reasoning_content` 被丢弃 | `provider/openaiprovider/chat.go` 流式仍只读 `choice.Delta.Content` 与 legacy `Delta.FunctionCall`，不解析 `reasoning_content`；issue #1409（11-20）于 12-09 以 `not planned` 关闭，PR #1410（opt-in `ChatReplayToolReasoningContent`）同日关闭且**未合并**，main 与所有远端分支均无该符号 | 未修复，且上游明确不做 |
| 2 | 工具错误被改写成 `Error: Function failed.` | `toolautocall` 仍保留该文案；但 `Config.IncludeDetailedErrors`（公开字段）可附加 `Exception: <err>` | 未修复，但有官方开关；yy 现用 `toolText` 包装属主动选择，可改配置规避（文案前缀仍不同） |
| 3 | 同轮多工具默认串行 | `toolautocall.Config.AllowConcurrentInvocations` 默认仍 `false`；agent 层 opt-in 提案 #867 已 `not planned` 关闭 | 未改变；但该字段公开且 yy 已自建 `toolautocall.Config`（`internal/app/agent.go:190`），可自行置 `true`——原文“无法开启”应修正为“默认关闭、需自行开启并处理并发语义” |
| 4 | todo/plan 状态仅存 Session 内存 | 仍为 session 级 `todoProviderState`；无自动持久化。`agent.Session` 已提供 `MarshalJSON`/`UnmarshalJSON`，#1413（11-22，已在 yy 锁定版本内）暴露 `StateKeys()` | 未修复；持久化需 yy 自行序列化 Session |
| 5 | 压缩每次全量重算 | 无增量压缩；11-30 合入 #1435/#1437（缺失工具结果的摘要与计数，已在锁定版本内）；open PR #1441 修 #1440“重复回复导致压缩后回灌已丢弃轮次”（11-29 开，12-12 更新，未合并，带 `public-api-change` 标签） | 架构未变；另有一个未合并的压缩正确性修复在途 |
| 6 | 消息注入队列私有 state key | `agent/messageinjection.go:14` 仍为未导出的 `pendingInjectedMessagesStateKey` | 未修复 |
| 7 | 幂等键依赖 `CallID` | `toolautocall` 仅在生成合成结果消息时用 `NewID`（默认 UUID），不为缺失 `CallID` 的 provider 调用补键；无变更 | 未修复 |

### 9.3 对第 6 节结论的影响

- 6 个新提交无一触及 7 项缺口，§5 的收益判断与 §6 的路线（S0 抽边界、按触发条件推进）**不变**。
- 上游处理方式强化了“控制权”论点：`reasoning_content` 与 agent 层并行开关两个提案被关闭，说明这些能力在框架路线内不会被补齐。
- 新增触发信号：open PR #1441 带 `public-api-change` 且悬置近一个月，若合并，升级 yy 锁定版本需评估压缩索引行为变化。
- §7 第 6 项（6bb6944→6e1db04 影响）已由 §9.1 解决：实际为 6 个提交，影响仅限 otelprovider 可选字段。
