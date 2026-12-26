# yy 产品纪律：目标、漂移轴与需求准入审计

> 本文件是 yy 的**产品宪法**：任何需求（功能、重构、调研落地、依赖、文档级能力承诺）在开工前和合入前都必须按本文的「需求准入审计清单」回答两个问题——**是否会导致产品目标漂移**、**是否带来安全风险**。审计结论写进 PR 的 `Product discipline audit` 段，`scripts/auto-pr/check_pr.py` 与 `internal/archtest` 的门禁会检查它没有被跳过。产品定位与阶段决策见 [`2026-12-19-next-phase-plan.md`](2026-12-19-next-phase-plan.md)（D-1=A），安全边界见 [`2026-12-19-security.md`](2026-12-19-security.md)。

## 1. 产品目标（不变的部分）

yy 是一个**本地桌面 coding agent**，不是平台、不是 IDE、不是浏览器，也不做工具市场。目标按优先级只有三条：

1. **极简内核 + 外挂工具组**：模型默认只看到核心工具组（数量见 `docs/generated/facts.md` 的 `tools.default`）；浏览器、桌面、记忆、SSH、脚本、安装、调研、MCP 网关都是外挂组，默认关闭、按需打开。组表是唯一真源 `internal/toolsurface`。
2. **安全边界是内核，不是外壳**：OS 级沙箱、红线、审批、签名与不可信渲染面属于产品不可回退的部分；任何便利都不能以削弱它们为代价。
3. **外壳可以长，模型面不能乱长**：右侧面板、设置页、卡片等 UI 外壳可以随体验需要演进，但不得改变模型可见工具、提示词工具行、默认面或 schema 预算。

## 2. 漂移轴（判定是否漂移）

| 轴 | 漂移信号 | 默认结论 |
|---|---|---|
| 模型可见面 | 新增/改名/删除工具、工具组、默认开启、提示词段落、schema 预算变化 | 不新增；确需新增必须走准入审计并给出删/并/下线清单 |
| 默认面 | 任何非核心组变为默认开启，或核心组扩张 | 拒绝（默认只开核心组，见门禁 `TestProductCoreGate`） |
| 存储与协议 | 新的持久化目录/文件、新的自定义 scheme 或 IPC、后台常驻进程、账号/云同步 | 拒绝，除非没有它功能不成立且同时给出配额、清理、签名与路径白名单 |
| 外壳密度 | 新页签、新面板、新设置页、常驻卡片、新弹窗 | 允许但需说明为何现有入口放不下；优先并入已有入口 |
| 能力默认开启 | 任何需要审批/联网/外部依赖的能力默认开启 | 拒绝；外挂组一律默认关闭 |
| 依赖 | 新增第三方模块、二进制、字体、运行时 | 拒绝，除非收益明确且通过许可/体积/供应链检查（见 `THIRD_PARTY_NOTICES`） |
| 文档承诺 | 在 `2026-12-19-security.md` 等 active 文档新增承诺但不配测试锚点 | 拒绝；承诺必须有 `<!-- commitment:* -->` 锚点或门禁测试 |

## 3. 需求准入审计清单（每个需求/PR 必答）

在 PR 的 `Product discipline audit` 段逐项作答；未作答、留占位符或结论为拒绝的需求不得合入。

1. **目标漂移**：是否改变模型可见面（工具/组/默认开启/提示词/schema）、默认面、存储与协议、UI 外壳密度或依赖？若有，说明为什么现有能力放不下，以及受影响的是哪条漂移轴。
2. **安全风险**：是否引入新的输入/渲染/执行/网络面？是否削弱既有边界（Untrusted 预览、红线、审批、沙箱、签名、审计、承诺锚点）？新增面需要哪些测试钉住？
3. **成本**：维护成本、模型上下文/schema 成本、存储与性能成本各是什么？是否小于收益？
4. **删/并/下线清单**：本次变更或所依据的调研同时给出要删、要并、要下线的候选；没有就写 `none`（治漂移根因，依据见 [`2026-12-19-next-phase-plan.md`](2026-12-19-next-phase-plan.md)）。
5. **结论**：`admit`（按原样准入）、`admit trimmed`（裁剪后准入，写明砍掉了什么）、或 `reject`（拒绝，写明原因）。

## 4. 安全风险审计项

按变更类型逐项核对；命中任一条都必须有对应测试：

- **新渲染面**（如 Artifact 预览）：独立 WebView + `PageOptions.Untrusted` + 禁用 DevTools；内容走受控 scheme/handler，只认登记 id、不接受路径、限制大小、带 CSP 与 `nosniff`/`no-store`；模型内容不得进入可信浏览器或地址栏 `file://` 路径；安全承诺锚点见 `2026-12-19-security.md` §3.1（`artifact-untrusted-preview`）。
- **新工具/新组**：在 `internal/toolsurface` 组表登记；默认关闭（除核心组）；声明能力位并接入审批分类、标签与审计脱敏；评估是否进入不可记住清单；纳入红线矩阵测试；不得绕过 `TestDefaultSurfaceBudget` 与 `TestToolSurfaceMatrix`。
- **新存储/新文件**：路径在 `~/.yy` 下并纳入路径白名单与签名；有配额与淘汰/清理策略；删除会话/项目时一并清理；不写入工作区污染快照（或在快照排除清单中说明）。
- **新网络/外部依赖**：默认关闭并经审批；外部工具与本地工具同红线、同标签、同脱敏；外部 CLI 调用有前缀白名单与敏感子命令红线。
- **新输入/执行面**：明确是否构成隔离边界；不构成时在 `2026-12-19-security.md` 写清限制，不夸大承诺。
- **既有承诺**：不删改 `2026-12-19-security.md` 的 `<!-- commitment:* -->` 锚点；改承诺必须同时改文字、锚点与 `TestSecurityCommitments` 检查。
- **安全测试只断言行为**：安全承诺（`TestSecurityCommitments` 等）必须调用真实入口（`approval.DecideCall`、`policy.Explain`、`approval.Guard`、`runGitReadOnly`、`mergeWorktree`、`revertDiffHunk` 等）输入真实参数，断言拒绝/审批/放行与审计字段；不得用 `os.ReadFile` 读取生产 `.go` 源码再做字符串匹配。结构约束（只经 kit 入口、图标只在 kit 等）归 `internal/archtest` 用 `go/parser` 的 AST 检查；`TestSecurityTestsDoNotReadSourceText` 拒绝读取生产 `.go` 文本的安全测试。

## 5. 删/并/下线清单规则

- 每篇调研文档、每个新增能力必须同时给出「删/并/下线」候选清单；确实没有时写 `none`，不允许省略。
- 清单项要可执行（写到具体工具、组、文件或开关），进入 `2026-12-19-next-phase-plan.md` 的待办或 issue，而不是只停在口头。
- 一个能力被新能力完全覆盖时，优先删掉旧能力而不是并存；并存需要审计结论明确说明理由。
- 不因为“调研里提到”就默认采纳为默认能力；采纳必须走本清单。

## 6. 门禁与执行

- **PR 模板**：`.github/pull_request_template.md` 的 `Product discipline audit` 段必填（目标漂移、安全风险、删/并/下线清单、结论四项）；`scripts/auto-pr/check_pr.py` 在 CI 的 `PR evidence` 作业里校验它存在且已填写，缺项或占位符会红。
- **架构门禁**：`internal/archtest` 的 `TestProductCoreGate` 检查本文件已注册为 active 且被 `docs/README.md` 索引、PR 模板审计段存在、`check_pr.py` 仍校验该段、`2026-12-19-security.md` 含 `artifact-untrusted-preview` 锚点、工具组表默认只开核心组。
- **安全承诺门禁**：`TestSecurityCommitments` 把 `artifact-untrusted-preview` 锚点与产物预览代码行为双向绑定（`Untrusted`、禁用 DevTools、本地 SVG 不进可信浏览器）。
- **不通过不合入**：审计缺项、结论为 `reject`、或门禁变红的需求不得合入；`high` 风险路径仍需作者以外的人审批（见 PR 模板与 `scripts/auto-pr/risk_tier.py`）。

## 7. 与既有文档的关系

- [`2026-12-19-next-phase-plan.md`](2026-12-19-next-phase-plan.md)：D-1=A（极简内核 + 外挂工具组，默认只开核心组）是本文产品目标的决策来源；“每篇调研必须同时给删/并/下线清单”是本文 §5 的来源。
- [`2026-12-19-security.md`](2026-12-19-security.md)：安全边界与承诺锚点的唯一正文；本文 §4 只做审计清单，不重复其细节。
- [`2026-12-18-docs-governance.md`](2026-12-18-docs-governance.md)：文档注册、命名与 D0–D13 门禁；本文件作为 active 文档受同一套门禁约束。
- [`2026-12-24-handover.md`](2026-12-24-handover.md)：当前状态与门禁命令入口。
