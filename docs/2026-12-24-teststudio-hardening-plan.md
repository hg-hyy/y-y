# yy 运行时加固开发计划（TestStudio 交叉验证真收益落地）

> **状态**：✅ done（2026-12-24；B0–B6 全部完成，本地门禁全绿；基线 `da0178f`）
> **来源**：[`yy-vs-teststudio-agent-compare.md`](yy-vs-teststudio-agent-compare.md) §20.13A 真收益筛选 · [`handover.md`](handover.md) §3.4/§3.5 · [`2026-12-24-gap-list-and-plan.md`](2026-12-24-gap-list-and-plan.md) §2–§8 · [`2026-12-24-memory-retrieval-evaluation.md`](2026-12-24-memory-retrieval-evaluation.md) §0
> **范围**：只排经 yy 产品核心门禁筛选后的 7 项真收益；条件收益与非真收益见 §5，不进入本计划批次。
> **口径**：批次、改动点、验收标准以本文件为准；缺口细节与证据仍以 `2026-12-24-gap-list-and-plan.md` 对应 GAP 小节为准（本文件不重复摘录源码行号）。人日均为**估算**（1 名熟悉 Go 与 yy 架构的开发者全职投入，含测试与过门禁，不含人审与 CI 排队）。

---

## §0 排序原则与总览

### 0.1 排序依据

1. **先止血再增强**：CI 当前是红的，后续任何 PR 的"全绿"证据都不可信，必须最先修。
2. **安全与正确性优先**：截断工具调用拒执行（GAP-03）先于结束态兜底（GAP-01/02）；写前先读（GAP-09）先于体验类改动。
3. **ROI 与依赖**：GAP-10 依赖审查报告 M1–M3 对 `internal/policy` 外发识别逻辑的合并，排最后；GAP-06 需改 `search_chats` schema 并走产品纪律审计，单独成批。
4. **已完成部分不重复排**：GAP-15 与 GAP-12 的"工具注册表三表一致性"已于 2026-12-24 落地（见 `handover.md` §4 与 `handover-log.md` §135），本计划只排剩余部分。

### 0.2 批次总览

| 批次 | 目标 | 对应 GAP | 估算（人日） | 前置依赖 |
|---|---|---|---|---|
| **B0** ✅ | CI 红灯与覆盖率棘轮修复 | GAP-13 + `handover.md` §3.4 红灯 | 0.5–1 | 无 |
| **B1** ✅ | 结束态与截断安全 | GAP-03 → GAP-01 → GAP-02 | 3–4 | 无（B0 合并后开工更稳妥） |
| **B2** ✅ | 模型 429 fallback 与退避抖动 | GAP-04 | 1–1.5 | 无（可与 B1 并行，不同文件） |
| **B3** ✅ | 写前先读 | GAP-09 | 1.5–2 | 建议在 B1 合并后（同动 `internal/app` 工具包装层） |
| **B4** ✅ | 安全测试去源码字符串匹配（工具表部分已完成） | GAP-12（剩余）+ GAP-15（已完成） | 2–3 | 无；改测试前确认无并行会话改同一文件 |
| **B5** ✅ | `search_chats` 区间读取（L1→L2 取证闭环） | GAP-06 / MEM-01 | 2–3 | B1 合并后（同动 `internal/app`） |
| **B6** ✅ | 高置信 PII 外发确定性检测 | GAP-10 | 2–3 | **硬前置**：审查报告 M1–M3 外发识别修改合并 |

合计约 **12–17 人日**（不含条件收益）。

### 0.3 每批通用完成定义（DoD）

- 相关包 `go test` 全绿；新增/改写用例附"改坏即红"探针证据（临时改坏生产代码 → 断言失败 → 还原）。
- `gofmt -l internal/ cmd/` 为空；`go vet ./internal/... ./cmd/...` 无输出。
- `go test ./internal/archtest -count=1` 全绿（500 行上限、`budget.txt` 行预算、D0–D13、facts 一致）。
- 改了代码量/测试数/工具数/依赖：`YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重生成 `docs/generated/facts.md`。
- 改了 golden 断言或提示词：`YY_EVAL_UPDATE=1 go test ./internal/app -run TestGoldenEval -count=1` 同次重录基线，并在 PR 说明变更原因。
- 超预算时只允许"带 `#` 注释的上调"或拆文件，不允许删测试凑数。
- 不改 `internal/prompt/yy.md`、不新增默认工具、不改默认工具组（见 §4）。

---

## §1 B0：CI 红灯与覆盖率棘轮修复（GAP-13）

**目标**：让 `main` 的 CI 回到可信全绿，并消除"缺包被跳过"的假绿路径。

**改动点**
- `.github/workflows/ci.yml`：核对 `Coverage ratchet` 作业的 `coverage.txt` 产物路径与上传/下载步骤一致（当前报 `profile not found: coverage.txt`）。
- `scripts/coverage_ratchet.py`：期望包在 profile 中完全缺失时默认非 0 退出；确因构建标签排除的包放入脚本内显式白名单并注明原因。
- Linux `Test (linux-amd64)` 4 例失败：`TestSkillDirs`、`TestCommandDirs`、`TestRulesWindowsAliases`、`TestAuditVerifyNeedsKey` —— 逐个判定是"测试写死 Windows 路径分隔符/盘符假设"还是"生产代码平台分支缺失"，前者修测试用 `filepath.Join`/平台跳过，后者修生产代码。
- race 作业 `TestArtifactScriptMenu` TempDir flake：查明是否共享临时目录/端口，改为每例独立 `t.TempDir()`。
- 检查安全相关作业（红线/审批/沙箱/密钥防外泄）是否存在 `continue-on-error: true`，有则移除；advisory 作业保留但在 summary 集中列出。

**验收标准**
- 为 `coverage_ratchet.py` 增加可复跑测试（构造缺包 profile → 断言退出码非 0；构造全包 profile → 退出码 0）。
- Linux 4 例在 `linux-amd64` 与本地（如可在 WSL 复现）均通过；race 用例连续跑 20 次无失败。
- 线上 CI 首跑全绿，或剩余失败有明确 issue 编号与原因。

**门禁影响**：只改 CI 与脚本，不改运行时；`scripts/` 下新增测试若为 Python 需纳入现有脚本测试入口（参考 `scripts/auto-pr/test_scripts.py` 的组织方式）。

**完成（2026-12-24）**：见 `handover-log.md` §137——棘轮缺包默认失败并接入 `scripts/test_coverage_ratchet.py`，Linux 4 例与 `TestArtifactScriptMenu` race 清理已修；线上 CI 首跑待 push 验证。

---

## §2 B1：结束态与截断安全（GAP-03 → GAP-01 → GAP-02）

**目标**：杜绝"截断参数被当合法调用执行"的副作用风险，并让"工具跑了但没结论"与"纯空回复"不再静默。

**实施顺序**：先 GAP-03（安全，拒执行），再 GAP-01（工具后无文本），最后 GAP-02（纯空回复）—— 三者共用 `ClassifyTurn` 结局口径，后做结束态时以已拦截的截断路径为前提。

### 2.1 GAP-03 `finish == "length"` 拦下工具调用

- **第一天先做 spike**：确认框架中间件链能否在 `toolautocall` 执行前改写响应；不能则在 yy 模型响应组装/流聚合处（`internal/runtime/core.go` 或 transport 包装层）改写。不改上游 module cache。
- 被拦下的调用：不执行、不写 `sideeffects.jsonl` intent、不计入每回合工具预算；每个调用仍返回一条错误结果（固定回执如 `[truncated] code=OutputTruncated retryable=yes`），保持"每个 tool call 必有 result"的协议不变量。
- 续写前置条件：仅当本轮 `finish=length` **且未执行任何工具**时沿用现有续写一次；若本轮已有工具执行，只回执提示模型拆小重发。
- 流式累积 CallId，末片 `length` 统一标记；pending 表设 TTL 与条数上限。

**验收标准**
- 探针 A：`finish=length` 且参数缺必填字段 → 断言 `sideeffects.jsonl` 无对应 intent，`ToolMessage` 为 skipped 错误说明。
- 探针 B：`finish=length` 但参数"截断后仍语法合法"（缺可选参数取零值）→ 同样不执行、不写 intent。
- 回归：普通 `finish=tool_calls` 的工具调用行为不变。
- 已有工具执行后再 `length` → 不触发自动续写，只返回提示回执。

### 2.2 GAP-01 工具执行后零文本

- 区分"调用过工具但最终零文本"（可复用 `OutcomeEmpty` 子原因如 `EmptyAfterTools`）。
- 非用户取消、非墙钟/成本硬中断时，自动追加 **1 次**运行时续问（简短中文，要求给出结果结论与下一步）；不得无限循环。
- 续问后仍无文本：**不得判 `OutcomeDone`**，记非成功态（`Stopped`/`NoFinalAnswer` 口径二选一，与 `eval`、`SessionMetrics` 统一），界面给出明确提示与"继续"入口；同时写确定性兜底小结（工具调用次数、成功/失败数、写入/编辑文件相对路径）到会话尾部与 `store.Note`。
- 不照搬 TestStudio 的盲自动续问（见 compare §20.13A 保护项）。

**验收标准**
- `toolCalls>0, textLen==0` 且次轮有文本 → 恰好 1 次续问，结局 `OutcomeDone`，文本非空。
- 两轮均无文本 → 最终消息为确定性兜底小结，无死循环，结局可观测且非 `OutcomeDone`。
- `eval` 与 `SessionMetrics` 对同一 transcript 的结局判定一致（新增一致性单测）。
- golden 结局断言同次重录基线。

### 2.3 GAP-02 纯空回复

- `OutcomeEmpty` 且错误为 `nil`（排除取消/墙钟/成本封顶）→ 当前回合自动重问 1 次；仍空则以明确的空回复状态收尾并在 UI 展示"模型未返回内容（已自动重试 1 次）"。
- 空回复判定收紧：仅当响应既无正文也无任何非 `TextContent`（推理片/工具调用）才判空；带 reasoning 但无正文不触发重问。
- 重问计入 `turnLimits` 的工具与 token 统计。

**验收标准**
- 首轮 `Empty`、次轮正常文本 → 最终文本非空，重试计数 1。
- 连续 `Empty` → 明确空回复结局，UI 可见说明，无无限重试。
- 仅 reasoning 无正文的响应 → 不触发重问、不判 `OutcomeEmpty`。

**涉及模块**：`internal/runtime/outcome.go`、`internal/runtime/core.go`、`internal/app/limits.go`、`internal/app` 结局/指标展示处；测试放同包 `*_test.go`。

**门禁影响**：`internal/runtime` 生产与测试行数受 `budget.txt` 约束（必要时带注释上调或拆文件）；零新增工具、零改 `yy.md`；`Outcome*` 枚举或口径变化须同步 `eval` 断言与 golden 基线。

**完成（2026-12-24）**：见 `handover-log.md` §137——GAP-03 截断守卫与中间件、GAP-01 `no_final_answer` 续问与兜底小结、GAP-02 空回复重试与 `reasoned` 口径均已落地；`TurnLimits.ToolLoopStopped()` 让工具预算/循环守卫终止的回合不再续问；golden 新增 `45-no-final-answer` 并同次重录基线。

---

## §3 B2：模型 429 fallback 与退避抖动（GAP-04）

**目标**：限流不再直接透传给模型循环报错；所有退避带抖动；失败分类避免对不可恢复错误重试。

**改动点**
- `internal/app/retrymodel.go`：`RoundTrip` 条件增加 `429`；重发前解析 `Retry-After`（秒数封顶，如 10s），无 header 时用带抖动的短退避（如 800ms–2s）。保持"仅重发 1 次、仅主模型名匹配、后续请求仍钉主模型"。
- 失败分类：配额/计费类 429、401/403、400 不重试；仅限流类 429 与 5xx/传输错误归瞬态。在 `RoundTrip` 层重试天然满足"已吐字不重试"，不照搬循环层探测缓冲。
- `internal/resilience/resilience.go`：`DefaultBackoff` 基础序列不变，实际 sleep 乘 0.8–1.2 随机系数；注入可替换 `sleep`/`rand` 便于测试。
- 测试不真等：注入假 sleep 记录间隔。

**验收标准**
- `httptest` 桩覆盖：429 带 `Retry-After: 1`、429 无 header、连续两次 429、503、400/401（不重试）→ 断言重发次数、间隔下限、后续请求模型名不变。
- `retrymodel` 测试总耗时增加不超过 0.2s。
- `internal/app` 与 `internal/resilience` 测试全绿，`budget.txt` 合规。

**门禁影响**：零模型面变化（仅 HTTP 传输层重试与退避）；不改工具面与提示词。

**完成（2026-12-24）**：见 `handover-log.md` §138——传输错误/5xx/限流 429 重发一次，`Retry-After` 封顶 10s、无 header 用 800ms–2s 抖动退避；配额/计费 429 与 400/401/403 不重试；只读退避乘 80%–120% 抖动；6 项探针改坏即红。

---

## §4 B3：写前先读（GAP-09）

**目标**：`write_file` 不再盲覆盖会话中从未读过的既有文件；约束范围明确限定为 `write_file`/`edit_file` 工具，不夸大为安全边界。

**改动点**
- 在 `internal/tools` workspace 或 `internal/app/agent_tools.go` 维护**会话级已读路径集合**（规范化绝对路径）；`read_file` 成功读取（含分段）后记录。
- `write_file` 目标已存在且不在本会话已读集合：首次返回模型可读错误（提示先 `read_file` 或显式确认覆盖），不写入，记审计拒绝事件。
- 恢复路径两条：读后重发通过；审批弹窗已显式确认本次覆盖（`ArgsHash` 绑定）放行，避免死锁。
- 推荐按会话隔离读状态；若选择 workspace 共享须在代码注释与 `security.md` 写明取舍。

**验收标准**
- 新建文件直接成功；外部已存在未读文件首次写报错且磁盘原内容 sha 不变；`read_file` 后写成功；已审批显式覆盖可写。
- 两会话并行：A 读过不替 B 免检（按会话隔离方案）。
- 审计记录含拒绝事件类型与路径。

**门禁影响**：零新增工具、零改 `yy.md`；不改 schema（走"错误后重发读取"恢复）；`internal/app/agent_tools.go` 与 `internal/tools` 行数预算合规。

**完成（2026-12-24）**：见 `handover-log.md` §139——会话级 `ReadSet`（`internal/tools/readset.go`、`internal/app/readsets.go`），未读既有文件写入被拒且记 `file/write_file/refused` 审计，`read_file` 后放行，弹窗显式允许（`ConsumeApproved`/`PersonApproved`）放行；本会话自己成功写/改过的文件也记入（同会话重写不算盲覆盖）；8 项探针改坏即红。

---

## §5 B4：安全测试去源码字符串匹配（GAP-12 剩余）

**已完成部分（2026-12-24，不重复排）**：工具注册表行为断言门禁已落地 —— `internal/approval/toolsurface_gate_test.go`（`TestToolSurfaceApprovalTables`）、`internal/policy/toolsurface_gate_test.go`（`TestToolTablesExistInRegistry`）、`internal/archtest/toolsurface_gate_test.go`（`TestReadmeToolTableMatchesSurface`），并修复 README 核心工具表真实漂移（GAP-15）；`handover.md` §4 已登记命令。

**剩余工作**
1. 盘点仍以读取生产 `.go` 源码文本（`os.ReadFile` + 字符串匹配）做安全断言的测试，列成清单（重点：`internal/app/securitycommitments_test.go` 及同类 `security*_test.go`）。
2. 逐条改写为调用真实入口的行为断言（`approval.DecideCall`、`policy` 决策函数、`guard`、沙箱命令构造器），输入真实参数断言拒绝/审批/放行与审计字段。
3. 确属结构约束的（文件必须注册进工具面等）归入 `internal/archtest` 并用 AST 解析替代字符串匹配。
4. 安全承诺锚点（`docs/security.md` 的 `commitment:*`）保留文档侧锚点校验，但对应的行为必须由第 2 步的真实入口测试兜底。

**验收标准**
- 清单内每条改写后附探针记录（临时改坏生产代码一行 → 断言变红 → 还原）写入 PR 说明。
- 清单外不再新增"只匹配源码文本"的安全测试（在 `docs/product-discipline.md` 或 `internal/archtest` 注释中写明约定）。
- 对应包测试全绿；`archtest` 行预算合规（必要时带注释上调）。

**门禁影响**：纯测试改动；若新增 archtest 文件注意行预算与 `budget.txt`。

**完成（2026-12-24）**：见 `handover-log.md` §140——全仓读生产 `.go` 源码的安全断言仅 `internal/app/securitycommitments_test.go` 三处（`commitmentGitReadonly`/`commitmentWorktreeMerge`/`commitmentHunkUndo`），已改写为真实入口行为断言（`runGitReadOnly` 参数数组与外部程序禁用、真实仓库工作树合并/丢弃/锁/确认/审计/冲突中止、`revertDiffHunk` 守卫/副本/写回/审计/失败还原），12 项探针改坏即红；`internal/archtest/glass_test.go`、`icons_test.go` 改为 `go/parser` AST 检查，新增 `TestSecurityTestsDoNotReadSourceText` 守住约定，并在 `docs/product-discipline.md` §4 写明；B3 引起的 5 个旧夹具写前未读失败同步修正。

---

## §6 B5：`search_chats` 区间读取（GAP-06 / MEM-01）

**目标**：L1 搜索命中后可按会话与轮次区间读取完整原文，打通取证闭环；**不新增顶层工具**。

**改动点**
- `search_chats` 入参扩展：保留 `query` 搜索模式；新增 `chat_id` + `from_turn`/`to_turn`（或 `around_turn` + `context_turns`）区间读取模式，提供 `chat_id` 时 `query` 非必填。
- 区间返回：该轮用户正文（默认剥离 `<context>` 大块，`include_context` 开关）、助手回复、可选工具调用摘要；标注来源为当前 transcript 还是 `transcript.archive.jsonl`。
- 单次返回上限与 `read_file` 一致（8000 字符），超限保尾截断并把完整区间写到当前会话 `outputs/search-chats-<ts>.txt` 返回路径。
- 校验目标会话存在且未删除；遵循工作区隔离，拒绝越权路径；不二次嵌套外部内容定界标签。
- `internal/transcript` 提供读取指定轮次区间与归档合并的只读 API。

**验收标准**
- 关键词命中拿到 `chat_id` 与 turn → 区间模式读 `turn-1..turn+1` → 返回完整正文（不受 snippet 长度限制）。
- 边界：不存在 `chat_id`、负 turn、超范围夹紧、超长外置返回路径、已删除会话拒绝。
- 工具数量不变（`toolsurface` 默认集与 golden 一致），`TestProductCoreGate` 通过。
- PR 提交说明含 product discipline audit："不新增工具、复用既有检索面"。

**门禁影响**：修改现有 `search_chats` schema/description 需走产品纪律审计；`YY_FACTS_UPDATE=1` 同步 facts（若 schema 统计变化）。

**完成（2026-12-24）**：见 `handover-log.md` §142——`internal/transcript/range.go` 新增只读 `ReadTurnRange`（合并 transcript 与归档、统一轮次编号/剥 context 实现）；`ChatSearchInput` 增 `chat_id`/`from_turn`/`to_turn`/`include_context`，`chattool_read.go` 实现区间读取（路径与会话校验、侧栏门槛、默认 3 轮/上限 10 轮、超尾夹紧、每轮来源标注、默认剥 `<context>`、`include_tools` 摘要、不二次嵌套定界标签、8000 字符保尾截断 + 当前会话 `outputs/search-chats-<ts>.txt`）；13 项探针改坏即红；不新增工具、默认工具面与 `TestProductCoreGate` 不变；`docs/security.md` 工具表补 `search_chats` 行；预算带注释上调、facts 重生成、`archtest` 全绿。

---

## §7 B6：高置信 PII 外发确定性检测（GAP-10）

**硬前置**：审查报告 M1–M3 对 `internal/policy/network.go`、`shellwrite.go` 等外发识别逻辑的修改已合并；直接复用统一后的外发目标识别函数，不另写 URL/主机提取正则。

**改动点**
- 在 `SECRET_EXFIL` 同级外发审计路径新增确定性 PII 检测器：18 位大陆身份证（ISO 7064 加权校验位）、银行卡号（Luhn + 16–19 位数字边界）、11 位大陆手机号（号段正则，仅在明确外发目标场景触发）。
- 命中策略：默认升级审批并要求显式确认外发数据类别（不静默修改用户数据）；配置开关与默认行为写入 `docs/security.md`。
- 审计事件只记 PII **类别**与脱敏片段（前后各 2 位），不落完整明文。

**验收标准**
- 表驱动正例（真校验位身份证、Luhn 合法卡号、真实号段手机号）全部命中；反例（全 0、假校验位身份证、git sha、UUID、版本号、时间戳、代码行号）零误报。
- 审批事件负载不含完整 PII；`docs/security.md` 承诺锚点与 `TestSecurityCommitments` 同步更新。
- 若红线表新增条目：同步 `policy` 红线计数断言与 `docs/generated/facts.md`（D11/D13）。

**门禁影响**：安全策略文件改动需非作者人审；红线计数与 facts 必须同次同步；零模型面变化。

**完成（2026-12-24）**：见 `handover-log.md` §143——`internal/policy/pii.go` 新增确定性高置信 PII 检测器（18 位身份证 ISO 7064 校验位 + 真实出生日期、16–19 位 Luhn 银行卡、11 位大陆手机号含 `86` 前缀；仅当调用有明确外发目标时检查，复用 `NetworkHosts`/`ReachesNetwork`/`commandText`/`hostOf` 统一外发识别，本地写入与本地命令不触发）；`internal/approval/pii.go` 接入四模式裁决（除 `unsafe` 外一律 Ask，原因只列类别与前后各 2 位脱敏片段）、`RememberKey` 返回空、`CanAlwaysAllow` false、`ToolAllowedRule`/`ClassifierRule` 不放行、`RiskFor` 为高、`Call.Label`/`Detail`/`Impact` 统一脱敏；`config.json` 新增 `pii_guard`（缺省开，`false` 关闭）并在 `newApp`/`runHeadless` 应用；`docs/security.md` 新增 `pii-egress` 承诺锚点与 `TestSecurityCommitments` 检查；红线表不新增条目（计数仍 112），零模型面变化、不改 `yy.md`；7 项探针改坏即红；预算带注释上调（policy/approval/app）、facts 重生成、`archtest` 全绿。安全策略文件（`internal/policy`/`internal/approval`/`internal/app/securitycommitments_test.go`）需非作者人审。

---

## §8 依赖关系与建议合并顺序

```text
B0 CI 修复 ──>（信任基础，最先合）
B1 结束态与截断（GAP-03 -> 01 -> 02）──┬──> B3 写前先读
                                      ├──> B5 search_chats 区间读
B2 GAP-04（与 B1 并行，不同文件）──────┘
B4 GAP-12 剩余（全程可并行，改测试前先 git status 确认无并行会话改同文件）
审查报告 M1–M3 合并 ──> B6 GAP-10（硬前置）
```

- 每批独立成 PR，便于小步回退；B1 内部按 GAP-03 / 01 / 02 分三次提交，探针证据随 PR 附上。
- B3 与 B5 都动 `internal/app`（工具包装层与 `chattool.go`），建议顺序合并避免编译冲突。

---

## §9 门禁与纪律约束（不放宽）

1. **不改默认工具面**：默认只开核心组；除 B5 扩展 `search_chats` schema 外不增工具、不改工具名。
2. **不改 `yy.md`**：需要模型知晓的新约束写进工具 description 或 `<context>`（B1 续问文本为运行时消息，不进系统提示）。
3. **行数硬约束**：生产文件 500 行上限、`budget.txt` 只减不增（上调须同次写 `#` 注释）；优先拆文件而非放宽。
4. **文档门禁**：新文档登记 `registry.json` 与 `docs/README.md`；`active` 文档不手写现状数字；`log` 只追加。
5. **安全与 golden**：安全策略文件非作者人审；改 golden 断言同次重录基线并说明；红线计数与 facts 同次同步。

---

## §10 明确不进入本计划（条件收益 / 非真收益）

- **条件收益（先验证或带开关，另立小项）**：只读工具并发（先核实审批批次与副作用并发化）、GAP-07 L0 记忆只读注入（默认关 + 显式开关）、GAP-05 尾部一次性预算提醒、GAP-08 外部内容定界（先评估与 B5 返回的嵌套）、eval token/轮次回归维度、CallTrace 显式调试录制（默认关）、跨会话文件冲突检测。
- **非真收益（不做或缓）**：意图路由、子代理并行与委派台账、working memory/RAG、Web/IM 宿主与 A2A、Anthropic/Gemini provider、通用目标续跑、自动优化/全链路 taint/强制切段/默认全录。
- **P5 按需项**（GAP-16..21 中除 GAP-06 外）仍按 `2026-12-24-gap-list-and-plan.md` §6/§8 的 W5 按需处理，不在本计划承诺排期。

---

## §11 未验证项

1. **GAP-03 中间件接入点**：框架中间件链是否允许在 `autocall` 前改写响应尚未 spike（见 `2026-12-24-gap-list-and-plan.md` §10-2），B1 第一天必须先确认，否则回退到 transport/流聚合层。
2. **CI 红灯根因**：Linux 4 例与 race flake 仅从日志判断方向，尚未在本机/WSL 复现；B0 开工先复现再定性。
3. **B5 schema 改动对缓存前缀的影响**：`search_chats` description/schema 变化会进入工具定义，需确认 golden 与提示词缓存测试的实际影响面，必要时同次重录。
4. **B6 依赖状态（已解除）**：审查报告 M1–M3 已合并（`09a3b53`），B6 复用统一后的 `NetworkHosts`/`ReachesNetwork`/`commandText`/`hostOf`，未另写 URL/主机提取正则。
5. **B4 清单规模未实测**：源码字符串匹配测试的准确数量尚未全量 grep 统计，实际人日可能上下浮动。
