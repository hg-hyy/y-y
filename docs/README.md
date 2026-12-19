# yy docs 索引

> 本目录的**唯一人读索引**。机器可读元数据在 [`registry.json`](registry.json)；门禁由 `internal/archtest/docs_test.go`（D0–D13）检查；命名规则、维护约定与 P2/P3 门禁见 [`docs-governance.md`](docs-governance.md)。

## 状态图例

- 🟢 **active** — 当前有效，改代码前先读
- ✅ **implemented** — 已实现的设计，追溯用
- 🟡 **todo** — 计划中（见下方「计划（todo）」）
- 🔵 **reference** — 调研 / 审计 / 冻结参考（按 `as_of` 读，不要求最新）
- 📜 **log** — 只追加日志

## 宪法与路线（active）

| 文档 | 说明 |
|---|---|
| [`port-design.md`](port-design.md) | 🟢 移植设计方案 · 阶段目标 · 验收标准 |
| [`security.md`](security.md) | 🟢 安全模型与边界（shell 有 OS 沙箱：Windows / Linux；审批不是隔离边界） |
| [`release.md`](release.md) | 🟢 发布与自动更新（构建、签名、回滚） |
| [`roadmap.md`](roadmap.md) | 🟢 后续开发路线图 |
| [`next-phase-plan.md`](next-phase-plan.md) | 🟢 下阶段开发计划 · 阶段目标 · 验收标准（P0 决策门 → P1 安全止血与文档真实化（已完成） → P2 工具面单一真源与默认极简（已完成） → P3 外挂化治理 → P4 评测与门禁 → P5 按需） |
| [`docs-governance.md`](docs-governance.md) | 🟢 docs 治理方案 v2（命名规则、registry schema、门禁 D0–D13、维护约定） |
| [`product-discipline.md`](product-discipline.md) | 🟢 产品纪律（目标、漂移轴、需求准入审计清单：目标漂移 + 安全风险 + 删/并/下线；PR 模板与 `TestProductCoreGate` 门禁） |
| [`handover.md`](handover.md) | 🟢 交接当前状态（入口、门禁命令、下一步；历史批次见 `handover-log.md`） |
| [`dbx.md`](dbx.md) | 🟢 DBX 接入 yy：数据库操作指南（MCP / CLI / Skill 三条路线、权限双闸门、坑与验证清单） |

## 对比与设计（active / implemented）

| 文档 | 说明 |
|---|---|
| [`yy-vs-teststudio-agent-compare.md`](yy-vs-teststudio-agent-compare.md) | 🟢 yy × TestStudio Agent 层交叉比对（唯一权威；§19 含已合并的原对比文档独有内容） |
| [`eval-set-design.md`](eval-set-design.md) | ✅ 评测集设计（S1–S5 已落地 `internal/eval`，含回放层与 OpenAIJudge） |
| [`sandbox-rules-design.md`](sandbox-rules-design.md) | ✅ 沙箱路径规则表设计（已落地） |
| [`artifact-preview-design.md`](artifact-preview-design.md) | ✅ Artifact 预览与安全渲染面（`yyart://` + `PageOptions.Untrusted` + CSP + 版本列表，已落地） |

## 计划（todo）

| 文档 | 说明 |
|---|---|
| [`agent-desktop-integration-plan.md`](agent-desktop-integration-plan.md) | 🟡 agent-desktop P0 接入方案（只读 MCP、参数红线、关停 7 个原生桌面工具、3–4 天） |

## 调研与审计（reference）

| 文档 | 说明 |
|---|---|
| [`audit-report.md`](audit-report.md) | 🔵 安全与质量审计报告（`as_of 5319a8d`，N1–N12 已修复） |
| [`adoption-plan.md`](adoption-plan.md) | 🔵 从 Pi / ConeCode / FreeHand / cove 取什么、怎么落 |
| [`internal-app-optimization.md`](internal-app-optimization.md) | 🔵 `internal/app` 优化方案（`as_of 6080193`） |
| [`mygo-research.md`](mygo-research.md) | 🔵 MyGo 生态调研 |
| [`harness-research.md`](harness-research.md) | 🔵 最小 harness vs 重 harness 对照 |
| [`pi-research.md`](pi-research.md) | 🔵 Pi 深度调研 |
| [`conecode-research.md`](conecode-research.md) | 🔵 ConeCode 深度调研 |
| [`antigravity-research.md`](antigravity-research.md) | 🔵 Google Antigravity 深度调研 |
| [`claude-code-best-practice-research.md`](claude-code-best-practice-research.md) | 🔵 claude-code-best-practice 深度调研 |
| [`agent-memory-context-research.md`](agent-memory-context-research.md) | 🔵 Agent 记忆与上下文仓库调研（长期记忆依据） |
| [`kubai-icons-usage-report.md`](kubai-icons-usage-report.md) | 🔵 Kubai Icons 体积与可用性实测（JS 打包 / 静态 SVG / go:embed 三口径；`as_of 1a6249b`） |
| [`liquid-glass-feasibility-report.md`](liquid-glass-feasibility-report.md) | 🔵 Liquid Glass 组件库落到 MyGo 的可行性（`plugins/glass` 实测、21 组件映射、§3.6 体积/帧耗成本模型；`as_of 1a6249b`） |
| [`windows-agent-toolkit-spec.md`](windows-agent-toolkit-spec.md) | 🔵 Windows Agent Toolkit 规格草案 v0.3.0（9 工具 / 96 op；评审后收敛 v1） |
| [`windows-agent-toolkit-spec-review.md`](windows-agent-toolkit-spec-review.md) | 🔵 对上述规格的评审（S1–S7、B1–B18、v1 范围建议） |
| [`agent-discipline-memory-token-design.md`](agent-discipline-memory-token-design.md) | 🔵 错误→纪律、任务→记忆、token 预算的自改进机制设计（轻量部分已落地） |
| [`sandbox.md`](sandbox.md) | 🔵 Agent Sandbox 的七道锁（推文提炼：进程组、环境变量、Mount+Namespace、bwrap、断网、OverlayFS） |
| [`agent-desktop-research.md`](agent-desktop-research.md) | 🔵 agent-desktop 调研与 yy 缺口分析（61 命令/三平台 vs yy 9 个 Windows 工具；G1–G10 缺口与四条补全路线） |
| [`corecoder-research.md`](corecoder-research.md) | 🔵 CoreCoder 调研与 yy 缺口分析（4,964 行极简 coding agent vs yy 43 工具；G1–G8 与 P0/P1/P2 方案；2026-12-19 复核：G1/G4/G6/G7 已收窄，仍缺三层压缩、coder 子代理、cwd 跟踪、provider 广度） |
| [`provider-breadth-evaluation.md`](provider-breadth-evaluation.md) | 🔵 Provider 广度评估（G8：非 OpenAI 兼容接口的适配成本、安全面与结论；本阶段不做，不承诺实现） |
| [`deepseek-harness-research.md`](deepseek-harness-research.md) | 🔵 DeepSeek Harness 深度调研（1.87M 行 TS / 447 包 / 86 工具；十条准则、15 项缺口、P0–P2 采纳路线与不照搬清单） |
| [`deepseek-harness-computer-use.md`](deepseek-harness-computer-use.md) | 🔵 dsh 0.3.0 Computer Use 深度调研（默认开启、应用级授权、四档打扰、held-input、输入空隙、app-cast）与 yy desktop 核心逐项对比 |
| [`browser-use-research.md`](browser-use-research.md) | 🔵 browser-use 调研（1.0 只暴露 browser_exec 等 4 工具；yy 右面板 WebView 6 工具；结论：通用浏览器用 Playwright CLI + skills，但 yy 的 bash Job Object 会杀掉 daemon，需 MCP `--persistent` 或常驻载体；browser-use 仅按需） |
| [`auto-pr/auto-pr.md`](auto-pr/auto-pr.md) | 🔵 agent 自动开 PR / 合 PR 的工作流（X 推文整理：规格先行、一 issue 一 PR、证据 + CI 看守、风险分级裁判不自审）；落地见 `scripts/auto-pr/README.md` |
| [`rsi.md`](rsi.md) | 🔵 RSI 全景（三道关/四级阶梯/自测题、172 method 论文全景、ConeCode RSI 子系统拆解与落地清单） |
| [`docs-code-gap-audit.md`](docs-code-gap-audit.md) | 🔵 docs × 源码交叉验证（20 条断言 / 7 处不符：research 可记住、security §5 自相矛盾、多处过期数字） |
| [`reference/README.md`](reference/README.md) | 🔵 TestStudio 参考文档索引（14 篇，`reference/teststudio/`） |

## 日志（log，只追加）

| 文档 | 说明 |
|---|---|
| [`handover-log.md`](handover-log.md) | 📜 yy 交接历史批次（§1–§75，最新批次在文末；D10 只追加） |

## 归档（`_archive/`，不登记、只读）

| 文档 | 归档原因 |
|---|---|
| [`_archive/yy-research-report-2026-12-16.md`](_archive/yy-research-report-2026-12-16.md) | 结论已被 roadmap / adoption-plan 取代 |
| [`_archive/rethinking-claude-code-best-practices.md`](_archive/rethinking-claude-code-best-practices.md) | 原文摘录，非结论 |
| [`_archive/agent-context-notes.md`](_archive/agent-context-notes.md) | 推文合集素材 |
| [`_archive/rsi-paper-landscape-2026-12-19.md`](_archive/rsi-paper-landscape-2026-12-19.md) | 已完整并入 `rsi.md` §2，避免同主题两份重复 |

## 命名规则

- 全小写 ASCII kebab-case（`a-z0-9-`），不含中文、空格、大写、下划线；门禁 D12 强制。
- 按内容定名，日期不写进 yy 自己的文件名（日期在 `registry.json` 的 `date`，基线在 `as_of`）。
- 稳定文档（宪法 / 路线 / 日志 / 已实现设计）用短名：`port-design.md`、`security.md`、`docs-governance.md`。
- 一次性文档带类别后缀：`-research`（调研）、`-audit` / `audit-report`（审计）、`-plan`（方案）、`-optimization`、`-compare`（对比）。
- 不加 `yy-` 前缀（仓库即 yy）；仅对比类保留 `yy-vs-…`。
- `reference/<来源>/` 保留来源原名（含日期）；来源名含非 ASCII 时改英文，并在 `reference/README.md` 记原文件名。
- 归档加日期后缀：`_archive/<stem>-<YYYY-MM-DD>.md`。

## 维护约定

1. **新增文档**：按命名规则放进 `docs/`（外部冻结参考放 `docs/reference/<来源>/`），在 `registry.json` 加一条，并在本文件对应分区加一行。
2. **改名**：`git mv` + 同步 `registry.json`、本文件、正文相对链接（D9）；不要留旧名副本。
3. **改状态**：只改 `registry.json` 的 `status` / `as_of` / `note`，正文不用动。
4. **同主题只留一篇 active**（`topic` 相同）；被取代的改 `reference` 并在 `note` 写"被 `<file>` 取代"。
5. **归档**：用 `git mv docs/<file> docs/_archive/<stem>-<日期>.md`，从 `registry.json` 删除，在本文件"归档"表加一行；不要 `rm`。
6. **数字不手写**：代码量 / 工具数 / 测试数 / 依赖版本引用 `generated/facts.md`；改代码后用 `YY_FACTS_UPDATE=1 go test ./internal/archtest -run TestDocsFacts -count=1` 重新生成（D11 校验一致）。
7. **不写"最终版 / v2 / 最新"**：用 `status` + `as_of` 表达。
8. 门禁：`go test ./internal/archtest -count=1`（D0–D12 全部生效：D8 topic 唯一 + `as_of` 可解析、D9 相对链接存在、D10 log 只追加、D11 facts 一致；规则见 `docs-governance.md` §6）。
